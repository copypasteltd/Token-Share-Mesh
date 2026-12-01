package blindbuyer

import (
	"context"
	"encoding/json"
	"errors"
	"p11.local/compute/client/protocol/blindexecution"
	"time"
)

func (s *Store) existingEvidence(ctx context.Context, c command, remote Remote) (blindexecution.Historical, bool, error) {
	var empty blindexecution.Historical
	if remote == nil || c.Call == nil {
		return empty, false, ErrScope
	}
	reply, err := remote.Do(ctx, "GET", "/v1/p11/blind-calls/"+c.Call.ID+"/execution/evidence", "", nil)
	defer clear(reply.Body)
	if err != nil {
		return empty, false, err
	}
	if reply.Status == 404 {
		return empty, false, nil
	}
	if reply.Status != 200 {
		if reply.Status == 409 || reply.Status == 429 || reply.Status >= 500 {
			return empty, false, ErrPending
		}
		return empty, false, ErrScope
	}
	r, ok := s.route(c.Route)
	if !ok {
		return empty, false, ErrScope
	}
	proof, err := blindexecution.ParseEvidence(reply.Body, s.state.Config.pin(), r.Approval)
	if err != nil || proof.Manifest().Call != c.Call.ID {
		return empty, false, ErrScope
	}
	return proof, true, nil
}
func (s *Store) rememberIssuance(c command, lease, manifest []byte, evidence string, historical bool) error {
	candidate := clone(c)
	candidate.Lease = lease
	candidate.Manifest = manifest
	a, err := s.accept(candidate, time.Now().UTC(), historical)
	if err != nil || candidate.Spec.OutputLimit > a.Manifest().OutputLimit {
		return ErrScope
	}
	return s.update(c.ID, func(c *command) error {
		if c.Phase != "ISSUING" || len(c.Lease)+len(c.Manifest) != 0 {
			return ErrPending
		}
		c.Lease = append(json.RawMessage(nil), lease...)
		c.Manifest = append(json.RawMessage(nil), manifest...)
		c.Spec.InputLimit = a.Manifest().InputLimit
		c.EvidenceHash = evidence
		c.Phase = "WAITING"
		return nil
	})
}

// Historical recovery only adopts the retained revision-one signature. It
// never creates/renews a lease, restores a local execution guard or switches
// devices. Normal SDK admission alone may issue when no original exists.
func (s *Store) issueOrRecover(ctx context.Context, c command, remote Remote, allowNew bool) error {
	proof, found, err := s.existingEvidence(ctx, c, remote)
	if err != nil {
		return err
	}
	if found {
		return s.rememberIssuance(c, proof.OriginalLease(), proof.ManifestBytes(), proof.Digest(), true)
	}
	if !allowNew {
		return ErrPending
	}
	var issued blindexecution.Delivery
	err = request(ctx, remote, "POST", "/v1/p11/blind-calls/"+c.Call.ID+"/execution", commandKey(c.ID, "issue"), struct{}{}, &issued)
	if err == nil {
		if issued.Profile != blindexecution.Profile || issued.Call != c.Call.ID {
			return ErrScope
		}
		if issued.Action == "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY" && issued.Lease != nil {
			candidate := clone(c)
			candidate.Lease = canonical(issued.Lease)
			candidate.Manifest = issued.Manifest
			if _, verifyErr := s.accept(candidate, time.Now().UTC(), true); verifyErr != nil {
				return ErrScope
			}
		} else if issued.Action != "STOP_REQUIRED" || issued.Lease != nil || len(issued.Manifest) != 0 {
			return ErrScope
		}
	}
	if err != nil && !errors.Is(err, ErrPending) {
		return err
	}
	proof, found, readErr := s.existingEvidence(ctx, c, remote)
	if readErr != nil {
		return readErr
	}
	if !found {
		return ErrPending
	}
	if err == nil && issued.Lease != nil && (issued.Lease.ID != proof.LeaseID() || issued.Lease.ManifestHash != proof.Manifest().Digest()) {
		return ErrScope
	}
	return s.rememberIssuance(c, proof.OriginalLease(), proof.ManifestBytes(), proof.Digest(), true)
}
func (s *Store) RecoverIssuance(ctx context.Context, id string, remote Remote) error {
	active, finish, err := s.own(ctx, id)
	if err != nil {
		return err
	}
	defer finish()
	c, err := s.command(id)
	if err != nil {
		return err
	}
	if c.Phase != "ISSUING" {
		if len(c.Lease) > 0 && len(c.Manifest) > 0 {
			_, err = s.accept(c, time.Now().UTC(), true)
			return err
		}
		return ErrScope
	}
	return s.issueOrRecover(active, c, remote, false)
}
