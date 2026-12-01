package registry

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"
)

// Catalogue exposes immutable client facts. Availability uses caller PATH;
// registry membership never implies a verified one-shot strategy.
type Catalogue struct{}
type ProviderView struct {
	Agent         string
	TeamSupported bool
	Choices       []string
}
type PresentationView struct {
	Client      string
	Unattended  []string
	InsertAfter string
}

//go:embed presentation.json
var presentationJSON []byte

type presentationData struct {
	TeamProviders []string `json:"teamProviders"`
	Commands      map[string]struct {
		Unattended  []string `json:"unattended"`
		InsertAfter string   `json:"insertAfter"`
	} `json:"commands"`
	SkillRoots      []string `json:"skillRoots"`
	ProjectMCPFiles []string `json:"projectMCPFiles"`
}

func facts(ctx context.Context) (presentationData, error) {
	var result presentationData
	if err := ctx.Err(); err != nil {
		return result, err
	}
	err := json.Unmarshal(presentationJSON, &result)
	return result, err
}
func (Catalogue) WorkspaceFacts(ctx context.Context) ([]string, []string, error) {
	data, err := facts(ctx)
	return append([]string{}, data.SkillRoots...), append([]string{}, data.ProjectMCPFiles...), err
}
func (Catalogue) Command(ctx context.Context, provider string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := CommandName(provider)
	if err != nil {
		return "", nil
	}
	return name, nil
}
func (Catalogue) Runtime(ctx context.Context, runtime string) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	provider, _ := Provider(runtime)
	view, err := (Catalogue{}).Provider(ctx, provider)
	return provider, view.TeamSupported, err
}
func (Catalogue) Provider(ctx context.Context, provider string) (ProviderView, error) {
	data, err := facts(ctx)
	view := ProviderView{Choices: append([]string{}, data.TeamProviders...)}
	if err != nil {
		return view, err
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	for _, supported := range data.TeamProviders {
		if supported != provider {
			continue
		}
		for _, row := range definitions {
			if row.Provider == provider {
				view.Agent, view.TeamSupported = row.RuntimeID, true
				break
			}
		}
	}
	return view, nil
}
func (Catalogue) Presentation(ctx context.Context, provider, command string) (PresentationView, error) {
	data, err := facts(ctx)
	if err != nil {
		return PresentationView{}, err
	}
	view, err := (Catalogue{}).Provider(ctx, provider)
	flags := data.Commands[strings.TrimSpace(command)]
	return PresentationView{Client: view.Agent, Unattended: append([]string{}, flags.Unattended...), InsertAfter: flags.InsertAfter}, err
}
