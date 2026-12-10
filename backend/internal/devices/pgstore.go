package devices

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const columns = `id::text, name, patient_id::text, last_seen_at, active, created_at`

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func scan(row pgx.Row) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.Name, &d.PatientID, &d.LastSeenAt, &d.Active, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	return d, err
}

// fkError turns "patient does not exist" (23503) into a clear error.
func fkError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrPatientNotFound
	}
	return err
}

func (s *PGStore) Create(ctx context.Context, name, tokenHash string, patientID *string) (Device, error) {
	d, err := scan(s.pool.QueryRow(ctx,
		`INSERT INTO devices (name, token_hash, patient_id) VALUES ($1, $2, $3::text::uuid)
		 RETURNING `+columns, name, tokenHash, patientID))
	return d, fkError(err)
}

func (s *PGStore) List(ctx context.Context) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM devices ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) Get(ctx context.Context, id string) (Device, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM devices WHERE id = $1::uuid`, id))
}

func (s *PGStore) Update(ctx context.Context, id string, u Update) (Device, error) {
	return scan(s.pool.QueryRow(ctx,
		`UPDATE devices SET name = COALESCE($2, name), active = COALESCE($3, active)
		 WHERE id = $1::uuid RETURNING `+columns, id, u.Name, u.Active))
}

func (s *PGStore) Assign(ctx context.Context, id string, patientID *string) (Device, error) {
	d, err := scan(s.pool.QueryRow(ctx,
		`UPDATE devices SET patient_id = $2::text::uuid WHERE id = $1::uuid RETURNING `+columns, id, patientID))
	return d, fkError(err)
}

func (s *PGStore) Authenticate(ctx context.Context, tokenHash string) (AuthInfo, error) {
	var a AuthInfo
	var patientActive *bool
	err := s.pool.QueryRow(ctx,
		`SELECT d.id::text, d.active, d.patient_id::text, p.active
		 FROM devices d LEFT JOIN patients p ON p.id = d.patient_id
		 WHERE d.token_hash = $1`, tokenHash).
		Scan(&a.DeviceID, &a.Active, &a.PatientID, &patientActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthInfo{}, ErrNotFound
	}
	a.PatientActive = patientActive != nil && *patientActive
	return a, err
}

func (s *PGStore) Touch(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE devices SET last_seen_at = now() WHERE id = $1::uuid`, id)
	return err
}
