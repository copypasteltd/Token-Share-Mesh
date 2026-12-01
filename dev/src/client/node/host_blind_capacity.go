package node

import (
	"context"
	"p11.local/compute/shared/cipherwire"
	"time"
)

func (h *Host) blindCipherCapacity() (bool, error) {
	store := h.node.cipherCustody
	if store == nil {
		return false, ErrHostPending
	}
	s, err := store.Snapshot()
	if err != nil {
		return false, err
	}
	capacity, err := cipherwire.Counter(s.Policy.Bytes, false, 63)
	if err != nil {
		return false, err
	}
	used, err := cipherwire.Counter(s.Reserved, true, 63)
	if err != nil || used > capacity {
		return false, ErrHost
	}
	return len(s.Objects) < s.Policy.Objects && capacity-used >= uint64(cipherwire.DefaultLimits("OUTPUT").WireBytes), nil
}
func (h *Host) expireBlindCipher(ctx context.Context) error {
	if h.node.cipherCustody == nil {
		return ErrHostPending
	}
	_, err := h.node.cipherCustody.Expire(ctx, time.Now().UTC())
	return err
}
