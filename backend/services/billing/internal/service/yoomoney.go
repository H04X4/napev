package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"napev/pkg/id"
	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
)

const (
	// AutoCheckEvery is how often the operation history is searched for unconfirmed payments.
	AutoCheckEvery = time.Minute
	// purchaseTTL is how long a payment page stays valid; later payments are still credited.
	purchaseTTL = 24 * time.Hour
)

// --- status for the admin panel ----------------------------------------------

// ProviderStatus is shown on the admin "Проверка" page.
type ProviderStatus struct {
	Provider string          `json:"provider"`
	Ready    bool            `json:"ready"`
	Message  string          `json:"message"`
	YooMoney *YooMoneyStatus `json:"yoomoney,omitempty"`
}

// YooMoneyStatus walks through the three parts of the setup: the wallet that receives
// money, HTTP notifications for instant confirmation, and history access for the safety net.
type YooMoneyStatus struct {
	Keys          YooMoneyKeysStatus `json:"keys"`
	AppConfigured bool               `json:"app_configured"` // client_id and client_secret for OAuth
	RedirectURI   string             `json:"redirect_uri"`
	Scope         string             `json:"scope"`

	Wallet        string                   `json:"wallet,omitempty"`
	HistoryAccess bool                     `json:"history_access"`
	Account       *payment.YooMoneyAccount `json:"account,omitempty"`
	AccountError  string                   `json:"account_error,omitempty"`

	NotificationURL         string     `json:"notification_url"`
	NotificationSettingsURL string     `json:"notification_settings_url"`
	NotificationSecretSet   bool       `json:"notification_secret_set"`
	LastNotificationAt      *time.Time `json:"last_notification_at,omitempty"`
	LastTestNotificationAt  *time.Time `json:"last_test_notification_at,omitempty"`
	LastBadSignatureAt      *time.Time `json:"last_bad_signature_at,omitempty"`

	AutoCheckEverySec  int        `json:"auto_check_every_sec"`
	LastAutoCheckAt    *time.Time `json:"last_auto_check_at,omitempty"`
	LastAutoCheckError string     `json:"last_auto_check_error,omitempty"`
	PendingPurchases   int        `json:"pending_purchases"`
}

func (s *Service) ProviderStatus(ctx context.Context) (ProviderStatus, error) {
	st := ProviderStatus{Provider: s.ProviderName()}
	switch st.Provider {
	case "yookassa":
		st.Ready = true
		st.Message = "ЮKassa: платежи подтверждаются вебхуком /v1/billing/webhooks/yookassa."
		return st, nil
	case "yoomoney":
	default:
		st.Message = "Оплата выключена (PAYMENT_PROVIDER не задан)."
		return st, nil
	}

	ym, err := s.yooMoneyStatus(ctx)
	if err != nil {
		return st, err
	}
	st.YooMoney = &ym
	instant := ym.NotificationSecretSet
	history := ym.HistoryAccess && ym.AccountError == ""
	switch {
	case ym.Wallet == "":
		st.Message = "Кошелёк не подключён — оплаты не принимаются."
	case !instant && !history:
		st.Message = "Кошелёк подключён, но подтверждать оплату нечем: задайте секрет уведомлений или восстановите доступ к истории."
	case !instant:
		st.Ready = true
		st.Message = "Оплаты принимаются и подтверждаются автопроверкой истории (до минуты). Задайте секрет уведомлений — будет мгновенно."
	case !history:
		st.Ready = true
		st.Message = "Оплаты подтверждаются мгновенно по уведомлениям. Подключите доступ к истории — это страховка на случай потерянного уведомления."
	default:
		st.Ready = true
		st.Message = "Всё настроено: мгновенное подтверждение по уведомлениям и автопроверка истории раз в минуту."
	}
	return st, nil
}

