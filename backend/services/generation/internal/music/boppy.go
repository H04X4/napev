package music

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Boppy uses the Boppy.me API which wraps deAPI's ACE-Step model.
// The API is free, requires no authentication, and supports Russian vocals.
//
// Flow:
//  1. POST /api/generate  → {jobId, status: "pending"}
//  2. GET  /api/generate/jobs/{jobId}  → {status, progress, resultUrl}
//
// The API accepts lyrics with section markers ([Verse], [Chorus], etc.)
// and a caption describing the musical style.
type Boppy struct {
	BaseURL string
	Model   string
	BPM     int
	client  *http.Client
}

func NewBoppy(baseURL, model string, bpm int) *Boppy {
	if baseURL == "" {
		baseURL = "https://boppy.me"
	}
	if model == "" {
		model = "AceStep_1_5_XL_Turbo_INT8"
	}
	if bpm <= 0 {
		bpm = 120
	}
	return &Boppy{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
		BPM:     bpm,
		client:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (b *Boppy) Name() string { return "boppy" }

func (b *Boppy) Submit(ctx context.Context, req Request) (string, error) {
	duration := req.DurationSec
	if duration < 30 || duration > 180 {
		duration = 120
	}

	body := map[string]any{
		"caption":  req.Prompt,
		"lyrics":   req.Lyrics,
		"model":    b.Model,
		"duration": duration,
		"bpm":      b.BPM,
		"format":   "mp3",
	}

	raw, status, err := b.call(ctx, http.MethodPost, "/api/generate", body)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusTooManyRequests:
		return "", fmt.Errorf("boppy: rate limited")
	case status >= 400:
		return "", fmt.Errorf("boppy: submit status %d: %s", status, truncate(raw))
	}

	var resp struct {
		JobID  string `json:"jobId"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("boppy: decode submit: %w: %s", err, truncate(raw))
	}
	if resp.JobID == "" {
		return "", fmt.Errorf("boppy: no job id in response: %s", truncate(raw))
	}
	return resp.JobID, nil
}

func (b *Boppy) Status(ctx context.Context, jobID string) (JobStatus, error) {
	raw, status, err := b.call(ctx, http.MethodGet, "/api/generate/jobs/"+url.PathEscape(jobID), nil)
	if err != nil {
		return JobStatus{}, err
	}
	if status == http.StatusNotFound {
		return JobStatus{}, Permanent("Задача генерации потерялась", fmt.Errorf("boppy: job %s not found", jobID))
	}
	if status >= 300 {
		return JobStatus{}, fmt.Errorf("boppy: job status %d: %s", status, truncate(raw))
	}

	var resp struct {
		Status    string `json:"status"`
		Progress  int    `json:"progress"`
		ResultURL string `json:"resultUrl"`
		AudioURL  string `json:"audioUrl"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return JobStatus{}, fmt.Errorf("boppy: decode status: %w: %s", err, truncate(raw))
	}

	switch strings.ToLower(resp.Status) {
	case "done", "completed", "succeeded":
		audio := resp.ResultURL
		if audio == "" {
			audio = resp.AudioURL
		}
		if audio == "" {
			return JobStatus{}, fmt.Errorf("boppy: job %s done without audio: %s", jobID, truncate(raw))
		}
		return JobStatus{State: StateSucceeded, AudioURL: audio}, nil
	case "failed", "error", "cancelled":
		msg := resp.Error
		if msg == "" {
			msg = "generation failed"
		}
		return JobStatus{State: StateFailed, Error: msg}, nil
	default: // pending, processing
		return JobStatus{State: StatePending}, nil
	}
}

func (b *Boppy) Download(ctx context.Context, audioURL string) (io.ReadCloser, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, audioURL, nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("boppy download: %w", err)
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, "", fmt.Errorf("boppy download: status %d", resp.StatusCode)
	}
	return resp.Body, audioExtension(audioURL, resp.Header.Get("Content-Type")), nil
}

func (b *Boppy) call(ctx context.Context, method, apiPath string, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.BaseURL+apiPath, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("boppy %s %s: %w", method, apiPath, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return raw, resp.StatusCode, err
}

var audioExts = []string{".mp3", ".m4a", ".wav", ".flac", ".ogg"}

func audioExtension(link, contentType string) string {
	if u, err := url.Parse(link); err == nil {
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
		for _, a := range audioExts {
			if ext == a {
				return ext
			}
		}
	}
	switch {
	case strings.Contains(contentType, "wav"):
		return "wav"
	case strings.Contains(contentType, "flac"):
		return "flac"
	case strings.Contains(contentType, "ogg"):
		return "ogg"
	case strings.Contains(contentType, "mp4"), strings.Contains(contentType, "m4a"):
		return "m4a"
	default:
		return "mp3"
	}
}

func truncate(raw []byte) string {
	if len(raw) > 500 {
		return string(raw[:500]) + "…"
	}
	return string(raw)
}
