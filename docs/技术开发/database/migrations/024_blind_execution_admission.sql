-- SOURCE_ONLY / UNAPPLIED. Independent E2E admission, never plaintext T1.
-- 001--023 and registered native DDL/source are immutable.
SET search_path=p11,public;
ALTER TABLE p11.execution_leases ADD COLUMN blind_admission_id p11.entity_id;

CREATE TABLE p11.blind_execution_leases (
 id p11.entity_id PRIMARY KEY REFERENCES p11.execution_leases(id) DEFERRABLE INITIALLY DEFERRED,
 profile text NOT NULL CHECK(profile='P11_E2E_TEXT_ADMISSION_1'),
 call_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_calls(id),
 issuer_key_id p11.entity_id NOT NULL,
 manifest_raw bytea NOT NULL CHECK(octet_length(manifest_raw) BETWEEN 1024 AND 32768),
 manifest_hash p11.sha256_hex NOT NULL CHECK(manifest_hash=encode(sha256(convert_to('P11/E2E/EXECUTION/MANIFEST','UTF8')||decode('00','hex')||manifest_raw),'hex')),
 input_object_id p11.entity_id NOT NULL REFERENCES p11.blind_objects(id),
 input_manifest_hash p11.sha256_hex NOT NULL,
 original_payload jsonb NOT NULL CHECK(jsonb_typeof(original_payload)='object'),
 local_generation numeric(20,0) CHECK(local_generation BETWEEN 1 AND 18446744073709551615),
 claim_device_id p11.entity_id REFERENCES p11.devices(id),
 claim_key_hash p11.sha256_hex,
 claim_body_hash p11.sha256_hex,
 claim_device_version bigint,
 claimed_at timestamptz,
 created_at timestamptz NOT NULL,
 UNIQUE(claim_device_id,claim_key_hash),
 CHECK((claim_device_id IS NULL AND claim_key_hash IS NULL AND claim_body_hash IS NULL AND claim_device_version IS NULL AND claimed_at IS NULL) OR
       (claim_device_id IS NOT NULL AND claim_key_hash IS NOT NULL AND claim_body_hash IS NOT NULL AND claim_device_version>0 AND claimed_at IS NOT NULL))
);
ALTER TABLE p11.execution_leases ADD CONSTRAINT blind_execution_admission_fk FOREIGN KEY(blind_admission_id) REFERENCES p11.blind_execution_leases(id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE p11.execution_leases ADD CONSTRAINT blind_execution_shape CHECK(blind_admission_id IS NULL OR (blind_admission_id=id AND admission_profile='UNBOUND_LEASE' AND issuer_key_id IS NULL AND execution_manifest IS NULL));

CREATE TABLE p11.blind_execution_reports (
 id p11.entity_id PRIMARY KEY,
 lease_id p11.entity_id NOT NULL REFERENCES p11.blind_execution_leases(id),
 sequence bigint NOT NULL CHECK(sequence>0),
 request_hash p11.sha256_hex NOT NULL,
 request_raw bytea NOT NULL CHECK(octet_length(request_raw) BETWEEN 64 AND 4096 AND request_hash=encode(sha256(request_raw),'hex')),
 safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 64 AND 16384),
 recorded_at timestamptz NOT NULL,
 UNIQUE(lease_id,sequence)
);
CREATE TABLE p11.blind_lease_revisions (
 lease_id p11.entity_id NOT NULL REFERENCES p11.blind_execution_leases(id),
 revision integer NOT NULL CHECK(revision BETWEEN 2 AND 2147483647),
 report_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_execution_reports(id) DEFERRABLE INITIALLY DEFERRED,
 previous_payload jsonb NOT NULL,
 signed_payload jsonb NOT NULL,
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(lease_id,revision),
 CHECK(expires_at>issued_at AND expires_at-issued_at<=interval '45 seconds')
);

