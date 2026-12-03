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

	"github.com/zaiwuli/Ark/internal/archiver"
)

func main() {
	cfg := archiver.LoadConfig()
	if len(os.Args) > 1 && os.Args[1] == "--healthcheck" {
		os.Exit(runHealthcheck(cfg.HealthcheckURL()))
	}

	cfg.ApplyRuntimeTuning()

	level := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	st, err := archiver.OpenStore(cfg.DBPath())
	if err != nil {
		logger.Error("failed to open archiver sqlite store", "err", err)
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	svc := archiver.NewService(cfg, st)
	sched := archiver.NewScheduler(svc, cfg.Timezone)

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()
	go sched.Run(runCtx)

	srv := archiver.NewServer(cfg, svc, sched)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("ark-archiver listening", "addr", cfg.ListenAddr, "ark_base_url", cfg.ArkBaseURL)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		logger.Error("http server failed", "err", err)
		os.Exit(1)
	case sig := <-sigCh:
		logger.Info("shutting down ark-archiver", "signal", sig.String())
		runCancel()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}
}

func runHealthcheck(url string) int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return 0
	}
	return 1
}
