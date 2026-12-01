package main

// SOURCE_ONLY / NOT_EXECUTED: strict metadata boundary, before node open.
import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBuyerCacheCLIRejectsUnknownPrivateArgumentsWithoutEcho(t *testing.T) {
	var out, diagnostic bytes.Buffer
	if code := manageBuyerCache(context.Background(), "buyer-cache-private-marker", []string{"--content-key", "private-marker"}, strings.NewReader("{}"), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
		t.Fatal("private input escaped CLI")
	}
}
func TestBuyerCacheCLIRejectsNonCanonicalPolicyAndUnscopedRetirementBeforeOpen(t *testing.T) {
	for _, v := range []struct{ action, raw string }{{"buyer-cache-init", `{"profile_id":"LOCAL_SEGMENTED_1","capacity_bytes":"08388608","maximum_objects":8}`}, {"buyer-cache-retire", `{"original_cache":{"cache_id":"all"},"decision":"DELETE_ALL"}`}, {"buyer-cache-status", `{"prompt":"private-marker"}`}, {"buyer-cache-clean", `{"path":"private-marker"}`}} {
		var out, diagnostic bytes.Buffer
		if code := manageBuyer(context.Background(), v.action, []string{"--state", "E:/invalid-original-root"}, strings.NewReader(v.raw), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
			t.Fatal("unscoped cache CLI accepted")
		}
	}
}
func TestBuyerCacheCLIRejectsDuplicateKeysOversizedMetadataAndPositionalContent(t *testing.T) {
	for _, raw := range []string{`{"profile_id":"LOCAL_SEGMENTED_1","profile_id":"other","capacity_bytes":"8388608","maximum_objects":8}`, strings.Repeat(" ", 16385)} {
		var out, diagnostic bytes.Buffer
		if code := manageBuyerCache(context.Background(), "buyer-cache-init", []string{"--state", "E:/invalid-original-root"}, strings.NewReader(raw), &out, &diagnostic); code != 2 || out.Len() != 0 {
			t.Fatal("ambiguous/oversized cache metadata accepted")
		}
	}
	var out, diagnostic bytes.Buffer
	if code := manageBuyerCache(context.Background(), "buyer-cache-status", []string{"--state", "E:/invalid-original-root", "private-marker"}, strings.NewReader("{}"), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
		t.Fatal("positional content accepted/echoed")
	}
}
