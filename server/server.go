/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/fallback"
	"github.com/diillson/chatcli/llm/manager"
	"github.com/diillson/chatcli/metrics"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/pkg/pqtls"
	pb "github.com/diillson/chatcli/proto/chatcli/v1"
	"github.com/diillson/chatcli/server/hub"
	"github.com/diillson/chatcli/version"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

// Config holds server configuration.
type Config struct {
	Port             int
	Token            string // auth token (empty = no auth)
	TLSCertFile      string
	TLSKeyFile       string
	TLSClientCAFile  string // CA bundle for client certificate verification (mTLS)
	Provider         string
	Model            string
	EnableReflection bool // enable gRPC reflection (default: false, check CHATCLI_GRPC_REFLECTION env)
	MetricsPort      int  // Prometheus metrics HTTP port (0 = disabled, default: 9090)
	// ShutdownDelay keeps the server answering requests this long after
	// SIGTERM, with health already NOT_SERVING, before it stops accepting
	// connections (0 = stop at once). Behind a Kubernetes Service the pod
	// leaves the endpoints and DNS only after a short propagation delay;
	// without the drain, new connections in that window fail.
	ShutdownDelay time.Duration
}

// Server wraps the gRPC server and its dependencies.
type Server struct {
	config        Config
	grpcServer    *grpc.Server
	handler       *Handler
	logger        *zap.Logger
	metricsServer *metrics.Server
	rateLimiter   *PerClientRateLimiter // for cleanup on shutdown
	auditLogger   *AuditLogger          // for cleanup on shutdown
	hubBroker     hub.Broker            // conversation hub, closed on shutdown (nil when disabled)
	health        *health.Server        // grpc.health.v1 status, SERVING while the listener serves
	auth          *TokenAuthInterceptor // for startup checks of the configured credentials
}

