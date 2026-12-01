package supervisor

import (
	"context"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/blindexecution"
	"testing"
)

func TestSupervisorBlindOutputRejectsUnverifiedMetadataBeforeLedgerOrBackend(t *testing.T) {
	s := &Supervisor{}
	if _, err := s.BlindOutput(context.Background(), execution.Hold{}, blindexecution.Accepted{}); err == nil {
		t.Fatal("unapproved private output reached backend")
	}
}
func TestSupervisorReceivedBlindInputCannotUseZeroContinuation(t *testing.T) {
	s := &Supervisor{}
	if _, err := s.SubmitReceivedBlindInput(context.Background(), "original_command", blindexecution.Accepted{}, blindexecution.Accepted{}, &cryptogateway.BlindInput{}); err == nil {
		t.Fatal("unreceived or unverified original owner submitted")
	}
}
