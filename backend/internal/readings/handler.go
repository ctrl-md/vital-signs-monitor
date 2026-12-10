package readings

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/devices"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type Handler struct {
	store Store
	now   func() time.Time

	// OnNew is called after a reading is saved. It scores the reading and
	// raises alerts. The context lives on if the sender hangs up, because the
	// reading is already saved and its score should be too. Errors are the
	// callback's to log: the sender gets 201 either way.
	OnNew func(ctx context.Context, r Reading)
}

func NewHandler(s Store) *Handler { return &Handler{store: s, now: time.Now} }

// Routes adds the reading routes.
//
//	POST /readings                    device token  (what the wearable calls)
//	POST /patients/{id}/readings      staff login   (a nurse types in a reading)
//	GET  /patients/{id}/readings      staff login   (history, newest first)
//	GET  /readings/latest             staff login   (newest per active patient)
func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler, requireDevice func(http.Handler) http.Handler) {
	mux.Handle("POST /readings", requireDevice(http.HandlerFunc(h.Ingest)))
	mux.Handle("POST /patients/{id}/readings", requireLogin(http.HandlerFunc(h.Manual)))
	mux.Handle("GET /patients/{id}/readings", requireLogin(http.HandlerFunc(h.List)))
	mux.Handle("GET /readings/latest", requireLogin(http.HandlerFunc(h.Latest)))
}

// Ingest takes a reading from a device. The patient comes from the device's
// assignment, never from the request, so a device cannot write to someone else.
func (h *Handler) Ingest(w http.ResponseWriter, r *http.Request) {
	dev, ok := devices.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "missing or invalid device token")
		return
	}
	if dev.PatientID == nil {
		httpx.WriteError(w, http.StatusConflict, "this device is not assigned to a patient")
		return
	}
	if !dev.PatientActive {
		httpx.WriteError(w, http.StatusConflict, "the patient on this device was discharged")
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	devID := dev.DeviceID
	h.save(w, r, in, *dev.PatientID, &devID, "device")
}

// Manual lets a nurse enter a reading by hand (for example a manual BP).
func (h *Handler) Manual(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	h.save(w, r, in, id, nil, "manual")
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request, in Input, patientID string, deviceID *string, source string) {
	at, err := in.Validate(h.now())
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	rd, err := h.store.Insert(r.Context(), NewReading{
		PatientID: patientID, DeviceID: deviceID, Source: source,
		HeartRate: in.HeartRate, SpO2: in.SpO2, TemperatureC: roundTemp(in.TemperatureC),
		RespRate: in.RespRate, SystolicBP: in.SystolicBP, DiastolicBP: in.DiastolicBP,
		RecordedAt: at,
	})
	if errors.Is(err, ErrPatientNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	if err != nil {
		log.Printf("readings: insert: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if h.OnNew != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		h.OnNew(ctx, rd)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]Reading{"reading": rd})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			httpx.WriteError(w, http.StatusBadRequest, "limit must be a number from 1 to 1000")
			return
		}
		limit = n
	}
	var since *time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "since must be a time like 2026-01-31T08:00:00Z")
			return
		}
		since = &t
	}
	list, err := h.store.ListByPatient(r.Context(), id, since, limit)
	if err != nil {
		log.Printf("readings: list: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Reading{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Reading{"readings": list})
}

func (h *Handler) Latest(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.LatestPerPatient(r.Context())
	if err != nil {
		log.Printf("readings: latest: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Reading{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Reading{"readings": list})
}
