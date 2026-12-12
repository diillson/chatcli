package v1alpha1

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// InstanceSpec defines the desired state of a ChatCLI deployment.
type InstanceSpec struct {
	// Replicas is the number of ChatCLI server pods.
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=0
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// Provider is the LLM provider (OPENAI, OPENAI_ASSISTANT, CLAUDEAI, BEDROCK, GOOGLEAI, XAI, ZAI, MINIMAX, MOONSHOT, STACKSPOT, OLLAMA, COPILOT, OPENROUTER, NVIDIA, DEVIN),
	// or the name of a provider plugin delivered through spec.plugins.
	// BEDROCK uses the AWS credentials chain (IAM role via IRSA, static keys in the Secret, or instance profile).
	Provider string `json:"provider"`

	// Model is the LLM model name.
	// +optional
	Model string `json:"model,omitempty"`

	// Image defines the container image for ChatCLI.
	// +optional
	Image ImageSpec `json:"image,omitempty"`

	// Server configures the gRPC server.
	// +optional
	Server ServerSpec `json:"server,omitempty"`

	// Watcher configures the Kubernetes resource watcher.
	// +optional
	Watcher *WatcherSpec `json:"watcher,omitempty"`

	// Resources defines resource requests/limits for the ChatCLI container.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// Persistence configures persistent storage for sessions.
	// +optional
	Persistence *PersistenceSpec `json:"persistence,omitempty"`

	// SecurityContext for the pod.
	// +optional
	SecurityContext *corev1.PodSecurityContext `json:"securityContext,omitempty"`

	// Fallback configures automatic provider failover.
	// When the primary provider fails (rate limit, timeout, server error),
	// the system tries the next provider in the chain automatically.
	// +optional
	Fallback *FallbackSpec `json:"fallback,omitempty"`

	// AIOps configures the autonomous incident management pipeline.
	// All fields are optional with sensible defaults.
	// +optional
	AIOps *AIOpsSpec `json:"aiops,omitempty"`

	// APIKeys references a Secret containing provider API keys and config.
	// Expected keys: OPENAI_API_KEY, ANTHROPIC_API_KEY, GOOGLEAI_API_KEY, XAI_API_KEY,
	// ZAI_API_KEY, MINIMAX_API_KEY, MINIMAX_API_COMPAT, MOONSHOT_API_KEY, GITHUB_COPILOT_TOKEN, OPENROUTER_API_KEY, NVIDIA_API_KEY.
	// For BEDROCK: AWS_ACCESS_KEY_ID + AWS_SECRET_ACCESS_KEY (+ optional AWS_SESSION_TOKEN),
	// or leave unset and use IRSA by annotating the pod's ServiceAccount with
	// eks.amazonaws.com/role-arn. Region is set via AWS_REGION or BEDROCK_REGION.
	// All providers used in the fallback chain must have their credentials in this Secret.
	// +optional
	APIKeys *SecretRefSpec `json:"apiKeys,omitempty"`

	// Agents configures agent/skill provisioning for the instance.
	// +optional
	Agents *AgentProvisionSpec `json:"agents,omitempty"`

	// Plugins configures plugin provisioning for the instance.
	// +optional
	Plugins *PluginProvisionSpec `json:"plugins,omitempty"`

	// Scheduling places the pod: node selector, tolerations, affinity,
	// image pull secrets, priority class and extra pod annotations.
	// +optional
	Scheduling *SchedulingSpec `json:"scheduling,omitempty"`

	// ServiceAccount customizes the ServiceAccount the operator manages
	// for this Instance, for example IRSA / Workload Identity annotations.
	// Annotations added out of band survive reconciliation.
	// +optional
	ServiceAccount *ServiceAccountSpec `json:"serviceAccount,omitempty"`

	// Features toggles the server's own capabilities that used to be
	// reachable only through extraEnv: memory, knowledge, budgets, the
	// conversation hub, a corporate CA bundle, encryption at rest, log
	// rotation and the HTTP-provider guard.
	// +optional
	Features *FeaturesSpec `json:"features,omitempty"`

	// Pipeline hosts the full ChatCLI turn engine in the server behind the
	// ChatTurn, RunCoder, RunAgent and tool RPCs (CHATCLI_SERVER_PIPELINE).
	// Off by default: the engine's workers run inside the pod and its turns
	// are serialized.
	// +optional
	Pipeline *PipelineSpec `json:"pipeline,omitempty"`

	// MCP configures MCP (Model Context Protocol) servers for the instance.
	// MCP servers expose external tools (filesystem, search, databases, etc.)
	// that the AI can invoke during conversations.
	// +optional
	MCP *MCPSpec `json:"mcp,omitempty"`

	// ExtraEnv allows passing arbitrary environment variables to the ChatCLI server pod.
	// Use this for security configuration (CHATCLI_RATE_LIMIT_RPS, CHATCLI_AGENT_SECURITY_MODE, etc.)
	// or any other CHATCLI_* env vars not covered by structured fields.
	// +optional
	ExtraEnv []corev1.EnvVar `json:"extraEnv,omitempty"`
}

