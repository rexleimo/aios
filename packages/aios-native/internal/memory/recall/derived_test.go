package recall

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

func TestDerivedIndexRebuildAfterDeleteAndCorruption(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "text": "项目记忆 alpha deployment pipeline"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "text": "项目记忆 beta release checklist"}); err != nil {
		t.Fatal(err)
	}
	query := func() []string {
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha deployment", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, row := range rows {
			out = append(out, str(row["eventId"]))
		}
		return out
	}
	before := query()
	if len(before) != 1 {
		t.Fatalf("expected one match, got %v", before)
	}
	indexPath := filepath.Join(s.MemoRoot, ".derived", "index.sqlite")
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("derived index not created at %s: %v", indexPath, err)
	}
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(indexPath + "-wal")
	_ = os.Remove(indexPath + "-shm")
	afterDelete := query()
	if len(afterDelete) != len(before) || afterDelete[0] != before[0] {
		t.Fatalf("delete rebuild drift: before=%v after=%v", before, afterDelete)
	}
	if err := os.WriteFile(indexPath, []byte("not a sqlite database"), 0644); err != nil {
		t.Fatal(err)
	}
	afterCorrupt := query()
	if len(afterCorrupt) != len(before) || afterCorrupt[0] != before[0] {
		t.Fatalf("corruption rebuild drift: before=%v after=%v", before, afterCorrupt)
	}
}

func TestDerivedIndexTracksAccessAndCJKCoverage(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	row, err := s.Append(ctx, map[string]any{"storage": "file", "text": "部署流程与发布检查清单"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "部署流程", Limit: 3, Space: "default"}}); err != nil {
		t.Fatal(err)
	}
	idx, err := memindex.Open(s.MemoRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	ids, err := idx.SearchIDs(ctx, "发布检查", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != str(row["eventId"]) {
		t.Fatalf("CJK bigram search mismatch: %v", ids)
	}
	stats, err := idx.AccessStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats[str(row["eventId"])].Count < 1 {
		t.Fatalf("access_count not recorded: %+v", stats)
	}
}

func TestDerivedSearchExcludesSupersededBeforeCandidateLimit(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	old, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha launch checklist obsolete"})
	if err != nil {
		t.Fatal(err)
	}
	oldID := str(old["eventId"])
	if _, err := s.Append(ctx, map[string]any{
		"storage": "file", "space": "default", "text": "beta replacement note without query words",
		"supersedes": []string{oldID},
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 90; i++ {
		if _, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": fmt.Sprintf("unrelated filler note %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha launch", Limit: 10, Space: "default"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if str(row["eventId"]) == oldID {
			t.Fatalf("superseded event revived: %v", row)
		}
	}
}

func TestDerivedSearchFiltersSpaceBeforeCandidateLimit(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	for i := 0; i < 80; i++ {
		if _, err := s.Append(ctx, map[string]any{
			"storage": "file", "space": "default",
			"text": fmt.Sprintf("sharedneedle sharedneedle sharedneedle sharedneedle filler %d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := s.Append(ctx, map[string]any{"storage": "file", "space": "alt", "text": fmt.Sprintf("sharedneedle alt note %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "sharedneedle", Limit: 10, Space: "alt"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("alt space starved: got %d rows", len(rows))
	}
	for _, row := range rows {
		if str(row["spaceKey"]) != "alt" {
			t.Fatalf("non-alt row leaked: %v", row)
		}
	}
}
