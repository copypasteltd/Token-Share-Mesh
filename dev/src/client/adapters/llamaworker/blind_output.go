package llamaworker

import (
	"context"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	"sync"
	"time"
)

// A native E2E result has one private drain. Once ciphertext creation was
// attempted it is never reopened to reformat/re-encrypt under the same scope.
type blindOutput struct {
	a      *Adapter
	d      supervisor.BlindTextDescriptor
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

func (a *Adapter) OpenBlindOutput(ctx context.Context, w supervisor.Work, m blindexecution.Manifest) (supervisor.BlindTextOutput, error) {
	if ctx == nil || ctx.Err() != nil || m.Validate() != nil {
		return nil, ErrWork
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.jobs[w.RequestID]
	if e == nil || e.work != w || e.manifest != m.Digest() || e.blind == nil || e.blindReader || e.blindReleased || e.revoked || e.cleaned {
		return nil, ErrOutput
	}
	e.blindReader = true
	life, cancel := context.WithCancel(ctx)
	return &blindOutput{a: a, d: supervisor.BlindTextDescriptor{Work: w, Manifest: m, Spec: *e.blind, ResultID: m.Input.Context.Delivery, CreatedUnix: time.Now().Unix()}, ctx: life, cancel: cancel}, nil
}
func (o *blindOutput) Descriptor() supervisor.BlindTextDescriptor {
	d := o.d
	// INPUT has no delivery ID; use the already random, original public call ID
	// as the protocol response identity, rather than expose a worker pointer/PID.
	d.ResultID = d.Manifest.Call
	return d
}
func (o *blindOutput) valid(ctx context.Context) bool {
	return ctx != nil && ctx.Err() == nil && o.ctx.Err() == nil
}
func (o *blindOutput) Started(ctx context.Context) (supervisor.TextStart, error) {
	if !o.valid(ctx) {
		return supervisor.TextStart{}, ErrOutput
	}
	active, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(o.ctx, cancel)
	defer stop()
	defer cancel()
	return o.a.Started(active, o.d.Work)
}
func (o *blindOutput) Read(ctx context.Context) ([]byte, error) {
	if !o.valid(ctx) {
		return nil, ErrOutput
	}
	active, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(o.ctx, cancel)
	defer stop()
	defer cancel()
	return o.a.Read(active, o.d.Work)
}
func (o *blindOutput) Result(ctx context.Context) (supervisor.TextResult, error) {
	if !o.valid(ctx) {
		return supervisor.TextResult{}, ErrOutput
	}
	return o.a.Result(o.d.Work)
}
func (o *blindOutput) StopSequence(ctx context.Context, index uint32) ([]byte, error) {
	if !o.valid(ctx) {
		return nil, ErrOutput
	}
	o.a.mu.Lock()
	defer o.a.mu.Unlock()
	e := o.a.jobs[o.d.Work.RequestID]
	if e == nil || e.work != o.d.Work || e.manifest != o.d.Manifest.Digest() || e.revoked || e.cleaned || index >= uint32(len(e.blindStops)) {
		return nil, ErrOutput
	}
	return append([]byte(nil), e.blindStops[index]...), nil
}
func (o *blindOutput) Close(ctx context.Context) error {
	if ctx == nil {
		return ErrOutput
	}
	o.once.Do(func() {
		o.cancel()
		o.a.mu.Lock()
		defer o.a.mu.Unlock()
		if e := o.a.jobs[o.d.Work.RequestID]; e != nil && e.work == o.d.Work {
			e.blindReleased = true
		}
	})
	return nil
}
