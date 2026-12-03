package controlhttp

import (
	"net/http"
	"p11.local/compute/internal/rental"
	"strings"
)

func meterCalculationID(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) >= 4 && parts[0] == "rental-sessions" && parts[2] == "meter-calculations" {
		return parts[3]
	}
	return ""
}
func (s *Server) calculateRentalMeterStatement(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.MeterCalculateWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.CalculateMeter(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
func (s *Server) getRentalMeterStatement(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetMeterStatement(r.Context(), a.p, rentalID(r), "")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) getRentalMeterCalculation(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetMeterStatement(r.Context(), a.p, rentalID(r), meterCalculationID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) listRentalMeterCalculationItems(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "after_sequence")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListMeterItems(r.Context(), a.p, rentalID(r), meterCalculationID(r), q.Get("after_sequence"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, false)
}
func (s *Server) decideRentalMeterStatement(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.MeterDecisionWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.DecideMeter(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	intervalReceipt(w, v, v.Replayed)
}
