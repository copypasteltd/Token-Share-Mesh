// SPDX-License-Identifier: LGPL-3.0-or-later
package sub2compat

// SOURCE_ONLY: vectors are authored, not compiled or executed during CODE_FIRST.
import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func pairs() []Pair {
	return []Pair{{Chat, Responses}, {Chat, Messages}, {Responses, Chat}, {Responses, Messages}, {Messages, Chat}, {Messages, Responses}}
}
func input(d Dialect, stream bool) []byte {
	m := map[string]any{"model": "engine-local-text", "stream": stream}
	switch d {
	case Chat:
		m["messages"] = []any{map[string]string{"role": "user", "content": "你好 · synthetic text"}}
		m["max_completion_tokens"] = 1
	case Responses:
		m["input"] = "你好 · synthetic text"
		m["store"] = false
		m["max_output_tokens"] = 1
	case Messages:
		m["messages"] = []any{map[string]string{"role": "user", "content": "你好 · synthetic text"}}
		m["max_tokens"] = 1
	}
	raw, _ := json.Marshal(m)
	return raw
}
func document(d Dialect) []byte {
	switch d {
	case Chat:
		return []byte(`{"id":"chat_original","object":"chat.completion","created":1796140800,"model":"public-model","choices":[{"index":0,"message":{"role":"assistant","content":"你好🌏"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`)
	case Responses:
		return []byte(`{"id":"response_original","object":"response","created_at":1796140800,"model":"public-model","store":false,"status":"completed","output":[{"id":"message_original","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"你好🌏","annotations":[]}]}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}`)
	case Messages:
		return []byte(`{"id":"message_original","type":"message","role":"assistant","model":"public-model","content":[{"type":"text","text":"你好🌏"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":7,"output_tokens":3}}`)
	}
	return nil
}
func TestSixConversionsKeepOneTokenLimitAndExplicitBufferedCarrier(t *testing.T) {
	for _, p := range pairs() {
		t.Run(string(p.Client)+"_"+string(p.Backend), func(t *testing.T) {
			raw := input(p.Client, true)
			out, e := p.Request(raw, "engine-local-text")
			if e != nil {
				t.Fatal(e)
			}
			defer clear(out)
			m, e := meaningOf(out, p.Backend)
			if e != nil || m.Maximum != 1 || m.Stream || len(m.Messages) != 1 || m.Messages[0].Text != "你好 · synthetic text" {
				t.Fatal("changed paid intent", m, e)
			}
			if bytes.Contains(out, []byte("encrypted_content")) || bytes.Contains(out, []byte("previous_response_id")) {
				t.Fatal("upstream defaults inherited")
			}
		})
	}
}
func TestConversionNeverMutatesCallerInput(t *testing.T) {
	for _, p := range pairs() {
		raw := input(p.Client, false)
		copy := append([]byte(nil), raw...)
		out, e := p.Request(raw, "engine-local-text")
		clear(out)
		if e != nil || !bytes.Equal(raw, copy) {
			t.Fatal(e)
		}
	}
}
func TestNativeAndUnknownPairsAreNotImplicitConversionPlans(t *testing.T) {
	for _, p := range []Pair{{Chat, Chat}, {"future", Messages}, {Responses, "future"}, {"", ""}} {
		if _, e := p.Request(input(Chat, false), "engine-local-text"); e == nil {
			t.Fatal("unknown pair accepted")
		}
	}
}
func TestModelNameCannotInjectReasoningSystemTextOrRaiseOutputFloor(t *testing.T) {
	raw := bytes.Replace(input(Chat, false), []byte("engine-local-text"), []byte("gpt-6.2-astra"), 1)
	out, e := (Pair{Chat, Responses}).Request(raw, "gpt-6.2-astra")
	if e != nil {
		t.Fatal(e)
	}
	defer clear(out)
	m, _ := object(out, MaximumRequest)
	if string(m["max_output_tokens"]) != "1" || string(m["model"]) != "\"gpt-6.2-astra\"" || len(m["reasoning"]) != 0 || len(m["instructions"]) != 0 || len(m["include"]) != 0 {
		t.Fatal("model spelling changed caller intent")
	}
}
func TestConversionRejectsPrivateRoutingToolsDuplicateAndInvalidUnicode(t *testing.T) {
	good := input(Chat, false)
	for _, suffix := range []string{`,"model":"other"}`, `,"upstream_url":"http://127.0.0.1"}`, `,"seller_id":"seller_other"}`, `,"tools":[{"type":"function","function":{"name":"shell"}}]}`, `,"unknown_effect":true}`} {
		raw := append(append([]byte{}, good[:len(good)-1]...), []byte(suffix)...)
		if _, e := (Pair{Chat, Responses}).Request(raw, "engine-local-text"); e == nil {
			t.Fatal("unsupported authority or intent accepted")
		}
	}
	raw := bytes.Replace(good, []byte("你好 · synthetic text"), []byte(`\ud800`), 1)
	if _, e := (Pair{Chat, Messages}).Request(raw, "engine-local-text"); e == nil {
		t.Fatal("lossy Unicode conversion")
	}
}
func TestMissingOrConflictingOutputLimitDoesNotUseUpstreamDefaults(t *testing.T) {
	for _, raw := range []string{`{"model":"engine-local-text","messages":[{"role":"user","content":"x"}]}`, `{"model":"engine-local-text","messages":[{"role":"user","content":"x"}],"max_tokens":1,"max_completion_tokens":2}`, `{"model":"engine-local-text","messages":[{"role":"user","content":"x"}],"max_tokens":null}`} {
		if _, e := (Pair{Chat, Responses}).Request([]byte(raw), "engine-local-text"); e == nil {
			t.Fatal("invented output allowance")
		}
	}
}
func TestResponseSixPairsRetainExactTextAndOriginalCounts(t *testing.T) {
	for _, p := range pairs() {
		raw := document(p.Backend)
		before := append([]byte(nil), raw...)
		out, e := p.Response(raw, "public-model")
		if e != nil {
			t.Fatal(p, e)
		}
		text, e := responseText(out, p.Client)
		if e != nil || text != "你好🌏" || !bytes.Equal(raw, before) {
			t.Fatal(p, text, e)
		}
		m, _ := object(out, MaximumResponse)
		u, _ := object(m["usage"], 1024)
		inKey, outKey := "input_tokens", "output_tokens"
		if p.Client == Chat {
			inKey, outKey = "prompt_tokens", "completion_tokens"
		}
		if string(u[inKey]) != "7" || string(u[outKey]) != "3" {
			t.Fatal("tokens silently remapped")
		}
		clear(out)
	}
}
func TestMissingUsageCannotBecomeZeroTokenEvidence(t *testing.T) {
	for _, p := range pairs() {
		m, _ := object(document(p.Backend), MaximumResponse)
		delete(m, "usage")
		raw, _ := json.Marshal(m)
		if _, e := p.Response(raw, "public-model"); e == nil {
			t.Fatal("missing usage fabricated")
		}
	}
}
func TestToolOrReasoningOutputCannotDisappearDuringTextConversion(t *testing.T) {
	for _, kind := range []string{"reasoning", "function_call"} {
		raw := []byte(`{"id":"response_original","object":"response","model":"public-model","status":"completed","output":[{"type":"` + kind + `","arguments":"private tool data"}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}`)
		if _, e := (Pair{Chat, Responses}).Response(raw, "public-model"); e == nil {
			t.Fatal("unsupported output silently removed")
		}
	}
}
func TestBufferedSSEHasActualTerminalAndValidUtf8ForEveryPair(t *testing.T) {
	for _, p := range pairs() {
		out, e := p.Response(document(p.Backend), "public-model")
		if e != nil {
			t.Fatal(e)
		}
		frames, e := p.Frames(out, true)
		clear(out)
		if e != nil {
			t.Fatal(p, e)
		}
		last := frames[len(frames)-1]
		switch p.Client {
		case Chat:
			if string(last.Data) != "[DONE]" {
				t.Fatal("missing Chat terminal")
			}
		case Responses:
			if last.Event != "response.completed" {
				t.Fatal("missing Responses terminal")
			}
		case Messages:
			if last.Event != "message_stop" {
				t.Fatal("missing Messages terminal")
			}
		}
		for _, f := range frames {
			if !utf8.Valid(f.Data) || len(f.Data)+len(f.Event)+16 > MaximumEvent {
				t.Fatal("invalid/oversized output event")
			}
		}
		ClearFrames(frames)
	}
}
func TestNoBufferedSuccessForMissingTerminalOrOversizedFinalEvent(t *testing.T) {
	p := Pair{Responses, Chat}
	out, e := p.Response(document(Chat), "public-model")
	if e != nil {
		t.Fatal(e)
	}
	defer clear(out)
	for _, raw := range [][]byte{bytes.Replace(out, []byte(`"completed"`), []byte(`"in_progress"`), 1), bytes.ReplaceAll(out, []byte("你好🌏"), []byte(strings.Repeat("x", MaximumEvent)))} {
		if frames, e := p.Frames(raw, true); e == nil {
			ClearFrames(frames)
			t.Fatal("partial or oversized stream became success")
		}
	}
}
func TestFramesClearOnlyOwnedBytes(t *testing.T) {
	p := Pair{Chat, Messages}
	out, e := p.Response(document(Messages), "public-model")
	if e != nil {
		t.Fatal(e)
	}
	before := append([]byte(nil), out...)
	frames, e := p.Frames(out, true)
	if e != nil {
		t.Fatal(e)
	}
	owned := frames[0].Data
	ClearFrames(frames)
	for _, b := range owned {
		if b != 0 {
			t.Fatal("owned buffer retained")
		}
	}
	if !bytes.Equal(out, before) {
		t.Fatal("caller document mutated")
	}
}
func TestUnrepresentableStopIsRejectedBeforeBackendSubmission(t *testing.T) {
	raw := bytes.TrimSuffix(input(Chat, false), []byte("}"))
	raw = append(raw, []byte(`,"stop":["END"]}`)...)
	if _, e := (Pair{Chat, Responses}).Request(raw, "engine-local-text"); e == nil {
		t.Fatal("stop sequence silently dropped")
	}
}
func TestNonzeroCacheReasoningOrOtherUsageCannotDisappearIntoBasicTotals(t *testing.T) {
	for _, field := range []string{`"prompt_tokens_details":{"cached_tokens":2}`, `"completion_tokens_details":{"reasoning_tokens":1}`, `"future_billable_tokens":1`} {
		raw := bytes.Replace(document(Chat), []byte(`"total_tokens":10`), []byte(`"total_tokens":10,`+field), 1)
		if _, e := (Pair{Responses, Chat}).Response(raw, "public-model"); e == nil {
			t.Fatal("nonzero detailed accounting silently omitted")
		}
	}
}
func TestMissingOptionalBreakdownDoesNotProduceInventedZeroDetails(t *testing.T) {
	for _, p := range pairs() {
		out, e := p.Response(document(p.Backend), "public-model")
		if e != nil {
			t.Fatal(e)
		}
		for _, key := range []string{"cached_tokens", "reasoning_tokens", "audio_tokens", "cache_creation_input_tokens"} {
			if bytes.Contains(out, []byte(key)) {
				t.Fatal("unreported breakdown invented", key)
			}
		}
		clear(out)
	}
}
