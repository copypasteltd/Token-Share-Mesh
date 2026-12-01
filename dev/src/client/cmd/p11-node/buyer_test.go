package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBuyerCLIRejectsUnknownCommandWithoutEchoingArguments(t *testing.T) {
	var out, diagnostic bytes.Buffer
	if code := manageBuyer(context.Background(), "buyer-private-marker", []string{"--secret", "private-marker"}, strings.NewReader(""), &out, &diagnostic); code != 2 || strings.Contains(diagnostic.String(), "private-marker") || out.Len() != 0 {
		t.Fatal("unsafe CLI diagnostic")
	}
}
func TestBuyerCLIRejectsWildcardRuntimeAndPrivateUnknownFieldsBeforeNodeOpen(t *testing.T) {
	for _, body := range []string{`{"profile_id":"P11_E2E_BUYER_RUNTIME_1","local":{"profile_id":"P11_LOOPBACK_E2E_SDK_1","listen":"0.0.0.0:4189"},"account_authorization":{}}`, `{"profile_id":"P11_E2E_BUYER_RUNTIME_1","prompt":"private-marker"}`} {
		var out, diagnostic bytes.Buffer
		if code := manageBuyer(context.Background(), "buyer-run", []string{"--state", "E:/invalid-private-state"}, strings.NewReader(body), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
			t.Fatal("invalid private runtime accepted")
		}
	}
}
func TestBuyerCredentialGenerationRejectsArgumentsThatCouldExposeSecrets(t *testing.T) {
	var out, diagnostic bytes.Buffer
	if code := manageBuyer(context.Background(), "buyer-new-key", []string{"private-marker"}, strings.NewReader(""), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
		t.Fatal("unsafe credential generation arguments")
	}
}

func TestBuyerRecoveryCLIRejectsUnscopedReadDecisionBeforeOpeningNode(t *testing.T) {
	var out, diagnostic bytes.Buffer
	body := `{"original_recovery_request":{"profile_id":"P11_BUYER_UNPUBLISHED_READ_RECOVERY_1","command_id":"buyer_original","decision":"AUTOMATIC_RETRY"},"account_authorization":{}}`
	if code := manageBuyer(context.Background(), "buyer-recover-read", []string{"--state", "E:/invalid-original-state"}, strings.NewReader(body), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "AUTOMATIC_RETRY") {
		t.Fatal("unscoped recovery accepted or echoed")
	}
}
func TestBuyerRecoveryCLIRejectsPromptAndNewLeaseFieldsOnMetadataRecovery(t *testing.T) {
	for _, action := range []string{"buyer-recover-issuance", "buyer-recover-read"} {
		var out, diagnostic bytes.Buffer
		body := `{"command_id":"buyer_original","prompt":"private-marker","new_lease":true,"account_authorization":{}}`
		if code := manageBuyer(context.Background(), action, []string{"--state", "E:/invalid-original-state"}, strings.NewReader(body), &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "private-marker") {
			t.Fatal("private/new-execution recovery fields accepted")
		}
	}
}
