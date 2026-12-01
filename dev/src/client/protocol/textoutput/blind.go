package textoutput

import (
	"context"
	"p11.local/compute/client/supervisor"
)

// RenderBlind accepts the E2E-only original output capability. Shared JSON/SSE
// encoding extracts private bounded settings; it never constructs a plaintext
// execution manifest, a public listener, a usage proof or buyer acceptance.
func RenderBlind(ctx context.Context, sink Sink, out supervisor.BlindTextOutput, limits Limits) (Receipt, error) {
	if out == nil {
		return Receipt{}, ErrOutput
	}
	d := out.Descriptor()
	m, s := d.Manifest, d.Spec
	if m.Validate() != nil || d.Work.Resource != m.Resource || d.Work.Environment != m.Environment || d.Work.LocalGeneration == "" || string(s.Protocol) != m.Protocol || s.Model != m.PublicModel || s.MaxOutputTokens < 1 || s.MaxOutputTokens > m.OutputLimit {
		_ = out.Close(context.Background())
		return Receipt{}, ErrOutput
	}
	return renderText(ctx, sink, out, formatDescriptor{Spec: formatSpec{Protocol: s.Protocol, Model: s.Model, Stream: s.Stream, MaxOutputTokens: s.MaxOutputTokens}, InputTokenLimit: m.InputLimit, ResultID: d.ResultID, CreatedUnix: d.CreatedUnix, IncludeUsage: s.IncludeUsage}, limits)
}
