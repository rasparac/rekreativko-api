package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rasparac/rekreativko-api/gateway/internal"
	"github.com/rasparac/rekreativko-api/shared/config"
	"github.com/rasparac/rekreativko-api/shared/logger"
	"github.com/rasparac/rekreativko-api/shared/middleware"
	"github.com/rasparac/rekreativko-api/shared/telemetry"
	"github.com/rasparac/rekreativko-api/shared/token"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

func main() {

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	logger := logger.New(cfg.Logger.Level, cfg.Logger.Format)

	log := logger.WithName(
		cfg.Service.Name,
	)

	log.Info(
		ctx,
		"starting rekreativko gateway",
		"version", cfg.Service.Version,
		"environment", cfg.Service.Environment,
	)

	telemetryConfig := telemetry.Config{
		ServiceName:       cfg.Service.Name,
		ServiceVersion:    cfg.Service.Version,
		Environment:       cfg.Service.Environment,
		OTLPEndpoint:      cfg.Telemetry.OTLPEndpoint,
		Enabled:           cfg.Telemetry.Enabled,
		TraceIDRatioBased: cfg.Telemetry.OTELTracesSampleRate,
	}

	shutdownTracing, err := telemetry.InitTracing(ctx, telemetryConfig)
	if err != nil {
		log.Error(ctx, "failed to initialize telemetry", "error", err)
		os.Exit(1)
	}
	defer func() {
		if tracingErr := shutdownTracing(ctx); tracingErr != nil {
			log.Error(ctx, "failed to shutdown telemetry", "error", tracingErr)
		}
	}()

	serviceConfig := map[string]gateway.ServiceConfig{
		"identity": {
			URL:     cfg.IdentityServiceConfig.URL,
			Timeout: cfg.IdentityServiceConfig.Timeout,
		},
		"account-profile": {
			URL:     cfg.AccountProfileServiceConfig.URL,
			Timeout: cfg.AccountProfileServiceConfig.Timeout,
		},
		"activity": {
			URL:     cfg.ActivityServiceConfig.URL,
			Timeout: cfg.ActivityServiceConfig.Timeout,
		},
		"notifications": {
			URL:     cfg.NotificationsServiceConfig.URL,
			Timeout: cfg.NotificationsServiceConfig.Timeout,
		},
		"location": {
			URL:     cfg.LocationServiceConfig.URL,
			Timeout: cfg.LocationServiceConfig.Timeout,
		},
	}

	proxy, err := gateway.NewReverseProxy(serviceConfig, log)
	if err != nil {
		log.Error(ctx, "failed to create reverse proxy", "error", err)
		os.Exit(1)
	}

	// Who may speak for a client: forwarded headers are believed only from these
	// proxies (see TRUSTED_PROXY_CIDRS); from anyone else the connection's own
	// address is the client.
	clientIPs, err := middleware.NewClientIPResolver(cfg.Server.TrustedProxyCIDRs)
	if err != nil {
		log.Error(ctx, "invalid TRUSTED_PROXY_CIDRS", "error", err)
		os.Exit(1)
	}
	if len(cfg.Server.TrustedProxyCIDRs) == 0 {
		log.Info(ctx, "no trusted proxies: forwarded client IP headers are ignored, clients are told apart by connection address")
	}

	tokenGen := token.NewGenerator(
		[]byte(cfg.JWT.Secret),
		cfg.JWT.AccessTokenDuration,
		cfg.JWT.RefreshTokenDuration,
	)

	router := gateway.NewRouter(proxy)

	limiters, err := newRateLimiters(cfg.RateLimiter)
	if err != nil {
		log.Error(ctx, "invalid rate limiter configuration", "error", err)
		os.Exit(1)
	}
	defer limiters.stop()

	mux := http.NewServeMux()

	mux.Handle("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	mux.HandleFunc("/{$}", rootHandler)

	if cfg.IsDevMode() {
		mux.Handle("GET /swagger/", httpSwagger.WrapHandler)
		log.Info(ctx, "swagger UI enabled", "url", fmt.Sprintf("%s/swagger/index.html", cfg.Server.Address()))
	}

	// Public endpoints are declared once, on the router's auth rules. /health
	// and /swagger/ are registered on the mux directly and never pass through
	// this chain.
	publicPaths := router.PublicPaths()

	// CORS configuration
	// The origins come from CORS_ALLOWED_ORIGINS: unset allows any origin (development), empty allows none (a
	// deployment with no web client), a list allows exactly those. The rest is fixed.
	corsConfig := middleware.CORSConfig{
		AllowedOrigins: cfg.CORS.Origins(),
		AllowedHeaders: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		ExposedHeaders: []string{"X-Proxied-By", "X-Service-Name"},
		MaxAge:         3600,
		// Credentials disabled with wildcard origin (browser requirement)
		AllowCredentials: false,
	}

	appMetrics := gateway.New()

	appKeys := cfg.GatewayServiceConfig.AppKeys
	enforceAppKey := cfg.GatewayServiceConfig.AppKeyEnforce
	switch {
	case len(appKeys) == 0:
		log.Warn(ctx, "app key check is off: APP_KEYS is empty")
	case enforceAppKey:
		log.Info(ctx, "app key check enforced")
	default:
		log.Warn(ctx, "app key check only reports: requests without a valid key are counted, not refused (APP_KEY_ENFORCE=false)")
	}

	minAppVersions, err := middleware.ParseMinAppVersions(cfg.GatewayServiceConfig.MinAppVersions)
	if err != nil {
		log.Error(ctx, "invalid MIN_APP_VERSIONS", "error", err)
		os.Exit(1)
	}
	enforceAppVersion := cfg.GatewayServiceConfig.AppVersionEnforce
	switch {
	case len(minAppVersions) == 0:
		log.Warn(ctx, "minimum app version check is off: MIN_APP_VERSIONS is empty")
	case enforceAppVersion:
		log.Info(ctx, "minimum app version enforced")
	default:
		log.Warn(ctx, "minimum app version check only reports: old versions are counted, not refused (APP_VERSION_ENFORCE=false)")
	}

	middlewaresChain := middleware.NewChain(
		middleware.Recover(log),
		middleware.RequestID,
		middleware.ClientInfoFrom(clientIPs),
		middleware.Logging(log),
		middleware.Tracing,
		middleware.SpanEnrichment,
		middleware.CORS(corsConfig),
		// After CORS so a browser sees the 413; before everything that reads the body.
		middleware.LimitBodySize(cfg.GatewayServiceConfig.MaxRequestBodyBytes),
		// After CORS: a browser's preflight can't carry the header.
		middleware.RequireAppKey(appKeys, enforceAppKey, func(reason string) {
			appMetrics.AppKeyRejections.WithLabelValues(reason, strconv.FormatBool(enforceAppKey)).Inc()
		}),
		// After the app key (a request from something that is not the app is not told to update) and before
		// everything that costs: an old build is turned away before it authenticates or spends a rate-limit token.
		middleware.RequireMinAppVersion(minAppVersions, enforceAppVersion, func(platform, reason string) {
			appMetrics.AppVersionRejections.WithLabelValues(platform, reason, strconv.FormatBool(enforceAppVersion)).Inc()
		}),
		// Per client address before authentication, so a flood of requests that
		// auth rejects is limited too; per account after it.
		limiters.ip.ByClientIP,
		middleware.NewAuthMiddleware(
			tokenGen,
			log,
			publicPaths,
		).RequireAuth,
		middleware.LimitCaller(limiters.account, func(path string) *middleware.RateLimiter {
			return limiters.anonymousFor(router.RateClassOf(path))
		}),
		middleware.AddGatewayKey(cfg.GatewayServiceConfig.GatewayKeys),
	)

	if cfg.Telemetry.MetricsEnabled {
		log.Info(ctx, "metrics enabled")
		middlewaresChain = middlewaresChain.Append(middleware.Metrics(
			appMetrics,
			middleware.WithPathLabeler(func(r *http.Request) string { return router.RoutePrefix(r.URL.Path) }),
		))

		metricsChain := middleware.NewChain(
			middleware.Recover(log),
			middleware.RequireMetricsToken(log, cfg.Service.GatewayKey),
		)
		mux.Handle("GET /metrics", metricsChain.Then(promhttp.Handler()))
	}

	mux.Handle("/", middlewaresChain.Then(router))

	err = startServer(cfg, mux, log)
	if err != nil {
		logger.Error(ctx, "failed to start rekreativko gateway", "error", err)
		os.Exit(1)
	}

}

func startServer(cfg *config.Config, handler http.Handler, log *logger.Logger) error {
	srv := http.Server{
		Addr:         cfg.Server.Address(),
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		log.Info(context.Background(), "http server starting", "addr", cfg.Server.Address())
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		return err
	case <-shutdown:
		log.Info(context.Background(), "shutting down http server")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
	}

	return nil
}

func rootHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"service": "rekreativko-api", "status": "running", "version": 1.0.0}`)
}

// rateLimiters are the gateway's token buckets, see config.RateLimiterConfig.
type rateLimiters struct {
	ip        *middleware.RateLimiter
	account   *middleware.RateLimiter
	anonymous *middleware.RateLimiter
	login     *middleware.RateLimiter
	sensitive *middleware.RateLimiter
}

func newRateLimiters(cfg config.RateLimiterConfig) (*rateLimiters, error) {
	var (
		l   rateLimiters
		err error
	)

	for _, c := range []struct {
		name  string
		limit middleware.RateLimit
		into  **middleware.RateLimiter
	}{
		{"ip", middleware.RateLimit{Burst: cfg.IPBurst, PerMinute: cfg.IPPerMinute}, &l.ip},
		{"account", middleware.RateLimit{Burst: cfg.AccountBurst, PerMinute: cfg.AccountPerMinute}, &l.account},
		{"anonymous", middleware.RateLimit{Burst: cfg.AnonymousBurst, PerMinute: cfg.AnonymousPerMinute}, &l.anonymous},
		{"login", middleware.RateLimit{Burst: cfg.LoginBurst, PerMinute: cfg.LoginPerMinute}, &l.login},
		{"sensitive", middleware.RateLimit{Burst: cfg.SensitiveBurst, PerMinute: cfg.SensitivePerMinute}, &l.sensitive},
	} {
		*c.into, err = middleware.NewRateLimiter(c.limit)
		if err != nil {
			l.stop()
			return nil, fmt.Errorf("%s limit: %w", c.name, err)
		}
	}

	return &l, nil
}

func (l *rateLimiters) anonymousFor(class gateway.RateClass) *middleware.RateLimiter {
	switch class {
	case gateway.RateClassLogin:
		return l.login
	case gateway.RateClassSensitive:
		return l.sensitive
	default:
		return l.anonymous
	}
}

func (l *rateLimiters) stop() {
	for _, rl := range []*middleware.RateLimiter{l.ip, l.account, l.anonymous, l.login, l.sensitive} {
		if rl != nil {
			rl.Stop()
		}
	}
}
