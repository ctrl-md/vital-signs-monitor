package readings

import (
	"strings"
	"testing"
	"time"
)

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

var now = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

func TestValidate(t *testing.T) {
	past := now.Add(-time.Hour)
	future := now.Add(10 * time.Minute)
	slightlyAhead := now.Add(2 * time.Minute)
	old := now.Add(-8 * 24 * time.Hour)

	cases := []struct {
		name    string
		in      Input
		wantErr string // empty = valid
	}{
		{"empty", Input{}, "at least one"},
		{"heart rate only", Input{HeartRate: ip(72)}, ""},
		{"all vitals", Input{HeartRate: ip(80), SpO2: ip(97), TemperatureC: fp(36.8), RespRate: ip(16), SystolicBP: ip(120), DiastolicBP: ip(80)}, ""},
		{"low edge ok", Input{HeartRate: ip(20)}, ""},
		{"hr too low", Input{HeartRate: ip(19)}, "heart_rate"},
		{"hr too high", Input{HeartRate: ip(251)}, "heart_rate"},
		{"hr zero", Input{HeartRate: ip(0)}, "heart_rate"},
		{"spo2 over 100", Input{SpO2: ip(101)}, "spo2"},
		{"spo2 too low", Input{SpO2: ip(49)}, "spo2"},
		{"temp low", Input{TemperatureC: fp(24.9)}, "temperature_c"},
		{"temp high", Input{TemperatureC: fp(45.1)}, "temperature_c"},
		{"temp fever ok", Input{TemperatureC: fp(40.2)}, ""},
		{"rr too high", Input{RespRate: ip(61)}, "resp_rate"},
		{"rr too low", Input{RespRate: ip(2)}, "resp_rate"},
		{"sbp alone", Input{SystolicBP: ip(120)}, "together"},
		{"dbp alone", Input{DiastolicBP: ip(80)}, "together"},
		{"dbp not below sbp", Input{SystolicBP: ip(80), DiastolicBP: ip(80)}, "lower"},
		{"dbp above sbp", Input{SystolicBP: ip(70), DiastolicBP: ip(90)}, "lower"},
		{"sbp too high", Input{SystolicBP: ip(301), DiastolicBP: ip(80)}, "systolic_bp"},
		{"recorded in past ok", Input{HeartRate: ip(70), RecordedAt: &past}, ""},
		{"clock drift ok", Input{HeartRate: ip(70), RecordedAt: &slightlyAhead}, ""},
		{"future", Input{HeartRate: ip(70), RecordedAt: &future}, "future"},
		{"too old", Input{HeartRate: ip(70), RecordedAt: &old}, "7 days"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := c.in.Validate(now)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, c.wantErr)
			}
		})
	}
}

func TestValidateDefaultsRecordedAtToNow(t *testing.T) {
	at, err := Input{HeartRate: ip(70)}.Validate(now)
	if err != nil || !at.Equal(now) {
		t.Fatalf("at=%v err=%v", at, err)
	}
}

func TestRoundTemp(t *testing.T) {
	if got := *roundTemp(fp(36.84)); got != 36.8 {
		t.Errorf("got %v", got)
	}
	if got := *roundTemp(fp(37.25)); got != 37.3 && got != 37.2 {
		t.Errorf("got %v", got)
	}
	if roundTemp(nil) != nil {
		t.Error("nil should stay nil")
	}
}
