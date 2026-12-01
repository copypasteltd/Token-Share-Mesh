package node

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"p11.local/compute/client/segmentedcache"
)

const segmentedCacheFile = "buyer-segments.enc"

type segmentJournal struct{ node *Store }

func (j segmentJournal) Read() ([]byte, error) {
	s := j.node
	if s.root == nil || s.poisoned || s.checkFile(segmentedCacheFile, true) != nil {
		return nil, segmentedcache.ErrState
	}
	directory, e := s.root.Open(".")
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	defer directory.Close()
	names, e := directory.Readdirnames(8193)
	if e != nil && !errors.Is(e, io.EOF) || len(names) > 8192 {
		return nil, segmentedcache.ErrState
	}
	for _, name := range names {
		if strings.HasPrefix(name, "segment-next-") {
			return nil, segmentedcache.ErrState
		}
	}
	if _, e = s.root.Lstat(segmentedCacheFile); errors.Is(e, os.ErrNotExist) {
		return nil, os.ErrNotExist
	} else if e != nil {
		return nil, segmentedcache.ErrState
	}
	return s.read(segmentedCacheFile, segmentedcache.MaximumJournalBytes)
}
func (j segmentJournal) Commit(raw []byte) error {
	s := j.node
	if s.root == nil || s.poisoned || len(raw) < 28 || len(raw) > segmentedcache.MaximumJournalBytes {
		return segmentedcache.ErrState
	}
	id, e := randomHex(16)
	if e != nil {
		return segmentedcache.ErrState
	}
	name := "segment-next-" + id
	if s.writeNew(name, raw) != nil {
		return segmentedcache.ErrState
	}
	if s.checkFile(segmentedCacheFile, true) != nil || replaceFile(s.path, s.root, name, segmentedCacheFile) != nil || syncDirectory(s.path) != nil {
		return segmentedcache.ErrState
	}
	return nil
}

type segmentFiles struct{ node *Store }

