// CODE_FIRST / NOT_RUN. Client hash/flow fixtures only, not cryptographic or
// independent physical measurement qualification.
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { intervalBundleOf, intervalViewOf, meterApplicationOf, verifiedPageOf, RentalMeterFlow, type IntervalBundle, type IntervalView, type MeterSource, type MeterApplication } from '../src/rental-meter';
import { ControlClient, type Transport, type Request } from '../src/client';
import type { Storage } from '../src/auth';
import type { Session } from '../src/contracts';
const digest = (v: unknown) => createHash('sha256').update(JSON.stringify(v)).digest('hex');
function record() {
  const scope = {
    session_id: 'rental_original',
    order_id: 'order_original',
    buyer_id: 'buyer_original',
    seller_id: 'seller_original',
    device_id: 'device_original',
    resource_id: 'resource_original',
    resource_lock_generation: '4',
    environment_revision: 'environment_original',
    kernel_environment_digest: 'a'.repeat(64),
    execution_manifest_hash: 'b'.repeat(64)
  };
  const source: MeterSource = {
    profile_id: 'P11_RENTAL_INTERVAL_METER_SOURCE_1',
    source_id: 'source_original',
    key_id: 'meter_original',
    authority_id: 'authority_original',
    reviewer_id: 'reviewer_original',
    approval_evidence_ref: 'evidence_original',
    approval_evidence_sha256: '',
    public_key: 'A'.repeat(43),
    device_public_key: 'B'.repeat(42) + 'A',
    resource_id: scope.resource_id,
    physical_digest: 'd'.repeat(64),
    kernel_environment_digest: scope.kernel_environment_digest,
    measurement_profile_id: 'INDEPENDENT_INTERVAL_RECORD_1',
    valid_from: '2026-11-07T11:00:00Z',
    valid_until: '2026-11-07T13:00:00Z'
  };
  const approval = Object.fromEntries(Object.entries(source).filter(([k]) => !['approval_evidence_ref', 'approval_evidence_sha256'].includes(k)).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0));
  source.approval_evidence_sha256 = digest(approval);
  const control = {
    profile_id: 'P11_RENTAL_CONTROL_ED25519_1',
    grant_id: 'grant_original',
    grant_digest: 'c'.repeat(64),
    order_id: scope.order_id,
    session_id: scope.session_id,
    seller_id: scope.seller_id,
    device_id: scope.device_id,
    resource_id: scope.resource_id,
    resource_lock_generation: scope.resource_lock_generation,
    terms_revision: '1',
    terms_hash: 'e'.repeat(64),
    kernel_environment_digest: scope.kernel_environment_digest,
    manifest_hash: scope.execution_manifest_hash,
    hard_deadline: '2026-11-07T12:01:00Z',
    sequence: '1',
    decision: 'ALLOW',
    issued_at: '2026-11-07T12:00:00Z',
    expires_at: '2026-11-07T12:00:45Z',
    issuer_key_id: 'platform_original',
    signature: 'A'.repeat(86)
  };
  const candidate = {
    signature_profile_id: 'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1',
    sampling_profile_id: 'P11_RENTAL_SAMPLED_200MS_CANDIDATE_1',
    interval_id: 'interval_original',
    scope,
    local_generation: '1',
    physical_digest: source.physical_digest,
    local_approval_digest: 'f'.repeat(64),
    capture_id: 'capture_original',
    sequence: '1',
    previous_report_sha256: '0'.repeat(64),
    starts_at: '2026-11-07T12:00:01Z',
    ends_at: '2026-11-07T12:00:02Z',
    local_monotonic_begin_us: '1000000',
    local_monotonic_end_us: '2000000',
    sample_count: 6,
    maximum_sample_gap_us: 200000,
    original_control: control,
    signature: 'A'.repeat(86)
  };
  const segment = {
    starts_at: candidate.starts_at,
    ends_at: candidate.ends_at,
    state: 'AVAILABLE' as const
  };
  const measurement = {
    profile_id: 'P11_RENTAL_INDEPENDENT_INTERVAL_RECORD_1',
    independent_record_ref: 'record_original',
    authority_id: source.authority_id,
    interval_id: candidate.interval_id,
    report_sha256: digest(candidate),
    recorded_at: candidate.ends_at,
    segments: [{
      ...segment,
      owner_outcome: 'ORIGINAL_OWNER_VERIFIED',
      owner_record_ref: 'owner_original',
      owner_record_sha256: '1'.repeat(64),
      endpoint_outcome: 'BOUNDED_ENDPOINT_AVAILABLE',
      endpoint_record_ref: 'endpoint_original',
      endpoint_record_sha256: '2'.repeat(64)
    }]
  };
  const bundle: IntervalBundle = {
    statement: {
      profile_id: 'P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1',
      verification_id: 'verification_original',
      source_sha256: digest(source),
      scope,
      interval_id: candidate.interval_id,
      report_sha256: digest(candidate),
      independent_record_ref: measurement.independent_record_ref,
      independent_record_sha256: digest(measurement),
      recorded_at: candidate.ends_at,
      segments: [segment],
      signature: 'A'.repeat(86)
    },
    independent_record: measurement
  };
  const view: IntervalView = {
    profile_id: 'P11_RENTAL_INTERVAL_VERIFICATION_VIEW_1',
    verification_id: bundle.statement.verification_id,
    session_id: scope.session_id,
    interval_id: candidate.interval_id,
    version: 1,
    state: 'PENDING',
    bundle_sha256: digest(bundle),
    bundle,
    candidate,
    source,
    source_current: true,
    submitted_by: source.authority_id,
    updated_at: '2026-11-07T12:00:03Z',
    buyer_accepted: false,
    budget_released: false
  };
  const application: MeterApplication = {
    profile_id: 'P11_RENTAL_INTERVAL_SOURCE_APPLICATION_1',
    application_session_id: scope.session_id,
    source,
    source_sha256: digest(source),
    qualification_record_ref: 'qualification_original',
    qualification_record_sha256: '3'.repeat(64),
    version: 2,
    state: 'APPROVED',
    submitted_by: source.authority_id,
    reviewed_by: source.reviewer_id,
    updated_at: '2026-11-07T11:59:00Z',
    source_current: true
  };
  const empty = {
    profile_id: 'P11_RENTAL_CURRENT_VERIFIED_INTERVAL_PAGE_1',
    session_id: scope.session_id,
    resource_lock_generation: scope.resource_lock_generation,
    through_sequence: '0',
    next_sequence: null,
    items: [],
    page_available_ns: 0,
    page_fault_ns: 0,
    page_unknown_ns: 0,
    observed_at: '2026-11-07T12:00:04Z',
    page_only: true,
    buyer_accepted: false,
    budget_released: false
  };
  return {
    source,
    bundle,
    view,
    application,
    empty,
    scope,
    candidate
  };
}
const identity: Session = {
  session_id: 'session_authority',
  client_type: 'WEB',
  expires_at: '2099-01-01T00:00:00Z',
  csrf_token: 'synthetic_csrf',
  profile: {
    user_id: 'authority_original',
    roles: ['METER_AUTHORITY'],
    permission_scope_ids: ['rental_meter_submit'],
    identity_state: 'ACTIVE',
    version: 1
  }
};
function harness(transport: Transport) {
  const map = new Map<string, string>(),
    storage: Storage = {
      get: k => map.get(k) ?? null,
      set: (k, v) => {
        map.set(k, v);
      },
      remove: k => {
        map.delete(k);
      }
    };
  const client = new ControlClient('', transport, 'WEB');
  client.setSession(identity);
  const flow = new RentalMeterFlow(client, storage, async n => new Uint8Array(n).fill(66));
  return {
    map,
    storage,
    client,
    flow
  };
}
function reads(url: string, r: ReturnType<typeof record>) {
  if (url.endsWith('/interval-meter-sources')) return {
    session_id: r.scope.session_id,
    items: [{
      source: r.source,
      source_sha256: digest(r.source),
      application: r.application,
      current: true
    }]
  };
  if (url.includes('/verified-availability')) return r.empty;
  return {
    items: [],
    next_cursor: null
  };
}
test('independent interval DTO binds exact original record hashes and source approval', () => {
  const r = record();
  assert.deepEqual(intervalBundleOf(r.bundle), r.bundle);
  assert.deepEqual(intervalViewOf(r.view), r.view);
  assert.deepEqual(meterApplicationOf(r.application), r.application);
  for (const b of [{
    ...r.bundle,
    private_key: 'forbidden'
  }, {
    ...r.bundle,
    statement: {
      ...r.bundle.statement,
      scope: {
        ...r.scope,
        resource_lock_generation: '5'
      }
    }
  }, {
    ...r.bundle,
    independent_record: {
      ...r.bundle.independent_record,
      authority_id: 'other_authority'
    }
  }]) assert.throws(() => intervalViewOf({
    ...r.view,
    bundle: b
  }));
});
test('independent interval DTO rejects money flags review identity aliases and incomplete partition', () => {
  const r = record();
  for (const v of [{
    ...r.view,
    buyer_accepted: true
  }, {
    ...r.view,
    budget_released: true
  }, {
    ...r.view,
    source_current: undefined
  }, {
    ...r.view,
    state: 'APPROVED',
    version: 2,
    reviewed_by: r.source.authority_id
  }, {
    ...r.view,
    updated_at: '2026-11-07T12:00:03+00:00'
  }, {
    ...r.view,
    bundle_sha256: '0'.repeat(64)
  }]) assert.throws(() => intervalViewOf(v));
  const b = structuredClone(r.bundle);
  b.statement.segments[0].ends_at = b.statement.segments[0].starts_at;
  assert.throws(() => intervalBundleOf(b));
});
test('verified duration page conserves nanoseconds and rejects billed or partial sums', () => {
  const r = record();
  const view = {
    ...r.view,
    state: 'APPROVED',
    version: 2,
    reviewed_by: r.source.reviewer_id
  };
  const page = {
    ...r.empty,
    through_sequence: '1',
    items: [{
      sequence: '1',
      interval_id: r.candidate.interval_id,
      starts_at: r.candidate.starts_at,
      ends_at: r.candidate.ends_at,
      verification_state: 'APPROVED',
      verification: view,
      available_ns: 1_000_000_000,
      fault_ns: 0,
      unknown_ns: 0
    }],
    page_available_ns: 1_000_000_000
  };
  assert.equal(verifiedPageOf(page).page_available_ns, 1_000_000_000);
  for (const bad of [{
    ...page,
    page_available_ns: 999_999_999
  }, {
    ...page,
    buyer_accepted: true
  }, {
    ...page,
    page_only: false
  }, {
    ...page,
    items: [{
      ...page.items[0],
      available_ns: 1_000_000_001
    }]
  }, {
    ...page,
    items: [{
      ...page.items[0],
      verification: {
        ...view,
        source_current: false
      }
    }]
  }]) assert.throws(() => verifiedPageOf(bad));
});
test('unknown interval submit recovers exactly original body and key with no second record', async () => {
  const r = record(),
    writes: Request[] = [];
  const h = harness(async req => {
    if (req.method === 'GET') return {
      status: 200,
      headers: {},
      data: reads(req.url, r)
    };
    writes.push(req);
    if (writes.length === 1) throw Error('lost original receipt');
    return {
      status: 200,
      headers: {},
      data: r.view
    };
  });
  await h.flow.load(r.scope.session_id);
  await h.flow.submit(JSON.stringify(r.bundle), true);
  assert.equal(h.flow.snapshot().pending, true);
  assert.equal(writes.length, 1);
  await h.flow.recover();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].body, writes[0].body);
  assert.equal(writes[1].headers['Idempotency-Key'], writes[0].headers['Idempotency-Key']);
  assert.equal(h.flow.snapshot().pending, false);
  assert.equal(h.map.size, 0);
  h.flow.dispose();
});
test('pending interval command forbids a new verification identity and different control origin', async () => {
  const r = record(),
    writes: Request[] = [];
  const h = harness(async req => {
    if (req.method === 'GET') return {
      status: 200,
      headers: {},
      data: reads(req.url, r)
    };
    writes.push(req);
    throw Error('unknown');
  });
  await h.flow.load(r.scope.session_id);
  await h.flow.submit(JSON.stringify(r.bundle), true);
  const changed = {
    ...r.bundle,
    statement: {
      ...r.bundle.statement,
      verification_id: 'verification_other'
    }
  };
  await h.flow.submit(JSON.stringify(changed), true);
  assert.equal(writes.length, 1);
  const saved = h.map.get('rental-meter-pending:authority_original')!;
  const tampered = JSON.parse(saved);
  tampered.control_base = 'https://different.invalid';
  h.map.set('rental-meter-pending:authority_original', JSON.stringify(tampered));
  await h.flow.recover();
  assert.equal(writes.length, 1);
  assert.equal(h.flow.snapshot().pending, true);
  h.flow.dispose();
});
test('late original interval receipt cannot restore a logged out owner projection', async () => {
  const r = record();
  let finish!: (v: any) => void;
  const h = harness(async req => {
    if (req.method === 'GET') return {
      status: 200,
      headers: {},
      data: reads(req.url, r)
    };
    return await new Promise(resolve => {
      finish = resolve;
    });
  });
  await h.flow.load(r.scope.session_id);
  const pending = h.flow.submit(JSON.stringify(r.bundle), true);
  while (!finish) await Promise.resolve();
  h.client.setSession(null);
  finish({
    status: 200,
    headers: {},
    data: r.view
  });
  await pending;
  assert.equal(h.flow.snapshot().selected, null);
  assert.equal(h.flow.snapshot().session, '');
  assert.equal(h.map.size, 1);
  h.flow.dispose();
});
test('source application response for another original session preserves unknown request', async () => {
  const r = record();
  const sourceItem = {
    source: r.source,
    source_sha256: digest(r.source),
    current: false
  };
  const h = harness(async req => req.method === 'GET' ? {
    status: 200,
    headers: {},
    data: req.url.endsWith('/interval-meter-sources') ? {
      session_id: r.scope.session_id,
      items: [sourceItem]
    } : reads(req.url, r)
  } : {
    status: 200,
    headers: {},
    data: {
      ...r.application,
      state: 'PENDING',
      version: 1,
      reviewed_by: undefined,
      source_current: false,
      application_session_id: 'rental_other'
    }
  });
  await h.flow.load(r.scope.session_id);
  await h.flow.apply(sourceItem, 'qualification_original', '3'.repeat(64), true);
  assert.equal(h.flow.snapshot().pending, true);
  assert.equal(h.map.size, 1);
  h.flow.dispose();
});
