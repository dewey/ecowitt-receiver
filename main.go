package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type saver interface {
	save(ctx context.Context, r reading) (bool, error)
}

func newHandler(path, passkey string, s saver) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, req *http.Request) {
		req.Body = http.MaxBytesReader(w, req.Body, 16<<10)
		if err := req.ParseForm(); err != nil {
			metricUploads.WithLabelValues("invalid").Inc()
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(req.PostForm.Get("PASSKEY")), []byte(passkey)) != 1 {
			metricUploads.WithLabelValues("wrong_passkey").Inc()
			slog.Warn("wrong passkey")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r, err := parseReading(req.PostForm)
		if err != nil {
			metricUploads.WithLabelValues("invalid").Inc()
			slog.Error("parse reading", "err", err)
			http.Error(w, "bad reading", http.StatusBadRequest)
			return
		}
		stored, err := s.save(req.Context(), r)
		if err != nil {
			metricUploads.WithLabelValues("error").Inc()
			slog.Error("save reading", "err", err)
			http.Error(w, "save failed", http.StatusInternalServerError)
			return
		}
		if !stored {
			metricUploads.WithLabelValues("duplicate").Inc()
			return
		}
		metricUploads.WithLabelValues("stored").Inc()
		metricLastStored.SetToCurrentTime()
	})
	return mux
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		slog.Error("missing environment variable", "key", key)
		os.Exit(1)
	}
	return v
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := newStore(ctx, mustEnv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer s.pool.Close()

	if len(os.Args) > 1 {
		if os.Args[1] != "backfill" {
			return fmt.Errorf("unknown command %q", os.Args[1])
		}
		return runBackfill(ctx, os.Args[2:], s)
	}
	path, passkey := mustEnv("WEATHER_PATH"), mustEnv("WEATHER_PASSKEY")

	srv := &http.Server{
		Addr:         ":8080",
		Handler:      newHandler(path, passkey, s),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	// Metrics have their own port, so that the public one can't expose them.
	metricsSrv := &http.Server{Addr: ":9090", Handler: metricsHandler(), ReadTimeout: 10 * time.Second}
	defer func() { _ = metricsSrv.Close() }()
	failed := make(chan error, 2)
	go func() { failed <- srv.ListenAndServe() }()
	go func() { failed <- metricsSrv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr, "metrics", metricsSrv.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func main() {
	if err := run(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
