// CODE_FIRST / NOT_RUN. Public metadata/hash fixtures only; no independent
// physical observation, channel funds or product acceptance claims.
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { ApiError, ControlClient, type Request, type Transport } from '../src/client';
import { type Session, type Price } from '../src/contracts';
import { type Storage } from '../src/auth';
import { meterDigest } from '../src/rental-meter';
import { RentalBillingFlow, rentalHistoryContext, rentalHistorySeal, rentalHistoryOf, rentalBillOf, rentalCalculationItemOf, type RentalHistory, type RentalBill, type RentalCalculationItem, type RentalMeterDecision } from '../src/rental-billing';
const digest = (v: unknown) => createHash('sha256').update(JSON.stringify(v)).digest('hex');
function fixture(withItems = false) {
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
    profile_id: 'P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1',
    scope,
    session_version: 6,
    ...(withItems ? {
      started_at: '2026-11-08T12:00:00Z'
    } : {}),
    upper_bound: '2026-11-08T12:00:00.003Z',
    ...(withItems ? {
      hard_deadline_at: '2026-11-08T13:00:00Z'
    } : {}),
    observed_at: '2026-11-08T12:00:01Z',
    terms_refs: ['terms_original'],
    price,
    confirmed_budget_fen: 350,
    paid_fen: 350,
    funding_snapshot_sha256: 'c'.repeat(64),
    candidate_count: withItems ? 2 : 0,
    qualified_candidate_count: withItems ? 2 : 0,
    last_report_sha256: withItems ? 'd'.repeat(64) : '0'.repeat(64),
    available_ns: withItems ? '3000000' : '0',
    fault_ns: '0',
    unknown_ns: '0',
    unreported_ns: '0',
    verified_billable_ms: withItems ? 3 : 0,
    discarded_submillisecond_ns: 0,
    charge_fen: withItems ? 1 : 0,
    refund_fen: withItems ? 349 : 350,
    context_sha256: '',
    last_item_sha256: '',
    history_sha256: '',
    state: 'PENDING_BUYER',
    original_session_stopped: true,
    buyer_accepted: false,
    budget_released: false
  };
  summary.context_sha256 = digest(rentalHistoryContext(summary));
  const items: RentalCalculationItem[] = [];
  for (let i = 0; i < (withItems ? 2 : 0); i++) {
    const begin = i === 0 ? '2026-11-08T12:00:00Z' : '2026-11-08T12:00:00.0015Z',
      end = i === 0 ? '2026-11-08T12:00:00.0015Z' : '2026-11-08T12:00:00.003Z';
    items.push({
      profile_id: summary.profile_id,
      session_id: scope.session_id,
      sequence: String(i + 1),
      interval_id: 'interval_' + (i + 1),
      report_sha256: (i ? 'd' : 'e').repeat(64),
      verification_id: 'verification_' + (i + 1),
      verification_version: 2,
      bundle_sha256: 'f'.repeat(64),
      source_sha256: '1'.repeat(64),
      verification_state: 'APPROVED',
      source_configured: true,
      eligible: true,
      starts_at: begin,
      ends_at: end,
      segments: [{
        starts_at: begin,
        ends_at: end,
        state: 'AVAILABLE'
      }],
      within_window_ns: 1500000,
      available_ns: 1500000,
      fault_ns: 0,
      unknown_ns: 0,
      previous_item_sha256: i ? digest(items[i - 1]) : summary.context_sha256
    });
  }
  summary.last_item_sha256 = items.length ? digest(items[items.length - 1]) : summary.context_sha256;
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
  const decision: RentalMeterDecision = {
    decision_id: 'decision_original',
    calculation_id: bill.calculation_id,
    decision: 'ACCEPT',
    reason_code: 'ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED',
    buyer_id: scope.buyer_id,
    created_at: '2026-11-08T12:00:02Z',
    billing: {
      profile_id: 'P11_ACCEPTED_RENTAL_HISTORY_1',
      qualification_id: 'qualification_original',
      final_meter_id: 'meter_original',
      ...(withItems ? {
        journal_id: 'journal_original'
      } : {}),
      gross_fen: summary.charge_fen!,
      commission_fen: 0,
      provisional_seller_fen: summary.charge_fen!,
      refund_due_fen: summary.refund_fen!,
      meaning: 'ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE'
    }
  };
  return {
    bill,
    summary,
    items,
    decision
  };
}
const identity: Session = {
  session_id: 'auth_original',
  client_type: 'WEB',
  expires_at: '2099-01-01T00:00:00Z',
  csrf_token: 'synthetic_csrf',
  profile: {
    user_id: 'buyer_original',
    roles: ['BUYER'],
    permission_scope_ids: ['rental_read'],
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
  const flow = new RentalBillingFlow(client, storage, async n => new Uint8Array(n).fill(77));
  return {
    map,
    client,
    flow
  };
}
const response = (data: unknown) => ({
  status: 200,
  headers: {},
  data
});
function read(req: Request, r: ReturnType<typeof fixture>) {
  if (req.url.endsWith('/session_original')) return response({
    session_id: 'session_original',
    version: 6
  });
  if (req.url.includes('/items')) return response({
    calculation_id: r.bill.calculation_id,
    items: r.items,
    next_sequence: null
  });
  return response(r.bill);
}
test('complete history canonical context seal and Go field order bind exact charge', () => {
  for (const withItems of [false, true]) {
    const r = fixture(withItems);
    assert.deepEqual(rentalHistoryOf(r.summary), r.summary);
    assert.deepEqual(rentalBillOf(r.bill), r.bill);
    assert.equal(meterDigest(r.summary), digest(r.summary));
    for (const item of r.items) assert.deepEqual(rentalCalculationItemOf(item), item);
  }
  const r = fixture(true);
  for (const bad of [{
    ...r.summary,
    charge_fen: 2
  }, {
    ...r.summary,
    verified_billable_ms: 2
  }, {
    ...r.summary,
    available_ns: '03000000'
  }, {
    ...r.summary,
    last_item_sha256: '0'.repeat(64)
  }, {
    ...r.summary,
    buyer_accepted: true
  }, {
    ...r.summary,
    budget_released: true
  }, {
    ...r.summary,
    paid_fen: 349
  }, {
    ...r.summary,
    observed_at: '2026-11-08T12:00:01+00:00'
  }]) assert.throws(() => rentalHistoryOf(bad));
});
test('unknown full-session duration never infers zero charge or final refund', () => {
  const r = fixture(true);
  const s = {
    ...r.summary,
    qualified_candidate_count: 0,
    available_ns: '0',
    unknown_ns: '3000000',
    unreported_ns: '3000000',
    state: 'AWAITING_INDEPENDENT_EVIDENCE' as const
  };
  delete s.verified_billable_ms;
  delete s.discarded_submillisecond_ns;
  delete s.charge_fen;
  delete s.refund_fen;
  s.context_sha256 = digest(rentalHistoryContext(s));
  s.history_sha256 = rentalHistorySeal(s);
  assert.equal(rentalHistoryOf(s).charge_fen, undefined);
  assert.throws(() => rentalHistoryOf({
    ...s,
    charge_fen: 0
  }));
  assert.throws(() => rentalHistoryOf({
    ...s,
    refund_fen: 350
  }));
});
test('known partial amount retains unknown time without manufacturing final refund', () => {
  const r = fixture(true),
    s = {
      ...r.summary,
      available_ns: '1500000',
      unknown_ns: '1500000',
      qualified_candidate_count: 1,
      verified_billable_ms: 1,
      discarded_submillisecond_ns: 500000,
      state: 'AWAITING_INDEPENDENT_EVIDENCE' as const
    };
  delete s.refund_fen;
  s.context_sha256 = digest(rentalHistoryContext(s));
  s.history_sha256 = rentalHistorySeal(s);
  assert.equal(rentalHistoryOf(s).charge_fen, 1);
  assert.throws(() => rentalHistoryOf({
    ...s,
    refund_fen: 349
  }));
});
test('bill acceptance only after every original page validates summary tail and totals', async () => {
  const r = fixture(true);
  let posts = 0;
  const h = harness(async req => {
    if (req.method === 'POST') {
      posts++;
      return response(r.decision);
    }
    return read(req, r);
  });
  await h.flow.load('session_original');
  assert.equal(h.flow.snapshot().reviewComplete, true);
  assert.equal(h.flow.snapshot().reviewed, 2);
  assert.equal(h.flow.snapshot().items.length, 2);
  await h.flow.decide(true, true);
  assert.equal(posts, 1);
  assert.equal(h.flow.snapshot().bill?.buyer_decision?.decision, 'ACCEPT');
  assert.equal(h.map.size, 0);
  h.flow.dispose();
});
test('failed original page cannot advance chain and can be re-read exactly', async () => {
  const r = fixture(true);
  let pages = 0;
  const h = harness(async req => {
    if (req.url.includes('/items')) {
      pages++;
      return response({
        calculation_id: r.bill.calculation_id,
        items: pages === 1 ? [r.items[0], {
          ...r.items[1],
          previous_item_sha256: '0'.repeat(64)
        }] : r.items,
        next_sequence: null
      });
    }
    return read(req, r);
  });
  await h.flow.load('session_original');
  assert.equal(h.flow.snapshot().reviewed, 0);
  assert.equal(h.flow.snapshot().reviewComplete, false);
  await h.flow.nextPage();
  assert.equal(h.flow.snapshot().reviewComplete, true);
  assert.equal(h.flow.snapshot().reviewed, 2);
  h.flow.dispose();
});
test('unknown buyer decision recovers original key body and original calculation', async () => {
  const r = fixture(),
    writes: Request[] = [];
  const h = harness(async req => {
    if (req.method === 'GET') return read(req, r);
    writes.push(req);
    if (writes.length === 1) throw Error('lost receipt');
    return response(r.decision);
  });
  await h.flow.load('session_original');
  await h.flow.decide(true, true);
  assert.equal(h.flow.snapshot().pending, true);
  assert.equal(writes.length, 1);
  await h.flow.recover();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].body, writes[0].body);
  assert.equal(writes[1].headers['Idempotency-Key'], writes[0].headers['Idempotency-Key']);
  assert.equal(h.flow.snapshot().pending, false);
  h.flow.dispose();
});
test('unknown calculation keeps exact original version and key through reload', async () => {
  const r = fixture(),
    writes: Request[] = [];
  const h = harness(async req => {
    if (req.method === 'GET') return read(req, r);
    writes.push(req);
    if (writes.length === 1) throw Error('unknown calculation');
    return response(r.bill);
  });
  await h.flow.load('session_original');
  await h.flow.calculate(true);
  assert.equal(h.flow.snapshot().pending, true);
  await h.flow.recover();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].body, writes[0].body);
  assert.equal(writes[1].headers['Idempotency-Key'], writes[0].headers['Idempotency-Key']);
  assert.equal(h.flow.snapshot().pending, false);
  h.flow.dispose();
});
test('source removal and unknown meter state keep accept action closed', async () => {
  const r = fixture(true);
  r.bill.original_history_current = false;
  let writes = 0;
  const h = harness(async req => {
    if (req.method === 'POST') {
      writes++;
      return response(r.decision);
    }
    return read(req, r);
  });
  await h.flow.load('session_original');
  await h.flow.decide(true, true);
  assert.equal(writes, 0);
  assert.equal(h.flow.snapshot().reviewComplete, true);
  h.flow.dispose();
});
test('late calculation receipt cannot restore cleared account projection', async () => {
  const r = fixture();
  let finish!: (v: any) => void;
  const h = harness(async req => {
    if (req.method === 'GET') return read(req, r);
    return await new Promise(resolve => {
      finish = resolve;
    });
  });
  await h.flow.load('session_original');
  const operation = h.flow.calculate(true);
  for (let i = 0; i < 24 && !finish; i++) await Promise.resolve();
  assert.ok(finish);
  h.client.setSession(null);
  finish(response(r.bill));
  await operation;
  assert.equal(h.flow.snapshot().bill, null);
  assert.equal(h.flow.snapshot().session, '');
  assert.equal(h.map.size, 1);
  h.flow.dispose();
});
test('stored decision for another control origin is not replayed', async () => {
  const r = fixture();
  let writes = 0;
  const h = harness(async req => {
    if (req.method === 'GET') return read(req, r);
    writes++;
    throw new ApiError('COMMIT_UNKNOWN', 503, true);
  });
  await h.flow.load('session_original');
  await h.flow.decide(true, true);
  const raw = h.map.get('rental-billing-pending:buyer_original')!,
    pending = JSON.parse(raw);
  pending.base = 'https://other.invalid';
  h.map.set('rental-billing-pending:buyer_original', JSON.stringify(pending));
  await h.flow.recover();
  assert.equal(writes, 1);
  assert.equal(h.flow.snapshot().pending, true);
  h.flow.dispose();
});
