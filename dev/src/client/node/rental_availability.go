package node

import (
	"context"
	"crypto/ed25519"
	"p11.local/compute/shared/ids"
	"sync"
	"time"

	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
)

// availabilityCapture owns metadata sampling and one bounded upload worker.
// Neither is on the stop-watchdog path. A failed upload cancels this capture,
// retains exact AEAD body/key and joins before explicit original recovery.
// Stopping observation never stops or extends the separately supervised rental.
type availabilityCapture struct {
	provider *ProviderRental
	pins     *rentalaccess.Verifier
	client   *devicecontrol.Client
	sample   func(context.Context) (av.Sample, error)
	life     context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	wake     chan struct{}
	capture  string
	once     sync.Once
	mu       sync.Mutex
	result   error
}

func (c *availabilityCapture) Done() <-chan struct{} { return c.done }
func (c *availabilityCapture) requestClose() {
	if c != nil {
		c.once.Do(c.cancel)
	}
}
func (c *availabilityCapture) Close(ctx context.Context) error {
	if c == nil || ctx == nil {
		return ErrRentalJournal
	}
	c.requestClose()
	select {
	case <-c.done:
		return c.err()
	case <-ctx.Done():
		return ErrRentalJournal
	}
}
func (c *availabilityCapture) err() error { c.mu.Lock(); defer c.mu.Unlock(); return c.result }
func (c *availabilityCapture) unknown() {
	c.mu.Lock()
	if c.result == nil {
		c.result = ErrRentalJournal
	}
	c.mu.Unlock()
	c.requestClose()
}

// CollectorState reports only metadata lifecycle, not usable or billable time.
func (c *availabilityCapture) state() string {
	if c == nil {
		return "NOT_STARTED"
	}
	select {
	case <-c.done:
		if c.err() != nil {
			return "STOPPED_UNKNOWN"
		}
		return "STOPPED"
	default:
		return "COLLECTOR_ACTIVE"
	}
}
func (n *NativeRental) AvailabilityCollectorState() string {
	if n == nil {
		return "NOT_STARTED"
	}
	n.mu.Lock()
	c := n.availability
	n.mu.Unlock()
	return c.state()
}
func (n *ComfyRental) AvailabilityCollectorState() string {
	if n == nil {
		return "NOT_STARTED"
	}
	n.mu.Lock()
	c := n.availability
	n.mu.Unlock()
	return c.state()
}
func startAvailability(provider *ProviderRental, owner context.Context, sample func(context.Context) (av.Sample, error)) (*availabilityCapture, error) {
	if provider == nil || provider.node == nil || provider.journal == nil || owner == nil || owner.Err() != nil || sample == nil {
		return nil, ErrRentalJournal
	}
	node := provider.node
	node.nativeMu.Lock()
	if node.closingNative || node.root == nil || node.poisoned || node.availabilityRecoveries[provider.prepared.Details().Session] != nil {
		node.nativeMu.Unlock()
		return nil, ErrRentalJournal
	}
	for old := range node.availabilityCaptures {
		select {
		case <-old.Done():
			delete(node.availabilityCaptures, old)
		default:
			if old.provider.prepared.Details().Session == provider.prepared.Details().Session {
				node.nativeMu.Unlock()
				return nil, ErrRentalJournal
			}
		}
	}
	if len(node.availabilityCaptures) >= execution.MaximumResources {
		node.nativeMu.Unlock()
		return nil, ErrRentalJournal
	}
	key := node.key()
	client, e := devicecontrol.NewClient(node.s.Config.Base, node.s.DeviceID, key)
	clear(key)
	if e != nil {
		node.nativeMu.Unlock()
		return nil, e
	}
	life, cancel := context.WithCancel(owner)
	c := &availabilityCapture{provider: provider, client: client, sample: sample, life: life, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1)}
	if node.availabilityCaptures == nil {
		node.availabilityCaptures = map[*availabilityCapture]bool{}
	}
	// Register the owner BEFORE disk I/O. A slow original journal must never hold
	// nativeMu and prevent the parent from cancelling all native stop watchdogs.
	node.availabilityCaptures[c] = true
	node.nativeMu.Unlock()
	go c.bootstrap()
	return c, nil
}

