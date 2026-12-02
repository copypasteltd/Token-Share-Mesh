package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"p11.local/compute/client/node"
	"p11.local/compute/shared/ids"
	"path/filepath"
)

// One explicit recovery uploads only the oldest original saved candidate. It
// does not recreate a capture/runtime, compute a fee, or retry another report.
func manageAvailabilityRecovery(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	fail := func() int {
		if diagnostic != nil {
			fmt.Fprintln(diagnostic, "original sampled interval unresolved; preserve encrypted original state")
		}
		return 1
	}
	flags := flag.NewFlagSet("rental-availability-recover", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("state", "", "original node root")
	pinsPath := flags.String("pins", "", "independent original platform pins")
	if ctx == nil || ctx.Err() != nil || input == nil || output == nil || diagnostic == nil || flags.Parse(args) != nil || flags.NArg() != 0 || !filepath.IsAbs(*root) || !filepath.IsAbs(*pinsPath) {
		return fail()
	}
	var in struct {
		Session string `json:"session_id"`
	}
	if decodeCrypto(input, &in) != nil || !ids.Valid(in.Session) {
		return fail()
	}
	pins, e := readinessPins(*pinsPath)
	if e != nil {
		return fail()
	}
	defer pins.Close()
	s, e := node.Open(ctx, *root)
	if e != nil {
		return fail()
	}
	defer s.Close()
	uploaded, e := s.RecoverRentalAvailability(ctx, pins, in.Session)
	if e != nil {
		return fail()
	}
	result := struct {
		Session  string `json:"session_id"`
		Uploaded bool   `json:"original_candidate_uploaded"`
		Billable bool   `json:"billable_confirmed"`
		Released bool   `json:"budget_released"`
	}{Session: in.Session, Uploaded: uploaded}
	if json.NewEncoder(output).Encode(result) != nil {
		return fail()
	}
	return 0
}
