// Package scores keeps the NEWS2 score of each reading.
package scores

import (
	"context"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

// Detail is everything behind a score. It is stored as JSON.
type Detail struct {
	Parts    map[string]news2.Part `json:"parts"`
	Missing  []string              `json:"missing"`
	Critical []string              `json:"critical,omitempty"`
	// Age in seconds of the value used for each vital, at the time of scoring.
	AgesSeconds map[string]int `json:"ages_seconds"`
}

type Score struct {
	ID         string      `json:"id"`
	ReadingID  string      `json:"reading_id"`
	PatientID  string      `json:"patient_id"`
	Score      int         `json:"score"`
	Level      news2.Level `json:"level"`
	Detail     Detail      `json:"detail"`
	RecordedAt time.Time   `json:"recorded_at"` // when the reading was measured
	CreatedAt  time.Time   `json:"created_at"`
}

// NewDetail packs a result for storage.
func NewDetail(r news2.Result, ages news2.Ages) Detail {
	d := Detail{Parts: r.Parts, Missing: r.Missing, Critical: r.Critical, AgesSeconds: ages}
	if d.Parts == nil {
		d.Parts = map[string]news2.Part{}
	}
	if d.Missing == nil {
		d.Missing = []string{}
	}
	if d.AgesSeconds == nil {
		d.AgesSeconds = map[string]int{}
	}
	return d
}

type Store interface {
	// Save writes the score of a reading. Saving twice for the same reading replaces the first.
	Save(ctx context.Context, readingID string, r news2.Result, ages news2.Ages) error
	// ListByPatient returns newest first.
	ListByPatient(ctx context.Context, patientID string, limit int) ([]Score, error)
}
