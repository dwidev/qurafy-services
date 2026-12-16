package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"qurafy-services/internal/container"
)

func runApp(logger *slog.Logger, app *container.Container) error {
	server := &http.Server{
		Addr:              ":" + app.Server.Port,
		Handler:           app.Router(logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting http server", "port", app.Server.Port, "version", app.Server.Version)
		serverErr <- server.ListenAndServe()
	}()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The jobs are tracked so runApp can wait for them before returning. Without
	// the wait, main would close the database and redis while a tick is still
	// mid-query, turning a clean shutdown into a burst of "client is closed".
	jobs := launchJobs(shutdownCtx, app)
	defer func() {
		// Runs on every return path, including a crashed server: cancel the
		// jobs and wait for them to drain before the caller closes resources.
		stop()
		waitForJobs(logger, jobs, app.Server.ShutdownTimeout)
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	case <-shutdownCtx.Done():
		gracefulCtx, cancel := context.WithTimeout(context.Background(), app.Server.ShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(gracefulCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}

		logger.Info("http server stopped")
	}

	return nil
}

// jobGroup runs the background jobs and lets the caller wait for them to stop.
type jobGroup struct {
	wg sync.WaitGroup
}

func (g *jobGroup) start(ctx context.Context, run func(context.Context)) {
	g.wg.Go(func() {
		run(ctx)
	})
}

func (g *jobGroup) wait() {
	g.wg.Wait()
}

// waitForJobs waits for the jobs to stop, but not forever. A job that ignores
// its context — a hung network call in a tick — must not hold the whole
// shutdown open; the caller is about to close the resources the job uses, so
// past the deadline it is better to log and let the process exit than to block.
func waitForJobs(logger *slog.Logger, jobs *jobGroup, timeout time.Duration) {
	done := make(chan struct{})

	go func() {
		jobs.wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		logger.Warn("background jobs did not stop before the deadline; exiting anyway", "timeout", timeout)
	}
}

func launchJobs(ctx context.Context, app *container.Container) *jobGroup {
	group := &jobGroup{}

	if app.ReminderEnabled {
		group.start(ctx, app.ReminderJob().Run)
	}

	if app.NotificationEnabled {
		group.start(ctx, app.NotificationJob().Run)
	}

	if app.GroupJobEnabled {
		group.start(ctx, app.GroupJob().Run)
	}

	group.start(ctx, app.HaidJob().Run)

	return group
}
