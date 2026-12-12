package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/selection"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// Router resolves requests to ordered RouteCandidates using config + modelrouter/selection.
type Router struct {
	cfg      Config
	selector *selection.Service
	picker   selection.GroupPicker
}

// NewRouter constructs a Router backed by the modelrouter selection service.
func NewRouter(cfg Config) (*Router, error) {
	cfg = cfg.withDefaults()
	sel, err := buildSelectionService(cfg)
	if err != nil {
		return nil, err
	}
	return &Router{cfg: cfg, selector: sel}, nil
}

func buildSelectionService(cfg Config) (*selection.Service, error) {
	modelsMap, roleMap := M{}, M{}
	for id, m := range cfg.Models {
		if !m.enabled() {
			continue
		}
		modelsMap[strings.ToLower(strings.TrimSpace(id))] = M{
			"provider": m.Provider, "protocols": modelProtocolStrings(m),
			"label": firstNonEmpty(m.Label, m.Name, id), "cost": m.Cost,
		}
	}
	rules := make(A, 0, len(cfg.RoutingRules))
	for _, rule := range cfg.RoutingRules {
		rules = append(rules, M{"taskType": rule.TaskType, "primary": rule.Primary, "fallback": rule.Fallback})
	}
	for role, rd := range cfg.RoleDefaults {
		roleMap[strings.ToLower(strings.TrimSpace(role))] = M{
			"taskType": rd.TaskType, "preferredModel": rd.PreferredModel, "fallback": rd.Fallback,
		}
	}
	regPayload := M{"activeModel": cfg.ActiveModel, "models": modelsMap, "routingRules": rules, "roleDefaults": roleMap}
	if cfg.TargetRefVersion > 0 {
		regPayload["targetRefVersion"] = cfg.TargetRefVersion
	}
	raw, err := json.Marshal(regPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal selection registry: %w", err)
	}
	regVal, err := p.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse selection registry: %w", err)
	}
	templates, err := selection.DefaultTemplates()
	if err != nil {
		return nil, fmt.Errorf("load selection templates: %w", err)
	}
	cat, err := clients.New()
	if err != nil {
		return nil, fmt.Errorf("init client catalogue: %w", err)
	}
	return selection.New(selection.Config{Registry: regVal, Templates: templates, Env: cfg.envMap(), Clients: cat})
}

// Resolve computes the ordered list of RouteCandidates for req.
func (r *Router) Resolve(ctx context.Context, req RouteRequest) ([]RouteCandidate, error) {
	return (&routePlan{Router: r}).resolve(ctx, req)
}

// A plan belongs to one request. Fallback groups and health checks never advance the cursor.
type routePlan struct {
	*Router
	primaryGroup string
	preview      bool
}

func (r *routePlan) resolve(ctx context.Context, req RouteRequest) ([]RouteCandidate, error) {
	from := req.ClientProtocol
	if from == "" {
		from = registry.Claude
	}
	clientID := strings.ToLower(strings.TrimSpace(firstNonEmpty(req.ClientID, r.cfg.DefaultClient)))
	role := strings.ToLower(strings.TrimSpace(firstNonEmpty(req.Role, r.cfg.DefaultRole)))
	taskType := strings.ToLower(strings.TrimSpace(req.TaskType))

	modelIDs, reason, err := r.resolveModelChain(ctx, clientID, role, taskType, req.RequestedModel, req.HeaderTarget)
	var intentModels []string
	var defaultID string
	if req.intent != nil {
		if len(modelIDs) > 0 {
			defaultID = modelIDs[0]
		}
		intentModels = r.expandRef(req.intent.ModelID)
		modelIDs = appendUnique(slices.Clone(intentModels), modelIDs...)
	}
	if err != nil && len(intentModels) == 0 {
		return nil, err
	}
	candidates, seen := make([]RouteCandidate, 0, len(modelIDs)), map[string]bool{}
	var lastErr error
	for _, modelID := range modelIDs {
		m, ok := r.lookupModel(modelID)
		if !ok {
			continue
		}
		providerID := firstNonEmpty(strings.TrimSpace(req.HeaderProv), m.Provider)
		provider, ok := r.cfg.Providers[providerID]
		if !ok {
			lastErr = &RouteError{Code: "PROVIDER_NOT_FOUND", Message: fmt.Sprintf("provider %q is not configured", providerID), Status: http.StatusServiceUnavailable}
			continue
		}
		if !provider.hasCredentials(r.cfg) {
			lastErr = &RouteError{Code: "PROVIDER_CREDENTIALS_MISSING", Message: fmt.Sprintf("provider %q credentials are missing", providerID), Status: http.StatusServiceUnavailable}
			continue
		}
		targetProto, upstreamModel := selectTargetProtocol(from, m, provider), firstNonEmpty(m.UpstreamModel, m.ID, modelID)
		for _, acc := range provider.resolvedAccounts(r.cfg) {
			endpoint := resolveEndpoint(provider, acc, targetProto)
			if endpoint == "" {
				lastErr = &RouteError{Code: "PROVIDER_ENDPOINT_MISSING", Message: fmt.Sprintf("provider %q has no baseUrl", providerID), Status: http.StatusServiceUnavailable}
				continue
			}
			if dedup := modelID + "|" + providerID + "|" + acc.ID; !seen[dedup] {
				seen[dedup] = true
				candidate := RouteCandidate{
					ModelID: modelID, UpstreamModel: upstreamModel, ProviderID: providerID, Provider: provider,
					Account: acc, Endpoint: endpoint, ClientProtocol: from, TargetProtocol: targetProto,
					NeedsTranslation: from != targetProto, Reason: reason,
				}
				if slices.Contains(intentModels, modelID) {
					candidate.Reason, candidate.intent = "automatic intent route", req.intent
				}
				if providerID == m.Provider {
					candidate.pricing = m.Pricing
				}
				candidates = append(candidates, candidate)
			}
		}
	}
	if len(candidates) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, &RouteError{Code: "NO_ROUTE_CONFIGURED", Message: "no eligible model is selected by the configured route", Status: http.StatusServiceUnavailable}
	}
	// Compare only with the pre-intent first choice if it was actually eligible.
	if defaultID != "" && req.HeaderProv == "" && candidates[0].intent != nil {
		for _, original := range candidates {
			if original.ModelID == defaultID {
				candidates[0].baselineModel = defaultID
				candidates[0].baselineRates = original.pricing
				break
			}
		}
	}
	if !r.preview && r.primaryGroup != "" && candidates[0].intent == nil {
		r.orderGroup(candidates)
	}
	return candidates, nil
}

