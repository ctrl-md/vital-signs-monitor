package news2

import (
	"reflect"
	"testing"
	"time"
)

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

// Every boundary of the NEWS2 chart, one on each side.
func TestPointsTables(t *testing.T) {
	check := func(name string, fn func(int) int, cases map[int]int) {
		for in, want := range cases {
			if got := fn(in); got != want {
				t.Errorf("%s(%d) = %d, want %d", name, in, got, want)
			}
		}
	}
	check("resp_rate", pointsRespRate, map[int]int{
		3: 3, 8: 3, 9: 1, 11: 1, 12: 0, 20: 0, 21: 2, 24: 2, 25: 3, 40: 3})
	check("spo2", pointsSpO2, map[int]int{
		70: 3, 91: 3, 92: 2, 93: 2, 94: 1, 95: 1, 96: 0, 100: 0})
	check("systolic", pointsSystolic, map[int]int{
		60: 3, 90: 3, 91: 2, 100: 2, 101: 1, 110: 1, 111: 0, 219: 0, 220: 3, 260: 3})
	check("heart_rate", pointsHeartRate, map[int]int{
		30: 3, 40: 3, 41: 1, 50: 1, 51: 0, 90: 0, 91: 1, 110: 1, 111: 2, 130: 2, 131: 3, 200: 3})

	for in, want := range map[float64]int{
		33.0: 3, 35.0: 3, 35.1: 1, 36.0: 1, 36.1: 0, 38.0: 0, 38.1: 1, 39.0: 1, 39.1: 2, 41.0: 2} {
		if got := pointsTemp(in); got != want {
			t.Errorf("temp(%.1f) = %d, want %d", in, got, want)
		}
	}
}

