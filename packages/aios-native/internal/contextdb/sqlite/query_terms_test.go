package sqlite

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildFTSQueryStopwordsPhrasesAndUnknownColumns(t *testing.T) {
	t.Setenv("AIOS_FTS5_STOPWORDS", "none")
	compiled := buildFTSQuery("events", `the "exact phrase" bogus:value text:deploy`, nil)
	if !strings.Contains(compiled.match, `"exact phrase"`) {
		t.Fatalf("quoted phrase not preserved: %s", compiled.match)
	}
	if !strings.Contains(compiled.match, "the*") {
		t.Fatalf("stopwords=none should keep every term: %s", compiled.match)
	}
	if strings.Contains(compiled.match, "bogus:") {
		t.Fatalf("unknown column prefix survived: %s", compiled.match)
	}
	if !strings.Contains(compiled.match, "text:value*") && !strings.Contains(compiled.match, "value*") {
		t.Fatalf("unknown prefix should keep term: %s", compiled.match)
	}
	if !strings.Contains(compiled.match, "text:deploy*") {
		t.Fatalf("known column prefix dropped: %s", compiled.match)
	}
}

func TestBuildFTSQueryDefaultStopwordsAndConfigOverride(t *testing.T) {
	t.Setenv("AIOS_FTS5_STOPWORDS", "")
	if got := buildFTSQuery("events", "the memory of 项目", nil).match; strings.Contains(got, "the*") || strings.Contains(got, "of*") || !strings.Contains(got, "memory*") {
		t.Fatalf("default stopword filtering failed: %s", got)
	}
	t.Setenv("AIOS_FTS5_STOPWORDS", "custom, deploy")
	got := buildFTSQuery("events", "custom deploy memory", nil)
	if strings.Contains(got.match, "custom*") || strings.Contains(got.match, "deploy*") || !strings.Contains(got.match, "memory*") {
		t.Fatalf("configured stopwords not applied: %s", got.match)
	}
	quoted := buildFTSQuery("events", `"the deploy"`, nil)
	if !reflect.DeepEqual(quoted.tokens, []string{"the deploy"}) || !strings.Contains(quoted.match, `"the deploy"`) {
		t.Fatalf("quoted phrase should bypass stopwords: %+v", quoted)
	}
	t.Setenv("AIOS_FTS5_STOPWORDS", "")
	onlyStop := buildFTSQuery("events", "the and", nil)
	if !onlyStop.hadTerms || len(onlyStop.tokens) != 0 || onlyStop.match != "" {
		t.Fatalf("stopword-only query must be distinguished from empty tokenization: %+v", onlyStop)
	}
	noTerms := buildFTSQuery("events", "!!! a I", nil)
	if noTerms.hadTerms || len(noTerms.tokens) != 0 {
		t.Fatalf("punctuation/single-char query should remain no-term fallback: %+v", noTerms)
	}
}
