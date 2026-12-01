// Package textconsume validates the private native text response before a
// buyer read receipt. It never accepts tool/media output or treats counts as
// trusted usage. Successful protocol tails are held until complete cipher EOF.
package textconsume

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"hash"
	"unicode/utf8"

	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/client/protocol/textoutput"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

var ErrProtocol = errors.New("original private text response incomplete or outside its approved profile")

type Spec struct {
	Protocol     relay.Profile `json:"protocol_profile_id"`
	Model        string        `json:"original_public_model"`
	Call         string        `json:"original_call_id"`
	Stream       bool          `json:"stream"`
	IncludeUsage bool          `json:"include_usage"`
	InputLimit   int64         `json:"input_token_limit"`
	OutputLimit  int           `json:"output_token_limit"`
}

func (s Spec) Validate() error {
	if !ids.Valid(s.Call) || !ids.Valid(s.Model) || s.InputLimit < 1 || s.InputLimit > 1048576 || s.OutputLimit < 1 || s.OutputLimit > 32768 || s.IncludeUsage && s.Protocol != relay.ChatText {
		return ErrProtocol
	}
	switch s.Protocol {
	case relay.ChatText, relay.ResponsesText, relay.MessagesText:
		return nil
	}
	return ErrProtocol
}

type Consumer struct {
	s                                Spec
	limits                           textoutput.Limits
	sink                             textoutput.Sink
	headers, end, finished, aborted  bool
	buffer, tail                     []byte
	total, textBytes, sequence, step int
	text                             hash.Hash
	input, output                    uint64
	status                           string
}

// sink is optional for the first complete validation pass. A second pass over
// the exact cached ciphertext may expose verified prefixes, but never a
// successful JSON/SSE terminal until Finish after complete AEAD/END/EOF.
func New(s Spec, sink textoutput.Sink) (*Consumer, error) {
	if s.Validate() != nil {
		return nil, ErrProtocol
	}
	return &Consumer{s: s, limits: textoutput.DefaultLimits(), sink: sink, text: sha256.New()}, nil
}
func (c *Consumer) Record(ctx context.Context, r cipherstream.Record) error {
	if ctx == nil || ctx.Err() != nil || c.aborted || c.finished || c.end {
		return ErrProtocol
	}
	switch r.Type {
	case cipherstream.HeadersRecord:
		var h cipherstream.PrivateHeaders
		if c.headers || canonicaljson.DecodeExact(r.Payload, &h, 4096) != nil || h.Profile != "P11_PRIVATE_HEADERS_1" || h.Status != 200 {
			return ErrProtocol
		}
		expected := "application/json"
		if c.s.Stream {
			expected = "text/event-stream"
		}
		if h.ContentType != expected {
			return ErrProtocol
		}
		c.headers = true
	case cipherstream.DataRecord:
		if !c.headers || len(r.Payload) == 0 || len(r.Payload) > cipherstream.MaximumPayloadBytes || len(r.Payload) > (64<<20)-c.total {
			return ErrProtocol
		}
		c.total += len(r.Payload)
		if !c.s.Stream {
			if len(r.Payload) > c.limits.ResponseBytes-len(c.buffer) {
				return ErrProtocol
			}
			c.buffer = append(c.buffer, r.Payload...)
			return nil
		}
		for _, b := range r.Payload {
			if len(c.buffer) >= c.limits.EventBytes+4096 {
				return ErrProtocol
			}
			c.buffer = append(c.buffer, b)
			if bytes.HasSuffix(c.buffer, []byte("\n\n")) || bytes.HasSuffix(c.buffer, []byte("\r\n\r\n")) {
				if err := c.frame(ctx, c.buffer); err != nil {
					return err
				}
				clear(c.buffer)
				c.buffer = c.buffer[:0]
			}
		}
	case cipherstream.EndRecord:
		if !c.headers || r.End == nil || r.End.Outcome != "SUCCESS" {
			return ErrProtocol
		}
		c.end = true
	default:
		return ErrProtocol
	}
	return nil
}
func (c *Consumer) Finish(ctx context.Context) error {
	if ctx == nil || ctx.Err() != nil || c.aborted || c.finished || !c.headers || !c.end {
		return ErrProtocol
	}
	if c.s.Stream {
		if len(c.buffer) != 0 || !c.terminal() {
			return ErrProtocol
		}
		if c.sink != nil && len(c.tail) > 0 {
			if err := c.sink.Write(ctx, c.tail); err != nil {
				return err
			}
		}
	} else {
		if err := c.document(c.buffer); err != nil {
			return err
		}
		if c.sink != nil {
			if err := c.sink.Write(ctx, c.buffer); err != nil {
				return err
			}
		}
	}
	c.finished = true
	c.clear()
	return nil
}
func (c *Consumer) Abort() { c.aborted = true; c.clear() }
func (c *Consumer) clear() {
	clear(c.buffer[:cap(c.buffer)])
	clear(c.tail[:cap(c.tail)])
	c.buffer = nil
	c.tail = nil
	if c.text != nil {
		c.text.Reset()
	}
}
func (c *Consumer) addText(s string) error {
	if !utf8.ValidString(s) || len(s) > c.limits.TextBytes-c.textBytes {
		return ErrProtocol
	}
	c.textBytes += len(s)
	_, _ = c.text.Write([]byte(s))
	return nil
}
func (c *Consumer) sameText(s string) bool {
	v := sha256.Sum256([]byte(s))
	return len(s) == c.textBytes && bytes.Equal(v[:], c.text.Sum(nil))
}
func (c *Consumer) terminal() bool {
	switch c.s.Protocol {
	case relay.ChatText:
		return c.step == 4
	case relay.MessagesText:
		return c.step == 6
	case relay.ResponsesText:
		return c.step == 8
	}
	return false
}