func TestScoreHealthyPatient(t *testing.T) {
	r := Score(Vitals{RespRate: ip(16), SpO2: ip(98), SystolicBP: ip(120), HeartRate: ip(72), TemperatureC: fp(36.8)})
	if r.Score != 0 || r.Level != LevelLow || len(r.Missing) != 0 || len(r.Critical) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestScoreSumsParts(t *testing.T) {
	// rr 22 (2) + spo2 94 (1) + sbp 105 (1) + hr 95 (1) + temp 38.5 (1) = 6
	r := Score(Vitals{RespRate: ip(22), SpO2: ip(94), SystolicBP: ip(105), HeartRate: ip(95), TemperatureC: fp(38.5)})
	if r.Score != 6 || r.Level != LevelMedium {
		t.Fatalf("%+v", r)
	}
	if r.Parts[PartRespRate].Points != 2 || r.Parts[PartTemp].Value != 38.5 {
		t.Fatalf("parts: %+v", r.Parts)
	}
}

func TestLevels(t *testing.T) {
	cases := []struct {
		name string
		v    Vitals
		want Level
	}{
		{"total 4 no red", Vitals{RespRate: ip(22), SpO2: ip(94), HeartRate: ip(95)}, LevelLow}, // 2+1+1
		{"single red in a low total", Vitals{RespRate: ip(7), HeartRate: ip(70)}, LevelLowMedium},
		{"total 5", Vitals{RespRate: ip(22), SpO2: ip(93), HeartRate: ip(95)}, LevelMedium},  // 2+2+1
		{"total 6", Vitals{RespRate: ip(22), SpO2: ip(93), HeartRate: ip(112)}, LevelMedium}, // 2+2+2
	}
	for _, c := range cases {
		if got := Score(c.v).Level; got != c.want {
			t.Errorf("%s: level %q, want %q (score %d)", c.name, got, c.want, Score(c.v).Score)
		}
	}
	// total 7 or more is high
	r := Score(Vitals{RespRate: ip(22), SpO2: ip(93), SystolicBP: ip(95), HeartRate: ip(95)}) // 2+2+2+1
	if r.Score != 7 || r.Level != LevelHigh {
		t.Fatalf("%+v", r)
	}
}

func TestRedScoreDoesNotLowerAHigherLevel(t *testing.T) {
	// Total 7 with a red part must stay high, not drop to low_medium.
	r := Score(Vitals{RespRate: ip(25), SpO2: ip(92), SystolicBP: ip(100), HeartRate: ip(95)}) // 3+2+2+1 = 8
	if r.Level != LevelHigh {
		t.Fatalf("%+v", r)
	}
}

func TestMissingVitalsAreListedAndNotScored(t *testing.T) {
	r := Score(Vitals{HeartRate: ip(72)})
	want := []string{PartRespRate, PartSpO2, PartSystolicBP, PartTemp}
	if !reflect.DeepEqual(r.Missing, want) {
		t.Fatalf("missing = %v, want %v", r.Missing, want)
	}
	if len(r.Parts) != 1 || r.Score != 0 {
		t.Fatalf("%+v", r)
	}
	if got := Score(Vitals{}); len(got.Missing) != 5 || got.Score != 0 {
		t.Fatalf("empty: %+v", got)
	}
}

func TestTemperatureIsRoundedBeforeScoring(t *testing.T) {
	// 36.04 shows as 36.0 on the screen, so it must score as 36.0 (1 point).
	if r := Score(Vitals{TemperatureC: fp(36.04)}); r.Parts[PartTemp].Points != 1 {
		t.Fatalf("%+v", r.Parts)
	}
	if r := Score(Vitals{TemperatureC: fp(36.06)}); r.Parts[PartTemp].Points != 0 {
		t.Fatalf("%+v", r.Parts)
	}
}

func TestCriticalOverrideMakesLevelHigh(t *testing.T) {
	cases := map[string]Vitals{
		"spo2 85":   {SpO2: ip(85)},
		"sbp 80":    {SystolicBP: ip(80)},
		"hr 35":     {HeartRate: ip(35)},
		"hr 150":    {HeartRate: ip(150)},
		"rr 6":      {RespRate: ip(6)},
		"rr 35":     {RespRate: ip(35)},
		"temp 40.5": {TemperatureC: fp(40.5)},
		"temp 33":   {TemperatureC: fp(33.0)},
	}
	for name, v := range cases {
		r := Score(v)
		if r.Level != LevelHigh || len(r.Critical) == 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// Just inside the limits: not critical.
	for name, v := range map[string]Vitals{
		"spo2 86": {SpO2: ip(86)}, "sbp 81": {SystolicBP: ip(81)}, "hr 36": {HeartRate: ip(36)},
		"hr 149": {HeartRate: ip(149)}, "rr 7": {RespRate: ip(7)}, "rr 34": {RespRate: ip(34)},
		"temp 40.4": {TemperatureC: fp(40.4)}, "temp 33.1": {TemperatureC: fp(33.1)},
	} {
		if r := Score(v); len(r.Critical) != 0 {
			t.Errorf("%s should not be critical: %+v", name, r)
		}
	}
}

func TestLevelRank(t *testing.T) {
	order := []Level{LevelLow, LevelLowMedium, LevelMedium, LevelHigh}
	for i := 1; i < len(order); i++ {
		if order[i-1].Rank() >= order[i].Rank() {
			t.Fatalf("rank not increasing at %v", order[i])
		}
	}
	if Level("junk").Rank() != 0 {
		t.Fatal("unknown level should rank 0")
	}
}

// ---- snapshot ----

var t0 = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

func TestSnapshotTakesNewestValuePerVital(t *testing.T) {
	obs := []Obs{
		{At: t0.Add(-5 * time.Minute), HeartRate: ip(70), SpO2: ip(97)},
		{At: t0.Add(-1 * time.Minute), HeartRate: ip(80)}, // newer HR, no SpO2
		{At: t0.Add(-2 * time.Hour), SystolicBP: ip(118), TemperatureC: fp(37.0)},
	}
	v, ages := Snapshot(obs, t0)
	if *v.HeartRate != 80 || *v.SpO2 != 97 || *v.SystolicBP != 118 || *v.TemperatureC != 37.0 {
		t.Fatalf("%+v", v)
	}
	if v.RespRate != nil {
		t.Fatal("resp rate was never measured")
	}
	if ages[PartHeartRate] != 60 || ages[PartSpO2] != 300 || ages[PartSystolicBP] != 7200 {
		t.Fatalf("ages %v", ages)
	}
}

func TestSnapshotOrderDoesNotMatter(t *testing.T) {
	a := Obs{At: t0.Add(-10 * time.Minute), HeartRate: ip(60)}
	b := Obs{At: t0.Add(-1 * time.Minute), HeartRate: ip(90)}
	v1, _ := Snapshot([]Obs{a, b}, t0)
	v2, _ := Snapshot([]Obs{b, a}, t0)
	if *v1.HeartRate != 90 || *v2.HeartRate != 90 {
		t.Fatalf("%d %d", *v1.HeartRate, *v2.HeartRate)
	}
}

func TestSnapshotDropsStaleAndFutureValues(t *testing.T) {
	obs := []Obs{
		{At: t0.Add(-16 * time.Minute), HeartRate: ip(70), SpO2: ip(97), RespRate: ip(16)}, // too old for continuous
		{At: t0.Add(-7 * time.Hour), SystolicBP: ip(120), TemperatureC: fp(37)},            // too old for spot
		{At: t0.Add(time.Minute), HeartRate: ip(200)},                                      // in the future
	}
	v, _ := Snapshot(obs, t0)
	if v.HeartRate != nil || v.SpO2 != nil || v.RespRate != nil || v.SystolicBP != nil || v.TemperatureC != nil {
		t.Fatalf("stale or future values must be dropped: %+v", v)
	}
	// Exactly at the limit still counts.
	v, _ = Snapshot([]Obs{{At: t0.Add(-MaxAgeContinuous), HeartRate: ip(70)}, {At: t0.Add(-MaxAgeSpot), SystolicBP: ip(120)}}, t0)
	if v.HeartRate == nil || v.SystolicBP == nil {
		t.Fatalf("values at the limit should count: %+v", v)
	}
}

func TestSnapshotLongBPStillScoresWithFreshPulse(t *testing.T) {
	obs := []Obs{
		{At: t0.Add(-3 * time.Hour), SystolicBP: ip(88), TemperatureC: fp(36.5)}, // nurse took BP: low
		{At: t0.Add(-30 * time.Second), HeartRate: ip(95), SpO2: ip(97), RespRate: ip(18)},
	}
	v, _ := Snapshot(obs, t0)
	r := Score(v)
	if r.Parts[PartSystolicBP].Points != 3 || r.Level != LevelLowMedium {
		t.Fatalf("%+v", r)
	}
}
