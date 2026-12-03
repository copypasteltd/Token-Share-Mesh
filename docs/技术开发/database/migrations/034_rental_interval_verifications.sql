-- R026 RIV / SOURCE_ONLY / UNAPPLIED. Never rewrite published 001--033.
-- SQL closes original bytes/relationships/current qualifications/atomic events.
-- It cannot prove Ed25519 signatures, physical measurements, buyer acceptance,
-- billable charges, funds, cleanup or permission to reuse an original resource.
CREATE TABLE p11.rental_interval_meter_sources(
 source_digest p11.sha256_hex PRIMARY KEY,source_id p11.entity_id NOT NULL,key_id p11.entity_id NOT NULL,
 authority_id p11.entity_id NOT NULL REFERENCES p11.users(id),reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 approval_evidence_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.evidence(id),approval_digest p11.sha256_hex NOT NULL,
 resource_id p11.entity_id NOT NULL REFERENCES p11.resources(id),source_raw bytea NOT NULL CHECK(octet_length(source_raw) BETWEEN 1 AND 4096),
 approval_raw bytea NOT NULL CHECK(octet_length(approval_raw) BETWEEN 1 AND 4096),valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 application_session_id p11.entity_id NOT NULL REFERENCES p11.rental_authority_contexts(session_id),
 qualification_record_ref p11.entity_id NOT NULL,qualification_record_digest p11.sha256_hex NOT NULL,
 requested_by p11.entity_id NOT NULL REFERENCES p11.users(id),safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 8192),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 requested_at timestamptz NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 public_key text NOT NULL UNIQUE,device_public_key text NOT NULL,kernel_environment_digest p11.sha256_hex NOT NULL,physical_digest p11.sha256_hex NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),UNIQUE(source_id,key_id),
 CHECK(authority_id<>reviewer_id AND requested_by=authority_id AND public_key<>device_public_key),
 CHECK(public_key~'^[A-Za-z0-9_-]{43}$' AND device_public_key~'^[A-Za-z0-9_-]{43}$'),
 CHECK(encode(decode(translate(public_key,'-_','+/')||'=','base64'),'base64')=translate(public_key,'-_','+/')||'='),
 CHECK(encode(decode(translate(device_public_key,'-_','+/')||'=','base64'),'base64')=translate(device_public_key,'-_','+/')||'='),
 CHECK(valid_until>valid_from AND valid_until<=valid_from+interval '366 days'),
 CHECK(source_digest=encode(sha256(source_raw),'hex') AND approval_digest=encode(sha256(approval_raw),'hex'))
);
CREATE TABLE p11.rental_interval_meter_source_reviews(
 source_digest p11.sha256_hex PRIMARY KEY REFERENCES p11.rental_interval_meter_sources(source_digest),
 version p11.counter NOT NULL CHECK(version=2),actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('APPROVED','REJECTED')),reason_code text NOT NULL,qualification_reviewed boolean NOT NULL,
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 8192),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 CHECK((decision='APPROVED' AND qualification_reviewed AND reason_code='INDEPENDENT_METHOD_QUALIFIED') OR
 (decision='REJECTED' AND NOT qualification_reviewed AND reason_code IN('INSUFFICIENT_QUALIFICATION','SOURCE_SCOPE_MISMATCH')))
);
CREATE TABLE p11.rental_interval_meter_source_revocations(
 id p11.entity_id PRIMARY KEY,source_digest p11.sha256_hex NOT NULL UNIQUE REFERENCES p11.rental_interval_meter_sources(source_digest),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),reason_code text NOT NULL CHECK(reason_code IN('SOURCE_KEY_COMPROMISED','MEASUREMENT_QUALIFICATION_WITHDRAWN')),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 4096),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id()
);
CREATE TABLE p11.rental_interval_verifications(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL REFERENCES p11.rental_authority_contexts(session_id),
 interval_id p11.entity_id NOT NULL,candidate_revision p11.counter NOT NULL CHECK(candidate_revision BETWEEN 1 AND 4),
 source_digest p11.sha256_hex NOT NULL REFERENCES p11.rental_interval_meter_sources(source_digest),
 bundle_raw bytea NOT NULL CHECK(octet_length(bundle_raw) BETWEEN 1 AND 24576),bundle_digest p11.sha256_hex NOT NULL,
 measurement_raw bytea NOT NULL CHECK(octet_length(measurement_raw) BETWEEN 1 AND 12288),
 independent_record_ref p11.entity_id NOT NULL,independent_record_digest p11.sha256_hex NOT NULL,
 submitted_by p11.entity_id NOT NULL REFERENCES p11.users(id),safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 49152),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 submitted_at timestamptz NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(interval_id,session_id) REFERENCES p11.rental_availability_reports(interval_id,session_id),
 UNIQUE(interval_id,candidate_revision),UNIQUE(source_digest,independent_record_ref),UNIQUE(id,session_id),
 CHECK(bundle_digest=encode(sha256(bundle_raw),'hex') AND request_digest=bundle_digest),
 CHECK(independent_record_digest=encode(sha256(measurement_raw),'hex'))
);
CREATE INDEX rental_interval_verification_page ON p11.rental_interval_verifications(session_id,id);
CREATE TABLE p11.rental_interval_verification_actions(
 id p11.entity_id PRIMARY KEY,verification_id p11.entity_id NOT NULL REFERENCES p11.rental_interval_verifications(id),
 version p11.counter NOT NULL CHECK(version IN(2,3)),actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL,reason_code text NOT NULL,records_reviewed boolean NOT NULL,bundle_digest p11.sha256_hex NOT NULL,
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 49152),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),UNIQUE(verification_id,version),
 CHECK((version=2 AND decision='APPROVED' AND records_reviewed AND reason_code='INDEPENDENT_INTERVAL_RECORDS_REVIEWED') OR
 (version=2 AND decision='REJECTED' AND NOT records_reviewed AND reason_code IN('INSUFFICIENT_INDEPENDENT_RECORDS','ORIGINAL_SCOPE_MISMATCH','SOURCE_UNAVAILABLE')) OR
 (version=3 AND decision='REVOKED' AND NOT records_reviewed AND reason_code IN('INDEPENDENT_RECORD_WITHDRAWN','MEASUREMENT_INTEGRITY_UNRESOLVED')))
);
CREATE TRIGGER interval_meter_source_immutable BEFORE UPDATE OR DELETE ON p11.rental_interval_meter_sources FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER interval_meter_source_review_immutable BEFORE UPDATE OR DELETE ON p11.rental_interval_meter_source_reviews FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER interval_meter_source_revocation_immutable BEFORE UPDATE OR DELETE ON p11.rental_interval_meter_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER interval_verification_immutable BEFORE UPDATE OR DELETE ON p11.rental_interval_verifications FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER interval_verification_action_immutable BEFORE UPDATE OR DELETE ON p11.rental_interval_verification_actions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_interval_role_current(person p11.entity_id,role_name text,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id WHERE u.id=person AND u.state='ACTIVE' AND g.role_code=role_name AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>at_time))
$$;
CREATE FUNCTION p11.rental_interval_people_current(digest p11.sha256_hex,sid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_sources src JOIN p11.rental_authority_contexts c ON c.session_id=sid
 JOIN p11.resources r ON r.id=c.resource_id AND r.device_id=c.device_id AND r.seller_id=c.seller_id
 JOIN p11.devices d ON d.id=c.device_id AND d.seller_id=c.seller_id
 WHERE src.source_digest=digest AND src.resource_id=c.resource_id AND src.kernel_environment_digest=c.kernel_environment_digest
 AND src.authority_id NOT IN(c.buyer_id,c.seller_id) AND src.reviewer_id NOT IN(c.buyer_id,c.seller_id)
 AND p11.rental_interval_role_current(src.authority_id,'METER_AUTHORITY',at_time) AND p11.rental_interval_role_current(src.reviewer_id,'METER_REVIEWER',at_time)
 AND d.identity_profile='ED25519_DEVICE_1' AND d.device_public_key=src.device_public_key AND d.state NOT IN('REVOKED','RETIRED','QUARANTINED')
 AND NOT EXISTS(SELECT 1 FROM p11.devices x WHERE x.device_public_key=src.public_key))
