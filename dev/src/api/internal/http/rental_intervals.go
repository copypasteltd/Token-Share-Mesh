package controlhttp

import (
	"net/http"
	"strings"

	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/rental"
)

func intervalTarget(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) >= 3 && parts[0] == "admin" {
		return parts[2]
	}
	if len(parts) >= 4 && parts[0] == "rental-sessions" {
		return parts[3]
	}
	return ""
}
func intervalReceipt(w http.ResponseWriter, v any, replayed bool) {
	w.Header().Set("Cache-Control", "no-store")
	if replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
func (s *Server) applyRentalIntervalMeterSource(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.IntervalSourceApplyWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ApplyIntervalSource(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) getRentalIntervalMeterSourceApplication(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetIntervalSourceApplication(r.Context(), a.p, rentalID(r), intervalTarget(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) listRentalIntervalMeterSources(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListIntervalSources(r.Context(), a.p, rentalID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) reviewRentalIntervalMeterSource(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.IntervalSourceReviewWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ReviewIntervalSource(r.Context(), a.p, intervalTarget(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) revokeRentalIntervalMeterSource(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.IntervalSourceRevokeWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.RevokeIntervalSource(r.Context(), a.p, intervalTarget(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) submitRentalIntervalVerification(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rentalmeter.Bundle
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.SubmitIntervalVerification(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) getRentalIntervalVerification(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetIntervalVerification(r.Context(), a.p, rentalID(r), intervalTarget(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) listRentalIntervalVerifications(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "cursor")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListIntervalVerifications(r.Context(), a.p, rentalID(r), q.Get("cursor"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) reviewRentalIntervalVerification(w http.ResponseWriter, r *http.Request, a actor) {
	s.intervalDecision(w, r, a, false)
}
func (s *Server) revokeRentalIntervalVerification(w http.ResponseWriter, r *http.Request, a actor) {
	s.intervalDecision(w, r, a, true)
}
func (s *Server) intervalDecision(w http.ResponseWriter, r *http.Request, a actor, revoke bool) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.IntervalReviewWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ReviewIntervalVerification(r.Context(), a.p, intervalTarget(r), in, key, revoke)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) getRentalVerifiedAvailability(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "after_sequence", "through_sequence")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetVerifiedAvailability(r.Context(), a.p, rentalID(r), q.Get("after_sequence"), q.Get("through_sequence"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
