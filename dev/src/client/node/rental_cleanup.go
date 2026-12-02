package node

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strconv"
	"time"

	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const MaximumRentalCleanupReports = 16

type rentalCleanupRecord struct {
	Scope   rentalaccess.CleanupScope `json:"scope"`
	Local   string                    `json:"local_generation"`
	Key     string                    `json:"original_key"`
	Body    journalBytes              `json:"original_body"`
	Receipt journalBytes              `json:"original_receipt,omitempty"`
}

func cleanupPlan(p rentalaccess.Prepared) rentalaccess.CleanupScope {
	m := p.Details()
	return rentalaccess.CleanupScope{Session: m.Session, Order: m.Order, Buyer: m.Buyer, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Generation: m.Generation, Environment: m.Environment, EnvironmentHash: m.EnvironmentHash, ExecutionManifestHash: p.Digest()}
}
func (j *RentalJournal) validateCleanupsLocked() error {
	if len(j.s.Cleanups) > MaximumRentalCleanupReports {
		return ErrRentalJournal
	}
	key := j.node.key()
	defer clear(key)
	seen := map[string]bool{}
	keys := map[string]bool{}
	prior := map[string]rentalCleanupRecord{}
	for _, r := range j.s.Cleanups {
		var in rentalaccess.CleanupWrite
		local, e := strconv.ParseUint(r.Local, 10, 64)
		if strictjson.Decode(r.Body, &in, 4096) != nil || r.Scope.Device != j.node.s.DeviceID || r.Scope.Seller != j.node.s.SellerID || len(r.Key) < 8 || len(r.Key) > 128 || e != nil || local < 1 || strconv.FormatUint(local, 10) != r.Local || rentalaccess.VerifyCleanup(key.Public().(ed25519.PublicKey), r.Scope, in) != nil {
			return ErrRentalJournal
		}
		for _, b := range r.Key {
			if b < 33 || b > 126 {
				return ErrRentalJournal
			}
		}
		canonical, e := json.Marshal(in)
		if e != nil || !bytes.Equal(canonical, r.Body) {
			return ErrRentalJournal
		}
		identity := r.Scope.Session + "/" + strconv.FormatInt(in.Expected, 10)
		if seen[identity] || keys[r.Key] {
			return ErrRentalJournal
		}
		seen[identity] = true
		keys[r.Key] = true
		if previous, ok := prior[r.Scope.Session]; ok {
			var original rentalaccess.CleanupWrite
			if strictjson.Decode(previous.Body, &original, 4096) != nil {
				return ErrRentalJournal
			}
			decision, e := rentalaccess.DecodeCleanupReceipt(previous.Receipt, previous.Scope, original)
			if e != nil || decision.State != "REJECTED" || in.Expected != decision.Session.Version || r.Scope != previous.Scope || r.Local != previous.Local || in.ManifestHash != original.ManifestHash {
				return ErrRentalJournal
			}
		}
		prior[r.Scope.Session] = r
		matched := false
		for _, record := range j.s.Preparations {
			p, e := rentalaccess.DecodePreparationRecord(record.Manifest, record.Approval)
			if e == nil && cleanupPlan(p) == r.Scope {
				matched = true
				break
			}
		}
		if !matched {
			return ErrRentalJournal
		}
		if len(r.Receipt) > 0 {
			if _, e = rentalaccess.DecodeCleanupReceipt(r.Receipt, r.Scope, in); e != nil {
				return ErrRentalJournal
			}
		}
	}
	return nil
}
func (j *RentalJournal) beginCleanup(ctx context.Context, session string) (context.Context, func(), error) {
	if j == nil || ctx == nil || !ids.Valid(session) {
		return nil, nil, ErrRentalJournal
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned || j.node.root == nil || j.cleanupUses[session] != nil || len(j.cleanupUses) >= 4 {
		return nil, nil, ErrRentalJournal
	}
	if j.cleanupUses == nil {
		j.cleanupUses = map[string]context.CancelFunc{}
	}
	life, cancel := context.WithTimeout(ctx, 35*time.Second)
	j.cleanupUses[session] = cancel
	j.cleanupWG.Add(1)
	return life, func() { cancel(); j.mu.Lock(); delete(j.cleanupUses, session); j.mu.Unlock(); j.cleanupWG.Done() }, nil
}
func (j *RentalJournal) cleanupRecord(session string) (rentalCleanupRecord, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return rentalCleanupRecord{}, false, ErrRentalJournal
	}
	for i := len(j.s.Cleanups) - 1; i >= 0; i-- {
		r := j.s.Cleanups[i]
		if r.Scope.Session == session {
			r.Body = bytes.Clone(r.Body)
			r.Receipt = bytes.Clone(r.Receipt)
			return r, true, nil
		}
	}
	return rentalCleanupRecord{}, false, nil
}
func (j *RentalJournal) saveCleanup(record rentalCleanupRecord) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned || len(j.s.Cleanups) >= MaximumRentalCleanupReports {
		return ErrRentalJournal
	}
	for _, r := range j.s.Cleanups {
		if r.Key == record.Key || r.Scope.Session == record.Scope.Session && bytes.Equal(r.Body, record.Body) {
			return ErrRentalJournal
		}
	}
	j.s.Cleanups = append(j.s.Cleanups, record)
	if j.persistLocked() != nil {
		j.poisoned = true
		return ErrRentalJournal
	}
	return nil
}
func cleanupProgressMatches(prior, next rentalaccess.CleanupReceipt) bool {
	if prior.ID != next.ID || prior.Scope != next.Scope || prior.ManifestHash != next.ManifestHash || prior.ReportDigest != next.ReportDigest || !prior.Created.Equal(next.Created) || prior.BudgetReleased != next.BudgetReleased {
		return false
	}
	if prior.State != "PENDING" {
		a, _ := json.Marshal(prior)
		b, _ := json.Marshal(next)
		return bytes.Equal(a, b)
	}
	expected := next.Session
	expected.Version = prior.Session.Version
	expected.State = prior.Session.State
	expected.Cleanup = prior.Session.Cleanup
	a, _ := json.Marshal(prior.Session)
	b, _ := json.Marshal(expected)
	return bytes.Equal(a, b)
}
func (j *RentalJournal) saveCleanupReceipt(record rentalCleanupRecord, raw []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return ErrRentalJournal
	}
	var in rentalaccess.CleanupWrite
	if strictjson.Decode(record.Body, &in, 4096) != nil {
		return ErrRentalJournal
	}
	next, e := rentalaccess.DecodeCleanupReceipt(raw, record.Scope, in)
	if e != nil {
		return ErrRentalJournal
	}
	for i := range j.s.Cleanups {
		r := &j.s.Cleanups[i]
		if r.Scope != record.Scope || r.Key != record.Key || !bytes.Equal(r.Body, record.Body) {
			continue
		}
		if len(r.Receipt) > 0 {
			prior, e := rentalaccess.DecodeCleanupReceipt(r.Receipt, r.Scope, in)
			if e != nil || prior.ID != next.ID || !prior.Created.Equal(next.Created) || prior.Session.Budget != next.Session.Budget || !cleanupProgressMatches(prior, next) {
				return ErrRentalJournal
			}
		}
		r.Receipt = bytes.Clone(raw)
		if j.persistLocked() != nil {
			j.poisoned = true
			return ErrRentalJournal
		}
		return nil
	}
	return ErrRentalJournal
}

