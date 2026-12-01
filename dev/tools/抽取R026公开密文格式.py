"""Source authoring only: preserve the original cipher wire format, no execution."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CLIENT = ROOT / 'dev/src/client/protocol/cipherstream'
SHARED = ROOT / 'dev/src/shared/cipherwire'


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding='utf-8', newline='\n')


def main():
    # One-way source move. Never replace already-authored public source on rerun.
    if (SHARED / 'types.go').exists():
        return
    types = (CLIENT / 'types.go').read_text(encoding='utf-8')
    types = types.replace('package cipherstream', 'package cipherwire', 1)
    types = types.replace('"p11.local/compute/client/crypto-gateway/sodium"', '')
    types = types.replace('sodium.Suite', 'Suite').replace('sodium.HeaderBytes', 'HeaderBytes')
    types = types.replace('sodium.KeyBytes', 'KeyBytes').replace('sodium.SealBytes', 'SealBytes')
    types = types.replace('const Profile =', 'const Suite = "P11_SODIUM_1_0_22_SEAL_SECRETSTREAM_ED25519_JCS_1"\nconst HeaderBytes = 24\nconst KeyBytes = 32\nconst SealBytes = 48\n\nconst Profile =', 1)
    start = types.index('type envelopePayload struct')
    end = types.index('type Limits struct', start)
    types = types[:start] + types[end:]
    types = types.replace('func (h Header) unsigned()', 'func (h Header) Unsigned()')
    types = types.replace('h.unsigned()', 'h.Unsigned()')
    types = types.replace('func signedBytes(', 'func SigningBytes(').replace('signedBytes(', 'SigningBytes(')
    types = types.replace('func contextHash(', 'func ContextHash(')
    types += '\n// Decode64 accepts only the canonical unpadded URL encoding.\nfunc Decode64(v string, n int) ([]byte, error) { return decode64(v, n) }\n'
    write(SHARED / 'types.go', types.replace('// Package cipherstream implements', '// Package cipherwire validates public metadata for'))
    manifest = (CLIENT / 'manifest.go').read_text(encoding='utf-8')
    native_manifest = manifest[manifest.index('func (w *Writer) Manifest('):]
    manifest = manifest[:manifest.index('func (w *Writer) Manifest(')]
    manifest = manifest.replace('package cipherstream', 'package cipherwire', 1).replace('\n\t"encoding/base64"', '').replace('\n\t"encoding/hex"', '')
    manifest = manifest.replace('func (m Manifest) unsigned()', 'func (m Manifest) Unsigned()')
    manifest = manifest.replace('contextHash(', 'ContextHash(').replace('signedBytes(', 'SigningBytes(').replace('m.unsigned()', 'm.Unsigned()')
    write(SHARED / 'manifest.go', manifest)
    reader = (CLIENT / 'reader.go').read_text(encoding='utf-8')
    framing = reader[reader.index('type wireReader struct'):reader.index('type Record struct')]
    framing = framing.replace('wireReader', 'WireReader').replace(') header(', ') ReadHeader(').replace(') frame(', ') ReadFrame(').replace(') eof()', ') RequireEOF()').replace('h.unsigned()', 'h.Unsigned()')
    framing += '\nfunc NewWireReader(in io.Reader, limit int64) *WireReader { return &WireReader{in: in, wire: sha256.New(), limit: limit} }\nfunc (r *WireReader) Bytes() int64 { return r.bytes }\nfunc (r *WireReader) CipherHash() string { return hex.EncodeToString(r.wire.Sum(nil)) }\n'
    write(SHARED / 'frames.go', 'package cipherwire\n\nimport ("crypto/sha256"; "encoding/binary"; "encoding/hex"; "hash"; "io"; "time"; "p11.local/compute/shared/canonicaljson")\n\n' + framing)
    opaque = (CLIENT / 'opaque.go').read_text(encoding='utf-8').replace('package cipherstream', 'package cipherwire', 1)
    opaque = opaque.replace('\n\t"crypto/sha256"', '').replace('r := wireReader{in: in, wire: sha256.New(), limit: int64(n)}', 'r := NewWireReader(in, int64(n))')
    opaque = opaque.replace('r.header(', 'r.ReadHeader(').replace('r.frame(', 'r.ReadFrame(').replace('r.eof()', 'r.RequireEOF()').replace('r.bytes', 'r.Bytes()').replace('hex.EncodeToString(r.wire.Sum(nil))', 'r.CipherHash()')
    write(SHARED / 'opaque.go', opaque)
    # Client aliases retain identity/equality of types and errors. The secret
    # payload, AEAD and private records remain exclusively in the client.
    aliases = '''// Package cipherstream composes private native crypto with public cipherwire.
package cipherstream
import "p11.local/compute/shared/cipherwire"
const (
 Profile = cipherwire.Profile
 SignatureProfile = cipherwire.SignatureProfile
 MaximumHeaderBytes = cipherwire.MaximumHeaderBytes
 MaximumPayloadBytes = cipherwire.MaximumPayloadBytes
 MaximumRecordBody = cipherwire.MaximumRecordBody
 MinimumRecordBody = cipherwire.MinimumRecordBody
 MaximumObjectBytes = cipherwire.MaximumObjectBytes
 domain = "P11/E2E/BINARY_STREAM_1/"
)
var (
 ErrEnvelope = cipherwire.ErrEnvelope
 ErrRecord = cipherwire.ErrRecord
 ErrLimit = cipherwire.ErrLimit
 ErrClosed = cipherwire.ErrClosed
 Hash = cipherwire.Hash
 ValidHash = cipherwire.ValidHash
 Counter = cipherwire.Counter
 CanonicalTime = cipherwire.CanonicalTime
 DefaultLimits = cipherwire.DefaultLimits
 ParseHeader = cipherwire.ParseHeader
 decode64 = cipherwire.Decode64
 signedBytes = cipherwire.SigningBytes
 contextHash = cipherwire.ContextHash
)
type Context = cipherwire.Context
type Header = cipherwire.Header
type Limits = cipherwire.Limits
type Expected = cipherwire.Expected
type Manifest = cipherwire.Manifest
type envelopePayload struct {
 Profile string `json:"profile_id"`
 Key string `json:"stream_key"`
 ContextHash string `json:"context_hash"`
 StreamHeader string `json:"stream_header"`
}
'''
    write(CLIENT / 'types.go', aliases)
    write(CLIENT / 'manifest.go', 'package cipherstream\nimport ("crypto/ed25519"; "encoding/base64"; "encoding/hex"; "time")\n\n' + native_manifest.replace('m.unsigned()', 'm.Unsigned()'))
    write(CLIENT / 'opaque.go', 'package cipherstream\nimport "p11.local/compute/shared/cipherwire"\ntype OpaqueSummary = cipherwire.OpaqueSummary\nvar InspectOpaque = cipherwire.InspectOpaque\n')
    reader = reader[:reader.index('type wireReader struct')] + reader[reader.index('type Record struct'):]
    reader = reader.replace('\n\t"encoding/binary"', '').replace('\n\t"p11.local/compute/shared/canonicaljson"', '\n\t"p11.local/compute/shared/canonicaljson"\n\t"p11.local/compute/shared/cipherwire"')
    reader = reader.replace('wire              wireReader', 'wire              *cipherwire.WireReader')
    reader = reader.replace('wireReader{in: in, wire: sha256.New(), limit: expected.Limits.WireBytes}', 'cipherwire.NewWireReader(in, expected.Limits.WireBytes)')
    reader = reader.replace('r.wire.header(', 'r.wire.ReadHeader(').replace('r.wire.frame(', 'r.wire.ReadFrame(').replace('r.wire.eof()', 'r.wire.RequireEOF()')
    reader = reader.replace('hex.EncodeToString(r.wire.wire.Sum(nil))', 'r.wire.CipherHash()').replace('r.wire.bytes', 'r.wire.Bytes()')
    write(CLIENT / 'reader.go', reader.replace('.Limits.validate(', '.Limits.Validate('))
    writer = (CLIENT / 'writer.go').read_text(encoding='utf-8').replace('h.unsigned()', 'h.Unsigned()').replace('l.validate(', 'l.Validate(')
    write(CLIENT / 'writer.go', writer)
    # Tests using the original package-private helper follow the same public
    # canonical message, without changing expected signature bytes.
    for path in CLIENT.glob('*test.go'):
        text = path.read_text(encoding='utf-8')
        changed = text.replace('h.unsigned()', 'h.Unsigned()').replace('m.unsigned()', 'm.Unsigned()')
        if changed != text:
            write(path, changed)


if __name__ == '__main__':
    main()
