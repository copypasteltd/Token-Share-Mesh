package node

// CODE_FIRST / NOT_RUN. Saved original control recovery with synthetic signed
// statements. Reopening does not restore a live runtime or preparation gate.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	rr "p11.local/compute/client/protocol/rentalready"
)

func savedReadyNode(t *testing.T, base string) (*Store, rentalReadyRecord, *rentalaccess.Verifier) {
	t.Helper()
	s := testStore(t, base)
	s.s.DeviceID = "device_test"
	s.s.SellerID = "seller_test"
	s.s.Version = 1
	s.s.RemoteState = "PAIRED"
	if e := s.save(); e != nil {
		t.Fatal(e)
	}
	_ = initRentalResource(t, s)
	now := time.Now().UTC().Truncate(time.Microsecond)
	p := nodeRentalPreparation(t, now)
	if e := s.rentals.RecordPreparation(p, now); e != nil {
		t.Fatal(e)
	}
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{96}, 32))
	observer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{97}, 32))
	defer clear(platform)
	defer clear(observer)
	signer, e := rentalaccess.NewSigner("issuer_test", "platform_test", platform)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	pins, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_test": platform.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pins.Close)
	m := p.Details()
	source := rr.Source{Profile: rr.SourceProfile, ID: "source_test", KeyID: "observer_key_test", Observer: "observer_test", Provisioner: "provisioner_test", ProvisioningHash: strings.Repeat("a", 64), PublicKey: base64.RawURLEncoding.EncodeToString(observer.Public().(ed25519.PublicKey)), DevicePublicKey: s.publicKeyText(), Resource: m.Resource, PhysicalHash: p.Approval().PhysicalHash, EnvironmentHash: m.EnvironmentHash, CertificateHash: strings.Repeat("c", 64), ValidFrom: now.Add(-time.Minute).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	c, e := signer.SignReadyChallenge(rentalaccess.ReadyChallenge{ID: "challenge_test", Scope: rentalaccess.PreparationReadyScope(p, m.Seller), Version: 2, Phase: "PREPARING", SourceHash: source.Digest(), CertificateHash: source.CertificateHash, Issued: now.Format(time.RFC3339Nano), Expires: now.Add(30 * time.Second).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	key := s.key()
	reply, e := rentalaccess.SignReadyReply(key, c, rentalaccess.ReadyReply{LocalGeneration: "1", PhysicalHash: source.PhysicalHash, ApprovalHash: p.ApprovalDigest(), Engine: m.Engine, Release: m.Release, ModelHash: m.ModelHash, RecipeHash: m.RecipeHash, PreparedUntil: p.Approval().PrepareUntil.Format(time.RFC3339Nano), Observed: now.Format(time.RFC3339Nano)})
	clear(key)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := rr.Sign(source, observer, "observation_test", c, reply, now, now)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(bundle)
	view := rr.View{Profile: rr.ViewProfile, ID: bundle.Observation.ID, Session: m.Session, Actor: m.Seller, Kind: "RENTAL_DEVICE_READY", Version: 2, State: "APPROVED", BundleDigest: rr.Digest(raw), Bundle: bundle, Source: source, ConnectionEvidence: "connection_evidence_test", ReadinessEvidence: "readiness_evidence_test", SourceCurrent: true, ValidUntil: p.Approval().PrepareUntil, SubmittedBy: source.Observer, ReviewedBy: "reviewer_test", Updated: now}
	in, e := rr.DeviceReady(view)
	if e != nil {
		t.Fatal(e)
	}
	safe, _ := json.Marshal(view)
	body, _ := json.Marshal(in)
	record := rentalReadyRecord{Session: m.Session, Observation: view.ID, Key: "rready_original_test", View: safe, Body: body}
	if e = s.rentals.saveReady(record); e != nil {
		t.Fatal(e)
	}
	return s, record, pins
}
func TestNodeReadyUnknownReceiptReopensExactOriginalKeyAndBodyWithoutRuntime(t *testing.T) {
	var firstBody, firstKey string
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/device-ready") {
			t.Error("recovery performed another lookup/operation")
			w.WriteHeader(400)
			_, _ = w.Write([]byte("{}"))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		posts++
		if posts == 1 {
			firstBody = string(raw)
			firstKey = r.Header.Get("Idempotency-Key")
			_, _ = w.Write([]byte("{"))
			return
		}
		if firstBody != string(raw) || firstKey != r.Header.Get("Idempotency-Key") {
			t.Error("original business request changed")
		}
		var in rr.DeviceReadyWrite
		_ = json.Unmarshal(raw, &in)
		_ = json.NewEncoder(w).Encode(rentalaccess.SessionView{ID: "session_test", Order: "order_test", Seller: "seller_test", Device: "device_test", Environment: "environment_test", Version: in.Expected + 1, State: "READY_WAIT_BUYER", Cleanup: "NOT_STARTED", Budget: 500})
	}))
	defer server.Close()
	s, record, pins := savedReadyNode(t, server.URL)
	if _, e := s.ReportRentalReady(context.Background(), pins, record.Session, record.Observation); e == nil {
		t.Fatal("truncated original receipt accepted")
	}
	s = reopen(t, s)
	if len(s.nativeRentals) != 0 || len(s.comfyRentals) != 0 {
		t.Fatal("reopening created a runtime")
	}
	got, e := s.ReportRentalReady(context.Background(), pins, record.Session, record.Observation)
	if e != nil || got.State != "READY_WAIT_BUYER" || got.Started != nil || posts != 2 {
		t.Fatal("original ready recovery", posts, e)
	}
	cached, e := s.ReportRentalReady(context.Background(), pins, record.Session, record.Observation)
	if e != nil || cached.Version != got.Version || posts != 2 {
		t.Fatal("cached original receipt resent network", e)
	}
	if _, e = s.ReportRentalReady(context.Background(), pins, record.Session, "observation_other"); e == nil || posts != 2 {
		t.Fatal("recovery swapped independent observation")
	}
}
func TestNodeReadyJournalRejectsAlteredEvidenceWithoutPoisoningHealthyState(t *testing.T) {
	s, record, _ := savedReadyNode(t, "http://127.0.0.1:1")
	j := s.rentals
	original := j.s.ReadyReports[0]
	j.s.ReadyReports[0].Body = bytes.Replace(record.Body, []byte("readiness_evidence_test"), []byte("readiness_evidence_other"), 1)
	if j.validateReadyReportsLocked() == nil {
		t.Fatal("altered evidence passed original journal binding")
	}
	j.s.ReadyReports[0] = original
	if j.validateReadyReportsLocked() != nil || j.poisoned {
		t.Fatal("deterministic rejection poisoned healthy journal")
	}
	if e := j.saveReady(record); e == nil || len(j.s.ReadyReports) != 1 {
		t.Fatal("same session journal silently replaced original intent")
	}
}
func TestNodeReadyRecoveryRequiresIndependentOriginalPlatformPins(t *testing.T) {
	s, record, _ := savedReadyNode(t, "http://127.0.0.1:1")
	wrong := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{98}, 32))
	defer clear(wrong)
	pins, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_test": wrong.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	defer pins.Close()
	if _, e = s.ReportRentalReady(context.Background(), pins, record.Session, record.Observation); e == nil {
		t.Fatal("wrong platform key authenticated retained challenge")
	}
	v, ok, e := s.rentals.readyRecord(record.Session)
	if e != nil || !ok || v.Key != record.Key || !bytes.Equal(v.Body, record.Body) {
		t.Fatal("wrong pins changed original pending request", e)
	}
}
