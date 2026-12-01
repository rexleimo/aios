package plugins

import (
	"fmt"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type Installed struct {
	ID, Dir  string
	Manifest *v.Value
}
type IntegrationValidator func(string, *v.Value) (*v.Value, error)
type DispatchRequest struct {
	Manifests           []Installed
	BaseViews           *v.Value
	EnabledIDs          map[string]bool // nil means no filter; empty means none enabled.
	ValidateIntegration IntegrationValidator
}

func Dispatch(request DispatchRequest) *v.Value {
	views := v.NewObject()
	if request.BaseViews != nil {
		views = request.BaseViews.Clone()
	}
	result := v.NewObject(v.Field("panelViews", views))
	for _, key := range []string{"integrationIntents", "integrationErrors", "providerSources", "actions", "clientKinds", "middlewareHooks", "usageCollectors", "loaded", "failed"} {
		result.Set(key, v.NewArray())
	}
	for _, installed := range request.Manifests {
		if request.EnabledIDs != nil && !request.EnabledIDs[installed.ID] {
			continue
		}
		appendTo(result, "loaded", v.NewString(installed.ID))
		contributions := installed.Manifest.Get("contributes")
		for _, kind := range contributionKinds {
			items := contributions.Get(kind)
			if items == nil || items.Kind != v.Array || len(items.Items) == 0 {
				continue
			}
			if err := dispatchKind(request, result, installed, kind, items.Items); err != nil {
				appendTo(result, "failed", v.NewObject(v.Field("id", v.NewString(installed.ID)), v.Field("kind", v.NewString(kind)), v.Field("error", v.NewString(err.Error()))))
			}
		}
	}
	return result
}

func dispatchKind(request DispatchRequest, result *v.Value, installed Installed, kind string, items []*v.Value) error {
	switch kind {
	case "panels":
		for _, panel := range items {
			projectPanel(result.Get("panelViews"), panel, installed.ID)
		}
	case "integrations":
		if request.ValidateIntegration == nil {
			appendTo(result, "integrationErrors", failure(installed.ID, "no validateIntegration adapter"))
			return nil
		}
		for _, raw := range items {
			id := truthyText(raw.Get("id"))
			if id == "" {
				appendTo(result, "integrationErrors", failure("", "integration id is required"))
				continue
			}
			normalized, err := request.ValidateIntegration(id, raw)
			if err != nil {
				appendTo(result, "integrationErrors", failure(id, err.Error()))
				continue
			}
			appendTo(result, "integrationIntents", v.NewObject(v.Field("id", v.NewString(id)), v.Field("normalized", normalized), v.Field("source", v.NewString(installed.ID))))
		}
	case "providers", "actions", "clients":
		key := map[string]string{"providers": "providerSources", "actions": "actions", "clients": "clientKinds"}[kind]
		for _, raw := range items {
			item := v.NewObject(v.Field("plugin", v.NewString(installed.ID)))
			if kind == "providers" {
				item.Set("dir", v.NewString(installed.Dir))
			}
			for _, key := range raw.Keys() {
				item.Set(key, raw.Get(key).Clone())
			}
			appendTo(result, key, item)
		}
	case "middleware":
		for _, raw := range items {
			if raw == nil || raw.Kind == v.Null || raw.Kind == v.Undefined {
				return fmt.Errorf("Cannot read properties of %s (reading 'source')", raw.CoerceString())
			}
			source := raw.Get("source")
			if !source.Truthy() {
				source = raw.Get("code")
			}
			if !source.Truthy() {
				source = v.NewString("")
			}
			hook := raw.Get("hook")
			if !hook.Truthy() {
				hook = v.NewString("onRequest")
			}
			appendTo(result, "middlewareHooks", v.NewObject(v.Field("id", v.NewString(installed.ID)), v.Field("source", v.NewString(source.CoerceString())), v.Field("hook", v.NewString(hook.CoerceString()))))
		}
	case "onUsage":
		appendTo(result, "usageCollectors", v.NewString(installed.ID))
	}
	return nil
}
func projectPanel(views, panel *v.Value, source string) {
	if panel == nil || (panel.Kind != v.Object && panel.Kind != v.Array) {
		return
	}
	id := truthyText(panel.Get("id"))
	href := panel.Get("href")
	if id == "" || views.Get(id) != nil || !href.Truthy() || !strings.HasPrefix(href.CoerceString(), "/") {
		return
	}
	label := panel.Get("label")
	if !label.Truthy() {
		label = v.NewString(id)
	}
	title := panel.Get("title")
	if !title.Truthy() {
		title = label
	}
	view := v.NewObject(v.Field("id", v.NewString("plugin:"+id)), v.Field("href", v.NewString(href.CoerceString())), v.Field("label", v.NewString(label.CoerceString())), v.Field("title", v.NewString(title.CoerceString())), v.Field("source", v.NewString(source)))
	if ui := panel.Get("ui"); ui.Get("kind") != nil && ui.Get("kind").Kind == v.String && ui.Get("kind").Text == "html" {
		projected := v.NewObject(v.Field("kind", v.NewString("html")))
		for _, key := range []string{"html", "error"} {
			if value := ui.Get(key); value != nil && value.Kind == v.String {
				projected.Set(key, value.Clone())
			}
		}
		view.Set("ui", projected)
	}
	views.Set("plugin:"+id, view)
}
func appendTo(result *v.Value, key string, item *v.Value) {
	array := result.Get(key)
	array.Items = append(array.Items, item)
}
func failure(id, message string) *v.Value {
	return v.NewObject(v.Field("id", v.NewString(id)), v.Field("error", v.NewString(message)))
}
