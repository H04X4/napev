package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
)

// Where a YooMoney key comes from.
const (
	keyFromPanel  = "panel"  // entered in the admin panel
	keyFromServer = "server" // YOOMONEY_* in the service environment
)

type keyValue struct {
	Value  string
	Source string
}

// yooMoneyKeys are the effective YooMoney settings: what the admin entered in the panel,
// with the server environment as a fallback for anything left empty.
type yooMoneyKeys struct {
	Wallet             keyValue
	ClientID           keyValue
	ClientSecret       keyValue
	AccessToken        keyValue
	NotificationSecret keyValue
}

func (s *Service) yooMoneyKeys(ctx context.Context) (yooMoneyKeys, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return yooMoneyKeys{}, err
	}
	pick := func(name, stored string, sealed bool, env string) keyValue {
		if sealed {
			opened, err := s.sealer.open(stored)
			if err != nil {
				s.log.Error("yoomoney key can't be decrypted, enter it again", "key", name, "err", err)
			}
			stored = opened
		}
		switch {
		case stored != "":
			return keyValue{Value: stored, Source: keyFromPanel}
		case env != "":
			return keyValue{Value: env, Source: keyFromServer}
		}
		return keyValue{}
	}
	return yooMoneyKeys{
		Wallet:             pick("wallet", settings.YooMoneyAccountID, false, s.yooMoney.Wallet),
		ClientID:           pick("client_id", settings.YooMoneyClientID, false, s.yooMoney.ClientID),
		ClientSecret:       pick("client_secret", settings.YooMoneyClientSecret, true, s.yooMoney.ClientSecret),
		AccessToken:        pick("access_token", settings.YooMoneyAccessToken, true, s.yooMoney.AccessToken),
		NotificationSecret: pick("notification_secret", settings.YooMoneyNotificationSecret, true, s.yooMoney.NotificationSecret),
	}, nil
}

// YooMoneyCredentials is what the payment gateway needs: the receiver and the history token.
func (s *Service) YooMoneyCredentials(ctx context.Context) (payment.YooMoneyCredentials, error) {
	keys, err := s.yooMoneyKeys(ctx)
	return payment.YooMoneyCredentials{Wallet: keys.Wallet.Value, AccessToken: keys.AccessToken.Value}, err
}

// YooMoneyKeyState describes one key for the admin panel without revealing secrets.
type YooMoneyKeyState struct {
	Set    bool   `json:"set"`
	Source string `json:"source,omitempty"` // panel | server
	Value  string `json:"value,omitempty"`  // only for the wallet number and client_id
	Hint   string `json:"hint,omitempty"`   // last characters of a secret, to recognise it
}

type YooMoneyKeysStatus struct {
	Wallet             YooMoneyKeyState `json:"wallet"`
	ClientID           YooMoneyKeyState `json:"client_id"`
	ClientSecret       YooMoneyKeyState `json:"client_secret"`
	AccessToken        YooMoneyKeyState `json:"access_token"`
	NotificationSecret YooMoneyKeyState `json:"notification_secret"`
}

func (k yooMoneyKeys) status() YooMoneyKeysStatus {
	public := func(v keyValue) YooMoneyKeyState {
		return YooMoneyKeyState{Set: v.Value != "", Source: v.Source, Value: v.Value}
	}
	secret := func(v keyValue) YooMoneyKeyState {
		st := YooMoneyKeyState{Set: v.Value != "", Source: v.Source}
		if len(v.Value) >= 16 {
			st.Hint = v.Value[len(v.Value)-4:]
		}
		return st
	}
	return YooMoneyKeysStatus{
		Wallet:             public(k.Wallet),
		ClientID:           public(k.ClientID),
		ClientSecret:       secret(k.ClientSecret),
		AccessToken:        secret(k.AccessToken),
		NotificationSecret: secret(k.NotificationSecret),
	}
}

// YooMoneyKeysInput is a change from the admin panel: a missing field is kept,
// an empty string removes the value entered in the panel.
type YooMoneyKeysInput struct {
	Wallet             *string `json:"wallet"`
	ClientID           *string `json:"client_id"`
	ClientSecret       *string `json:"client_secret"`
	AccessToken        *string `json:"access_token"`
	NotificationSecret *string `json:"notification_secret"`
}

var (
	walletRe = regexp.MustCompile(`^4100\d{7,16}$`)
	keyRe    = regexp.MustCompile(`^\S+$`)
)

