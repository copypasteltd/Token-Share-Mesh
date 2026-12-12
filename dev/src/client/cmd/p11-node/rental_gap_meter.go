package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/shared/strictjson"
	"path/filepath"
	"strings"
)

// Offline, caller-supplied independent gap records only. No network, automatic
// observations, key generation, source approval, buyer acceptance or funds.
func manageGapMeter(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	refuse := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "original independent gap-fault record refused; preserve source records and original signing configuration")
		}
		return 1
	}
	flags := flag.NewFlagSet("sign-rental-gap", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	sourcePath := flags.String("source", "", "original public independent gap-qualified meter source")
	signerPath := flags.String("signer", "", "original independent signing configuration")
	contextPath := flags.String("gap-context", "", "exact stopped original gap context")
	destination := flags.String("output", "", "new independent signed gap bundle")
	confirmed := flags.Bool("confirm-independent-records", false, "confirm actual independent external records and qualified gap method")
	if ctx == nil || ctx.Err() != nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || !*confirmed || !filepath.IsAbs(*destination) {
		return refuse()
	}
	for _, path := range []string{*sourcePath, *signerPath, *contextPath} {
		if !filepath.IsAbs(path) || strings.EqualFold(filepath.Clean(path), filepath.Clean(*destination)) {
			return refuse()
		}
	}
	raw, e := inspectionFile(*sourcePath, 4096)
	if e != nil {
		return refuse()
	}
	defer clear(raw)
	var source rentalmeter.Source
	if strictjson.Decode(raw, &source, 4096) != nil || source.Validate() != nil || source.Method != rentalmeter.GapMethod {
		return refuse()
	}
	secret, e := inspectionFile(*signerPath, 4096)
	if e != nil {
		return refuse()
	}
	defer clear(secret)
	var signer struct {
		Profile string `json:"profile_id"`
		Source  string `json:"source_id"`
		KeyID   string `json:"key_id"`
		Private string `json:"private_key"`
	}
	if strictjson.Decode(secret, &signer, 4096) != nil || signer.Profile != "P11_RENTAL_INTERVAL_METER_SIGNER_1" || signer.Source != source.ID || signer.KeyID != source.KeyID {
		return refuse()
	}
	key, e := base64.RawURLEncoding.Strict().DecodeString(signer.Private)
	defer clear(key)
	if e != nil || len(key) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(key) != signer.Private {
		return refuse()
	}
	signer.Private = ""
	contextRaw, e := inspectionFile(*contextPath, 4096)
	if e != nil {
		return refuse()
	}
	defer clear(contextRaw)
	var g rentalmeter.GapContext
	if strictjson.Decode(contextRaw, &g, 4096) != nil || g.Validate() != nil {
		return refuse()
	}
	canonical, _ := json.Marshal(g)
	if !bytes.Equal(canonical, contextRaw) {
		return refuse()
	}
	body, e := io.ReadAll(io.LimitReader(input, rentalmeter.MaximumBundleBytes+1))
	if e != nil || len(body) > rentalmeter.MaximumBundleBytes {
		return refuse()
	}
	defer clear(body)
	var in struct {
		ID     string                `json:"verification_id"`
		Record rentalmeter.GapRecord `json:"independent_record"`
	}
	if strictjson.Decode(body, &in, rentalmeter.MaximumBundleBytes) != nil {
		return refuse()
	}
	recordRaw, e := json.Marshal(in.Record)
	if e != nil || len(recordRaw) > rentalmeter.MaximumBytes {
		return refuse()
	}
	s := rentalmeter.GapStatement{ID: in.ID, Context: g, Record: in.Record.ID, RecordHash: av.Digest(recordRaw), Recorded: in.Record.Recorded}
	for _, segment := range in.Record.Segments {
		s.Segments = append(s.Segments, segment.Segment)
	}
	signed, e := rentalmeter.SignGap(ed25519.PrivateKey(key), source, s)
	if e != nil {
		return refuse()
	}
	bundle := rentalmeter.GapBundle{Statement: signed, Record: in.Record}
	if bundle.Verify(source) != nil || ctx.Err() != nil {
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
	if json.NewEncoder(output).Encode(map[string]any{"verification_id": signed.ID, "bundle_sha256": av.Digest(wire), "meaning": "INDEPENDENT_GAP_FAULT_RECORD_NOT_AVAILABILITY_OR_APPROVAL", "submitted": false}) != nil {
		return refuse()
	}
	return 0
}
