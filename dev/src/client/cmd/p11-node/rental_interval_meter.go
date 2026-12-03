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

	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/shared/strictjson"
)

// sign-rental-interval is an explicit offline record-signing operation, never a
// device poll, automatic measurement/approval, new key generator or money write.
func manageIntervalMeter(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	refuse := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "independent original interval record refused; preserve original records and signing configuration")
		}
		return 1
	}
	flags := flag.NewFlagSet("sign-rental-interval", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	sourcePath := flags.String("source", "", "independently configured public meter source")
	signerPath := flags.String("signer", "", "original authority private signing key")
	pinsPath := flags.String("pins", "", "independently installed original platform public pins")
	candidatePath := flags.String("candidate", "", "original canonical signed candidate report")
	destination := flags.String("output", "", "new signed independent interval bundle")
	confirmed := flags.Bool("confirm-independent-records", false, "confirm actual independent original record provenance and qualification")
	if ctx == nil || ctx.Err() != nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || !*confirmed || !filepath.IsAbs(*destination) {
		return refuse()
	}
	for _, path := range []string{*sourcePath, *signerPath, *pinsPath, *candidatePath} {
		if !filepath.IsAbs(path) || strings.EqualFold(filepath.Clean(path), filepath.Clean(*destination)) {
			return refuse()
		}
	}
	sourceRaw, e := inspectionFile(*sourcePath, 4096)
	if e != nil {
		return refuse()
	}
	defer clear(sourceRaw)
	var source rentalmeter.Source
	if strictjson.Decode(sourceRaw, &source, 4096) != nil || source.Validate() != nil {
		return refuse()
	}
	signerRaw, e := inspectionFile(*signerPath, 4096)
	if e != nil {
		return refuse()
	}
	defer clear(signerRaw)
	var signer struct {
		Profile string `json:"profile_id"`
		Source  string `json:"source_id"`
		KeyID   string `json:"key_id"`
		Private string `json:"private_key"`
	}
	if strictjson.Decode(signerRaw, &signer, 4096) != nil || signer.Profile != "P11_RENTAL_INTERVAL_METER_SIGNER_1" || signer.Source != source.ID || signer.KeyID != source.KeyID {
		return refuse()
	}
	key, e := base64.RawURLEncoding.Strict().DecodeString(signer.Private)
	defer clear(key)
	if e != nil || len(key) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(key) != signer.Private {
		return refuse()
	}
	signer.Private = ""
	pins, e := readinessPins(*pinsPath)
	if e != nil {
		return refuse()
	}
	defer pins.Close()
	candidateRaw, e := inspectionFile(*candidatePath, av.MaximumBytes)
	if e != nil {
		return refuse()
	}
	defer clear(candidateRaw)
	candidate, e := av.Decode(candidateRaw)
	if e != nil {
		return refuse()
	}
	canonical, _ := json.Marshal(candidate)
	if string(canonical) != string(candidateRaw) {
		return refuse()
	}
	body, e := io.ReadAll(io.LimitReader(input, rentalmeter.MaximumBundleBytes+1))
	if e != nil || len(body) > rentalmeter.MaximumBundleBytes {
		return refuse()
	}
	defer clear(body)
	var in struct {
		ID          string                  `json:"verification_id"`
		Measurement rentalmeter.Measurement `json:"independent_record"`
	}
	if strictjson.Decode(body, &in, rentalmeter.MaximumBundleBytes) != nil {
		return refuse()
	}
	raw, e := json.Marshal(in.Measurement)
	if e != nil || len(raw) > rentalmeter.MaximumBytes {
		return refuse()
	}
	statement := rentalmeter.Statement{ID: in.ID, Scope: candidate.Scope, Interval: candidate.ID, ReportHash: av.Digest(candidateRaw), Record: in.Measurement.ID, RecordHash: av.Digest(raw), Recorded: in.Measurement.Recorded}
	for _, segment := range in.Measurement.Segments {
		statement.Segments = append(statement.Segments, segment.Segment)
	}
	signed, e := rentalmeter.Sign(ed25519.PrivateKey(key), source, candidate, pins, statement)
	if e != nil {
		return refuse()
	}
	bundle := rentalmeter.Bundle{Statement: signed, Measurement: in.Measurement}
	if bundle.Verify(source, candidate) != nil || ctx.Err() != nil {
		return refuse()
	}
	wire, e := json.Marshal(bundle)
	if e != nil || len(wire) > rentalmeter.MaximumBundleBytes {
		return refuse()
	}
	file, e := os.OpenFile(filepath.Clean(*destination), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return refuse()
	}
	written, we := file.Write(wire)
	se := file.Sync()
	ce := file.Close()
	if we != nil || se != nil || ce != nil || written != len(wire) {
		return refuse()
	}
	if json.NewEncoder(output).Encode(map[string]any{"verification_id": signed.ID, "bundle_sha256": av.Digest(wire), "meaning": "INDEPENDENT_RECORD_SIGNATURE_NOT_APPROVAL_OR_FUNDS", "submitted": false}) != nil {
		return refuse()
	}
	return 0
}
