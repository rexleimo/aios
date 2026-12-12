package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/usage"
)

const maxSSEScanToken = 1 << 20 // 1 MiB max SSE line

type sseFrame struct{ Event, Data string }

// StreamResponse relays an upstream SSE stream to w, translating frames when
// from != to and aborting immediately if ctx is cancelled (zero goroutine leaks).
func StreamResponse(ctx context.Context, w http.ResponseWriter, upstream io.ReadCloser, from, to registry.Protocol, model string, maskStore *MaskStore) error {
	return streamResponse(ctx, w, upstream, from, to, model, maskStore, nil)
}

func streamResponse(ctx context.Context, w http.ResponseWriter, upstream io.ReadCloser, from, to registry.Protocol, model string, maskStore *MaskStore, observer *usage.Observer) error {
	stopCancel := context.AfterFunc(ctx, func() { _ = upstream.Close() })
	defer stopCancel()
	defer upstream.Close()
	for k, v := range map[string]string{"Content-Type": "text/event-stream; charset=utf-8", "Cache-Control": "no-cache", "Connection": "keep-alive", "X-Accel-Buffering": "no"} {
		w.Header().Set(k, v)
	}
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	flush()
	if from == to {
		return relayPassthroughSSE(ctx, w, flush, upstream, maskStore, observer)
	}
	return relayTranslatedSSE(ctx, w, flush, upstream, from, to, model, maskStore, observer)
}

func relayPassthroughSSE(ctx context.Context, w io.Writer, flush func(), upstream io.Reader, maskStore *MaskStore, observer *usage.Observer) error {
	reader := bufio.NewReaderSize(upstream, 4096)
	masked := maskStore != nil && maskStore.Len() > 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Borrow the reader buffer for normal events. Reassemble long lines
		// before unmasking so a split placeholder cannot escape restoration.
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			prefix := bytes.Clone(line)
			var tail []byte
			tail, err = reader.ReadBytes('\n')
			line = append(prefix, tail...)
		}
		if len(line) > 0 {
			if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
				observer.Observe(data, true)
			}
			if masked {
				line = []byte(UnmaskText(string(line), maskStore))
			}
			if _, wErr := w.Write(line); wErr != nil {
				return wErr
			}
			if bytes.Equal(line, []byte("\n")) || bytes.Equal(line, []byte("\r\n")) {
				flush()
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) && ctx.Err() == nil {
				flush()
				return nil
			}
			return firstErr(ctx.Err(), err)
		}
	}
}

func relayTranslatedSSE(ctx context.Context, w io.Writer, flush func(), upstream io.Reader, from, to registry.Protocol, model string, maskStore *MaskStore, observer *usage.Observer) error {
	scanner := bufio.NewScanner(upstream)
	scanner.Buffer(make([]byte, 4096), maxSSEScanToken)
	emitter := newSSEEmitter(w, flush, to, model, maskStore)
	var eventName string
	var dataLines []string
	dispatch := func() error {
		if len(dataLines) == 0 {
			eventName = ""
			return nil
		}
		frame := sseFrame{Event: eventName, Data: strings.Join(dataLines, "\n")}
		observer.Observe([]byte(frame.Data), true)
		eventName, dataLines = "", dataLines[:0]
		return emitter.consume(from, frame)
	}
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
		} else if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := firstErr(ctx.Err(), scanner.Err()); err != nil {
		return err
	}
	return firstErr(dispatch(), emitter.finish("stop"))
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

type toolStreamState struct {
	blockIndex, toolIndex int
	id, name              string
	opened                bool
	args                  strings.Builder
}
type sseEmitter struct {
	w                             io.Writer
	flush                         func()
	target                        registry.Protocol
	model, id, stopReason         string
	maskStore                     *MaskStore
	created                       int64
	started, finished, textOpened bool
	nextBlockIndex, textBlockIdx  int
	textContent                   strings.Builder
	openBlocks                    []int
	tools                         map[int]*toolStreamState
	seq, inputTokens, outputToks  int
}

