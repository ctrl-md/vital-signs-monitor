package alerts

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

var t0 = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

func result(level news2.Level, score int) news2.Result {
	return news2.Result{Score: score, Level: level, Parts: map[string]news2.Part{}}
}

func live(level news2.Level, status string, ackAgo time.Duration) *Alert {
	a := &Alert{Level: level, Status: status}
	if status == StatusAcknowledged {
		at := t0.Add(-ackAgo)
		a.AcknowledgedAt = &at
	}
	return a
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name   string
		active *Alert
		res    news2.Result
		raise  bool
		inMsg  string
	}{
		{"low score, no alert", nil, result(news2.LevelLow, 2), false, ""},
		{"low score never closes or raises", live(news2.LevelHigh, StatusOpen, 0), result(news2.LevelLow, 0), false, ""},
		{"first alert at low-medium", nil, result(news2.LevelLowMedium, 3), true, "low-medium"},
		{"first alert at medium", nil, result(news2.LevelMedium, 5), true, "medium"},
		{"first alert at high", nil, result(news2.LevelHigh, 8), true, "high"},

		{"same level, still open: no duplicate", live(news2.LevelMedium, StatusOpen, 0), result(news2.LevelMedium, 6), false, ""},
		{"lower level, still open: nothing", live(news2.LevelHigh, StatusOpen, 0), result(news2.LevelMedium, 5), false, ""},
		{"worse level: escalate", live(news2.LevelMedium, StatusOpen, 0), result(news2.LevelHigh, 7), true, "Worse than before (was medium)"},
		{"worse than an acknowledged alert: escalate at once", live(news2.LevelLowMedium, StatusAcknowledged, time.Minute), result(news2.LevelMedium, 5), true, "Worse than before"},

		{"acknowledged a minute ago, same level: wait", live(news2.LevelHigh, StatusAcknowledged, time.Minute), result(news2.LevelHigh, 8), false, ""},
		{"high acknowledged 29 min ago: wait", live(news2.LevelHigh, StatusAcknowledged, 29*time.Minute), result(news2.LevelHigh, 8), false, ""},
		{"high acknowledged 30 min ago: remind", live(news2.LevelHigh, StatusAcknowledged, 30*time.Minute), result(news2.LevelHigh, 8), true, "after you acknowledged"},
		{"medium acknowledged 59 min ago: wait", live(news2.LevelMedium, StatusAcknowledged, 59*time.Minute), result(news2.LevelMedium, 5), false, ""},
		{"medium acknowledged 60 min ago: remind", live(news2.LevelMedium, StatusAcknowledged, time.Hour), result(news2.LevelMedium, 5), true, "after you acknowledged"},
		{"low-medium acknowledged 3h ago: wait", live(news2.LevelLowMedium, StatusAcknowledged, 3*time.Hour), result(news2.LevelLowMedium, 3), false, ""},
		{"low-medium acknowledged 4h ago: remind", live(news2.LevelLowMedium, StatusAcknowledged, 4*time.Hour), result(news2.LevelLowMedium, 3), true, "after you acknowledged"},
		{"acknowledged long ago but patient is better: nothing", live(news2.LevelHigh, StatusAcknowledged, 5*time.Hour), result(news2.LevelMedium, 5), false, ""},
		{"acknowledged long ago, patient is fine: nothing", live(news2.LevelHigh, StatusAcknowledged, 5*time.Hour), result(news2.LevelLow, 0), false, ""},
		{"open for hours is not re-raised (the nurse has not seen it, and it is on screen)", live(news2.LevelHigh, StatusOpen, 0), result(news2.LevelHigh, 9), false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Decide(c.active, c.res, t0)
			if d.Raise != c.raise {
				t.Fatalf("raise = %v, want %v", d.Raise, c.raise)
			}
			if c.raise && !strings.Contains(d.Message, c.inMsg) {
				t.Fatalf("message %q should contain %q", d.Message, c.inMsg)
			}
			if !c.raise && d.Message != "" {
				t.Fatalf("no alert should carry no message, got %q", d.Message)
			}
		})
	}
}

func TestMessage(t *testing.T) {
	res := news2.Score(news2.Vitals{RespRate: ip(25), SpO2: ip(91), HeartRate: ip(72), TemperatureC: fp(38.5)})
	msg := Message(res, "")
	for _, want := range []string{
		"NEWS2 score 7 (high).", "breathing rate 25/min (+3)", "oxygen saturation 91% (+3)", "temperature 38.5 C (+1)",
		"Not measured: systolic blood pressure.",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q is missing %q", msg, want)
		}
	}
	if strings.Contains(msg, "heart rate") {
		t.Errorf("a vital that scored 0 should not be listed: %q", msg)
	}
}

