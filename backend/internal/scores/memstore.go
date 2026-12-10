package scores

import (
	"context"
	"sync"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

// MemStore keeps scores in memory, for tests.
type MemStore struct {
	mu    sync.Mutex
	Saved map[string]Score // by reading id
}

func NewMemStore() *MemStore { return &MemStore{Saved: map[string]Score{}} }

func (m *MemStore) Save(_ context.Context, readingID string, r news2.Result, ages news2.Ages) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Saved[readingID] = Score{ReadingID: readingID, Score: r.Score, Level: r.Level, Detail: NewDetail(r, ages)}
	return nil
}

func (m *MemStore) ListByPatient(_ context.Context, patientID string, limit int) ([]Score, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Score
	for _, s := range m.Saved {
		if s.PatientID == patientID {
			out = append(out, s)
		}
	}
	return out, nil
}
