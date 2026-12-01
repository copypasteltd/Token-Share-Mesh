-- SOURCE_ONLY / UNAPPLIED. 001--025 and all registered native DDL remain frozen.
-- Terminal original claim polls. No payload, execution grant or payment fact.
SET search_path=p11,public;
CREATE TABLE p11.blind_claim_receipts (
 device_id p11.entity_id NOT NULL REFERENCES p11.devices(id),
 claim_key_hash p11.sha256_hex NOT NULL,
 claim_body_hash p11.sha256_hex NOT NULL,
 profile text NOT NULL CHECK(profile='P11_BLIND_CLAIM_RECEIPT_1'),
 capability_id p11.entity_id NOT NULL REFERENCES p11.capabilities(id),
 expected_device_version bigint NOT NULL CHECK(expected_device_version BETWEEN 1 AND 2147483646),
 state text NOT NULL CHECK(state IN ('NO_OFFER','BOUND')),
 lease_id p11.entity_id UNIQUE REFERENCES p11.blind_execution_leases(id),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(device_id,claim_key_hash),
 CHECK((state='NO_OFFER' AND lease_id IS NULL) OR (state='BOUND' AND lease_id IS NOT NULL))
);
-- Retain already published, permanently bound original claims, without
-- changing any 024 key/body/version or creating a new lease/generation.
INSERT INTO p11.blind_claim_receipts(device_id,claim_key_hash,claim_body_hash,profile,capability_id,expected_device_version,state,lease_id,created_at)
 SELECT be.claim_device_id,be.claim_key_hash,be.claim_body_hash,'P11_BLIND_CLAIM_RECEIPT_1',c.capability_id,be.claim_device_version,'BOUND',be.id,be.claimed_at
 FROM p11.blind_execution_leases be JOIN p11.blind_calls c ON c.id=be.call_id WHERE be.claim_device_id IS NOT NULL;
CREATE FUNCTION p11.guard_blind_claim_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Original claim poll outcome is permanently retained'; END IF;
 IF NEW.state='BOUND' AND NOT EXISTS(SELECT 1 FROM p11.blind_execution_leases b JOIN p11.blind_calls c ON c.id=b.call_id WHERE b.id=NEW.lease_id AND b.claim_device_id=NEW.device_id AND b.claim_key_hash=NEW.claim_key_hash AND b.claim_body_hash=NEW.claim_body_hash AND b.claim_device_version=NEW.expected_device_version AND c.capability_id=NEW.capability_id) THEN
  RAISE EXCEPTION 'Bound claim receipt must retain the original device/key/body/version/capability/lease';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_claim_receipt_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_claim_receipts FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_claim_receipt();

-- One compact monotonic cursor per original device/capability. Real BOUND
-- claims remain in the append-only receipt table; retired empty poll keys are
-- permanently ineligible and cannot rebind to a newly available lease.
CREATE TABLE p11.blind_claim_cursors (
 device_id p11.entity_id NOT NULL REFERENCES p11.devices(id),
 capability_id p11.entity_id NOT NULL REFERENCES p11.capabilities(id),
 last_sequence bigint NOT NULL CHECK(last_sequence>0),
 last_key_hash p11.sha256_hex NOT NULL,
 last_body_hash p11.sha256_hex NOT NULL,
 expected_device_version bigint NOT NULL CHECK(expected_device_version BETWEEN 1 AND 2147483646),
 state text NOT NULL CHECK(state IN ('NO_OFFER','BOUND')),
 lease_id p11.entity_id REFERENCES p11.blind_execution_leases(id),
 updated_at timestamptz NOT NULL,
 PRIMARY KEY(device_id,capability_id),
 CHECK((state='NO_OFFER' AND lease_id IS NULL) OR (state='BOUND' AND lease_id IS NOT NULL))
);
CREATE FUNCTION p11.guard_blind_claim_cursor() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original empty-poll high-water mark is retained'; END IF;
 IF TG_OP='INSERT' THEN
  IF NOT EXISTS(SELECT 1 FROM p11.blind_claim_cursors WHERE device_id=NEW.device_id AND capability_id=NEW.capability_id) AND NEW.last_sequence<>1 THEN RAISE EXCEPTION 'Original poll cursor starts at one'; END IF;
 ELSE
  IF ROW(NEW.device_id,NEW.capability_id) IS DISTINCT FROM ROW(OLD.device_id,OLD.capability_id) OR NEW.last_sequence<>OLD.last_sequence+1 OR NEW.updated_at<OLD.updated_at OR
   (OLD.state='BOUND' AND NOT EXISTS(SELECT 1 FROM p11.execution_leases WHERE id=OLD.lease_id AND state='CLOSED')) THEN
   RAISE EXCEPTION 'Original cursor advances once after its terminal empty outcome or actual cleanup';
  END IF;
 END IF;
 IF NEW.state='BOUND' AND NOT EXISTS(SELECT 1 FROM p11.blind_claim_receipts r WHERE r.device_id=NEW.device_id AND r.claim_key_hash=NEW.last_key_hash AND r.claim_body_hash=NEW.last_body_hash AND r.capability_id=NEW.capability_id AND r.lease_id=NEW.lease_id AND r.state='BOUND') THEN
  RAISE EXCEPTION 'Bound cursor needs its append-only original claim receipt';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER blind_claim_cursor_guard BEFORE INSERT OR UPDATE OR DELETE ON p11.blind_claim_cursors FOR EACH ROW EXECUTE FUNCTION p11.guard_blind_claim_cursor();
