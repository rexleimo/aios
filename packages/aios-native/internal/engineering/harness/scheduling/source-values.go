package scheduling

import (
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func sourceValue(value any) (p.Value, error) {
	raw, err := p.MarshalJSONValue(value)
	if err != nil {
		return p.Value{}, err
	}
	return p.Parse(raw)
}
func sourceText(value any) string {
	if value == nil {
		return ""
	}
	v, err := sourceValue(value)
	if err != nil || v.Nullish() {
		return ""
	}
	return strings.TrimSpace(v.String())
}
