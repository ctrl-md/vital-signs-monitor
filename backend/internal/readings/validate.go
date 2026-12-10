package readings

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// The allowed range for each vital. A value outside it is almost always a
// broken sensor or a typo, so we refuse it and tell the sender. The database
// has the same limits as a second guard. These are NOT "normal" ranges:
// 30 bpm is dangerous but possible, 400 bpm is not.
const (
	MinHeartRate, MaxHeartRate = 20, 250
	MinSpO2, MaxSpO2           = 50, 100
	MinTemp, MaxTemp           = 25.0, 45.0
	MinRespRate, MaxRespRate   = 3, 60
	MinSystolic, MaxSystolic   = 40, 300
	MinDiastolic, MaxDiastolic = 20, 200
)

const (
	maxFuture = 5 * time.Minute    // device clocks drift a little
	maxAge    = 7 * 24 * time.Hour // a device may send a saved backlog
)

// Input is the JSON a device or nurse sends.
type Input struct {
	HeartRate    *int       `json:"heart_rate"`
	SpO2         *int       `json:"spo2"`
	TemperatureC *float64   `json:"temperature_c"`
	RespRate     *int       `json:"resp_rate"`
	SystolicBP   *int       `json:"systolic_bp"`
	DiastolicBP  *int       `json:"diastolic_bp"`
	RecordedAt   *time.Time `json:"recorded_at"` // RFC 3339. Empty = now
}

// Validate checks the input and returns the time to save as recorded_at.
func (in Input) Validate(now time.Time) (time.Time, error) {
	if in.HeartRate == nil && in.SpO2 == nil && in.TemperatureC == nil &&
		in.RespRate == nil && in.SystolicBP == nil && in.DiastolicBP == nil {
		return time.Time{}, errors.New("send at least one vital sign")
	}
	if err := intIn("heart_rate", in.HeartRate, MinHeartRate, MaxHeartRate); err != nil {
		return time.Time{}, err
	}
	if err := intIn("spo2", in.SpO2, MinSpO2, MaxSpO2); err != nil {
		return time.Time{}, err
	}
	if err := intIn("resp_rate", in.RespRate, MinRespRate, MaxRespRate); err != nil {
		return time.Time{}, err
	}
	if err := intIn("systolic_bp", in.SystolicBP, MinSystolic, MaxSystolic); err != nil {
		return time.Time{}, err
	}
	if err := intIn("diastolic_bp", in.DiastolicBP, MinDiastolic, MaxDiastolic); err != nil {
		return time.Time{}, err
	}
	if t := in.TemperatureC; t != nil {
		if math.IsNaN(*t) || math.IsInf(*t, 0) || *t < MinTemp || *t > MaxTemp {
			return time.Time{}, fmt.Errorf("temperature_c must be between %.0f and %.0f", MinTemp, MaxTemp)
		}
	}
	// Blood pressure only means something as a pair.
	if (in.SystolicBP == nil) != (in.DiastolicBP == nil) {
		return time.Time{}, errors.New("send systolic_bp and diastolic_bp together")
	}
	if in.SystolicBP != nil && *in.DiastolicBP >= *in.SystolicBP {
		return time.Time{}, errors.New("diastolic_bp must be lower than systolic_bp")
	}

	at := now
	if in.RecordedAt != nil {
		at = *in.RecordedAt
		if at.After(now.Add(maxFuture)) {
			return time.Time{}, errors.New("recorded_at is in the future")
		}
		if at.Before(now.Add(-maxAge)) {
			return time.Time{}, errors.New("recorded_at is more than 7 days old")
		}
	}
	return at.UTC(), nil
}

func intIn(name string, v *int, lo, hi int) error {
	if v != nil && (*v < lo || *v > hi) {
		return fmt.Errorf("%s must be between %d and %d", name, lo, hi)
	}
	return nil
}

// roundTemp keeps one decimal, which is all the database column holds.
func roundTemp(t *float64) *float64 {
	if t == nil {
		return nil
	}
	v := math.Round(*t*10) / 10
	return &v
}
