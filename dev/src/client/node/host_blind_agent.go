package node

import (
	"context"
	"errors"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	"sync"
	"time"
)

// PreparedBlindExecution owns private input and its public-only key lifetime.
// Only fixed original metadata enters the authenticated Host journal.
type PreparedBlindExecution struct {
	host                        *Host
	session                     *NativeSession
	id                          string
	original                    blindexecution.Accepted
	hold                        execution.Hold
	input                       *cryptogateway.BlindInput
	life                        context.Context
	cancel                      context.CancelFunc
	mu                          sync.Mutex
	used, closed, reportStarted bool
	reportDone                  chan struct{}
	reportErr                   error
}

func (s *NativeSession) PrepareBlind(ctx context.Context, id string) (_ *PreparedBlindExecution, answer error) {
	if !s.blind || s.host.config.Profile != BlindHostProfile {
		return nil, ErrHostPolicy
	}
	owned, finish, err := s.host.beginWork(ctx, "blind_prepare_"+hostDigest([]byte(id)))
	if err != nil {
		return nil, err
	}
	defer finish()
	select {
	case <-s.watch.Ready():
	case <-ctx.Done():
		return nil, ErrHostPending
	}
	a, err := s.host.resolveBlind(owned, id)
	if err != nil {
		return nil, err
	}
	m := a.Manifest()
	if m.Resource != s.resource || m.Capability != s.capability || m.Environment != s.info.Environment || m.ModelDigest != s.info.ModelSHA256 || m.RecipeDigest != s.info.TemplateSHA256 {
		return nil, ErrHostPolicy
	}
	if err = s.watch.BindManifest(m.Environment, m.Capability, m.Digest()); err != nil {
		return nil, err
	}
	c, err := s.host.command(owned, id)
	if err != nil {
		return nil, err
	}
	original, err := s.host.originalBlind(c)
	if err != nil {
		return nil, err
	}
	if c.Phase != "VERIFIED" {
		return nil, ErrHostPending
	}
	hold, _, err := s.host.ledger.Receive(owned, id, original.Verified())
	if err != nil {
		return nil, err
	}
	status, err := s.host.ledger.CommandStatus(owned, id)
	if err != nil || status.Phase != "RECEIVED" || status.MetadataHash != original.Verified().Digest() {
		return nil, ErrHostPending
	}
	life, cancel := context.WithCancel(ctx)
	p := &PreparedBlindExecution{host: s.host, session: s, id: id, original: original, hold: hold, life: life, cancel: cancel, reportDone: make(chan struct{})}
	defer func() {
		if answer != nil {
			_ = p.Close(context.Background())
		}
	}()
	w := supervisor.Work{RequestID: hold.Owner(), Resource: hold.Resource(), LocalGeneration: hold.LocalGeneration(), Environment: m.Environment}
	if err = s.native.BindBlindExpected(owned, w, a); err != nil {
		return nil, err
	}
	if err = s.host.update(owned, id, func(c *hostCommand) error {
		if c.Blind.LocalGeneration != "" && c.Blind.LocalGeneration != hold.LocalGeneration() {
			return ErrHostPolicy
		}
		c.Blind.LocalGeneration = hold.LocalGeneration()
		return nil
	}); err != nil {
		return nil, err
	}
	s.host.mu.Lock()
	if s.host.blindTickets == nil {
		s.host.blindTickets = map[string]*PreparedBlindExecution{}
	}
	if s.host.closed || s.host.blindTickets[id] != nil {
		s.host.mu.Unlock()
		return nil, ErrHostPending
	}
	s.host.blindTickets[id] = p
	s.host.mu.Unlock()
	ack, err := s.host.ReportBlind(life, id, "ACKED")
	if err != nil || ack.Action != "CONTINUE" {
		if err == nil {
			err = ErrHostPending
		}
		return nil, err
	}
	p.mu.Lock()
	p.reportStarted = true
	p.mu.Unlock()
	go p.reportLoop()
	c, err = s.host.command(life, id)
	if err != nil {
		return nil, err
	}
	a, err = s.host.acceptBlind(currentBlindLease(c), c.Manifest, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	b, err := blindBinding(m.Input, "SELLER", "OPEN_CONTENT")
	if err != nil {
		return nil, err
	}
	keys, err := s.host.node.OpenEndpointKeys()
	if err != nil {
		return nil, err
	}
	source, err := newBlindChunkReader(life, s.host.client, m.Input)
	if err != nil {
		return nil, err
	}
	input, err := cryptogateway.OpenBlindInput(life, keys, a, b, source, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	closed := p.closed
	if !closed {
		p.input = input
	}
	p.mu.Unlock()
	if closed {
		_ = input.Close(context.Background())
		return nil, ErrHostPending
	}
	return p, nil
}
func (p *PreparedBlindExecution) reportLoop() {
	defer close(p.reportDone)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.life.Done():
			return
		case <-ticker.C:
		}
		status, err := p.host.ledger.CommandStatus(p.life, p.id)
		phase := "ACKED"
		if status.Phase == "SUBMITTING" || status.Phase == "SUBMITTED" {
			phase = "RUNNING"
		}
		if status.Phase == "CLEANED" {
			phase = "CLEANED"
		}
		if err == nil {
			request, cancel := context.WithTimeout(p.life, 5*time.Second)
			var ack blindexecution.Ack
			ack, err = p.host.ReportBlind(request, p.id, phase)
			cancel()
			if err == nil && ack.Action == "CLEANED" {
				return
			}
			if err == nil && ack.Action == "STOP" {
				p.cancel()
				return
			}
		}
		if err != nil && !providerRetry(err) && !errors.Is(err, ErrHostPending) {
			p.mu.Lock()
			p.reportErr = err
			p.mu.Unlock()
			p.cancel()
			_ = p.host.ledger.RequestStop(context.Background(), p.hold)
			return
		}
		// Transient outcomes keep their original pending report. Lease expiry
		// independently closes the local monotonic guard and native work.
	}
}
func (p *PreparedBlindExecution) Start(ctx context.Context) (execution.Hold, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.used || p.input == nil || p.life.Err() != nil {
		return p.hold, ErrHostPending
	}
	owned, finish, err := p.host.beginWork(ctx, p.id)
	if err != nil {
		return p.hold, err
	}
	defer finish()
	c, err := p.host.command(owned, p.id)
	if err != nil {
		return p.hold, err
	}
	current, err := p.host.acceptBlind(currentBlindLease(c), c.Manifest, time.Now().UTC())
	if err != nil {
		return p.hold, err
	}
	if c.Phase != "VERIFIED" || c.Blind.Stopped || c.Blind.Progress == nil || !c.Blind.Progress.Applied {
		return p.hold, ErrHostPending
	}
	if err = p.host.update(owned, p.id, func(c *hostCommand) error {
		if c.Phase != "VERIFIED" {
			return ErrHostPending
		}
		c.Phase = "SUBMITTING"
		return nil
	}); err != nil {
		return p.hold, err
	}
	p.used = true
	hold, err := p.session.watch.SubmitReceivedBlindInput(owned, p.id, p.original, current, p.input)
	if err != nil {
		return hold, err
	}
	err = p.host.update(owned, p.id, func(c *hostCommand) error {
		if c.Phase != "SUBMITTING" {
			return ErrHostPending
		}
		c.Phase = "SUBMITTED"
		return nil
	})
	return hold, err
}
func (p *PreparedBlindExecution) Close(ctx context.Context) error {
	p.cancel()
	p.mu.Lock()
	p.closed = true
	input := p.input
	started := p.reportStarted
	p.mu.Unlock()
	if input != nil {
		_ = input.Close(ctx)
		if ctx.Err() != nil {
			return ErrHostPending
		}
	}
	if started {
		select {
		case <-p.reportDone:
		case <-ctx.Done():
			return ErrHostPending
		}
	}
	status, err := p.host.ledger.CommandStatus(ctx, p.id)
	if err != nil {
		return err
	}
	if status.Found && status.Phase != "CLEANED" {
		if err = p.host.ledger.RequestStop(ctx, p.hold); err != nil {
			return err
		}
	}
	p.host.mu.Lock()
	if p.host.blindTickets[p.id] == p {
		delete(p.host.blindTickets, p.id)
	}
	p.host.mu.Unlock()
	return nil
}
