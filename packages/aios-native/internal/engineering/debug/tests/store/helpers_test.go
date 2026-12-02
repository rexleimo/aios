package store_test

import (
	"testing"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
)

func parse(t *testing.T, b []byte) d.Value {
	t.Helper()
	v, err := d.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func encoded(v d.Value) string {
	b, err := d.Stringify(v, 0)
	if err != nil {
		panic(err)
	}
	return string(b)
}
