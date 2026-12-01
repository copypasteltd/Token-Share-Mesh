package llamaworker

import (
	"context"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	relay "p11.local/compute/gateway/core"
	"time"
)

// SubmitBlindInput preserves the independent E2E manifest and the real native
// worker. It never constructs a plaintext T1 manifest or a local HTTP request.
func (a *Adapter) SubmitBlindInput(ctx context.Context, w supervisor.Work, accepted blindexecution.Accepted, input *cryptogateway.BlindInput) (supervisor.Observation, error) {
	var out supervisor.Observation
	if ctx == nil || ctx.Err() != nil || input == nil || !accepted.ValidAt(time.Now()) {
		return out, ErrInput
	}
	m := accepted.Manifest()
	l := accepted.Verified().Details()
	deadline, e := time.Parse(time.RFC3339Nano, m.HardDeadline)
	if e != nil || m.Validate() != nil || w.RequestID != l.ID || w.Resource != m.Resource || w.Resource != a.c.Resource || w.Environment != m.Environment || w.Environment != a.c.Environment || w.LocalGeneration == "" || m.Capability != a.c.Capability || m.Engine != "LLAMA_CPP_NATIVE" || m.Release != EngineRelease || m.ModelDigest != a.c.Model.SHA256 || m.RecipeDigest != a.c.Template.SHA256 || uint64(m.InputLimit)+uint64(m.OutputLimit) > uint64(a.c.ContextTokens) {
		return out, ErrInput
	}
	e = input.Use(ctx, accepted, func(lifetime context.Context, body []byte) error {
		if lifetime.Err() != nil || ctx.Err() != nil {
			return ErrInput
		}
		meta, e := relay.Preflight(relay.Profile(m.Protocol), m.PublicModel, body)
		if e != nil || meta.MaxOutputTokens > m.OutputLimit {
			return ErrInput
		}
		normal, e := normalizeText(ctx, relay.Profile(m.Protocol), m.PublicModel, uint32(m.InputLimit), meta.MaxOutputTokens, meta.Stream, body)
		if e != nil {
			return e
		}
		if lifetime.Err() != nil || ctx.Err() != nil {
			clear(normal)
			return ErrInput
		}
		// The shared supervisor still owns lease expiry and physical stop. The
		// private key-use lifetime independently revokes this exact native request.
		out, e = a.submitNormalized(lifetime, w, m.Digest(), uint32(m.InputLimit), uint32(meta.MaxOutputTokens), normal, deadline, true)
		return e
	})
	return out, e
}