func (s *Service) yooMoneyStatus(ctx context.Context) (YooMoneyStatus, error) {
	keys, err := s.yooMoneyKeys(ctx)
	if err != nil {
		return YooMoneyStatus{}, err
	}
	st := YooMoneyStatus{
		Keys:                    keys.status(),
		AppConfigured:           keys.ClientID.Value != "" && keys.ClientSecret.Value != "",
		RedirectURI:             s.yooMoneyRedirectURI(),
		Scope:                   payment.YooMoneyScope,
		Wallet:                  keys.Wallet.Value,
		HistoryAccess:           keys.AccessToken.Value != "",
		NotificationURL:         s.publicBaseURL + "/v1/billing/webhooks/yoomoney",
		NotificationSettingsURL: payment.YooMoneyNotificationSettingsURL,
		NotificationSecretSet:   keys.NotificationSecret.Value != "",
		AutoCheckEverySec:       int(AutoCheckEvery / time.Second),
	}

	for kind, dst := range map[string]**time.Time{
		domain.EventNotification:     &st.LastNotificationAt,
		domain.EventTestNotification: &st.LastTestNotificationAt,
		domain.EventBadSignature:     &st.LastBadSignatureAt,
	} {
		if *dst, err = s.repo.LastPaymentEvent(ctx, kind); err != nil {
			return st, err
		}
	}
	pending, err := s.repo.PendingPurchases(ctx, "yoomoney", s.now().Add(-purchaseTTL))
	if err != nil {
		return st, err
	}
	st.PendingPurchases = len(pending)
	st.LastAutoCheckAt, st.LastAutoCheckError = s.autoCheck.get()

	// A live call proves the token still works and shows the wallet's state.
	if st.HistoryAccess && s.ym != nil {
		callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		account, err := s.ym.AccountInfo(callCtx, keys.AccessToken.Value)
		if err != nil {
			st.AccountError = yooMoneyErrorText(err)
		} else {
			st.Account = &account
		}
	}
	return st, nil
}

func yooMoneyErrorText(err error) string {
	switch {
	case errors.Is(err, payment.ErrYooMoneyToken):
		return "ЮMoney не принимает токен — вставьте новый или подключите кошелёк заново"
	case errors.Is(err, context.DeadlineExceeded):
		return "ЮMoney не ответил вовремя"
	default:
		return "ЮMoney недоступен: " + err.Error()
	}
}

// --- connecting the wallet ----------------------------------------------------

// ConnectRequest is the OAuth request the admin's browser sends to YooMoney.
type ConnectRequest struct {
	URL string `json:"url"`
	payment.HostedForm
}

// StartYooMoneyConnect prepares the OAuth request for read-only wallet access.
func (s *Service) StartYooMoneyConnect(ctx context.Context) (ConnectRequest, error) {
	keys, err := s.yooMoneyKeys(ctx)
	if err != nil {
		return ConnectRequest{}, err
	}
	if keys.ClientID.Value == "" || keys.ClientSecret.Value == "" {
		return ConnectRequest{}, validation("Сначала вставьте client_id и client_secret приложения ЮMoney и сохраните")
	}
	form, link := payment.YooMoneyAuthorize(keys.ClientID.Value, s.yooMoneyRedirectURI(), s.oauthStates.issue())
	return ConnectRequest{URL: link, HostedForm: form}, nil
}

func (s *Service) yooMoneyRedirectURI() string {
	return s.publicBaseURL + "/v1/billing/yoomoney/callback"
}

var ErrOAuthState = errors.New("oauth state invalid")

