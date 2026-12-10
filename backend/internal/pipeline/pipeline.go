// Package pipeline is what happens after a reading is saved:
// score it, save the score, check for an alert, tell the browsers.
package pipeline

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/alerts"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/events"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/readings"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/scores"
)

// History is how we read a patient's recent vitals. readings.Store does.
type History interface {
	NewestVitals(ctx context.Context, patientID string, at time.Time) ([]readings.Vital, error)
	LatestRecordedAt(ctx context.Context, patientID string) (time.Time, bool, error)
}

// Evaluator decides about alerts. *alerts.Engine does.
type Evaluator interface {
	Evaluate(ctx context.Context, patientID, readingID string, res news2.Result) (*alerts.Alert, error)
}

// Publisher sends live events. *events.Hub does.
type Publisher interface {
	Publish(kind, patientID, alertID string)
}

type Pipeline struct {
	History History
	Scores  scores.Store
	Alerts  Evaluator
	Events  Publisher
}

// Process scores one saved reading. The reading is already safe in the
// database, so a failure here is logged by the caller and never loses data.
func (p *Pipeline) Process(ctx context.Context, rd readings.Reading) error {
	vitals, err := p.History.NewestVitals(ctx, rd.PatientID, rd.RecordedAt)
	if err != nil {
		return fmt.Errorf("load vitals: %w", err)
	}
	// Add the reading itself, so we never score without it. If the database
	// already gave us these numbers, the copy changes nothing.
	obs := append(ToObs(vitals), ReadingObs(rd))
	snap, ages := news2.Snapshot(obs, rd.RecordedAt)
	res := news2.Score(snap)

	if err := p.Scores.Save(ctx, rd.ID, res, ages); err != nil {
		return fmt.Errorf("save score: %w", err)
	}

	// A late reading (a device sending a saved backlog) must not raise an alert
	// about the past. Only the newest reading decides.
	var alertID string
	var alertErr error
	newest, ok, err := p.History.LatestRecordedAt(ctx, rd.PatientID)
	if err != nil {
		alertErr = fmt.Errorf("latest reading time: %w", err)
	} else if !ok || !newest.After(rd.RecordedAt) {
		a, err := p.Alerts.Evaluate(ctx, rd.PatientID, rd.ID, res)
		if err != nil {
			alertErr = fmt.Errorf("alerts: %w", err)
		} else if a != nil {
			alertID = a.ID
			log.Printf("alert: patient %s level %s score %d", a.PatientID, a.Level, res.Score)
		}
	}

	// Tell the browsers even if the alert step failed: the new reading is real.
	p.Events.Publish(events.Reading, rd.PatientID, "")
	if alertID != "" {
		p.Events.Publish(events.AlertRaised, rd.PatientID, alertID)
	}
	return alertErr
}

// ToObs turns single vitals into observations for news2.Snapshot.
func ToObs(vs []readings.Vital) []news2.Obs {
	out := make([]news2.Obs, 0, len(vs))
	for _, v := range vs {
		o := news2.Obs{At: v.At}
		n := int(v.Value + 0.5)
		switch v.Name {
		case readings.VitalHeartRate:
			o.HeartRate = &n
		case readings.VitalSpO2:
			o.SpO2 = &n
		case readings.VitalRespRate:
			o.RespRate = &n
		case readings.VitalSystolic:
			o.SystolicBP = &n
		case readings.VitalTemperature:
			t := v.Value
			o.TemperatureC = &t
		default:
			continue // diastolic is not part of NEWS2
		}
		out = append(out, o)
	}
	return out
}

// ReadingObs cuts one reading down to what scoring needs.
func ReadingObs(r readings.Reading) news2.Obs {
	return news2.Obs{
		At: r.RecordedAt, RespRate: r.RespRate, SpO2: r.SpO2, SystolicBP: r.SystolicBP,
		HeartRate: r.HeartRate, TemperatureC: r.TemperatureC,
	}
}
