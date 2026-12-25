package payouts

type BatchResponse struct {
	ID int64 `json:"id"`
}

type BatchProgress struct {
	ID            int64       `json:"id"`
	Status        BatchStatus `json:"status"`
	RowsProcessed int         `json:"rows_processed"`
	ErrorCount    int         `json:"error_count"`
}
type PayoutItem struct {
	ID          int64  `json:"id"`
	ExternalRef string `json:"external_ref"`
	Recipient   string `json:"recipient_account_id"`
	Amount      int64  `json:"amount_cents"`
	Status      string `json:"status"`
}
