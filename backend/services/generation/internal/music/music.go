// Package music turns lyrics and an arrangement prompt into audio through a
// pluggable provider. Providers are asynchronous: Submit returns a job id,
// Status is polled until the job finishes, Download fetches the result.
package music

import (
	"context"
	"errors"
	"io"
)

type Request struct {
	IdempotencyKey string
	Title          string
	Lyrics         string
	Prompt         string
	DurationSec    int
	Genre          string
	Mood           string
	Voice          string
}

type State int

const (
	StatePending State = iota
	StateSucceeded
	StateFailed
)

type JobStatus struct {
	State       State
	AudioURL    string
	DurationSec int
	Error       string
}

type Provider interface {
	Name() string
	Submit(ctx context.Context, req Request) (jobID string, err error)
	Status(ctx context.Context, jobID string) (JobStatus, error)
	// Download returns the audio stream and its file extension (mp3, wav, ...).
	Download(ctx context.Context, audioURL string) (io.ReadCloser, string, error)
}

// PermanentError marks failures that retrying will not fix (bad input, no balance).
type PermanentError struct {
	Err     error
	Message string // safe to show to the person
}

func (e *PermanentError) Error() string { return e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

func Permanent(message string, err error) error {
	return &PermanentError{Err: err, Message: message}
}

func IsPermanent(err error) (*PermanentError, bool) {
	var p *PermanentError
	ok := errors.As(err, &p)
	return p, ok
}
