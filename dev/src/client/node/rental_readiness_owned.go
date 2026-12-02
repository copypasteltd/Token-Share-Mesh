package node

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net"

	"p11.local/compute/client/protocol/rentalaccess"
)

// ServePreparationTLS attaches the metadata probe to this already prepared
// original runtime. The explicit caller supplies the approved literal private
// listener/certificate; nothing is bound or installed automatically. Runtime
// stop or node shutdown cancels/closes/joins it before releasing identity keys.
func (n *NativeRental) ServePreparationTLS(ctx context.Context, pins *rentalaccess.Verifier, listener *net.TCPListener, certificate tls.Certificate) error {
	if n == nil {
		return ErrRentalJournal
	}
	n.mu.Lock()
	provider, life, closing := n.provider, n.life, n.closing
	n.mu.Unlock()
	if closing {
		return ErrRentalJournal
	}
	return serveOwnedPreparation(ctx, provider, life, pins, listener, certificate)
}
func (n *ComfyRental) ServePreparationTLS(ctx context.Context, pins *rentalaccess.Verifier, listener *net.TCPListener, certificate tls.Certificate) error {
	if n == nil {
		return ErrRentalJournal
	}
	n.mu.Lock()
	provider, life, closing := n.provider, n.life, n.closing
	n.mu.Unlock()
	if closing {
		return ErrRentalJournal
	}
	return serveOwnedPreparation(ctx, provider, life, pins, listener, certificate)
}
func serveOwnedPreparation(ctx context.Context, provider *ProviderRental, ownerLife context.Context, pins *rentalaccess.Verifier, listener *net.TCPListener, certificate tls.Certificate) error {
	if ctx == nil || ownerLife == nil || ownerLife.Err() != nil || provider == nil || provider.node == nil || pins == nil || listener == nil || len(certificate.Certificate) != 1 {
		return ErrRentalJournal
	}
	defer listener.Close()
	scope := rentalaccess.PreparationReadyScope(provider.prepared, provider.prepared.Details().Seller)
	if e := provider.node.withPreparedRental(ctx, scope, func(rentalaccess.ReadyReply) error { return nil }); e != nil {
		return e
	}
	sum := sha256.Sum256(certificate.Certificate[0])
	probe, e := provider.node.OpenPreparationProbe(pins, hex.EncodeToString(sum[:]))
	if e != nil {
		return e
	}
	probe.original = &scope // immutable before Serve registers any accepted request
	stop := context.AfterFunc(ownerLife, probe.requestClose)
	defer stop()
	defer probe.Close(context.Background())
	return probe.ServeTLS(ctx, listener, certificate)
}

// ReportReady sends only the original approved observation's control intent.
// Unknown recovery belongs to Store.ReportRentalReady and its AEAD journal;
// re-opening a node does not reconstruct this process or a preparation gate.
func (n *NativeRental) ReportReady(ctx context.Context, pins *rentalaccess.Verifier, observation string) (rentalaccess.SessionView, error) {
	if n == nil {
		return rentalaccess.SessionView{}, ErrRentalJournal
	}
	n.mu.Lock()
	provider, life, closing := n.provider, n.life, n.closing
	n.mu.Unlock()
	if closing {
		return rentalaccess.SessionView{}, ErrRentalJournal
	}
	return reportOwnedReady(ctx, provider, life, pins, observation)
}
func (n *ComfyRental) ReportReady(ctx context.Context, pins *rentalaccess.Verifier, observation string) (rentalaccess.SessionView, error) {
	if n == nil {
		return rentalaccess.SessionView{}, ErrRentalJournal
	}
	n.mu.Lock()
	provider, life, closing := n.provider, n.life, n.closing
	n.mu.Unlock()
	if closing {
		return rentalaccess.SessionView{}, ErrRentalJournal
	}
	return reportOwnedReady(ctx, provider, life, pins, observation)
}
func reportOwnedReady(ctx context.Context, provider *ProviderRental, ownerLife context.Context, pins *rentalaccess.Verifier, observation string) (rentalaccess.SessionView, error) {
	if ctx == nil || ownerLife == nil || ownerLife.Err() != nil || provider == nil || provider.node == nil {
		return rentalaccess.SessionView{}, ErrRentalJournal
	}
	life, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ownerLife, cancel)
	defer stop()
	return provider.node.ReportRentalReady(life, pins, provider.prepared.Details().Session, observation)
}
