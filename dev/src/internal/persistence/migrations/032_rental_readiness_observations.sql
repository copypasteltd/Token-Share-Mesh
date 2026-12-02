-- R026 RRP SOURCE_ONLY / UNAPPLIED. Never rewrite 001--031.
-- A triple-signed connection observation is not hardware attestation, a paid
-- interval, a task success, a funds fact, or permission to release any owner.
CREATE TABLE p11.rental_readiness_sources(
 source_digest p11.sha256_hex PRIMARY KEY,source_id p11.entity_id NOT NULL,key_id p11.entity_id NOT NULL,
 observer_id p11.entity_id NOT NULL REFERENCES p11.users(id),provisioned_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 resource_id p11.entity_id NOT NULL REFERENCES p11.resources(id),kernel_environment_digest p11.sha256_hex NOT NULL,
 public_key text NOT NULL,device_public_key text NOT NULL,physical_digest p11.sha256_hex NOT NULL,certificate_digest p11.sha256_hex NOT NULL,
 source_raw bytea NOT NULL CHECK(octet_length(source_raw) BETWEEN 1 AND 4096),valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),UNIQUE(source_id,key_id),UNIQUE(public_key),
 CHECK(observer_id<>provisioned_by AND public_key<>device_public_key),
 CHECK(public_key~'^[A-Za-z0-9_-]{43}$' AND device_public_key~'^[A-Za-z0-9_-]{43}$'),
 CHECK(encode(decode(translate(public_key,'-_','+/')||'=','base64'),'base64')=translate(public_key,'-_','+/')||'='),
 CHECK(encode(decode(translate(device_public_key,'-_','+/')||'=','base64'),'base64')=translate(device_public_key,'-_','+/')||'='),
 CHECK(valid_until>valid_from AND valid_until<=valid_from+interval '366 days'),CHECK(source_digest=encode(sha256(source_raw),'hex'))
);
CREATE TABLE p11.rental_readiness_source_revocations(
 id p11.entity_id PRIMARY KEY,source_digest p11.sha256_hex NOT NULL UNIQUE REFERENCES p11.rental_readiness_sources(source_digest),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),reason_code text NOT NULL CHECK(reason_code IN('SOURCE_KEY_COMPROMISED','READINESS_SOURCE_WITHDRAWN')),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response jsonb NOT NULL,
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id()
);
CREATE TABLE p11.rental_readiness_challenges(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL REFERENCES p11.rental_sessions(id),
 source_digest p11.sha256_hex NOT NULL REFERENCES p11.rental_readiness_sources(source_digest),actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 session_version p11.counter NOT NULL CHECK(session_version BETWEEN 2 AND 2147483645),session_state text NOT NULL CHECK(session_state IN('PREPARING','READY_WAIT_BUYER')),
 challenge_raw bytea NOT NULL CHECK(octet_length(challenge_raw) BETWEEN 1 AND 8192),challenge_digest p11.sha256_hex NOT NULL,
 issued_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,created_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '30 seconds'),CHECK(challenge_digest=encode(sha256(challenge_raw),'hex')),
 UNIQUE(id,session_id,source_digest)
);
CREATE INDEX rental_ready_challenge_session ON p11.rental_readiness_challenges(session_id,id);
CREATE TABLE p11.rental_readiness_observations(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL REFERENCES p11.rental_sessions(id),
 challenge_id p11.entity_id NOT NULL UNIQUE,source_digest p11.sha256_hex NOT NULL REFERENCES p11.rental_readiness_sources(source_digest),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),evidence_type text NOT NULL CHECK(evidence_type IN('RENTAL_DEVICE_READY','RENTAL_BUYER_READY')),
 connection_evidence_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.evidence(id),readiness_evidence_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.evidence(id),
 bundle_raw bytea NOT NULL CHECK(octet_length(bundle_raw) BETWEEN 1 AND 24576),bundle_digest p11.sha256_hex NOT NULL,
 observed_at timestamptz NOT NULL,valid_until timestamptz NOT NULL,submitted_by p11.entity_id NOT NULL REFERENCES p11.users(id),submitted_at timestamptz NOT NULL,
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response jsonb NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(challenge_id,session_id,source_digest) REFERENCES p11.rental_readiness_challenges(id,session_id,source_digest),
 CHECK(connection_evidence_id<>readiness_evidence_id),CHECK(valid_until>observed_at AND submitted_at>=observed_at),
 CHECK(bundle_digest=encode(sha256(bundle_raw),'hex') AND bundle_digest=request_digest)
);
CREATE INDEX rental_ready_observation_session ON p11.rental_readiness_observations(session_id,id);
CREATE TABLE p11.rental_readiness_actions(
 id p11.entity_id PRIMARY KEY,observation_id p11.entity_id NOT NULL REFERENCES p11.rental_readiness_observations(id),
 version integer NOT NULL CHECK(version IN(2,3)),actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('APPROVED','REJECTED','REVOKED')),reason_code text NOT NULL,probe_reviewed boolean NOT NULL,
 bundle_digest p11.sha256_hex NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response jsonb NOT NULL,created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),UNIQUE(observation_id,version),
 CHECK((version=2 AND decision='APPROVED' AND reason_code='ORIGINAL_PREPARATION_PROBE_REVIEWED' AND probe_reviewed) OR
 (version=2 AND decision='REJECTED' AND reason_code IN('INSUFFICIENT_PROBE','ORIGINAL_SCOPE_MISMATCH','SOURCE_UNAVAILABLE') AND NOT probe_reviewed) OR
 (version=3 AND decision='REVOKED' AND reason_code IN('PROBE_WITHDRAWN','SOURCE_INTEGRITY_UNRESOLVED') AND NOT probe_reviewed))
);
CREATE TRIGGER rental_ready_source_immutable BEFORE UPDATE OR DELETE ON p11.rental_readiness_sources FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_ready_source_revocation_immutable BEFORE UPDATE OR DELETE ON p11.rental_readiness_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_ready_challenge_immutable BEFORE UPDATE OR DELETE ON p11.rental_readiness_challenges FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_ready_observation_immutable BEFORE UPDATE OR DELETE ON p11.rental_readiness_observations FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_ready_action_immutable BEFORE UPDATE OR DELETE ON p11.rental_readiness_actions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_ready_scope(sid p11.entity_id,actor p11.entity_id) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object('original',jsonb_build_object('session_id',c.session_id,'order_id',c.order_id,'buyer_id',c.buyer_id,
 'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,
 'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',c.manifest_hash),
 'connection_ref',c.connection_ref,'actor_id',actor) FROM p11.rental_authority_contexts c WHERE c.session_id=sid
