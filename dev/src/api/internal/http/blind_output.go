package controlhttp

import (
	"net/http"
	"p11.local/compute/shared/blinddelivery"
)

func (s *Server) reserveOriginalBlindDelivery(w http.ResponseWriter, r *http.Request, a actor) {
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
	v, err := s.c.BlindExecution.ReserveDelivery(r.Context(), a.p, call, key)
	if err == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 201, v, err)
}
func (s *Server) getOriginalBlindDelivery(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	call, _, _ := blindParts(r)
	v, err := s.c.BlindTransfer.GetDelivery(r.Context(), a.p, call)
	s.writeBlind(w, r, 200, v, err)
}
func (s *Server) recordOriginalBlindReadReceipt(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.blindAvailable(w, r) {
		return
	}
	var in blinddelivery.Receipt
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	call, _, _ := blindParts(r)
	v, err := s.c.BlindTransfer.RecordReadReceipt(r.Context(), a.p, call, in, key)
	if err == nil && v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	s.writeBlind(w, r, 200, v, err)
}
