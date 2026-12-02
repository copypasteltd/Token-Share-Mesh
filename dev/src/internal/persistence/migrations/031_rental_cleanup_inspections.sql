-- R026 RCI source-only/unapplied. Frozen migrations 001--030 are unchanged.
-- Manual independent inspections authenticate declared human observations;
-- neither SQL nor an Ed25519 signature establishes hardware attestation.
CREATE TABLE p11.rental_cleanup_inspection_sources(
 source_digest p11.sha256_hex PRIMARY KEY,
 source_id p11.entity_id NOT NULL,key_id p11.entity_id NOT NULL,
 observer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 provisioned_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 resource_id p11.entity_id NOT NULL REFERENCES p11.resources(id),
 kernel_environment_digest p11.sha256_hex NOT NULL,
 public_key text NOT NULL CHECK(public_key~'^[A-Za-z0-9_-]{43}$'),
 source_raw bytea NOT NULL CHECK(octet_length(source_raw) BETWEEN 1 AND 4096),
 valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(observer_id<>provisioned_by),CHECK(valid_until>valid_from AND valid_until<=valid_from+interval '366 days'),
 CHECK(source_digest=encode(sha256(source_raw),'hex')),
 CHECK(encode(decode(translate(public_key,'-_','+/')||'=','base64'),'base64')=translate(public_key,'-_','+/')||'='),
 UNIQUE(source_id,key_id),UNIQUE(public_key)
);
CREATE TABLE p11.rental_cleanup_inspection_source_revocations(
 id p11.entity_id PRIMARY KEY,
 source_digest p11.sha256_hex NOT NULL UNIQUE REFERENCES p11.rental_cleanup_inspection_sources(source_digest),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 reason_code text NOT NULL CHECK(reason_code IN('SOURCE_KEY_COMPROMISED','INSPECTION_SOURCE_WITHDRAWN')),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response jsonb NOT NULL CHECK(jsonb_typeof(safe_response)='object'),
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id()
);
CREATE TABLE p11.rental_cleanup_inspections(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL,
 report_id p11.entity_id NOT NULL,evidence_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.evidence(id),
 source_digest p11.sha256_hex NOT NULL REFERENCES p11.rental_cleanup_inspection_sources(source_digest),
 observer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 evidence_type text NOT NULL CHECK(evidence_type IN('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED')),
 bundle_raw bytea NOT NULL CHECK(octet_length(bundle_raw) BETWEEN 1 AND 32768),
 bundle_digest p11.sha256_hex NOT NULL,
 artifact_raw bytea NOT NULL CHECK(octet_length(artifact_raw) BETWEEN 1 AND 8192),
 artifact_sha256 p11.sha256_hex NOT NULL,all_clear boolean NOT NULL,
 observed_at timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 submitted_by p11.entity_id NOT NULL REFERENCES p11.users(id),submitted_at timestamptz NOT NULL,
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response jsonb NOT NULL CHECK(jsonb_typeof(safe_response)='object'),
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(report_id,session_id) REFERENCES p11.rental_cleanup_reports(id,session_id),
 CHECK(observer_id=submitted_by),CHECK(valid_until>observed_at AND valid_until<=observed_at+interval '1 hour'),
 CHECK(bundle_digest=encode(sha256(bundle_raw),'hex') AND request_digest=bundle_digest),
 CHECK(artifact_sha256=encode(sha256(artifact_raw),'hex')),
 UNIQUE(id,session_id)
);
CREATE INDEX rental_cleanup_inspection_session ON p11.rental_cleanup_inspections(session_id,id);
CREATE INDEX rental_cleanup_inspection_report ON p11.rental_cleanup_inspections(report_id,evidence_type);
CREATE TABLE p11.rental_cleanup_inspection_actions(
 id p11.entity_id PRIMARY KEY,inspection_id p11.entity_id NOT NULL REFERENCES p11.rental_cleanup_inspections(id),
 version integer NOT NULL CHECK(version BETWEEN 2 AND 2147483647),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('APPROVED','REJECTED','REVOKED')),
 reason_code text NOT NULL,
 witnesses_reviewed boolean NOT NULL,
 bundle_digest p11.sha256_hex NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response jsonb NOT NULL CHECK(jsonb_typeof(safe_response)='object'),
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(inspection_id,version),
 CHECK((decision='APPROVED' AND reason_code='INDEPENDENT_PHYSICAL_CHECK_CONFIRMED' AND witnesses_reviewed) OR
 (decision='REJECTED' AND reason_code IN('INSUFFICIENT_WITNESSES','SCOPE_MISMATCH','SOURCE_UNAVAILABLE') AND NOT witnesses_reviewed) OR
 (decision='REVOKED' AND reason_code IN('EVIDENCE_WITHDRAWN','WITNESS_INTEGRITY_UNRESOLVED') AND NOT witnesses_reviewed))
);
CREATE TRIGGER rental_inspection_source_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_inspection_sources FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_inspection_source_revoke_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_inspection_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_inspection_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_inspections FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_inspection_action_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_inspection_actions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_independent_operator(uid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id
 WHERE u.id=uid AND u.state='ACTIVE' AND g.role_code='OPERATOR' AND g.scope_ref='self'
 AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>at_time))
