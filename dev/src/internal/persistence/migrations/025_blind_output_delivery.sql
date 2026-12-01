-- SOURCE_ONLY / UNAPPLIED. 001--024 and registered native DDL remain frozen.
-- Output intent, original ciphertext delivery and private-read assertion only.
SET search_path=p11,public;

CREATE TABLE p11.blind_delivery_intents (
 id p11.entity_id PRIMARY KEY,
 profile text NOT NULL CHECK(profile='P11_BLIND_DELIVERY_1'),
 call_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_calls(id),
 lease_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_execution_leases(id),
 output_object_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_objects(id),
 asset_id p11.entity_id UNIQUE REFERENCES p11.assets(id),
 envelope_id p11.entity_id UNIQUE REFERENCES p11.envelopes(id),
 state text NOT NULL CHECK(state IN ('RESERVED','READY','READ_COMPLETE','REJECTED')),
 created_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 ready_at timestamptz,
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '30 minutes'),
 CHECK((state='RESERVED' AND asset_id IS NULL AND envelope_id IS NULL AND ready_at IS NULL) OR
       (state<>'RESERVED' AND asset_id IS NOT NULL AND envelope_id IS NOT NULL AND ready_at IS NOT NULL AND ready_at>=created_at AND ready_at<expires_at))
);
CREATE TABLE p11.blind_delivery_receipts (
 id p11.entity_id PRIMARY KEY,
 delivery_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.blind_delivery_intents(id),
 profile text NOT NULL CHECK(profile='P11_PRIVATE_READ_RECEIPT_1'),
 receipt_key_id p11.entity_id NOT NULL,
 receipt_hash p11.sha256_hex NOT NULL CHECK(receipt_hash=encode(sha256(receipt_raw),'hex')),
 receipt_raw bytea NOT NULL CHECK(octet_length(receipt_raw) BETWEEN 512 AND 8192),
 outcome text NOT NULL CHECK(outcome IN ('READ_COMPLETE','REJECTED')),
 created_at timestamptz NOT NULL,
 recorded_at timestamptz NOT NULL CHECK(recorded_at>=created_at)
);

-- Public ciphertext adds framing overhead; the plaintext/native input limit
-- is unchanged. Only a bound output may use the extra 2 MiB.
ALTER TABLE p11.assets DROP CONSTRAINT assets_bytes_check;
ALTER TABLE p11.assets ADD CONSTRAINT assets_bytes_check CHECK(bytes BETWEEN 0 AND 69206016 AND (visibility='CIPHERTEXT' OR bytes<=67108864));

