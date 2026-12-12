-- R026 RGF SOURCE_ONLY/UNAPPLIED. 001--035 and native DDL remain immutable.
-- Missing candidate time can be independently corroborated FAULT or UNKNOWN;
-- it never creates AVAILABLE time, money, original device samples or cleanup.
CREATE TABLE p11.rental_gap_verifications(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL REFERENCES p11.rental_authority_contexts(session_id),
 gap_digest p11.sha256_hex NOT NULL,gap_revision p11.counter NOT NULL CHECK(gap_revision BETWEEN 1 AND 4),
 source_digest p11.sha256_hex NOT NULL REFERENCES p11.rental_interval_meter_sources(source_digest),
 context_raw bytea NOT NULL CHECK(octet_length(context_raw) BETWEEN 1 AND 4096),
 bundle_raw bytea NOT NULL CHECK(octet_length(bundle_raw) BETWEEN 1 AND 24576),bundle_digest p11.sha256_hex NOT NULL,
 record_raw bytea NOT NULL CHECK(octet_length(record_raw) BETWEEN 1 AND 12288),independent_record_ref p11.entity_id NOT NULL,independent_record_digest p11.sha256_hex NOT NULL,
 submitted_by p11.entity_id NOT NULL REFERENCES p11.users(id),safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 49152),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 submitted_at timestamptz NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(gap_digest,gap_revision),UNIQUE(source_digest,independent_record_ref),UNIQUE(id,session_id),
 CHECK(gap_digest=encode(sha256(context_raw),'hex') AND bundle_digest=encode(sha256(bundle_raw),'hex') AND independent_record_digest=encode(sha256(record_raw),'hex'))
);
CREATE INDEX rental_gap_original_history ON p11.rental_gap_verifications(session_id,id);
CREATE TABLE p11.rental_gap_verification_actions(
 id p11.entity_id PRIMARY KEY,verification_id p11.entity_id NOT NULL REFERENCES p11.rental_gap_verifications(id),
 version p11.counter NOT NULL CHECK(version IN(2,3)),actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('APPROVED','REJECTED','REVOKED')),reason_code text NOT NULL,records_reviewed boolean NOT NULL,
 bundle_digest p11.sha256_hex NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 49152),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,created_at timestamptz NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),UNIQUE(verification_id,version),
 CHECK((version=2 AND decision='APPROVED' AND records_reviewed AND reason_code='INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED') OR(version=2 AND decision='REJECTED' AND reason_code='INDEPENDENT_GAP_RECORDS_INSUFFICIENT') OR(version=3 AND decision='REVOKED' AND reason_code='GAP_RECORD_QUALIFICATION_WITHDRAWN'))
);
ALTER TABLE p11.rental_meter_calculations ADD COLUMN gap_count p11.counter NOT NULL DEFAULT 0 CHECK(gap_count BETWEEN 0 AND 64),
 ADD COLUMN qualified_gap_count p11.counter NOT NULL DEFAULT 0 CHECK(qualified_gap_count BETWEEN 0 AND gap_count),
 ADD COLUMN gap_fault_ns bigint NOT NULL DEFAULT 0 CHECK(gap_fault_ns BETWEEN 0 AND 31536000000000000),ADD COLUMN gap_history_digest p11.sha256_hex;
CREATE TABLE p11.rental_meter_calculation_gaps(
 calculation_id p11.entity_id NOT NULL,session_id p11.entity_id NOT NULL,sequence p11.counter NOT NULL CHECK(sequence BETWEEN 1 AND 64),
 verification_id p11.entity_id NOT NULL,verification_version p11.counter NOT NULL CHECK(verification_version BETWEEN 1 AND 3),gap_digest p11.sha256_hex NOT NULL,
 source_configured boolean NOT NULL,eligible boolean NOT NULL,context_raw bytea NOT NULL CHECK(octet_length(context_raw) BETWEEN 1 AND 4096),segments jsonb NOT NULL CHECK(jsonb_typeof(segments)='array' AND jsonb_array_length(segments) BETWEEN 1 AND 5),
 item_raw bytea NOT NULL CHECK(octet_length(item_raw) BETWEEN 1 AND 12288),item_digest p11.sha256_hex NOT NULL,previous_item_digest p11.sha256_hex NOT NULL,
 fault_ns bigint NOT NULL CHECK(fault_ns BETWEEN 0 AND 31536000000000000),unknown_ns bigint NOT NULL CHECK(unknown_ns BETWEEN 0 AND 31536000000000000),writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(calculation_id,sequence),UNIQUE(calculation_id,gap_digest),UNIQUE(calculation_id,verification_id),
 FOREIGN KEY(calculation_id,session_id) REFERENCES p11.rental_meter_calculations(id,session_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(verification_id,session_id) REFERENCES p11.rental_gap_verifications(id,session_id),
 CHECK(item_digest=encode(sha256(item_raw),'hex') AND gap_digest=encode(sha256(context_raw),'hex')),CHECK(eligible OR fault_ns=0)
);
CREATE TRIGGER rental_gap_immutable BEFORE UPDATE OR DELETE ON p11.rental_gap_verifications FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_gap_actions_immutable BEFORE UPDATE OR DELETE ON p11.rental_gap_verification_actions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_calculation_gaps_immutable BEFORE UPDATE OR DELETE ON p11.rental_meter_calculation_gaps FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_gap_context_current(j jsonb) RETURNS boolean LANGUAGE plpgsql STABLE AS $$
DECLARE s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;left_number bigint;total bigint;l p11.rental_availability_reports%ROWTYPE;r p11.rental_availability_reports%ROWTYPE;begins timestamptz;ends timestamptz;upper_bound timestamptz;last_digest text;
BEGIN
 IF j->>'profile_id' IS DISTINCT FROM 'P11_RENTAL_UNREPORTED_GAP_CONTEXT_1' THEN RETURN false;END IF;
 SELECT * INTO s FROM p11.rental_sessions WHERE id=j#>>'{scope,session_id}';IF NOT FOUND THEN RETURN false;END IF;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=s.id;
 IF s.started_at IS NULL OR s.stopped_at IS NULL OR s.ends_at IS NULL OR s.state NOT IN('STOPPING','CLEANING','CLOSED','QUARANTINED','FAULTED') THEN RETURN false;END IF;
 left_number:=(j->>'left_sequence')::bigint;upper_bound:=least(s.stopped_at,s.ends_at);
 SELECT count(*) INTO total FROM p11.rental_availability_reports WHERE session_id=s.id;
 IF left_number<0 OR left_number>total OR total>65536 THEN RETURN false;END IF;
 SELECT * INTO l FROM p11.rental_availability_reports WHERE session_id=s.id AND sequence=left_number;
 SELECT * INTO r FROM p11.rental_availability_reports WHERE session_id=s.id AND sequence=left_number+1;
 SELECT report_digest INTO last_digest FROM p11.rental_availability_reports WHERE session_id=s.id ORDER BY sequence DESC LIMIT 1;
 begins:=s.started_at;ends:=upper_bound;
 IF left_number>0 THEN IF l.interval_id IS NULL THEN RETURN false;END IF;SELECT ends_at INTO begins FROM p11.availability_intervals WHERE id=l.interval_id;END IF;
 IF left_number<total THEN IF r.interval_id IS NULL THEN RETURN false;END IF;SELECT least(begins_at,upper_bound) INTO ends FROM p11.availability_intervals WHERE id=r.interval_id;END IF;
 RETURN (ends>begins AND begins>=s.started_at AND ends<=upper_bound AND j->'scope'=jsonb_build_object('session_id',c.session_id,'order_id',c.order_id,'buyer_id',c.buyer_id,'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',c.manifest_hash)
 AND(j->>'session_version')::bigint=s.version AND(j->>'started_at')::timestamptz=s.started_at AND(j->>'upper_bound')::timestamptz=upper_bound AND(j->>'hard_deadline_at')::timestamptz=s.ends_at
 AND j->>'candidate_count'=total::text AND j->>'left_sequence'=left_number::text AND j->>'last_report_sha256'=coalesce(last_digest,repeat('0',64)) AND j->>'left_report_sha256'=coalesce(l.report_digest,repeat('0',64)) AND j->>'right_report_sha256'=coalesce(r.report_digest,repeat('0',64)) AND(j->>'starts_at')::timestamptz=begins AND(j->>'ends_at')::timestamptz=ends
 AND j-ARRAY['profile_id','scope','session_version','started_at','upper_bound','hard_deadline_at','candidate_count','last_report_sha256','left_sequence','left_report_sha256','right_report_sha256','starts_at','ends_at']='{}'::jsonb) IS TRUE;
END $$;
CREATE FUNCTION p11.rental_gap_verification_current(vid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_gap_verifications v JOIN p11.rental_interval_meter_sources src ON src.source_digest=v.source_digest
 JOIN LATERAL(SELECT * FROM p11.rental_gap_verification_actions action WHERE action.verification_id=v.id ORDER BY version DESC LIMIT 1)a ON true
 WHERE v.id=vid AND a.version=2 AND a.decision='APPROVED' AND a.actor_id=src.reviewer_id
 AND convert_from(src.source_raw,'UTF8')::jsonb->>'measurement_profile_id'='INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2'
 AND p11.rental_gap_context_current(convert_from(v.context_raw,'UTF8')::jsonb) AND p11.rental_interval_source_approval_current(src.approval_evidence_id,v.session_id,at_time)
 AND EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_reviews review WHERE review.source_digest=src.source_digest AND review.decision='APPROVED' AND review.created_at<=(convert_from(v.context_raw,'UTF8')::jsonb->>'starts_at')::timestamptz)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_gap_verifications newer WHERE newer.gap_digest=v.gap_digest AND newer.gap_revision>v.gap_revision))
