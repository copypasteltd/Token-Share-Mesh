package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBlindCLIRejectsUnknownCommandWithoutEchoingArguments(t *testing.T) {
	var out, diagnostic bytes.Buffer
	if code := manageBlind(context.Background(), "blind-run-private-prompt", []string{"--secret", "private-marker"}, strings.NewReader(""), &out, &diagnostic); code != 2 || strings.Contains(diagnostic.String(), "private-marker") || out.Len() != 0 {
		t.Fatal("unsafe private CLI diagnostic", code)
	}
}
func TestBlindCLIRejectsMixedOrPrivateConfigurationBeforeOpeningNode(t *testing.T) {
	for _, body := range []string{`{"profile_id":"P11_NATIVE_PROVIDER_1","prompt":"private-marker"}`, `{"profile_id":"P11_E2E_NATIVE_PROVIDER_1","installation":{},"prompt":"private-marker"}`} {
		var out, diagnostic bytes.Buffer
		if code := manageBlind(context.Background(), "blind-host-run", []string{"--state", "E:/invalid-private-node"}, strings.NewReader(body), &out, &diagnostic); code != 2 || strings.Contains(diagnostic.String(), "private-marker") || out.Len() != 0 {
			t.Fatal("unapproved CLI configuration accepted", code)
		}
	}
}
