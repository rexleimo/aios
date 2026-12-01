package resource

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"time"
)

const SourceSHA256 = "c4735a3fe11ac135553a42c45d54818f4dea4ddff50537521aefd0770499e76b"
const LicenseSHA256 = "f72db45707e93c90c4bf400edfa5d38ce44fe692789e385548e627459c1bf6c9"
const ArchiveSHA256 = "b8abc3aab3eb46ab8d7cc7c555ed8dd9adb75e1bc1fa36ee23f990889109bb13"
const SourceURL = "https://raw.githubusercontent.com/unicode-org/icu-data/6eac2f4d349d9f4a0825103bb41845d8e5ab7add/tzdata/icunew/2026b/44/zoneinfo64.txt"
const LicenseURL = "https://raw.githubusercontent.com/unicode-org/icu-data/6eac2f4d349d9f4a0825103bb41845d8e5ab7add/LICENSE"

func Authenticate(raw []byte, want string) error {
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("pinned ICU input SHA-256 mismatch")
	}
	return nil
}

type Zone struct {
	Alias                            *int64
	Pre, Trans, Post, Offsets, Links []int64
	Types                            []byte
	FinalRule                        string
	FinalRaw, FinalYear              int64
}
type Model struct {
	Names, Regions []string
	Zones          []Zone
	Rules          map[string][]int64
}
type Epoch struct {
	At  int64 `json:"at"`
	Raw int   `json:"raw"`
}

// Parse authenticates bytes before interpreting the exact pinned resource schema.
func Parse(raw []byte) (*Model, error) {
	if err := Authenticate(raw, SourceSHA256); err != nil {
		return nil, err
	}
	n, err := Decode(raw)
	if err != nil {
		return nil, err
	}
	if n.Name != "zoneinfo64" || n.Type != "table(nofallback)" {
		return nil, fmt.Errorf("invalid ICU root")
	}
	f, err := fields(n, map[string]string{"TZVersion": "", "Names": "", "Zones": "array", "Rules": "", "Regions": "array"})
	if err != nil {
		return nil, err
	}
	if len(f) != 5 {
		return nil, fmt.Errorf("incomplete ICU root")
	}
	version, err := stringsOf(f["TZVersion"])
	if err != nil || !slices.Equal(version, []string{"2026b"}) {
		return nil, fmt.Errorf("invalid ICU TZVersion")
	}
	m := &Model{Rules: make(map[string][]int64)}
	if m.Names, err = stringsOf(f["Names"]); err != nil {
		return nil, err
	}
	if m.Regions, err = stringsOf(f["Regions"]); err != nil {
		return nil, err
	}
	zones := f["Zones"]
	if len(zones.Ints)+len(zones.Strings) != 0 {
		return nil, fmt.Errorf("invalid Zones array")
	}
	for _, item := range zones.Children {
		z, err := zone(item)
		if err != nil {
			return nil, err
		}
		m.Zones = append(m.Zones, z)
	}
	rules := f["Rules"]
	if len(rules.Ints)+len(rules.Strings) != 0 {
		return nil, fmt.Errorf("invalid Rules table")
	}
	for _, rule := range rules.Children {
		if _, duplicate := m.Rules[rule.Name]; duplicate || rule.Name == "" || rule.Type != "intvector" {
			return nil, fmt.Errorf("invalid/duplicate rule")
		}
		values, err := ints(rule)
		if err != nil {
			return nil, err
		}
		m.Rules[rule.Name] = values
	}
	return m, m.Validate()
}

