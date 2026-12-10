package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

// Engine reads the patient's live alert, asks Decide, and saves the result.
type Engine struct {
	store Store
	now   func() time.Time
}

func NewEngine(s Store) *Engine { return &Engine{store: s, now: time.Now} }

// Evaluate returns the new alert, or nil if none was needed.
func (e *Engine) Evaluate(ctx context.Context, patientID string, readingID string, res news2.Result) (*Alert, error) {
	active, err := e.store.Active(ctx, patientID)
	if err != nil {
		return nil, err
	}
	d := Decide(active, res, e.now())
	if !d.Raise {
		return nil, nil
	}
	rid := readingID
	a, err := e.store.Create(ctx, NewAlert{
		PatientID: patientID, ReadingID: &rid, Level: res.Level, Score: res.Score, Message: d.Message,
	})
	if errors.Is(err, ErrAlreadyActive) {
		return nil, nil // another reading raised one a moment ago
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}
