package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"napev/pkg/events"
	"napev/pkg/id"
	"napev/pkg/notify"
	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
)

// CreatePurchase opens a payment for a package and returns where to send the person.
func (s *Service) CreatePurchase(ctx context.Context, userID, packageID string) (domain.Purchase, error) {
	return s.createPurchase(ctx, userID, packageID, false, 0)
}

// createPurchase charges the package price, or amountKopecks when a test sets its own amount.
func (s *Service) createPurchase(ctx context.Context, userID, packageID string, isTest bool, amountKopecks int) (domain.Purchase, error) {
	if s.gateway == nil {
		return domain.Purchase{}, domain.ErrPaymentsOff
	}
	pkg, err := s.repo.Package(ctx, packageID)
	if err != nil {
		return domain.Purchase{}, err
	}
	if !pkg.Active && !isTest {
		return domain.Purchase{}, domain.ErrPackageInactive
	}
	if amountKopecks <= 0 {
		amountKopecks = pkg.PriceKopecks
	}

	purchase, err := s.repo.CreatePurchase(ctx, domain.Purchase{
		ID:            id.New(),
		UserID:        userID,
		PackageID:     pkg.ID,
		Title:         pkg.Title,
		Generations:   pkg.Generations,
		AmountKopecks: amountKopecks,
		Provider:      s.gateway.Name(),
		IsTest:        isTest,
	})
	if err != nil {
		return domain.Purchase{}, err
	}

	result, err := s.gateway.Create(ctx, payment.CreateRequest{
		PurchaseID:    purchase.ID,
		UserID:        userID,
		AmountKopecks: purchase.AmountKopecks,
		Description:   fmt.Sprintf("Напев: %s", pkg.Title),
		ReturnURL:     s.publicBaseURL + "/v1/billing/return?purchase_id=" + url.QueryEscape(purchase.ID),
	})
	if err != nil {
		_ = s.repo.CancelPurchase(ctx, purchase.ID)
		if errors.Is(err, payment.ErrYooMoneyNotConnected) {
			return domain.Purchase{}, domain.ErrPaymentsOff
		}
		return domain.Purchase{}, fmt.Errorf("create payment: %w", err)
	}
	if err := s.repo.AttachPayment(ctx, purchase.ID, result.PaymentID, result.ConfirmationURL); err != nil {
		return domain.Purchase{}, err
	}
	purchase.ProviderPaymentID = result.PaymentID
	purchase.ConfirmationURL = result.ConfirmationURL

	if !isTest {
		s.events.Publish(events.Event{
			Type:   events.PurchaseCreate,
			UserID: userID,
			Props:  map[string]any{"package_id": pkg.ID, "amount_kopecks": pkg.PriceKopecks},
		})
	}
	return purchase, nil
}

// Purchase returns the caller's purchase. While it is pending it re-checks the
// provider, so the app sees the result even if the notification is late.
func (s *Service) Purchase(ctx context.Context, userID, purchaseID string) (domain.Purchase, error) {
	p, err := s.refresh(ctx, purchaseID)
	if err != nil {
		return p, err
	}
	if p.UserID != userID {
		return domain.Purchase{}, domain.ErrNotFound
	}
	p.ConfirmationURL = ""
	return p, nil
}

// statusCheckEvery limits how often polling (app, return page) may query the provider.
const statusCheckEvery = 5 * time.Second

// refresh re-checks a pending purchase with the provider (errors are logged, not returned).
func (s *Service) refresh(ctx context.Context, purchaseID string) (domain.Purchase, error) {
	p, err := s.repo.Purchase(ctx, purchaseID)
	if err != nil {
		return p, err
	}
	if p.Status != domain.PurchasePending || p.ProviderPaymentID == "" || s.gateway == nil ||
		p.Provider != s.gateway.Name() {
		return p, nil
	}
	if !s.checks.allow(p.ID, statusCheckEvery, s.now()) {
		return p, nil
	}
	if updated, err := s.syncPayment(ctx, p.ProviderPaymentID, domain.EventStatusCheck); err == nil {
		p = updated
	} else {
		s.log.Warn("sync payment", "err", err, "purchase_id", p.ID)
	}
	return p, nil
}