$$;
CREATE FUNCTION p11.rental_interval_source_approval_current(eid p11.entity_id,sid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_sources src JOIN p11.evidence e ON e.id=src.approval_evidence_id
 JOIN p11.rental_interval_meter_source_reviews review ON review.source_digest=src.source_digest
 WHERE src.approval_evidence_id=eid AND p11.rental_interval_people_current(src.source_digest,sid,at_time)
 AND e.evidence_type='RENTAL_INTERVAL_METER_AUTHORITY_1' AND e.seller_id IS NULL AND e.device_id IS NULL
 AND e.decision='APPROVED' AND e.reviewed_by=src.reviewer_id AND review.decision='APPROVED' AND review.actor_id=src.reviewer_id
 AND e.content_ref='P11_INTERVAL_SOURCE:'||src.source_digest AND e.digest=src.approval_digest
 AND e.scope_snapshot=convert_from(src.approval_raw,'UTF8')::jsonb
 AND e.valid_from=src.valid_from AND e.valid_until=src.valid_until AND src.valid_from<=at_time AND src.valid_until>at_time
 AND NOT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations revoked WHERE revoked.source_digest=src.source_digest))
$$;
CREATE FUNCTION p11.rental_interval_candidate_bounds(iid p11.entity_id) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_availability_reports r JOIN p11.availability_intervals i ON i.id=r.interval_id
 JOIN p11.rental_sessions s ON s.id=r.session_id JOIN p11.rental_access_grants g ON g.id=r.control_grant_id
 WHERE r.interval_id=iid AND i.state='CLAIMED' AND i.authority_profile='P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1'
 AND s.started_at<=i.begins_at AND s.ends_at>=i.ends_at AND(s.stopped_at IS NULL OR s.stopped_at>=i.ends_at)
 AND(g.revoked_at IS NULL OR g.revoked_at>=i.ends_at)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_control_history stop WHERE stop.session_id=s.id AND stop.grant_id=g.id AND stop.sequence>r.control_sequence AND stop.decision='STOP' AND stop.issued_at<i.ends_at))
