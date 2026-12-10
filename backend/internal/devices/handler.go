package devices

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("POST /devices", requireLogin(http.HandlerFunc(h.Create)))
	mux.Handle("GET /devices", requireLogin(http.HandlerFunc(h.List)))
	mux.Handle("GET /devices/{id}", requireLogin(http.HandlerFunc(h.Get)))
	mux.Handle("PATCH /devices/{id}", requireLogin(http.HandlerFunc(h.Update)))
	mux.Handle("PUT /devices/{id}/patient", requireLogin(http.HandlerFunc(h.Assign)))
}

type createRequest struct {
	Name      string  `json:"name"`
	PatientID *string `json:"patient_id"`
}

// Create registers a device. The reply has the token. It is shown this one time.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 60 {
		httpx.WriteError(w, http.StatusBadRequest, "name is required (up to 60 characters)")
		return
	}
	if req.PatientID != nil && !httpx.IsUUID(*req.PatientID) {
		httpx.WriteError(w, http.StatusBadRequest, "patient_id must be a patient id")
		return
	}
	token, err := NewToken()
	if err != nil {
		log.Printf("devices: new token: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	d, err := h.store.Create(r.Context(), name, HashToken(token), req.PatientID)
	if errors.Is(err, ErrPatientNotFound) {
		httpx.WriteError(w, http.StatusBadRequest, "that patient does not exist")
		return
	}
	if err != nil {
		log.Printf("devices: create: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"device": d,
		"token":  token,
		"note":   "Copy this token now. It is not shown again.",
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.List(r.Context())
	if err != nil {
		log.Printf("devices: list: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Device{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Device{"devices": list})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "device not found")
		return
	}
	d, err := h.store.Get(r.Context(), id)
	h.reply(w, d, err, "get")
}

type updateRequest struct {
	Name   *string `json:"name"`
	Active *bool   `json:"active"`
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "device not found")
		return
	}
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	u := Update{Active: req.Active}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || len(n) > 60 {
			httpx.WriteError(w, http.StatusBadRequest, "name cannot be empty (up to 60 characters)")
			return
		}
		u.Name = &n
	}
	if u.Name == nil && u.Active == nil {
		httpx.WriteError(w, http.StatusBadRequest, "nothing to update")
		return
	}
	d, err := h.store.Update(r.Context(), id, u)
	h.reply(w, d, err, "update")
}

// Assign puts the device on a patient, or takes it off with {"patient_id": null}.
func (h *Handler) Assign(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "device not found")
		return
	}
	// A body without the key at all is a mistake, not "take it off".
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &raw); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	val, present := raw["patient_id"]
	if !present {
		httpx.WriteError(w, http.StatusBadRequest, "patient_id is required (use null to take the device off a patient)")
		return
	}
	var pid *string
	if err := json.Unmarshal(val, &pid); err != nil || (pid != nil && !httpx.IsUUID(*pid)) {
		httpx.WriteError(w, http.StatusBadRequest, "patient_id must be a patient id or null")
		return
	}
	d, err := h.store.Assign(r.Context(), id, pid)
	h.reply(w, d, err, "assign")
}

func (h *Handler) reply(w http.ResponseWriter, d Device, err error, op string) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "device not found")
	case errors.Is(err, ErrPatientNotFound):
		httpx.WriteError(w, http.StatusBadRequest, "that patient does not exist")
	case err != nil:
		log.Printf("devices: %s: %v", op, err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]Device{"device": d})
	}
}
