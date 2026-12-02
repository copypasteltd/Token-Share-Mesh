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
	"time"

	"p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/shared/strictjson"
)

type manualInspectionInput struct {
	ID         string                 `json:"inspection_id"`
	Kind       string                 `json:"evidence_type"`
	Scope      rentalinspection.Scope `json:"scope"`
	ObservedAt string                 `json:"observed_at"`
	ValidUntil string                 `json:"valid_until"`
	Checks     []struct {
		Code    string `json:"check_code"`
		Outcome string `json:"outcome"`
		Record  string `json:"physical_record_ref"`
	} `json:"checks"`
}

func inspectionFile(path string, maximum int) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, rentalinspection.ErrInspection
	}
	before, e := os.Lstat(path)
	if e != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > int64(maximum) {
		return nil, rentalinspection.ErrInspection
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, rentalinspection.ErrInspection
	}
	defer f.Close()
	current, e := f.Stat()
	if e != nil || !os.SameFile(before, current) {
		return nil, rentalinspection.ErrInspection
	}
	raw, e := io.ReadAll(io.LimitReader(f, int64(maximum)+1))
	after, se := f.Stat()
	if e != nil || se != nil || len(raw) > maximum || int64(len(raw)) != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		clear(raw)
		return nil, rentalinspection.ErrInspection
	}
	return raw, nil
}

// inspect-cleanup-sign is an explicit offline HUMAN observation recorder, not an
// automatic stop/erase probe. No key creation, network, inference or approval.
func manageInspection(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	reject := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "manual inspection signing refused; retain original record and source key")
		}
		return 1
	}
	flags := flag.NewFlagSet("inspect-cleanup-sign", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	sourcePath := flags.String("source", "", "independently provisioned public source JSON")
	signerPath := flags.String("signer", "", "private original inspection signing-key JSON")
	destination := flags.String("output", "", "new signed inspection JSON, never overwritten")
	confirm := flags.Bool("confirm-manual-observations", false, "confirm you actually performed the declared manual checks")
	if ctx == nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || !*confirm || !filepath.IsAbs(*destination) {
		return reject()
	}
	sourceRaw, e := inspectionFile(*sourcePath, 4096)
	if e != nil {
		return reject()
	}
	defer clear(sourceRaw)
	var source rentalinspection.Source
	if strictjson.Decode(sourceRaw, &source, 4096) != nil || source.Validate() != nil {
		return reject()
	}
	keyRaw, e := inspectionFile(*signerPath, 4096)
	if e != nil {
		return reject()
	}
	defer clear(keyRaw)
	var signer struct {
		Profile string `json:"profile_id"`
		Source  string `json:"source_id"`
		KeyID   string `json:"key_id"`
		Private string `json:"private_key"`
	}
	if strictjson.Decode(keyRaw, &signer, 4096) != nil || signer.Profile != "P11_RENTAL_INSPECTION_SIGNER_1" || signer.Source != source.ID || signer.KeyID != source.KeyID {
		return reject()
	}
	private := signer.Private
	signer.Private = ""
	key, e := base64.RawURLEncoding.Strict().DecodeString(private)
	defer clear(key)
	if e != nil || len(key) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(key) != private {
		return reject()
	}
	private = ""
	raw, e := io.ReadAll(io.LimitReader(input, 16385))
	defer clear(raw)
	var in manualInspectionInput
	if e != nil || strictjson.Decode(raw, &in, 16384) != nil || len(in.Checks) != 2 {
		return reject()
	}
	at, e := rentalinspection.Timestamp(in.ObservedAt)
	until, ue := rentalinspection.Timestamp(in.ValidUntil)
	now := time.Now().UTC()
	if e != nil || ue != nil || at.After(now) || !now.Before(until) || ctx.Err() != nil {
		return reject()
	}
	artifact := rentalinspection.Artifact{Profile: rentalinspection.ArtifactProfile, Method: rentalinspection.Method, Scope: in.Scope, Observer: source.Observer, ObservedAt: in.ObservedAt}
	witnesses := make([]rentalinspection.Witness, 0, 2)
	required := rentalinspection.RequiredChecks(in.Kind)
	if len(required) != 2 {
		return reject()
	}
	for i, c := range in.Checks {
		if c.Code != required[i] {
			return reject()
		}
		w := rentalinspection.Witness{Profile: rentalinspection.WitnessProfile, Scope: in.Scope, Observer: source.Observer, ObservedAt: in.ObservedAt, CheckCode: c.Code, Outcome: c.Outcome, RecordRef: c.Record}
		wire, e := json.Marshal(w)
		if e != nil {
			return reject()
		}
		witnesses = append(witnesses, w)
		artifact.Checks = append(artifact.Checks, rentalinspection.Check{Code: c.Code, Outcome: c.Outcome, WitnessHashes: []string{rentalinspection.Digest(wire)}})
	}
	bundle, e := rentalinspection.Sign(source, key, in.ID, in.Kind, artifact, witnesses, until)
	if e != nil {
		return reject()
	}
	wire, e := json.Marshal(bundle)
	if e != nil || len(wire) > rentalinspection.MaximumBundleBytes || ctx.Err() != nil {
		return reject()
	}
	destinationPath := filepath.Clean(*destination)
	if destinationPath == filepath.Clean(*sourcePath) || destinationPath == filepath.Clean(*signerPath) {
		return reject()
	}
	file, e := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return reject()
	}
	n, e := file.Write(wire)
	syncErr := file.Sync()
	closeErr := file.Close()
	if e != nil || n != len(wire) || syncErr != nil || closeErr != nil {
		return reject()
	}
	if json.NewEncoder(output).Encode(map[string]any{"inspection_id": in.ID, "bundle_digest": rentalinspection.Digest(wire), "method": rentalinspection.Method, "meaning": "MANUAL_RECORD_ONLY_NOT_HARDWARE_ATTESTATION_OR_APPROVAL", "submitted": false}) != nil {
		return reject()
	}
	return 0
}