// FinishYooMoneyConnect exchanges the code, reads the wallet number and stores both.
// The callback is only accepted for a connection the admin started in the last minutes,
// and never for a wallet other than the one already set in the panel.
func (s *Service) FinishYooMoneyConnect(ctx context.Context, code, state string) (string, error) {
	if !s.oauthStates.consume(state) {
		return "", ErrOAuthState
	}
	if code == "" {
		return "", errors.New("yoomoney callback without code")
	}
	keys, err := s.yooMoneyKeys(ctx)
	if err != nil {
		return "", err
	}
	token, err := payment.YooMoneyExchangeCode(ctx, keys.ClientID.Value, keys.ClientSecret.Value, code, s.yooMoneyRedirectURI())
	if err != nil {
		return "", err
	}
	ym := s.ym
	if ym == nil {
		ym = payment.NewYooMoney(s.publicBaseURL, nil)
	}
	account, err := ym.AccountInfo(ctx, token)
	if err != nil {
		return "", err
	}
	if keys.Wallet.Value != "" && account.Number != keys.Wallet.Value {
		_ = ym.Revoke(ctx, token)
		return "", validation(fmt.Sprintf("Вы вошли в кошелёк %s, а в настройках указан %s. Войдите в нужный кошелёк или исправьте номер в админке.",
			account.Number, keys.Wallet.Value))
	}
	sealed := s.sealer.seal(token)
	if err := s.repo.SaveYooMoneyKeys(ctx, domain.YooMoneyKeysUpdate{Wallet: &account.Number, AccessToken: &sealed}); err != nil {
		return "", err
	}
	s.log.Info("yoomoney wallet connected", "wallet", account.Number)
	s.journal(ctx, domain.PaymentEvent{
		Provider: "yoomoney", Kind: domain.EventWallet, Result: domain.ResultOK,
		Message: "Кошелёк " + account.Number + " подключён: доступ к номеру и истории входящих переводов",
	})
	return account.Number, nil
}

// DisconnectYooMoney revokes the history token entered in the panel. The wallet number
// stays, so payments keep coming and are confirmed by notifications.
func (s *Service) DisconnectYooMoney(ctx context.Context) error {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return err
	}
	if token, _ := s.sealer.open(settings.YooMoneyAccessToken); token != "" {
		ym := s.ym
		if ym == nil {
			ym = payment.NewYooMoney(s.publicBaseURL, nil)
		}
		if err := ym.Revoke(ctx, token); err != nil {
			s.log.Warn("yoomoney revoke", "err", err)
		}
	}
	empty := ""
	if err := s.repo.SaveYooMoneyKeys(ctx, domain.YooMoneyKeysUpdate{AccessToken: &empty}); err != nil {
		return err
	}
	s.journal(ctx, domain.PaymentEvent{
		Provider: "yoomoney", Kind: domain.EventWallet, Result: domain.ResultOK,
		Message: "Доступ к истории операций отозван, токен удалён",
	})
	return nil
}

// --- acceptance -------------------------------------------------------------

// YooMoneyPayForm returns the hosted form for a YooMoney purchase.
func (s *Service) YooMoneyPayForm(ctx context.Context, purchaseID string) (domain.Purchase, payment.HostedForm, error) {
	p, err := s.repo.Purchase(ctx, purchaseID)
	if err != nil {
		return p, payment.HostedForm{}, err
	}
	if p.Provider != "yoomoney" {
		return p, payment.HostedForm{}, domain.ErrNotFound
	}
	creds, err := s.YooMoneyCredentials(ctx)
	if err != nil {
		return p, payment.HostedForm{}, err
	}
	if creds.Wallet == "" {
		return p, payment.HostedForm{}, domain.ErrPaymentsOff
	}
	successURL := s.publicBaseURL + "/v1/billing/return?purchase_id=" + url.QueryEscape(p.ID)
	form := payment.NewQuickPayForm(creds.Wallet, p.AmountKopecks, p.ID, "Напев: "+p.Title, successURL)
	return p, form, nil
}

// --- verification: notifications --------------------------------------------