func (r *routePlan) orderGroup(candidates []RouteCandidate) {
	group := r.cfg.RoutingGroups[r.primaryGroup]
	if group.Routing != "rotate" && group.Routing != "usage" {
		return
	}
	var eligible []string
	for _, c := range candidates {
		if slices.Contains(group.Members, c.ModelID) {
			eligible = appendUnique(eligible, c.ModelID)
		}
	}
	if len(eligible) == 0 || eligible[0] != candidates[0].ModelID {
		return
	}
	first := r.picker.Pick(r.primaryGroup, group.Routing, eligible)
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].ModelID == first && candidates[j].ModelID != first
	})
}

func (req RouteRequest) allowsIntent() bool {
	if req.Role != "" || req.TaskType != "" {
		return false
	}
	selected := strings.TrimSpace(firstNonEmpty(req.HeaderTarget, req.RequestedModel))
	if selected == "" {
		return true
	}
	target, err := parseSelector(selected)
	return err == nil && target != nil && target.Kind == "auto"
}

func (r *routePlan) resolveModelChain(ctx context.Context, clientID, role, taskType, requestedModel, headerTarget string) ([]string, string, error) {
	if sel := firstNonEmpty(strings.TrimSpace(headerTarget), strings.TrimSpace(requestedModel)); sel != "" {
		target, err := parseSelector(sel)
		if err != nil {
			return nil, "", err
		}
		if target != nil && target.Kind != "auto" {
			return r.expandTarget(target, "explicit request target")
		}
		if target == nil {
			if grp, ok := r.cfg.RoutingGroups[sel]; ok && grp.enabled() {
				return r.expandGroup(sel, grp, "explicit group target")
			}
			if m, ok := r.lookupModel(sel); ok {
				return r.expandModelWithFallbacks(sel, m), "explicit request model", nil
			}
			return nil, "", &RouteError{Code: "UNKNOWN_TARGET", Message: fmt.Sprintf("requested target %q is not registered", sel), Status: http.StatusBadRequest}
		}
	}
	var chain []string
	reason := "default route"
	add := func(ref, why string) {
		previous := r.primaryGroup
		items := r.expandRef(ref)
		if len(chain) > 0 || len(items) == 0 {
			r.primaryGroup = previous
		}
		if len(items) > 0 && reason == "default route" && why != "" {
			reason = why
		}
		chain = appendUnique(chain, items...)
	}
	if role != "" {
		envKey := "AIOS_MODEL_" + registry.EnvKey(role)
		add(r.cfg.envLookup(envKey), fmt.Sprintf("env override %s for role=%q", envKey, role))
		if r.cfg.ClientRoleMatrix != nil {
			add(r.cfg.ClientRoleMatrix.Clients[clientID][role], fmt.Sprintf("client-role matrix (client) role=%q", role))
			add(r.cfg.ClientRoleMatrix.Default[role], fmt.Sprintf("client-role matrix (default) role=%q", role))
		}
		if r.selector != nil {
			if d, err := r.selector.ResolveRole(ctx, role, ""); err == nil {
				add(registry.Trim(d.Get("modelId")), firstNonEmpty(registry.Trim(d.Get("reason")), fmt.Sprintf("selection role=%q", role)))
				if fb, err := r.selector.Fallback(registry.Trim(d.Get("taskType"))); err == nil {
					for _, id := range fb {
						add(id, "")
					}
				}
			}
		}
	} else if taskType != "" && r.selector != nil {
		if d, err := r.selector.ResolveTask(ctx, taskType, ""); err == nil {
			add(registry.Trim(d.Get("modelId")), firstNonEmpty(registry.Trim(d.Get("reason")), fmt.Sprintf("selection taskType=%q", taskType)))
		}
		if fb, err := r.selector.Fallback(taskType); err == nil {
			for _, id := range fb {
				add(id, "")
			}
		}
	}
	if clientID != "" && role == "" {
		add(r.cfg.ClientDefaults[clientID], fmt.Sprintf("client default for client=%q", clientID))
	}
	add(r.cfg.ActiveModel, "active model")
	if len(chain) == 0 && len(r.cfg.Models) == 1 && r.cfg.ActiveModel == "" {
		for id, m := range r.cfg.Models {
			chain, reason = r.expandModelWithFallbacks(id, m), "single configured model"
		}
	}
	if len(chain) == 0 {
		return nil, "", &RouteError{Code: "NO_ROUTE_CONFIGURED", Message: "no eligible model is selected by the configured route", Status: http.StatusServiceUnavailable}
	}
	return chain, reason, nil
}

