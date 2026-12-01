package auth

import (
	"net/http"

	"napev/pkg/httpx"
)

// Headers set by the gateway after it verifies the token. The gateway strips any
// client-supplied values, and services additionally require the internal token.
const (
	HeaderUserID   = "X-User-ID"
	HeaderUserRole = "X-User-Role"
)

// UserID returns the authenticated caller id, or "" for anonymous requests.
func UserID(r *http.Request) string {
	return r.Header.Get(HeaderUserID)
}

// RequireUser allows requests proxied by the gateway for a signed-in user.
func RequireUser(internalToken string, next http.HandlerFunc) http.Handler {
	return httpx.RequireInternal(internalToken, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderUserID) == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "Нужно войти в аккаунт")
			return
		}
		next(w, r)
	}))
}

// RequireAdmin allows requests proxied by the gateway for an administrator.
func RequireAdmin(internalToken string, next http.HandlerFunc) http.Handler {
	return httpx.RequireInternal(internalToken, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderUserID) == "" || r.Header.Get(HeaderUserRole) != RoleAdmin {
			httpx.WriteError(w, http.StatusForbidden, "forbidden", "Только для администраторов")
			return
		}
		next(w, r)
	}))
}

// Internal allows service-to-service calls and gateway-proxied public calls.
func Internal(internalToken string, next http.HandlerFunc) http.Handler {
	return httpx.RequireInternal(internalToken, next)
}
