package rental

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
)

type meterFunds struct {
	Payment      string    `json:"payment_id"`
	Allocation   string    `json:"allocation_id"`
	Receipt      string    `json:"paid_receipt_id"`
	Amount       money.Fen `json:"paid_fen"`
	ApprovalHash string    `json:"allocation_approval_sha256"`
	ScopeHash    string    `json:"payment_scope_sha256"`
	RefundCount  int64     `json:"nonfailed_refund_count"`
}

// Financial HISTORY remains readable after the sale/execution window expires.
// Its original VERIFIED_PAID archive is authoritative; no new financial call or
// mutable client-paid flag is consumed. Pending refunds prevent new acceptance.
func meterFundsTx(ctx context.Context, tx pgx.Tx, r sessionRecord) (meterFunds, error) {
	var f meterFunds
	var approval []byte
	var hash, order, buyer, seller, contract, environment string
	e := tx.QueryRow(ctx, `SELECT f.payment_id,f.id,f.receipt_id,f.amount_fen,f.approval_digest,f.scope_hash,f.approval_raw,f.order_id,f.buyer_id,f.seller_id,f.contract_hash,f.environment,(SELECT count(*) FROM p11.refunds x WHERE x.order_id=f.order_id AND x.state<>'FAILED') FROM p11.order_fundings f JOIN p11.payments p ON p.id=f.payment_id AND p.order_id=f.order_id JOIN p11.payment_machine_receipts paid ON paid.id=f.receipt_id AND paid.payment_id=p.id JOIN p11.payment_machine_contexts context ON context.payment_id=p.id WHERE f.order_id=$1 AND f.payment_id=$2 AND f.profile='P11_ORIGINAL_ORDER_FUNDS_1' AND p.state='SETTLED' AND p.provider='ALIPAY' AND p.environment=f.environment AND p.purpose='ORDER' AND p.purpose_ref=f.order_id AND p.product_profile_revision='P11_MACHINE_PAY_PREPAID_1' AND paid.kind='VERIFIED_PAID' AND paid.scope_hash=f.scope_hash AND paid.channel_reference=p.channel_reference AND context.scope_hash=f.scope_hash AND p.amount_fen=f.amount_fen FOR SHARE OF f,p,paid,context`, r.Session.Contract.Order, r.Payment).Scan(&f.Payment, &f.Allocation, &f.Receipt, &f.Amount, &hash, &f.ScopeHash, &approval, &order, &buyer, &seller, &contract, &environment, &f.RefundCount)
	if e == pgx.ErrNoRows {
		return f, fault.New(fault.Conflict, "Original verified allocated rental payment required")
	}
	if e != nil {
		return f, e
	}
	c := r.Session.Contract
	if order != c.Order || buyer != c.Buyer || seller != c.Seller || contract != c.ContractHash || environment != c.PaymentEnvironment || f.Amount < c.Budget || outbox.Digest(approval) != hash {
		return f, fault.New(fault.Unavailable, "Original rental funding history differs")
	}
	f.ApprovalHash = hash
	return f, nil
}
func meterTermsTx(ctx context.Context, tx pgx.Tx, r sessionRecord, funds meterFunds) ([]string, money.Fen, error) {
	var raw []byte
	var digest string
	if e := tx.QueryRow(ctx, `SELECT state_raw,state_digest FROM p11.rental_session_history WHERE session_id=$1 AND version=1`, r.Session.ID).Scan(&raw, &digest); e != nil {
		return nil, 0, e
	}
	var first Session
	if outbox.Digest(raw) != digest || strictjson.Decode(raw, &first, 65536) != nil || first.revision(1) != nil || first.Terms != 1 || first.Budget != r.Session.Contract.Budget || first.Contract.Order != r.Session.Contract.Order || cleanupScope(first) != cleanupScope(r.Session) {
		return nil, 0, fault.New(fault.Unavailable, "Original rental terms history required")
	}
	contract, _ := json.Marshal(first.Contract)
	current, _ := json.Marshal(r.Session.Contract)
	if !bytes.Equal(contract, current) {
		return nil, 0, ErrMeter
	}
	generation, e := strconv.ParseInt(first.Generation, 10, 64)
	if e != nil || generation < 1 {
		return nil, 0, ErrMeter
	}
	rebuilt, e := Reserve(first.ID, first.TermsRef, first.Contract, ResourceSnapshot{Resource: first.Contract.Resource, Seller: first.Contract.Seller, Device: first.Contract.Device, Generation: strconv.FormatInt(generation-1, 10), Phase: "FREE"}, first.Created)
	if e != nil || rebuilt.TermsHash != first.TermsHash {
		return nil, 0, ErrMeter
	}
	terms := []string{first.TermsRef}
	hash := first.TermsHash
	budget := first.Budget
	paid := funds.Amount
	rows, e := tx.Query(ctx, `SELECT id,terms_revision,terms_snapshot,terms_hash,added_budget_fen,proposed_ends_at,payment_id FROM p11.rental_renewals WHERE session_id=$1 AND state='APPLIED' ORDER BY terms_revision LIMIT 129`, r.Session.ID)
	if e != nil {
		return nil, 0, e
	}
	type retained struct {
		id, payment, hash string
		revision          int64
		raw               []byte
		added             money.Fen
		deadline          time.Time
	}
	items := []retained{}
	for rows.Next() {
		var item retained
		if e = rows.Scan(&item.id, &item.revision, &item.raw, &item.hash, &item.added, &item.deadline, &item.payment); e != nil {
			rows.Close()
			return nil, 0, e
		}
		items = append(items, item)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, 0, e
	}
	if len(items) > 127 {
		return nil, 0, ErrMeter
	}
	lastDeadline := first.HardDeadline
	for _, item := range items {
		var t RenewalTerms
		if strictjson.Decode(item.raw, &t, 16384) != nil {
			return nil, 0, ErrMeter
		}
		canonical, _ := json.Marshal(t)
		price, _ := json.Marshal(t.Price)
		basePrice, _ := json.Marshal(first.Contract.Price)
		if t.AddedBudget <= 0 {
			return nil, 0, ErrMeter
		}
		newBudget, addErr := money.Add(budget, t.AddedBudget)
		if addErr != nil {
			return nil, 0, addErr
		}
		if outbox.Digest(canonical) != item.hash || t.Profile != TermsProfile || t.Reference != item.id || t.Session != r.Session.ID || t.Order != first.Contract.Order || t.Buyer != first.Contract.Buyer || t.Seller != first.Contract.Seller || t.Payment != item.payment || t.Revision != int64(len(terms)+1) || t.Revision != item.revision || t.PreviousHash != hash || t.EnvironmentHash != first.Contract.EnvironmentHash || !bytes.Equal(price, basePrice) || t.AddedBudget != item.added || t.Budget != newBudget || !t.NewDeadline.Equal(item.deadline) || !lastDeadline.IsZero() && !t.NewDeadline.After(lastDeadline) {
			return nil, 0, ErrMeter
		}
		var amount money.Fen
		var valid bool
		e = tx.QueryRow(ctx, `SELECT p.amount_fen,p.state='SETTLED' AND p.environment=$3 AND p.purpose='RENTAL_RENEWAL' AND p.purpose_ref=$2 AND EXISTS(SELECT 1 FROM p11.payment_machine_receipts receipt JOIN p11.payment_machine_contexts context ON context.payment_id=receipt.payment_id WHERE receipt.payment_id=p.id AND receipt.kind='VERIFIED_PAID' AND receipt.channel_reference=p.channel_reference AND receipt.scope_hash=context.scope_hash) FROM p11.payments p WHERE p.id=$1 AND p.order_id=$4 FOR SHARE OF p`, item.payment, item.id, first.Contract.PaymentEnvironment, first.Contract.Order).Scan(&amount, &valid)
		if e != nil {
			return nil, 0, e
		}
		if !valid || amount != item.added {
			return nil, 0, ErrMeter
		}
		next, e := money.Add(paid, amount)
		if e != nil {
			return nil, 0, e
		}
		paid = next
		budget = t.Budget
		hash = item.hash
		terms = append(terms, item.id)
		lastDeadline = t.NewDeadline
	}
	if r.Session.Terms != int64(len(terms)) || r.Session.TermsRef != terms[len(terms)-1] || r.Session.TermsHash != hash || r.Session.Budget != budget || len(terms) > 1 && !r.Session.HardDeadline.Equal(lastDeadline) {
		return nil, 0, ErrMeter
	}
	return terms, paid, nil
}

