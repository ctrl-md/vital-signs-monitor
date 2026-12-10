// Package news2 scores a patient with NEWS2 (National Early Warning Score 2),
// the early warning score used in hospitals in the UK and many other places.
//
// This package is plain Go with no database and no clock. You give it numbers,
// it gives you a score. That makes it easy to test and easy to trust.
//
// What we score, and what we do not have:
//
//   - We score 5 of the 7 NEWS2 parts: breathing rate, oxygen saturation,
//     systolic blood pressure, pulse and temperature.
//   - Supplemental oxygen: we do not know. We assume the patient breathes air.
//   - Consciousness (ACVPU): we do not know. We assume the patient is alert.
//   - SpO2 uses Scale 1. Scale 2 (for patients with long-term CO2 retention)
//     needs a flag on the patient and is not built.
//
// So our score can be LOWER than the true NEWS2 score. A nurse must never read
// "score 0" as "all is well" if a part is missing. Result.Missing lists what we
// could not score, and the screens show it.
//
// On top of NEWS2 we add one safety rule of our own: if a single vital is at a
// life-threatening extreme, the level is "high" whatever the total is. See
// critical() below. This is not part of NEWS2.
package news2

import "math"

// Level is the response band.
type Level string

const (
	LevelLow       Level = "low"        // total 0 to 4
	LevelLowMedium Level = "low_medium" // one part scored 3 (red flag), total 0 to 4
	LevelMedium    Level = "medium"     // total 5 to 6
	LevelHigh      Level = "high"       // total 7 or more, or a critical vital
)

// Rank puts levels in order, so we can say one is worse than another.
func (l Level) Rank() int {
	switch l {
	case LevelLowMedium:
		return 1
	case LevelMedium:
		return 2
	case LevelHigh:
		return 3
	}
	return 0
}

// Names of the scored parts. They match the reading fields.
const (
	PartRespRate   = "resp_rate"
	PartSpO2       = "spo2"
	PartSystolicBP = "systolic_bp"
	PartHeartRate  = "heart_rate"
	PartTemp       = "temperature_c"
)

// Parts in the order we show them.
var Parts = []string{PartRespRate, PartSpO2, PartSystolicBP, PartHeartRate, PartTemp}

// Vitals is one set of measurements. nil means "not measured".
type Vitals struct {
	RespRate     *int
	SpO2         *int
	SystolicBP   *int
	HeartRate    *int
	TemperatureC *float64
}

// Part is one scored vital.
type Part struct {
	Value  float64 `json:"value"`
	Points int     `json:"points"`
}

// Result is the answer.
type Result struct {
	Score   int             `json:"score"`
	Level   Level           `json:"level"`
	Parts   map[string]Part `json:"parts"`   // only the vitals we had
	Missing []string        `json:"missing"` // the vitals we did not have
	// Critical says why the level was pushed to high by our own rule. Empty most of the time.
	Critical []string `json:"critical,omitempty"`
}

// Score works out the NEWS2 score for one set of vitals.
func Score(v Vitals) Result {
	r := Result{Parts: map[string]Part{}, Level: LevelLow}
	add := func(name string, value float64, points int) {
		r.Parts[name] = Part{Value: value, Points: points}
		r.Score += points
	}

	if v.RespRate != nil {
		add(PartRespRate, float64(*v.RespRate), pointsRespRate(*v.RespRate))
	}
	if v.SpO2 != nil {
		add(PartSpO2, float64(*v.SpO2), pointsSpO2(*v.SpO2))
	}
	if v.SystolicBP != nil {
		add(PartSystolicBP, float64(*v.SystolicBP), pointsSystolic(*v.SystolicBP))
	}
	if v.HeartRate != nil {
		add(PartHeartRate, float64(*v.HeartRate), pointsHeartRate(*v.HeartRate))
	}
	if v.TemperatureC != nil {
		t := round1(*v.TemperatureC)
		add(PartTemp, t, pointsTemp(t))
	}
	for _, name := range Parts {
		if _, ok := r.Parts[name]; !ok {
			r.Missing = append(r.Missing, name)
		}
	}

	r.Level = levelFor(r)
	r.Critical = critical(v)
	if len(r.Critical) > 0 {
		r.Level = LevelHigh
	}
	return r
}

// levelFor is the NEWS2 clinical risk table.
func levelFor(r Result) Level {
	switch {
	case r.Score >= 7:
		return LevelHigh
	case r.Score >= 5:
		return LevelMedium
	}
	for _, p := range r.Parts {
		if p.Points == 3 { // a single red score
			return LevelLowMedium
		}
	}
	return LevelLow
}

func pointsRespRate(rr int) int {
	switch {
	case rr <= 8:
		return 3
	case rr <= 11:
		return 1
	case rr <= 20:
		return 0
	case rr <= 24:
		return 2
	}
	return 3
}

// Scale 1.
func pointsSpO2(s int) int {
	switch {
	case s <= 91:
		return 3
	case s <= 93:
		return 2
	case s <= 95:
		return 1
	}
	return 0
}

func pointsSystolic(s int) int {
	switch {
	case s <= 90:
		return 3
	case s <= 100:
		return 2
	case s <= 110:
		return 1
	case s <= 219:
		return 0
	}
	return 3
}

func pointsHeartRate(h int) int {
	switch {
	case h <= 40:
		return 3
	case h <= 50:
		return 1
	case h <= 90:
		return 0
	case h <= 110:
		return 1
	case h <= 130:
		return 2
	}
	return 3
}

func pointsTemp(t float64) int {
	switch {
	case t <= 35.0:
		return 3
	case t <= 36.0:
		return 1
	case t <= 38.0:
		return 0
	case t <= 39.0:
		return 1
	}
	return 2
}

// critical is our own safety rule, outside NEWS2. A vital at one of these
// extremes needs a person now, even if the other vitals look fine and the
// total is low. It also covers the case where only one vital is measured.
func critical(v Vitals) []string {
	var out []string
	if v.SpO2 != nil && *v.SpO2 <= 85 {
		out = append(out, "oxygen saturation 85% or lower")
	}
	if v.SystolicBP != nil && *v.SystolicBP <= 80 {
		out = append(out, "systolic blood pressure 80 or lower")
	}
	if v.HeartRate != nil && *v.HeartRate <= 35 {
		out = append(out, "heart rate 35 or lower")
	}
	if v.HeartRate != nil && *v.HeartRate >= 150 {
		out = append(out, "heart rate 150 or higher")
	}
	if v.RespRate != nil && *v.RespRate <= 6 {
		out = append(out, "breathing rate 6 or lower")
	}
	if v.RespRate != nil && *v.RespRate >= 35 {
		out = append(out, "breathing rate 35 or higher")
	}
	if v.TemperatureC != nil {
		t := round1(*v.TemperatureC)
		if t >= 40.5 {
			out = append(out, "temperature 40.5 C or higher")
		}
		if t <= 33.0 {
			out = append(out, "temperature 33.0 C or lower")
		}
	}
	return out
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
