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

	"warkoporder/internal/app"
)

func main() {
	application, err := app.NewServer()
	if err != nil {
		slog.Error("failed to start WarkopOrder API", "error", err)
		os.Exit(1)
	}
	defer application.Close()

	cfg := application.Config

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           application.Handler,
		ReadHeaderTimeout: 10 * time.Second,
		// WriteTimeout kept 0 so long-lived SSE streams (/api/v1/events/stream) are not severed
		IdleTimeout: 60 * time.Second,
	}

	// Start background QRIS expiry worker
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	go application.PaymentSvc.StartExpiryWorker(workerCtx)

	go func() {
		slog.Info("WarkopOrder API listening",
			"port", cfg.HTTPPort,
			"env", cfg.AppEnv,
			"duitku_env", cfg.DuitkuEnv,
			"duitku_mock", cfg.DuitkuMockMode,
			"duitku_merchant", cfg.DuitkuMerchantCode,
			"duitku_method", cfg.DuitkuPaymentMethod,
			"duitku_callback", cfg.DuitkuCallbackURL,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down WarkopOrder API...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}
