package lifecycle_test

import (
	"context"
	"reflect"
	"testing"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type releases struct{ calls int }

func (r *releases) List(context.Context, string) ([]d.Release, error) {
	r.calls++
	return []d.Release{{Tag: "v6.9.0"}, {Tag: "v5.0.0"}, {Tag: "v8.0.0", Prerelease: true}, {Tag: "v9.0.0", Draft: true}}, nil
}

func TestUpdate(t *testing.T) {
	t.Run("UPDATE-READONLY-RELEASE", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "VERSION", "7.0.0\n")
		before := identity(t, root)
		source := &releases{}
		plan, err := d.CheckUpdate(context.Background(), source, "fixture/repo", "7.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if plan.Available || plan.Release.Version != "6.9.0" || source.calls != 1 {
			t.Fatalf("release relation %+v calls=%d", plan, source.calls)
		}
		if !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatal("read-only staged/wrote")
		}
	})
}
