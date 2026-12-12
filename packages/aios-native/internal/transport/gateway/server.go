package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/intent"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/usage"
)

var knownClientPrefixes = map[string]bool{
	"claude": true, "codex": true, "pi": true, "opencode": true, "zcode": true,
	"qoder": true, "gemini": true, "hermes": true, "grok": true, "workbuddy": true,
}

// Server implements the pure-Go model-router HTTP/SSE gateway.
type Server struct {
	cfg        Config
	router     *Router
	httpClient *http.Client
	health     *healthTracker
	intents    *intent.Engine
	logger     *slog.Logger
	mu         sync.RWMutex
	decisions  []Decision
}

// NewServer constructs a ready-to-serve gateway Server.
func NewServer(cfg Config) (*Server, error) {
	cfg = cfg.withDefaults()
	router, err := NewRouter(cfg)
	if err != nil {
		return nil, err
	}
	client := cfg.HTTPClient
	if client == nil {
		client = newDefaultHTTPClient()
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &Server{cfg: cfg, router: router, httpClient: client, health: newHealthTracker(cfg.Cooldown), intents: intent.New(cfg.IntentRouting), logger: logger}, nil
}

// Decisions returns a copy of recorded routing decisions (never includes secrets).
func (s *Server) Decisions() []Decision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Decision, len(s.decisions))
	copy(out, s.decisions)
	return out
}

func (s *Server) recordDecision(d Decision) {
	d.At, d.Error = time.Now().UTC(), RedactValue(d.Error)
	s.mu.Lock()
	s.decisions = append(s.decisions, d)
	s.mu.Unlock()
	if s.cfg.OnDecision != nil {
		s.cfg.OnDecision(d)
	}
}

// Handler returns the http.Handler serving all gateway endpoints.
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.serveHTTP) }

