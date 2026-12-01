package maintenance_test

import (
	"context"
	"testing"

	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func TestStorageStatus(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		p := serviceFixture(t)
		actual, err := m.Status(context.Background(), p.s)
		if err != nil {
			t.Fatal(err)
		}
		if actual.Active != "file" || actual.Config.Exists || actual.Config.Error != "" || actual.Available.File.Records != 0 || actual.Available.Split.Records != 0 {
			t.Fatalf("unexpected empty status: %+v", actual)
		}
	})

	t.Run("blank-config", func(t *testing.T) {
		p := serviceFixture(t)
		p.put(".aios/memo/config.json", " \t\n")
		actual, err := m.Status(context.Background(), p.s)
		if err != nil || actual.Active != "file" || actual.Config.Exists || actual.Config.Error != "" {
			t.Fatalf("blank config status = (%+v, %v)", actual, err)
		}
	})

	t.Run("bad-config", func(t *testing.T) {
		p := serviceFixture(t)
		p.put(".aios/memo/config.json", "{bad")
		actual, err := m.Status(context.Background(), p.s)
		if err != nil || actual.Active != "file" || !actual.Config.Exists || actual.Config.Error == "" {
			t.Fatalf("bad config status = (%+v, %v)", actual, err)
		}
	})

	t.Run("malformed-both", func(t *testing.T) {
		p := serviceFixture(t)
		p.seed("file")
		p.put(".aios/memo/file/events.jsonl", "{bad\n")
		p.put(".aios/memo/split/events/default/bad.json", "{bad")
		actual, err := m.Status(context.Background(), p.s)
		if err != nil {
			t.Fatal(err)
		}
		if actual.Available.File.Malformed != 1 || actual.Available.Split.Malformed != 1 {
			t.Fatalf("expected 1 malformed in each backend: %+v", actual.Available)
		}
	})

	t.Run("inactive-normalization", func(t *testing.T) {
		p := serviceFixture(t)
		p.seed("file")
		p.put(".aios/memo/split/events/default/bad.json", `{"text":"x","scope":"invalid"}`)
		if _, err := m.Status(context.Background(), p.s); err == nil {
			t.Fatal("expected normalization error from invalid inactive split scope")
		}
	})

	t.Run("manifest-existence", func(t *testing.T) {
		p := serviceFixture(t)
		p.put(".aios/memo/derived/file/manifest.json", "{bad")
		actual, err := m.Status(context.Background(), p.s)
		if err != nil || !actual.Derived.File.Exists || actual.Derived.Split.Exists {
			t.Fatalf("manifest existence mismatch: %+v (%v)", actual.Derived, err)
		}
	})
}
