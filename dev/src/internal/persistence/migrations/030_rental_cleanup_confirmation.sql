-- R026 RC SOURCE_ONLY, unapplied. Published 001--029 remain byte-identical.
-- Cryptographic device signatures are verified in the service; SQL additionally
-- binds retained context, independent evidence, history and exact physical CAS.
CREATE TABLE p11.rental_cleanup_reports(
 id p11.entity_id PRIMARY KEY,
 session_id p11.entity_id NOT NULL,
 order_id p11.entity_id NOT NULL,buyer_id p11.entity_id NOT NULL,seller_id p11.entity_id NOT NULL,
 device_id p11.entity_id NOT NULL,resource_id p11.entity_id NOT NULL,
 resource_lock_generation p11.counter NOT NULL CHECK(resource_lock_generation>0),
 execution_manifest_hash p11.sha256_hex NOT NULL,cleanup_manifest_hash p11.sha256_hex NOT NULL,
 expected_session_version bigint NOT NULL CHECK(expected_session_version BETWEEN 1 AND 2147483645),
 submitted_session_version bigint NOT NULL CHECK(submitted_session_version=expected_session_version+1),
 device_public_key text NOT NULL CHECK(device_public_key~'^[A-Za-z0-9_-]{43}$'),
 device_fingerprint p11.sha256_hex NOT NULL,
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 signed_request bytea NOT NULL CHECK(octet_length(signed_request) BETWEEN 1 AND 4096),
 safe_response jsonb NOT NULL CHECK(jsonb_typeof(safe_response)='object'),
 reported_at timestamptz NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(session_id,order_id) REFERENCES p11.rental_sessions(id,order_id),
 FOREIGN KEY(session_id,resource_id) REFERENCES p11.rental_sessions(id,resource_id),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 FOREIGN KEY(resource_id,device_id,seller_id) REFERENCES p11.resources(id,device_id,seller_id),
 CHECK(buyer_id<>seller_id),
 CHECK(request_digest=encode(sha256(signed_request),'hex')),
 CHECK(device_fingerprint=encode(sha256(decode(translate(device_public_key,'-_','+/')||'=','base64')),'hex')),
 CHECK(encode(decode(translate(device_public_key,'-_','+/')||'=','base64'),'base64')=translate(device_public_key,'-_','+/')||'='),
 UNIQUE(session_id,expected_session_version),UNIQUE(id,session_id)
);
CREATE TABLE p11.rental_cleanup_decisions(
 id p11.entity_id PRIMARY KEY,
 report_id p11.entity_id NOT NULL UNIQUE,session_id p11.entity_id NOT NULL,
 reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('CONFIRMED','REJECTED')),
 reason_code text NOT NULL CHECK(reason_code IN('ORIGINAL_CLEANUP_CORROBORATED','INSUFFICIENT_EVIDENCE','ORIGINAL_RESIDUALS_UNRESOLVED')),
 session_version bigint NOT NULL CHECK(session_version BETWEEN 3 AND 2147483647),
 stopped_evidence_ref p11.entity_id REFERENCES p11.evidence(id),
 residual_evidence_ref p11.entity_id REFERENCES p11.evidence(id),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response jsonb NOT NULL CHECK(jsonb_typeof(safe_response)='object'),
 decided_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 FOREIGN KEY(report_id,session_id) REFERENCES p11.rental_cleanup_reports(id,session_id),
 UNIQUE(session_id,session_version),UNIQUE(id,session_id),
 CHECK((decision='CONFIRMED' AND reason_code='ORIGINAL_CLEANUP_CORROBORATED' AND stopped_evidence_ref IS NOT NULL AND residual_evidence_ref IS NOT NULL AND stopped_evidence_ref<>residual_evidence_ref) OR
       (decision='REJECTED' AND reason_code IN('INSUFFICIENT_EVIDENCE','ORIGINAL_RESIDUALS_UNRESOLVED') AND stopped_evidence_ref IS NULL AND residual_evidence_ref IS NULL))
);
CREATE TRIGGER rental_cleanup_report_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_reports FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_cleanup_decision_immutable BEFORE UPDATE OR DELETE ON p11.rental_cleanup_decisions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_cleanup_evidence_valid(rid p11.entity_id,stopped p11.entity_id,residual p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT stopped IS NOT NULL AND residual IS NOT NULL AND stopped<>residual AND
 (SELECT count(*)=2 FROM p11.rental_cleanup_reports r JOIN p11.rental_authority_contexts c ON c.session_id=r.session_id
 CROSS JOIN (VALUES(stopped,'RENTAL_WORK_STOPPED'),(residual,'RENTAL_RESIDUALS_CLEARED')) expected(id,kind)
 JOIN p11.evidence e ON e.id=expected.id AND e.evidence_type=expected.kind
 JOIN p11.users u ON u.id=e.reviewed_by
 WHERE r.id=rid AND e.seller_id=r.seller_id AND e.device_id=r.device_id AND e.decision='APPROVED'
 AND e.scope_snapshot @> jsonb_build_object('profile_id','P11_RENTAL_CLEANUP_EVIDENCE_1','session_id',r.session_id,'order_id',r.order_id,'buyer_id',r.buyer_id,'seller_id',r.seller_id,'device_id',r.device_id,'resource_id',r.resource_id,
 'resource_lock_generation',r.resource_lock_generation::text,'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',r.execution_manifest_hash,'cleanup_manifest_hash',r.cleanup_manifest_hash,'report_id',r.id,'report_digest',r.request_digest)
 AND e.created_at>=r.reported_at AND e.valid_from<=at_time AND e.valid_until>at_time
 AND u.state='ACTIVE' AND u.id NOT IN(r.buyer_id,r.seller_id)
 AND EXISTS(SELECT 1 FROM p11.role_grants g WHERE g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>at_time)))
