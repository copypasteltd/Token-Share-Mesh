package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"p11.local/compute/client/node"
	"p11.local/compute/client/segmentedcache"
	"p11.local/compute/shared/strictjson"
)

// Metadata-only local owner controls. They accept no plaintext, file path,
// content key, account authorization or model-generation request on stdin.
func manageBuyerCache(ctx context.Context, action string, args []string, input io.Reader, output, diagnostic io.Writer) int {
	reject := func() int {
		fmt.Fprintln(diagnostic, "original buyer cache operation unavailable; retain original scope, file and journal")
		return 2
	}
	if action != "buyer-cache-init" && action != "buyer-cache-status" && action != "buyer-cache-retire" && action != "buyer-cache-clean" {
		return reject()
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("state", "", "original absolute private node directory")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *path == "" {
		return reject()
	}
	raw, e := io.ReadAll(io.LimitReader(input, 16385))
	if e != nil || len(raw) > 16384 {
		clear(raw)
		return reject()
	}
	defer clear(raw)
	var policy segmentedcache.Policy
	var retire segmentedcache.RetireRequest
	switch action {
	case "buyer-cache-init":
		if strictjson.Decode(raw, &policy, 16384) != nil || policy.Validate() != nil {
			return reject()
		}
	case "buyer-cache-retire":
		if strictjson.Decode(raw, &retire, 16384) != nil || retire.Validate() != nil {
			return reject()
		}
	default:
		var empty struct{}
		if strictjson.Decode(raw, &empty, 16384) != nil {
			return reject()
		}
	}
	owner, e := node.Open(ctx, *path)
	if e != nil {
		return reject()
	}
	defer owner.Close()
	var cache *segmentedcache.Store
	if action == "buyer-cache-init" {
		cache, e = owner.InitBuyerSegments(policy)
	} else {
		cache, e = owner.OpenBuyerSegments()
	}
	if e != nil {
		return reject()
	}
	if action == "buyer-cache-retire" {
		if e = cache.Retire(ctx, retire); e != nil {
			return reject()
		}
	}
	if action == "buyer-cache-clean" {
		if _, e = owner.CleanExpiredBuyerSegment(ctx); e != nil {
			return reject()
		}
	}
	snapshot, e := cache.Snapshot()
	if e != nil {
		return reject()
	}
	if json.NewEncoder(output).Encode(snapshot) != nil {
		return 1
	}
	return 0
}
