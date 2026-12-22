package index

import (
	"strings"
	"testing"
)

func TestBuildFTSMatchPhrasesColumnsStopwords(t *testing.T) {
	t.Setenv("AIOS_FTS5_STOPWORDS", "default")
	match := buildFTSMatch(`"exact phrase" bogus:value text:deploy the`)
	if !strings.Contains(match, `"exact phrase"`) {
		t.Fatalf("quoted phrase lost: %s", match)
	}
	if strings.Contains(match, "bogus") || strings.Contains(match, "col:") {
		t.Fatalf("unknown column prefix leaked: %s", match)
	}
	if !strings.Contains(match, `text:"deploy"`) {
		t.Fatalf("known column prefix lost: %s", match)
	}
	if !strings.Contains(match, `"value"`) {
		t.Fatalf("unknown prefix should keep term: %s", match)
	}
	if strings.Contains(match, `"the"`) {
		t.Fatalf("default stopword survived: %s", match)
	}
	t.Setenv("AIOS_FTS5_STOPWORDS", "custom deploy")
	custom := buildFTSMatch("custom deploy memory")
	if strings.Contains(custom, "custom") || strings.Contains(custom, "deploy") || !strings.Contains(custom, "memory") {
		t.Fatalf("custom stopwords not applied: %s", custom)
	}
	t.Setenv("AIOS_FTS5_STOPWORDS", "none")
	none := buildFTSMatch("the deploy")
	if !strings.Contains(none, `"the"`) || !strings.Contains(none, `"deploy"`) {
		t.Fatalf("stopwords=none should keep all terms: %s", none)
	}
}