$$;

CREATE FUNCTION p11.guard_rental_cleanup_report() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s p11.rental_sessions%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;l p11.resource_locks%ROWTYPE;j jsonb;
BEGIN
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=NEW.session_id FOR UPDATE;
 SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=s.id;
 SELECT * INTO STRICT l FROM p11.resource_locks WHERE resource_id=s.resource_id;
 j:=convert_from(NEW.signed_request,'UTF8')::jsonb;
 IF s.authority_profile<>'P11_RENTAL_SESSION_AUTHORITY_1' OR s.state NOT IN('STOPPING','QUARANTINED') OR s.stopped_at IS NULL OR s.version<>NEW.expected_session_version OR
 ROW(NEW.order_id,NEW.buyer_id,NEW.seller_id,NEW.device_id,NEW.resource_id,NEW.resource_lock_generation,NEW.execution_manifest_hash) IS DISTINCT FROM ROW(c.order_id,c.buyer_id,c.seller_id,c.device_id,c.resource_id,c.resource_lock_generation,c.manifest_hash) OR
 l.owner_session_id IS DISTINCT FROM s.id OR l.owner_attempt_id IS NOT NULL OR l.lock_generation<>s.resource_lock_generation OR l.phase NOT IN('STOPPING','QUARANTINED') OR
 NEW.reported_at<s.stopped_at OR NEW.reported_at>clock_timestamp() OR NEW.writer_xact<>pg_current_xact_id() OR
 NOT EXISTS(SELECT 1 FROM p11.devices d WHERE d.id=NEW.device_id AND d.seller_id=NEW.seller_id AND d.identity_profile='ED25519_DEVICE_1' AND d.device_public_key=NEW.device_public_key AND d.auth_key_digest=NEW.device_fingerprint AND d.state NOT IN('REVOKED','RETIRED','QUARANTINED')) OR
 (j->>'signature_profile_id'='P11_RENTAL_DEVICE_CLEANUP_ED25519_1' AND (j->>'expected_version')::bigint=NEW.expected_session_version AND j->>'resource_lock_generation'=NEW.resource_lock_generation::text AND j->'work_stopped'='true'::jsonb AND j->'tokens_revoked'='true'::jsonb AND j->'workspace_cleared'='true'::jsonb AND j->>'cleanup_manifest_hash'=NEW.cleanup_manifest_hash AND j->>'signature'~'^[A-Za-z0-9_-]{86}$') IS NOT TRUE OR
 (NEW.safe_response->>'profile_id'='P11_RENTAL_CLEANUP_REPORT_1' AND NEW.safe_response->>'report_id'=NEW.id AND NEW.safe_response->>'verification_state'='PENDING' AND NEW.safe_response->>'cleanup_manifest_hash'=NEW.cleanup_manifest_hash AND NEW.safe_response->>'report_digest'=NEW.request_digest AND NEW.safe_response->'scope'=jsonb_build_object('session_id',s.id,'order_id',c.order_id,'buyer_id',c.buyer_id,'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',c.manifest_hash) AND (NEW.safe_response->>'reported_at')::timestamptz=NEW.reported_at AND NEW.safe_response->'physical_released'='false'::jsonb AND NEW.safe_response->'budget_released'='false'::jsonb AND NEW.safe_response#>>'{session,session_id}'=s.id AND (NEW.safe_response#>>'{session,version}')::bigint=NEW.submitted_session_version AND NEW.safe_response#>>'{session,state}'='CLEANING' AND NEW.safe_response#>>'{session,cleanup_state}'='PENDING') IS NOT TRUE THEN
 RAISE EXCEPTION 'cleanup assertion must retain the original stopped device, plan, generation and pending receipt';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_cleanup_report_guard BEFORE INSERT ON p11.rental_cleanup_reports FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_cleanup_report();

CREATE FUNCTION p11.guard_rental_cleanup_decision() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r p11.rental_cleanup_reports%ROWTYPE;s p11.rental_sessions%ROWTYPE;
BEGIN
 SELECT * INTO STRICT r FROM p11.rental_cleanup_reports WHERE id=NEW.report_id AND session_id=NEW.session_id;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=r.session_id FOR UPDATE;
 IF s.state<>'CLEANING' OR s.cleanup_state<>'PENDING' OR s.version<>r.submitted_session_version OR NEW.session_version<>s.version+1 OR NEW.writer_xact<>pg_current_xact_id() OR NEW.decided_at<r.reported_at OR NEW.decided_at>clock_timestamp() OR NEW.reviewer_id IN(r.buyer_id,r.seller_id) OR
 NOT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id WHERE u.id=NEW.reviewer_id AND u.state='ACTIVE' AND g.role_code='OPERATOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>NEW.decided_at)) OR
 EXISTS(SELECT 1 FROM p11.rental_access_grants WHERE session_id=s.id AND revoked_at IS NULL) OR
 (NEW.decision='CONFIRMED' AND p11.rental_cleanup_evidence_valid(r.id,NEW.stopped_evidence_ref,NEW.residual_evidence_ref,NEW.decided_at) IS NOT TRUE) OR
 (NEW.safe_response->>'profile_id'='P11_RENTAL_CLEANUP_REPORT_1' AND NEW.safe_response->>'report_id'=r.id AND NEW.safe_response->>'decision_id'=NEW.id AND NEW.safe_response->'scope'=r.safe_response->'scope' AND NEW.safe_response->>'verification_state'=NEW.decision AND NEW.safe_response->>'cleanup_manifest_hash'=r.cleanup_manifest_hash AND NEW.safe_response->>'report_digest'=r.request_digest AND NEW.safe_response->'physical_released'=to_jsonb(NEW.decision='CONFIRMED') AND NEW.safe_response->'budget_released'='false'::jsonb AND NEW.safe_response#>>'{session,session_id}'=s.id AND(NEW.safe_response#>>'{session,version}')::bigint=NEW.session_version AND NEW.safe_response#>>'{session,state}'=CASE WHEN NEW.decision='CONFIRMED' THEN 'CLOSED' ELSE 'QUARANTINED' END AND NEW.safe_response#>>'{session,cleanup_state}'=CASE WHEN NEW.decision='CONFIRMED' THEN 'ACKED' ELSE 'FAILED' END) IS NOT TRUE THEN
 RAISE EXCEPTION 'independent cleanup decision must bind current original report and corroborated evidence';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rental_cleanup_decision_guard BEFORE INSERT ON p11.rental_cleanup_decisions FOR EACH ROW EXECUTE FUNCTION p11.guard_rental_cleanup_decision();

CREATE OR REPLACE FUNCTION p11.retain_rental_physical_owner() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  IF OLD.owner_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM p11.rental_sessions s WHERE s.id=OLD.owner_session_id AND s.authority_profile='P11_RENTAL_SESSION_AUTHORITY_1') THEN RAISE EXCEPTION 'original rental physical owner cannot be deleted';END IF;
  RETURN OLD;
 END IF;
 IF OLD.owner_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM p11.rental_sessions s WHERE s.id=OLD.owner_session_id AND s.authority_profile='P11_RENTAL_SESSION_AUTHORITY_1') AND ROW(NEW.owner_session_id,NEW.owner_attempt_id,NEW.lock_generation) IS DISTINCT FROM ROW(OLD.owner_session_id,OLD.owner_attempt_id,OLD.lock_generation) THEN
  IF OLD.phase<>'CLEANING' OR NEW.phase<>'FREE' OR NEW.owner_session_id IS NOT NULL OR NEW.owner_attempt_id IS NOT NULL OR NEW.lock_generation<>OLD.lock_generation OR NEW.expires_at IS NOT NULL OR NEW.version<>OLD.version+1 OR
  NOT EXISTS(SELECT 1 FROM p11.rental_cleanup_decisions d JOIN p11.rental_cleanup_reports r ON r.id=d.report_id JOIN p11.rental_sessions s ON s.id=r.session_id
   WHERE r.session_id=OLD.owner_session_id AND r.resource_id=OLD.resource_id AND r.resource_lock_generation=OLD.lock_generation AND d.decision='CONFIRMED' AND d.writer_xact=pg_current_xact_id() AND s.version=d.session_version AND s.state='CLOSED' AND s.cleanup_state='ACKED' AND p11.rental_cleanup_evidence_valid(r.id,d.stopped_evidence_ref,d.residual_evidence_ref,clock_timestamp())) THEN
   RAISE EXCEPTION 'original rental physical release requires same-transaction independent cleanup confirmation';END IF;
 END IF;
 RETURN NEW;
