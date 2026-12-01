package supervisor

import (
	"context"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/blindexecution"
	"time"
)

// BlindInputAdapter has no plaintext []byte submission API. The separately
// approved manifest and once-consumable privately authenticated input retain
// their E2E identity through native normalization and original inbox admission.
type BlindInputAdapter interface {
	Adapter
	SubmitBlindInput(context.Context, Work, blindexecution.Accepted, *cryptogateway.BlindInput) (Observation, error)
}

func (s *Supervisor) SubmitBlindInput(ctx context.Context, command string, a blindexecution.Accepted, input *cryptogateway.BlindInput) (execution.Hold, error) {
	if input == nil || !a.ValidAt(time.Now()) {
		return execution.Hold{}, ErrAdapter
	}
	return s.submit(ctx, command, a.Verified(), &inputSubmission{blind: input, blindAccepted: a})
}
