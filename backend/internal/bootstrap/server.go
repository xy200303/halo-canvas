package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/shared/async"
)

func Run(cfg config.Config) error {
	ctx := context.Background()
	dbStore := database.NewMemory()
	if cfg.DatabaseDSN != "" && !strings.EqualFold(strings.TrimSpace(cfg.DatabaseDSN), "memory") {
		var err error
		dbStore, err = database.ConnectAndMigrate(cfg.DatabaseDSN)
		if err != nil {
			return err
		}
		if err := database.SeedBaseline(ctx, dbStore, cfg); err != nil {
			_ = dbStore.Close()
			return err
		}
		slog.Info("postgresql goose baseline migrations and UUIDv7 accounts seeded")
	}

	app, err := Wire(ctx, cfg, dbStore)
	if err != nil {
		_ = dbStore.Close()
		return err
	}
	defer app.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app.Engine,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	errCh := make(chan error, 1)
	async.Go("http.server.listen", func() {
		slog.Info("halocanvas backend listening", slog.String("addr", cfg.HTTPAddr), slog.String("env", cfg.AppEnv))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	})

	select {
	case err := <-errCh:
		return err
	case <-quit:
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	slog.Info("halocanvas backend stopped cleanly")
	return nil
}