// MCPSpec configures MCP server connections for the instance.
type MCPSpec struct {
	// Enabled activates MCP server connections.
	// +kubebuilder:default=false
	Enabled bool `json:"enabled"`

	// Servers is the list of MCP server configurations.
	// +optional
	Servers []MCPServerSpec `json:"servers,omitempty"`

	// ExistingConfigMap references an existing ConfigMap containing mcp_servers.json.
	// If set, Servers field is ignored and this ConfigMap is mounted instead.
	// +optional
	ExistingConfigMap string `json:"existingConfigMap,omitempty"`
}

// MCPServerSpec defines a single MCP server connection.
type MCPServerSpec struct {
	// Name is a unique identifier for this MCP server.
	Name string `json:"name"`

	// Transport is the communication protocol: "stdio" (local process) or "sse" (HTTP SSE).
	// +kubebuilder:validation:Enum=stdio;sse
	Transport string `json:"transport"`

	// Command is the executable to start (stdio transport only).
	// +optional
	Command string `json:"command,omitempty"`

	// Args are command-line arguments for the executable (stdio transport only).
	// +optional
	Args []string `json:"args,omitempty"`

	// Env are environment variables for the process (stdio transport only).
	// +optional
	Env map[string]string `json:"env,omitempty"`

	// URL is the SSE endpoint URL (sse transport only).
	// +optional
	URL string `json:"url,omitempty"`

	// Enabled controls whether this server is active.
	// +kubebuilder:default=true
	Enabled bool `json:"enabled"`

	// Overrides lists built-in plugin names that this MCP server replaces.
	// When the server is connected, these built-ins are hidden from the LLM prompt.
	// If the server disconnects, the built-ins are automatically restored (fallback).
	// Example: ["@webfetch", "@websearch"]
	// +optional
	Overrides []string `json:"overrides,omitempty"`
}

// ImageSpec defines the container image configuration.
type ImageSpec struct {
	// Repository is the container image repository.
	// +kubebuilder:default="ghcr.io/diillson/chatcli"
	Repository string `json:"repository,omitempty"`

	// Tag is the container image tag. When unset, the operator resolves it from the
	// CHATCLI_OPERATOR_APP_VERSION env var (set by the Helm chart to the chart's
	// appVersion), falling back to "latest". This lets a helm upgrade of the operator
	// also roll managed server pods without patching each Instance.
	// +optional
	Tag string `json:"tag,omitempty"`

	// PullPolicy defines the image pull policy.
	// +kubebuilder:default="IfNotPresent"
	PullPolicy corev1.PullPolicy `json:"pullPolicy,omitempty"`
}

// ServerSpec configures the gRPC server.
type ServerSpec struct {
	// Port is the gRPC server port.
	// +kubebuilder:default=50051
	Port int32 `json:"port,omitempty"`

	// MetricsPort is the HTTP port of the server's Prometheus metrics
	// (/metrics) and health (/healthz) endpoints. The operator always
	// enables it: the pod's startup, readiness and liveness probes use
	// /healthz on this port, so 0 (or unset) means the default 9090, not
	// disabled.
	// +kubebuilder:default=9090
	// +optional
	MetricsPort int32 `json:"metricsPort,omitempty"`

	// TLS configures TLS for the gRPC server.
	// +optional
	TLS *TLSSpec `json:"tls,omitempty"`

	// Token references a Secret containing the auth token.
	// Maps to CHATCLI_SERVER_TOKEN env var.
	//
	// REQUIRED unless another credential is configured (security.jwtSecretRef,
	// security.jwtPublicKeyRef, tls.clientCASecretName with TLS enabled, or
	// the matching extraEnv variable) or the server binds loopback: a
	// listener on a reachable address with no credential
	// admits every caller as an administrator, so the server refuses to
	// start in that shape and the operator will not provision the
	// Deployment — it raises the AuthenticationConfigured condition on the
	// Instance instead.
	// +optional
	Token *SecretKeyRefSpec `json:"token,omitempty"`

	// Security configures server security parameters.
	// +optional
	Security *ServerSecuritySpec `json:"security,omitempty"`
}