func (c *availabilityCapture) bootstrap() {
	capture, e := c.provider.journal.beginAvailabilityCapture(c.provider.prepared.Details().Session)
	if e != nil || c.life.Err() != nil {
		c.cancel()
		c.client.Close()
		c.mu.Lock()
		c.result = ErrRentalJournal
		c.mu.Unlock()
		close(c.done)
		return
	}
	c.capture = capture
	c.run()
}
func (c *availabilityCapture) run() {
	uploadDone := make(chan struct{})
	go func() { defer close(uploadDone); c.uploadLoop() }()
	defer func() {
		c.cancel()
		<-uploadDone
		c.client.Close()
		if c.pins != nil {
			c.pins.Close()
		}
		close(c.done)
	}()
	origin := time.Now()
	ticker := time.NewTicker(av.Poll)
	defer ticker.Stop()
	var sampler av.Sampler
	save := func(report *av.Report) error {
		if report == nil {
			return nil
		}
		if c.pins == nil {
			return ErrRentalJournal
		}
		if e := c.provider.journal.appendAvailability(c.capture, c.pins, *report); e != nil {
			return e
		}
		select {
		case c.wake <- struct{}{}:
		default:
		}
		return nil
	}
	defer func() {
		if e := save(sampler.Cut()); e != nil {
			c.mu.Lock()
			if c.result == nil {
				c.result = e
			}
			c.mu.Unlock()
		}
	}()
	for {
		select {
		case <-c.life.Done():
			return
		case <-ticker.C:
		}
		// This stamp is taken after the actual original ledger/backend observations.
		ctx, end := context.WithTimeout(c.life, 2*time.Second)
		sample, e := c.sample(ctx)
		end()
		if c.life.Err() != nil {
			return
		}
		if e != nil {
			if e = save(sampler.Cut()); e != nil {
				c.mu.Lock()
				c.result = e
				c.mu.Unlock()
				return
			}
			continue
		}
		control, e := c.provider.controlSnapshot()
		if e != nil {
			if e = save(sampler.Cut()); e != nil {
				c.mu.Lock()
				c.result = e
				c.mu.Unlock()
				return
			}
			continue
		}
		if c.pins == nil {
			pins, cloneErr := control.verifier.Clone()
			if cloneErr != nil {
				if e = save(sampler.Cut()); e != nil {
					c.mu.Lock()
					c.result = e
					c.mu.Unlock()
					return
				}
				continue
			}
			c.pins = pins
		}
		stamp := time.Now()
		sample.At = stamp.UTC().Truncate(time.Microsecond)
		sample.ElapsedUS = stamp.Sub(origin).Microseconds()
		report, e := sampler.Push(sample)
		if se := save(report); se != nil {
			c.mu.Lock()
			c.result = se
			c.mu.Unlock()
			return
		}
		if e == av.ErrClock {
			c.mu.Lock()
			c.result = e
			c.mu.Unlock()
			return
		}
	}
}
func (c *availabilityCapture) uploadLoop() {
	for {
		select {
		case <-c.life.Done():
			return
		case <-c.wake:
		}
		for i := 0; i < MaximumPendingAvailability; i++ {
			item, ok, e := c.provider.journal.oldestAvailability(c.provider.prepared.Details().Session)
			if e != nil {
				c.unknown()
				return
			}
			if !ok {
				break
			}
			ctx, end := context.WithTimeout(c.life, 15*time.Second)
			receipt, e := c.client.SendAvailability(ctx, item.Body, item.Key)
			end()
			if e != nil {
				clear(item.Body)
				c.unknown()
				return
			}
			e = c.provider.journal.ackAvailability(item, receipt)
			clear(item.Body)
			clear(receipt)
			if e != nil {
				c.unknown()
				return
			}
		}
	}
}
func sampleAvailability(ctx context.Context, p *ProviderRental, alive func() bool) (av.Sample, error) {
	var result av.Sample
	if p == nil || ctx == nil || alive == nil || !alive() {
		return result, ErrRentalJournal
	}
	control, e := p.controlSnapshot()
	if e != nil || !control.available() {
		return result, ErrRentalJournal
	}
	state, e := p.ledger.RentalCurrent(ctx, p.hold)
	if e != nil || state.Phase != "ACTIVE" || !state.Authorized || state.Control.Decision != "ALLOW" || state.ManifestHash != p.prepared.Digest() || state.ApprovalHash != p.prepared.ApprovalDigest() || !p.prepared.BindsGrant(state.Expected) || !control.grant.Allows("INVOKE", time.Now()) || control.verifier.VerifyControlRecord(state.Control) != nil {
		return result, ErrRentalJournal
	}
	if e = control.window.Check(state.Expected, time.Now()); e != nil || !alive() || ctx.Err() != nil {
		return result, ErrRentalJournal
	}
	return av.Sample{Scope: cleanupPlan(p.prepared), Local: p.hold.LocalGeneration(), PhysicalHash: p.prepared.Approval().PhysicalHash, ApprovalHash: p.prepared.ApprovalDigest(), Control: state.Control, Until: state.Deadline}, nil
}
func (n *NativeRental) availabilitySample(ctx context.Context) (av.Sample, error) {
	alive := func() bool {
		n.mu.Lock()
		p, backend, watch, closed := n.provider, n.backend, n.runtime, n.closing
		n.mu.Unlock()
		return p != nil && !closed && backend != nil && watch != nil && watch.AvailabilityLive() && backend.AvailabilityAlive()
	}
	return sampleAvailability(ctx, n.provider, alive)
}
func (n *ComfyRental) availabilitySample(ctx context.Context) (av.Sample, error) {
	alive := func() bool {
		n.mu.Lock()
		p, process, watch, closed, authorized := n.provider, n.process, n.runtime, n.closing, n.authorized
		n.mu.Unlock()
		return p != nil && !closed && authorized && process != nil && watch != nil && watch.AvailabilityLive() && process.AvailabilityAlive()
	}
	return sampleAvailability(ctx, n.provider, alive)
}

