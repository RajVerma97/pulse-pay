package ingest

import "time"

const (
	chunkSize    = 5000
	pollInterval = 2 * time.Second
)
