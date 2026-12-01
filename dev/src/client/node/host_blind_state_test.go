package node

// SOURCE_ONLY: public signatures and metadata SQLite/AEAD fixtures, no engine.
import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/internal/testsupport"
	"strings"
	"testing"
	"time"
)

func blindHostPolicy(t *testing.T) (HostConfig, testsupport.BlindTextFixture) {
	t.Helper()
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", time.Now().UTC())
	return HostConfig{Profile: BlindHostProfile, IssuerPin: base64.RawURLEncoding.EncodeToString(f.Admission.Signer.Public().(ed25519.PublicKey)), BlindRules: []BlindHostRule{{Approval: f.Admission.Approval, PhysicalDigest: strings.Repeat("f", 64)}}}, f
}
func blindMetadataHost(t *testing.T) (*Host, testsupport.BlindTextFixture) {
	t.Helper()
	config, f := blindHostPolicy(t)
	s := testStore(t, "http://127.0.0.1:4188")
	s.s.DeviceID = f.Admission.Manifest.Device
	s.s.SellerID = f.Admission.Manifest.Seller
	s.s.Version = 1
	s.s.RemoteState = "PAIRED"
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InitExecution(context.Background()); err != nil {
		t.Fatal(err)
	}
	h, err := s.InitHost(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	return h, f
}
func TestBlindHostPolicyRequiresIndependentBundlePinsAndSeparateAdmission(t *testing.T) {
	c, f := blindHostPolicy(t)
	m := f.Admission.Manifest
	if err := c.validate(m.Device, m.Seller); err != nil {
		t.Fatal(err)
	}
	c.Rules = []HostRule{{}}
	if c.validate(m.Device, m.Seller) == nil {
		t.Fatal("mixed native T1 approval enabled E2E")
	}
	c.Rules = nil
	c.BlindRules[0].Approval.SellerBundle = strings.Repeat("e", 64)
	h := &Host{config: c, device: m.Device, seller: m.Seller}
	manifest, _ := m.Bytes()
	if _, err := h.acceptBlind(canonicalHostJSON(f.Admission.Lease), manifest, time.Now().UTC()); err == nil {
		t.Fatal("incoming bundle replaced independent approval")
	}
}
func TestBlindHostOriginalJournalAcceptsSignedContinuationWithoutReplacingReceive(t *testing.T) {
	c, f := blindHostPolicy(t)
	h := &Host{config: c, device: f.Admission.Manifest.Device, seller: f.Admission.Manifest.Seller}
	manifest, _ := f.Admission.Manifest.Bytes()
	original := canonicalHostJSON(f.Admission.Lease)
	command := hostCommand{ID: "claim_original", Claim: devicecontrol.LeaseClaim{Device: h.device, Capability: f.Admission.Manifest.Capability, ClaimKey: "claim_original", Version: 1}, Phase: "VERIFIED", Lease: original, Manifest: manifest, Blind: &blindHostState{Profile: BlindHostProfile, LocalGeneration: "1", Sequence: "0"}}
	if !h.validBlindCommand(command) {
		t.Fatal("valid original metadata rejected")
	}
	f.Admission.Lease.Revision = 2
	f.Admission.Lease.Expires = time.Now().UTC().Add(40 * time.Second).Format(time.RFC3339Nano)
	f.Admission.Sign(t)
	command.Blind.CurrentLease = canonicalHostJSON(f.Admission.Lease)
	if !h.validBlindCommand(command) || string(command.Lease) != string(original) {
		t.Fatal("continuation replaced original receive")
	}
	command.Manifest = canonicalHostJSON(map[string]string{"prompt": "private"})
	if h.validBlindCommand(command) {
		t.Fatal("private payload accepted as metadata manifest")
	}
}
func TestBlindHostEmptyPollCompactsOnlyTerminalNoOfferAndKeepsEncryptedHighWater(t *testing.T) {
	h, f := blindMetadataHost(t)
	ctx := context.Background()
	cap := f.Admission.Manifest.Capability
	first, err := h.beginBlindPoll(ctx, cap, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.update(ctx, first.ID, func(c *hostCommand) error { c.Blind.NoOffer = true; return nil }); err != nil {
		t.Fatal(err)
	}
	second, err := h.beginBlindPoll(ctx, cap, 2)
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := devicecontrol.BlindPollSequence(cap, second.ID); !ok || n != 2 {
		t.Fatal("counter reused after compaction")
	}
	var count int
	var encoded string
	if err = h.db.QueryRowContext(ctx, `SELECT count(*) FROM commands`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err = h.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE name=?`, "blind_poll/"+cap).Scan(&encoded); err != nil || encoded == "2" {
		t.Fatal("unsealed high-water mark", err)
	}
	if err = h.Begin(ctx, first.ID, cap, 1); err == nil {
		t.Fatal("compacted original poll recreated")
	}
}
func TestBlindHostUnknownPollCannotBeCompactedOrReplaced(t *testing.T) {
	h, f := blindMetadataHost(t)
	ctx := context.Background()
	cap := f.Admission.Manifest.Capability
	first, err := h.beginBlindPoll(ctx, cap, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.beginBlindPoll(ctx, cap, 2); err == nil {
		t.Fatal("unknown original poll replaced")
	}
	c, err := h.command(ctx, first.ID)
	if err != nil || c.Blind.NoOffer || c.Claim.Version != 1 {
		t.Fatal("original ambiguous body changed", c, err)
	}
}
func TestBlindHostPrivateProgressScopeCannotUseNativeReports(t *testing.T) {
	c, f := blindHostPolicy(t)
	h := &Host{config: c, device: f.Admission.Manifest.Device, seller: f.Admission.Manifest.Seller}
	if h.validBlindCommand(hostCommand{ID: "claim_original", Claim: devicecontrol.LeaseClaim{Device: h.device, Capability: f.Admission.Manifest.Capability, ClaimKey: "claim_original", Version: 1}, Phase: "CLAIM_PENDING", Blind: &blindHostState{Profile: BlindHostProfile, Sequence: "0"}, CleanupReport: &devicecontrol.CleanupWrite{}}) {
		t.Fatal("legacy cleanup report entered E2E journal")
	}
}
func TestBlindHostCounterAuthenticatesCapabilityAndRejectsDamagedMetadata(t *testing.T) {
	h, f := blindMetadataHost(t)
	ctx := context.Background()
	cap := f.Admission.Manifest.Capability
	if _, err := h.beginBlindPoll(ctx, cap, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.ExecContext(ctx, `UPDATE metadata SET value='2' WHERE name=?`, "blind_poll/"+cap); err != nil {
		t.Fatal(err)
	}
	if err := h.transaction(ctx, func(tx *sql.Tx) error { _, err := h.blindPollHigh(ctx, tx, cap); return err }); err == nil {
		t.Fatal("unsealed counter adopted")
	}
}

func blindContinuationCommand(t *testing.T) (*Host, hostCommand, testsupport.BlindTextFixture) {
	t.Helper()
	config, f := blindHostPolicy(t)
	h := &Host{config: config, device: f.Admission.Manifest.Device, seller: f.Admission.Manifest.Seller}
	raw, err := f.Admission.Manifest.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	original := canonicalHostJSON(f.Admission.Lease)
	f.Admission.Lease.Revision = 2
	f.Admission.Lease.Expires = time.Now().UTC().Add(40 * time.Second).Format(time.RFC3339Nano)
	f.Admission.Sign(t)
	command := hostCommand{ID: "claim_original", Claim: devicecontrol.LeaseClaim{Device: h.device, Capability: f.Admission.Manifest.Capability, ClaimKey: "claim_original", Version: 1}, Phase: "VERIFIED", Lease: original, Manifest: raw,
		Blind: &blindHostState{Profile: BlindHostProfile, LocalGeneration: "1", Sequence: "1", CurrentLease: canonicalHostJSON(f.Admission.Lease), Progress: &blindHostProgress{
			Key: blindReportKey("claim_original", "1"), Write: blindexecution.Report{Lease: f.Admission.Lease.ID, Revision: 1, Sequence: "1", LocalGeneration: "1", Phase: "ACKED"},
			Ack: &blindexecution.Ack{Profile: blindexecution.Profile, LeaseID: f.Admission.Lease.ID, Sequence: "1", Action: "CONTINUE", Lease: &f.Admission.Lease}, Applied: true}}}
	return h, command, f
}

func TestBlindHostAppliedContinuationRequiresExactSignedCurrentJournal(t *testing.T) {
	h, command, _ := blindContinuationCommand(t)
	if !h.validBlindCommand(command) {
		t.Fatal("valid signed applied continuation rejected")
	}
	current := command.Blind.CurrentLease
	command.Blind.CurrentLease = command.Lease
	if h.validBlindCommand(command) {
		t.Fatal("applied acknowledgement accepted without its signed current lease")
	}
	command.Blind.CurrentLease = current
	command.Blind.Progress.Write.Revision = 3
	if h.validBlindCommand(command) {
		t.Fatal("future report revision accepted")
	}
	command.Blind.Progress = nil
	if h.validBlindCommand(command) {
		t.Fatal("applied sequence accepted without original report")
	}
	command.Blind.Sequence = "0"
	command.Phase = "SUBMITTED"
	if h.validBlindCommand(command) {
		t.Fatal("submitted command accepted without applied receive report")
	}
}

func TestBlindHostPendingContinuationCannotSkipOrChangeOriginalReportRevision(t *testing.T) {
	h, command, f := blindContinuationCommand(t)
	command.Blind.Progress.Applied = false
	command.Blind.Sequence = "0"
	command.Blind.CurrentLease = nil
	if !h.validBlindCommand(command) {
		t.Fatal("durable original unapplied acknowledgement rejected")
	}
	command.Blind.Progress.Write.Revision = 2
	if h.validBlindCommand(command) {
		t.Fatal("pending report changed its current original revision")
	}
	command.Blind.Progress.Write.Revision = 1
	f.Admission.Lease.Revision = 3
	f.Admission.Sign(t)
	command.Blind.Progress.Ack.Lease = &f.Admission.Lease
	if h.validBlindCommand(command) {
		t.Fatal("signed continuation skipped an original revision")
	}
}
