// Package patients holds the patients who are being watched (all fake data).
package patients

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("patient not found")
	ErrIdentifierTaken = errors.New("identifier already used")
)

type Patient struct {
	ID          string    `json:"id"`
	Identifier  string    `json:"identifier"`
	FullName    string    `json:"full_name"`
	DateOfBirth *string   `json:"date_of_birth"` // YYYY-MM-DD
	Sex         *string   `json:"sex"`
	Ward        string    `json:"ward"`
	Bed         string    `json:"bed"`
	AdmittedAt  time.Time `json:"admitted_at"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

type NewPatient struct {
	Identifier  string
	FullName    string
	DateOfBirth *string
	Sex         *string
	Ward        string
	Bed         string
}

// Update changes only the fields that are not nil.
type Update struct {
	FullName *string
	Ward     *string
	Bed      *string
	Active   *bool
}

// Filter for List: "active" (default), "discharged" or "all".
type Filter string

const (
	FilterActive     Filter = "active"
	FilterDischarged Filter = "discharged"
	FilterAll        Filter = "all"
)

type Store interface {
	Create(ctx context.Context, p NewPatient) (Patient, error)
	Get(ctx context.Context, id string) (Patient, error)
	List(ctx context.Context, f Filter) ([]Patient, error)
	Update(ctx context.Context, id string, u Update) (Patient, error)
}