$$;
CREATE FUNCTION p11.guard_rental_gap_verification() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_interval_meter_sources%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;b jsonb;st jsonb;g jsonb;m jsonb;v jsonb;segment jsonb;observed jsonb;i integer;previous_end text;previous_state text;expected text;refs text[]:=ARRAY[]::text[];prior_revision bigint;prior_state text;
BEGIN
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id;PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;PERFORM id FROM p11.rental_sessions WHERE id=c.session_id FOR UPDATE;SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=NEW.source_digest FOR SHARE;
 b:=convert_from(NEW.bundle_raw,'UTF8')::jsonb;st:=b->'statement';g:=convert_from(NEW.context_raw,'UTF8')::jsonb;m:=convert_from(NEW.record_raw,'UTF8')::jsonb;v:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 SELECT prev.gap_revision,coalesce((SELECT action.decision FROM p11.rental_gap_verification_actions action WHERE action.verification_id=prev.id ORDER BY version DESC LIMIT 1),'PENDING') INTO prior_revision,prior_state FROM p11.rental_gap_verifications prev WHERE prev.gap_digest=NEW.gap_digest ORDER BY gap_revision DESC LIMIT 1;
 IF (st->>'profile_id'='P11_RENTAL_INDEPENDENT_GAP_FAULT_ED25519_1' AND st->>'verification_id'=NEW.id AND st->>'source_sha256'=NEW.source_digest AND st->'context'=g AND b->'independent_record'=m
 AND st->>'independent_record_ref'=NEW.independent_record_ref AND st->>'independent_record_sha256'=NEW.independent_record_digest AND st->>'signature'~'^[A-Za-z0-9_-]{86}$'
 AND m->>'profile_id'='P11_RENTAL_INDEPENDENT_GAP_FAULT_RECORD_1' AND m->>'independent_record_ref'=NEW.independent_record_ref AND m->>'authority_id'=src.authority_id AND m->>'gap_context_sha256'=NEW.gap_digest AND m->>'recorded_at'=st->>'recorded_at'
 AND convert_from(src.source_raw,'UTF8')::jsonb->>'measurement_profile_id'='INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2'
 AND NEW.submitted_by=src.authority_id AND NEW.request_digest=NEW.bundle_digest AND g#>>'{scope,session_id}'=NEW.session_id AND p11.rental_gap_context_current(g) AND p11.rental_interval_source_approval_current(src.approval_evidence_id,c.session_id,clock_timestamp())
 AND EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_reviews review WHERE review.source_digest=src.source_digest AND review.decision='APPROVED' AND review.created_at<=(g->>'starts_at')::timestamptz)
 AND NEW.gap_revision=coalesce(prior_revision,0)+1 AND(prior_revision IS NULL OR prior_state IN('REJECTED','REVOKED')) AND NEW.writer_xact=pg_current_xact_id()
 AND NEW.submitted_at<=clock_timestamp() AND(st->>'recorded_at')::timestamptz<=NEW.submitted_at AND(st->>'recorded_at')::timestamptz>=(g->>'ends_at')::timestamptz AND NEW.submitted_at<=(g->>'ends_at')::timestamptz+interval '24 hours'
 AND(g->>'starts_at')::timestamptz>=src.valid_from AND(st->>'recorded_at')::timestamptz<src.valid_until
 AND v->>'profile_id'='P11_RENTAL_GAP_VERIFICATION_VIEW_1' AND v->>'verification_id'=NEW.id AND v->>'session_id'=c.session_id AND(v->>'gap_revision')::bigint=NEW.gap_revision AND v->>'version'='1' AND v->>'state'='PENDING' AND v->>'bundle_sha256'=NEW.bundle_digest AND v->'bundle'=b AND v->'source'=convert_from(src.source_raw,'UTF8')::jsonb AND v->'source_current'='true'::jsonb AND v->'original_gap_current'='true'::jsonb AND v->>'submitted_by'=src.authority_id AND NOT(v?'reviewed_by') AND(v->>'updated_at')::timestamptz=NEW.submitted_at AND v->'buyer_accepted'='false'::jsonb AND v->'budget_released'='false'::jsonb
 AND jsonb_typeof(st->'segments')='array' AND jsonb_array_length(st->'segments') BETWEEN 1 AND 5 AND jsonb_array_length(m->'segments')=jsonb_array_length(st->'segments')) IS NOT TRUE
 OR(SELECT count(*) FROM p11.rental_gap_verifications WHERE session_id=c.session_id)>=64 OR EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=c.session_id) THEN RAISE EXCEPTION 'original stopped gap and preapproved independent fault-method record required';END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.rental_readiness_observations ready JOIN p11.rental_sessions session ON session.id=ready.session_id JOIN p11.rental_readiness_sources observer ON observer.source_digest=ready.source_digest WHERE ready.session_id=c.session_id AND ready.evidence_type='RENTAL_DEVICE_READY' AND ready.connection_evidence_id=(session.authority_snapshot#>>'{device_ready,connection_evidence_ref}') AND ready.readiness_evidence_id=(session.authority_snapshot#>>'{device_ready,readiness_evidence_ref}') AND observer.device_public_key=src.device_public_key AND convert_from(ready.bundle_raw,'UTF8')::jsonb#>>'{reply,physical_digest}'=src.physical_digest) THEN RAISE EXCEPTION 'independent gap source must bind original prepared physical identity';END IF;
 previous_end:=g->>'starts_at';previous_state:='';
 FOR i IN 0..jsonb_array_length(st->'segments')-1 LOOP
  segment:=st->'segments'->i;observed:=m->'segments'->i;
  expected:=CASE WHEN observed->>'owner_outcome'='OWNER_MISMATCH' OR observed->>'endpoint_outcome'='ENDPOINT_UNAVAILABLE' THEN 'FAULT' ELSE 'UNKNOWN' END;
  IF(segment->>'starts_at'=previous_end AND(segment->>'ends_at')::timestamptz>(segment->>'starts_at')::timestamptz AND segment->>'state' IN('FAULT','UNKNOWN') AND segment->>'state'<>previous_state AND segment->>'state'=expected
  AND observed-ARRAY['owner_outcome','owner_record_ref','owner_record_sha256','endpoint_outcome','endpoint_record_ref','endpoint_record_sha256']=segment
  AND observed->>'owner_outcome' IN('ORIGINAL_OWNER_VERIFIED','OWNER_MISMATCH','UNRESOLVED') AND observed->>'endpoint_outcome' IN('BOUNDED_ENDPOINT_AVAILABLE','ENDPOINT_UNAVAILABLE','UNRESOLVED')
  AND NOT(observed->>'owner_outcome'='ORIGINAL_OWNER_VERIFIED' AND observed->>'endpoint_outcome'='BOUNDED_ENDPOINT_AVAILABLE')
  AND observed->>'owner_record_ref'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$' AND observed->>'endpoint_record_ref'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$' AND observed->>'owner_record_ref'<>observed->>'endpoint_record_ref'
  AND observed->>'owner_record_sha256'~'^[a-f0-9]{64}$' AND observed->>'endpoint_record_sha256'~'^[a-f0-9]{64}$'
  AND NOT(observed->>'owner_record_ref'=ANY(refs)) AND NOT(observed->>'endpoint_record_ref'=ANY(refs))) IS NOT TRUE THEN RAISE EXCEPTION 'gap independent metadata partition cannot create available time';END IF;
  refs:=array_append(array_append(refs,observed->>'owner_record_ref'),observed->>'endpoint_record_ref');previous_end:=segment->>'ends_at';previous_state:=segment->>'state';
 END LOOP;
 IF previous_end<>g->>'ends_at' THEN RAISE EXCEPTION 'gap record must partition the entire exact missing interval';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_gap_guard BEFORE INSERT ON p11.rental_gap_verifications FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_gap_verification();

CREATE FUNCTION p11.guard_rental_gap_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE original p11.rental_gap_verifications%ROWTYPE;src p11.rental_interval_meter_sources%ROWTYPE;prior p11.rental_gap_verification_actions%ROWTYPE;before jsonb;after jsonb;
BEGIN
 SELECT * INTO STRICT original FROM p11.rental_gap_verifications WHERE id=NEW.verification_id FOR UPDATE;SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=original.source_digest;
 SELECT * INTO prior FROM p11.rental_gap_verification_actions WHERE verification_id=original.id ORDER BY version DESC LIMIT 1;
 before:=convert_from(coalesce(prior.safe_response,original.safe_response),'UTF8')::jsonb;after:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF original.writer_xact=pg_current_xact_id() OR prior.writer_xact=pg_current_xact_id() OR EXISTS(SELECT 1 FROM p11.rental_authority_contexts own WHERE own.session_id=original.session_id AND NEW.actor_id IN(own.buyer_id,own.seller_id)) OR NEW.writer_xact<>pg_current_xact_id() OR NEW.version<>coalesce(prior.version,1)+1 OR NEW.actor_id=src.authority_id OR NEW.version=2 AND NEW.actor_id<>src.reviewer_id
 OR NOT p11.rental_interval_role_current(NEW.actor_id,'METER_REVIEWER',clock_timestamp()) OR NEW.bundle_digest<>original.bundle_digest OR NEW.created_at<coalesce(prior.created_at,original.submitted_at) OR NEW.created_at>clock_timestamp()
 OR NEW.version=3 AND prior.decision NOT IN('APPROVED','REJECTED')
 OR(after-ARRAY['version','state','reviewed_by','updated_at','source_current','original_gap_current']=before-ARRAY['version','state','reviewed_by','updated_at','source_current','original_gap_current'] AND(after->>'version')::bigint=NEW.version AND after->>'state'=NEW.decision AND after->>'reviewed_by'=src.reviewer_id AND(after->>'updated_at')::timestamptz=NEW.created_at AND after->'buyer_accepted'='false'::jsonb AND after->'budget_released'='false'::jsonb) IS NOT TRUE THEN RAISE EXCEPTION 'later original independent gap reviewer decision required';END IF;
 IF NEW.decision='APPROVED' AND(EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=original.session_id) OR NOT p11.rental_gap_context_current(convert_from(original.context_raw,'UTF8')::jsonb) OR NOT p11.rental_interval_source_approval_current(src.approval_evidence_id,original.session_id,clock_timestamp()) OR NEW.created_at>(convert_from(original.context_raw,'UTF8')::jsonb->>'ends_at')::timestamptz+interval '24 hours') THEN RAISE EXCEPTION 'original gap and independent qualification changed before approval';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_gap_action_guard BEFORE INSERT ON p11.rental_gap_verification_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_gap_action();
