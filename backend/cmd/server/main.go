package main

import (
	"log/slog"
	"os"
	"time"

	"halo-canvas/internal/bootstrap"
	"halo-canvas/internal/config"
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
	if err := bootstrap.Run(*cfg); err != nil {
		slog.Error("server exited with error", slog.String("err", err.Error()))
		os.Exit(1)
	}
}
