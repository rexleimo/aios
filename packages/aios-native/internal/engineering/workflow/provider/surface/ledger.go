package surface

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface/fsidentity"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"os"
	"regexp"
)

type link struct {
	kind, target string
	identity     j.Value
	info         os.FileInfo
}

func identityValue(v map[string]string) j.Value {
	return p.Object("device", v["device"], "inode", v["inode"], "mode", v["mode"])
}

func inspectLink(target string) link {
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return link{kind: "absent"}
	}
	if err != nil {
		return link{kind: "error"}
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return link{kind: "not-link", info: info}
	}
	raw, err := os.Readlink(target)
	if err != nil {
		return link{kind: "error"}
	}
	identity, err := fsidentity.Read(target)
	if err != nil {
		return link{kind: "error"}
	}
	return link{kind: "link", target: raw, identity: identityValue(identity), info: info}
}
func sameLink(a, b link) bool {
	return a.kind == "link" && b.kind == "link" && a.target == b.target && p.Equal(a.identity, b.identity)
}

type ledger struct {
	kind  string
	value j.Value
}

func readLedger(target string) ledger {
	raw, err := os.ReadFile(target)
	if os.IsNotExist(err) {
		return ledger{kind: "absent"}
	}
	if err != nil {
		return ledger{kind: "error"}
	}
	v, err := j.Parse(raw)
	if err != nil {
		return ledger{kind: "error"}
	}
	if v.Get("schemaVersion").Kind != j.Number || v.Get("schemaVersion").Num != 1 || v.Get("entries").Kind != j.Array {
		return ledger{kind: "invalid"}
	}
	return ledger{"valid", v}
}
func entries(v j.Value, target string) []j.Value {
	out := []j.Value{}
	for _, entry := range p.List(v.Get("entries")) {
		if entry.Get("projectionPath").Kind == j.String && entry.Get("projectionPath").Text == target {
			out = append(out, entry)
		}
	}
	return out
}
func fingerprint(entry j.Value) string {
	v := p.Object("schemaVersion", 1)
	for _, key := range []string{"projectionPath", "sourcePath", "entryType", "linkTarget", "createdAt", "linkIdentity"} {
		if entry.Get(key).Kind != j.Undefined {
			v.Set(key, entry.Get(key))
		}
	}
	return p.Hash(p.Bytes(v, 0))
}
func timestamp(v j.Value) bool {
	if v.Kind != j.String || p.Trim(v) == "" {
		return false
	}
	_, ok := dates.Parse(v.Text)
	return ok
}
func validIdentity(v j.Value) bool {
	if v.Kind != j.Object {
		return false
	}
	for _, key := range []string{"device", "inode", "mode"} {
		raw := v.Get(key)
		if raw.Kind != j.String || !regexp.MustCompile(`^(0|[1-9][0-9]*)$`).MatchString(raw.Text) {
			return false
		}
	}
	return true
}
func owned(v j.Value, target, source string, identity j.Value) j.Value {
	rows := entries(v, target)
	if len(rows) != 1 {
		return p.Of(nil)
	}
	e := rows[0]
	if p.S(e.Get("ownership")) != "aios" || e.Get("ownershipVersion").Kind != j.Number || e.Get("ownershipVersion").Num != 1 || p.S(e.Get("sourcePath")) != source || p.S(e.Get("entryType")) != "symlink" || p.S(e.Get("linkTarget")) != source || !timestamp(e.Get("createdAt")) || !validIdentity(e.Get("linkIdentity")) || !identity.Nullish() && !p.Equal(e.Get("linkIdentity"), identity) || p.S(e.Get("fingerprint")) != fingerprint(e) {
		return p.Of(nil)
	}
	return e
}
func newEntry(target, source string, identity j.Value) j.Value {
	v := p.Object("projectionPath", target, "sourcePath", source, "entryType", "symlink", "linkTarget", source, "ownership", "aios", "ownershipVersion", 1, "createdAt", p.Now(), "linkIdentity", identity)
	v.Set("fingerprint", j.Str(fingerprint(v)))
	return v
}
func writeLedger(target string, v j.Value) error {
	return storage.Atomic(target, append(p.Bytes(v, 2), '\n'))
}
func removeEntries(target string, v j.Value, projection string) error {
	next := j.Arr()
	for _, entry := range p.List(v.Get("entries")) {
		if p.S(entry.Get("projectionPath")) != projection {
			next.Items = append(next.Items, entry)
		}
	}
	v.Set("entries", next)
	return writeLedger(target, v)
}
func inspectSource(target string, skill bool) string {
	info, err := os.Stat(target)
	if os.IsNotExist(err) {
		return "absent"
	}
	if err != nil {
		return "error"
	}
	if !info.IsDir() {
		return "not-directory"
	}
	if skill {
		info, err = os.Stat(target + string(os.PathSeparator) + "SKILL.md")
		if os.IsNotExist(err) {
			return "not-skill-source"
		}
		if err != nil {
			return "error"
		}
		if !info.Mode().IsRegular() {
			return "not-skill-source"
		}
	}
	return "directory"
}