CREATE FUNCTION p11.guard_blind_delivery_intent() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c p11.blind_calls%ROWTYPE; be p11.blind_execution_leases%ROWTYPE; l p11.execution_leases%ROWTYPE;
 a p11.attempts%ROWTYPE; r p11.resource_locks%ROWTYPE; j p11.jobs%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original output intent is retained'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'state'-'asset_id'-'envelope_id'-'ready_at') IS DISTINCT FROM (to_jsonb(OLD)-'state'-'asset_id'-'envelope_id'-'ready_at') OR
   (OLD.state<>'RESERVED' AND ROW(NEW.asset_id,NEW.envelope_id,NEW.ready_at) IS DISTINCT FROM ROW(OLD.asset_id,OLD.envelope_id,OLD.ready_at)) OR
   (OLD.state IN ('READ_COMPLETE','REJECTED') AND NEW IS DISTINCT FROM OLD) OR
   (OLD.state='READY' AND NEW.state NOT IN ('READY','READ_COMPLETE','REJECTED')) OR
   (OLD.state='RESERVED' AND NEW.state NOT IN ('RESERVED','READY')) THEN
   RAISE EXCEPTION 'Original output binding and final read claim cannot be replaced';
  END IF;
  RETURN NEW;
 END IF;
 SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=NEW.call_id;
 PERFORM id FROM p11.orders WHERE id=c.order_id FOR UPDATE;
 SELECT * INTO STRICT be FROM p11.blind_execution_leases WHERE id=NEW.lease_id;
 SELECT * INTO STRICT l FROM p11.execution_leases WHERE id=be.id;
 SELECT * INTO STRICT a FROM p11.attempts WHERE id=c.attempt_id;
 SELECT * INTO STRICT j FROM p11.jobs WHERE id=c.id;
 SELECT * INTO STRICT r FROM p11.resource_locks WHERE resource_id=c.resource_id;
 IF NEW.state<>'RESERVED' OR c.state<>'ACTIVE' OR c.deadline<=clock_timestamp() OR NEW.created_at>clock_timestamp() OR
  NEW.expires_at>c.deadline+interval '30 minutes' OR be.profile<>'P11_E2E_TEXT_ADMISSION_1' OR be.call_id<>c.id OR
  be.claim_device_id IS DISTINCT FROM c.device_id OR be.local_generation IS NULL OR l.blind_admission_id IS DISTINCT FROM be.id OR
  l.state NOT IN ('ISSUED','ACKED') OR l.expires_at<=clock_timestamp() OR l.attempt_id<>a.id OR l.job_id<>j.id OR
  l.resource_id<>a.resource_id OR l.resource_lock_generation<>a.resource_lock_generation OR l.fencing_token<>a.fencing_token OR
  a.state<>'RUNNING' OR j.state<>'RUNNING' OR j.current_attempt_id IS DISTINCT FROM a.id OR j.fencing_token<>a.fencing_token OR
  r.phase<>'ACTIVE' OR r.owner_attempt_id IS DISTINCT FROM a.id OR r.owner_session_id IS NOT NULL OR
  r.lock_generation<>l.resource_lock_generation OR r.expires_at IS DISTINCT FROM l.expires_at THEN
  RAISE EXCEPTION 'Output reservation needs the original current claimed execution and physical generation';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_delivery_intent_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_delivery_intents FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_delivery_intent();

CREATE FUNCTION p11.guard_blind_delivery_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Original signed private-read receipt is append-only'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_delivery_receipt_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_delivery_receipts FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_delivery_receipt();

-- Freeze the real published envelope/delivery and retain ciphertext metadata.
-- Cipher payload retirement remains explicit in blind_objects/blind_chunks.
CREATE FUNCTION p11.guard_blind_output_record() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE i p11.blind_delivery_intents%ROWTYPE; o p11.blind_objects%ROWTYPE; k p11.entity_id;
BEGIN
 IF TG_OP='DELETE' THEN k:=OLD.id; ELSE k:=NEW.id; END IF;
 SELECT * INTO i FROM p11.blind_delivery_intents WHERE
  (TG_TABLE_NAME='assets' AND asset_id=k) OR (TG_TABLE_NAME='envelopes' AND envelope_id=k) OR (TG_TABLE_NAME='deliveries' AND id=k);
 IF NOT FOUND THEN
  IF TG_TABLE_NAME='assets' THEN
   IF TG_OP<>'DELETE' THEN
    IF NEW.bytes>67108864 AND NOT EXISTS(SELECT 1 FROM p11.blind_objects ob WHERE NEW.visibility='CIPHERTEXT' AND NEW.storage_key='blind:'||ob.id::text AND ob.purpose='OUTPUT' AND ob.state='READY' AND ob.cipher_bytes=NEW.bytes) THEN
     RAISE EXCEPTION 'Cipher overhead is reserved for the original bound output';
    END IF;
   END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
 END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original output metadata is retained'; END IF;
 IF TG_OP='UPDATE' THEN
  IF TG_TABLE_NAME<>'assets' THEN
   IF NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'Original cipher delivery and envelope are immutable'; END IF;
  ELSE
   SELECT * INTO STRICT o FROM p11.blind_objects WHERE id=i.output_object_id;
   IF (to_jsonb(NEW)-'state'-'version'-'deleted_at') IS DISTINCT FROM (to_jsonb(OLD)-'state'-'version'-'deleted_at') OR
    (NEW.state<>OLD.state AND (o.state NOT IN ('REVOKED','EXPIRED') OR
      NOT ((OLD.state='READY' AND NEW.state='DELETE_PENDING') OR (OLD.state='DELETE_PENDING' AND NEW.state='DELETED')))) OR
    (OLD.deleted_at IS NOT NULL AND NEW.deleted_at IS DISTINCT FROM OLD.deleted_at) OR
    (NEW.deleted_at IS NOT NULL AND NEW.state<>'DELETED') THEN
    RAISE EXCEPTION 'Original output asset can only retire after its original cipher object';
   END IF;
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_output_asset_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.assets FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_output_record();
CREATE TRIGGER blind_output_envelope_guard BEFORE UPDATE OR DELETE ON p11.envelopes FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_output_record();
CREATE TRIGGER blind_output_delivery_guard BEFORE UPDATE OR DELETE ON p11.deliveries FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_output_record();

