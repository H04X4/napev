// Package lyrics writes the words of a festive song from the person's brief.
package lyrics

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Brief is everything the writer knows about the song.
type Brief struct {
	OccasionSlug  string
	Occasion      string
	OccasionHint  string
	RecipientName string
	Relation      string
	Details       string
	Genre         string
	GenreHint     string
	Voice         string
	Mood          string
	MoodHint      string
}

type Result struct {
	Title  string
	Lyrics string
}

type Writer interface {
	Name() string
	Write(ctx context.Context, b Brief) (Result, error)
}

// ErrRejected means the model refused the brief (content filter). Retrying won't help.
var ErrRejected = errors.New("lyrics rejected by content filter")

// MusicPrompt describes the arrangement for the music model.
func MusicPrompt(b Brief) string {
	parts := []string{b.GenreHint, b.MoodHint, b.OccasionHint}
	switch b.Voice {
	case "male":
		parts = append(parts, "мужской вокал")
	case "female":
		parts = append(parts, "женский вокал")
	case "duet":
		parts = append(parts, "дуэт мужского и женского вокала")
	case "kids":
		parts = append(parts, "детский хор")
	}
	parts = append(parts, "чёткая русская дикция", "живое праздничное звучание")
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	prompt := strings.Join(out, ", ")
	if len([]rune(prompt)) > 1000 {
		prompt = string([]rune(prompt)[:1000])
	}
	return prompt
}

// UserLyrics wraps text the person wrote themselves.
func UserLyrics(b Brief, text string) Result {
	return Result{Title: TemplateTitle(b), Lyrics: strings.TrimSpace(text)}
}

func briefForPrompt(b Brief) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Повод: %s\n", b.Occasion)
	fmt.Fprintf(&sb, "Кому: %s\n", b.RecipientName)
	if b.Relation != "" {
		fmt.Fprintf(&sb, "Кем приходится заказчику: %s\n", b.Relation)
	}
	fmt.Fprintf(&sb, "Жанр: %s\n", b.Genre)
	fmt.Fprintf(&sb, "Настроение: %s\n", b.Mood)
	if b.Details != "" {
		fmt.Fprintf(&sb, "Что рассказали о человеке (используй факты бережно):\n%s\n", b.Details)
	}
	return sb.String()
}
