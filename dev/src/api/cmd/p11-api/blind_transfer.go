package main

import (
	"context"
	"p11.local/compute/internal/blindtransfer"
	"time"
)

func runBlindRetirement(ctx context.Context, s *blindtransfer.Service) {
	if s == nil || s.PaymentEnvironment != "SANDBOX" && s.PaymentEnvironment != "PRODUCTION" {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, _ = s.RetireExpired(bounded, 32)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
