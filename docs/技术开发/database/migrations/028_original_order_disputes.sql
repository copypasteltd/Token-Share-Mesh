-- R026 DS SOURCE_ONLY. Append after frozen 001--027; unapplied here.
CREATE TABLE p11.dispute_contexts (
 dispute_id p11.entity_id PRIMARY KEY REFERENCES p11.disputes(id),
 order_id p11.entity_id NOT NULL,
 buyer_id p11.entity_id NOT NULL,
 seller_id p11.entity_id NOT NULL,
 contract_hash p11.sha256_hex NOT NULL,
 policy_id p11.entity_id NOT NULL,
 policy_digest p11.sha256_hex NOT NULL,
 policy_raw jsonb NOT NULL CHECK(jsonb_typeof(policy_raw)='object'),
 opening_facts jsonb NOT NULL CHECK(jsonb_typeof(opening_facts)='object'),
 requested_resolution text NOT NULL CHECK(requested_resolution IN('REFUND','CORRECTION','EXPLANATION','OTHER')),
 assigned_to p11.entity_id REFERENCES p11.users(id),
 assignment_version integer NOT NULL DEFAULT 0 CHECK(assignment_version BETWEEN 0 AND 2147483646),
 current_decision_id p11.entity_id,
 appeal_round integer NOT NULL DEFAULT 0 CHECK(appeal_round BETWEEN 0 AND 3),
 response_due_at timestamptz NOT NULL,
 decision_due_at timestamptz NOT NULL,
 appeal_due_at timestamptz,
 hold_limit_at timestamptz NOT NULL,
 escalated boolean NOT NULL DEFAULT false,
 closed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 CHECK(buyer_id<>seller_id AND (assigned_to IS NULL OR assigned_to NOT IN(buyer_id,seller_id))),
 CHECK(response_due_at<=decision_due_at),
 CHECK((assigned_to IS NULL)=(assignment_version=0)),
 UNIQUE(dispute_id,order_id)
);
CREATE UNIQUE INDEX dispute_one_open_order ON p11.dispute_contexts(order_id) WHERE closed_at IS NULL;
CREATE INDEX dispute_party_page ON p11.dispute_contexts(order_id,dispute_id);
CREATE TABLE p11.dispute_statements (
 id p11.entity_id PRIMARY KEY,
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 case_version integer NOT NULL CHECK(case_version BETWEEN 1 AND 2147483646),
 reason_code text NOT NULL,
 statement text NOT NULL CHECK(length(statement) BETWEEN 1 AND 4000),
 consent_version text NOT NULL CHECK(consent_version='dispute_statement_v1'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(dispute_id,case_version),UNIQUE(id,dispute_id)
);
CREATE TABLE p11.dispute_decisions (
 id p11.entity_id PRIMARY KEY,
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 prior_decision_id p11.entity_id REFERENCES p11.dispute_decisions(id),
 case_version integer NOT NULL CHECK(case_version BETWEEN 2 AND 2147483646),
 reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 appeal_round integer NOT NULL CHECK(appeal_round BETWEEN 0 AND 3),
 decision_code text NOT NULL CHECK(decision_code IN('INSUFFICIENT_EVIDENCE','METADATA_FINDING','SELECTIVE_COPY_FINDING','REFUND_REVIEW_RECOMMENDED','CORRECTION_REQUESTED','NO_ADDITIONAL_ACTION')),
 responsibility text NOT NULL CHECK(responsibility IN('BUYER','SELLER','PLATFORM','CHANNEL','UNDETERMINED')),
 finding_scope text NOT NULL CHECK(finding_scope IN('METADATA_ONLY','SELECTED_COPY_ONLY')),
 reason_code text NOT NULL,
 statement text NOT NULL CHECK(length(statement) BETWEEN 1 AND 2000),
 evidence_refs jsonb NOT NULL CHECK(jsonb_typeof(evidence_refs)='array' AND jsonb_array_length(evidence_refs) BETWEEN 1 AND 20),
 facts_snapshot jsonb NOT NULL CHECK(jsonb_typeof(facts_snapshot)='object'),
 facts_digest p11.sha256_hex NOT NULL,
 appeal_resolution text CHECK(appeal_resolution IN('UPHELD','CHANGED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(dispute_id,case_version),UNIQUE(id,dispute_id),
 CHECK((appeal_round=0)=(prior_decision_id IS NULL AND appeal_resolution IS NULL)),
 CHECK(decision_code<>'INSUFFICIENT_EVIDENCE' OR responsibility='UNDETERMINED'),
 CHECK((decision_code='SELECTIVE_COPY_FINDING')=(finding_scope='SELECTED_COPY_ONLY'))
);
ALTER TABLE p11.dispute_contexts ADD CONSTRAINT dispute_current_decision
 FOREIGN KEY(current_decision_id,dispute_id) REFERENCES p11.dispute_decisions(id,dispute_id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE p11.dispute_appeal_contexts (
 appeal_id p11.entity_id PRIMARY KEY REFERENCES p11.appeals(id),
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 decision_id p11.entity_id NOT NULL,
 author_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 statement_id p11.entity_id NOT NULL,
 resolved_by_decision_id p11.entity_id,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(decision_id,dispute_id) REFERENCES p11.dispute_decisions(id,dispute_id),
 FOREIGN KEY(statement_id,dispute_id) REFERENCES p11.dispute_statements(id,dispute_id),
 FOREIGN KEY(resolved_by_decision_id,dispute_id) REFERENCES p11.dispute_decisions(id,dispute_id),
 UNIQUE(decision_id,author_id)
);
CREATE TABLE p11.dispute_holds (
 dispute_id p11.entity_id PRIMARY KEY,
 order_id p11.entity_id NOT NULL,
 seller_id p11.entity_id NOT NULL,
 state text NOT NULL CHECK(state IN('ACTIVE','RELEASED','EXPIRED')),
 expires_at timestamptz NOT NULL,
 case_version integer NOT NULL CHECK(case_version BETWEEN 1 AND 2147483646),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(dispute_id,order_id) REFERENCES p11.dispute_contexts(dispute_id,order_id),
 FOREIGN KEY(order_id,seller_id) REFERENCES p11.orders(id,seller_id)
);
CREATE INDEX dispute_current_order_hold ON p11.dispute_holds(order_id,state,expires_at);
CREATE TABLE p11.dispute_copy_grants (
 grant_id p11.entity_id PRIMARY KEY REFERENCES p11.evidence_grants(id),
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 owner_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 assignment_version integer NOT NULL CHECK(assignment_version BETWEEN 1 AND 2147483646),
 original_key_digest p11.sha256_hex NOT NULL,
 kind text NOT NULL CHECK(kind IN('TEXT_FIELD','PNG_SCREENSHOT')),
 field_label text NOT NULL CHECK(length(field_label) BETWEEN 1 AND 64),
 consent_version text NOT NULL CHECK(consent_version='dispute_selected_copy_v1'),
 key_id p11.entity_id NOT NULL,
 mime_type text NOT NULL CHECK(mime_type IN('text/plain; charset=utf-8','image/png')),
 cipher_hash p11.sha256_hex NOT NULL,
 cipher_bytes integer NOT NULL CHECK(cipher_bytes BETWEEN 29 AND 262172),
 cipher_body bytea,
 state text NOT NULL CHECK(state IN('ACTIVE','REVOKED','EXPIRED','CLOSED')),
 version integer NOT NULL DEFAULT 1 CHECK(version BETWEEN 1 AND 2147483646),
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(owner_id<>reviewer_id),
 CHECK((state='ACTIVE')=(cipher_body IS NOT NULL)),
 CHECK(cipher_body IS NULL OR octet_length(cipher_body)=cipher_bytes),
 UNIQUE(grant_id,dispute_id),UNIQUE(dispute_id,owner_id,original_key_digest)
);
CREATE INDEX dispute_copy_expiry ON p11.dispute_copy_grants(state,expires_at,grant_id);
CREATE INDEX dispute_copy_owner_quota ON p11.dispute_copy_grants(owner_id,state);
CREATE TABLE p11.dispute_copy_reads (
 id p11.entity_id PRIMARY KEY,
 grant_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.dispute_copy_grants(grant_id),
 reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 assignment_version integer NOT NULL,
 confirmed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE p11.dispute_refund_recommendations (
 id p11.entity_id PRIMARY KEY,
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 decision_id p11.entity_id NOT NULL UNIQUE,
 order_id p11.entity_id NOT NULL,
 buyer_id p11.entity_id NOT NULL,
 seller_id p11.entity_id NOT NULL,
 financial_authorization boolean NOT NULL DEFAULT false CHECK(financial_authorization=false),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(decision_id,dispute_id) REFERENCES p11.dispute_decisions(id,dispute_id),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 UNIQUE(id,order_id,buyer_id,seller_id)
);
CREATE TABLE p11.refund_application_dispute_links (
 refund_id p11.entity_id PRIMARY KEY REFERENCES p11.refund_applications(id),
 recommendation_id p11.entity_id NOT NULL,
 order_id p11.entity_id NOT NULL,
 buyer_id p11.entity_id NOT NULL,
 seller_id p11.entity_id NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(recommendation_id,order_id,buyer_id,seller_id) REFERENCES p11.dispute_refund_recommendations(id,order_id,buyer_id,seller_id)
);
CREATE TABLE p11.dispute_actions (
 id p11.entity_id PRIMARY KEY,
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 case_version integer NOT NULL CHECK(case_version BETWEEN 1 AND 2147483646),
 actor_id p11.entity_id REFERENCES p11.users(id),
 action text NOT NULL CHECK(action IN('OPEN','ASSIGN','STATEMENT','DECIDE','APPEAL','CLOSE','COPY_GRANTED','COPY_CONFIRMED','COPY_REVOKED','COPY_RETIRED','COPY_ABANDONED','ESCALATE','HOLD_EXPIRED')),
 reason_code text NOT NULL,
 reference_id p11.entity_id,
 state text NOT NULL CHECK(state IN('OPEN','WAITING_PARTIES','REVIEWING','DECIDED','APPEALED','CLOSED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(dispute_id,case_version)
);
CREATE TABLE p11.dispute_copy_abandonments (
 id p11.entity_id PRIMARY KEY,
 dispute_id p11.entity_id NOT NULL REFERENCES p11.dispute_contexts(dispute_id),
 owner_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 original_key_digest p11.sha256_hex NOT NULL,
 case_version integer NOT NULL CHECK(case_version BETWEEN 1 AND 2147483646),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(dispute_id,owner_id,original_key_digest)
);

CREATE FUNCTION p11.guard_dispute_original() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='appeals' AND NOT EXISTS(SELECT 1 FROM p11.dispute_appeal_contexts WHERE appeal_id=OLD.id) THEN IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW; END IF;
 IF TG_TABLE_NAME='evidence_grants' AND NOT EXISTS(SELECT 1 FROM p11.dispute_copy_grants WHERE grant_id=OLD.id) THEN IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW; END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'original dispute records cannot be deleted'; END IF;
 IF TG_TABLE_NAME='disputes' THEN
  IF NOT EXISTS(SELECT 1 FROM p11.dispute_contexts WHERE dispute_id=OLD.id) THEN RETURN NEW; END IF;
  IF (to_jsonb(NEW)-ARRAY['state','decision_code','version']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['state','decision_code','version']) OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'original dispute permits only consecutive actions'; END IF;
 ELSIF TG_TABLE_NAME='dispute_contexts' THEN
  IF (to_jsonb(NEW)-ARRAY['assigned_to','assignment_version','current_decision_id','appeal_round','appeal_due_at','response_due_at','decision_due_at','escalated','closed_at','updated_at']) IS DISTINCT FROM
     (to_jsonb(OLD)-ARRAY['assigned_to','assignment_version','current_decision_id','appeal_round','appeal_due_at','response_due_at','decision_due_at','escalated','closed_at','updated_at']) OR NEW.appeal_round<OLD.appeal_round OR NEW.appeal_round>OLD.appeal_round+1 OR
     ((NEW.response_due_at IS DISTINCT FROM OLD.response_due_at OR NEW.decision_due_at IS DISTINCT FROM OLD.decision_due_at) AND NEW.appeal_round<>OLD.appeal_round+1) OR
     (OLD.closed_at IS NOT NULL AND NEW.closed_at IS DISTINCT FROM OLD.closed_at) THEN RAISE EXCEPTION 'original dispute scope/policy/deadline is immutable'; END IF;
 ELSIF TG_TABLE_NAME='dispute_appeal_contexts' THEN
  IF (to_jsonb(NEW)-'resolved_by_decision_id') IS DISTINCT FROM (to_jsonb(OLD)-'resolved_by_decision_id') OR OLD.resolved_by_decision_id IS NOT NULL OR NEW.resolved_by_decision_id IS NULL THEN RAISE EXCEPTION 'appeal allows only its first recorded resolution'; END IF;
 ELSIF TG_TABLE_NAME='dispute_copy_grants' THEN
  IF (to_jsonb(NEW)-ARRAY['cipher_body','state','version','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['cipher_body','state','version','updated_at']) OR OLD.state<>'ACTIVE' OR NEW.state='ACTIVE' OR NEW.cipher_body IS NOT NULL OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'selected copy permits only ciphertext retirement'; END IF;
 ELSIF TG_TABLE_NAME='dispute_copy_reads' THEN
  IF (to_jsonb(NEW)-'confirmed_at') IS DISTINCT FROM (to_jsonb(OLD)-'confirmed_at') OR OLD.confirmed_at IS NOT NULL OR NEW.confirmed_at IS NULL THEN RAISE EXCEPTION 'copy access permits only first explicit confirmation'; END IF;
 ELSIF TG_TABLE_NAME='evidence_grants' THEN
  IF (to_jsonb(NEW)-'revoked_at') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at') OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL THEN RAISE EXCEPTION 'selected grant permits only its first revocation'; END IF;
 ELSIF TG_TABLE_NAME='dispute_holds' THEN
  IF (to_jsonb(NEW)-ARRAY['state','expires_at','case_version','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['state','expires_at','case_version','updated_at']) OR NEW.case_version<=OLD.case_version THEN RAISE EXCEPTION 'hold update requires a new original case action'; END IF;
 ELSE RAISE EXCEPTION 'dispute history is append-only'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER dispute_original BEFORE UPDATE OR DELETE ON p11.disputes FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_context_original BEFORE UPDATE OR DELETE ON p11.dispute_contexts FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_statement_original BEFORE UPDATE OR DELETE ON p11.dispute_statements FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_decision_original BEFORE UPDATE OR DELETE ON p11.dispute_decisions FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_appeal_original BEFORE UPDATE OR DELETE ON p11.dispute_appeal_contexts FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_copy_original BEFORE UPDATE OR DELETE ON p11.dispute_copy_grants FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_read_original BEFORE UPDATE OR DELETE ON p11.dispute_copy_reads FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_recommendation_original BEFORE UPDATE OR DELETE ON p11.dispute_refund_recommendations FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_refund_link_original BEFORE UPDATE OR DELETE ON p11.refund_application_dispute_links FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_action_original BEFORE UPDATE OR DELETE ON p11.dispute_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER original_dispute_appeal BEFORE UPDATE OR DELETE ON p11.appeals FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER original_dispute_copy_grant BEFORE UPDATE OR DELETE ON p11.evidence_grants FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER original_dispute_hold BEFORE UPDATE OR DELETE ON p11.dispute_holds FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();
CREATE TRIGGER dispute_copy_abandonment_original BEFORE UPDATE OR DELETE ON p11.dispute_copy_abandonments FOR EACH ROW EXECUTE FUNCTION p11.guard_dispute_original();

CREATE FUNCTION p11.check_dispute_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cid p11.entity_id; c p11.dispute_contexts; d p11.disputes; a p11.dispute_actions;
BEGIN
 IF TG_TABLE_NAME='disputes' THEN cid:=NEW.id; ELSE cid:=NEW.dispute_id; END IF;
 SELECT * INTO c FROM p11.dispute_contexts WHERE dispute_id=cid;
 IF NOT FOUND THEN RETURN NEW; END IF;
 SELECT * INTO STRICT d FROM p11.disputes WHERE id=cid;
 SELECT * INTO a FROM p11.dispute_actions WHERE dispute_id=cid ORDER BY case_version DESC LIMIT 1;
 IF NOT FOUND OR a.case_version<>d.version OR a.state<>d.state OR d.opened_by NOT IN(c.buyer_id,c.seller_id) OR d.order_id<>c.order_id OR
    NOT EXISTS(SELECT 1 FROM p11.orders o WHERE o.id=c.order_id AND o.contract_hash=c.contract_hash) THEN RAISE EXCEPTION 'dispute head must retain original parties/contract/action'; END IF;
 IF (d.state='CLOSED')<>(c.closed_at IS NOT NULL) OR c.assignment_version>d.version THEN RAISE EXCEPTION 'dispute lifecycle head mismatch'; END IF;
 IF c.assigned_to IS NOT NULL AND NOT EXISTS(SELECT 1 FROM p11.dispute_actions x WHERE x.dispute_id=cid AND x.case_version=c.assignment_version AND x.action='ASSIGN' AND x.actor_id=c.assigned_to) THEN RAISE EXCEPTION 'reviewer must retain its original assignment action'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_actions x WHERE x.dispute_id=cid AND x.case_version>1 AND NOT EXISTS(SELECT 1 FROM p11.dispute_actions p WHERE p.dispute_id=cid AND p.case_version=x.case_version-1)) THEN RAISE EXCEPTION 'dispute actions must be consecutive'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_statements s WHERE s.dispute_id=cid AND (s.actor_id NOT IN(c.buyer_id,c.seller_id) OR s.case_version>d.version)) OR
    EXISTS(SELECT 1 FROM p11.dispute_decisions x WHERE x.dispute_id=cid AND (x.reviewer_id IN(c.buyer_id,c.seller_id) OR x.case_version>d.version OR (x.prior_decision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM p11.dispute_decisions p WHERE p.id=x.prior_decision_id AND p.dispute_id=cid AND p.reviewer_id<>x.reviewer_id AND p.appeal_round+1=x.appeal_round)))) THEN RAISE EXCEPTION 'dispute statements/decisions must retain original scope and independence'; END IF;
 IF c.current_decision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM p11.dispute_decisions x WHERE x.id=c.current_decision_id AND x.dispute_id=cid AND x.decision_code=d.decision_code) THEN RAISE EXCEPTION 'dispute current decision mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_holds h WHERE h.dispute_id=cid AND (h.seller_id<>c.seller_id OR h.expires_at>c.hold_limit_at OR h.case_version>d.version OR (d.state='CLOSED' AND h.state='ACTIVE'))) THEN RAISE EXCEPTION 'dispute hold must be bounded and original'; END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.dispute_holds h JOIN p11.dispute_actions x ON x.dispute_id=h.dispute_id AND x.case_version=h.case_version WHERE h.dispute_id=cid AND x.action IN('OPEN','APPEAL','CLOSE','HOLD_EXPIRED')) THEN RAISE EXCEPTION 'hold must retain an explicit bounded lifecycle action'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_copy_grants g JOIN p11.evidence_grants e ON e.id=g.grant_id WHERE g.dispute_id=cid AND
   (g.owner_id NOT IN(c.buyer_id,c.seller_id) OR g.reviewer_id IN(c.buyer_id,c.seller_id) OR e.order_id<>c.order_id OR e.granted_by<>g.owner_id OR e.subject_id<>g.reviewer_id OR e.evidence_ref<>g.grant_id OR e.expires_at<>g.expires_at OR e.purpose<>'P11_DISPUTE_SELECTED_COPY_1' OR (g.state<>'ACTIVE' AND e.revoked_at IS NULL))) THEN RAISE EXCEPTION 'selected copy must retain original explicit grant'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_copy_grants g WHERE g.dispute_id=cid AND g.state='ACTIVE' AND (g.reviewer_id IS DISTINCT FROM c.assigned_to OR g.assignment_version<>c.assignment_version OR d.state='CLOSED')) THEN RAISE EXCEPTION 'active selected copy must retain current assignment'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_appeal_contexts x JOIN p11.appeals p ON p.id=x.appeal_id JOIN p11.dispute_statements s ON s.id=x.statement_id WHERE x.dispute_id=cid AND
   (p.dispute_id<>cid OR p.author_id<>x.author_id OR x.author_id NOT IN(c.buyer_id,c.seller_id) OR p.statement_ref<>x.statement_id::text OR s.actor_id<>x.author_id)) THEN RAISE EXCEPTION 'appeal must preserve original statement and party'; END IF;
 IF EXISTS(SELECT 1 FROM p11.dispute_copy_abandonments x WHERE x.dispute_id=cid AND (x.owner_id NOT IN(c.buyer_id,c.seller_id) OR NOT EXISTS(SELECT 1 FROM p11.dispute_actions a WHERE a.dispute_id=cid AND a.case_version=x.case_version AND a.action='COPY_ABANDONED' AND a.actor_id=x.owner_id AND a.reference_id=x.id))) THEN RAISE EXCEPTION 'copy abandonment must retain its explicit owner action'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER dispute_binding_context AFTER INSERT OR UPDATE ON p11.dispute_contexts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_head AFTER INSERT OR UPDATE ON p11.disputes DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_action AFTER INSERT ON p11.dispute_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_decision AFTER INSERT ON p11.dispute_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_statement AFTER INSERT ON p11.dispute_statements DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_appeal AFTER INSERT OR UPDATE ON p11.dispute_appeal_contexts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_hold AFTER INSERT OR UPDATE ON p11.dispute_holds DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_copy AFTER INSERT OR UPDATE ON p11.dispute_copy_grants DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE CONSTRAINT TRIGGER dispute_binding_abandonment AFTER INSERT ON p11.dispute_copy_abandonments DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_binding();
CREATE FUNCTION p11.check_dispute_refund_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM p11.refund_applications a JOIN p11.dispute_refund_recommendations q ON q.id=NEW.recommendation_id
  WHERE a.id=NEW.refund_id AND a.order_id=NEW.order_id AND a.buyer_id=NEW.buyer_id AND a.seller_id=NEW.seller_id
  AND (convert_from(a.request_raw,'UTF8')::jsonb->>'dispute_recommendation_ref')=q.id::text AND q.order_id=a.order_id AND q.buyer_id=a.buyer_id AND q.seller_id=a.seller_id AND q.financial_authorization=false) THEN RAISE EXCEPTION 'refund recommendation is original historical context only'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER dispute_refund_link AFTER INSERT ON p11.refund_application_dispute_links DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_dispute_refund_link();

-- A hold gates NEW seller settlement submissions only. It cannot stop recording
-- true outcomes for a request already SENT/UNKNOWN, undo payment, or stop a GPU.
CREATE FUNCTION p11.current_dispute_hold(p_order p11.entity_id) RETURNS boolean LANGUAGE sql VOLATILE AS $$
 SELECT EXISTS(SELECT 1 FROM p11.dispute_holds WHERE order_id=p_order AND state='ACTIVE' AND expires_at>clock_timestamp())
$$;
CREATE FUNCTION p11.guard_disputed_settlement() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE batch p11.entity_id;
BEGIN
 IF TG_TABLE_NAME='settlement_items' THEN
  PERFORM id FROM p11.orders WHERE id=NEW.order_id FOR UPDATE;
  IF NEW.state IN('ELIGIBLE','BATCHED') AND (TG_OP='INSERT' OR NEW.state IS DISTINCT FROM OLD.state) AND p11.current_dispute_hold(NEW.order_id) THEN RAISE EXCEPTION 'original order settlement held by bounded dispute'; END IF;
 ELSIF TG_TABLE_NAME='settlement_batches' THEN
  IF NEW.state NOT IN('APPROVED','SUBMITTED') OR (TG_OP='UPDATE' AND NEW.state=OLD.state) THEN RETURN NEW; END IF;
  batch:=NEW.id;
 ELSE
  IF NEW.operation<>'SETTLEMENT' OR NOT(NEW.state='INTENT' AND TG_OP='INSERT' OR NEW.state='SENT' AND TG_OP='UPDATE' AND OLD.state='INTENT') THEN RETURN NEW; END IF;
  batch:=NEW.target_ref;
 END IF;
 IF batch IS NOT NULL THEN
  PERFORM o.id FROM p11.orders o WHERE EXISTS(SELECT 1 FROM p11.batch_items b JOIN p11.settlement_items i ON i.id=b.item_id WHERE b.batch_id=batch AND i.order_id=o.id) ORDER BY o.id FOR UPDATE;
  IF EXISTS(SELECT 1 FROM p11.batch_items b JOIN p11.settlement_items i ON i.id=b.item_id WHERE b.batch_id=batch AND p11.current_dispute_hold(i.order_id)) THEN RAISE EXCEPTION 'new batch contains held original order'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER disputed_settlement_item BEFORE INSERT OR UPDATE ON p11.settlement_items FOR EACH ROW EXECUTE FUNCTION p11.guard_disputed_settlement();
CREATE TRIGGER disputed_settlement_batch BEFORE INSERT OR UPDATE ON p11.settlement_batches FOR EACH ROW EXECUTE FUNCTION p11.guard_disputed_settlement();
CREATE TRIGGER disputed_settlement_request BEFORE INSERT OR UPDATE ON p11.channel_requests FOR EACH ROW EXECUTE FUNCTION p11.guard_disputed_settlement();
