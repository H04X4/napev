// Package domain describes analytics events and the admin dashboard report.
package domain

import "time"

// Events the mobile app may send. Server-side events come only from services.
var ClientEventTypes = map[string]bool{
	"app.opened":           true,
	"onboarding.completed": true,
	"onboarding.skipped":   true,
	"auth.viewed":          true,
	"create.started":       true,
	"paywall.viewed":       true,
	"song.played":          true,
	"song.shared":          true,
}

type Event struct {
	Type       string         `json:"type"`
	UserID     string         `json:"user_id,omitempty"`
	DeviceID   string         `json:"device_id,omitempty"`
	Props      map[string]any `json:"props,omitempty"`
	OccurredAt time.Time      `json:"occurred_at"`
}

type Period struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Days int       `json:"days"`
}

type KPI struct {
	Value    float64 `json:"value"`
	Previous float64 `json:"previous"`
}

type KPIs struct {
	NewUsers       KPI `json:"new_users"`
	ActiveUsers    KPI `json:"active_users"`
	SongsRequested KPI `json:"songs_requested"`
	SongsReady     KPI `json:"songs_ready"`
	SuccessRate    KPI `json:"success_rate"`
	RevenueRub     KPI `json:"revenue_rub"`
	Purchases      KPI `json:"purchases"`
	PayingUsers    KPI `json:"paying_users"`
	Conversion     KPI `json:"conversion"`
	ARPPU          KPI `json:"arppu_rub"`
	PaidShare      KPI `json:"paid_share"`
	AvgReadySec    KPI `json:"avg_ready_sec"`
}

type DayPoint struct {
	Date        string  `json:"date"`
	NewUsers    int     `json:"new_users"`
	ActiveUsers int     `json:"active_users"`
	Songs       int     `json:"songs"`
	SongsReady  int     `json:"songs_ready"`
	SongsFailed int     `json:"songs_failed"`
	FreeSongs   int     `json:"free_songs"`
	PaidSongs   int     `json:"paid_songs"`
	RevenueRub  float64 `json:"revenue_rub"`
	Purchases   int     `json:"purchases"`
}

type Bucket struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type FunnelStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Overview struct {
	Period       Period       `json:"period"`
	Timezone     string       `json:"timezone"`
	KPIs         KPIs         `json:"kpis"`
	Series       []DayPoint   `json:"series"`
	Occasions    []Bucket     `json:"occasions"`
	Genres       []Bucket     `json:"genres"`
	Moods        []Bucket     `json:"moods"`
	Voices       []Bucket     `json:"voices"`
	Providers    []Bucket     `json:"providers"`
	HourOfDay    []Bucket     `json:"hour_of_day"`
	Funnel       []FunnelStep `json:"funnel"`
	GeneratedAt  time.Time    `json:"generated_at"`
	QuotaBlocked int          `json:"quota_blocked"`
}