CREATE FUNCTION p11.guard_blind_execution() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original E2E execution is retained'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'local_generation'-'claim_device_id'-'claim_key_hash'-'claim_body_hash'-'claim_device_version'-'claimed_at') IS DISTINCT FROM
     (to_jsonb(OLD)-'local_generation'-'claim_device_id'-'claim_key_hash'-'claim_body_hash'-'claim_device_version'-'claimed_at') OR
   (OLD.local_generation IS NOT NULL AND NEW.local_generation IS DISTINCT FROM OLD.local_generation) OR
   (OLD.claimed_at IS NOT NULL AND ROW(NEW.claim_device_id,NEW.claim_key_hash,NEW.claim_body_hash,NEW.claim_device_version,NEW.claimed_at) IS DISTINCT FROM ROW(OLD.claim_device_id,OLD.claim_key_hash,OLD.claim_body_hash,OLD.claim_device_version,OLD.claimed_at)) THEN
   RAISE EXCEPTION 'Original E2E execution/claim/local generation cannot be rebound';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_execution_guard BEFORE UPDATE OR DELETE ON p11.blind_execution_leases FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_execution();

CREATE FUNCTION p11.guard_blind_base_lease() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  IF OLD.blind_admission_id IS NOT NULL THEN RAISE EXCEPTION 'Original E2E lease is retained'; END IF;
  RETURN OLD;
 END IF;
 IF NEW.blind_admission_id IS DISTINCT FROM OLD.blind_admission_id THEN RAISE EXCEPTION 'E2E authority cannot be retrofitted'; END IF;
 IF OLD.blind_admission_id IS NULL THEN RETURN NEW; END IF;
 IF (to_jsonb(NEW)-'state'-'lease_revision'-'issued_at'-'expires_at'-'signed_payload'-'signature'-'last_progress_sequence') IS DISTINCT FROM
    (to_jsonb(OLD)-'state'-'lease_revision'-'issued_at'-'expires_at'-'signed_payload'-'signature'-'last_progress_sequence') OR
   NEW.last_progress_sequence<OLD.last_progress_sequence OR (OLD.state='CLOSED' AND (to_jsonb(NEW)-'last_progress_sequence') IS DISTINCT FROM (to_jsonb(OLD)-'last_progress_sequence')) OR
   (OLD.state IN ('REVOKED','EXPIRED') AND NEW.state NOT IN (OLD.state,'CLOSED')) THEN
  RAISE EXCEPTION 'Original E2E lease identity/terminal state cannot be replaced';
 END IF;
 IF ROW(NEW.lease_revision,NEW.issued_at,NEW.expires_at,NEW.signed_payload,NEW.signature) IS DISTINCT FROM ROW(OLD.lease_revision,OLD.issued_at,OLD.expires_at,OLD.signed_payload,OLD.signature) THEN
  IF OLD.state NOT IN ('ISSUED','ACKED') OR OLD.expires_at<=clock_timestamp() OR NEW.state<>'ACKED' OR NEW.lease_revision<>OLD.lease_revision+1 OR
   NOT EXISTS(SELECT 1 FROM p11.blind_lease_revisions r WHERE r.lease_id=OLD.id AND r.revision=NEW.lease_revision AND r.previous_payload=OLD.signed_payload AND r.signed_payload=NEW.signed_payload AND r.issued_at=NEW.issued_at AND r.expires_at=NEW.expires_at) THEN
   RAISE EXCEPTION 'E2E renewal requires original append-only progress revision';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_base_lease_guard BEFORE UPDATE OR DELETE ON p11.execution_leases FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_base_lease();

CREATE FUNCTION p11.verify_blind_execution() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e p11.blind_execution_leases%ROWTYPE; l p11.execution_leases%ROWTYPE; c p11.blind_calls%ROWTYPE;
 a p11.attempts%ROWTYPE; j p11.jobs%ROWTYPE; ob p11.blind_objects%ROWTYPE; m jsonb; p jsonb;
