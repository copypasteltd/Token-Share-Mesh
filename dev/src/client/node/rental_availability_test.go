package node

// CODE_FIRST / NOT_RUN. Synthetic metadata, native private-store recovery and
// owned goroutine shutdown. No physical GPU/independent availability authority.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func availabilityDraft(t *testing.T, s *Store) av.Report {
	t.Helper()
	p, e := s.rentals.ApprovedPreparation("session_test")
	if e != nil {
		t.Fatal(e)
	}
	m := p.Details()
	now := time.Now().UTC().Truncate(time.Microsecond)
	issued := now.Add(-5 * time.Second)
	hard := now.Add(time.Minute).Truncate(time.Second)
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{96}, 32))
	defer clear(key)
	signer, e := rentalaccess.NewSigner("issuer_test", "platform_test", key)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	claims := rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_test", Subject: m.Buyer, Audience: m.Device, ID: "grant_test", Issued: issued.Unix(), NotBefore: issued.Unix(), Expires: hard.Unix(), Order: m.Order, Session: m.Session, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Generation: m.Generation, Terms: "1", TermsHash: strings.Repeat("c", 64), Environment: m.Environment, EnvironmentHash: m.EnvironmentHash, Manifest: m.Reference, ManifestHash: p.Digest(), Scopes: []string{"INVOKE"}, HardDeadline: hard.Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}
	token, e := signer.Issue(claims, issued)
	if e != nil {
		t.Fatal(e)
	}
	defer token.Close()
	control, e := signer.SignControl(token.Metadata(), 1, "ALLOW", issued, issued.Add(45*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	return av.Report{Scope: cleanupPlan(p), Local: "1", PhysicalHash: p.Approval().PhysicalHash, ApprovalHash: p.ApprovalDigest(), Begins: now.Add(-2 * time.Second).Format(time.RFC3339Nano), Ends: now.Add(-2*time.Second + time.Millisecond).Format(time.RFC3339Nano), MonotonicBeginUS: "0", MonotonicEndUS: "1000", Samples: 2, MaximumGapUS: 1000, Control: control}
}
func candidateReceipt(t *testing.T, body []byte) []byte {
	t.Helper()
	r, e := av.Decode(body)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(av.Receipt{Profile: av.ReceiptProfile, ID: r.ID, Session: r.Scope.Session, Sequence: r.Sequence, ReportHash: av.Digest(body), State: "CLAIMED", Received: time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func TestCandidateUnknownUploadReopensExactOriginalReportAndKeyWithoutRuntime(t *testing.T) {
	var originalBody, originalKey string
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/availability") {
			t.Error("recovery changed original operation")
			w.WriteHeader(400)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		posts++
		if posts == 1 {
			originalBody = string(raw)
			originalKey = r.Header.Get("Idempotency-Key")
			_, _ = w.Write([]byte("{"))
			return
		}
		if string(raw) != originalBody || r.Header.Get("Idempotency-Key") != originalKey {
			t.Error("candidate changed original body or key")
		}
		_, _ = w.Write(candidateReceipt(t, raw))
	}))
	defer server.Close()
	s, _, pins := savedReadyNode(t, server.URL)
	capture, e := s.rentals.beginAvailabilityCapture("session_test")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.rentals.appendAvailability(capture, pins, availabilityDraft(t, s)); e != nil {
		t.Fatal(e)
	}
	item, ok, e := s.rentals.oldestAvailability("session_test")
	if e != nil || !ok {
		t.Fatal(e)
	}
	defer clear(item.Body)
	if _, e = s.RecoverRentalAvailability(context.Background(), pins, "session_test"); e == nil {
		t.Fatal("truncated receipt became acknowledged")
	}
	current, ok, e := s.rentals.oldestAvailability("session_test")
	if e != nil || !ok || current.Key != item.Key || !bytes.Equal(current.Body, item.Body) {
		t.Fatal("unknown upload replaced original intent", e)
	}
	clear(current.Body)
	s = reopen(t, s)
	if len(s.nativeRentals) != 0 || len(s.comfyRentals) != 0 || len(s.availabilityCaptures) != 0 {
		t.Fatal("recovery recreated runtime/capture")
	}
	uploaded, e := s.RecoverRentalAvailability(context.Background(), pins, "session_test")
	if e != nil || !uploaded || posts != 2 {
		t.Fatal("exact original recovery", posts, e)
	}
	if _, ok, e = s.rentals.oldestAvailability("session_test"); e != nil || ok {
		t.Fatal("acknowledged report not moved to retained high-water anchor", e)
	}
	if uploaded, e = s.RecoverRentalAvailability(context.Background(), pins, "session_test"); e != nil || uploaded || posts != 2 {
		t.Fatal("acknowledged candidate resent network", e)
	}
	if s.rentals.validateAvailabilityLocked() != nil || len(s.rentals.s.AvailabilityHeads) != 1 || !bytes.Equal(s.rentals.s.AvailabilityHeads[0].Body, item.Body) {
		t.Fatal("original signed anchor lost")
	}
}
func TestCandidatePendingCapacityAndWrongReceiptPreserveHealthyOriginalState(t *testing.T) {
	s, _, pins := savedReadyNode(t, "http://127.0.0.1:1")
	j := s.rentals
	capture, e := j.beginAvailabilityCapture("session_test")
	if e != nil {
		t.Fatal(e)
	}
	draft := availabilityDraft(t, s)
	begin, _ := time.Parse(time.RFC3339Nano, draft.Begins)
	for i := int64(0); i < MaximumPendingAvailability; i++ {
		d := draft
		d.Begins = begin.Add(time.Duration(i*2000) * time.Microsecond).Format(time.RFC3339Nano)
		d.Ends = begin.Add(time.Duration(i*2000+1000) * time.Microsecond).Format(time.RFC3339Nano)
		d.MonotonicBeginUS = fmtAvailabilityInt(i * 2000)
		d.MonotonicEndUS = fmtAvailabilityInt(i*2000 + 1000)
		if e = j.appendAvailability(capture, pins, d); e != nil {
			t.Fatal(e)
		}
	}
	if e = j.appendAvailability(capture, pins, draft); e == nil || len(j.s.AvailabilityPending) != MaximumPendingAvailability || j.poisoned {
		t.Fatal("bounded deterministic refusal poisoned or changed queue")
	}
	if _, e = j.beginAvailabilityCapture("session_test"); e == nil {
		t.Fatal("pending original report silently reopened capture")
	}
	first, ok, e := j.oldestAvailability("session_test")
	if e != nil || !ok {
		t.Fatal(e)
	}
	defer clear(first.Body)
	raw := candidateReceipt(t, first.Body)
	var obj map[string]any
	_ = json.Unmarshal(raw, &obj)
	obj["billable_confirmed"] = true
	bad, _ := json.Marshal(obj)
	if e = j.ackAvailability(first, bad); e == nil || len(j.s.AvailabilityPending) != MaximumPendingAvailability || j.poisoned {
		t.Fatal("bad receipt changed original queue")
	}
	if e = j.ackAvailability(first, raw); e != nil || len(j.s.AvailabilityPending) != MaximumPendingAvailability-1 || j.validateAvailabilityLocked() != nil {
		t.Fatal("original head advancement", e)
	}
	altered := first
	altered.Key = "ravail_other"
	if e = j.ackAvailability(altered, raw); e == nil {
		t.Fatal("old/foreign key acknowledged another original pending report")
	}
}
func fmtAvailabilityInt(v int64) string { return strconv.FormatInt(v, 10) }
func TestCandidateRetainedControlPinsCannotBeReplacedByRecovery(t *testing.T) {
	s, _, pins := savedReadyNode(t, "http://127.0.0.1:1")
	capture, e := s.rentals.beginAvailabilityCapture("session_test")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.rentals.appendAvailability(capture, pins, availabilityDraft(t, s)); e != nil {
		t.Fatal(e)
	}
	before, _, _ := s.rentals.oldestAvailability("session_test")
	defer clear(before.Body)
	wrong := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{11}, 32))
	defer clear(wrong)
	other, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_test": wrong.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	if _, e = s.RecoverRentalAvailability(context.Background(), other, "session_test"); e == nil {
		t.Fatal("wrong independent platform pin authenticated old control")
	}
	after, ok, e := s.rentals.oldestAvailability("session_test")
	defer clear(after.Body)
	if e != nil || !ok || before.Key != after.Key || !bytes.Equal(before.Body, after.Body) || s.rentals.poisoned {
		t.Fatal("pin refusal changed healthy original candidate", e)
	}
}
func TestCandidateCaptureRegistersBeforeBlockedJournalIO(t *testing.T) {
	s, _, _ := savedReadyNode(t, "http://127.0.0.1:1")
	p, e := s.rentals.ApprovedPreparation("session_test")
	if e != nil {
		t.Fatal(e)
	}
	j := s.rentals
	j.mu.Lock()
	locked := true
	defer func() {
		if locked {
			j.mu.Unlock()
		}
	}()
	owner, cancel := context.WithCancel(context.Background())
	defer cancel()
	capture, e := startAvailability(&ProviderRental{node: s, journal: j, prepared: p}, owner, func(context.Context) (av.Sample, error) { return av.Sample{}, ErrRentalJournal })
	if e != nil {
		t.Fatal(e)
	}
	s.nativeMu.Lock()
	registered := s.availabilityCaptures[capture]
	s.nativeMu.Unlock()
	if !registered {
		t.Fatal("capture I/O started before parent could track it")
	}
	capture.requestClose()
	select {
	case <-capture.Done():
		t.Fatal("blocked journal I/O was incorrectly considered joined")
	default:
	}
	j.mu.Unlock()
	locked = false
	wait, end := context.WithTimeout(context.Background(), time.Second)
	defer end()
	_ = capture.Close(wait)
	select {
	case <-capture.Done():
	case <-wait.Done():
		t.Fatal("cancelled bootstrap did not join original I/O")
	}
}
func TestCandidateUploadFailureJoinsOnceAndPreservesOldestOriginalBody(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{"))
	}))
	defer server.Close()
	s, _, pins := savedReadyNode(t, server.URL)
	capture, e := s.rentals.beginAvailabilityCapture("session_test")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.rentals.appendAvailability(capture, pins, availabilityDraft(t, s)); e != nil {
		t.Fatal(e)
	}
	original, ok, e := s.rentals.oldestAvailability("session_test")
	if e != nil || !ok {
		t.Fatal(e)
	}
	defer clear(original.Body)
	p, e := s.rentals.ApprovedPreparation("session_test")
	if e != nil {
		t.Fatal(e)
	}
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	key := s.key()
	client, e := devicecontrol.NewClient(server.URL, s.s.DeviceID, key)
	clear(key)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	c := &availabilityCapture{provider: &ProviderRental{node: s, journal: s.rentals, prepared: p}, client: client, life: life, cancel: cancel, wake: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() { defer close(done); c.uploadLoop() }()
	c.wake <- struct{}{}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("failed original upload did not cancel/join")
	}
	if calls != 1 || life.Err() == nil {
		t.Fatal("failed upload retried or left observer live", calls)
	}
	after, ok, e := s.rentals.oldestAvailability("session_test")
	defer clear(after.Body)
	if e != nil || !ok || after.Key != original.Key || !bytes.Equal(after.Body, original.Body) {
		t.Fatal("unknown upload changed original pending report", e)
	}
}
func TestCandidateRecoveryIsTrackedBeforeOriginalJournalOpen(t *testing.T) {
	s, _, pins := savedReadyNode(t, "http://127.0.0.1:1")
	s.rentalJournalMu.Lock()
	locked := true
	defer func() {
		if locked {
			s.rentalJournalMu.Unlock()
		}
	}()
	returned := make(chan error, 1)
	go func() { _, e := s.RecoverRentalAvailability(context.Background(), pins, "session_test"); returned <- e }()
	wait, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	var recovery *availabilityRecovery
	for recovery == nil {
		s.nativeMu.Lock()
		recovery = s.availabilityRecoveries["session_test"]
		s.nativeMu.Unlock()
		if recovery == nil {
			select {
			case <-wait.Done():
				t.Fatal("recovery was not registered before blocked journal open")
			case <-ticker.C:
			}
		}
	}
	recovery.requestClose()
	select {
	case <-recovery.Done():
		t.Fatal("unjoined original journal open lost ownership")
	default:
	}
	s.rentalJournalMu.Unlock()
	locked = false
	select {
	case <-returned:
	case <-wait.Done():
		t.Fatal("cancelled recovery did not return after I/O joined")
	}
	select {
	case <-recovery.Done():
	default:
		t.Fatal("returned recovery remained unjoined")
	}
	s.nativeMu.Lock()
	remaining := s.availabilityRecoveries["session_test"] != nil
	s.nativeMu.Unlock()
	if remaining {
		t.Fatal("joined recovery registration retained")
	}
}
func TestCandidateParentCloseRetainsOriginalIdentityUntilSamplerActuallyJoins(t *testing.T) {
	s, _, _ := savedReadyNode(t, "http://127.0.0.1:1")
	p, e := s.rentals.ApprovedPreparation("session_test")
	if e != nil {
		t.Fatal(e)
	}
	provider := &ProviderRental{node: s, journal: s.rentals, prepared: p}
	entered, release := make(chan struct{}), make(chan struct{})
	once := sync.Once{}
	capture, e := startAvailability(provider, context.Background(), func(ctx context.Context) (av.Sample, error) {
		once.Do(func() { close(entered) })
		<-release
		return av.Sample{}, ErrRentalJournal
	})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
		capture.requestClose()
		<-capture.Done()
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("owned sampler did not start")
	}
	master := s.master
	stop, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if s.closeNativeRentalsWithin(stop) {
		t.Fatal("parent close claimed stuck sampler had joined")
	}
	if s.root == nil || s.lock == nil || bytes.Equal(master, make([]byte, len(master))) {
		t.Fatal("original root/identity released before actual sampler join")
	}
	close(release)
	select {
	case <-capture.Done():
	case <-time.After(time.Second):
		t.Fatal("sampler did not join after unblock")
	}
	s.finishClose()
	if !bytes.Equal(master, make([]byte, len(master))) {
		t.Fatal("actual joined sampler retained master")
	}
}