CREATE FUNCTION p11.check_blind_output(k p11.entity_id) RETURNS void LANGUAGE plpgsql AS $$
DECLARE i p11.blind_delivery_intents%ROWTYPE; c p11.blind_calls%ROWTYPE; ob p11.blind_objects%ROWTYPE;
 be p11.blind_execution_leases%ROWTYPE; l p11.execution_leases%ROWTYPE; a p11.attempts%ROWTYPE;
 d p11.deliveries%ROWTYPE; ast p11.assets%ROWTYPE; en p11.envelopes%ROWTYPE; rr p11.blind_delivery_receipts%ROWTYPE; x jsonb; m jsonb; q jsonb;
BEGIN
 SELECT * INTO STRICT i FROM p11.blind_delivery_intents WHERE id=k;
 SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=i.call_id;
 SELECT * INTO STRICT ob FROM p11.blind_objects WHERE id=i.output_object_id;
 SELECT * INTO STRICT be FROM p11.blind_execution_leases WHERE id=i.lease_id;
 SELECT * INTO STRICT l FROM p11.execution_leases WHERE id=be.id;
 SELECT * INTO STRICT a FROM p11.attempts WHERE id=c.attempt_id;
 x:=convert_from(ob.context_raw,'UTF8')::jsonb;
 IF ob.call_id<>c.id OR ob.purpose<>'OUTPUT' OR ob.direction<>'SELLER_TO_BUYER' OR ob.expires_at<>i.expires_at OR
  be.call_id<>c.id OR l.blind_admission_id IS DISTINCT FROM be.id OR l.attempt_id<>a.id OR l.job_id<>c.id OR
  l.resource_lock_generation<>a.resource_lock_generation OR l.fencing_token<>a.fencing_token OR
  x->>'delivery_id' IS DISTINCT FROM i.id::text OR x->>'delivery_revision' IS DISTINCT FROM '1' OR
  x->>'fencing_token' IS DISTINCT FROM a.fencing_token::text OR (x->>'deadline')::timestamptz IS DISTINCT FROM i.expires_at OR
  (x->>'original_hard_deadline')::timestamptz IS DISTINCT FROM c.deadline OR i.expires_at>c.deadline+interval '30 minutes' THEN
  RAISE EXCEPTION 'Original output intent, E2E lease and pre-encryption cipher context must bind atomically';
 END IF;
 IF i.state='RESERVED' THEN
  IF ob.state='READY' OR EXISTS(SELECT 1 FROM p11.deliveries WHERE id=i.id) OR EXISTS(SELECT 1 FROM p11.blind_delivery_receipts WHERE delivery_id=i.id) THEN
   RAISE EXCEPTION 'Reserved output cannot contain a fabricated delivery or read receipt';
  END IF;
  RETURN;
 END IF;
 SELECT * INTO STRICT d FROM p11.deliveries WHERE id=i.id;
 SELECT * INTO STRICT ast FROM p11.assets WHERE id=i.asset_id;
 SELECT * INTO STRICT en FROM p11.envelopes WHERE id=i.envelope_id;
 m:=convert_from(ob.manifest_raw,'UTF8')::jsonb;
 IF ob.ready_at IS NULL OR i.ready_at IS DISTINCT FROM ob.ready_at OR ob.state NOT IN ('READY','REVOKED','EXPIRED') OR
  ROW(d.job_id,d.attempt_id,d.fencing_token,d.revision::bigint,d.manifest_hash,d.state) IS DISTINCT FROM ROW(c.id,c.attempt_id,a.fencing_token,1::bigint,ob.manifest_hash,'WAITING_BUYER'::text) OR
  d.asset_ids IS DISTINCT FROM ARRAY[i.asset_id::text] OR d.validation_evidence_id IS NOT NULL OR
  ROW(ast.order_id,ast.owner_id,ast.job_id,ast.attempt_id,ast.visibility,ast.storage_key,ast.storage_digest,ast.bytes,ast.expires_at,ast.input_profile) IS DISTINCT FROM
  ROW(c.order_id,c.buyer_id,c.id,c.attempt_id,'CIPHERTEXT'::text,'blind:'||ob.id::text,ob.cipher_hash,ob.cipher_bytes,i.expires_at,'UNBOUND_ASSET'::text) OR
  ast.state NOT IN ('READY','DELETE_PENDING','DELETED') OR
  ROW(en.job_id,en.attempt_id,en.fencing_token,en.recipient_id,en.asset_id,en.profile_id,en.context_hash::text) IS DISTINCT FROM
  ROW(c.id,c.attempt_id,a.fencing_token,c.buyer_recipient_id,ast.id,'BINARY_STREAM_1'::text,m->>'context_hash') THEN
  RAISE EXCEPTION 'Real output asset/envelope/delivery must retain the original complete signed ciphertext';
 END IF;
 SELECT * INTO rr FROM p11.blind_delivery_receipts WHERE delivery_id=i.id;
 IF i.state='READY' THEN
  IF FOUND THEN RAISE EXCEPTION 'Read receipt must transition its original output intent atomically'; END IF;
 ELSE
  IF NOT FOUND OR rr.outcome<>i.state OR rr.created_at<i.ready_at OR rr.recorded_at>=i.expires_at OR rr.created_at>=i.expires_at THEN
   RAISE EXCEPTION 'Private read claim needs its original retained bounded signed receipt';
  END IF;
  q:=convert_from(rr.receipt_raw,'UTF8')::jsonb;
  IF q->>'profile_id' IS DISTINCT FROM rr.profile OR q->>'receipt_id' IS DISTINCT FROM rr.id::text OR q->>'call_id' IS DISTINCT FROM c.id::text OR
   q->>'order_id' IS DISTINCT FROM c.order_id::text OR q->>'contract_hash' IS DISTINCT FROM c.contract_hash::text OR
   q->>'buyer_id' IS DISTINCT FROM c.buyer_id::text OR q->>'seller_id' IS DISTINCT FROM c.seller_id::text OR
   q->>'delivery_id' IS DISTINCT FROM i.id::text OR q->>'delivery_revision' IS DISTINCT FROM '1' OR
   q->>'buyer_bundle_hash' IS DISTINCT FROM c.buyer_bundle_hash::text OR q->>'receipt_key_id' IS DISTINCT FROM rr.receipt_key_id::text OR
   q->>'attempt_id' IS DISTINCT FROM c.attempt_id::text OR q->>'fencing_token' IS DISTINCT FROM a.fencing_token::text OR
   q->>'object_id' IS DISTINCT FROM ob.id::text OR q->>'cipher_manifest_hash' IS DISTINCT FROM ob.manifest_hash::text OR
   q->>'cipher_context_hash' IS DISTINCT FROM m->>'context_hash' OR q->>'outcome' IS DISTINCT FROM rr.outcome OR
   q->>'signature_profile_id' IS DISTINCT FROM 'ED25519_JCS_1' OR (q->>'created_at')::timestamptz IS DISTINCT FROM rr.created_at THEN
   RAISE EXCEPTION 'Private read receipt must retain the original buyer/key/delivery/manifest scope';
  END IF;
 END IF;