BEGIN
 IF TG_TABLE_NAME='execution_leases' THEN
  IF NEW.blind_admission_id IS NULL THEN RETURN NULL; END IF;
  SELECT * INTO STRICT e FROM p11.blind_execution_leases WHERE id=NEW.blind_admission_id;
 ELSE SELECT * INTO STRICT e FROM p11.blind_execution_leases WHERE id=NEW.id; END IF;
 SELECT * INTO STRICT l FROM p11.execution_leases WHERE id=e.id;
 SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=e.call_id;
 SELECT * INTO STRICT j FROM p11.jobs WHERE id=c.id;
 SELECT * INTO STRICT a FROM p11.attempts WHERE id=c.attempt_id;
 SELECT * INTO STRICT ob FROM p11.blind_objects WHERE id=e.input_object_id;
 m:=convert_from(e.manifest_raw,'UTF8')::jsonb;p:=l.signed_payload;
 IF l.blind_admission_id IS DISTINCT FROM e.id OR l.admission_profile<>'UNBOUND_LEASE' OR l.execution_manifest_hash<>e.manifest_hash OR
  ROW(l.job_id,l.attempt_id,l.resource_id,l.resource_lock_generation,l.fencing_token) IS DISTINCT FROM ROW(c.id,a.id,a.resource_id,a.resource_lock_generation,a.fencing_token) OR
  ob.call_id<>c.id OR ob.purpose<>'INPUT' OR e.input_manifest_hash<>ob.manifest_hash OR l.hard_deadline<>c.deadline OR
  m->>'profile_id' IS DISTINCT FROM 'P11_E2E_TEXT_MANIFEST_1' OR m->>'call_id' IS DISTINCT FROM c.id::text OR
  m->>'execution_manifest_ref' IS DISTINCT FROM l.execution_manifest_ref::text OR m->>'attempt_id' IS DISTINCT FROM a.id::text OR
  m->>'order_id' IS DISTINCT FROM c.order_id::text OR m->>'buyer_id' IS DISTINCT FROM c.buyer_id::text OR m->>'seller_id' IS DISTINCT FROM c.seller_id::text OR
  m->>'device_id' IS DISTINCT FROM c.device_id::text OR m->>'resource_id' IS DISTINCT FROM c.resource_id::text OR m->>'capability_id' IS DISTINCT FROM c.capability_id::text OR
  m->>'resource_lock_generation' IS DISTINCT FROM a.resource_lock_generation::text OR m->>'fencing_token' IS DISTINCT FROM a.fencing_token::text OR
  m->>'contract_hash' IS DISTINCT FROM c.contract_hash::text OR m#>>'{original_input,original_manifest_hash}' IS DISTINCT FROM e.input_manifest_hash::text OR
  p->>'lease_id' IS DISTINCT FROM l.id::text OR p->>'execution_manifest_hash' IS DISTINCT FROM e.manifest_hash::text OR
  p->>'envelope_ref' IS DISTINCT FROM ob.id::text OR coalesce(jsonb_array_length(p->'input_asset_refs'),0)<>0 OR
  p->>'signature_profile_id' IS DISTINCT FROM 'P11_EXECUTION_LEASE_ED25519_1' OR p->>'signature' IS DISTINCT FROM l.signature OR
  (p->>'lease_revision')::bigint IS DISTINCT FROM l.lease_revision::bigint OR
  (p->>'expires_at')::timestamptz IS DISTINCT FROM l.expires_at OR l.expires_at-l.issued_at>interval '45 seconds' THEN
  RAISE EXCEPTION 'Original E2E lease, manifest, cipher input and physical generation must bind atomically';
 END IF;
 IF l.lease_revision=1 AND l.signed_payload IS DISTINCT FROM e.original_payload THEN RAISE EXCEPTION 'Original E2E payload is retained'; END IF;
 IF l.last_progress_sequence>0 AND NOT EXISTS(SELECT 1 FROM p11.blind_execution_reports r WHERE r.lease_id=l.id AND r.sequence=l.last_progress_sequence) THEN
  RAISE EXCEPTION 'E2E progress sequence requires its original append-only report';
 END IF;
 IF l.state='CLOSED' AND NOT EXISTS(SELECT 1 FROM p11.blind_execution_reports r WHERE r.lease_id=l.id AND r.sequence=l.last_progress_sequence AND (convert_from(r.safe_response,'UTF8')::jsonb)->>'action'='CLEANED') THEN
  RAISE EXCEPTION 'Closed E2E execution requires original complete cleanup acknowledgement';
 END IF;
 RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER blind_execution_atomic AFTER INSERT OR UPDATE ON p11.blind_execution_leases DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_execution();
CREATE CONSTRAINT TRIGGER blind_execution_base_atomic AFTER INSERT OR UPDATE ON p11.execution_leases DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_execution();

CREATE FUNCTION p11.guard_blind_report_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Original E2E progress and revision history is append only'; END;
$$;
CREATE TRIGGER blind_report_history_guard BEFORE UPDATE OR DELETE ON p11.blind_execution_reports FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_report_history();
CREATE TRIGGER blind_revision_history_guard BEFORE UPDATE OR DELETE ON p11.blind_lease_revisions FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_report_history();