CREATE FUNCTION p11.check_rental_gap_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE event p11.outbox_events%ROWTYPE;v jsonb;sid p11.entity_id;vid p11.entity_id;bundle text;version bigint;state text;actor p11.entity_id;src p11.rental_interval_meter_sources%ROWTYPE;original p11.rental_gap_verifications%ROWTYPE;
BEGIN
 IF TG_TABLE_NAME='rental_gap_verifications' THEN vid:=NEW.id;sid:=NEW.session_id;bundle:=NEW.bundle_digest;version:=1;state:='PENDING';actor:=NEW.submitted_by;SELECT * INTO STRICT original FROM p11.rental_gap_verifications WHERE id=NEW.id;
 ELSE vid:=NEW.verification_id;SELECT * INTO STRICT original FROM p11.rental_gap_verifications WHERE id=vid;sid:=original.session_id;bundle:=NEW.bundle_digest;version:=NEW.version;state:=NEW.decision;actor:=NEW.actor_id;END IF;
 SELECT * INTO STRICT src FROM p11.rental_interval_meter_sources WHERE source_digest=original.source_digest;SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=NEW.event_id;
 IF NEW.writer_xact<>pg_current_xact_id() OR(event.aggregate_type='RENTAL_GAP_VERIFICATION' AND event.aggregate_id=vid AND event.aggregate_version=version AND event.safe_payload->>'verification_id'=vid AND event.safe_payload->>'session_id'=sid AND event.safe_payload->>'gap_context_sha256'=original.gap_digest AND event.safe_payload->>'bundle_sha256'=bundle AND event.safe_payload->>'state'=state AND event.safe_payload->>'actor_id'=actor AND event.safe_payload->'buyer_accepted'='false'::jsonb AND event.safe_payload->'budget_released'='false'::jsonb) IS NOT TRUE THEN RAISE EXCEPTION 'gap archive/action and original safe event atomic';END IF;
 IF event.event_type IS DISTINCT FROM (CASE WHEN state='PENDING' THEN 'RentalGapVerificationSubmitted' ELSE 'RentalGapVerification'||state END) OR (event.safe_payload->>'version')::bigint IS DISTINCT FROM version THEN RAISE EXCEPTION 'gap event identity mismatch';END IF;
 IF state<>'PENDING' AND NOT p11.rental_interval_role_current(actor,'METER_REVIEWER',clock_timestamp()) THEN RAISE EXCEPTION 'gap reviewer must remain current through commit';END IF;
 IF state IN('PENDING','APPROVED') AND(NOT p11.rental_gap_context_current(convert_from(original.context_raw,'UTF8')::jsonb) OR NOT p11.rental_interval_source_approval_current(src.approval_evidence_id,sid,clock_timestamp())) THEN RAISE EXCEPTION 'gap qualification changed before commit';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_gap_event_atomic AFTER INSERT ON p11.rental_gap_verifications DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_gap_event();
