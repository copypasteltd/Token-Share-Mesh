package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/strictjson"
)

// A bounded batch reuses one report/grant/archive join. No per-candidate calls
// back into readiness or the general HTTP projection loader are necessary.
type meterHistoryRow struct {
	report, safe, control, grant, state             []byte
	digest, public, verification                    string
	stateHash, grantHash                            string
	sequence, generation, grantVersion              int64
	begin, end, grantExpires                        time.Time
	bundle, measurement, view, source               []byte
	bundleHash, measurementHash, decision, reviewer string
	version                                         int64
	updated                                         time.Time
	eligible                                        bool
}

func (s *Service) meterHistoryBatchTx(ctx context.Context, tx pgx.Tx, r sessionRecord, after int64, at time.Time) ([]meterHistoryRow, error) {
	rows, e := tx.Query(ctx, `SELECT report.report_raw,report.report_digest,report.safe_response,report.device_public_key,report.sequence,i.begins_at,i.ends_at,i.resource_lock_generation,
 control.reply_raw,g.safe_claims,history.state_raw,g.authority_session_version,g.expires_at,history.state_digest,g.digest,
 coalesce(v.id,''),v.bundle_raw,v.measurement_raw,coalesce(a.safe_response,v.safe_response),src.source_raw,coalesce(v.bundle_digest,''),coalesce(v.independent_record_digest,''),coalesce(a.decision,'PENDING'),coalesce(first_review.actor_id,''),coalesce(a.version,1),coalesce(a.created_at,v.submitted_at,report.received_at),
 coalesce(p11.rental_interval_verification_current(v.id,$3),false)
 FROM p11.rental_availability_reports report JOIN p11.availability_intervals i ON i.id=report.interval_id AND i.session_id=report.session_id
 JOIN p11.rental_control_history control ON control.grant_id=report.control_grant_id AND control.sequence=report.control_sequence AND control.session_id=report.session_id AND control.decision='ALLOW'
 JOIN p11.rental_access_grants g ON g.id=control.grant_id AND g.authority_profile='P11_RENTAL_ACCESS_EDDSA_1'
 JOIN p11.rental_session_history history ON history.session_id=report.session_id AND history.version=g.authority_session_version
 LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verifications original WHERE original.interval_id=report.interval_id ORDER BY candidate_revision DESC LIMIT 1)v ON true
 LEFT JOIN p11.rental_interval_meter_sources src ON src.source_digest=v.source_digest
 LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verification_actions action WHERE action.verification_id=v.id ORDER BY version DESC LIMIT 1)a ON true
 LEFT JOIN p11.rental_interval_verification_actions first_review ON first_review.verification_id=v.id AND first_review.version=2
 WHERE report.session_id=$1 AND report.sequence>$2 ORDER BY report.sequence LIMIT 32`, r.Session.ID, after, at)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []meterHistoryRow{}
	for rows.Next() {
		var x meterHistoryRow
		e = rows.Scan(&x.report, &x.digest, &x.safe, &x.public, &x.sequence, &x.begin, &x.end, &x.generation, &x.control, &x.grant, &x.state, &x.grantVersion, &x.grantExpires, &x.stateHash, &x.grantHash, &x.verification, &x.bundle, &x.measurement, &x.view, &x.source, &x.bundleHash, &x.measurementHash, &x.decision, &x.reviewer, &x.version, &x.updated, &x.eligible)
		if e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func decodeMeterVerification(x meterHistoryRow, r av.Report, sources map[string]historySource) (*rm.View, bool, error) {
	if x.verification == "" {
		if len(x.view) > 0 || len(x.bundle) > 0 || len(x.source) > 0 {
			return nil, false, ErrMeter
		}
		return nil, false, nil
	}
	v, e := rm.DecodeView(x.view)
	b, be := rm.DecodeBundle(x.bundle)
	var source rm.Source
	if e != nil || be != nil || strictjson.Decode(x.source, &source, 4096) != nil || source.Validate() != nil {
		return nil, false, ErrMeter
	}
	raw, _ := json.Marshal(b)
	measurement, _ := json.Marshal(b.Measurement)
	canonicalSource, _ := json.Marshal(source)
	if v.ID != x.verification || v.Session != r.Scope.Session || v.Interval != r.ID || v.Candidate != r || v.Source != source || !bytes.Equal(raw, x.bundle) || !bytes.Equal(measurement, x.measurement) || !bytes.Equal(canonicalSource, x.source) || outbox.Digest(raw) != x.bundleHash || outbox.Digest(measurement) != x.measurementHash || v.BundleHash != x.bundleHash || v.State != x.decision || v.Version != x.version || v.ReviewedBy != x.reviewer || !v.Updated.Equal(x.updated) || b.Verify(source, r) != nil {
		return nil, false, ErrMeter
	}
	snapshot, ok := sources[source.Digest()]
	if !ok || snapshot.source != source {
		return nil, false, ErrMeter
	}
	v.SourceCurrent = snapshot.current
	return &v, x.eligible && snapshot.current, nil
}
func checkMeterReportProjection(x meterHistoryRow, r av.Report, after int64) error {
	raw, _ := json.Marshal(r)
	if outbox.Digest(x.state) != x.stateHash || r.Control.GrantDigest != x.grantHash || r.Sequence != strconv.FormatInt(x.sequence, 10) || r.Scope.Generation != strconv.FormatInt(x.generation, 10) || x.sequence != after+1 || outbox.Digest(x.report) != x.digest || !bytes.Equal(raw, x.report) {
		return ErrMeter
	}
	begin, e := time.Parse(time.RFC3339Nano, r.Begins)
	end, ee := time.Parse(time.RFC3339Nano, r.Ends)
	if e != nil || ee != nil || !begin.Equal(x.begin) || !end.Equal(x.end) {
		return ErrMeter
	}
	_, e = av.DecodeReceipt(x.safe, r)
	return e
}
