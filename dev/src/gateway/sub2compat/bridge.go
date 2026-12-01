// SPDX-License-Identifier: LGPL-3.0-or-later
// Token Share Mesh protocol wrapper, 2026-12-02. See COPYING.LESSER and NOTICE.md.
// Package sub2compat contains pure, bounded protocol conversion. It cannot
// select an account, authorize execution, acquire credentials or charge money.
package sub2compat

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strconv"
	"unicode/utf8"

	a "p11.local/compute/gateway/sub2compat/internal/apicompat"
	"p11.local/compute/shared/strictjson"
)

type Dialect string

const (
	Chat            Dialect = "OPENAI_CHAT"
	Responses       Dialect = "OPENAI_RESPONSES"
	Messages        Dialect = "ANTHROPIC_MESSAGES"
	SourceCommit            = "f53641e53c8da5efd959595c1eac696bdc0a3a57"
	MaximumRequest          = 256 << 10
	MaximumResponse         = 512 << 10
	MaximumEvent            = 64 << 10
	opaqueModel             = "p11-local-opaque-text"
)

var ErrProtocol = errors.New("conversion is outside the fixed text profile")

type Pair struct{ Client, Backend Dialect }

func (p Pair) Valid() bool {
	return validDialect(p.Client) && validDialect(p.Backend) && p.Client != p.Backend
}
func validDialect(d Dialect) bool { return d == Chat || d == Responses || d == Messages }

type textMessage struct{ Role, Text string }
type meaning struct {
	Messages          []textMessage
	Maximum           int
	Stream            bool
	Temperature, TopP *float64
	Stops             []string
}