func (b segmentFiles) Create(name string) (segmentedcache.File, error) {
	s := b.node
	if !segmentedcache.FileNameValid(name) || s.root == nil {
		return nil, segmentedcache.ErrState
	}
	f, e := createPrivateFile(s, name)
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	if s.checkFile(name, false) != nil || syncDirectory(s.path) != nil {
		f.Close()
		return nil, segmentedcache.ErrState
	}
	return f, nil
}
func (b segmentFiles) Open(name string) (segmentedcache.File, error) {
	s := b.node
	if !segmentedcache.FileNameValid(name) || s.root == nil {
		return nil, segmentedcache.ErrState
	}
	before, e := s.root.Lstat(name)
	if errors.Is(e, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if e != nil || s.checkFile(name, false) != nil {
		return nil, segmentedcache.ErrState
	}
	f, e := s.root.Open(name)
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	after, e := f.Stat()
	if e != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) {
		f.Close()
		return nil, segmentedcache.ErrState
	}
	return f, nil
}
func (b segmentFiles) Remove(name string) error {
	s := b.node
	if !segmentedcache.FileNameValid(name) || s.root == nil {
		return segmentedcache.ErrState
	}
	if _, e := s.root.Lstat(name); errors.Is(e, os.ErrNotExist) {
		return os.ErrNotExist
	} else if e != nil {
		return segmentedcache.ErrState
	}
	if s.checkFile(name, false) != nil || s.root.Remove(name) != nil || syncDirectory(s.path) != nil {
		return segmentedcache.ErrState
	}
	return nil
}
func (b segmentFiles) Names() ([]string, error) {
	s := b.node
	if s.root == nil {
		return nil, segmentedcache.ErrState
	}
	directory, e := s.root.Open(".")
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	defer directory.Close()
	names := []string{}
	scanned := 0
	for {
		batch, re := directory.ReadDir(64)
		scanned += len(batch)
		if scanned > 8192 {
			return nil, segmentedcache.ErrState
		}
		for _, v := range batch {
			if strings.HasPrefix(v.Name(), "segment-next-") {
				return nil, segmentedcache.ErrState
			}
			if !strings.HasPrefix(v.Name(), "segment-object-") {
				continue
			}
			if v.IsDir() || !segmentedcache.FileNameValid(v.Name()) || s.checkFile(v.Name(), false) != nil {
				return nil, segmentedcache.ErrState
			}
			names = append(names, v.Name())
			if len(names) > segmentedcache.MaximumHistory {
				return nil, segmentedcache.ErrState
			}
		}
		if re == io.EOF {
			break
		}
		if re != nil {
			return nil, segmentedcache.ErrState
		}
	}
	return names, nil
}
func (s *Store) segmentBinding() string {
	return hostDigest([]byte(segmentedcache.Profile + "\x00" + s.s.Installation + "\x00" + s.s.CryptoID + "\x00" + s.s.CipherID + "\x00" + s.s.BuyerID + "\x00" + s.s.SegmentID))
}
func (s *Store) InitBuyerSegments(policy segmentedcache.Policy) (*segmentedcache.Store, error) {
	if policy.Validate() != nil {
		return nil, segmentedcache.ErrScope
	}
	if _, _, e := s.cipherOwners(); e != nil {
		return nil, e
	}
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	if !s.canOpenEndpointKeys() || s.s.BuyerID == "" || s.s.SegmentID != "" || s.buyerSegments != nil || s.blindBuyer != nil || s.s.Pending != nil || s.host != nil || len(s.nativeRentals)+len(s.comfyRentals) != 0 {
		return nil, segmentedcache.ErrState
	}
	// An anchor alone is insufficient: authenticate the original buyer journal
	// before adding a cache root. This temporary metadata owner never starts a
	// listener/model and is joined before the new anchor can be saved.
	buyer, e := s.openBlindBuyerLocked(nil)
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	buyer.Close()
	s.blindBuyer = nil
	if _, e := (segmentJournal{s}).Read(); !errors.Is(e, os.ErrNotExist) {
		return nil, segmentedcache.ErrState
	}
	names, e := (segmentFiles{s}).Names()
	if e != nil || len(names) != 0 {
		return nil, segmentedcache.ErrState
	}
	id, e := randomHex(32)
	if e != nil {
		return nil, segmentedcache.ErrState
	}
	s.s.SegmentID = id
	if s.save() != nil {
		return nil, segmentedcache.ErrState
	}
	return s.openBuyerSegmentsLocked(&policy)
}
func (s *Store) OpenBuyerSegments() (*segmentedcache.Store, error) {
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	if !s.canOpenEndpointKeys() || s.s.BuyerID == "" || s.s.SegmentID == "" {
		return nil, segmentedcache.ErrState
	}
	if s.buyerSegments != nil {
		return s.buyerSegments, nil
	}
	return s.openBuyerSegmentsLocked(nil)
}
func (s *Store) openBuyerSegmentsLocked(create *segmentedcache.Policy) (*segmentedcache.Store, error) {
	binding := s.segmentBinding()
	m := hmac.New(sha256.New, s.master)
	_, _ = m.Write([]byte("P11_BUYER_SEGMENT_CACHE_ROOT_1\x00" + binding))
	key := m.Sum(nil)
	defer clear(key)
	cache, e := segmentedcache.OpenOwned(segmentJournal{s}, segmentFiles{s}, key, binding, create)
	if e != nil {
		return nil, e
	}
	s.buyerSegments = cache
	return cache, nil
}
func (s *Store) RetireBuyerSegment(ctx context.Context, in segmentedcache.RetireRequest) error {
	cache, e := s.OpenBuyerSegments()
	if e != nil {
		return e
	}
	return cache.Retire(ctx, in)
}
func (s *Store) CleanExpiredBuyerSegment(ctx context.Context) (bool, error) {
	cache, e := s.OpenBuyerSegments()
	if e != nil {
		return false, e
	}
	return cache.RetireExpiredOne(ctx, time.Now().UTC())
}
