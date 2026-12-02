// SOURCE_ONLY / NOT_RUN. Synthetic signed-record DTOs, no physical witnesses.
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { RentalInspectionFlow, inspectionBundleOf, inspectionViewOf, cleanupReceiptOf, type InspectionSource, type InspectionScope, type InspectionStatement, type InspectionArtifact, type InspectionWitness, type InspectionBundle, type InspectionView, type CleanupReceipt } from '../src/rental-inspection';
import { ControlClient, ApiError, type Transport, type Response, type Request } from '../src/client';
import { type Session } from '../src/contracts';
import { type Storage } from '../src/auth';
const sha = (v: string) => createHash('sha256').update(v, 'utf8').digest('hex');
const session: Session = {
  session_id: 'session_inspector',
  client_type: 'WEB',
  expires_at: '2099-01-01T00:00:00Z',
  csrf_token: 'synthetic_csrf',
  profile: {
    user_id: 'operator_observer',
    roles: ['OPERATOR'],
    permission_scope_ids: ['perm_rental_cleanup_inspect', 'perm_rental_cleanup_review'],
    identity_state: 'ACTIVE',
    version: 1
  }
};
function record() {
  const original = {
    session_id: 'rental_original',
    order_id: 'order_original',
    buyer_id: 'buyer_original',
    seller_id: 'seller_original',
    device_id: 'device_original',
    resource_id: 'resource_original',
    resource_lock_generation: '7',
    environment_revision: 'environment_original',
    kernel_environment_digest: 'a'.repeat(64),
    execution_manifest_hash: 'b'.repeat(64)
  };
  const scope: InspectionScope = {
    original,
    report_id: 'report_original',
    report_digest: 'c'.repeat(64),
    cleanup_manifest_hash: 'd'.repeat(64),
    reported_at: '2026-12-02T01:00:00Z'
  };
  const source: InspectionSource = {
    profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1',
    source_id: 'source_original',
    key_id: 'key_original',
    observer_id: 'operator_observer',
    provisioned_by: 'operator_provisioner',
    provisioning_digest: 'e'.repeat(64),
    public_key: 'A'.repeat(43),
    resource_id: original.resource_id,
    kernel_environment_digest: original.kernel_environment_digest,
    method: 'MANUAL_PHYSICAL_INSPECTION_1',
    valid_from: '2026-12-01T00:00:00Z',
    valid_until: '2026-12-03T00:00:00Z'
  };
  const codes = ['ORIGINAL_REQUESTS_JOINED', 'FUTURE_STARTS_REVOKED'];
  const witnesses: InspectionWitness[] = codes.map(code => ({
    profile_id: 'P11_RENTAL_MANUAL_CHECK_WITNESS_1',
    scope,
    observer_id: source.observer_id,
    observed_at: '2026-12-02T01:01:00Z',
    check_code: code,
    outcome: 'CONFIRMED_CLEAR',
    physical_record_ref: 'physical_' + code
  }));
  const artifact: InspectionArtifact = {
    profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1',
    method: source.method,
    scope,
    observer_id: source.observer_id,
    observed_at: '2026-12-02T01:01:00Z',
    checks: witnesses.map(w => ({
      check_code: w.check_code,
      outcome: w.outcome,
      witness_sha256: [sha(JSON.stringify(w))]
    }))
  };
  const statement: InspectionStatement = {
    profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_ED25519_1',
    inspection_id: 'inspection_original',
    source_id: source.source_id,
    key_id: source.key_id,
    source_digest: sha(JSON.stringify(source)),
    observer_id: source.observer_id,
    evidence_type: 'RENTAL_WORK_STOPPED',
    method: source.method,
    scope,
    observed_at: artifact.observed_at,
    valid_until: '2026-12-02T01:31:00Z',
    artifact_sha256: sha(JSON.stringify(artifact)),
    signature: 'A'.repeat(86)
  };
  const ordered = [...witnesses].sort((a, b) => sha(JSON.stringify(a)).localeCompare(sha(JSON.stringify(b))));
  const bundle: InspectionBundle = {
    statement,
    artifact_utf8: JSON.stringify(artifact),
    witnesses_utf8: ordered.map(w => JSON.stringify(w))
  };
  const view: InspectionView = {
    profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_VIEW_1',
    inspection_id: statement.inspection_id,
    session_id: original.session_id,
    report_id: scope.report_id,
    evidence_id: 'evidence_original',
    version: 1,
    state: 'PENDING',
    bundle_digest: sha(JSON.stringify(bundle)),
    statement,
    artifact,
    witnesses: ordered,
    source,
    source_current: true,
    submitted_by: source.observer_id,
    updated_at: '2026-12-02T01:02:00Z',
    physical_released: false,
    budget_released: false
  };
  const receipt: CleanupReceipt = {
    profile_id: 'P11_RENTAL_CLEANUP_REPORT_1',
    report_id: scope.report_id,
    scope: original,
    session: {
      session_id: original.session_id,
      order_id: original.order_id,
      seller_id: original.seller_id,
      device_id: original.device_id,
      version: 10,
      state: 'CLEANING',
      environment_revision: original.environment_revision,
      confirmed_budget_fen: 500,
      cleanup_state: 'PENDING'
    },
    verification_state: 'PENDING',
    cleanup_manifest_hash: scope.cleanup_manifest_hash,
    report_digest: scope.report_digest,
    reported_at: scope.reported_at,
    physical_released: false,
    budget_released: false
  };
  return {
    bundle,
    view,
    receipt,
    source
  };
}
const ok = (data: unknown): Response => ({
  status: 200,
  headers: {},
  data
});
function fixture(transport: Transport) {
  const map = new Map<string, string>();
  const storage: Storage = {
    get: k => map.get(k) ?? null,
    set: (k, v) => {
      map.set(k, v);
    },
    remove: k => {
      map.delete(k);
    }
  };
  const client = new ControlClient('', transport, 'WEB');
  client.setSession(session);
  const flow = new RentalInspectionFlow(client, storage, async n => new Uint8Array(n).fill(29));
  return {
    map,
    storage,
    client,
    flow
  };
}
function reads(url: string) {
  const r = record();
  return url.includes('/inspection-sources') ? {
    session_id: r.receipt.scope.session_id,
    items: [{
      source: r.source,
      source_digest: r.view.statement.source_digest,
      current: true
    }]
  } : url.endsWith('/inspections') ? {
    items: [r.view],
    next_cursor: null
  } : r.receipt;
}
test('manual inspection DTO binds canonical artifact and witness closure', () => {
  const r = record();
  assert.deepEqual(inspectionBundleOf(r.bundle), r.bundle);
  assert.deepEqual(inspectionViewOf(r.view), r.view);
  assert.deepEqual(cleanupReceiptOf(r.receipt), r.receipt);
  for (const value of [{
    ...r.bundle,
    artifact_utf8: r.bundle.artifact_utf8 + ' '
  }, {
    ...r.bundle,
    witnesses_utf8: r.bundle.witnesses_utf8.slice(0, 1)
  }, {
    ...r.bundle,
    private_key: 'forbidden'
  }]) assert.throws(() => inspectionBundleOf(value));
});
test('manual inspection receipt cannot manufacture physical release funds or self review', () => {
  const r = record();
  for (const value of [{
    ...r.view,
    physical_released: true
  }, {
    ...r.view,
    budget_released: true
  }, {
    ...r.view,
    bundle_digest: 'f'.repeat(64)
  }, {
    ...r.view,
    state: 'APPROVED',
    version: 2,
    reviewed_by: r.source.observer_id
  }, {
    ...r.view,
    state: 'REVOKED',
    version: 2,
    reviewed_by: 'operator_reviewer'
  }, {
    ...r.view,
    artifact: {
      ...r.view.artifact,
      scope: {
        ...r.view.statement.scope,
        report_id: 'report_other'
      }
    }
  }]) assert.throws(() => inspectionViewOf(value));
  assert.throws(() => cleanupReceiptOf({
    ...r.receipt,
    budget_released: true
  }));
});
test('manual observation timestamp rejects aliases and excess database precision', () => {
  const r = record();
  for (const value of ['2026-12-02T01:01:00.000Z', '2026-12-02T01:01:00.1234567Z', '2026-02-30T01:01:00Z']) assert.throws(() => inspectionBundleOf({
    ...r.bundle,
    statement: {
      ...r.bundle.statement,
      observed_at: value
    }
  }));
});
test('unknown signed inspection submit reuses exact original body and idempotency key', async t => {
  const r = record(),
    calls: Request[] = [];
  let posts = 0;
  const f = fixture(async request => {
    calls.push(request);
    if (request.method === 'GET') return ok(reads(request.url));
    if (++posts === 1) throw new ApiError('UNAVAILABLE', 0, true);
    return ok(r.view);
  });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.receipt.scope.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  assert.equal(f.flow.snapshot().pending, true);
  await f.flow.recover();
  const writes = calls.filter(r => r.method === 'POST');
  assert.equal(writes.length, 2);
  assert.equal(writes[0].body, writes[1].body);
  assert.equal(writes[0].headers['Idempotency-Key'], writes[1].headers['Idempotency-Key']);
  assert.equal(f.map.size, 0);
});
test('unconfirmed manual import does not sign or submit and observer cannot review itself', async t => {
  let posts = 0;
  const r = record(),
    f = fixture(async request => {
      if (request.method === 'POST') posts++;
      return ok(request.url.includes('/admin/') ? r.view : reads(request.url));
    });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.receipt.scope.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), false);
  await f.flow.open(r.view.inspection_id);
  await f.flow.review(false, true);
  assert.equal(posts, 0);
  assert.equal(f.map.size, 0);
});
test('changed signed record cannot replace unknown original submission', async t => {
  let posts = 0;
  const r = record(),
    f = fixture(async request => {
      if (request.method === 'GET') return ok(reads(request.url));
      posts++;
      throw new ApiError('UNAVAILABLE', 0, true);
    });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.receipt.scope.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  const changed = {
    ...r.bundle,
    statement: {
      ...r.bundle.statement,
      inspection_id: 'inspection_other'
    }
  };
  await f.flow.submit(JSON.stringify(changed), true);
  assert.equal(posts, 1);
  assert.equal(f.flow.snapshot().pending, true);
});
test('successful-looking wrong inspection response preserves original pending command', async t => {
  const r = record(),
    f = fixture(async request => request.method === 'GET' ? ok(reads(request.url)) : ok({
      ...r.view,
      evidence_id: 'evidence_other',
      statement: {
        ...r.view.statement,
        inspection_id: 'inspection_other'
      }
    }));
  t.after(() => f.flow.dispose());
  await f.flow.load(r.receipt.scope.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  assert.equal(f.flow.snapshot().pending, true);
  assert.equal(f.map.size, 1);
});
test('inspection recovery rejects injected paths private fields and another control origin', async t => {
  let calls = 0;
  const f = fixture(async () => {
    calls++;
    return ok(record().view);
  });
  t.after(() => f.flow.dispose());
  const prefix = 'rental-inspection-pending:' + session.profile.user_id;
  for (const patch of [{
    path: '/admin/approve-everything',
    control_base: ''
  }, {
    path: '/admin/rental-cleanup-inspections/inspection_original/review',
    control_base: 'https://other.invalid'
  }, {
    path: '/admin/rental-cleanup-inspections/inspection_original/review',
    control_base: '',
    body: {
      expected_version: 1,
      bundle_digest: 'a'.repeat(64),
      decision: 'APPROVED',
      reason_code: 'INDEPENDENT_PHYSICAL_CHECK_CONFIRMED',
      witnesses_reviewed: true,
      private_key: 'secret'
    }
  }]) {
    f.map.set(prefix, JSON.stringify({
      profile: 'P11_RENTAL_INSPECTION_COMMAND_1',
      owner: session.profile.user_id,
      key: 'cmd_original',
      body: {},
      ...patch
    }));
    await f.flow.recover();
  }
  assert.equal(calls, 0);
  assert.equal(f.map.size, 1);
});
test('late inspection reads after account change cannot populate a new owner', async t => {
  const r = record();
  let resolve!: (r: Response) => void;
  const f = fixture(async () => new Promise<Response>(done => {
    resolve = done;
  }));
  t.after(() => f.flow.dispose());
  const work = f.flow.load(r.receipt.scope.session_id);
  f.client.setSession({
    ...session,
    session_id: 'session_next',
    profile: {
      ...session.profile,
      user_id: 'operator_other'
    }
  });
  resolve(ok(r.receipt));
  await work;
  assert.equal(f.flow.snapshot().receipt, null);
  assert.equal(f.flow.snapshot().session, '');
});
test('source revocation response uses digest route and preserves unknown original recovery', async t => {
  const r = record(),
    calls: Request[] = [];
  let posts = 0;
  const f = fixture(async request => {
    calls.push(request);
    if (request.method === 'GET') return ok(reads(request.url));
    if (++posts === 1) throw new ApiError('UNAVAILABLE', 0, true);
    return ok({
      revocation_id: 'revocation_original',
      source_digest: r.view.statement.source_digest,
      revoked: true,
      created_at: '2026-12-02T01:03:00Z'
    });
  });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.receipt.scope.session_id);
  await f.flow.revokeSource(f.flow.snapshot().sources[0], true);
  assert.equal(f.flow.snapshot().pending, true);
  await f.flow.recover();
  const writes = calls.filter(r => r.method === 'POST');
  assert.equal(writes[0].body, writes[1].body);
  assert.equal(writes[0].headers['Idempotency-Key'], writes[1].headers['Idempotency-Key']);
  assert.equal(f.map.size, 0);
});
