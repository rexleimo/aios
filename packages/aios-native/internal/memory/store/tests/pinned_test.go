package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestPinnedPublicJSDifferential(t *testing.T) {
	manual := "Always preserve human rules. 中文 😀"
	cases := []string{"", "  \n", manual, manual + "\n\n" + strings.Repeat("[checkpoint] identical 😀\n\n", 60), manual + "\n\n[checkpoint] " + strings.Repeat("中😀", 400), strings.Repeat("😀", 400), strings.Repeat("x", 510) + "😀tail", manual + "\n\n[checkpoint] old " + strings.Repeat("x", 400) + "\n\n[checkpoint] newest " + strings.Repeat("y", 80), "[checkpoint] same\n\n" + strings.Repeat("RULE\n", 200) + "\n[checkpoint] same"}
	cases = append(cases, "\ufeffmanual BOM \ufeff\n\n[checkpoint] \u0085", "rule\n\n[checkpoint] "+strings.Repeat("😀", 300)+"\ufeff")
	for i, content := range cases {
		for _, limit := range []int{0, 512, 900, 5000, 30000} {
			req := map[string]any{"action": "render", "content": content, "maxChars": limit}
			want := oracle(t, req).(map[string]any)
			got := store.RenderPinned(content, limit)
			equalJSON(t, got, want["rendered"])
			equalJSON(t, store.PinnedServeReceipt(content, limit), want["receipt"])
			equalJSON(t, store.PinnedContentHash(content), want["hash"])
			if got.Chars > got.MaxChars {
				t.Fatalf("case %d exceeds budget", i)
			}
		}
	}
}

func TestPinnedCrossWriteAndStaleGuard(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			req := request(s, "pinned", backend)
			req["content"] = "human rule 😀  \n"
			oracle(t, req)
			current, err := s.ReadPinned(backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			hash := store.PinnedContentHash(current)
			next, err := s.AppendPinned(context.Background(), store.PinnedOptions{Storage: backend, Content: " [checkpoint] go 中文😀 ", ExpectedHash: &hash})
			if err != nil {
				t.Fatal(err)
			}
			req["action"] = "render"
			req["content"] = next
			req["maxChars"] = 512
			equalJSON(t, store.PinnedServeReceipt(next, 512), oracle(t, req).(map[string]any)["receipt"])
			_, err = s.WritePinned(context.Background(), store.PinnedOptions{Storage: backend, Content: "stale clobber", ExpectedHash: &hash})
			var stale *store.Error
			if !errors.As(err, &stale) || stale.Code != "AIOS_MEMO_PINNED_STALE" || stale.CurrentHash != store.PinnedContentHash(next) {
				t.Fatal(err)
			}
			unchanged, err := s.ReadPinned(backend, "")
			if err != nil || unchanged != next {
				t.Fatal("stale changed content", err)
			}
			// Empty append preserves the existing bytes and does not apply stale guard.
			empty, err := s.AppendPinned(context.Background(), store.PinnedOptions{Storage: backend, Content: " ", ExpectedHash: &hash})
			if err != nil || empty != next {
				t.Fatal(err, empty)
			}
			req = request(s, "pinned", backend)
			req["append"] = true
			req["content"] = "[checkpoint] JS later"
			req["expectedHash"] = store.PinnedContentHash(next)
			want := oracle(t, req)
			got, err := s.ReadPinned(backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			equalJSON(t, got, want)
		})
	}
}

func TestUTF16Helpers(t *testing.T) {
	if got := store.LengthUTF16("a😀中"); got != 4 {
		t.Fatal(got)
	}
	if got := store.SliceUTF16("a😀中", 1, 3); got != "😀" {
		t.Fatal(got)
	}
	if got := store.LengthUTF16(store.SliceUTF16("a😀中", 0, 2)); got != 2 {
		t.Fatal(got)
	}
	if got := store.SliceUTF16("a😀中", -3, -1); got != "😀" {
		t.Fatal(got)
	}
}
