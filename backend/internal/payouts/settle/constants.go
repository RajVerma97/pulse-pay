package settle

import "time"

// FailureReason tells the merchant why a payout failed.
type FailureReason string

const (
	ReasonNone                FailureReason = ""
	ReasonInvalidRecipient    FailureReason = "invalid_recipient"
	ReasonInsufficientBalance FailureReason = "insufficient_balance"
)

const (
	escrowAccount = "platform_fee_escrow"
	feeDivisor    = 100 // 1%, rounded down
	pollInterval  = 2 * time.Second
)