$$;
CREATE FUNCTION p11.rental_interval_verification_current(vid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_interval_verifications v JOIN p11.rental_interval_meter_sources src ON src.source_digest=v.source_digest
 JOIN LATERAL(SELECT * FROM p11.rental_interval_verification_actions a WHERE a.verification_id=v.id ORDER BY version DESC LIMIT 1) action ON true
 WHERE v.id=vid AND action.version=2 AND action.decision='APPROVED' AND action.actor_id=src.reviewer_id
 AND p11.rental_interval_source_approval_current(src.approval_evidence_id,v.session_id,at_time)
 AND p11.rental_interval_candidate_bounds(v.interval_id)
 AND EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_reviews q JOIN p11.availability_intervals i ON i.id=v.interval_id WHERE q.source_digest=src.source_digest AND q.decision='APPROVED' AND q.created_at<=i.begins_at)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_interval_verifications newer WHERE newer.interval_id=v.interval_id AND newer.candidate_revision>v.candidate_revision))
$$;

-- Source application and its PENDING evidence must be the same original bytes.
CREATE FUNCTION p11.guard_rental_interval_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c p11.rental_authority_contexts%ROWTYPE;e p11.evidence%ROWTYPE;j jsonb;a jsonb;v jsonb;resource p11.entity_id;
BEGIN
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.application_session_id;
 PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;
 PERFORM id FROM p11.rental_sessions WHERE id=c.session_id FOR UPDATE;
 SELECT id INTO STRICT resource FROM p11.resources WHERE id=NEW.resource_id FOR UPDATE;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=NEW.approval_evidence_id;
 j:=convert_from(NEW.source_raw,'UTF8')::jsonb;a:=convert_from(NEW.approval_raw,'UTF8')::jsonb;v:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF (j->>'profile_id'='P11_RENTAL_INTERVAL_METER_SOURCE_1' AND j->>'source_id'=NEW.source_id AND j->>'key_id'=NEW.key_id
 AND j->>'authority_id'=NEW.authority_id AND j->>'reviewer_id'=NEW.reviewer_id AND j->>'approval_evidence_ref'=e.id
 AND j->>'approval_evidence_sha256'=NEW.approval_digest AND j->>'public_key'=NEW.public_key AND j->>'device_public_key'=NEW.device_public_key
 AND j->>'resource_id'=NEW.resource_id AND j->>'physical_digest'=NEW.physical_digest AND j->>'kernel_environment_digest'=NEW.kernel_environment_digest
 AND j->>'measurement_profile_id'='INDEPENDENT_INTERVAL_RECORD_1' AND(j->>'valid_from')::timestamptz=NEW.valid_from AND(j->>'valid_until')::timestamptz=NEW.valid_until
 AND j-ARRAY['approval_evidence_ref','approval_evidence_sha256']=a
 AND j-ARRAY['profile_id','source_id','key_id','authority_id','reviewer_id','approval_evidence_ref','approval_evidence_sha256','public_key','device_public_key','resource_id','physical_digest','kernel_environment_digest','measurement_profile_id','valid_from','valid_until']='{}'::jsonb
 AND NEW.resource_id=c.resource_id AND NEW.kernel_environment_digest=c.kernel_environment_digest
 AND NEW.authority_id NOT IN(c.buyer_id,c.seller_id) AND NEW.reviewer_id NOT IN(c.buyer_id,c.seller_id)
 AND p11.rental_interval_role_current(NEW.authority_id,'METER_AUTHORITY',clock_timestamp()) AND p11.rental_interval_role_current(NEW.reviewer_id,'METER_REVIEWER',clock_timestamp())
 AND NEW.device_public_key=(SELECT d.device_public_key FROM p11.devices d WHERE d.id=c.device_id AND d.seller_id=c.seller_id AND d.identity_profile='ED25519_DEVICE_1' AND d.state NOT IN('REVOKED','RETIRED','QUARANTINED'))
 AND NOT EXISTS(SELECT 1 FROM p11.devices d WHERE d.device_public_key=NEW.public_key)
 AND e.evidence_type='RENTAL_INTERVAL_METER_AUTHORITY_1' AND e.decision='PENDING' AND e.reviewed_by IS NULL AND e.seller_id IS NULL AND e.device_id IS NULL
 AND e.content_ref='P11_INTERVAL_SOURCE:'||NEW.source_digest AND e.digest=NEW.approval_digest AND e.scope_snapshot=a AND e.valid_from=NEW.valid_from AND e.valid_until=NEW.valid_until AND e.created_at=NEW.requested_at
 AND v->>'profile_id'='P11_RENTAL_INTERVAL_SOURCE_APPLICATION_1' AND v->>'application_session_id'=c.session_id
 AND v->'source'=j AND v->>'source_sha256'=NEW.source_digest AND v->>'qualification_record_ref'=NEW.qualification_record_ref AND v->>'qualification_record_sha256'=NEW.qualification_record_digest
 AND v->>'version'='1' AND v->>'state'='PENDING' AND v->>'submitted_by'=NEW.authority_id AND NOT(v?'reviewed_by') AND(v->>'updated_at')::timestamptz=NEW.requested_at AND v->'source_current'='false'::jsonb
 AND NEW.requested_at<=clock_timestamp() AND NEW.valid_until>clock_timestamp() AND NEW.writer_xact=pg_current_xact_id()) IS NOT TRUE
 OR(SELECT count(*) FROM p11.rental_interval_meter_sources src WHERE src.resource_id=NEW.resource_id)>=64 THEN
 RAISE EXCEPTION 'exact original pending independently provisioned meter source required';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_source_guard BEFORE INSERT ON p11.rental_interval_meter_sources FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_source();