// Serve runs the HTTP server on ln until ctx is cancelled, then gracefully shuts down.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 30 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	path, pathClient, ok := stripClientPrefix(r.URL.Path)
	if !ok {
		writeJSON(w, http.StatusBadRequest, FormatProtocolError(registry.Chat, "INVALID_CLIENT_IDENTITY", "unknown gateway client prefix"))
		return
	}
	if path == "/health" {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, FormatProtocolError(registry.Chat, "METHOD_NOT_ALLOWED", "GET required"))
			return
		}
		writeJSON(w, http.StatusOK, s.router.Health())
		return
	}
	proto := protocolForPath(path)
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		writeJSON(w, http.StatusForbidden, FormatProtocolError(proto, "CROSS_ORIGIN_REJECTED", "cross-origin browser requests are rejected"))
		return
	}
	if s.cfg.IntakeToken != "" && r.Header.Get("X-Gateway-Token") != s.cfg.IntakeToken {
		writeJSON(w, http.StatusUnauthorized, FormatProtocolError(proto, "INTAKE_TOKEN_REQUIRED", "valid X-Gateway-Token header required"))
		return
	}
	if path == "/v1/models" || strings.HasPrefix(path, "/v1/models/") {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, FormatProtocolError(registry.Chat, "METHOD_NOT_ALLOWED", "GET required"))
			return
		}
		s.handleModels(w, r, path, pathClient)
		return
	}
	if path != "/v1/chat/completions" && path != "/v1/responses" && path != "/v1/messages" {
		writeJSON(w, http.StatusNotFound, FormatProtocolError(registry.Chat, "NOT_FOUND", "endpoint not found"))
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, FormatProtocolError(proto, "METHOD_NOT_ALLOWED", "POST required"))
		return
	}
	s.handleInference(w, r, proto, pathClient)
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request, path, pathClient string) {
	models := s.router.ListModels()
	if strings.HasPrefix(path, "/v1/models/") {
		modelID := strings.TrimPrefix(path, "/v1/models/")
		if !strings.HasPrefix(modelID, "aios/") {
			if decoded, err := url.PathUnescape(modelID); err == nil {
				modelID = decoded
			}
		}
		for _, m := range models {
			if m.ID == modelID {
				writeJSON(w, http.StatusOK, m)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, FormatProtocolError(registry.Chat, "UNKNOWN_TARGET", "model not found"))
		return
	}
	clientID := firstNonEmpty(pathClient, r.Header.Get("X-AIOS-Client"), r.Header.Get("X-Gateway-Client"), s.cfg.DefaultClient)
	if strings.EqualFold(clientID, "claude") || r.Header.Get("Anthropic-Version") != "" {
		firstID, lastID := "", ""
		if len(models) > 0 {
			firstID, lastID = models[0].ID, models[len(models)-1].ID
		}
		writeJSON(w, http.StatusOK, M{"data": models, "has_more": false, "first_id": firstID, "last_id": lastID})
		return
	}
	writeJSON(w, http.StatusOK, M{"object": "list", "data": models})
}

func (s *Server) handleInference(w http.ResponseWriter, r *http.Request, proto registry.Protocol, pathClient string) {
	started := time.Now()
	clientID := strings.ToLower(strings.TrimSpace(firstNonEmpty(pathClient, r.Header.Get("X-AIOS-Client"), r.Header.Get("X-Gateway-Client"), s.cfg.DefaultClient)))
	role := strings.ToLower(strings.TrimSpace(firstNonEmpty(r.Header.Get("X-AIOS-Role"), r.Header.Get("X-Gateway-Role"), s.cfg.DefaultRole)))
	taskType := strings.ToLower(strings.TrimSpace(firstNonEmpty(r.Header.Get("X-AIOS-Task-Type"), r.Header.Get("X-Gateway-Task-Type"))))

	reqCtx := r.Context()
	if s.cfg.RequestTimeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(reqCtx, s.cfg.RequestTimeout)
		defer cancel()
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil {
		s.failInference(w, proto, started, clientID, role, nil, &RouteError{Code: "INVALID_REQUEST_BODY", Message: "failed reading request body", Status: http.StatusBadRequest})
		return
	}
	if len(rawBody) > maxRequestBodyBytes {
		s.failInference(w, proto, started, clientID, role, nil, &RouteError{Code: "REQUEST_TOO_LARGE", Message: "request body exceeds maximum size", Status: http.StatusRequestEntityTooLarge})
		return
	}
	var parsed M
	if err := json.Unmarshal(rawBody, &parsed); err != nil || parsed == nil {
		s.failInference(w, proto, started, clientID, role, nil, &RouteError{Code: "INVALID_REQUEST_BODY", Message: "request body must be a JSON object", Status: http.StatusBadRequest})
		return
	}
	if re := validateProtocolBody(parsed, proto); re != nil {
		s.failInference(w, proto, started, clientID, role, nil, re)
		return
	}
	stream := asBool(parsed["stream"])
	var maskStore *MaskStore
	if s.cfg.Masking {
		maskStore = NewMaskStore()
	}
	route := RouteRequest{
		ClientID: clientID, Role: role, TaskType: taskType, ClientProtocol: proto, RequestedModel: asString(parsed["model"]),
		HeaderTarget: firstNonEmpty(r.Header.Get("X-Gateway-Target"), r.Header.Get("X-AIOS-Target"), r.Header.Get("X-Gateway-Model")),
		HeaderProv:   r.Header.Get("X-Gateway-Provider"), Stream: stream,
	}
	var classification usage.Classification
	if route.allowsIntent() {
		session := firstNonEmpty(r.Header.Get("X-Gateway-Session"), r.Header.Get("X-AIOS-Session"))
		route.intent = s.intents.Select(reqCtx, intent.Request{Protocol: proto, Client: clientID, Session: session, Body: parsed},
			func(ctx context.Context, model, prompt string) (string, error) {
				return s.classifyIntent(ctx, model, prompt, maskStore, &classification)
			})
	}
	candidates, err := s.router.Resolve(reqCtx, route)
	if err != nil {
		s.failInference(w, proto, started, clientID, role, nil, toRouteError(err))
		return
	}
	s.logger.Debug("gateway forwarding request", "path", r.URL.Path, "protocol", proto, "candidates", len(candidates), "headers", RedactHeaders(r.Header))
	result, err := executeWithFailover(reqCtx, s.httpClient, s.health, candidates, parsed, r.Header, stream, s.cfg.Masking, maskStore)
	if err != nil {
		s.failInference(w, proto, started, clientID, role, &candidates[0], toRouteError(err))
		return
	}
	s.writeUpstreamResult(reqCtx, w, started, clientID, role, proto, result, classification)
}

func (s *Server) writeUpstreamResult(ctx context.Context, w http.ResponseWriter, started time.Time, clientID, role string, proto registry.Protocol, result *upstreamResult, classification usage.Classification) {
	cand := result.Candidate
	base := Decision{
		ClientID: clientID, Role: role, ModelID: cand.ModelID, UpstreamModel: cand.UpstreamModel,
		ProviderID: cand.ProviderID, AccountID: cand.Account.ID, ClientProtocol: cand.ClientProtocol,
		TargetProtocol: cand.TargetProtocol, NeedsTranslation: cand.NeedsTranslation, Status: result.Status,
		Reason: cand.Reason, FailoverCount: max(0, len(result.Attempts)-1), Attempts: result.Attempts,
	}
	if selected := cand.intent; selected != nil {
		base.Intent, base.ClassifierModel = selected.ID, selected.ClassifierModel
		if selected.Confidence != nil {
			confidence := *selected.Confidence
			base.Confidence = &confidence
		}
	}
	record := func(status int, errCode string) {
		base.Status, base.Error, base.LatencyMs = status, errCode, time.Since(started).Milliseconds()
		if status >= 200 && status < 300 && errCode == "" {
			if base.FailoverCount > 0 {
				cand.baselineModel = ""
			}
			base.Estimate = cand.pricing.Estimate(base.Usage, classification, cand.baselineModel, cand.baselineRates)
		}
		s.recordDecision(base)
	}
	observer := usage.Observer{Metrics: &base.Metrics, Started: started, Protocol: cand.TargetProtocol}
	if result.IsStream {
		errCode, status := "", result.Status
		if streamErr := streamResponse(ctx, w, result.StreamBody, cand.TargetProtocol, cand.ClientProtocol, cand.ModelID, result.MaskStore, &observer); streamErr != nil {
			if errors.Is(streamErr, context.Canceled) {
				status, errCode = 499, "CLIENT_CANCELLED"
			} else if errors.Is(streamErr, context.DeadlineExceeded) {
				status, errCode = http.StatusGatewayTimeout, "GATEWAY_TIMEOUT"
			} else {
				errCode = RedactValue(streamErr.Error())
			}
		}
		record(status, errCode)
		return
	}
	if result.Status < 200 || result.Status >= 300 {
		record(result.Status, "upstream-error")
		if cand.NeedsTranslation {
			msg := UnmaskText(extractUpstreamErrorMessage(result.BodyBytes), result.MaskStore)
			writeJSON(w, result.Status, FormatProtocolError(cand.ClientProtocol, "UPSTREAM_ERROR", RedactValue(msg)))
			return
		}
		w.Header().Set("Content-Type", result.ContentType)
		w.WriteHeader(result.Status)
		_, _ = w.Write(result.BodyBytes)
		return
	}
	observer.Observe(result.BodyBytes, false)
	if cand.NeedsTranslation {
		var upstreamJSON M
		if err := json.Unmarshal(result.BodyBytes, &upstreamJSON); err != nil {
			s.failInference(w, proto, started, clientID, role, &cand, &RouteError{Code: "INVALID_UPSTREAM_RESPONSE", Message: "upstream returned invalid JSON", Status: http.StatusBadGateway})
			return
		}
		translated, err := TranslateResponse(upstreamJSON, cand.TargetProtocol, cand.ClientProtocol, cand.ModelID)
		if err != nil {
			s.failInference(w, proto, started, clientID, role, &cand, toRouteError(err))
			return
		}
		if unmasked, ok := UnmaskAny(translated, result.MaskStore).(M); ok {
			translated = unmasked
		}
		record(result.Status, "")
		writeJSON(w, result.Status, translated)
		return
	}
	bodyOut := result.BodyBytes
	if result.MaskStore != nil && result.MaskStore.Len() > 0 {
		bodyOut = []byte(UnmaskText(string(bodyOut), result.MaskStore))
	}
	record(result.Status, "")
	w.Header().Set("Content-Type", result.ContentType)
	w.WriteHeader(result.Status)
	_, _ = w.Write(bodyOut)
}

func (s *Server) failInference(w http.ResponseWriter, proto registry.Protocol, started time.Time, clientID, role string, cand *RouteCandidate, re *RouteError) {
	d := Decision{ClientID: clientID, Role: role, ClientProtocol: proto, Status: re.Status, Error: re.Code, LatencyMs: time.Since(started).Milliseconds()}
	if cand != nil {
		d.ModelID, d.UpstreamModel, d.ProviderID, d.AccountID = cand.ModelID, cand.UpstreamModel, cand.ProviderID, cand.Account.ID
		d.TargetProtocol, d.NeedsTranslation, d.Reason = cand.TargetProtocol, cand.NeedsTranslation, cand.Reason
	}
	s.recordDecision(d)
	writeJSON(w, re.Status, FormatProtocolError(proto, re.Code, RedactValue(re.Message)))
}

// RunCLI parses CLI flags and runs the gateway HTTP/SSE server until ctx is cancelled.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	fs.SetOutput(stderr)
	defaultPortVal := 0
	if p, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AIOS_GATEWAY_PORT"))); err == nil && p >= 0 {
		defaultPortVal = p
	}
	host := fs.String("host", firstNonEmpty(os.Getenv("AIOS_GATEWAY_HOST"), defaultHost), "bind host address")
	port := fs.Int("port", defaultPortVal, "bind port (0 for ephemeral)")
	configPath := fs.String("config", strings.TrimSpace(os.Getenv("AIOS_GATEWAY_CONFIG")), "path to gateway JSON config file")
	stateDir := fs.String("state-dir", strings.TrimSpace(os.Getenv("AIOS_GATEWAY_STATE_DIR")), "directory for gateway state and decisions.jsonl")
	help := fs.Bool("help", false, "show gateway help and exit")
	shortHelp := fs.Bool("h", false, "show gateway help and exit")
	fs.Usage = func() { printGatewayHelp(stdout) }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printGatewayHelp(stdout)
			return nil
		}
		return err
	}
	if *help || *shortHelp {
		printGatewayHelp(stdout)
		return nil
	}
	var cfg Config
	if *configPath != "" {
		loaded, err := LoadConfigFile(*configPath)
		if err != nil {
			return err
		}
		cfg = loaded
	}
	if *host != "" {
		cfg.Host = *host
	}
	if *port != 0 || cfg.Port == 0 {
		cfg.Port = *port
	}
	if dir := strings.TrimSpace(*stateDir); dir != "" {
		cfg.OnDecision = decisionFileWriter(dir)
	}
	cfg.Logger = slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srv, err := NewServer(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.withDefaults().Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return fmt.Errorf("gateway listen: %w", err)
	}
	defer ln.Close()
	actualPort := cfg.Port
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		actualPort = tcpAddr.Port
	}
	_ = json.NewEncoder(stdout).Encode(M{"event": "gateway-listening", "addr": ln.Addr().String(), "host": cfg.withDefaults().Host, "port": actualPort})
	return srv.Serve(ctx, ln)
}

func printGatewayHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: aios-native gateway [flags]\n\nPure-Go HTTP + SSE model-router gateway service.\nEndpoints: GET /health, GET /v1/models, POST /v1/chat/completions, POST /v1/responses, POST /v1/messages\n\nFlags:\n  --host <addr>       Bind host address (default 127.0.0.1)\n  --port <num>        Bind port, 0 for ephemeral (default 0)\n  --config <path>     Path to gateway JSON configuration file\n  --state-dir <path>  State directory for decisions.jsonl\n  -h, --help          Show this help text and exit 0\n")
}

func stripClientPrefix(path string) (string, string, bool) {
	if !strings.HasPrefix(path, "/clients/") {
		return path, "", true
	}
	client, tail, hasSlash := strings.Cut(strings.TrimPrefix(path, "/clients/"), "/")
	if !knownClientPrefixes[client] {
		return "", "", false
	}
	if !hasSlash || tail == "" {
		return "/", client, true
	}
	return "/" + tail, client, true
}

func protocolForPath(path string) registry.Protocol {
	if path == "/v1/messages" {
		return registry.Claude
	}
	if path == "/v1/responses" {
		return registry.Responses
	}
	return registry.Chat
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
