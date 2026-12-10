package devices

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type ctxKey struct{}

// FromContext returns the device that Middleware checked.
func FromContext(ctx context.Context) (AuthInfo, bool) {
	a, ok := ctx.Value(ctxKey{}).(AuthInfo)
	return a, ok
}

// Middleware checks "Authorization: Bearer vw_..." against the devices table.
// A device that is switched off is refused. A good device gets last_seen_at
// updated, even if its reading is rejected later: it is alive.
func Middleware(store Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || !strings.HasPrefix(token, tokenPrefix) {
				deny(w, "missing or invalid device token")
				return
			}
			info, err := store.Authenticate(r.Context(), HashToken(token))
			if errors.Is(err, ErrNotFound) {
				deny(w, "missing or invalid device token")
				return
			}
			if err != nil {
				log.Printf("devices: authenticate: %v", err)
				httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
				return
			}
			if !info.Active {
				deny(w, "this device is switched off")
				return
			}
			if err := store.Touch(r.Context(), info.DeviceID); err != nil {
				log.Printf("devices: touch: %v", err) // not worth failing the request
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, info)))
		})
	}
}

func deny(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.WriteError(w, http.StatusUnauthorized, msg)
}