// Recovery uploads a single already signed saved candidate. It never samples,
// starts a runtime, rebuilds a capture, restores an ALLOW or fills a time gap.
// availabilityRecovery is registered before any original journal I/O. Parent
// shutdown cancels the network but retains its root/key until all I/O joins.
type availabilityRecovery struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (r *availabilityRecovery) requestClose() {
	if r != nil {
		r.cancel()
	}
}
func (r *availabilityRecovery) Done() <-chan struct{} { return r.done }
func (r *availabilityRecovery) Close(ctx context.Context) error {
	if r == nil || ctx == nil {
		return ErrRentalJournal
	}
	r.requestClose()
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ErrRentalJournal
	}
}
func (s *Store) RecoverRentalAvailability(ctx context.Context, pins *rentalaccess.Verifier, session string) (bool, error) {
	if s == nil || ctx == nil || ctx.Err() != nil || pins == nil || !ids.Valid(session) {
		return false, ErrRentalJournal
	}
	s.nativeMu.Lock()
	if s.closingNative || s.root == nil || s.poisoned || s.availabilityRecoveries[session] != nil || len(s.availabilityRecoveries) >= 4 {
		s.nativeMu.Unlock()
		return false, ErrRentalJournal
	}
	for capture := range s.availabilityCaptures {
		if capture.provider.prepared.Details().Session == session {
			select {
			case <-capture.Done():
			default:
				s.nativeMu.Unlock()
				return false, ErrRentalJournal
			}
		}
	}
	life, cancel := context.WithTimeout(ctx, 35*time.Second)
	recovery := &availabilityRecovery{cancel: cancel, done: make(chan struct{})}
	if s.availabilityRecoveries == nil {
		s.availabilityRecoveries = map[string]*availabilityRecovery{}
	}
	s.availabilityRecoveries[session] = recovery
	s.nativeMu.Unlock()
	defer func() {
		cancel()
		s.nativeMu.Lock()
		delete(s.availabilityRecoveries, session)
		close(recovery.done)
		s.nativeMu.Unlock()
	}()
	j, e := s.OpenRentalJournal()
	if e != nil {
		return false, e
	}
	call, finish, e := j.beginCleanup(life, session)
	if e != nil {
		return false, e
	}
	defer finish()
	life = call
	item, ok, e := j.oldestAvailability(session)
	if e != nil || !ok {
		return false, e
	}
	defer clear(item.Body)
	r, e := av.Decode(item.Body)
	key := s.key()
	defer clear(key)
	if e != nil || r.Verify(key.Public().(ed25519.PublicKey), pins) != nil {
		return false, ErrRentalJournal
	}
	client, e := devicecontrol.NewClient(s.s.Config.Base, s.s.DeviceID, key)
	if e != nil {
		return false, e
	}
	defer client.Close()
	receipt, e := client.SendAvailability(life, item.Body, item.Key)
	if e != nil {
		return false, e
	}
	defer clear(receipt)
	if e = j.ackAvailability(item, receipt); e != nil {
		return false, e
	}
	return true, nil
}
