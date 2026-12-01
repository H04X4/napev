// Package domain holds billing entities: limits, packages, wallets and purchases.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type Settings struct {
	FreeDailyLimit int       `json:"free_daily_limit"`
	Timezone       string    `json:"timezone"`
	UpdatedAt      time.Time `json:"updated_at"`

	// YooMoney keys entered in the admin panel. Secrets are sealed (see service.sealer)
	// and never leave the service.
	YooMoneyAccountID          string `json:"-"` // wallet number, the receiver
	YooMoneyClientID           string `json:"-"`
	YooMoneyClientSecret       string `json:"-"`
	YooMoneyAccessToken        string `json:"-"`
	YooMoneyNotificationSecret string `json:"-"`
}

// YooMoneyKeysUpdate changes the stored YooMoney keys: nil keeps a field, "" clears it.
type YooMoneyKeysUpdate struct {
	Wallet             *string
	ClientID           *string
	ClientSecret       *string
	AccessToken        *string
	NotificationSecret *string
}

func (s Settings) Validate() error {
	if s.FreeDailyLimit < 0 || s.FreeDailyLimit > 50 {
		return invalid("Бесплатный лимит должен быть от 0 до 50")
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil || s.Timezone == "" {
		return invalid("Неизвестный часовой пояс")
	}
	return nil
}

// Location returns the timezone used to count free generations per day.
func (s Settings) Location() *time.Location {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

type Package struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Generations  int       `json:"generations"`
	PriceKopecks int       `json:"price_kopecks"`
	PriceLabel   string    `json:"price_label"`
	Badge        string    `json:"badge"`
	Active       bool      `json:"active"`
	Sort         int       `json:"sort"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (p *Package) Normalize() {
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	p.Badge = strings.TrimSpace(p.Badge)
	p.PriceLabel = FormatRub(p.PriceKopecks)
}

func (p Package) Validate() error {
	switch {
	case p.Title == "" || utf8.RuneCountInString(p.Title) > 60:
		return invalid("Название пакета: от 1 до 60 символов")
	case utf8.RuneCountInString(p.Description) > 140:
		return invalid("Описание пакета: до 140 символов")
	case utf8.RuneCountInString(p.Badge) > 24:
		return invalid("Бейдж: до 24 символов")
	case p.Generations < 1 || p.Generations > 1000:
		return invalid("Количество песен: от 1 до 1000")
	case p.PriceKopecks < 100 || p.PriceKopecks > 10_000_000:
		return invalid("Цена: от 1 до 100 000 ₽")
	}
	return nil
}

// FormatRub renders kopecks as "25 ₽" or "24,90 ₽".
func FormatRub(kopecks int) string {
	rub, kop := kopecks/100, kopecks%100
	whole := groupThousands(rub)
	if kop == 0 {
		return whole + " ₽"
	}
	return fmt.Sprintf("%s,%02d ₽", whole, kop)
}

func groupThousands(n int) string {
	s := fmt.Sprint(n)
	if len(s) <= 4 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

type Source string

const (
	SourceFree Source = "free"
	SourcePaid Source = "paid"
)

type Balance struct {
	FreeDailyLimit int       `json:"free_daily_limit"`
	FreeUsedToday  int       `json:"free_used_today"`
	FreeLeftToday  int       `json:"free_left_today"`
	PaidCredits    int       `json:"paid_credits"`
	TotalAvailable int       `json:"total_available"`
	ResetsAt       time.Time `json:"resets_at"`
	Packages       []Package `json:"packages"`
}

type PurchaseStatus string

const (
	PurchasePending   PurchaseStatus = "pending"
	PurchaseSucceeded PurchaseStatus = "succeeded"
	PurchaseCanceled  PurchaseStatus = "canceled"
)

type Purchase struct {
	ID                string         `json:"id"`
	UserID            string         `json:"user_id"`
	PackageID         string         `json:"package_id"`
	Title             string         `json:"title"`
	Generations       int            `json:"generations"`
	AmountKopecks     int            `json:"amount_kopecks"`
	AmountLabel       string         `json:"amount_label"`
	Status            PurchaseStatus `json:"status"`
	Provider          string         `json:"provider"`
	ProviderPaymentID string         `json:"-"`
	ConfirmationURL   string         `json:"confirmation_url,omitempty"`
	IsTest            bool           `json:"is_test"`
	CreatedAt         time.Time      `json:"created_at"`
	PaidAt            *time.Time     `json:"paid_at,omitempty"`

	// Filled when the provider confirms the payment.
	OperationID     string `json:"operation_id,omitempty"`
	PaidKopecks     *int   `json:"paid_kopecks,omitempty"`     // charged from the buyer
	ReceivedKopecks *int   `json:"received_kopecks,omitempty"` // reached our wallet, after commission
	ConfirmedBy     string `json:"confirmed_by,omitempty"`     // see Confirmed* constants
}

// How a payment was confirmed.
const (
	ConfirmedByNotification = "notification" // signed YooMoney HTTP notification
	ConfirmedByHistory      = "history"      // found in the wallet's operation history
	ConfirmedByProvider     = "provider"     // YooKassa payment status
)

// Confirmation is the proof attached to a purchase when it is credited.
type Confirmation struct {
	By              string
	OperationID     string
	PaidKopecks     int // 0 when unknown
	ReceivedKopecks int // 0 when unknown
}

// PaymentEvent is one line of the payment journal shown on the admin "Проверка" page:
// every notification, automatic check and wallet change, with what came of it.
type PaymentEvent struct {
	ID            int64     `json:"id"`
	Provider      string    `json:"provider"`
	Kind          string    `json:"kind"`
	Result        string    `json:"result"`
	PurchaseID    string    `json:"purchase_id,omitempty"`
	OperationID   string    `json:"operation_id,omitempty"`
	AmountKopecks *int      `json:"amount_kopecks,omitempty"`
	Message       string    `json:"message"`
	CreatedAt     time.Time `json:"created_at"`
}

// Payment event kinds and results.
const (
	EventNotification     = "notification"
	EventStatusCheck      = "status_check" // the app or the return page asked for the status
	EventTestNotification = "test_notification"
	EventBadSignature     = "bad_signature"
	EventAutoCheck        = "auto_check"
	EventManualCheck      = "manual_check"
	EventWallet           = "wallet"

	ResultCredited = "credited"
	ResultIgnored  = "ignored"
	ResultRejected = "rejected"
	ResultPending  = "pending"
	ResultOK       = "ok"
	ResultError    = "error"
)

// ValidationError carries a message safe to show to people.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(msg string) error { return &ValidationError{Message: msg} }

var (
	ErrNotFound        = errors.New("not found")
	ErrQuotaExceeded   = errors.New("quota exceeded")
	ErrPackageInactive = errors.New("package inactive")
	ErrPaymentsOff     = errors.New("payments unavailable")
	// ErrOperationUsed means a provider operation already paid for another purchase.
	ErrOperationUsed = errors.New("operation already used")
)