// ServerSecuritySpec defines security settings for the gRPC server.
type ServerSecuritySpec struct {
	// JWTSecretRef references a Secret key containing the JWT signing secret.
	// Maps to CHATCLI_JWT_SECRET env var. Tokens signed with it must carry
	// an exp claim; one without an expiry is rejected.
	//
	// A credential (this, jwtPublicKeyRef, spec.server.token or a client CA)
	// is required unless the server binds loopback.
	// +optional
	JWTSecretRef *SecretKeyRefSpec `json:"jwtSecretRef,omitempty"`

	// JWTAlgorithm is the algorithm of the tokens the operator mints from
	// jwtSecretRef: HS256 (the default) or HS512, HMAC with SHA-512. The
	// server accepts both under the same secret from the release that
	// introduced HS512; keep HS256 while the Instance runs an older image.
	// +kubebuilder:validation:Enum=HS256;HS512
	// +optional
	JWTAlgorithm string `json:"jwtAlgorithm,omitempty"`

	// JWTPublicKeyRef references a Secret key containing the public keys
	// (PEM) the server verifies tokens with: RSA keys for RS256, ML-DSA-87
	// keys (post-quantum, FIPS 204) for ML-DSA-87, or both in one value
	// while moving from one issuer to the other. Maps to
	// CHATCLI_JWT_PUBLIC_KEY. With only this configured the operator cannot
	// sign its own tokens: set operatorTokenRef so it can authenticate.
	// +optional
	JWTPublicKeyRef *SecretKeyRefSpec `json:"jwtPublicKeyRef,omitempty"`

	// JWTIssuer, when set, is the iss claim the server requires. Maps to
	// CHATCLI_JWT_ISSUER; the operator stamps it on the tokens it mints.
	// +optional
	JWTIssuer string `json:"jwtIssuer,omitempty"`

	// JWTAudience, when set, is the aud claim the server requires. Maps to
	// CHATCLI_JWT_AUDIENCE; the operator stamps it on the tokens it mints.
	// +optional
	JWTAudience string `json:"jwtAudience,omitempty"`

	// OperatorTokenRef references a Secret key holding the credential the
	// operator presents to this server: a JWT issued out of band, or the
	// shared token. Without it the operator uses spec.server.token, or
	// mints its own HS256 tokens from jwtSecretRef.
	// +optional
	OperatorTokenRef *SecretKeyRefSpec `json:"operatorTokenRef,omitempty"`

	// MTLSRole is the role granted to callers identified by their client
	// certificate alone (no bearer token). Maps to CHATCLI_MTLS_ROLE.
	// Default on the server: user.
	// +kubebuilder:validation:Enum=viewer;readonly;user;operator;admin
	// +optional
	MTLSRole string `json:"mtlsRole,omitempty"`

	// TLSPostQuantum is the post-quantum key exchange policy of the
	// server's TLS connections. Maps to CHATCLI_TLS_PQ. prefer (the server
	// default) negotiates a hybrid ML-KEM group with every peer that has
	// one; require refuses a classical key exchange on connections between
	// ChatCLI components (clients, this operator); cnsa accepts only
	// ML-KEM-1024 (SecP384r1MLKEM1024) on them; require-all and cnsa-all
	// also refuse a classical key exchange on the server's outbound
	// connections, such as to LLM providers. A TLS-terminating proxy in
	// front of the server must support the groups a strict mode demands,
	// and the server itself must have TLS enabled: under a strict mode it
	// refuses to start as a plaintext listener.
	// +kubebuilder:validation:Enum=prefer;require;require-all;cnsa;cnsa-all
	// +optional
	TLSPostQuantum string `json:"tlsPostQuantum,omitempty"`

	// OperatorClientCertSecretName names a TLS Secret (tls.crt, tls.key)
	// the operator presents as its client certificate when dialing this
	// Instance. With tls.clientCASecretName on the server side this is the
	// operator's credential: no bearer token is needed and the server names
	// the caller after the certificate with mtlsRole.
	// +optional
	OperatorClientCertSecretName string `json:"operatorClientCertSecretName,omitempty"`

	// RateLimitRPS is the per-client rate limit in requests per second.
	// Maps to CHATCLI_RATE_LIMIT_RPS env var. Default: 10.
	// +optional
	RateLimitRPS *int32 `json:"rateLimitRps,omitempty"`

	// RateLimitBurst is the maximum burst size for rate limiting.
	// Maps to CHATCLI_RATE_LIMIT_BURST env var. Default: 20.
	// +optional
	RateLimitBurst *int32 `json:"rateLimitBurst,omitempty"`

	// MaxRecvMsgSize is the maximum message size in bytes the server can receive.
	// Maps to CHATCLI_MAX_RECV_MSG_SIZE env var. Default: 52428800 (50MB).
	// +optional
	MaxRecvMsgSize *int32 `json:"maxRecvMsgSize,omitempty"`

	// MaxSendMsgSize is the maximum message size in bytes the server can send.
	// Maps to CHATCLI_MAX_SEND_MSG_SIZE env var. Default: 52428800 (50MB).
	// +optional
	MaxSendMsgSize *int32 `json:"maxSendMsgSize,omitempty"`

	// MaxConcurrentStreams limits simultaneous gRPC streams per connection.
	// Maps to CHATCLI_MAX_CONCURRENT_STREAMS env var. Default: 100.
	// +optional
	MaxConcurrentStreams *int32 `json:"maxConcurrentStreams,omitempty"`

	// BindAddress is the address to bind the server to.
	// Maps to CHATCLI_BIND_ADDRESS env var.
	//
	// Unset inside a cluster means every interface ("0.0.0.0"), which is
	// what makes Service routing and health checks work — it is NOT
	// loopback. Set it to "127.0.0.1" for an instance that should only be
	// reachable inside its own pod; any other value requires a credential
	// (see Token and JWTSecretRef).
	// +optional
	BindAddress string `json:"bindAddress,omitempty"`

	// AuditLogPath is the file path for structured audit logs (JSON lines).
	// Maps to CHATCLI_AUDIT_LOG_PATH env var.
	// +optional
	AuditLogPath string `json:"auditLogPath,omitempty"`

	// Debug enables verbose logging including stack traces on errors.
	// Maps to CHATCLI_DEBUG env var.
	// +optional
	Debug bool `json:"debug,omitempty"`

	// EnableReflection enables gRPC server reflection.
	// Maps to CHATCLI_GRPC_REFLECTION=true.
	// +optional
	EnableReflection bool `json:"enableReflection,omitempty"`
}

