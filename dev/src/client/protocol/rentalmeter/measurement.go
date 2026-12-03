package rentalmeter

import (
	"encoding/json"
	"p11.local/compute/client/protocol/executionlease"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

// Measurement contains the independent original metadata records explicitly
// examined by the qualified authority. No task/Bearer/content/key belongs here.
// It is not generated from device candidates by this package. Signatures do not
// independently prove the truth or qualification of these external records.
type MeasurementSegment struct {
	Segment
	Owner          string `json:"owner_outcome"`
	OwnerRecord    string `json:"owner_record_ref"`
	OwnerHash      string `json:"owner_record_sha256"`
	Endpoint       string `json:"endpoint_outcome"`
	EndpointRecord string `json:"endpoint_record_ref"`
	EndpointHash   string `json:"endpoint_record_sha256"`
}
type Measurement struct {
	Profile    string               `json:"profile_id"`
	ID         string               `json:"independent_record_ref"`
	Authority  string               `json:"authority_id"`
	Interval   string               `json:"interval_id"`
	ReportHash string               `json:"report_sha256"`
	Recorded   string               `json:"recorded_at"`
	Segments   []MeasurementSegment `json:"segments"`
}

func (m Measurement) Bind(source Source, s Statement) error {
	if source.Validate() != nil {
		return ErrRecord
	}
	if _, e := s.Message(); e != nil {
		return e
	}
	if m.Profile != MeasurementProfile || m.ID != s.Record || m.Authority != source.Authority || m.Interval != s.Interval || m.ReportHash != s.ReportHash || m.Recorded != s.Recorded || len(m.Segments) != len(s.Segments) {
		return ErrRecord
	}
	seen := map[string]bool{}
	for i, v := range m.Segments {
		if v.Segment != s.Segments[i] || !ids.Valid(v.OwnerRecord) || !ids.Valid(v.EndpointRecord) || v.OwnerRecord == v.EndpointRecord || !executionlease.Hash(v.OwnerHash) || !executionlease.Hash(v.EndpointHash) {
			return ErrRecord
		}
		for _, ref := range []string{v.OwnerRecord, v.EndpointRecord} {
			if seen[ref] {
				return ErrRecord
			}
			seen[ref] = true
		}
		if v.Owner != "ORIGINAL_OWNER_VERIFIED" && v.Owner != "OWNER_MISMATCH" && v.Owner != "UNRESOLVED" {
			return ErrRecord
		}
		if v.Endpoint != "BOUNDED_ENDPOINT_AVAILABLE" && v.Endpoint != "ENDPOINT_UNAVAILABLE" && v.Endpoint != "UNRESOLVED" {
			return ErrRecord
		}
		expected := "UNKNOWN"
		if v.Owner == "OWNER_MISMATCH" || v.Endpoint == "ENDPOINT_UNAVAILABLE" {
			expected = "FAULT"
		} else if v.Owner == "ORIGINAL_OWNER_VERIFIED" && v.Endpoint == "BOUNDED_ENDPOINT_AVAILABLE" {
			expected = "AVAILABLE"
		}
		if v.State != expected {
			return ErrRecord
		}
	}
	raw, e := json.Marshal(m)
	if e != nil || len(raw) > MaximumBytes || av.Digest(raw) != s.RecordHash {
		return ErrRecord
	}
	return nil
}

type Bundle struct {
	Statement   Statement   `json:"statement"`
	Measurement Measurement `json:"independent_record"`
}

func (b Bundle) Verify(source Source, candidate av.Report) error {
	if b.Statement.Verify(source, candidate) != nil || b.Measurement.Bind(source, b.Statement) != nil {
		return ErrRecord
	}
	return nil
}
func DecodeBundle(raw []byte) (Bundle, error) {
	var b Bundle
	if strictjson.Decode(raw, &b, MaximumBundleBytes) != nil {
		return b, ErrRecord
	}
	sraw, _ := json.Marshal(b.Statement)
	s, e := Decode(sraw)
	if e != nil {
		return b, e
	}
	b.Statement = s
	return b, nil
}
