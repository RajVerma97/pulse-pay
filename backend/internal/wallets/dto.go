package wallets

type transferRequest struct {
	From   string `json:"from_account" binding:"required"`
	To     string `json:"to_account" binding:"required,nefield=From"`
	Amount int64  `json:"amount_cents" binding:"required,gt=0"`
}

type transferResponse struct {
	ID int64 `json:"id"`
}
