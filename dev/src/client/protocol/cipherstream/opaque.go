package cipherstream

import (
	"io"
	"p11.local/compute/shared/cipherwire"
	"time"
)

type OpaqueSummary = cipherwire.OpaqueSummary

func InspectOpaque(in io.Reader, expected Expected, manifest Manifest, now time.Time) (OpaqueSummary, error) {
	return cipherwire.InspectOpaque(in, expected, manifest, now)
}
