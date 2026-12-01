// SPDX-License-Identifier: LGPL-3.0-or-later
package sub2compat

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"unicode/utf8"
)

type Frame struct {
	Event string
	Data  []byte
}

func ClearFrames(frames []Frame) {
	for i := range frames {
		clear(frames[i].Data)
		frames[i].Data = nil
	}
}

type frameBuilder struct {
	frames     []Frame
	bytes, seq int
	failed     bool
}

func (b *frameBuilder) add(event string, value map[string]any) {
	if b.failed {
		return
	}
	if event != "" {
		value["type"] = event
	}
	if len(event) > 9 && event[:9] == "response." {
		value["sequence_number"] = b.seq
		b.seq++
	}
	raw, e := json.Marshal(value)
	if e != nil || len(raw)+len(event)+16 > MaximumEvent || len(b.frames) >= 1024 || len(raw)+len(event)+16 > (2<<20)-b.bytes {
		clear(raw)
		b.failed = true
		return
	}
	b.bytes += len(raw) + len(event) + 16
	b.frames = append(b.frames, Frame{event, raw})
}
func (b *frameBuilder) deltas(text string, emit func(string)) {
	for len(text) > 0 && !b.failed {
		n := min(2048, len(text))
		for n < len(text) && n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		if n == 0 {
			b.failed = true
			return
		}
		emit(text[:n])
		text = text[n:]
	}
}
func arrayOf(raw json.RawMessage) ([]json.RawMessage, error) {
	var a []json.RawMessage
	if json.Unmarshal(raw, &a) != nil || a == nil || len(a) > 128 {
		return nil, ErrProtocol
	}
	return a, nil
}
func anyOf(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

// Frames renders only a previously validated final document. All frames and
// terminal sizes are bounded and pre-encoded before any downstream success.
// This is explicitly buffered SSE, not an upstream incremental event transcript.
func (p Pair) Frames(raw []byte, includeUsage bool) ([]Frame, error) {
	if !p.Valid() {
		return nil, ErrProtocol
	}
	m, e := object(raw, MaximumResponse)
	if e != nil {
		return nil, e
	}
	b := frameBuilder{}
	switch p.Client {
	case Chat:
		e = b.chat(m, includeUsage)
	case Messages:
		e = b.messages(m)
	case Responses:
		e = b.responses(m)
	default:
		e = ErrProtocol
	}
	if e != nil || b.failed || len(b.frames) == 0 {
		ClearFrames(b.frames)
		return nil, ErrProtocol
	}
	return b.frames, nil
}
func (b *frameBuilder) chat(m map[string]json.RawMessage, include bool) error {
	choices, e := arrayOf(m["choices"])
	if e != nil || len(choices) != 1 {
		return ErrProtocol
	}
	choice, e := object(choices[0], MaximumResponse)
	if e != nil {
		return e
	}
	msg, e := object(choice["message"], MaximumResponse)
	if e != nil {
		return e
	}
	finish, e := stringOf(choice["finish_reason"])
	if e != nil {
		return e
	}
	if len(m["usage"]) == 0 {
		return ErrProtocol
	}
	chunk := func(delta map[string]any, reason any, usage bool) {
		v := map[string]any{"id": m["id"], "object": "chat.completion.chunk", "created": anyOf(m["created"]), "model": m["model"], "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": reason}}}
		if usage {
			v["choices"] = []any{}
			v["usage"] = m["usage"]
		}
		b.add("", v)
	}
	chunk(map[string]any{"role": "assistant", "content": ""}, nil, false)
	key := "content"
	text, e := stringOf(msg[key])
	if e != nil {
		key = "refusal"
		text, e = stringOf(msg[key])
		if e != nil {
			return e
		}
	}
	b.deltas(text, func(s string) { chunk(map[string]any{key: s}, nil, false) })
	chunk(map[string]any{}, finish, false)
	if include {
		chunk(nil, nil, true)
	}
	if len(b.frames) >= 1024 || b.bytes+16 > 2<<20 {
		b.failed = true
		return ErrProtocol
	}
	b.frames = append(b.frames, Frame{Data: []byte("[DONE]")})
	return nil
}
func (b *frameBuilder) messages(m map[string]json.RawMessage) error {
	content, e := arrayOf(m["content"])
	if e != nil {
		return e
	}
	usage, e := object(m["usage"], 1024)
	if e != nil {
		return e
	}
	b.add("message_start", map[string]any{"message": map[string]any{"id": m["id"], "type": "message", "role": "assistant", "model": m["model"], "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": usage}})
	for index, raw := range content {
		part, e := object(raw, MaximumResponse)
		if e != nil {
			return e
		}
		kind, e := stringOf(part["type"])
		if e != nil || kind != "text" {
			return ErrProtocol
		}
		text, e := stringOf(part["text"])
		if e != nil {
			return e
		}
		b.add("content_block_start", map[string]any{"index": index, "content_block": map[string]any{"type": "text", "text": ""}})
		b.deltas(text, func(s string) {
			b.add("content_block_delta", map[string]any{"index": index, "delta": map[string]any{"type": "text_delta", "text": s}})
		})
		b.add("content_block_stop", map[string]any{"index": index})
	}
	b.add("message_delta", map[string]any{"delta": map[string]any{"stop_reason": m["stop_reason"], "stop_sequence": anyOf(m["stop_sequence"])}, "usage": map[string]any{"output_tokens": usage["output_tokens"]}})
	b.add("message_stop", map[string]any{})
	return nil
}
func (b *frameBuilder) responses(m map[string]json.RawMessage) error {
	items, e := arrayOf(m["output"])
	if e != nil {
		return ErrProtocol
	}
	text, e := responseText(mustJSON(m), Responses)
	if e != nil {
		return e
	}
	var item map[string]json.RawMessage
	if len(items) == 1 {
		item, e = object(items[0], MaximumResponse)
		if e != nil {
			return e
		}
	} else {
		sum := sha256.Sum256(m["id"])
		item = map[string]json.RawMessage{}
		item["id"], _ = jsonBytes("msg_bridge_" + hex.EncodeToString(sum[:12]))
	}
	// BUFFERED text profiles retain text order while folding adjacent assistant
	// text-only parts into one local SSE message. No tool/reasoning item enters.
	part := map[string]any{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}
	item["type"] = json.RawMessage(`"message"`)
	item["role"] = json.RawMessage(`"assistant"`)
	item["status"] = m["status"]
	item["content"], _ = jsonBytes([]any{part})
	m["output"], _ = jsonBytes([]any{item})
	status, e := stringOf(m["status"])
	if e != nil || status != "completed" && status != "incomplete" {
		return ErrProtocol
	}
	start := map[string]any{}
	for k, v := range m {
		start[k] = v
	}
	start["status"] = "in_progress"
	start["output"] = []any{}
	start["usage"] = nil
	start["error"] = nil
	start["incomplete_details"] = nil
	b.add("response.created", map[string]any{"response": start})
	openItem := map[string]any{"id": item["id"], "type": "message", "role": "assistant", "status": "in_progress", "content": []any{}}
	b.add("response.output_item.added", map[string]any{"output_index": 0, "item": openItem})
	emptyPart := map[string]any{"type": "output_text", "text": "", "annotations": []any{}, "logprobs": []any{}}
	content := func(extra map[string]any) map[string]any {
		extra["item_id"] = item["id"]
		extra["output_index"] = 0
		extra["content_index"] = 0
		return extra
	}
	b.add("response.content_part.added", content(map[string]any{"part": emptyPart}))
	b.deltas(text, func(s string) {
		b.add("response.output_text.delta", content(map[string]any{"delta": s, "logprobs": []any{}}))
	})
	b.add("response.output_text.done", content(map[string]any{"text": text, "logprobs": []any{}}))
	b.add("response.content_part.done", content(map[string]any{"part": part}))
	b.add("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	b.add("response."+status, map[string]any{"response": m})
	return nil
}
func mustJSON(v any) []byte { raw, _ := json.Marshal(v); return raw }
