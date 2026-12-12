package controlhttp

import (
	"net/http"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/rental"
)

func (s *Server) listRentalGapContexts(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "after_sequence")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListGapContexts(r.Context(), a.p, rentalID(r), q.Get("after_sequence"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) submitRentalGapVerification(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rentalmeter.GapBundle
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.SubmitGapVerification(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) getRentalGapVerification(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetGapVerification(r.Context(), a.p, rentalID(r), intervalTarget(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) listRentalGapVerifications(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "cursor")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListGapVerifications(r.Context(), a.p, rentalID(r), q.Get("cursor"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) reviewRentalGapVerification(w http.ResponseWriter, r *http.Request, a actor) {
	s.gapDecision(w, r, a, false)
}
func (s *Server) revokeRentalGapVerification(w http.ResponseWriter, r *http.Request, a actor) {
	s.gapDecision(w, r, a, true)
}
func (s *Server) gapDecision(w http.ResponseWriter, r *http.Request, a actor, revoke bool) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.GapReviewWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ReviewGapVerification(r.Context(), a.p, intervalTarget(r), in, key, revoke)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) listRentalMeterCalculationGaps(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "after_sequence")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListMeterGaps(r.Context(), a.p, rentalID(r), meterCalculationID(r), q.Get("after_sequence"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
