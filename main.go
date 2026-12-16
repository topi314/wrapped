package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/topi314/tint"

	"github.com/topi314/wrapped/internal/config"
	"github.com/topi314/wrapped/internal/log"
	"github.com/topi314/wrapped/internal/otel"
	"github.com/topi314/wrapped/internal/version"
	"github.com/topi314/wrapped/service/backend"
)

func main() {
	if err := run(); err != nil {
		slog.Error("wrapped stopped", tint.Err(err))
		os.Exit(1)
	}
}

func run() error {
	cfgPath := flag.String("config", "config.toml", "path to config file")
	flag.Parse()

	slog.Info("Wrapped is starting...", slog.String("config", *cfgPath))

	cfg := backend.DefaultConfig()
	if err := config.Load(*cfgPath, &cfg); err != nil {
		return err
	}
	log.Setup(cfg.Log)
	slog.Info("Config loaded", slog.String("config", cfg.String()))

	shutdown, err := otel.Setup("wrapped", version.Version, cfg.Otel)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := shutdown(ctx); err != nil {
			slog.Error("failed to shutdown otel", tint.Err(err))
		}
	}()

	s, err := backend.New(cfg, version.Version, version.Commit)
	if err != nil {
		return err
	}
	defer s.Close()

	stopped, err := s.Start()
	if err != nil {
		return err
	}

	slog.Info("Wrapped is running. Press CTRL-C to exit.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-sig:
		return nil
	case err = <-stopped:
		return err
	}
}
