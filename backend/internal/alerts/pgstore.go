package alerts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/news2"
)

const cols = `id::text, patient_id::text, reading_id::text, level, score::int, message, status, created_at,
	acknowledged_by::text, acknowledged_at, resolved_by::text, resolved_at`

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func scan(row pgx.Row) (Alert, error) {
	var a Alert
	var level string
	err := row.Scan(&a.ID, &a.PatientID, &a.ReadingID, &level, &a.Score, &a.Message, &a.Status, &a.CreatedAt,
		&a.AcknowledgedBy, &a.AcknowledgedAt, &a.ResolvedBy, &a.ResolvedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, ErrNotFound
	}
	a.Level = news2.Level(level)
	return a, err
}

func (s *PGStore) Active(ctx context.Context, patientID string) (*Alert, error) {
	a, err := scan(s.pool.QueryRow(ctx,
		`SELECT `+cols+` FROM alerts WHERE patient_id = $1::uuid AND status IN ('open','acknowledged')`, patientID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *PGStore) Create(ctx context.Context, in NewAlert) (Alert, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Alert{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // after Commit this does nothing

	if _, err := tx.Exec(ctx,
		`UPDATE alerts SET status = 'resolved', resolved_at = now()
		 WHERE patient_id = $1::uuid AND status IN ('open','acknowledged')`, in.PatientID); err != nil {
		return Alert{}, err
	}
	a, err := scan(tx.QueryRow(ctx,
		`INSERT INTO alerts (patient_id, reading_id, level, score, message)
		 VALUES ($1::uuid, $2::text::uuid, $3, $4::int, $5)
		 RETURNING `+cols, in.PatientID, in.ReadingID, string(in.Level), in.Score, in.Message))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Alert{}, ErrAlreadyActive
	}
	if err != nil {
		return Alert{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, err
	}
	return a, nil
}

func (s *PGStore) Get(ctx context.Context, id string) (Alert, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM alerts WHERE id = $1::uuid`, id))
}

func (s *PGStore) List(ctx context.Context, f Filter) ([]Alert, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+cols+` FROM alerts
		 WHERE ($1::text = '' OR patient_id = $1::text::uuid)
		   AND ($2 = 'all'
		        OR ($2 = 'active' AND status IN ('open','acknowledged'))
		        OR status = $2)
		 ORDER BY created_at DESC LIMIT $3::int`, f.PatientID, f.Status, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Acknowledge only works on an open alert, and the WHERE clause makes that
// safe even if two nurses click at the same time.
func (s *PGStore) Acknowledge(ctx context.Context, id, staffID string) (Alert, error) {
	a, err := scan(s.pool.QueryRow(ctx,
		`UPDATE alerts SET status = 'acknowledged', acknowledged_by = $2::uuid, acknowledged_at = now()
		 WHERE id = $1::uuid AND status = 'open' RETURNING `+cols, id, staffID))
	if errors.Is(err, ErrNotFound) {
		return s.whyNot(ctx, id)
	}
	return a, err
}

func (s *PGStore) Resolve(ctx context.Context, id, staffID string) (Alert, error) {
	a, err := scan(s.pool.QueryRow(ctx,
		`UPDATE alerts SET status = 'resolved', resolved_by = $2::uuid, resolved_at = now()
		 WHERE id = $1::uuid AND status IN ('open','acknowledged') RETURNING `+cols, id, staffID))
	if errors.Is(err, ErrNotFound) {
		return s.whyNot(ctx, id)
	}
	return a, err
}

// whyNot: the update changed nothing. Either the alert does not exist, or it
// was in the wrong state.
func (s *PGStore) whyNot(ctx context.Context, id string) (Alert, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return Alert{}, err // ErrNotFound or a real error
	}
	return Alert{}, ErrWrongState
}

func (s *PGStore) ResolveForPatient(ctx context.Context, patientID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE alerts SET status = 'resolved', resolved_at = now()
		 WHERE patient_id = $1::uuid AND status IN ('open','acknowledged')`, patientID)
	return err
}