$$;
CREATE FUNCTION p11.guard_rental_inspection_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE j jsonb;
BEGIN
 j:=convert_from(NEW.source_raw,'UTF8')::jsonb;
 IF EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=NEW.public_key) OR (j->>'profile_id'='P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1' AND j->>'method'='MANUAL_PHYSICAL_INSPECTION_1'
 AND j->>'source_id'=NEW.source_id AND j->>'key_id'=NEW.key_id AND j->>'observer_id'=NEW.observer_id
 AND j->>'provisioned_by'=NEW.provisioned_by AND j->>'provisioning_digest'~'^[a-f0-9]{64}$'
 AND j->>'public_key'=NEW.public_key AND j->>'resource_id'=NEW.resource_id
 AND j->>'kernel_environment_digest'=NEW.kernel_environment_digest
 AND (j->>'valid_from')::timestamptz=NEW.valid_from AND (j->>'valid_until')::timestamptz=NEW.valid_until) IS NOT TRUE THEN
 RAISE EXCEPTION 'inspection source must retain independently provisioned exact public metadata';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_inspection_source_guard BEFORE INSERT ON p11.rental_cleanup_inspection_sources FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_inspection_source();

CREATE FUNCTION p11.guard_rental_inspection_source_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s p11.rental_cleanup_inspection_sources%ROWTYPE;seller p11.entity_id;
BEGIN
 SELECT * INTO STRICT s FROM p11.rental_cleanup_inspection_sources WHERE source_digest=NEW.source_digest FOR UPDATE;
 SELECT seller_id INTO STRICT seller FROM p11.resources WHERE id=s.resource_id;
 IF EXISTS(SELECT 1 FROM p11.rental_cleanup_inspections i JOIN p11.rental_cleanup_reports r ON r.id=i.report_id WHERE i.source_digest=s.source_digest AND r.buyer_id=NEW.actor_id) OR NEW.actor_id IN(s.observer_id,s.provisioned_by,seller) OR NOT p11.rental_independent_operator(NEW.actor_id,clock_timestamp())
 OR NEW.created_at>clock_timestamp() OR NEW.writer_xact<>pg_current_xact_id()
 OR (NEW.safe_response->>'revocation_id'=NEW.id AND NEW.safe_response->>'source_digest'=NEW.source_digest
 AND NEW.safe_response->'revoked'='true'::jsonb AND (NEW.safe_response->>'created_at')::timestamptz=NEW.created_at) IS NOT TRUE THEN
 RAISE EXCEPTION 'independent current inspection source revocation required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_inspection_source_revoke_guard BEFORE INSERT ON p11.rental_cleanup_inspection_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_inspection_source_revocation();
CREATE FUNCTION p11.check_rental_inspection_source_revocation_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM p11.outbox_events e WHERE e.aggregate_type='RENTAL_INSPECTION_SOURCE' AND e.aggregate_id=NEW.id
 AND e.aggregate_version=1 AND e.event_type='RentalInspectionSourceRevoked' AND e.safe_payload->>'source_digest'=NEW.source_digest
 AND e.safe_payload->>'revocation_id'=NEW.id) THEN RAISE EXCEPTION 'inspection source revocation and event must commit together';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_inspection_source_revoke_atomic AFTER INSERT ON p11.rental_cleanup_inspection_source_revocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_inspection_source_revocation_atomic();