// SchedulingSpec places the Instance pod.
type SchedulingSpec struct {
	// NodeSelector constrains the pod to nodes with these labels.
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
	// Tolerations lets the pod schedule onto tainted nodes.
	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`
	// Affinity is the pod's scheduling affinity.
	// +optional
	Affinity *corev1.Affinity `json:"affinity,omitempty"`
	// ImagePullSecrets authenticate the image pull.
	// +optional
	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`
	// PriorityClassName sets the pod priority class.
	// +optional
	PriorityClassName string `json:"priorityClassName,omitempty"`
	// PodAnnotations are added to the pod template (service mesh, IAM,
	// observability hints). The operator's own rollout hashes win on a key clash.
	// +optional
	PodAnnotations map[string]string `json:"podAnnotations,omitempty"`
}

// ServiceAccountSpec customizes the managed ServiceAccount.
type ServiceAccountSpec struct {
	// Annotations are set on the ServiceAccount, for example
	// eks.amazonaws.com/role-arn for IRSA or
	// iam.gke.io/gcp-service-account for Workload Identity. Keys added by
	// other tools are kept.
	// +optional
	Annotations map[string]string `json:"annotations,omitempty"`
}

// FeaturesSpec toggles server capabilities.
type FeaturesSpec struct {
	// Memory controls long-term memory (CHATCLI_MEMORY_ENABLED,
	// CHATCLI_MEMORY_MODE).
	// +optional
	Memory *MemoryFeatureSpec `json:"memory,omitempty"`
	// Knowledge enables the knowledge base for chat turns
	// (CHATCLI_CHAT_KNOWLEDGE). Nil keeps the server default.
	// +optional
	Knowledge *bool `json:"knowledge,omitempty"`
	// Budget bounds spend (CHATCLI_SESSION_BUDGET_USD,
	// CHATCLI_DAILY_BUDGET_USD, CHATCLI_BUDGET_HARD_STOP). It is enforced
	// on the pipeline RPCs, which run turns through the ChatCLI engine
	// (ChatTurn, RunCoder, RunAgent). SendPrompt, StreamPrompt,
	// InteractiveSession and the AIOps calls (AnalyzeIssue, AgenticStep)
	// are plain model calls and are not metered against it.
	// +optional
	Budget *BudgetSpec `json:"budget,omitempty"`
	// Hub enables the cross-channel conversation hub (CHATCLI_HUB_ENABLED).
	// Nil keeps the server default.
	// +optional
	Hub *bool `json:"hub,omitempty"`
	// CABundleSecretName names a Secret whose ca.crt is the corporate CA
	// bundle every outbound TLS connection trusts (mounted at
	// /etc/chatcli/ca, CHATCLI_CA_BUNDLE).
	// +optional
	CABundleSecretName string `json:"caBundleSecretName,omitempty"`
	// AllowHTTPProviders lets caller-supplied provider endpoints use plain
	// HTTP (CHATCLI_ALLOW_HTTP_PROVIDERS). Off keeps the TLS-only posture.
	// +optional
	AllowHTTPProviders bool `json:"allowHTTPProviders,omitempty"`
	// EncryptionKeyRef references the Secret key holding the at-rest
	// encryption key for the server's stores (CHATCLI_ENCRYPTION_KEY).
	// +optional
	EncryptionKeyRef *SecretKeyRefSpec `json:"encryptionKeyRef,omitempty"`
	// EncryptionAtRest turns on the operator-managed encryption-at-rest
	// key when EncryptionKeyRef is not set. Default true: the operator
	// creates the Secret <instance>-atrest-key (a random key under
	// encryption-key, kept when the Instance is deleted, never overwritten) and points
	// the server at it (CHATCLI_ENCRYPTION_KEY_SECRET). false disables the
	// operator-managed key; the stores stay in plaintext unless a key comes
	// from EncryptionKeyRef or spec.extraEnv.
	// +optional
	EncryptionAtRest *bool `json:"encryptionAtRest,omitempty"`
	// LogRotation configures the server log file rotation.
	// +optional
	LogRotation *LogRotationSpec `json:"logRotation,omitempty"`
}

