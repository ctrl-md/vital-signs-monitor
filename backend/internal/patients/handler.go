package patients

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type Handler struct {
	store Store

	// OnChange is called after a patient is added or changed. OnDischarge is
	// called when a patient is discharged. Both are optional.
	OnChange    func(patientID string)
	OnDischarge func(ctx context.Context, patientID string)
}

func NewHandler(s Store) *Handler { return &Handler{store: s} }

// Routes adds the patient routes. requireLogin is the staff login middleware.
func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("POST /patients", requireLogin(http.HandlerFunc(h.Create)))
	mux.Handle("GET /patients", requireLogin(http.HandlerFunc(h.List)))
	mux.Handle("GET /patients/{id}", requireLogin(http.HandlerFunc(h.Get)))
	mux.Handle("PATCH /patients/{id}", requireLogin(http.HandlerFunc(h.Update)))
}

var identifierRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,31}$`)

type createRequest struct {
	Identifier  string  `json:"identifier"`
	FullName    string  `json:"full_name"`
	DateOfBirth *string `json:"date_of_birth"`
	Sex         *string `json:"sex"`
	Ward        string  `json:"ward"`
	Bed         string  `json:"bed"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	in := NewPatient{
		Identifier: strings.TrimSpace(req.Identifier),
		FullName:   strings.TrimSpace(req.FullName),
		Ward:       strings.TrimSpace(req.Ward),
		Bed:        strings.TrimSpace(req.Bed),
	}
	if !identifierRe.MatchString(in.Identifier) {
		httpx.WriteError(w, http.StatusBadRequest, "identifier is required: 2 to 32 letters, numbers, - or _ (use a fake one like VW-0001)")
		return
	}
	if in.FullName == "" || len(in.FullName) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "full_name is required (up to 100 characters)")
		return
	}
	if len(in.Ward) > 50 || len(in.Bed) > 20 {
		httpx.WriteError(w, http.StatusBadRequest, "ward is up to 50 characters and bed up to 20")
		return
	}
	if req.DateOfBirth != nil && *req.DateOfBirth != "" {
		dob, err := time.Parse("2006-01-02", *req.DateOfBirth)
		if err != nil || dob.After(time.Now()) || dob.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) {
			httpx.WriteError(w, http.StatusBadRequest, "date_of_birth must be a real past date like 1980-04-23")
			return
		}
		in.DateOfBirth = req.DateOfBirth
	}
	if req.Sex != nil && *req.Sex != "" {
		if !validSex(*req.Sex) {
			httpx.WriteError(w, http.StatusBadRequest, "sex must be female, male or other")
			return
		}
		in.Sex = req.Sex
	}

	p, err := h.store.Create(r.Context(), in)
	if errors.Is(err, ErrIdentifierTaken) {
		httpx.WriteError(w, http.StatusConflict, "a patient with this identifier already exists")
		return
	}
	if err != nil {
		log.Printf("patients: create: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if h.OnChange != nil {
		h.OnChange(p.ID)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]Patient{"patient": p})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	f := Filter(r.URL.Query().Get("status"))
	switch f {
	case "":
		f = FilterActive
	case FilterActive, FilterDischarged, FilterAll:
	default:
		httpx.WriteError(w, http.StatusBadRequest, "status must be active, discharged or all")
		return
	}
	list, err := h.store.List(r.Context(), f)
	if err != nil {
		log.Printf("patients: list: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Patient{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Patient{"patients": list})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	p, err := h.store.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	if err != nil {
		log.Printf("patients: get: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]Patient{"patient": p})
}

type updateRequest struct {
	FullName *string `json:"full_name"`
	Ward     *string `json:"ward"`
	Bed      *string `json:"bed"`
	Active   *bool   `json:"active"` // false = discharge, true = re-admit
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	u := Update{Active: req.Active}
	if req.FullName != nil {
		n := strings.TrimSpace(*req.FullName)
		if n == "" || len(n) > 100 {
			httpx.WriteError(w, http.StatusBadRequest, "full_name cannot be empty (up to 100 characters)")
			return
		}
		u.FullName = &n
	}
	if req.Ward != nil {
		v := strings.TrimSpace(*req.Ward)
		if len(v) > 50 {
			httpx.WriteError(w, http.StatusBadRequest, "ward is up to 50 characters")
			return
		}
		u.Ward = &v
	}
	if req.Bed != nil {
		v := strings.TrimSpace(*req.Bed)
		if len(v) > 20 {
			httpx.WriteError(w, http.StatusBadRequest, "bed is up to 20 characters")
			return
		}
		u.Bed = &v
	}
	if u.FullName == nil && u.Ward == nil && u.Bed == nil && u.Active == nil {
		httpx.WriteError(w, http.StatusBadRequest, "nothing to update")
		return
	}

	p, err := h.store.Update(r.Context(), id, u)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	if err != nil {
		log.Printf("patients: update: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if u.Active != nil && !*u.Active && h.OnDischarge != nil {
		h.OnDischarge(r.Context(), p.ID)
	}
	if h.OnChange != nil {
		h.OnChange(p.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]Patient{"patient": p})
}

func validSex(s string) bool { return s == "female" || s == "male" || s == "other" }
