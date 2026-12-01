-- R026 SF SOURCE_ONLY, unapplied. Frozen 001--028 remain byte-identical.
CREATE TABLE p11.finance_order_closures(
 order_id p11.entity_id PRIMARY KEY REFERENCES p11.orders(id),
 buyer_id p11.entity_id NOT NULL,seller_id p11.entity_id NOT NULL,
 contract_hash p11.sha256_hex NOT NULL,
 closed_by p11.entity_id REFERENCES p11.users(id),
 reason text NOT NULL CHECK(reason IN('BUYER_CONFIRMED_END','ORIGINAL_DEADLINE_COMPLETED')),
 order_version integer NOT NULL CHECK(order_version BETWEEN 2 AND 2147483646),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 CHECK((reason='BUYER_CONFIRMED_END' AND closed_by IS NOT NULL AND closed_by=buyer_id) OR (reason='ORIGINAL_DEADLINE_COMPLETED' AND closed_by IS NULL))
);
CREATE TABLE p11.finance_batch_contexts(
 batch_id p11.entity_id PRIMARY KEY REFERENCES p11.settlement_batches(id),
 order_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.finance_order_closures(order_id),
 payment_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.payment_machine_contexts(payment_id),
 buyer_id p11.entity_id NOT NULL,seller_id p11.entity_id NOT NULL,
 contract_hash p11.sha256_hex NOT NULL,
 route_ref p11.entity_id NOT NULL,route_digest p11.sha256_hex NOT NULL,route_raw bytea NOT NULL CHECK(octet_length(route_raw)<=8192),
 intent_digest p11.sha256_hex NOT NULL,intent_raw bytea NOT NULL CHECK(octet_length(intent_raw)<=8192),
 snapshot_digest p11.sha256_hex NOT NULL,snapshot_raw bytea NOT NULL CHECK(octet_length(snapshot_raw)<=8192),
 paid_receipt_id p11.entity_id NOT NULL REFERENCES p11.payment_machine_receipts(id),
 review_state text NOT NULL DEFAULT 'PENDING' CHECK(review_state IN('PENDING','APPROVED','REJECTED')),
 decision_id p11.entity_id,
 dispatched_by p11.entity_id REFERENCES p11.users(id),
 dispatched_at timestamptz,
 query_generation integer NOT NULL DEFAULT 0 CHECK(query_generation BETWEEN 0 AND 2147483646),
 next_query_at timestamptz,
 channel_request_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.channel_requests(id),
 durable_job_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.durable_jobs(id),
 last_observation_id p11.entity_id,
 review_required boolean NOT NULL DEFAULT false,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(order_id,buyer_id,seller_id) REFERENCES p11.orders(id,buyer_id,seller_id),
 CHECK((dispatched_by IS NULL)=(dispatched_at IS NULL)),
 CHECK((review_state='PENDING')=(decision_id IS NULL)),
 CHECK(route_digest=encode(sha256(route_raw),'hex') AND intent_digest=encode(sha256(intent_raw),'hex') AND snapshot_digest=encode(sha256(snapshot_raw),'hex')),
 UNIQUE(batch_id,order_id)
);
CREATE TABLE p11.finance_item_contexts(
 item_id p11.entity_id PRIMARY KEY REFERENCES p11.settlement_items(id),
 batch_id p11.entity_id NOT NULL,order_id p11.entity_id NOT NULL,
 qualification_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.trade_qualifications(id),
 accepted_usage_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.accepted_usage_settlements(id),
 FOREIGN KEY(batch_id,order_id) REFERENCES p11.finance_batch_contexts(batch_id,order_id)
);
CREATE TABLE p11.finance_batch_decisions(
 id p11.entity_id PRIMARY KEY,
 batch_id p11.entity_id NOT NULL REFERENCES p11.finance_batch_contexts(batch_id),
 reviewer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 case_version integer NOT NULL CHECK(case_version BETWEEN 2 AND 2147483646),
 decision text NOT NULL CHECK(decision IN('APPROVED','REJECTED')),
 reason text NOT NULL CHECK(reason IN('ORIGINAL_FACTS_CONFIRMED','INSUFFICIENT_EVIDENCE','ORIGINAL_ROUTE_UNAVAILABLE','REQUIRES_RECONCILIATION')),
 snapshot_digest p11.sha256_hex NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(batch_id,case_version),UNIQUE(id,batch_id)
);
ALTER TABLE p11.finance_batch_contexts ADD CONSTRAINT finance_current_decision FOREIGN KEY(decision_id,batch_id) REFERENCES p11.finance_batch_decisions(id,batch_id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE p11.finance_observations(
 id p11.entity_id PRIMARY KEY,
 batch_id p11.entity_id NOT NULL REFERENCES p11.finance_batch_contexts(batch_id),
 query_generation integer NOT NULL CHECK(query_generation BETWEEN 1 AND 2147483646),
 intent_digest p11.sha256_hex NOT NULL,
 kind text NOT NULL CHECK(kind IN('DIRECT_ORIGINAL_CREDIT_CONFIRMED','DIRECT_RECEIPT_DISCREPANCY','SHARING_ACCEPTED_NOT_SETTLED','SHARING_PROCESSING','SHARING_CONFIRMED','SHARING_CONFIRMED_FAILED')),
 method text NOT NULL CHECK(method IN('alipay.trade.query','alipay.trade.order.settle','alipay.trade.order.settle.query')),
 amount_fen p11.money_fen NOT NULL,
 evidence_hash p11.sha256_hex NOT NULL,
 encrypted_raw bytea NOT NULL CHECK(octet_length(encrypted_raw) BETWEEN 32 AND 100000),
 encrypted_digest p11.sha256_hex NOT NULL,
 observed_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(encrypted_digest=encode(sha256(encrypted_raw),'hex')),
 UNIQUE(batch_id,query_generation,evidence_hash),UNIQUE(id,batch_id)
);
ALTER TABLE p11.finance_batch_contexts ADD CONSTRAINT finance_current_observation FOREIGN KEY(last_observation_id,batch_id) REFERENCES p11.finance_observations(id,batch_id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE p11.finance_actions(
 id p11.entity_id PRIMARY KEY,
 batch_id p11.entity_id NOT NULL REFERENCES p11.finance_batch_contexts(batch_id),
 actor_id p11.entity_id REFERENCES p11.users(id),
 case_version integer NOT NULL CHECK(case_version BETWEEN 1 AND 2147483646),
 action text NOT NULL CHECK(action IN('PREPARE','REVIEW','DISPATCH','QUERY','OBSERVE','REQUIRE_REVIEW')),
 state text NOT NULL,
 reference_id p11.entity_id,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(batch_id,case_version)
);
CREATE TABLE p11.finance_refund_mirrors(
 refund_id p11.entity_id PRIMARY KEY REFERENCES p11.refunds(id),
 order_id p11.entity_id NOT NULL REFERENCES p11.orders(id),
 payment_id p11.entity_id NOT NULL REFERENCES p11.payments(id),
 refund_evidence_hash p11.sha256_hex NOT NULL,
 journal_id p11.entity_id NOT NULL UNIQUE,
 amount_fen p11.money_fen NOT NULL CHECK(amount_fen>0),
 allocation text NOT NULL CHECK(allocation='ORIGINAL_UNUSED_BALANCE_ONLY'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(journal_id,order_id) REFERENCES p11.journal_transactions(id,order_id)
);
CREATE TABLE p11.finance_issues(
 id p11.entity_id PRIMARY KEY,
 batch_id p11.entity_id NOT NULL REFERENCES p11.finance_batch_contexts(batch_id),
 reason text NOT NULL CHECK(reason IN('DIRECT_RECEIPT_DISCREPANCY','ORIGINAL_QUERY_UNRESOLVED','ORIGINAL_ROUTE_REVOKED','ORIGINAL_FACTS_CHANGED','ORIGINAL_QUERY_HORIZON_EXCEEDED','SHARING_FAILED')),
 observation_id p11.entity_id REFERENCES p11.finance_observations(id),
 query_generation integer NOT NULL CHECK(query_generation BETWEEN 1 AND 2147483646),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(batch_id,reason,query_generation)
);
CREATE TABLE p11.finance_dispatches(
 batch_id p11.entity_id PRIMARY KEY REFERENCES p11.finance_batch_contexts(batch_id),
 submitted_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 prepared_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 approved_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 original_request_key text NOT NULL UNIQUE,
 intent_digest p11.sha256_hex NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(submitted_by<>prepared_by AND submitted_by<>approved_by AND prepared_by<>approved_by)
);
CREATE INDEX finance_batch_due ON p11.finance_batch_contexts(next_query_at,batch_id) WHERE dispatched_at IS NOT NULL;
CREATE INDEX finance_seller_orders ON p11.finance_batch_contexts(seller_id,batch_id);
CREATE INDEX finance_action_page ON p11.finance_actions(batch_id,case_version);

CREATE FUNCTION p11.guard_finance_original() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='settlement_batches' AND NOT EXISTS(SELECT 1 FROM p11.finance_batch_contexts WHERE batch_id=OLD.id) THEN IF TG_OP='DELETE' THEN RETURN OLD;END IF;RETURN NEW;END IF;
 IF TG_TABLE_NAME='settlement_items' AND NOT EXISTS(SELECT 1 FROM p11.finance_item_contexts WHERE item_id=OLD.id) THEN IF TG_OP='DELETE' THEN RETURN OLD;END IF;RETURN NEW;END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'original seller finance records are append-only';END IF;
 IF TG_TABLE_NAME='finance_batch_contexts' THEN
  IF (to_jsonb(NEW)-ARRAY['review_state','decision_id','dispatched_by','dispatched_at','query_generation','next_query_at','last_observation_id','review_required','updated_at']) IS DISTINCT FROM
     (to_jsonb(OLD)-ARRAY['review_state','decision_id','dispatched_by','dispatched_at','query_generation','next_query_at','last_observation_id','review_required','updated_at']) OR NEW.query_generation<OLD.query_generation OR NEW.query_generation>OLD.query_generation+1 OR
     (OLD.dispatched_at IS NOT NULL AND (NEW.dispatched_at IS DISTINCT FROM OLD.dispatched_at OR NEW.dispatched_by IS DISTINCT FROM OLD.dispatched_by OR NEW.decision_id IS DISTINCT FROM OLD.decision_id)) THEN RAISE EXCEPTION 'finance original intent/approval/dispatch is immutable';END IF;
 ELSIF TG_TABLE_NAME='settlement_batches' THEN
  IF (to_jsonb(NEW)-ARRAY['state','approved_by','evidence_hash','version']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['state','approved_by','evidence_hash','version']) OR NEW.version<>OLD.version+1 OR (OLD.state='SETTLED' AND NEW.state<>'SETTLED') THEN RAISE EXCEPTION 'finance batch requires a consecutive immutable-source action';END IF;
 ELSIF TG_TABLE_NAME='settlement_items' THEN
  IF (to_jsonb(NEW)-'state') IS DISTINCT FROM (to_jsonb(OLD)-'state') OR OLD.state='SETTLED' AND NEW.state<>'SETTLED' THEN RAISE EXCEPTION 'finance item amounts/original sources immutable';END IF;
 ELSE RAISE EXCEPTION 'finance history is append-only';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER finance_context_original BEFORE UPDATE OR DELETE ON p11.finance_batch_contexts FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_batch_original BEFORE UPDATE OR DELETE ON p11.settlement_batches FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_item_original BEFORE UPDATE OR DELETE ON p11.settlement_items FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_closure_original BEFORE UPDATE OR DELETE ON p11.finance_order_closures FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_item_context_original BEFORE UPDATE OR DELETE ON p11.finance_item_contexts FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_decision_original BEFORE UPDATE OR DELETE ON p11.finance_batch_decisions FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_observation_original BEFORE UPDATE OR DELETE ON p11.finance_observations FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_action_original BEFORE UPDATE OR DELETE ON p11.finance_actions FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_refund_original BEFORE UPDATE OR DELETE ON p11.finance_refund_mirrors FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_issue_original BEFORE UPDATE OR DELETE ON p11.finance_issues FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();
CREATE TRIGGER finance_dispatch_original BEFORE UPDATE OR DELETE ON p11.finance_dispatches FOR EACH ROW EXECUTE FUNCTION p11.guard_finance_original();

CREATE FUNCTION p11.check_finance_closure() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM p11.orders o WHERE o.id=NEW.order_id AND o.buyer_id=NEW.buyer_id AND o.seller_id=NEW.seller_id AND o.contract_hash=NEW.contract_hash AND o.state='CLOSED' AND o.version>=NEW.order_version AND (NEW.reason<>'ORIGINAL_DEADLINE_COMPLETED' OR o.deadline<=clock_timestamp())) THEN RAISE EXCEPTION 'finance closure must retain actual closed original order';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER finance_scope_closure AFTER INSERT ON p11.finance_order_closures DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_closure();

CREATE FUNCTION p11.check_finance_scope() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bid p11.entity_id;c p11.finance_batch_contexts;b p11.settlement_batches;a p11.finance_actions;
BEGIN
 IF TG_TABLE_NAME='settlement_batches' THEN bid:=NEW.id;ELSE bid:=NEW.batch_id;END IF;
 SELECT * INTO c FROM p11.finance_batch_contexts WHERE batch_id=bid;IF NOT FOUND THEN RETURN NEW;END IF;
 SELECT * INTO STRICT b FROM p11.settlement_batches WHERE id=bid;
 SELECT * INTO a FROM p11.finance_actions WHERE batch_id=bid ORDER BY case_version DESC LIMIT 1;
 IF NOT FOUND OR a.case_version<>b.version OR a.state<>b.state OR b.prepared_by IN(c.buyer_id,c.seller_id) OR b.approved_by IN(c.buyer_id,c.seller_id) OR
  NOT EXISTS(SELECT 1 FROM p11.orders o JOIN p11.payments p ON p.order_id=o.id WHERE o.id=c.order_id AND o.buyer_id=c.buyer_id AND o.seller_id=c.seller_id AND o.contract_hash=c.contract_hash AND p.id=c.payment_id AND p.environment=b.environment AND p.provider=b.provider) THEN RAISE EXCEPTION 'finance head must retain original C2C order/payment/action';END IF;
 IF EXISTS(SELECT 1 FROM p11.finance_actions x WHERE x.batch_id=bid AND x.case_version>1 AND NOT EXISTS(SELECT 1 FROM p11.finance_actions p WHERE p.batch_id=bid AND p.case_version=x.case_version-1)) THEN RAISE EXCEPTION 'finance actions must be consecutive';END IF;
 IF c.decision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM p11.finance_batch_decisions d WHERE d.id=c.decision_id AND d.batch_id=bid AND d.decision=c.review_state AND d.snapshot_digest=c.snapshot_digest AND d.reviewer_id NOT IN(c.buyer_id,c.seller_id,b.prepared_by)) THEN RAISE EXCEPTION 'finance review must preserve original independent snapshot';END IF;
 IF (c.review_state='APPROVED')<>(b.approved_by IS NOT NULL) OR (c.review_state='APPROVED' AND NOT EXISTS(SELECT 1 FROM p11.finance_batch_decisions d WHERE d.id=c.decision_id AND d.reviewer_id=b.approved_by)) THEN RAISE EXCEPTION 'finance approval head mismatch';END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.finance_item_contexts WHERE batch_id=bid) OR EXISTS(SELECT 1 FROM p11.batch_items bi WHERE bi.batch_id=bid AND NOT EXISTS(SELECT 1 FROM p11.finance_item_contexts x WHERE x.item_id=bi.item_id AND x.batch_id=bid)) THEN RAISE EXCEPTION 'finance batch requires original qualified items only';END IF;
 IF (SELECT count(*) FROM p11.finance_item_contexts WHERE batch_id=bid)<>(convert_from(c.snapshot_raw,'UTF8')::jsonb->>'positive_qualification_count')::integer OR (SELECT sum(i.gross_fen::numeric) FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id WHERE x.batch_id=bid)<>(convert_from(c.snapshot_raw,'UTF8')::jsonb->>'gross_fen')::numeric OR (SELECT sum(i.commission_fen::numeric) FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id WHERE x.batch_id=bid)<>(convert_from(c.snapshot_raw,'UTF8')::jsonb->>'commission_fen')::numeric OR (SELECT sum(i.seller_net_fen::numeric) FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id WHERE x.batch_id=bid)<>(convert_from(c.snapshot_raw,'UTF8')::jsonb->>'seller_net_fen')::numeric THEN RAISE EXCEPTION 'finance source totals must match frozen snapshot';END IF;
 IF c.dispatched_at IS NOT NULL AND (c.review_state<>'APPROVED' OR NOT EXISTS(SELECT 1 FROM p11.finance_dispatches d WHERE d.batch_id=bid AND d.submitted_by=c.dispatched_by AND d.prepared_by=b.prepared_by AND d.approved_by=b.approved_by AND d.original_request_key=b.original_request_key AND d.intent_digest=c.intent_digest AND d.submitted_by NOT IN(c.buyer_id,c.seller_id))) THEN RAISE EXCEPTION 'finance dispatch must retain distinct preparation/review/submission';END IF;
 IF c.last_observation_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM p11.finance_observations x WHERE x.id=c.last_observation_id AND x.batch_id=bid AND x.intent_digest=c.intent_digest AND x.query_generation<=c.query_generation) THEN RAISE EXCEPTION 'finance result must retain original intent and claimed generation';END IF;
 IF EXISTS(SELECT 1 FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id JOIN p11.trade_qualifications q ON q.id=x.qualification_id JOIN p11.accepted_usage_settlements u ON u.id=x.accepted_usage_id
  WHERE x.batch_id=bid AND (x.order_id<>c.order_id OR i.order_id<>c.order_id OR i.seller_id<>c.seller_id OR q.order_id<>c.order_id OR u.order_id<>c.order_id OR u.qualification_id<>q.id OR i.journal_id<>u.journal_id OR i.gross_fen<>q.gross_fen OR i.gross_fen<>u.gross_fen OR i.commission_fen<>u.commission_fen OR NOT EXISTS(SELECT 1 FROM p11.batch_items z WHERE z.batch_id=bid AND z.item_id=i.id))) THEN RAISE EXCEPTION 'finance item must retain original qualification/journal';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER finance_scope_context AFTER INSERT OR UPDATE ON p11.finance_batch_contexts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
CREATE CONSTRAINT TRIGGER finance_scope_batch AFTER INSERT OR UPDATE ON p11.settlement_batches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
CREATE CONSTRAINT TRIGGER finance_scope_action AFTER INSERT ON p11.finance_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
CREATE CONSTRAINT TRIGGER finance_scope_item AFTER INSERT ON p11.finance_item_contexts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
CREATE CONSTRAINT TRIGGER finance_scope_decision AFTER INSERT ON p11.finance_batch_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
CREATE CONSTRAINT TRIGGER finance_scope_dispatch AFTER INSERT ON p11.finance_dispatches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_finance_scope();