// New creates a new ChatCLI gRPC server.
func New(cfg Config, llmMgr manager.LLMManager, sessionStore SessionStore, logger *zap.Logger) *Server {
	authInterceptor := NewTokenAuthInterceptor(cfg.Token, logger)
	if cfg.TLSClientCAFile != "" {
		// The listener verifies client certificates; name the caller after
		// its certificate so RBAC, the audit trail and the rate limiter see
		// a principal instead of an anonymous admin.
		authInterceptor.EnableMTLSIdentity(mtlsRoleFromEnv())
	}

	// --- Security: Rate Limiting (H3) ---
	// Runs AFTER auth so an authenticated caller is limited by its subject
	// (JWT sub, certificate name) rather than by the address it shares with
	// every other tenant behind the same NAT or ingress; anonymous callers
	// fall back to the address. Unauthenticated floods are bounded by the
	// auth failure limiter (per address) that runs inside authorize.
	rateLimiterCfg := DefaultRateLimiterConfig()
	rateLimiter := NewPerClientRateLimiter(rateLimiterCfg, logger)

	// Build interceptor chains — metrics first (outermost), then recovery,
	// logging, auth, rate limit
	unaryChain := []grpc.UnaryServerInterceptor{
		recoveryUnaryInterceptor(logger),
		loggingUnaryInterceptor(logger),
		authInterceptor.Unary(),
		rateLimiter.UnaryInterceptor(),
	}
	streamChain := []grpc.StreamServerInterceptor{
		recoveryStreamInterceptor(logger),
		loggingStreamInterceptor(logger),
		authInterceptor.Stream(),
		rateLimiter.StreamInterceptor(),
	}

	// Metrics setup (gRPC interceptors + LLM/session/server metrics)
	var (
		grpcMetrics    *metrics.GRPCMetrics
		llmMetrics     *metrics.LLMMetrics
		sessionMetrics *metrics.SessionMetrics
		metricsServer  *metrics.Server
	)

	if cfg.MetricsPort > 0 {
		grpcMetrics = metrics.NewGRPCMetrics()
		llmMetrics = metrics.NewLLMMetrics()
		sessionMetrics = metrics.NewSessionMetrics()

		vi := version.GetCurrentVersion()
		metrics.NewServerMetrics(vi.Version, cfg.Provider, cfg.Model, time.Now())

		// Prepend metrics interceptors (outermost in chain)
		unaryChain = append([]grpc.UnaryServerInterceptor{grpcMetrics.UnaryInterceptor()}, unaryChain...)
		streamChain = append([]grpc.StreamServerInterceptor{grpcMetrics.StreamInterceptor()}, streamChain...)

		metricsServer = metrics.NewServer(cfg.MetricsPort, logger)
	}

	// --- Security: Audit Logging (L1) ---
	auditLogger := NewAuditLogger(logger)

	// Prepend security interceptors: validation → audit (before the auth chain;
	// the audit entry learns the identity from the auth outcome it wraps)
	unaryChain = append([]grpc.UnaryServerInterceptor{
		ValidationInterceptor(),
		auditLogger.UnaryInterceptor(),
	}, unaryChain...)
	streamChain = append([]grpc.StreamServerInterceptor{
		ValidationStreamInterceptor(),
		auditLogger.StreamInterceptor(),
	}, streamChain...)

	// Live dashboard outermost: a call refused by validation, auth or the
	// rate limiter still shows, and the handler runs under the call's node.
	unaryChain = append([]grpc.UnaryServerInterceptor{pulseUnaryInterceptor()}, unaryChain...)
	streamChain = append([]grpc.StreamServerInterceptor{pulseStreamInterceptor()}, streamChain...)

	// --- Security: Message Size Limits (H2) ---
	maxRecvMsgSize := envIntOrDefault("CHATCLI_MAX_RECV_MSG_SIZE", 50*1024*1024) // 50MB
	maxSendMsgSize := envIntOrDefault("CHATCLI_MAX_SEND_MSG_SIZE", 50*1024*1024) // 50MB
	maxConcurrentStreams := envIntOrDefault("CHATCLI_MAX_CONCURRENT_STREAMS", 100)

	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(unaryChain...),
		grpc.ChainStreamInterceptor(streamChain...),
		grpc.MaxRecvMsgSize(maxRecvMsgSize),
		grpc.MaxSendMsgSize(maxSendMsgSize),
		grpc.MaxConcurrentStreams(safeUint32(maxConcurrentStreams)),
		// Allow operator and remote clients to send keepalive pings frequently.
		// Without this the default MinTime is 5min, causing ENHANCE_YOUR_CALM
		// disconnects for clients pinging every 30s.
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             20 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    60 * time.Second,
			Timeout: 10 * time.Second,
		}),
	}

	// A CHATCLI_TLS_PQ value that does not parse stops the server: the
	// operator asked for a post-quantum policy and must not get a guess.
	pqMode, err := pqtls.ModeFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		logger.Fatal(i18n.T("server.tls.pq_invalid"), zap.Error(err))
	}
	logger.Info(i18n.T("server.tls.pq_mode"), zap.String("mode", pqMode.String()))
	// A strict mode demands a post-quantum key exchange from every client;
	// a plaintext listener has no key exchange at all.
	if err := plaintextListenerError(cfg, pqMode); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		logger.Fatal(i18n.T("server.tls.pq_needs_tls"), zap.Error(err))
	}

	// TLS configuration
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			// Write to stderr directly before Fatal — zap may not flush in containers
			// with read-only filesystems or redirected stdout, causing silent exits.
			fmt.Fprintf(os.Stderr, "FATAL: TLS certificate load failed: %v (cert=%s, key=%s)\n",
				err, cfg.TLSCertFile, cfg.TLSKeyFile)
			logger.Fatal(i18n.T("server.tls.load_failed"),
				zap.Error(err),
				zap.String("cert", cfg.TLSCertFile),
				zap.String("key", cfg.TLSKeyFile),
			)
		}
		// Post-quantum key exchange policy (CHATCLI_TLS_PQ): by default
		// a hybrid ML-KEM group with every client that offers one; the
		// strict modes refuse the classical fallback, see pkg/pqtls.
		tlsConfig := pqtls.Apply(&tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS13, // Security: Upgrade to TLS 1.3 (M7)
		}, pqtls.Internal)
		// Mutual TLS: when a client CA bundle is configured, the server
		// requires and verifies a client certificate. Failing to load the
		// bundle is fatal — see applyClientCAs.
		if err := applyClientCAs(tlsConfig, cfg.TLSClientCAFile); err != nil {
			fmt.Fprintf(os.Stderr, "FATAL: mTLS client CA load failed: %v\n", err)
			logger.Fatal(i18n.T("server.mtls.load_failed"),
				zap.Error(err),
				zap.String("client_ca", cfg.TLSClientCAFile),
			)
		}
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsConfig)))
		logger.Info(i18n.T("server.tls.enabled"), zap.String("cert", cfg.TLSCertFile))
		if cfg.TLSClientCAFile != "" {
			logger.Info(i18n.T("server.mtls.enabled"),
				zap.String("client_ca", cfg.TLSClientCAFile),
				zap.Int("ca_certificates", clientCACertCount(cfg.TLSClientCAFile)),
			)
		}
	} else if cfg.TLSClientCAFile != "" {
		// A client CA without a server certificate cannot produce mTLS:
		// there is no TLS handshake to carry the client certificate.
		fmt.Fprintln(os.Stderr, "FATAL: --tls-client-ca requires --tls-cert and --tls-key")
		logger.Fatal(i18n.T("server.mtls.requires_tls"),
			zap.String("client_ca", cfg.TLSClientCAFile),
		)
	}

	grpcServer := grpc.NewServer(opts...)
	handler := NewHandler(llmMgr, sessionStore, logger, cfg.Provider, cfg.Model)

	// Inject optional metrics recorders into handler
	if llmMetrics != nil {
		handler.llmMetrics = llmMetrics
	}
	if sessionMetrics != nil {
		handler.sessionMetrics = sessionMetrics
	}

	// Conversation Hub (cross-channel continuity). Enabled by default; opt out
	// with CHATCLI_HUB_ENABLED=false. A failure to open the DB degrades to "hub
	// disabled" rather than blocking the whole server.
	var hubBroker hub.Broker
	if !strings.EqualFold(os.Getenv("CHATCLI_HUB_ENABLED"), "false") {
		if broker, err := openServerHub(logger); err != nil {
			logger.Warn(i18n.T("server.hub.init_failed", err))
		} else {
			hubBroker = broker
			handler.SetHub(broker)
			logger.Info(i18n.T("server.hub.enabled"))
		}
	}

	pb.RegisterChatCLIServiceServer(grpcServer, handler)
	healthServer := registerHealthService(grpcServer)

	// Security (M9): gRPC reflection requires BOTH config flag AND env var.
	// This prevents accidental exposure in production.
	reflectionEnv := strings.EqualFold(os.Getenv("CHATCLI_GRPC_REFLECTION"), "true")
	if cfg.EnableReflection && reflectionEnv {
		reflection.Register(grpcServer)
		logger.Info(i18n.T("server.reflection.enabled"))
		logger.Warn("gRPC reflection is enabled — disable in production environments")
	} else if cfg.EnableReflection || reflectionEnv {
		logger.Info("gRPC reflection requires both --enable-reflection flag AND CHATCLI_GRPC_REFLECTION=true env var")
	}

	return &Server{
		config:        cfg,
		grpcServer:    grpcServer,
		handler:       handler,
		logger:        logger,
		metricsServer: metricsServer,
		rateLimiter:   rateLimiter,
		auditLogger:   auditLogger,
		hubBroker:     hubBroker,
		health:        healthServer,
		auth:          authInterceptor,
	}
}

