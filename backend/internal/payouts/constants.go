package payouts

import "time"

type BatchStatus string

const (
	BatchPending   BatchStatus = "PENDING"
	BatchIngesting BatchStatus = "INGESTING"
	BatchCompleted BatchStatus = "COMPLETED"
	BatchFailed    BatchStatus = "FAILED"
)

type PayoutStatus string

const (
	PayoutCreated PayoutStatus = "CREATED"
	PayoutSettled PayoutStatus = "SETTLED"
	PayoutFailed  PayoutStatus = "FAILED"
)

const (
	chunkSize    = 5000
	pollInterval = 2 * time.Second
)
