// Package cipherstream composes private native crypto with public cipherwire.
package cipherstream

import (
	"p11.local/compute/shared/cipherwire"
	"time"
)

const (
	Profile             = cipherwire.Profile
	SignatureProfile    = cipherwire.SignatureProfile
	MaximumHeaderBytes  = cipherwire.MaximumHeaderBytes
	MaximumPayloadBytes = cipherwire.MaximumPayloadBytes
	MaximumRecordBody   = cipherwire.MaximumRecordBody
	MinimumRecordBody   = cipherwire.MinimumRecordBody
	MaximumObjectBytes  = cipherwire.MaximumObjectBytes
	domain              = "P11/E2E/BINARY_STREAM_1/"
)

var (
	ErrEnvelope = cipherwire.ErrEnvelope
	ErrRecord   = cipherwire.ErrRecord
	ErrLimit    = cipherwire.ErrLimit
	ErrClosed   = cipherwire.ErrClosed
)

func Hash(raw []byte) string                                { return cipherwire.Hash(raw) }
func ValidHash(v string) bool                               { return cipherwire.ValidHash(v) }
func Counter(v string, zero bool, bits int) (uint64, error) { return cipherwire.Counter(v, zero, bits) }
func CanonicalTime(v string) (time.Time, error)             { return cipherwire.CanonicalTime(v) }
func DefaultLimits(purpose string) Limits                   { return cipherwire.DefaultLimits(purpose) }
func ParseHeader(raw []byte, expected Expected, now time.Time) (Header, error) {
	return cipherwire.ParseHeader(raw, expected, now)
}
func decode64(v string, n int) ([]byte, error) { return cipherwire.Decode64(v, n) }
func signedBytes(suffix string, value any, limit int) ([]byte, error) {
	return cipherwire.SigningBytes(suffix, value, limit)
}
func contextHash(c Context) string { return cipherwire.ContextHash(c) }

type Context = cipherwire.Context
type Header = cipherwire.Header
type Limits = cipherwire.Limits
type Expected = cipherwire.Expected
type Manifest = cipherwire.Manifest
type envelopePayload struct {
	Profile      string `json:"profile_id"`
	Key          string `json:"stream_key"`
	ContextHash  string `json:"context_hash"`
	StreamHeader string `json:"stream_header"`
}