// ReportRentalCleanup is explicit control-only composition. It requires real
// CLEANED ledger history and the independently approved original plan, saves
// the exact signed business request BEFORE sending, and never starts work.
func (s *Store) ReportRentalCleanup(ctx context.Context, session string) (rentalaccess.CleanupReceipt, error) {
	return s.reportRentalCleanup(ctx, session, false)
}

// RetryRejectedRentalCleanup explicitly creates a new signed report only after
// a retained independent rejection. Ordinary recovery never rotates a key.
func (s *Store) RetryRejectedRentalCleanup(ctx context.Context, session string) (rentalaccess.CleanupReceipt, error) {
	return s.reportRentalCleanup(ctx, session, true)
}
func (s *Store) reportRentalCleanup(ctx context.Context, session string, retryRejected bool) (rentalaccess.CleanupReceipt, error) {
	var result rentalaccess.CleanupReceipt
	if s == nil || ctx == nil || !ids.Valid(session) {
		return result, ErrRentalJournal
	}
	s.nativeMu.Lock()
	if s.closingNative || s.root == nil || s.poisoned {
		s.nativeMu.Unlock()
		return result, ErrRentalJournal
	}
	j, e := s.OpenRentalJournal()
	if e != nil {
		s.nativeMu.Unlock()
		return result, e
	}
	life, finish, e := j.beginCleanup(ctx, session)
	if e != nil {
		s.nativeMu.Unlock()
		return result, e
	}
	ledger, e := s.OpenExecution(life)
	s.nativeMu.Unlock()
	defer finish()
	if e != nil {
		return result, e
	}
	history, manifest, e := ledger.CleanedRentalHistory(life, session)
	if e != nil {
		return result, e
	}
	approved, e := j.ApprovedPreparation(session)
	if e != nil || approved.Digest() != history.ManifestHash || approved.ApprovalDigest() != history.ApprovalHash || approved.Details() != manifest {
		return result, ErrRentalJournal
	}
	if !executionlease.Hash(history.CleanupHash) {
		return result, ErrRentalJournal
	}
	scope := cleanupPlan(approved)
	key := s.key()
	client, e := devicecontrol.NewClient(s.s.Config.Base, s.s.DeviceID, key)
	clear(key)
	if e != nil {
		return result, ErrRentalJournal
	}
	defer client.Close()
	record, exists, e := j.cleanupRecord(session)
	if e != nil {
		return result, e
	}
	if retryRejected {
		var original rentalaccess.CleanupWrite
		if !exists || strictjson.Decode(record.Body, &original, 4096) != nil {
			return result, ErrRentalJournal
		}
		rejected, e := rentalaccess.DecodeCleanupReceipt(record.Receipt, scope, original)
		if e != nil || rejected.State != "REJECTED" {
			return result, ErrRentalJournal
		}
	}
	if !exists || retryRejected {
		current, e := client.RentalCleanupContext(life, scope)
		if e != nil {
			return result, e
		}
		if retryRejected {
			var original rentalaccess.CleanupWrite
			_ = strictjson.Decode(record.Body, &original, 4096)
			rejected, e := rentalaccess.DecodeCleanupReceipt(record.Receipt, scope, original)
			if e != nil || current.Version != rejected.Session.Version || current.State != "QUARANTINED" {
				return result, ErrRentalJournal
			}
		}
		assertion, e := client.SignRentalCleanup(scope, rentalaccess.CleanupWrite{Expected: current.Version, Generation: scope.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: history.CleanupHash, Profile: rentalaccess.CleanupProfile})
		if e != nil {
			return result, e
		}
		raw, e := json.Marshal(assertion)
		if e != nil {
			return result, ErrRentalJournal
		}
		record = rentalCleanupRecord{Scope: scope, Local: history.LocalGeneration, Key: ids.New("rcleanup"), Body: raw}
		if e = j.saveCleanup(record); e != nil {
			return result, e
		}
	}
	if record.Scope != scope || record.Local != history.LocalGeneration {
		return result, ErrRentalJournal
	}
	var assertion rentalaccess.CleanupWrite
	if strictjson.Decode(record.Body, &assertion, 4096) != nil || assertion.ManifestHash != history.CleanupHash {
		return result, ErrRentalJournal
	}
	var request devicecontrol.Prepared
	if len(record.Receipt) > 0 {
		request, e = client.Prepare("GET", "/v1/p11/rental-sessions/"+session+"/cleanup", nil, "", "")
	} else {
		request, e = client.PrepareRentalCleanup(scope, assertion, record.Key)
	}
	if e != nil {
		return result, e
	}
	reply, e := client.SendBounded(life, request, 16384)
	if e != nil {
		return result, e
	}
	defer clear(reply.Body)
	if reply.Status != 200 {
		return result, ErrRentalJournal
	}
	result, e = rentalaccess.DecodeCleanupReceipt(reply.Body, scope, assertion)
	if e != nil {
		return rentalaccess.CleanupReceipt{}, ErrRentalJournal
	}
	if e = j.saveCleanupReceipt(record, reply.Body); e != nil {
		return rentalaccess.CleanupReceipt{}, e
	}
	return result, nil
}
