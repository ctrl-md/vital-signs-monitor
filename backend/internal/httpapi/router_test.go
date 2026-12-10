package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/alerts"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/auth"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/devices"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/events"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/patients"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/pipeline"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/readings"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/scores"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/ward"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestHealth(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
	}{{nil, 200}, {errors.New("down"), 503}} {
		rec := httptest.NewRecorder()
		NewRouter(Deps{DB: fakeDB{c.err}}).ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
		if rec.Code != c.code {
			t.Errorf("err=%v: code %d, want %d", c.err, rec.Code, c.code)
		}
	}
}

// ---- in-memory stores, so the whole API can be tested without Postgres ----

type memPatients struct {
	mu   sync.Mutex
	list map[string]patients.Patient
	n    int
}

func (m *memPatients) Create(_ context.Context, in patients.NewPatient) (patients.Patient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.list {
		if p.Identifier == in.Identifier {
			return patients.Patient{}, patients.ErrIdentifierTaken
		}
	}
	m.n++
	id := "00000000-0000-4000-8000-00000000000" + string(rune('0'+m.n))
	p := patients.Patient{ID: id, Identifier: in.Identifier, FullName: in.FullName, DateOfBirth: in.DateOfBirth,
		Sex: in.Sex, Ward: in.Ward, Bed: in.Bed, Active: true, AdmittedAt: time.Now(), CreatedAt: time.Now()}
	m.list[id] = p
	return p, nil
}
func (m *memPatients) Get(_ context.Context, id string) (patients.Patient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.list[id]
	if !ok {
		return patients.Patient{}, patients.ErrNotFound
	}
	return p, nil
}
func (m *memPatients) List(_ context.Context, f patients.Filter) ([]patients.Patient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []patients.Patient
	for _, p := range m.list {
		if f == patients.FilterAll || (f == patients.FilterActive) == p.Active {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *memPatients) Update(_ context.Context, id string, u patients.Update) (patients.Patient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.list[id]
	if !ok {
		return patients.Patient{}, patients.ErrNotFound
	}
	if u.Active != nil {
		p.Active = *u.Active
	}
	if u.Ward != nil {
		p.Ward = *u.Ward
	}
	m.list[id] = p
	return p, nil
}

type memDevices struct {
	mu     sync.Mutex
	byID   map[string]devices.Device
	byHash map[string]string // token hash -> device id
	pats   *memPatients
	seen   map[string]int
}

func (m *memDevices) Create(_ context.Context, name, hash string, pid *string) (devices.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if pid != nil {
		if _, ok := m.pats.list[*pid]; !ok {
			return devices.Device{}, devices.ErrPatientNotFound
		}
	}
	id := "10000000-0000-4000-8000-00000000000" + string(rune('0'+len(m.byID)+1))
	d := devices.Device{ID: id, Name: name, PatientID: pid, Active: true, CreatedAt: time.Now()}
	m.byID[id], m.byHash[hash] = d, id
	return d, nil
}
func (m *memDevices) List(context.Context) ([]devices.Device, error) {
	var out []devices.Device
	for _, d := range m.byID {
		out = append(out, d)
	}
	return out, nil
}
func (m *memDevices) Get(_ context.Context, id string) (devices.Device, error) {
	d, ok := m.byID[id]
	if !ok {
		return devices.Device{}, devices.ErrNotFound
	}
	return d, nil
}
func (m *memDevices) Update(_ context.Context, id string, u devices.Update) (devices.Device, error) {
	d, ok := m.byID[id]
	if !ok {
		return devices.Device{}, devices.ErrNotFound
	}
	if u.Active != nil {
		d.Active = *u.Active
	}
	if u.Name != nil {
		d.Name = *u.Name
	}
	m.byID[id] = d
	return d, nil
}
func (m *memDevices) Assign(_ context.Context, id string, pid *string) (devices.Device, error) {
	d, ok := m.byID[id]
	if !ok {
		return devices.Device{}, devices.ErrNotFound
	}
	if pid != nil {
		if _, ok := m.pats.list[*pid]; !ok {
			return devices.Device{}, devices.ErrPatientNotFound
		}
	}
	d.PatientID = pid
	m.byID[id] = d
	return d, nil
}
func (m *memDevices) Authenticate(_ context.Context, hash string) (devices.AuthInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byHash[hash]
	if !ok {
		return devices.AuthInfo{}, devices.ErrNotFound
	}
	d := m.byID[id]
	info := devices.AuthInfo{DeviceID: id, Active: d.Active, PatientID: d.PatientID}
	if d.PatientID != nil {
		info.PatientActive = m.pats.list[*d.PatientID].Active
	}
	return info, nil
}
func (m *memDevices) Touch(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seen[id]++
	d := m.byID[id]
	now := time.Now()
	d.LastSeenAt = &now
	m.byID[id] = d
	return nil
}

type memReadings struct {
	mu   sync.Mutex
	rows []readings.Reading
	pats *memPatients
}

func (m *memReadings) Insert(_ context.Context, in readings.NewReading) (readings.Reading, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.pats.list[in.PatientID]; !ok {
		return readings.Reading{}, readings.ErrPatientNotFound
	}
	r := readings.Reading{ID: fmt.Sprintf("r%d", len(m.rows)+1), PatientID: in.PatientID, DeviceID: in.DeviceID, Source: in.Source,
		HeartRate: in.HeartRate, SpO2: in.SpO2, TemperatureC: in.TemperatureC, RespRate: in.RespRate,
		SystolicBP: in.SystolicBP, DiastolicBP: in.DiastolicBP, RecordedAt: in.RecordedAt, ReceivedAt: time.Now()}
	m.rows = append(m.rows, r)
	return r, nil
}
func (m *memReadings) ListByPatient(_ context.Context, pid string, _ *time.Time, limit int) ([]readings.Reading, error) {
	var out []readings.Reading
	for _, r := range m.rows {
		if r.PatientID == pid && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memReadings) LatestPerPatient(context.Context) ([]readings.Reading, error) {
	return m.rows, nil
}

// NewestVitals does what the SQL does: per vital, the newest value at or before "at".
func (m *memReadings) NewestVitals(_ context.Context, pid string, at time.Time) ([]readings.Vital, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	best := map[string]readings.Vital{}
	put := func(name string, v float64, t time.Time) {
		if t.After(at) {
			return
		}
		if old, ok := best[name]; !ok || t.After(old.At) {
			best[name] = readings.Vital{Name: name, Value: v, At: t}
		}
	}
	for _, r := range m.rows {
		if r.PatientID != pid {
			continue
		}
		if r.HeartRate != nil {
			put(readings.VitalHeartRate, float64(*r.HeartRate), r.RecordedAt)
		}
		if r.SpO2 != nil {
			put(readings.VitalSpO2, float64(*r.SpO2), r.RecordedAt)
		}
		if r.RespRate != nil {
			put(readings.VitalRespRate, float64(*r.RespRate), r.RecordedAt)
		}
		if r.SystolicBP != nil {
			put(readings.VitalSystolic, float64(*r.SystolicBP), r.RecordedAt)
		}
		if r.DiastolicBP != nil {
			put(readings.VitalDiastolic, float64(*r.DiastolicBP), r.RecordedAt)
		}
		if r.TemperatureC != nil {
			put(readings.VitalTemperature, *r.TemperatureC, r.RecordedAt)
		}
	}
	var out []readings.Vital
	for _, v := range best {
		out = append(out, v)
	}
	return out, nil
}

func (m *memReadings) LatestRecordedAt(_ context.Context, pid string) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var t time.Time
	found := false
	for _, r := range m.rows {
		if r.PatientID == pid && (!found || r.RecordedAt.After(t)) {
			t, found = r.RecordedAt, true
		}
	}
	return t, found, nil
}

// ---- the tests ----

type api struct {
	t      *testing.T
	h      http.Handler
	staff  string // staff JWT
	pats   *memPatients
	devs   *memDevices
	reads  *memReadings
	alerts *alerts.MemStore
	scores *scores.MemStore
	hub    *events.Hub
	scored []readings.Reading
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pats := &memPatients{list: map[string]patients.Patient{}}
	devs := &memDevices{byID: map[string]devices.Device{}, byHash: map[string]string{}, pats: pats, seen: map[string]int{}}
	reads := &memReadings{pats: pats}
	tokens := auth.NewTokenManager("0123456789abcdef0123456789abcdef", time.Hour)
	rh := readings.NewHandler(reads)
	a := &api{t: t, pats: pats, devs: devs, reads: reads, alerts: alerts.NewMemStore(), scores: scores.NewMemStore(), hub: events.NewHub()}
	pipe := &pipeline.Pipeline{History: reads, Scores: a.scores, Alerts: alerts.NewEngine(a.alerts), Events: a.hub}
	rh.OnNew = func(ctx context.Context, r readings.Reading) {
		a.scored = append(a.scored, r)
		if err := pipe.Process(ctx, r); err != nil {
			t.Errorf("pipeline: %v", err)
		}
	}
	ph := patients.NewHandler(pats)
	ph.OnDischarge = func(ctx context.Context, id string) { _ = a.alerts.ResolveForPatient(ctx, id) }
	ah := alerts.NewHandler(a.alerts)
	ah.OnChange = a.hub.Publish
	a.h = NewRouter(Deps{
		DB: fakeDB{}, Tokens: tokens, Patients: ph, Devices: devices.NewHandler(devs),
		DeviceStore: devs, Readings: rh, Scores: scores.NewHandler(a.scores), Alerts: ah, Events: a.hub,
		Ward: ward.NewHandler(&ward.Service{Patients: pats, Vitals: reads, Alerts: a.alerts, Devices: devs}),
	})
	a.staff, _, _ = tokens.Issue("20000000-0000-4000-8000-000000000001", "nurse")
	return a
}

func (a *api) do(method, path, bearer, body string) (int, map[string]any) {
	a.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (a *api) want(code int, got int, body map[string]any) {
	a.t.Helper()
	if got != code {
		a.t.Fatalf("status %d, want %d (body %v)", got, code, body)
	}
}

func TestStaffRoutesNeedLogin(t *testing.T) {
	a := newAPI(t)
	for _, r := range [][2]string{
		{"GET", "/patients"}, {"POST", "/patients"}, {"GET", "/patients/x"}, {"PATCH", "/patients/x"},
		{"GET", "/devices"}, {"POST", "/devices"}, {"PUT", "/devices/x/patient"},
		{"GET", "/patients/x/readings"}, {"POST", "/patients/x/readings"}, {"GET", "/readings/latest"},
		{"GET", "/patients/x/scores"}, {"GET", "/alerts"}, {"POST", "/alerts/x/acknowledge"},
		{"POST", "/alerts/x/resolve"}, {"GET", "/ward/overview"}, {"GET", "/events"},
	} {
		code, _ := a.do(r[0], r[1], "", "{}")
		if code != http.StatusUnauthorized {
			t.Errorf("%s %s without login = %d, want 401", r[0], r[1], code)
		}
	}
}

func TestFullFlow(t *testing.T) {
	a := newAPI(t)

	// 1. A nurse adds a patient.
	code, out := a.do("POST", "/patients", a.staff, `{"identifier":"VW-0001","full_name":"Ada Test","ward":"A","bed":"3","sex":"female","date_of_birth":"1980-04-23"}`)
	a.want(201, code, out)
	pid := out["patient"].(map[string]any)["id"].(string)

	code, out = a.do("POST", "/patients", a.staff, `{"identifier":"VW-0001","full_name":"Dup"}`)
	a.want(409, code, out)

	// 2. She registers a device. The token is in the reply once.
	code, out = a.do("POST", "/devices", a.staff, `{"name":"Wristband 1"}`)
	a.want(201, code, out)
	token := out["token"].(string)
	did := out["device"].(map[string]any)["id"].(string)
	if !strings.HasPrefix(token, "vw_") {
		t.Fatalf("token = %q", token)
	}
	if code, out := a.do("GET", "/devices/"+did, a.staff, ""); code != 200 || strings.Contains(toJSON(out), token) {
		t.Fatal("the token must never be shown again")
	}

	// 3. Not assigned yet: the device is told so.
	code, out = a.do("POST", "/readings", token, `{"heart_rate":72}`)
	a.want(409, code, out)

	// 4. Assign, then send a reading.
	code, out = a.do("PUT", "/devices/"+did+"/patient", a.staff, `{"patient_id":"`+pid+`"}`)
	a.want(200, code, out)
	code, out = a.do("POST", "/readings", token, `{"heart_rate":72,"spo2":97,"temperature_c":36.84,"resp_rate":16,"systolic_bp":120,"diastolic_bp":80}`)
	a.want(201, code, out)
	rd := out["reading"].(map[string]any)
	if rd["patient_id"] != pid || rd["source"] != "device" || rd["temperature_c"].(float64) != 36.8 {
		t.Fatalf("reading = %v", rd)
	}
	if a.devs.seen[did] == 0 {
		t.Error("last_seen_at should be touched")
	}
	if len(a.scored) != 1 {
		t.Errorf("OnNew called %d times, want 1", len(a.scored))
	}

	// 5. A device cannot choose the patient. Extra fields are ignored.
	code, out = a.do("POST", "/readings", token, `{"patient_id":"00000000-0000-4000-8000-000000000099","heart_rate":80}`)
	a.want(201, code, out)
	if out["reading"].(map[string]any)["patient_id"] != pid {
		t.Fatal("a device must only write to its own patient")
	}

	// 6. Bad values are refused with 422 and nothing is saved.
	n := len(a.reads.rows)
	for _, body := range []string{`{}`, `{"heart_rate":400}`, `{"spo2":120}`, `{"systolic_bp":120}`} {
		code, out = a.do("POST", "/readings", token, body)
		a.want(422, code, out)
	}
	code, _ = a.do("POST", "/readings", token, `not json`)
	if code != 400 {
		t.Errorf("bad json = %d", code)
	}
	if len(a.reads.rows) != n {
		t.Fatal("bad readings must not be saved")
	}

	// 7. Staff can read history and the latest list.
	code, out = a.do("GET", "/patients/"+pid+"/readings?limit=10", a.staff, "")
	a.want(200, code, out)
	if len(out["readings"].([]any)) != 2 {
		t.Fatalf("history = %v", out)
	}
	code, out = a.do("GET", "/readings/latest", a.staff, "")
	a.want(200, code, out)

	// 8. A nurse adds a manual reading.
	code, out = a.do("POST", "/patients/"+pid+"/readings", a.staff, `{"systolic_bp":110,"diastolic_bp":70}`)
	a.want(201, code, out)
	if out["reading"].(map[string]any)["source"] != "manual" {
		t.Fatal("source should be manual")
	}
	code, out = a.do("POST", "/patients/00000000-0000-4000-8000-000000000099/readings", a.staff, `{"heart_rate":70}`)
	a.want(404, code, out)

	// 9. Discharge the patient: the device is refused.
	code, out = a.do("PATCH", "/patients/"+pid, a.staff, `{"active":false}`)
	a.want(200, code, out)
	code, out = a.do("POST", "/readings", token, `{"heart_rate":70}`)
	a.want(409, code, out)

	// 10. Switch the device off: the token stops working.
	code, out = a.do("PATCH", "/devices/"+did, a.staff, `{"active":false}`)
	a.want(200, code, out)
	code, out = a.do("POST", "/readings", token, `{"heart_rate":70}`)
	a.want(401, code, out)
}

func TestDeviceAuthRejections(t *testing.T) {
	a := newAPI(t)
	for name, bearer := range map[string]string{
		"no token":      "",
		"unknown token": "vw_" + strings.Repeat("0", 64),
		"staff jwt":     a.staff, // a staff login must not work as a device token
		"wrong prefix":  "abc",
	} {
		code, _ := a.do("POST", "/readings", bearer, `{"heart_rate":70}`)
		if code != 401 {
			t.Errorf("%s: code %d, want 401", name, code)
		}
	}
}

func TestStaffTokenIsNotADeviceTokenAndViceVersa(t *testing.T) {
	a := newAPI(t)
	_, out := a.do("POST", "/devices", a.staff, `{"name":"d"}`)
	token := out["token"].(string)
	if code, _ := a.do("GET", "/patients", token, ""); code != 401 {
		t.Errorf("a device token must not open staff routes, got %d", code)
	}
}

func TestPatientValidation(t *testing.T) {
	a := newAPI(t)
	bad := []string{
		`{"identifier":"","full_name":"A"}`,
		`{"identifier":"x","full_name":"A"}`,
		`{"identifier":"VW 1","full_name":"A"}`,
		`{"identifier":"VW-1","full_name":""}`,
		`{"identifier":"VW-1","full_name":"A","sex":"robot"}`,
		`{"identifier":"VW-1","full_name":"A","date_of_birth":"23/04/1980"}`,
		`{"identifier":"VW-1","full_name":"A","date_of_birth":"2999-01-01"}`,
		`nope`,
	}
	for _, b := range bad {
		if code, _ := a.do("POST", "/patients", a.staff, b); code != 400 {
			t.Errorf("%s -> %d, want 400", b, code)
		}
	}
	if code, _ := a.do("GET", "/patients/not-a-uuid", a.staff, ""); code != 404 {
		t.Errorf("bad id should be 404, got %d", code)
	}
	if code, _ := a.do("GET", "/patients?status=weird", a.staff, ""); code != 400 {
		t.Errorf("bad status should be 400, got %d", code)
	}
	if code, _ := a.do("PATCH", "/patients/00000000-0000-4000-8000-000000000001", a.staff, `{}`); code != 400 {
		t.Errorf("empty patch should be 400, got %d", code)
	}
}

func TestAssignNeedsThePatientKey(t *testing.T) {
	a := newAPI(t)
	_, out := a.do("POST", "/devices", a.staff, `{"name":"d"}`)
	did := out["device"].(map[string]any)["id"].(string)

	if code, _ := a.do("PUT", "/devices/"+did+"/patient", a.staff, `{}`); code != 400 {
		t.Errorf("missing key = %d, want 400", code)
	}
	if code, _ := a.do("PUT", "/devices/"+did+"/patient", a.staff, `{"patient_id":"nope"}`); code != 400 {
		t.Errorf("bad id = %d, want 400", code)
	}
	if code, _ := a.do("PUT", "/devices/"+did+"/patient", a.staff, `{"patient_id":"00000000-0000-4000-8000-000000000099"}`); code != 400 {
		t.Errorf("unknown patient = %d, want 400", code)
	}
	if code, _ := a.do("PUT", "/devices/"+did+"/patient", a.staff, `{"patient_id":null}`); code != 200 {
		t.Errorf("null should take the device off, got %d", code)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// setUp makes a patient with a device, and returns the ids and the device token.
func (a *api) setUp() (patientID, deviceID, token string) {
	a.t.Helper()
	code, out := a.do("POST", "/patients", a.staff, `{"identifier":"VW-0001","full_name":"Ada Test","ward":"A","bed":"3"}`)
	a.want(201, code, out)
	patientID = out["patient"].(map[string]any)["id"].(string)
	code, out = a.do("POST", "/devices", a.staff, `{"name":"Band","patient_id":"`+patientID+`"}`)
	a.want(201, code, out)
	return patientID, out["device"].(map[string]any)["id"].(string), out["token"].(string)
}

func (a *api) alertList(status string) []any {
	a.t.Helper()
	code, out := a.do("GET", "/alerts?status="+status, a.staff, "")
	a.want(200, code, out)
	return out["alerts"].([]any)
}

const sickBody = `{"heart_rate":118,"spo2":91,"resp_rate":26,"systolic_bp":95,"diastolic_bp":60,"temperature_c":38.6}`

func TestSickPatientRaisesOneAlertThenEscalatesThenNurseHandlesIt(t *testing.T) {
	a := newAPI(t)
	pid, _, token := a.setUp()
	events, cancel := a.hub.Subscribe()
	defer cancel()

	// A healthy reading: no alert.
	code, out := a.do("POST", "/readings", token, `{"heart_rate":72,"spo2":98,"resp_rate":16,"systolic_bp":120,"diastolic_bp":80,"temperature_c":36.8}`)
	a.want(201, code, out)
	if n := len(a.alertList("active")); n != 0 {
		t.Fatalf("healthy patient got %d alerts", n)
	}

	// A sick reading: one alert, high.
	code, out = a.do("POST", "/readings", token, sickBody)
	a.want(201, code, out)
	list := a.alertList("active")
	if len(list) != 1 {
		t.Fatalf("want 1 alert, got %d", len(list))
	}
	alert := list[0].(map[string]any)
	if alert["level"] != "high" || alert["status"] != "open" || alert["patient_id"] != pid {
		t.Fatalf("alert = %v", alert)
	}
	if msg := alert["message"].(string); !strings.Contains(msg, "NEWS2 score") {
		t.Fatalf("message = %q", msg)
	}

	// The same sick state again: no duplicate.
	a.do("POST", "/readings", token, sickBody)
	a.do("POST", "/readings", token, sickBody)
	if n := len(a.alertList("active")); n != 1 {
		t.Fatalf("duplicates raised: %d", n)
	}

	// The browser heard about the reading and the alert.
	got := map[string]bool{}
	for len(events) > 0 {
		got[(<-events).Kind] = true
	}
	if !got["reading"] || !got["alert"] {
		t.Fatalf("events seen: %v", got)
	}

	// The ward screen: the alert, a score, the device.
	code, out = a.do("GET", "/ward/overview", a.staff, "")
	a.want(200, code, out)
	rows := out["patients"].([]any)
	if len(rows) != 1 {
		t.Fatalf("overview: %v", out)
	}
	row := rows[0].(map[string]any)
	if row["has_data"] != true || row["alert"] == nil || row["device"].(map[string]any)["online"] != true {
		t.Fatalf("row: %v", row)
	}
	if row["score"].(map[string]any)["level"] != "high" {
		t.Fatalf("score: %v", row["score"])
	}

	// A nurse acknowledges, twice (the second must fail), then resolves.
	id := alert["id"].(string)
	code, out = a.do("POST", "/alerts/"+id+"/acknowledge", a.staff, "")
	a.want(200, code, out)
	if out["alert"].(map[string]any)["status"] != "acknowledged" || out["alert"].(map[string]any)["acknowledged_by"] == nil {
		t.Fatalf("ack: %v", out)
	}
	code, out = a.do("POST", "/alerts/"+id+"/acknowledge", a.staff, "")
	a.want(409, code, out)
	code, out = a.do("POST", "/alerts/"+id+"/resolve", a.staff, "")
	a.want(200, code, out)
	code, out = a.do("POST", "/alerts/"+id+"/resolve", a.staff, "")
	a.want(409, code, out)
	code, out = a.do("POST", "/alerts/00000000-0000-4000-8000-0000000000ff/resolve", a.staff, "")
	a.want(404, code, out)
	code, out = a.do("POST", "/alerts/nope/resolve", a.staff, "")
	a.want(404, code, out)

	// Resolved, and still sick: a new alert is allowed now.
	a.do("POST", "/readings", token, sickBody)
	if n := len(a.alertList("active")); n != 1 {
		t.Fatalf("after resolve, a sick patient should alert again: %d", n)
	}
	if n := len(a.alertList("all")); n != 2 {
		t.Fatalf("history should hold both: %d", n)
	}
}

func TestScoresEndpointAndBadAlertFilters(t *testing.T) {
	a := newAPI(t)
	pid, _, token := a.setUp()
	a.do("POST", "/readings", token, sickBody)
	code, out := a.do("GET", "/patients/"+pid+"/scores", a.staff, "")
	a.want(200, code, out)
	for _, path := range []string{"/alerts?status=weird", "/alerts?limit=0", "/alerts?patient_id=nope", "/patients/" + pid + "/scores?limit=9999"} {
		if code, _ := a.do("GET", path, a.staff, ""); code != 400 {
			t.Errorf("%s = %d, want 400", path, code)
		}
	}
	if code, _ := a.do("GET", "/patients/nope/scores", a.staff, ""); code != 404 {
		t.Errorf("bad id should be 404, got %d", code)
	}
}

func TestDischargeClosesTheAlert(t *testing.T) {
	a := newAPI(t)
	pid, _, token := a.setUp()
	a.do("POST", "/readings", token, sickBody)
	if len(a.alertList("active")) != 1 {
		t.Fatal("want an alert")
	}
	code, out := a.do("PATCH", "/patients/"+pid, a.staff, `{"active":false}`)
	a.want(200, code, out)
	if n := len(a.alertList("active")); n != 0 {
		t.Fatalf("a discharged patient should have no live alert, got %d", n)
	}
	code, out = a.do("GET", "/ward/overview", a.staff, "")
	a.want(200, code, out)
	if len(out["patients"].([]any)) != 0 {
		t.Fatal("a discharged patient must leave the ward screen")
	}
}

func TestCriticalSingleVitalRaisesHigh(t *testing.T) {
	a := newAPI(t)
	_, _, token := a.setUp()
	a.do("POST", "/readings", token, `{"spo2":84}`) // nothing else measured
	list := a.alertList("active")
	if len(list) != 1 || list[0].(map[string]any)["level"] != "high" {
		t.Fatalf("a critical SpO2 alone must alert high: %v", list)
	}
}

func TestBacklogReadingDoesNotAlertAboutThePast(t *testing.T) {
	a := newAPI(t)
	_, _, token := a.setUp()
	// A fresh, healthy reading first.
	a.do("POST", "/readings", token, `{"heart_rate":72,"spo2":98,"resp_rate":16,"systolic_bp":120,"diastolic_bp":80,"temperature_c":36.8}`)
	// Then the device uploads a sick reading from 2 hours ago.
	old := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	code, out := a.do("POST", "/readings", token, `{"heart_rate":150,"spo2":88,"resp_rate":30,"systolic_bp":85,"diastolic_bp":50,"temperature_c":39.5,"recorded_at":"`+old+`"}`)
	a.want(201, code, out)
	if n := len(a.alertList("active")); n != 0 {
		t.Fatalf("an old reading must not raise an alert, got %d", n)
	}
}

func TestWardOverviewShowsNoDataWhenTheDeviceGoesQuiet(t *testing.T) {
	a := newAPI(t)
	a.setUp() // a patient and device, but no readings at all
	code, out := a.do("GET", "/ward/overview", a.staff, "")
	a.want(200, code, out)
	row := out["patients"].([]any)[0].(map[string]any)
	if row["has_data"] != false || len(row["vitals"].(map[string]any)) != 0 {
		t.Fatalf("a patient with no readings must show no data: %v", row)
	}
	if len(row["score"].(map[string]any)["missing"].([]any)) != 5 {
		t.Fatalf("all five vitals should be listed as missing: %v", row["score"])
	}
}
