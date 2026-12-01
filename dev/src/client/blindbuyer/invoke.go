package blindbuyer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/client/protocol/textconsume"
	"p11.local/compute/client/protocol/textoutput"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"strings"
	"time"
)

func validCredential(token string) bool {
	if !strings.HasPrefix(token, "p11b.") {
		return false
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(token, "p11b."))
	defer clear(raw)
	return e == nil && len(raw) == 32 && base64.RawURLEncoding.EncodeToString(raw) == strings.TrimPrefix(token, "p11b.")
}
func (s *Store) begin(r Route, p relay.Profile, key string, body []byte) (command, error) {
	meta, e := relay.Preflight(p, r.Approval.PublicModel, body)
	if e != nil || string(p) != r.Approval.Protocol || meta.MaxOutputTokens > r.Approval.OutputLimit || !validKey(key) {
		return command{}, ErrScope
	}
	var private struct {
		Options struct {
			Include bool `json:"include_usage"`
		} `json:"stream_options"`
	}
	_ = json.Unmarshal(body, &private)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return command{}, ErrClosed
	}
	tag := s.mac("P11/BUYER/ORIGINAL/KEY/1", []byte(r.ID+"\x00"+key))
	content := s.macParts("P11/BUYER/ORIGINAL/BODY/1", []byte(r.ID+"\x00"+string(p)+"\x00"), body)
	for _, c := range s.state.Commands {
		if c.RequestKey == tag {
			if c.RequestBody != content {
				return command{}, ErrScope
			}
			return clone(c), nil
		}
	}
	if len(s.state.Commands) >= MaximumCommands || !time.Now().Before(r.Approval.HardDeadline) {
		return command{}, ErrPending
	}
	id := ids.New("buyer")
	c := command{ID: id, Route: r.ID, RequestKey: tag, RequestBody: content, Created: time.Now().UTC().Format(time.RFC3339Nano), Phase: "PREPARING", ClientCall: ids.New("clientcall"), ReceiptID: ids.New("read"), ReceiptKey: "buyer_receipt_" + id,
		Spec: textconsume.Spec{Protocol: p, Model: r.Approval.PublicModel, Stream: meta.Stream, IncludeUsage: private.Options.Include, InputLimit: r.Approval.InputLimit, OutputLimit: meta.MaxOutputTokens}}
	s.state.Commands = append(s.state.Commands, c)
	if s.saveLocked() != nil {
		return command{}, ErrState
	}
	return clone(c), nil
}
func commandKey(id, purpose string) string { return "buyer_" + purpose + "_" + id }

// Invoke binds one standard SDK request to its explicitly approved original
// C2C route. Retrying the same key/body recovers that command; changing either
// never silently reroutes, buys another contract, reexecutes or downgrades.
func (s *Store) Invoke(ctx context.Context, token string, p relay.Profile, key string, body []byte, remote Remote, sink textoutput.Sink) error {
	if ctx == nil || sink == nil || len(body) == 0 || len(body) > 256<<10 {
		return ErrScope
	}
	r, e := s.authenticate(token)
	if e != nil {
		return e
	}
	c, e := s.begin(r, p, key, body)
	if e != nil {
		return e
	}
	active, finish, e := s.own(ctx, c.ID)
	if e != nil {
		return e
	}
	defer finish()
	c, e = s.command(c.ID)
	if e != nil {
		return e
	}
	if c.Phase == "PREPARING" {
		in := blindwire.Prepare{ClientCall: c.ClientCall, BuyerRecipient: buyerEndpoint(r.Approval, s.keys), BuyerBundle: r.Approval.BuyerBundle, SellerRecipient: r.Approval.Device, SellerBundle: r.Approval.SellerBundle, LocalPolicy: r.Approval.Policy}
		if in.BuyerRecipient == "" {
			return ErrScope
		}
		var call blindwire.Call
		if e = request(active, remote, "POST", "/v1/p11/orders/"+r.Approval.Order+"/blind-calls", commandKey(c.ID, "prepare"), in, &call); e != nil {
			return e
		}
		if call.Profile != blindwire.CallProfile || !ids.Valid(call.ID) || call.ID != call.Input.Call || checkInput(call.Input, r.Approval, time.Now().UTC()) != nil {
			return ErrScope
		}
		if e = s.update(c.ID, func(c *command) error {
			if c.Phase != "PREPARING" {
				return ErrPending
			}
			c.Call = &call
			c.Spec.Call = call.ID
			c.Phase = "PREPARED"
			return nil
		}); e != nil {
			return e
		}
		c, e = s.command(c.ID)
		if e != nil {
			return e
		}
	}
	if c.Phase == "PREPARED" || c.Phase == "SEALING" {
		first := c.Phase == "PREPARED"
		b, e := binding(c.Call.Input, "SIGN_STREAM")
		if e != nil {
			return e
		}
		expires, e := cipherwire.CanonicalTime(b.Context.Deadline)
		if e != nil {
			return e
		}
		if first {
			if e = s.update(c.ID, func(c *command) error { c.Phase = "SEALING"; return nil }); e != nil {
				return e
			}
		}
		// The original custody journal, not the transient client phase, owns
		// the once-only producer. READY skips this reader; WRITING/INTERRUPTED
		// refuse it. A pre-production capacity failure can safely retry the
		// same scope/body while no original intent has ever started.
		var result ciphercustody.Result
		result, e = cryptogateway.SealStored(active, s.keys, s.cipher, b, cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, bytes.NewReader(body), "SUCCESS", expires, time.Now().UTC())
		if e != nil {
			return e
		}
		if e = s.update(c.ID, func(c *command) error {
			if c.Phase != "SEALING" {
				return ErrPending
			}
			c.InputCipher = &result
			c.Phase = "INPUT_READY"
			return nil
		}); e != nil {
			return e
		}
		c, e = s.command(c.ID)
		if e != nil {
			return e
		}
	}
	if c.Phase == "INPUT_READY" {
		if e = s.uploadInput(active, c, remote); e != nil {
			return e
		}
		if e = s.update(c.ID, func(c *command) error { c.Phase = "ISSUING"; return nil }); e != nil {
			return e
		}
		c, e = s.command(c.ID)
		if e != nil {
			return e
		}
	}
	if c.Phase == "ISSUING" {
		var issued blindexecution.Delivery
		if e = request(active, remote, "POST", "/v1/p11/blind-calls/"+c.Call.ID+"/execution", commandKey(c.ID, "issue"), struct{}{}, &issued); e != nil {
			return e
		}
		if issued.Call != c.Call.ID || issued.Lease == nil || issued.Profile != blindexecution.Profile || issued.Action != "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY" {
			return ErrScope
		}
		candidate := c
		candidate.Lease = canonical(issued.Lease)
		candidate.Manifest = issued.Manifest
		accepted, e := s.accept(candidate, time.Now().UTC(), false)
		if e != nil || candidate.Spec.OutputLimit > accepted.Manifest().OutputLimit {
			return ErrScope
		}
		if e = s.update(c.ID, func(c *command) error {
			c.Lease = append(json.RawMessage(nil), candidate.Lease...)
			c.Manifest = append(json.RawMessage(nil), candidate.Manifest...)
			c.Spec.InputLimit = accepted.Manifest().InputLimit
			c.Phase = "WAITING"
			return nil
		}); e != nil {
			return e
		}
	}
	return s.receiveAndServe(active, c.ID, remote, sink)
}
