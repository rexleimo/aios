package rexprojection

import (
	"encoding/json"
	"fmt"
)

type Result struct {
	Kind            string           `json:"kind"`
	Client          string           `json:"client"`
	Status          string           `json:"status"`
	Installed       []string         `json:"installed"`
	Updated         []string         `json:"updated"`
	Adopted         []string         `json:"adopted"`
	Migrated        []string         `json:"migrated"`
	Conflicts       []string         `json:"conflicts"`
	ConflictDetails []map[string]any `json:"conflictDetails"`
	Errors          []map[string]any `json:"errors"`
	Recoveries      []map[string]any `json:"recoveries"`
}
type Report struct {
	Kind       string            `json:"kind"`
	Status     string            `json:"status"`
	Clients    []string          `json:"clients"`
	Installed  []map[string]any  `json:"installed"`
	Updated    []map[string]any  `json:"updated"`
	Adopted    []map[string]any  `json:"adopted"`
	Migrated   []map[string]any  `json:"migrated"`
	Conflicts  []map[string]any  `json:"conflicts"`
	Errors     []map[string]any  `json:"errors"`
	Recoveries []map[string]any  `json:"recoveries"`
	Results    []json.RawMessage `json:"results"`
}
type Incomplete struct{ Report Report }

func (e *Incomplete) Error() string {
	return fmt.Sprintf("Rex client projection incomplete: %d conflicts, %d errors", len(e.Report.Conflicts), len(e.Report.Errors))
}
func emptyReport() Report {
	return Report{Kind: "aios.rex-client-projections.v1", Status: "unchanged", Clients: []string{}, Installed: []map[string]any{}, Updated: []map[string]any{}, Adopted: []map[string]any{}, Migrated: []map[string]any{}, Conflicts: []map[string]any{}, Errors: []map[string]any{}, Recoveries: []map[string]any{}, Results: []json.RawMessage{}}
}
func (r *Report) add(raw json.RawMessage, client string) (Result, error) {
	var result Result
	if err := json.Unmarshal(raw, &result); err != nil {
		return result, err
	}
	if result.Kind != "rex.client-install-result.v1" || result.Client != client || (result.Status != "installed" && result.Status != "unchanged" && result.Status != "conflicts") {
		return result, fmt.Errorf("invalid canonical Rex projection result")
	}
	r.Results = append(r.Results, append(json.RawMessage{}, raw...))
	for _, field := range []struct {
		values []string
		out    *[]map[string]any
	}{{result.Installed, &r.Installed}, {result.Updated, &r.Updated}, {result.Adopted, &r.Adopted}, {result.Migrated, &r.Migrated}, {result.Conflicts, &r.Conflicts}} {
		for _, skill := range field.values {
			item := map[string]any{"client": client, "skill": skill}
			if field.out == &r.Conflicts {
				for _, detail := range result.ConflictDetails {
					if detail["skillId"] == skill {
						for key, value := range detail {
							item[key] = value
						}
						break
					}
				}
			}
			*field.out = append(*field.out, item)
		}
	}
	for _, field := range []struct {
		values []map[string]any
		out    *[]map[string]any
	}{{result.Errors, &r.Errors}, {result.Recoveries, &r.Recoveries}} {
		for _, record := range field.values {
			item := map[string]any{"client": client}
			for key, value := range record {
				item[key] = value
			}
			*field.out = append(*field.out, item)
		}
	}
	if result.Status == "conflicts" || len(result.Errors) > 0 || len(result.Conflicts) > 0 {
		r.Status = "conflicts"
	} else if r.Status != "conflicts" && len(result.Installed)+len(result.Updated)+len(result.Adopted)+len(result.Migrated) > 0 {
		r.Status = "installed"
	}
	return result, nil
}
