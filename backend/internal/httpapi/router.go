package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/alerts"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/auth"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/devices"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/events"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/patients"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/readings"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/scores"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/ward"
)

// Pinger is anything that can check if the database is alive.
// The pgx pool satisfies it, and tests can use a fake.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps is everything the router needs. Each group of routes is only added
// when its handler is set, so the health check can be tested on its own.
type Deps struct {
	DB       Pinger
	Auth     *auth.Handler
	Tokens   *auth.TokenManager
	Patients *patients.Handler
	Devices  *devices.Handler
	Readings *readings.Handler
	Scores   *scores.Handler
	Alerts   *alerts.Handler
	Ward     *ward.Handler
	Events   *events.Hub

	// DeviceStore checks device tokens on POST /readings.
	DeviceStore devices.Store

	// Browser origins allowed to call the API, like http://localhost:3000
	CORSOrigins []string
}

func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler(d.DB))

	if d.Auth != nil {
		mux.HandleFunc("POST /auth/register", d.Auth.Register)
		mux.HandleFunc("POST /auth/login", d.Auth.Login)
		mux.Handle("GET /auth/me", auth.Middleware(d.Tokens)(http.HandlerFunc(d.Auth.Me)))
	}

	if d.Tokens != nil {
		requireLogin := auth.Middleware(d.Tokens)
		if d.Patients != nil {
			patients.Routes(mux, d.Patients, requireLogin)
		}
		if d.Devices != nil {
			devices.Routes(mux, d.Devices, requireLogin)
		}
		if d.Readings != nil && d.DeviceStore != nil {
			readings.Routes(mux, d.Readings, requireLogin, devices.Middleware(d.DeviceStore))
		}
		if d.Scores != nil {
			scores.Routes(mux, d.Scores, requireLogin)
		}
		if d.Alerts != nil {
			alerts.Routes(mux, d.Alerts, requireLogin)
		}
		if d.Ward != nil {
			ward.Routes(mux, d.Ward, requireLogin)
		}
		if d.Events != nil {
			events.Routes(mux, d.Events, requireLogin)
		}
	}
	return CORS(d.CORSOrigins)(mux)
}

func healthHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":   "degraded",
				"database": "down",
			})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":   "ok",
			"database": "up",
		})
	}
}
