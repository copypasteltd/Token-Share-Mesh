-- R026 RCM / SOURCE_ONLY / UNAPPLIED. Published 001--034 remain byte-identical.
-- A calculation is not buyer acceptance, channel funds, cleanup or physical reuse.
-- Existing funding/refund/finance history and 001--034 original bytes stay fixed.
CREATE TABLE p11.rental_meter_calculations(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL REFERENCES p11.rental_authority_contexts(session_id),
 revision p11.counter NOT NULL CHECK(revision BETWEEN 1 AND 128),session_version p11.counter NOT NULL CHECK(session_version>0),
 summary_raw bytea NOT NULL CHECK(octet_length(summary_raw) BETWEEN 1 AND 16384),summary_digest p11.sha256_hex NOT NULL,
 funding_raw bytea NOT NULL CHECK(octet_length(funding_raw) BETWEEN 1 AND 4096),
 context_raw bytea NOT NULL CHECK(octet_length(context_raw) BETWEEN 1 AND 12288),context_digest p11.sha256_hex NOT NULL,last_item_digest p11.sha256_hex NOT NULL,
 history_digest p11.sha256_hex NOT NULL,candidate_count p11.counter NOT NULL CHECK(candidate_count BETWEEN 0 AND 65536),qualified_count p11.counter NOT NULL CHECK(qualified_count BETWEEN 0 AND candidate_count),
 last_report_digest p11.sha256_hex NOT NULL,available_ns bigint NOT NULL,fault_ns bigint NOT NULL,unknown_ns bigint NOT NULL,unreported_ns bigint NOT NULL,
 upper_bound timestamptz NOT NULL,observed_at timestamptz NOT NULL,state text NOT NULL CHECK(state IN('PROVISIONAL','AWAITING_INDEPENDENT_EVIDENCE','PENDING_BUYER')),
 charge_fen p11.money_fen,confirmed_ms bigint,created_by p11.entity_id NOT NULL REFERENCES p11.users(id),
 key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 32768),
 event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(session_id,revision),UNIQUE(id,session_id),CHECK(summary_digest=encode(sha256(summary_raw),'hex') AND context_digest=encode(sha256(context_raw),'hex')),
 CHECK(available_ns BETWEEN 0 AND 31536000000000000 AND fault_ns BETWEEN 0 AND 31536000000000000 AND unknown_ns BETWEEN 0 AND 31536000000000000 AND unreported_ns BETWEEN 0 AND unknown_ns),
 CHECK((charge_fen IS NULL)=(confirmed_ms IS NULL)),CHECK(confirmed_ms IS NULL OR confirmed_ms=available_ns/1000000)
);
CREATE TABLE p11.rental_meter_calculation_items(
 calculation_id p11.entity_id NOT NULL,session_id p11.entity_id NOT NULL,sequence p11.counter NOT NULL CHECK(sequence BETWEEN 1 AND 65536),
 interval_id p11.entity_id NOT NULL,verification_id p11.entity_id REFERENCES p11.rental_interval_verifications(id),
 item_raw bytea NOT NULL CHECK(octet_length(item_raw) BETWEEN 1 AND 8192),item_digest p11.sha256_hex NOT NULL,previous_item_digest p11.sha256_hex NOT NULL,
 source_configured boolean NOT NULL,eligible boolean NOT NULL,available_ns bigint NOT NULL,fault_ns bigint NOT NULL,unknown_ns bigint NOT NULL,window_ns bigint NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),PRIMARY KEY(calculation_id,sequence),UNIQUE(calculation_id,interval_id),
 FOREIGN KEY(calculation_id,session_id) REFERENCES p11.rental_meter_calculations(id,session_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(interval_id,session_id) REFERENCES p11.rental_availability_reports(interval_id,session_id),
 CHECK(item_digest=encode(sha256(item_raw),'hex')),CHECK(available_ns>=0 AND fault_ns>=0 AND unknown_ns>=0 AND window_ns BETWEEN 0 AND 10000000000),
 CHECK(available_ns+fault_ns+unknown_ns=window_ns),CHECK(eligible OR(available_ns=0 AND fault_ns=0 AND unknown_ns=window_ns))
);
CREATE TABLE p11.rental_meter_decisions(
 id p11.entity_id PRIMARY KEY,calculation_id p11.entity_id NOT NULL UNIQUE,session_id p11.entity_id NOT NULL,buyer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 decision text NOT NULL CHECK(decision IN('ACCEPT','REJECT')),reason_code text NOT NULL,
 calculation_digest p11.sha256_hex NOT NULL,history_digest p11.sha256_hex NOT NULL,key_digest p11.sha256_hex NOT NULL,request_digest p11.sha256_hex NOT NULL,
 safe_response bytea NOT NULL CHECK(octet_length(safe_response) BETWEEN 1 AND 8192),event_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.outbox_events(id) DEFERRABLE INITIALLY DEFERRED,
 created_at timestamptz NOT NULL,writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),UNIQUE(id,session_id),
 FOREIGN KEY(calculation_id,session_id) REFERENCES p11.rental_meter_calculations(id,session_id),
 CHECK((decision='ACCEPT' AND reason_code='ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED') OR(decision='REJECT' AND reason_code IN('ORIGINAL_DURATION_DISPUTED','INDEPENDENT_EVIDENCE_DISPUTED')))
);
ALTER TABLE p11.meter_statements ADD COLUMN authority_profile text NOT NULL DEFAULT 'LEGACY_UNVERIFIED' CHECK(authority_profile IN('LEGACY_UNVERIFIED','P11_ACCEPTED_RENTAL_HISTORY_1')),
 ADD COLUMN calculation_id p11.entity_id REFERENCES p11.rental_meter_calculations(id),ADD COLUMN buyer_decision_id p11.entity_id REFERENCES p11.rental_meter_decisions(id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE p11.accepted_rental_settlements(
 id p11.entity_id PRIMARY KEY,session_id p11.entity_id NOT NULL UNIQUE,order_id p11.entity_id NOT NULL REFERENCES p11.orders(id),
 calculation_id p11.entity_id NOT NULL UNIQUE,decision_id p11.entity_id NOT NULL UNIQUE,meter_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.meter_statements(id),
 qualification_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.trade_qualifications(id),journal_id p11.entity_id UNIQUE,
 verified_ms bigint NOT NULL CHECK(verified_ms>=0),gross_fen p11.money_fen NOT NULL,commission_fen p11.money_fen NOT NULL,provisional_seller_fen p11.money_fen NOT NULL,refund_due_fen p11.money_fen NOT NULL,
 evidence_hash p11.sha256_hex NOT NULL,safe_outcome bytea NOT NULL CHECK(octet_length(safe_outcome) BETWEEN 1 AND 8192),accepted_at timestamptz NOT NULL,
 writer_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),FOREIGN KEY(calculation_id,session_id) REFERENCES p11.rental_meter_calculations(id,session_id),
 FOREIGN KEY(decision_id,session_id) REFERENCES p11.rental_meter_decisions(id,session_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(journal_id,order_id) REFERENCES p11.journal_transactions(id,order_id),
 CHECK(gross_fen::numeric=commission_fen::numeric+provisional_seller_fen::numeric),CHECK((gross_fen=0 AND journal_id IS NULL) OR(gross_fen>0 AND journal_id IS NOT NULL))
);
CREATE TRIGGER rental_calculation_immutable BEFORE UPDATE OR DELETE ON p11.rental_meter_calculations FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_calculation_items_immutable BEFORE UPDATE OR DELETE ON p11.rental_meter_calculation_items FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER rental_meter_decision_immutable BEFORE UPDATE OR DELETE ON p11.rental_meter_decisions FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();
CREATE TRIGGER accepted_rental_immutable BEFORE UPDATE OR DELETE ON p11.accepted_rental_settlements FOR EACH ROW EXECUTE FUNCTION p11.reject_mutation();

CREATE FUNCTION p11.rental_meter_history_seal(j jsonb) RETURNS text LANGUAGE sql IMMUTABLE AS $$
 SELECT encode(sha256(convert_to(concat_ws(E'\n','P11/RENTAL/COMPLETE_HISTORY/1',j->>'context_sha256',j->>'last_item_sha256',j->>'candidate_count',j->>'qualified_candidate_count',j->>'last_report_sha256',j->>'available_ns',j->>'fault_ns',j->>'unknown_ns',j->>'unreported_ns',j->>'state',coalesce(j->>'verified_billable_ms',''),coalesce(j->>'discarded_submillisecond_ns',''),coalesce(j->>'charge_fen',''),coalesce(j->>'refund_fen',''))||E'\n','UTF8')),'hex')
$$;
-- A stored calculation is current only when every original row still selects the
-- same latest review/version/eligibility. No current flag supplied by a client.
CREATE FUNCTION p11.rental_meter_calculation_current(cid p11.entity_id,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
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

CREATE FUNCTION p11.guard_complete_rental_meter_item() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE report p11.rental_availability_reports%ROWTYPE;ver p11.rental_interval_verifications%ROWTYPE;item jsonb;original jsonb;segments jsonb;previous p11.rental_meter_calculation_items%ROWTYPE;
BEGIN
 SELECT * INTO STRICT report FROM p11.rental_availability_reports WHERE interval_id=NEW.interval_id AND session_id=NEW.session_id;
 item:=convert_from(NEW.item_raw,'UTF8')::jsonb;original:=convert_from(report.report_raw,'UTF8')::jsonb;
 IF(NEW.sequence=report.sequence AND item->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1' AND item->>'session_id'=NEW.session_id AND item->>'sequence'=NEW.sequence::text AND item->>'interval_id'=report.interval_id AND item->>'report_sha256'=report.report_digest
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
CREATE TRIGGER complete_rental_meter_item_guard BEFORE INSERT ON p11.rental_meter_calculation_items FOR EACH ROW EXECUTE FUNCTION p11.guard_complete_rental_meter_item();

CREATE FUNCTION p11.guard_complete_rental_meter() RETURNS trigger LANGUAGE plpgsql AS $$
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
 IF(NEW.writer_xact=pg_current_xact_id() AND NEW.session_version=s.version AND NEW.revision=coalesce((SELECT max(revision)+1 FROM p11.rental_meter_calculations WHERE session_id=s.id),1)
 AND NEW.observed_at<=clock_timestamp() AND NEW.upper_bound<=NEW.observed_at AND NEW.candidate_count=total AND NEW.qualified_count=qualified AND NEW.last_report_digest=last_hash AND NEW.last_item_digest=tail
 AND total=(SELECT count(*) FROM p11.rental_availability_reports WHERE session_id=s.id) AND total=coalesce((SELECT max(sequence) FROM p11.rental_meter_calculation_items WHERE calculation_id=NEW.id),0)
 AND NEW.available_ns=available AND NEW.fault_ns=faults AND NEW.unknown_ns=elapsed-available-faults AND NEW.unreported_ns=elapsed-covered AND elapsed>=0 AND covered<=elapsed
 AND j->>'profile_id'='P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1' AND j->'scope'=jsonb_build_object('session_id',c.session_id,'order_id',c.order_id,'buyer_id',c.buyer_id,'seller_id',c.seller_id,'device_id',c.device_id,'resource_id',c.resource_id,'resource_lock_generation',c.resource_lock_generation::text,'environment_revision',c.environment_revision,'kernel_environment_digest',c.kernel_environment_digest,'execution_manifest_hash',c.manifest_hash)
 AND(j->>'session_version')::bigint=s.version AND(j->>'upper_bound')::timestamptz=NEW.upper_bound AND(j->>'observed_at')::timestamptz=NEW.observed_at
 AND j->>'funding_snapshot_sha256'~'^[a-f0-9]{64}$' AND j->>'candidate_count'=NEW.candidate_count::text AND j->>'qualified_candidate_count'=NEW.qualified_count::text
 AND j->>'last_report_sha256'=NEW.last_report_digest AND j->>'context_sha256'=NEW.context_digest AND j->>'last_item_sha256'=NEW.last_item_digest AND j->>'history_sha256'=NEW.history_digest AND NEW.history_digest=p11.rental_meter_history_seal(j)
 AND j->>'available_ns'=NEW.available_ns::text AND j->>'fault_ns'=NEW.fault_ns::text AND j->>'unknown_ns'=NEW.unknown_ns::text AND j->>'unreported_ns'=NEW.unreported_ns::text AND j->>'state'=NEW.state
 AND j->'buyer_accepted'='false'::jsonb AND j->'budget_released'='false'::jsonb
 AND(j-ARRAY['observed_at','candidate_count','qualified_candidate_count','last_report_sha256','available_ns','fault_ns','unknown_ns','unreported_ns','verified_billable_ms','discarded_submillisecond_ns','charge_fen','refund_fen','context_sha256','last_item_sha256','history_sha256','state','buyer_accepted','budget_released'])=context
 AND j->'price'=s.hourly_price_snapshot AND(j->>'confirmed_budget_fen')::bigint=s.budget_fen
 AND v->>'profile_id'='P11_RENTAL_METER_CALCULATION_1' AND v->>'calculation_id'=NEW.id AND v->>'session_id'=s.id AND(v->>'revision')::bigint=NEW.revision AND v->>'calculation_sha256'=NEW.summary_digest AND v->'summary'=j AND v->'original_history_current'='true'::jsonb AND(v->>'created_at')::timestamptz=NEW.observed_at AND NOT(v?'buyer_decision')
 AND NOT EXISTS(SELECT 1 FROM p11.rental_meter_calculation_items item WHERE calc_item.calculation_id=NEW.id AND calc_item.writer_xact<>NEW.writer_xact)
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
   OR(selected_id IS NOT NULL AND(item_json->>'verification_version' IS DISTINCT FROM selected_version::text OR item_json->>'verification_state' IS DISTINCT FROM CASE WHEN selected_state='APPROVED' AND NOT expected_eligible THEN 'APPROVED_NOT_CURRENT' ELSE selected_state END)) THEN RAISE EXCEPTION 'each calculation selects the current exact original review';END IF;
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
 known:=NEW.qualified_count>0 OR(s.started_at IS NULL AND s.stopped_at IS NOT NULL AND NEW.candidate_count=0);
 expected_state:=CASE WHEN NOT known THEN 'AWAITING_INDEPENDENT_EVIDENCE' WHEN s.stopped_at IS NULL THEN 'PROVISIONAL' WHEN NEW.unknown_ns=0 THEN 'PENDING_BUYER' ELSE 'AWAITING_INDEPENDENT_EVIDENCE' END;
 IF NEW.state<>expected_state OR known<>(NEW.charge_fen IS NOT NULL) OR(j->>'original_session_stopped')::boolean<>(s.stopped_at IS NOT NULL AND s.state IN('STOPPING','CLEANING','CLOSED','QUARANTINED','FAULTED'))
 OR(j->>'paid_fen')::bigint<allocation.amount_fen OR(j->>'paid_fen')::bigint<s.budget_fen THEN RAISE EXCEPTION 'unknown or provisional rental money state must remain explicit';END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.rental_renewals WHERE session_id=s.id AND state='APPLIED') AND(j->>'paid_fen')::bigint<>allocation.amount_fen THEN RAISE EXCEPTION 'initial rental paid snapshot cannot be inflated';END IF;
 IF NEW.charge_fen IS NOT NULL THEN
  rate:=j#>'{price,hour_rate}';expected_amount:=least(ceil((NEW.available_ns/1000000)::numeric*(rate->>'numerator_fen')::numeric/(3600000*(rate->>'denominator_units')::numeric)),s.budget_fen::numeric);
  IF NEW.charge_fen<>expected_amount OR NEW.confirmed_ms<>NEW.available_ns/1000000 OR(j->>'verified_billable_ms')::bigint<>NEW.confirmed_ms OR(j->>'discarded_submillisecond_ns')::bigint<>NEW.available_ns%1000000 OR(j->>'charge_fen')::bigint<>NEW.charge_fen THEN RAISE EXCEPTION 'hourly duration floors once and rational amount ceilings once';END IF;
 ELSIF j?'charge_fen' OR j?'verified_billable_ms' OR j?'refund_fen' OR j?'discarded_submillisecond_ns' THEN RAISE EXCEPTION 'unknown monetary outcome cannot be inferred zero';END IF;
 IF NEW.state='PENDING_BUYER' THEN
  IF s.stopped_at IS NULL OR NEW.unknown_ns<>0 OR NEW.unreported_ns<>0 OR NEW.charge_fen IS NULL OR(j->>'refund_fen')::bigint<>(j->>'paid_fen')::bigint-NEW.charge_fen THEN RAISE EXCEPTION 'final buyer review needs complete known stopped interval';END IF;
 ELSIF j?'refund_fen' THEN RAISE EXCEPTION 'provisional or unknown period cannot infer final refund';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER complete_rental_meter_guard BEFORE INSERT ON p11.rental_meter_calculations FOR EACH ROW EXECUTE FUNCTION p11.guard_complete_rental_meter();

CREATE FUNCTION p11.guard_complete_rental_decision() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE calc p11.rental_meter_calculations%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;v jsonb;
BEGIN
 SELECT * INTO STRICT calc FROM p11.rental_meter_calculations WHERE id=NEW.calculation_id AND session_id=NEW.session_id;SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id;
 v:=convert_from(NEW.safe_response,'UTF8')::jsonb;
 IF calc.writer_xact=pg_current_xact_id() OR NEW.writer_xact<>pg_current_xact_id() OR NEW.buyer_id<>c.buyer_id OR NOT p11.rental_interval_role_current(NEW.buyer_id,'BUYER',clock_timestamp())
 OR NEW.calculation_digest<>calc.summary_digest OR NEW.history_digest<>calc.history_digest OR NEW.created_at<calc.observed_at OR NEW.created_at>clock_timestamp()
 OR calc.revision<>(SELECT max(revision) FROM p11.rental_meter_calculations WHERE session_id=NEW.session_id)
 OR(v->>'decision_id'=NEW.id AND v->>'calculation_id'=calc.id AND v->>'decision'=NEW.decision AND v->>'reason_code'=NEW.reason_code AND v->>'buyer_id'=NEW.buyer_id AND(v->>'created_at')::timestamptz=NEW.created_at AND(v?'billing')=(NEW.decision='ACCEPT')) IS NOT TRUE THEN RAISE EXCEPTION 'later original buyer hourly decision required';END IF;
 IF NEW.decision='ACCEPT' AND(calc.state<>'PENDING_BUYER' OR NOT p11.rental_meter_calculation_current(calc.id,clock_timestamp())) THEN RAISE EXCEPTION 'changed or unknown original meter cannot be accepted';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER complete_rental_decision_guard BEFORE INSERT ON p11.rental_meter_decisions FOR EACH ROW EXECUTE FUNCTION p11.guard_complete_rental_decision();

CREATE FUNCTION p11.guard_accepted_rental_meter_parent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN
  IF OLD.authority_profile='P11_ACCEPTED_RENTAL_HISTORY_1' THEN RAISE EXCEPTION 'accepted original hourly meter immutable';END IF;
  IF TG_OP='DELETE' THEN RETURN OLD;END IF;IF NEW.authority_profile<>OLD.authority_profile THEN RAISE EXCEPTION 'legacy meter cannot promote';END IF;RETURN NEW;
 END IF;
 IF NEW.authority_profile='LEGACY_UNVERIFIED' THEN IF EXISTS(SELECT 1 FROM p11.rental_authority_contexts WHERE session_id=NEW.session_id) THEN RAISE EXCEPTION 'original rental cannot accept legacy final meter';END IF;RETURN NEW;END IF;
 IF NOT NEW.is_final OR NEW.calculation_id IS NULL OR NEW.buyer_decision_id IS NULL THEN RAISE EXCEPTION 'accepted original meter needs deferred buyer decision';END IF;RETURN NEW;
END $$;
CREATE TRIGGER accepted_rental_meter_parent_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.meter_statements FOR EACH ROW EXECUTE FUNCTION p11.guard_accepted_rental_meter_parent();

CREATE FUNCTION p11.check_complete_rental_atomic() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE calc p11.rental_meter_calculations%ROWTYPE;decision p11.rental_meter_decisions%ROWTYPE;bill p11.accepted_rental_settlements%ROWTYPE;c p11.rental_authority_contexts%ROWTYPE;event p11.outbox_events%ROWTYPE;j jsonb;safe jsonb;valid boolean;eid p11.entity_id;
BEGIN
 IF TG_TABLE_NAME='rental_meter_calculations' THEN
  SELECT * INTO STRICT calc FROM p11.rental_meter_calculations WHERE id=NEW.id;SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=calc.event_id;
  IF calc.writer_xact<>pg_current_xact_id() OR(event.aggregate_type='RENTAL_METER_CALCULATION' AND event.aggregate_id=calc.id AND event.aggregate_version=calc.revision AND event.event_type='RentalMeterCalculated' AND event.safe_payload->>'calculation_sha256'=calc.summary_digest AND event.safe_payload->>'history_sha256'=calc.history_digest AND event.safe_payload->>'session_id'=calc.session_id AND event.safe_payload->'buyer_accepted'='false'::jsonb AND event.safe_payload->'budget_released'='false'::jsonb) IS NOT TRUE THEN RAISE EXCEPTION 'complete calculation and safe event atomic';END IF;
  IF calc.state='PENDING_BUYER' AND NOT p11.rental_meter_calculation_current(calc.id,clock_timestamp()) THEN RAISE EXCEPTION 'complete stopped meter qualification changed before commit';END IF;RETURN NEW;
 ELSIF TG_TABLE_NAME='rental_meter_calculation_items' THEN
  SELECT * INTO STRICT calc FROM p11.rental_meter_calculations WHERE id=NEW.calculation_id;
  IF NEW.writer_xact<>calc.writer_xact OR NEW.sequence>calc.candidate_count THEN RAISE EXCEPTION 'calculation items cannot append to committed history';END IF;RETURN NEW;
 ELSIF TG_TABLE_NAME='rental_meter_decisions' THEN
  SELECT * INTO STRICT decision FROM p11.rental_meter_decisions WHERE id=NEW.id;
 ELSE
  IF TG_TABLE_NAME='accepted_rental_settlements' THEN eid:=NEW.decision_id;ELSE eid:=NEW.buyer_decision_id;END IF;
  IF eid IS NULL THEN RETURN NEW;END IF;SELECT * INTO STRICT decision FROM p11.rental_meter_decisions WHERE id=eid;
 END IF;
 SELECT * INTO STRICT calc FROM p11.rental_meter_calculations WHERE id=decision.calculation_id;SELECT * INTO STRICT c FROM p11.rental_authority_contexts WHERE session_id=decision.session_id;SELECT * INTO STRICT event FROM p11.outbox_events WHERE id=decision.event_id;
 IF(event.aggregate_type='RENTAL_METER_DECISION' AND event.aggregate_id=decision.id AND event.event_type='RentalMeterBuyerDecided' AND event.safe_payload->>'decision_id'=decision.id AND event.safe_payload->>'calculation_id'=calc.id AND event.safe_payload->>'session_id'=c.session_id AND event.safe_payload->>'buyer_id'=c.buyer_id AND event.safe_payload->>'history_sha256'=calc.history_digest AND event.safe_payload->>'calculation_sha256'=calc.summary_digest AND event.safe_payload->>'decision'=decision.decision AND event.safe_payload->'physical_resource_released'='false'::jsonb AND(event.safe_payload->>'has_billing_qualification')::boolean=(decision.decision='ACCEPT')) IS NOT TRUE THEN RAISE EXCEPTION 'original hourly decision event differs';END IF;
 IF decision.writer_xact<>pg_current_xact_id() OR NOT p11.rental_interval_role_current(decision.buyer_id,'BUYER',clock_timestamp()) THEN RAISE EXCEPTION 'current original buyer decision authority required at commit';END IF;
 IF decision.decision='REJECT' THEN IF EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE decision_id=decision.id) THEN RAISE EXCEPTION 'rejection cannot consume hourly budget';END IF;RETURN NEW;END IF;
 SELECT * INTO STRICT bill FROM p11.accepted_rental_settlements WHERE decision_id=decision.id;j:=convert_from(calc.summary_raw,'UTF8')::jsonb;safe:=convert_from(bill.safe_outcome,'UTF8')::jsonb;
 SELECT EXISTS(SELECT 1 FROM p11.meter_statements m JOIN p11.trade_qualifications q ON q.source_id=m.id AND q.source_type='FINAL_RENTAL_METER'
 JOIN p11.budget_reservations b ON b.purpose_ref=m.session_id AND b.order_id=c.order_id
 WHERE m.id=bill.meter_id AND m.calculation_id=calc.id AND m.buyer_decision_id=decision.id AND m.authority_profile='P11_ACCEPTED_RENTAL_HISTORY_1' AND m.is_final AND m.session_id=c.session_id AND m.confirmed_duration_ms=bill.verified_ms AND m.amount_fen=bill.gross_fen AND m.evidence_hash=bill.evidence_hash
 AND q.id=bill.qualification_id AND q.order_id=c.order_id AND q.gross_fen=bill.gross_fen AND q.evidence_hash=bill.evidence_hash AND b.qualification_id=q.id AND b.consumed_fen=bill.gross_fen AND b.state=CASE WHEN bill.gross_fen=0 THEN 'RELEASED' ELSE 'CONSUMED' END) INTO valid;
 IF NOT valid OR bill.writer_xact<>pg_current_xact_id() OR decision.writer_xact<>pg_current_xact_id() OR bill.order_id<>c.order_id OR bill.session_id<>c.session_id OR bill.calculation_id<>calc.id OR calc.state<>'PENDING_BUYER' OR NOT p11.rental_meter_calculation_current(calc.id,clock_timestamp())
 OR bill.gross_fen<>calc.charge_fen OR bill.verified_ms<>calc.confirmed_ms OR bill.refund_due_fen<>(j->>'paid_fen')::bigint-bill.gross_fen OR bill.accepted_at<>decision.created_at
 OR bill.commission_fen<>floor(bill.gross_fen::numeric*(j#>>'{price,commission_bps}')::numeric/10000)
 OR(safe->>'journal_id') IS DISTINCT FROM bill.journal_id::text
 OR(safe->>'profile_id'='P11_ACCEPTED_RENTAL_HISTORY_1' AND safe->>'qualification_id'=bill.qualification_id AND safe->>'final_meter_id'=bill.meter_id AND(safe->>'gross_fen')::bigint=bill.gross_fen AND(safe->>'commission_fen')::bigint=bill.commission_fen AND(safe->>'provisional_seller_fen')::bigint=bill.provisional_seller_fen AND(safe->>'refund_due_fen')::bigint=bill.refund_due_fen AND safe->>'meaning'='ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE' AND convert_from(decision.safe_response,'UTF8')::jsonb->'billing'=safe) IS NOT TRUE THEN RAISE EXCEPTION 'hourly acceptance, final meter, qualified budget and mirror outcome must commit together';END IF;
 IF bill.gross_fen>0 THEN
  IF NOT EXISTS(SELECT 1 FROM p11.journal_transactions h WHERE h.id=bill.journal_id AND h.order_id=c.order_id AND h.source_type='P11_ACCEPTED_RENTAL_HISTORY_1' AND h.source_id=bill.qualification_id AND h.writer_xact=pg_current_xact_id())
  OR EXISTS(SELECT 1 FROM p11.journal_entries e JOIN p11.ledger_accounts a ON a.id=e.account_id WHERE e.journal_id=bill.journal_id AND(a.classification<>'NON_CUSTODIAL_MIRROR' OR a.currency<>'CNY' OR a.account_code NOT IN('SERVICE_CONSUMED_MIRROR','SELLER_EARNED_PROVISIONAL_MIRROR','PLATFORM_COMMISSION_ACCRUED_MIRROR')))
  OR(SELECT coalesce(sum(e.amount_fen),0) FROM p11.journal_entries e JOIN p11.ledger_accounts a ON a.id=e.account_id WHERE e.journal_id=bill.journal_id AND a.account_code='SERVICE_CONSUMED_MIRROR')<>bill.gross_fen
  OR(SELECT coalesce(sum(e.amount_fen),0) FROM p11.journal_entries e JOIN p11.ledger_accounts a ON a.id=e.account_id WHERE e.journal_id=bill.journal_id AND a.account_code='SELLER_EARNED_PROVISIONAL_MIRROR')<>-bill.provisional_seller_fen
  OR(SELECT coalesce(sum(e.amount_fen),0) FROM p11.journal_entries e JOIN p11.ledger_accounts a ON a.id=e.account_id WHERE e.journal_id=bill.journal_id AND a.account_code='PLATFORM_COMMISSION_ACCRUED_MIRROR')<>-bill.commission_fen THEN RAISE EXCEPTION 'hourly noncustodial journal lines differ from original accepted amount';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER complete_meter_atomic AFTER INSERT ON p11.rental_meter_calculations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_complete_rental_atomic();
CREATE CONSTRAINT TRIGGER complete_meter_items_atomic AFTER INSERT ON p11.rental_meter_calculation_items DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_complete_rental_atomic();
CREATE CONSTRAINT TRIGGER complete_meter_decision_atomic AFTER INSERT ON p11.rental_meter_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_complete_rental_atomic();
CREATE CONSTRAINT TRIGGER accepted_rental_billing_atomic AFTER INSERT ON p11.accepted_rental_settlements DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_complete_rental_atomic();
CREATE CONSTRAINT TRIGGER accepted_meter_parent_atomic AFTER INSERT ON p11.meter_statements DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.check_complete_rental_atomic();

-- Original seller-finance batches accept either the prior token-usage source or
-- this original accepted rental. Exactly one source kind; no wallet/payout added.
ALTER TABLE p11.finance_item_contexts ALTER COLUMN accepted_usage_id DROP NOT NULL,
 ADD COLUMN accepted_rental_id p11.entity_id UNIQUE REFERENCES p11.accepted_rental_settlements(id),
 ADD CONSTRAINT finance_one_original_billing_source CHECK((accepted_usage_id IS NOT NULL)<>(accepted_rental_id IS NOT NULL));
CREATE FUNCTION p11.guard_hourly_finance_item() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE accepted p11.accepted_rental_settlements%ROWTYPE;item p11.settlement_items%ROWTYPE;batch p11.finance_batch_contexts%ROWTYPE;
BEGIN
 IF NEW.accepted_rental_id IS NULL THEN RETURN NEW;END IF;
 SELECT * INTO STRICT accepted FROM p11.accepted_rental_settlements WHERE id=NEW.accepted_rental_id;
 SELECT * INTO STRICT item FROM p11.settlement_items WHERE id=NEW.item_id;SELECT * INTO STRICT batch FROM p11.finance_batch_contexts WHERE batch_id=NEW.batch_id;
 IF NEW.order_id<>accepted.order_id OR NEW.order_id<>batch.order_id OR NEW.qualification_id<>accepted.qualification_id OR item.order_id<>accepted.order_id OR item.journal_id IS DISTINCT FROM accepted.journal_id OR item.gross_fen<>accepted.gross_fen OR item.commission_fen<>accepted.commission_fen OR item.seller_net_fen<>accepted.provisional_seller_fen OR item.seller_id<>batch.seller_id THEN RAISE EXCEPTION 'finance rental item must retain original accepted meter and mirror';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hourly_finance_item_guard BEFORE INSERT ON p11.finance_item_contexts FOR EACH ROW EXECUTE FUNCTION p11.guard_hourly_finance_item();

CREATE OR REPLACE FUNCTION p11.check_finance_scope() RETURNS trigger LANGUAGE plpgsql AS $$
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
 IF EXISTS(SELECT 1 FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id JOIN p11.trade_qualifications q ON q.id=x.qualification_id JOIN LATERAL(SELECT id,order_id,qualification_id,journal_id,gross_fen,commission_fen FROM p11.accepted_usage_settlements WHERE id=x.accepted_usage_id UNION ALL SELECT id,order_id,qualification_id,journal_id,gross_fen,commission_fen FROM p11.accepted_rental_settlements WHERE id=x.accepted_rental_id)u ON true
  WHERE x.batch_id=bid AND (x.order_id<>c.order_id OR i.order_id<>c.order_id OR i.seller_id<>c.seller_id OR q.order_id<>c.order_id OR u.order_id<>c.order_id OR u.qualification_id<>q.id OR i.journal_id<>u.journal_id OR i.gross_fen<>q.gross_fen OR i.gross_fen<>u.gross_fen OR i.commission_fen<>u.commission_fen OR NOT EXISTS(SELECT 1 FROM p11.batch_items z WHERE z.batch_id=bid AND z.item_id=i.id))) THEN RAISE EXCEPTION 'finance item must retain original qualification/journal';END IF;
 RETURN NEW;
END $$;