func (r *routePlan) expandRef(ref string) []string {
	ref = strings.TrimSpace(ref)
	if ref == "" || ref == "auto" || ref == "aios-auto" {
		return nil
	}
	kind, id := "", ref
	if t, err := parseSelector(ref); err == nil && t != nil {
		kind, id = t.Kind, t.ID
	}
	if kind == "" || kind == "group" {
		if grp, ok := r.cfg.RoutingGroups[id]; ok && grp.enabled() {
			out, _, _ := r.expandGroup(id, grp, "")
			return out
		}
		if kind == "group" {
			return nil
		}
	}
	if m, ok := r.lookupModel(id); ok {
		return r.expandModelWithFallbacks(id, m)
	}
	return nil
}

func (r *routePlan) expandTarget(t *registry.Target, reason string) ([]string, string, error) {
	if t.Kind == "group" {
		grp, ok := r.cfg.RoutingGroups[t.ID]
		if !ok || !grp.enabled() {
			return nil, "", &RouteError{Code: "UNKNOWN_TARGET", Message: fmt.Sprintf("group %q is not registered", t.ID), Status: http.StatusBadRequest}
		}
		return r.expandGroup(t.ID, grp, reason)
	}
	m, ok := r.lookupModel(t.ID)
	if !ok {
		return nil, "", &RouteError{Code: "UNKNOWN_TARGET", Message: fmt.Sprintf("model %q is not registered", t.ID), Status: http.StatusBadRequest}
	}
	return r.expandModelWithFallbacks(t.ID, m), reason, nil
}

func (r *routePlan) expandGroup(id string, grp GroupConfig, reason string) ([]string, string, error) {
	var out []string
	for _, member := range grp.Members {
		if _, ok := r.lookupModel(member); ok {
			out = appendUnique(out, member)
		}
	}
	if len(out) == 0 {
		return nil, "", &RouteError{Code: "NO_ROUTE_CONFIGURED", Message: fmt.Sprintf("group %q has no eligible members", id), Status: http.StatusServiceUnavailable}
	}
	r.primaryGroup = id
	return out, reason, nil
}

func (r *Router) expandModelWithFallbacks(id string, m ModelConfig) []string {
	out := []string{id}
	for _, fb := range m.Fallbacks {
		if _, ok := r.lookupModel(fb); ok {
			out = appendUnique(out, fb)
		}
	}
	return out
}

func (r *Router) lookupModel(id string) (ModelConfig, bool) {
	if m, ok := r.cfg.Models[id]; ok {
		return m, m.enabled()
	}
	lower := strings.ToLower(strings.TrimSpace(id))
	for k, m := range r.cfg.Models {
		if strings.ToLower(strings.TrimSpace(k)) == lower {
			return m, m.enabled()
		}
	}
	return ModelConfig{}, false
}

func parseSelector(raw string) (t *registry.Target, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			if re, ok := rec.(*registry.Error); ok {
				err = &RouteError{Code: re.Code, Message: re.Message, Status: re.Status}
			} else {
				err = &RouteError{Code: "INVALID_TARGET", Message: fmt.Sprint(rec), Status: http.StatusBadRequest}
			}
		}
	}()
	if strings.HasPrefix(raw, "aios") {
		return registry.Wire(p.Str(raw)), nil
	}
	if raw == "auto" || strings.HasPrefix(raw, "model:") || strings.HasPrefix(raw, "group:") {
		return registry.Persisted(p.Str(raw), p.Obj(p.Field("targetRefVersion", p.Num(1)))), nil
	}
	return nil, nil
}

