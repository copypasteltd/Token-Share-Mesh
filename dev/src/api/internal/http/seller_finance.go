package controlhttp

import (
	"net/http"
	"net/url"
	"p11.local/compute/internal/payments"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
)

func (s *Server) sellerFinanceAvailable(w http.ResponseWriter, r *http.Request) bool {
	if s.c.SellerFinance == nil {
		s.appError(w, r, fault.New(fault.Unavailable, "Original seller finance configuration required"))
		return false
	}
	return true
}
func financeID(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix+"/"), "/")
	if len(parts) > 2 && parts[0] == "admin" {
		return parts[2]
	}
	if len(parts) > 1 {
		return parts[1]
	}
	return ""
}
func sellerFinanceResponse(w http.ResponseWriter, v payments.SellerFinanceView) {
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	if v.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	writeJSON(w, 200, v)
}
func (s *Server) financePagination(w http.ResponseWriter, r *http.Request, numeric bool) (string, int, bool) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	limit := 10
	after := q.Get("cursor")
	bad := e != nil
	for k, v := range q {
		if (k != "cursor" && k != "limit") || len(v) != 1 {
			bad = true
		}
	}
	if raw, ok := q["limit"]; ok {
		n, e := strconv.Atoi(raw[0])
		if e != nil || n < 1 || n > 20 || strconv.Itoa(n) != raw[0] {
			bad = true
		} else {
			limit = n
		}
	}
	if after != "" {
		if numeric {
			n, e := strconv.ParseInt(after, 10, 31)
			if e != nil || n < 1 || n >= 2147483646 || strconv.FormatInt(n, 10) != after {
				bad = true
			}
		} else if !ids.Valid(after) {
			bad = true
		}
	}
	if bad {
		s.appError(w, r, fault.New(fault.Invalid, "Bounded original finance pagination required"))
		return "", 0, false
	}
	return after, limit, true
}
func (s *Server) closeSellerFinanceOrder(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	var in payments.SellerFinanceVersion
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.CloseOrder(r.Context(), a.p, financeID(r), in, key)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) getOrderSellerFinance(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	v, e := s.c.SellerFinance.OrderFinance(r.Context(), a.p, financeID(r))
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) listOwnSettlements(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeList(w, r, a, false)
}
func (s *Server) listSettlementBatchQueue(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeList(w, r, a, true)
}
func (s *Server) financeList(w http.ResponseWriter, r *http.Request, a actor, staff bool) {
	if !s.sellerFinanceAvailable(w, r) {
		return
	}
	after, limit, ok := s.financePagination(w, r, false)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.ListBatches(r.Context(), a.p, after, limit, staff)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) getSettlement(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeGet(w, r, a, true, false)
}
func (s *Server) getSettlementBatch(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeGet(w, r, a, false, true)
}
func (s *Server) financeGet(w http.ResponseWriter, r *http.Request, a actor, settlement, staff bool) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	v, e := s.c.SellerFinance.GetBatch(r.Context(), a.p, financeID(r), settlement, staff)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	sellerFinanceResponse(w, v)
}
func (s *Server) listSellerFinanceRoutes(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.sellerFinanceAvailable(w, r) {
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["order_id"]) != 1 || !ids.Valid(q.Get("order_id")) {
		s.appError(w, r, fault.New(fault.Invalid, "One exact original order required"))
		return
	}
	v, e := s.c.SellerFinance.Routes(r.Context(), a.p, q.Get("order_id"))
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, map[string]any{"order_id": q.Get("order_id"), "items": v})
}
func (s *Server) createSettlementBatch(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	var in payments.SellerFinancePrepare
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.Prepare(r.Context(), a.p, in, key)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	sellerFinanceResponse(w, v)
}
func (s *Server) approveSettlementBatch(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	var in payments.SellerFinanceReview
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.ReviewBatch(r.Context(), a.p, financeID(r), in, key)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	sellerFinanceResponse(w, v)
}
func (s *Server) submitSettlementBatch(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeProgress(w, r, a, false)
}
func (s *Server) querySettlementBatch(w http.ResponseWriter, r *http.Request, a actor) {
	s.financeProgress(w, r, a, true)
}
func (s *Server) financeProgress(w http.ResponseWriter, r *http.Request, a actor, query bool) {
	if !s.noQuery(w, r) || !s.sellerFinanceAvailable(w, r) {
		return
	}
	var in payments.SellerFinanceVersion
	if !s.body(w, r, &in) {
		return
	}
	key, ok := s.idempotency(w, r)
	if !ok {
		return
	}
	var v payments.SellerFinanceView
	var e error
	if query {
		v, e = s.c.SellerFinance.QueryBatch(r.Context(), a.p, financeID(r), in, key)
	} else {
		v, e = s.c.SellerFinance.SubmitBatch(r.Context(), a.p, financeID(r), in, key)
	}
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	sellerFinanceResponse(w, v)
}
func (s *Server) getSellerFinanceHistory(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.sellerFinanceAvailable(w, r) {
		return
	}
	after, limit, ok := s.financePagination(w, r, true)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.History(r.Context(), a.p, financeID(r), after, limit)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) getSellerFinanceItems(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.sellerFinanceAvailable(w, r) {
		return
	}
	after, limit, ok := s.financePagination(w, r, false)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.Items(r.Context(), a.p, financeID(r), after, limit)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) getSellerFinanceIssues(w http.ResponseWriter, r *http.Request, a actor) {
	if !s.sellerFinanceAvailable(w, r) {
		return
	}
	after, limit, ok := s.financePagination(w, r, false)
	if !ok {
		return
	}
	v, e := s.c.SellerFinance.Issues(r.Context(), a.p, financeID(r), after, limit)
	if e != nil {
		s.paymentError(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
