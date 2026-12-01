package controlhttp

import (
	"io"
	"mime"
	"net/http"
	"net/url"
	"p11.local/compute/internal/disputes"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"strconv"
	"strings"
)

func (s *Server) disputesAvailable(w http.ResponseWriter, r *http.Request) bool {
	if s.c.Disputes == nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Original dispute policy/service is unavailable"))
		return false
	}
	return true
}
func disputeIDs(r *http.Request) (string, string) {
	p := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(p) > 2 && p[0] == "admin" {
		return p[2], ""
	}
	if len(p) > 1 {
		copy := ""
		if len(p) > 3 && p[2] == "copies" {
			copy = p[3]
		}
		return p[1], copy
	}
	return "", ""
}
func disputeResponse(w http.ResponseWriter, status int, v disputes.Case) {
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, status, v)
}
func (s *Server) disputePage(w http.ResponseWriter, r *http.Request, history bool) (string, int, bool) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	bad := e != nil
	limit := 10
	cursor := ""
	if !bad {
		for k, v := range q {
			if (k != "cursor" && k != "limit") || len(v) != 1 {
				bad = true
			}
		}
		cursor = q.Get("cursor")
		if raw := q.Get("limit"); raw != "" {
			limit, e = strconv.Atoi(raw)
			bad = bad || e != nil || strconv.Itoa(limit) != raw
		}
	}
	if history && cursor != "" {
		n, e := strconv.ParseInt(cursor, 10, 32)
		bad = bad || e != nil || n < 1 || strconv.FormatInt(n, 10) != cursor
	} else if cursor != "" && !ids.Valid(cursor) {
		bad = true
	}
	if bad || limit < 1 || limit > 20 {
		s.appError(w, r, fault.New(fault.Invalid, "Invalid original dispute page"))
		return "", 0, false
	}
	return cursor, limit, true
}
func (s *Server) getDisputePolicy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	v, e := s.c.Disputes.Policy(r.Context(), a.p)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) createDispute(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.OpenInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.Disputes.Open(r.Context(), a.p, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 201, v)
}
func (s *Server) getDispute(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.Get(r.Context(), a.p, id)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) listOrderDisputes(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.disputesAvailable(w, r) {
		return
	}
	after, limit, ok := s.disputePage(w, r, false)
	if !ok {
		return
	}
	order, _ := disputeIDs(r)
	v, e := s.c.Disputes.List(r.Context(), a.p, order, after, limit, false)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) listDisputeQueue(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.disputesAvailable(w, r) {
		return
	}
	after, limit, ok := s.disputePage(w, r, false)
	if !ok {
		return
	}
	v, e := s.c.Disputes.List(r.Context(), a.p, "", after, limit, true)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) claimDisputeReview(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.VersionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.Claim(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) replyDispute(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.StatementInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.Reply(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 201, v)
}
func (s *Server) recordDisputeDecision(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.DecisionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.Decide(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) createAppeal(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.AppealInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.Appeal(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 201, v)
}
func (s *Server) closeDispute(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.VersionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.CloseCase(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) createDisputeCopy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	kind, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || kind != "application/json" || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") || r.Header.Get("Content-Encoding") != "" && r.Header.Get("Content-Encoding") != "identity" {
		writeError(w, w.Header().Get("X-Request-ID"), 415, "UNSUPPORTED_MEDIA_TYPE", "UTF-8 JSON required", nil)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, disputes.MaximumCopyRequest))
	defer clear(raw)
	if e != nil {
		writeError(w, w.Header().Get("X-Request-ID"), 413, "PAYLOAD_TOO_LARGE", "Selected copy request exceeds its bound", nil)
		return
	}
	var in disputes.CopyInput
	if strictjson.Decode(raw, &in, disputes.MaximumCopyRequest) != nil {
		s.appError(w, r, fault.New(fault.Invalid, "Invalid selected-copy JSON"))
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.GrantCopy(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 201, v)
}
func (s *Server) readDisputeCopy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	id, copy := disputeIDs(r)
	v, e := s.c.Disputes.ReadCopy(r.Context(), a.p, id, copy)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, 200, v)
}
func (s *Server) confirmDisputeCopyRead(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.CopyActionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, copy := disputeIDs(r)
	v, e := s.c.Disputes.ConfirmCopy(r.Context(), a.p, id, copy, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) revokeDisputeCopy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.CopyActionInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, copy := disputeIDs(r)
	v, e := s.c.Disputes.RevokeCopy(r.Context(), a.p, id, copy, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
func (s *Server) getDisputeHistory(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.disputesAvailable(w, r) {
		return
	}
	after, limit, ok := s.disputePage(w, r, true)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.History(r.Context(), a.p, id, after, limit)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) recoverDisputeCopy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.CopyRecoveryInput
	if !s.body(w, r, &in) {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.RecoverCopy(r.Context(), a.p, id, in)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) abandonDisputeCopy(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.disputesAvailable(w, r) {
		return
	}
	var in disputes.CopyRecoveryInput
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	id, _ := disputeIDs(r)
	v, e := s.c.Disputes.AbandonCopy(r.Context(), a.p, id, in, key)
	if e != nil {
		s.appError(w, r, e)
		return
	}
	disputeResponse(w, 200, v)
}
