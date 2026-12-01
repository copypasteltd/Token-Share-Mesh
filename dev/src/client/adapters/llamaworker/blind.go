package llamaworker

import (
	"context"
	"encoding/json"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	relay "p11.local/compute/gateway/core"
	"time"
)

// BindBlindExpected creates only a no-input original tombstone before fetching
// ciphertext. Cancel/Cleanup can then revoke a request which never entered the
// worker, with the exact manifest hash. It grants no permission to submit.
func (a *Adapter) BindBlindExpected(ctx context.Context, w supervisor.Work, accepted blindexecution.Accepted) error {
	if ctx == nil || ctx.Err() != nil || !accepted.ValidAt(time.Now()) {
		return ErrInput
	}
	m, l := accepted.Manifest(), accepted.Verified().Details()
	if m.Validate() != nil || w.RequestID != l.ID || w.Environment != a.c.Environment || w.Resource != a.c.Resource || w.LocalGeneration == "" || m.Resource != w.Resource || m.Capability != a.c.Capability || m.Environment != w.Environment || m.Engine != "LLAMA_CPP_NATIVE" || m.Release != EngineRelease || m.ModelDigest != a.c.Model.SHA256 || m.RecipeDigest != a.c.Template.SHA256 {
		return ErrInput
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if e := a.jobs[w.RequestID]; e != nil {
		if e.work == w && e.manifest == m.Digest() && !e.revoked && !e.cleaned {
			return nil
		}
		return ErrWork
	}
	if a.closed || a.failed || len(a.jobs) >= maxJobs {
		return ErrCapacity
	}
	e := &entry{work: w, manifest: m.Digest(), state: "ABSENT", terminal: true, done: make(chan struct{}), outputNotify: make(chan struct{}, 1), startNotify: make(chan struct{})}
	close(e.done)
	a.jobs[w.RequestID] = e
	return nil
}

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
		var settings struct {
			Stop    json.RawMessage `json:"stop"`
			Stops   []string        `json:"stop_sequences"`
			Options struct {
				Include bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		_ = json.Unmarshal(body, &settings)
		if len(settings.Stop) > 0 {
			var stop string
			if json.Unmarshal(settings.Stop, &stop) == nil {
				settings.Stops = []string{stop}
			} else {
				_ = json.Unmarshal(settings.Stop, &settings.Stops)
			}
		}
		stops := make([][]byte, len(settings.Stops))
		for i, s := range settings.Stops {
			stops[i] = []byte(s)
		}
		spec := &supervisor.BlindTextSpec{Protocol: relay.Profile(m.Protocol), Model: m.PublicModel, Stream: meta.Stream, MaxOutputTokens: meta.MaxOutputTokens, IncludeUsage: settings.Options.Include}
		out, e = a.submitPrepared(lifetime, w, m.Digest(), uint32(m.InputLimit), uint32(meta.MaxOutputTokens), normal, deadline, true, spec, stops)
		return e
	})
	return out, e
}
