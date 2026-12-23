package main

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type memoryStore struct {
	saved     []reading
	duplicate bool
}

func (m *memoryStore) save(_ context.Context, r reading) (bool, error) {
	m.saved = append(m.saved, r)
	return !m.duplicate, nil
}

func post(t *testing.T, h http.Handler, form url.Values) int {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/in", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestUploadStoresMetricReading(t *testing.T) {
	m := &memoryStore{}
	code := post(t, newHandler("/in", "secret", m), url.Values{
		"PASSKEY": {"secret"}, "dateutc": {"2026-12-23 13:05:00"},
		"tempf": {"23"}, "windspeedmph": {"10"}, "dailyrainin": {"0.5"}, "soilmoisture1": {"41"},
	})
	if code != http.StatusOK || len(m.saved) != 1 {
		t.Fatalf("code %d, saved %d", code, len(m.saved))
	}
	r := m.saved[0]
	if want := time.Date(2026, 12, 23, 13, 5, 0, 0, time.UTC); !r.measuredAt.Equal(want) {
		t.Errorf("measuredAt = %v, want %v", r.measuredAt, want)
	}
	for column, want := range map[string]float64{"temp_out_c": -5, "wind_speed_kmh": 16.09344, "rain_day_mm": 12.7} {
		if got := r.values[column]; math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", column, got, want)
		}
	}
	if _, ok := r.values["humidity_out_pct"]; ok {
		t.Error("missing sensor got a value")
	}
	if r.raw["soilmoisture1"] != "41" {
		t.Error("unknown sensor missing from raw")
	}
	if _, ok := r.raw["PASSKEY"]; ok {
		t.Error("passkey kept in raw")
	}
}

func TestUploadsAreCounted(t *testing.T) {
	metricUploads.Reset()
	h := newHandler("/in", "secret", &memoryStore{})
	good := url.Values{"PASSKEY": {"secret"}, "dateutc": {"2026-12-23 13:05:00"}}
	post(t, h, good)
	post(t, h, good)
	post(t, h, url.Values{"PASSKEY": {"x"}})
	post(t, newHandler("/in", "secret", &memoryStore{duplicate: true}), good)
	metrics := httptest.NewRecorder()
	metricsHandler().ServeHTTP(metrics, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	got := metrics.Body.String()
	for _, want := range []string{
		`ecowitt_receiver_uploads_total{result="stored"} 2`,
		`ecowitt_receiver_uploads_total{result="wrong_passkey"} 1`,
		`ecowitt_receiver_uploads_total{result="duplicate"} 1`,
		"go_goroutines ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("/metrics lacks %q", want)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("public port answers /metrics with %d", rec.Code)
	}
}

func TestUploadRejected(t *testing.T) {
	for name, tc := range map[string]struct {
		form url.Values
		want int
	}{
		"wrong passkey": {url.Values{"PASSKEY": {"x"}, "dateutc": {"2026-12-23 13:05:00"}}, http.StatusForbidden},
		"bad date":      {url.Values{"PASSKEY": {"secret"}, "dateutc": {"now"}}, http.StatusBadRequest},
		"bad number":    {url.Values{"PASSKEY": {"secret"}, "dateutc": {"2026-12-23 13:05:00"}, "tempf": {"--"}}, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			m := &memoryStore{}
			if got := post(t, newHandler("/in", "secret", m), tc.form); got != tc.want || len(m.saved) != 0 {
				t.Errorf("code %d, saved %d, want code %d", got, len(m.saved), tc.want)
			}
		})
	}
}