CREATE CONSTRAINT TRIGGER rental_gap_action_event_atomic AFTER INSERT ON p11.rental_gap_verification_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_gap_event();

-- A distinct source method is explicitly prequalified; old interval-only sources
-- never gain gap authority from this forward migration. Original bytes remain.
CREATE OR REPLACE FUNCTION p11.guard_rental_interval_source() RETURNS trigger LANGUAGE plpgsql AS $$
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
 AND j->>'measurement_profile_id' IN('INDEPENDENT_INTERVAL_RECORD_1','INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2') AND(j->>'valid_from')::timestamptz=NEW.valid_from AND(j->>'valid_until')::timestamptz=NEW.valid_until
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

-- v1 history and its seal are read-only. Only v2 may be issued after 036.
-- Replace the 035 trigger body forward, including the original item query alias.

CREATE OR REPLACE FUNCTION p11.guard_complete_rental_meter() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;j jsonb;v jsonb;context jsonb;total bigint;qualified bigint;available numeric;faults numeric;covered numeric;elapsed bigint;last_hash text;tail text;expected_amount numeric;rate jsonb;funding jsonb;allocation p11.order_fundings%ROWTYPE;calc_item record;segment jsonb;item_json jsonb;clipped_window bigint;segment_ns bigint;item_available bigint;item_fault bigint;item_unknown bigint;selected_id p11.entity_id;selected_version bigint;selected_state text;expected_eligible boolean;last_end timestamptz;known boolean;expected_state text;
BEGIN
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id;PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=c.session_id FOR UPDATE;
 j:=convert_from(NEW.summary_raw,'UTF8')::jsonb;v:=convert_from(NEW.safe_response,'UTF8')::jsonb;context:=convert_from(NEW.context_raw,'UTF8')::jsonb;funding:=convert_from(NEW.funding_raw,'UTF8')::jsonb;
 SELECT * INTO STRICT allocation FROM p11.order_fundings WHERE order_id=c.order_id AND payment_id=c.funding_payment_id;
 IF(funding->>'payment_id'=allocation.payment_id AND funding->>'allocation_id'=allocation.id AND funding->>'paid_receipt_id'=allocation.receipt_id AND(funding->>'paid_fen')::bigint=allocation.amount_fen AND funding->>'allocation_approval_sha256'=allocation.approval_digest AND funding->>'payment_scope_sha256'=allocation.scope_hash AND(funding->>'nonfailed_refund_count')::bigint=(SELECT count(*) FROM p11.refunds WHERE order_id=c.order_id AND state<>'FAILED') AND j->>'funding_snapshot_sha256'=encode(sha256(NEW.funding_raw),'hex')) IS NOT TRUE THEN RAISE EXCEPTION 'original allocated paid snapshot must bind complete rental calculation';END IF;
 SELECT count(*),count(*) FILTER(WHERE eligible),coalesce(sum(available_ns::numeric),0),coalesce(sum(fault_ns::numeric),0),coalesce(sum(window_ns::numeric),0) INTO total,qualified,available,faults,covered FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id;
 elapsed:=CASE WHEN s.started_at IS NULL THEN 0 ELSE(extract(epoch FROM NEW.upper_bound-s.started_at)*1000000000)::bigint END;
 SELECT report_digest INTO last_hash FROM p11.rental_availability_reports WHERE session_id=s.id ORDER BY sequence DESC LIMIT 1;last_hash:=coalesce(last_hash,repeat('0',64));
 SELECT item_digest INTO tail FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id ORDER BY sequence DESC LIMIT 1;tail:=coalesce(tail,NEW.context_digest);
 IF(NEW.writer_xact=pg_current_xact_id() AND NEW.session_version=s.version AND NEW.created_by IN(c.buyer_id,c.seller_id)
 AND p11.rental_interval_role_current(NEW.created_by,CASE WHEN NEW.created_by=c.buyer_id THEN 'BUYER' ELSE 'SELLER' END,clock_timestamp())
 AND (NEW.revision<128 OR (NEW.created_by=c.buyer_id AND s.stopped_at IS NOT NULL AND NEW.state='PENDING_BUYER'))
 AND NOT EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=s.id)
 AND NEW.revision=coalesce((SELECT max(revision)+1 FROM p11.rental_meter_calculations WHERE session_id=s.id),1)
 AND NEW.observed_at<=clock_timestamp() AND NEW.upper_bound<=NEW.observed_at AND NOT EXISTS(SELECT 1 FROM p11.rental_meter_calculation_items original_item WHERE original_item.calculation_id=NEW.id AND convert_from(original_item.item_raw,'UTF8')::jsonb->>'profile_id'<>j->>'profile_id') AND NEW.candidate_count=total AND NEW.qualified_count=qualified AND NEW.last_report_digest=last_hash AND NEW.last_item_digest=tail
 AND total=(SELECT count(*) FROM p11.rental_availability_reports WHERE session_id=s.id) AND total=coalesce((SELECT max(sequence) FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id),0)
 AND NEW.available_ns=available AND NEW.fault_ns=faults+NEW.gap_fault_ns AND NEW.unknown_ns=elapsed-available-faults-NEW.gap_fault_ns AND NEW.unreported_ns=elapsed-covered-NEW.gap_fault_ns AND elapsed>=0 AND covered<=elapsed
 AND j->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2' AND j->'scope'=jsonb_build_object('session_id',c.session_id,'order_id',c.order_id,'buyer_id',c.buyer_id,'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',c.manifest_hash)
 AND(j->>'session_version')::bigint=s.version AND(j->>'upper_bound')::timestamptz=NEW.upper_bound AND(j->>'observed_at')::timestamptz=NEW.observed_at
 AND j->>'funding_snapshot_sha256'~'^[a-f0-9]{64}$' AND j->>'candidate_count'=NEW.candidate_count::text AND j->>'qualified_candidate_count'=NEW.qualified_count::text
 AND j->>'last_report_sha256'=NEW.last_report_digest AND j->>'context_sha256'=NEW.context_digest AND j->>'last_item_sha256'=NEW.last_item_digest AND j->>'history_sha256'=NEW.history_digest AND NEW.history_digest=p11.rental_meter_history_seal(j)
 AND j->>'available_ns'=NEW.available_ns::text AND j->>'fault_ns'=NEW.fault_ns::text AND j->>'unknown_ns'=NEW.unknown_ns::text AND j->>'unreported_ns'=NEW.unreported_ns::text AND j->>'state'=NEW.state
 AND j->'buyer_accepted'='false'::jsonb AND j->'budget_released'='false'::jsonb
 AND(j-ARRAY['observed_at','candidate_count','qualified_candidate_count','last_report_sha256','available_ns','fault_ns','unknown_ns','unreported_ns','verified_billable_ms','discarded_submillisecond_ns','charge_fen','refund_fen','context_sha256','last_item_sha256','history_sha256','state','buyer_accepted','budget_released','gap_count','qualified_gap_count','gap_fault_ns','gap_history_sha256'])=context
 AND j->'price'=s.hourly_price_snapshot AND(j->>'confirmed_budget_fen')::bigint=s.budget_fen
 AND v->>'profile_id'='P11_RENTAL_METER_CALCULATION_1' AND v->>'calculation_id'=NEW.id AND v->>'session_id'=s.id AND(v->>'revision')::bigint=NEW.revision AND v->>'calculation_sha256'=NEW.summary_digest AND v->'summary'=j AND v->'original_history_current'='true'::jsonb AND(v->>'created_at')::timestamptz=NEW.observed_at AND NOT(v?'buyer_decision')
 AND NOT EXISTS(SELECT 1 FROM p11.rental_meter_calculation_items item WHERE item.calculation_id=NEW.id AND item.writer_xact<>NEW.writer_xact)
 AND(NEW.candidate_count=0 OR NEW.context_digest=(SELECT previous_item_digest FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id AND sequence=1))) IS NOT TRUE THEN RAISE EXCEPTION 'complete original rental history calculation and immutable snapshot required';END IF;
 IF s.started_at IS NULL THEN IF j?'started_at' OR j?'hard_deadline_at' OR NEW.upper_bound<>coalesce(s.stopped_at,NEW.observed_at) THEN RAISE EXCEPTION 'unstarted rental must keep the original fixed stop or observation cutoff';END IF;
 ELSE IF(j->>'started_at')::timestamptz IS DISTINCT FROM s.started_at OR(j->>'hard_deadline_at')::timestamptz IS DISTINCT FROM s.ends_at OR NEW.upper_bound<>least(NEW.observed_at,s.ends_at,coalesce(s.stopped_at,NEW.observed_at)) THEN RAISE EXCEPTION 'original rental cumulative time window differs';END IF;END IF;
 -- Independently rederive each clipped candidate window and every qualified
 -- original segment. A correct aggregate cannot hide forged individual amounts.
 FOR calc_item IN SELECT * FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id ORDER BY sequence LOOP
  item_json:=convert_from(calc_item.item_raw,'UTF8')::jsonb;
  IF last_end IS NOT NULL AND(item_json->>'starts_at')::timestamptz<last_end THEN RAISE EXCEPTION 'original candidate times overlap';END IF;
  last_end:=(item_json->>'ends_at')::timestamptz;
  clipped_window:=CASE WHEN s.started_at IS NULL THEN 0 ELSE greatest(0,extract(epoch FROM least((item_json->>'ends_at')::timestamptz,NEW.upper_bound)-greatest((item_json->>'starts_at')::timestamptz,s.started_at))*1000000000)::bigint END;
  IF calc_item.window_ns<>clipped_window THEN RAISE EXCEPTION 'original candidate clipped time differs';END IF;
  SELECT ver.id,coalesce(action.version,1),coalesce(action.decision,'PENDING') INTO selected_id,selected_version,selected_state
   FROM p11.rental_interval_verifications ver LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verification_actions a WHERE a.verification_id=ver.id ORDER BY version DESC LIMIT 1)action ON true
   WHERE ver.interval_id=calc_item.interval_id ORDER BY ver.candidate_revision DESC LIMIT 1;
  expected_eligible:=selected_id IS NOT NULL AND calc_item.source_configured AND p11.rental_interval_verification_current(selected_id,NEW.observed_at) AND(item_json->>'ends_at')::timestamptz<=NEW.upper_bound;
  IF calc_item.verification_id IS DISTINCT FROM selected_id OR calc_item.eligible IS DISTINCT FROM expected_eligible
   OR(selected_id IS NOT NULL AND(item_json->>'verification_version' IS DISTINCT FROM selected_version::text OR item_json->>'verification_state' IS DISTINCT FROM (CASE WHEN selected_state='APPROVED' AND NOT expected_eligible THEN 'APPROVED_NOT_CURRENT' ELSE selected_state END))) THEN RAISE EXCEPTION 'each calculation selects the current exact original review';END IF;
  item_available:=0;item_fault:=0;item_unknown:=clipped_window;
  IF expected_eligible THEN
   item_unknown:=0;
   FOR segment IN SELECT value FROM jsonb_array_elements(item_json->'segments') LOOP
    segment_ns:=greatest(0,extract(epoch FROM least((segment->>'ends_at')::timestamptz,NEW.upper_bound)-greatest((segment->>'starts_at')::timestamptz,s.started_at))*1000000000)::bigint;
    CASE segment->>'state' WHEN 'AVAILABLE' THEN item_available:=item_available+segment_ns;WHEN 'FAULT' THEN item_fault:=item_fault+segment_ns;WHEN 'UNKNOWN' THEN item_unknown:=item_unknown+segment_ns;ELSE RAISE EXCEPTION 'unknown independent segment state';END CASE;
   END LOOP;
  END IF;
  IF calc_item.available_ns<>item_available OR calc_item.fault_ns<>item_fault OR calc_item.unknown_ns<>item_unknown OR item_available+item_fault+item_unknown<>clipped_window THEN RAISE EXCEPTION 'each original measured partition must conserve its exact time';END IF;
 END LOOP;
 known:=NEW.available_ns>0 OR NEW.fault_ns>0 OR(s.started_at IS NULL AND s.stopped_at IS NOT NULL AND NEW.candidate_count=0);
 expected_state:=CASE WHEN NOT known THEN 'AWAITING_INDEPENDENT_EVIDENCE' WHEN s.stopped_at IS NULL THEN 'PROVISIONAL' WHEN NEW.unknown_ns=0 THEN 'PENDING_BUYER' ELSE 'AWAITING_INDEPENDENT_EVIDENCE' END;
 IF (j ?& ARRAY['original_session_stopped','paid_fen','terms_refs','gap_fault_ns','gap_history_sha256','gap_count','qualified_gap_count']) IS NOT TRUE OR NEW.state<>expected_state OR known<>(NEW.charge_fen IS NOT NULL) OR(j->>'original_session_stopped')::boolean<>(s.stopped_at IS NOT NULL AND s.state IN('STOPPING','CLEANING','CLOSED','QUARANTINED','FAULTED'))
 OR(j->>'paid_fen')::bigint<allocation.amount_fen OR(j->>'paid_fen')::bigint<s.budget_fen THEN RAISE EXCEPTION 'unknown or provisional rental money state must remain explicit';END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.rental_renewals WHERE session_id=s.id AND state='APPLIED') AND(j->>'paid_fen')::bigint<>allocation.amount_fen THEN RAISE EXCEPTION 'initial rental paid snapshot cannot be inflated';END IF;
 IF NEW.charge_fen IS NOT NULL THEN
  rate:=j#>'{price,hour_rate}';expected_amount:=least(ceil((NEW.available_ns/1000000)::numeric*(rate->>'numerator_fen')::numeric/(3600000*(rate->>'denominator_units')::numeric)),s.budget_fen::numeric);
  IF (j ?& ARRAY['charge_fen','verified_billable_ms','discarded_submillisecond_ns']) IS NOT TRUE OR NEW.charge_fen IS DISTINCT FROM expected_amount OR NEW.confirmed_ms<>NEW.available_ns/1000000 OR(j->>'verified_billable_ms')::bigint<>NEW.confirmed_ms OR(j->>'discarded_submillisecond_ns')::bigint<>NEW.available_ns%1000000 OR(j->>'charge_fen')::bigint<>NEW.charge_fen THEN RAISE EXCEPTION 'hourly duration floors once and rational amount ceilings once';END IF;
 ELSIF j?'charge_fen' OR j?'verified_billable_ms' OR j?'refund_fen' OR j?'discarded_submillisecond_ns' THEN RAISE EXCEPTION 'unknown monetary outcome cannot be inferred zero';END IF;
 IF NEW.state='PENDING_BUYER' THEN
  IF s.stopped_at IS NULL OR NEW.unknown_ns<>0 OR NEW.unreported_ns<>0 OR NEW.charge_fen IS NULL OR(j->>'refund_fen')::bigint IS DISTINCT FROM (j->>'paid_fen')::bigint-NEW.charge_fen THEN RAISE EXCEPTION 'final buyer review needs complete known stopped interval';END IF;
 ELSIF j?'refund_fen' THEN RAISE EXCEPTION 'provisional or unknown period cannot infer final refund';END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION p11.rental_meter_history_seal(j jsonb) RETURNS text LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN j->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2' THEN encode(sha256(convert_to(concat_ws(E'\n','P11/RENTAL/COMPLETE_HISTORY/2',j->>'context_sha256',j->>'last_item_sha256',j->>'candidate_count',j->>'qualified_candidate_count',j->>'last_report_sha256',j->>'available_ns',j->>'fault_ns',j->>'unknown_ns',j->>'unreported_ns',j->>'state',coalesce(j->>'verified_billable_ms',''),coalesce(j->>'discarded_submillisecond_ns',''),coalesce(j->>'charge_fen',''),coalesce(j->>'refund_fen',''),j->>'gap_count',j->>'qualified_gap_count',j->>'gap_fault_ns',j->>'gap_history_sha256')||E'\n','UTF8')),'hex') ELSE encode(sha256(convert_to(concat_ws(E'\n','P11/RENTAL/COMPLETE_HISTORY/1',j->>'context_sha256',j->>'last_item_sha256',j->>'candidate_count',j->>'qualified_candidate_count',j->>'last_report_sha256',j->>'available_ns',j->>'fault_ns',j->>'unknown_ns',j->>'unreported_ns',j->>'state',coalesce(j->>'verified_billable_ms',''),coalesce(j->>'discarded_submillisecond_ns',''),coalesce(j->>'charge_fen',''),coalesce(j->>'refund_fen',''))||E'\n','UTF8')),'hex') END
