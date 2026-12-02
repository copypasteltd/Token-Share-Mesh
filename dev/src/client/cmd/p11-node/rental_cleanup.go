package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"p11.local/compute/client/node"
	"p11.local/compute/shared/ids"
)

// Explicit metadata-only recovery: no model, payment, evidence auto-approval or
// clearing of a current device owner. Refused/unknown outcomes retain state.
func manageRentalCleanup(ctx context.Context, action string, args []string, input io.Reader, output, diagnostic io.Writer) int {
	reject := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "original rental cleanup unresolved; retain original ledger and signed report")
		}
		return 1
	}
	if action != "rental-cleanup-report" && action != "rental-cleanup-retry-rejected" {
		return reject()
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	state := flags.String("state", "", "original private node state")
	if ctx == nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || *state == "" {
		return reject()
	}
	var in struct {
		Session string `json:"session_id"`
	}
	if decodeCrypto(input, &in) != nil || !ids.Valid(in.Session) {
		return reject()
	}
	s, e := node.Open(ctx, *state)
	if e != nil {
		return reject()
	}
	defer s.Close()
	var value any
	if action == "rental-cleanup-report" {
		value, e = s.ReportRentalCleanup(ctx, in.Session)
	} else {
		value, e = s.RetryRejectedRentalCleanup(ctx, in.Session)
	}
	if e != nil || json.NewEncoder(output).Encode(value) != nil {
		return reject()
	}
	return 0
}