END $$;

CREATE FUNCTION p11.check_rental_cleanup_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r p11.rental_cleanup_reports%ROWTYPE;d p11.rental_cleanup_decisions%ROWTYPE;s p11.rental_sessions%ROWTYPE;l p11.resource_locks%ROWTYPE;v bigint;actor p11.entity_id;state_name text;cleanup_name text;
BEGIN
 IF TG_TABLE_NAME='rental_cleanup_reports' THEN SELECT * INTO STRICT r FROM p11.rental_cleanup_reports WHERE id=NEW.id;v:=r.submitted_session_version;actor:=r.seller_id;state_name:='CLEANING';cleanup_name:='PENDING';
 ELSE SELECT * INTO STRICT d FROM p11.rental_cleanup_decisions WHERE id=NEW.id;SELECT * INTO STRICT r FROM p11.rental_cleanup_reports WHERE id=d.report_id;v:=d.session_version;actor:=d.reviewer_id;state_name:=CASE WHEN d.decision='CONFIRMED' THEN 'CLOSED' ELSE 'QUARANTINED' END;cleanup_name:=CASE WHEN d.decision='CONFIRMED' THEN 'ACKED' ELSE 'FAILED' END;END IF;
 SELECT * INTO STRICT s FROM p11.rental_sessions WHERE id=r.session_id;SELECT * INTO STRICT l FROM p11.resource_locks WHERE resource_id=r.resource_id;
 IF s.version<>v OR s.state<>state_name OR s.cleanup_state<>cleanup_name OR s.resource_lock_generation<>r.resource_lock_generation OR
 NOT EXISTS(SELECT 1 FROM p11.rental_session_history h JOIN p11.outbox_events e ON e.id=h.event_id WHERE h.session_id=s.id AND h.version=v AND h.actor_id=actor AND h.operation_id='recordRentalCleanup' AND h.writer_xact=pg_current_xact_id() AND convert_from(h.state_raw,'UTF8')::jsonb=s.authority_snapshot AND e.aggregate_id=s.id AND e.aggregate_version=v) OR
 EXISTS(SELECT 1 FROM p11.rental_access_grants WHERE session_id=s.id AND revoked_at IS NULL) THEN RAISE EXCEPTION 'cleanup report or decision must commit original session/history/event and revocation together';END IF;
 IF state_name='CLOSED' THEN
  IF p11.rental_cleanup_evidence_valid(r.id,d.stopped_evidence_ref,d.residual_evidence_ref,clock_timestamp()) IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id WHERE u.id=d.reviewer_id AND u.state='ACTIVE' AND u.id NOT IN(r.buyer_id,r.seller_id) AND g.role_code='OPERATOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp())) THEN RAISE EXCEPTION 'cleanup confirmation authority and evidence must remain valid at commit';END IF;
  IF l.phase<>'FREE' OR l.owner_session_id IS NOT NULL OR l.owner_attempt_id IS NOT NULL OR l.lock_generation<>r.resource_lock_generation THEN RAISE EXCEPTION 'confirmed cleanup must free only the original physical generation';END IF;
 ELSIF l.owner_session_id IS DISTINCT FROM s.id OR l.owner_attempt_id IS NOT NULL OR l.lock_generation<>r.resource_lock_generation OR l.phase<>state_name THEN RAISE EXCEPTION 'unconfirmed cleanup retains original physical owner';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_cleanup_report_atomic AFTER INSERT ON p11.rental_cleanup_reports DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_cleanup_atomic();
