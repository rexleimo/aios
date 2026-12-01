package plugins

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func uiError(message string) *v.Value {
	return v.NewObject(v.Field("kind", v.NewString("html")), v.Field("error", v.NewString(message)))
}
func inside(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
func (s Store) panelUI(dir string, panel *v.Value) *v.Value {
	declared := panel.Get("ui")
	if declared == nil || declared.Kind == v.Null {
		return nil
	}
	if declared.Kind != v.Object {
		return uiError("Plugin UI must be an object.")
	}
	entry := declared.Get("entry")
	text := ""
	if entry.Truthy() {
		text = text16.TrimSpace(entry.CoerceString())
	}
	if text == "" {
		return uiError("Plugin UI entry is required.")
	}
	normalized := strings.ReplaceAll(text, "\\", "/")
	if filepath.IsAbs(normalized) || filepath.VolumeName(normalized) != "" {
		return uiError("Plugin UI entry must be a relative path.")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(s.Root, dir)
	}
	dir, _ = filepath.Abs(dir)
	target := filepath.Join(dir, filepath.FromSlash(normalized))
	if !inside(dir, target) {
		return uiError("Plugin UI path must stay inside the plugin directory.")
	}
	if strings.ToLower(filepath.Ext(target)) != ".html" {
		return uiError("Plugin UI entry must point to an .html file.")
	}
	failed := fmt.Sprintf("Unable to load plugin UI \"%s\".", text)
	realRoot, err := s.Files.EvalSymlinks(dir)
	if err != nil {
		return uiError(failed)
	}
	realTarget, err := s.Files.EvalSymlinks(target)
	if err != nil {
		return uiError(failed)
	}
	if !inside(realRoot, realTarget) {
		return uiError("Plugin UI path must stay inside the plugin directory.")
	}
	stat, err := s.Files.Stat(realTarget)
	if err != nil || !stat.Mode().IsRegular() {
		return uiError(failed)
	}
	oversize := fmt.Sprintf("Plugin UI \"%s\" exceeds the 256 KiB limit.", text)
	if stat.Size() > 256*1024 {
		return uiError(oversize)
	}
	raw, err := s.Files.ReadFile(realTarget)
	if err != nil {
		return uiError(failed)
	}
	if len(raw) > 256*1024 {
		return uiError(oversize)
	}
	return v.NewObject(v.Field("kind", v.NewString("html")), v.Field("html", v.NewString(string(raw))))
}
func (s Store) writeViews(ctx context.Context) int {
	entries, err := s.Registry(ctx, false)
	failed := v.NewArray()
	manifests := []p.Installed{}
	if err != nil {
		failed.Items = append(failed.Items, v.NewObject(v.Field("id", v.NewString("plugins.json")), v.Field("error", v.NewString(err.Error()))))
	} else {
		for _, entry := range entries.Items {
			id, dir := entry.Get("id").Text, entry.Get("manifest").Text
			manifest, err := s.Manifest(ctx, dir)
			if err != nil {
				failed.Items = append(failed.Items, v.NewObject(v.Field("id", v.NewString(id)), v.Field("error", v.NewString(err.Error()))))
				continue
			}
			panels := manifest.Get("contributes").Get("panels")
			if panels != nil {
				for _, panel := range panels.Items {
					if ui := s.panelUI(dir, panel); ui != nil {
						panel.Set("ui", ui)
					}
				}
			}
			manifests = append(manifests, p.Installed{ID: id, Dir: dir, Manifest: manifest})
		}
	}
	projected := p.Dispatch(p.DispatchRequest{Manifests: manifests}).Get("panelViews")
	views := v.NewArray()
	for _, key := range projected.Keys() {
		views.Items = append(views.Items, projected.Get(key))
	}
	if s.Files.MkdirAll(filepath.Join(s.Root, ".aios/gateway"), 0777) != nil {
		return 0
	}
	if s.atomic(".aios/gateway/plugin-views.json", v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("views", views), v.Field("failed", failed)), false) != nil {
		return 0
	}
	return len(views.Items)
}
