package transcripts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

type parseState struct {
	session string
}

func extractText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			switch block := item.(type) {
			case string:
				if text := strings.TrimSpace(block); text != "" {
					parts = append(parts, text)
				}
			case map[string]any:
				kind, _ := block["type"].(string)
				if kind == "thinking" || kind == "tool_use" || kind == "tool_result" || kind == "reasoning" {
					continue
				}
				if text, ok := block["text"].(string); ok && strings.TrimSpace(text) != "" {
					parts = append(parts, strings.TrimSpace(text))
				}
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	case map[string]any:
		if text, ok := typed["text"].(string); ok {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func parseJSONLRecord(client string, line []byte, source string, lineNo int, state *parseState) []Record {
	var obj map[string]any
	if json.Unmarshal(line, &obj) != nil {
		return nil
	}
	switch strings.ToLower(client) {
	case "claude", "claude-code":
		return parseClaude(obj, source, lineNo, state)
	case "codex", "codex-cli":
		return parseCodex(obj, source, lineNo, state)
	case "gemini", "gemini-cli":
		return parseGemini(obj, source, lineNo, state)
	default:
		return nil
	}
}

func parseClaude(obj map[string]any, source string, lineNo int, state *parseState) []Record {
	if session := strings.TrimSpace(stringField(obj, "sessionId")); session != "" {
		state.session = session
	}
	kind := strings.TrimSpace(stringField(obj, "type"))
	if kind != "user" && kind != "assistant" {
		return nil
	}
	message, ok := obj["message"].(map[string]any)
	if !ok {
		return nil
	}
	role := strings.TrimSpace(stringField(message, "role"))
	if role == "" {
		role = kind
	}
	text := extractText(message["content"])
	if text == "" {
		return nil
	}
	return []Record{{
		Client: "claude", SessionID: state.session, Role: role, Text: text,
		Timestamp: stringField(obj, "timestamp"), Source: source, Line: lineNo,
	}}
}

func parseCodex(obj map[string]any, source string, lineNo int, state *parseState) []Record {
	kind := strings.TrimSpace(stringField(obj, "type"))
	if kind == "session_meta" {
		if payload, ok := obj["payload"].(map[string]any); ok {
			if session := strings.TrimSpace(stringField(payload, "session_id")); session != "" {
				state.session = session
			} else if session := strings.TrimSpace(stringField(payload, "id")); session != "" {
				state.session = session
			}
		}
		return nil
	}
	role, text, timestamp := "", "", stringField(obj, "timestamp")
	if kind == "response_item" {
		payload, ok := obj["payload"].(map[string]any)
		if !ok || stringField(payload, "type") != "message" {
			return nil
		}
		role = strings.TrimSpace(stringField(payload, "role"))
		text = extractText(payload["content"])
	} else if kind == "" {
		role = strings.TrimSpace(stringField(obj, "role"))
		text = extractText(obj["content"])
	}
	if role != "user" && role != "assistant" {
		return nil
	}
	if role == "developer" || role == "system" || text == "" {
		return nil
	}
	return []Record{{
		Client: "codex", SessionID: state.session, Role: role, Text: text,
		Timestamp: timestamp, Source: source, Line: lineNo,
	}}
}

func parseGemini(obj map[string]any, source string, lineNo int, state *parseState) []Record {
	if session := strings.TrimSpace(stringField(obj, "sessionId")); session != "" {
		state.session = session
	}
	var messages []any
	if set, ok := obj["$set"].(map[string]any); ok {
		messages, _ = set["messages"].([]any)
	} else if direct, ok := obj["messages"].([]any); ok {
		messages = direct
	}
	out := make([]Record, 0, len(messages))
	for _, item := range messages {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(stringField(message, "type")))
		if role == "gemini" || role == "model" {
			role = "assistant"
		}
		if role != "user" && role != "assistant" {
			continue
		}
		text := extractText(message["content"])
		if text == "" {
			continue
		}
		id := strings.TrimSpace(stringField(message, "id"))
		event := ""
		if id != "" {
			event = eventID("gemini", state.session, id, role, text)
		}
		out = append(out, Record{
			EventID: event, Client: "gemini", SessionID: state.session, Role: role, Text: text,
			Timestamp: stringField(message, "timestamp"), Source: source, Line: lineNo,
		})
	}
	return out
}

func stringField(obj map[string]any, key string) string {
	value, _ := obj[key].(string)
	return value
}

func syncPlainJSONL(client, path string, prev Cursor, maxBytes int, now func() time.Time) ([]Record, []Loss, Cursor, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, prev, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, prev, err
	}
	offset := prev.Offset
	if offset < 0 || offset > info.Size() {
		offset = 0
		prev.Line = 0
		prev.Session = ""
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, nil, prev, err
	}
	reader := bufio.NewReaderSize(file, 64*1024)
	state := &parseState{session: prev.Session}
	source := filepath.ToSlash(path)
	var records []Record
	var losses []Loss
	lineNo := prev.Line
	for {
		line, consumed, complete, tooLarge, readErr := readLineLimited(reader, maxBytes)
		if readErr != nil {
			return records, losses, prev, readErr
		}
		if consumed == 0 {
			break
		}
		offset += consumed
		lineNo++
		if tooLarge {
			losses = append(losses, Loss{Client: client, Source: source, Reason: "record_too_large", Line: lineNo, Bytes: int(consumed), Recorded: now().UTC().Format(time.RFC3339)})
		} else if len(bytes.TrimSpace(line)) > 0 {
			if !complete {
				losses = append(losses, Loss{Client: client, Source: source, Reason: "truncated_line", Line: lineNo, Bytes: len(line), Recorded: now().UTC().Format(time.RFC3339)})
			} else if !json.Valid(line) {
				losses = append(losses, Loss{Client: client, Source: source, Reason: "parse_error", Line: lineNo, Bytes: len(line), Recorded: now().UTC().Format(time.RFC3339)})
			} else {
				for _, row := range parseJSONLRecord(client, line, source, lineNo, state) {
					if row.SessionID == "" {
						row.SessionID = stem(path)
					}
					records = append(records, row)
				}
			}
		}
		if !complete {
			break
		}
	}
	next := prev
	next.Offset = offset
	next.Line = lineNo
	next.Session = state.session
	next.Kind = "jsonl"
	return records, losses, next, nil
}

