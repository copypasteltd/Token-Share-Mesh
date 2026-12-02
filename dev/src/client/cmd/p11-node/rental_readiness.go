package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"p11.local/compute/client/node"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

// probe-rental-preparation performs exactly one explicit fixed-TLS metadata
// request and writes a new original observation. It never posts approval,
// starts inference, spends funds, or obtains a task Bearer.
func readinessPins(path string) (*rentalaccess.Verifier, error) {
	raw, e := inspectionFile(path, 8192)
	if e != nil {
		return nil, e
	}
	defer clear(raw)
	var config struct {
		Profile string            `json:"profile_id"`
		Issuer  string            `json:"issuer_id"`
		Keys    map[string]string `json:"keys"`
	}
	if strictjson.Decode(raw, &config, 8192) != nil || config.Profile != "P11_RENTAL_VERIFIERS_1" || !ids.Valid(config.Issuer) || len(config.Keys) < 1 || len(config.Keys) > 16 {
		return nil, rentalready.ErrObservation
	}
	pins := map[string]ed25519.PublicKey{}
	for id, text := range config.Keys {
		key, e := rentalready.Public(text)
		if e != nil || !ids.Valid(id) {
			return nil, rentalready.ErrObservation
		}
		pins[id] = key
	}
	return rentalaccess.NewVerifier(pins)
}
func manageRentalReadyReport(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	reject := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "original readiness report unresolved; retain original encrypted journal")
		}
		return 1
	}
	flags := flag.NewFlagSet("rental-ready-report", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	state := flags.String("state", "", "original node private state")
	pinsPath := flags.String("pins", "", "independent original platform pins")
	if ctx == nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 {
		return reject()
	}
	var in struct {
		Session     string `json:"session_id"`
		Observation string `json:"observation_id"`
	}
	if decodeCrypto(input, &in) != nil || !ids.Valid(in.Session) || !ids.Valid(in.Observation) {
		return reject()
	}
	pins, e := readinessPins(*pinsPath)
	if e != nil {
		return reject()
	}
	defer pins.Close()
	s, e := node.Open(ctx, *state)
	if e != nil {
		return reject()
	}
	defer s.Close()
	view, e := s.ReportRentalReady(ctx, pins, in.Session, in.Observation)
	if e != nil || json.NewEncoder(output).Encode(view) != nil {
		return reject()
	}
	return 0
}
func manageReadinessProbe(ctx context.Context, args []string, output, diagnostic io.Writer) int {
	reject := func() int {
		fmt.Fprintln(diagnostic, "original preparation probe refused; preserve existing signed records and inspect original configuration")
		return 1
	}
	flags := flag.NewFlagSet("probe-rental-preparation", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	sourcePath := flags.String("source", "", "independently provisioned public source JSON")
	signerPath := flags.String("signer", "", "original private observer signing key")
	pinsPath := flags.String("pins", "", "independently installed platform public verifier pins")
	challengePath := flags.String("challenge", "", "original platform signed preparation challenge")
	base := flags.String("endpoint", "", "explicit fixed private/loopback TLS endpoint")
	destination := flags.String("output", "", "new original signed observation")
	id := flags.String("observation-id", "", "caller-retained original observation ID")
	confirm := flags.Bool("confirm-endpoint", false, "confirm independently approved endpoint and source")
	if ctx == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || !*confirm || !ids.Valid(*id) || !filepath.IsAbs(*destination) || ctx.Err() != nil {
		return reject()
	}
	for _, original := range []string{*sourcePath, *signerPath, *pinsPath, *challengePath} {
		if strings.EqualFold(filepath.Clean(original), filepath.Clean(*destination)) {
			return reject()
		}
	}
	// Create exclusively before connecting. A crash/failure retains an empty or
	// partial file as explicit interrupted state; it is never overwritten/reprobed.
	file, e := os.OpenFile(*destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return reject()
	}
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
	}()
	sourceRaw, e := inspectionFile(*sourcePath, 4096)
	if e != nil {
		return reject()
	}
	defer clear(sourceRaw)
	var source rentalready.Source
	if strictjson.Decode(sourceRaw, &source, 4096) != nil || source.Validate() != nil {
		return reject()
	}
	signerRaw, e := inspectionFile(*signerPath, 4096)
	if e != nil {
		return reject()
	}
	defer clear(signerRaw)
	var signer struct {
		Profile string `json:"profile_id"`
		Source  string `json:"source_id"`
		KeyID   string `json:"key_id"`
		Private string `json:"private_key"`
	}
	if strictjson.Decode(signerRaw, &signer, 4096) != nil || signer.Profile != "P11_RENTAL_READINESS_SIGNER_1" || signer.Source != source.ID || signer.KeyID != source.KeyID {
		return reject()
	}
	key, e := base64.RawURLEncoding.Strict().DecodeString(signer.Private)
	defer clear(key)
	if e != nil || len(key) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(key) != signer.Private {
		return reject()
	}
	signer.Private = ""
	pinsRaw, e := inspectionFile(*pinsPath, 8192)
	if e != nil {
		return reject()
	}
	defer clear(pinsRaw)
	var public struct {
		Profile string            `json:"profile_id"`
		Issuer  string            `json:"issuer_id"`
		Keys    map[string]string `json:"keys"`
	}
	if strictjson.Decode(pinsRaw, &public, 8192) != nil || public.Profile != "P11_RENTAL_VERIFIERS_1" || !ids.Valid(public.Issuer) || len(public.Keys) < 1 || len(public.Keys) > 16 {
		return reject()
	}
	keys := map[string]ed25519.PublicKey{}
	for id, text := range public.Keys {
		k, e := rentalready.Public(text)
		if e != nil || !ids.Valid(id) {
			return reject()
		}
		keys[id] = k
	}
	verifier, e := rentalaccess.NewVerifier(keys)
	if e != nil {
		return reject()
	}
	defer verifier.Close()
	challengeRaw, e := inspectionFile(*challengePath, rentalaccess.MaximumReadyBytes)
	if e != nil {
		return reject()
	}
	defer clear(challengeRaw)
	challenge, e := rentalaccess.DecodeReadyChallenge(challengeRaw)
	if e != nil {
		return reject()
	}
	bundle, e := rentalready.Probe(ctx, rentalready.Target{Base: *base, CertificateHash: source.CertificateHash}, source, key, verifier, challenge, *id)
	if e != nil {
		return reject()
	}
	wire, e := json.Marshal(bundle)
	if e != nil || len(wire) > rentalready.MaximumBundleBytes || ctx.Err() != nil {
		return reject()
	}
	n, e := file.Write(wire)
	syncErr := file.Sync()
	closeErr := file.Close()
	closed = true
	if e != nil || n != len(wire) || syncErr != nil || closeErr != nil {
		return reject()
	}
	if json.NewEncoder(output).Encode(map[string]any{"observation_id": *id, "challenge_id": challenge.ID, "bundle_digest": rentalready.Digest(wire), "meaning": "CONNECTION_OBSERVATION_ONLY_NOT_START_HOURS_OR_FUNDS", "submitted": false}) != nil {
		return reject()
	}
	return 0
}
