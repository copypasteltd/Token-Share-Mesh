//go:build p11_sodium && cgo && (windows || linux)

package blindbuyer

// SOURCE_ONLY: actual native crypto/cache/consumer, synthetic platform and
// constructed crash snapshots. No actual crash, model, GPU or payment proof.
import (
	"bytes"
	"context"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/protocol/textconsume"
	relay "p11.local/compute/gateway/core"
	"strings"
	"testing"
	"time"
)

func originalReadRequest(t *testing.T, s *Store, key string) ReadRecoveryRequest {
	t.Helper()
	status, e := s.Snapshot()
	if e != nil || len(status.Commands) != 1 {
		t.Fatal(e)
	}
	c := status.Commands[0]
	return ReadRecoveryRequest{Profile: ReadRecoveryProfile, Command: c.ID, Key: key, ExpectedRevision: c.RecoveryRevision, ExpectedManifest: c.OutputManifest, ExpectedReceipt: c.PlannedReceipt, Decision: "RETRY_UNPUBLISHED_ORIGINAL_READ"}
}
func constructedReadCrash(t *testing.T, adopt bool) (*Store, string, *fixturePlatform) {
	t.Helper()
	s, _, token, remote := fixtureBuyer(t)
	remote.unknownOnce = false
	var sink fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink); e != nil {
		t.Fatal(e)
	}
	// Retain real original encrypted bytes, then construct the journal boundary
	// immediately before the receipt save. This is not a real crash experiment.
	s.mu.Lock()
	c := clone(s.state.Commands[0])
	c.Receipt = nil
	c.Phase = "READING"
	c.ReadRecoveries = nil
	s.state.Commands[0] = c
	e := s.saveLocked()
	s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	if !adopt {
		remote.view.Receipt = nil
		remote.view.State = "READY"
	}
	remote.posts = 0
	remote.postBodies = nil
	remote.postKeys = nil
	return s, token, remote
}
func TestBuyerNativeExplicitReadRecoveryKeepsOriginalComputeCipherAndReceiptIdentity(t *testing.T) {
	s, token, remote := constructedReadCrash(t, false)
	var sink fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink); e == nil || remote.posts != 0 {
		t.Fatal("ordinary SDK retry reopened interrupted signing")
	}
	in := originalReadRequest(t, s, "recover-read-original")
	if e := s.RecoverRead(context.Background(), in, remote); e != nil {
		t.Fatal(e)
	}
	status, _ := s.Snapshot()
	if remote.issues != 1 || remote.prepares != 1 || remote.posts != 1 || status.Commands[0].Receipt != in.ExpectedReceipt || status.Commands[0].RecoveryRevision != "1" {
		t.Fatal("explicit read recovery changed original execution or identity")
	}
	if e := s.RecoverRead(context.Background(), in, remote); e != nil || remote.posts != 1 {
		t.Fatal("original recovery replay signed/posted again", e)
	}
}
func TestBuyerNativeReadRecoveryAdoptsOnlySameOriginalExistingSignedReceipt(t *testing.T) {
	s, _, remote := constructedReadCrash(t, true)
	original := *remote.view.Receipt
	in := originalReadRequest(t, s, "adopt-original-read")
	if e := s.RecoverRead(context.Background(), in, remote); e != nil {
		t.Fatal(e)
	}
	current, _ := s.command(in.Command)
	if remote.posts != 0 || current.Receipt == nil || *current.Receipt != original || len(current.ReadRecoveries) != 1 || !current.ReadRecoveries[0].Adopted {
		t.Fatal("existing original signature was replaced")
	}
}
func TestBuyerNativeReadRecoveryRejectsChangedExpectationBeforeNewSignature(t *testing.T) {
	s, _, remote := constructedReadCrash(t, false)
	in := originalReadRequest(t, s, "recover-wrong-original")
	in.ExpectedManifest = strings.Repeat("e", 64)
	if e := s.RecoverRead(context.Background(), in, remote); e == nil || remote.posts != 0 {
		t.Fatal("changed original output resumed")
	}
}
func TestBuyerNativeReadRecoveryCannotTurnInvalidPrivateModelIntoSuccess(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	remote.badModel = true
	remote.unknownOnce = false
	var sink fixtureOutput
	_ = s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink)
	in := originalReadRequest(t, s, "retry-invalid-private-response")
	if e := s.RecoverRead(context.Background(), in, remote); e == nil || remote.posts != 0 {
		t.Fatal("private protocol failure became a read claim")
	}
	current, _ := s.command(in.Command)
	if current.Phase != "READING" || current.Receipt != nil || len(current.ReadRecoveries) != 1 {
		t.Fatal("failed explicit read did not retain original recovery record")
	}
}
func TestBuyerNativeUnknownIssueUsesOriginalEvidenceWithoutAnotherModelIssue(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	remote.issueUnknownOnce = true
	remote.unknownOnce = false
	var sink fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink); e != nil {
		t.Fatal(e)
	}
	status, _ := s.Snapshot()
	current, _ := s.command(status.Commands[0].ID)
	if remote.issues != 1 || current.EvidenceHash == "" || !strings.Contains(sink.String(), "private fixed fixture") {
		t.Fatal("unknown issue replaced original execution")
	}
}
func TestBuyerNativeIncomingCipherResumeStillAuthenticatesCompletePrivateOutput(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	remote.unknownOnce = false
	var sink fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink); e != nil {
		t.Fatal(e)
	}
	status, _ := s.Snapshot()
	c, _ := s.command(status.Commands[0].ID)
	b, _, e := s.outputBinding(c, time.Now().UTC())
	if e != nil {
		t.Fatal(e)
	}
	policy := ciphercustody.Policy{Profile: ciphercustody.Profile, Bytes: "268435456", Objects: 4}
	cache, e := ciphercustody.OpenOwned(&memoryJournal{}, testCipherFiles{t.TempDir()}, bytes.Repeat([]byte{41}, 32), strings.Repeat("a", 64), &policy)
	if e != nil {
		t.Fatal(e)
	}
	defer cache.Close()
	if _, e = cryptogateway.ImportStored(context.Background(), s.keys, cache, b, bytes.NewReader(remote.outputBytes[:len(remote.outputBytes)/2]), *c.Output.Output.Manifest, time.Now().UTC()); e == nil {
		t.Fatal("partial fixture accepted")
	}
	before, _ := cache.Snapshot()
	result, e := cryptogateway.ResumeStoredInbound(context.Background(), s.keys, cache, b, *c.Output.Output.Manifest, io.NopCloser(bytes.NewReader(remote.outputBytes)), time.Now().UTC())
	if e != nil || result.Handle.ID != before.Objects[0].ID {
		t.Fatal("original incoming ciphertext not resumed", e)
	}
	consumer, e := textconsume.New(c.Spec, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer consumer.Abort()
	if e = cryptogateway.ConsumeStored(context.Background(), s.keys, cache, b, result.Handle, result.Manifest, time.Now().UTC(), consumer.Record); e != nil {
		t.Fatal(e)
	}
	if e = consumer.Finish(context.Background()); e != nil {
		t.Fatal("resumed private END/protocol incomplete", e)
	}
}