END $$;

CREATE FUNCTION p11.verify_blind_output() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k p11.entity_id;
BEGIN
 IF TG_TABLE_NAME='blind_delivery_intents' THEN k:=NEW.id;
 ELSIF TG_TABLE_NAME='blind_delivery_receipts' THEN k:=NEW.delivery_id;
 ELSIF TG_TABLE_NAME='blind_objects' THEN
  IF NEW.purpose<>'OUTPUT' THEN RETURN NULL; END IF;
  SELECT id INTO STRICT k FROM p11.blind_delivery_intents WHERE output_object_id=NEW.id;
 ELSIF TG_TABLE_NAME='deliveries' THEN
  SELECT id INTO k FROM p11.blind_delivery_intents WHERE id=NEW.id;
  IF k IS NULL AND EXISTS(SELECT 1 FROM p11.blind_calls WHERE id=NEW.job_id) THEN RAISE EXCEPTION 'Blind delivery requires its original pre-encryption intent'; END IF;
 ELSIF TG_TABLE_NAME='assets' THEN
  SELECT id INTO k FROM p11.blind_delivery_intents WHERE asset_id=NEW.id;
  IF k IS NULL AND (NEW.bytes>67108864 OR NEW.storage_key LIKE 'blind:%') THEN RAISE EXCEPTION 'Blind asset requires its original output intent'; END IF;
 ELSE SELECT id INTO k FROM p11.blind_delivery_intents WHERE envelope_id=NEW.id;
 END IF;
 IF k IS NOT NULL THEN PERFORM p11.check_blind_output(k); END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER blind_output_intent_atomic AFTER INSERT OR UPDATE ON p11.blind_delivery_intents DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();