// MemoryFeatureSpec controls long-term memory.
type MemoryFeatureSpec struct {
	// Enabled turns memory on or off (CHATCLI_MEMORY_ENABLED).
	Enabled bool `json:"enabled,omitempty"`
	// Mode selects how memory reaches the prompt (CHATCLI_MEMORY_MODE):
	// index, pull, or off.
	// +kubebuilder:validation:Enum=index;pull;off
	// +optional
	Mode string `json:"mode,omitempty"`
	// Vault keeps the Obsidian-style vault of the memory graph — one
	// Markdown note per fact, topic, project, episode, journal note,
	// context document… linked with [[wikilinks]] — in sync next to the
	// memory directory (CHATCLI_MEMORY_VAULT). The vault is plaintext even
	// with encryption at rest; unset keeps the server default (on).
	// +optional
	Vault *bool `json:"vault,omitempty"`
}

// BudgetSpec bounds spend.
type BudgetSpec struct {
	// SessionUSD is the per-session budget (CHATCLI_SESSION_BUDGET_USD).
	// +optional
	SessionUSD string `json:"sessionUSD,omitempty"`
	// DailyUSD is the calendar-day budget (CHATCLI_DAILY_BUDGET_USD).
	// +optional
	DailyUSD string `json:"dailyUSD,omitempty"`
	// HardStop refuses turns once a budget is exceeded
	// (CHATCLI_BUDGET_HARD_STOP).
	// +optional
	HardStop bool `json:"hardStop,omitempty"`
}

// LogRotationSpec configures log file rotation.
type LogRotationSpec struct {
	// MaxSizeMB rotates the log file past this size (CHATCLI_LOG_MAX_SIZE_MB).
	// +optional
	MaxSizeMB int32 `json:"maxSizeMB,omitempty"`
	// MaxBackups keeps at most this many rotated files (CHATCLI_LOG_MAX_BACKUPS).
	// +optional
	MaxBackups int32 `json:"maxBackups,omitempty"`
	// MaxAgeDays removes rotated files older than this (CHATCLI_LOG_MAX_AGE_DAYS).
	// +optional
	MaxAgeDays int32 `json:"maxAgeDays,omitempty"`
	// Compress gzips rotated files (CHATCLI_LOG_COMPRESS).
	// +optional
	Compress bool `json:"compress,omitempty"`
}

// PipelineSpec toggles the server-hosted turn engine.
type PipelineSpec struct {
	// Enabled serves the pipeline RPCs.
	Enabled bool `json:"enabled,omitempty"`
}

