package node

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"strconv"

	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
)

const MaximumPendingAvailability = 8
const MaximumAvailabilityHeads = 8
const MaximumAvailabilityReports = 65536
const MaximumAvailabilityCaptures = 64
const availabilityZero = "0000000000000000000000000000000000000000000000000000000000000000"

type availabilityHead struct {
	Session  string       `json:"session_id"`
	Captures []string     `json:"capture_ids"`
	Body     journalBytes `json:"last_acknowledged_body,omitempty"`
	Receipt  journalBytes `json:"last_acknowledged_receipt,omitempty"`
}
type availabilityPending struct {
	Session string       `json:"session_id"`
	ID      string       `json:"interval_id"`
	Key     string       `json:"original_key"`
	Body    journalBytes `json:"original_body"`
}

func availabilityFollows(previous *av.Report, next av.Report) bool { return av.Follows(previous, next) }

func availabilityPlanMatches(record rentalPreparationRecord, r av.Report) bool {
	p, e := rentalaccess.DecodePreparationRecord(record.Manifest, record.Approval)
	return e == nil && cleanupPlan(p) == r.Scope && p.Approval().PhysicalHash == r.PhysicalHash && p.ApprovalDigest() == r.ApprovalHash
}
func (j *RentalJournal) beginAvailabilityCapture(session string) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned || !ids.Valid(session) || j.cleanupUses[session] != nil || j.validateAvailabilityLocked() != nil {
		return "", ErrRentalJournal
	}
	matched := false
	for _, p := range j.s.Preparations {
		if p.Approval.Manifest.Session == session {
			matched = true
			break
		}
	}
	if !matched {
		return "", ErrRentalJournal
	}
	for _, item := range j.s.AvailabilityPending {
		if item.Session == session {
			return "", ErrRentalJournal
		}
	}
	headIndex := -1
	for i, h := range j.s.AvailabilityHeads {
		if h.Session == session {
			headIndex = i
		}
	}
	oldHeads := append([]availabilityHead(nil), j.s.AvailabilityHeads...)
	if headIndex < 0 {
		if len(oldHeads) >= MaximumAvailabilityHeads {
			return "", ErrRentalJournal
		}
		j.s.AvailabilityHeads = append(j.s.AvailabilityHeads, availabilityHead{Session: session, Captures: []string{}})
		headIndex = len(j.s.AvailabilityHeads) - 1
	}
	h := &j.s.AvailabilityHeads[headIndex]
	if len(h.Captures) >= MaximumAvailabilityCaptures {
		j.s.AvailabilityHeads = oldHeads
		return "", ErrRentalJournal
	}
	capture := ids.New("rcapture")
	h.Captures = append(append([]string(nil), h.Captures...), capture)
	if !j.readySpaceLocked() || j.validateAvailabilityLocked() != nil {
		j.s.AvailabilityHeads = oldHeads
		return "", ErrRentalJournal
	}
	if j.persistLocked() != nil {
		j.poisoned = true
		return "", ErrRentalJournal
	}
	return capture, nil
}
func (j *RentalJournal) appendAvailability(capture string, pins *rentalaccess.Verifier, draft av.Report) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned || pins == nil || len(j.s.AvailabilityPending) >= MaximumPendingAvailability {
		return ErrRentalJournal
	}
	var head *availabilityHead
	for i := range j.s.AvailabilityHeads {
		if j.s.AvailabilityHeads[i].Session == draft.Scope.Session {
			head = &j.s.AvailabilityHeads[i]
		}
	}
	if head == nil || len(head.Captures) == 0 || head.Captures[len(head.Captures)-1] != capture {
		return ErrRentalJournal
	}
	var previous *av.Report
	if len(head.Body) > 0 {
		r, e := av.Decode(head.Body)
		if e != nil {
			return ErrRentalJournal
		}
		previous = &r
	}
	for _, item := range j.s.AvailabilityPending {
		if item.Session == draft.Scope.Session {
			r, e := av.Decode(item.Body)
			if e != nil {
				return ErrRentalJournal
			}
			previous = &r
		}
	}
	sequence := int64(1)
	previousHash := availabilityZero
	if previous != nil {
		n, e := av.Counter(previous.Sequence, false)
		if e != nil || n >= MaximumAvailabilityReports {
			return ErrRentalJournal
		}
		sequence = n + 1
		raw, _ := json.Marshal(previous)
		previousHash = av.Digest(raw)
	}
	draft.Capture = capture
	draft.ID = ids.New("rinterval")
	draft.Sequence = strconv.FormatInt(sequence, 10)
	draft.PreviousHash = previousHash
	key := j.node.key()
	defer clear(key)
	signed, e := av.Sign(key, draft)
	if e != nil || signed.Verify(key.Public().(ed25519.PublicKey), pins) != nil || !availabilityFollows(previous, signed) {
		return ErrRentalJournal
	}
	raw, e := json.Marshal(signed)
	if e != nil || len(raw) > av.MaximumBytes {
		return ErrRentalJournal
	}
	item := availabilityPending{Session: signed.Scope.Session, ID: signed.ID, Key: ids.New("ravail"), Body: raw}
	j.s.AvailabilityPending = append(j.s.AvailabilityPending, item)
	if j.validateAvailabilityLocked() != nil || !j.readySpaceLocked() {
		j.s.AvailabilityPending = j.s.AvailabilityPending[:len(j.s.AvailabilityPending)-1]
		return ErrRentalJournal
	}
	if j.persistLocked() != nil {
		j.poisoned = true
		return ErrRentalJournal
	}
	return nil
}
func (j *RentalJournal) oldestAvailability(session string) (availabilityPending, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return availabilityPending{}, false, ErrRentalJournal
	}
	for _, r := range j.s.AvailabilityPending {
		if session == "" || r.Session == session {
			r.Body = bytes.Clone(r.Body)
			return r, true, nil
		}
	}
	return availabilityPending{}, false, nil
}
func (j *RentalJournal) ackAvailability(item availabilityPending, receipt []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.closing || j.poisoned {
		return ErrRentalJournal
	}
	r, e := av.Decode(item.Body)
	if e != nil {
		return e
	}
	if _, e = av.DecodeReceipt(receipt, r); e != nil {
		return e
	}
	index := -1
	for i, old := range j.s.AvailabilityPending {
		if old.Session == item.Session {
			if old.ID != item.ID || old.Key != item.Key || !bytes.Equal(old.Body, item.Body) {
				return ErrRentalJournal
			}
			index = i
			break
		}
	}
	if index < 0 {
		return ErrRentalJournal
	}
	oldHeads := append([]availabilityHead(nil), j.s.AvailabilityHeads...)
	oldPending := j.s.AvailabilityPending
	updated := false
	for i := range j.s.AvailabilityHeads {
		h := &j.s.AvailabilityHeads[i]
		if h.Session == item.Session {
			h.Body = bytes.Clone(item.Body)
			h.Receipt = bytes.Clone(receipt)
			updated = true
		}
	}
	if !updated {
		return ErrRentalJournal
	}
	next := make([]availabilityPending, 0, len(oldPending)-1)
	next = append(next, oldPending[:index]...)
	next = append(next, oldPending[index+1:]...)
	j.s.AvailabilityPending = next
	if j.validateAvailabilityLocked() != nil || !j.readySpaceLocked() {
		j.s.AvailabilityHeads = oldHeads
		j.s.AvailabilityPending = oldPending
		return ErrRentalJournal
	}
	if j.persistLocked() != nil {
		j.poisoned = true
		return ErrRentalJournal
	}
	return nil
}