$$;
CREATE FUNCTION p11.rental_ready_evidence_scope(sid p11.entity_id,actor p11.entity_id) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object('profile_id','P11_RENTAL_READINESS_EVIDENCE_1','session_id',c.session_id,'order_id',c.order_id,'buyer_id',c.buyer_id,
 'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,
 'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'manifest_hash',c.manifest_hash,
 'connection_ref',c.connection_ref,'actor_id',actor) FROM p11.rental_authority_contexts c WHERE c.session_id=sid
$$;
CREATE FUNCTION p11.rental_ready_source_current(digest p11.sha256_hex,sid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_sources src JOIN p11.rental_authority_contexts c ON c.session_id=sid
 JOIN p11.devices d ON d.id=c.device_id AND d.seller_id=c.seller_id
 WHERE src.source_digest=digest AND src.resource_id=c.resource_id AND src.kernel_environment_digest=c.kernel_environment_digest
 AND src.observer_id NOT IN(c.buyer_id,c.seller_id) AND src.provisioned_by NOT IN(c.buyer_id,c.seller_id)
 AND src.valid_from<=at_time AND src.valid_until>at_time AND p11.rental_independent_operator(src.observer_id,at_time)
 AND p11.rental_independent_operator(src.provisioned_by,at_time) AND d.identity_profile='ED25519_DEVICE_1' AND d.state<>'REVOKED'
 AND d.device_public_key=src.device_public_key AND NOT EXISTS(SELECT 1 FROM p11.devices x WHERE x.device_public_key=src.public_key)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_readiness_source_revocations x WHERE x.source_digest=digest))
$$;
CREATE FUNCTION p11.rental_readiness_current(oid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_observations o JOIN p11.rental_authority_contexts c ON c.session_id=o.session_id
 JOIN p11.rental_readiness_sources src ON src.source_digest=o.source_digest
 JOIN p11.evidence e ON e.id=o.connection_evidence_id JOIN p11.evidence r ON r.id=o.readiness_evidence_id
 WHERE o.id=oid AND o.observed_at<=at_time AND o.valid_until>at_time AND e.decision='APPROVED' AND r.decision='APPROVED'
 AND e.reviewed_by=r.reviewed_by AND e.reviewed_by NOT IN(c.buyer_id,c.seller_id,src.observer_id,src.provisioned_by)
 AND p11.rental_independent_operator(e.reviewed_by,at_time) AND p11.rental_ready_source_current(o.source_digest,o.session_id,at_time)
 AND e.valid_until=o.valid_until AND r.valid_until=o.valid_until AND e.digest=o.bundle_digest AND r.digest=o.bundle_digest
 AND EXISTS(SELECT 1 FROM p11.rental_readiness_actions a WHERE a.observation_id=o.id AND a.version=2 AND a.decision='APPROVED'
 AND a.actor_id=e.reviewed_by AND a.bundle_digest=o.bundle_digest)
 AND NOT EXISTS(SELECT 1 FROM p11.rental_readiness_actions a WHERE a.observation_id=o.id AND a.decision='REVOKED'))
