package textconsume

import (
	"bytes"
	"context"
	relay "p11.local/compute/gateway/core"
	"strings"
)

func (c *Consumer) frame(ctx context.Context, raw []byte) error {
	if c.terminal() {
		return ErrProtocol
	}
	normal := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	defer clear(normal)
	if bytes.ContainsRune(normal, '\r') {
		return ErrProtocol
	}
	var name string
	var data []byte
	defer func() { clear(data) }()
	for _, line := range bytes.Split(normal, []byte("\n")) {
		if len(line) == 0 || line[0] == ':' {
			continue
		}
		if bytes.HasPrefix(line, []byte("event: ")) {
			if name != "" {
				return ErrProtocol
			}
			name = string(line[7:])
			continue
		}
		if !bytes.HasPrefix(line, []byte("data: ")) {
			return ErrProtocol
		}
		if len(data) > 0 {
			data = append(data, '\n')
		}
		data = append(data, line[6:]...)
	}
	if len(data) == 0 {
		return nil
	}
	if len(data) > c.limits.EventBytes {
		return ErrProtocol
	}
	hold := false
	var err error
	switch c.s.Protocol {
	case relay.ChatText:
		hold, err = c.chatEvent(name, data)
	case relay.MessagesText:
		hold, err = c.messageEvent(name, data)
	case relay.ResponsesText:
		hold, err = c.responseEvent(name, data)
	default:
		return ErrProtocol
	}
	if err != nil {
		return err
	}
	if hold {
		if len(raw) > (5*(c.limits.EventBytes+4096))-len(c.tail) {
			return ErrProtocol
		}
		c.tail = append(c.tail, raw...)
	} else if c.sink != nil {
		if err = c.sink.Write(ctx, raw); err != nil {
			return err
		}
	}
	return nil
}
func (c *Consumer) chatEvent(name string, raw []byte) (bool, error) {
	if name != "" {
		return false, ErrProtocol
	}
	if bytes.Equal(raw, []byte("[DONE]")) {
		expected := 2
		if c.s.IncludeUsage {
			expected = 3
		}
		if c.step != expected {
			return false, ErrProtocol
		}
		c.step = 4
		return true, nil
	}
	o, e := parse(raw, "id object created model choices", "usage")
	if e != nil || !eq(o["id"], "chatcmpl_"+c.s.Call) || !eq(o["object"], "chat.completion.chunk") || !eq(o["model"], c.s.Model) {
		return false, ErrProtocol
	}
	if _, ok := num(o["created"], true); !ok {
		return false, ErrProtocol
	}
	a, ok := array(o["choices"])
	if !ok {
		return false, ErrProtocol
	}
	u, has := o["usage"]
	if has != c.s.IncludeUsage {
		return false, ErrProtocol
	}
	if c.step == 2 && c.s.IncludeUsage {
		if len(a) != 0 || c.usage(u, true, true) != nil {
			return false, ErrProtocol
		}
		c.step = 3
		return true, nil
	}
	if c.step > 1 || len(a) != 1 || has && !null(u) {
		return false, ErrProtocol
	}
	v, e := parse(a[0], "index delta finish_reason logprobs")
	if e != nil || !zero(v["index"]) || !null(v["logprobs"]) {
		return false, ErrProtocol
	}
	if !null(v["finish_reason"]) {
		d, e := parse(v["delta"], "")
		if c.step != 1 || e != nil || len(d) != 0 || !eq(v["finish_reason"], "stop") && !eq(v["finish_reason"], "length") {
			return false, ErrProtocol
		}
		c.step = 2
		return true, nil
	}
	if c.step == 0 {
		d, e := parse(v["delta"], "role content")
		if e != nil || !eq(d["role"], "assistant") || !eq(d["content"], "") {
			return false, ErrProtocol
		}
		c.step = 1
		return false, nil
	}
	d, e := parse(v["delta"], "content")
	s, ok := str(d["content"])
	if e != nil || !ok || c.addText(s) != nil {
		return false, ErrProtocol
	}
	return false, nil
}
func (c *Consumer) messageEvent(name string, raw []byte) (bool, error) {
	o, e := parse(raw, "type", "message", "index", "content_block", "delta", "usage")
	if e != nil || !eq(o["type"], name) {
		return false, ErrProtocol
	}
	switch name {
	case "message_start":
		if c.step != 0 || len(o) != 2 || c.message(o["message"], true) != nil {
			return false, ErrProtocol
		}
		c.step = 1
	case "content_block_start":
		if c.step != 1 || len(o) != 3 || !zero(o["index"]) {
			return false, ErrProtocol
		}
		v, e := parse(o["content_block"], "type text")
		if e != nil || !eq(v["type"], "text") || !eq(v["text"], "") {
			return false, ErrProtocol
		}
		c.step = 2
	case "content_block_delta":
		if c.step != 2 || len(o) != 3 || !zero(o["index"]) {
			return false, ErrProtocol
		}
		v, e := parse(o["delta"], "type text")
		s, ok := str(v["text"])
		if e != nil || !eq(v["type"], "text_delta") || !ok || c.addText(s) != nil {
			return false, ErrProtocol
		}
	case "content_block_stop":
		if c.step != 2 || len(o) != 2 || !zero(o["index"]) {
			return false, ErrProtocol
		}
		c.step = 3
		return true, nil
	case "message_delta":
		if c.step != 3 || len(o) != 3 {
			return false, ErrProtocol
		}
		v, e := parse(o["delta"], "stop_reason stop_sequence")
		u, ue := parse(o["usage"], "output_tokens")
		n, ok := num(u["output_tokens"], false)
		if e != nil || ue != nil || c.anthropicStop(v["stop_reason"], v["stop_sequence"]) != nil || !ok || n > uint64(c.s.OutputLimit) {
			return false, ErrProtocol
		}
		c.output = n
		c.step = 4
		return true, nil
	case "message_stop":
		if c.step != 4 || len(o) != 1 {
			return false, ErrProtocol
		}
		c.step = 6
		return true, nil
	default:
		return false, ErrProtocol
	}
	return false, nil
}
func (c *Consumer) responseEvent(name string, raw []byte) (bool, error) {
	if !strings.HasPrefix(name, "response.") {
		return false, ErrProtocol
	}
	o, e := parse(raw, "type sequence_number", "response", "output_index", "item", "item_id", "content_index", "part", "delta", "text", "logprobs")
	if e != nil || !eq(o["type"], name) {
		return false, ErrProtocol
	}
	n, ok := num(o["sequence_number"], false)
	if !ok || n != uint64(c.sequence) || c.sequence >= 131072 {
		return false, ErrProtocol
	}
	c.sequence++
	content := func() bool {
		return zero(o["output_index"]) && zero(o["content_index"]) && eq(o["item_id"], "msg_"+c.s.Call)
	}
	switch name {
	case "response.created":
		if c.step != 0 || len(o) != 3 || c.response(o["response"], "in_progress", false) != nil {
			return false, ErrProtocol
		}
		c.step = 1
	case "response.output_item.added":
		if c.step != 1 || len(o) != 4 || !zero(o["output_index"]) || c.item(o["item"], "in_progress", false, true) != nil {
			return false, ErrProtocol
		}
		c.step = 2
	case "response.content_part.added":
		if c.step != 2 || len(o) != 6 || !content() {
			return false, ErrProtocol
		}
		v, e := parse(o["part"], "type text annotations logprobs")
		if e != nil || !eq(v["text"], "") || !eq(v["type"], "output_text") || !empty(v["annotations"]) || !empty(v["logprobs"]) {
			return false, ErrProtocol
		}
		c.step = 3
	case "response.output_text.delta":
		s, ok := str(o["delta"])
		if c.step != 3 || len(o) != 7 || !content() || !empty(o["logprobs"]) || !ok || c.addText(s) != nil {
			return false, ErrProtocol
		}
	case "response.output_text.done":
		s, ok := str(o["text"])
		if c.step != 3 || len(o) != 7 || !content() || !empty(o["logprobs"]) || !ok || !c.sameText(s) {
			return false, ErrProtocol
		}
		c.step = 4
		return true, nil
	case "response.content_part.done":
		if c.step != 4 || len(o) != 6 || !content() || c.textPart(o["part"], true) != nil {
			return false, ErrProtocol
		}
		c.step = 5
		return true, nil
	case "response.output_item.done":
		if c.step != 5 || len(o) != 4 || !zero(o["output_index"]) {
			return false, ErrProtocol
		}
		v, e := parse(o["item"], "id type role status content")
		status, ok := str(v["status"])
		if e != nil || !ok || status != "completed" && status != "incomplete" || c.item(o["item"], status, true, false) != nil {
			return false, ErrProtocol
		}
		c.status = status
		c.step = 6
		return true, nil
	case "response.completed", "response.incomplete":
		if c.step != 6 || len(o) != 3 || name != "response."+c.status || c.response(o["response"], c.status, true) != nil {
			return false, ErrProtocol
		}
		c.step = 8
		return true, nil
	default:
		return false, ErrProtocol
	}
	return false, nil
}
