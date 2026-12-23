package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo
)

// The API allows 30 requests per minute and 1500 per day.
const wundergroundGap = 2100 * time.Millisecond

type wunderground struct {
	baseURL string
	station string
	apiKey  string
	gap     time.Duration
}

func runBackfill(ctx context.Context, args []string, s saver) error {
	zone, err := time.LoadLocation("Europe/Vienna")
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("backfill", flag.ExitOnError)
	from := flags.String("from", "", "first day to import, such as 2025-01-01")
	// Today is still being recorded, and our own readings should win.
	to := flags.String("to", time.Now().In(zone).AddDate(0, 0, -1).Format(time.DateOnly), "last day to import")
	_ = flags.Parse(args) // ExitOnError
	first, err := time.Parse(time.DateOnly, *from)
	if err != nil {
		return fmt.Errorf("-from: %w", err)
	}
	last, err := time.Parse(time.DateOnly, *to)
	if err != nil {
		return fmt.Errorf("-to: %w", err)
	}
	if last.Before(first) {
		return errors.New("-to is before -from")
	}
	wu := wunderground{
		baseURL: "https://api.weather.com",
		station: mustEnv("WUNDERGROUND_STATION_ID"),
		apiKey:  mustEnv("WUNDERGROUND_API_KEY"),
		gap:     wundergroundGap,
	}
	return wu.backfill(ctx, first, last, s)
}

func (wu wunderground) backfill(ctx context.Context, first, last time.Time, s saver) error {
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		readings, err := wu.day(ctx, day)
		if err != nil {
			return fmt.Errorf("%s, continue with -from %s: %w", date, date, err)
		}
		stored := 0
		for _, r := range readings {
			ok, err := s.save(ctx, r)
			if err != nil {
				return fmt.Errorf("save %s: %w", date, err)
			}
			if ok {
				stored++
			}
		}
		slog.Info("imported", "day", date, "stored", stored, "skipped", len(readings)-stored)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wu.gap):
		}
	}
	return nil
}

func (wu wunderground) day(ctx context.Context, day time.Time) ([]reading, error) {
	query := url.Values{
		"stationId": {wu.station}, "date": {day.Format("20060102")}, "apiKey": {wu.apiKey},
		"format": {"json"}, "units": {"m"}, "numericPrecision": {"decimal"},
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wu.baseURL+"/v2/pws/history/all?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// The error text of url.Error has the URL with the API key.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent: // no data for this day
		return nil, nil
	default:
		return nil, fmt.Errorf("weather underground answered %s", resp.Status)
	}
	var body struct {
		Observations []map[string]any `json:"observations"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	var readings []reading
	for _, o := range body.Observations {
		r, err := parseObservation(o)
		if err != nil {
			return nil, err
		}
		// The station was offline.
		if len(r.values) > 0 {
			readings = append(readings, r)
		}
	}
	return readings, nil
}

// Weather Underground summarizes about 5 minutes per observation. Fields with
// a unit are in the "metric" object.
var (
	observationFields = map[string]string{
		"humidityAvg":        "humidity_out_pct",
		"winddirAvg":         "wind_dir_deg",
		"solarRadiationHigh": "solar_radiation_wm2",
		"uvHigh":             "uv_index",
	}
	observationMetricFields = map[string]string{
		"tempAvg":      "temp_out_c",
		"windspeedAvg": "wind_speed_kmh",
		"windgustHigh": "wind_gust_kmh",
		"precipRate":   "rain_rate_mmh",
		"precipTotal":  "rain_day_mm",
	}
)

func parseObservation(o map[string]any) (reading, error) {
	at, _ := o["obsTimeUtc"].(string)
	measuredAt, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return reading{}, fmt.Errorf("parse obsTimeUtc: %w", err)
	}
	r := reading{source: sourceWunderground, measuredAt: measuredAt, values: map[string]float64{}, raw: o}
	metric, _ := o["metric"].(map[string]any)
	for key, column := range observationFields {
		if v, ok := o[key].(float64); ok {
			r.values[column] = v
		}
	}
	for key, column := range observationMetricFields {
		if v, ok := metric[key].(float64); ok {
			r.values[column] = v
		}
	}
	// There is no average for pressure.
	high, okHigh := metric["pressureMax"].(float64)
	low, okLow := metric["pressureMin"].(float64)
	if okHigh && okLow {
		r.values["pressure_rel_hpa"] = (high + low) / 2
	}
	return r, nil
}