$$;
CREATE FUNCTION p11.guard_rental_ready_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE j jsonb;
BEGIN
 j:=convert_from(NEW.source_raw,'UTF8')::jsonb;
 IF (j->>'profile_id'='P11_RENTAL_READINESS_SOURCE_1' AND j->>'source_id'=NEW.source_id AND j->>'key_id'=NEW.key_id
 AND j->>'observer_id'=NEW.observer_id AND j->>'provisioned_by'=NEW.provisioned_by AND j->>'provisioning_digest'~'^[a-f0-9]{64}$'
 AND j->>'resource_id'=NEW.resource_id AND j->>'kernel_environment_digest'=NEW.kernel_environment_digest
 AND j->>'physical_digest'=NEW.physical_digest AND j->>'endpoint_certificate_sha256'=NEW.certificate_digest
 AND j->>'public_key'=NEW.public_key AND j->>'device_public_key'=NEW.device_public_key
 AND (j->>'valid_from')::timestamptz=NEW.valid_from AND (j->>'valid_until')::timestamptz=NEW.valid_until) IS NOT TRUE
 OR EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=NEW.public_key) THEN RAISE EXCEPTION 'exact independent readiness source required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_source_guard BEFORE INSERT ON p11.rental_readiness_sources FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_source();
CREATE FUNCTION p11.guard_rental_ready_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE src p11.rental_readiness_sources%ROWTYPE;seller p11.entity_id;
BEGIN
 SELECT * INTO STRICT src FROM p11.rental_readiness_sources WHERE source_digest=NEW.source_digest FOR UPDATE;
 SELECT seller_id INTO STRICT seller FROM p11.resources WHERE id=src.resource_id;
 IF NEW.actor_id IN(src.observer_id,src.provisioned_by,seller) OR NOT p11.rental_independent_operator(NEW.actor_id,clock_timestamp())
 OR EXISTS(SELECT 1 FROM p11.rental_readiness_challenges x JOIN p11.rental_authority_contexts c ON c.session_id=x.session_id WHERE x.source_digest=src.source_digest AND c.buyer_id=NEW.actor_id)
 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.created_at>clock_timestamp()
 OR (NEW.safe_response->>'revocation_id'=NEW.id AND NEW.safe_response->>'source_digest'=NEW.source_digest AND NEW.safe_response->'revoked'='true'::jsonb
 AND (NEW.safe_response->>'created_at')::timestamptz=NEW.created_at) IS NOT TRUE THEN RAISE EXCEPTION 'distinct independent source revocation required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_revocation_guard BEFORE INSERT ON p11.rental_readiness_source_revocations FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_revocation();
CREATE FUNCTION p11.guard_rental_ready_challenge() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s p11.rental_sessions%ROWTYPE;src p11.rental_readiness_sources%ROWTYPE;j jsonb;until_time timestamptz;c p11.rental_authority_contexts%ROWTYPE;
BEGIN
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=NEW.session_id FOR UPDATE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=s.id;
 SELECT * INTO STRICT src FROM p11.rental_readiness_sources WHERE source_digest=NEW.source_digest FOR SHARE;
 j:=convert_from(NEW.challenge_raw,'UTF8')::jsonb;
 until_time:=CASE WHEN NEW.session_state='PREPARING' AND NEW.actor_id=c.seller_id THEN s.prepare_until
 WHEN NEW.session_state='READY_WAIT_BUYER' AND NEW.actor_id=c.buyer_id THEN least(s.prepare_until,s.buyer_ready_until) ELSE NULL END;
 IF until_time IS NULL OR NEW.session_state<>s.state OR NEW.session_version<>s.version OR NEW.created_by<>src.observer_id
 OR NEW.expires_at>until_time OR NEW.expires_at>src.valid_until OR NEW.issued_at>clock_timestamp() OR NEW.expires_at<=clock_timestamp()
 OR NOT p11.rental_ready_source_current(src.source_digest,s.id,clock_timestamp()) OR NEW.writer_xact<>pg_current_xact_id()
 OR (j->>'profile_id'='P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1' AND j->>'challenge_id'=NEW.id
 AND j->'scope'=p11.rental_ready_scope(s.id,NEW.actor_id) AND (j->>'session_version')::bigint=NEW.session_version
 AND j->>'session_state'=NEW.session_state AND j->>'source_digest'=src.source_digest AND j->>'endpoint_certificate_sha256'=src.certificate_digest
 AND (j->>'issued_at')::timestamptz=NEW.issued_at AND (j->>'expires_at')::timestamptz=NEW.expires_at
 AND j->>'issuer_key_id'~'^[A-Za-z][A-Za-z0-9_-]{2,127}$' AND j->>'signature'~'^[A-Za-z0-9_-]{86}$') IS NOT TRUE
 OR (SELECT count(*) FROM p11.rental_readiness_challenges WHERE session_id=s.id)>=64 THEN RAISE EXCEPTION 'original current bounded preparation challenge required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_challenge_guard BEFORE INSERT ON p11.rental_readiness_challenges FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_challenge();
