package controlhttp

import (
	"net/http"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
)

func originalBlindChunkTransfer(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) != 6 || parts[0] != "blind-calls" || parts[2] != "objects" || parts[4] != "chunks" || !ids.Valid(parts[1]) || !ids.Valid(parts[3]) {
		return false
	}
	index, e := strconv.Atoi(parts[5])
	return e == nil && index >= 0 && index < blindwire.MaximumChunks && strconv.Itoa(index) == parts[5]
}

func (s *Server) blindAvailable(w http.ResponseWriter, r *http.Request) bool {
	if !s.noQuery(w, r) {
		return false
	}
	if s.c.BlindTransfer == nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Original blind transport is not configured"))
		return false
	}
	return true
}
func (s *Server) writeBlind(w http.ResponseWriter, r *http.Request, status int, v any, e error) {
	if e != nil {
		s.appError(w, r, e)
		return
	}
	raw, e := canonicaljson.Encode(v, blindwire.MaximumReply)
	if e != nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Bounded original cipher response unavailable"))
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
func blindParts(r *http.Request) (call, object, index string) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/blind-calls/"), "/")
	if len(parts) > 0 {
		call = parts[0]
	}
	if len(parts) > 2 {
		object = parts[2]
	}
	if len(parts) > 4 {
		index = parts[4]
	}
	return
}
func (s *Server) prepareOriginalBlindCall(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.Prepare
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	order := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/orders/"), "/")[0]
	v, e := s.c.BlindTransfer.Prepare(r.Context(), a.p, order, in, key)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 201, v, e)
}
func (s *Server) getOriginalBlindCall(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindTransfer.GetCall(r.Context(), a.p, call)
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) authorizeOriginalBlindObject(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.ObjectRequest
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindTransfer.AuthorizeObject(r.Context(), a.p, call, in, key)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 201, v, e)
}
func (s *Server) getOriginalBlindObject(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	call, object, _ := blindParts(r)
	v, e := s.c.BlindTransfer.GetObject(r.Context(), a.p, call, object)
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) beginOriginalBlindObject(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.Begin
	if !s.body(w, r, &in) {
		return
	}
	if _, ok := s.idempotency(w, r); !ok {
		return
	}
	call, object, _ := blindParts(r)
	v, e := s.c.BlindTransfer.Begin(r.Context(), a.p, call, object, in)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) putOriginalBlindChunk(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.Chunk
	if !s.body(w, r, &in) {
		return
	}
	if _, ok := s.idempotency(w, r); !ok {
		return
	}
	call, object, index := blindParts(r)
	if in.Index != index {
		s.appError(w, r, fault.New(fault.Invalid, "Exact original cipher chunk index required"))
		return
	}
	v, e := s.c.BlindTransfer.Put(r.Context(), a.p, call, object, in)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) sealOriginalBlindObject(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.Seal
	if !s.body(w, r, &in) {
		return
	}
	if _, ok := s.idempotency(w, r); !ok {
		return
	}
	call, object, _ := blindParts(r)
	v, e := s.c.BlindTransfer.Seal(r.Context(), a.p, call, object, in)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) getOriginalBlindChunk(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	call, object, index := blindParts(r)
	v, e := s.c.BlindTransfer.ReadChunk(r.Context(), a.p, call, object, index)
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) revokeOriginalBlindCall(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blindwire.Revocation
	if !s.body(w, r, &in) {
		return
	}
	if _, ok := s.idempotency(w, r); !ok {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindTransfer.Revoke(r.Context(), a.p, call, in)
	s.writeBlind(w, r, 200, v, e)
}
