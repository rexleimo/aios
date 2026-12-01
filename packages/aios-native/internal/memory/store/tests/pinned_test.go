package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestPinnedRenderAndReceipt(t *testing.T) {
	manual := "Always preserve human rules. 中文 😀"
	cases := []string{
		"", "  \n", manual,
		manual + "\n\n" + strings.Repeat("[checkpoint] identical 😀\n\n", 60),
		manual + "\n\n[checkpoint] " + strings.Repeat("中😀", 400),
		strings.Repeat("😀", 400),
		strings.Repeat("x", 510) + "😀tail",
		manual + "\n\n[checkpoint] old " + strings.Repeat("x", 400) + "\n\n[checkpoint] newest " + strings.Repeat("y", 80),
		"[checkpoint] same\n\n" + strings.Repeat("RULE\n", 200) + "\n[checkpoint] same",
		"\ufeffmanual BOM \ufeff\n\n[checkpoint] \u0085",
		"rule\n\n[checkpoint] " + strings.Repeat("😀", 300) + "\ufeff",
	}
	for i, content := range cases {
		hash := store.PinnedContentHash(content)
		if hash == "" {
			t.Fatalf("case %d: empty content hash", i)
		}
		for _, limit := range []int{0, 512, 900, 5000, 30000} {
			got := store.RenderPinned(content, limit)
			if got.Chars > got.MaxChars {
				t.Fatalf("case %d limit %d: chars %d exceeds max %d", i, limit, got.Chars, got.MaxChars)
			}
			receipt := store.PinnedServeReceipt(content, limit)
			if receipt.MaxChars != got.MaxChars || receipt.Chars != got.Chars || receipt.EntriesIncluded != got.EntriesIncluded || receipt.EntriesDropped != got.EntriesDropped {
				t.Fatalf("case %d limit %d: receipt %#v != render %#v", i, limit, receipt, got)
			}
		}
	}
	// Over-budget pinned content preserves manual rules and truncates checkpoints within maxChars.
	overBudget := manual + "\n\n[checkpoint] old " + strings.Repeat("x", 400) + "\n\n[checkpoint] newest " + strings.Repeat("y", 80)
	rendered := store.RenderPinned(overBudget, 512)
	joined := strings.Join(rendered.IncludedEntries, "\n")
	if !strings.Contains(joined, "Always preserve human rules") {
		t.Fatalf("manual rule lost: %q", joined)
	}
	if !rendered.Truncated || rendered.Chars > rendered.MaxChars {
		t.Fatalf("expected truncated render within budget: %#v", rendered)
	}
}

func TestPinnedWriteAppendAndStaleGuard(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			initial, err := s.WritePinned(context.Background(), store.PinnedOptions{Storage: backend, Content: "human rule 😀  \n"})
			if err != nil {
				t.Fatal(err)
			}
			current, err := s.ReadPinned(backend, "default")
			if err != nil || current != initial {
				t.Fatalf("ReadPinned = (%q, %v); want %q", current, err, initial)
			}
			hash := store.PinnedContentHash(current)
			next, err := s.AppendPinned(context.Background(), store.PinnedOptions{Storage: backend, Content: " [checkpoint] go 中文😀 ", ExpectedHash: &hash})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(next, "human rule") || !strings.Contains(next, "[checkpoint] go 中文😀") {
				t.Fatalf("appended pinned missing sections: %q", next)
			}
			receipt := store.PinnedServeReceipt(next, 512)
			if !receipt.Served || receipt.Chars > 512 || receipt.Chars == 0 {
				t.Fatalf("unexpected receipt: %#v", receipt)
			}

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

			nextHash := store.PinnedContentHash(next)
			later, err := s.AppendPinned(context.Background(), store.PinnedOptions{Storage: backend, Content: "[checkpoint] Go later", ExpectedHash: &nextHash})
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.ReadPinned(backend, "default")
			if err != nil || got != later {
				t.Fatalf("ReadPinned after second append = (%q, %v); want %q", got, err, later)
			}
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
