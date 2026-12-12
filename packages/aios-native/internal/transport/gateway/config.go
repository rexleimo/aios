// Package gateway implements a pure-Go HTTP + SSE model-router gateway service.
// It supports OpenAI Chat Completions, OpenAI Responses, and Anthropic Messages
// endpoints with bidirectional protocol translation, streaming SSE with strict
// context cancellation, pre-commit upstream failover, and safe header redaction.
package gateway

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/intent"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/usage"
)

// RouteError represents a structured routing/validation error with HTTP status.
type RouteError struct {
	Code, Message string
	Status        int
}

func (e *RouteError) Error() string { return firstNonEmpty(e.Message, e.Code) }

// RouteRequest holds request-level routing selectors.
type RouteRequest struct {
	ClientID, Role, TaskType                 string
	ClientProtocol                           registry.Protocol
	RequestedModel, HeaderTarget, HeaderProv string
	Stream                                   bool
	intent                                   *intent.Result
}

// RouteCandidate is one concrete upstream target ready for execution.
type RouteCandidate struct {
	ModelID, UpstreamModel, ProviderID string
	Provider                           ProviderConfig
	Account                            AccountConfig
	Endpoint                           string
	ClientProtocol, TargetProtocol     registry.Protocol
	NeedsTranslation                   bool
	Reason                             string
	intent                             *intent.Result
	pricing                            *usage.Rates
	baselineModel                      string
	baselineRates                      *usage.Rates
}

// ModelEntry represents an item returned by GET /v1/models.
type ModelEntry struct {
	ID          string `json:"id"`
	Object      string `json:"object"`
	Created     int64  `json:"created"`
	OwnedBy     string `json:"owned_by"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
}

// HealthStatus reports gateway readiness counts.
type HealthStatus struct {
	LoadedRevision    string          `json:"loadedRevision,omitempty"`
	DefaultRouteReady bool            `json:"defaultRouteReady"`
	ClientRoutes      map[string]bool `json:"clientRoutes,omitempty"`
	OK                bool            `json:"ok"`
	Ready             bool            `json:"ready"`
	ConfiguredModels  int             `json:"configuredModels"`
	ReadyModels       int             `json:"readyModels"`
	Code              string          `json:"code,omitempty"`
}

const (
	defaultHost             = "127.0.0.1"
	defaultRequestTimeout   = 120 * time.Second
	defaultAnthropicVersion = "2023-06-01"
	maxRequestBodyBytes     = 16 << 20 // 16 MiB
	maxResponseBodyBytes    = 32 << 20 // 32 MiB
)

// Config configures the model-router HTTP/SSE gateway.
type Config struct {
	loadedRevision   string
	Host             string                    `json:"host,omitempty"`
	Port             int                       `json:"port,omitempty"`
	RequestTimeout   time.Duration             `json:"-"`
	RequestTimeoutMs int                       `json:"requestTimeoutMs,omitempty"`
	IntakeToken      string                    `json:"intakeToken,omitempty"`
	DefaultClient    string                    `json:"defaultClient,omitempty"`
	DefaultRole      string                    `json:"defaultRole,omitempty"`
	ActiveModel      string                    `json:"activeModel,omitempty"`
	TargetRefVersion int                       `json:"targetRefVersion,omitempty"`
	Masking          bool                      `json:"masking,omitempty"`
	Cooldown         time.Duration             `json:"-"`
	CooldownMs       int                       `json:"cooldownMs,omitempty"`
	Providers        map[string]ProviderConfig `json:"providers,omitempty"`
	Models           map[string]ModelConfig    `json:"models,omitempty"`
	RoutingGroups    map[string]GroupConfig    `json:"routingGroups,omitempty"`
	ClientDefaults   map[string]string         `json:"clientDefaults,omitempty"`
	RoleDefaults     map[string]RoleDefault    `json:"roleDefaults,omitempty"`
	RoutingRules     []RoutingRule             `json:"routingRules,omitempty"`
	ClientRoleMatrix *ClientRoleMatrix         `json:"clientRoleMatrix,omitempty"`
	IntentRouting    *intent.Config            `json:"intentRouting,omitempty"`

	// Runtime-only dependencies (not serialized).
	Env        map[string]string `json:"-"`
	HTTPClient *http.Client      `json:"-"`
	OnDecision func(Decision)    `json:"-"`
	Logger     *slog.Logger      `json:"-"`
}

// ProviderConfig describes an upstream model provider and its credentials.
type ProviderConfig struct {
	ID               string            `json:"id,omitempty"`
	Name             string            `json:"name,omitempty"`
	BaseURL          string            `json:"baseUrl,omitempty"`
	ProtocolBaseURLs map[string]string `json:"protocolBaseUrls,omitempty"`
	Protocols        []string          `json:"protocols,omitempty"`
	APIKey           string            `json:"apiKey,omitempty"`
	APIKeyEnv        string            `json:"apiKeyEnv,omitempty"`
	AuthMode         string            `json:"authMode,omitempty"`
	AuthHeader       string            `json:"authHeader,omitempty"`
	EndpointStyle    string            `json:"endpointStyle,omitempty"`
	Enabled          *bool             `json:"enabled,omitempty"`
	Models           []string          `json:"models,omitempty"`
	Accounts         []AccountConfig   `json:"accounts,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	AnthropicVersion string            `json:"anthropicVersion,omitempty"`
}

