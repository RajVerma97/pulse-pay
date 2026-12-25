package webhooks

import "time"

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusDelivered Status = "DELIVERED"
	StatusFailed    Status = "FAILED"
)

const (
	perTenant    = 5
	maxAttempts  = 5
	sendTimeout  = 5 * time.Second
	pollInterval = time.Second
)