func object(raw []byte, limit int) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if len(raw) < 2 || len(raw) > limit || !utf8.Valid(raw) || !unicodeEscapesExact(raw) || strictjson.Decode(raw, &m, limit) != nil || m == nil {
		return nil, ErrProtocol
	}
	return m, nil
}
func unicodeEscapesExact(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return false
		}
		v, e := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if e != nil {
			return false
		}
		i += 4
		if v >= 0xDC00 && v <= 0xDFFF {
			return false
		}
		if v >= 0xD800 && v <= 0xDBFF {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return false
			}
			w, e := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if e != nil || w < 0xDC00 || w > 0xDFFF {
				return false
			}
			i += 6
		}
	}
	return true
}
func stringOf(raw json.RawMessage) (string, error) {
	var s string
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &s) != nil {
		return "", ErrProtocol
	}
	return s, nil
}
func exactFields(m map[string]json.RawMessage, fields ...string) error {
	for k, v := range m {
		found := false
		for _, allowed := range fields {
			if k == allowed {
				found = true
				break
			}
		}
		if !found || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return ErrProtocol
		}
	}
	return nil
}
func textOf(raw json.RawMessage, kind string) (string, error) {
	if s, e := stringOf(raw); e == nil {
		return s, nil
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 1 || len(parts) > 128 {
		return "", ErrProtocol
	}
	var b bytes.Buffer
	for _, raw := range parts {
		p, e := object(raw, MaximumRequest)
		if e != nil || exactFields(p, "type", "text") != nil {
			return "", ErrProtocol
		}
		t, e := stringOf(p["type"])
		if e != nil || t != kind {
			return "", ErrProtocol
		}
		s, e := stringOf(p["text"])
		if e != nil {
			return "", e
		}
		b.WriteString(s)
	}
	return b.String(), nil
}
func meaningOf(raw []byte, d Dialect) (meaning, error) {
	var out meaning
	m, e := object(raw, MaximumRequest)
	if e != nil {
		return out, e
	}
	switch d {
	case Chat:
		e = exactFields(m, "model", "messages", "max_tokens", "max_completion_tokens", "stream", "stream_options", "n", "store", "temperature", "top_p", "stop")
	case Responses:
		e = exactFields(m, "model", "input", "instructions", "max_output_tokens", "stream", "store", "background")
	case Messages:
		e = exactFields(m, "model", "messages", "system", "max_tokens", "stream", "stop_sequences")
	default:
		return out, ErrProtocol
	}
	if e != nil {
		return out, e
	}
	if _, e = stringOf(m["model"]); e != nil {
		return out, e
	}
	if v, ok := m["stream"]; ok && json.Unmarshal(v, &out.Stream) != nil {
		return out, ErrProtocol
	}
	for _, k := range []string{"store", "background"} {
		if v, ok := m[k]; ok && string(v) != "false" {
			return out, ErrProtocol
		}
	}
	if v, ok := m["n"]; ok && string(v) != "1" {
		return out, ErrProtocol
	}
	if v, ok := m["stream_options"]; ok {
		p, e := object(v, 256)
		if e != nil || exactFields(p, "include_usage") != nil {
			return out, ErrProtocol
		}
		var include bool
		if v, ok := p["include_usage"]; ok && json.Unmarshal(v, &include) != nil {
			return out, ErrProtocol
		}
	}
	key := "max_tokens"
	if d == Responses {
		key = "max_output_tokens"
	}
	if d == Chat {
		if _, ok := m["max_completion_tokens"]; ok {
			if _, both := m["max_tokens"]; both {
				return out, ErrProtocol
			}
			key = "max_completion_tokens"
		}
	}
	if json.Unmarshal(m[key], &out.Maximum) != nil || out.Maximum < 1 || out.Maximum > 32768 {
		return out, ErrProtocol
	}
	for _, x := range []struct {
		key    string
		target **float64
		max    float64
	}{{"temperature", &out.Temperature, 2}, {"top_p", &out.TopP, 1}} {
		if v, ok := m[x.key]; ok {
			var n float64
			if json.Unmarshal(v, &n) != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > x.max {
				return out, ErrProtocol
			}
			*x.target = &n
		}
	}
	stops := m["stop"]
	if d == Messages {
		stops = m["stop_sequences"]
	}
	if len(stops) > 0 {
		if s, e := stringOf(stops); e == nil {
			out.Stops = []string{s}
		} else if json.Unmarshal(stops, &out.Stops) != nil || len(out.Stops) > 4 {
			return out, ErrProtocol
		}
	}
	if len(out.Stops) == 0 {
		out.Stops = nil
	}
	system := m["system"]
	if d == Responses {
		system = m["instructions"]
	}
	if len(system) > 0 {
		v, e := textOf(system, "text")
		if e != nil {
			return out, e
		}
		if v != "" {
			out.Messages = append(out.Messages, textMessage{"system", v})
		}
	}
	rawMessages := m["messages"]
	if d == Responses {
		rawMessages = m["input"]
		if s, e := stringOf(rawMessages); e == nil {
			out.Messages = append(out.Messages, textMessage{"user", s})
			return out, nil
		}
	}
	var items []json.RawMessage
	if json.Unmarshal(rawMessages, &items) != nil || len(items) < 1 || len(items) > 128 {
		return out, ErrProtocol
	}
	for _, raw := range items {
		p, e := object(raw, MaximumRequest)
		if e != nil {
			return out, e
		}
		// The converter may add the official message type; it carries no extra role.
		if exactFields(p, "type", "role", "content") != nil {
			return out, ErrProtocol
		}
		if v, ok := p["type"]; ok && string(v) != "\"message\"" {
			return out, ErrProtocol
		}
		role, e := stringOf(p["role"])
		if e != nil || role != "user" && role != "assistant" && role != "system" && role != "developer" {
			return out, ErrProtocol
		}
		if d == Messages && (role == "system" || role == "developer") {
			return out, ErrProtocol
		}
		kind := "text"
		if d == Responses {
			kind = "input_text"
			if role == "assistant" {
				kind = "output_text"
			}
		}
		text, e := textOf(p["content"], kind)
		if e != nil {
			return out, e
		}
		out.Messages = append(out.Messages, textMessage{role, text})
	}
	return out, nil
}
func jsonBytes(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, ErrProtocol
	}
	return raw, nil
}
func projectRequest(raw []byte, d Dialect, model string, stream bool) ([]byte, error) {
	m, e := object(raw, MaximumRequest*8)
	if e != nil {
		return nil, e
	}
	allowed := []string{"model", "messages", "max_tokens", "max_completion_tokens", "stream", "stream_options", "temperature", "top_p", "stop"}
	if d == Responses {
		allowed = []string{"model", "input", "instructions", "max_output_tokens", "stream", "store", "background"}
	}
	if d == Messages {
		allowed = []string{"model", "messages", "system", "max_tokens", "stream", "stop_sequences", "temperature", "top_p"}
	}
	selected := map[string]json.RawMessage{}
	for _, k := range allowed {
		if v, ok := m[k]; ok && !bytes.Equal(v, []byte("null")) {
			selected[k] = v
		}
	}
	selected["model"], _ = jsonBytes(model)
	selected["stream"], _ = jsonBytes(stream)
	if d == Responses {
		selected["store"] = json.RawMessage("false")
	}
	if d == Responses {
		if input, ok := selected["input"]; ok {
			if _, e := stringOf(input); e != nil {
				var items []map[string]json.RawMessage
				if json.Unmarshal(input, &items) != nil {
					return nil, ErrProtocol
				}
				for _, item := range items {
					if string(item["type"]) == "\"message\"" {
						delete(item, "type")
					}
				}
				selected["input"], _ = jsonBytes(items)
			}
		}
	}
	if d == Chat {
		delete(selected, "stream_options")
		if stream {
			selected["stream_options"] = json.RawMessage(`{"include_usage":true}`)
		}
	}
	return jsonBytes(selected)
}

