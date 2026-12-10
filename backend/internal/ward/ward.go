// Package ward builds the picture the dashboard shows: every patient in the
// ward with their newest vitals, score, live alert and device.
//
// The score here is worked out fresh from the vitals at this moment, not read
// from the database. If a wristband goes quiet, its numbers get old and drop
// out, and the screen says "no data". It never keeps showing a calm old "0".
package ward

import (
	"context"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/alerts"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/devices"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpx"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/patients"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/pipeline"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/readings"
)

// A device that has not called for this long is shown as offline.
const OnlineWindow = 2 * time.Minute

type Patients interface {
	List(ctx context.Context, f patients.Filter) ([]patients.Patient, error)
}
type Vitals interface {
	NewestVitals(ctx context.Context, patientID string, at time.Time) ([]readings.Vital, error)
}
type Alerts interface {
	List(ctx context.Context, f alerts.Filter) ([]alerts.Alert, error)
}
type Devices interface {
	List(ctx context.Context) ([]devices.Device, error)
}

type VitalView struct {
	Value      float64   `json:"value"`
	RecordedAt time.Time `json:"recorded_at"`
	AgeSeconds int       `json:"age_seconds"`
}

type ScoreView struct {
	Score    int                   `json:"score"`
	Level    news2.Level           `json:"level"`
	Parts    map[string]news2.Part `json:"parts"`
	Missing  []string              `json:"missing"`
	Critical []string              `json:"critical"`
}

type DeviceView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Online     bool       `json:"online"`
}

type Row struct {
	Patient patients.Patient `json:"patient"`
	// Vitals holds only the vitals that are fresh enough to count. A missing key means "not measured lately".
	Vitals map[string]VitalView `json:"vitals"`
	// HasData is false when no vital is fresh. The screen then says "no data" and not a score.
	HasData bool          `json:"has_data"`
	Score   ScoreView     `json:"score"`
	Alert   *alerts.Alert `json:"alert"`
	Device  *DeviceView   `json:"device"`
}

type Overview struct {
	GeneratedAt time.Time `json:"generated_at"`
	Patients    []Row     `json:"patients"`
}

type Service struct {
	Patients Patients
	Vitals   Vitals
	Alerts   Alerts
	Devices  Devices
	Now      func() time.Time
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	pats, err := s.Patients.List(ctx, patients.FilterActive)
	if err != nil {
		return Overview{}, err
	}
	live, err := s.Alerts.List(ctx, alerts.Filter{Status: "active", Limit: 500})
	if err != nil {
		return Overview{}, err
	}
	devs, err := s.Devices.List(ctx)
	if err != nil {
		return Overview{}, err
	}

	alertOf := map[string]*alerts.Alert{}
	for i := range live {
		// List is newest first, and a patient has one live alert, so first wins.
		if _, ok := alertOf[live[i].PatientID]; !ok {
			alertOf[live[i].PatientID] = &live[i]
		}
	}
	deviceOf := map[string]*DeviceView{}
	for _, d := range devs {
		if d.PatientID == nil || !d.Active {
			continue
		}
		v := &DeviceView{ID: d.ID, Name: d.Name, LastSeenAt: d.LastSeenAt,
			Online: d.LastSeenAt != nil && now.Sub(*d.LastSeenAt) <= OnlineWindow}
		// If a patient has two devices, show the one seen most recently.
		if prev, ok := deviceOf[*d.PatientID]; !ok || newer(v.LastSeenAt, prev.LastSeenAt) {
			deviceOf[*d.PatientID] = v
		}
	}

	rows := make([]Row, 0, len(pats))
	for _, p := range pats {
		vs, err := s.Vitals.NewestVitals(ctx, p.ID, now)
		if err != nil {
			return Overview{}, err
		}
		rows = append(rows, buildRow(p, vs, alertOf[p.ID], deviceOf[p.ID], now))
	}
	sortRows(rows)
	return Overview{GeneratedAt: now.UTC(), Patients: rows}, nil
}

func newer(a, b *time.Time) bool {
	if a == nil {
		return false
	}
	return b == nil || a.After(*b)
}

func buildRow(p patients.Patient, vs []readings.Vital, alert *alerts.Alert, dev *DeviceView, now time.Time) Row {
	snap, _ := news2.Snapshot(pipeline.ToObs(vs), now)
	res := news2.Score(snap)

	row := Row{Patient: p, Vitals: map[string]VitalView{}, Alert: alert, Device: dev}
	for _, v := range vs {
		age := now.Sub(v.At)
		if age < 0 || age > maxAge(v.Name) {
			continue
		}
		row.Vitals[v.Name] = VitalView{Value: v.Value, RecordedAt: v.At.UTC(), AgeSeconds: int(age / time.Second)}
	}
	row.HasData = len(row.Vitals) > 0
	row.Score = ScoreView{Score: res.Score, Level: res.Level, Parts: res.Parts, Missing: res.Missing, Critical: res.Critical}
	if res.Parts == nil {
		row.Score.Parts = map[string]news2.Part{}
	}
	if res.Missing == nil {
		row.Score.Missing = []string{}
	}
	if res.Critical == nil {
		row.Score.Critical = []string{}
	}
	return row
}

func maxAge(name string) time.Duration {
	switch name {
	case readings.VitalSystolic, readings.VitalDiastolic, readings.VitalTemperature:
		return news2.MaxAgeSpot
	}
	return news2.MaxAgeContinuous
}

// sortRows puts the patients who need a nurse first:
//  1. a live alert, the higher level first (an open one before an acknowledged one)
//  2. a worse score
//  3. no data (a quiet device is a risk, so it sits above the healthy ones)
//  4. ward and bed
func sortRows(rows []Row) {
	key := func(r Row) (alertRank, openFirst, scoreRank, score, noData int) {
		if r.Alert != nil {
			alertRank = r.Alert.Level.Rank()
			if r.Alert.Status == alerts.StatusOpen {
				openFirst = 1
			}
		}
		scoreRank = r.Score.Level.Rank()
		score = r.Score.Score
		if !r.HasData {
			noData = 1
			scoreRank, score = 0, 0
		}
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a1, o1, s1, p1, n1 := key(rows[i])
		a2, o2, s2, p2, n2 := key(rows[j])
		switch {
		case a1 != a2:
			return a1 > a2
		case o1 != o2:
			return o1 > o2
		case s1 != s2:
			return s1 > s2
		case p1 != p2:
			return p1 > p2
		case n1 != n2:
			return n1 > n2
		case rows[i].Patient.Ward != rows[j].Patient.Ward:
			return rows[i].Patient.Ward < rows[j].Patient.Ward
		}
		return rows[i].Patient.Bed < rows[j].Patient.Bed
	})
}

type Handler struct{ svc *Service }

func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes adds GET /ward/overview (staff only).
func Routes(mux *http.ServeMux, h *Handler, requireLogin func(http.Handler) http.Handler) {
	mux.Handle("GET /ward/overview", requireLogin(http.HandlerFunc(h.Overview)))
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	ov, err := h.svc.Overview(r.Context())
	if err != nil {
		log.Printf("ward: overview: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if ov.Patients == nil {
		ov.Patients = []Row{}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, ov)
}
