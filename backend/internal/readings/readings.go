// Package readings takes vital signs from devices (and from nurses by hand).
package readings

import (
	"context"
	"errors"
	"time"
)

var ErrPatientNotFound = errors.New("patient not found")

// Reading is one moment. A vital is nil when it was not measured.
type Reading struct {
	ID           string    `json:"id"`
	PatientID    string    `json:"patient_id"`
	DeviceID     *string   `json:"device_id"`
	Source       string    `json:"source"` // device or manual
	HeartRate    *int      `json:"heart_rate"`
	SpO2         *int      `json:"spo2"`
	TemperatureC *float64  `json:"temperature_c"`
	RespRate     *int      `json:"resp_rate"`
	SystolicBP   *int      `json:"systolic_bp"`
	DiastolicBP  *int      `json:"diastolic_bp"`
	RecordedAt   time.Time `json:"recorded_at"`
	ReceivedAt   time.Time `json:"received_at"`
}

// NewReading is a checked reading that is ready to save.
type NewReading struct {
	PatientID    string
	DeviceID     *string
	Source       string
	HeartRate    *int
	SpO2         *int
	TemperatureC *float64
	RespRate     *int
	SystolicBP   *int
	DiastolicBP  *int
	RecordedAt   time.Time
}

// Names of the vitals, as used in JSON and in the news2 package.
const (
	VitalHeartRate   = "heart_rate"
	VitalSpO2        = "spo2"
	VitalTemperature = "temperature_c"
	VitalRespRate    = "resp_rate"
	VitalSystolic    = "systolic_bp"
	VitalDiastolic   = "diastolic_bp"
)

// Vital is one measured number and when it was measured.
type Vital struct {
	Name  string
	Value float64
	At    time.Time
}

type Store interface {
	Insert(ctx context.Context, r NewReading) (Reading, error)
	// ListByPatient returns newest first. since may be nil.
	ListByPatient(ctx context.Context, patientID string, since *time.Time, limit int) ([]Reading, error)
	// LatestPerPatient returns the newest reading of every active patient.
	LatestPerPatient(ctx context.Context) ([]Reading, error)
	// NewestVitals returns, for each vital, the newest value recorded at or
	// before "at" (and not older than the longest time a vital may count, see
	// the news2 package). A vital with no value is left out.
	NewestVitals(ctx context.Context, patientID string, at time.Time) ([]Vital, error)
	// LatestRecordedAt is the time of the patient's newest reading. The bool is false if there is none.
	LatestRecordedAt(ctx context.Context, patientID string) (time.Time, bool, error)
}