// TLSSpec configures TLS.
type TLSSpec struct {
	// Enabled enables TLS.
	Enabled bool `json:"enabled,omitempty"`

	// SecretName is the name of the Secret containing tls.crt and tls.key.
	// Required when Enabled is true: without it the server has no
	// certificate to load, so the operator does not provision the
	// Deployment and reports TLSConfigured=False (SecretNameMissing).
	// If the Secret also contains a ca.crt key, the operator will use it as
	// the trust root when dialing the gRPC server — required for self-signed
	// certificates, otherwise the connection fails with
	// "certificate signed by unknown authority".
	SecretName string `json:"secretName,omitempty"`

	// ClientCASecretName names a Secret whose ca.crt is the CA bundle client
	// certificates are verified against (mutual TLS). Mounted at
	// /etc/chatcli/client-ca and passed as --tls-client-ca; the server then
	// requires a client certificate on every connection and names the
	// caller after it (see security.mtlsRole). Counts as a credential for
	// the reachable-bind check. Requires Enabled and SecretName.
	// +optional
	ClientCASecretName string `json:"clientCASecretName,omitempty"`
}

// SecretKeyRefSpec references a specific key in a Secret.
type SecretKeyRefSpec struct {
	// Name is the Secret name.
	Name string `json:"name"`
	// Key is the key within the Secret.
	Key string `json:"key"`
}

// SecretRefSpec references a Secret by name.
type SecretRefSpec struct {
	// Name is the Secret name.
	Name string `json:"name"`
}

// WatcherSpec configures the Kubernetes resource watcher.
type WatcherSpec struct {
	// Enabled activates the watcher.
	Enabled bool `json:"enabled,omitempty"`

	// Deployment is the target deployment to watch (legacy single-target mode).
	// +optional
	Deployment string `json:"deployment,omitempty"`

	// Namespace is the namespace of the target deployment (legacy single-target mode).
	// +optional
	Namespace string `json:"namespace,omitempty"`

	// Targets defines multiple deployments to watch simultaneously.
	// When set, Deployment and Namespace fields are ignored.
	// +optional
	Targets []WatchTargetSpec `json:"targets,omitempty"`

	// Interval is the collection interval (e.g., "30s", "1m").
	// +kubebuilder:default="30s"
	Interval string `json:"interval,omitempty"`

	// Window is the observation window (e.g., "2h", "30m").
	// +kubebuilder:default="2h"
	Window string `json:"window,omitempty"`

	// MaxLogLines is the maximum number of log lines to collect per pod.
	// +kubebuilder:default=100
	MaxLogLines int32 `json:"maxLogLines,omitempty"`

	// MaxContextChars is the maximum characters for LLM context budget.
	// +kubebuilder:default=32000
	MaxContextChars int32 `json:"maxContextChars,omitempty"`
}

// WatchTargetSpec defines a single resource target for multi-target watching.
type WatchTargetSpec struct {
	// Name is the resource name to monitor (e.g., "api-gateway", "postgres", "fluentd").
	// +optional
	Name string `json:"name,omitempty"`

	// Deployment is the resource name to monitor.
	// Deprecated: Use "name" instead. Kept for backward compatibility — if both are set, "name" takes precedence.
	// +optional
	Deployment string `json:"deployment,omitempty"`

	// Kind is the Kubernetes resource kind to monitor.
	// Supported values: Deployment, StatefulSet, DaemonSet, Job, CronJob.
	// Defaults to "Deployment" when omitted for backward compatibility.
	// +kubebuilder:validation:Enum=Deployment;StatefulSet;DaemonSet;Job;CronJob
	// +kubebuilder:default=Deployment
	// +optional
	Kind string `json:"kind,omitempty"`

	// Namespace is the namespace of the resource.
	Namespace string `json:"namespace"`

	// MetricsPort is the port where Prometheus metrics are exposed (0 = disabled).
	// +optional
	MetricsPort int32 `json:"metricsPort,omitempty"`

	// MetricsPath is the HTTP path for Prometheus metrics (default: "/metrics").
	// +optional
	MetricsPath string `json:"metricsPath,omitempty"`

	// MetricsFilter is a list of glob patterns to filter Prometheus metrics.
	// +optional
	MetricsFilter []string `json:"metricsFilter,omitempty"`
}

// ResourceName returns the effective resource name, preferring Name over deprecated Deployment.
func (w *WatchTargetSpec) ResourceName() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Deployment
}

// ResourceKind returns the effective resource kind, defaulting to "Deployment".
func (w *WatchTargetSpec) ResourceKind() string {
	if w.Kind != "" {
		return w.Kind
	}
	return "Deployment"
}