CREATE FUNCTION p11.guard_rental_ready_observation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ch p11.rental_readiness_challenges%ROWTYPE;src p11.rental_readiness_sources%ROWTYPE;s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;
 b jsonb;reply jsonb;obs jsonb;kind text;expected jsonb;v p11.evidence%ROWTYPE;item record;
BEGIN
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=NEW.session_id FOR UPDATE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=s.id;
 SELECT * INTO STRICT ch FROM p11.rental_readiness_challenges WHERE id=NEW.challenge_id;
 SELECT * INTO STRICT src FROM p11.rental_readiness_sources WHERE source_digest=NEW.source_digest FOR SHARE;
 b:=convert_from(NEW.bundle_raw,'UTF8')::jsonb;reply:=b->'reply';obs:=b->'observation';kind:=CASE WHEN ch.session_state='PREPARING' THEN 'RENTAL_DEVICE_READY' ELSE 'RENTAL_BUYER_READY' END;
 expected:=p11.rental_ready_evidence_scope(s.id,ch.actor_id);
 IF ch.session_id<>s.id OR ch.source_digest<>src.source_digest OR ch.actor_id<>NEW.actor_id OR ch.session_state<>s.state OR ch.session_version<>s.version
 OR NEW.submitted_by<>src.observer_id OR NEW.evidence_type<>kind OR NEW.submitted_at>clock_timestamp() OR NEW.submitted_at>=ch.expires_at
 OR NEW.valid_until>least(s.prepare_until,CASE WHEN kind='RENTAL_BUYER_READY' THEN s.buyer_ready_until ELSE s.prepare_until END,src.valid_until)
 OR NEW.valid_until<clock_timestamp() OR NOT p11.rental_ready_source_current(src.source_digest,s.id,clock_timestamp()) OR NEW.writer_xact<>pg_current_xact_id()
 OR (b->'challenge'=convert_from(ch.challenge_raw,'UTF8')::jsonb AND reply->>'profile_id'='P11_RENTAL_PREPARED_REPLY_ED25519_1'
 AND reply->>'challenge_id'=ch.id AND reply->>'challenge_sha256'=ch.challenge_digest AND reply->'scope'=p11.rental_ready_scope(s.id,ch.actor_id)
 AND reply->>'physical_digest'=src.physical_digest AND reply->>'local_approval_digest'~'^[a-f0-9]{64}$'
 AND reply->>'local_generation'~'^[1-9][0-9]{0,18}$' AND (reply->>'local_generation')::numeric<=9223372036854775807
 AND reply->>'engine_kind'=convert_from(c.manifest_raw,'UTF8')::jsonb->>'engine_kind'
 AND reply->>'engine_release'=convert_from(c.manifest_raw,'UTF8')::jsonb->>'engine_release'
 AND reply->>'model_digest'=convert_from(c.manifest_raw,'UTF8')::jsonb->>'model_digest'
 AND reply->>'recipe_digest'=convert_from(c.manifest_raw,'UTF8')::jsonb->>'recipe_digest'
 AND (reply->>'observed_at')::timestamptz>=ch.issued_at AND (reply->>'observed_at')::timestamptz<ch.expires_at
 AND NEW.valid_until<=(reply->>'prepared_until')::timestamptz AND (reply->>'prepared_until')::timestamptz<=(reply->>'observed_at')::timestamptz+interval '2 minutes'
 AND obs->>'profile_id'='P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1' AND obs->>'observation_id'=NEW.id
 AND obs->>'observer_id'=src.observer_id AND obs->>'source_digest'=src.source_digest AND obs->>'challenge_sha256'=ch.challenge_digest
 AND obs->>'reply_sha256'~'^[a-f0-9]{64}$' AND obs->>'endpoint_certificate_sha256'=src.certificate_digest
 AND (obs->>'probe_started_at')::timestamptz>=ch.issued_at AND (obs->>'probe_completed_at')::timestamptz=NEW.observed_at
 AND NEW.observed_at>=(obs->>'probe_started_at')::timestamptz AND NEW.observed_at<=(obs->>'probe_started_at')::timestamptz+interval '5 seconds'
 AND NEW.observed_at>=(reply->>'observed_at')::timestamptz AND NEW.observed_at<ch.expires_at
 AND obs->>'signature'~'^[A-Za-z0-9_-]{86}$' AND reply->>'signature'~'^[A-Za-z0-9_-]{86}$') IS NOT TRUE THEN RAISE EXCEPTION 'original complete bounded triple-signed preparation observation required';END IF;
 FOR item IN SELECT x.evidence_id AS id,x.evidence_kind AS kind FROM (VALUES(NEW.connection_evidence_id,'RENTAL_CONNECTION'::text),(NEW.readiness_evidence_id,NEW.evidence_type)) AS x(evidence_id,evidence_kind) LOOP
  SELECT * INTO STRICT v FROM p11.evidence WHERE id=item.id;
  IF ROW(v.evidence_type,v.seller_id,v.device_id,v.content_ref,v.digest,v.decision,v.reviewed_by,v.valid_from,v.valid_until,v.created_at)
   IS DISTINCT FROM ROW(item.kind,c.seller_id,c.device_id,'P11_RENTAL_READINESS:'||NEW.id,NEW.bundle_digest,'PENDING'::text,NULL::p11.entity_id,NEW.observed_at,NEW.valid_until,NEW.submitted_at)
   OR v.scope_snapshot IS DISTINCT FROM expected THEN RAISE EXCEPTION 'pending original preparation evidence pair required';END IF;
 END LOOP;
 IF (NEW.safe_response->>'profile_id'='P11_RENTAL_READINESS_OBSERVATION_VIEW_1' AND NEW.safe_response->>'observation_id'=NEW.id
 AND NEW.safe_response->>'session_id'=s.id AND NEW.safe_response->>'actor_id'=NEW.actor_id AND NEW.safe_response->>'evidence_type'=kind
 AND NEW.safe_response->'version'='1'::jsonb AND NEW.safe_response->>'state'='PENDING' AND NOT(NEW.safe_response ? 'reviewed_by')
 AND NEW.safe_response->>'bundle_digest'=NEW.bundle_digest AND NEW.safe_response->'bundle'=b
 AND NEW.safe_response->'source'=convert_from(src.source_raw,'UTF8')::jsonb AND NEW.safe_response->>'connection_evidence_ref'=NEW.connection_evidence_id
 AND NEW.safe_response->>'readiness_evidence_ref'=NEW.readiness_evidence_id AND (NEW.safe_response->>'valid_until')::timestamptz=NEW.valid_until
 AND NEW.safe_response->>'submitted_by'=NEW.submitted_by AND (NEW.safe_response->>'updated_at')::timestamptz=NEW.submitted_at
 AND NEW.safe_response->'source_current'='true'::jsonb AND NEW.safe_response->'rental_started'='false'::jsonb AND NEW.safe_response->'budget_released'='false'::jsonb) IS NOT TRUE
 OR (SELECT count(*) FROM p11.rental_readiness_observations WHERE session_id=s.id)>=32 THEN RAISE EXCEPTION 'safe original pending preparation receipt required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_observation_guard BEFORE INSERT ON p11.rental_readiness_observations FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_observation();