// openServerHub opens the conversation hub database (see hub.OpenDefault).
// server.New has no request context, so the hub is opened with a background
// context — this is a process-lifetime resource, not a per-request one.
func openServerHub(logger *zap.Logger) (hub.Broker, error) {
	return hub.OpenDefault(context.Background(), logger)
}

// Hub returns the server's conversation hub broker, or nil when the hub is
// disabled. Used to co-locate the gateway in the server process so adapter
// appends publish to live subscribers through the same in-memory fan-out.
func (s *Server) Hub() hub.Broker { return s.hubBroker }

// Start begins listening and serving gRPC requests.
// It blocks until the server is stopped via signal or Stop().
func (s *Server) Start() error {
	// Start metrics HTTP server before gRPC (non-blocking)
	if s.metricsServer != nil {
		s.metricsServer.Start()
	}

	// Bind address: localhost for local CLI usage, 0.0.0.0 inside Kubernetes.
	// KUBERNETES_SERVICE_HOST is injected by kubelet into every pod — its presence
	// means we're running in K8s and must listen on all interfaces for health
	// checks and Service routing to work.
	bindAddr := os.Getenv("CHATCLI_BIND_ADDRESS")
	if bindAddr == "" {
		if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
			bindAddr = "0.0.0.0"
		} else {
			bindAddr = "127.0.0.1"
		}
	}
	// Fail closed on a reachable address. Binding every interface with no
	// credential configured admits any caller on the network as an
	// administrator — inside a cluster that is every pod. Loopback keeps
	// working without a credential, because that is the local CLI's own
	// transport and the boundary is the machine.
	if err := requireAuthOnReachableBind(bindAddr, bindCredentialsFromEnv(s.config.Token, s.config.TLSClientCAFile)); err != nil {
		return err
	}
	// JWT material that was configured but did not load is a credential
	// the operator believes is enforced. Serving without it would be
	// serving open, on loopback as much as anywhere else.
	if s.auth != nil {
		if err := s.auth.jwtConfigError(); err != nil {
			return fmt.Errorf("refusing to start: %w", err)
		}
	}

	addr := fmt.Sprintf("%s:%d", bindAddr, s.config.Port)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("server.listen.failed", addr), err)
	}

	// Graceful shutdown on SIGINT/SIGTERM
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		s.logger.Info(i18n.T("server.shutdown.signal"), zap.String("signal", sig.String()))
		s.drainAndStop(sigChan)
	}()

	s.logger.Info(i18n.T("server.starting"),
		zap.Int("port", s.config.Port),
		zap.String("provider", s.config.Provider),
		zap.String("model", s.config.Model),
		zap.Bool("auth_enabled", s.config.Token != ""),
		zap.Bool("tls_enabled", s.config.TLSCertFile != ""),
		zap.Int("metrics_port", s.config.MetricsPort),
	)

	fmt.Println(i18n.T("server.listening", addr))
	if s.config.Token != "" {
		fmt.Println(i18n.T("server.auth_enabled"))
	}
	if s.config.MetricsPort > 0 {
		// The port goes in as text: the i18n printer groups digits, which
		// turned 9090 into ":9,090".
		fmt.Println(i18n.T("server.metrics_listening", strconv.Itoa(s.config.MetricsPort)))
	}

	setHealth(s.health, healthpb.HealthCheckResponse_SERVING)
	if err := s.grpcServer.Serve(lis); err != nil {
		return fmt.Errorf("%s: %w", i18n.T("server.grpc_failed"), err)
	}

	s.logger.Info(i18n.T("server.stopped"))
	return nil
}

