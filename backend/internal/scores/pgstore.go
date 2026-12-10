package scores

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) Save(ctx context.Context, readingID string, r news2.Result, ages news2.Ages) error {
	detail, err := json.Marshal(NewDetail(r, ages))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO early_warning_scores (reading_id, score, parts, level)
		 VALUES ($1::uuid, $2::int, $3::text::jsonb, $4)
		 ON CONFLICT (reading_id) DO UPDATE SET score = EXCLUDED.score, parts = EXCLUDED.parts, level = EXCLUDED.level`,
		readingID, r.Score, string(detail), string(r.Level))
	return err
}

const cols = `e.id::text, e.reading_id::text, r.patient_id::text, e.score::int, e.level, e.parts::text, r.recorded_at, e.created_at`

func scan(row pgx.Row) (Score, error) {
	var sc Score
	var level, parts string
	if err := row.Scan(&sc.ID, &sc.ReadingID, &sc.PatientID, &sc.Score, &level, &parts, &sc.RecordedAt, &sc.CreatedAt); err != nil {
		return Score{}, err
	}
	sc.Level = news2.Level(level)
	if err := json.Unmarshal([]byte(parts), &sc.Detail); err != nil {
		return Score{}, err
	}
	return sc, nil
}

func collect(rows pgx.Rows, err error) ([]Score, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Score
	for rows.Next() {
		sc, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *PGStore) ListByPatient(ctx context.Context, patientID string, limit int) ([]Score, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+cols+` FROM early_warning_scores e JOIN readings r ON r.id = e.reading_id
		 WHERE r.patient_id = $1::uuid ORDER BY r.recorded_at DESC LIMIT $2::int`, patientID, limit)
	return collect(rows, err)
}