CREATE FUNCTION p11.guard_rental_ready_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o p11.rental_readiness_observations%ROWTYPE;src p11.rental_readiness_sources%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;s p11.rental_sessions%ROWTYPE;
 e p11.evidence%ROWTYPE;r p11.evidence%ROWTYPE;v integer;reviewer p11.entity_id;ch p11.rental_readiness_challenges%ROWTYPE;
BEGIN
 SELECT * INTO STRICT o FROM p11.rental_readiness_observations WHERE id=NEW.observation_id FOR UPDATE;
 SELECT * INTO STRICT src FROM p11.rental_readiness_sources WHERE source_digest=o.source_digest FOR SHARE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=o.session_id;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=o.session_id;
 SELECT * INTO STRICT ch FROM p11.rental_readiness_challenges WHERE id=o.challenge_id;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=o.connection_evidence_id FOR UPDATE;
 SELECT * INTO STRICT r FROM p11.evidence WHERE id=o.readiness_evidence_id FOR UPDATE;
 SELECT COALESCE(max(version),1) INTO v FROM p11.rental_readiness_actions WHERE observation_id=o.id;
 reviewer:=CASE WHEN NEW.decision='REVOKED' THEN e.reviewed_by ELSE NEW.actor_id END;
 IF o.writer_xact=pg_current_xact_id() OR EXISTS(SELECT 1 FROM p11.rental_readiness_actions x WHERE x.observation_id=o.id AND x.writer_xact=pg_current_xact_id()) OR NEW.version<>v+1 OR e.decision<>r.decision OR e.reviewed_by IS DISTINCT FROM r.reviewed_by OR NEW.bundle_digest<>o.bundle_digest
 OR NEW.actor_id IN(c.buyer_id,c.seller_id,src.observer_id,src.provisioned_by) OR NOT p11.rental_independent_operator(NEW.actor_id,clock_timestamp())
 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.created_at<o.submitted_at OR NEW.created_at>clock_timestamp()
 OR (NEW.decision='REVOKED' AND e.decision NOT IN('APPROVED','REJECTED')) OR (NEW.decision<>'REVOKED' AND e.decision<>'PENDING')
 OR (NEW.decision='APPROVED' AND (s.version<>ch.session_version OR s.state<>ch.session_state OR o.valid_until<=clock_timestamp()
 OR NOT p11.rental_ready_source_current(src.source_digest,s.id,clock_timestamp())))
 OR NEW.safe_response - ARRAY['version','state','reviewed_by','updated_at','source_current'] IS DISTINCT FROM o.safe_response - ARRAY['version','state','reviewed_by','updated_at','source_current']
 OR ((NEW.safe_response->>'version')::integer=NEW.version AND NEW.safe_response->>'state'=NEW.decision AND NEW.safe_response->>'reviewed_by'=reviewer
 AND (NEW.safe_response->>'updated_at')::timestamptz=NEW.created_at AND jsonb_typeof(NEW.safe_response->'source_current')='boolean') IS NOT TRUE THEN RAISE EXCEPTION 'distinct current original preparation review required';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_action_guard BEFORE INSERT ON p11.rental_readiness_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_action();
