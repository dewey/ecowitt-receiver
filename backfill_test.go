package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBackfillImportsEachDay(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		asked = append(asked, q.Get("stationId")+" "+q.Get("units")+" "+q.Get("date"))
		if q.Get("date") == "20260228" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = fmt.Fprint(w, `{"observations":[
			{"stationID":"ITEST1","obsTimeUtc":"2026-03-01T10:04:58Z","humidityAvg":81.5,"winddirAvg":236,"uvHigh":null,"qcStatus":1,
			 "metric":{"tempHigh":3.4,"tempLow":3.0,"tempAvg":3.2,"windspeedAvg":1.5,"windgustHigh":7.9,"pressureMax":1014,"pressureMin":1012,"precipRate":0.4,"precipTotal":2.3}},
			{"stationID":"ITEST1","obsTimeUtc":"2026-03-01T10:09:58Z","humidityAvg":null,"metric":{"tempAvg":null}}]}`)
	}))
	defer srv.Close()

	m := &memoryStore{}
	wu := wunderground{baseURL: srv.URL, station: "ITEST1", apiKey: "key"}
	first := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	if err := wu.backfill(t.Context(), first, first.AddDate(0, 0, 1), m); err != nil {
		t.Fatal(err)
	}
	if want := "[ITEST1 m 20260228 ITEST1 m 20260301]"; fmt.Sprint(asked) != want {
		t.Errorf("asked %v, want %v", asked, want)
	}
	if len(m.saved) != 1 {
		t.Fatalf("saved %d readings, want 1 without the empty one", len(m.saved))
	}
	r := m.saved[0]
	if r.source != "wunderground" || !r.measuredAt.Equal(time.Date(2026, 3, 1, 10, 4, 58, 0, time.UTC)) {
		t.Errorf("source %q at %v", r.source, r.measuredAt)
	}
	want := map[string]float64{
		"temp_out_c": 3.2, "humidity_out_pct": 81.5, "wind_dir_deg": 236, "wind_speed_kmh": 1.5,
		"wind_gust_kmh": 7.9, "pressure_rel_hpa": 1013, "rain_rate_mmh": 0.4, "rain_day_mm": 2.3,
	}
	if fmt.Sprint(r.values) != fmt.Sprint(want) {
		t.Errorf("values = %v, want %v", r.values, want)
	}
}

func TestBackfillErrorsKeepTheKeyOutAndNameTheDay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	wu := wunderground{baseURL: srv.URL, station: "ITEST1", apiKey: "topsecret"}
	check := func(name string) {
		t.Helper()
		err := wu.backfill(t.Context(), day, day, &memoryStore{})
		if err == nil || !strings.Contains(err.Error(), "-from 2026-03-01") || strings.Contains(err.Error(), "topsecret") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	check("refused key")
	srv.Close()
	check("connection failure")
}