func zone(n Node) (Zone, error) {
	z := Zone{}
	if n.Name != "" {
		return z, fmt.Errorf("named Zones element")
	}
	if n.Type == "int" {
		values, err := ints(n)
		if err != nil || len(values) != 1 {
			return z, fmt.Errorf("invalid alias")
		}
		z.Alias = &values[0]
		return z, nil
	}
	if n.Type != "table" {
		return z, fmt.Errorf("invalid zone type")
	}
	f, err := fields(n, map[string]string{"transPre32": "intvector", "trans": "intvector", "transPost32": "intvector", "typeOffsets": "intvector", "typeMap": "bin", "links": "intvector", "finalRule": "", "finalRaw": "int", "finalYear": "int"})
	if err != nil {
		return z, err
	}
	for name, dest := range map[string]*[]int64{"transPre32": &z.Pre, "trans": &z.Trans, "transPost32": &z.Post, "typeOffsets": &z.Offsets, "links": &z.Links} {
		if *dest, err = ints(f[name]); err != nil {
			return z, err
		}
	}
	encoded, err := stringsOf(f["typeMap"])
	if err != nil {
		return z, err
	}
	if len(encoded) > 1 {
		return z, fmt.Errorf("invalid typeMap")
	}
	if len(encoded) == 1 {
		if z.Types, err = hex.DecodeString(encoded[0]); err != nil {
			return z, err
		}
	}
	if item, ok := f["finalRule"]; ok {
		values, err := stringsOf(item)
		if err != nil || len(values) != 1 {
			return z, fmt.Errorf("invalid finalRule")
		}
		z.FinalRule = values[0]
		for name, dest := range map[string]*int64{"finalRaw": &z.FinalRaw, "finalYear": &z.FinalYear} {
			v, err := ints(f[name])
			if err != nil || len(v) != 1 {
				return z, fmt.Errorf("incomplete final rule")
			}
			*dest = v[0]
		}
	} else if _, ok := f["finalRaw"]; ok {
		return z, fmt.Errorf("orphan finalRaw")
	} else if _, ok := f["finalYear"]; ok {
		return z, fmt.Errorf("orphan finalYear")
	}
	return z, nil
}

// WideTimes decodes ICU's signed high word and unsigned low word, not two signed words.
func WideTimes(words []int64) ([]int64, error) {
	if len(words)%2 != 0 {
		return nil, fmt.Errorf("unpaired transition words")
	}
	out := make([]int64, 0, len(words)/2)
	for i := 0; i < len(words); i += 2 {
		if words[i] < -2147483648 || words[i] > 2147483647 || words[i+1] < -2147483648 || words[i+1] > 4294967295 {
			return nil, fmt.Errorf("transition word range")
		}
		out = append(out, words[i]*4294967296+int64(uint32(words[i+1])))
	}
	return out, nil
}
func (z Zone) Times() ([]int64, error) {
	pre, err := WideTimes(z.Pre)
	if err != nil {
		return nil, err
	}
	post, err := WideTimes(z.Post)
	if err != nil {
		return nil, err
	}
	for _, t := range pre {
		if t >= -2147483648 {
			return nil, fmt.Errorf("pre32 domain")
		}
	}
	for _, t := range z.Trans {
		if t < -2147483648 || t > 2147483647 {
			return nil, fmt.Errorf("trans32 domain")
		}
	}
	for _, t := range post {
		if t <= 2147483647 {
			return nil, fmt.Errorf("post32 domain")
		}
	}
	return append(append(pre, z.Trans...), post...), nil
}

