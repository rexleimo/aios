package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/usage"
)

var errUpstreamRedirect = errors.New("upstream redirects are not allowed")

// IsRetryableStatus reports whether an upstream HTTP status warrants pre-commit failover.
func IsRetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

type healthTracker struct {
	mu        sync.RWMutex
	cooldown  time.Duration
	downUntil map[string]time.Time
}

func newHealthTracker(cooldown time.Duration) *healthTracker {
	return &healthTracker{
		cooldown:  cooldown,
		downUntil: map[string]time.Time{},
	}
}

func candidateHealthKey(c RouteCandidate) string {
	return c.ProviderID + "|" + c.Account.ID + "|" + c.ModelID
}

func (h *healthTracker) markUnhealthy(c RouteCandidate) {
	if h == nil || h.cooldown <= 0 {
		return
	}
	h.mu.Lock()
	h.downUntil[candidateHealthKey(c)] = time.Now().Add(h.cooldown)
	h.mu.Unlock()
}

func (h *healthTracker) markHealthy(c RouteCandidate) {
	if h == nil || h.cooldown <= 0 {
		return
	}
	h.mu.Lock()
	delete(h.downUntil, candidateHealthKey(c))
	h.mu.Unlock()
}

func (h *healthTracker) orderCandidates(candidates []RouteCandidate) []RouteCandidate {
	if h == nil || h.cooldown <= 0 || len(candidates) <= 1 {
		return candidates
	}
	now := time.Now()
	healthy := make([]RouteCandidate, 0, len(candidates))
	cooling := make([]RouteCandidate, 0)
	h.mu.RLock()
	for _, c := range candidates {
		if until, ok := h.downUntil[candidateHealthKey(c)]; ok && now.Before(until) {
			cooling = append(cooling, c)
		} else {
			healthy = append(healthy, c)
		}
	}
	h.mu.RUnlock()
	if len(healthy) == 0 {
		return candidates
	}
	return append(healthy, cooling...)
}

type prefixedReadCloser struct {
	reader io.Reader
	closer io.Closer
}

func (p *prefixedReadCloser) Read(b []byte) (int, error) { return p.reader.Read(b) }
func (p *prefixedReadCloser) Close() error               { return p.closer.Close() }

type upstreamResult struct {
	Candidate   RouteCandidate
	Status      int
	ContentType string
	IsStream    bool
	BodyBytes   []byte
	StreamBody  io.ReadCloser
	Attempts    []Attempt
	MaskStore   *MaskStore
}

func newDefaultHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 0 // controlled by per-request context
	return &http.Client{
		Transport:     transport,
		CheckRedirect: rejectUpstreamRedirect,
	}
}

func rejectUpstreamRedirect(*http.Request, []*http.Request) error { return errUpstreamRedirect }

func (s *Server) classifyIntent(ctx context.Context, model, prompt string, mask *MaskStore, charge *usage.Classification) (string, error) {
	if _, ok := s.cfg.Models[model]; !ok {
		model = strings.ToLower(model)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	candidates, err := s.router.Resolve(ctx, RouteRequest{ClientProtocol: registry.Chat, RequestedModel: registry.Reference("model", model).Wire()})
	if err != nil || len(candidates) == 0 || candidates[0].ModelID != model {
		return "", errors.New("configured classifier has no usable route")
	}
	classifier := candidates[0]
	if classifier.TargetProtocol != registry.Chat && classifier.TargetProtocol != registry.Claude {
		return "", errors.New("configured classifier protocol is unsupported")
	}
	input := M{"max_tokens": 64, "messages": A{M{"role": "user", "content": prompt}}}
	payload, err := buildOutgoingPayload(input, classifier, false, mask != nil, mask)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, classifier.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	applyUpstreamHeaders(req, classifier, nil, false)
	client := *s.httpClient
	client.CheckRedirect = rejectUpstreamRedirect
	charge.Called = true
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errors.New("classifier rejected the request")
	}
	const maxClassifierResponse = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxClassifierResponse+1))
	if err != nil || len(raw) > maxClassifierResponse {
		return "", errors.New("cannot read bounded classifier response")
	}
	var metrics usage.Metrics
	observer := usage.Observer{Metrics: &metrics, Protocol: classifier.TargetProtocol}
	observer.Observe(raw, false)
	charge.Cost = classifier.pricing.Price(metrics.Usage)
	var decoded M
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", err
	}
	if classifier.TargetProtocol == registry.Claude {
		return extractText(decoded["content"]), nil
	}
	if choices := asSlice(decoded["choices"]); len(choices) > 0 {
		return extractText(asMap(asMap(choices[0])["message"])["content"]), nil
	}
	return "", errors.New("classifier response contains no message")
}