CREATE FUNCTION p11.guard_rental_interval_source_review() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;e p11.evidence%ROWTYPE;eid p11.entity_id;before jsonb;after jsonb;
BEGIN
 SELECT approval_evidence_id INTO STRICT eid FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=eid FOR UPDATE;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest FOR UPDATE;
 before:=convert_from(src.safe_response,'UTF8')::jsonb;after:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF src.writer_xact=pg_current_xact_id() OR NEW.writer_xact<>pg_current_xact_id() OR NEW.actor_id<>src.reviewer_id
 OR NOT p11.rental_interval_role_current(NEW.actor_id,'METER_REVIEWER',clock_timestamp())
 OR NEW.created_at<src.requested_at OR NEW.created_at>clock_timestamp()
 OR (NEW.decision='APPROVED' AND(NOT p11.rental_interval_people_current(src.source_digest,src.application_session_id,clock_timestamp()) OR src.valid_until<=clock_timestamp() OR EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations r WHERE r.source_digest=src.source_digest)))
 OR (e.decision=NEW.decision AND e.reviewed_by=NEW.actor_id
 AND after-ARRAY['version','state','reviewed_by','updated_at','source_current']=before-ARRAY['version','state','reviewed_by','updated_at','source_current']
 AND after->>'version'='2' AND after->>'state'=NEW.decision AND after->>'reviewed_by'=NEW.actor_id
 AND(after->>'updated_at')::timestamptz=NEW.created_at AND after->'source_current'='false'::jsonb) IS NOT TRUE THEN
 RAISE EXCEPTION 'separate original meter source qualification review required';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_source_review_guard BEFORE INSERT ON p11.rental_interval_meter_source_reviews FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_source_review();

-- Qualification evidence can only mirror its append-only source review.
CREATE FUNCTION p11.guard_rental_interval_approval_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.evidence_type='RENTAL_INTERVAL_METER_AUTHORITY_1' AND(NEW.decision<>'PENDING' OR NEW.reviewed_by IS NOT NULL OR NEW.seller_id IS NOT NULL OR NEW.device_id IS NOT NULL) THEN RAISE EXCEPTION 'new meter approval starts pending';END IF;RETURN NEW;
 END IF;
 IF OLD.evidence_type<>'RENTAL_INTERVAL_METER_AUTHORITY_1' THEN
  IF TG_OP='DELETE' THEN RETURN OLD;END IF;
  IF NEW.evidence_type='RENTAL_INTERVAL_METER_AUTHORITY_1' THEN RAISE EXCEPTION 'legacy evidence cannot become interval authority';END IF;RETURN NEW;
 END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'original interval qualification history retained';END IF;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE approval_evidence_id=OLD.id;
 IF ROW(NEW.id,NEW.evidence_type,NEW.seller_id,NEW.device_id,NEW.content_ref,NEW.digest,NEW.scope_snapshot,NEW.valid_from,NEW.valid_until,NEW.created_at)
 IS DISTINCT FROM ROW(OLD.id,OLD.evidence_type,OLD.seller_id,OLD.device_id,OLD.content_ref,OLD.digest,OLD.scope_snapshot,OLD.valid_from,OLD.valid_until,OLD.created_at)
 OR OLD.decision<>'PENDING' OR NEW.decision NOT IN('APPROVED','REJECTED') OR NEW.reviewed_by IS DISTINCT FROM src.reviewer_id THEN
 RAISE EXCEPTION 'original meter approval can only mirror one independent decision';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_approval_evidence_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.evidence FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_approval_evidence();

CREATE FUNCTION p11.guard_rental_interval_source_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;eid p11.entity_id;v jsonb;
BEGIN
 SELECT approval_evidence_id INTO STRICT eid FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest;
 PERFORM id FROM p11.evidence WHERE id=eid FOR UPDATE;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest FOR UPDATE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=src.application_session_id;
 v:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF NEW.actor_id IN(src.authority_id,c.buyer_id,c.seller_id) OR NOT p11.rental_interval_role_current(NEW.actor_id,'METER_REVIEWER',clock_timestamp())
 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.created_at<src.requested_at OR NEW.created_at>clock_timestamp()
 OR(v->>'revocation_id'=NEW.id AND v->>'source_sha256'=src.source_digest AND v->'revoked'='true'::jsonb AND(v->>'created_at')::timestamptz=NEW.created_at
 AND v-ARRAY['revocation_id','source_sha256','revoked','created_at']='{}'::jsonb) IS NOT TRUE THEN
 RAISE EXCEPTION 'independent immutable original interval source withdrawal required';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_source_revocation_guard BEFORE INSERT ON p11.rental_interval_meter_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_source_revocation();

