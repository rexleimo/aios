package surfaces

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	updateproducer "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/update"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type UpdatePort interface {
	Check(context.Context, string) (d.UpdatePlan, error)
	Apply(context.Context, string, l.Options) error
}
type releaseReader struct{ client *http.Client }

func (r releaseReader) List(ctx context.Context, repo string) ([]d.Release, error) {
	request, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/releases?per_page=100", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "aios-native")
	response, err := r.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("release lookup HTTP %d", response.StatusCode)
	}
	var rows []struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&rows); err != nil {
		return nil, err
	}
	out := []d.Release{}
	for _, row := range rows {
		out = append(out, d.Release{Tag: row.Tag, Version: strings.TrimPrefix(row.Tag, "v"), Draft: row.Draft, Prerelease: row.Prerelease})
	}
	return out, nil
}
func runUpdate(ctx context.Context, p parsed, c Config, service l.Service, install string) error {
	options, err := l.Normalize(p.options, false)
	if err != nil {
		return err
	}
	if options.DryRun && !p.check {
		plan, e := service.Update(ctx, options)
		if e != nil {
			return e
		}
		plan.Command = "update"
		if p.selfUpdate && !p.skipSelfUpdate {
			plan.Preview += " --self-update"
		}
		if p.json {
			return json.NewEncoder(c.Output).Encode(plan)
		}
		_, err = fmt.Fprintf(c.Output, "[preview] update components: %s; self-update=%t; no changes applied\n", strings.Join(options.Components, ","), p.selfUpdate && !p.skipSelfUpdate)
		return err
	}
	if c.Update == nil {
		c.Update = updateproducer.New(updateproducer.Config{ProjectRoot: service.ProjectRoot, Output: c.Output, Error: c.Error, RelocateCWD: true})
	}
	if p.check {
		var plan d.UpdatePlan
		if c.Update != nil {
			plan, err = c.Update.Check(ctx, install)
		} else {
			raw, e := os.ReadFile(filepath.Join(install, "VERSION"))
			if e != nil {
				return e
			}
			plan, err = d.CheckUpdate(ctx, releaseReader{client: &http.Client{Timeout: 15 * time.Second}}, "rexleimo/aios", strings.TrimSpace(string(raw)))
		}
		if err != nil {
			return err
		}
		if p.json {
			return json.NewEncoder(c.Output).Encode(plan)
		}
		if plan.Available {
			_, err = fmt.Fprintf(c.Output, "[info] update available: %s -> %s\n", plan.Current, plan.Release.Version)
		} else {
			_, err = fmt.Fprintf(c.Output, "[info] installed %s is not older than newest stable release %s\n", plan.Current, plan.Release.Version)
		}
		return err
	}
	if p.selfUpdate && !p.skipSelfUpdate {
		if c.Update == nil {
			return fmt.Errorf("native self-update composition unavailable: authenticated staging and post-install component owners must be bound before replacement")
		}
		if service.Workflow == nil {
			return fmt.Errorf("native workflow preparation port unavailable")
		}
		if err = service.Workflow.Prepare(ctx, options.AdoptLegacySuperpowers); err != nil {
			return err
		}
		err = c.Update.Apply(ctx, install, options)
		var recovery *d.ReplacementError
		if p.json && errors.As(err, &recovery) {
			writeErr := json.NewEncoder(c.Output).Encode(struct {
				Command  string    `json:"command"`
				OK       bool      `json:"ok"`
				Recovery d.Outcome `json:"recovery"`
				Error    string    `json:"error"`
			}{Command: "update", Recovery: recovery.Outcome, Error: recovery.Cause.Error()})
			return errors.Join(err, writeErr)
		}
		return err
	}
	plan, err := service.Update(ctx, options)
	if err != nil {
		return err
	}
	if p.json {
		return json.NewEncoder(c.Output).Encode(plan)
	}
	return nil
}