type historySource struct {
	source     rm.Source
	configured bool
	current    bool
}

// Lock all relevant qualification sources/actors before choosing the one common
// observation time. Locks remain through statement/acceptance commit.
func (s *Service) meterSourcesTx(ctx context.Context, tx pgx.Tx, r sessionRecord) (map[string]historySource, time.Time, error) {
	sources := map[string]historySource{}
	rows, e := tx.Query(ctx, `SELECT DISTINCT src.source_digest,src.source_raw FROM p11.rental_interval_meter_sources src WHERE EXISTS(SELECT 1 FROM p11.rental_interval_verifications v WHERE v.source_digest=src.source_digest AND v.session_id=$1) OR EXISTS(SELECT 1 FROM p11.rental_gap_verifications g WHERE g.source_digest=src.source_digest AND g.session_id=$1) ORDER BY src.source_digest LIMIT 65`, r.Session.ID)
	if e != nil {
		return nil, time.Time{}, e
	}
	for rows.Next() {
		var digest string
		var raw []byte
		if e = rows.Scan(&digest, &raw); e != nil {
			rows.Close()
			return nil, time.Time{}, e
		}
		var source rm.Source
		if strictjson.Decode(raw, &source, 4096) != nil || source.Validate() != nil || source.Digest() != digest {
			rows.Close()
			return nil, time.Time{}, ErrMeter
		}
		sources[digest] = historySource{source: source}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, time.Time{}, e
	}
	if len(sources) > 64 {
		return nil, time.Time{}, ErrMeter
	}
	people := map[string]bool{}
	for _, src := range sources {
		people[src.source.Authority] = true
		people[src.source.Reviewer] = true
	}
	ids := make([]string, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		rows, e := tx.Query(ctx, `SELECT u.id FROM p11.users u WHERE u.id=$1 FOR SHARE`, id)
		if e != nil {
			return nil, time.Time{}, e
		}
		for rows.Next() {
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, time.Time{}, e
		}
		rows, e = tx.Query(ctx, `SELECT id FROM p11.role_grants WHERE user_id=$1 AND role_code IN('METER_AUTHORITY','METER_REVIEWER') ORDER BY id FOR SHARE`, id)
		if e != nil {
			return nil, time.Time{}, e
		}
		for rows.Next() {
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, time.Time{}, e
		}
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		src := sources[name]
		var id string
		if e = tx.QueryRow(ctx, `SELECT id FROM p11.evidence WHERE id=$1 FOR SHARE`, src.source.Evidence).Scan(&id); e != nil {
			return nil, time.Time{}, e
		}
		if e = tx.QueryRow(ctx, `SELECT source_digest FROM p11.rental_interval_meter_sources WHERE source_digest=$1 FOR SHARE`, name).Scan(&id); e != nil {
			return nil, time.Time{}, e
		}
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return nil, time.Time{}, e
	}
	now = now.Round(0).UTC()
	for _, name := range names {
		src := sources[name]
		configured, ok := s.meterSources[name]
		src.configured = ok && configured == src.source
		if src.configured {
			if e = tx.QueryRow(ctx, `SELECT p11.rental_interval_source_approval_current($1,$2,$3)`, src.source.Evidence, r.Session.ID, now).Scan(&src.current); e != nil {
				return nil, time.Time{}, e
			}
		}
		sources[name] = src
	}
	return sources, now, nil
}
func (s *Service) verifyHistoryGrant(r sessionRecord, report av.Report, controlRaw, grantRaw, stateRaw []byte, version int64, expires time.Time) error {
	c := report.Control
	canonical, _ := json.Marshal(c)
	if !bytes.Equal(canonical, controlRaw) {
		return ErrMeter
	}
	var metadata rentalaccess.Metadata
	var state Session
	if strictjson.Decode(grantRaw, &metadata, 8192) != nil || strictjson.Decode(stateRaw, &state, 65536) != nil {
		return ErrMeter
	}
	g := metadata.Claims
	o := r.Session.Contract
	if report.Scope != cleanupScope(r.Session) || g.Profile != rentalaccess.Profile || g.Issuer != s.issuer || metadata.Profile != rentalaccess.Profile || metadata.KeyID != c.KeyID || metadata.Digest != c.GrantDigest || g.ID != c.Grant || g.Subject != o.Buyer || g.Audience != o.Device || g.Order != o.Order || g.Session != r.Session.ID || g.Seller != o.Seller || g.Device != o.Device || g.Resource != o.Resource || g.Generation != r.Session.Generation || g.Terms != c.Terms || g.TermsHash != c.TermsHash || g.Environment != o.Environment || g.EnvironmentHash != o.EnvironmentHash || g.Manifest != o.Manifest || g.ManifestHash != o.ManifestHash || g.HardDeadline != c.HardDeadline || g.Mode != "GPU_RENTAL" || g.Privacy != "STANDARD" || state.State != "ACTIVE" || state.ID != r.Session.ID || state.Version != version || state.Started.IsZero() || !expires.Equal(time.Unix(g.Expires, 0)) || state.TermsHash != c.TermsHash || strconv.FormatInt(state.Terms, 10) != c.Terms || state.Generation != report.Scope.Generation || cleanupScope(state) != report.Scope || state.HardDeadline.UTC().Format(time.RFC3339Nano) != c.HardDeadline {
		return ErrMeter
	}
	invoke := false
	for _, scope := range g.Scopes {
		if scope == "INVOKE" {
			invoke = true
		}
	}
	begin, _ := rentalaccess.ReadyTimestamp(report.Begins)
	end, _ := rentalaccess.ReadyTimestamp(report.Ends)
	if !invoke || begin.Before(state.Started) || begin.Before(time.Unix(g.Issued, 0)) || begin.Before(time.Unix(g.NotBefore, 0)) || end.After(time.Unix(g.Expires, 0)) || end.After(state.HardDeadline) {
		return ErrMeter
	}
	return nil
}