// Request preserves caller text/order, limits, sampling and stops. A private
// opaque model disables upstream name-based prompt/effort heuristics. Unsupported
// equivalence is rejected before admission. This BUFFERED profile requests a
// bounded nonstream backend document even when the caller requests SSE.
func (p Pair) Request(raw []byte, backendModel string) ([]byte, error) {
	if !p.Valid() || backendModel == "" || len(backendModel) > 200 {
		return nil, ErrProtocol
	}
	original, e := meaningOf(raw, p.Client)
	if e != nil {
		return nil, e
	}
	m, e := object(raw, MaximumRequest)
	if e != nil {
		return nil, e
	}
	model, e := stringOf(m["model"])
	if e != nil || model != backendModel {
		return nil, ErrProtocol
	}
	m["model"], _ = jsonBytes(opaqueModel)
	opaque, _ := jsonBytes(m)
	defer clear(opaque)
	var result any
	switch p.Client {
	case Chat:
		var req a.ChatCompletionsRequest
		if json.Unmarshal(opaque, &req) != nil {
			return nil, ErrProtocol
		}
		mid, e := a.ChatCompletionsToResponsesWithMinOutputTokens(&req, 1)
		if e != nil {
			return nil, ErrProtocol
		}
		mid.Stream = original.Stream
		mid.Include = nil
		mid.Reasoning = nil
		if p.Backend == Responses {
			result = mid
		} else {
			result, e = a.ResponsesToAnthropicRequest(mid)
			if e != nil {
				return nil, ErrProtocol
			}
		}
	case Responses:
		var req a.ResponsesRequest
		if json.Unmarshal(opaque, &req) != nil {
			return nil, ErrProtocol
		}
		if p.Backend == Chat {
			result, e = a.ResponsesToChatCompletionsRequest(&req)
		} else {
			result, e = a.ResponsesToAnthropicRequest(&req)
		}
		if e != nil {
			return nil, ErrProtocol
		}
	case Messages:
		var req a.AnthropicRequest
		if json.Unmarshal(opaque, &req) != nil {
			return nil, ErrProtocol
		}
		if p.Backend == Chat {
			result, e = a.AnthropicToChatCompletionsRequestWithMinOutputTokens(&req, 1)
		} else {
			result, e = a.AnthropicToResponsesWithMinOutputTokens(&req, 1)
		}
		if e != nil {
			return nil, ErrProtocol
		}
	}
	converted, e := jsonBytes(result)
	if e != nil {
		return nil, e
	}
	defer clear(converted)
	equivalent, e := projectRequest(converted, p.Backend, backendModel, original.Stream)
	if e != nil {
		return nil, e
	}
	defer clear(equivalent)
	next, e := meaningOf(equivalent, p.Backend)
	if e != nil || !reflect.DeepEqual(original, next) {
		return nil, ErrProtocol
	}
	out, e := projectRequest(equivalent, p.Backend, backendModel, false)
	if e != nil || len(out) > MaximumRequest {
		clear(out)
		return nil, ErrProtocol
	}
	return out, nil
}

