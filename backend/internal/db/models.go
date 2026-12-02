package db

type Invoice struct {
	ID            string
	CreatedAt     int64
	CreatedHeight int64
	ExpiresAt     int64
	AmountAtomic  int64
	Memo          string
	Label         *string
	Metadata      string
	Status        string
	PaidAtomic    int64
	ConfirmedAt   *int64
	LatePayment   bool
	Overpaid      bool
}

func (inv *Invoice) IsCancellable() bool {
	return inv.Status == "pending" || inv.Status == "seen"
}

func (inv *Invoice) IsExpired(now int64) bool {
	return (inv.Status == "pending" || inv.Status == "seen") && inv.PaidAtomic == 0 && inv.ExpiresAt < now
}

type Payment struct {
	TxID         string
	OutputIndex  int
	InvoiceID    string
	AmountAtomic int64
	BlockHeight  int64
	MemoHex      *string
	MatchedAt    int64
	MatchMethod  string
}

type PaymentKey struct {
	TxID        string
	OutputIndex int
}

type WebhookEndpoint struct {
	ID        int64
	URL       string
	Secret    string
	Active    bool
	CreatedAt int64
}

type WebhookDelivery struct {
	ID             int64
	EndpointID     int64
	Event          string
	EventID        *string
	PreviousStatus *string
	InvoiceID      *string
	Attempts       int
	NextAttemptAt  int64
	LastStatus     *int
	LastError      *string
	DeliveredAt    *int64
	CreatedAt      int64
}

type DeliveryWithEndpoint struct {
	Delivery       WebhookDelivery
	EndpointURL    *string
	EndpointSecret *string
}

type Payout struct {
	ID             int64   `json:"id"`
	CreatedAt      int64   `json:"created_at"`
	Address        string  `json:"address"`
	AmountAtomic   int64   `json:"amount_atomic"`
	Memo           *string `json:"memo"`
	TxID           *string `json:"txid"`
	FeeAtomic      *int64  `json:"fee_atomic"`
	IdempotencyKey string  `json:"-"`
	Error          *string `json:"error"`
}

type APIKey struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	KeyHash    string `json:"-"`
	Prefix     string `json:"prefix"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt *int64 `json:"last_used_at"`
	RevokedAt  *int64 `json:"revoked_at"`
}

type AuthChallenge struct {
	Nonce     string
	CreatedAt int64
	UsedAt    *int64
}

type PaymentLink struct {
	ID            int64   `json:"id"`
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	AmountAtomic  *int64  `json:"amount_atomic"`
	ExpiryMinutes *int    `json:"expiry_minutes"`
	Active        bool    `json:"active"`
	CreatedAt     int64   `json:"created_at"`
}

// InvoiceUpdate holds optional fields to update on an invoice row.
type InvoiceUpdate struct {
	Status      *string
	PaidAtomic  *int64
	ConfirmedAt *int64
	LatePayment *bool
	Overpaid    *bool
	Metadata    *string
}