// HandleWebhook reacts to a YooKassa notification by re-reading the payment.
func (s *Service) HandleWebhook(ctx context.Context, paymentID string) error {
	if paymentID == "" || s.gateway == nil {
		return nil
	}
	_, err := s.syncPayment(ctx, paymentID, domain.EventNotification)
	if errors.Is(err, domain.ErrNotFound) {
		s.log.Warn("webhook for unknown payment", "payment_id", paymentID)
		return nil
	}
	return err
}

// syncPayment asks the provider about a payment and credits the purchase when it's paid.
// via is the journal kind for what triggered the check.
func (s *Service) syncPayment(ctx context.Context, paymentID, via string) (domain.Purchase, error) {
	purchase, err := s.repo.PurchaseByPayment(ctx, s.gateway.Name(), paymentID)
	if err != nil {
		return purchase, err
	}
	pay, err := s.gateway.Get(ctx, paymentID)
	if err != nil {
		return purchase, err
	}
	if pay.PurchaseID != "" && pay.PurchaseID != purchase.ID {
		return purchase, fmt.Errorf("payment %s belongs to purchase %s, not %s", paymentID, pay.PurchaseID, purchase.ID)
	}
	switch pay.Status {
	case payment.StatusSucceeded:
		ev := &domain.PaymentEvent{
			Provider:      s.gateway.Name(),
			Kind:          via,
			PurchaseID:    purchase.ID,
			OperationID:   pay.OperationID,
			AmountKopecks: intPtr(pay.AmountKopecks),
		}
		if !amountCovers(pay.AmountKopecks, purchase.AmountKopecks, pay.AmountIsNet) {
			ev.Result = domain.ResultRejected
			ev.Message = underpaidMessage(pay.AmountKopecks, purchase.AmountKopecks, pay.AmountIsNet)
			s.journalOnce(ctx, *ev)
			return purchase, nil
		}
		conf := domain.Confirmation{By: domain.ConfirmedByProvider, OperationID: pay.OperationID}
		if pay.AmountIsNet {
			conf.By = domain.ConfirmedByHistory
			conf.ReceivedKopecks = pay.AmountKopecks
		} else {
			conf.PaidKopecks = pay.AmountKopecks
		}
		p, _, err := s.credit(ctx, purchase.ID, conf, ev)
		return p, err
	case payment.StatusCanceled:
		if err := s.repo.CancelPurchase(ctx, purchase.ID); err != nil {
			return purchase, err
		}
		purchase.Status = domain.PurchaseCanceled
	}
	return purchase, nil
}

// amountCovers checks what arrived against the price. A net amount (after the
// provider's commission, up to 3% for cards in YooMoney) is allowed to fall 5% short.
func amountCovers(paid, price int, net bool) bool {
	if net {
		return paid*100 >= price*95
	}
	return paid >= price
}

func underpaidMessage(paid, price int, net bool) string {
	what := "Оплачено"
	if net {
		what = "На кошелёк пришло"
	}
	return fmt.Sprintf("%s %s — меньше цены %s, песни не начислены", what, domain.FormatRub(paid), domain.FormatRub(price))
}

