package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"napev/pkg/httpx"
)

// Upstream names a service for the system status page.
type Upstream struct {
	Name string
	URL  string
}

type serviceStatus struct {
	Name      string            `json:"name"`
	OK        bool              `json:"ok"`
	LatencyMs int64             `json:"latency_ms"`
	Error     string            `json:"error,omitempty"`
	Info      map[string]string `json:"info,omitempty"`
}

// AdminOnly exposes a gateway-local handler to authenticated admins.
func (r *Router) AdminOnly(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.Header.Del(httpx.HeaderInternalToken)
		if !r.authenticate(w, req, Admin) {
			return
		}
		next(w, req)
	})
}

// SystemStatus checks every service's health and reads which providers are active.
func (r *Router) SystemStatus(upstreams []Upstream) http.HandlerFunc {
	client := &http.Client{Timeout: 3 * time.Second}
	return func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
		defer cancel()

		results := make([]serviceStatus, len(upstreams))
		var wg sync.WaitGroup
		for i, up := range upstreams {
			wg.Add(1)
			go func() {
				defer wg.Done()
				st := serviceStatus{Name: up.Name}
				start := time.Now()
				if err := r.get(ctx, client, up.URL+"/healthz", nil); err != nil {
					st.Error = err.Error()
				} else {
					st.OK = true
				}
				st.LatencyMs = time.Since(start).Milliseconds()
				if st.OK {
					var info map[string]string
					if r.get(ctx, client, up.URL+"/internal/info", &info) == nil {
						st.Info = info
					}
				}
				results[i] = st
			}()
		}
		wg.Wait()

		allOK := true
		for _, s := range results {
			allOK = allOK && s.OK
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"ok":         allOK,
			"services":   append([]serviceStatus{{Name: "gateway", OK: true}}, results...),
			"checked_at": time.Now().UTC(),
		})
	}
}

func (r *Router) get(ctx context.Context, client *http.Client, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set(httpx.HeaderInternalToken, r.opts.InternalToken)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &httpx.APIError{Status: resp.StatusCode, Code: "unhealthy", Message: resp.Status}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
