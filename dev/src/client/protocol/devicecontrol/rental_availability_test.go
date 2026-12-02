package devicecontrol_test

// CODE_FIRST / NOT_RUN. Synthetic signatures and loopback transport only.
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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func availabilityTransportReport(t *testing.T) av.Report {
	t.Helper()
	scope := cleanupControlScope()
	now := time.Now().UTC().Truncate(time.Second)
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{94}, 32))
	defer clear(platform)
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	claims := rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_original", Subject: scope.Buyer, Audience: scope.Device, ID: "grant_original", Issued: now.Add(-time.Minute).Unix(), NotBefore: now.Add(-time.Minute).Unix(), Expires: now.Add(time.Minute).Unix(), Order: scope.Order, Session: scope.Session, Seller: scope.Seller, Device: scope.Device, Resource: scope.Resource, Generation: scope.Generation, Terms: "1", TermsHash: strings.Repeat("c", 64), Environment: scope.Environment, EnvironmentHash: scope.EnvironmentHash, Manifest: "manifest_original", ManifestHash: scope.ExecutionManifestHash, Scopes: []string{"INVOKE"}, HardDeadline: now.Add(time.Minute).Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}
	issued, e := signer.Issue(claims, now)
	if e != nil {
		t.Fatal(e)
	}
	defer issued.Close()
	control, e := signer.SignControl(issued.Metadata(), 1, "ALLOW", now.Add(-time.Second), now.Add(44*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	report, e := av.Sign(key(), av.Report{ID: "interval_original", Scope: scope, Local: "1", PhysicalHash: strings.Repeat("d", 64), ApprovalHash: strings.Repeat("e", 64), Capture: "capture_original", Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: now.Add(-time.Second).Format(time.RFC3339Nano), Ends: now.Add(-time.Second + time.Millisecond).Format(time.RFC3339Nano), MonotonicBeginUS: "0", MonotonicEndUS: "1000", Samples: 2, MaximumGapUS: 1000, Control: control})
	if e != nil {
		t.Fatal(e)
	}
	return report
}
func TestCandidateTransportFreezesBodyAndKeyButRefreshesDeviceProof(t *testing.T) {
	report := availabilityTransportReport(t)
	raw, _ := json.Marshal(report)
	original := bytes.Clone(raw)
	proofs := map[string]bool{}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		proof, e := devicecontrol.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), time.Now())
		binding := devicecontrol.Binding{Method: r.Method, Authority: r.Host, URI: r.RequestURI, IdempotencyKey: r.Header.Get("Idempotency-Key"), ContentType: r.Header.Get("Content-Type")}
		message, me := devicecontrol.Message(proof, binding, body)
		if e != nil || me != nil || !ed25519.Verify(key().Public().(ed25519.PublicKey), message, proof.Signature) || proofs[proof.Nonce] || !bytes.Equal(body, original) || binding.IdempotencyKey != "candidate_original" || r.URL.Path != "/v1/p11/rental-sessions/session_original/availability" || r.Header.Get("Cookie") != "" {
			t.Error("original report/proof binding lost")
		}
		proofs[proof.Nonce] = true
		calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(av.Receipt{Profile: av.ReceiptProfile, ID: report.ID, Session: report.Scope.Session, Sequence: report.Sequence, ReportHash: av.Digest(original), State: "CLAIMED", Received: time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)})
	}))
	defer server.Close()
	client, e := devicecontrol.NewClient(server.URL, report.Scope.Device, key())
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	prepared, e := client.PrepareAvailability(report.Scope.Session, raw, "candidate_original")
	if e != nil {
		t.Fatal(e)
	}
	copyRaw := bytes.Clone(raw)
	raw[0] = '['
	for i := 0; i < 2; i++ {
		reply, e := client.SendBounded(context.Background(), prepared, 4096)
		if e != nil || reply.Status != 200 {
			t.Fatal(e)
		}
		clear(reply.Body)
	}
	raw = copyRaw
	if calls != 2 || len(proofs) != 2 {
		t.Fatal("transport reused nonce or repeated unexpectedly")
	}
	pretty, _ := json.MarshalIndent(report, "", " ")
	if _, e = client.PrepareAvailability(report.Scope.Session, pretty, "candidate_original"); e == nil {
		t.Fatal("non-original JSON replaced saved business body")
	}
}
func TestCandidateTransportDoesNotFollowRedirectOrRetryUnknownResult(t *testing.T) {
	report := availabilityTransportReport(t)
	raw, _ := json.Marshal(report)
	var destination atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { destination.Add(1) }))
	defer other.Close()
	for _, kind := range []string{"redirect", "truncated", "oversize", "billable"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				switch kind {
				case "redirect":
					w.Header().Set("Location", other.URL)
					w.WriteHeader(307)
					_, _ = w.Write([]byte("{}"))
				case "truncated":
					_, _ = w.Write([]byte("{"))
				case "oversize":
					_, _ = w.Write([]byte(strings.Repeat(" ", 4097)))
				case "billable":
					_ = json.NewEncoder(w).Encode(av.Receipt{Profile: av.ReceiptProfile, ID: report.ID, Session: report.Scope.Session, Sequence: report.Sequence, ReportHash: av.Digest(raw), State: "CLAIMED", Received: report.Ends, Billable: true})
				}
			}))
			defer server.Close()
			client, e := devicecontrol.NewClient(server.URL, report.Scope.Device, key())
			if e != nil {
				t.Fatal(e)
			}
			defer client.Close()
			if _, e = client.SendAvailability(context.Background(), raw, "candidate_original"); e == nil || calls.Load() != 1 || destination.Load() != 0 {
				t.Fatal("unknown result retried/downgraded/promoted", kind, e)
			}
		})
	}
}
