package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

func NewService(workspace string) (mcp.Service, error) {
	data, err := store.Open(store.Config{Workspace: workspace})
	if err != nil {
		return mcp.Service{}, err
	}
	return mcp.Service{Name: "aios-memory", Version: "1.0.0", Tools: tools, Call: func(ctx context.Context, name string, raw json.RawMessage) (any, *mcp.RPCError) {
		if name != "memory_recall" && name != "memory_write" && name != "memory_checkpoint" {
			return nil, &mcp.RPCError{Code: -32601, Message: "Unknown tool: " + name}
		}
		args := map[string]any{}
		if len(raw) != 0 && string(raw) != "null" {
			var value any
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			err := dec.Decode(&value)
			if err != nil {
				result := textResult("memory tool error: invalid tool arguments")
				result["isError"] = true
				return result, nil
			}
			// Legacy JS property access on primitive/array arguments yields no
			// named tool fields, so the normal required-field errors still apply.
			if object, ok := value.(map[string]any); ok {
				args = object
			}
		}
		result, err := callMemory(ctx, data, name, args)
		if err != nil {
			result = textResult("memory tool error: " + err.Error())
			result["isError"] = true
		}
		return result, nil
	}}, nil
}

func textResult(text any) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
}

func callMemory(ctx context.Context, data *store.Store, name string, args map[string]any) (map[string]any, error) {
	if name == "memory_recall" {
		query := textArgument(args["query"])
		if query == "" {
			return nil, errors.New("query is required")
		}
		value, exists := args["limit"]
		rows, err := recall.Search(ctx, data, recall.Options{Query: query, Limit: recallLimit(value, exists), Space: "default"})
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return textResult("No memory hits for this query."), nil
		}
		output := wireText(nil).appendString("## AIOS MEMORY RECALL\n")
		for i, row := range rows {
			source := row.Source
			if source == "" {
				source = "memory"
			}
			if i > 0 {
				output = output.appendString("\n")
			}
			output = output.appendString(fmt.Sprintf("%d. [%s] (score %.3f) ", i+1, source, row.Score))
			if row.TextUTF16 != nil {
				output = append(output, clippedUnits(row.TextUTF16, 400)...)
			} else {
				output = append(output, clippedText(row.Text, 400)...)
			}
		}
		return textResult(output), nil
	}
	text := textArgument(args["text"])
	if text == "" {
		return nil, errors.New("text is required")
	}
	storage, err := data.ActiveStorage()
	if err != nil {
		return nil, err
	}
	if name == "memory_write" {
		agent := "mcp-memory"
		if jsTruthy(args["agent"]) {
			agent = jsString(args["agent"])
		}
		event, err := data.Append(ctx, map[string]any{"storage": storage, "space": "default", "text": text, "scope": "project_shared", "agent": agent})
		if err != nil {
			return nil, err
		}
		_ = data.MarkWorkspaceSeen()
		id := textArgument(event["eventId"])
		if id == "" {
			id = textArgument(event["id"])
		}
		if id == "" {
			id = "ok"
		}
		return textResult(messageWithClip("Memo stored: "+id+" — ", text, 200, "")), nil
	}
	_, err = data.AppendPinned(ctx, store.PinnedOptions{Storage: storage, Space: "default", Content: "[checkpoint] " + text})
	if err != nil {
		return nil, err
	}
	_ = data.MarkWorkspaceSeen()
	pinned, err := data.ReadPinned(storage, "default")
	if err != nil {
		return nil, err
	}
	receipt := store.PinnedServeReceipt(pinned, 5000)
	window := fmt.Sprintf("window %d/%d chars, %d/%d entries served", receipt.Chars, receipt.MaxChars, receipt.EntriesIncluded, receipt.EntriesTotal)
	if receipt.Served {
		return textResult(messageWithClip("Checkpoint pinned and served: ", text, 200, " ("+window+")")), nil
	}
	suffix := fmt.Sprintf(" (%s, %d older entries not injected) — it will not appear in recall until the lane is trimmed", window, receipt.EntriesDropped)
	return textResult(messageWithClip("Checkpoint written but NOT served: ", text, 200, suffix)), nil
}