// Response is called only after original native validation. Missing usage is
// rejected instead of converting a nil pointer into invented zero-token usage.
// The caller must independently validate the target dialect and same usage/
// terminal before exposing the result. This function has no persistence or I/O.
func (p Pair) Response(raw []byte, publicModel string) ([]byte, error) {
	if !p.Valid() || publicModel == "" || len(publicModel) > 200 {
		return nil, ErrProtocol
	}
	if _, e := object(raw, MaximumResponse); e != nil {
		return nil, e
	}
	originalText, e := responseText(raw, p.Backend)
	if e != nil {
		return nil, e
	}
	inTokens, outTokens, e := basicTotals(raw, p.Backend)
	if e != nil {
		return nil, e
	}
	var result any
	switch p.Backend {
	case Chat:
		var req a.ChatCompletionsResponse
		if json.Unmarshal(raw, &req) != nil || req.Usage == nil {
			return nil, ErrProtocol
		}
		req.Model = opaqueModel
		if p.Client == Messages {
			result = a.ChatCompletionsResponseToAnthropic(&req, publicModel)
		} else {
			result = a.ChatCompletionsResponseToResponses(&req, publicModel, nil, nil, false, nil)
		}
	case Responses:
		var req a.ResponsesResponse
		if json.Unmarshal(raw, &req) != nil || req.Usage == nil {
			return nil, ErrProtocol
		}
		req.Model = opaqueModel
		if p.Client == Chat {
			result = a.ResponsesToChatCompletions(&req, publicModel)
		} else {
			result = a.ResponsesToAnthropic(&req, publicModel)
		}
	case Messages:
		var req a.AnthropicResponse
		if json.Unmarshal(raw, &req) != nil {
			return nil, ErrProtocol
		}
		m, _ := object(raw, MaximumResponse)
		if len(m["usage"]) == 0 || bytes.Equal(m["usage"], []byte("null")) {
			return nil, ErrProtocol
		}
		req.Model = opaqueModel
		mid := a.AnthropicToResponsesResponse(&req)
		if p.Client == Responses {
			result = mid
		} else {
			result = a.ResponsesToChatCompletions(mid, publicModel)
		}
	}
	converted, e := jsonBytes(result)
	if e != nil {
		return nil, e
	}
	defer clear(converted)
	m, e := object(converted, MaximumResponse*8)
	if e != nil {
		return nil, e
	}
	m["model"], _ = jsonBytes(publicModel)
	usage := map[string]uint64{"input_tokens": inTokens, "output_tokens": outTokens}
	if p.Client == Chat {
		usage = map[string]uint64{"prompt_tokens": inTokens, "completion_tokens": outTokens, "total_tokens": inTokens + outTokens}
	} else if p.Client == Responses {
		usage["total_tokens"] = inTokens + outTokens
	}
	m["usage"], _ = jsonBytes(usage)
	if p.Client == Responses {
		m["store"] = json.RawMessage("false")
	}
	out, e := jsonBytes(m)
	if e != nil || len(out) > MaximumResponse {
		clear(out)
		return nil, ErrProtocol
	}
	convertedText, e := responseText(out, p.Client)
	if e != nil || originalText != convertedText {
		clear(out)
		return nil, ErrProtocol
	}
	return out, nil
}

