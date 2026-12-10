package alerts

import (
	"fmt"
	"strings"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

// How long after a nurse acknowledges an alert we remind them if the patient
// is still just as bad. The sicker the patient, the shorter the wait.
func reAlertAfter(l news2.Level) time.Duration {
	switch l {
	case news2.LevelHigh:
		return 30 * time.Minute
	case news2.LevelMedium:
		return time.Hour
	}
	return 4 * time.Hour
}

// Decision is what Decide says to do.
type Decision struct {
	Raise   bool
	Message string
}

// Decide says if a new alert must be raised, given the patient's live alert
// (nil if none) and the newest score. It never talks to a database or a clock,
// so every rule can be tested.
//
//  1. A "low" score raises nothing.
//  2. No live alert: raise one.
//  3. The patient is worse than the live alert said: raise a new, higher one
//     (escalation). This also works while the old alert is acknowledged.
//  4. The live alert was acknowledged a while ago and the patient is still at
//     that level or worse: remind the nurse with a new alert.
//  5. Otherwise do nothing. The nurse already knows. This is the "no
//     duplicates" rule.
//
// A patient getting better never closes an alert. A nurse does that.
func Decide(active *Alert, res news2.Result, now time.Time) Decision {
	if res.Level.Rank() == 0 {
		return Decision{}
	}
	if active == nil {
		return Decision{Raise: true, Message: Message(res, "")}
	}
	if res.Level.Rank() > active.Level.Rank() {
		return Decision{Raise: true, Message: Message(res, fmt.Sprintf("Worse than before (was %s). ", label(active.Level)))}
	}
	if active.Status == StatusAcknowledged && active.AcknowledgedAt != nil &&
		res.Level.Rank() >= active.Level.Rank() &&
		now.Sub(*active.AcknowledgedAt) >= reAlertAfter(res.Level) {
		return Decision{Raise: true, Message: Message(res, "Still at this level after you acknowledged. ")}
	}
	return Decision{}
}

var partName = map[string]string{
	news2.PartRespRate:   "breathing rate",
	news2.PartSpO2:       "oxygen saturation",
	news2.PartSystolicBP: "systolic blood pressure",
	news2.PartHeartRate:  "heart rate",
	news2.PartTemp:       "temperature",
}

var partUnit = map[string]string{
	news2.PartRespRate:   "/min",
	news2.PartSpO2:       "%",
	news2.PartSystolicBP: " mmHg",
	news2.PartHeartRate:  " bpm",
	news2.PartTemp:       " C",
}

func label(l news2.Level) string {
	switch l {
	case news2.LevelLowMedium:
		return "low-medium"
	}
	return string(l)
}

// Message is the sentence the nurse reads. It lists only the parts that scored,
// then anything critical, then what we could not measure.
func Message(res news2.Result, prefix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	fmt.Fprintf(&b, "NEWS2 score %d (%s).", res.Score, label(res.Level))

	var scored []string
	for _, name := range news2.Parts {
		p, ok := res.Parts[name]
		if !ok || p.Points == 0 {
			continue
		}
		scored = append(scored, fmt.Sprintf("%s %s%s (+%d)", partName[name], num(p.Value), partUnit[name], p.Points))
	}
	if len(scored) > 0 {
		b.WriteString(" " + strings.Join(scored, ", ") + ".")
	}
	if len(res.Critical) > 0 {
		b.WriteString(" Critical: " + strings.Join(res.Critical, "; ") + ".")
	}
	if len(res.Missing) > 0 {
		var m []string
		for _, name := range res.Missing {
			m = append(m, partName[name])
		}
		b.WriteString(" Not measured: " + strings.Join(m, ", ") + ".")
	}
	return b.String()
}

func num(f float64) string {
	if f == float64(int(f)) {
		return fmt.Sprintf("%d", int(f))
	}
	return fmt.Sprintf("%.1f", f)
}
