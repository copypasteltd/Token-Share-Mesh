-- R026 RAC / SOURCE_ONLY / UNAPPLIED. Original 001--032 remain immutable.
-- Sampled device claims are NOT independent metering, accepted hours, funds or
-- authority to release a physical owner/budget. Historical legacy rows stay raw.
ALTER TABLE p11.availability_intervals
 ADD COLUMN authority_profile text NOT NULL DEFAULT 'LEGACY_UNVERIFIED'
  CHECK(authority_profile IN('LEGACY_UNVERIFIED','P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1')),
 ADD COLUMN writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE TABLE p11.rental_availability_reports(
 interval_id p11.entity_id PRIMARY KEY REFERENCES p11.availability_intervals(id),
 session_id p11.entity_id NOT NULL REFERENCES p11.rental_authority_contexts(session_id),
 sequence p11.counter NOT NULL CHECK(sequence BETWEEN 1 AND 65536),
 capture_id p11.entity_id NOT NULL,local_generation p11.counter NOT NULL CHECK(local_generation>0),
 report_raw bytea NOT NULL CHECK(octet_length(report_raw) BETWEEN 1 AND 8192),
 report_digest p11.sha256_hex NOT NULL,previous_digest p11.sha256_hex NOT NULL,
 device_public_key text NOT NULL CHECK(device_public_key~'^[A-Za-z0-9_-]{43}$'),
 control_grant_id p11.entity_id NOT NULL,control_sequence p11.counter NOT NULL CHECK(control_sequence>0),
 key_digest p11.sha256_hex NOT NULL,
 safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 4096),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 received_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(control_grant_id,control_sequence) REFERENCES p11.rental_control_history(grant_id,sequence),
 UNIQUE(session_id,sequence),UNIQUE(interval_id,session_id),
 CHECK(report_digest=encode(sha256(report_raw),'hex')),
 CHECK(encode(decode(translate(device_public_key,'-_','+/')||'=','base64'),'base64')=translate(device_public_key,'-_','+/')||'='),
 CHECK(jsonb_typeof(convert_from(report_raw,'UTF8')::jsonb)='object'),
 CHECK(jsonb_typeof(convert_from(safe_response,'UTF8')::jsonb)='object')
);
CREATE INDEX rental_availability_capture ON p11.rental_availability_reports(session_id,capture_id,sequence);
CREATE TRIGGER rental_availability_report_immutable BEFORE UPDATE OR DELETE ON p11.rental_availability_reports
 FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE FUNCTION p11.guard_sampled_availability_interval() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s p11.rental_sessions%ROWTYPE;parent p11.entity_id;
BEGIN
 IF TG_OP<>'INSERT' THEN
  IF OLD.authority_profile='P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1' THEN
   RAISE EXCEPTION 'sampled candidate interval is immutable, append independent verification separately';
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD;END IF;
  IF NEW.id<>OLD.id OR NEW.session_id<>OLD.session_id THEN RAISE EXCEPTION 'legacy availability identity cannot move to another original rental';END IF;
  IF NEW.authority_profile<>OLD.authority_profile THEN RAISE EXCEPTION 'legacy availability cannot be promoted';END IF;
  RETURN NEW;
 END IF;
 SELECT order_id INTO STRICT parent FROM p11.rental_sessions WHERE id=NEW.session_id;
 PERFORM id FROM p11.orders WHERE id=parent FOR UPDATE;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=NEW.session_id FOR UPDATE;
 IF s.authority_profile='P11_RENTAL_SESSION_AUTHORITY_1' AND NEW.authority_profile<>'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1' THEN
  RAISE EXCEPTION 'new original rentals require authenticated candidate archives, never direct confirmed rows';
 END IF;
 IF NEW.authority_profile='LEGACY_UNVERIFIED' THEN RETURN NEW;END IF;
 IF s.authority_profile<>'P11_RENTAL_SESSION_AUTHORITY_1' OR NEW.state<>'CLAIMED'
  OR NEW.sequence NOT BETWEEN 1 AND 65536 OR NEW.resource_lock_generation<>s.resource_lock_generation
  OR s.started_at IS NULL OR s.ends_at IS NULL OR NEW.begins_at<s.started_at OR NEW.ends_at>s.ends_at
  OR s.stopped_at IS NOT NULL AND NEW.ends_at>s.stopped_at
  OR NEW.ends_at>clock_timestamp() OR NEW.ends_at-NEW.begins_at>interval '10 seconds'
  OR NEW.duration_ms<>floor(extract(epoch FROM NEW.ends_at-NEW.begins_at)*1000)::bigint
  OR NEW.local_monotonic_begin<0 OR NEW.local_monotonic_end-NEW.local_monotonic_begin NOT BETWEEN 1000 AND 10000000
  OR NEW.created_at>clock_timestamp() OR NEW.writer_xact<>pg_current_xact_id() THEN
  RAISE EXCEPTION 'bounded original sampled CLAIMED interval required';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER sampled_availability_interval_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.availability_intervals
 FOR EACH ROW EXECUTE FUNCTION p11.guard_sampled_availability_interval();
