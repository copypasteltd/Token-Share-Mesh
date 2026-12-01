package controlhttp

import (
	"net/http"
	"net/url"
	"p11.local/compute/internal/reputation"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
)

func (s *Server) reputationAvailable(w http.ResponseWriter, r *http.Request) bool {
	if s.c.Reputation == nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Original trade reputation is unavailable"))
		return false
	}
	return true
}
func reputationID(r *http.Request) string {
	p := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(p) >= 3 && p[0] == "support" {
		return p[2]
	}
	if len(p) >= 2 {
		return p[1]
	}
	return ""
}
func (s *Server) reputationPage(w http.ResponseWriter, r *http.Request) (string, int, bool) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	limit := 20
	after := ""
	bad := e != nil
	if !bad {
		for k, v := range q {
			if (k != "cursor" && k != "limit") || len(v) != 1 {
				bad = true
			}
		}
		after = q.Get("cursor")
		if raw := q.Get("limit"); raw != "" {
			limit, e = strconv.Atoi(raw)
			bad = bad || e != nil || strconv.Itoa(limit) != raw
		}
	}
	if bad || after != "" && !ids.Valid(after) || limit < 1 || limit > 50 {
		s.appError(w, r, fault.New(fault.Invalid, "Invalid review page"))
		return "", 0, false
	}
	return after, limit, true
}
func reviewResponse(w http.ResponseWriter, status int, v reputation.Review) {
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, status, v)
}
func (s *Server) createReview(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.reputationAvailable(w, r) {
		return
	}
	var in reputation.Write
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.Create(r.Context(), a.p, reputationID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	reviewResponse(w, 201, v)
}
func (s *Server) getOrderReviews(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.reputationAvailable(w, r) {
		return
	}
	v, e := s.c.Reputation.Order(r.Context(), a.p, reputationID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) getTradeReview(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.reputationAvailable(w, r) {
		return
	}
	v, e := s.c.Reputation.Get(r.Context(), a.p, reputationID(r))
	if e != nil {
		s.appError(w, r, e)
		return
	}
	reviewResponse(w, 200, v)
}
func (s *Server) getSellerReputation(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.reputationAvailable(w, r) {
		return
	}
	after, limit, ok := s.reputationPage(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.Seller(r.Context(), a.p, reputationID(r), after, limit)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) createReviewAppeal(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.reputationAvailable(w, r) {
		return
	}
	var in reputation.AppealInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.Appeal(r.Context(), a.p, reputationID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	reviewResponse(w, 201, v)
}
func (s *Server) listReviewModerationQueue(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.reputationAvailable(w, r) {
		return
	}
	after, limit, ok := s.reputationPage(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.Queue(r.Context(), a.p, after, limit)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) decideReviewModeration(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.reputationAvailable(w, r) {
		return
	}
	var in reputation.DecisionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.Decide(r.Context(), a.p, reputationID(r), in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	reviewResponse(w, 200, v)
}
func (s *Server) getReviewHistory(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.reputationAvailable(w, r) {
		return
	}
	after, limit, ok := s.reputationPage(w, r)
	if !ok {
		return
	}
	v, e := s.c.Reputation.History(r.Context(), a.p, reputationID(r), after, limit)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