-- Current source and all three distinct accountable people, bounded to the
-- original report, not merely to a seller/device label.
CREATE FUNCTION p11.rental_inspection_current(iid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspections i
 JOIN p11.rental_cleanup_inspection_sources src ON src.source_digest=i.source_digest
 JOIN p11.rental_cleanup_reports r ON r.id=i.report_id
 JOIN p11.rental_authority_contexts c ON c.session_id=r.session_id
 JOIN p11.evidence e ON e.id=i.evidence_id
 WHERE i.id=iid AND e.decision='APPROVED' AND i.all_clear AND i.submitted_at>=r.reported_at
 AND i.observed_at>=r.reported_at AND i.observed_at<=at_time AND i.valid_until>at_time
 AND src.valid_from<=i.observed_at AND src.valid_from<=at_time AND src.valid_until>=i.valid_until AND src.valid_until>at_time
 AND NOT EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=src.public_key)
 AND src.resource_id=r.resource_id AND src.kernel_environment_digest=c.kernel_environment_digest
 AND src.observer_id=i.observer_id AND i.submitted_by=i.observer_id
 AND i.observer_id NOT IN(r.buyer_id,r.seller_id) AND src.provisioned_by NOT IN(r.buyer_id,r.seller_id)
 AND e.reviewed_by NOT IN(r.buyer_id,r.seller_id,i.observer_id,src.provisioned_by)
 AND p11.rental_independent_operator(i.observer_id,at_time) AND p11.rental_independent_operator(src.provisioned_by,at_time)
 AND p11.rental_independent_operator(e.reviewed_by,at_time)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations x WHERE x.source_digest=src.source_digest)
 AND EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_actions a WHERE a.inspection_id=i.id
 AND a.version=(SELECT max(version) FROM p11.rental_cleanup_inspection_actions WHERE inspection_id=i.id)
 AND a.decision='APPROVED' AND a.actor_id=e.reviewed_by AND a.witnesses_reviewed AND a.bundle_digest=i.bundle_digest))
$$;


-- Structural witness closure supplements service-side canonical Ed25519 checks.
CREATE FUNCTION p11.rental_inspection_witnesses_valid(bundle jsonb,kind text) RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE a jsonb;c jsonb;w jsonb;wire text;h text;last_hash text:='';last_needed text;needed text;codes text[];idx integer:=0;total integer:=0;seen text[]:=ARRAY[]::text[];
BEGIN
 a:=(bundle->>'artifact_utf8')::jsonb;
 IF kind='RENTAL_WORK_STOPPED' THEN codes:=ARRAY['ORIGINAL_REQUESTS_JOINED','FUTURE_STARTS_REVOKED'];
 ELSIF kind='RENTAL_RESIDUALS_CLEARED' THEN codes:=ARRAY['ORIGINAL_WORKSPACE_CLEARED','ORIGINAL_CONTENT_KEYS_HANDLED'];ELSE RETURN false;END IF;
 IF jsonb_typeof(a->'checks') IS DISTINCT FROM 'array' OR jsonb_array_length(a->'checks')<>2 OR jsonb_typeof(bundle->'witnesses_utf8') IS DISTINCT FROM 'array' OR jsonb_array_length(bundle->'witnesses_utf8') NOT BETWEEN 2 AND 8 THEN RETURN false;END IF;
 FOR c IN SELECT value FROM jsonb_array_elements(a->'checks') LOOP
  idx:=idx+1;last_needed:='';
  IF (c->>'check_code'=codes[idx] AND c->>'outcome' IN('CONFIRMED_CLEAR','UNRESOLVED') AND jsonb_typeof(c->'witness_sha256')='array' AND jsonb_array_length(c->'witness_sha256') BETWEEN 1 AND 8) IS NOT TRUE THEN RETURN false;END IF;
  FOR needed IN SELECT value FROM jsonb_array_elements_text(c->'witness_sha256') LOOP
   IF needed!~'^[a-f0-9]{64}$' OR needed<=last_needed OR needed=ANY(seen) THEN RETURN false;END IF;
   last_needed:=needed;seen:=array_append(seen,needed);total:=total+1;
  END LOOP;
 END LOOP;
 IF total<>jsonb_array_length(bundle->'witnesses_utf8') THEN RETURN false;END IF;
 FOR wire IN SELECT value FROM jsonb_array_elements_text(bundle->'witnesses_utf8') LOOP
  IF octet_length(convert_to(wire,'UTF8'))>4096 THEN RETURN false;END IF;
  w:=wire::jsonb;h:=encode(sha256(convert_to(wire,'UTF8')),'hex');
  IF h<=last_hash OR NOT(h=ANY(seen)) OR (w->>'profile_id'='P11_RENTAL_MANUAL_CHECK_WITNESS_1' AND w->'scope'=a->'scope'
   AND w->>'observer_id'=a->>'observer_id' AND w->>'observed_at'=a->>'observed_at'
   AND w->>'physical_record_ref'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$'
   AND EXISTS(SELECT 1 FROM jsonb_array_elements(a->'checks') x WHERE x->>'check_code'=w->>'check_code' AND x->>'outcome'=w->>'outcome' AND x->'witness_sha256' ? h)) IS NOT TRUE THEN RETURN false;END IF;
  last_hash:=h;
 END LOOP;
 RETURN true;
