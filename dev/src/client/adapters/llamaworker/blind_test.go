package llamaworker

import (
	"context"
	"p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/supervisor"
	"testing"
)

func TestNativeBlindInputRejectsMissingPrivateCapabilityBeforeProcessUse(t *testing.T) {
	a := &Adapter{}
	if _, e := a.SubmitBlindInput(context.Background(), supervisor.Work{}, blindexecution.Accepted{}, &cryptogateway.BlindInput{}); e == nil {
		t.Fatal("unapproved body reached process")
	}
}
