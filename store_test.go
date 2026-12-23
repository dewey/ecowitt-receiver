package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// newTestStore opens a store in a new schema of TEST_DATABASE_URL, so tests
// don't see each other's rows.
func newTestStore(t *testing.T) *store {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	conn, err := pgx.Connect(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := fmt.Sprintf("test_%d", rand.Uint64())
	if _, err := conn.Exec(t.Context(), "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// t.Context() is already canceled when cleanups run.
		ctx := context.Background()
		_, _ = conn.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE")
		_ = conn.Close(ctx)
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schemaName)
	u.RawQuery = q.Encode()
	s, err := newStore(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.pool.Close)
	return s
}

func at(t *testing.T, value string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestReadingsAreStoredOnce(t *testing.T) {
	s := newTestStore(t)
	for _, step := range []struct {
		name, source, at string
		want             bool
	}{
		{"first upload", sourceStation, "2026-12-23T12:00:00Z", true},
		{"repeated upload", sourceStation, "2026-12-23T12:00:00Z", false},
		{"next upload", sourceStation, "2026-12-23T12:01:00Z", true},
		{"import just before our own readings", sourceWunderground, "2026-12-23T11:55:30Z", false},
		{"import just after our own readings", sourceWunderground, "2026-12-23T12:05:30Z", false},
		{"import older than our own readings", sourceWunderground, "2026-12-23T11:54:59Z", true},
		{"repeated import", sourceWunderground, "2026-12-23T11:54:59Z", false},
		{"import close to another import", sourceWunderground, "2026-12-23T11:51:00Z", true},
		{"import in a gap of our own readings", sourceWunderground, "2026-12-23T12:20:00Z", true},
	} {
		got, err := s.save(t.Context(), reading{
			source: step.source, measuredAt: at(t, step.at),
			values: map[string]float64{"temp_out_c": 1}, raw: map[string]any{"a": "b"},
		})
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got != step.want {
			t.Errorf("%s: stored = %v, want %v", step.name, got, step.want)
		}
	}
}

func TestReadingDayUsesLocalDaysAndTheirOwnRain(t *testing.T) {
	s := newTestStore(t)
	for _, r := range []struct {
		at         string
		temp, rain float64
	}{
		{"2026-12-22T22:59:00Z", 4, 8}, // 23:59 on the 22nd in Vienna
		{"2026-12-22T23:00:30Z", 3, 8}, // 00:00 on the 23rd, rain total not reset yet
		{"2026-12-23T12:00:00Z", 9, 1.5},
		{"2026-12-23T22:30:00Z", -2, 2}, // 23:30 on the 23rd
	} {
		if _, err := s.save(t.Context(), reading{
			source: sourceStation, measuredAt: at(t, r.at), raw: map[string]any{},
			values: map[string]float64{"temp_out_c": r.temp, "rain_day_mm": r.rain},
		}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.pool.Query(t.Context(), "SELECT format('%s %s %s %s', day, temp_min_c, temp_max_c, rain_mm) FROM reading_day ORDER BY day")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := "[2026-12-22 4 4 8 2026-12-23 -2 9 2]"; fmt.Sprint(got) != want {
		t.Errorf("days = %v, want %v", got, want)
	}
}
