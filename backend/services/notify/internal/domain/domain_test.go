package domain

import (
	"testing"

	"napev/pkg/notify"
)

func TestRender(t *testing.T) {
	title, body, action, err := Render(notify.Notification{Kind: notify.KindPaymentSucceeded, Ref: "p1", Data: map[string]string{"generations": "3"}})
	if err != nil || title != "Оплата прошла" || body != "+3 песни на балансе. Спасибо!" || action != ActionCreate {
		t.Fatalf("payment: %q %q %q %v", title, body, action, err)
	}
	_, body, action, _ = Render(notify.Notification{Kind: notify.KindSongReady, Ref: "s1", Data: map[string]string{"title": "С днём рождения, Анна"}})
	if body != "«С днём рождения, Анна» — можно слушать и отправлять" || action != "song:s1" {
		t.Fatalf("song ready: %q %q", body, action)
	}
	if _, _, _, err := Render(notify.Notification{Kind: "spam"}); err == nil {
		t.Fatal("unknown kind must be rejected")
	}
}

func TestBroadcastValidate(t *testing.T) {
	b := Broadcast{Title: " Скидка ", Body: " 3 песни за 19 ₽ ", Action: "paywall"}
	b.Normalize()
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	b.Action = "https://evil.example"
	if b.Validate() == nil {
		t.Fatal("arbitrary actions must be rejected")
	}
}
