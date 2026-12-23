package main

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

type reading struct {
	source     string
	measuredAt time.Time
	values     map[string]float64
	raw        map[string]any
}

const (
	sourceStation      = "station"
	sourceWunderground = "wunderground"
)

type field struct {
	key     string
	column  string
	convert func(float64) float64
}

func same(v float64) float64    { return v }
func celsius(f float64) float64 { return (f - 32) * 5 / 9 }
func hpa(inHg float64) float64  { return inHg * 33.8638866667 }
func kmh(mph float64) float64   { return mph * 1.609344 }
func mm(inches float64) float64 { return inches * 25.4 }

var fields = []field{
	{"tempf", "temp_out_c", celsius},
	{"humidity", "humidity_out_pct", same},
	{"tempinf", "temp_in_c", celsius},
	{"humidityin", "humidity_in_pct", same},
	{"baromrelin", "pressure_rel_hpa", hpa},
	{"baromabsin", "pressure_abs_hpa", hpa},
	{"winddir", "wind_dir_deg", same},
	{"windspeedmph", "wind_speed_kmh", kmh},
	{"windgustmph", "wind_gust_kmh", kmh},
	{"solarradiation", "solar_radiation_wm2", same},
	{"uv", "uv_index", same},
	{"rainratein", "rain_rate_mmh", mm},
	{"dailyrainin", "rain_day_mm", mm},
	{"yearlyrainin", "rain_year_mm", mm},
}

func parseReading(form url.Values) (reading, error) {
	measuredAt, err := time.Parse(time.DateTime, form.Get("dateutc"))
	if err != nil {
		return reading{}, fmt.Errorf("parse dateutc: %w", err)
	}
	r := reading{source: sourceStation, measuredAt: measuredAt, values: map[string]float64{}, raw: map[string]any{}}
	for key := range form {
		// The passkey is a credential, so it must not end up in the database.
		if key != "PASSKEY" {
			r.raw[key] = form.Get(key)
		}
	}
	for _, f := range fields {
		// A sensor that is offline is left out of the upload.
		if !form.Has(f.key) {
			continue
		}
		v, err := strconv.ParseFloat(form.Get(f.key), 64)
		if err != nil {
			return reading{}, fmt.Errorf("parse %s: %w", f.key, err)
		}
		r.values[f.column] = f.convert(v)
	}
	return r, nil
}
