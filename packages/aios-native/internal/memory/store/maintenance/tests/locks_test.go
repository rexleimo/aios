package maintenance_test

import (
	"context"
	"fmt"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

func TestStorageRecoveryNumericDTO(t *testing.T) {
	for _, id := range []string{"live", "dead", "int31", "wrap-live", "rounded53", "huge30", "huge100", "numeric-string", "huge-string", "array-live", "array-huge", "array-two", "empty-array", "null", "false", "overflow", "fraction", "zero", "negative", "nan-string", "trimmed-huge", "boolean-true"} {
		t.Run(id, func(t *testing.T) {
			p := serviceFixture(t)
			out, e := exec.Command("node", "-e", "console.log(process.pid)").Output()
			if e != nil {
				t.Fatal(e)
			}
			var dead int
			fmt.Sscan(string(out), &dead)
			live := os.Getpid()
			values := map[string]string{"live": fmt.Sprint(live), "dead": fmt.Sprint(dead), "int31": "2147483648", "wrap-live": fmt.Sprint(int64(live) + 4294967296), "rounded53": "9007199254740993", "huge30": "1e30", "huge100": "1e100", "numeric-string": fmt.Sprintf(`"%d"`, live), "huge-string": `"1e30"`, "array-live": fmt.Sprintf(`[%d]`, live), "array-huge": "[1e30]", "array-two": "[1,2]", "empty-array": "[]", "null": "null", "false": "false", "overflow": "1e400", "fraction": "1.5", "zero": "0", "negative": "-1", "nan-string": `"NaN"`, "trimmed-huge": `"\ufeff 1e30 \ufeff"`, "boolean-true": "true"}
			p.put(".aios/memo/.locks/owned.lock", `{"pid":`+values[id]+`,"acquiredAt":1e100}`)
			expected := p.oracle("doctor", map[string]any{"storage": "file", "repairStaleLocks": true})
			actual, e := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: "file", RepairStaleLocks: true})
			p.equalRecovery(expected, actual, e)
		})
	}
}
func (p *servicePair) equalRecovery(expected map[string]any, actual m.Report, err error) {
	// Only quarantine's unpredictable basename is normalized, after exact evidence validation.
	if err != nil {
		p.t.Fatal(err)
	}
	nodeQ := snapshot(p.t, p.node+"/.aios/memo/.locks/.quarantine")
	goQ := snapshot(p.t, p.native+"/.aios/memo/.locks/.quarantine")
	if len(nodeQ) != len(goQ) {
		p.t.Fatal("quarantine count differs")
	}
	pattern := regexp.MustCompile(`^owned\.lock\.[0-9]+\.[0-9a-f-]{36}\.stale$`)
	for name, bytes := range nodeQ {
		if !pattern.MatchString(name) {
			p.t.Fatal("source quarantine name invalid")
		}
		matched := false
		for name, other := range goQ {
			if !pattern.MatchString(name) {
				p.t.Fatal("native quarantine name invalid")
			}
			if bytes == other {
				matched = true
			}
		}
		if !matched {
			p.t.Fatal("quarantine evidence bytes differ")
		}
	}
	raw := decode(p.t, actual, "").(map[string]any)
	for _, side := range []struct {
		report    map[string]any
		workspace string
	}{{expected["value"].(map[string]any), p.node}, {raw, p.native}} {
		for _, item := range side.report["lockRecovery"].([]any) {
			r := item.(map[string]any)
			if r["status"] == "recovered" {
				q, ok := r["quarantinePath"].(string)
				if !ok || filepath.Dir(q) != filepath.Join(side.workspace, ".aios/memo/.locks/.quarantine") || !pattern.MatchString(filepath.Base(q)) {
					p.t.Fatal("returned quarantine provenance invalid")
				}
				if _, e := os.ReadFile(q); e != nil {
					p.t.Fatal("returned quarantine evidence missing")
				}
			}
			delete(r, "quarantinePath")
		}
	}
	p.equal(expected, raw, nil)
}