CREATE FUNCTION p11.guard_rental_interval_verification() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;r p11.rental_availability_reports%ROWTYPE;
 prior_verification p11.rental_interval_verifications%ROWTYPE;previous p11.rental_interval_verification_actions%ROWTYPE;
 b jsonb;st jsonb;m jsonb;v jsonb;segment jsonb;measurement jsonb;candidate jsonb;last_time timestamptz;last_state text;state text;first_time timestamptz;recorded timestamptz;refs text[]:=ARRAY[]::text[];n integer;pos integer;
BEGIN
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id;
 PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;PERFORM id FROM p11.rental_sessions WHERE id=c.session_id FOR UPDATE;
 SELECT * INTO STRICT r FROM p11.rental_availability_reports WHERE interval_id=NEW.interval_id AND session_id=NEW.session_id;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest;
 PERFORM id FROM p11.evidence WHERE id=src.approval_evidence_id FOR SHARE;PERFORM source_digest FROM p11.rental_interval_meter_sources WHERE source_digest=src.source_digest FOR SHARE;
 b:=convert_from(NEW.bundle_raw,'UTF8')::jsonb;st:=b->'statement';m:=convert_from(NEW.measurement_raw,'UTF8')::jsonb;v:=convert_from(NEW.safe_response,'UTF8')::jsonb;candidate:=convert_from(r.report_raw,'UTF8')::jsonb;
 recorded:=(st->>'recorded_at')::timestamptz;
 IF (b->'independent_record'=m AND b-ARRAY['statement','independent_record']='{}'::jsonb
 AND st->>'profile_id'='P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1' AND st->>'verification_id'=NEW.id AND st->>'source_sha256'=src.source_digest
 AND st->'scope'=candidate->'scope' AND st->>'interval_id'=r.interval_id AND st->>'report_sha256'=r.report_digest
 AND st->>'independent_record_ref'=NEW.independent_record_ref AND st->>'independent_record_sha256'=NEW.independent_record_digest AND st->>'signature'~'^[A-Za-z0-9_-]{86}$'
 AND m->>'profile_id'='P11_RENTAL_INDEPENDENT_INTERVAL_RECORD_1' AND m->>'independent_record_ref'=NEW.independent_record_ref AND m->>'authority_id'=src.authority_id
 AND m->>'interval_id'=r.interval_id AND m->>'report_sha256'=r.report_digest AND m->>'recorded_at'=st->>'recorded_at'
 AND candidate->>'physical_digest'=src.physical_digest AND candidate#>>'{scope,kernel_environment_digest}'=src.kernel_environment_digest
 AND jsonb_typeof(st->'segments')='array' AND jsonb_typeof(m->'segments')='array'
 AND jsonb_array_length(st->'segments') BETWEEN 1 AND 5 AND jsonb_array_length(st->'segments')=jsonb_array_length(m->'segments')
 AND recorded>=(candidate->>'ends_at')::timestamptz AND recorded<=NEW.submitted_at AND NEW.submitted_at<=clock_timestamp()
 AND NEW.submitted_at<=(candidate->>'ends_at')::timestamptz+interval '24 hours' AND recorded<src.valid_until
 AND(candidate->>'starts_at')::timestamptz>=src.valid_from AND(candidate->>'ends_at')::timestamptz<=src.valid_until
 AND NEW.submitted_by=src.authority_id AND NEW.writer_xact=pg_current_xact_id()
 AND v->>'profile_id'='P11_RENTAL_INTERVAL_VERIFICATION_VIEW_1' AND v->>'verification_id'=NEW.id AND v->>'session_id'=c.session_id AND v->>'interval_id'=r.interval_id
 AND v->>'version'='1' AND v->>'state'='PENDING' AND v->>'bundle_sha256'=NEW.bundle_digest AND v->'bundle'=b AND v->'candidate'=candidate AND v->'source'=convert_from(src.source_raw,'UTF8')::jsonb
 AND v->'source_current'='true'::jsonb AND v->>'submitted_by'=src.authority_id AND NOT(v?'reviewed_by') AND(v->>'updated_at')::timestamptz=NEW.submitted_at
 AND v->'buyer_accepted'='false'::jsonb AND v->'budget_released'='false'::jsonb
 AND src.writer_xact<>pg_current_xact_id() AND EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_reviews q WHERE q.source_digest=src.source_digest AND q.writer_xact<>pg_current_xact_id() AND q.decision='APPROVED' AND q.created_at<=(candidate->>'starts_at')::timestamptz)
 AND p11.rental_interval_source_approval_current(src.approval_evidence_id,c.session_id,clock_timestamp()) AND p11.rental_interval_candidate_bounds(r.interval_id)) IS NOT TRUE THEN
 RAISE EXCEPTION 'original independent record bundle, candidate, qualification and pending receipt must bind';END IF;
 n:=jsonb_array_length(st->'segments');
 FOR pos IN 0..n-1 LOOP
  segment:=st->'segments'->pos;measurement:=m->'segments'->pos;state:=segment->>'state';
  IF (segment-ARRAY['starts_at','ends_at','state']='{}'::jsonb AND state IN('AVAILABLE','FAULT','UNKNOWN')
   AND(segment->>'ends_at')::timestamptz>(segment->>'starts_at')::timestamptz AND(segment->>'ends_at')::timestamptz<=recorded
   AND measurement-ARRAY['owner_outcome','owner_record_ref','owner_record_sha256','endpoint_outcome','endpoint_record_ref','endpoint_record_sha256']=segment
   AND measurement->>'owner_outcome' IN('ORIGINAL_OWNER_VERIFIED','OWNER_MISMATCH','UNRESOLVED') AND measurement->>'endpoint_outcome' IN('BOUNDED_ENDPOINT_AVAILABLE','ENDPOINT_UNAVAILABLE','UNRESOLVED')
   AND measurement->>'owner_record_ref'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$' AND measurement->>'endpoint_record_ref'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$'
   AND measurement->>'owner_record_sha256'~'^[a-f0-9]{64}$' AND measurement->>'endpoint_record_sha256'~'^[a-f0-9]{64}$'
   AND state=CASE WHEN measurement->>'owner_outcome'='OWNER_MISMATCH' OR measurement->>'endpoint_outcome'='ENDPOINT_UNAVAILABLE' THEN 'FAULT'
    WHEN measurement->>'owner_outcome'='ORIGINAL_OWNER_VERIFIED' AND measurement->>'endpoint_outcome'='BOUNDED_ENDPOINT_AVAILABLE' THEN 'AVAILABLE' ELSE 'UNKNOWN' END) IS NOT TRUE
   OR measurement->>'owner_record_ref'=ANY(refs) OR measurement->>'endpoint_record_ref'=ANY(refs)
   OR measurement->>'owner_record_ref'=measurement->>'endpoint_record_ref' THEN RAISE EXCEPTION 'each measured segment needs distinct independently corroborated records';END IF;
  IF pos=0 THEN first_time:=(segment->>'starts_at')::timestamptz;
  ELSIF last_time<>(segment->>'starts_at')::timestamptz OR last_state=state THEN RAISE EXCEPTION 'canonical complete independent segment partition required';END IF;
  last_time:=(segment->>'ends_at')::timestamptz;last_state:=state;refs:=array_append(array_append(refs,measurement->>'owner_record_ref'),measurement->>'endpoint_record_ref');
 END LOOP;
 IF first_time<>(candidate->>'starts_at')::timestamptz OR last_time<>(candidate->>'ends_at')::timestamptz THEN RAISE EXCEPTION 'independent partition must cover exactly the original candidate';END IF;
 SELECT * INTO prior_verification FROM p11.rental_interval_verifications WHERE interval_id=r.interval_id ORDER BY candidate_revision DESC LIMIT 1;
 IF NOT FOUND THEN IF NEW.candidate_revision<>1 THEN RAISE EXCEPTION 'original verification revision starts at one';END IF;
 ELSE
  SELECT * INTO previous FROM p11.rental_interval_verification_actions WHERE verification_id=prior_verification.id ORDER BY version DESC LIMIT 1;
  IF NOT FOUND OR previous.decision NOT IN('REJECTED','REVOKED') OR previous.writer_xact=pg_current_xact_id() OR NEW.candidate_revision<>prior_verification.candidate_revision+1 OR prior_verification.candidate_revision>=4 THEN RAISE EXCEPTION 'bounded correction requires a previously committed original rejection or revocation';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_verification_guard BEFORE INSERT ON p11.rental_interval_verifications FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_verification();

