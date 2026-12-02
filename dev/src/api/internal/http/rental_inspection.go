package controlhttp

import (
	"net/http"
	"strconv"
	"strings"

	"p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/fault"
)

func inspectionID(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) >= 3 && parts[0] == "admin" && (parts[1] == "rental-cleanup-inspections" || parts[1] == "rental-cleanup-inspection-sources") {
		return parts[2]
	}
	return ""
}
func inspectionResponse(w http.ResponseWriter, v rental.InspectionView) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
func (s *Server) submitRentalCleanupInspection(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rentalinspection.Bundle
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.SubmitCleanupInspection(r.Context(), a.p, rentalID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	inspectionResponse(w, v)
}
func (s *Server) getRentalCleanupInspection(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.GetCleanupInspection(r.Context(), a.p, inspectionID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	inspectionResponse(w, v)
}
func (s *Server) listRentalCleanupInspections(w http.ResponseWriter, r *http.Request, a actor) {
	q, e := query(r, "cursor")
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListCleanupInspections(r.Context(), a.p, rentalID(r), q.Get("cursor"))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (s *Server) reviewRentalCleanupInspection(w http.ResponseWriter, r *http.Request, a actor) {
	s.inspectionDecision(w, r, a, false)
}
func (s *Server) revokeRentalCleanupInspection(w http.ResponseWriter, r *http.Request, a actor) {
	s.inspectionDecision(w, r, a, true)
}
func (s *Server) inspectionDecision(w http.ResponseWriter, r *http.Request, a actor, revoke bool) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	var in rental.InspectionReviewWrite
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Rentals.ReviewCleanupInspection(r.Context(), a.p, inspectionID(r), in, key, revoke)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	inspectionResponse(w, v)
}
func (s *Server) listRentalCleanupInspectionSources(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	v, e := s.c.Rentals.ListInspectionSources(r.Context(), a.p, rentalID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (s *Server) revokeRentalCleanupInspectionSource(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.rentalAvailable(w, r) {
		return
	}
	id := inspectionID(r)
	if len(id) != 64 {
		s.appError(w, r, fault.New(fault.Invalid, "Original inspection source digest required"))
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
	v, e := s.c.Rentals.RevokeInspectionSource(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
