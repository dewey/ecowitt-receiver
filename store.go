package main

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

type store struct {
	pool *pgxpool.Pool
}

func newStore(ctx context.Context, databaseURL string) (*store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &store{pool: pool}, nil
}

// save reports whether the reading was stored. It is not when the table already
// covers that time.
func (s *store) save(ctx context.Context, r reading) (bool, error) {
	columns := []string{"measured_at", "source", "raw"}
	args := []any{r.measuredAt, r.source, r.raw}
	params := []string{"$1", "$2", "$3"}
	for column, v := range r.values {
		columns = append(columns, column)
		args = append(args, v)
		params = append(params, fmt.Sprintf("$%d", len(args)))
	}
	query := fmt.Sprintf("INSERT INTO reading (%s) SELECT %s", strings.Join(columns, ", "), strings.Join(params, ", "))
	if r.source != sourceStation {
		// Weather Underground has a reading about every 5 minutes, at other
		// times than our own, so equal timestamps alone don't find duplicates.
		query += ` WHERE NOT EXISTS (
			SELECT 1 FROM reading
			WHERE source = 'station'
			AND measured_at BETWEEN $1::timestamptz - interval '5 minutes' AND $1::timestamptz + interval '5 minutes')`
	}
	// The station may send the same reading again after a lost response, and a
	// backfill may run twice.
	tag, err := s.pool.Exec(ctx, query+" ON CONFLICT (measured_at) DO NOTHING", args...)
	return tag.RowsAffected() == 1, err
}