CREATE FUNCTION p11.guard_rental_interval_verification_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v p11.rental_interval_verifications%ROWTYPE;src p11.rental_interval_meter_sources%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;
 prior p11.rental_interval_verification_actions%ROWTYPE;before jsonb;after jsonb;candidate jsonb;reviewer p11.entity_id;
BEGIN
 SELECT * INTO STRICT v FROM p11.rental_interval_verifications WHERE id=NEW.verification_id FOR UPDATE;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=v.source_digest;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=v.session_id;
 SELECT * INTO prior FROM p11.rental_interval_verification_actions WHERE verification_id=v.id ORDER BY version DESC LIMIT 1;
 IF FOUND THEN before:=convert_from(prior.safe_response,'UTF8')::jsonb;reviewer:=prior.actor_id;
 ELSE before:=convert_from(v.safe_response,'UTF8')::jsonb;reviewer:=src.reviewer_id;END IF;
 after:=convert_from(NEW.safe_response,'UTF8')::jsonb;candidate:=before->'candidate';
 IF v.writer_xact=pg_current_xact_id() OR NEW.writer_xact<>pg_current_xact_id() OR prior.writer_xact=pg_current_xact_id()
 OR NEW.actor_id IN(src.authority_id,c.buyer_id,c.seller_id) OR NOT p11.rental_interval_role_current(NEW.actor_id,'METER_REVIEWER',clock_timestamp())
 OR(NEW.version=2 AND(prior.id IS NOT NULL OR NEW.actor_id<>src.reviewer_id))
 OR(NEW.version=3 AND(prior.version IS DISTINCT FROM 2 OR prior.decision NOT IN('APPROVED','REJECTED')))
 OR NEW.bundle_digest<>v.bundle_digest OR NEW.created_at<coalesce(prior.created_at,v.submitted_at) OR NEW.created_at>clock_timestamp()
 OR(NEW.decision='APPROVED' AND(NOT p11.rental_interval_source_approval_current(src.approval_evidence_id,v.session_id,clock_timestamp()) OR NOT p11.rental_interval_candidate_bounds(v.interval_id) OR clock_timestamp()>(candidate->>'ends_at')::timestamptz+interval '24 hours'))
 OR(after-ARRAY['version','state','reviewed_by','updated_at','source_current']=before-ARRAY['version','state','reviewed_by','updated_at','source_current']
 AND after->>'version'=NEW.version::text AND after->>'state'=NEW.decision AND after->>'reviewed_by'=reviewer
 AND(after->>'updated_at')::timestamptz=NEW.created_at AND jsonb_typeof(after->'source_current')='boolean'
 AND after->'buyer_accepted'='false'::jsonb AND after->'budget_released'='false'::jsonb) IS NOT TRUE THEN
 RAISE EXCEPTION 'independent append-only original interval decision required';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_interval_verification_action_guard BEFORE INSERT ON p11.rental_interval_verification_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_interval_verification_action();