// AccountConfig defines an individual provider account for multi-account failover.
type AccountConfig struct {
	ID        string            `json:"id"`
	APIKey    string            `json:"apiKey,omitempty"`
	APIKeyEnv string            `json:"apiKeyEnv,omitempty"`
	BaseURL   string            `json:"baseUrl,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

// ModelConfig binds a logical model ID to a provider, protocol(s), and optional fallbacks.
type ModelConfig struct {
	Enabled       *bool        `json:"enabled,omitempty"`
	ID            string       `json:"id,omitempty"`
	Name          string       `json:"name,omitempty"`
	Label         string       `json:"label,omitempty"`
	Provider      string       `json:"provider"`
	UpstreamModel string       `json:"upstreamModel,omitempty"`
	Protocol      string       `json:"protocol,omitempty"`
	Protocols     []string     `json:"protocols,omitempty"`
	Fallbacks     []string     `json:"fallbacks,omitempty"`
	Cost          string       `json:"cost,omitempty"`
	Pricing       *usage.Rates `json:"pricingUsdPerMillion,omitempty"`
}

// GroupConfig matches the registry written by the Console and model-router CLI.
type GroupConfig struct {
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name,omitempty"`
	Routing string   `json:"routing,omitempty"`
	Members []string `json:"models"`
	Enabled *bool    `json:"enabled,omitempty"`
}

func (g GroupConfig) enabled() bool {
	return g.Enabled == nil || *g.Enabled
}

func (m ModelConfig) enabled() bool {
	return m.Enabled == nil || *m.Enabled
}

// RoleDefault maps a role name to a task type and optional preferred model.
type RoleDefault struct {
	TaskType       string   `json:"taskType,omitempty"`
	PreferredModel string   `json:"preferredModel,omitempty"`
	Fallback       []string `json:"fallback,omitempty"`
}

// RoutingRule maps a taskType to a primary model and fallback list.
type RoutingRule struct {
	TaskType string   `json:"taskType"`
	Primary  string   `json:"primary"`
	Fallback []string `json:"fallback,omitempty"`
}

// ClientRoleMatrix maps (client, role) pairs to model or group targets.
type ClientRoleMatrix struct {
	Default map[string]string            `json:"default,omitempty"`
	Clients map[string]map[string]string `json:"clients,omitempty"`
}

// Attempt records a single upstream execution attempt (never contains secrets).
type Attempt struct {
	ModelID    string `json:"modelId"`
	ProviderID string `json:"providerId"`
	AccountID  string `json:"accountId,omitempty"`
	Status     int    `json:"status"`
	Error      string `json:"error,omitempty"`
}

// Decision captures an auditable, secret-free per-request routing record.
type Decision struct {
	usage.Metrics
	usage.Estimate
	At               time.Time         `json:"at"`
	ClientID         string            `json:"clientId,omitempty"`
	Role             string            `json:"role,omitempty"`
	ModelID          string            `json:"modelId,omitempty"`
	UpstreamModel    string            `json:"upstreamModel,omitempty"`
	ProviderID       string            `json:"providerId,omitempty"`
	AccountID        string            `json:"accountId,omitempty"`
	ClientProtocol   registry.Protocol `json:"clientProtocol,omitempty"`
	TargetProtocol   registry.Protocol `json:"targetProtocol,omitempty"`
	NeedsTranslation bool              `json:"needsTranslation"`
	Status           int               `json:"status"`
	Error            string            `json:"error,omitempty"`
	Reason           string            `json:"reason,omitempty"`
	Intent           string            `json:"intent,omitempty"`
	ClassifierModel  string            `json:"classifierModel,omitempty"`
	Confidence       *float64          `json:"confidence,omitempty"`
	FailoverCount    int               `json:"failoverCount"`
	LatencyMs        int64             `json:"latencyMs"`
	Attempts         []Attempt         `json:"attempts,omitempty"`
}

// LoadConfigFile reads and parses a JSON gateway configuration file.
func LoadConfigFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read gateway config %q: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse gateway config %q: %w", path, err)
	}
	cfg.loadedRevision = fmt.Sprintf("%x", sha256.Sum256(data))
	return cfg.withDefaults(), nil
}