END $$;

CREATE FUNCTION p11.guard_rental_cleanup_inspection() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r p11.rental_cleanup_reports%ROWTYPE;src p11.rental_cleanup_inspection_sources%ROWTYPE;
 s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;e p11.evidence%ROWTYPE;
 bundle jsonb;st jsonb;a jsonb;scope jsonb;expected jsonb;allclear boolean;
BEGIN
 SELECT * INTO STRICT r FROM p11.rental_cleanup_reports WHERE id=NEW.report_id AND session_id=NEW.session_id;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=r.session_id FOR UPDATE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=s.id;
 SELECT * INTO STRICT src FROM p11.rental_cleanup_inspection_sources WHERE source_digest=NEW.source_digest FOR SHARE;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=NEW.evidence_id;
 bundle:=convert_from(NEW.bundle_raw,'UTF8')::jsonb;st:=bundle->'statement';a:=convert_from(NEW.artifact_raw,'UTF8')::jsonb;
 scope:=jsonb_build_object('original',r.safe_response->'scope','report_id',r.id,'report_digest',r.request_digest,
 'cleanup_manifest_hash',r.cleanup_manifest_hash,'reported_at',st#>>'{scope,reported_at}');
 expected:=jsonb_build_object('profile_id','P11_RENTAL_CLEANUP_EVIDENCE_1','session_id',r.session_id,'order_id',r.order_id,
 'buyer_id',r.buyer_id,'seller_id',r.seller_id,'device_id',r.device_id,'resource_id',r.resource_id,
 'resource_lock_generation',r.resource_lock_generation::text,'environment_revision',c.environment_revision,
 'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',r.execution_manifest_hash,
 'cleanup_manifest_hash',r.cleanup_manifest_hash,'report_id',r.id,'report_digest',r.request_digest,
 'inspection_id',NEW.id,'inspection_source_digest',src.source_digest);
 SELECT bool_and(x->>'outcome'='CONFIRMED_CLEAR') INTO allclear FROM jsonb_array_elements(a->'checks') x;
 IF s.state<>'CLEANING' OR s.cleanup_state<>'PENDING' OR s.version<>r.submitted_session_version
 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.observed_at<r.reported_at OR NEW.observed_at>NEW.submitted_at OR NEW.submitted_at>clock_timestamp()
 OR NEW.valid_until<=NEW.submitted_at OR src.valid_from>NEW.observed_at OR src.valid_until<NEW.valid_until
 OR src.resource_id<>r.resource_id OR src.kernel_environment_digest<>c.kernel_environment_digest
 OR NEW.observer_id<>src.observer_id OR NEW.observer_id IN(r.buyer_id,r.seller_id) OR src.provisioned_by IN(r.buyer_id,r.seller_id)
 OR NOT p11.rental_independent_operator(src.observer_id,clock_timestamp()) OR NOT p11.rental_independent_operator(src.provisioned_by,clock_timestamp())
 OR EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations x WHERE x.source_digest=src.source_digest)
 OR (st->>'profile_id'='P11_RENTAL_CLEANUP_INSPECTION_ED25519_1' AND st->>'inspection_id'=NEW.id
 AND st->>'source_id'=src.source_id AND st->>'key_id'=src.key_id AND st->>'source_digest'=src.source_digest
 AND st->>'observer_id'=NEW.observer_id AND st->>'evidence_type'=NEW.evidence_type
 AND st->>'method'='MANUAL_PHYSICAL_INSPECTION_1' AND st->'scope'=scope
 AND (st#>>'{scope,reported_at}')::timestamptz=r.reported_at
 AND (st->>'observed_at')::timestamptz=NEW.observed_at AND (st->>'valid_until')::timestamptz=NEW.valid_until
 AND st->>'artifact_sha256'=NEW.artifact_sha256 AND st->>'signature'~'^[A-Za-z0-9_-]{86}$'
 AND convert_to(bundle->>'artifact_utf8','UTF8')=NEW.artifact_raw
 AND a->>'profile_id'='P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1' AND a->>'method'='MANUAL_PHYSICAL_INSPECTION_1'
 AND a->'scope'=scope AND a->>'observer_id'=NEW.observer_id AND a->>'observed_at'=st->>'observed_at'
 AND jsonb_array_length(a->'checks')=2 AND jsonb_array_length(bundle->'witnesses_utf8') BETWEEN 2 AND 8
 AND NEW.all_clear=allclear AND p11.rental_inspection_witnesses_valid(bundle,NEW.evidence_type)) IS NOT TRUE
 OR ROW(e.evidence_type,e.seller_id,e.device_id,e.content_ref,e.digest,e.decision,e.reviewed_by,e.valid_from,e.valid_until,e.created_at)
 IS DISTINCT FROM ROW(NEW.evidence_type,r.seller_id,r.device_id,'P11_RENTAL_INSPECTION:'||NEW.id,NEW.artifact_sha256,'PENDING'::text,NULL::p11.entity_id,NEW.observed_at,NEW.valid_until,NEW.submitted_at)
 OR e.scope_snapshot IS DISTINCT FROM expected
 OR (NEW.safe_response->>'profile_id'='P11_RENTAL_CLEANUP_INSPECTION_VIEW_1' AND NEW.safe_response->>'inspection_id'=NEW.id
 AND NEW.safe_response->>'session_id'=r.session_id AND NEW.safe_response->>'report_id'=r.id
 AND NEW.safe_response->>'evidence_id'=NEW.evidence_id AND NEW.safe_response->'version'='1'::jsonb
 AND NEW.safe_response->>'state'='PENDING' AND NEW.safe_response->>'bundle_digest'=NEW.bundle_digest
 AND NEW.safe_response->'statement'=st AND NEW.safe_response->'artifact'=a AND NEW.safe_response->'witnesses'=(SELECT jsonb_agg(value::jsonb ORDER BY ord) FROM jsonb_array_elements_text(bundle->'witnesses_utf8') WITH ORDINALITY x(value,ord))
 AND NEW.safe_response->'source'=convert_from(src.source_raw,'UTF8')::jsonb
 AND NEW.safe_response->>'submitted_by'=NEW.submitted_by AND NEW.safe_response->'physical_released'='false'::jsonb
 AND NEW.safe_response->'budget_released'='false'::jsonb AND (NEW.safe_response->>'updated_at')::timestamptz=NEW.submitted_at) IS NOT TRUE THEN
 RAISE EXCEPTION 'original signed bounded inspection, pending evidence and independent source must match';END IF;
 IF (SELECT count(*) FROM p11.rental_cleanup_inspections WHERE report_id=r.id)>=32 THEN RAISE EXCEPTION 'cleanup inspection report capacity reached';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_cleanup_inspection_guard BEFORE INSERT ON p11.rental_cleanup_inspections FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_cleanup_inspection();

CREATE FUNCTION p11.guard_rental_inspection_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE i p11.rental_cleanup_inspections%ROWTYPE;src p11.rental_cleanup_inspection_sources%ROWTYPE;
 e p11.evidence%ROWTYPE;r p11.rental_cleanup_reports%ROWTYPE;s p11.rental_sessions%ROWTYPE;v integer;last_review p11.entity_id;
BEGIN
 SELECT * INTO STRICT i FROM p11.rental_cleanup_inspections WHERE id=NEW.inspection_id FOR UPDATE;
 SELECT * INTO STRICT src FROM p11.rental_cleanup_inspection_sources WHERE source_digest=i.source_digest FOR SHARE;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=i.evidence_id FOR UPDATE;
 SELECT * INTO STRICT r FROM p11.rental_cleanup_reports WHERE id=i.report_id;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=r.session_id;
 SELECT COALESCE(max(version),1) INTO v FROM p11.rental_cleanup_inspection_actions WHERE inspection_id=i.id;
 last_review:=CASE WHEN NEW.decision='REVOKED' THEN e.reviewed_by ELSE NEW.actor_id END;
 IF NEW.version<>v+1 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.created_at<i.submitted_at OR NEW.created_at>clock_timestamp()
 OR NEW.actor_id IN(i.observer_id,src.provisioned_by,r.buyer_id,r.seller_id)
 OR NOT p11.rental_independent_operator(NEW.actor_id,clock_timestamp()) OR NEW.bundle_digest<>i.bundle_digest
 OR (NEW.decision='REVOKED' AND e.decision NOT IN('APPROVED','REJECTED'))
 OR (NEW.decision<>'REVOKED' AND e.decision<>'PENDING')
 OR (NEW.decision='APPROVED' AND (NOT i.all_clear OR s.state<>'CLEANING' OR s.version<>r.submitted_session_version
 OR i.valid_until<=clock_timestamp() OR src.valid_until<=clock_timestamp()
 OR NOT p11.rental_independent_operator(src.observer_id,clock_timestamp()) OR NOT p11.rental_independent_operator(src.provisioned_by,clock_timestamp())
 OR EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations x WHERE x.source_digest=src.source_digest)))
 OR (NEW.safe_response->>'inspection_id'=i.id AND NEW.safe_response->>'session_id'=i.session_id
 AND NEW.safe_response->>'report_id'=i.report_id AND NEW.safe_response->>'evidence_id'=i.evidence_id
 AND (NEW.safe_response->>'version')::integer=NEW.version AND NEW.safe_response->>'state'=NEW.decision
 AND NEW.safe_response->>'bundle_digest'=i.bundle_digest AND NEW.safe_response->>'reviewed_by'=last_review
 AND NEW.safe_response->'statement'=i.safe_response->'statement' AND NEW.safe_response->'artifact'=i.safe_response->'artifact'
 AND NEW.safe_response->'witnesses'=i.safe_response->'witnesses' AND NEW.safe_response->'source'=i.safe_response->'source'
 AND NEW.safe_response->'physical_released'='false'::jsonb AND NEW.safe_response->'budget_released'='false'::jsonb
 AND (NEW.safe_response->>'updated_at')::timestamptz=NEW.created_at) IS NOT TRUE THEN
 RAISE EXCEPTION 'current distinct reviewer and immutable original inspection decision required';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_inspection_action_guard BEFORE INSERT ON p11.rental_cleanup_inspection_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_inspection_action();