CREATE FUNCTION p11.guard_rental_ready_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o p11.rental_readiness_observations%ROWTYPE;a p11.rental_readiness_actions%ROWTYPE;
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.evidence_type IN('RENTAL_CONNECTION','RENTAL_DEVICE_READY','RENTAL_BUYER_READY') AND (NEW.decision<>'PENDING' OR NEW.reviewed_by IS NOT NULL OR NEW.content_ref NOT LIKE 'P11_RENTAL_READINESS:%') THEN RAISE EXCEPTION 'readiness evidence must begin as a pending archived observation';END IF;RETURN NEW;
 END IF;
 SELECT * INTO o FROM p11.rental_readiness_observations WHERE connection_evidence_id=OLD.id OR readiness_evidence_id=OLD.id;
 IF NOT FOUND THEN
  IF TG_OP='UPDATE' AND (OLD.evidence_type IN('RENTAL_CONNECTION','RENTAL_DEVICE_READY','RENTAL_BUYER_READY') OR NEW.evidence_type IN('RENTAL_CONNECTION','RENTAL_DEVICE_READY','RENTAL_BUYER_READY')) AND NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'legacy readiness evidence cannot gain observation authority';END IF;
  IF TG_OP='DELETE' THEN RETURN OLD;END IF;RETURN NEW;
 END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'original readiness evidence cannot be deleted';END IF;
 SELECT * INTO STRICT a FROM p11.rental_readiness_actions WHERE observation_id=o.id AND writer_xact=pg_current_xact_id() ORDER BY version DESC LIMIT 1;
 IF to_jsonb(NEW)-ARRAY['decision','reviewed_by'] IS DISTINCT FROM to_jsonb(OLD)-ARRAY['decision','reviewed_by'] OR NEW.decision<>a.decision
 OR (a.decision<>'REVOKED' AND (OLD.decision<>'PENDING' OR NEW.reviewed_by IS DISTINCT FROM a.actor_id))
 OR (a.decision='REVOKED' AND (OLD.decision NOT IN('APPROVED','REJECTED') OR NEW.reviewed_by IS DISTINCT FROM OLD.reviewed_by)) THEN RAISE EXCEPTION 'readiness evidence changes need an immutable matching review action';END IF;RETURN NEW;
