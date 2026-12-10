package readings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

// temperature_c is cast to float8 so it scans into a Go float64.
const columns = `id::text, patient_id::text, device_id::text, source, heart_rate::int, spo2::int,
	temperature_c::float8, resp_rate::int, systolic_bp::int, diastolic_bp::int, recorded_at, received_at`

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func scan(row pgx.Row) (Reading, error) {
	var r Reading
	err := row.Scan(&r.ID, &r.PatientID, &r.DeviceID, &r.Source, &r.HeartRate, &r.SpO2,
		&r.TemperatureC, &r.RespRate, &r.SystolicBP, &r.DiastolicBP, &r.RecordedAt, &r.ReceivedAt)
	return r, err
}

func (s *PGStore) Insert(ctx context.Context, in NewReading) (Reading, error) {
	r, err := scan(s.pool.QueryRow(ctx,
		`INSERT INTO readings (patient_id, device_id, source, heart_rate, spo2, temperature_c,
		                       resp_rate, systolic_bp, diastolic_bp, recorded_at)
		 VALUES ($1::uuid, $2::text::uuid, $3, $4::int, $5::int, $6::float8::numeric, $7::int, $8::int, $9::int, $10)
		 RETURNING `+columns,
		in.PatientID, in.DeviceID, in.Source, in.HeartRate, in.SpO2, in.TemperatureC,
		in.RespRate, in.SystolicBP, in.DiastolicBP, in.RecordedAt))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // patient does not exist
		return Reading{}, ErrPatientNotFound
	}
	return r, err
}

func (s *PGStore) ListByPatient(ctx context.Context, patientID string, since *time.Time, limit int) ([]Reading, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+columns+` FROM readings
		 WHERE patient_id = $1::uuid AND ($2::timestamptz IS NULL OR recorded_at >= $2::timestamptz)
		 ORDER BY recorded_at DESC LIMIT $3::int`, patientID, since, limit)
	return collect(rows, err)
}

func (s *PGStore) LatestPerPatient(ctx context.Context) ([]Reading, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (r.patient_id) `+prefixed("r.")+`
		 FROM readings r JOIN patients p ON p.id = r.patient_id
		 WHERE p.active
		 ORDER BY r.patient_id, r.recorded_at DESC`)
	return collect(rows, err)
}

func collect(rows pgx.Rows, err error) ([]Reading, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reading
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// prefixed is the column list with a table alias in front of each column.
func prefixed(alias string) string {
	return alias + `id::text, ` + alias + `patient_id::text, ` + alias + `device_id::text, ` + alias + `source, ` +
		alias + `heart_rate::int, ` + alias + `spo2::int, ` + alias + `temperature_c::float8, ` +
		alias + `resp_rate::int, ` + alias + `systolic_bp::int, ` + alias + `diastolic_bp::int, ` +
		alias + `recorded_at, ` + alias + `received_at`
}

// NewestVitals asks for the newest value of each vital with one small query
// each (the (patient_id, recorded_at) index makes each one quick), joined with
// UNION ALL. Looking for "newest value that is not null" per vital, and not
// "the newest 500 readings", means a blood pressure taken an hour ago is still
// found when the wrist sensor has sent thousands of readings since.
func (s *PGStore) NewestVitals(ctx context.Context, patientID string, at time.Time) ([]Vital, error) {
	const one = `(SELECT '%[1]s' AS name, %[1]s::float8 AS value, recorded_at AS at FROM readings
		WHERE patient_id = $1::uuid AND %[1]s IS NOT NULL AND recorded_at <= $2::timestamptz AND recorded_at >= %[2]s::timestamptz
		ORDER BY recorded_at DESC LIMIT 1)`
	continuous, spot := "$3", "$4"
	q := fmt.Sprintf(one, VitalHeartRate, continuous) + " UNION ALL " +
		fmt.Sprintf(one, VitalSpO2, continuous) + " UNION ALL " +
		fmt.Sprintf(one, VitalRespRate, continuous) + " UNION ALL " +
		fmt.Sprintf(one, VitalSystolic, spot) + " UNION ALL " +
		fmt.Sprintf(one, VitalDiastolic, spot) + " UNION ALL " +
		fmt.Sprintf(one, VitalTemperature, spot)

	rows, err := s.pool.Query(ctx, q, patientID, at, at.Add(-news2.MaxAgeContinuous), at.Add(-news2.MaxAgeSpot))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Vital
	for rows.Next() {
		var v Vital
		if err := rows.Scan(&v.Name, &v.Value, &v.At); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PGStore) LatestRecordedAt(ctx context.Context, patientID string) (time.Time, bool, error) {
	var t *time.Time
	err := s.pool.QueryRow(ctx, `SELECT max(recorded_at) FROM readings WHERE patient_id = $1::uuid`, patientID).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, false, err
	}
	return *t, true, nil
}
