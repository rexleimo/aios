package mcp

import (
	"net/http"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

// Preset requires the real canonical search entry supplied by composition. It
// never advertises a command merely because a path or a registration exists.
type Preset struct{ Entry func() (any, error) }

func (p Preset) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.Entry == nil {
		wire.JSON(w, 503, map[string]any{"ok": false, "error": "当前 AIOS 运行时没有安装 DeepSeek Search MCP 入口。"}, true)
		return
	}
	entry, err := p.Entry()
	if err != nil {
		wire.JSON(w, 503, map[string]any{"ok": false, "error": err.Error()}, true)
		return
	}
	wire.JSON(w, 200, map[string]any{"ok": true, "preset": map[string]any{"name": "aios-search", "entry": entry, "requiredEnv": []string{"DEEPSEEK_API_KEY"}, "description": "本机 MCP 提供 DeepSeek Search / Fetch，不依赖生成模型，也不会替换客户端所有原生搜索。", "costNotice": "DeepSeek 文档价：成功且非空的 Search / Fetch 每千次各人民币 5 元（英文站美元 0.75）；count 不影响单次价格，生成模型 token 另计，以官方现价为准。预览和安装不调用付费接口。"}}, true)
}
