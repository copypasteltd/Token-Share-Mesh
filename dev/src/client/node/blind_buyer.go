package node

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"p11.local/compute/client/blindbuyer"
	"p11.local/compute/client/segmentedcache"
	"strings"
)

const blindBuyerFile = "blind-buyer.enc"

type buyerJournal struct{ node *Store }

func (j buyerJournal) Read() ([]byte, error) {
	s := j.node
	if s.root == nil || s.poisoned || s.checkFile(blindBuyerFile, true) != nil {
		return nil, blindbuyer.ErrState
	}
	directory, e := s.root.Open(".")
	if e != nil {
		return nil, blindbuyer.ErrState
	}
	defer directory.Close()
	names, e := directory.Readdirnames(8193)
	if e != nil && !errors.Is(e, io.EOF) {
		return nil, blindbuyer.ErrState
	}
	if len(names) > 8192 {
		return nil, blindbuyer.ErrState
	}
	for _, name := range names {
		if strings.HasPrefix(name, "buyer-next-") {
			return nil, blindbuyer.ErrState
		}
	}
	if _, e = s.root.Lstat(blindBuyerFile); errors.Is(e, os.ErrNotExist) {
		return nil, os.ErrNotExist
	} else if e != nil {
		return nil, blindbuyer.ErrState
	}
	return s.read(blindBuyerFile, blindbuyer.MaximumJournalBytes)
}
func (j buyerJournal) Commit(raw []byte) error {
	s := j.node
	if s.root == nil || s.poisoned || len(raw) < 28 || len(raw) > blindbuyer.MaximumJournalBytes {
		return blindbuyer.ErrState
	}
	id, e := randomHex(16)
	if e != nil {
		return blindbuyer.ErrState
	}
	name := "buyer-next-" + id
	if s.writeNew(name, raw) != nil {
		return blindbuyer.ErrState
	}
	// An unknown replace/sync outcome retains the original encrypted staging
	// file. A later open refuses to adopt or erase it automatically.
	if s.checkFile(blindBuyerFile, true) != nil || replaceFile(s.path, s.root, name, blindBuyerFile) != nil || syncDirectory(s.path) != nil {
		return blindbuyer.ErrState
	}
	return nil
}
func (s *Store) buyerBinding() string {
	return hostDigest([]byte(blindbuyer.Profile + "\x00" + s.s.Installation + "\x00" + s.s.CryptoID + "\x00" + s.s.CipherID + "\x00" + s.s.BuyerID))
}
func (s *Store) InitBlindBuyer(config blindbuyer.Config) (*blindbuyer.Store, error) {
	if config.Validate() != nil || config.ControlBase != s.s.Config.Base {
		return nil, blindbuyer.ErrScope
	}
	if _, _, e := s.cipherOwners(); e != nil {
		return nil, e
	}
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	if !s.canOpenEndpointKeys() || s.s.BuyerID != "" || s.blindBuyer != nil || s.host != nil || s.s.Pending != nil || len(s.nativeRentals)+len(s.comfyRentals) != 0 {
		return nil, blindbuyer.ErrState
	}
	if _, e := (buyerJournal{s}).Read(); !errors.Is(e, os.ErrNotExist) {
		return nil, blindbuyer.ErrState
	}
	id, e := randomHex(32)
	if e != nil {
		return nil, blindbuyer.ErrState
	}
	s.s.BuyerID = id
	if s.save() != nil {
		return nil, blindbuyer.ErrState
	}
	return s.openBlindBuyerLocked(&config)
}
func (s *Store) OpenBlindBuyer() (*blindbuyer.Store, error) {
	if _, _, e := s.cipherOwners(); e != nil {
		return nil, e
	}
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	if !s.canOpenEndpointKeys() || s.s.BuyerID == "" {
		return nil, blindbuyer.ErrState
	}
	if s.blindBuyer != nil {
		return s.blindBuyer, nil
	}
	return s.openBlindBuyerLocked(nil)
}
func (s *Store) openBlindBuyerLocked(create *blindbuyer.Config) (*blindbuyer.Store, error) {
	var segments *segmentedcache.Store
	if s.s.SegmentID != "" {
		var e error
		if s.buyerSegments == nil {
			segments, e = s.openBuyerSegmentsLocked(nil)
			if e != nil {
				return nil, e
			}
		} else {
			segments = s.buyerSegments
		}
	}
	binding := s.buyerBinding()
	mac := hmac.New(sha256.New, s.master)
	_, _ = mac.Write([]byte("P11_BLIND_BUYER_WRAP_KEY_1\x00" + binding))
	key := mac.Sum(nil)
	defer clear(key)
	owner, e := blindbuyer.OpenOwnedWithSegments(buyerJournal{s}, key, binding, create, s.cryptoKeys, s.cipherCustody, segments)
	if e != nil {
		return nil, e
	}
	if owner.ControlBase() != s.s.Config.Base {
		owner.Close()
		return nil, blindbuyer.ErrScope
	}
	s.blindBuyer = owner
	return owner, nil
}