func normalizeProtocols(raw []string) []registry.Protocol {
	out := make([]registry.Protocol, 0, len(raw))
	for _, s := range raw {
		if proto := registry.NormalizeProtocol(p.Str(s)); proto != "" && !registry.HasProtocol(out, proto) {
			out = append(out, proto)
		}
	}
	return out
}

func modelProtocols(m ModelConfig) []registry.Protocol {
	if len(m.Protocols) == 0 && m.Protocol != "" {
		return normalizeProtocols([]string{m.Protocol})
	}
	return normalizeProtocols(m.Protocols)
}

func modelProtocolStrings(m ModelConfig) []string {
	ps := modelProtocols(m)
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = string(p)
	}
	return out
}

func selectTargetProtocol(from registry.Protocol, m ModelConfig, p ProviderConfig) registry.Protocol {
	mProtos, pProtos := modelProtocols(m), normalizeProtocols(p.Protocols)
	if (len(mProtos) == 0 || registry.HasProtocol(mProtos, from)) && (len(pProtos) == 0 || registry.HasProtocol(pProtos, from)) {
		return from
	}
	if len(mProtos) > 0 {
		return mProtos[0]
	}
	if len(pProtos) > 0 {
		return pProtos[0]
	}
	return from
}

// ListModels returns the advertised model and routing group catalog.
func (r *Router) ListModels() []ModelEntry {
	entries := []ModelEntry{{ID: "aios-auto", Object: "model", Created: 1767225600, OwnedBy: "aios", Type: "model", DisplayName: "Auto"}}
	modelIDs, groupIDs := make([]string, 0, len(r.cfg.Models)), make([]string, 0, len(r.cfg.RoutingGroups))
	for id, m := range r.cfg.Models {
		provider := r.cfg.Providers[m.Provider]
		if m.enabled() && (provider.Enabled == nil || *provider.Enabled) {
			modelIDs = append(modelIDs, id)
		}
	}
	for id, g := range r.cfg.RoutingGroups {
		if g.enabled() && slices.ContainsFunc(g.Members, func(member string) bool { return slices.Contains(modelIDs, member) }) {
			groupIDs = append(groupIDs, id)
		}
	}
	sort.Strings(modelIDs)
	sort.Strings(groupIDs)
	for _, id := range modelIDs {
		m := r.cfg.Models[id]
		entries = append(entries, ModelEntry{ID: id, Object: "model", Created: 1767225600, OwnedBy: firstNonEmpty(m.Provider, "aios"), Type: "model", DisplayName: firstNonEmpty(m.Label, m.Name, id)})
	}
	for _, id := range groupIDs {
		entries = append(entries, ModelEntry{ID: registry.Reference("group", id).Wire(), Object: "model", Created: 1767225600, OwnedBy: "aios", Type: "model", DisplayName: firstNonEmpty(r.cfg.RoutingGroups[id].Name, id)})
	}
	return entries
}

// Health evaluates whether at least one configured model has a valid provider & endpoint.
func (r *Router) Health() HealthStatus {
	configured, readyModels := len(r.cfg.Models), 0
	for _, m := range r.cfg.Models {
		p, ok := r.cfg.Providers[m.Provider]
		if !m.enabled() || !ok || !p.hasCredentials(r.cfg) {
			continue
		}
		if accs := p.resolvedAccounts(r.cfg); len(accs) > 0 && resolveEndpoint(p, accs[0], selectTargetProtocol(registry.Chat, m, p)) != "" {
			readyModels++
		}
	}
	status := HealthStatus{OK: true, Ready: readyModels > 0, ConfiguredModels: configured,
		ReadyModels: readyModels, LoadedRevision: r.cfg.loadedRevision}
	if !status.Ready {
		status.Code = "NO_ROUTE_CONFIGURED"
		if configured > 0 {
			status.Code = "PROVIDER_CREDENTIALS_MISSING"
		}
		return status
	}
	// Resolve locally, without dispatching a classifier or contacting the upstream.
	canRoute := func(client string) bool {
		routes, err := (&routePlan{Router: r, preview: true}).resolve(context.Background(), RouteRequest{ClientID: client, RequestedModel: "aios-auto"})
		return err == nil && len(routes) > 0
	}
	status.DefaultRouteReady = canRoute("")
	if !status.DefaultRouteReady {
		status.ClientRoutes = make(map[string]bool)
		for client := range r.cfg.ClientDefaults {
			if canRoute(client) {
				status.ClientRoutes[client] = true
			}
		}
	}
	return status
}
