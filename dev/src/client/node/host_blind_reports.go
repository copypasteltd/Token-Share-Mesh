package node

import (
	"context"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/strictjson"
	"time"
)

// ReportBlind persists a single original sequence/body/key before sending.
// Unknown results are drained before creating the next sequence. A reopened
// ledger cannot regain a live guard from an HTTP replay or a signed renewal.
func (h *Host) ReportBlind(ctx context.Context, id, phase string) (blindexecution.Ack, error) {
	var zero blindexecution.Ack
	if h.config.Profile != BlindHostProfile || phase != "ACKED" && phase != "RUNNING" && phase != "CLEANED" {
		return zero, ErrHostPolicy
	}
	owned, finish, err := h.beginWork(ctx, id)
	if err != nil {
		return zero, err
	}
	defer finish()
	c, err := h.command(owned, id)
	if err != nil {
		return zero, err
	}
	a, err := h.originalBlind(c)
	if err != nil {
		return zero, err
	}
	status, err := h.ledger.CommandStatus(owned, id)
	if err != nil || !status.Found || status.MetadataHash != a.Verified().Digest() || status.LeaseID != a.Verified().Details().ID {
		return zero, ErrHostPending
	}
	if c.Blind.LocalGeneration == "" {
		return zero, ErrHostPending
	}
	if status.Phase == "CLEANED" {
		phase = "CLEANED"
	}
	if phase == "CLEANED" && (status.Phase != "CLEANED" || status.CleanupHash != a.Manifest().Digest()) {
		return zero, ErrHostPending
	}
	if c.Blind.Progress == nil || c.Blind.Progress.Applied {
		if c.Blind.Progress != nil && c.Blind.Progress.Ack != nil && c.Blind.Progress.Ack.Action == "CLEANED" {
			return *c.Blind.Progress.Ack, nil
		}
		if c.Blind.Stopped && phase != "CLEANED" {
			return zero, ErrHostPending
		}
		seq, err := nextBlindSequence(c.Blind)
		if err != nil {
			return zero, err
		}
		var current executionlease.Lease
		if strictjson.Decode(currentBlindLease(c), &current, executionlease.MaximumBody) != nil {
			return zero, ErrHost
		}
		write := blindexecution.Report{Lease: current.ID, Revision: current.Revision, Sequence: seq, LocalGeneration: c.Blind.LocalGeneration, Phase: phase}
		if phase == "CLEANED" {
			write.Cleanup = &blindexecution.Cleanup{Request: current.ID, ManifestHash: status.CleanupHash, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true}
		}
		pending := &blindHostProgress{Key: blindReportKey(id, seq), Write: write}
		if err = h.update(owned, id, func(c *hostCommand) error {
			if c.Blind.Progress != nil && !c.Blind.Progress.Applied {
				return ErrHostPending
			}
			c.Blind.Progress = pending
			if phase == "CLEANED" {
				c.Phase = "CLEANED"
			}
			return nil
		}); err != nil {
			return zero, err
		}
		c, err = h.command(owned, id)
		if err != nil {
			return zero, err
		}
	}
	p := c.Blind.Progress
	if p.Ack == nil {
		request, err := h.client.PrepareBlindReport(p.Write, p.Key)
		if err != nil {
			return zero, err
		}
		reply, err := h.client.SendBounded(owned, request, 16384)
		defer clear(reply.Body)
		if err != nil {
			return zero, err
		}
		if reply.Status != 200 {
			return zero, classify(reply)
		}
		var ack blindexecution.Ack
		if strictjson.Decode(reply.Body, &ack, 16384) != nil {
			return zero, ErrHostPolicy
		}
		candidate := c
		copy := *p
		copy.Ack = &ack
		state := *c.Blind
		state.Progress = &copy
		candidate.Blind = &state
		if !h.validBlindCommand(candidate) {
			return zero, ErrHostPolicy
		}
		if err = h.update(owned, id, func(c *hostCommand) error {
			if c.Blind.Progress == nil || string(canonicalHostJSON(c.Blind.Progress.Write)) != string(canonicalHostJSON(p.Write)) || c.Blind.Progress.Ack != nil {
				return ErrHostPending
			}
			c.Blind.Progress.Ack = &ack
			return nil
		}); err != nil {
			return zero, err
		}
		c, err = h.command(owned, id)
		if err != nil {
			return zero, err
		}
		p = c.Blind.Progress
	}
	ack := *p.Ack
	r, err := h.ledger.Recovery(owned, a.Verified().Details().ID)
	if err != nil {
		return zero, err
	}
	stopped := c.Blind.Stopped
	var current []byte
	if ack.Action == "CONTINUE" {
		current = canonicalHostJSON(ack.Lease)
		accepted, err := h.acceptBlind(current, c.Manifest, time.Now().UTC())
		if err == nil {
			err = h.ledger.Renew(owned, p.Key, r.Hold, accepted.Verified())
		}
		if err != nil {
			stopped = true
			_ = h.ledger.RequestStop(owned, r.Hold)
		}
	} else if ack.Action == "STOP" {
		stopped = true
		if status.Phase != "CLEANED" {
			if err = h.ledger.RequestStop(owned, r.Hold); err != nil {
				return zero, err
			}
		}
	} else if ack.Action != "CLEANED" {
		return zero, ErrHostPolicy
	}
	if err = h.update(owned, id, func(c *hostCommand) error {
		if c.Blind.Progress == nil || c.Blind.Progress.Write.Sequence != p.Write.Sequence || c.Blind.Progress.Ack == nil {
			return ErrHostPending
		}
		c.Blind.Progress.Applied = true
		c.Blind.Sequence = p.Write.Sequence
		c.Blind.Stopped = stopped
		if len(current) > 0 {
			c.Blind.CurrentLease = append([]byte(nil), current...)
		}
		return nil
	}); err != nil {
		return zero, err
	}
	return ack, nil
}
