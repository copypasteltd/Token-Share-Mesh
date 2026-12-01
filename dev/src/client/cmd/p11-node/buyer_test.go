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
