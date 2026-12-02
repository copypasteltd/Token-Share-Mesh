package node

// SOURCE_ONLY. Real SQLite/journal/control transport composition with synthetic
// cleanup observations. Never hardware, trusted metering or payment evidence.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/rentalaccess"
)

func cleanupNodeFixture(t *testing.T, base string) (*Store, rentalaccess.Prepared) {
	t.Helper()
	s := testStore(t, base)
	s.s.DeviceID = "device_test"
	s.s.SellerID = "seller_test"
	s.s.Version = 1
	s.s.RemoteState = "PAIRED"
	if e := s.save(); e != nil {
		t.Fatal(e)
	}
	ledger := initRentalResource(t, s)
	p := nodeRentalPreparation(t, time.Now().UTC())
	if e := s.rentals.RecordPreparation(p, time.Now().UTC()); e != nil {
		t.Fatal(e)
	}
	h, _, e := ledger.ReceiveRentalPreparation(context.Background(), "prepare_cleanup_test", p)
	if e != nil {
		t.Fatal(e)
	}
	if e = ledger.StopRental(context.Background(), h); e != nil {
		t.Fatal(e)
	}
	if e = ledger.ObserveRentalSessionStopped(context.Background(), h, execution.RentalSessionStop{Session: h.Owner(), LocalGeneration: h.LocalGeneration(), ScopeDigest: strings.Repeat("d", 64), AllRequestsStopped: true, FutureStartsRevoked: true}); e != nil {
		t.Fatal(e)
	}
	if e = ledger.FinishRentalSessionCleanup(context.Background(), h, execution.RentalSessionCleanup{Session: h.Owner(), LocalGeneration: h.LocalGeneration(), ManifestHash: strings.Repeat("c", 64), WorkStopped: true, AllGrantsRevoked: true, WorkspaceCleared: true, OutputKeysHandled: true}); e != nil {
		t.Fatal(e)
	}
	return s, p
}
func nodeCleanupReceipt(scope rentalaccess.CleanupScope, in rentalaccess.CleanupWrite, raw []byte) rentalaccess.CleanupReceipt {
	return rentalaccess.CleanupReceipt{Profile: rentalaccess.CleanupReportProfile, ID: "report_cleanup_test", Scope: scope, Session: rentalaccess.SessionView{ID: scope.Session, Order: scope.Order, Seller: scope.Seller, Device: scope.Device, Environment: scope.Environment, Version: in.Expected + 1, State: "CLEANING", Cleanup: "PENDING", Budget: 500}, State: "PENDING", ManifestHash: in.ManifestHash, ReportDigest: hostDigest(raw), Created: time.Now().UTC().Truncate(time.Microsecond)}
}
func TestNodeCleanupLostReceiptReopensExactOriginalBusinessRequest(t *testing.T) {
	var mu sync.Mutex
	var original, key string
	var raw []byte
	var scope rentalaccess.CleanupScope
	var public ed25519.PublicKey
	var receipt rentalaccess.CleanupReceipt
	posts := 0
	gets := 0
	contexts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/cleanup-context"):
			contexts++
			json.NewEncoder(w).Encode(rentalaccess.CleanupContext{Profile: rentalaccess.CleanupContextProfile, Scope: scope, Version: 9, State: "STOPPING", Cleanup: "PENDING", Stopped: time.Now().UTC().Format(time.RFC3339Nano)})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/cleanup"):
			body, e := io.ReadAll(io.LimitReader(r.Body, 4097))
			var in rentalaccess.CleanupWrite
			if e != nil || len(body) > 4096 || json.Unmarshal(body, &in) != nil || rentalaccess.VerifyCleanup(public, scope, in) != nil {
				t.Error("original business signature unavailable")
				w.WriteHeader(400)
				io.WriteString(w, "{}")
				return
			}
			posts++
			if original == "" {
				original = string(body)
				raw = bytes.Clone(body)
				key = r.Header.Get("Idempotency-Key")
				receipt = nodeCleanupReceipt(scope, in, body)
			} else if original != string(body) || key != r.Header.Get("Idempotency-Key") {
				t.Error("unknown cleanup changed original identity")
			}
			if posts == 1 {
				w.WriteHeader(503)
				io.WriteString(w, "{}")
				return
			}
			json.NewEncoder(w).Encode(receipt)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/cleanup"):
			gets++
			json.NewEncoder(w).Encode(receipt)
		default:
			t.Error("unexpected original cleanup route")
			w.WriteHeader(404)
			io.WriteString(w, "{}")
		}
	}))
	defer server.Close()
	s, p := cleanupNodeFixture(t, server.URL)
	scope = cleanupPlan(p)
	private := s.key()
	public = bytes.Clone(private.Public().(ed25519.PublicKey))
	clear(private)
	if _, e := s.ReportRentalCleanup(context.Background(), p.Details().Session); e == nil {
		t.Fatal("uncertain response fabricated receipt")
	}
	record, ok, e := s.rentals.cleanupRecord(scope.Session)
	if e != nil || !ok || len(record.Receipt) != 0 || string(record.Body) != string(raw) || record.Key != key {
		t.Fatal("business identity was not durable before network", e)
	}
	cipher, e := s.read(rentalJournalFile, rentalJournalLimit)
	if e != nil || bytes.Contains(cipher, record.Body) || bytes.Contains(cipher, []byte(key)) {
		t.Fatal("plaintext cleanup journal", e)
	}
	s = reopen(t, s)
	result, e := s.ReportRentalCleanup(context.Background(), scope.Session)
	if e != nil || result.State != "PENDING" || result.PhysicalReleased || result.BudgetReleased {
		t.Fatal("original recovery", e)
	}
	if _, e = s.ReportRentalCleanup(context.Background(), scope.Session); e != nil {
		t.Fatal(e)
	}
	mu.Lock()
	defer mu.Unlock()
	if posts != 2 || gets != 1 || contexts != 1 {
		t.Fatal("recovery created new context or lost original request", posts, gets, contexts)
	}
}
func TestNodeCleanupJournalCloseCancelsAndJoinsOriginalUse(t *testing.T) {
	s := registeredStore(t)
	j, e := s.InitRentalJournal()
	if e != nil {
		t.Fatal(e)
	}
	life, finish, e := j.beginCleanup(context.Background(), "session_original")
	if e != nil {
		t.Fatal(e)
	}
	entered := make(chan struct{})
	done := make(chan struct{})
	go func() { close(entered); <-life.Done(); finish(); close(done) }()
	<-entered
	j.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("journal released key before cleanup request finished")
	}
	if _, _, e = j.beginCleanup(context.Background(), "session_original"); e == nil {
		t.Fatal("closed journal admitted cleanup")
	}
}
func TestNodeCleanupReceiptOnlyMovesOriginalPendingTowardImmutableDecision(t *testing.T) {
	scope := rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "7", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
	in := rentalaccess.CleanupWrite{Expected: 9}
	a := nodeCleanupReceipt(scope, in, []byte("synthetic"))
	b := a
	b.State = "CONFIRMED"
	b.DecisionID = "decision_original"
	b.PhysicalReleased = true
	b.Session.Version++
	b.Session.State = "CLOSED"
	b.Session.Cleanup = "ACKED"
	if !cleanupProgressMatches(a, b) || !cleanupProgressMatches(b, b) {
		t.Fatal("original decision progression")
	}
	changed := b
	changed.Session.Budget++
	if cleanupProgressMatches(a, changed) {
		t.Fatal("confirmation changed original budget")
	}
	changed = b
	changed.DecisionID = "decision_other"
	if cleanupProgressMatches(b, changed) {
		t.Fatal("terminal decision overwritten")
	}
}
