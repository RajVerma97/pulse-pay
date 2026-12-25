package payouts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/gin-gonic/gin"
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