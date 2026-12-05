package accounts

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

type Postgres struct{ DB *sql.DB }

func (p Postgres) Create(ctx context.Context, name string, hash []byte) (int64, error) {
	var id int64
	err := p.DB.QueryRowContext(ctx, "INSERT INTO accounts(login,password_hash) VALUES ($1,$2) RETURNING id", name, string(hash)).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, ErrDuplicate
	}
	return id, err
}

func (p Postgres) Find(ctx context.Context, name string) (int64, []byte, error) {
	var id int64
	var hash []byte
	err := p.DB.QueryRowContext(ctx, "SELECT id,password_hash FROM accounts WHERE login=$1", name).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, nil
	}
	return id, hash, err
}
