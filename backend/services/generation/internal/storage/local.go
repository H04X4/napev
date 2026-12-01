// Package storage keeps generated audio files. Local disk is used by default;
// the interface is small enough to back with S3-compatible storage (Yandex Object Storage).
package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Storage interface {
	// Save stores the stream under name and returns the public path (e.g. /media/<name>) and size.
	Save(ctx context.Context, name string, r io.Reader) (publicPath string, size int64, err error)
	// Delete removes a file by its public path; a missing file is not an error.
	Delete(ctx context.Context, publicPath string) error
	Handler() http.Handler
}

const maxAudioBytes = 60 << 20

var fileNameRe = regexp.MustCompile(`^[0-9a-f-]{36}\.(mp3|m4a|wav|flac|ogg)$`)

type Local struct {
	dir string
}

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create media dir: %w", err)
	}
	return &Local{dir: dir}, nil
}

func (l *Local) Save(_ context.Context, name string, r io.Reader) (string, int64, error) {
	if !fileNameRe.MatchString(name) {
		return "", 0, fmt.Errorf("storage: invalid file name %q", name)
	}
	tmp, err := os.CreateTemp(l.dir, ".upload-*")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(tmp.Name())

	size, err := io.Copy(tmp, io.LimitReader(r, maxAudioBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	if size > maxAudioBytes {
		return "", 0, fmt.Errorf("storage: audio larger than %d bytes", maxAudioBytes)
	}
	if size < 1024 {
		return "", 0, fmt.Errorf("storage: audio suspiciously small (%d bytes)", size)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(l.dir, name)); err != nil {
		return "", 0, err
	}
	return "/media/" + name, size, nil
}

func (l *Local) Delete(_ context.Context, publicPath string) error {
	name := strings.TrimPrefix(publicPath, "/media/")
	if !fileNameRe.MatchString(name) {
		return fmt.Errorf("storage: invalid file name %q", name)
	}
	if err := os.Remove(filepath.Join(l.dir, name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Handler serves /media/<file> with Range support (the player seeks with Range requests).
func (l *Local) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/media/")
		if !fileNameRe.MatchString(name) {
			http.NotFound(w, r)
			return
		}
		contentType := map[string]string{
			".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav", ".flac": "audio/flac", ".ogg": "audio/ogg",
		}[filepath.Ext(name)]
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(l.dir, name))
	})
}

// WAVDuration reads the duration of a PCM WAV file from its header.
func WAVDuration(header []byte, size int64) int {
	if len(header) < 44 || string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return 0
	}
	byteRate := int64(header[28]) | int64(header[29])<<8 | int64(header[30])<<16 | int64(header[31])<<24
	if byteRate == 0 {
		return 0
	}
	return int((size - 44) / byteRate)
}
