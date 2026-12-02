package node

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"time"
)

type rentalReadyRecord struct {
	Session     string       `json:"session_id"`
	Observation string       `json:"observation_id"`
	Key         string       `json:"original_key"`
	View        journalBytes `json:"original_approved_view"`
	Body        journalBytes `json:"original_body"`
	Receipt     journalBytes `json:"original_receipt,omitempty"`
}

func (j *RentalJournal) validateReadyReportsLocked() error {
	if len(j.s.ReadyReports) > 8 {
		return ErrRentalJournal
	}
	seen := map[string]bool{}
	for _, r := range j.s.ReadyReports {
		v, e := rentalready.DecodeView(r.View)
		in, ie := rentalready.DeviceReady(v)
		var stored rentalready.DeviceReadyWrite
		if e != nil || ie != nil || !ids.Valid(r.Key) || seen[r.Session] || r.Session != v.Session || r.Observation != v.ID || v.Source.DevicePublicKey != j.node.publicKeyText() || strictjson.Decode(r.Body, &stored, 4096) != nil || in != stored {
			return ErrRentalJournal
		}
		matched := false
		for _, record := range j.s.Preparations {
			prepared, e := rentalaccess.DecodePreparationRecord(record.Manifest, record.Approval)
			if e == nil && rentalaccess.PreparationReadyScope(prepared, j.node.s.SellerID) == v.Bundle.Challenge.Scope {
				matched = true
				break
			}
		}
		if !matched {
			return ErrRentalJournal
		}
		raw, _ := json.Marshal(in)
		if !bytes.Equal(raw, r.Body) {
			return ErrRentalJournal
		}
		if len(r.Receipt) > 0 {
			if _, e = rentalready.DecodeDeviceReceipt(r.Receipt, v, in); e != nil {
				return ErrRentalJournal
			}
		}
		seen[r.Session] = true
	}
	return nil
}
func (j *RentalJournal) readyRecord(session string) (rentalReadyRecord, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return rentalReadyRecord{}, false, ErrRentalJournal
	}
	for _, r := range j.s.ReadyReports {
		if r.Session == session {
			return r, true, nil
		}
	}
	return rentalReadyRecord{}, false, nil
}
func (j *RentalJournal) saveReady(r rentalReadyRecord) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned || len(j.s.ReadyReports) >= 8 {
		return ErrRentalJournal
	}
	for _, v := range j.s.ReadyReports {
		if v.Session == r.Session {
			return ErrRentalJournal
		}
	}
	j.s.ReadyReports = append(j.s.ReadyReports, r)
	if j.validateReadyReportsLocked() != nil {
		j.s.ReadyReports = j.s.ReadyReports[:len(j.s.ReadyReports)-1]
		return ErrRentalJournal
	}
	if !j.readySpaceLocked() {
		j.s.ReadyReports = j.s.ReadyReports[:len(j.s.ReadyReports)-1]
		return ErrRentalJournal
	}
	if j.persistLocked() != nil {
		j.poisoned = true
		return ErrRentalJournal
	}
	return nil
}
func (j *RentalJournal) readySpaceLocked() bool {
	raw, e := json.Marshal(j.s)
	defer clear(raw)
	if e != nil {
		return false
	}
	reserved := 0
	for _, r := range j.s.ReadyReports {
		if len(r.Receipt) == 0 {
			reserved += 11000
		}
	}
	for _, r := range j.s.Cleanups {
		if len(r.Receipt) == 0 {
			reserved += 32770
		}
	}
	pendingSessions := map[string]bool{}
	for _, r := range j.s.AvailabilityPending {
		pendingSessions[r.Session] = true
	}
	reserved += len(pendingSessions) * 8192
	return len(raw)+reserved < rentalJournalLimit-64
}
func (j *RentalJournal) saveReadyReceipt(record rentalReadyRecord, raw []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return ErrRentalJournal
	}
	v, e := rentalready.DecodeView(record.View)
	in, ie := rentalready.DeviceReady(v)
	if e != nil || ie != nil {
		return ErrRentalJournal
	}
	if _, e = rentalready.DecodeDeviceReceipt(raw, v, in); e != nil {
		return ErrRentalJournal
	}
	for i := range j.s.ReadyReports {
		r := &j.s.ReadyReports[i]
		if r.Session == record.Session && r.Key == record.Key && bytes.Equal(r.Body, record.Body) && bytes.Equal(r.View, record.View) {
			if len(r.Receipt) > 0 && !bytes.Equal(r.Receipt, raw) {
				return ErrRentalJournal
			}
			r.Receipt = bytes.Clone(raw)
			if j.persistLocked() != nil {
				j.poisoned = true
				return ErrRentalJournal
			}
			return nil
		}
	}
	return ErrRentalJournal
}

