// Package domain holds songs, the catalog and the rules for a song request.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Kind string

const (
	KindOccasion Kind = "occasion"
	KindGenre    Kind = "genre"
	KindVoice    Kind = "voice"
	KindMood     Kind = "mood"
)

func (k Kind) Valid() bool {
	switch k {
	case KindOccasion, KindGenre, KindVoice, KindMood:
		return true
	}
	return false
}

type CatalogItem struct {
	ID         string    `json:"id"`
	Kind       Kind      `json:"kind"`
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Subtitle   string    `json:"subtitle"`
	Emoji      string    `json:"emoji"`
	PromptHint string    `json:"prompt_hint"`
	ColorFrom  string    `json:"color_from"`
	ColorTo    string    `json:"color_to"`
	Sort       int       `json:"sort"`
	Active     bool      `json:"active"`
	UpdatedAt  time.Time `json:"updated_at"`
}

var (
	slugRe  = regexp.MustCompile(`^[a-z0-9_]{2,40}$`)
	colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

func (c *CatalogItem) Normalize() {
	c.Slug = strings.TrimSpace(strings.ToLower(c.Slug))
	c.Title = strings.TrimSpace(c.Title)
	c.Subtitle = strings.TrimSpace(c.Subtitle)
	c.Emoji = strings.TrimSpace(c.Emoji)
	c.PromptHint = strings.TrimSpace(c.PromptHint)
	c.ColorFrom = strings.ToUpper(strings.TrimSpace(c.ColorFrom))
	c.ColorTo = strings.ToUpper(strings.TrimSpace(c.ColorTo))
	if c.ColorFrom == "" {
		c.ColorFrom = "#8E8E93"
	}
	if c.ColorTo == "" {
		c.ColorTo = c.ColorFrom
	}
}

func (c CatalogItem) Validate() error {
	switch {
	case !c.Kind.Valid():
		return Invalid("Неизвестный раздел каталога")
	case !slugRe.MatchString(c.Slug):
		return Invalid("Код: латиница, цифры и _, от 2 до 40 символов")
	case c.Title == "" || utf8.RuneCountInString(c.Title) > 40:
		return Invalid("Название: от 1 до 40 символов")
	case utf8.RuneCountInString(c.Subtitle) > 60:
		return Invalid("Подзаголовок: до 60 символов")
	case utf8.RuneCountInString(c.Emoji) > 8:
		return Invalid("Эмодзи: один символ")
	case utf8.RuneCountInString(c.PromptHint) > 300:
		return Invalid("Подсказка для модели: до 300 символов")
	case !colorRe.MatchString(c.ColorFrom) || !colorRe.MatchString(c.ColorTo):
		return Invalid("Цвета в формате #RRGGBB")
	}
	return nil
}

// Catalog is what the app needs to render the song wizard.
type Catalog struct {
	Occasions []CatalogItem `json:"occasions"`
	Genres    []CatalogItem `json:"genres"`
	Voices    []CatalogItem `json:"voices"`
	Moods     []CatalogItem `json:"moods"`
}

func (c Catalog) Find(kind Kind, slug string) (CatalogItem, bool) {
	var list []CatalogItem
	switch kind {
	case KindOccasion:
		list = c.Occasions
	case KindGenre:
		list = c.Genres
	case KindVoice:
		list = c.Voices
	case KindMood:
		list = c.Moods
	}
	for _, item := range list {
		if item.Slug == slug {
			return item, true
		}
	}
	return CatalogItem{}, false
}

// QuotaTest marks songs generated from the admin panel: no quota, no analytics.
const QuotaTest = "test"

type Status string

const (
	StatusQueued        Status = "queued"
	StatusWritingLyrics Status = "writing_lyrics"
	StatusComposing     Status = "composing"
	StatusReady         Status = "ready"
	StatusFailed        Status = "failed"
)

func (s Status) Active() bool {
	return s == StatusQueued || s == StatusWritingLyrics || s == StatusComposing
}

type Song struct {
	ID            string     `json:"id"`
	UserID        string     `json:"-"`
	Status        Status     `json:"status"`
	Occasion      string     `json:"occasion"`
	RecipientName string     `json:"recipient_name"`
	Relation      string     `json:"relation"`
	Details       string     `json:"details"`
	Genre         string     `json:"genre"`
	Voice         string     `json:"voice"`
	Mood          string     `json:"mood"`
	LyricsSource  string     `json:"lyrics_source"`
	Title         string     `json:"title"`
	Lyrics        string     `json:"lyrics"`
	MusicPrompt   string     `json:"-"`
	Provider      string     `json:"-"`
	ProviderJobID string     `json:"-"`
	AudioPath     string     `json:"-"`
	AudioURL      string     `json:"audio_url"`
	DurationSec   int        `json:"duration_sec"`
	ColorFrom     string     `json:"color_from"`
	ColorTo       string     `json:"color_to"`
	QuotaSource   string     `json:"quota_source"`
	Error         string     `json:"error,omitempty"`
	IsFavorite    bool       `json:"is_favorite"`
	Attempts      int        `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

// CreateSong is the request from the app.
type CreateSong struct {
	Occasion      string `json:"occasion"`
	RecipientName string `json:"recipient_name"`
	Relation      string `json:"relation"`
	Details       string `json:"details"`
	Genre         string `json:"genre"`
	Voice         string `json:"voice"`
	Mood          string `json:"mood"`
	CustomLyrics  string `json:"custom_lyrics"`
}

func (c *CreateSong) Normalize() {
	c.Occasion = strings.TrimSpace(c.Occasion)
	c.RecipientName = collapseSpaces(c.RecipientName)
	c.Relation = collapseSpaces(c.Relation)
	c.Details = strings.TrimSpace(c.Details)
	c.Genre = strings.TrimSpace(c.Genre)
	c.Voice = strings.TrimSpace(c.Voice)
	c.Mood = strings.TrimSpace(c.Mood)
	c.CustomLyrics = strings.TrimSpace(c.CustomLyrics)
}

func (c CreateSong) Validate(catalog Catalog) error {
	switch {
	case c.RecipientName == "":
		return Invalid("Напишите, для кого песня")
	case utf8.RuneCountInString(c.RecipientName) > 40:
		return Invalid("Имя слишком длинное — до 40 символов")
	case utf8.RuneCountInString(c.Relation) > 40:
		return Invalid("«Кто он вам» — до 40 символов")
	case utf8.RuneCountInString(c.Details) > 600:
		return Invalid("Рассказ о человеке — до 600 символов")
	case c.CustomLyrics != "" && utf8.RuneCountInString(c.CustomLyrics) < 40:
		return Invalid("Свой текст песни — хотя бы пара строк (от 40 символов)")
	case utf8.RuneCountInString(c.CustomLyrics) > 3000:
		return Invalid("Свой текст песни — до 3000 символов")
	}
	checks := []struct {
		kind Kind
		slug string
		msg  string
	}{
		{KindOccasion, c.Occasion, "Выберите повод"},
		{KindGenre, c.Genre, "Выберите жанр"},
		{KindVoice, c.Voice, "Выберите голос"},
		{KindMood, c.Mood, "Выберите настроение"},
	}
	for _, check := range checks {
		if _, ok := catalog.Find(check.kind, check.slug); !ok {
			return Invalid(check.msg)
		}
	}
	return nil
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// ValidationError carries a message safe to show to people.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func Invalid(msg string) error { return &ValidationError{Message: msg} }

var (
	ErrNotFound      = errors.New("not found")
	ErrQuotaExceeded = errors.New("quota exceeded")
	ErrTooManyActive = errors.New("too many active songs")
	ErrStillWorking  = errors.New("song is still being generated")
	ErrDuplicateSlug = errors.New("duplicate slug")
)
