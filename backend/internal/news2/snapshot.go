package news2

import "time"

// Obs is one reading, cut down to what scoring needs.
type Obs struct {
	At           time.Time
	RespRate     *int
	SpO2         *int
	SystolicBP   *int
	HeartRate    *int
	TemperatureC *float64
}

// How old a vital may be and still count. A pulse oximeter on the wrist sends
// every few seconds, so its numbers go stale fast. A nurse takes blood pressure
// and temperature by hand, maybe every few hours, and those stay useful longer.
// A value older than this is treated as missing. We never guess.
const (
	MaxAgeContinuous = 15 * time.Minute // heart rate, SpO2, breathing rate
	MaxAgeSpot       = 6 * time.Hour    // blood pressure, temperature
)

// Age of each vital in the snapshot, in seconds. Used for display.
type Ages map[string]int

// Snapshot builds one set of vitals for time "at" out of recent readings.
// For each vital it takes the newest value that is not in the future and is not
// too old. Readings can be in any order.
func Snapshot(obs []Obs, at time.Time) (Vitals, Ages) {
	var v Vitals
	ages := Ages{}

	// newest[i] is the newest time we have used for vital i.
	newest := map[string]time.Time{}
	take := func(name string, t time.Time, maxAge time.Duration) bool {
		if t.After(at) || at.Sub(t) > maxAge {
			return false
		}
		if prev, ok := newest[name]; ok && !t.After(prev) {
			return false
		}
		newest[name] = t
		ages[name] = int(at.Sub(t) / time.Second)
		return true
	}

	for _, o := range obs {
		if o.RespRate != nil && take(PartRespRate, o.At, MaxAgeContinuous) {
			v.RespRate = o.RespRate
		}
		if o.SpO2 != nil && take(PartSpO2, o.At, MaxAgeContinuous) {
			v.SpO2 = o.SpO2
		}
		if o.HeartRate != nil && take(PartHeartRate, o.At, MaxAgeContinuous) {
			v.HeartRate = o.HeartRate
		}
		if o.SystolicBP != nil && take(PartSystolicBP, o.At, MaxAgeSpot) {
			v.SystolicBP = o.SystolicBP
		}
		if o.TemperatureC != nil && take(PartTemp, o.At, MaxAgeSpot) {
			v.TemperatureC = o.TemperatureC
		}
	}
	return v, ages
}
