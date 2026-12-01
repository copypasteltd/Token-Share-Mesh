-- SOURCE ONLY / UNAPPLIED. Cipher transport does not grant execution or usage.
-- Existing 001--022 are frozen. Native plaintext admission remains unchanged.
SET search_path = p11, public;

ALTER TABLE p11.jobs ADD COLUMN blind_call_id p11.entity_id;
CREATE TABLE p11.blind_calls (
 id p11.entity_id PRIMARY KEY REFERENCES p11.jobs(id) DEFERRABLE INITIALLY DEFERRED,
 profile text NOT NULL CHECK(profile='P11_BLIND_CALL_1'),
 client_call_id p11.entity_id NOT NULL,
 request_hash p11.sha256_hex NOT NULL,
 order_id p11.entity_id NOT NULL REFERENCES p11.orders(id),
 buyer_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 seller_id p11.entity_id NOT NULL REFERENCES p11.users(id),
 contract_hash p11.sha256_hex NOT NULL,
 funding_id p11.entity_id NOT NULL REFERENCES p11.order_fundings(id),
 payment_id p11.entity_id NOT NULL REFERENCES p11.payments(id),
 attempt_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.attempts(id) DEFERRABLE INITIALLY DEFERRED,
 device_id p11.entity_id NOT NULL REFERENCES p11.devices(id),
 capability_id p11.entity_id NOT NULL REFERENCES p11.capabilities(id),
 resource_id p11.entity_id NOT NULL REFERENCES p11.resources(id),
 device_fingerprint p11.sha256_hex NOT NULL,
 buyer_recipient_id p11.entity_id NOT NULL,
 buyer_bundle_hash p11.sha256_hex NOT NULL,
 seller_recipient_id p11.entity_id NOT NULL,
 seller_bundle_hash p11.sha256_hex NOT NULL,
 local_policy_id p11.entity_id NOT NULL,
 environment_digest p11.sha256_hex NOT NULL,
 public_model p11.entity_id NOT NULL,
 protocol text NOT NULL CHECK(protocol IN ('P11_CHAT_TEXT_NATIVE_1','P11_RESPONSES_TEXT_NATIVE_1','P11_MESSAGES_TEXT_NATIVE_1')),
 reservation_id p11.entity_id NOT NULL UNIQUE REFERENCES p11.budget_reservations(id) DEFERRABLE INITIALLY DEFERRED,
 maximum_fen bigint NOT NULL CHECK(maximum_fen>0),
 deadline timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN ('ACTIVE','REVOKED','EXPIRED')),
 created_at timestamptz NOT NULL,
 UNIQUE(buyer_id,client_call_id),
 UNIQUE(id,order_id,seller_id),
 FOREIGN KEY(buyer_recipient_id,buyer_bundle_hash) REFERENCES p11.endpoint_public_bundles(recipient_id,bundle_hash),
 FOREIGN KEY(seller_recipient_id,seller_bundle_hash) REFERENCES p11.endpoint_public_bundles(recipient_id,bundle_hash),
 CHECK(buyer_id<>seller_id AND buyer_recipient_id<>seller_recipient_id AND deadline>created_at)
);
ALTER TABLE p11.jobs ADD CONSTRAINT jobs_blind_call_fk FOREIGN KEY(blind_call_id) REFERENCES p11.blind_calls(id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE p11.jobs ADD CONSTRAINT jobs_blind_call_shape CHECK(blind_call_id IS NULL OR (blind_call_id=id AND invocation_profile='UNBOUND_JOB' AND input_asset_id IS NULL));

CREATE TABLE p11.blind_objects (
 id p11.entity_id PRIMARY KEY,
 call_id p11.entity_id NOT NULL REFERENCES p11.blind_calls(id),
 direction text NOT NULL CHECK(direction IN ('BUYER_TO_SELLER','SELLER_TO_BUYER')),
 purpose text NOT NULL CHECK(purpose IN ('INPUT','OUTPUT','CONTROL')),
 context_raw bytea NOT NULL CHECK(octet_length(context_raw) BETWEEN 256 AND 16384),
 context_hash p11.sha256_hex NOT NULL UNIQUE CHECK(context_hash=encode(sha256(context_raw),'hex')),
 wire_limit bigint NOT NULL CHECK(wire_limit BETWEEN 64 AND 69206016),
 data_limit bigint NOT NULL CHECK(data_limit BETWEEN 0 AND 67108864),
 record_limit bigint NOT NULL CHECK(record_limit BETWEEN 2 AND 131072),
 expires_at timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN ('GRANTED','UPLOADING','READY','REVOKED','EXPIRED')),
 manifest_raw bytea CHECK(octet_length(manifest_raw) BETWEEN 256 AND 8192),
 manifest_hash p11.sha256_hex,
 cipher_hash p11.sha256_hex,
 cipher_bytes bigint CHECK(cipher_bytes BETWEEN 1 AND 69206016),
 created_at timestamptz NOT NULL,
 ready_at timestamptz,
 UNIQUE(call_id,direction,purpose),
 CHECK((manifest_raw IS NULL AND manifest_hash IS NULL AND cipher_hash IS NULL AND cipher_bytes IS NULL AND state IN ('GRANTED','REVOKED','EXPIRED')) OR
       (manifest_raw IS NOT NULL AND manifest_hash IS NOT NULL AND cipher_hash IS NOT NULL AND cipher_bytes IS NOT NULL AND cipher_bytes<=wire_limit AND state<>'GRANTED')),
 CHECK((state='READY')=(ready_at IS NOT NULL) OR state IN ('REVOKED','EXPIRED')),
 CHECK((purpose='INPUT' AND direction='BUYER_TO_SELLER') OR (purpose='OUTPUT' AND direction='SELLER_TO_BUYER') OR purpose='CONTROL'),
 CHECK(expires_at>created_at),
 CHECK(manifest_raw IS NULL OR manifest_hash=encode(sha256(manifest_raw),'hex'))
);
CREATE TABLE p11.blind_chunks (
 object_id p11.entity_id NOT NULL REFERENCES p11.blind_objects(id),
 chunk_index integer NOT NULL CHECK(chunk_index BETWEEN 0 AND 2111),
 cipher_hash p11.sha256_hex NOT NULL,
 ciphertext bytea NOT NULL CHECK(octet_length(ciphertext) BETWEEN 1 AND 32768 AND cipher_hash=encode(sha256(ciphertext),'hex')),
 PRIMARY KEY(object_id,chunk_index)
);

