package surfaces

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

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
		if p.json {
			return json.NewEncoder(c.Output).Encode(plan)
		}
		_, err = fmt.Fprintf(c.Output, "[preview] update components: %s; no changes applied\n", strings.Join(options.Components, ","))
		return err
	}
	if p.check {
		raw, e := os.ReadFile(filepath.Join(install, "VERSION"))
		if e != nil {
			return e
		}
		plan, checkErr := d.CheckUpdate(ctx, releaseReader{client: &http.Client{Timeout: 15 * time.Second}}, "rexleimo/aios", strings.TrimSpace(string(raw)))
		if checkErr != nil {
			return checkErr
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
	plan, err := service.Update(ctx, options)
	if err != nil {
		return err
	}
	if p.json {
		return json.NewEncoder(c.Output).Encode(plan)
	}
	return nil
}
