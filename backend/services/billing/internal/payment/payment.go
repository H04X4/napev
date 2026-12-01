// Package payment talks to the payment providers: YooMoney (personal wallet) and YooKassa.
package payment

import "context"

type CreateRequest struct {
	PurchaseID    string
	UserID        string
	AmountKopecks int
	Description   string
	ReturnURL     string
}

type CreateResult struct {
	PaymentID       string
	ConfirmationURL string
}

type Status string

const (
	StatusPending   Status = "pending"
	StatusSucceeded Status = "succeeded"
	StatusCanceled  Status = "canceled"
)

type Payment struct {
	ID            string
	Status        Status
	PurchaseID    string
	OperationID   string // the provider's operation, when it differs from ID
	AmountKopecks int
	// AmountIsNet means the amount is what reached us after the provider's commission.
	AmountIsNet bool
}

type Gateway interface {
	Name() string
	Create(ctx context.Context, req CreateRequest) (CreateResult, error)
	Get(ctx context.Context, paymentID string) (Payment, error)
}
