package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// YooMoney accepts payments into a personal YooMoney wallet (Wallet API for individuals,
// https://yoomoney.ru/docs/wallet).
//
// How money moves — the app never sends money anywhere:
//  1. Acceptance. The buyer opens our payment page, which posts the hosted YooMoney form
//     (https://yoomoney.ru/quickpay/confirm) with our wallet as the receiver and the
//     purchase id as the label. The buyer pays by card or from their wallet.
//  2. Verification, instantly. YooMoney sends an HTTP notification about the incoming
//     transfer, signed with the wallet's notification secret (sha1_hash, or sign —
//     HMAC-SHA256 — on newer notifications). A valid one for the label confirms the purchase.
//  3. Verification, as a safety net. The wallet's operation history (type=deposition) is
//     searched by label: on request and by a periodic check that catches lost notifications.
//     That needs an OAuth token with the read-only scopes "account-info operation-history";
//     the app never asks for "payment" scopes.
type YooMoney struct {
	credentials func(ctx context.Context) (YooMoneyCredentials, error)
	payPageBase string
	baseURL     string
	client      *http.Client
}

// YooMoneyCredentials can change at runtime (the admin connects the wallet from the panel).
type YooMoneyCredentials struct {
	Wallet      string // 4100…, the receiver
	AccessToken string // read-only token for operation history, optional
}

var (
	// ErrYooMoneyNotConnected means there is no wallet to receive money yet.
	ErrYooMoneyNotConnected = errors.New("yoomoney wallet is not connected")
	// ErrYooMoneyToken means YooMoney rejected the token (revoked, expired or missing scope).
	ErrYooMoneyToken = errors.New("yoomoney token rejected")
)

// YooMoneyScope is everything the app asks for: the wallet number and incoming operations.
const YooMoneyScope = "account-info operation-history"

// YooMoneyNotificationSettingsURL is where the wallet owner turns HTTP notifications on.
const YooMoneyNotificationSettingsURL = "https://yoomoney.ru/transfer/myservices/http-notification"

func NewYooMoney(publicBaseURL string, credentials func(ctx context.Context) (YooMoneyCredentials, error)) *YooMoney {
	return &YooMoney{
		credentials: credentials,
		payPageBase: strings.TrimRight(publicBaseURL, "/"),
		baseURL:     "https://yoomoney.ru",
		client:      &http.Client{Timeout: 20 * time.Second},
	}
}

func (y *YooMoney) Name() string { return "yoomoney" }

// Create sends the buyer to our own payment page, which hosts the YooMoney form.
// The purchase id is the payment id: it travels as the form label.
func (y *YooMoney) Create(ctx context.Context, req CreateRequest) (CreateResult, error) {
	creds, err := y.credentials(ctx)
	if err != nil {
		return CreateResult{}, err
	}
	if creds.Wallet == "" {
		return CreateResult{}, ErrYooMoneyNotConnected
	}
	return CreateResult{
		PaymentID:       req.PurchaseID,
		ConfirmationURL: y.payPageBase + "/v1/billing/pay/" + url.PathEscape(req.PurchaseID),
	}, nil
}

// Get looks for the incoming transfer labelled with the purchase id in the operation history.
// Without a token the status stays pending and the notification decides.
func (y *YooMoney) Get(ctx context.Context, paymentID string) (Payment, error) {
	creds, err := y.credentials(ctx)
	if err != nil {
		return Payment{}, err
	}
	pending := Payment{ID: paymentID, PurchaseID: paymentID, Status: StatusPending}
	if creds.AccessToken == "" {
		return pending, nil
	}
	ops, _, err := y.history(ctx, creds.AccessToken, url.Values{
		"type":    {"deposition"},
		"label":   {paymentID},
		"records": {"30"},
	})
	if err != nil {
		return Payment{}, err
	}
	if op, ok := SettledDeposit(ops, paymentID); ok {
		return Payment{
			ID:            paymentID,
			PurchaseID:    paymentID,
			OperationID:   op.OperationID,
			Status:        StatusSucceeded,
			AmountKopecks: op.AmountKopecks,
			// History shows what reached the wallet, after YooMoney's commission.
			AmountIsNet: true,
		}, nil
	}
	return pending, nil
}

// YooMoneyOperation is one entry of the wallet's operation history.
type YooMoneyOperation struct {
	OperationID   string    `json:"operation_id"`
	Status        string    `json:"status"` // success | refused | in_progress
	Datetime      time.Time `json:"datetime"`
	Title         string    `json:"title"`
	Direction     string    `json:"direction"` // in | out
	AmountKopecks int       `json:"amount_kopecks"`
	Label         string    `json:"label"`
	Type          string    `json:"type"`
}

// SettledDeposit picks the successful incoming transfer with the label, if there is one.
func SettledDeposit(ops []YooMoneyOperation, label string) (YooMoneyOperation, bool) {
	for _, op := range ops {
		if op.Label == label && op.Direction == "in" && op.Status == "success" {
			return op, true
		}
	}
	return YooMoneyOperation{}, false
}