CREATE FUNCTION p11.guard_inspection_evidence_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE i p11.rental_cleanup_inspections%ROWTYPE;a p11.rental_cleanup_inspection_actions%ROWTYPE;
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.evidence_type IN('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED') AND (NEW.decision<>'PENDING' OR NEW.reviewed_by IS NOT NULL OR NEW.content_ref NOT LIKE 'P11_RENTAL_INSPECTION:%') THEN RAISE EXCEPTION 'cleanup evidence must begin with original pending signed inspection';END IF;
  RETURN NEW;
 END IF;
 IF OLD.evidence_type NOT IN('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED') THEN
  IF TG_OP='UPDATE' AND NEW.evidence_type IN('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED') THEN RAISE EXCEPTION 'cannot convert other evidence to cleanup inspection';END IF;
  IF TG_OP='DELETE' THEN RETURN OLD;ELSE RETURN NEW;END IF;
 END IF;
 -- Legacy rows have no authenticated source/witnesses: retain them, but they can
 -- no longer authorize cleanup through the validator below.
 SELECT * INTO i FROM p11.rental_cleanup_inspections WHERE evidence_id=OLD.id;
 IF NOT FOUND THEN RAISE EXCEPTION 'legacy cleanup evidence requires explicit original import; no mutation';END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'inspection evidence cannot be deleted';END IF;
 SELECT * INTO STRICT a FROM p11.rental_cleanup_inspection_actions WHERE inspection_id=i.id ORDER BY version DESC LIMIT 1;
 IF ROW(NEW.id,NEW.evidence_type,NEW.seller_id,NEW.device_id,NEW.content_ref,NEW.digest,NEW.scope_snapshot,NEW.valid_from,NEW.valid_until,NEW.created_at)
 IS DISTINCT FROM ROW(OLD.id,OLD.evidence_type,OLD.seller_id,OLD.device_id,OLD.content_ref,OLD.digest,OLD.scope_snapshot,OLD.valid_from,OLD.valid_until,OLD.created_at)
 OR a.writer_xact<>pg_current_xact_id() OR NEW.decision<>a.decision
 OR NEW.reviewed_by IS DISTINCT FROM CASE WHEN a.decision='REVOKED' THEN OLD.reviewed_by ELSE a.actor_id END THEN
 RAISE EXCEPTION 'inspection evidence changes require original immutable same-transaction action';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER inspection_evidence_mutation BEFORE INSERT OR UPDATE OR DELETE ON p11.evidence FOR EACH ROW EXECUTE FUNCTION p11.guard_inspection_evidence_mutation();

