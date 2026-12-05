package api

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/UjjwalVandur/TestBud/internal/api/handlers"
	"github.com/UjjwalVandur/TestBud/internal/api/middleware"
)

// RouterDependencies uses interfaces so the router is testable without concrete
// service/repository implementations (DEV-1 fix).
type RouterDependencies struct {
	Logger            *slog.Logger
	SchemaService     handlers.SchemaService
	ExecutionService  handlers.ExecutionService
	CoverageService   handlers.CoverageReporter
	RegressionService handlers.RegressionReporter
	ProjectService    handlers.ProjectService
	TargetService     handlers.TargetService
	APIKeyService     handlers.APIKeyService
	UserLookup        middleware.UserLookup
	// Clerk verifies dashboard session tokens; nil disables Bearer auth.
	Clerk       middleware.ClerkVerifier
	CORSOrigins []string
	// RateLimit is the per-user request budget; zero value uses the default.
	RateLimit middleware.RateLimitConfig
}

// DefaultRateLimit allows a sustained 10 req/s per user with bursts of 40,
// ample for the dashboard and CLI while bounding abuse.
var DefaultRateLimit = middleware.RateLimitConfig{Rate: rate.Limit(10), Burst: 40}

func NewRouter(deps RouterDependencies) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLogger(deps.Logger))
	router.Use(middleware.CORS(deps.CORSOrigins))

	healthHandler := handlers.NewHealthHandler()
	router.GET("/health", healthHandler.Check)

	rl := deps.RateLimit
	if rl.Burst == 0 {
		rl = DefaultRateLimit
	}

	schemaHandler := handlers.NewSchemaHandler(deps.SchemaService)
	executionHandler := handlers.NewExecutionHandler(deps.ExecutionService)
	coverageHandler := handlers.NewCoverageHandler(deps.CoverageService)
	regressionHandler := handlers.NewRegressionHandler(deps.RegressionService)
	projectHandler := handlers.NewProjectHandler(deps.ProjectService, deps.TargetService)
	apiKeyHandler := handlers.NewAPIKeyHandler(deps.APIKeyService)

	api := router.Group("/api")
	api.Use(middleware.AuthMiddleware(deps.UserLookup, deps.Clerk))
	api.Use(middleware.UserRateLimit(rl))

	api.GET("/projects", projectHandler.List)
	api.POST("/projects", projectHandler.Create)
	api.GET("/projects/:id", projectHandler.Get)
	api.PUT("/projects/:id/variables", projectHandler.SetVariables)
	api.GET("/projects/:id/targets", projectHandler.ListTargets)
	api.POST("/projects/:id/targets", projectHandler.AddTarget)
	api.POST("/projects/:id/targets/:target_id/verify", projectHandler.VerifyTarget)

	api.GET("/schemas", schemaHandler.List)
	api.POST("/schemas", schemaHandler.Upload)
	api.GET("/schemas/:id", schemaHandler.GetByID)
	api.POST("/schemas/:id/executions", executionHandler.Execute)
	api.GET("/schemas/:id/executions", executionHandler.List)
	api.GET("/schemas/:id/runs", executionHandler.ListRuns)
	api.POST("/schemas/:id/runs", executionHandler.StartRun)
	api.GET("/runs/:run_id", executionHandler.GetRun)
	api.POST("/runs/:run_id/cancel", executionHandler.CancelRun)
	api.GET("/schemas/:id/coverage", coverageHandler.Get)
	api.GET("/schemas/:id/regression", regressionHandler.Get)
	api.GET("/endpoints/:endpoint_id/testcases", schemaHandler.GetTestCases)

	api.GET("/keys", apiKeyHandler.List)
	api.POST("/keys", apiKeyHandler.Create)
	api.DELETE("/keys/:id", apiKeyHandler.Revoke)

	return router
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}

	return func(c *gin.Context) {
		c.Next()
		logger.Info("request completed",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
		)
	}
}