// AgentProvisionSpec configures agent/skill provisioning for the instance.
type AgentProvisionSpec struct {
	// ConfigMapRef references a ConfigMap containing agent .md files as keys.
	// +optional
	ConfigMapRef *string `json:"configMapRef,omitempty"`

	// SkillsConfigMapRef references a ConfigMap containing skill .md files.
	// +optional
	SkillsConfigMapRef *string `json:"skillsConfigMapRef,omitempty"`
}

// PluginProvisionSpec configures plugin provisioning for the instance.
type PluginProvisionSpec struct {
	// Image is an init container image containing tool plugin binaries in
	// /plugins/ and provider plugin binaries in /providers/, each with its
	// detached .sig.
	// +optional
	Image string `json:"image,omitempty"`

	// PVCName references a PVC with pre-installed plugin binaries.
	// +optional
	PVCName string `json:"pvcName,omitempty"`

	// TrustedKeysConfigMap names a ConfigMap of publisher public keys
	// (<name>.pub entries) mounted as the managed trusted-keys directory,
	// so signed plugins verify without unsigned mode.
	// +optional
	TrustedKeysConfigMap string `json:"trustedKeysConfigMap,omitempty"`
}

// FallbackSpec configures automatic provider failover.
// When the primary provider fails, the system automatically tries the next
// provider in the chain. Requires API keys for all providers in the Secret.
type FallbackSpec struct {
	// Enabled activates the fallback chain.
	Enabled bool `json:"enabled"`

	// Providers is an ordered list of fallback providers to try.
	// First entry is highest priority. When spec.provider is not in the
	// list, the operator puts it first (with spec.model), so the primary
	// provider is tried first and then these in order; when the list
	// already names it, the list order is used as given. The server builds
	// the chain only when at least two of its providers have credentials.
	Providers []FallbackProviderEntry `json:"providers"`

	// MaxRetries is the number of retries per provider before moving to next.
	// +kubebuilder:default=2
	// +kubebuilder:validation:Minimum=0
	// +optional
	MaxRetries int32 `json:"maxRetries,omitempty"`

	// CooldownBase is the initial cooldown duration after a provider fails (e.g., "30s").
	// Subsequent failures use exponential backoff up to CooldownMax.
	// +kubebuilder:default="30s"
	// +optional
	CooldownBase string `json:"cooldownBase,omitempty"`

	// CooldownMax is the maximum cooldown duration (e.g., "5m").
	// +kubebuilder:default="5m"
	// +optional
	CooldownMax string `json:"cooldownMax,omitempty"`
}

// FallbackProviderEntry defines a single provider in the fallback chain.
type FallbackProviderEntry struct {
	// Name is the provider name (OPENAI, OPENAI_ASSISTANT, CLAUDEAI, BEDROCK, GOOGLEAI, XAI, ZAI, MINIMAX, MOONSHOT, STACKSPOT, OLLAMA, COPILOT, OPENROUTER, NVIDIA, DEVIN),
	// or the name of a provider plugin delivered through spec.plugins.
	// +kubebuilder:validation:Pattern=`^[A-Z][A-Z0-9_]{1,31}$`
	Name string `json:"name"`

	// Model is the LLM model to use for this provider.
	// +optional
	Model string `json:"model,omitempty"`
}

// AIOpsSpec configures the autonomous incident management pipeline.
type AIOpsSpec struct {
	// MaxRemediationAttempts is the maximum number of remediation attempts before escalating to human.
	// Higher values give the AI more chances to try different strategies.
	// +kubebuilder:default=5
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +optional
	MaxRemediationAttempts int32 `json:"maxRemediationAttempts,omitempty"`

	// ResolutionCooldownMinutes is how long (in minutes) after an issue is resolved before
	// new anomalies for the same resource can create a new issue. Prevents stale re-triggers.
	// 0 turns the cooldown off. Left out, it defaults to 10.
	// +kubebuilder:default=10
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=120
	// +optional
	ResolutionCooldownMinutes int32 `json:"resolutionCooldownMinutes"`

	// DedupTTLMinutes is how long (in minutes) the bridge dedup cache retains alert hashes.
	// After this period, the same alert can create a new Anomaly CR.
	// Lowered from 60 to 30 in GAP-02 fix (chaos test report 2026-05-23): 60+ minutes
	// penalized legitimate resource recreation (GitOps re-deploys, rollbacks).
	// Re-creation is now also handled structurally via UID-aware hashing — TTL is
	// the secondary safety net for genuinely persisting issues.
	// +kubebuilder:default=30
	// +kubebuilder:validation:Minimum=5
	// +kubebuilder:validation:Maximum=1440
	// +optional
	DedupTTLMinutes int32 `json:"dedupTTLMinutes,omitempty"`

	// EnableAutoResolve enables automatic resolution of Escalated issues when the
	// watcher detects the resource has recovered (all pods healthy).
	// +kubebuilder:default=true
	// +optional
	EnableAutoResolve *bool `json:"enableAutoResolve,omitempty"`

	// AgenticMaxSteps is the maximum number of steps the AI can take in agentic
	// remediation mode before forced failure. Higher values give the AI more room
	// to investigate and try different approaches.
	// +kubebuilder:default=10
	// +kubebuilder:validation:Minimum=3
	// +kubebuilder:validation:Maximum=30
	// +optional
	AgenticMaxSteps int32 `json:"agenticMaxSteps,omitempty"`
}

