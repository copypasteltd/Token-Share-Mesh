package endpoint

import (
	"context"
	"testing"
	"time"
)

func TestEndpointPublicLifetimeCarriesNoSecretAndPreservesPayloadSlots(t *testing.T) {
	now := time.Now().UTC()
	v, _ := testVault(t)
	local := syntheticLocal(t, "SELLER", 51, now)
	installSynthetic(t, v, local)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	scope := Scope{Owner: local.Bundle.Owner, Endpoint: local.Bundle.Endpoint, Role: "SELLER", BundleHash: local.Bundle.Hash(), Purpose: "CONTENT_LIFETIME"}
	go func() {
		done <- v.Use(context.Background(), scope, now, func(ctx context.Context, m *Material) error {
			if len(m.Signing) != 0 || len(m.ContentSecret) != 0 {
				t.Error("lifetime copied content/signing material")
			}
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil
		})
	}()
	<-started
	scope.Purpose = "CIPHER_CUSTODY"
	if err := v.Use(context.Background(), scope, now, func(context.Context, *Material) error {
		return v.Use(context.Background(), scope, now, func(context.Context, *Material) error { return nil })
	}); err != nil {
		t.Fatal("public watcher occupied payload capacity", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestEndpointPublicLifetimeRevocationCancelsOriginalWatcher(t *testing.T) {
	now := time.Now().UTC()
	v, _ := testVault(t)
	local := syntheticLocal(t, "SELLER", 52, now)
	installSynthetic(t, v, local)
	started, done := make(chan struct{}), make(chan error, 1)
	scope := Scope{Owner: local.Bundle.Owner, Endpoint: local.Bundle.Endpoint, Role: "SELLER", BundleHash: local.Bundle.Hash(), Purpose: "CONTENT_LIFETIME"}
	go func() {
		done <- v.Use(context.Background(), scope, now, func(ctx context.Context, _ *Material) error { close(started); <-ctx.Done(); return ctx.Err() })
	}()
	<-started
	if err := v.RevokeLocal(local.Bundle.Hash()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("revocation not observed")
		}
	case <-time.After(time.Second):
		t.Fatal("watcher did not join")
	}
}
func TestEndpointPublicWatchCapacityCannotExpandPrivateKeyCopies(t *testing.T) {
	v := &Vault{uses: map[uint64]keyUse{1: {watch: false}, 2: {watch: false}}}
	if v.useCapacityLocked("OPEN_CONTENT") || !v.useCapacityLocked("CONTENT_LIFETIME") {
		t.Fatal("independent capacity classes lost")
	}
	for i := uint64(3); i < 35; i++ {
		v.uses[i] = keyUse{watch: true}
	}
	if v.useCapacityLocked("CONTENT_LIFETIME") {
		t.Fatal("unbounded revocation watchers")
	}
}