CREATE FUNCTION p11.guard_blind_call() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original blind call metadata is retained'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'state') IS DISTINCT FROM (to_jsonb(OLD)-'state') OR
    (OLD.state<>'ACTIVE' AND NEW.state<>OLD.state) THEN RAISE EXCEPTION 'Original blind call cannot be rebound or revived'; END IF;
 ELSE
  PERFORM pg_advisory_xact_lock(hashtextextended('P11_BLIND_OWNER_1:'||NEW.buyer_id::text,0));
  IF NEW.state<>'ACTIVE' OR NEW.deadline<=clock_timestamp() OR
   (SELECT count(*) FROM p11.blind_calls WHERE buyer_id=NEW.buyer_id AND state='ACTIVE')>=4 THEN
   RAISE EXCEPTION 'Blind call admission exceeds current bounded capacity';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_call_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_calls FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_call();

CREATE FUNCTION p11.guard_blind_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  IF OLD.blind_call_id IS NOT NULL THEN RAISE EXCEPTION 'Original blind job is retained'; END IF;
  RETURN OLD;
 END IF;
 IF TG_OP='UPDATE' AND (NEW.blind_call_id IS DISTINCT FROM OLD.blind_call_id OR
  (OLD.blind_call_id IS NOT NULL AND ROW(NEW.id,NEW.order_id,NEW.seller_id,NEW.caller_key,NEW.request_digest,NEW.deadline,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.order_id,OLD.seller_id,OLD.caller_key,OLD.request_digest,OLD.deadline,OLD.created_at))) THEN
  RAISE EXCEPTION 'Original blind job identity cannot be retrofitted or replaced';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_job_guard BEFORE UPDATE OR DELETE ON p11.jobs FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_job();

CREATE FUNCTION p11.verify_blind_call() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c p11.blind_calls%ROWTYPE; j p11.jobs%ROWTYPE; a p11.attempts%ROWTYPE; o p11.orders%ROWTYPE; b p11.budget_reservations%ROWTYPE; f p11.order_fundings%ROWTYPE;
BEGIN
 IF TG_TABLE_NAME='jobs' THEN
  IF NEW.blind_call_id IS NULL THEN RETURN NULL; END IF;
  SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=NEW.blind_call_id;
 ELSE
  SELECT * INTO STRICT c FROM p11.blind_calls WHERE id=NEW.id;
 END IF;
 SELECT * INTO STRICT j FROM p11.jobs WHERE id=c.id;
 SELECT * INTO STRICT o FROM p11.orders WHERE id=c.order_id;
 SELECT * INTO STRICT a FROM p11.attempts WHERE id=c.attempt_id;
 SELECT * INTO STRICT b FROM p11.budget_reservations WHERE id=c.reservation_id;
 SELECT * INTO STRICT f FROM p11.order_fundings WHERE id=c.funding_id;
 IF j.blind_call_id IS DISTINCT FROM c.id OR j.invocation_profile<>'UNBOUND_JOB' OR j.input_asset_id IS NOT NULL OR
  ROW(j.order_id,j.seller_id,j.deadline) IS DISTINCT FROM ROW(c.order_id,c.seller_id,c.deadline) OR
  ROW(o.buyer_id,o.seller_id,o.contract_hash,o.mode,o.privacy) IS DISTINCT FROM ROW(c.buyer_id,c.seller_id,c.contract_hash,'E2E'::text,'PLATFORM_BLIND'::text) OR
  c.deadline>o.deadline OR c.deadline>f.valid_until OR
  ROW(a.job_id,a.order_id,a.seller_id,a.device_id,a.resource_id,a.capability_id) IS DISTINCT FROM ROW(c.id,c.order_id,c.seller_id,c.device_id,c.resource_id,c.capability_id) OR
  a.recipient_id IS DISTINCT FROM c.seller_recipient_id OR j.current_attempt_id IS DISTINCT FROM c.attempt_id OR j.fencing_token<>a.fencing_token OR
  ROW(b.order_id,b.purpose_ref,b.purpose_kind,b.amount_fen) IS DISTINCT FROM ROW(c.order_id,c.id,'JOB'::text,c.maximum_fen) OR
  ROW(f.order_id,f.payment_id,f.buyer_id,f.seller_id,f.contract_hash) IS DISTINCT FROM ROW(c.order_id,c.payment_id,c.buyer_id,c.seller_id,c.contract_hash) THEN
  RAISE EXCEPTION 'Original blind call, attempt, funding and budget must bind atomically';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM p11.blind_objects ob WHERE ob.call_id=c.id AND ob.purpose='INPUT' AND ob.direction='BUYER_TO_SELLER') THEN
  RAISE EXCEPTION 'Original blind input grant must bind atomically';
 END IF;
 RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER blind_call_atomic AFTER INSERT OR UPDATE ON p11.blind_calls DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_call();
