package scores

import (
	"log"
	"net/http"
	"strconv"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

// Routes adds GET /patients/{id}/scores (staff only).
func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("GET /patients/{id}/scores", requireLogin(http.HandlerFunc(h.List)))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.IsUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "patient not found")
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			httpx.WriteError(w, http.StatusBadRequest, "limit must be a number from 1 to 500")
			return
		}
		limit = n
	}
	list, err := h.store.ListByPatient(r.Context(), id, limit)
	if err != nil {
		log.Printf("scores: list: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if list == nil {
		list = []Score{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]Score{"scores": list})
}
