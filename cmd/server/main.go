package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/config"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/logging"
	"github.com/mstrhakr/go-compose-manager-plus/internal/metrics"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
	"github.com/mstrhakr/go-compose-manager-plus/internal/web"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "check the running service and exit")
	showVersion := flag.Bool("version", false, "print build version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("%s commit=%s built=%s\n", version, commit, date)
		return
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logging.Configure(logger)
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration failed", "error", err)
		os.Exit(1)
	}
	logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logging.Configure(logger)
	if *healthcheck {
		err = checkHealth(cfg.Addr)
	} else {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = run(ctx, cfg, logger)
	}
	if err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if ctx.Err() != nil {
		return nil
	}
	started := time.Now()
	logger.DebugContext(ctx, "opening application database", "database", "app.db")
	database, err := auth.OpenDatabase(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("open application state: %w", err)
	}
	defer database.SQL.Close()
	logger.DebugContext(ctx, "application database opened", "database", "app.db", "duration_ms", time.Since(started).Milliseconds())
	authManager, err := auth.NewManager(ctx, database, cfg.PublicURL.Scheme == "https", cfg.TrustedProxyRanges)
	if err != nil {
		return fmt.Errorf("initialize authentication: %w", err)
	}
	if err := authManager.Bootstrap(ctx, cfg.BootstrapUsername, cfg.BootstrapPassword); err != nil {
		return fmt.Errorf("initialize administrator: %w", err)
	}
	discoveryStore := discovery.NewStore(database.SQL)
	mutationGate := runtime.NewMutationGate()
	var docker *runtime.Client
	if cfg.DockerSocket != "" {
		docker = runtime.NewClient(cfg.DockerSocket)
		docker.SetMutationGate(mutationGate)
		settings, settingsErr := discoveryStore.Settings(ctx)
		switch {
		case settingsErr != nil:
			logger.WarnContext(ctx, "Docker mutations remain disabled because discovery settings could not be verified",
				"reason", "settings_unavailable")
		case settings.Root == "":
			logger.WarnContext(ctx, "Docker mutations remain disabled until a discovery root is configured",
				"reason", "root_unconfigured")
		default:
			verifyContext, cancelVerify := context.WithTimeout(ctx, 5*time.Second)
			mounts, inspectErr := docker.InspectSelfContainerMounts(verifyContext)
			cancelVerify()
			if inspectErr == nil {
				inspectErr = mutationGate.Verify(settings.Root, mounts)
			}
			if inspectErr != nil {
				logger.WarnContext(ctx, "Docker mutations remain disabled because the manager mount could not be verified",
					"reason", "verification_failed", "error", inspectErr)
			}
		}
	}
	actionStore, err := actions.OpenStore(ctx, database.SQL)
	if err != nil {
		return fmt.Errorf("open action store: %w", err)
	}
	defer func() {
		if err := actionStore.Close(); err != nil {
			logger.Error("close action store", "error", err)
		}
	}()
	outputStore, err := actions.OpenOutputStore(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("open action output store: %w", err)
	}
	defer func() {
		if err := outputStore.Close(); err != nil {
			logger.Error("close action output store", "error", err)
		}
	}()
	if err := outputStore.Expire(ctx, time.Now().UTC()); err != nil {
		logger.WarnContext(ctx, "expire retained action output", "error", err)
	}
	if _, err := actionStore.ExpireConfirmations(ctx, time.Now().UTC()); err != nil {
		logger.WarnContext(ctx, "expire action confirmations", "error", err)
	}
	maintenanceContext, stopMaintenance := context.WithCancel(ctx)
	maintenanceDone := make(chan struct{})
	go func() {
		defer close(maintenanceDone)
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-maintenanceContext.Done():
				return
			case now := <-ticker.C:
				if err := outputStore.Expire(maintenanceContext, now.UTC()); err != nil {
					logger.WarnContext(maintenanceContext, "expire retained action output", "error", err)
				}
				if _, err := actionStore.ExpireConfirmations(maintenanceContext, now.UTC()); err != nil {
					logger.WarnContext(maintenanceContext, "expire action confirmations", "error", err)
				}
			}
		}
	}()
	defer func() {
		stopMaintenance()
		<-maintenanceDone
	}()
	var scheduler *actions.Scheduler
	var schedulerFailed <-chan struct{}
	var schedulerErrors <-chan error
	if docker != nil {
		composeExecutor, err := runtime.NewComposeExecutor(cfg.DockerSocket, mutationGate)
		if err != nil {
			return fmt.Errorf("initialize Compose action executor: %w", err)
		}
		defer func() {
			if err := composeExecutor.Close(); err != nil {
				logger.Warn("close Compose action executor", "error", err)
			}
		}()
		scheduler, err = actions.NewScheduler(actionStore, actions.ComposeUpExecutor(composeExecutor),
			actions.ImageCheckExecutor(docker, updates.NewRegistry()), logger)
		if err != nil {
			return fmt.Errorf("initialize action scheduler: %w", err)
		}
		if err := scheduler.ConfigureUpdateExecution(docker, composeExecutor); err != nil {
			return fmt.Errorf("configure guarded Update execution: %w", err)
		}
		if err := scheduler.ConfigureOutputStore(outputStore); err != nil {
			return fmt.Errorf("configure action output capture: %w", err)
		}
		schedulerContext, stopScheduler := context.WithCancel(ctx)
		schedulerDone := make(chan struct{})
		errorsFromScheduler := make(chan error, 1)
		schedulerFailed = scheduler.Failed()
		schedulerErrors = errorsFromScheduler
		go func() {
			defer close(schedulerDone)
			if err := scheduler.Run(schedulerContext); !errors.Is(err, context.Canceled) {
				if err == nil {
					err = errors.New("action scheduler stopped unexpectedly")
				}
				errorsFromScheduler <- err
			}
		}()
		defer func() {
			stopScheduler()
			<-schedulerDone
		}()
	}
	logger.DebugContext(ctx, "application initialized", "version", version, "commit", commit, "docker_configured", docker != nil)
	metricsSettings := metrics.NewSettingsStore(database.SQL)
	collector, err := metrics.NewCollector(cfg.DataDir, metricsSettings, discovery.NewStore(database.SQL), docker, logger)
	if err != nil {
		return fmt.Errorf("initialize metrics collector: %w", err)
	}
	collectorCtx, cancelCollector := context.WithCancel(ctx)
	collectorDone := make(chan error, 1)
	go func() {
		collectorDone <- collector.Run(collectorCtx)
	}()
	defer func() {
		cancelCollector()
		if err := <-collectorDone; err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("metrics collector stopped", "error", err)
		}
	}()
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.Handler(authManager, discoveryStore, metricsSettings, collector, cfg.PublicURL, cfg.TrustedProxyRanges, logger, docker, actionStore, scheduler, outputStore, mutationGate),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second, // Exceeds the 35-second image-check deadline.
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	logger.Info("server starting", "addr", cfg.Addr)
	var stopErr error
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
	case <-schedulerFailed:
		stopErr = fmt.Errorf("action scheduler failed: %w", scheduler.Failure())
	case err := <-schedulerErrors:
		stopErr = fmt.Errorf("action scheduler stopped: %w", err)
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return errors.Join(stopErr, fmt.Errorf("shutdown: %w", err))
	}
	if err := <-result; !errors.Is(err, http.ErrServerClosed) {
		return errors.Join(stopErr, err)
	}
	logger.Info("server stopped")
	return stopErr
}

func checkHealth(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned HTTP %d", response.StatusCode)
	}
	return nil
}