// Complete-history scan keeps <=32 original rows/bundles in application memory.
// emit persists exact bounded per-candidate calculation records in this SAME
// transaction; a cancellation/failure rolls back the statement and every item.
func (s *Service) calculateHistoryTx(ctx context.Context, tx pgx.Tx, r sessionRecord, emit func(CalculationItem) error, emitGap func(GapCalculationItem) error) (HistorySummary, error) {
	var zero HistorySummary
	funds, e := meterFundsTx(ctx, tx, r)
	if e != nil {
		return zero, e
	}
	terms, paid, e := meterTermsTx(ctx, tx, r, funds)
	if e != nil {
		return zero, e
	}
	sources, now, e := s.meterSourcesTx(ctx, tx, r)
	if e != nil {
		return zero, e
	}
	upper := now
	if !r.Session.Started.IsZero() {
		upper = minTime(now, r.Session.HardDeadline)
		if !r.Session.Stopped.IsZero() {
			upper = minTime(upper, r.Session.Stopped)
		}
	} else if !r.Session.Stopped.IsZero() {
		upper = r.Session.Stopped.Round(0).UTC()
	}
	fundsRaw, _ := json.Marshal(funds)
	meter, e := newGapHistoryMeter(r.Session, upper, now, paid, terms, outbox.Digest(fundsRaw))
	if e != nil {
		return zero, e
	}
	var prepared ReadinessView
	if r.Session.DeviceReady != nil {
		var id string
		if e = tx.QueryRow(ctx, `SELECT id FROM p11.rental_readiness_observations WHERE session_id=$1 AND evidence_type='RENTAL_DEVICE_READY' AND connection_evidence_id=$2 AND readiness_evidence_id=$3`, r.Session.ID, r.Session.DeviceReady.Connection, r.Session.DeviceReady.Readiness).Scan(&id); e != nil {
			return zero, e
		}
		prepared, e = s.loadReadinessTx(ctx, tx, id)
		if e != nil {
			return zero, e
		}
		if e = s.verifyReadyBundleTx(ctx, tx, r, prepared.Bundle, prepared.Source); e != nil {
			return zero, e
		}
	}
	cursor := int64(0)
	for {
		if e = ctx.Err(); e != nil {
			return zero, e
		}
		batch, e := s.meterHistoryBatchTx(ctx, tx, r, cursor, now)
		if e != nil {
			return zero, e
		}
		if len(batch) == 0 {
			break
		}
		for _, x := range batch {
			report, e := av.Decode(x.report)
			if e != nil || checkMeterReportProjection(x, report, cursor) != nil {
				return zero, ErrMeter
			}
			key, e := rm.Public(x.public)
			if e != nil || report.Verify(ed25519.PublicKey(key), s.readyVerifier) != nil || s.verifyHistoryGrant(r, report, x.control, x.grant, x.state, x.grantVersion, x.grantExpires) != nil {
				return zero, ErrMeter
			}
			observed := prepared.Bundle.Reply
			if prepared.ID == "" || prepared.Source.DevicePublicKey != base64.RawURLEncoding.EncodeToString(key) || observed.LocalGeneration != report.Local || observed.PhysicalHash != report.PhysicalHash || observed.ApprovalHash != report.ApprovalHash {
				return zero, ErrMeter
			}
			view, eligible, e := decodeMeterVerification(x, report, sources)
			if e != nil {
				return zero, e
			}
			configured := false
			if view != nil {
				configured = sources[view.Source.Digest()].configured
			}
			item, e := meter.add(report, view, eligible, configured)
			if e != nil {
				return zero, e
			}
			if emit != nil {
				if e = emit(item); e != nil {
					return zero, e
				}
			}
			cursor = x.sequence
		}
	}
	var total int64
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM p11.rental_availability_reports WHERE session_id=$1`, r.Session.ID).Scan(&total); e != nil {
		return zero, e
	}
	if total != cursor {
		return zero, ErrMeter
	}
	if e = s.meterGapsTx(ctx, tx, r, meter, sources, emitGap); e != nil {
		return zero, e
	}
	// Time may have expired while a different source/report was awaited. Refuse
	// the entire pending calculation instead of committing an internally mixed view.
	for _, src := range sources {
		var current bool
		configured, ok := s.meterSources[src.source.Digest()]
		if ok && configured == src.source {
			if e = tx.QueryRow(ctx, `SELECT p11.rental_interval_source_approval_current($1,$2,clock_timestamp())`, src.source.Evidence, r.Session.ID).Scan(&current); e != nil {
				return zero, e
			}
		}
		if current != src.current {
			return zero, fault.New(fault.Conflict, "Meter qualification changed during complete history scan")
		}
	}
	return meter.finish()
}
