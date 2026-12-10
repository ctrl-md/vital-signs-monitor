// Package alerts turns scores into alerts that a nurse must act on.
//
// The rules (see Decide) are plain Go. No AI decides whether an alert is raised.
package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

var (
	ErrNotFound      = errors.New("alert not found")
	ErrWrongState    = errors.New("alert is not in a state that allows this")
	ErrAlreadyActive = errors.New("patient already has a live alert")
)

const (
	StatusOpen         = "open"
	StatusAcknowledged = "acknowledged"
	StatusResolved     = "resolved"
)

type Alert struct {
	ID             string      `json:"id"`
	PatientID      string      `json:"patient_id"`
	ReadingID      *string     `json:"reading_id"`
	Level          news2.Level `json:"level"`
	Score          *int        `json:"score"`
	Message        string      `json:"message"`
	Status         string      `json:"status"`
	CreatedAt      time.Time   `json:"created_at"`
	AcknowledgedBy *string     `json:"acknowledged_by"`
	AcknowledgedAt *time.Time  `json:"acknowledged_at"`
	ResolvedBy     *string     `json:"resolved_by"` // nil on a resolved alert = replaced by a newer one
	ResolvedAt     *time.Time  `json:"resolved_at"`
}

// Live means a nurse still has to deal with it.
func (a Alert) Live() bool { return a.Status == StatusOpen || a.Status == StatusAcknowledged }

type NewAlert struct {
	PatientID string
	ReadingID *string
	Level     news2.Level
	Score     int
	Message   string
}

// Filter for List. Status is "active" (open or acknowledged, the default),
// "open", "acknowledged", "resolved" or "all". PatientID is optional.
type Filter struct {
	Status    string
	PatientID string
	Limit     int
}

type Store interface {
	// Active returns the patient's live alert, or nil if there is none.
	Active(ctx context.Context, patientID string) (*Alert, error)
	// Create resolves the patient's live alert (if any) and saves the new one,
	// in one transaction. It returns ErrAlreadyActive if another request got in first.
	Create(ctx context.Context, a NewAlert) (Alert, error)
	Get(ctx context.Context, id string) (Alert, error)
	List(ctx context.Context, f Filter) ([]Alert, error)
	// Acknowledge moves open to acknowledged. Anything else gives ErrWrongState.
	Acknowledge(ctx context.Context, id, staffID string) (Alert, error)
	// ResolveForPatient closes the patient's live alert, if any (used when a patient is discharged).
	ResolveForPatient(ctx context.Context, patientID string) error
	// Resolve closes a live alert. A resolved one gives ErrWrongState.
	Resolve(ctx context.Context, id, staffID string) (Alert, error)
}