func syncZstdJSONL(client, path string, prev Cursor, maxBytes int, now func() time.Time) ([]Record, []Loss, Cursor, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, prev, err
	}
	defer file.Close()
	decoder, err := zstd.NewReader(file, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, nil, prev, err
	}
	defer decoder.Close()
	reader := bufio.NewReaderSize(decoder, 64*1024)
	state := &parseState{session: prev.Session}
	source := filepath.ToSlash(path)
	var records []Record
	var losses []Loss
	lineNo := 0
	for {
		line, consumed, complete, tooLarge, readErr := readLineLimited(reader, maxBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return records, losses, prev, readErr
		}
		if consumed == 0 {
			break
		}
		lineNo++
		if lineNo <= prev.Line {
			if !complete {
				break
			}
			continue
		}
		if tooLarge {
			losses = append(losses, Loss{Client: client, Source: source, Reason: "record_too_large", Line: lineNo, Bytes: int(consumed), Recorded: now().UTC().Format(time.RFC3339)})
		} else if len(bytes.TrimSpace(line)) > 0 {
			if !complete {
				losses = append(losses, Loss{Client: client, Source: source, Reason: "truncated_line", Line: lineNo, Bytes: len(line), Recorded: now().UTC().Format(time.RFC3339)})
			} else if !json.Valid(line) {
				losses = append(losses, Loss{Client: client, Source: source, Reason: "parse_error", Line: lineNo, Bytes: len(line), Recorded: now().UTC().Format(time.RFC3339)})
			} else {
				for _, row := range parseJSONLRecord(client, line, source, lineNo, state) {
					if row.SessionID == "" {
						row.SessionID = stem(path)
					}
					records = append(records, row)
				}
			}
		}
		if !complete {
			break
		}
	}
	next := prev
	next.Offset = 0
	next.Line = lineNo
	next.Session = state.session
	next.Kind = "jsonl.zst"
	return records, losses, next, nil
}

func stem(path string) string {
	base := filepath.Base(path)
	for _, suffix := range []string{".jsonl.zst", ".jsonl", ".zst"} {
		if strings.HasSuffix(strings.ToLower(base), suffix) {
			return base[:len(base)-len(suffix)]
		}
	}
	return base
}