// ReportRentalReady is explicit control composition. An unknown POST reuses the
// saved original key/body, even after restart; it never reopens a native owner.
func (s *Store) publicKeyText() string {
	key := s.key()
	defer clear(key)
	return base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}
func (s *Store) ReportRentalReady(ctx context.Context, pins *rentalaccess.Verifier, session, observation string) (rentalaccess.SessionView, error) {
	var result rentalaccess.SessionView
	if s == nil || ctx == nil || pins == nil || !ids.Valid(session) || !ids.Valid(observation) {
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
	s.nativeMu.Unlock()
	defer finish()
	key := s.key()
	client, e := devicecontrol.NewClient(s.s.Config.Base, s.s.DeviceID, key)
	clear(key)
	if e != nil {
		return result, e
	}
	defer client.Close()
	record, exists, e := j.readyRecord(session)
	if e != nil {
		return result, e
	}
	if exists && record.Observation != observation {
		return result, ErrRentalJournal
	}
	if !exists {
		view, e := client.RentalReadiness(life, session, observation)
		if e != nil {
			return result, e
		}
		in, e := rentalready.DeviceReady(view)
		issued, te := rentalaccess.ReadyTimestamp(view.Bundle.Challenge.Issued)
		if e != nil || te != nil || pins.VerifyReadyChallenge(view.Bundle.Challenge, view.Bundle.Challenge.Scope, issued) != nil || view.Source.DevicePublicKey != s.publicKeyText() || !time.Now().Before(view.ValidUntil) {
			return result, ErrRentalJournal
		}
		prepared, e := j.ApprovedPreparation(session)
		if e != nil || !j.matchesPreparation(prepared) || rentalaccess.PreparationReadyScope(prepared, s.s.SellerID) != view.Bundle.Challenge.Scope {
			return result, ErrRentalJournal
		}
		// Require a current original prepared process for the first report. Saved
		// unknown recovery never asserts that reopening restored this permission.
		if e = s.withPreparedRental(life, view.Bundle.Challenge.Scope, func(local rentalaccess.ReadyReply) error {
			original := view.Bundle.Reply
			if local.LocalGeneration != original.LocalGeneration || local.PhysicalHash != original.PhysicalHash || local.ApprovalHash != original.ApprovalHash || local.Engine != original.Engine || local.Release != original.Release || local.ModelHash != original.ModelHash || local.RecipeHash != original.RecipeHash {
				return ErrRentalJournal
			}
			return nil
		}); e != nil {
			return result, e
		}
		raw, _ := json.Marshal(in)
		safe, _ := json.Marshal(view)
		record = rentalReadyRecord{Session: session, Observation: observation, Key: ids.New("rready"), View: safe, Body: raw}
		if e = j.saveReady(record); e != nil {
			return result, e
		}
	}
	view, e := rentalready.DecodeView(record.View)
	if e != nil {
		return result, e
	}
	issued, te := rentalaccess.ReadyTimestamp(view.Bundle.Challenge.Issued)
	if te != nil || pins.VerifyReadyChallenge(view.Bundle.Challenge, view.Bundle.Challenge.Scope, issued) != nil {
		return result, ErrRentalJournal
	}
	in, e := rentalready.DeviceReady(view)
	if e != nil {
		return result, e
	}
	if len(record.Receipt) > 0 {
		return rentalready.DecodeDeviceReceipt(record.Receipt, view, in)
	}
	request, e := client.PrepareRentalReady(session, in, record.Key)
	if e != nil {
		return result, e
	}
	reply, e := client.SendBounded(life, request, 8192)
	if e != nil {
		return result, e
	}
	defer clear(reply.Body)
	if reply.Status != 200 {
		return result, ErrRentalJournal
	}
	result, e = rentalready.DecodeDeviceReceipt(reply.Body, view, in)
	if e != nil {
		return result, e
	}
	if e = j.saveReadyReceipt(record, reply.Body); e != nil {
		return rentalaccess.SessionView{}, e
	}
	return result, nil
}