END $$;
CREATE TRIGGER rental_ready_evidence_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.evidence FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_ready_evidence();

CREATE FUNCTION p11.check_rental_ready_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o p11.rental_readiness_observations%ROWTYPE;a p11.rental_readiness_actions%ROWTYPE;e p11.evidence%ROWTYPE;r p11.evidence%ROWTYPE;
 src p11.rental_readiness_sources%ROWTYPE;ch p11.rental_readiness_challenges%ROWTYPE;v integer;decision text;actor p11.entity_id;action text;oid p11.entity_id;
BEGIN
 IF TG_TABLE_NAME='rental_readiness_source_revocations' THEN
  IF NOT p11.rental_independent_operator(NEW.actor_id,clock_timestamp()) OR NOT EXISTS(SELECT 1 FROM p11.outbox_events x WHERE x.aggregate_type='RENTAL_READY_SOURCE' AND x.aggregate_id=NEW.id AND x.aggregate_version=1 AND x.event_type='RentalReadinessSourceRevoked' AND x.safe_payload->>'source_digest'=NEW.source_digest AND x.safe_payload->>'revocation_id'=NEW.id) THEN RAISE EXCEPTION 'source revocation and event must commit together';END IF;RETURN NEW;
 ELSIF TG_TABLE_NAME='rental_readiness_challenges' THEN
  IF NOT p11.rental_ready_source_current(NEW.source_digest,NEW.session_id,clock_timestamp()) OR NEW.expires_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM p11.rental_sessions s WHERE s.id=NEW.session_id AND s.state=NEW.session_state AND s.version=NEW.session_version)
   OR NOT EXISTS(SELECT 1 FROM p11.outbox_events x WHERE x.aggregate_type='RENTAL_READY_CHALLENGE' AND x.aggregate_id=NEW.id AND x.aggregate_version=1 AND x.event_type='RentalReadinessChallengeIssued' AND x.safe_payload->>'challenge_digest'=NEW.challenge_digest) THEN RAISE EXCEPTION 'current original challenge and event must commit together';END IF;RETURN NEW;
 ELSIF TG_TABLE_NAME='evidence' THEN
  IF NEW.evidence_type NOT IN('RENTAL_CONNECTION','RENTAL_DEVICE_READY','RENTAL_BUYER_READY') THEN RETURN NEW;END IF;
  SELECT id INTO oid FROM p11.rental_readiness_observations WHERE connection_evidence_id=NEW.id OR readiness_evidence_id=NEW.id;
  IF NOT FOUND THEN RAISE EXCEPTION 'readiness evidence requires its original observation archive';END IF;
 ELSIF TG_TABLE_NAME='rental_readiness_actions' THEN oid:=NEW.observation_id;
 ELSE oid:=NEW.id;
 END IF;
 SELECT * INTO STRICT o FROM p11.rental_readiness_observations WHERE id=oid;
 SELECT * INTO STRICT e FROM p11.evidence WHERE id=o.connection_evidence_id;
 SELECT * INTO STRICT r FROM p11.evidence WHERE id=o.readiness_evidence_id;
 SELECT * INTO STRICT src FROM p11.rental_readiness_sources WHERE source_digest=o.source_digest;
 SELECT * INTO STRICT ch FROM p11.rental_readiness_challenges WHERE id=o.challenge_id;
 SELECT * INTO a FROM p11.rental_readiness_actions WHERE observation_id=o.id ORDER BY version DESC LIMIT 1;
 IF FOUND THEN v:=a.version;decision:=a.decision;actor:=a.actor_id;action:=a.decision;
 ELSE v:=1;decision:='PENDING';actor:=o.submitted_by;action:='Submitted';END IF;
 IF e.decision<>decision OR r.decision<>decision OR e.reviewed_by IS DISTINCT FROM r.reviewed_by
 OR (v=1 AND e.reviewed_by IS NOT NULL) OR (v=2 AND e.reviewed_by IS DISTINCT FROM a.actor_id)
 OR NOT p11.rental_independent_operator(actor,clock_timestamp())
 OR (decision='APPROVED' AND (NOT p11.rental_readiness_current(o.id,clock_timestamp()) OR NOT EXISTS(SELECT 1 FROM p11.rental_sessions s WHERE s.id=o.session_id AND s.version=ch.session_version AND s.state=ch.session_state)))
 OR NOT EXISTS(SELECT 1 FROM p11.outbox_events x WHERE x.aggregate_type='RENTAL_READY_OBSERVATION' AND x.aggregate_id=o.id AND x.aggregate_version=v AND x.event_type='RentalReadiness'||action AND x.safe_payload->>'observation_id'=o.id AND x.safe_payload->>'bundle_digest'=o.bundle_digest AND x.safe_payload->>'actor_id'=actor AND x.safe_payload->>'state'=decision)
 OR NOT EXISTS(SELECT 1 FROM p11.outbox_events x WHERE x.aggregate_type='RENTAL_READY_OBSERVATION' AND x.aggregate_id=o.id AND x.aggregate_version=1 AND x.event_type='RentalReadinessSubmitted') THEN RAISE EXCEPTION 'original readiness archive evidence pair review and event must commit together';END IF;
 IF TG_TABLE_NAME='rental_readiness_observations' OR (TG_TABLE_NAME='evidence' AND TG_OP='INSERT') THEN
  IF NOT p11.rental_ready_source_current(o.source_digest,o.session_id,clock_timestamp()) OR o.valid_until<=clock_timestamp() OR ch.expires_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM p11.rental_sessions s WHERE s.id=o.session_id AND s.version=ch.session_version AND s.state=ch.session_state) THEN RAISE EXCEPTION 'current original readiness submission required at commit';END IF;
 END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_ready_revocation_atomic AFTER INSERT ON p11.rental_readiness_source_revocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_atomic();