// HandleYooMoneyNotification credits a purchase from a signed incoming-transfer notification.
// Only ErrBadSignature and temporary failures are returned: YooMoney retries those.
func (s *Service) HandleYooMoneyNotification(ctx context.Context, form url.Values) error {
	if s.ym == nil {
		return nil
	}
	keys, err := s.yooMoneyKeys(ctx)
	if err != nil {
		return err
	}
	secret := keys.NotificationSecret.Value
	ev := domain.PaymentEvent{
		Provider:    "yoomoney",
		Kind:        domain.EventNotification,
		OperationID: form.Get("operation_id"),
	}
	if label := form.Get("label"); id.Valid(label) {
		ev.PurchaseID = label
	}

	if secret == "" {
		// Without the secret the notification proves nothing; it's only a hint to check the
		// history for a purchase we know, so random posts don't reach the journal.
		if ev.PurchaseID == "" {
			return nil
		}
		if _, err := s.repo.PurchaseByPayment(ctx, "yoomoney", ev.PurchaseID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			return err
		}
		ev.Result = domain.ResultPending
		ev.Message = "Уведомление без проверки подписи (секрет не задан) — ищем перевод в истории операций"
		s.journal(ctx, ev)
		_, err := s.syncPayment(ctx, ev.PurchaseID, domain.EventNotification)
		return err
	}

	n, err := payment.ParseYooMoneyNotification(form, secret)
	if err != nil {
		ev.Kind, ev.Result = domain.EventBadSignature, domain.ResultRejected
		ev.Message = "Подпись не сошлась — уведомление отклонено. Проверьте, что секрет совпадает с настройками ЮMoney"
		s.journal(ctx, ev)
		return err
	}
	ev.AmountKopecks = intPtr(n.PaidKopecks)
	if n.Test {
		ev.Kind, ev.Result = domain.EventTestNotification, domain.ResultOK
		ev.Message = "Тестовое уведомление из настроек ЮMoney: адрес доступен, подпись верна"
		s.journal(ctx, ev)
		return nil
	}

	reject := func(result, msg string) error {
		ev.Result, ev.Message = result, msg
		s.journal(ctx, ev)
		return nil
	}
	switch {
	case n.Currency != "" && n.Currency != "643":
		return reject(domain.ResultIgnored, "Перевод не в рублях")
	case n.Label == "":
		return reject(domain.ResultIgnored, "Перевод без метки — пришёл не со страницы оплаты Напева")
	case n.Pending:
		return reject(domain.ResultPending, "Перевод ещё не зачислен на кошелёк (защищён кодом или заморожен) — зачислим после проведения")
	}

	p, err := s.repo.PurchaseByPayment(ctx, "yoomoney", n.Label)
	if errors.Is(err, domain.ErrNotFound) {
		ev.PurchaseID = ""
		return reject(domain.ResultIgnored, "Метка "+n.Label+" не совпадает ни с одной покупкой")
	}
	if err != nil {
		return err
	}
	ev.PurchaseID = p.ID

	// withdraw_amount is what the buyer paid and must cover the price; amount is what
	// reached the wallet after commission.
	paid, net := n.PaidKopecks, false
	if paid == 0 {
		paid, net = n.AmountKopecks, true
	}
	if !amountCovers(paid, p.AmountKopecks, net) {
		return reject(domain.ResultRejected, underpaidMessage(paid, p.AmountKopecks, net))
	}
	_, _, err = s.credit(ctx, p.ID, domain.Confirmation{
		By:              domain.ConfirmedByNotification,
		OperationID:     n.OperationID,
		PaidKopecks:     n.PaidKopecks,
		ReceivedKopecks: n.AmountKopecks,
	}, &ev)
	return err
}

// --- verification: operation history ---------------------------------------

// SyncResult is what one pass over the operation history found.
type SyncResult struct {
	Checked  int    `json:"checked"`
	Credited int    `json:"credited"`
	Expired  int64  `json:"expired"`
	Message  string `json:"message"`
}