CREATE FUNCTION p11.check_cleanup_inspection_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE i p11.rental_cleanup_inspections%ROWTYPE;e p11.evidence%ROWTYPE;a p11.rental_cleanup_inspection_actions%ROWTYPE;
 v integer;actor p11.entity_id;state_name text;action_name text;is_submission boolean:=false;
BEGIN
 IF TG_TABLE_NAME='evidence' THEN
  IF NEW.evidence_type NOT IN('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED') THEN RETURN NEW;END IF;
  SELECT * INTO STRICT i FROM p11.rental_cleanup_inspections WHERE evidence_id=NEW.id;is_submission:=(TG_OP='INSERT');
 ELSE
  IF TG_TABLE_NAME='rental_cleanup_inspections' THEN SELECT * INTO STRICT i FROM p11.rental_cleanup_inspections WHERE id=NEW.id;is_submission:=true;
  ELSE SELECT * INTO STRICT i FROM p11.rental_cleanup_inspections WHERE id=NEW.inspection_id;END IF;
 END IF;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=i.evidence_id;
 IF is_submission THEN
  v:=1;actor:=i.submitted_by;state_name:='PENDING';action_name:='Submitted';
 ELSE
  SELECT * INTO STRICT a FROM p11.rental_cleanup_inspection_actions WHERE inspection_id=i.id ORDER BY version DESC LIMIT 1;
  v:=a.version;actor:=a.actor_id;state_name:=a.decision;action_name:=a.decision;
  IF a.writer_xact<>pg_current_xact_id() THEN RAISE EXCEPTION 'inspection decision must commit original evidence and event';END IF;
 END IF;
 IF e.decision<>state_name OR NOT EXISTS(SELECT 1 FROM p11.outbox_events x WHERE x.aggregate_type='RENTAL_CLEANUP_INSPECTION'
 AND x.aggregate_id=i.id AND x.aggregate_version=v AND x.event_type='RentalCleanupInspection'||action_name
 AND x.safe_payload->>'inspection_id'=i.id AND x.safe_payload->>'actor_id'=actor AND x.safe_payload->>'bundle_digest'=i.bundle_digest)
 OR(state_name='APPROVED' AND NOT p11.rental_inspection_current(i.id,clock_timestamp())) THEN
 RAISE EXCEPTION 'inspection, evidence, current provenance and original event must commit together';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER cleanup_inspection_atomic AFTER INSERT ON p11.rental_cleanup_inspections DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_cleanup_inspection_atomic();
CREATE CONSTRAINT TRIGGER cleanup_inspection_action_atomic AFTER INSERT ON p11.rental_cleanup_inspection_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_cleanup_inspection_atomic();
CREATE CONSTRAINT TRIGGER cleanup_inspection_evidence_atomic AFTER INSERT OR UPDATE ON p11.evidence DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_cleanup_inspection_atomic();

CREATE OR REPLACE FUNCTION p11.rental_cleanup_evidence_valid(rid p11.entity_id,stopped p11.entity_id,residual p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT stopped IS NOT NULL AND residual IS NOT NULL AND stopped<>residual AND
 (SELECT count(*)=2 FROM p11.rental_cleanup_reports r
 CROSS JOIN(VALUES(stopped,'RENTAL_WORK_STOPPED'),(residual,'RENTAL_RESIDUALS_CLEARED')) needed(id,kind)
 JOIN p11.rental_cleanup_inspections i ON i.evidence_id=needed.id AND i.evidence_type=needed.kind AND i.report_id=r.id
 JOIN p11.evidence e ON e.id=i.evidence_id
 WHERE r.id=rid AND e.seller_id=r.seller_id AND e.device_id=r.device_id
 AND p11.rental_inspection_current(i.id,at_time))
$$;
