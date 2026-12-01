package node

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"p11.local/compute/client/protocol/devicecontrol"
	"strconv"
)

func (h *Host) blindPollHigh(ctx context.Context, tx *sql.Tx, capability string) (uint64, error) {
	var encoded string
	err := tx.QueryRowContext(ctx, `SELECT value FROM metadata WHERE name=?`, "blind_poll/"+capability).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, ErrHost
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return 0, ErrHost
	}
	raw, err := h.unseal("BLIND_POLL\n"+capability, sealed)
	if err != nil {
		return 0, err
	}
	defer clear(raw)
	n, err := strconv.ParseUint(string(raw), 10, 63)
	if err != nil || strconv.FormatUint(n, 10) != string(raw) {
		return 0, ErrHost
	}
	return n, nil
}

// The encrypted high-water mark and the next command commit together. Only
// already terminal empty structured polls may be compacted; real task/lease
// commands, unknown outcomes and their original bodies remain retained.
func (h *Host) beginBlindPoll(ctx context.Context, capability string, version int64) (hostCommand, error) {
	var out hostCommand
	if h.config.Profile != BlindHostProfile {
		return out, ErrHostPolicy
	}
	approved := false
	for _, r := range h.config.BlindRules {
		if r.Approval.Capability == capability {
			approved = true
		}
	}
	if !approved {
		return out, ErrHostPolicy
	}
	err := h.transaction(ctx, func(tx *sql.Tx) error {
		high, err := h.blindPollHigh(ctx, tx, capability)
		if err != nil || high >= 9223372036854775807 {
			return ErrHost
		}
		id, err := devicecontrol.BlindPollKey(capability, high+1)
		if err != nil {
			return ErrHostPolicy
		}
		var remove []string
		count := 0
		if err = h.visitCommands(ctx, tx, func(c hostCommand) error {
			count++
			if c.Claim.Capability != capability {
				return nil
			}
			if seq, compact := devicecontrol.BlindPollSequence(capability, c.ID); compact && seq > high {
				return ErrHost
			}
			if c.Blind != nil && c.Blind.NoOffer {
				if _, compact := devicecontrol.BlindPollSequence(capability, c.ID); compact {
					remove = append(remove, c.ID)
				}
				return nil
			}
			complete := c.Phase == "CLEANED" && c.Blind != nil && c.Blind.Progress != nil && c.Blind.Progress.Applied && c.Blind.Progress.Ack != nil && c.Blind.Progress.Ack.Action == "CLEANED" && (c.Blind.Output == nil || c.Blind.Output.Published)
			if !complete {
				return ErrHostPending
			}
			return nil
		}); err != nil {
			return err
		}
		if count-len(remove) >= MaximumHostCommands {
			return ErrHostPending
		}
		out = hostCommand{ID: id, Claim: devicecontrol.LeaseClaim{Device: h.device, Capability: capability, ClaimKey: id, Version: version}, Phase: "CLAIM_PENDING", Blind: &blindHostState{Profile: BlindHostProfile, Sequence: "0"}}
		if out.Claim.Validate(id) != nil {
			return ErrHostPolicy
		}
		for _, old := range remove {
			if _, err = tx.ExecContext(ctx, `DELETE FROM commands WHERE command_id=?`, old); err != nil {
				return ErrHost
			}
		}
		if err = h.saveCommand(ctx, tx, out, true); err != nil {
			return err
		}
		sealed, err := h.seal("BLIND_POLL\n"+capability, []byte(strconv.FormatUint(high+1, 10)))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO metadata(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value`, "blind_poll/"+capability, base64.StdEncoding.EncodeToString(sealed))
		if err != nil {
			return ErrHost
		}
		return nil
	})
	return out, err
}
