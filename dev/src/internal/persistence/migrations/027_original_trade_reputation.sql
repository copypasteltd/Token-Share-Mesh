-- R026 RP SOURCE_ONLY. Append after frozen 001--026; never run here.
CREATE TABLE p11.review_contexts (
 review_id p11.entity_id PRIMARY KEY REFERENCES p11.reviews(id),
 order_id p11.entity_id NOT NULL,
 buyer_id p11.entity_id NOT NULL,
 seller_id p11.entity_id NOT NULL,
 subject_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 contract_hash p11.sha256_hex NOT NULL,
 qualification_id p11.entity_id NOT NULL REFERENCES p11.trade_qualifications(id),
 policy_id text NOT NULL CHECK(policy_id='P11_TRADE_REPUTATION_1'),
 visibility_consent_version text NOT NULL CHECK(visibility_consent_version='review_public_v1'),
 relationship_declared boolean NOT NULL,
 reliability integer NOT NULL CHECK(reliability BETWEEN 1 AND 5),
 communication integer NOT NULL CHECK(communication BETWEEN 1 AND 5),
 description_accuracy integer NOT NULL CHECK(description_accuracy BETWEEN 1 AND 5),
 version integer NOT NULL DEFAULT 1 CHECK(version BETWEEN 1 AND 2147483646),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 CHECK(buyer_id<>seller_id AND subject_id IN (buyer_id,seller_id)),
 UNIQUE(review_id,order_id)
);
CREATE INDEX review_subject_page ON p11.review_contexts(subject_id,review_id);
CREATE INDEX review_order_context ON p11.review_contexts(order_id);
CREATE TABLE p11.review_decisions (
 id p11.entity_id PRIMARY KEY,
 review_id p11.entity_id NOT NULL REFERENCES p11.review_contexts(review_id),
 version integer NOT NULL CHECK(version BETWEEN 2 AND 2147483646),
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 action text NOT NULL CHECK(action IN ('HOLD','RESTORE','REMOVE','CONFIRM')),
 reason_code text NOT NULL CHECK(reason_code IN ('CONTENT_REVIEW','ASSOCIATION_REVIEW','PERSONAL_DATA','THREATS_OR_SPAM','UNRELATED_CONTENT','PROVEN_MANIPULATION','REVIEW_CLEARED','APPEAL_UPHELD','ORIGINAL_DECISION_CONFIRMED')),
 statement text NOT NULL CHECK(length(statement) BETWEEN 1 AND 500),
 evidence_id p11.entity_id REFERENCES p11.evidence(id),
 evidence_digest p11.sha256_hex,
 from_state text NOT NULL CHECK(from_state IN ('VISIBLE','HELD','REMOVED')),
 to_state text NOT NULL CHECK(to_state IN ('VISIBLE','HELD','REMOVED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(review_id,version), UNIQUE(id,review_id,version),
 CHECK((action='CONFIRM')=(from_state=to_state)),
 CHECK((reason_code='PROVEN_MANIPULATION' AND evidence_id IS NOT NULL AND evidence_digest IS NOT NULL) OR
       (reason_code<>'PROVEN_MANIPULATION' AND evidence_id IS NULL AND evidence_digest IS NULL)),
 CHECK((action='HOLD' AND to_state='HELD' AND reason_code IN ('CONTENT_REVIEW','ASSOCIATION_REVIEW')) OR
       (action='REMOVE' AND to_state='REMOVED' AND reason_code IN ('PERSONAL_DATA','THREATS_OR_SPAM','UNRELATED_CONTENT','PROVEN_MANIPULATION')) OR
       (action='RESTORE' AND to_state='VISIBLE' AND reason_code IN ('REVIEW_CLEARED','APPEAL_UPHELD')) OR
       (action='CONFIRM' AND reason_code='ORIGINAL_DECISION_CONFIRMED'))
);
CREATE TABLE p11.review_appeals (
 id p11.entity_id PRIMARY KEY,
 review_id p11.entity_id NOT NULL REFERENCES p11.review_contexts(review_id),
 author_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision_version integer NOT NULL CHECK(decision_version BETWEEN 1 AND 2147483645),
 reason_code text NOT NULL CHECK(reason_code IN ('PRIVACY_CONCERN','UNRELATED_CONTENT','ASSOCIATION_DISAGREEMENT','MODERATION_DISAGREEMENT')),
 statement text NOT NULL CHECK(length(statement) BETWEEN 1 AND 1000),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(review_id,author_id,decision_version), UNIQUE(id,review_id)
);
CREATE INDEX review_appeal_queue ON p11.review_appeals(id,review_id);
CREATE TABLE p11.review_appeal_outcomes (
 id p11.entity_id PRIMARY KEY,
 appeal_id p11.entity_id NOT NULL UNIQUE,
 review_id p11.entity_id NOT NULL,
 decision_id p11.entity_id NOT NULL,
 decision_version integer NOT NULL,
 actor_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 outcome text NOT NULL CHECK(outcome IN ('UPHELD','OVERTURNED')),
 reason_code text NOT NULL CHECK(reason_code IN ('ORIGINAL_DECISION_CONFIRMED','APPEAL_EVIDENCE_CONFIRMED')),
 statement text NOT NULL CHECK(length(statement) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(appeal_id,review_id) REFERENCES p11.review_appeals(id,review_id),
 FOREIGN KEY(decision_id,review_id,decision_version) REFERENCES p11.review_decisions(id,review_id,version)
);

-- Subjective reviews cannot be rewritten or converted into channel/usage facts.
CREATE FUNCTION p11.guard_trade_review_original() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='reviews' THEN
  IF NOT EXISTS(SELECT 1 FROM p11.review_contexts WHERE review_id=OLD.id) THEN
   IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
  END IF;
  IF TG_OP='DELETE' THEN RAISE EXCEPTION 'original trade review cannot be deleted'; END IF;
  IF (to_jsonb(NEW)-'state') IS DISTINCT FROM (to_jsonb(OLD)-'state') THEN
   RAISE EXCEPTION 'original trade review is immutable';
  END IF;
 ELSE
  IF TG_OP='DELETE' THEN RAISE EXCEPTION 'review context cannot be deleted'; END IF;
  IF (to_jsonb(NEW)-ARRAY['version','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['version','updated_at']) OR NEW.version<>OLD.version+1 THEN
   RAISE EXCEPTION 'review context permits only a consecutive governance head';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER trade_review_original BEFORE UPDATE OR DELETE ON p11.reviews
 FOR EACH ROW EXECUTE FUNCTION p11.guard_trade_review_original();
CREATE TRIGGER trade_review_context_original BEFORE UPDATE OR DELETE ON p11.review_contexts
 FOR EACH ROW EXECUTE FUNCTION p11.guard_trade_review_original();
CREATE FUNCTION p11.guard_trade_review_append() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'review governance history is append-only'; END $$;
CREATE TRIGGER trade_review_decision_append BEFORE UPDATE OR DELETE ON p11.review_decisions
 FOR EACH ROW EXECUTE FUNCTION p11.guard_trade_review_append();
CREATE TRIGGER trade_review_appeal_append BEFORE UPDATE OR DELETE ON p11.review_appeals
 FOR EACH ROW EXECUTE FUNCTION p11.guard_trade_review_append();
CREATE TRIGGER trade_review_outcome_append BEFORE UPDATE OR DELETE ON p11.review_appeal_outcomes
 FOR EACH ROW EXECUTE FUNCTION p11.guard_trade_review_append();

CREATE FUNCTION p11.check_trade_review_context() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rid p11.entity_id; c p11.review_contexts; r p11.reviews; latest p11.review_decisions;
BEGIN
 IF TG_TABLE_NAME='reviews' THEN rid:=NEW.id; ELSE rid:=NEW.review_id; END IF;
 SELECT * INTO c FROM p11.review_contexts WHERE review_id=rid;
 IF NOT FOUND THEN RETURN NEW; END IF;
 SELECT * INTO STRICT r FROM p11.reviews WHERE id=rid;
 IF r.order_id<>c.order_id OR r.author_id NOT IN(c.buyer_id,c.seller_id) OR c.subject_id=r.author_id OR
    NOT EXISTS(SELECT 1 FROM p11.orders o JOIN p11.trade_qualifications q ON q.order_id=o.id
      WHERE o.id=c.order_id AND o.contract_hash=c.contract_hash AND q.id=c.qualification_id AND q.gross_fen>0) THEN
  RAISE EXCEPTION 'review must retain original qualified trade and opposite subject';
 END IF;
 SELECT * INTO latest FROM p11.review_decisions WHERE review_id=rid ORDER BY version DESC LIMIT 1;
 IF c.version=1 THEN
  IF FOUND OR r.state<>'VISIBLE' THEN RAISE EXCEPTION 'initial review head mismatch'; END IF;
 ELSE
  IF NOT FOUND OR latest.version<>c.version OR latest.to_state<>r.state THEN RAISE EXCEPTION 'review governance head mismatch'; END IF;
 END IF;
 IF EXISTS(SELECT 1 FROM p11.review_decisions d LEFT JOIN p11.review_decisions p ON p.review_id=d.review_id AND p.version=d.version-1
   WHERE d.review_id=rid AND (d.actor_id IN(c.buyer_id,c.seller_id) OR (d.version>2 AND p.id IS NULL) OR d.from_state<>COALESCE(p.to_state,'VISIBLE'))) THEN
  RAISE EXCEPTION 'review decision must be consecutive and independent';
 END IF;
 IF EXISTS(SELECT 1 FROM p11.review_appeals a WHERE a.review_id=rid AND (a.author_id NOT IN(c.buyer_id,c.seller_id) OR a.decision_version>c.version)) THEN
  RAISE EXCEPTION 'review appeal must preserve original parties and version';
 END IF;
 IF EXISTS(SELECT 1 FROM p11.review_appeal_outcomes x JOIN p11.review_appeals a ON a.id=x.appeal_id
   JOIN p11.review_decisions d ON d.id=x.decision_id LEFT JOIN p11.review_decisions prior ON prior.review_id=rid AND prior.version=a.decision_version
   WHERE x.review_id=rid AND (x.actor_id<>d.actor_id OR x.actor_id IN(c.buyer_id,c.seller_id) OR x.actor_id=prior.actor_id OR x.decision_version<=a.decision_version)) THEN
  RAISE EXCEPTION 'appeal outcome must have an independent later decision';
 END IF;
 IF EXISTS(SELECT 1 FROM p11.review_decisions d WHERE d.review_id=rid AND d.action='CONFIRM' AND NOT EXISTS(
   SELECT 1 FROM p11.review_appeal_outcomes x WHERE x.decision_id=d.id AND x.outcome='UPHELD')) OR
    EXISTS(SELECT 1 FROM p11.review_appeal_outcomes x JOIN p11.review_decisions d ON d.id=x.decision_id WHERE x.review_id=rid AND ((x.outcome='UPHELD')<>(d.action='CONFIRM'))) THEN
  RAISE EXCEPTION 'an upheld appeal requires an explicit unchanged-state decision';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER trade_review_context AFTER INSERT OR UPDATE ON p11.review_contexts
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_trade_review_context();
CREATE CONSTRAINT TRIGGER trade_review_state AFTER INSERT OR UPDATE ON p11.reviews
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_trade_review_context();
CREATE CONSTRAINT TRIGGER trade_review_decision AFTER INSERT ON p11.review_decisions
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_trade_review_context();
CREATE CONSTRAINT TRIGGER trade_review_appeal AFTER INSERT ON p11.review_appeals
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_trade_review_context();
CREATE CONSTRAINT TRIGGER trade_review_outcome AFTER INSERT ON p11.review_appeal_outcomes
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_trade_review_context();

-- Live, read-only classification. Refund/dispute facts remain authoritative;
-- hiding a review never deletes its trade or resets a seller's history.
CREATE VIEW p11.review_sample_facts AS
SELECT r.id,r.order_id,r.author_id,r.rating,r.safe_text,r.state,r.created_at,
 c.subject_id,c.buyer_id,c.seller_id,c.version,c.policy_id,c.reliability,c.communication,c.description_accuracy,
 CASE WHEN r.author_id=c.buyer_id THEN 'BUYER' ELSE 'SELLER' END AS author_role,
 CASE WHEN COALESCE(q.gross,0)<=0 OR COALESCE(p.paid,0)<=0 OR p.environments<>1 OR COALESCE(f.refunded,0)>p.paid THEN 'UNVERIFIED'
      WHEN p.sandbox THEN 'SANDBOX' WHEN associated.declared THEN 'ASSOCIATED'
      WHEN COALESCE(f.pending,false) THEN 'REFUND_PENDING' WHEN COALESCE(d.open,false) THEN 'DISPUTED'
      WHEN COALESCE(f.refunded,0)>0 THEN 'REFUNDED' ELSE 'QUALIFIED' END AS sample_class,
 CASE WHEN p.environments=1 THEN CASE WHEN p.sandbox THEN 'SANDBOX' ELSE 'PRODUCTION' END ELSE 'UNVERIFIED' END AS transaction_environment,
 CASE WHEN COALESCE(p.paid,0)<=0 THEN 'UNCONFIRMED' WHEN p.environments<>1 OR COALESCE(f.refunded,0)>p.paid THEN 'FINANCIAL_REVIEW'
      WHEN COALESCE(f.pending,false) THEN 'REFUND_PENDING' WHEN COALESCE(f.refunded,0)>=p.paid THEN 'FULL_REFUND'
      WHEN COALESCE(f.refunded,0)>0 THEN 'PARTIAL_REFUND' ELSE 'PAID' END AS financial_state,
 COALESCE(d.open,false) AS dispute_open,
 array_remove(ARRAY[CASE WHEN c.relationship_declared THEN 'SELF_DECLARED_ASSOCIATION' END,
   CASE WHEN associated.declared AND NOT c.relationship_declared THEN 'COUNTERPART_DECLARED_ASSOCIATION' END,
   CASE WHEN repeated.count>=3 THEN 'REPEAT_COUNTERPART_30D' END],NULL) AS signals
FROM p11.reviews r JOIN p11.review_contexts c ON c.review_id=r.id
LEFT JOIN LATERAL(SELECT sum(gross_fen)::numeric AS gross FROM p11.trade_qualifications WHERE order_id=r.order_id) q ON true
LEFT JOIN LATERAL(SELECT sum(amount_fen)::numeric AS paid,count(DISTINCT environment) AS environments,
 bool_or(environment='SANDBOX') AS sandbox FROM p11.payments WHERE order_id=r.order_id AND state='SETTLED') p ON true
LEFT JOIN LATERAL(SELECT sum(amount_fen) FILTER(WHERE state='SUCCEEDED')::numeric AS refunded,
 bool_or(state IN('REQUESTED','PROCESSING','UNKNOWN')) AS pending FROM p11.refunds WHERE order_id=r.order_id) f ON true
LEFT JOIN LATERAL(SELECT bool_or(state NOT IN('DECIDED','CLOSED')) AS open FROM p11.disputes WHERE order_id=r.order_id) d ON true
LEFT JOIN LATERAL(SELECT bool_or(relationship_declared) AS declared FROM p11.review_contexts WHERE order_id=r.order_id) associated ON true
LEFT JOIN LATERAL(SELECT count(*) FROM p11.orders o WHERE o.buyer_id=c.buyer_id AND o.seller_id=c.seller_id
 AND o.created_at>=transaction_timestamp()-interval '30 days'
 AND EXISTS(SELECT 1 FROM p11.trade_qualifications t WHERE t.order_id=o.id AND t.gross_fen>0)) repeated ON true;

CREATE INDEX review_qualification_order ON p11.trade_qualifications(order_id,created_at);
CREATE INDEX review_paid_order ON p11.payments(order_id,state,environment);
CREATE INDEX review_refund_order ON p11.refunds(order_id,state);
CREATE INDEX review_dispute_order ON p11.disputes(order_id,state);
CREATE INDEX review_counterpart_period ON p11.orders(buyer_id,seller_id,created_at);
