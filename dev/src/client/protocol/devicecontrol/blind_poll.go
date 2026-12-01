package devicecontrol

import (
	"crypto/sha256"
	"encoding/hex"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
)

// Per-capability monotonic poll keys let the platform compact terminal empty
// outcomes without ever making an old key eligible for a later execution.
func BlindPollKey(capability string, sequence uint64) (string, error) {
	if !ids.Valid(capability) || sequence < 1 || sequence > 9223372036854775807 {
		return "", ErrBlindPoll
	}
	h := sha256.Sum256([]byte(capability))
	return "bseq_" + hex.EncodeToString(h[:]) + "_" + strconv.FormatUint(sequence, 10), nil
}

var ErrBlindPoll = &TransportError{Unknown: false}

func BlindPollSequence(capability, key string) (uint64, bool) {
	parts := strings.Split(key, "_")
	if len(parts) != 3 || parts[0] != "bseq" {
		return 0, false
	}
	n, err := strconv.ParseUint(parts[2], 10, 63)
	if err != nil || n == 0 {
		return 0, false
	}
	canonical, err := BlindPollKey(capability, n)
	return n, err == nil && canonical == key
}
