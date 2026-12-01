package supervisor

import (
	"context"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"time"
)

// BlindInputAdapter has no plaintext []byte submission API. The separately
// approved manifest and once-consumable privately authenticated input retain
// their E2E identity through native normalization and original inbox admission.
type BlindInputAdapter interface {
	Adapter
	SubmitBlindInput(context.Context, Work, blindexecution.Accepted, *cryptogateway.BlindInput) (Observation, error)
}

// The immutable RECEIVE receipt and the current signed continuation are
// separate identities. Input download may renew the already received owner;
// it must never manufacture another receive/submit opportunity afterward.
func (s *Supervisor) SubmitReceivedBlindInput(ctx context.Context, command string, original, current blindexecution.Accepted, input *cryptogateway.BlindInput) (execution.Hold, error) {
	if input == nil || !current.ValidAt(time.Now()) || original.Manifest().Digest() != current.Manifest().Digest() || !executionlease.SameOwner(original.Verified().Details(), current.Verified().Details()) {
		return execution.Hold{}, ErrAdapter
	}
	status, err := s.store.CommandStatus(ctx, command)
	if err != nil || !status.Found || status.MetadataHash != original.Verified().Digest() || status.CurrentMetadataHash != current.Verified().Digest() || status.Phase != "RECEIVED" {
		return execution.Hold{}, ErrAdapter
	}
	received := original.Verified()
	return s.submit(ctx, command, current.Verified(), &inputSubmission{blind: input, blindAccepted: current, received: &received})
}

func (s *Supervisor) SubmitBlindInput(ctx context.Context, command string, a blindexecution.Accepted, input *cryptogateway.BlindInput) (execution.Hold, error) {
	if input == nil || !a.ValidAt(time.Now()) {
		return execution.Hold{}, ErrAdapter
	}
	return s.submit(ctx, command, a.Verified(), &inputSubmission{blind: input, blindAccepted: a})
}
