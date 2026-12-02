// Package facts reads actual fixture inputs/results for the separate observer.
package facts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	clioptions "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/options"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func admissionFacts(output json.RawMessage, workspace string) (map[string]any, bool, error) {
	var value map[string]any
	if err := json.Unmarshal(output, &value); err != nil {
		return nil, false, err
	}
	exit, present := value["exitCode"]
	if !present {
		return nil, false, nil
	}
	launches := 0
	raw, err := os.ReadFile(filepath.Join(workspace, ".aios", "synthetic-admission", "launches.log"))
	if err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) != "" {
				launches++
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, true, err
	}
	fields := map[string]any{"exitCode": int(factNumber(exit)), "providersLaunched": launches}
	if launches == 0 && int(factNumber(exit)) != 0 {
		fields["sourceAdmission"] = "rejected"
	}
	return fields, true, nil
}

func Planning(op string, input, output json.RawMessage, workspace string) (map[string]any, error) {
	fields := map[string]any{}
	if op == "work" {
		var value map[string]any
		var options application.Options
		var request struct {
			Unknown []string `json:"unknownOptions"`
		}
		if err := json.Unmarshal(output, &value); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(input, &options); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(input, &request); err != nil {
			return nil, err
		}
		_, normalizationErr := application.NormalizeWork(options, nil)
		parsed, help, parseErr := clioptions.Parse("work", request.Unknown)
		var actual application.Options
		encoded, err := p.MarshalJSONValue(value["parserOptions"])
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(encoded, &actual); err != nil {
			return nil, err
		}
		parseMatches := value["parserHelp"] == help && reflect.DeepEqual(actual, parsed)
		if parseErr != nil {
			parseMatches = parseMatches && value["parserError"] == parseErr.Error()
		} else {
			parseMatches = parseMatches && value["parserError"] == nil
		}
		fields["sourceErrorOrHelpPreserved"] = normalizationErr != nil && value["normalizationError"] == normalizationErr.Error() && parseMatches
		return fields, nil
	}
	if admission, ok, err := admissionFacts(output, workspace); err != nil {
		return nil, err
	} else if ok {
		return admission, nil
	}
	var result fixtures.PlanningResult
	var request fixtures.PlanningInput
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(input, &request); err != nil {
		return nil, err
	}
	if result.AdmissionError != "" {
		fields["sourceAdmission"] = "rejected"
	} else if result.Dispatch != nil {
		fields["sourceAdmission"] = "allowed"
	}
	entries := result.Queue.Entries
	if len(entries) > 1 {
		forwardIgnored := true
		for _, dependency := range entries[0].Depends {
			forwardIgnored = forwardIgnored && dependency != entries[1].JobID
		}
		fields["forwardDependencyIgnoredAsSource"] = forwardIgnored
		collision := false
		for first, row := range entries {
			for _, other := range entries[first+1:] {
				collision = collision || (row.ItemID != other.ItemID && row.JobID == other.JobID)
			}
		}
		fields["normalizedIdCollisionRetained"] = collision
	}
	return fields, nil
}