func TestMessageCritical(t *testing.T) {
	msg := Message(news2.Score(news2.Vitals{SpO2: ip(80)}), "")
	if !strings.Contains(msg, "Critical: oxygen saturation 85% or lower.") || !strings.Contains(msg, "(high)") {
		t.Fatalf("%q", msg)
	}
}

// ---- engine ----

func TestEngineRaisesOnceThenEscalates(t *testing.T) {
	store := NewMemStore()
	eng := NewEngine(store)
	ctx := context.Background()

	if a, err := eng.Evaluate(ctx, "p1", "r1", result(news2.LevelLow, 1)); a != nil || err != nil {
		t.Fatalf("low: %v %v", a, err)
	}
	a, err := eng.Evaluate(ctx, "p1", "r2", result(news2.LevelMedium, 5))
	if err != nil || a == nil || a.Level != news2.LevelMedium || a.Status != StatusOpen {
		t.Fatalf("first: %+v %v", a, err)
	}
	// Same level again: no duplicate.
	if a, _ := eng.Evaluate(ctx, "p1", "r3", result(news2.LevelMedium, 6)); a != nil {
		t.Fatalf("duplicate raised: %+v", a)
	}
	// Worse: a new alert, and the old one is closed.
	b, _ := eng.Evaluate(ctx, "p1", "r4", result(news2.LevelHigh, 8))
	if b == nil || b.Level != news2.LevelHigh {
		t.Fatalf("escalation: %+v", b)
	}
	active, _ := store.List(ctx, Filter{Status: "active"})
	if len(active) != 1 || active[0].ID != b.ID {
		t.Fatalf("exactly one live alert expected: %+v", active)
	}
	old, _ := store.Get(ctx, a.ID)
	if old.Status != StatusResolved || old.ResolvedBy != nil {
		t.Fatalf("the old alert should be closed by the system: %+v", old)
	}
	// Another patient is separate.
	if c, _ := eng.Evaluate(ctx, "p2", "r5", result(news2.LevelMedium, 5)); c == nil {
		t.Fatal("patient 2 should get their own alert")
	}
}

func TestEngineRemindsAfterAcknowledgeAndKeepsAuditFields(t *testing.T) {
	store := NewMemStore()
	now := t0
	store.Now = func() time.Time { return now }
	eng := NewEngine(store)
	eng.now = func() time.Time { return now }
	ctx := context.Background()

	a, _ := eng.Evaluate(ctx, "p1", "r1", result(news2.LevelHigh, 8))
	if _, err := store.Acknowledge(ctx, a.ID, "nurse-1"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(29 * time.Minute)
	if x, _ := eng.Evaluate(ctx, "p1", "r2", result(news2.LevelHigh, 8)); x != nil {
		t.Fatal("too early to remind")
	}
	now = now.Add(2 * time.Minute)
	x, _ := eng.Evaluate(ctx, "p1", "r3", result(news2.LevelHigh, 8))
	if x == nil || x.Status != StatusOpen {
		t.Fatalf("expected a reminder, got %+v", x)
	}
	old, _ := store.Get(ctx, a.ID)
	if old.AcknowledgedBy == nil || *old.AcknowledgedBy != "nurse-1" {
		t.Fatalf("the acknowledgement must stay on the old alert: %+v", old)
	}
}

func TestMemStoreStateRules(t *testing.T) {
	s := NewMemStore()
	ctx := context.Background()
	a, _ := s.Create(ctx, NewAlert{PatientID: "p", Level: news2.LevelMedium, Score: 5, Message: "m"})
	if _, err := s.Acknowledge(ctx, a.ID, "n"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Acknowledge(ctx, a.ID, "n"); err != ErrWrongState {
		t.Fatalf("second acknowledge: %v", err)
	}
	if _, err := s.Resolve(ctx, a.ID, "n"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(ctx, a.ID, "n"); err != ErrWrongState {
		t.Fatalf("second resolve: %v", err)
	}
	if _, err := s.Resolve(ctx, "nope", "n"); err != ErrNotFound {
		t.Fatalf("unknown: %v", err)
	}
}
