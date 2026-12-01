package blindbuyer

import (
	"context"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/protocol/textconsume"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

const ReadRecoveryProfile = "P11_BUYER_UNPUBLISHED_READ_RECOVERY_1"
const MaximumReadRecoveries = 8

type ReadRecoveryRequest struct {
	Profile          string `json:"profile_id"`
	Command          string `json:"command_id"`
	Key              string `json:"recovery_key"`
	ExpectedRevision string `json:"expected_read_recovery_revision"`
	ExpectedManifest string `json:"expected_output_manifest_hash"`
	ExpectedReceipt  string `json:"expected_receipt_id"`
	Decision         string `json:"decision"`
}
type ReadRecoveryAudit struct {
	Request          ReadRecoveryRequest `json:"original_request"`
	Authorized       string              `json:"authorized_at"`
	ObservedViewHash string              `json:"original_observed_view_hash"`
	Adopted          bool                `json:"adopted_existing_original_receipt"`
}

func (r ReadRecoveryRequest) Validate() error {
	n, e := cipherwire.Counter(r.ExpectedRevision, true, 8)
	if r.Profile != ReadRecoveryProfile || !ids.Valid(r.Command) || !validKey(r.Key) || e != nil || n >= MaximumReadRecoveries || !cipherwire.ValidHash(r.ExpectedManifest) || !ids.Valid(r.ExpectedReceipt) || r.Decision != "RETRY_UNPUBLISHED_ORIGINAL_READ" {
		return ErrScope
	}
	return nil
}
func validReadRecoveries(c command) bool {
	if len(c.ReadRecoveries) > MaximumReadRecoveries {
		return false
	}
	seen := map[string]bool{}
	for i, a := range c.ReadRecoveries {
		r := a.Request
		if r.Validate() != nil || r.Command != c.ID || r.ExpectedRevision != strconv.Itoa(i) || seen[r.Key] || r.ExpectedReceipt != c.ReceiptID || c.Output == nil || r.ExpectedManifest != c.Output.Output.ManifestHash || !cipherwire.ValidHash(a.ObservedViewHash) {
			return false
		}
		seen[r.Key] = true
		if _, e := cipherwire.CanonicalTime(a.Authorized); e != nil {
			return false
		}
		if a.Adopted && (i != len(c.ReadRecoveries)-1 || c.Phase != "RECEIPT_RECORDED" || c.Receipt == nil) {
			return false
		}
	}
	return c.Phase != "READ_AUTHORIZED" || len(c.ReadRecoveries) > 0 && !c.ReadRecoveries[len(c.ReadRecoveries)-1].Adopted
}
func sameOriginalView(c command, v blinddelivery.View) bool {
	return c.Call != nil && c.Output != nil && v.Profile == blinddelivery.Profile && v.Call == c.Call.ID && v.Lease == c.Output.Lease && v.ID == c.Output.ID && v.Output.Context == c.Output.Output.Context && v.Output.ManifestHash == c.Output.Output.ManifestHash
}

func (s *Store) readOriginal(ctx context.Context, c command) error {
	if c.Phase != "RECEIVING" && c.Phase != "READ_AUTHORIZED" || c.OutputCipher == nil || c.Output == nil || c.Receipt != nil {
		return ErrInterrupted
	}
	if err := s.update(c.ID, func(c *command) error { c.Phase = "READING"; return nil }); err != nil {
		return err
	}
	consumer, err := textconsume.New(c.Spec, nil)
	if err != nil {
		return err
	}
	defer consumer.Abort()
	var receipt blinddelivery.Receipt
	err = s.withOutput(ctx, c, func(active context.Context, source io.ReadCloser, b cryptogateway.Binding) error {
		var er error
		receipt, er = cryptogateway.ConsumeBlindOutput(active, s.keys, b, c.Output.Output, c.ReceiptID, source, consumer, time.Now().UTC())
		return er
	})
	if err != nil {
		return err
	}
	return s.update(c.ID, func(c *command) error {
		if c.Phase != "READING" || c.Receipt != nil {
			return ErrPending
		}
		c.Receipt = &receipt
		c.Phase = "RECEIPT_PENDING"
		return nil
	})
}
func (s *Store) finishReadRecovery(ctx context.Context, c command, remote Remote) error {
	if c.Phase == "READ_AUTHORIZED" {
		if err := s.readOriginal(ctx, c); err != nil {
			return err
		}
		var err error
		c, err = s.command(c.ID)
		if err != nil {
			return err
		}
	}
	if c.Phase == "RECEIPT_PENDING" {
		return s.postReceipt(ctx, c, remote)
	}
	if c.Phase == "RECEIPT_RECORDED" {
		return s.checkRecorded(ctx, c, remote)
	}
	return ErrInterrupted
}

// RecoverRead requires an explicit bounded original-owner decision. READING
// has no durable signature and therefore no legal POST path in this program.
// Verify the original cached bytes and current remote outcome before recording
// permission for exactly one new private read. No input/model/lease is opened.
func (s *Store) RecoverRead(ctx context.Context, in ReadRecoveryRequest, remote Remote) error {
	if in.Validate() != nil {
		return ErrScope
	}
	active, finish, err := s.own(ctx, in.Command)
	if err != nil {
		return err
	}
	defer finish()
	c, err := s.command(in.Command)
	if err != nil {
		return err
	}
	if c.Output == nil || c.OutputCipher == nil || c.Output.Output.ManifestHash != in.ExpectedManifest || c.ReceiptID != in.ExpectedReceipt {
		return ErrScope
	}
	for i, a := range c.ReadRecoveries {
		if a.Request.Key == in.Key {
			if a.Request != in {
				return ErrScope
			}
			if i != len(c.ReadRecoveries)-1 && c.Receipt == nil {
				return ErrInterrupted
			}
			return s.finishReadRecovery(active, c, remote)
		}
	}
	if c.Phase != "READING" || c.Receipt != nil || in.ExpectedRevision != strconv.Itoa(len(c.ReadRecoveries)) || len(c.ReadRecoveries) >= MaximumReadRecoveries {
		return ErrPending
	}
	var view blinddelivery.View
	if err = request(active, remote, "GET", "/v1/p11/blind-calls/"+c.Call.ID+"/delivery", "", nil, &view); err != nil {
		return err
	}
	if !sameOriginalView(c, view) || view.Output.State != "READY" {
		return ErrScope
	}
	adopted := view.Receipt != nil
	if adopted {
		if view.State != "READ_COMPLETE" || view.Receipt.ID != c.ReceiptID || view.Receipt.Outcome != "READ_COMPLETE" || view.Receipt.Verify(c.Output.Output, time.Now().UTC()) != nil {
			return ErrScope
		}
	} else if view.State != "READY" {
		return ErrScope
	}
	// The outer original custody check authenticates the complete signed
	// ciphertext. This step neither decrypts nor signs before authorization.
	if err = s.withOutput(active, c, func(context.Context, io.ReadCloser, cryptogateway.Binding) error { return nil }); err != nil {
		return err
	}
	raw, err := canonicaljson.Encode(view, 65536)
	if err != nil {
		return ErrScope
	}
	audit := ReadRecoveryAudit{Request: in, Authorized: time.Now().UTC().Format(time.RFC3339Nano), ObservedViewHash: cipherwire.Hash(raw), Adopted: adopted}
	clear(raw)
	expectedCount := len(c.ReadRecoveries)
	if err = s.update(c.ID, func(c *command) error {
		if c.Phase != "READING" || c.Receipt != nil || len(c.ReadRecoveries) != expectedCount {
			return ErrPending
		}
		c.ReadRecoveries = append(c.ReadRecoveries, audit)
		if adopted {
			copy := *view.Receipt
			c.Receipt = &copy
			c.Phase = "RECEIPT_RECORDED"
		} else {
			c.Phase = "READ_AUTHORIZED"
		}
		return nil
	}); err != nil {
		return err
	}
	c, err = s.command(c.ID)
	if err != nil {
		return err
	}
	return s.finishReadRecovery(active, c, remote)
}
