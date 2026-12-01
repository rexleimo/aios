package recall

import (
	"os"
	"path/filepath"
	"strings"

	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	search "github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func slice(value string, length int) string {
	units := text16.Units(value)
	return text16.FromUnits(units[:min(length, len(units))])
}

// 中文注释：impression 是 hook 的派生遥测；根路径由 ContextDB owner 解析，失败不阻塞用户回合。
func impressions(input Request, rows []search.Result, query string) {
	store, err := contextstore.Open(contextstore.Config{Workspace: input.Root})
	if err != nil {
		return
	}
	defer store.Close()
	target := filepath.Join(store.Root, "telemetry", "memory-recall-feedback.jsonl")
	data := []byte{}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Source != "memory" || !strings.HasPrefix(row.EventID, "memo:") || seen[row.EventID] {
			continue
		}
		seen[row.EventID] = true
		record := p.Object("schemaVersion", 1, "kind", "aios.memory-recall-feedback", "at", p.Now(), "signal", "impression", "query", slice(query, 300), "sessionId", slice(input.SessionID, 120), "agent", slice(text16.RootLower(input.Agent), 60), "eventId", row.EventID)
		data = append(data, append(p.Bytes(record, 0), '\n')...)
	}
	if len(data) == 0 {
		return
	}
	if os.MkdirAll(filepath.Dir(target), 0700) != nil {
		return
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	_, _ = file.Write(data)
	_ = file.Close()
}
