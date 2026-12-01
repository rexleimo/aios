package zonerules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCompletePinnedArchive(t *testing.T) {
	digest := sha256.Sum256(archiveData)
	if got := hex.EncodeToString(digest[:]); got != "b8abc3aab3eb46ab8d7cc7c555ed8dd9adb75e1bc1fa36ee23f990889109bb13" {
		t.Fatalf("archive SHA-256: %s", got)
	}
	files, err := openArchive(archiveData)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 598 {
		t.Fatalf("complete archive: %d members", len(files))
	}
	for name, file := range files {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) < 4 || string(raw[:4]) != "TZif" {
			t.Fatalf("%s is not TZif", name)
		}
		if _, err := time.LoadLocationFromTZData(name, raw); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		loc, ok := Load(name)
		cached, found := Load(name)
		if !ok || !found || loc != cached || loc.String() != name {
			t.Fatalf("%s did not resolve/cache its exact member", name)
		}
	}
	t.Log("authenticated and parsed all 598 pinned IANA 2026b members")
}

func TestArchiveCorruptionRejected(t *testing.T) {
	raw := append([]byte(nil), archiveData...)
	raw[len(raw)/2] ^= 1
	if _, err := openArchive(raw); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("corrupt archive accepted: %v", err)
	}
}

func TestPinnedLookupAndNonmembers(t *testing.T) {
	for _, name := range []string{"America/Vancouver", "Canada/Pacific"} {
		loc, ok := Load(name)
		if !ok {
			t.Fatal(name)
		}
		_, offset := time.Date(2099, 1, 1, 12, 0, 0, 0, time.UTC).In(loc).Zone()
		if offset != -7*3600 {
			t.Fatalf("%s: %d", name, offset)
		}
	}
	for _, name := range []string{"Invalid/Zone", "america/vancouver", "../America/Vancouver", "GMT+5:30"} {
		if loc, ok := Load(name); ok || loc != nil {
			t.Fatalf("nonmember %q bypassed caller policy", name)
		}
	}
}

func TestConcurrentCachedLocations(t *testing.T) {
	var group sync.WaitGroup
	for i := 0; i < 32; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for _, name := range []string{"America/Vancouver", "Asia/Almaty", "Europe/Berlin"} {
				first, ok := Load(name)
				second, found := Load(name)
				if !ok || !found || first != second {
					t.Errorf("%s cache changed", name)
				}
			}
		}()
	}
	group.Wait()
}

func TestCompleteAttribution(t *testing.T) {
	for name, want := range map[string]string{
		"LICENSE":      "9aaba1df3bb50fba18694b2f099e38f3b6d112cfe661609e48e303dae30314aa",
		"GO-LICENSE":   "911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad",
		"IANA-LICENSE": "0613408568889f5739e5ae252b722a2659c02002839ad970a63dc5e9174b27cf",
	} {
		raw, err := os.ReadFile(filepath.Join("data", name))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != want {
			t.Fatalf("%s attribution changed", name)
		}
	}
}

func TestSystemLocationIdentity(t *testing.T) {
	files, err := openArchive(archiveData)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string][]byte{}
	for _, name := range []string{"America/Vancouver", "Europe/Berlin"} {
		reader, err := files[name].Open()
		if err != nil {
			t.Fatal(err)
		}
		data[name], err = io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, local, identity, want string }{
		{"canonical", "America/Vancouver", "", "America/Vancouver"},
		{"consistent-id", "America/Vancouver", "America/Vancouver", "America/Vancouver"},
		{"copied-file-id", "copy", "America/Vancouver", "America/Vancouver"},
		{"conflicting-id", "America/Vancouver", "Europe/Berlin", ""},
		{"custom-file", "custom", "America/Vancouver", ""},
		{"unidentified-copy", "copy", "", ""},
		{"unknown-id", "copy", "Invalid/Zone", ""},
		{"missing-file", "missing", "America/Vancouver", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "zoneinfo")
			for name, raw := range data {
				file := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			local := filepath.Join(root, filepath.FromSlash(c.local))
			if c.local == "copy" || c.local == "custom" || c.local == "missing" {
				local = filepath.Join(dir, "localtime")
				if c.local != "missing" {
					raw := data["America/Vancouver"]
					if c.local == "custom" {
						raw = data["Europe/Berlin"]
					}
					if err := os.WriteFile(local, raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			identity := filepath.Join(dir, "timezone")
			if err := os.WriteFile(identity, []byte(c.identity+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			loc := systemNamedLocation(local, identity, []string{root})
			if c.want == "" {
				if loc != nil {
					t.Fatal("ambiguous/unnamed file bypassed Local fallback", loc)
				}
			} else if loc == nil || loc.String() != c.want {
				t.Fatalf("identity = %v; want %s", loc, c.want)
			}
		})
	}
}

func TestDateFollowupSourceMetadata(t *testing.T) {
	raw, err := os.ReadFile("source.json")
	if err != nil {
		t.Fatal("DATE_FOLLOWUP_INFRA: existing source metadata unreadable", err)
	}
	var source struct {
		Archive struct {
			SHA256  string `json:"sha256"`
			Members int    `json:"members"`
			Bytes   int    `json:"bytes"`
		} `json:"archive"`
		Reference struct {
			Platform string `json:"platform"`
		} `json:"reference"`
		Runtime struct {
			BuildConstraint string `json:"buildConstraint"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal("DATE_FOLLOWUP_INFRA: existing source metadata invalid", err)
	}
	if source.Runtime.BuildConstraint != "none" {
		t.Errorf("DATE_FOLLOWUP_ASSERTION S2: shared runtime buildConstraint=%q want none", source.Runtime.BuildConstraint)
	}
	if source.Reference.Platform != "win32" || source.Archive.Members != 598 || source.Archive.Bytes != 409690 || source.Archive.SHA256 != archiveSHA256 {
		t.Error("DATE_FOLLOWUP_ASSERTION S2: original reference/archive provenance changed")
	}
}
