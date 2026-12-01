package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"p11.local/compute/client/blindbuyer"
	"p11.local/compute/client/node"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

type buyerRuntime struct {
	Profile string                 `json:"profile_id"`
	Local   blindbuyer.LocalConfig `json:"local"`
	Auth    blindbuyer.Auth        `json:"account_authorization"`
}

func manageBuyer(ctx context.Context, action string, args []string, input io.Reader, output, diagnostic io.Writer) int {
	switch action {
	case "buyer-cache-init", "buyer-cache-status", "buyer-cache-retire", "buyer-cache-clean":
		return manageBuyerCache(ctx, action, args, input, output, diagnostic)
	}
	reject := func() int {
		fmt.Fprintln(diagnostic, "original private buyer operation unavailable; retain original key, body, journal and ciphertext")
		return 2
	}
	if action == "buyer-new-key" {
		if len(args) != 0 {
			return reject()
		}
		secret := make([]byte, 32)
		if _, e := rand.Read(secret); e != nil {
			return reject()
		}
		defer clear(secret)
		token := "p11b." + base64.RawURLEncoding.EncodeToString(secret)
		if json.NewEncoder(output).Encode(map[string]string{"profile_id": "P11_LOCAL_BUYER_CREDENTIAL_1", "credential": token, "local_credential_sha256": cipherwire.Hash([]byte(token))}) != nil {
			return 1
		}
		return 0
	}
	if action != "buyer-init" && action != "buyer-status" && action != "buyer-run" && action != "buyer-resume-receipt" && action != "buyer-recover-issuance" && action != "buyer-recover-read" {
		return reject()
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("state", "", "explicit private absolute node directory")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *path == "" {
		return reject()
	}
	var config blindbuyer.Config
	var run buyerRuntime
	var resume struct {
		ID   string          `json:"command_id"`
		Auth blindbuyer.Auth `json:"account_authorization"`
	}
	var readRecovery struct {
		Request blindbuyer.ReadRecoveryRequest `json:"original_recovery_request"`
		Auth    blindbuyer.Auth                `json:"account_authorization"`
	}
	if action != "buyer-status" {
		raw, e := io.ReadAll(io.LimitReader(input, 131073))
		if e != nil || len(raw) > 131072 {
			clear(raw)
			return reject()
		}
		defer clear(raw)
		switch action {
		case "buyer-init":
			if strictjson.Decode(raw, &config, 131072) != nil || config.Validate() != nil {
				return reject()
			}
		case "buyer-run":
			if strictjson.Decode(raw, &run, 16384) != nil || run.Profile != "P11_E2E_BUYER_RUNTIME_1" || run.Local.Validate() != nil {
				return reject()
			}
		case "buyer-resume-receipt", "buyer-recover-issuance":
			if strictjson.Decode(raw, &resume, 8192) != nil || !ids.Valid(resume.ID) {
				return reject()
			}
		case "buyer-recover-read":
			if strictjson.Decode(raw, &readRecovery, 16384) != nil || readRecovery.Request.Validate() != nil {
				return reject()
			}
		}
	}
	s, e := node.Open(ctx, *path)
	if e != nil {
		return reject()
	}
	defer s.Close()
	var owner *blindbuyer.Store
	if action == "buyer-init" {
		owner, e = s.InitBlindBuyer(config)
	} else {
		owner, e = s.OpenBlindBuyer()
	}
	if e != nil {
		return reject()
	}
	if action == "buyer-run" || action == "buyer-resume-receipt" || action == "buyer-recover-issuance" || action == "buyer-recover-read" {
		auth := run.Auth
		if action == "buyer-resume-receipt" || action == "buyer-recover-issuance" {
			auth = resume.Auth
		}
		if action == "buyer-recover-read" {
			auth = readRecovery.Auth
		}
		remote, e := blindbuyer.NewAccountClient(owner.ControlBase(), auth)
		if e != nil {
			return reject()
		}
		defer remote.Close()
		if action == "buyer-run" {
			e = blindbuyer.RunLocal(ctx, owner, remote, run.Local)
		} else if action == "buyer-recover-read" {
			e = owner.RecoverRead(ctx, readRecovery.Request, remote)
		} else if action == "buyer-recover-issuance" {
			e = owner.RecoverIssuance(ctx, resume.ID, remote)
		} else {
			e = owner.ResumeReceipt(ctx, resume.ID, remote)
		}
		if e != nil {
			return reject()
		}
		if action == "buyer-recover-issuance" || action == "buyer-recover-read" {
			status, statusErr := owner.Snapshot()
			if statusErr != nil {
				return reject()
			}
			if json.NewEncoder(output).Encode(status) != nil {
				return 1
			}
		}
		return 0
	}
	status, e := owner.Snapshot()
	if e != nil {
		return reject()
	}
	if json.NewEncoder(output).Encode(status) != nil {
		return 1
	}
	return 0
}
