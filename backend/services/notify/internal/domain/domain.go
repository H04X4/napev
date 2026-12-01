// Package domain holds notifications, broadcasts and the wording of automatic messages.
package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"napev/pkg/notify"
)

// Notification kinds: the automatic ones from pkg/notify plus broadcasts.
const KindBroadcast = "broadcast"

// Actions tell the app what to open when a notification is tapped.
const (
	ActionOpen    = ""        // just open the app
	ActionCreate  = "create"  // the song wizard
	ActionPaywall = "paywall" // song packages
	ActionLibrary = "library" // "Мои песни"
	actionSong    = "song:"   // a particular song, automatic notifications only
)

type Notification struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Action      string     `json:"action"`
	CreatedAt   time.Time  `json:"created_at"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
	New         bool       `json:"new"` // not shown on the phone yet
	UserID      string     `json:"-"`
	Ref         string     `json:"-"`
	BroadcastID string     `json:"-"`
}

type Broadcast struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Action    string    `json:"action"`
	Audience  int       `json:"audience"`
	Delivered int       `json:"delivered"`
	Opened    int       `json:"opened"`
	CreatedBy string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

func (b *Broadcast) Normalize() {
	b.Title = strings.TrimSpace(b.Title)
	b.Body = strings.TrimSpace(b.Body)
	b.Action = strings.TrimSpace(b.Action)
}

func (b Broadcast) Validate() error {
	switch {
	case b.Title == "" || utf8.RuneCountInString(b.Title) > 60:
		return invalid("Заголовок: от 1 до 60 символов")
	case b.Body == "" || utf8.RuneCountInString(b.Body) > 240:
		return invalid("Текст: от 1 до 240 символов")
	case b.Action != ActionOpen && b.Action != ActionCreate && b.Action != ActionPaywall && b.Action != ActionLibrary:
		return invalid("Неизвестное действие по нажатию")
	}
	return nil
}

// Render turns an event from another service into the text the person sees.
func Render(n notify.Notification) (title, body, action string, err error) {
	switch n.Kind {
	case notify.KindSongReady:
		name := strings.TrimSpace(n.Data["title"])
		if name == "" {
			name = "Ваша песня"
		} else {
			name = "«" + name + "»"
		}
		return "Песня готова 🎶", name + " — можно слушать и отправлять", actionSong + n.Ref, nil
	case notify.KindSongFailed:
		return "Песня не получилась", "Попытка вернулась на баланс. Попробуйте ещё раз — обычно со второго раза всё получается", actionSong + n.Ref, nil
	case notify.KindPaymentSucceeded:
		count, _ := strconv.Atoi(n.Data["generations"])
		body := "Песни уже на балансе. Спасибо!"
		if count > 0 {
			body = fmt.Sprintf("+%d %s на балансе. Спасибо!", count, plural(count, "песня", "песни", "песен"))
		}
		return "Оплата прошла", body, ActionCreate, nil
	}
	return "", "", "", invalid("unknown notification kind " + n.Kind)
}

func plural(n int, one, few, many string) string {
	m10, m100 := n%10, n%100
	switch {
	case m10 == 1 && m100 != 11:
		return one
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		return few
	}
	return many
}

// Audience is who a broadcast can reach.
type Audience struct {
	Subscribers int `json:"subscribers"`  // signed in at least once
	PushEnabled int `json:"push_enabled"` // allowed system notifications
	Active7d    int `json:"active_7d"`
}

// KindStats counts automatic notifications over a period.
type KindStats struct {
	Kind   string `json:"kind"`
	Sent   int    `json:"sent"`
	Opened int    `json:"opened"`
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(msg string) error { return &ValidationError{Message: msg} }

var ErrNotFound = errors.New("not found")
