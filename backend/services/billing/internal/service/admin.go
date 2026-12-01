package service

import (
	"context"
	"strings"

	"napev/pkg/events"
	"napev/pkg/id"
	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
)

type AdminPricing struct {
	Settings domain.Settings  `json:"settings"`
	Packages []domain.Package `json:"packages"`
	Provider string           `json:"payment_provider"`
}

func (s *Service) AdminPricing(ctx context.Context) (AdminPricing, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return AdminPricing{}, err
	}
	packages, err := s.repo.Packages(ctx, false)
	if err != nil {
		return AdminPricing{}, err
	}
	return AdminPricing{Settings: settings, Packages: packages, Provider: s.ProviderName()}, nil
}

func (s *Service) UpdateSettings(ctx context.Context, in domain.Settings) (domain.Settings, error) {
	in.Timezone = strings.TrimSpace(in.Timezone)
	if err := in.Validate(); err != nil {
		return domain.Settings{}, err
	}
	return s.repo.UpdateSettings(ctx, in)
}

func (s *Service) CreatePackage(ctx context.Context, p domain.Package) (domain.Package, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return domain.Package{}, err
	}
	return s.repo.CreatePackage(ctx, p)
}

func (s *Service) UpdatePackage(ctx context.Context, p domain.Package) (domain.Package, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return domain.Package{}, err
	}
	return s.repo.UpdatePackage(ctx, p)
}

func (s *Service) DeletePackage(ctx context.Context, packageID string) (bool, error) {
	return s.repo.DeletePackage(ctx, packageID)
}

func (s *Service) Grant(ctx context.Context, userID string, credits int, reason string) (int, error) {
	if !id.Valid(userID) {
		return 0, &domain.ValidationError{Message: "Некорректный ID пользователя"}
	}
	if credits < 1 || credits > 1000 {
		return 0, &domain.ValidationError{Message: "Можно начислить от 1 до 1000 песен"}
	}
	balance, err := s.repo.Grant(ctx, userID, credits, strings.TrimSpace(reason))
	if err != nil {
		return 0, err
	}
	s.events.Publish(events.Event{Type: events.CreditsGranted, UserID: userID, Props: map[string]any{"credits": credits}})
	return balance, nil
}

func (s *Service) RecentPurchases(ctx context.Context, limit int) ([]domain.Purchase, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.repo.RecentPurchases(ctx, limit)
}

// CreateTestPurchase starts a real payment for a package on behalf of the admin, so the
// whole flow (payment page → provider → confirmation → credits) can be checked end to end.
// amountKopecks (optional) lets a test pay less than the package price.
// Test purchases are excluded from revenue analytics.
func (s *Service) CreateTestPurchase(ctx context.Context, adminID, packageID string, amountKopecks int) (domain.Purchase, error) {
	if amountKopecks != 0 && (amountKopecks < 200 || amountKopecks > 100_000) {
		return domain.Purchase{}, &domain.ValidationError{Message: "Сумма тестовой оплаты: от 2 до 1000 ₽"}
	}
	if packageID == "" {
		packages, err := s.repo.Packages(ctx, true)
		if err != nil {
			return domain.Purchase{}, err
		}
		if len(packages) == 0 {
			return domain.Purchase{}, &domain.ValidationError{Message: "Нет активных пакетов для теста"}
		}
		packageID = packages[0].ID
	}
	return s.createPurchase(ctx, adminID, packageID, true, amountKopecks)
}

// TestPurchaseView is a test purchase with the balance it credits (the admin's own).
type TestPurchaseView struct {
	domain.Purchase
	PaidCredits int `json:"paid_credits"`
}

// TestPurchase returns a test purchase with a fresh status from the provider.
func (s *Service) TestPurchase(ctx context.Context, purchaseID string) (TestPurchaseView, error) {
	p, err := s.refresh(ctx, purchaseID)
	if err != nil {
		return TestPurchaseView{}, err
	}
	if !p.IsTest {
		return TestPurchaseView{}, domain.ErrNotFound
	}
	credits, err := s.paidCredits(ctx, p.UserID)
	return TestPurchaseView{Purchase: p, PaidCredits: credits}, err
}

func (s *Service) paidCredits(ctx context.Context, userID string) (int, error) {
	_, paid, err := s.repo.Usage(ctx, userID, s.now())
	return paid, err
}

// CheckResult explains what a forced payment check found.
type CheckResult struct {
	Purchase    domain.Purchase `json:"purchase"`
	Paid        bool            `json:"paid"`
	Message     string          `json:"message"`
	PaidCredits int             `json:"paid_credits"`
}

// CheckPurchase asks the provider about any purchase right now, e.g. when a buyer
// says they paid but have no songs.
func (s *Service) CheckPurchase(ctx context.Context, purchaseID string) (CheckResult, error) {
	p, err := s.repo.Purchase(ctx, purchaseID)
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{Purchase: p}
	switch {
	case p.Status == domain.PurchaseSucceeded:
		res.Message = "Оплата уже подтверждена" + confirmedByText(p.ConfirmedBy) + ", песни зачислены"
	case s.gateway == nil || p.Provider != s.gateway.Name():
		res.Message = "Покупка создана через другой способ оплаты (" + p.Provider + ") — проверить сейчас нельзя"
	default:
		creds := payment.YooMoneyCredentials{}
		if s.ym != nil {
			if creds, err = s.YooMoneyCredentials(ctx); err != nil {
				return res, err
			}
		}
		if s.ym != nil && creds.AccessToken == "" {
			res.Message = "Нет доступа к истории операций — подключите кошелёк. Пока подтвердить оплату может только HTTP-уведомление"
			break
		}
		updated, err := s.syncPayment(ctx, p.ProviderPaymentID, domain.EventManualCheck)
		if err != nil {
			res.Message = yooMoneyErrorText(err)
			s.journal(ctx, domain.PaymentEvent{Kind: domain.EventManualCheck, Result: domain.ResultError, PurchaseID: p.ID, Message: res.Message})
			break
		}
		res.Purchase = updated
		if updated.Status == domain.PurchaseSucceeded {
			res.Message = "Оплата найдена и зачислена"
		} else {
			res.Message = "Перевода с меткой этой покупки пока нет в истории операций"
			s.journal(ctx, domain.PaymentEvent{Kind: domain.EventManualCheck, Result: domain.ResultPending, PurchaseID: p.ID, Message: res.Message})
		}
	}
	res.Paid = res.Purchase.Status == domain.PurchaseSucceeded
	res.PaidCredits, err = s.paidCredits(ctx, p.UserID)
	return res, err
}

func confirmedByText(by string) string {
	switch by {
	case domain.ConfirmedByNotification:
		return " HTTP-уведомлением"
	case domain.ConfirmedByHistory:
		return " по истории операций"
	case domain.ConfirmedByProvider:
		return " провайдером"
	}
	return ""
}
