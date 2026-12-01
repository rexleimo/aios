package plugins_test

import (
	"testing"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
)

func parse(t *testing.T, text string) *v.Value {
	t.Helper()
	value, err := v.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func TestManifestOptionalNullAndSevenKinds(t *testing.T) {
	raw := parse(t, `{"schemaVersion":1,"id":"fixture","version":"1.2.3","contributes":null,"permissions":null,"extra":42}`)
	normalized, err := plugins.NormalizeManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Get("extra") != nil || normalized.Get("permissions").Kind != v.Null || len(normalized.Get("contributes").Members) != 0 {
		t.Fatal("manifest null/omission contract changed")
	}
	for _, kind := range []string{"panels", "integrations", "providers", "actions", "middleware", "clients", "onUsage"} {
		raw.Set("contributes", v.NewObject(v.Field(kind, v.NewArray(v.NewObject()))))
		if _, err := plugins.NormalizeManifest(raw); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	raw.Set("contributes", v.NewObject(v.Field("extra", v.NewArray())))
	_, err = plugins.NormalizeManifest(raw)
	if err == nil || err.Error() != "plugin manifest: contributes has unknown key extra" {
		t.Fatalf("%v", err)
	}
}
func TestRegistryOrderDisabledAndDuplicateAdmission(t *testing.T) {
	doc := parse(t, `{"schemaVersion":1,"plugins":[{"id":"b","enabled":true},{"id":"a","enabled":false},{"id":"c","enabled":true}]}`)
	view, err := plugins.RegistryView(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 2 || view.Items[0].Get("id").Text != "b" || view.Items[1].Get("id").Text != "c" {
		t.Fatal("registry view reordered")
	}
	if len(plugins.RegistryRaw(doc).Items) != 3 {
		t.Fatal("disabled entry removed from raw reader")
	}
	doc.Get("plugins").Items = append(doc.Get("plugins").Items, parse(t, `{"id":"a"}`))
	if _, err := plugins.RegistryView(doc); err == nil {
		t.Fatal("disabled duplicate bypassed admission")
	}
}
