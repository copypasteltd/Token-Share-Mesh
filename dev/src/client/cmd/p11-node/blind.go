package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"p11.local/compute/client/node"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

func manageBlind(ctx context.Context, action string, args []string, input io.Reader, output, diagnostic io.Writer) int {
	reject := func() int {
		fmt.Fprintln(diagnostic, "original E2E provider operation unavailable; retain original state and ciphertext")
		return 2
	}
	if action != "blind-host-init" && action != "blind-host-status" && action != "blind-host-run" && action != "blind-host-resume-output" && action != "blind-host-cleanup-report" {
		return reject()
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("state", "", "explicit private absolute state directory")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *path == "" {
		return reject()
	}
	var config node.HostConfig
	var run node.BlindProviderConfig
	var command struct {
		ID string `json:"command_id"`
	}
	if action != "blind-host-status" {
		raw, err := io.ReadAll(io.LimitReader(input, 131073))
		if err != nil || len(raw) > 131072 {
			clear(raw)
			return reject()
		}
		defer clear(raw)
		switch action {
		case "blind-host-init":
			if strictjson.Decode(raw, &config, 131072) != nil || config.Profile != node.BlindHostProfile {
				return reject()
			}
		case "blind-host-run":
			if strictjson.Decode(raw, &run, 16384) != nil {
				return reject()
			}
			if _, err = run.Normalize(); err != nil {
				return reject()
			}
		default:
			if strictjson.Decode(raw, &command, 4096) != nil || !ids.Valid(command.ID) {
				return reject()
			}
		}
	}
	s, err := node.Open(ctx, *path)
	if err != nil {
		return reject()
	}
	defer s.Close()
	if action == "blind-host-run" {
		if err = s.RunBlindProvider(ctx, run, func(v node.ProviderStatus) { _ = json.NewEncoder(output).Encode(v) }); err != nil {
			return reject()
		}
		return 0
	}
	var host *node.Host
	if action == "blind-host-init" {
		host, err = s.InitHost(ctx, config)
	} else {
		host, err = s.OpenHost(ctx)
	}
	if err != nil {
		return reject()
	}
	var result any
	switch action {
	case "blind-host-resume-output":
		err = host.ResumeBlindOutput(ctx, command.ID)
	case "blind-host-cleanup-report":
		result, err = host.ReportBlind(ctx, command.ID, "CLEANED")
	default:
		status, statusErr := host.Snapshot(ctx)
		err = statusErr
		if err == nil && status.Profile != node.BlindHostProfile {
			err = node.ErrHostPolicy
		}
		result = status
	}
	if err != nil {
		return reject()
	}
	if result == nil {
		result = map[string]string{"profile_id": node.BlindHostProfile, "state": "ORIGINAL_CIPHERTEXT_PUBLISHED", "command_id": command.ID}
	}
	if json.NewEncoder(output).Encode(result) != nil {
		return 1
	}
	return 0
}