func executeWithFailover(
	ctx context.Context,
	client *http.Client,
	health *healthTracker,
	candidates []RouteCandidate,
	intakeBody map[string]any,
	incomingHeaders http.Header,
	stream bool,
	masking bool,
	baseMaskStore *MaskStore,
) (*upstreamResult, error) {
	ordered := health.orderCandidates(candidates)
	attempts := make([]Attempt, 0, len(ordered))
	var lastFailure *RouteError

	for idx, cand := range ordered {
		if err := ctx.Err(); err != nil {
			return nil, contextRouteError(err, attempts)
		}
		hasNext := idx < len(ordered)-1

		attemptMask := baseMaskStore
		outgoing, err := buildOutgoingPayload(intakeBody, cand, stream, masking, attemptMask)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, cand.Endpoint, bytes.NewReader(outgoing))
		if err != nil {
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_URL_INVALID"})
			lastFailure = &RouteError{Code: "UPSTREAM_URL_INVALID", Message: RedactValue(err.Error()), Status: http.StatusBadGateway}
			if hasNext {
				continue
			}
			return nil, lastFailure
		}
		applyUpstreamHeaders(req, cand, incomingHeaders, stream)

		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, contextRouteError(ctx.Err(), attempts)
			}
			if errors.Is(err, errUpstreamRedirect) {
				attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_REDIRECT_REJECTED"})
				return nil, &RouteError{Code: "UPSTREAM_REDIRECT_REJECTED", Message: "upstream redirects are not allowed", Status: http.StatusBadGateway}
			}
			health.markUnhealthy(cand)
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_UNREACHABLE"})
			lastFailure = &RouteError{Code: "UPSTREAM_UNREACHABLE", Message: "upstream unreachable: " + RedactValue(err.Error()), Status: http.StatusBadGateway}
			if hasNext {
				continue
			}
			return nil, lastFailure
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			_ = resp.Body.Close()
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_REDIRECT_REJECTED"})
			return nil, &RouteError{Code: "UPSTREAM_REDIRECT_REJECTED", Message: "upstream redirects are not allowed", Status: http.StatusBadGateway}
		}

		if IsRetryableStatus(resp.StatusCode) && hasNext {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			health.markUnhealthy(cand)
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: resp.StatusCode})
			continue
		}

		ct := resp.Header.Get("Content-Type")
		isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")
		if stream && resp.StatusCode >= 200 && resp.StatusCode < 300 && isSSE {
			// Peek first chunk before committing response headers so immediate
			// upstream stream failures can still fail over cleanly.
			firstBuf := make([]byte, 4096)
			n, readErr := resp.Body.Read(firstBuf)
			if n == 0 && readErr != nil && !errors.Is(readErr, io.EOF) {
				_ = resp.Body.Close()
				if ctx.Err() != nil {
					return nil, contextRouteError(ctx.Err(), attempts)
				}
				health.markUnhealthy(cand)
				attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_STREAM_ABORTED"})
				lastFailure = &RouteError{Code: "UPSTREAM_STREAM_ABORTED", Message: "upstream stream failed before first chunk", Status: http.StatusBadGateway}
				if hasNext {
					continue
				}
				return nil, lastFailure
			}
			health.markHealthy(cand)
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: resp.StatusCode})
			var streamBody io.ReadCloser = resp.Body
			if n > 0 {
				streamBody = &prefixedReadCloser{
					reader: io.MultiReader(bytes.NewReader(firstBuf[:n]), resp.Body),
					closer: resp.Body,
				}
			}
			return &upstreamResult{
				Candidate:   cand,
				Status:      resp.StatusCode,
				ContentType: ct,
				IsStream:    true,
				StreamBody:  streamBody,
				Attempts:    attempts,
				MaskStore:   attemptMask,
			}, nil
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
		_ = resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return nil, contextRouteError(ctx.Err(), attempts)
			}
			attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: http.StatusBadGateway, Error: "UPSTREAM_BODY_ERROR"})
			return nil, &RouteError{Code: "UPSTREAM_BODY_ERROR", Message: "failed reading upstream response", Status: http.StatusBadGateway}
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			health.markHealthy(cand)
		} else if IsRetryableStatus(resp.StatusCode) {
			health.markUnhealthy(cand)
		}
		attempts = append(attempts, Attempt{ModelID: cand.ModelID, ProviderID: cand.ProviderID, AccountID: cand.Account.ID, Status: resp.StatusCode})
		return &upstreamResult{
			Candidate:   cand,
			Status:      resp.StatusCode,
			ContentType: firstNonEmpty(ct, "application/json"),
			IsStream:    false,
			BodyBytes:   bodyBytes,
			Attempts:    attempts,
			MaskStore:   attemptMask,
		}, nil
	}

	if lastFailure != nil {
		return nil, lastFailure
	}
	return nil, &RouteError{Code: "NO_ROUTE_CONFIGURED", Message: "no upstream candidate succeeded", Status: http.StatusServiceUnavailable}
}

