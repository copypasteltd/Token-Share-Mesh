package llamaworker

// SOURCE_ONLY. Metadata adapter fixtures only; no C API/model/GPU is started.
import (
	"context"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	"p11.local/compute/internal/testsupport"
	"testing"
	"time"
)

func blindAdapterFixture(t *testing.T) (*Adapter, supervisor.Work, blindexecution.Accepted) {
	t.Helper()
	now := time.Now().UTC()
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", now)
	f.Admission.Manifest.Release = EngineRelease
	f.Admission.Approval.Release = EngineRelease
	f.Admission.Sign(t)
	m := f.Admission.Manifest
	a := &Adapter{c: Config{Resource: m.Resource, Capability: m.Capability, Environment: m.Environment, Model: FilePin{SHA256: m.ModelDigest}, Template: FilePin{SHA256: m.RecipeDigest}}, jobs: map[string]*entry{}}
	w := supervisor.Work{RequestID: f.Admission.Lease.ID, Resource: m.Resource, Environment: m.Environment, LocalGeneration: "1"}
	return a, w, f.Admission.Accept(t, now)
}
func TestBlindExpectedRequestCanBeCanceledBeforeInputWithoutFutureStart(t *testing.T) {
	a, w, approved := blindAdapterFixture(t)
	ctx := context.Background()
	if err := a.BindBlindExpected(ctx, w, approved); err != nil {
		t.Fatal(err)
	}
	if err := a.Cancel(ctx, w); err != nil {
		t.Fatal(err)
	}
	o, err := a.Query(ctx, w)
	if err != nil || o.State != "ABSENT" {
		t.Fatal("unentered original request not absent", o, err)
	}
	cleaned, err := a.Cleanup(ctx, w, o)
	if err != nil || !cleaned.WorkStopped || cleaned.ManifestHash != approved.Manifest().Digest() {
		t.Fatal(cleaned, err)
	}
	if _, err = a.submitPrepared(ctx, w, approved.Manifest().Digest(), 128, 32, make([]byte, 28), time.Now().Add(time.Minute), true, &supervisor.BlindTextSpec{}, nil); err == nil {
		t.Fatal("revoked original key started later")
	}
}
func TestBlindExpectedRequestDoesNotClaimAuthoritativeAbsenceBeforeRevocation(t *testing.T) {
	a, w, approved := blindAdapterFixture(t)
	ctx := context.Background()
	if err := a.BindBlindExpected(ctx, w, approved); err != nil {
		t.Fatal(err)
	}
	o, err := a.Query(ctx, w)
	if err != nil || o.State != "UNKNOWN" {
		t.Fatal("a future start remained possible after false ABSENT", o, err)
	}
	if _, err = a.Cleanup(ctx, w, o); err == nil {
		t.Fatal("unknown original request fabricated cleanup")
	}
}
func TestBlindPrivateOutputRetainsOwnedWorkUntilItsSingleDrainCloses(t *testing.T) {
	a, w, approved := blindAdapterFixture(t)
	m := approved.Manifest()
	a.jobs[w.RequestID] = &entry{work: w, id: "backend_original", manifest: m.Digest(), state: "STOPPED", terminal: true, blind: &supervisor.BlindTextSpec{Model: m.PublicModel, Protocol: "P11_CHAT_TEXT_NATIVE_1", MaxOutputTokens: 8}}
	if o, _ := a.Query(context.Background(), w); o.State != "RUNNING" {
		t.Fatal("undrained private scope released early", o)
	}
	out, err := a.OpenBlindOutput(context.Background(), w, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.OpenBlindOutput(context.Background(), w, m); err == nil {
		t.Fatal("native output got a second private drain")
	}
	if err = out.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if o, _ := a.Query(context.Background(), w); o.State != "STOPPED" {
		t.Fatal("completed private drain retained a false active state", o)
	}
}
func TestBlindPrivateReaderCloseCancelsBlockedOriginalRead(t *testing.T) {
	a, w, approved := blindAdapterFixture(t)
	m := approved.Manifest()
	a.jobs[w.RequestID] = &entry{work: w, id: "backend_original", manifest: m.Digest(), state: "RUNNING", outputNotify: make(chan struct{}, 1), blind: &supervisor.BlindTextSpec{Model: m.PublicModel, Protocol: "P11_CHAT_TEXT_NATIVE_1", MaxOutputTokens: 8}}
	out, err := a.OpenBlindOutput(context.Background(), w, m)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := out.Read(context.Background()); done <- err }()
	if err = out.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err == nil {
			t.Fatal("canceled private read succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("private read did not join")
	}
}