func (c Config) withDefaults() Config {
	out := c
	if strings.TrimSpace(out.Host) == "" {
		out.Host = defaultHost
	}
	if out.RequestTimeout <= 0 {
		out.RequestTimeout = defaultRequestTimeout
		if out.RequestTimeoutMs > 0 {
			out.RequestTimeout = time.Duration(out.RequestTimeoutMs) * time.Millisecond
		}
	}
	if out.Cooldown <= 0 && out.CooldownMs > 0 {
		out.Cooldown = time.Duration(out.CooldownMs) * time.Millisecond
	}
	if out.Providers == nil {
		out.Providers = map[string]ProviderConfig{}
	}
	if out.Models == nil {
		out.Models = map[string]ModelConfig{}
	}
	if out.RoutingGroups == nil {
		out.RoutingGroups = map[string]GroupConfig{}
	}
	if out.ClientDefaults == nil {
		out.ClientDefaults = map[string]string{}
	}
	if out.RoleDefaults == nil {
		out.RoleDefaults = map[string]RoleDefault{}
	}
	for pid, p := range out.Providers {
		for _, mid := range p.Models {
			if m, ok := out.Models[mid]; ok && strings.TrimSpace(m.Provider) == "" {
				m.Provider = pid
				out.Models[mid] = m
			}
		}
	}
	return out
}

func (c Config) envLookup(key string) string {
	key = strings.TrimPrefix(strings.TrimSpace(key), "env:")
	if key == "" {
		return ""
	}
	if c.Env != nil {
		return c.Env[key]
	}
	return os.Getenv(key)
}

func resolveHeaderMap(cfg Config, src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		if strings.HasPrefix(strings.TrimSpace(v), "env:") {
			if resolved := cfg.envLookup(v); resolved != "" {
				out[k] = resolved
			}
			continue
		}
		out[k] = v
	}
	return out
}

func (c Config) envMap() map[string]string {
	out := map[string]string{}
	if c.Env != nil {
		for k, v := range c.Env {
			out[k] = v
		}
		return out
	}
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

func (p ProviderConfig) resolvedAccounts(cfg Config) []AccountConfig {
	provHeaders := resolveHeaderMap(cfg, p.Headers)
	mergeHeaders := func(accH map[string]string) map[string]string {
		if len(provHeaders) == 0 && len(accH) == 0 {
			return nil
		}
		out := make(map[string]string, len(provHeaders)+len(accH))
		for k, v := range provHeaders {
			out[k] = v
		}
		for k, v := range resolveHeaderMap(cfg, accH) {
			out[k] = v
		}
		return out
	}
	if len(p.Accounts) > 0 {
		accounts := make([]AccountConfig, 0, len(p.Accounts))
		for i, acc := range p.Accounts {
			id := firstNonEmpty(acc.ID, fmt.Sprintf("account-%d", i+1))
			key := firstNonEmpty(acc.APIKey, cfg.envLookup(acc.APIKeyEnv), p.APIKey, cfg.envLookup(p.APIKeyEnv))
			accounts = append(accounts, AccountConfig{
				ID: id, APIKey: key, BaseURL: firstNonEmpty(acc.BaseURL, p.BaseURL), Headers: mergeHeaders(acc.Headers),
			})
		}
		return accounts
	}
	return []AccountConfig{{
		ID: "default", APIKey: firstNonEmpty(p.APIKey, cfg.envLookup(p.APIKeyEnv)), BaseURL: p.BaseURL, Headers: provHeaders,
	}}
}

func (p ProviderConfig) hasCredentials(cfg Config) bool {
	if p.Enabled != nil && !*p.Enabled {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(p.AuthMode), "none") {
		return true
	}
	if p.APIKey != "" || (p.APIKeyEnv != "" && cfg.envLookup(p.APIKeyEnv) != "") {
		return true
	}
	if len(p.Accounts) > 0 {
		for _, acc := range p.Accounts {
			if acc.APIKey != "" || (acc.APIKeyEnv != "" && cfg.envLookup(acc.APIKeyEnv) != "") {
				return true
			}
		}
		return false
	}
	if strings.EqualFold(strings.TrimSpace(p.AuthMode), "required") {
		return false
	}
	return p.APIKeyEnv == ""
}

func resolveEndpoint(p ProviderConfig, acc AccountConfig, proto registry.Protocol) string {
	base := ""
	if p.ProtocolBaseURLs != nil {
		base = strings.TrimSpace(p.ProtocolBaseURLs[string(proto)])
	}
	base = strings.TrimRight(firstNonEmpty(base, strings.TrimSpace(acc.BaseURL), strings.TrimSpace(p.BaseURL)), "/")
	if base == "" {
		return ""
	}
	relay := strings.EqualFold(strings.TrimSpace(p.EndpointStyle), "relay") && (p.ProtocolBaseURLs == nil || strings.TrimSpace(p.ProtocolBaseURLs[string(proto)]) == "")
	var suffix, relayPrefix string
	switch proto {
	case registry.Claude:
		suffix, relayPrefix = "/messages", "/claude"
	case registry.Responses:
		suffix, relayPrefix = "/responses", "/openai"
	default:
		suffix, relayPrefix = "/chat/completions", "/openai"
	}
	if strings.HasSuffix(base, suffix) {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + suffix
	}
	if relay && !strings.HasSuffix(base, relayPrefix) {
		return base + relayPrefix + "/v1" + suffix
	}
	return base + "/v1" + suffix
}
