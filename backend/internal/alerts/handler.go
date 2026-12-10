package alerts

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/auth"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type Handler struct {
	store Store
	// OnChange is told when a nurse acknowledges or resolves an alert.
	OnChange func(kind, patientID, alertID string)
}

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("GET /alerts", requireLogin(http.HandlerFunc(h.List)))
	mux.Handle("POST /alerts/{id}/acknowledge", requireLogin(http.HandlerFunc(h.Acknowledge)))
	mux.Handle("POST /alerts/{id}/resolve", requireLogin(http.HandlerFunc(h.Resolve)))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := Filter{Status: q.Get("status"), PatientID: q.Get("patient_id"), Limit: 100}
	switch f.Status {
	case "":
		f.Status = "active"
	case "active", StatusOpen, StatusAcknowledged, StatusResolved, "all":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "status must be active, open, acknowledged, resolved or all")
		return
	}
	if f.PatientID != "" && !httpx.IsUUID(f.PatientID) {
		httpx.WriteError(w, http.StatusBadRequest, "patient_id must be a patient id")
		return
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			httpx.WriteError(w, http.StatusBadRequest, "limit must be a number from 1 to 500")
			return
		}
		f.Limit = n
	}
	list, err := h.store.List(r.Context(), f)
	if err != nil {
		log.Printf("alerts: list: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Alert{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Alert{"alerts": list})
}

func (h *Handler) Acknowledge(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, h.store.Acknowledge)
}

func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, h.store.Resolve)
}

func (h *Handler) act(w http.ResponseWriter, r *http.Request, do func(ctx context.Context, id, staffID string) (Alert, error)) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "alert not found")
		return
	}
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "missing token")
		return
	}
	a, err := do(r.Context(), id, claims.Subject)
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "alert not found")
	case errors.Is(err, ErrWrongState):
		httpx.WriteError(w, http.StatusConflict, "this alert was already handled")
	case err != nil:
		log.Printf("alerts: update: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
	default:
		if h.OnChange != nil {
			h.OnChange("alert_updated", a.PatientID, a.ID)
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]Alert{"alert": a})
	}
}
