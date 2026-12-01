package node

import (
	"context"
	"database/sql"
	"errors"
	"p11.local/compute/client/supervisor"
	"time"
)

const BlindProviderProfile = "P11_E2E_NATIVE_PROVIDER_1"

type BlindProviderConfig struct {
	Profile           string             `json:"profile_id"`
	Installation      NativeInstallation `json:"installation"`
	ClaimMilliseconds int                `json:"claim_interval_milliseconds,omitempty"`
}

func (c BlindProviderConfig) Normalize() (BlindProviderConfig, error) {
	if c.Profile != BlindProviderProfile {
		return c, ErrHostPolicy
	}
	common, err := (NativeProviderConfig{Profile: NativeProviderProfile, Installation: c.Installation, ClaimMilliseconds: c.ClaimMilliseconds}).Normalize()
	if err != nil {
		return c, err
	}
	c.ClaimMilliseconds = common.ClaimMilliseconds
	return c, nil
}
func blindWait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (h *Host) blindProviderCommand(ctx context.Context, capability string, version int64) (hostCommand, error) {
	var selected hostCommand
	err := h.transaction(ctx, func(tx *sql.Tx) error {
		return h.visitCommands(ctx, tx, func(c hostCommand) error {
			if c.Blind == nil {
				return ErrHostPolicy
			}
			if c.Blind.NoOffer {
				return nil
			}
			complete := c.Phase == "CLEANED" && c.Blind.Progress != nil && c.Blind.Progress.Applied && c.Blind.Progress.Ack != nil && c.Blind.Progress.Ack.Action == "CLEANED" && (c.Blind.Output == nil || c.Blind.Output.Published)
			if complete {
				return nil
			}
			if c.Claim.Capability != capability || selected.ID != "" {
				return ErrHostPending
			}
			selected = c
			return nil
		})
	})
	if err != nil || selected.ID != "" {
		return selected, err
	}
	return h.beginBlindPoll(ctx, capability, version)
}
func (h *Host) finishBlindCommand(ctx context.Context, id string) error {
	for ctx.Err() == nil {
		status, err := h.ledger.CommandStatus(ctx, id)
		if err != nil {
			return err
		}
		if !status.Found {
			return ErrHostPending
		}
		if status.Phase == "CLEANED" {
			request, cancel := context.WithTimeout(ctx, 5*time.Second)
			ack, err := h.ReportBlind(request, id, "CLEANED")
			cancel()
			if err == nil && ack.Action == "CLEANED" {
				return nil
			}
			if err != nil && !providerRetry(err) && !errors.Is(err, ErrHostPending) {
				return err
			}
		}
		if err := blindWait(ctx, 100*time.Millisecond); err != nil {
			return ErrHostPending
		}
	}
	return ErrHostPending
}
func (s *NativeSession) executeBlind(ctx context.Context, c hostCommand) (answer error) {
	if c.Phase == "CLEANED" || c.Phase == "SUBMITTING" || c.Phase == "SUBMITTED" {
		// Original source may already be sealed in custody or at the platform.
		// This branch cannot call Prepare/Submit or recreate a producer.
		if c.Blind.Output != nil && !c.Blind.Output.Published {
			if err := s.host.ResumeBlindOutput(ctx, c.ID); err != nil {
				return err
			}
		}
		return s.host.finishBlindCommand(ctx, c.ID)
	}
	p, err := s.PrepareBlind(ctx, c.ID)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := p.Close(closeCtx); err != nil && answer == nil {
			answer = err
		}
		if err := s.host.finishBlindCommand(closeCtx, c.ID); err != nil && answer == nil {
			answer = err
		}
		cancel()
	}()
	for {
		_, err = p.Start(ctx)
		if err == nil {
			break
		}
		current, readErr := s.host.command(ctx, c.ID)
		if readErr != nil {
			return readErr
		}
		if !errors.Is(err, ErrHostPending) || current.Phase != "VERIFIED" {
			return err
		}
		if err = blindWait(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
	// A RUNNING report binds the original local generation before reserving
	// the pre-encryption delivery. A pending earlier ACK is drained first.
	for {
		request, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err = s.host.ReportBlind(request, c.ID, "RUNNING")
		cancel()
		if err != nil && !errors.Is(err, ErrHostPending) && !providerRetry(err) {
			return err
		}
		current, readErr := s.host.command(ctx, c.ID)
		if readErr != nil {
			return readErr
		}
		if current.Blind.Stopped {
			return ErrHostPending
		}
		if current.Blind.Progress != nil && current.Blind.Progress.Applied && current.Blind.Progress.Write.Phase == "RUNNING" && current.Blind.Progress.Ack != nil && current.Blind.Progress.Ack.Action == "CONTINUE" {
			break
		}
		if err = blindWait(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
	return s.SealAndPublishBlind(ctx, p)
}

// Foreground, outbound-only resident E2E provider. The control journal has one
// mutable loop, the native process has one owner, every worker is joined, and
// the source/payload path opens no localhost content listener or VM.
func (s *Store) RunBlindProvider(ctx context.Context, config BlindProviderConfig, report func(ProviderStatus)) (answer error) {
	c, err := config.Normalize()
	if err != nil {
		return err
	}
	if s.s.Pending != nil || s.s.DeviceID == "" {
		return ErrPending
	}
	if err = s.Refresh(ctx); err != nil {
		return err
	}
	if s.s.RemoteState != "ONLINE" {
		return ErrAuthority
	}
	if _, _, err = s.cipherOwners(); err != nil {
		return err
	}
	host, err := s.OpenHost(ctx)
	if err != nil {
		return err
	}
	if host.config.Profile != BlindHostProfile {
		return ErrHostPolicy
	}
	owned, cancel := context.WithCancel(ctx)
	defer cancel()
	native, err := host.OpenBlindNative(owned, c.Installation, supervisor.Options{})
	if err != nil {
		return err
	}
	nativeDone := make(chan error, 1)
	go func() { nativeDone <- native.Run(owned); cancel() }()
	var controlDone chan error
	defer func() {
		cancel()
		if controlDone != nil {
			if err := <-controlDone; err != nil && answer == nil {
				answer = err
			}
		}
		closeCtx, finish := context.WithTimeout(context.Background(), 10*time.Second)
		if err := native.Close(closeCtx); err != nil && answer == nil {
			answer = err
		}
		finish()
		<-native.runDone
		if native.native != nil {
			if err := native.native.Join(context.Background()); err != nil && answer == nil {
				answer = err
			}
		}
		if err := <-nativeDone; err != nil && answer == nil {
			answer = err
		}
		flush, finishFlush := context.WithTimeout(context.Background(), 5*time.Second)
		if err := host.flushBlindCleanup(flush); err != nil && answer == nil {
			answer = err
		}
		finishFlush()
	}()
	select {
	case <-native.Ready():
	case <-owned.Done():
		return ErrHostPending
	}
	controls := make(chan providerControl, 1)
	controlDone = make(chan error, 1)
	go func() {
		err := s.runControl(owned, func(ctx context.Context) error { return s.stepResource(ctx, native.heartbeatState) }, func(v Status, e error) {
			value := providerControl{status: v, healthy: e == nil && v.Pending == "" && v.RemoteState == "ONLINE"}
			select {
			case controls <- value:
			default:
				select {
				case <-controls:
				default:
				}
				select {
				case controls <- value:
				default:
				}
			}
			if v.RemoteState == "DRAINING" || v.RemoteState == "REVOKED" || e != nil && !retryable(e) {
				cancel()
			}
		})
		controlDone <- err
		cancel()
	}()
	var current providerControl
	select {
	case current = <-controls:
	case <-owned.Done():
		return ErrHostPending
	}
	emit := func(phase, id string) {
		if report != nil {
			report(ProviderStatus{Profile: BlindProviderProfile, Phase: phase, Command: id, Device: host.device, Resource: native.resource, Capability: native.capability, Model: current.status.Model, Version: current.status.Version, AdmissionEnabled: current.healthy && phase == "READY"})
		}
	}
	for owned.Err() == nil {
		for {
			select {
			case current = <-controls:
				continue
			default:
			}
			break
		}
		if !current.healthy {
			emit("ADMISSION_PAUSED", "")
			if err = blindWait(owned, time.Duration(c.ClaimMilliseconds)*time.Millisecond); err != nil {
				break
			}
			continue
		}
		maintenance, finishMaintenance := context.WithTimeout(owned, 5*time.Second)
		err = host.expireBlindCipher(maintenance)
		finishMaintenance()
		if err != nil {
			return err
		}
		available, capacityErr := host.blindCipherCapacity()
		if capacityErr != nil {
			return capacityErr
		}
		if !available {
			emit("CIPHERTEXT_CAPACITY_PAUSED", "")
			if err = blindWait(owned, time.Duration(c.ClaimMilliseconds)*time.Millisecond); err != nil {
				break
			}
			continue
		}
		emit("READY", "")
		request, done := context.WithTimeout(owned, 5*time.Second)
		command, err := host.blindProviderCommand(request, native.capability, current.status.Version)
		done()
		if err != nil {
			return err
		}
		emit("ORIGINAL_E2E_COMMAND", command.ID)
		err = native.executeBlind(owned, command)
		if err != nil && !errors.Is(err, ErrHostNoOffer) {
			emit("ORIGINAL_RECOVERY_REQUIRED", command.ID)
			if !providerRetry(err) && !errors.Is(err, ErrHostPending) {
				return err
			}
			currentCommand, readErr := host.command(owned, command.ID)
			if readErr != nil {
				return readErr
			}
			if currentCommand.Phase == "SUBMITTING" || currentCommand.Phase == "SUBMITTED" || currentCommand.Blind.Stopped {
				return ErrHostPending
			}
		}
		if err = blindWait(owned, time.Duration(c.ClaimMilliseconds)*time.Millisecond); err != nil {
			break
		}
	}
	return nil
}

func (h *Host) flushBlindCleanup(ctx context.Context) error {
	var ids []string
	if err := h.transaction(ctx, func(tx *sql.Tx) error {
		return h.visitCommands(ctx, tx, func(c hostCommand) error {
			if c.Blind != nil && len(c.Lease) > 0 && (c.Blind.Progress == nil || c.Blind.Progress.Ack == nil || c.Blind.Progress.Ack.Action != "CLEANED" || !c.Blind.Progress.Applied) {
				ids = append(ids, c.ID)
			}
			return nil
		})
	}); err != nil {
		return err
	}
	for _, id := range ids {
		status, err := h.ledger.CommandStatus(ctx, id)
		if err != nil {
			return err
		}
		if status.Phase != "CLEANED" {
			continue
		}
		if err = h.finishBlindCommand(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
