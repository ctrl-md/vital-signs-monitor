package patients

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const columns = `id::text, identifier, full_name, to_char(date_of_birth, 'YYYY-MM-DD'), sex, ward, bed, admitted_at, active, created_at`

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func scan(row pgx.Row) (Patient, error) {
	var p Patient
	err := row.Scan(&p.ID, &p.Identifier, &p.FullName, &p.DateOfBirth, &p.Sex, &p.Ward, &p.Bed, &p.AdmittedAt, &p.Active, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Patient{}, ErrNotFound
	}
	return p, err
}

func (s *PGStore) Create(ctx context.Context, in NewPatient) (Patient, error) {
	p, err := scan(s.pool.QueryRow(ctx,
		`INSERT INTO patients (identifier, full_name, date_of_birth, sex, ward, bed)
		 VALUES ($1, $2, $3::text::date, $4, $5, $6)
		 RETURNING `+columns,
		in.Identifier, in.FullName, in.DateOfBirth, in.Sex, in.Ward, in.Bed))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Patient{}, ErrIdentifierTaken
	}
	return p, err
}

func (s *PGStore) Get(ctx context.Context, id string) (Patient, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM patients WHERE id = $1::uuid`, id))
}

func (s *PGStore) List(ctx context.Context, f Filter) ([]Patient, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+columns+` FROM patients
		 WHERE ($1 = 'all' OR ($1 = 'active' AND active) OR ($1 = 'discharged' AND NOT active))
		 ORDER BY ward, bed, full_name`, string(f))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Patient
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Update uses COALESCE, so a nil field keeps its old value.
func (s *PGStore) Update(ctx context.Context, id string, u Update) (Patient, error) {
	return scan(s.pool.QueryRow(ctx,
		`UPDATE patients SET
		   full_name = COALESCE($2, full_name),
		   ward      = COALESCE($3, ward),
		   bed       = COALESCE($4, bed),
		   active    = COALESCE($5, active)
		 WHERE id = $1::uuid
		 RETURNING `+columns,
		id, u.FullName, u.Ward, u.Bed, u.Active))
}
