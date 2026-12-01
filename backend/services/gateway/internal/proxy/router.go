// Package proxy is the public entry point: it matches routes, authenticates the
// caller, and forwards the request to the owning service.
package proxy

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"time"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/services/gateway/internal/ratelimit"
)

type Access int

const (
	Public   Access = iota // no token needed
	Optional               // token used if present (analytics from signed-out app)
	User                   // app user token
	Admin                  // admin panel token
)

type Route struct {
	Prefix   string
	Upstream string
	Access   Access
	// Strict routes (sign-in, admin login) get a much smaller rate limit.
	Strict bool
}

type Options struct {
	InternalToken string
	CORSOrigins   []string
	TrustProxy    bool
	RateRPS       float64
	RateBurst     int
}

type Router struct {
	routes  []Route
	proxies map[string]*httputil.ReverseProxy
	tokens  *auth.Tokens
	opts    Options
	log     *slog.Logger
	general *ratelimit.Limiter
	strict  *ratelimit.Limiter
}

func New(routes []Route, tokens *auth.Tokens, log *slog.Logger, opts Options) (*Router, error) {
	r := &Router{
		routes:  routes,
		proxies: map[string]*httputil.ReverseProxy{},
		tokens:  tokens,
		opts:    opts,
		log:     log,
		general: ratelimit.New(opts.RateRPS, opts.RateBurst),
		strict:  ratelimit.New(0.2, 10),
	}
	// Longest prefix wins regardless of declaration order.
	slices.SortStableFunc(r.routes, func(a, b Route) int { return len(b.Prefix) - len(a.Prefix) })

	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	for _, route := range r.routes {
		if _, ok := r.proxies[route.Upstream]; ok {
			continue
		}
		target, err := url.Parse(route.Upstream)
		if err != nil {
			return nil, err
		}
		r.proxies[route.Upstream] = &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.SetXForwarded()
			},
			Transport: transport,
			ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
				log.Error("upstream unavailable", "upstream", target.Host, "path", req.URL.Path, "err", err)
				httpx.WriteError(w, http.StatusBadGateway, "upstream_unavailable", "Сервис временно недоступен. Попробуйте через минуту.")
			},
		}
	}
	return r, nil
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if r.cors(w, req) {
		return
	}
	if req.URL.Path == "/healthz" {
		httpx.Health(w, req)
		return
	}

	route, ok := r.match(req.URL.Path)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Нет такого адреса")
		return
	}

	ip := r.clientIP(req)
	if !r.general.Allow(ip) || (route.Strict && req.Method == http.MethodPost && !r.strict.Allow(ip)) {
		w.Header().Set("Retry-After", "10")
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов. Подождите немного.")
		return
	}

	// Never trust identity headers from the internet.
	req.Header.Del(auth.HeaderUserID)
	req.Header.Del(auth.HeaderUserRole)
	req.Header.Del(httpx.HeaderInternalToken)

	if !r.authenticate(w, req, route.Access) {
		return
	}
	req.Header.Set(httpx.HeaderInternalToken, r.opts.InternalToken)
	r.proxies[route.Upstream].ServeHTTP(w, req)
}

func (r *Router) match(path string) (Route, bool) {
	if strings.HasPrefix(path, "/internal") || strings.Contains(path, "..") {
		return Route{}, false
	}
	for _, route := range r.routes {
		if path == route.Prefix || strings.HasPrefix(path, strings.TrimSuffix(route.Prefix, "/")+"/") {
			return route, true
		}
	}
	return Route{}, false
}

func (r *Router) authenticate(w http.ResponseWriter, req *http.Request, access Access) bool {
	if access == Public {
		return true
	}
	token, hasToken := bearer(req)
	if !hasToken {
		if access == Optional {
			return true
		}
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "Нужно войти в аккаунт")
		return false
	}

	audience := auth.AudienceApp
	if access == Admin {
		audience = auth.AudienceAdmin
	}
	claims, err := r.tokens.Verify(token, audience)
	if err != nil {
		if access == Optional {
			return true
		}
		if errors.Is(err, auth.ErrTokenExpired) {
			httpx.WriteError(w, http.StatusUnauthorized, "token_expired", "Сессия истекла")
		} else {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "Нужно войти в аккаунт")
		}
		return false
	}
	if access == Admin && claims.Role != auth.RoleAdmin {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "Только для администраторов")
		return false
	}
	req.Header.Set(auth.HeaderUserID, claims.Subject)
	req.Header.Set(auth.HeaderUserRole, claims.Role)
	return true
}

func bearer(req *http.Request) (string, bool) {
	h := req.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:]), true
	}
	return "", false
}

// cors answers preflight requests for the admin panel origin. Returns true when handled.
func (r *Router) cors(w http.ResponseWriter, req *http.Request) bool {
	origin := req.Header.Get("Origin")
	if origin == "" || !slices.Contains(r.opts.CORSOrigins, origin) {
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origin)
	h.Add("Vary", "Origin")
	if req.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func (r *Router) clientIP(req *http.Request) string {
	if r.opts.TrustProxy {
		// nginx overwrites X-Real-IP with the peer address; X-Forwarded-For can carry client-made entries.
		if real := strings.TrimSpace(req.Header.Get("X-Real-IP")); real != "" {
			return real
		}
		if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}