CREATE CONSTRAINT TRIGGER rental_cleanup_decision_atomic AFTER INSERT ON p11.rental_cleanup_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_cleanup_atomic();

CREATE FUNCTION p11.check_rental_cleanup_session() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.authority_profile<>'P11_RENTAL_SESSION_AUTHORITY_1' THEN RETURN NEW;END IF;
 IF NEW.state='CLOSED' AND NOT EXISTS(SELECT 1 FROM p11.rental_cleanup_decisions d WHERE d.session_id=NEW.id AND d.session_version=NEW.version AND d.decision='CONFIRMED' AND d.writer_xact=pg_current_xact_id()) THEN RAISE EXCEPTION 'closed rental requires same-transaction independent original cleanup';END IF;
 IF NEW.state='CLEANING' AND NOT EXISTS(SELECT 1 FROM p11.rental_cleanup_reports r WHERE r.session_id=NEW.id AND r.submitted_session_version=NEW.version AND r.writer_xact=pg_current_xact_id()) THEN RAISE EXCEPTION 'cleaning rental requires original signed pending report';END IF;
 IF OLD.state='CLEANING' AND NEW.state='QUARANTINED' AND NOT EXISTS(SELECT 1 FROM p11.rental_cleanup_decisions d WHERE d.session_id=NEW.id AND d.session_version=NEW.version AND d.decision='REJECTED' AND d.writer_xact=pg_current_xact_id()) THEN RAISE EXCEPTION 'cleanup rejection retains independent immutable decision';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER rental_cleanup_session_atomic AFTER UPDATE ON p11.rental_sessions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_rental_cleanup_session();
