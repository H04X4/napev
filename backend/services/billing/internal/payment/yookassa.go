package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"
)

// YooKassa implements https://yookassa.ru/developers/api (payments with redirect confirmation).
//
// Webhooks from YooKassa are not signed, so the service never trusts their body:
// it only takes the payment id and re-reads the payment through Get.
type YooKassa struct {
	ShopID    string
	SecretKey string
	BaseURL   string
	client    *http.Client
}

func NewYooKassa(shopID, secretKey string) *YooKassa {
	return &YooKassa{
		ShopID:    shopID,
		SecretKey: secretKey,
		BaseURL:   "https://api.yookassa.ru/v3",
		client:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (y *YooKassa) Name() string { return "yookassa" }

type ykAmount struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

type ykPayment struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	Amount       ykAmount          `json:"amount"`
	Metadata     map[string]string `json:"metadata"`
	Confirmation *struct {
		Type            string `json:"type"`
		ConfirmationURL string `json:"confirmation_url"`
	} `json:"confirmation"`
}

func (y *YooKassa) Create(ctx context.Context, req CreateRequest) (CreateResult, error) {
	body := map[string]any{
		"amount": ykAmount{
			Value:    fmt.Sprintf("%d.%02d", req.AmountKopecks/100, req.AmountKopecks%100),
			Currency: "RUB",
		},
		"capture": true,
		"confirmation": map[string]string{
			"type":       "redirect",
			"return_url": req.ReturnURL,
		},
		"description": req.Description,
		"metadata": map[string]string{
			"purchase_id": req.PurchaseID,
			"user_id":     req.UserID,
		},
	}
	var p ykPayment
	// The purchase id doubles as the idempotence key: retries never create a second payment.
	if err := y.do(ctx, http.MethodPost, "/payments", req.PurchaseID, body, &p); err != nil {
		return CreateResult{}, err
	}
	if p.Confirmation == nil || p.Confirmation.ConfirmationURL == "" {
		return CreateResult{}, fmt.Errorf("yookassa: payment %s has no confirmation url", p.ID)
	}
	return CreateResult{PaymentID: p.ID, ConfirmationURL: p.Confirmation.ConfirmationURL}, nil
}

func (y *YooKassa) Get(ctx context.Context, paymentID string) (Payment, error) {
	var p ykPayment
	if err := y.do(ctx, http.MethodGet, "/payments/"+paymentID, "", nil, &p); err != nil {
		return Payment{}, err
	}
	value, err := strconv.ParseFloat(p.Amount.Value, 64)
	if err != nil {
		return Payment{}, fmt.Errorf("yookassa: bad amount %q", p.Amount.Value)
	}
	status := StatusPending
	switch p.Status {
	case "succeeded":
		status = StatusSucceeded
	case "canceled":
		status = StatusCanceled
	}
	return Payment{
		ID:            p.ID,
		Status:        status,
		PurchaseID:    p.Metadata["purchase_id"],
		AmountKopecks: int(math.Round(value * 100)),
	}, nil
}

func (y *YooKassa) do(ctx context.Context, method, path, idempotenceKey string, in, out any) error {
	var reader io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, y.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(y.ShopID, y.SecretKey)
	req.Header.Set("Content-Type", "application/json")
	if idempotenceKey != "" {
		req.Header.Set("Idempotence-Key", idempotenceKey)
	}
	resp, err := y.client.Do(req)
	if err != nil {
		return fmt.Errorf("yookassa %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("yookassa %s %s: status %d: %s", method, path, resp.StatusCode, raw)
	}
	return json.Unmarshal(raw, out)
}
