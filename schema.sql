CREATE TABLE IF NOT EXISTS reading (
    measured_at          timestamptz PRIMARY KEY,
    received_at          timestamptz NOT NULL DEFAULT now(),
    source               text NOT NULL CHECK (source IN ('station', 'wunderground')),
    temp_out_c           double precision,
    humidity_out_pct     double precision,
    temp_in_c            double precision,
    humidity_in_pct      double precision,
    pressure_rel_hpa     double precision,
    pressure_abs_hpa     double precision,
    wind_dir_deg         double precision,
    wind_speed_kmh       double precision,
    wind_gust_kmh        double precision,
    solar_radiation_wm2  double precision,
    uv_index             double precision,
    rain_rate_mmh        double precision,
    rain_day_mm          double precision,
    rain_year_mm         double precision,
    raw                  jsonb NOT NULL
);

-- One row per local day, for the comparisons between years.
CREATE OR REPLACE VIEW reading_day AS
SELECT
    (measured_at AT TIME ZONE 'Europe/Vienna')::date AS day,
    min(temp_out_c)    AS temp_min_c,
    avg(temp_out_c)    AS temp_avg_c,
    max(temp_out_c)    AS temp_max_c,
    max(wind_gust_kmh) AS wind_gust_max_kmh,
    -- rain_day_mm counts up during the day. The first readings after midnight
    -- can still carry the total of the day before.
    max(rain_day_mm) FILTER (WHERE (measured_at AT TIME ZONE 'Europe/Vienna')::time >= '00:10') AS rain_mm
FROM reading
GROUP BY 1;