// Deposits lists incoming operations since the given moment, following pages up to maxPages.
func (y *YooMoney) Deposits(ctx context.Context, token string, since time.Time, maxPages int) ([]YooMoneyOperation, error) {
	form := url.Values{
		"type":    {"deposition"},
		"from":    {since.UTC().Format(time.RFC3339)},
		"records": {"100"},
	}
	var all []YooMoneyOperation
	for page := 0; page < maxPages; page++ {
		ops, next, err := y.history(ctx, token, form)
		if err != nil {
			return all, err
		}
		all = append(all, ops...)
		if next == "" {
			break
		}
		form.Set("start_record", next)
	}
	return all, nil
}

func (y *YooMoney) history(ctx context.Context, token string, form url.Values) ([]YooMoneyOperation, string, error) {
	var resp struct {
		Error      string `json:"error"`
		NextRecord string `json:"next_record"`
		Operations []struct {
			OperationID string      `json:"operation_id"`
			Status      string      `json:"status"`
			Datetime    string      `json:"datetime"`
			Title       string      `json:"title"`
			Direction   string      `json:"direction"`
			Amount      json.Number `json:"amount"`
			Label       string      `json:"label"`
			Type        string      `json:"type"`
		} `json:"operations"`
	}
	if err := y.api(ctx, token, "/api/operation-history", form, &resp); err != nil {
		return nil, "", err
	}
	if resp.Error != "" {
		return nil, "", fmt.Errorf("yoomoney operation-history: %s", resp.Error)
	}
	ops := make([]YooMoneyOperation, 0, len(resp.Operations))
	for _, o := range resp.Operations {
		at, _ := time.Parse(time.RFC3339, o.Datetime)
		ops = append(ops, YooMoneyOperation{
			OperationID:   o.OperationID,
			Status:        o.Status,
			Datetime:      at,
			Title:         o.Title,
			Direction:     o.Direction,
			AmountKopecks: toKopecks(string(o.Amount)),
			Label:         o.Label,
			Type:          o.Type,
		})
	}
	return ops, resp.NextRecord, nil
}

// YooMoneyAccount is what account-info tells about the connected wallet.
type YooMoneyAccount struct {
	Number         string `json:"number"`
	BalanceKopecks int    `json:"balance_kopecks"`
	Status         string `json:"status"` // anonymous | named | identified
	Type           string `json:"type"`   // personal | professional
}

// AccountInfo reads the wallet behind a token.
func (y *YooMoney) AccountInfo(ctx context.Context, token string) (YooMoneyAccount, error) {
	var info struct {
		Account       string      `json:"account"`
		Balance       json.Number `json:"balance"`
		AccountStatus string      `json:"account_status"`
		AccountType   string      `json:"account_type"`
		Error         string      `json:"error"`
	}
	if err := y.api(ctx, token, "/api/account-info", url.Values{}, &info); err != nil {
		return YooMoneyAccount{}, err
	}
	if info.Error != "" || info.Account == "" {
		return YooMoneyAccount{}, fmt.Errorf("yoomoney account-info: %s", info.Error)
	}
	return YooMoneyAccount{
		Number:         info.Account,
		BalanceKopecks: toKopecks(string(info.Balance)),
		Status:         info.AccountStatus,
		Type:           info.AccountType,
	}, nil
}

// Revoke cancels a token, so a disconnected wallet can't be read any more.
func (y *YooMoney) Revoke(ctx context.Context, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, y.baseURL+"/api/revoke", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := y.client.Do(req)
	if err != nil {
		return fmt.Errorf("yoomoney revoke: %w", err)
	}
	defer resp.Body.Close()
	// 401 means the token is already gone, which is what we wanted.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("yoomoney revoke: status %d", resp.StatusCode)
	}
	return nil
}