func (m *Model) Validate() error {
	if len(m.Names) != 639 || len(m.Zones) != 639 || len(m.Regions) != 639 || len(m.Rules) != 21 {
		return fmt.Errorf("ICU resource cardinality")
	}
	for i, name := range m.Names {
		if name == "" || i > 0 && m.Names[i-1] >= name {
			return fmt.Errorf("duplicate/unsorted Names")
		}
		if m.Regions[i] == "" {
			return fmt.Errorf("missing region")
		}
	}
	for _, r := range m.Rules {
		if len(r) != 11 {
			return fmt.Errorf("rule arity")
		}
		for _, base := range []int{0, 5} {
			if r[base] < 0 || r[base] > 11 || r[base+1] == 0 || r[base+1] < -31 || r[base+1] > 31 || r[base+2] < -7 || r[base+2] > 7 || r[base+3] < 0 || r[base+3] > 86400 || r[base+4] < 0 || r[base+4] > 2 {
				return fmt.Errorf("invalid final rule fields")
			}
		}
		if r[10] <= 0 || r[10] > 86400 {
			return fmt.Errorf("invalid DST saving")
		}
	}
	groups := make(map[int64][]int64)
	for i, z := range m.Zones {
		target := int64(i)
		if z.Alias != nil {
			target = *z.Alias
			if target < 0 || target >= int64(len(m.Zones)) || m.Zones[target].Alias != nil {
				return fmt.Errorf("out-of-range/indirect/cyclic alias")
			}
		}
		groups[target] = append(groups[target], int64(i))
		if z.Alias != nil {
			continue
		}
		times, err := z.Times()
		if err != nil {
			return err
		}
		if len(z.Offsets) < 2 || len(z.Offsets)%2 != 0 || len(z.Offsets) > 512 || len(times) != len(z.Types) {
			return fmt.Errorf("typeOffsets/typeMap cardinality")
		}
		for _, v := range z.Offsets {
			if v < -86400 || v > 86400 {
				return fmt.Errorf("offset range")
			}
		}
		for j, at := range times {
			if j > 0 && times[j-1] >= at {
				return fmt.Errorf("nonmonotonic transition")
			}
			if int(z.Types[j])*2 >= len(z.Offsets) {
				return fmt.Errorf("type index range")
			}
		}
		if z.FinalRule != "" {
			if _, ok := m.Rules[z.FinalRule]; !ok || z.FinalYear < 1 || z.FinalYear > 9999 || z.FinalRaw < -86400 || z.FinalRaw > 86400 {
				return fmt.Errorf("invalid final rule reference")
			}
		}
	}
	for index, want := range groups {
		got := m.Zones[index].Links
		if len(want) == 1 && len(got) == 0 {
			continue
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("links group mismatch for %s", m.Names[index])
		}
	}
	return nil
}

// Project admits only original archive members; ICU-only names never expand Load.
func (m *Model) Project(members map[string]bool) (map[string]string, map[string][]Epoch, error) {
	if err := m.Validate(); err != nil {
		return nil, nil, err
	}
	if len(members) != 598 {
		return nil, nil, fmt.Errorf("archive membership count")
	}
	index := make(map[string]int)
	for i, name := range m.Names {
		index[name] = i
	}
	mapping := make(map[string]string)
	epochs := make(map[string][]Epoch)
	for name := range members {
		i, ok := index[name]
		if !ok {
			return nil, nil, fmt.Errorf("unknown admitted name %q", name)
		}
		if m.Zones[i].Alias != nil {
			i = int(*m.Zones[i].Alias)
		}
		target := m.Names[i]
		if !members[target] {
			return nil, nil, fmt.Errorf("missing target %q", target)
		}
		mapping[name] = target
		if len(name) >= 3 && len(name) <= 4 {
			rows, err := m.Zones[i].Epochs()
			if err != nil {
				return nil, nil, err
			}
			epochs[name] = rows
		}
	}
	return mapping, epochs, nil
}

func (z Zone) Epochs() ([]Epoch, error) {
	times, err := z.Times()
	if err != nil {
		return nil, err
	}
	if len(z.Offsets) < 2 || len(z.Offsets)%2 != 0 || len(z.Types) != len(times) {
		return nil, fmt.Errorf("invalid epoch model")
	}
	rows := []Epoch{{At: -8640000000001, Raw: int(z.Offsets[0])}}
	for i, at := range times {
		if i > 0 && times[i-1] >= at || int(z.Types[i])*2 >= len(z.Offsets) {
			return nil, fmt.Errorf("invalid epoch/type order")
		}
		raw := int(z.Offsets[int(z.Types[i])*2])
		if raw != rows[len(rows)-1].Raw {
			rows = append(rows, Epoch{At: at, Raw: raw})
		}
	}
	if z.FinalRule != "" {
		at := time.Date(int(z.FinalYear), 1, 1, 0, 0, 0, 0, time.UTC).Unix()
		for len(rows) > 1 && rows[len(rows)-1].At >= at {
			rows = rows[:len(rows)-1]
		}
		if rows[len(rows)-1].Raw != int(z.FinalRaw) {
			rows = append(rows, Epoch{At: at, Raw: int(z.FinalRaw)})
		}
	}
	return rows, nil
}
