package disputes

// SOURCE_ONLY: definitions for the later unified validation stage.
import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/persistence"
	"strings"
	"testing"
	"time"
)

func testPolicy() Policy {
	return Policy{Profile: PolicyProfile, ID: "policy_original", Evidence: "evidence_original", OpenSeconds: 86400, ResponseSeconds: 3600, DecisionSeconds: 7200, AppealSeconds: 3600, HoldSeconds: 7200, OrderHoldSeconds: 14400, AppealRounds: 2, CopyTTLSeconds: 900}
}
func testCopy() CopyInput {
	return CopyInput{ExpectedVersion: 2, Reviewer: "user_reviewer", Kind: "TEXT_FIELD", Label: "选定错误字段", Consent: CopyConsent, TTLSeconds: 60, Text: "仅主动披露的片段"}
}
func TestDisputePolicyRequiresExplicitBoundedWindowsAndPublication(t *testing.T) {
	if testPolicy().Validate() != nil {
		t.Fatal("explicit bounded policy rejected")
	}
	for _, change := range []func(*Policy){func(p *Policy) { p.Profile = "default" }, func(p *Policy) { p.Evidence = "" }, func(p *Policy) { p.ResponseSeconds = 0 }, func(p *Policy) { p.OrderHoldSeconds = p.HoldSeconds - 1 }, func(p *Policy) { p.AppealRounds = 4 }, func(p *Policy) { p.CopyTTLSeconds = 86401 }} {
		p := testPolicy()
		change(&p)
		if p.Validate() == nil {
			t.Fatal("unpublished/unbounded policy accepted")
		}
	}
}
func TestDisputePolicyDigestBindsAllFrozenSLAFields(t *testing.T) {
	p := testPolicy()
	digest := p.Digest()
	p.AppealSeconds++
	if p.Digest() == digest {
		t.Fatal("appeal window not pinned")
	}
	p = testPolicy()
	p.Evidence = "evidence_other"
	if p.Digest() == digest {
		t.Fatal("publication not pinned")
	}
}
func TestDisputeOpenRequiresOriginalVersionResolutionAndSharedStatementConsent(t *testing.T) {
	in := OpenInput{Order: "order_original", ExpectedVersion: 1, Policy: "policy_original", Reason: "PRIVACY_OR_ACCESS", Statement: "请核对原合同", Consent: StatementConsent, Resolution: "EXPLANATION"}
	if in.Validate() != nil {
		t.Fatal("original bounded statement rejected")
	}
	for _, change := range []func(*OpenInput){func(i *OpenInput) { i.Consent = "" }, func(i *OpenInput) { i.Resolution = "AUTO_PAYOUT" }, func(i *OpenInput) { i.ExpectedVersion = 0 }, func(i *OpenInput) { i.Statement = strings.Repeat("字", 4001) }} {
		v := in
		change(&v)
		if v.Validate() == nil {
			t.Fatal("invalid dispute statement accepted")
		}
	}
}
func TestDisputeStatementsRejectInvalidUTF8ControlsAndWhitespace(t *testing.T) {
	for _, s := range []string{string([]byte{255}), "正文\x00", " 尾部", "尾部 ", strings.Repeat("字", 4001)} {
		if (StatementInput{ExpectedVersion: 1, Reason: "OTHER_CONTRACT_ISSUE", Statement: s, Consent: StatementConsent}).Validate() == nil {
			t.Fatal("unsafe statement accepted")
		}
	}
}
func TestInsufficientEvidenceCannotAssignResponsibilityOrInventReferences(t *testing.T) {
	in := DecisionInput{ExpectedVersion: 2, Code: "INSUFFICIENT_EVIDENCE", Responsibility: "UNDETERMINED", Reason: "FACTS_INSUFFICIENT", Statement: "当前原元数据不足", Evidence: []string{"order_original"}}
	if in.Validate() != nil {
		t.Fatal("limited decision rejected")
	}
	in.Responsibility = "SELLER"
	if in.Validate() == nil {
		t.Fatal("insufficient evidence blamed a party")
	}
	in.Responsibility = "UNDETERMINED"
	in.Evidence = []string{"order_original", "order_original"}
	if in.Validate() == nil {
		t.Fatal("duplicate references accepted")
	}
}
func TestDisputeCopyRequiresIndependentExplicitConsentAndOneContentKind(t *testing.T) {
	in := testCopy()
	if in.Validate() != nil {
		t.Fatal("selected copy rejected")
	}
	for _, change := range []func(*CopyInput){func(i *CopyInput) { i.Consent = StatementConsent }, func(i *CopyInput) { i.PNG = "another" }, func(i *CopyInput) { i.TTLSeconds = 86401 }, func(i *CopyInput) { i.Text = strings.Repeat("字", 4097) }, func(i *CopyInput) { i.Kind = "FULL_CONTENT_KEY" }} {
		v := in
		change(&v)
		if v.Validate() == nil {
			t.Fatal("unconsented/mixed/full copy accepted")
		}
	}
}
func TestSelectedPNGRejectsTruncationTrailingBytesAndExcessivePixels(t *testing.T) {
	for _, im := range []image.Image{image.NewNRGBA(image.Rect(0, 0, 2, 2)), image.NewNRGBA(image.Rect(0, 0, 1025, 1024))} {
		var b bytes.Buffer
		if png.Encode(&b, im) != nil {
			t.Fatal("fixture encode")
		}
		in := testCopy()
		in.Kind = "PNG_SCREENSHOT"
		in.Text = ""
		in.PNG = base64.StdEncoding.EncodeToString(b.Bytes())
		out, _, err := normalizeCopy(in)
		if im.Bounds().Dx() == 2 {
			if err != nil || len(out) == 0 {
				t.Fatal(err)
			}
			for _, raw := range [][]byte{b.Bytes()[:16], append(append([]byte{}, b.Bytes()...), 1)} {
				in.PNG = base64.StdEncoding.EncodeToString(raw)
				if _, _, e := normalizeCopy(in); e == nil {
					t.Fatal("truncated/trailing PNG accepted")
				}
			}
		} else if err == nil {
			t.Fatal("excess pixel budget accepted")
		}
	}
}
func TestSelectedCopyCipherBindsOriginalScopeAndRejectsMutation(t *testing.T) {
	s := &Service{keys: map[string][]byte{"copykey_original": bytes.Repeat([]byte{17}, 32)}}
	g := copyRecord{Copy: Copy{ID: "copy_original", Owner: "user_buyer", Reviewer: "user_reviewer", Assignment: 2, Kind: "TEXT_FIELD", Label: "字段", Expires: time.Unix(2000000000, 0)}, Dispute: "dispute_original", Order: "order_original", Key: "copykey_original"}
	body, hash, e := s.sealCopy(g, []byte("selected-private-marker"))
	if e != nil {
		t.Fatal(e)
	}
	g.Body, g.Hash = body, hash
	plain, e := s.openCopy(g)
	if e != nil || string(plain) != "selected-private-marker" || bytes.Contains(body, plain) {
		t.Fatal("scoped cipher failed", e)
	}
	clear(plain)
	for _, change := range []func(*copyRecord){func(x *copyRecord) { x.Order = "order_other" }, func(x *copyRecord) { x.Reviewer = "user_other" }, func(x *copyRecord) { x.Assignment++ }, func(x *copyRecord) { x.Label = "other" }, func(x *copyRecord) { x.Expires = x.Expires.Add(time.Second) }} {
		v := g
		change(&v)
		if _, e = s.openCopy(v); e == nil {
			t.Fatal("retargeted ciphertext opened")
		}
	}
	g.Body = append([]byte{}, body...)
	g.Body[len(g.Body)-1] ^= 1
	if _, e = s.openCopy(g); e == nil {
		t.Fatal("tampered ciphertext opened")
	}
}
func TestMissingSelectedCopyKeyDoesNotRegenerateOrDecrypt(t *testing.T) {
	s := &Service{keys: map[string][]byte{}}
	if _, e := s.copyAEAD(copyRecord{Key: "copykey_missing"}); e == nil || len(s.keys) != 0 {
		t.Fatal("missing key silently replaced")
	}
}
func TestDisputeServiceOwnsKeyCopyAndStopsNewWorkOnClose(t *testing.T) {
	key := bytes.Repeat([]byte{18}, 32)
	s, e := New(Config{DB: &persistence.DB{}, Policy: testPolicy(), ActiveCopyKey: "copykey_original", CopyKeys: map[string][]byte{"copykey_original": key}})
	if e != nil {
		t.Fatal(e)
	}
	clear(key)
	if s.keys["copykey_original"][0] != 18 {
		t.Fatal("caller buffer retained")
	}
	work, done, e := s.enter(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	closed := make(chan struct{})
	go func() { s.Close(); close(closed) }()
	<-work.Done()
	select {
	case <-closed:
		t.Fatal("close did not join owned work")
	default:
	}
	done()
	<-closed
	if len(s.keys) != 0 {
		t.Fatal("host keys retained")
	}
	if _, _, e = s.enter(context.Background()); e == nil {
		t.Fatal("work accepted after close")
	}
	s.Close()
}
func TestAbsentDisputeServiceDoesNotFabricateOriginalMetadata(t *testing.T) {
	var s *Service
	if _, e := s.Get(context.Background(), identity.Principal{}, "dispute_original"); e == nil {
		t.Fatal("nil service fabricated case")
	}
}
