package payouts

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

const maxUploadBytes = 100 << 20 // 100 MB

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

	path, hash, err := h.saveFile(c)
	if err != nil {
		log.Printf("save upload: %v", err)
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "could not read the file")
		return
	}

	res, isNew, err := h.service.CreateBatch(c.Request.Context(), c.Param("id"), key, hash, path)
	if errors.Is(err, idempotency.ErrConflict) {
		os.Remove(path)
		httpx.WriteError(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
		return
	}
	if err != nil {
		log.Printf("create batch: %v", err)
		httpx.FailureResponse(c, err)
		return
	}
	if !isNew {
		os.Remove(path) // retry: the first upload's file is already saved
	} else {
		metrics.PayoutBatchesCreatedTotal.Inc()
	}
	httpx.SuccessResponse(c, http.StatusAccepted, res)
}

// saveFile streams the "file" part to disk, so memory use stays flat.
func (h *Handler) saveFile(c *gin.Context) (path, hash string, err error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes)
	reader, err := c.Request.MultipartReader()
	if err != nil {
		return "", "", err
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			return "", "", err // includes a missing "file" field
		}
		if part.FormName() != "file" {
			continue
		}

		f, err := os.CreateTemp(h.uploadDir, "batch-*.csv")
		if err != nil {
			return "", "", err
		}
		sum := sha256.New()
		_, err = io.Copy(io.MultiWriter(f, sum), part)
		if err = errors.Join(err, f.Close()); err != nil {
			os.Remove(f.Name())
			return "", "", err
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
			log.Printf("error report: %v", err)
			return
		}
		w.Write(rec)
	}
	w.Flush()
	if err := rows.Err(); err != nil {
		log.Printf("error report: %v", err)
	}
}

// List returns a page of a tenant's payouts, starting after the given ID.
func (h *Handler) List(c *gin.Context) {
	after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if err != nil {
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
