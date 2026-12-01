package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
)

// Example from https://yoomoney.ru/docs/payment-buttons/using-api/notifications.
func docNotification() url.Values {
	return url.Values{
		"notification_type": {"p2p-incoming"},
		"operation_id":      {"1234567"},
		"amount":            {"300.00"},
		"withdraw_amount":   {"309.27"},
		"currency":          {"643"},
		"datetime":          {"2011-07-01T09:00:00.000+04:00"},
		"sender":            {"41001XXXXXXXX"},
		"codepro":           {"false"},
		"label":             {"YM.label.12345"},
		"sha1_hash":         {"a2ee4a9195f4a90e893cff4f62eeba0b662321f9"},
	}
}

func TestParseYooMoneyNotification(t *testing.T) {
	n, err := ParseYooMoneyNotification(docNotification(), "01234567890ABCDEF01234567890")
	if err != nil {
		t.Fatalf("valid notification rejected: %v", err)
	}
	if n.Label != "YM.label.12345" || n.AmountKopecks != 30000 || n.PaidKopecks != 30927 || n.Pending {
		t.Fatalf("unexpected parse result: %+v", n)
	}
}

func TestParseYooMoneyNotificationRejectsForgery(t *testing.T) {
	forged := docNotification()
	forged.Set("label", "someone-elses-purchase")
	if _, err := ParseYooMoneyNotification(forged, "01234567890ABCDEF01234567890"); err != ErrBadSignature {
		t.Fatalf("forged label accepted: %v", err)
	}
	if _, err := ParseYooMoneyNotification(docNotification(), ""); err != ErrBadSignature {
		t.Fatalf("notification accepted without a secret: %v", err)
	}
}

func TestProtectedTransferIsPending(t *testing.T) {
	form := docNotification()
	form.Set("unaccepted", "true")
	n, err := ParseYooMoneyNotification(form, "01234567890ABCDEF01234567890")
	if err != nil || !n.Pending {
		t.Fatalf("held transfer must stay pending: %+v %v", n, err)
	}
}

func signHMAC(form url.Values, secret string) string {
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
	return hex.EncodeToString(mac.Sum(nil))
}

func TestHMACSignedNotification(t *testing.T) {
	const secret = "s3cr3t"
	form := url.Values{
		"notification_type": {"card-incoming"},
		"operation_id":      {"904035776918098009"},
		"amount":            {"24.25"},
		"withdraw_amount":   {"25.00"},
		"currency":          {"643"},
		"datetime":          {"2026-09-17T10:00:00Z"},
		"sender":            {""},
		"codepro":           {"false"},
		"label":             {"01920000-0000-7000-8000-000000000001"},
		"lastname":          {"Иванов Пётр"},
	}
	form.Set("sign", signHMAC(form, secret))

	n, err := ParseYooMoneyNotification(form, secret)
	if err != nil {
		t.Fatalf("valid HMAC notification rejected: %v", err)
	}
	if n.PaidKopecks != 2500 || n.AmountKopecks != 2425 || n.Type != "card-incoming" {
		t.Fatalf("unexpected parse result: %+v", n)
	}

	form.Set("amount", "2425.00")
	if _, err := ParseYooMoneyNotification(form, secret); err != ErrBadSignature {
		t.Fatalf("tampered amount accepted: %v", err)
	}
}

func TestTestNotificationFlag(t *testing.T) {
	form := docNotification()
	form.Set("test_notification", "true")
	n, err := ParseYooMoneyNotification(form, "01234567890ABCDEF01234567890")
	if err != nil || !n.Test {
		t.Fatalf("test notification not recognised: %+v %v", n, err)
	}
}

func TestEscapeRFC3986(t *testing.T) {
	if got := escapeRFC3986("a b+c~d/е"); got != "a%20b%2Bc~d%2F%D0%B5" {
		t.Fatalf("escape: %s", got)
	}
}

func TestHistoryFindsLabelledDeposit(t *testing.T) {
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/operation-history" || r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		gotForm = r.PostForm
		_, _ = w.Write([]byte(`{"operations":[
			{"operation_id":"1","status":"refused","direction":"in","amount":25.00,"label":"p1","datetime":"2026-09-17T10:00:00Z"},
			{"operation_id":"2","status":"success","direction":"in","amount":24.25,"label":"p1","datetime":"2026-09-17T10:01:00Z"}
		]}`))
	}))
	defer srv.Close()

	y := NewYooMoney("https://example.test", func(context.Context) (YooMoneyCredentials, error) {
		return YooMoneyCredentials{Wallet: "4100", AccessToken: "tok"}, nil
	})
	y.baseURL = srv.URL

	p, err := y.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != StatusSucceeded || p.OperationID != "2" || p.AmountKopecks != 2425 || !p.AmountIsNet {
		t.Fatalf("unexpected payment: %+v", p)
	}
	if gotForm.Get("type") != "deposition" || gotForm.Get("label") != "p1" {
		t.Fatalf("unexpected query: %v", gotForm)
	}

	y.credentials = func(context.Context) (YooMoneyCredentials, error) {
		return YooMoneyCredentials{Wallet: "4100", AccessToken: "revoked"}, nil
	}
	if _, err := y.Get(context.Background(), "p1"); !errors.Is(err, ErrYooMoneyToken) {
		t.Fatalf("rejected token must surface as ErrYooMoneyToken: %v", err)
	}
}
