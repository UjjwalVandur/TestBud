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

	"github.com/getsentry/sentry-go"

	"github.com/UjjwalVandur/TestBud/internal/api"
	"github.com/UjjwalVandur/TestBud/internal/api/middleware"
	"github.com/UjjwalVandur/TestBud/internal/config"
	"github.com/UjjwalVandur/TestBud/internal/database"
	"github.com/UjjwalVandur/TestBud/internal/domainverify"
	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/generator"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
	"github.com/UjjwalVandur/TestBud/internal/observability"
	"github.com/UjjwalVandur/TestBud/internal/parser"
	"github.com/UjjwalVandur/TestBud/internal/repository"
	"github.com/UjjwalVandur/TestBud/internal/runner"
	"github.com/UjjwalVandur/TestBud/internal/service"
)

func main() {
	// Container health probe: distroless images have no shell, curl or wget.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load(".")
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	// Error monitoring, tracing and log forwarding (optional: needs SENTRY_DSN).
	obsCfg := observability.Config{
		DSN:              cfg.SentryDSN,
		Environment:      cfg.SentryEnvironment,
		Release:          cfg.SentryRelease,
		TracesSampleRate: cfg.SentryTracesSampleRate,
	}
	flushSentry, err := observability.Init(obsCfg)
	if err != nil {
		logger.Error("sentry init failed; continuing without Sentry", "error", err)
	}
	defer flushSentry(5 * time.Second)
	logger = observability.NewLogger(obsCfg)
	slog.SetDefault(logger)
	logger.Info("sentry", "enabled", obsCfg.Enabled(), "environment", obsCfg.Environment, "traces_sample_rate", obsCfg.TracesSampleRate)

	db, err := database.Connect(cfg)
	if err != nil {
		logger.Error("connect database", "error", err)
		sentry.CaptureException(err)
		flushSentry(5 * time.Second) // os.Exit skips deferred calls
		os.Exit(1)
	}

	sqlDB, err := db.DB()
	if err != nil {
		logger.Error("database handle", "error", err)
		os.Exit(1)
	}

	schemaRepo := repository.NewGormSchemaRepository(db)
	userRepo := repository.NewGormUserRepository(db)
	execRepo := repository.NewGormExecutionRepository(db)
	coverageRepo := repository.NewGormCoverageRepository(db)
	projectRepo := repository.NewGormProjectRepository(db)
	runRepo := repository.NewGormRunRepository(db)
	targetRepo := repository.NewGormTargetRepository(db)
	apiKeyRepo := repository.NewGormAPIKeyRepository(db)

	// A single API instance runs every run in-process, so any run still marked
	// "running" at boot was interrupted (restart, deploy, free-tier sleep).
	if n, err := runRepo.FailInterruptedRuns(context.Background(), "interrupted by server restart"); err != nil {
		logger.Error("fail interrupted runs", "error", err)
	} else if n > 0 {
		logger.Warn("marked interrupted runs as failed", "count", n)
	}

	limits := service.DefaultLimits()
	netPolicy := netguard.Policy{AllowPrivate: !cfg.StrictTargets()}
	logger.Info("target policy", "policy", cfg.TargetPolicy)

	targetService := service.NewTargetService(targetRepo, projectRepo, domainverify.New(netPolicy), limits)
	var targetVerifier service.TargetVerifier
	if cfg.StrictTargets() {
		targetVerifier = targetService
	}

	schemaService := service.NewSchemaService(parser.NewParser(), schemaRepo, projectRepo, generator.NewGenerator(), limits)
	// Background runner: executes queued runs in-process. Credentials stay in
	// memory; anything interrupted is failed at shutdown or at next boot.
	runCfg := runner.DefaultConfig()
	runCfg.RunTimeout = cfg.RunTimeout
	runCfg.MaxConcurrentRuns = cfg.MaxConcurrentRuns
	testRunner := runner.New(runCfg, executor.NewExecutor(netPolicy), runStore{runRepo, execRepo}, logger)
	testRunner.Start()

	executionService := service.NewExecutionService(service.ExecutionServiceDeps{
		SchemaRepo: schemaRepo,
		ExecRepo:   execRepo,
		RunRepo:    runRepo,
		Ownership:  projectRepo,
		Variables:  projectRepo,
		Runner:     testRunner,
		NetPolicy:  netPolicy,
		Targets:    targetVerifier,
		Limits:     limits,
		Logger:     logger,
	})
	coverageService := service.NewCoverageService(schemaRepo, execRepo, coverageRepo, projectRepo, logger)
	regressionService := service.NewRegressionService(schemaRepo, projectRepo, logger)

	var clerkVerifier middleware.ClerkVerifier
	if cfg.ClerkSecretKey != "" {
		clerkVerifier = middleware.NewClerkVerifier(cfg.ClerkSecretKey, cfg.CORSOrigins)
	}

	router := api.NewRouter(api.RouterDependencies{
		Logger:            logger,
		SchemaService:     schemaService,
		ExecutionService:  executionService,
		CoverageService:   coverageService,
		RegressionService: regressionService,
		ProjectService:    service.NewProjectService(projectRepo, limits),
		TargetService:     targetService,
		APIKeyService:     service.NewAPIKeyService(apiKeyRepo, limits),
		UserLookup:        userRepo,
		Clerk:             clerkVerifier,
		CORSOrigins:       cfg.CORSOrigins,
		Ready:             sqlDB.PingContext,
	})

	// 90-day retention: runs (and their executions, via cascade) plus legacy
	// executions that predate runs. Runs once shortly after boot, then daily.
	retentionStop := make(chan struct{})
	go func() {
		cleanup := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cutoff := time.Now().UTC().AddDate(0, 0, -90)
			runs, err := runRepo.DeleteRunsBefore(ctx, cutoff)
			if err != nil {
				logger.Error("run retention cleanup failed", "error", err)
			}
			execs, err := execRepo.DeleteOldExecutions(ctx, cutoff)
			if err != nil {
				logger.Error("execution retention cleanup failed", "error", err)
			}
			if runs > 0 || execs > 0 {
				logger.Info("retention cleanup completed", "runs_deleted", runs, "executions_deleted", execs)
			}
		}

		initial := time.NewTimer(time.Minute)
		defer initial.Stop()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-initial.C:
				cleanup()
			case <-ticker.C:
				cleanup()
			case <-retentionStop:
				return
			}
		}
	}()

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("api server listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api server failed", "error", err)
			sentry.CaptureException(err)
			flushSentry(5 * time.Second)
			os.Exit(1)
		}
	}()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-shutdownCtx.Done()

	// Graceful shutdown: stop retention, then the runner (active runs are
	// finalised as failed with their partial results, which also releases any
	// legacy synchronous requests waiting on them), then the HTTP server.
	close(retentionStop)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := testRunner.Shutdown(ctx); err != nil {
		logger.Error("runner shutdown failed", "error", err)
	}
	if err := server.Shutdown(ctx); err != nil {
		logger.Error("api server shutdown failed", "error", err)
	}
}

// runStore adapts the run and execution repositories to runner.Store.
type runStore struct {
	*repository.GormRunRepository
	*repository.GormExecutionRepository
}

// healthcheck probes the local liveness endpoint and returns an exit code.
func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
