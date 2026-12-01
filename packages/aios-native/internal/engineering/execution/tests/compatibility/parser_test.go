package compatibility_test

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"testing"
)

func TestEXEC_A13_OriginalParserMatrix(t *testing.T) {
	dir := os.Getenv("EXECUTION_TEST_FIXTURE_DIR")
	if dir == "" {
		_, file, _, _ := runtime.Caller(0)
		dir = filepath.Join(filepath.Dir(file), "../fixtures")
	}
	raw, e := os.ReadFile(filepath.Join(dir, "parser.json"))
	if e != nil {
		t.Fatal(e)
	}
	var rows []struct {
		Args               []string
		OK                 bool
		Error, Diagnostics string
		Options            turn.Options
	}
	if e = json.Unmarshal(raw, &rows); e != nil {
		t.Fatal(e)
	}
	for i, c := range rows {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			got, e := turn.Parse(c.Args)
			if (e == nil) != c.OK {
				t.Fatalf("args=%q actual=%+v error=%v source=%+v", c.Args, got, e, c)
			}
			if e != nil {
				if e.Error() != c.Error {
					t.Fatalf("args=%q actualError=%q sourceError=%q", c.Args, e.Error(), c.Error)
				}
				return
			}
			if !reflect.DeepEqual(got, c.Options) {
				t.Fatalf("args=%q actual=%+v source=%+v", c.Args, got, c.Options)
			}
		})
	}
}