CREATE FUNCTION p11.verify_blind_report_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e p11.blind_execution_leases%ROWTYPE; l p11.execution_leases%ROWTYPE; a p11.attempts%ROWTYPE; r p11.resource_locks%ROWTYPE; q jsonb; s jsonb;
BEGIN
 SELECT * INTO STRICT e FROM p11.blind_execution_leases WHERE id=NEW.lease_id;
 SELECT * INTO STRICT l FROM p11.execution_leases WHERE id=e.id;
 SELECT * INTO STRICT a FROM p11.attempts WHERE id=l.attempt_id;
 SELECT * INTO STRICT r FROM p11.resource_locks WHERE resource_id=l.resource_id;
 q:=convert_from(NEW.request_raw,'UTF8')::jsonb;s:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF e.claimed_at IS NULL OR l.last_progress_sequence<NEW.sequence OR NEW.sequence>16384 OR
  q->>'lease_id' IS DISTINCT FROM l.id::text OR q->>'sequence' IS DISTINCT FROM NEW.sequence::text OR
  q->>'local_generation' IS DISTINCT FROM e.local_generation::text OR s->>'lease_id' IS DISTINCT FROM l.id::text OR
  s->>'sequence' IS DISTINCT FROM NEW.sequence::text OR s->>'profile_id' IS DISTINCT FROM 'P11_E2E_TEXT_ADMISSION_1' THEN
  RAISE EXCEPTION 'Original E2E report/claim/local generation must bind atomically';
 END IF;
 IF s->>'action'='CONTINUE' THEN
  IF l.state NOT IN ('ISSUED','ACKED') OR s->'lease' IS DISTINCT FROM l.signed_payload OR r.phase<>'ACTIVE' OR
   r.owner_attempt_id IS DISTINCT FROM a.id OR r.owner_session_id IS NOT NULL OR r.lock_generation<>l.resource_lock_generation OR r.expires_at<>l.expires_at THEN
   RAISE EXCEPTION 'E2E continuation must retain original signed lease and live physical owner';
  END IF;
 ELSIF s->>'action'='CLEANED' THEN
  IF q->>'phase'<>'CLEANED' OR q#>>'{cleanup,manifest_hash}' IS DISTINCT FROM e.manifest_hash::text OR
   q#>>'{cleanup,request_id}' IS DISTINCT FROM l.id::text OR q#>>'{cleanup,work_stopped}' IS DISTINCT FROM 'true' OR
   q#>>'{cleanup,tokens_revoked}' IS DISTINCT FROM 'true' OR q#>>'{cleanup,workspace_cleared}' IS DISTINCT FROM 'true' OR
   l.state<>'CLOSED' OR a.state<>'CLEANED' OR a.cleanup_state<>'ACKED' OR r.phase<>'FREE' OR r.owner_attempt_id IS NOT NULL OR r.owner_session_id IS NOT NULL OR r.lock_generation<>l.resource_lock_generation THEN
   RAISE EXCEPTION 'Only original complete cleanup may free the physical generation';
  END IF;
 ELSIF s->>'action'<>'STOP' THEN RAISE EXCEPTION 'Unknown E2E progress action'; END IF;
 RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER blind_report_atomic AFTER INSERT ON p11.blind_execution_reports DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_report_atomic();

CREATE FUNCTION p11.verify_blind_revision_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE l p11.execution_leases%ROWTYPE; p p11.blind_execution_reports%ROWTYPE;
BEGIN
 SELECT * INTO STRICT l FROM p11.execution_leases WHERE id=NEW.lease_id;
 SELECT * INTO STRICT p FROM p11.blind_execution_reports WHERE id=NEW.report_id;
 IF p.lease_id<>l.id OR l.lease_revision<>NEW.revision OR l.signed_payload IS DISTINCT FROM NEW.signed_payload OR
  l.expires_at<>NEW.expires_at OR l.issued_at<>NEW.issued_at OR
  (convert_from(p.safe_response,'UTF8')::jsonb)->'lease' IS DISTINCT FROM NEW.signed_payload OR
  (convert_from(p.request_raw,'UTF8')::jsonb)->>'lease_revision' IS DISTINCT FROM (NEW.revision-1)::text THEN
  RAISE EXCEPTION 'E2E report and original next signed revision must commit together';
 END IF;
 RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER blind_revision_atomic AFTER INSERT ON p11.blind_lease_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_revision_atomic();
