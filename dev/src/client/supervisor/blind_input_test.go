package supervisor

import (
	"context"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/protocol/blindexecution"
	"testing"
)

func TestSupervisorBlindInputRejectsZeroPublicApprovalBeforeInboxOrBackend(t *testing.T) {
	s := &Supervisor{}
	if _, e := s.SubmitBlindInput(context.Background(), "command_original", blindexecution.Accepted{}, &cryptogateway.BlindInput{}); e == nil {
		t.Fatal("zero private admission reached inbox")
	}
	if _, e := s.SubmitBlindInput(context.Background(), "command_original", blindexecution.Accepted{}, nil); e == nil {
		t.Fatal("no authenticated body reached inbox")
	}
}
