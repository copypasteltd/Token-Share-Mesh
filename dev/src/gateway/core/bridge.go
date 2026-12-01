package core

import (
	"bytes"
	"context"

	"p11.local/compute/gateway/sub2compat"
)

func bridgeDialect(p Profile) sub2compat.Dialect {
	switch p {
	case ChatText:
		return sub2compat.Chat
	case ResponsesText:
		return sub2compat.Responses
	case MessagesText:
		return sub2compat.Messages
	}
	return ""
}
func bridgePair(p Profile) sub2compat.Pair {
	return sub2compat.Pair{Client: bridgeDialect(p.clientProfile()), Backend: bridgeDialect(p.backendProfile())}
}
func nativeBinding(b Binding, backend bool) Binding {
	if backend {
		b.Profile = b.Profile.backendProfile()
	} else {
		b.Profile = b.Profile.clientProfile()
	}
	return b
}
func validateRequest(raw []byte, b Binding, l Limits) (request, error) {
	original, e := validateNativeRequest(raw, nativeBinding(b, false), l)
	if e != nil || b.Profile.clientProfile() == b.Profile.backendProfile() {
		return original, e
	}
	defer clear(original.raw)
	converted, e := bridgePair(b.Profile).Request(original.raw, b.BackendModel)
	if e != nil {
		return request{}, errProtocol
	}
	defer clear(converted)
	backend := nativeBinding(b, true)
	backend.PublicModel = b.BackendModel
	checked, e := validateNativeRequest(converted, backend, l)
	if e != nil || checked.stream || checked.maxOutput != original.maxOutput {
		clear(checked.raw)
		return request{}, errProtocol
	}
	checked.stream, checked.includeUsage, checked.hash = original.stream, original.includeUsage, original.hash
	return checked, nil
}

// Buffered conversion validates the ORIGINAL native document first, then the
// converted dialect and identical usage/terminal. No EOF finalizer is invoked.
func bridgedResponse(raw []byte, b Binding, max int) ([]byte, string, *Usage, error) {
	if b.Profile.clientProfile() == b.Profile.backendProfile() {
		return responseJSON(raw, b, max)
	}
	source := nativeBinding(b, true)
	canonical, kind, usage, e := responseJSON(raw, source, max)
	if e != nil {
		return nil, "", nil, e
	}
	defer clear(canonical)
	if usage == nil {
		return nil, "", nil, errProtocol
	}
	converted, e := bridgePair(b.Profile).Response(canonical, b.PublicModel)
	if e != nil {
		return nil, "", nil, errProtocol
	}
	defer clear(converted)
	target := nativeBinding(b, false)
	target.BackendModel = b.PublicModel
	result, targetKind, targetUsage, e := responseJSON(converted, target, max)
	if e != nil || targetUsage == nil || *targetUsage != *usage || targetKind != kind {
		clear(result)
		return nil, "", nil, errProtocol
	}
	return result, kind, targetUsage, nil
}

// Every converted SSE frame, including the complete terminal, is checked before
// any response header is exposed. The explicit BUFFERED profile discloses that
// backend completion precedes client deltas; native SSE remains incremental.
func bufferedFrames(raw []byte, b Binding, include bool, limits Limits, kind string, usage *Usage) ([]sub2compat.Frame, error) {
	frames, e := bridgePair(b.Profile).Frames(raw, include)
	if e != nil {
		return nil, errProtocol
	}
	state := streamState{b: nativeBinding(b, false), includeUsage: include}
	state.b.BackendModel = b.PublicModel
	for _, frame := range frames {
		if len(frame.Data)+len(frame.Event)+16 > limits.EventBytes {
			sub2compat.ClearFrames(frames)
			return nil, errProtocol
		}
		data, e := state.event(frame.Event, frame.Data)
		clear(data)
		if e != nil {
			sub2compat.ClearFrames(frames)
			return nil, errProtocol
		}
	}
	if !state.terminal || state.terminalKind != kind || usage == nil || ((state.b.Profile != ChatText || include) && (state.usage == nil || *state.usage != *usage)) {
		sub2compat.ClearFrames(frames)
		return nil, errProtocol
	}
	return frames, nil
}

func writeBufferedFrames(ctx context.Context, frames []sub2compat.Frame, write func([]byte) error) error {
	for _, frame := range frames {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var wire bytes.Buffer
		if frame.Event != "" {
			wire.WriteString("event: ")
			wire.WriteString(frame.Event)
			wire.WriteByte('\n')
		}
		wire.WriteString("data: ")
		wire.Write(frame.Data)
		wire.WriteString("\n\n")
		if e := write(wire.Bytes()); e != nil {
			return e
		}
	}
	return nil
}