CREATE FUNCTION p11.guard_rental_availability_report() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE i p11.availability_intervals%ROWTYPE;s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;
 h p11.rental_control_history%ROWTYPE;g p11.rental_access_grants%ROWTYPE;
 previous p11.rental_availability_reports%ROWTYPE;prepared p11.rental_readiness_observations%ROWTYPE;
 r jsonb;v jsonb;control jsonb;expected jsonb;reply jsonb;scope jsonb;old_report jsonb;
 captures bigint;reused boolean;begin_us numeric;end_us numeric;clock_skew numeric;
BEGIN
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id;
 PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=NEW.session_id FOR UPDATE;
 SELECT * INTO STRICT i FROM p11.availability_intervals WHERE id=NEW.interval_id;
 SELECT * INTO STRICT h FROM p11.rental_control_history WHERE grant_id=NEW.control_grant_id AND sequence=NEW.control_sequence;
 SELECT * INTO STRICT g FROM p11.rental_access_grants WHERE id=h.grant_id FOR SHARE;
 r:=convert_from(NEW.report_raw,'UTF8')::jsonb;v:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 control:=r->'original_control';scope:=r->'scope';expected:=p11.rental_ready_scope(s.id,c.seller_id)->'original';
 SELECT * INTO STRICT prepared FROM p11.rental_readiness_observations
  WHERE session_id=s.id AND evidence_type='RENTAL_DEVICE_READY'
  AND connection_evidence_id=s.authority_snapshot#>>'{device_ready,connection_evidence_ref}'
  AND readiness_evidence_id=s.authority_snapshot#>>'{device_ready,readiness_evidence_ref}';
 reply:=convert_from(prepared.bundle_raw,'UTF8')::jsonb->'reply';
 begin_us:=(r->>'local_monotonic_begin_us')::numeric;end_us:=(r->>'local_monotonic_end_us')::numeric;
 clock_skew:=abs(extract(epoch FROM i.ends_at-i.begins_at)*1000000-(end_us-begin_us));
 IF (r->>'signature_profile_id'='P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1'
  AND r->>'sampling_profile_id'='P11_RENTAL_SAMPLED_200MS_CANDIDATE_1'
  AND r->>'interval_id'=NEW.interval_id AND scope=expected
  AND r->>'local_generation'=NEW.local_generation::text AND r->>'capture_id'=NEW.capture_id
  AND r->>'sequence'=NEW.sequence::text AND r->>'previous_report_sha256'=NEW.previous_digest
  AND r->>'physical_digest'=reply->>'physical_digest' AND r->>'local_approval_digest'=reply->>'local_approval_digest'
  AND r->>'local_generation'=reply->>'local_generation'
  AND r->>'physical_digest'~'^[a-f0-9]{64}$' AND r->>'local_approval_digest'~'^[a-f0-9]{64}$'
  AND r->>'signature'~'^[A-Za-z0-9_-]{86}$'
  AND (r->>'starts_at')::timestamptz=i.begins_at AND (r->>'ends_at')::timestamptz=i.ends_at
  AND r->>'local_monotonic_begin_us'~'^(0|[1-9][0-9]{0,18})$'
  AND r->>'local_monotonic_end_us'~'^[1-9][0-9]{0,18}$'
  AND begin_us=i.local_monotonic_begin AND end_us=i.local_monotonic_end AND clock_skew<=2500
  AND (r->>'sample_count')::bigint BETWEEN 2 AND 128
  AND (r->>'maximum_sample_gap_us')::bigint BETWEEN 1 AND 1000000
  AND (r->>'maximum_sample_gap_us')::numeric<=end_us-begin_us
  AND ((r->>'sample_count')::numeric-1)*(r->>'maximum_sample_gap_us')::numeric>=end_us-begin_us
  AND control=convert_from(h.reply_raw,'UTF8')::jsonb AND control->>'decision'='ALLOW'
  AND h.session_id=s.id AND h.device_id=c.device_id AND h.resource_lock_generation=i.resource_lock_generation
  AND h.issued_at<=i.begins_at AND h.expires_at>=i.ends_at AND h.grant_digest=g.digest
  AND g.session_id=s.id AND g.subject_id=c.buyer_id AND g.authority_profile='P11_RENTAL_ACCESS_EDDSA_1'
  AND g.expires_at>=i.ends_at AND (g.revoked_at IS NULL OR g.revoked_at>=i.ends_at)
  AND EXISTS(SELECT 1 FROM p11.rental_session_history sh WHERE sh.session_id=s.id AND sh.version=g.authority_session_version AND convert_from(sh.state_raw,'UTF8')::jsonb->>'state'='ACTIVE' AND convert_from(sh.state_raw,'UTF8')::jsonb->>'hard_deadline_at'=control->>'hard_deadline' AND convert_from(sh.state_raw,'UTF8')::jsonb->>'terms_revision'=control->>'terms_revision' AND convert_from(sh.state_raw,'UTF8')::jsonb->>'terms_hash'=control->>'terms_hash')
  AND NEW.received_at>=i.ends_at AND NEW.received_at<=clock_timestamp() AND NEW.writer_xact=pg_current_xact_id()
  AND i.writer_xact=NEW.writer_xact AND i.session_id=s.id AND i.sequence=NEW.sequence
  AND i.authority_profile='P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1' AND i.state='CLAIMED'
  AND i.evidence_hash=NEW.report_digest AND i.created_at=NEW.received_at
  AND v->>'profile_id'='P11_RENTAL_INTERVAL_CANDIDATE_RECEIPT_1' AND v->>'interval_id'=i.id
  AND v->>'session_id'=s.id AND v->>'sequence'=i.sequence::text AND v->>'report_sha256'=NEW.report_digest
  AND v->>'state'='CLAIMED' AND (v->>'received_at')::timestamptz=NEW.received_at
  AND v->'billable_confirmed'='false'::jsonb AND v->'budget_released'='false'::jsonb
  AND v-ARRAY['profile_id','interval_id','session_id','sequence','report_sha256','state','received_at','billable_confirmed','budget_released']='{}'::jsonb
  AND NEW.device_public_key=(SELECT device_public_key FROM p11.devices WHERE id=c.device_id AND seller_id=c.seller_id AND identity_profile='ED25519_DEVICE_1' AND state NOT IN('REVOKED','RETIRED','QUARANTINED'))
  AND NEW.device_public_key=(SELECT device_public_key FROM p11.rental_readiness_sources WHERE source_digest=prepared.source_digest)
  AND EXISTS(SELECT 1 FROM p11.rental_readiness_actions a WHERE a.observation_id=prepared.id AND a.decision='APPROVED' AND a.created_at<=i.begins_at)
  AND NOT EXISTS(SELECT 1 FROM p11.rental_control_history stop WHERE stop.session_id=s.id AND stop.grant_id=h.grant_id AND stop.sequence>h.sequence AND stop.decision='STOP' AND stop.issued_at<i.ends_at)) IS NOT TRUE THEN
  RAISE EXCEPTION 'original signed sampled candidate, prepared device, archived ALLOW and receipt must match';
 END IF;
 SELECT * INTO previous FROM p11.rental_availability_reports WHERE session_id=s.id ORDER BY sequence DESC LIMIT 1;
 IF NOT FOUND THEN
  IF NEW.sequence<>1 OR NEW.previous_digest<>repeat('0',64) THEN RAISE EXCEPTION 'candidate sequence must start at original one';END IF;
 ELSE
  old_report:=convert_from(previous.report_raw,'UTF8')::jsonb;
  IF previous.sequence>=65536 OR NEW.sequence<>previous.sequence+1 OR NEW.previous_digest<>previous.report_digest
   OR scope<>old_report->'scope' OR r->>'local_generation'<>old_report->>'local_generation'
   OR r->>'physical_digest'<>old_report->>'physical_digest' OR r->>'local_approval_digest'<>old_report->>'local_approval_digest'
   OR i.begins_at<(old_report->>'ends_at')::timestamptz
   OR NEW.capture_id=previous.capture_id AND(begin_us<(old_report->>'local_monotonic_end_us')::numeric OR abs(extract(epoch FROM i.begins_at-(old_report->>'ends_at')::timestamptz)*1000000-(begin_us-(old_report->>'local_monotonic_end_us')::numeric))>2500) THEN
   RAISE EXCEPTION 'original nonoverlapping candidate hash chain required';
  END IF;
 END IF;
 SELECT count(DISTINCT capture_id),coalesce(bool_or(capture_id=NEW.capture_id),false) INTO captures,reused
  FROM p11.rental_availability_reports WHERE session_id=s.id;
 IF (reused AND previous.capture_id IS DISTINCT FROM NEW.capture_id) OR (NOT reused AND captures>=64) THEN
  RAISE EXCEPTION 'candidate capture identity cannot rewind or exceed original capacity';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_availability_report_guard BEFORE INSERT ON p11.rental_availability_reports
 FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_availability_report();
