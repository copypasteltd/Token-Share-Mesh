package controlhttp

import (
	"net/http"
	av "p11.local/compute/client/protocol/rentalavailability"
	"strings"
)

func (s *Server) recordRentalAvailability(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var report av.Report
	if !s.body(w, r, &report) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.RecordAvailability(r.Context(), a.p, rentalID(r), report, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v.Receipt)
}
func (s *Server) getRentalAvailabilityCandidate(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	id := ""
	if len(parts) == 4 && parts[0] == "rental-sessions" && parts[2] == "availability" {
		id = parts[3]
	}
	v, e := s.c.Rentals.GetAvailabilityCandidate(r.Context(), a.p, rentalID(r), id)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (s *Server) listRentalAvailabilityCandidates(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "after_sequence")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListAvailabilityCandidates(r.Context(), a.p, rentalID(r), q.Get("after_sequence"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