// RunYooMoneyAutoCheck searches the operation history every minute, so a paid purchase
// is credited even when its notification is lost, and expires abandoned payment pages.
func (s *Service) RunYooMoneyAutoCheck(ctx context.Context) {
	if s.ym == nil {
		return
	}
	ticker := time.NewTicker(AutoCheckEvery)
	defer ticker.Stop()
	for {
		if _, err := s.SyncYooMoney(ctx, domain.EventAutoCheck); err != nil && ctx.Err() == nil {
			s.log.Warn("yoomoney auto check", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// SyncYooMoney matches pending purchases against incoming transfers in one history request.
func (s *Service) SyncYooMoney(ctx context.Context, kind string) (SyncResult, error) {
	var res SyncResult
	if s.ym == nil {
		return res, &domain.ValidationError{Message: "Сейчас оплата идёт не через ЮMoney"}
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	now := s.now()
	// Look a little past the TTL so a purchase is checked one last time before it expires.
	pending, err := s.repo.PendingPurchases(ctx, "yoomoney", now.Add(-purchaseTTL-time.Hour))
	if err != nil {
		return res, err
	}
	creds, err := s.YooMoneyCredentials(ctx)
	if err != nil {
		return res, err
	}

	switch {
	case creds.AccessToken == "":
		res.Message = "Нет доступа к истории операций — автопроверка не работает, подтверждают только уведомления"
	case len(pending) == 0:
		res.Message = "Неоплаченных покупок нет"
	default:
		ops, err := s.ym.Deposits(ctx, creds.AccessToken, pending[0].CreatedAt.Add(-10*time.Minute), 10)
		if err != nil {
			text := yooMoneyErrorText(err)
			if s.autoCheck.set(now, text) || kind == domain.EventManualCheck {
				s.journal(ctx, domain.PaymentEvent{Provider: "yoomoney", Kind: kind, Result: domain.ResultError, Message: text})
			}
			return res, err
		}
		res.Checked = len(pending)
		for _, p := range pending {
			op, ok := payment.SettledDeposit(ops, p.ProviderPaymentID)
			if !ok {
				continue
			}
			ev := domain.PaymentEvent{
				Provider: "yoomoney", Kind: kind, PurchaseID: p.ID,
				OperationID: op.OperationID, AmountKopecks: intPtr(op.AmountKopecks),
			}
			if !amountCovers(op.AmountKopecks, p.AmountKopecks, true) {
				ev.Result, ev.Message = domain.ResultRejected, underpaidMessage(op.AmountKopecks, p.AmountKopecks, true)
				s.journalOnce(ctx, ev)
				continue
			}
			_, credited, err := s.credit(ctx, p.ID, domain.Confirmation{
				By: domain.ConfirmedByHistory, OperationID: op.OperationID, ReceivedKopecks: op.AmountKopecks,
			}, &ev)
			if err != nil {
				return res, err
			}
			if credited {
				res.Credited++
			}
		}
		res.Message = fmt.Sprintf("Проверено неоплаченных покупок: %d, найдено оплат: %d", res.Checked, res.Credited)
	}

	if res.Expired, err = s.repo.ExpirePurchases(ctx, "yoomoney", now.Add(-purchaseTTL)); err != nil {
		return res, err
	}
	if err := s.repo.TrimPaymentEvents(ctx, 2000); err != nil {
		s.log.Warn("trim payment journal", "err", err)
	}
	s.autoCheck.set(now, "")
	if kind == domain.EventManualCheck {
		s.journal(ctx, domain.PaymentEvent{Provider: "yoomoney", Kind: kind, Result: domain.ResultOK, Message: res.Message})
	}
	return res, nil
}

type autoCheckState struct {
	mu  sync.Mutex
	at  time.Time
	err string
}

// set records a run and reports whether the error text changed.
func (a *autoCheckState) set(at time.Time, errText string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	changed := a.err != errText
	a.at, a.err = at, errText
	return changed
}

func (a *autoCheckState) get() (*time.Time, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.at.IsZero() {
		return nil, ""
	}
	at := a.at
	return &at, a.err
}

// --- OAuth state --------------------------------------------------------------

// stateStore keeps OAuth states the admin started, each usable once.
type stateStore struct {
	mu     sync.Mutex
	ttl    time.Duration
	issued map[string]time.Time
}

func newStateStore(ttl time.Duration) *stateStore {
	return &stateStore{ttl: ttl, issued: map[string]time.Time{}}
}

func (st *stateStore) issue() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	state := hex.EncodeToString(b[:])
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, t := range st.issued {
		if time.Since(t) > st.ttl {
			delete(st.issued, k)
		}
	}
	st.issued[state] = time.Now()
	return state
}

// consume accepts a known state. YooMoney may drop the state parameter; then a single
// connection started by the admin within the TTL is accepted.
func (st *stateStore) consume(state string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if t, ok := st.issued[state]; ok && state != "" {
		delete(st.issued, state)
		return time.Since(t) <= st.ttl
	}
	if state == "" && len(st.issued) == 1 {
		for k, t := range st.issued {
			delete(st.issued, k)
			return time.Since(t) <= st.ttl
		}
	}
	return false
}
