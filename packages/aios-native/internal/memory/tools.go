package memory

var tools = []any{
	map[string]any{
		"name":        "memory_recall",
		"description": "Recall relevant AIOS project memory (memo events, contextdb, plans) for a task. Call this at session start, on resume phrases, and before planning.",
		"inputSchema": map[string]any{
			"type": "object", "properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search text"},
				"limit": map[string]any{"type": "number", "description": "Max results (default 5)"},
			}, "required": []string{"query"},
		},
	},
	map[string]any{
		"name":        "memory_write",
		"description": "Append a durable conclusion/fix/preference to AIOS memo. Call when the turn produced a confirmed fact worth remembering.",
		"inputSchema": map[string]any{
			"type": "object", "properties": map[string]any{
				"text":  map[string]any{"type": "string", "description": "One-line durable takeaway"},
				"agent": map[string]any{"type": "string", "description": "Client/agent label (optional)"},
			}, "required": []string{"text"},
		},
	},
	map[string]any{
		"name":        "memory_checkpoint",
		"description": "Append a pinned checkpoint memo visible in the session-start recall surface. Call before claiming a milestone complete.",
		"inputSchema": map[string]any{
			"type": "object", "properties": map[string]any{
				"text": map[string]any{"type": "string", "description": "Checkpoint summary"},
			}, "required": []string{"text"},
		},
	},
}
