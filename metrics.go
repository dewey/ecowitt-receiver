package main

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registered on the default registry, which also exposes the Go runtime and
// process metrics.
var (
	metricUploads = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ecowitt_receiver_uploads_total",
		Help: "Uploads by result (stored, duplicate, wrong_passkey, invalid or error).",
	}, []string{"result"})
	metricLastStored = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ecowitt_receiver_last_stored_timestamp_seconds",
		Help: "Unix time at which the last upload was stored; 0 until the first one after a start.",
	})
)

func init() {
	// increase() misses the first event of a series that did not exist before.
	for _, result := range []string{"stored", "duplicate", "wrong_passkey", "invalid", "error"} {
		metricUploads.WithLabelValues(result)
	}
}

func metricsHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}
