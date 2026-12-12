// CODE_FIRST/NOT_RUN. Public synthetic metadata, never physical qualification.
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { ControlClient, type Request, type Transport } from '../src/client';
import { type Session, type Price } from '../src/contracts';
import { type Storage } from '../src/auth';
import { meterDigest } from '../src/rental-meter';
import { RentalGapFlow, gapContextOf, gapBundleOf, gapViewOf, gapCalculationItemOf, gapMethod, type GapContext, type GapBundle, type GapView, type GapCalculationItem } from '../src/rental-gap';
import { RentalBillingFlow, rentalHistoryContext, rentalHistorySeal, rentalHistoryOf, type RentalHistory, type RentalBill } from '../src/rental-billing';
const digest = (x: unknown) => createHash('sha256').update(JSON.stringify(x)).digest('hex');
function fixture() {
  const scope = {
    session_id: 'session_original',
    order_id: 'order_original',
    buyer_id: 'buyer_original',
    seller_id: 'seller_original',
    device_id: 'device_original',
    resource_id: 'resource_original',
    resource_lock_generation: '12',
    environment_revision: 'environment_original',
    kernel_environment_digest: 'a'.repeat(64),
    execution_manifest_hash: 'b'.repeat(64)
  };
  const g: GapContext = {
    profile_id: 'P11_RENTAL_UNREPORTED_GAP_CONTEXT_1',
    scope,
    session_version: 6,
    started_at: '2026-11-08T12:00:00Z',
    upper_bound: '2026-11-08T12:00:00.003Z',
    hard_deadline_at: '2026-11-08T13:00:00Z',
    candidate_count: '0',
    last_report_sha256: '0'.repeat(64),
    left_sequence: '0',
    left_report_sha256: '0'.repeat(64),
    right_report_sha256: '0'.repeat(64),
    starts_at: '2026-11-08T12:00:00Z',
    ends_at: '2026-11-08T12:00:00.003Z'
  };
  const source = {
    profile_id: 'P11_RENTAL_INTERVAL_METER_SOURCE_1',
    source_id: 'source_original',
    key_id: 'meter_original',
    authority_id: 'authority_original',
    reviewer_id: 'reviewer_original',
    approval_evidence_ref: 'approval_original',
    approval_evidence_sha256: '',
    public_key: Buffer.alloc(32, 1).toString('base64url'),
    device_public_key: Buffer.alloc(32, 2).toString('base64url'),
    resource_id: scope.resource_id,
    physical_digest: 'c'.repeat(64),
    kernel_environment_digest: scope.kernel_environment_digest,
    measurement_profile_id: gapMethod,
    valid_from: '2026-11-08T11:00:00Z',
    valid_until: '2026-11-08T14:00:00Z'
  };
  source.approval_evidence_sha256 = digest(Object.fromEntries(Object.entries(source).filter(([k]) => !['approval_evidence_ref', 'approval_evidence_sha256'].includes(k)).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)));
  const segment = {
    starts_at: g.starts_at,
    ends_at: g.ends_at,
    state: 'FAULT' as const
  };
  const record = {
    profile_id: 'P11_RENTAL_INDEPENDENT_GAP_FAULT_RECORD_1',
    independent_record_ref: 'record_original',
    authority_id: source.authority_id,
    gap_context_sha256: digest(g),
    recorded_at: g.ends_at,
    segments: [{
      ...segment,
      owner_outcome: 'ORIGINAL_OWNER_VERIFIED',
      owner_record_ref: 'owner_original',
      owner_record_sha256: 'd'.repeat(64),
      endpoint_outcome: 'ENDPOINT_UNAVAILABLE',
      endpoint_record_ref: 'endpoint_original',
      endpoint_record_sha256: 'e'.repeat(64)
    }]
  };
  const bundle: GapBundle = {
    statement: {
      profile_id: 'P11_RENTAL_INDEPENDENT_GAP_FAULT_ED25519_1',
      verification_id: 'gap_original',
      source_sha256: digest(source),
      context: g,
      independent_record_ref: record.independent_record_ref,
      independent_record_sha256: digest(record),
      recorded_at: g.ends_at,
      segments: [segment],
      signature: 'A'.repeat(86)
    },
    independent_record: record
  };
  const view: GapView = {
    profile_id: 'P11_RENTAL_GAP_VERIFICATION_VIEW_1',
    verification_id: 'gap_original',
    session_id: scope.session_id,
    gap_revision: 1,
    version: 1,
    state: 'PENDING',
    bundle_sha256: digest(bundle),
    bundle,
    source,
    source_current: true,
    original_gap_current: true,
    submitted_by: source.authority_id,
    updated_at: '2026-11-08T12:00:01Z',
    buyer_accepted: false,
    budget_released: false
  };
  const price: Price = {
    price_contract_version: 'NB_PRICE_1',
    currency: 'CNY',
    unit: 'AVAILABLE_HOUR',
    rounding_profile: 'ORDER_CEIL_FEN_1',
    hour_rate: {
      numerator_fen: 350,
      denominator_units: 1
    },
    commission_bps: 500,
    channel_cost_owner: 'SELLER',
    fee_policy_version: 'fee_original'
  };
  const summary: RentalHistory = {
    profile_id: 'P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2',
    scope,
    session_version: 6,
    started_at: g.started_at,
    upper_bound: g.upper_bound,
    hard_deadline_at: g.hard_deadline_at,
    observed_at: '2026-11-08T12:00:02Z',
    terms_refs: ['terms_original'],
    price,
    confirmed_budget_fen: 350,
    paid_fen: 350,
    funding_snapshot_sha256: 'f'.repeat(64),
    candidate_count: 0,
    qualified_candidate_count: 0,
    last_report_sha256: '0'.repeat(64),
    available_ns: '0',
    fault_ns: '3000000',
    unknown_ns: '0',
    unreported_ns: '0',
    verified_billable_ms: 0,
    discarded_submillisecond_ns: 0,
    charge_fen: 0,
    refund_fen: 350,
    context_sha256: '',
    last_item_sha256: '',
    gap_count: 1,
    qualified_gap_count: 1,
    gap_fault_ns: '3000000',
    gap_history_sha256: '',
    history_sha256: '',
    state: 'PENDING_BUYER',
    original_session_stopped: true,
    buyer_accepted: false,
    budget_released: false
  };
  summary.context_sha256 = digest(rentalHistoryContext(summary));
  summary.last_item_sha256 = summary.context_sha256;
  const item: GapCalculationItem = {
    profile_id: 'P11_RENTAL_GAP_CALCULATION_ITEM_1',
    session_id: scope.session_id,
    sequence: '1',
    verification_id: view.verification_id,
    verification_version: 2,
    bundle_sha256: view.bundle_sha256,
    source_sha256: digest(source),
    context: g,
    verification_state: 'APPROVED',
    source_configured: true,
    eligible: true,
    segments: [segment],
    fault_ns: '3000000',
    unknown_ns: '0',
    previous_item_sha256: summary.context_sha256
  };
  summary.gap_history_sha256 = digest(item);
  summary.history_sha256 = rentalHistorySeal(summary);
  const bill: RentalBill = {
    profile_id: 'P11_RENTAL_METER_CALCULATION_1',
    calculation_id: 'calculation_original',
    session_id: scope.session_id,
    revision: 1,
    calculation_sha256: digest(summary),
    summary,
    original_history_current: true,
    created_at: summary.observed_at
  };
  return {
    g,
    source,
    bundle,
    view,
    summary,
    item,
    bill
  };
}
const identity = (owner: string): Session => ({
  session_id: 'auth_' + owner,
  client_type: 'WEB',
  expires_at: '2099-01-01T00:00:00Z',
  csrf_token: 'synthetic_csrf',
  profile: {
    user_id: owner,
    roles: ['BUYER', 'METER_AUTHORITY', 'METER_REVIEWER'],
    permission_scope_ids: ['rental_read'],
    identity_state: 'ACTIVE',
    version: 1
  }
});
function harness(transport: Transport, owner = 'authority_original') {
  const values = new Map<string, string>(),
    storage: Storage = {
      get: k => values.get(k) ?? null,
      set: (k, v) => {
        values.set(k, v);
      },
      remove: k => {
        values.delete(k);
      }
    };
  const client = new ControlClient('', transport, 'WEB');
  client.setSession(identity(owner));
  const flow = new RentalGapFlow(client, storage, async n => new Uint8Array(n).fill(33));
  return {
    client,
    storage,
    values,
    flow
  };
}
const ok = (data: unknown) => ({
  status: 200,
  headers: {},
  data
});
test('gap context and original record metadata preserve canonical bytes and reject chargeable time', () => {
  const f = fixture();
  assert.deepEqual(gapContextOf(f.g), f.g);
  assert.deepEqual(gapBundleOf(f.bundle), f.bundle);
  assert.deepEqual(gapViewOf(f.view), f.view);
  assert.equal(meterDigest(f.bundle), digest(f.bundle));
  assert.deepEqual(gapCalculationItemOf(f.item), f.item);
  for (const state of ['AVAILABLE', 'UNKNOWN']) {
    const b = structuredClone(f.bundle);
    b.statement.segments[0].state = state as any;
    b.independent_record.segments[0].state = state as any;
    b.independent_record.segments[0].endpoint_outcome = 'BOUNDED_ENDPOINT_AVAILABLE';
    b.statement.independent_record_sha256 = digest(b.independent_record);
    assert.throws(() => gapBundleOf(b));
  }
});
test('gap-only zero bill validates fault conservation without original candidate authority', () => {
  const f = fixture();
  assert.deepEqual(rentalHistoryOf(f.summary), f.summary);
  assert.throws(() => rentalHistoryOf({
    ...f.summary,
    gap_fault_ns: '0'
  }));
  assert.throws(() => rentalHistoryOf({
    ...f.summary,
    qualified_gap_count: 0
  }));
  assert.throws(() => rentalHistoryOf({
    ...f.summary,
    profile_id: 'P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1'
  }));
  assert.throws(() => gapContextOf({
    ...f.g,
    candidate_count: '00'
  }));
  assert.throws(() => gapContextOf({
    ...f.g,
    left_sequence: '1'
  }));
  assert.throws(() => gapCalculationItemOf({
    ...f.item,
    fault_ns: '3000001'
  }));
  assert.throws(() => gapViewOf({
    ...f.view,
    buyer_accepted: true
  }));
});
test('buyer cannot accept until independent gap chain is read and checked', async () => {
  const f = fixture();
  let pages = 0,
    posts = 0;
  const h = harness(async req => {
    if (req.method === 'POST') {
      posts++;
      return ok({
        decision_id: 'decision_original',
        calculation_id: f.bill.calculation_id,
        decision: 'ACCEPT',
        reason_code: 'ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED',
        buyer_id: 'buyer_original',
        created_at: '2026-11-08T12:00:03Z',
        billing: {
          profile_id: 'P11_ACCEPTED_RENTAL_HISTORY_1',
          qualification_id: 'qualification_original',
          final_meter_id: 'meter_original',
          gross_fen: 0,
          commission_fen: 0,
          provisional_seller_fen: 0,
          refund_due_fen: 350,
          meaning: 'ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE'
        }
      });
    }
    if (req.url.endsWith('/session_original')) return ok({
      session_id: 'session_original',
      version: 6
    });
    if (req.url.includes('/calculation_original/gaps')) {
      pages++;
      return ok({
        calculation_id: f.bill.calculation_id,
        items: [pages === 1 ? {
          ...f.item,
          previous_item_sha256: '0'.repeat(64)
        } : f.item],
        next_sequence: null
      });
    }
    return ok(f.bill);
  }, 'buyer_original');
  const flow = new RentalBillingFlow(h.client, h.storage, async n => new Uint8Array(n).fill(44));
  await flow.load('session_original');
  assert.equal(flow.snapshot().reviewComplete, false);
  assert.equal(flow.snapshot().gapReviewed, 0);
  await flow.decide(true, true);
  assert.equal(posts, 0);
  await flow.nextPage();
  assert.equal(flow.snapshot().reviewComplete, true);
  assert.equal(flow.snapshot().gapReviewed, 1);
  await flow.decide(true, true);
  assert.equal(posts, 1);
  assert.equal(flow.snapshot().bill?.buyer_decision?.decision, 'ACCEPT');
  flow.dispose();
  h.flow.dispose();
});
test('unknown gap submit recovers same original method path body and key', async () => {
  const f = fixture(),
    writes: Request[] = [];
  const h = harness(async req => {
    writes.push(req);
    if (writes.length === 1) throw Error('lost original receipt');
    return ok(f.view);
  });
  await h.flow.submit(JSON.stringify(f.bundle), true);
  assert.equal(h.flow.snapshot().pending, true);
  await h.flow.recover();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].body, writes[0].body);
  assert.equal(writes[1].url, writes[0].url);
  assert.equal(writes[1].headers['Idempotency-Key'], writes[0].headers['Idempotency-Key']);
  assert.equal(h.values.size, 0);
  h.flow.dispose();
});
test('independent review uses original scope version and validates late account receipt', async () => {
  const f = fixture();
  const writes: Request[] = [];
  const approved = {
    ...f.view,
    version: 2,
    state: 'APPROVED',
    reviewed_by: 'reviewer_original',
    updated_at: '2026-11-08T12:00:02Z'
  };
  const h = harness(async req => {
    if (req.method === 'GET') return ok(f.view);
    writes.push(req);
    if (writes.length === 1) throw Error('unknown reviewer receipt');
    return ok(approved);
  }, 'reviewer_original');
  await h.flow.read('session_original', 'gap_original');
  await h.flow.decide('APPROVED', true);
  assert.equal(h.flow.snapshot().pending, true);
  await h.flow.recover();
  assert.equal(writes[1].body, writes[0].body);
  assert.equal(writes[1].headers['Idempotency-Key'], writes[0].headers['Idempotency-Key']);
  assert.equal(h.flow.snapshot().view?.state, 'APPROVED');
  h.flow.dispose();
});
test('cross-origin pending gap request remains blocked without another write', async () => {
  const f = fixture();
  let writes = 0;
  const h = harness(async () => {
    writes++;
    throw Error('unknown');
  });
  await h.flow.submit(JSON.stringify(f.bundle), true);
  const key = 'rental-gap-pending:authority_original';
  const stored = JSON.parse(h.values.get(key)!);
  stored.base = 'https://other.invalid';
  h.values.set(key, JSON.stringify(stored));
  await h.flow.recover();
  assert.equal(writes, 1);
  assert.equal(h.flow.snapshot().pending, true);
  h.flow.dispose();
});
test('late gap receipt after logout cannot restore old account projection', async () => {
  const f = fixture();
  let finish!: (v: any) => void;
  const h = harness(async () => await new Promise(resolve => {
    finish = resolve;
  }));
  const operation = h.flow.submit(JSON.stringify(f.bundle), true);
  for (let i = 0; i < 24 && !finish; i++) await Promise.resolve();
  assert.ok(finish);
  h.client.setSession(null);
  finish(ok(f.view));
  await operation;
  assert.equal(h.flow.snapshot().view, null);
  assert.equal(h.flow.snapshot().session, '');
  assert.equal(h.values.size, 1);
  h.flow.dispose();
});
test('a gap between pages must match both adjacent report hashes, even with two otherwise valid chains', async () => {
  const {
    bill,
    summary: s,
    item,
    g
  } = fixture();
  const middle = '2026-11-08T12:00:00.001Z',
    end = '2026-11-08T12:00:00.002Z';
  Object.assign(s, {
    candidate_count: 2,
    qualified_candidate_count: 2,
    last_report_sha256: '2'.repeat(64),
    available_ns: '2000000',
    fault_ns: '1000000',
    gap_fault_ns: '1000000',
    verified_billable_ms: 2,
    charge_fen: 1,
    refund_fen: 349
  });
  Object.assign(g, {
    candidate_count: '2',
    left_sequence: '1',
    last_report_sha256: s.last_report_sha256,
    left_report_sha256: '1'.repeat(64),
    right_report_sha256: '3'.repeat(64),
    starts_at: middle,
    ends_at: end
  });
  const candidate = (n: number, start: string, stop: string, previous: string) => ({
    profile_id: s.profile_id,
    session_id: bill.session_id,
    sequence: String(n),
    interval_id: 'interval_' + n,
    report_sha256: String(n).repeat(64),
    verification_id: 'verified_' + n,
    verification_version: 2,
    bundle_sha256: '4'.repeat(64),
    source_sha256: item.source_sha256,
    verification_state: 'APPROVED',
    source_configured: true,
    eligible: true,
    starts_at: start,
    ends_at: stop,
    segments: [{
      starts_at: start,
      ends_at: stop,
      state: 'AVAILABLE'
    }],
    within_window_ns: 1000000,
    available_ns: 1000000,
    fault_ns: 0,
    unknown_ns: 0,
    previous_item_sha256: previous
  });
  const first = candidate(1, g.started_at, middle, s.context_sha256),
    second = candidate(2, end, g.upper_bound, digest(first));
  Object.assign(item, {
    fault_ns: '1000000',
    segments: [{
      starts_at: middle,
      ends_at: end,
      state: 'FAULT'
    }]
  });
  const reseal = () => {
    s.last_item_sha256 = digest(second);
    s.gap_history_sha256 = digest(item);
    s.history_sha256 = rentalHistorySeal(s);
    bill.calculation_sha256 = digest(s);
  };
  reseal();
  let writes = 0;
  const h = harness(async req => {
    if (req.method === 'POST') {
      writes++;
      throw Error('no new writes');
    }
    if (req.url.endsWith('/session_original')) return ok({
      session_id: bill.session_id,
      version: 6
    });
    if (req.url.includes('/gaps?')) return ok({
      calculation_id: bill.calculation_id,
      items: [item],
      next_sequence: null
    });
    if (req.url.includes('/items?')) {
      const firstPage = req.url.endsWith('=0');
      return ok({
        calculation_id: bill.calculation_id,
        items: [firstPage ? first : second],
        next_sequence: firstPage ? '1' : null
      });
    }
    return ok(bill);
  }, 'buyer_original');
  const flow = new RentalBillingFlow(h.client, h.storage, async n => new Uint8Array(n).fill(88));
  await flow.load(bill.session_id);
  assert.equal(flow.snapshot().gapReviewed, 1);
  await flow.nextPage();
  assert.equal(flow.snapshot().reviewed, 1);
  await flow.nextPage();
  assert.equal(flow.snapshot().reviewed, 1);
  assert.equal(flow.snapshot().reviewComplete, false);
  await flow.decide(true, true);
  assert.equal(writes, 0);
  g.right_report_sha256 = second.report_sha256;
  reseal();
  await flow.load(bill.session_id);
  await flow.nextPage();
  await flow.nextPage();
  assert.equal(flow.snapshot().reviewComplete, true);
  flow.dispose();
  h.flow.dispose();
});
test('an approved UNKNOWN-only gap never acquires charge, duration or refund fields', () => {
  const {
    summary: s
  } = fixture();
  Object.assign(s, {
    fault_ns: '0',
    gap_fault_ns: '0',
    unknown_ns: '3000000',
    unreported_ns: '3000000',
    state: 'AWAITING_INDEPENDENT_EVIDENCE'
  });
  delete s.verified_billable_ms;
  delete s.charge_fen;
  delete s.refund_fen;
  delete s.discarded_submillisecond_ns;
  s.history_sha256 = rentalHistorySeal(s);
  assert.equal(rentalHistoryOf(s).charge_fen, undefined);
  Object.assign(s, {
    verified_billable_ms: 0,
    discarded_submillisecond_ns: 0,
    charge_fen: 0
  });
  s.history_sha256 = rentalHistorySeal(s);
  assert.throws(() => rentalHistoryOf(s));
});
