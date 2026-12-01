package supervisor

import (
	"context"
	"p11.local/compute/client/execution"
	"p11.local/compute/client/protocol/blindexecution"
	relay "p11.local/compute/gateway/core"
)

// BlindTextSpec is private request-derived protocol metadata, kept only in
// process. It is neither a plaintext admission manifest nor a billing statement.
type BlindTextSpec struct {
	Protocol             relay.Profile
	Model                string
	Stream, IncludeUsage bool
	MaxOutputTokens      int
}
type BlindTextDescriptor struct {
	Work        Work
	Manifest    blindexecution.Manifest
	Spec        BlindTextSpec
	ResultID    string
	CreatedUnix int64
}
type BlindTextOutput interface {
	Descriptor() BlindTextDescriptor
	Started(context.Context) (TextStart, error)
	Read(context.Context) ([]byte, error)
	Result(context.Context) (TextResult, error)
	StopSequence(context.Context, uint32) ([]byte, error)
	Close(context.Context) error
}
type BlindTextOutputProvider interface {
	BlindInputAdapter
	OpenBlindOutput(context.Context, Work, blindexecution.Manifest) (BlindTextOutput, error)
}

func (s *Supervisor) BlindOutput(ctx context.Context, h execution.Hold, a blindexecution.Accepted) (BlindTextOutput, error) {
	m, l := a.Manifest(), a.Verified().Details()
	if l.ID != h.Owner() || l.Resource != h.Resource() || m.Digest() != l.ManifestHash || s.store.BlindResultBinding(ctx, h, m) != nil {
		return nil, ErrAdapter
	}
	p, ok := s.lookup(l.Environment, l.Capability, l.ManifestHash).(BlindTextOutputProvider)
	if !ok {
		return nil, ErrAdapter
	}
	w := Work{RequestID: h.Owner(), Resource: h.Resource(), LocalGeneration: h.LocalGeneration(), Environment: l.Environment}
	out, err := p.OpenBlindOutput(ctx, w, m)
	if err != nil {
		return nil, err
	}
	d := out.Descriptor()
	if d.Work != w || d.Manifest.Digest() != m.Digest() || d.Spec.Model != m.PublicModel || string(d.Spec.Protocol) != m.Protocol || d.Spec.MaxOutputTokens < 1 || d.Spec.MaxOutputTokens > m.OutputLimit {
		_ = out.Close(ctx)
		return nil, ErrAdapter
	}
	return out, nil
}
