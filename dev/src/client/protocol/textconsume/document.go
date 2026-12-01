package textconsume

import (
	relay "p11.local/compute/gateway/core"
	"unicode/utf8"
)

func (c *Consumer) message(raw []byte, initial bool) error {
	o, e := parse(raw, "id type role model content stop_reason stop_sequence usage")
	if e != nil || !eq(o["id"], "msg_"+c.s.Call) || !eq(o["type"], "message") || !eq(o["role"], "assistant") || !eq(o["model"], c.s.Model) {
		return ErrProtocol
	}
	a, ok := array(o["content"])
	if !ok {
		return ErrProtocol
	}
	if initial {
		if len(a) != 0 || !null(o["stop_reason"]) || !null(o["stop_sequence"]) || c.usage(o["usage"], false, false) != nil || c.output != 0 {
			return ErrProtocol
		}
		return nil
	}
	if len(a) != 1 {
		return ErrProtocol
	}
	part, e := parse(a[0], "type text")
	s, sok := str(part["text"])
	if e != nil || !eq(part["type"], "text") || !sok || c.addText(s) != nil {
		return ErrProtocol
	}
	if c.anthropicStop(o["stop_reason"], o["stop_sequence"]) != nil {
		return ErrProtocol
	}
	return c.usage(o["usage"], false, false)
}
func (c *Consumer) anthropicStop(reason, stop []byte) error {
	s, ok := str(reason)
	if !ok {
		return ErrProtocol
	}
	switch s {
	case "end_turn", "max_tokens":
		if !null(stop) {
			return ErrProtocol
		}
	case "stop_sequence":
		v, ok := str(stop)
		if !ok || len(v) < 1 || len(v) > 256 || !utf8.ValidString(v) {
			return ErrProtocol
		}
	default:
		return ErrProtocol
	}
	return nil
}
func (c *Consumer) textPart(raw []byte, repeated bool) error {
	o, e := parse(raw, "type text annotations logprobs")
	if e != nil || !eq(o["type"], "output_text") || !empty(o["annotations"]) || !empty(o["logprobs"]) {
		return ErrProtocol
	}
	s, ok := str(o["text"])
	if !ok {
		return ErrProtocol
	}
	if repeated {
		if !c.sameText(s) {
			return ErrProtocol
		}
		return nil
	}
	return c.addText(s)
}
func (c *Consumer) item(raw []byte, status string, repeated, initial bool) error {
	o, e := parse(raw, "id type role status content")
	if e != nil || !eq(o["id"], "msg_"+c.s.Call) || !eq(o["type"], "message") || !eq(o["role"], "assistant") || !eq(o["status"], status) {
		return ErrProtocol
	}
	a, ok := array(o["content"])
	if !ok {
		return ErrProtocol
	}
	if initial {
		if len(a) != 0 {
			return ErrProtocol
		}
		return nil
	}
	if len(a) != 1 {
		return ErrProtocol
	}
	return c.textPart(a[0], repeated)
}
func (c *Consumer) response(raw []byte, status string, repeated bool) error {
	o, e := parse(raw, "id object created_at model status store output usage error incomplete_details")
	if e != nil || c.statusFields(o, status) != nil {
		return ErrProtocol
	}
	a, ok := array(o["output"])
	if !ok {
		return ErrProtocol
	}
	if status == "in_progress" {
		if len(a) != 0 || !null(o["usage"]) {
			return ErrProtocol
		}
		return nil
	}
	if len(a) != 1 || c.item(a[0], status, repeated, false) != nil {
		return ErrProtocol
	}
	return c.usage(o["usage"], false, true)
}
func (c *Consumer) document(raw []byte) error {
	switch c.s.Protocol {
	case relay.ChatText:
		o, e := parse(raw, "id object created model choices usage")
		if e != nil || !eq(o["id"], "chatcmpl_"+c.s.Call) || !eq(o["object"], "chat.completion") || !eq(o["model"], c.s.Model) {
			return ErrProtocol
		}
		if _, ok := num(o["created"], true); !ok {
			return ErrProtocol
		}
		a, ok := array(o["choices"])
		if !ok || len(a) != 1 {
			return ErrProtocol
		}
		v, e := parse(a[0], "index message finish_reason logprobs")
		if e != nil || !zero(v["index"]) || !null(v["logprobs"]) || !eq(v["finish_reason"], "stop") && !eq(v["finish_reason"], "length") {
			return ErrProtocol
		}
		m, e := parse(v["message"], "role content")
		s, ok := str(m["content"])
		if e != nil || !eq(m["role"], "assistant") || !ok || c.addText(s) != nil {
			return ErrProtocol
		}
		return c.usage(o["usage"], true, true)
	case relay.MessagesText:
		return c.message(raw, false)
	case relay.ResponsesText:
		o, e := parse(raw, "id object created_at model status store output usage error incomplete_details")
		if e != nil {
			return e
		}
		status, ok := str(o["status"])
		if !ok || status != "completed" && status != "incomplete" {
			return ErrProtocol
		}
		return c.response(raw, status, false)
	}
	return ErrProtocol
}