func basicTotals(raw []byte, d Dialect) (uint64, uint64, error) {
	m, e := object(raw, MaximumResponse)
	if e != nil {
		return 0, 0, e
	}
	u, e := object(m["usage"], 4096)
	if e != nil {
		return 0, 0, e
	}
	inKey, outKey := "input_tokens", "output_tokens"
	if d == Chat {
		inKey, outKey = "prompt_tokens", "completion_tokens"
	}
	parse := func(raw json.RawMessage) (uint64, error) {
		if len(raw) == 0 || len(raw) > 16 {
			return 0, ErrProtocol
		}
		for _, c := range raw {
			if c < '0' || c > '9' {
				return 0, ErrProtocol
			}
		}
		v, e := strconv.ParseUint(string(raw), 10, 64)
		if e != nil || v > 1<<53-1 {
			return 0, ErrProtocol
		}
		return v, nil
	}
	in, e := parse(u[inKey])
	if e != nil {
		return 0, 0, e
	}
	out, e := parse(u[outKey])
	if e != nil || out > (1<<53-1)-in {
		return 0, 0, ErrProtocol
	}
	if d != Messages {
		sum, e := parse(u["total_tokens"])
		if e != nil || sum != in+out {
			return 0, 0, ErrProtocol
		}
	}
	for key, value := range u {
		if key != inKey && key != outKey && key != "total_tokens" && !zeroDetails(value) {
			return 0, 0, ErrProtocol
		}
	}
	return in, out, nil
}
func zeroDetails(raw json.RawMessage) bool {
	v := bytes.TrimSpace(raw)
	if bytes.Equal(v, []byte("0")) || bytes.Equal(v, []byte("null")) {
		return true
	}
	m, e := object(v, 4096)
	if e != nil || len(m) > 32 {
		return false
	}
	for _, v := range m {
		if !zeroDetails(v) {
			return false
		}
	}
	return true
}

// Only the approved plain-text content is compared. Native validators remain
// authoritative for roles, annotations, stop/status and all token accounting.
func responseText(raw []byte, d Dialect) (string, error) {
	m, e := object(raw, MaximumResponse)
	if e != nil {
		return "", e
	}
	if d == Chat {
		choices, e := arrayOf(m["choices"])
		if e != nil || len(choices) != 1 {
			return "", ErrProtocol
		}
		choice, e := object(choices[0], MaximumResponse)
		if e != nil {
			return "", e
		}
		message, e := object(choice["message"], MaximumResponse)
		if e != nil {
			return "", e
		}
		var b bytes.Buffer
		for _, key := range []string{"content", "refusal"} {
			if raw, ok := message[key]; ok && !bytes.Equal(raw, []byte("null")) {
				s, e := stringOf(raw)
				if e != nil {
					return "", e
				}
				b.WriteString(s)
			}
		}
		return b.String(), nil
	}
	parts := []json.RawMessage{}
	if d == Messages {
		parts, e = arrayOf(m["content"])
		if e != nil {
			return "", e
		}
	} else if d == Responses {
		items, e := arrayOf(m["output"])
		if e != nil {
			return "", e
		}
		for _, raw := range items {
			item, e := object(raw, MaximumResponse)
			if e != nil {
				return "", e
			}
			p, e := arrayOf(item["content"])
			if e != nil {
				return "", e
			}
			parts = append(parts, p...)
		}
	} else {
		return "", ErrProtocol
	}
	var b bytes.Buffer
	for _, raw := range parts {
		p, e := object(raw, MaximumResponse)
		if e != nil {
			return "", e
		}
		kind, e := stringOf(p["type"])
		if e != nil || (d == Messages && kind != "text") || (d == Responses && kind != "output_text") {
			return "", ErrProtocol
		}
		s, e := stringOf(p["text"])
		if e != nil {
			return "", e
		}
		b.WriteString(s)
	}
	return b.String(), nil
}
