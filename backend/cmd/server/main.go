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

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/database"
	"github.com/halocanvas/halo-canvas/backend/internal/router"
	"gorm.io/gorm"
)

func main() {
	time.Local = time.FixedZone("Asia/Shanghai", 8*3600)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.LoadFromEnv()
	if err != nil {
		slog.Error("invalid environment configuration", slog.String("err", err.Error()))
		os.Exit(1)
	}

	var db *gorm.DB
	if cfg.DatabaseDSN != "" {
		db, err = database.ConnectAndMigrate(cfg.DatabaseDSN)
		if err != nil {
			slog.Error("database migration failed", slog.String("err", err.Error()))
			os.Exit(1)
		}
		if err := database.SeedBaseline(context.Background(), db, *cfg); err != nil {
			slog.Error("database bootstrap seed failed", slog.String("err", err.Error()))
			os.Exit(1)
		}
		slog.Info("postgresql goose migrations and baseline accounts seeded")
	}

	engine, _, err := router.BuildEngineWithDB(*cfg, db)
	if err != nil {
		slog.Error("failed to wire server", slog.String("err", err.Error()))
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		slog.Info("halocanvas backend listening", slog.String("addr", cfg.HTTPAddr), slog.String("env", cfg.AppEnv))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server fatal error", slog.String("err", err.Error()))
			os.Exit(1)
		}
	}()

	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	slog.Info("halocanvas backend stopped cleanly")
}
