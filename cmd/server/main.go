package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"weather-bigscreen/internal/catalog"
	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/httpapi"
	"weather-bigscreen/internal/settings"
	"weather-bigscreen/internal/weather"
	"weather-bigscreen/web"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	if loc, ok := catalog.Find(cfg.DefaultCity); ok {
		cfg.DefaultCity = loc.ID
	} else {
		logger.Warn("unknown WEATHER_DEFAULT_CITY, falling back to wenzhou", "city", cfg.DefaultCity)
		cfg.DefaultCity = catalog.DefaultCityID
	}

	client := &http.Client{
		Timeout: cfg.HTTPTimeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   8 * time.Second,
			ResponseHeaderTimeout: cfg.HTTPTimeout,
			ForceAttemptHTTP2:     true,
		},
	}

	store := settings.NewStore(cfg.SettingsFile)
	persisted, hasPersisted := config.Overrides{}, false
	if ov, found, loadErr := store.Load(); loadErr != nil {
		logger.Warn("failed to load persisted data-source settings; using environment defaults", "error", loadErr)
	} else if found {
		if merged, applyErr := cfg.ApplyOverrides(ov); applyErr != nil {
			logger.Warn("ignoring invalid persisted data-source settings; using environment defaults", "error", applyErr)
		} else {
			cfg = merged
			persisted = ov
			hasPersisted = true
		}
	}

	svc, err := weather.NewServiceFromConfig(cfg, client)
	if err != nil {
		logger.Error("failed to initialize weather service", "error", err)
		os.Exit(1)
	}
	if hasPersisted && persisted.ActiveSource != "" {
		if _, err := svc.SetActive(persisted.ActiveSource); err != nil {
			logger.Warn("persisted active source is unavailable; keeping default", "source", persisted.ActiveSource, "error", err)
		}
	}

	startedAt := time.Now()
	handler := httpapi.New(svc, httpapi.Options{
		WebFS:         web.FS,
		Version:       version,
		DefaultCity:   cfg.DefaultCity,
		CORSOrigins:   cfg.CORSOrigins,
		StartedAt:     startedAt,
		Logger:        logger,
		SettingsStore: store,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	src := svc.Sources()
	configured := make([]string, 0, len(src.Items))
	for _, it := range src.Items {
		if it.Configured {
			configured = append(configured, it.ID)
		}
	}
	logger.Info("weather big screen starting",
		"addr", cfg.Addr,
		"version", version,
		"default_city", cfg.DefaultCity,
		"active_source", src.Active,
		"configured_sources", configured,
		"fallback_chain", src.FallbackChain,
		"cache_ttl", cfg.CacheTTL.String(),
		"http_timeout", cfg.HTTPTimeout.String(),
		"settings_file", store.Path(),
	)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case sig := <-sigCh:
		logger.Info("shutting down", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			_ = srv.Close()
		}
	}
}
