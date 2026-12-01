package controlhttp

import (
	"net/http"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/shared/fault"
	"strings"
)

func (s *Server) blindExecutionAvailable(w http.ResponseWriter, r *http.Request) bool {
	if !s.noQuery(w, r) {
		return false
	}
	if s.c.BlindExecution == nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Independent E2E execution issuer is not configured"))
		return false
	}
	return true
}
func (s *Server) issueOriginalBlindExecution(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindExecutionAvailable(w, r) {
		return
	}
	var in struct{}
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindExecution.Issue(r.Context(), a.p, call, key)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 201, v, e)
}
func (s *Server) getOriginalBlindExecution(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindExecutionAvailable(w, r) {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindExecution.Get(r.Context(), a.p, call)
	s.writeBlind(w, r, 200, v, e)
}

func (s *Server) getOriginalBlindExecutionEvidence(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindExecutionAvailable(w, r) {
		return
	}
	call, _, _ := blindParts(r)
	v, e := s.c.BlindExecution.Evidence(r.Context(), a.p, call)
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) claimOriginalBlindExecution(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindExecutionAvailable(w, r) {
		return
	}
	var in devicecontrol.LeaseClaim
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.BlindExecution.Claim(r.Context(), a.p, in, key)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, e)
}
func (s *Server) reportOriginalBlindExecution(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindExecutionAvailable(w, r) {
		return
	}
	var in blindexecution.Report
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	lease := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/runner/blind-leases/"), "/")[0]
	if in.Lease != lease {
		s.appError(w, r, fault.New(fault.Invalid, "Exact original E2E lease report required"))
		return
	}
	v, e := s.c.BlindExecution.Report(r.Context(), a.p, in, key)
	if e == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, e)
}
