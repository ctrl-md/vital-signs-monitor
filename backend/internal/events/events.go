// Package events pushes live updates to staff browsers with Server-Sent Events (SSE).
// One process, in memory. Fine for a single server. A second server would need Redis or similar.
package events

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// Kinds of event.
const (
	Reading      = "reading"       // a new reading was saved and scored
	AlertRaised  = "alert"         // a new alert (also an escalation or a reminder)
	AlertUpdated = "alert_updated" // a nurse acknowledged or resolved one
	PatientEdit  = "patient"       // a patient was added, moved or discharged
)

// Event only says what happened and to whom. The browser fetches the details
// itself through the normal (logged in) API, so no patient data travels here.
type Event struct {
	Kind      string    `json:"kind"`
	PatientID string    `json:"patient_id"`
	AlertID   string    `json:"alert_id,omitempty"`
	At        time.Time `json:"at"`
}

const bufferSize = 64

type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

// Subscribe returns a channel of events and a function that stops it.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, bufferSize)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, ch)
			h.mu.Unlock()
		})
	}
}

// Publish never blocks. If a browser is too slow and its buffer is full, it
// misses that event. The dashboard also reloads on a timer, so it catches up.
func (h *Hub) Publish(kind, patientID, alertID string) {
	ev := Event{Kind: kind, PatientID: patientID, AlertID: alertID, At: time.Now().UTC()}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// heartbeat keeps proxies from closing a quiet connection.
const heartbeat = 20 * time.Second

// Routes adds GET /events (staff only).
func Routes(mux *http.ServeMux, h *Hub, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("GET /events", requireLogin(http.HandlerFunc(h.serve)))
}

func (h *Hub) serve(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // tell nginx not to hold the stream back
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		log.Printf("events: streaming not supported: %v", err)
		return
	}

	ch, cancel := h.Subscribe()
	defer cancel()
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			data, _ := json.Marshal(ev)
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Kind, data); err != nil {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
