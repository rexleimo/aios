package registry

import (
	"context"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// ModelView reports source client metadata. Relay and ModelFlag are independent:
// an own-model client may expose a model flag without accepting routed models.
type ModelView struct {
	Relay     bool     `json:"relay"`
	Protocols []string `json:"protocols"`
	ModelFlag string   `json:"modelFlag"`
}

// Model resolves the original provider/runtime/command identities against the
// same definitions that own RuntimeIDs and CommandName. Model selection, channel
// availability and argument policy remain with the canonical Model Router.
func (Catalogue) Model(ctx context.Context, client string) (ModelView, error) {
	if err := ctx.Err(); err != nil {
		return ModelView{}, err
	}
	row, found := modelDefinition(text16.RootLower(text16.TrimSpace(client)))
	view := ModelView{Protocols: []string{}}
	if found {
		view.Relay = row.ModelRouting == "relay"
		view.ModelFlag = row.ModelArgFlag
		if view.Relay {
			view.Protocols = append(view.Protocols, row.ModelProtocols...)
		}
	}
	return view, nil
}

func modelDefinition(client string) (definition, bool) {
	for _, row := range definitions {
		if row.RuntimeID == client {
			return row, true
		}
	}
	for _, row := range definitions {
		if row.CommandName == client {
			return row, true
		}
	}
	for _, row := range definitions {
		for _, alias := range row.CommandAliases {
			if text16.RootLower(alias) == client {
				return row, true
			}
		}
	}
	for _, row := range definitions {
		if row.Provider == client {
			return row, true
		}
	}
	return definition{}, false
}
