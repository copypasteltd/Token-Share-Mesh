package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"p11.local/compute/internal/disputes"
	"p11.local/compute/internal/persistence"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"path/filepath"
	"time"
)

type disputeHostConfig struct {
	Policy disputes.Policy `json:"policy"`
	Active string          `json:"active_copy_key_id,omitempty"`
	Keys   []struct {
		ID   string `json:"key_id"`
		File string `json:"key_file"`
	} `json:"copy_keys"`
}

func boundedDisputeFile(path string, maximum int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("Explicit absolute dispute configuration path required")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maximum {
		return nil, fmt.Errorf("Regular bounded dispute configuration file required")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) || actual.Size() > maximum {
		return nil, fmt.Errorf("Original dispute file identity changed")
	}
	raw, e := io.ReadAll(io.LimitReader(f, maximum+1))
	if e != nil || int64(len(raw)) > maximum {
		clear(raw)
		return nil, fmt.Errorf("Dispute configuration exceeds its bound")
	}
	return raw, nil
}
func configuredDisputes(db *persistence.DB) (*disputes.Service, error) {
	path := os.Getenv("P11_DISPUTE_CONFIG_FILE")
	if path == "" {
		return nil, nil
	}
	raw, e := boundedDisputeFile(path, 65536)
	if e != nil {
		return nil, e
	}
	defer clear(raw)
	var config disputeHostConfig
	if strictjson.Decode(raw, &config, 65536) != nil || config.Policy.Validate() != nil || len(config.Keys) > 3 {
		return nil, fmt.Errorf("Explicit complete dispute policy/key configuration required")
	}
	keys := map[string][]byte{}
	defer func() {
		for _, k := range keys {
			clear(k)
		}
	}()
	for _, item := range config.Keys {
		if !ids.Valid(item.ID) || keys[item.ID] != nil {
			return nil, fmt.Errorf("Unique dispute copy key IDs required")
		}
		value, e := boundedDisputeFile(item.File, 32)
		if e != nil || len(value) != 32 {
			clear(value)
			return nil, fmt.Errorf("Raw 32-byte dispute copy key required")
		}
		keys[item.ID] = value
	}
	return disputes.New(disputes.Config{DB: db, Policy: config.Policy, ActiveCopyKey: config.Active, CopyKeys: keys})
}
func runDisputeRetirement(ctx context.Context, s *disputes.Service) {
	if s == nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 32; i++ {
			bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
			worked, e := s.RetireOne(bounded)
			cancel()
			if e != nil || !worked {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
