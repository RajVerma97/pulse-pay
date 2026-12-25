package ingest

import "errors"

var (
	ErrInvalidHeader    = errors.New("invalid CSV header")
	ErrMalformedCSV     = errors.New("malformed CSV")
	ErrColumnCount      = errors.New("expected 4 columns")
	ErrMissingFields    = errors.New("missing external_ref or recipient")
	ErrInvalidAmount    = errors.New("invalid amount_cents")
	ErrInvalidUpdatedAt = errors.New("invalid updated_at")
	ErrProgressChanged  = errors.New("batch progress changed unexpectedly")
	ErrInvalidChars     = errors.New("invalid characters")
)