CREATE CONSTRAINT TRIGGER blind_job_atomic AFTER INSERT OR UPDATE ON p11.jobs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_call();

CREATE FUNCTION p11.guard_blind_object() RETURNS trigger LANGUAGE plpgsql AS $$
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
  IF c.state<>'ACTIVE' OR total+NEW.cipher_bytes>268435456 THEN RAISE EXCEPTION 'Bounded original cipher storage capacity exceeded'; END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_object_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_objects FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_object();

CREATE FUNCTION p11.guard_blind_chunk() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o p11.blind_objects%ROWTYPE; n integer; wanted integer;
BEGIN
 IF TG_OP='UPDATE' THEN RAISE EXCEPTION 'Original cipher chunk cannot be replaced'; END IF;
 IF TG_OP='DELETE' THEN
  SELECT * INTO STRICT o FROM p11.blind_objects WHERE id=OLD.object_id;
  IF o.state NOT IN ('REVOKED','EXPIRED') THEN RAISE EXCEPTION 'Live cipher chunks are retained'; END IF;
  RETURN OLD;
 END IF;
 SELECT * INTO STRICT o FROM p11.blind_objects WHERE id=NEW.object_id FOR UPDATE;
 n:=((o.cipher_bytes+32767)/32768)::integer;
 wanted:=least(32768,o.cipher_bytes-NEW.chunk_index::bigint*32768)::integer;
 IF o.state<>'UPLOADING' OR o.expires_at<=clock_timestamp() OR NEW.chunk_index>=n OR wanted<>octet_length(NEW.ciphertext) THEN
  RAISE EXCEPTION 'Original bounded cipher upload required';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_chunk_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_chunks FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_chunk();

CREATE FUNCTION p11.verify_blind_ready() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ob p11.blind_objects%ROWTYPE; n bigint; total bigint; maximum integer;
BEGIN
 SELECT * INTO STRICT ob FROM p11.blind_objects WHERE id=NEW.id;
 IF ob.state<>'READY' THEN RETURN NULL; END IF;
 SELECT count(*),coalesce(sum(octet_length(ciphertext)),0),max(chunk_index) INTO n,total,maximum FROM p11.blind_chunks WHERE object_id=ob.id;
 IF n<>(ob.cipher_bytes+32767)/32768 OR maximum<>n-1 OR total<>ob.cipher_bytes THEN
  RAISE EXCEPTION 'Ready cipher object must retain every original bounded chunk';
 END IF;
 RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER blind_ready_atomic AFTER INSERT OR UPDATE ON p11.blind_objects DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION p11.verify_blind_ready();

CREATE FUNCTION p11.guard_blind_attempt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM p11.blind_calls WHERE attempt_id=OLD.id) THEN
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
 END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original blind attempt is retained'; END IF;
 IF ROW(NEW.id,NEW.job_id,NEW.order_id,NEW.seller_id,NEW.device_id,NEW.resource_id,NEW.capability_id,NEW.fencing_token,NEW.recipient_id,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.job_id,OLD.order_id,OLD.seller_id,OLD.device_id,OLD.resource_id,OLD.capability_id,OLD.fencing_token,OLD.recipient_id,OLD.created_at) THEN
  RAISE EXCEPTION 'Original blind attempt cannot change seller, device, key, resource or fence';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER blind_attempt_guard BEFORE UPDATE OR DELETE ON p11.attempts FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_attempt();
