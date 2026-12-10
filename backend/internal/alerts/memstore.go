package alerts

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemStore keeps alerts in memory. It is for tests (here and in other
// packages) and behaves like the Postgres store: at most one live alert per patient.
type MemStore struct {
	mu   sync.Mutex
	n    int
	list []Alert // oldest first
	Now  func() time.Time
}

func NewMemStore() *MemStore { return &MemStore{Now: time.Now} }

func (m *MemStore) Active(_ context.Context, patientID string) (*Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.list {
		if m.list[i].PatientID == patientID && m.list[i].Live() {
			a := m.list[i]
			return &a, nil
		}
	}
	return nil, nil
}

func (m *MemStore) Create(_ context.Context, in NewAlert) (Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.Now()
	for i := range m.list {
		if m.list[i].PatientID == in.PatientID && m.list[i].Live() {
			m.list[i].Status, m.list[i].ResolvedAt = StatusResolved, &now
		}
	}
	m.n++
	score := in.Score
	a := Alert{ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", m.n), PatientID: in.PatientID, ReadingID: in.ReadingID,
		Level: in.Level, Score: &score, Message: in.Message, Status: StatusOpen, CreatedAt: now}
	m.list = append(m.list, a)
	return a, nil
}

func (m *MemStore) find(id string) (int, error) {
	for i := range m.list {
		if m.list[i].ID == id {
			return i, nil
		}
	}
	return 0, ErrNotFound
}

func (m *MemStore) Get(_ context.Context, id string) (Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.find(id)
	if err != nil {
		return Alert{}, err
	}
	return m.list[i], nil
}

func (m *MemStore) List(_ context.Context, f Filter) ([]Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Alert
	for i := len(m.list) - 1; i >= 0; i-- { // newest first
		a := m.list[i]
		if f.PatientID != "" && a.PatientID != f.PatientID {
			continue
		}
		switch f.Status {
		case "all":
		case "active":
			if !a.Live() {
				continue
			}
		default:
			if a.Status != f.Status {
				continue
			}
		}
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
		out = append(out, a)
	}
	return out, nil
}

func (m *MemStore) Acknowledge(_ context.Context, id, staffID string) (Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.find(id)
	if err != nil {
		return Alert{}, err
	}
	if m.list[i].Status != StatusOpen {
		return Alert{}, ErrWrongState
	}
	now := m.Now()
	m.list[i].Status, m.list[i].AcknowledgedBy, m.list[i].AcknowledgedAt = StatusAcknowledged, &staffID, &now
	return m.list[i], nil
}

func (m *MemStore) Resolve(_ context.Context, id, staffID string) (Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.find(id)
	if err != nil {
		return Alert{}, err
	}
	if !m.list[i].Live() {
		return Alert{}, ErrWrongState
	}
	now := m.Now()
	m.list[i].Status, m.list[i].ResolvedBy, m.list[i].ResolvedAt = StatusResolved, &staffID, &now
	return m.list[i], nil
}

func (m *MemStore) ResolveForPatient(_ context.Context, patientID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.Now()
	for i := range m.list {
		if m.list[i].PatientID == patientID && m.list[i].Live() {
			m.list[i].Status, m.list[i].ResolvedAt = StatusResolved, &now
		}
	}
	return nil
}