-- A pending source/evidence/event, a source decision/evidence/event, a source
-- withdrawal/event, and each independent verification/action/event are atomic.
CREATE FUNCTION p11.check_rental_interval_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;review p11.rental_interval_meter_source_reviews%ROWTYPE;e p11.evidence%ROWTYPE;
 v p11.rental_interval_verifications%ROWTYPE;action p11.rental_interval_verification_actions%ROWTYPE;revoked p11.rental_interval_meter_source_revocations%ROWTYPE;
 event p11.outbox_events%ROWTYPE;expected_type text;expected_id p11.entity_id;expected_version bigint;expected_event text;expected jsonb;created timestamptz;parent_session p11.entity_id;
BEGIN
 IF TG_TABLE_NAME='evidence' THEN
  IF NEW.evidence_type<>'RENTAL_INTERVAL_METER_AUTHORITY_1' THEN RETURN NEW;END IF;
  SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE approval_evidence_id=NEW.id;
  IF TG_OP='INSERT' THEN expected_event:='RentalIntervalSourceApplied';ELSE expected_event:='RentalIntervalSource'||NEW.decision;END IF;
 ELSIF TG_TABLE_NAME='rental_interval_meter_sources' THEN SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest;expected_event:='RentalIntervalSourceApplied';
 ELSIF TG_TABLE_NAME='rental_interval_meter_source_reviews' THEN SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest;expected_event:='RentalIntervalSource'||NEW.decision;
 ELSIF TG_TABLE_NAME='rental_interval_meter_source_revocations' THEN
  SELECT * INTO STRICT revoked FROM p11.rental_interval_meter_source_revocations WHERE id=NEW.id;SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=revoked.source_digest;
  SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=revoked.event_id;
  IF revoked.writer_xact<>pg_current_xact_id() OR(event.aggregate_type='RENTAL_INTERVAL_SOURCE_REVOCATION' AND event.aggregate_id=revoked.id AND event.aggregate_version=1 AND event.event_type='RentalIntervalSourceRevoked' AND event.schema_version='1.0' AND event.safe_payload->>'revocation_id'=revoked.id AND event.safe_payload->>'source_sha256'=src.source_digest AND event.safe_payload->'revoked'='true'::jsonb) IS NOT TRUE THEN RAISE EXCEPTION 'source withdrawal and safe event must commit together';END IF;RETURN NEW;
 ELSIF TG_TABLE_NAME='rental_interval_verifications' THEN
  SELECT * INTO STRICT v FROM p11.rental_interval_verifications WHERE id=NEW.id;SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=v.event_id;expected_type:='RENTAL_INTERVAL_VERIFICATION';expected_id:=v.id;expected_version:=1;expected_event:='RentalIntervalVerificationSubmitted';expected:=convert_from(v.safe_response,'UTF8')::jsonb;created:=v.submitted_at;parent_session:=v.session_id;
  SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=v.source_digest;
  IF v.writer_xact<>pg_current_xact_id() OR NOT p11.rental_interval_source_approval_current(src.approval_evidence_id,v.session_id,clock_timestamp()) OR NOT p11.rental_interval_candidate_bounds(v.interval_id) OR clock_timestamp()>(expected#>>'{candidate,ends_at}')::timestamptz+interval '24 hours' THEN RAISE EXCEPTION 'interval submission needs current authority at commit';END IF;
 ELSIF TG_TABLE_NAME='rental_interval_verification_actions' THEN
  SELECT * INTO STRICT action FROM p11.rental_interval_verification_actions WHERE id=NEW.id;SELECT * INTO STRICT v FROM p11.rental_interval_verifications WHERE id=action.verification_id;SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=v.source_digest;
  SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=action.event_id;expected_type:='RENTAL_INTERVAL_VERIFICATION';expected_id:=v.id;expected_version:=action.version;expected_event:='RentalIntervalVerification'||action.decision;expected:=convert_from(action.safe_response,'UTF8')::jsonb;created:=action.created_at;parent_session:=v.session_id;
  IF action.writer_xact<>pg_current_xact_id() OR NOT p11.rental_interval_role_current(action.actor_id,'METER_REVIEWER',clock_timestamp()) OR(action.decision='APPROVED' AND(NOT p11.rental_interval_verification_current(v.id,clock_timestamp()) OR clock_timestamp()>(expected#>>'{candidate,ends_at}')::timestamptz+interval '24 hours')) THEN RAISE EXCEPTION 'interval review needs current authority at commit';END IF;
 ELSE RAISE EXCEPTION 'unsupported interval atomic owner';END IF;
 IF src.source_digest IS NOT NULL AND expected_type IS NULL THEN
  SELECT * INTO STRICT e FROM p11.evidence WHERE id=src.approval_evidence_id;
  expected_type:='RENTAL_INTERVAL_SOURCE';expected_id:=src.approval_evidence_id;parent_session:=src.application_session_id;
  IF expected_event='RentalIntervalSourceApplied' THEN
   SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=src.event_id;expected_version:=1;created:=src.requested_at;expected:=convert_from(src.safe_response,'UTF8')::jsonb;
   IF src.writer_xact<>pg_current_xact_id() OR e.decision<>'PENDING' OR e.reviewed_by IS NOT NULL OR NOT p11.rental_interval_people_current(src.source_digest,src.application_session_id,clock_timestamp()) OR src.valid_until<=clock_timestamp() THEN RAISE EXCEPTION 'pending source cannot self approve in its creation transaction';END IF;
  ELSE
   SELECT * INTO STRICT review FROM p11.rental_interval_meter_source_reviews WHERE source_digest=src.source_digest;SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=review.event_id;expected_version:=2;created:=review.created_at;expected:=convert_from(review.safe_response,'UTF8')::jsonb;
   IF review.writer_xact<>pg_current_xact_id() OR e.decision<>review.decision OR e.reviewed_by IS DISTINCT FROM review.actor_id OR NOT p11.rental_interval_role_current(review.actor_id,'METER_REVIEWER',clock_timestamp()) OR(review.decision='APPROVED' AND NOT p11.rental_interval_source_approval_current(src.approval_evidence_id,src.application_session_id,clock_timestamp())) THEN RAISE EXCEPTION 'source qualification, evidence and event must commit together';END IF;
  END IF;
 END IF;
 IF(event.aggregate_type=expected_type AND event.aggregate_id=expected_id AND event.aggregate_version=expected_version AND event.event_type=expected_event AND event.schema_version='1.0') IS NOT TRUE THEN RAISE EXCEPTION 'original interval event identity differs';END IF;
 IF expected_type='RENTAL_INTERVAL_SOURCE' THEN
  IF(event.safe_payload->>'source_sha256'=src.source_digest AND event.safe_payload->>'application_session_id'=parent_session AND event.safe_payload->>'approval_evidence_ref'=expected_id AND event.safe_payload->>'version'=expected_version::text AND event.safe_payload->>'state'=expected->>'state' AND event.safe_payload->>'actor_id'=CASE WHEN expected_version=1 THEN src.authority_id ELSE review.actor_id END) IS NOT TRUE THEN RAISE EXCEPTION 'source qualification safe event differs';END IF;
 ELSE
  IF(event.safe_payload->>'verification_id'=expected_id AND event.safe_payload->>'session_id'=parent_session AND event.safe_payload->>'interval_id'=v.interval_id AND event.safe_payload->>'version'=expected_version::text AND event.safe_payload->>'state'=expected->>'state' AND event.safe_payload->>'bundle_sha256'=v.bundle_digest AND event.safe_payload->>'actor_id'=CASE WHEN expected_version=1 THEN v.submitted_by ELSE action.actor_id END AND event.safe_payload->'buyer_accepted'='false'::jsonb AND event.safe_payload->'budget_released'='false'::jsonb) IS NOT TRUE THEN RAISE EXCEPTION 'interval verification safe event differs';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_interval_source_atomic AFTER INSERT ON p11.rental_interval_meter_sources DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
CREATE CONSTRAINT TRIGGER rental_interval_source_review_atomic AFTER INSERT ON p11.rental_interval_meter_source_reviews DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
CREATE CONSTRAINT TRIGGER rental_interval_source_revocation_atomic AFTER INSERT ON p11.rental_interval_meter_source_revocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
CREATE CONSTRAINT TRIGGER rental_interval_verification_atomic AFTER INSERT ON p11.rental_interval_verifications DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
CREATE CONSTRAINT TRIGGER rental_interval_verification_action_atomic AFTER INSERT ON p11.rental_interval_verification_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
CREATE CONSTRAINT TRIGGER rental_interval_approval_evidence_atomic AFTER INSERT OR UPDATE ON p11.evidence DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_interval_atomic();
