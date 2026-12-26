package payouts

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	maxUploadBytes        = 100 << 20              // 100 MB uploaded file cap
	maxUploadRequestBytes = maxUploadBytes + 5<<20 // multipart overhead headroom
)

type Handler struct {
	service   *Service
	uploadDir string
}

func NewHandler(service *Service, uploadDir string) *Handler {
	return &Handler{service: service, uploadDir: uploadDir}
}

func (h *Handler) Upload(c *gin.Context) {
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key header is required")
		return
	}

	ctx := c.Request.Context()
	tenant := c.Param("id")
	exists, err := h.service.TenantExists(ctx, tenant)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	if !exists {
		httpx.FailureResponse(c, ErrTenantNotFound)
		return
	}

	path, hash, err := h.saveFile(c)
	if err != nil {
		logger.Warn("upload rejected", zap.String("tenant", tenant), zap.Error(err))
		httpx.FailureResponse(c, err)
		return
	}

	keep := false
	defer func() {
		if keep {
			return
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Warn("discard upload file", zap.String("path", path), zap.Error(err))
		}
	}()

	res, isNew, err := h.service.CreateBatch(ctx, tenant, key, hash, path)
	if err != nil {
		if errors.Is(err, idempotency.ErrConflict) {
			httpx.WriteError(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
			return
		}
		httpx.FailureResponse(c, err)
		return
	}
	if !isNew {
		// Retry: the first upload's file is already saved; discard this copy.
		httpx.SuccessResponse(c, http.StatusAccepted, res)
		return
	}

	keep = true
	metrics.PayoutBatchesCreatedTotal.Inc()
	httpx.SuccessResponse(c, http.StatusAccepted, res)
}

// saveFile streams the "file" part to disk, so memory use stays flat.
func (h *Handler) saveFile(c *gin.Context) (path, hash string, err error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadRequestBytes)
	reader, err := c.Request.MultipartReader()
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidUpload, err)
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				return "", "", ErrFileTooLarge
			}
			return "", "", fmt.Errorf("%w: %w", ErrInvalidUpload, err)
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}

		f, err := os.CreateTemp(h.uploadDir, "batch-*.csv")
		if err != nil {
			return "", "", fmt.Errorf("create upload temp file: %w", err)
		}
		sum := sha256.New()
		// Cap the file part itself so multipart boundaries and headers don't
		// reduce the usable 100 MB limit.
		n, copyErr := io.Copy(io.MultiWriter(f, sum), io.LimitReader(part, maxUploadBytes+1))
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil {
			os.Remove(f.Name())
			if copyErr != nil {
				var maxErr *http.MaxBytesError
				if errors.As(copyErr, &maxErr) {
					return "", "", ErrFileTooLarge
				}
				return "", "", fmt.Errorf("%w: %w", ErrInvalidUpload, copyErr)
			}
			return "", "", fmt.Errorf("close upload temp file: %w", closeErr)
		}
		if n > maxUploadBytes {
			os.Remove(f.Name())
			return "", "", ErrFileTooLarge
		}
		return f.Name(), hex.EncodeToString(sum.Sum(nil)), nil
	}
}

// findBatch also checks that the batch belongs to the tenant.
func (h *Handler) findBatch(c *gin.Context) (BatchProgress, bool) {
	id, err := strconv.ParseInt(c.Param("batchId"), 10, 64)
	var b BatchProgress
	if err == nil {
		b, err = h.service.GetBatch(c.Request.Context(), c.Param("id"), id)
	} else {
		err = pgx.ErrNoRows
	}
	if errors.Is(err, pgx.ErrNoRows) {
		exists, existsErr := h.service.TenantExists(c.Request.Context(), c.Param("id"))
		if existsErr != nil {
			httpx.FailureResponse(c, existsErr)
			return b, false
		}
		if !exists {
			httpx.FailureResponse(c, ErrTenantNotFound)
			return b, false
		}
		httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "batch not found")
		return b, false
	}
	if err != nil {
		httpx.FailureResponse(c, err)
		return b, false
	}
	return b, true
}

func (h *Handler) Progress(c *gin.Context) {
	if b, ok := h.findBatch(c); ok {
		httpx.SuccessResponse(c, http.StatusOK, b)
	}
}

func (h *Handler) ErrorReport(c *gin.Context) {
	b, ok := h.findBatch(c)
	if !ok {
		return
	}
	rows, err := h.service.BatchErrors(c.Request.Context(), b.ID)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	defer rows.Close()

	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", `attachment; filename="errors.csv"`)
	w := csv.NewWriter(c.Writer)
	w.Write([]string{"row_number", "raw_row", "reason"})
	rec := make([]string, 3)
	for rows.Next() {
		if err := rows.Scan(&rec[0], &rec[1], &rec[2]); err != nil {
			logger.Error("read error report row", err, zap.Int64("batch_id", b.ID))
			return
		}
		w.Write(rec)
	}
	w.Flush()
	if err := rows.Err(); err != nil {
		logger.Error("read error report", err, zap.Int64("batch_id", b.ID))
	}
}

// List returns a page of a tenant's payouts, starting after the given ID.
func (h *Handler) List(c *gin.Context) {
	after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if err != nil || after < 0 {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "invalid after")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 200 {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "limit must be 1-200")
		return
	}

	items, err := h.service.ListPayouts(c.Request.Context(), c.Param("id"), after, limit)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, items)
}
