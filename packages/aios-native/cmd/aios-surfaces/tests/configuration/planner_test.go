package configuration_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	composition "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type fileFact struct {
	Mode     os.FileMode
	Size     int64
	Modified int64
	Text     string
}

func tree(t *testing.T, root string) map[string]fileFact {
	t.Helper()
	result := map[string]fileFact{}
	err := filepath.Walk(root, func(file string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		fact := fileFact{Mode: info.Mode(), Size: info.Size(), Modified: info.ModTime().UnixNano()}
		if !info.IsDir() {
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			fact.Text = string(raw)
		}
		result[rel] = fact
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func sourceResponse(result *values.Value, err error) string {
	var observed *values.Value
	if err == nil {
		observed = values.NewObject(values.Field("ok", values.NewBool(true)), values.Field("value", result))
	} else {
		name := "Error"
		var fault *values.Fault
		if errors.As(err, &fault) {
			name = fault.Name
		}
		observed = values.NewObject(values.Field("ok", values.NewBool(false)), values.Field("name", values.NewString(name)), values.Field("error", values.NewString(err.Error())))
	}
	raw, encodeError := observed.Encode("", false)
	if encodeError != nil {
		return encodeError.Error()
	}
	return string(raw)
}
func TestOriginalPlannerOnRealFiles(t *testing.T) {
	raw, err := os.ReadFile("testdata/planner-corpus-v3.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID       string                    `json:"id"`
		Profile  string                    `json:"profile"`
		Raw      *string                   `json:"raw"`
		Request  configuration.PlanRequest `json:"request"`
		Expected string                    `json:"expectedJSON"`
	}
	if err := text16.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 66 {
		t.Fatal("planner oracle cohort changed", len(rows))
	}
	owner, err := composition.NewConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		t.Run(row.Profile+"/"+row.ID, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "absent-parent", "config")
			if row.Raw != nil {
				if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte(*row.Raw), 0644); err != nil {
					t.Fatal(err)
				}
			}
			before := tree(t, root)
			request := row.Request
			request.FilePath = target
			plan, err := owner.PlanServerEdits(context.Background(), request)
			observed := sourceResponse(plan.SourceValue(), err)
			fileJSON, _ := text16.Quote(target)
			expected := strings.ReplaceAll(row.Expected, `"__AIOS_FILE__"`, string(fileJSON))
			if observed != expected {
				t.Fatalf("native source mismatch\nactual: %s\nexpect: %s", observed, expected)
			}
			if after := tree(t, root); !reflect.DeepEqual(before, after) {
				t.Fatalf("preview wrote filesystem: before=%v after=%v", before, after)
			}
		})
	}
}