// GetAgenticMaxSteps returns the configured max agentic steps or the default (10).
func (a *AIOpsSpec) GetAgenticMaxSteps() int32 {
	if a != nil && a.AgenticMaxSteps > 0 {
		return a.AgenticMaxSteps
	}
	return 10
}

// GetMaxRemediationAttempts returns the configured max attempts or the default (5).
func (a *AIOpsSpec) GetMaxRemediationAttempts() int32 {
	if a != nil && a.MaxRemediationAttempts > 0 {
		return a.MaxRemediationAttempts
	}
	return 5
}

// GetResolutionCooldown returns the configured cooldown, 0 when it is turned
// off, or the default (10 minutes) when there are no AIOps settings. The API
// server defaults a missing field to 10, so a stored 0 is an explicit 0.
func (a *AIOpsSpec) GetResolutionCooldown() time.Duration {
	if a == nil {
		return 10 * time.Minute
	}
	if a.ResolutionCooldownMinutes <= 0 {
		return 0
	}
	return time.Duration(a.ResolutionCooldownMinutes) * time.Minute
}

// GetDedupTTL returns the configured dedup TTL or the default (30 minutes).
func (a *AIOpsSpec) GetDedupTTL() time.Duration {
	if a != nil && a.DedupTTLMinutes > 0 {
		return time.Duration(a.DedupTTLMinutes) * time.Minute
	}
	return 30 * time.Minute
}

// IsAutoResolveEnabled returns whether auto-resolve is enabled (default: true).
func (a *AIOpsSpec) IsAutoResolveEnabled() bool {
	if a != nil && a.EnableAutoResolve != nil {
		return *a.EnableAutoResolve
	}
	return true
}

// PersistenceSpec configures persistent storage.
type PersistenceSpec struct {
	// Enabled activates persistent storage.
	Enabled bool `json:"enabled,omitempty"`

	// Size is the PVC size (e.g., "1Gi").
	// +kubebuilder:default="1Gi"
	Size string `json:"size,omitempty"`

	// StorageClassName is the storage class to use.
	// +optional
	StorageClassName *string `json:"storageClassName,omitempty"`
}

// InstanceStatus defines the observed state of Instance.
type InstanceStatus struct {
	// Ready indicates whether all replicas are available.
	Ready bool `json:"ready"`

	// Replicas is the total number of desired replicas.
	Replicas int32 `json:"replicas"`

	// ReadyReplicas is the number of ready replicas.
	ReadyReplicas int32 `json:"readyReplicas"`

	// Conditions represent the latest available observations of the instance state.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration tracks which generation was last reconciled.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// ServerVersion is the version the running server reported on the last
	// probe (GetServerInfo), empty until the operator reached it.
	// +optional
	ServerVersion string `json:"serverVersion,omitempty"`

	// ServerProbeTime is when the operator last recorded a probe of the
	// server; the ServerReachable condition carries the outcome. A ready
	// Instance is probed every five minutes; the time moves whenever the
	// outcome or version changes, and otherwise at most once per interval.
	// +optional
	ServerProbeTime *metav1.Time `json:"serverProbeTime,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=inst
// +kubebuilder:printcolumn:name="Ready",type="boolean",JSONPath=".status.ready"
// +kubebuilder:printcolumn:name="Replicas",type="integer",JSONPath=".status.replicas"
// +kubebuilder:printcolumn:name="Provider",type="string",JSONPath=".spec.provider"
// +kubebuilder:printcolumn:name="Version",type="string",JSONPath=".status.serverVersion"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// Instance is the Schema for the instances API.
type Instance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   InstanceSpec   `json:"spec,omitempty"`
	Status InstanceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// InstanceList contains a list of Instance.
type InstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Instance `json:"items"`
}
