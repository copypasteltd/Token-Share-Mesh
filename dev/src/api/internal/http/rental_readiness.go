package controlhttp

import (
	"net/http"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/internal/rental"
	"strconv"
	"strings"
)

func readyObservationID(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) == 5 && parts[0] == "rental-sessions" && parts[2] == "readiness" && parts[3] == "observations" {
		return parts[4]
	}
	if len(parts) >= 3 && parts[0] == "admin" && (parts[1] == "rental-readiness-observations" || parts[1] == "rental-readiness-sources") {
		return parts[2]
	}
	return ""
}
func readinessResponse(w http.ResponseWriter, v rental.ReadinessView) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
func (s *Server) createRentalReadinessChallenge(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.ReadinessChallengeWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, replay, e := s.c.Rentals.CreateReadinessChallenge(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if replay {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
func (s *Server) submitRentalReadinessObservation(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rentalready.Bundle
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.SubmitReadinessObservation(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	readinessResponse(w, v)
}
func (s *Server) getRentalReadinessObservation(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetReadinessObservation(r.Context(), a.p, rentalID(r), readyObservationID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	readinessResponse(w, v)
}
func (s *Server) listRentalReadinessObservations(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "cursor")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListReadinessObservations(r.Context(), a.p, rentalID(r), q.Get("cursor"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (s *Server) reviewRentalReadinessObservation(w http.ResponseWriter, r *http.Request, a actor) {
	s.readinessDecision(w, r, a, false)
}
func (s *Server) revokeRentalReadinessObservation(w http.ResponseWriter, r *http.Request, a actor) {
	s.readinessDecision(w, r, a, true)
}
func (s *Server) readinessDecision(w http.ResponseWriter, r *http.Request, a actor, revoke bool) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.ReadinessReviewWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ReviewReadinessObservation(r.Context(), a.p, readyObservationID(r), in, key, revoke)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	readinessResponse(w, v)
}
func (s *Server) listRentalReadinessSources(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListReadinessSources(r.Context(), a.p, rentalID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (s *Server) revokeRentalReadinessSource(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.SourceRevokeWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.RevokeReadinessSource(r.Context(), a.p, readyObservationID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