// SaveYooMoneyKeys validates and stores keys pasted in the admin panel. A pasted access
// token is checked with YooMoney right away and must belong to the wallet in use.
func (s *Service) SaveYooMoneyKeys(ctx context.Context, in YooMoneyKeysInput) error {
	clean := func(v *string, dropSpaces bool) *string {
		if v == nil {
			return nil
		}
		t := strings.TrimSpace(*v)
		if dropSpaces {
			t = strings.Join(strings.Fields(t), "")
		}
		return &t
	}
	in.Wallet = clean(in.Wallet, true)
	in.ClientID = clean(in.ClientID, false)
	in.ClientSecret = clean(in.ClientSecret, false)
	in.AccessToken = clean(in.AccessToken, false)
	in.NotificationSecret = clean(in.NotificationSecret, false)

	invalid := func(v *string, ok func(string) bool) bool { return v != nil && *v != "" && !ok(*v) }
	length := func(min, max int) func(string) bool {
		return func(v string) bool { return len(v) >= min && len(v) <= max && keyRe.MatchString(v) }
	}
	switch {
	case invalid(in.Wallet, walletRe.MatchString):
		return validation("Номер кошелька ЮMoney начинается с 4100 и состоит из 11–20 цифр")
	case invalid(in.ClientID, length(16, 128)):
		return validation("client_id выглядит неправильно: скопируйте его целиком со страницы приложения на yoomoney.ru/myservices")
	case invalid(in.ClientSecret, length(16, 512)):
		return validation("client_secret выглядит неправильно: скопируйте его целиком со страницы приложения")
	case invalid(in.AccessToken, length(20, 2048)):
		return validation("Токен выглядит неправильно: скопируйте его целиком, без пробелов и переносов")
	case invalid(in.NotificationSecret, length(8, 256)):
		return validation("Секрет уведомлений выглядит неправильно: скопируйте его со страницы HTTP-уведомлений ЮMoney")
	}

	if in.AccessToken != nil && *in.AccessToken != "" {
		if err := s.checkPastedToken(ctx, &in); err != nil {
			return err
		}
	}

	update := domain.YooMoneyKeysUpdate{Wallet: in.Wallet, ClientID: in.ClientID}
	seal := func(v *string) *string {
		if v == nil {
			return nil
		}
		sealed := s.sealer.seal(*v)
		return &sealed
	}
	update.ClientSecret = seal(in.ClientSecret)
	update.AccessToken = seal(in.AccessToken)
	update.NotificationSecret = seal(in.NotificationSecret)
	if err := s.repo.SaveYooMoneyKeys(ctx, update); err != nil {
		return err
	}

	var changed []string
	for _, f := range []struct {
		name string
		v    *string
	}{
		{"номер кошелька", in.Wallet}, {"client_id", in.ClientID}, {"client_secret", in.ClientSecret},
		{"токен", in.AccessToken}, {"секрет уведомлений", in.NotificationSecret},
	} {
		switch {
		case f.v == nil:
		case *f.v == "":
			changed = append(changed, f.name+" (удалён)")
		default:
			changed = append(changed, f.name)
		}
	}
	if len(changed) > 0 {
		s.journal(ctx, domain.PaymentEvent{
			Provider: "yoomoney", Kind: domain.EventWallet, Result: domain.ResultOK,
			Message: "Ключи ЮMoney обновлены в админке: " + strings.Join(changed, ", "),
		})
	}
	return nil
}

// checkPastedToken asks YooMoney whose token it is. The wallet number is filled in from
// the token when none is set, and a token for a different wallet is refused.
func (s *Service) checkPastedToken(ctx context.Context, in *YooMoneyKeysInput) error {
	ym := s.ym
	if ym == nil {
		ym = payment.NewYooMoney(s.publicBaseURL, nil)
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	account, err := ym.AccountInfo(callCtx, *in.AccessToken)
	if errors.Is(err, payment.ErrYooMoneyToken) {
		return validation("ЮMoney не принял токен: он недействителен, отозван или без права account-info")
	}
	if err != nil {
		return validation("Не удалось проверить токен: " + yooMoneyErrorText(err))
	}

	wallet := ""
	if in.Wallet != nil {
		wallet = *in.Wallet
	} else if keys, err := s.yooMoneyKeys(ctx); err == nil {
		wallet = keys.Wallet.Value
	}
	switch {
	case wallet == "":
		in.Wallet = &account.Number
	case wallet != account.Number:
		return validation("Токен выдан для кошелька " + account.Number + ", а номер кошелька указан " + wallet +
			". Исправьте номер или вставьте токен от нужного кошелька")
	}
	return nil
}

func validation(msg string) error { return &domain.ValidationError{Message: msg} }