func (j *RentalJournal) validateAvailabilityLocked() error {
	if len(j.s.AvailabilityHeads) > MaximumAvailabilityHeads || len(j.s.AvailabilityPending) > MaximumPendingAvailability {
		return ErrRentalJournal
	}
	key := j.node.key()
	defer clear(key)
	public := key.Public().(ed25519.PublicKey)
	latest := map[string]av.Report{}
	heads := map[string]availabilityHead{}
	keys := map[string]bool{}
	idsSeen := map[string]bool{}
	capturePosition := map[string]int{}
	valid := func(r av.Report) bool {
		if r.VerifyDevice(public) != nil || r.Scope.Device != j.node.s.DeviceID || r.Scope.Seller != j.node.s.SellerID {
			return false
		}
		for _, p := range j.s.Preparations {
			if p.Approval.Manifest.Session == r.Scope.Session && availabilityPlanMatches(p, r) {
				return true
			}
		}
		return false
	}
	for _, head := range j.s.AvailabilityHeads {
		if !ids.Valid(head.Session) || heads[head.Session].Session != "" || len(head.Captures) < 1 || len(head.Captures) > MaximumAvailabilityCaptures {
			return ErrRentalJournal
		}
		captureIDs := map[string]bool{}
		for _, id := range head.Captures {
			if !ids.Valid(id) || captureIDs[id] {
				return ErrRentalJournal
			}
			captureIDs[id] = true
		}
		heads[head.Session] = head
		if len(head.Body) == 0 {
			if len(head.Receipt) > 0 {
				return ErrRentalJournal
			}
			continue
		}
		r, e := av.Decode(head.Body)
		if e != nil || r.Scope.Session != head.Session || !valid(r) || !captureIDs[r.Capture] {
			return ErrRentalJournal
		}
		canonical, _ := json.Marshal(r)
		if !bytes.Equal(canonical, head.Body) {
			return ErrRentalJournal
		}
		if _, e = av.DecodeReceipt(head.Receipt, r); e != nil {
			return ErrRentalJournal
		}
		seq, se := av.Counter(r.Sequence, false)
		if se != nil || seq > MaximumAvailabilityReports {
			return ErrRentalJournal
		}
		for i, id := range head.Captures {
			if id == r.Capture {
				capturePosition[head.Session] = i + 1
			}
		}
		latest[head.Session] = r
		idsSeen[r.ID] = true
	}
	for _, item := range j.s.AvailabilityPending {
		r, e := av.Decode(item.Body)
		if e != nil || item.Session != r.Scope.Session || item.ID != r.ID || !ids.Valid(item.Key) || keys[item.Key] || idsSeen[item.ID] || !valid(r) {
			return ErrRentalJournal
		}
		canonical, _ := json.Marshal(r)
		if !bytes.Equal(canonical, item.Body) {
			return ErrRentalJournal
		}
		head, ok := heads[item.Session]
		if !ok {
			return ErrRentalJournal
		}
		position := 0
		for i, id := range head.Captures {
			if id == r.Capture {
				position = i + 1
			}
		}
		if position == 0 || position < capturePosition[item.Session] {
			return ErrRentalJournal
		}
		capturePosition[item.Session] = position
		var prior *av.Report
		if r0, ok := latest[item.Session]; ok {
			prior = &r0
		}
		if !availabilityFollows(prior, r) {
			return ErrRentalJournal
		}
		latest[item.Session] = r
		idsSeen[item.ID] = true
		keys[item.Key] = true
	}
	return nil
}
