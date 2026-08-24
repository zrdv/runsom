package httptransport

import (
	"crypto/subtle"
	"net/http"
)

func (h *Handler) authenticate(next http.Handler) http.Handler {
	if h.apiBearerToken == "" {
		return next
	}

	expectedAuthorization := []byte("Bearer " + h.apiBearerToken)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(authorization, expectedAuthorization) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "unauthorized", "valid Bearer token is required")
			return
		}

		next.ServeHTTP(w, r)
	})
}