CREATE FUNCTION p11.check_rental_availability_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE interval_ref p11.entity_id;i p11.availability_intervals%ROWTYPE;r p11.rental_availability_reports%ROWTYPE;e p11.outbox_events%ROWTYPE;
BEGIN
 IF TG_TABLE_NAME='availability_intervals' THEN
  IF NEW.authority_profile<>'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1' THEN RETURN NEW;END IF;
  interval_ref:=NEW.id;
 ELSE interval_ref:=NEW.interval_id;END IF;
 SELECT * INTO STRICT i FROM p11.availability_intervals WHERE id=interval_ref;
 SELECT * INTO STRICT r FROM p11.rental_availability_reports WHERE interval_id=interval_ref;
 SELECT * INTO STRICT e FROM p11.outbox_events WHERE id=r.event_id;
 IF NOT EXISTS(SELECT 1 FROM p11.rental_sessions s JOIN p11.rental_authority_contexts c ON c.session_id=s.id
  JOIN p11.devices d ON d.id=c.device_id JOIN p11.rental_access_grants g ON g.id=r.control_grant_id
  WHERE s.id=i.session_id AND s.started_at<=i.begins_at AND s.ends_at>=i.ends_at
  AND(s.stopped_at IS NULL OR s.stopped_at>=i.ends_at) AND(g.revoked_at IS NULL OR g.revoked_at>=i.ends_at)
  AND d.device_public_key=r.device_public_key AND d.identity_profile='ED25519_DEVICE_1' AND d.state NOT IN('REVOKED','RETIRED','QUARANTINED')
  AND EXISTS(SELECT 1 FROM p11.users u WHERE u.id=c.seller_id AND u.state='ACTIVE')
  AND EXISTS(SELECT 1 FROM p11.role_grants gr WHERE gr.user_id=c.seller_id AND gr.role_code='SELLER' AND gr.scope_ref='self' AND gr.revoked_at IS NULL AND(gr.expires_at IS NULL OR gr.expires_at>clock_timestamp()))
  AND NOT EXISTS(SELECT 1 FROM p11.rental_control_history stop WHERE stop.session_id=s.id AND stop.grant_id=g.id AND stop.sequence>r.control_sequence AND stop.decision='STOP' AND stop.issued_at<i.ends_at)) THEN
  RAISE EXCEPTION 'new candidate current identity and frozen lifetime must still match at commit';
 END IF;
 IF i.state<>'CLAIMED' OR i.evidence_hash<>r.report_digest OR i.session_id<>r.session_id OR i.sequence<>r.sequence
  OR i.writer_xact<>pg_current_xact_id() OR r.writer_xact<>pg_current_xact_id()
  OR (e.aggregate_type='RENTAL_AVAILABILITY' AND e.aggregate_id=i.id AND e.aggregate_version=1
   AND e.event_type='RentalAvailabilityClaimed' AND e.schema_version='1.0'
   AND e.safe_payload->>'interval_id'=i.id AND e.safe_payload->>'session_id'=i.session_id
   AND e.safe_payload->>'sequence'=i.sequence::text AND e.safe_payload->>'report_sha256'=r.report_digest
   AND e.safe_payload->>'state'='CLAIMED' AND e.safe_payload->'billable_confirmed'='false'::jsonb
   AND e.safe_payload->'budget_released'='false'::jsonb) IS NOT TRUE THEN
  RAISE EXCEPTION 'sampled candidate interval, immutable report and safe event must commit together';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER sampled_availability_atomic AFTER INSERT ON p11.availability_intervals
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_availability_atomic();
CREATE CONSTRAINT TRIGGER rental_availability_report_atomic AFTER INSERT ON p11.rental_availability_reports
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_availability_atomic();
