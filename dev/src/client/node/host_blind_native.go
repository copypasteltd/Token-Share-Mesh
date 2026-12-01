package node

import (
	"context"
	"database/sql"
	"p11.local/compute/client/adapters/llamaworker"
	"p11.local/compute/client/supervisor"
	"p11.local/compute/shared/gpuid"
)

func (h *Host) approveBlindNative(c llamaworker.Config) (string, error) {
	physical, err := gpuid.Digest(c.GPUUUID)
	if err != nil || c.GPULayers == 0 || h.config.Profile != BlindHostProfile {
		return "", ErrHostPolicy
	}
	matched := false
	for _, r := range h.config.BlindRules {
		a := r.Approval
		if a.Environment == c.Environment && a.Capability == c.Capability {
			if a.Resource != c.Resource || r.PhysicalDigest != physical || a.Engine != "LLAMA_CPP_NATIVE" || a.Release != llamaworker.EngineRelease || a.ModelDigest != c.Model.SHA256 || a.RecipeDigest != c.Template.SHA256 || uint64(a.InputLimit)+uint64(a.OutputLimit) > uint64(c.ContextTokens) {
				return "", ErrHostPolicy
			}
			matched = true
		}
	}
	if !matched {
		return "", ErrHostPolicy
	}
	return physical, nil
}

// OpenBlindNative uses the same exclusive Host resident slot and physical
// ledger as T1/rental/personal work. It opens no plaintext result store or HTTP
// content listener. Existing UNKNOWN ownership cannot be warmed over.
func (h *Host) OpenBlindNative(ctx context.Context, install NativeInstallation, options supervisor.Options) (_ *NativeSession, answer error) {
	if h.config.Profile != BlindHostProfile {
		return nil, ErrHostPolicy
	}
	if _, _, err := h.node.cipherOwners(); err != nil {
		return nil, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return nil, ErrHost
	}
	id := "blind_native_open_" + nonce
	owned, finish, err := h.beginWork(ctx, id)
	if err != nil {
		return nil, err
	}
	defer finish()
	s := &NativeSession{host: h, blind: true, openDone: make(chan struct{}), runDone: make(chan struct{}), closeDone: make(chan struct{})}
	h.mu.Lock()
	for w := range h.watchdogs {
		select {
		case <-w.Done():
			delete(h.watchdogs, w)
			delete(h.watchKernels, w)
		default:
		}
	}
	if h.closed || h.nativeSession != nil || len(h.watchdogs) != 0 {
		h.mu.Unlock()
		return nil, ErrHostPending
	}
	h.nativeSession = s
	h.mu.Unlock()
	defer close(s.openDone)
	defer func() {
		if answer == nil {
			return
		}
		if s.native != nil {
			_ = s.native.Close(context.Background())
			_ = s.native.Join(context.Background())
		}
		h.mu.Lock()
		if h.nativeSession == s {
			h.nativeSession = nil
		}
		h.mu.Unlock()
	}()
	c, err := llamaworker.LoadPackage(owned, install.RuntimeRoot, install.Package, install.Selection, install.Environment)
	if err != nil {
		return nil, ErrHostPolicy
	}
	physical, err := h.approveBlindNative(c)
	if err != nil {
		return nil, err
	}
	s.resource, s.capability, s.physical = c.Resource, c.Capability, physical
	hold, err := h.ledger.AcquireLocal(owned, c.Resource, id, "MAINTENANCE")
	if err != nil {
		return nil, err
	}
	s.native, err = llamaworker.Open(owned, c)
	if err != nil {
		h.fail()
		return nil, err
	}
	s.info = s.native.LocalInfo()
	if !nativeIdentityMatches(c, physical, s.info) {
		h.fail()
		return nil, ErrHostPolicy
	}
	if err = h.finishNativeWarmup(owned, hold, c.Environment); err != nil {
		h.fail()
		return nil, err
	}
	s.watch, err = supervisor.NewResident(h.ledger, []supervisor.KernelRegistration{{Environment: c.Environment, Capability: c.Capability, Backend: s.native}}, options)
	if err != nil {
		return nil, err
	}
	// Bind historical original metadata for stop/query recovery, never replay
	// private inputs or restore an expired/reopened in-memory execution guard.
	err = h.transaction(owned, func(tx *sql.Tx) error {
		return h.visitCommands(owned, tx, func(command hostCommand) error {
			if len(command.Manifest) == 0 || command.Phase == "CLEANED" {
				return nil
			}
			a, err := h.originalBlind(command)
			if err != nil {
				return err
			}
			m := a.Manifest()
			if m.Resource != s.resource || m.Capability != s.capability || m.Environment != c.Environment {
				return ErrHostPolicy
			}
			return s.watch.BindManifest(m.Environment, m.Capability, m.Digest())
		})
	})
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.watchdogs[s.watch] = true
	h.mu.Unlock()
	return s, nil
}