func newSSEEmitter(w io.Writer, flush func(), target registry.Protocol, model string, maskStore *MaskStore) *sseEmitter {
	return &sseEmitter{
		w: w, flush: flush, target: target, model: model, maskStore: maskStore,
		id: fmt.Sprintf("gw_stream_%d", time.Now().UnixNano()), created: time.Now().Unix(),
		textBlockIdx: -1, tools: map[int]*toolStreamState{}, stopReason: "stop",
	}
}

func (e *sseEmitter) writeEvent(event string, payload M) error {
	if e.target == registry.Responses {
		payload["sequence_number"] = e.seq
		e.seq++
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	prefix := ""
	if event != "" {
		prefix = "event: " + event + "\n"
	}
	if _, err := io.WriteString(e.w, prefix+"data: "+UnmaskText(string(data), e.maskStore)+"\n\n"); err != nil {
		return err
	}
	e.flush()
	return nil
}

func (e *sseEmitter) chatChunk(delta M, finish any) error {
	return e.writeEvent("", M{"id": e.id, "object": "chat.completion.chunk", "created": e.created, "model": e.model, "choices": A{M{"index": 0, "delta": delta, "finish_reason": finish}}})
}

func (e *sseEmitter) ensureStarted(id string) error {
	if e.started {
		return nil
	}
	e.started, e.id = true, firstNonEmpty(id, e.id)
	switch e.target {
	case registry.Claude:
		return e.writeEvent("message_start", M{"type": "message_start", "message": M{
			"id": e.id, "type": "message", "role": "assistant", "model": e.model, "content": A{},
			"usage": M{"input_tokens": e.inputTokens, "output_tokens": 0},
		}})
	case registry.Chat:
		return e.chatChunk(M{"role": "assistant", "content": ""}, nil)
	case registry.Responses:
		resp := e.responsesEnvelope("in_progress")
		return firstErr(e.writeEvent("response.created", M{"type": "response.created", "response": resp}),
			e.writeEvent("response.in_progress", M{"type": "response.in_progress", "response": resp}))
	}
	return nil
}

func (e *sseEmitter) emitTextDelta(delta string) error {
	if delta == "" {
		return nil
	}
	if err := e.ensureStarted(""); err != nil {
		return err
	}
	e.textContent.WriteString(delta)
	switch e.target {
	case registry.Claude:
		var err error
		if !e.textOpened {
			e.textOpened, e.textBlockIdx = true, e.nextBlockIndex
			e.nextBlockIndex++
			e.openBlocks = append(e.openBlocks, e.textBlockIdx)
			err = e.writeEvent("content_block_start", M{"type": "content_block_start", "index": e.textBlockIdx, "content_block": M{"type": "text", "text": ""}})
		}
		return firstErr(err, e.writeEvent("content_block_delta", M{"type": "content_block_delta", "index": e.textBlockIdx, "delta": M{"type": "text_delta", "text": delta}}))
	case registry.Chat:
		return e.chatChunk(M{"content": delta}, nil)
	case registry.Responses:
		var err error
		if !e.textOpened {
			e.textOpened, e.textBlockIdx = true, e.nextBlockIndex
			e.nextBlockIndex++
			err = firstErr(
				e.writeEvent("response.output_item.added", M{"type": "response.output_item.added", "output_index": e.textBlockIdx, "item": M{"id": "msg_0", "type": "message", "status": "in_progress", "role": "assistant", "content": A{}}}),
				e.writeEvent("response.content_part.added", M{"type": "response.content_part.added", "item_id": "msg_0", "output_index": e.textBlockIdx, "content_index": 0, "part": M{"type": "output_text", "text": "", "annotations": A{}}}),
			)
		}
		return firstErr(err, e.writeEvent("response.output_text.delta", M{"type": "response.output_text.delta", "item_id": "msg_0", "output_index": e.textBlockIdx, "content_index": 0, "delta": delta}))
	}
	return nil
}

func (e *sseEmitter) emitToolDelta(idx int, id, name, argsFrag string) error {
	if err := e.ensureStarted(""); err != nil {
		return err
	}
	st, ok := e.tools[idx]
	if !ok {
		st = &toolStreamState{blockIndex: e.nextBlockIndex, toolIndex: len(e.tools)}
		e.nextBlockIndex++
		e.tools[idx] = st
	}
	st.id, st.name = firstNonEmpty(id, st.id), firstNonEmpty(name, st.name)
	var startErr error
	if !st.opened && (st.id != "" || st.name != "") {
		st.opened = true
		e.openBlocks = append(e.openBlocks, st.blockIndex)
		if e.target == registry.Claude {
			startErr = e.writeEvent("content_block_start", M{"type": "content_block_start", "index": st.blockIndex, "content_block": M{"type": "tool_use", "id": st.id, "name": st.name, "input": M{}}})
		} else if e.target == registry.Chat {
			startErr = e.chatChunk(M{"tool_calls": A{M{"index": st.toolIndex, "id": st.id, "type": "function", "function": M{"name": st.name, "arguments": ""}}}}, nil)
		} else if e.target == registry.Responses {
			startErr = e.writeEvent("response.output_item.added", M{"type": "response.output_item.added", "output_index": st.blockIndex, "item": M{"id": fmt.Sprintf("fc_%d", st.blockIndex), "type": "function_call", "status": "in_progress", "call_id": st.id, "name": st.name, "arguments": ""}})
		}
	}
	if startErr != nil || argsFrag == "" {
		return startErr
	}
	st.args.WriteString(argsFrag)
	if e.target == registry.Claude {
		return e.writeEvent("content_block_delta", M{"type": "content_block_delta", "index": st.blockIndex, "delta": M{"type": "input_json_delta", "partial_json": argsFrag}})
	}
	if e.target == registry.Chat {
		return e.chatChunk(M{"tool_calls": A{M{"index": st.toolIndex, "function": M{"arguments": argsFrag}}}}, nil)
	}
	return e.writeEvent("response.function_call_arguments.delta", M{"type": "response.function_call_arguments.delta", "item_id": fmt.Sprintf("fc_%d", st.blockIndex), "output_index": st.blockIndex, "delta": argsFrag})
}

func (e *sseEmitter) consume(from registry.Protocol, frame sseFrame) error {
	if frame.Data == "[DONE]" {
		return e.finish(e.stopReason)
	}
	var obj M
	if err := json.Unmarshal([]byte(frame.Data), &obj); err != nil {
		return nil
	}
	switch from {
	case registry.Chat:
		if err := e.ensureStarted(asString(obj["id"])); err != nil {
			return err
		}
		if u := asMap(obj["usage"]); u != nil {
			e.inputTokens, e.outputToks = asInt(u["prompt_tokens"]), asInt(u["completion_tokens"])
		}
		choices := asSlice(obj["choices"])
		if len(choices) == 0 {
			return nil
		}
		ch, delta := asMap(choices[0]), asMap(asMap(choices[0])["delta"])
		if err := e.emitTextDelta(asString(delta["content"])); err != nil {
			return err
		}
		for _, rawCall := range asSlice(delta["tool_calls"]) {
			c, fn := asMap(rawCall), asMap(asMap(rawCall)["function"])
			if err := e.emitToolDelta(asInt(c["index"]), asString(c["id"]), asString(fn["name"]), asString(fn["arguments"])); err != nil {
				return err
			}
		}
		if reason := asString(ch["finish_reason"]); reason != "" {
			e.stopReason = mapChatFinish(reason)
			return e.finish(e.stopReason)
		}
	case registry.Claude:
		switch asString(obj["type"]) {
		case "message_start":
			msg := asMap(obj["message"])
			e.inputTokens = max(e.inputTokens, asInt(asMap(msg["usage"])["input_tokens"]))
			return e.ensureStarted(asString(msg["id"]))
		case "content_block_start":
			if blk := asMap(obj["content_block"]); asString(blk["type"]) == "tool_use" {
				return e.emitToolDelta(asInt(obj["index"]), asString(blk["id"]), asString(blk["name"]), "")
			} else {
				return e.emitTextDelta(asString(blk["text"]))
			}
		case "content_block_delta":
			if d := asMap(obj["delta"]); asString(d["type"]) == "text_delta" {
				return e.emitTextDelta(asString(d["text"]))
			} else if asString(d["type"]) == "input_json_delta" {
				return e.emitToolDelta(asInt(obj["index"]), "", "", asString(d["partial_json"]))
			}
		case "message_delta":
			e.outputToks = max(e.outputToks, asInt(asMap(obj["usage"])["output_tokens"]))
			if r := asString(asMap(obj["delta"])["stop_reason"]); r != "" {
				e.stopReason = mapClaudeStop(r)
			}
		case "message_stop":
			return e.finish(e.stopReason)
		}
	case registry.Responses:
		switch asString(obj["type"]) {
		case "response.created", "response.in_progress":
			return e.ensureStarted(asString(asMap(obj["response"])["id"]))
		case "response.output_item.added":
			if item := asMap(obj["item"]); asString(item["type"]) == "function_call" {
				return e.emitToolDelta(asInt(obj["output_index"]), asString(item["call_id"]), asString(item["name"]), asString(item["arguments"]))
			}
		case "response.output_text.delta":
			return e.emitTextDelta(asString(obj["delta"]))
		case "response.function_call_arguments.delta":
			return e.emitToolDelta(asInt(obj["output_index"]), "", "", asString(obj["delta"]))
		case "response.completed", "response.incomplete":
			u := asMap(asMap(obj["response"])["usage"])
			e.inputTokens, e.outputToks = max(e.inputTokens, asInt(u["input_tokens"])), max(e.outputToks, asInt(u["output_tokens"]))
			reason := "stop"
			if asString(obj["type"]) == "response.incomplete" {
				reason = "length"
			} else if len(e.tools) > 0 {
				reason = "tool"
			}
			return e.finish(reason)
		}
	}
	return nil
}

func (e *sseEmitter) finish(reason string) error {
	if e.finished {
		return nil
	}
	if err := e.ensureStarted(""); err != nil {
		return err
	}
	e.finished = true
	switch e.target {
	case registry.Claude:
		for _, idx := range e.openBlocks {
			if err := e.writeEvent("content_block_stop", M{"type": "content_block_stop", "index": idx}); err != nil {
				return err
			}
		}
		return firstErr(
			e.writeEvent("message_delta", M{"type": "message_delta", "delta": M{"stop_reason": toClaudeStop(reason)}, "usage": M{"output_tokens": e.outputToks}}),
			e.writeEvent("message_stop", M{"type": "message_stop"}),
		)
	case registry.Chat:
		if err := e.chatChunk(M{}, toChatFinish(reason)); err != nil {
			return err
		}
		_, err := io.WriteString(e.w, "data: [DONE]\n\n")
		e.flush()
		return err
	case registry.Responses:
		if e.textOpened {
			txt := e.textContent.String()
			_ = e.writeEvent("response.output_text.done", M{"type": "response.output_text.done", "item_id": "msg_0", "output_index": e.textBlockIdx, "content_index": 0, "text": txt})
			_ = e.writeEvent("response.output_item.done", M{"type": "response.output_item.done", "output_index": e.textBlockIdx, "item": M{"id": "msg_0", "type": "message", "status": "completed", "role": "assistant", "content": A{M{"type": "output_text", "text": txt, "annotations": A{}}}}})
		}
		status, evType := "completed", "response.completed"
		if reason == "length" {
			status, evType = "incomplete", "response.incomplete"
		}
		return e.writeEvent(evType, M{"type": evType, "response": e.responsesEnvelope(status)})
	}
	return nil
}

func (e *sseEmitter) responsesEnvelope(status string) M {
	output := A{}
	if status != "in_progress" {
		if e.textOpened {
			output = append(output, M{"id": "msg_0", "type": "message", "status": status, "role": "assistant", "content": A{M{"type": "output_text", "text": e.textContent.String(), "annotations": A{}}}})
		}
		for _, st := range e.tools {
			output = append(output, M{"id": fmt.Sprintf("fc_%d", st.blockIndex), "type": "function_call", "status": status, "call_id": st.id, "name": st.name, "arguments": st.args.String()})
		}
	}
	return M{"id": e.id, "object": "response", "created_at": e.created, "status": status, "model": e.model, "output": output, "usage": M{"input_tokens": e.inputTokens, "output_tokens": e.outputToks, "total_tokens": e.inputTokens + e.outputToks}}
}