CREATE CONSTRAINT TRIGGER blind_output_object_atomic AFTER INSERT OR UPDATE ON p11.blind_objects DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();
CREATE CONSTRAINT TRIGGER blind_output_delivery_atomic AFTER INSERT OR UPDATE ON p11.deliveries DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();
CREATE CONSTRAINT TRIGGER blind_output_asset_atomic AFTER INSERT OR UPDATE ON p11.assets DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();
CREATE CONSTRAINT TRIGGER blind_output_envelope_atomic AFTER INSERT OR UPDATE ON p11.envelopes DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();
CREATE CONSTRAINT TRIGGER blind_output_receipt_atomic AFTER INSERT ON p11.blind_delivery_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_output();

-- The old generic acceptance path must not interpret this new read claim as a
-- paid trade. A future independent E2E usage/acceptance extension must define
-- its own original proof and forward transition, without weakening T1.
CREATE FUNCTION p11.guard_blind_trade_unproven() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='jobs' THEN
  IF NEW.blind_call_id IS NOT NULL AND (NEW.accepted_delivery_id IS NOT NULL OR NEW.state='ACCEPTED') THEN
   RAISE EXCEPTION 'Private read claim is not independent E2E business acceptance or trusted usage';
  END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM p11.blind_calls WHERE id=NEW.job_id) THEN RAISE EXCEPTION 'Legacy acceptance cannot consume an E2E private-read claim'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_trade_unproven_job_guard BEFORE UPDATE ON p11.jobs FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_trade_unproven();
CREATE TRIGGER blind_trade_unproven_acceptance_guard BEFORE INSERT OR UPDATE ON p11.acceptances FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_trade_unproven();