// credit completes a purchase with its proof, once. ev (optional) goes to the payment journal.
func (s *Service) credit(ctx context.Context, purchaseID string, c domain.Confirmation, ev *domain.PaymentEvent) (domain.Purchase, bool, error) {
	p, credited, err := s.repo.CompletePurchase(ctx, purchaseID, c)
	if ev != nil {
		ev.PurchaseID = purchaseID
		switch {
		case errors.Is(err, domain.ErrOperationUsed):
			ev.Result, ev.Message = domain.ResultRejected, "Эта операция уже оплатила другую покупку — второй раз не зачисляем"
		case err != nil:
			ev.Result, ev.Message = domain.ResultError, "Не удалось зачислить: "+err.Error()
		case credited:
			ev.Result = domain.ResultCredited
			ev.Message = fmt.Sprintf("Зачислено %s за «%s»", songsLabel(p.Generations), p.Title)
			if p.IsTest {
				ev.Message += " (тестовая покупка)"
			}
		default:
			ev.Result, ev.Message = domain.ResultOK, "Уже зачислено раньше — повтор ничего не меняет"
		}
		s.journal(ctx, *ev)
	}
	if errors.Is(err, domain.ErrOperationUsed) {
		s.log.Error("payment operation reused", "purchase_id", purchaseID, "operation_id", c.OperationID)
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	if credited {
		s.log.Info("purchase paid", "purchase_id", p.ID, "user_id", p.UserID, "generations", p.Generations,
			"confirmed_by", c.By, "operation_id", c.OperationID, "test", p.IsTest)
		if !p.IsTest {
			s.notifier.Send(notify.Notification{
				UserID: p.UserID,
				Kind:   notify.KindPaymentSucceeded,
				Ref:    p.ID,
				Data:   map[string]string{"generations": strconv.Itoa(p.Generations), "title": p.Title},
			})
			s.events.Publish(events.Event{
				Type:   events.PurchasePaid,
				UserID: p.UserID,
				Props: map[string]any{
					"package_id":     p.PackageID,
					"amount_kopecks": p.AmountKopecks,
					"generations":    p.Generations,
					"provider":       p.Provider,
				},
			})
		}
	}
	return p, credited, nil
}

// PublicPurchase is what the browser pages (payment and return pages) may show.
func (s *Service) PublicPurchase(ctx context.Context, purchaseID string) (domain.Purchase, error) {
	return s.refresh(ctx, purchaseID)
}

// AppReturnURL is the deep link shown on the "payment finished" page.
func (s *Service) AppReturnURL(purchaseID string) string {
	sep := "?"
	if strings.Contains(s.appReturnURL, "?") {
		sep = "&"
	}
	return s.appReturnURL + sep + "purchase_id=" + url.QueryEscape(purchaseID)
}

func (s *Service) PublicBaseURL() string { return s.publicBaseURL }

// ProviderName is the active payment provider ("disabled" when none).
func (s *Service) ProviderName() string {
	if s.gateway == nil {
		return "disabled"
	}
	return s.gateway.Name()
}

// --- payment journal ------------------------------------------------------

func (s *Service) journal(ctx context.Context, e domain.PaymentEvent) {
	if e.Provider == "" {
		e.Provider = s.ProviderName()
	}
	// The journal must not fail a payment: write it even if the request was cancelled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.AddPaymentEvent(ctx, e); err != nil {
		s.log.Error("payment journal", "err", err, "kind", e.Kind)
	}
}

// journalOnce skips an event already written for the same operation and result
// (the periodic check would otherwise repeat a rejected payment every minute).
func (s *Service) journalOnce(ctx context.Context, e domain.PaymentEvent) {
	key := e.PurchaseID + "|" + e.OperationID + "|" + e.Result
	if _, seen := s.journaled.LoadOrStore(key, struct{}{}); seen {
		return
	}
	s.journal(ctx, e)
}

func (s *Service) PaymentEvents(ctx context.Context, limit int) ([]domain.PaymentEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	return s.repo.PaymentEvents(ctx, limit)
}

func intPtr(v int) *int {
	if v <= 0 {
		return nil
	}
	return &v
}

// songsLabel renders "1 песню", "3 песни", "5 песен".
func songsLabel(n int) string {
	word := "песен"
	switch m10, m100 := n%10, n%100; {
	case m10 == 1 && m100 != 11:
		word = "песню"
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		word = "песни"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// throttle remembers when each key was last allowed through.
type throttle struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (t *throttle) allow(key string, every time.Duration, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if at, ok := t.last[key]; ok && now.Sub(at) < every {
		return false
	}
	if len(t.last) > 1000 {
		for k, at := range t.last {
			if now.Sub(at) > time.Minute {
				delete(t.last, k)
			}
		}
	}
	t.last[key] = now
	return true
}