func (y *YooMoney) api(ctx context.Context, token, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, y.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := y.client.Do(req)
	if err != nil {
		return fmt.Errorf("yoomoney %s: %w", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: invalid_token", ErrYooMoneyToken)
	case resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: insufficient_scope for %s", ErrYooMoneyToken, path)
	case resp.StatusCode >= 300:
		return fmt.Errorf("yoomoney %s: status %d: %s", path, resp.StatusCode, truncate(raw, 200))
	}
	return json.Unmarshal(raw, out)
}

// HostedForm is a form the browser posts to YooMoney.
type HostedForm struct {
	Action string            `json:"action"`
	Fields map[string]string `json:"fields"`
}

// NewQuickPayForm builds the payment form for one purchase. The page adds paymentType:
// "AC" (bank card) or "PC" (YooMoney wallet). sum is what the buyer pays; YooMoney's
// commission is taken from what reaches the wallet.
func NewQuickPayForm(wallet string, amountKopecks int, label, target, successURL string) HostedForm {
	return HostedForm{
		Action: "https://yoomoney.ru/quickpay/confirm",
		Fields: map[string]string{
			"receiver":      wallet,
			"quickpay-form": "button",
			"targets":       target,
			"sum":           fmt.Sprintf("%d.%02d", amountKopecks/100, amountKopecks%100),
			"label":         label,
			"successURL":    successURL,
		},
	}
}

// YooMoneyNotification is an incoming-transfer notification (Wallet API, section 4).
type YooMoneyNotification struct {
	Type          string // p2p-incoming | card-incoming
	OperationID   string
	Label         string
	Currency      string
	AmountKopecks int // credited to the wallet
	PaidKopecks   int // debited from the buyer (withdraw_amount), 0 when not sent
	Test          bool
	// Pending: protected by a code or held until the wallet is verified, not credited yet.
	Pending bool
}

// ErrBadSignature means the notification was not signed with our secret.
var ErrBadSignature = errors.New("yoomoney notification: bad signature")

// ParseYooMoneyNotification verifies the notification with the secret from the wallet's
// notification settings. Both signatures YooMoney uses are accepted:
//   - sign: HMAC-SHA256 of all other parameters sorted by name, values URL-encoded
//     (RFC 3986), joined as key=value with &;
//   - sha1_hash: SHA-1 of notification_type&operation_id&amount&currency&datetime&sender&codepro&secret&label.
func ParseYooMoneyNotification(form url.Values, secret string) (YooMoneyNotification, error) {
	if secret == "" || !(validHMACSign(form, secret) || validSHA1Hash(form, secret)) {
		return YooMoneyNotification{}, ErrBadSignature
	}
	return YooMoneyNotification{
		Type:          form.Get("notification_type"),
		OperationID:   form.Get("operation_id"),
		Label:         form.Get("label"),
		Currency:      form.Get("currency"),
		AmountKopecks: toKopecks(form.Get("amount")),
		PaidKopecks:   toKopecks(form.Get("withdraw_amount")),
		Test:          form.Get("test_notification") == "true",
		Pending:       form.Get("codepro") == "true" || form.Get("unaccepted") == "true",
	}, nil
}

func validSHA1Hash(form url.Values, secret string) bool {
	got := strings.ToLower(form.Get("sha1_hash"))
	if got == "" {
		return false
	}
	parts := []string{
		form.Get("notification_type"), form.Get("operation_id"), form.Get("amount"), form.Get("currency"),
		form.Get("datetime"), form.Get("sender"), form.Get("codepro"), secret, form.Get("label"),
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "&")))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(got)) == 1
}

func validHMACSign(form url.Values, secret string) bool {
	got := strings.TrimSpace(form.Get("sign"))
	if got == "" {
		return false
	}
	keys := make([]string, 0, len(form))
	for k := range form {
		if k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+escapeRFC3986(form.Get(k)))
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(pairs, "&")))
	expected := mac.Sum(nil)

	// The encoding of sign isn't pinned down: accept hex and base64.
	for _, decode := range []func(string) ([]byte, error){
		hex.DecodeString, base64.StdEncoding.DecodeString, base64.URLEncoding.DecodeString, base64.RawURLEncoding.DecodeString,
	} {
		if b, err := decode(got); err == nil && hmac.Equal(b, expected) {
			return true
		}
	}
	return false
}

// escapeRFC3986 percent-encodes everything except unreserved characters (A-Z a-z 0-9 - . _ ~).
func escapeRFC3986(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&15])
	}
	return b.String()
}

// YooMoneyAuthorize is the OAuth request where the owner grants read-only wallet access.
// YooMoney recommends POSTing it from the browser; URL is the same request as a link.
func YooMoneyAuthorize(clientID, redirectURI, state string) (HostedForm, string) {
	fields := map[string]string{
		"client_id":     clientID,
		"response_type": "code",
		"redirect_uri":  redirectURI,
		"scope":         YooMoneyScope,
		"state":         state,
	}
	q := url.Values{}
	for k, v := range fields {
		q.Set(k, v)
	}
	return HostedForm{Action: "https://yoomoney.ru/oauth/authorize", Fields: fields},
		"https://yoomoney.ru/oauth/authorize?" + q.Encode()
}

// YooMoneyExchangeCode trades a one-time authorization code for a token (valid 3 years).
func YooMoneyExchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI string) (string, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {clientID},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirectURI},
		"client_secret": {clientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://yoomoney.ru/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("yoomoney oauth: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var result struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("yoomoney oauth: status %d: %s", resp.StatusCode, truncate(raw, 200))
	}
	if result.Error != "" || result.AccessToken == "" {
		return "", fmt.Errorf("yoomoney oauth: %s", result.Error)
	}
	return result.AccessToken, nil
}

func toKopecks(value string) int {
	f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0
	}
	return int(math.Round(f * 100))
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n]) + "…"
	}
	return string(b)
}