-- Preserve the original immutable grant and byte quota. An existing OUTPUT
-- may bind its first manifest during its reserved grace, even after compute.
CREATE OR REPLACE FUNCTION p11.guard_blind_object() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c p11.blind_calls%ROWTYPE; x jsonb; total bigint;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original cipher manifest metadata is retained'; END IF;
 SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=NEW.call_id;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'state'-'manifest_raw'-'manifest_hash'-'cipher_hash'-'cipher_bytes'-'ready_at') IS DISTINCT FROM
     (to_jsonb(OLD)-'state'-'manifest_raw'-'manifest_hash'-'cipher_hash'-'cipher_bytes'-'ready_at') OR
   (OLD.manifest_raw IS NOT NULL AND ROW(NEW.manifest_raw,NEW.manifest_hash,NEW.cipher_hash,NEW.cipher_bytes) IS DISTINCT FROM ROW(OLD.manifest_raw,OLD.manifest_hash,OLD.cipher_hash,OLD.cipher_bytes)) OR
   (OLD.state IN ('REVOKED','EXPIRED') AND NEW IS DISTINCT FROM OLD) OR
   (OLD.state='READY' AND NEW.state NOT IN ('READY','REVOKED','EXPIRED')) OR
   (OLD.state='UPLOADING' AND NEW.state='GRANTED') OR
   (OLD.ready_at IS NOT NULL AND NEW.ready_at IS DISTINCT FROM OLD.ready_at) THEN
   RAISE EXCEPTION 'Original cipher binding is immutable and cannot be revived';
  END IF;
 ELSE
  IF c.state<>'ACTIVE' OR NEW.state<>'GRANTED' OR NEW.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'Current original cipher grant required'; END IF;
 END IF;
 x:=convert_from(NEW.context_raw,'UTF8')::jsonb;
 IF x->>'object_id' IS DISTINCT FROM NEW.id::text OR x->>'job_id' IS DISTINCT FROM c.id::text OR
  x->>'order_id' IS DISTINCT FROM c.order_id::text OR x->>'attempt_id' IS DISTINCT FROM c.attempt_id::text OR
  x->>'contract_hash' IS DISTINCT FROM c.contract_hash::text OR x->>'service_mode' IS DISTINCT FROM 'E2E' OR
  x->>'privacy_profile' IS DISTINCT FROM 'PLATFORM_BLIND' OR x->>'purpose' IS DISTINCT FROM NEW.purpose OR
  x->>'direction' IS DISTINCT FROM NEW.direction OR x->>'stream_header' IS DISTINCT FROM '' OR
  x->>'seller_id' IS DISTINCT FROM c.seller_id::text OR x->>'buyer_id' IS DISTINCT FROM c.buyer_id::text OR
  x->>'kernel_environment_digest' IS DISTINCT FROM c.environment_digest::text OR
  x->>'local_policy_id' IS DISTINCT FROM c.local_policy_id::text OR x->>'api_profile_id' IS DISTINCT FROM c.protocol THEN
  RAISE EXCEPTION 'Cipher transport must retain the original public context';
 END IF;
 IF NEW.manifest_raw IS NOT NULL AND (TG_OP='INSERT' OR OLD.manifest_raw IS NULL) THEN
  PERFORM pg_advisory_xact_lock(hashtextextended('P11_BLIND_OWNER_1:'||c.buyer_id::text,0));
  SELECT coalesce(sum(ob.cipher_bytes),0) INTO total FROM p11.blind_objects ob JOIN p11.blind_calls cb ON cb.id=ob.call_id
   WHERE cb.buyer_id=c.buyer_id AND ob.state IN ('UPLOADING','READY') AND ob.id<>NEW.id;
  IF (c.state<>'ACTIVE' AND NOT (c.state='EXPIRED' AND NEW.purpose='OUTPUT' AND EXISTS(SELECT 1 FROM p11.blind_delivery_intents i WHERE i.call_id=c.id AND i.output_object_id=NEW.id AND i.state='RESERVED' AND i.expires_at>clock_timestamp()))) OR total+NEW.cipher_bytes>268435456 THEN RAISE EXCEPTION 'Bounded original cipher storage capacity exceeded'; END IF;
 END IF;
 RETURN NEW;
END;
$$;
