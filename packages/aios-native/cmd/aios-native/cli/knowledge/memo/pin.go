package memo

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (c *command) pin(argv []string) error {
	if len(argv) < 2 || argv[1] == "" {
		return usage("Usage: memo pin <show|set|add|status> ...")
	}
	action := text16.RootLower(argv[1])
	if action == "show" || action == "status" {
		storage, err := c.storage()
		if err != nil {
			return err
		}
		content, err := c.s.ReadPinned(storage, c.space)
		if err != nil {
			return err
		}
		if trim(content) == "" {
			content, err = readText(filepath.Join(c.legacyDir(c.space), "pinned.md"))
			if err != nil {
				return err
			}
		}
		if action == "show" {
			if trim(content) == "" {
				c.log("(none)")
				return nil
			}
			if store.LengthUTF16(content) > 12000 {
				content = store.SliceUTF16(content, 0, 12000) + "\n[truncated]"
			}
			c.log(trimEnd(content))
			return nil
		}
		r := store.RenderPinned(content, c.pinnedMax)
		line := fmt.Sprintf("pinned %s: %d/%d chars, remaining %d", c.space, r.Chars, r.MaxChars, r.Remaining)
		if r.Truncated {
			line += ", truncated"
		}
		c.log(line)
		if r.EntriesDropped > 0 {
			c.log(fmt.Sprintf("  lane holds %d chars / %d entries; %d are outside the served window", store.LengthUTF16(store.NormalizePinnedContent(content)), r.EntriesTotal, r.EntriesDropped))
			c.log(`  to trim the lane: memo pin set "<curated text>" (replaces the lane) or raise WORKSPACE_MEMORY_PINNED_MAX_CHARS`)
		}
		return nil
	}
	text := trim(strings.Join(argv[2:], " "))
	if text == "" {
		return usage("pin set/add requires text")
	}
	if err := safe(text, "pinned workspace memory"); err != nil {
		return err
	}
	storage, err := c.storage()
	if err != nil {
		return err
	}
	if action != "set" && action != "add" {
		return usage("Unknown pin action: " + argv[1])
	}
	if action == "add" {
		existing, err := c.s.ReadPinned(storage, c.space)
		if err != nil {
			return err
		}
		if existing = trimEnd(existing); existing != "" {
			text = existing + "\n\n" + text
		}
	}
	if err := capacity(text, c.pinnedMax, "pinned workspace memory"); err != nil {
		return err
	}
	if _, err := c.s.WritePinned(c.ctx, store.PinnedOptions{Storage: storage, Space: c.space, Content: text}); err != nil {
		return err
	}
	if err := c.mirrorPinned(text); err != nil {
		return err
	}
	if action == "set" {
		c.log("Pinned memory updated.")
	} else {
		c.log("Pinned memory appended.")
	}
	return nil
}

func (c *command) checkpoint(argv []string) error {
	text := trim(strings.Join(argv[1:], " "))
	if text == "" {
		return usage(`Usage: memo checkpoint "<durable takeaway>"`)
	}
	entry := "[checkpoint] " + text
	// Unlike pin, checkpoint deliberately resolves strict active storage, writes
	// default space, and performs no safety/capacity check or legacy mirror.
	if _, err := c.s.AppendPinned(c.ctx, store.PinnedOptions{Content: entry}); err != nil {
		return err
	}
	content, err := c.s.ReadPinned("", "")
	if err != nil {
		return err
	}
	r := store.PinnedServeReceipt(content, c.pinnedMax)
	status := "written but NOT served"
	if r.Served {
		status = "pinned and served"
	}
	c.log("Checkpoint " + status + ": " + store.SliceUTF16(entry, 0, 60))
	line := fmt.Sprintf("  pinned window %d/%d chars | %d/%d entries served", r.Chars, r.MaxChars, r.EntriesIncluded, r.EntriesTotal)
	if r.EntriesDropped > 0 {
		line += fmt.Sprintf(" | %d older entries not injected", r.EntriesDropped)
	}
	c.log(line)
	if !r.Served {
		c.log("  WARN: this checkpoint does not fit the served window, so it will not be injected. Shorten it, raise WORKSPACE_MEMORY_PINNED_MAX_CHARS, or trim the lane.")
	}
	return nil
}