func buildOutgoingPayload(intake map[string]any, cand RouteCandidate, stream, masking bool, maskStore *MaskStore) ([]byte, error) {
	// Only the top-level model and stream fields change. Translation builds
	// its own payload and masking recursively constructs new maps/slices.
	body := maps.Clone(intake)
	if cand.NeedsTranslation {
		translated, err := TranslateRequest(body, cand.ClientProtocol, cand.TargetProtocol)
		if err != nil {
			return nil, err
		}
		body = translated
	}
	if masking && maskStore != nil {
		if masked, ok := MaskAny(body, maskStore).(map[string]any); ok {
			body = masked
		}
	}
	body["model"] = cand.UpstreamModel
	body["stream"] = stream
	return json.Marshal(body)
}

func applyUpstreamHeaders(req *http.Request, cand RouteCandidate, incoming http.Header, stream bool) {
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	// Resolved provider + account custom headers live in cand.Account.Headers.
	for k, v := range cand.Account.Headers {
		req.Header.Set(k, v)
	}
	keyless := strings.EqualFold(strings.TrimSpace(cand.Provider.AuthMode), "none")
	if cand.TargetProtocol == registry.Claude {
		version := firstNonEmpty(cand.Provider.AnthropicVersion, incoming.Get("Anthropic-Version"), defaultAnthropicVersion)
		req.Header.Set("anthropic-version", version)
		if beta := incoming.Get("Anthropic-Beta"); beta != "" {
			req.Header.Set("anthropic-beta", beta)
		}
		if !keyless {
			key := firstNonEmpty(cand.Account.APIKey, incoming.Get("X-Api-Key"))
			if key != "" {
				switch strings.ToLower(strings.TrimSpace(cand.Provider.AuthHeader)) {
				case "bearer":
					req.Header.Set("Authorization", "Bearer "+key)
				case "both":
					req.Header.Set("x-api-key", key)
					req.Header.Set("Authorization", "Bearer "+key)
				default:
					req.Header.Set("x-api-key", key)
				}
			}
		}
		return
	}
	if !keyless {
		if cand.Account.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+cand.Account.APIKey)
		} else if auth := incoming.Get("Authorization"); auth != "" {
			req.Header.Set("Authorization", auth)
		}
	}
}

func contextRouteError(err error, _ []Attempt) *RouteError {
	if errors.Is(err, context.DeadlineExceeded) {
		return &RouteError{Code: "GATEWAY_TIMEOUT", Message: "gateway request deadline exceeded", Status: http.StatusGatewayTimeout}
	}
	return &RouteError{Code: "CLIENT_CANCELLED", Message: "client cancelled the request", Status: 499}
}

func validateProtocolBody(body M, proto registry.Protocol) *RouteError {
	if rawStream, ok := body["stream"]; ok {
		if _, isBool := rawStream.(bool); !isBool {
			return &RouteError{Code: "INVALID_PROTOCOL_REQUEST", Message: "stream must be a boolean", Status: http.StatusBadRequest}
		}
	}
	if (proto == registry.Claude || proto == registry.Chat) && len(asSlice(body["messages"])) == 0 {
		return &RouteError{Code: "INVALID_PROTOCOL_REQUEST", Message: "messages must be a non-empty array", Status: http.StatusBadRequest}
	}
	if proto == registry.Responses {
		_, isStr := body["input"].(string)
		_, isArr := body["input"].(A)
		if !isStr && !isArr && asString(body["previous_response_id"]) == "" {
			return &RouteError{Code: "INVALID_PROTOCOL_REQUEST", Message: "input is required for /v1/responses", Status: http.StatusBadRequest}
		}
	}
	return nil
}

func extractUpstreamErrorMessage(raw []byte) string {
	var parsed M
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if msg := firstNonEmpty(asString(asMap(parsed["error"])["message"]), asString(parsed["message"])); msg != "" {
			return msg
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 500 {
		s = s[:500]
	}
	return firstNonEmpty(s, "upstream returned an error")
}

func toRouteError(err error) *RouteError {
	var re *RouteError
	if errors.As(err, &re) {
		return re
	}
	return &RouteError{Code: "GATEWAY_INTERNAL_ERROR", Message: RedactValue(err.Error()), Status: http.StatusInternalServerError}
}