CREATE CONSTRAINT TRIGGER rental_ready_challenge_atomic AFTER INSERT ON p11.rental_readiness_challenges DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_atomic();
CREATE CONSTRAINT TRIGGER rental_ready_observation_atomic AFTER INSERT ON p11.rental_readiness_observations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_atomic();
CREATE CONSTRAINT TRIGGER rental_ready_action_atomic AFTER INSERT ON p11.rental_readiness_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_atomic();
CREATE CONSTRAINT TRIGGER rental_ready_evidence_atomic AFTER INSERT OR UPDATE ON p11.evidence DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_atomic();
CREATE FUNCTION p11.check_rental_ready_transition() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE d p11.rental_readiness_observations%ROWTYPE;b p11.rental_readiness_observations%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;j jsonb;
BEGIN
 IF NEW.authority_profile<>'P11_RENTAL_SESSION_AUTHORITY_1' OR NOT ((OLD.state='PREPARING' AND NEW.state='READY_WAIT_BUYER') OR (OLD.state='READY_WAIT_BUYER' AND NEW.state='ACTIVE')) THEN RETURN NEW;END IF;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.id;j:=NEW.authority_snapshot;
 SELECT * INTO STRICT d FROM p11.rental_readiness_observations WHERE session_id=NEW.id AND actor_id=c.seller_id AND evidence_type='RENTAL_DEVICE_READY'
 AND connection_evidence_id=j#>>'{device_ready,connection_evidence_ref}' AND readiness_evidence_id=j#>>'{device_ready,readiness_evidence_ref}';
 IF NOT p11.rental_readiness_current(d.id,clock_timestamp()) OR NOT EXISTS(SELECT 1 FROM p11.rental_readiness_challenges x WHERE x.id=d.challenge_id AND x.session_version=CASE WHEN NEW.state='READY_WAIT_BUYER' THEN OLD.version ELSE OLD.version-1 END AND x.session_state='PREPARING') THEN RAISE EXCEPTION 'new readiness transition requires authenticated current device observation';END IF;
 IF NEW.state='ACTIVE' THEN
  SELECT * INTO STRICT b FROM p11.rental_readiness_observations WHERE session_id=NEW.id AND actor_id=c.buyer_id AND evidence_type='RENTAL_BUYER_READY'
   AND connection_evidence_id=j#>>'{buyer_ready,connection_evidence_ref}' AND readiness_evidence_id=j#>>'{buyer_ready,readiness_evidence_ref}';
  IF NOT p11.rental_readiness_current(b.id,clock_timestamp()) OR NOT EXISTS(SELECT 1 FROM p11.rental_readiness_challenges x WHERE x.id=b.challenge_id AND x.session_version=OLD.version AND x.session_state='READY_WAIT_BUYER') OR NEW.started_at IS NULL OR NEW.started_at<greatest(d.observed_at,b.observed_at) THEN RAISE EXCEPTION 'paid clock needs both current original independent observations';END IF;
 END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_ready_transition_atomic AFTER UPDATE ON p11.rental_sessions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_ready_transition();