type object map[string]json.RawMessage

func parse(raw []byte, required string, optional ...string) (object, error) {
	if !utf8.Valid(raw) {
		return nil, ErrProtocol
	}
	normalized, e := canonicaljson.Normalize(raw, 1<<20)
	clear(normalized)
	if e != nil {
		return nil, ErrProtocol
	}
	var out object
	if strictjson.Decode(raw, &out, 1<<20) != nil || out == nil {
		return nil, ErrProtocol
	}
	allowed := map[string]bool{}
	for _, k := range bytes.Fields([]byte(required)) {
		s := string(k)
		allowed[s] = true
		if _, ok := out[s]; !ok {
			return nil, ErrProtocol
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k := range out {
		if !allowed[k] {
			return nil, ErrProtocol
		}
	}
	return out, nil
}
func str(raw []byte) (string, bool) {
	var s string
	err := json.Unmarshal(raw, &s)
	return s, err == nil && len(raw) > 0 && raw[0] == '"' && utf8.ValidString(s)
}
func eq(raw []byte, want string) bool { s, ok := str(raw); return ok && s == want }
func null(raw []byte) bool            { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }
func num(raw []byte, positive bool) (uint64, bool) {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	v, e := n.Int64()
	return uint64(v), e == nil && v >= 0 && (!positive || v > 0)
}
func zero(raw []byte) bool { n, ok := num(raw, false); return ok && n == 0 }
func array(raw []byte) ([]json.RawMessage, bool) {
	var a []json.RawMessage
	e := json.Unmarshal(raw, &a)
	return a, e == nil && len(raw) > 0 && raw[0] == '['
}
func empty(raw []byte) bool { a, ok := array(raw); return ok && len(a) == 0 }
func (c *Consumer) usage(raw []byte, chat, total bool) error {
	keys := "input_tokens output_tokens"
	input, output := "input_tokens", "output_tokens"
	if chat {
		keys = "prompt_tokens completion_tokens"
		input, output = "prompt_tokens", "completion_tokens"
	}
	if total {
		keys += " total_tokens"
	}
	o, e := parse(raw, keys)
	if e != nil {
		return e
	}
	i, ok := num(o[input], true)
	v, vok := num(o[output], false)
	if !ok || !vok || i > uint64(c.s.InputLimit) || v > uint64(c.s.OutputLimit) || c.input != 0 && c.input != i {
		return ErrProtocol
	}
	if total {
		n, nok := num(o["total_tokens"], true)
		if !nok || n != i+v {
			return ErrProtocol
		}
	}
	c.input, c.output = i, v
	return nil
}
func (c *Consumer) statusFields(o object, status string) error {
	if !eq(o["id"], "resp_"+c.s.Call) || !eq(o["object"], "response") || !eq(o["model"], c.s.Model) || !eq(o["status"], status) || !bytes.Equal(o["store"], []byte("false")) || !null(o["error"]) {
		return ErrProtocol
	}
	if _, ok := num(o["created_at"], true); !ok {
		return ErrProtocol
	}
	if status == "incomplete" {
		v, e := parse(o["incomplete_details"], "reason")
		if e != nil || !eq(v["reason"], "max_output_tokens") {
			return ErrProtocol
		}
	} else if !null(o["incomplete_details"]) {
		return ErrProtocol
	}
	return nil
}