// drainAndStop is the signal-driven shutdown: health goes NOT_SERVING at
// once, so load balancers and health-checking clients stop sending new
// work; requests keep being served for ShutdownDelay (cut short by a
// second signal) while the pod leaves the Service endpoints and DNS; then
// the listener closes and in-flight calls finish.
func (s *Server) drainAndStop(interrupt <-chan os.Signal) {
	setHealth(s.health, healthpb.HealthCheckResponse_NOT_SERVING)
	if d := s.config.ShutdownDelay; d > 0 {
		s.logger.Info(i18n.T("server.shutdown.draining"), zap.Duration("delay", d))
		timer := time.NewTimer(d)
		select {
		case <-timer.C:
		case <-interrupt:
			timer.Stop()
		}
	}
	if s.metricsServer != nil {
		s.metricsServer.Stop()
	}
	s.grpcServer.GracefulStop()
}

// Stop gracefully stops the server and cleans up resources.
func (s *Server) Stop() {
	setHealth(s.health, healthpb.HealthCheckResponse_NOT_SERVING)
	if s.metricsServer != nil {
		s.metricsServer.Stop()
	}
	if s.rateLimiter != nil {
		s.rateLimiter.Stop()
	}
	if s.auditLogger != nil {
		s.auditLogger.Close()
	}
	if s.hubBroker != nil {
		_ = s.hubBroker.Close()
	}
	s.grpcServer.GracefulStop()
}

// SetWatcherContext configures K8s watcher context injection for all prompts.
func (s *Server) SetWatcherContext(fn func() string) {
	s.handler.SetWatcherContext(fn)
}

// SetWatcher configures full K8s watcher integration with context, status, and stats.
func (s *Server) SetWatcher(cfg WatcherConfig) {
	s.handler.SetWatcher(cfg)
}

// SetPrincipalSessionStores enables per-principal session storage for
// non-admin callers. See Handler.SetPrincipalSessionStores.
func (s *Server) SetPrincipalSessionStores(open PrincipalSessionStoreFactory) {
	s.handler.SetPrincipalSessionStores(open)
}

// SetPrincipalSessionStoreProbe tells the server how to find the stores
// earlier versions created. See Handler.SetPrincipalSessionStoreProbe.
func (s *Server) SetPrincipalSessionStoreProbe(exists PrincipalSessionStoreProbe) {
	s.handler.SetPrincipalSessionStoreProbe(exists)
}

// SetPluginManager configures plugin management for remote discovery and execution.
func (s *Server) SetPluginManager(pm *plugins.Manager) {
	s.handler.SetPluginManager(pm)
}

// SetPersonaLoader configures the persona loader for remote agent/skill discovery.
func (s *Server) SetPersonaLoader(pl *persona.Loader) {
	s.handler.SetPersonaLoader(pl)
}

// SetPersonaManager enables skill auto-activation on server-side prompts.
func (s *Server) SetPersonaManager(pm *persona.Manager) {
	s.handler.SetPersonaManager(pm)
}

// SetFallbackChain configures the provider fallback chain for automatic failover.
func (s *Server) SetFallbackChain(chain *fallback.Chain) {
	s.handler.SetFallbackChain(chain)
}

// SetMCPManager configures the MCP manager for tool interoperability.
func (s *Server) SetMCPManager(mgr *mcp.Manager) {
	s.handler.SetMCPManager(mgr)
}

// safeUint32 converts an int to uint32 with bounds checking to prevent overflow.
func safeUint32(v int) uint32 {
	if v < 0 {
		return 0
	}
	if v > int(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(v)
}

// envIntOrDefault reads an integer from an environment variable, returning the default on failure.
func envIntOrDefault(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return defaultVal
}

// plaintextListenerError is the error of serving without TLS under a
// post-quantum mode that forbids it, and nil when the listener has a
// certificate or the mode allows plaintext.
func plaintextListenerError(cfg Config, mode pqtls.Mode) error {
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		return nil
	}
	return pqtls.RefusePlaintext(mode, pqtls.Internal)
}
