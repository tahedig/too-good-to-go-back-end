// @title           Too Good To Go API
// @version         1.0
// @description     REST API for the Too Good To Go application.
// @BasePath        /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter your JWT as: Bearer <token>

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/injector"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		logger.New("error", os.Stderr).Error("server exited with error", "error", err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		return err
	}

	log := logger.New(cfg.LogLevel, os.Stdout).With(
		"service", bootstrap.AppName,
		"env", cfg.AppEnv,
		"version", version,
	)
	slog.SetDefault(log)

	if err := initSentry(cfg, version, log); err != nil {
		return err
	}
	defer sentry.Flush(2 * time.Second)

	app, cleanup, err := injector.InitializeApp(cfg, log, version)
	if err != nil {
		return err
	}
	// Runs after srv.Shutdown below, once no request can use the connections.
	defer cleanup()

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           app.Router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	notificationCtx, cancelNotifications := context.WithCancel(ctx)
	notificationsDone := make(chan struct{})
	go func() {
		defer close(notificationsDone)
		if app.Notifications != nil {
			app.Notifications.Run(notificationCtx)
		}
	}()
	defer func() {
		cancelNotifications()
		<-notificationsDone
	}()

	serverErr := make(chan error, 1)
	go func() {
		log.Info("http server started", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	log.Info("shutdown signal received, draining connections", "timeout", cfg.HTTPShutdownTimeout.String())
	app.Health.MarkShuttingDown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTPShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	log.Info("server stopped")
	return nil
}

func initSentry(cfg *bootstrap.Config, version string, log *slog.Logger) error {
	if cfg.SentryDSN == "" {
		log.Info("sentry disabled: SENTRY_DSN is not set")
		return nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:                   cfg.SentryDSN,
		Environment:           cfg.SentryEnvironment,
		Release:               bootstrap.AppName + "@" + version,
		EnableTracing:         cfg.SentryTracesSampleRate > 0,
		TracesSampleRate:      cfg.SentryTracesSampleRate,
		Debug:                 cfg.SentryDebug,
		SendDefaultPII:        cfg.SentrySendDefaultPII,
		AttachStacktrace:      true,
		BeforeSend:            scrubSentryEvent,
		BeforeSendTransaction: scrubSentryEvent,
	})
	if err != nil {
		return fmt.Errorf("init sentry: %w", err)
	}
	log.Info("sentry initialized", "environment", cfg.SentryEnvironment, "traces_sample_rate", cfg.SentryTracesSampleRate)
	return nil
}

func scrubSentryEvent(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	if event != nil && event.Request != nil {
		event.Request.Data = ""
		event.Request.QueryString = ""
		event.Request.Cookies = ""
	}
	return event
}