$$;

-- Keep the original trigger attached to the replacement guard. The guard
-- rejects missing/legacy profiles on insert; retained records are not rewritten.
ALTER TABLE p11.rental_meter_calculations ADD CONSTRAINT rental_meter_gap_shape CHECK(
 (convert_from(summary_raw,'UTF8')::jsonb->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1' AND gap_count=0 AND qualified_gap_count=0 AND gap_fault_ns=0 AND gap_history_digest IS NULL) OR
 (convert_from(summary_raw,'UTF8')::jsonb->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2' AND gap_history_digest IS NOT NULL));
CREATE FUNCTION p11.guard_rental_calculation_gap() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE original p11.rental_gap_verifications%ROWTYPE;item jsonb;bundle jsonb;ctx jsonb;previous p11.rental_meter_calculation_gaps%ROWTYPE;
BEGIN
 SELECT * INTO STRICT original FROM p11.rental_gap_verifications WHERE id=NEW.verification_id AND session_id=NEW.session_id;
 item:=convert_from(NEW.item_raw,'UTF8')::jsonb;bundle:=convert_from(original.bundle_raw,'UTF8')::jsonb;ctx:=convert_from(NEW.context_raw,'UTF8')::jsonb;
 IF(NEW.writer_xact=pg_current_xact_id() AND original.gap_digest=NEW.gap_digest AND ctx=bundle#>'{statement,context}' AND item->>'profile_id'='P11_RENTAL_GAP_CALCULATION_ITEM_1' AND item->>'session_id'=NEW.session_id AND item->>'sequence'=NEW.sequence::text
 AND item->>'verification_id'=NEW.verification_id AND(item->>'verification_version')::bigint=NEW.verification_version AND item->>'bundle_sha256'=original.bundle_digest AND item->>'source_sha256'=original.source_digest AND item->'context'=ctx AND item->'segments'=NEW.segments AND NEW.segments=bundle#>'{statement,segments}'
 AND(item->>'source_configured')::boolean=NEW.source_configured AND(item->>'eligible')::boolean=NEW.eligible AND item->>'fault_ns'=NEW.fault_ns::text AND item->>'unknown_ns'=NEW.unknown_ns::text AND item->>'previous_item_sha256'=NEW.previous_item_digest) IS NOT TRUE THEN RAISE EXCEPTION 'gap calculation keeps original bundle context partition and digest';END IF;
 IF NEW.sequence>1 THEN SELECT * INTO STRICT previous FROM p11.rental_meter_calculation_gaps WHERE calculation_id=NEW.calculation_id AND sequence=NEW.sequence-1;IF previous.item_digest<>NEW.previous_item_digest OR previous.writer_xact<>NEW.writer_xact THEN RAISE EXCEPTION 'gap calculation chain must be contiguous in one transaction';END IF;END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_calculation_gap_guard BEFORE INSERT ON p11.rental_meter_calculation_gaps FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_calculation_gap();
CREATE FUNCTION p11.guard_complete_gap_calculation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE j jsonb;row_item record;g jsonb;part jsonb;current_version bigint;current_state text;eligible boolean;expected_fault bigint;expected_unknown bigint;total bigint;qualified bigint;faults numeric;tail text;first_previous text;end_before timestamptz;
BEGIN
 IF TG_TABLE_NAME='rental_meter_calculation_gaps' THEN
  IF NOT EXISTS(SELECT 1 FROM p11.rental_meter_calculations c WHERE c.id=NEW.calculation_id AND c.writer_xact=NEW.writer_xact AND NEW.writer_xact=pg_current_xact_id() AND NEW.sequence<=c.gap_count) THEN RAISE EXCEPTION 'cannot append a gap item to committed calculation';END IF;RETURN NEW;
 END IF;
 j:=convert_from(NEW.summary_raw,'UTF8')::jsonb;
 IF j->>'profile_id'<>'P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2' THEN RETURN NEW;END IF;
 SELECT count(*),count(*) FILTER(WHERE gi.eligible),coalesce(sum(gi.fault_ns::numeric),0) INTO total,qualified,faults FROM p11.rental_meter_calculation_gaps gi WHERE gi.calculation_id=NEW.id;
 SELECT item_digest INTO tail FROM p11.rental_meter_calculation_gaps WHERE calculation_id=NEW.id ORDER BY sequence DESC LIMIT 1;
 SELECT previous_item_digest INTO first_previous FROM p11.rental_meter_calculation_gaps WHERE calculation_id=NEW.id AND sequence=1;
 IF (NEW.gap_count=total AND NEW.qualified_gap_count=qualified AND NEW.gap_fault_ns=faults AND NEW.gap_history_digest=coalesce(tail,NEW.context_digest) AND(total=0 OR first_previous=NEW.context_digest)
 AND total=coalesce((SELECT max(sequence) FROM p11.rental_meter_calculation_gaps WHERE calculation_id=NEW.id),0)
 AND j->>'gap_count'=NEW.gap_count::text AND j->>'qualified_gap_count'=NEW.qualified_gap_count::text AND j->>'gap_fault_ns'=NEW.gap_fault_ns::text AND j->>'gap_history_sha256'=NEW.gap_history_digest
 AND total=(SELECT count(*) FROM p11.rental_gap_verifications v WHERE v.session_id=NEW.session_id AND p11.rental_gap_context_current(convert_from(v.context_raw,'UTF8')::jsonb) AND NOT EXISTS(SELECT 1 FROM p11.rental_gap_verifications later WHERE later.gap_digest=v.gap_digest AND later.gap_revision>v.gap_revision))) IS NOT TRUE THEN RAISE EXCEPTION 'complete current gap history and exact conserved totals required';END IF;
 FOR row_item IN SELECT * FROM p11.rental_meter_calculation_gaps WHERE calculation_id=NEW.id ORDER BY sequence LOOP
  g:=convert_from(row_item.context_raw,'UTF8')::jsonb;
  SELECT a.version,a.decision INTO current_version,current_state FROM p11.rental_gap_verification_actions a WHERE a.verification_id=row_item.verification_id ORDER BY version DESC LIMIT 1;
  current_version:=coalesce(current_version,1);current_state:=coalesce(current_state,'PENDING');eligible:=row_item.source_configured AND p11.rental_gap_verification_current(row_item.verification_id,NEW.observed_at);
  IF row_item.writer_xact<>NEW.writer_xact OR row_item.verification_version<>current_version OR row_item.eligible IS DISTINCT FROM eligible OR NOT p11.rental_gap_context_current(g) OR EXISTS(SELECT 1 FROM p11.rental_gap_verifications newer WHERE newer.gap_digest=row_item.gap_digest AND newer.gap_revision>(SELECT original.gap_revision FROM p11.rental_gap_verifications original WHERE original.id=row_item.verification_id)) OR(end_before IS NOT NULL AND(g->>'starts_at')::timestamptz<end_before)
  OR convert_from(row_item.item_raw,'UTF8')::jsonb->>'verification_state' IS DISTINCT FROM (CASE WHEN current_state='APPROVED' AND NOT eligible THEN 'APPROVED_NOT_CURRENT' ELSE current_state END) THEN RAISE EXCEPTION 'original selected gap review/version/qualification differs';END IF;
  end_before:=(g->>'ends_at')::timestamptz;expected_fault:=0;
  IF eligible THEN FOR part IN SELECT value FROM jsonb_array_elements(row_item.segments) LOOP IF part->>'state'='FAULT' THEN expected_fault:=expected_fault+(extract(epoch FROM(part->>'ends_at')::timestamptz-(part->>'starts_at')::timestamptz)*1000000000)::bigint;ELSIF part->>'state'<>'UNKNOWN' THEN RAISE EXCEPTION 'gap cannot create AVAILABLE time';END IF;END LOOP;END IF;
  expected_unknown:=(extract(epoch FROM(g->>'ends_at')::timestamptz-(g->>'starts_at')::timestamptz)*1000000000)::bigint-expected_fault;
  IF row_item.fault_ns<>expected_fault OR row_item.unknown_ns<>expected_unknown THEN RAISE EXCEPTION 'independent gap fault partition must conserve original missing time';END IF;
 END LOOP;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER complete_gap_history_atomic AFTER INSERT ON p11.rental_meter_calculations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.guard_complete_gap_calculation();
CREATE CONSTRAINT TRIGGER complete_gap_item_atomic AFTER INSERT ON p11.rental_meter_calculation_gaps DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.guard_complete_gap_calculation();

CREATE FUNCTION p11.rental_meter_calculation_candidates_current(cid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_meter_calculations calc JOIN p11.rental_sessions s ON s.id=calc.session_id JOIN p11.rental_authority_contexts c ON c.session_id=s.id
 WHERE calc.id=cid AND s.version=calc.session_version
 AND calc.candidate_count=(SELECT count(*) FROM p11.rental_availability_reports report WHERE report.session_id=s.id)
 AND((s.started_at IS NULL AND calc.upper_bound=coalesce(s.stopped_at,calc.observed_at)) OR(s.started_at IS NOT NULL AND calc.upper_bound=least(coalesce(s.stopped_at,at_time),s.ends_at,at_time)))
 AND NOT EXISTS(SELECT 1 FROM p11.rental_meter_calculation_items item
 LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verifications v WHERE v.interval_id=item.interval_id ORDER BY candidate_revision DESC LIMIT 1)ver ON true
 LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verification_actions a WHERE a.verification_id=ver.id ORDER BY version DESC LIMIT 1)action ON true
 WHERE item.calculation_id=calc.id AND(item.verification_id IS DISTINCT FROM ver.id
 OR(ver.id IS NOT NULL AND(convert_from(item.item_raw,'UTF8')::jsonb->>'verification_version'<>coalesce(action.version,1)::text OR convert_from(item.item_raw,'UTF8')::jsonb->>'bundle_sha256'<>ver.bundle_digest
 OR item.eligible IS DISTINCT FROM (item.source_configured AND p11.rental_interval_verification_current(ver.id,at_time) AND (convert_from(item.item_raw,'UTF8')::jsonb->>'ends_at')::timestamptz<=calc.upper_bound)))))
 AND NOT EXISTS(SELECT 1 FROM p11.refunds refund WHERE refund.order_id=c.order_id AND refund.state<>'FAILED'))
$$;

CREATE OR REPLACE FUNCTION p11.rental_meter_calculation_current(cid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT p11.rental_meter_calculation_candidates_current(cid,at_time) AND EXISTS (
  SELECT 1 FROM p11.rental_meter_calculations c
   WHERE c.id=cid AND c.gap_history_digest IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM p11.rental_authority_contexts ac WHERE ac.session_id=c.session_id AND (
       EXISTS (SELECT 1 FROM p11.dispute_holds h WHERE h.order_id=ac.order_id AND h.state='ACTIVE' AND h.expires_at>at_time)
       OR EXISTS (SELECT 1 FROM p11.refund_applications a WHERE a.order_id=ac.order_id AND a.review_state IN('PENDING','APPROVED'))))
    AND NOT EXISTS (SELECT 1 FROM p11.rental_meter_calculations later WHERE later.session_id=c.session_id AND later.revision>c.revision)
    AND c.gap_count=(SELECT count(*) FROM p11.rental_gap_verifications v
      WHERE v.session_id=c.session_id AND p11.rental_gap_context_current(convert_from(v.context_raw,'UTF8')::jsonb)
       AND NOT EXISTS (SELECT 1 FROM p11.rental_gap_verifications later WHERE later.gap_digest=v.gap_digest AND later.gap_revision>v.gap_revision))
    AND NOT EXISTS (
      SELECT 1 FROM p11.rental_meter_calculation_gaps item
      JOIN p11.rental_gap_verifications original ON original.id=item.verification_id
      LEFT JOIN LATERAL (SELECT * FROM p11.rental_gap_verification_actions a WHERE a.verification_id=item.verification_id ORDER BY version DESC LIMIT 1) action ON true
      WHERE item.calculation_id=c.id AND (
       item.verification_version<>coalesce(action.version,1)
       OR EXISTS (SELECT 1 FROM p11.rental_gap_verifications newer WHERE newer.gap_digest=item.gap_digest AND newer.gap_revision>original.gap_revision)
       OR NOT p11.rental_gap_context_current(convert_from(item.context_raw,'UTF8')::jsonb)
       OR item.eligible IS DISTINCT FROM (item.source_configured AND p11.rental_gap_verification_current(item.verification_id,at_time))
      )
    )
 )
$$;

-- Both original and gap-aware candidate chains retain the same byte projections.
CREATE OR REPLACE FUNCTION p11.guard_complete_rental_meter_item() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE report p11.rental_availability_reports%ROWTYPE;ver p11.rental_interval_verifications%ROWTYPE;item jsonb;original jsonb;segments jsonb;previous p11.rental_meter_calculation_items%ROWTYPE;
BEGIN
 SELECT * INTO STRICT report FROM p11.rental_availability_reports WHERE interval_id=NEW.interval_id AND session_id=NEW.session_id;
 item:=convert_from(NEW.item_raw,'UTF8')::jsonb;original:=convert_from(report.report_raw,'UTF8')::jsonb;
 IF(NEW.sequence=report.sequence AND item->>'profile_id' IN('P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1','P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2') AND item->>'session_id'=NEW.session_id AND item->>'sequence'=NEW.sequence::text AND item->>'interval_id'=report.interval_id AND item->>'report_sha256'=report.report_digest
 AND item->>'previous_item_sha256'=NEW.previous_item_digest AND item->>'starts_at'=original->>'starts_at' AND item->>'ends_at'=original->>'ends_at'
 AND(item->>'source_configured')::boolean=NEW.source_configured AND(item->>'eligible')::boolean=NEW.eligible AND(item->>'within_window_ns')::bigint=NEW.window_ns AND(item->>'available_ns')::bigint=NEW.available_ns AND(item->>'fault_ns')::bigint=NEW.fault_ns AND(item->>'unknown_ns')::bigint=NEW.unknown_ns
 AND NEW.writer_xact=pg_current_xact_id()) IS NOT TRUE THEN RAISE EXCEPTION 'original immutable rental calculation item required';END IF;
 IF NEW.sequence>1 THEN SELECT * INTO STRICT previous FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.calculation_id AND sequence=NEW.sequence-1;
  IF previous.item_digest<>NEW.previous_item_digest OR previous.writer_xact<>NEW.writer_xact THEN RAISE EXCEPTION 'calculation item chain must be complete in one transaction';END IF;END IF;
 IF NEW.verification_id IS NULL THEN
  IF item?'verification_id' OR item->>'verification_state'<>'UNVERIFIED' OR NEW.source_configured OR NEW.eligible OR item->'segments'<>'[]'::jsonb THEN RAISE EXCEPTION 'unverified candidate cannot gain duration';END IF;
 ELSE
  SELECT * INTO STRICT ver FROM p11.rental_interval_verifications WHERE id=NEW.verification_id AND interval_id=NEW.interval_id AND session_id=NEW.session_id;
  segments:=convert_from(ver.bundle_raw,'UTF8')::jsonb#>'{statement,segments}';
  IF(item->>'verification_id'=ver.id AND item->>'bundle_sha256'=ver.bundle_digest AND item->>'source_sha256'=ver.source_digest AND item->'segments'=segments) IS NOT TRUE THEN RAISE EXCEPTION 'calculation must keep original independent segments';END IF;
 END IF;
 RETURN NEW;
END $$;

