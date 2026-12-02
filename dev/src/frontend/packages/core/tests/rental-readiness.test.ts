// CODE_FIRST / NOT_RUN. Client DTO fixtures bind hashes, not real hardware or
// signatures. Only the configured server performs independent crypto approval.
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { RentalReadinessFlow, readyBundleOf, readyViewOf, readyChallengeOf, rentalSessionOf, type ReadySource, type ReadyChallenge, type ReadyReply, type ReadyObservation, type ReadyBundle, type ReadyView, type RentalSession } from '../src/rental-readiness';
import { ControlClient, ApiError, type Transport, type Response, type Request } from '../src/client';
import type { Session } from '../src/contracts';
import type { Storage } from '../src/auth';
const hash = (s: string) => createHash('sha256').update(s).digest('hex');
const session: Session = {
  session_id: 'session_operator',
  client_type: 'WEB',
  expires_at: '2099-01-01T00:00:00Z',
  csrf_token: 'synthetic_csrf',
  profile: {
    user_id: 'observer_original',
    roles: ['OPERATOR'],
    permission_scope_ids: ['perm_rental_readiness_observe'],
    identity_state: 'ACTIVE',
    version: 1
  }
};
function record(buyer = false) {
  const now = new Date(Math.floor(Date.now() / 1000) * 1000),
    time = (offset: number) => new Date(now.getTime() + offset).toISOString().replace('.000Z', 'Z');
  const original = {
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
  const scope = {
    original,
    connection_ref: 'connection_original',
    actor_id: buyer ? original.buyer_id : original.seller_id
  };
  const source: ReadySource = {
    profile_id: 'P11_RENTAL_READINESS_SOURCE_1',
    source_id: 'source_original',
    key_id: 'key_original',
    observer_id: 'observer_original',
    provisioned_by: 'provisioner_original',
    provisioning_digest: 'c'.repeat(64),
    public_key: 'A'.repeat(43),
    device_public_key: 'B'.repeat(42) + 'A',
    resource_id: original.resource_id,
    physical_digest: 'd'.repeat(64),
    kernel_environment_digest: original.kernel_environment_digest,
    endpoint_certificate_sha256: 'e'.repeat(64),
    valid_from: time(-3600000),
    valid_until: time(3600000)
  };
  const challenge: ReadyChallenge = {
    profile_id: 'P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1',
    challenge_id: 'challenge_original',
    scope,
    session_version: buyer ? 3 : 2,
    session_state: buyer ? 'READY_WAIT_BUYER' : 'PREPARING',
    source_digest: hash(JSON.stringify(source)),
    endpoint_certificate_sha256: source.endpoint_certificate_sha256,
    issued_at: time(-1000),
    expires_at: time(29000),
    issuer_key_id: 'platform_original',
    signature: 'A'.repeat(86)
  };
  const reply: ReadyReply = {
    profile_id: 'P11_RENTAL_PREPARED_REPLY_ED25519_1',
    challenge_id: challenge.challenge_id,
    challenge_sha256: hash(JSON.stringify(challenge)),
    scope,
    local_generation: '1',
    physical_digest: source.physical_digest,
    local_approval_digest: 'f'.repeat(64),
    engine_kind: 'LLAMA_CPP_NATIVE',
    engine_release: 'llama.cpp-b11960',
    model_digest: '1'.repeat(64),
    recipe_digest: '2'.repeat(64),
    prepared_until: time(59000),
    observed_at: time(0),
    signature: 'A'.repeat(86)
  };
  const observation: ReadyObservation = {
    profile_id: 'P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1',
    observation_id: 'observation_original',
    source_digest: challenge.source_digest,
    observer_id: source.observer_id,
    challenge_sha256: reply.challenge_sha256,
    reply_sha256: hash(JSON.stringify(reply)),
    endpoint_certificate_sha256: source.endpoint_certificate_sha256,
    probe_started_at: time(-1000),
    probe_completed_at: time(0),
    signature: 'A'.repeat(86)
  };
  const bundle: ReadyBundle = {
    challenge,
    reply,
    observation
  };
  const view: ReadyView = {
    profile_id: 'P11_RENTAL_READINESS_OBSERVATION_VIEW_1',
    observation_id: observation.observation_id,
    session_id: original.session_id,
    actor_id: scope.actor_id,
    evidence_type: buyer ? 'RENTAL_BUYER_READY' : 'RENTAL_DEVICE_READY',
    version: 1,
    state: 'PENDING',
    bundle_digest: hash(JSON.stringify(bundle)),
    bundle,
    source,
    connection_evidence_ref: 'connection_evidence_original',
    readiness_evidence_ref: 'readiness_evidence_original',
    source_current: true,
    valid_until: time(59000),
    submitted_by: source.observer_id,
    updated_at: time(0),
    rental_started: false,
    budget_released: false
  };
  const rental: RentalSession = {
    session_id: original.session_id,
    order_id: original.order_id,
    seller_id: original.seller_id,
    device_id: original.device_id,
    version: challenge.session_version,
    state: challenge.session_state,
    environment_revision: original.environment_revision,
    confirmed_budget_fen: 500,
    cleanup_state: 'NOT_STARTED'
  };
  return {
    source,
    challenge,
    reply,
    bundle,
    view,
    rental
  };
}
const ok = (data: unknown): Response => ({
  status: 200,
  headers: {},
  data
});
function fixture(transport: Transport, identity: Session = session) {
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
  client.setSession(identity);
  const flow = new RentalReadinessFlow(client, storage, async n => new Uint8Array(n).fill(66));
  return {
    map,
    client,
    flow
  };
}
function reads(url: string, r: ReturnType<typeof record>) {
  if (url.endsWith('/readiness/sources')) return {
    session_id: r.rental.session_id,
    items: [{
      source: r.source,
      source_digest: r.challenge.source_digest,
      current: true
    }]
  };
  if (url.endsWith('/readiness/observations')) return {
    items: [r.view],
    next_cursor: null
  };
  if (url.includes('/readiness/observations/')) return r.view;
  return r.rental;
}
test('preparation client binds all original scope and triple-record wire hashes', () => {
  const r = record();
  assert.deepEqual(readyChallengeOf(r.challenge), r.challenge);
  assert.deepEqual(readyBundleOf(r.bundle), r.bundle);
  assert.deepEqual(readyViewOf(r.view), r.view);
  assert.deepEqual(rentalSessionOf(r.rental), r.rental);
  for (const b of [{
    ...r.bundle,
    private_key: 'forbidden'
  }, {
    ...r.bundle,
    reply: {
      ...r.reply,
      local_generation: '2'
    }
  }, {
    ...r.bundle,
    challenge: {
      ...r.challenge,
      source_digest: '0'.repeat(64)
    }
  }, {
    ...r.bundle,
    observation: {
      ...r.bundle.observation,
      endpoint_certificate_sha256: '0'.repeat(64)
    }
  }]) assert.throws(() => readyBundleOf(b));
});
test('preparation metadata cannot manufacture started time funds self review or a fourth revision', () => {
  const r = record();
  for (const v of [{
    ...r.view,
    rental_started: true
  }, {
    ...r.view,
    budget_released: true
  }, {
    ...r.view,
    source_current: undefined
  }, {
    ...r.view,
    version: 4,
    state: 'REVOKED',
    reviewed_by: 'reviewer_original'
  }, {
    ...r.view,
    version: 2,
    state: 'APPROVED',
    reviewed_by: r.source.observer_id
  }, {
    ...r.view,
    bundle_digest: '0'.repeat(64)
  }]) assert.throws(() => readyViewOf(v));
  assert.throws(() => rentalSessionOf({
    ...r.rental,
    state: 'ACTIVE'
  }));
});
test('preparation challenge rejects actor-phase mismatch and time aliases', () => {
  const r = record();
  for (const c of [{
    ...r.challenge,
    scope: {
      ...r.challenge.scope,
      actor_id: 'buyer_original'
    }
  }, {
    ...r.challenge,
    issued_at: r.challenge.issued_at.replace('Z', '.000Z')
  }, {
    ...r.challenge,
    expires_at: r.challenge.issued_at
  }, {
    ...r.challenge,
    session_version: 2147483646
  }]) assert.throws(() => readyChallengeOf(c));
});
test('unknown preparation submit resumes exact original key and body after viewing another session', async t => {
  const r = record(),
    calls: Request[] = [];
  let posts = 0;
  const f = fixture(async request => {
    calls.push(request);
    if (request.method === 'GET') return ok(reads(request.url, r));
    if (++posts === 1) throw new ApiError('UNAVAILABLE', 0, true);
    return ok(r.view);
  });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.rental.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  assert.equal(f.flow.snapshot().pending, true);
  await f.flow.load('rental_other');
  await f.flow.recover();
  const writes = calls.filter(c => c.method === 'POST');
  assert.equal(writes.length, 2);
  assert.equal(writes[0].url, writes[1].url);
  assert.equal(writes[0].body, writes[1].body);
  assert.equal(writes[0].headers['Idempotency-Key'], writes[1].headers['Idempotency-Key']);
  assert.equal(f.flow.snapshot().session, r.rental.session_id);
  assert.equal(f.map.size, 0);
});
test('changed independent observation cannot replace original unknown command', async t => {
  const r = record();
  let posts = 0;
  const f = fixture(async request => {
    if (request.method === 'GET') return ok(reads(request.url, r));
    posts++;
    throw new ApiError('UNAVAILABLE', 0, true);
  });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.rental.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  const changed = {
    ...r.bundle,
    observation: {
      ...r.bundle.observation,
      observation_id: 'observation_other'
    }
  };
  await f.flow.submit(JSON.stringify(changed), true);
  assert.equal(posts, 1);
  assert.equal(f.flow.snapshot().pending, true);
});
test('wrong successful-looking preparation reply retains original pending operation', async t => {
  const r = record();
  const f = fixture(async request => request.method === 'GET' ? ok(reads(request.url, r)) : ok({
    ...r.view,
    session_id: 'rental_other'
  }));
  t.after(() => f.flow.dispose());
  await f.flow.load(r.rental.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), true);
  assert.equal(f.flow.snapshot().pending, true);
  assert.equal(f.map.size, 1);
});
test('unconfirmed observation and observer self approval never produce writes', async t => {
  const r = record();
  let posts = 0;
  const f = fixture(async request => {
    if (request.method === 'POST') posts++;
    return ok(reads(request.url, r));
  });
  t.after(() => f.flow.dispose());
  await f.flow.load(r.rental.session_id);
  await f.flow.submit(JSON.stringify(r.bundle), false);
  await f.flow.open(r.view.observation_id);
  await f.flow.review(true, true);
  assert.equal(posts, 0);
});
test('old observation source cannot start buyer rental and exact budget is preserved on original retry', async t => {
  const r = record(true);
  r.view.state = 'APPROVED';
  r.view.version = 2;
  r.view.reviewed_by = 'reviewer_original';
  const buyer = {
    ...session,
    session_id: 'session_buyer',
    profile: {
      ...session.profile,
      user_id: 'buyer_original',
      roles: ['BUYER']
    }
  };
  const calls: Request[] = [];
  let posts = 0;
  const f = fixture(async request => {
    calls.push(request);
    if (request.method === 'GET') return ok(reads(request.url, r));
    if (++posts === 1) throw new ApiError('UNAVAILABLE', 0, true);
    const started = r.view.updated_at,
      deadline = r.view.valid_until;
    return ok({
      ...r.rental,
      state: 'ACTIVE',
      version: 4,
      started_at: started,
      hard_deadline_at: deadline
    });
  }, buyer);
  t.after(() => f.flow.dispose());
  await f.flow.load(r.rental.session_id);
  await f.flow.confirmBuyer(r.view.observation_id, false);
  assert.equal(posts, 0);
  await f.flow.confirmBuyer(r.view.observation_id, true);
  assert.equal(f.flow.snapshot().pending, true);
  await f.flow.recover();
  const writes = calls.filter(x => x.method === 'POST');
  assert.equal(writes.length, 2);
  assert.equal(writes[0].body, writes[1].body);
  assert.equal(JSON.parse(writes[0].body!).confirmed_budget_fen, 500);
  assert.equal(writes[0].headers['Idempotency-Key'], writes[1].headers['Idempotency-Key']);
  assert.equal(f.flow.snapshot().view?.state, 'ACTIVE');
});
test('late preparation reads after logout cannot populate another owner', async t => {
  let resolve!: (v: Response) => void;
  const r = record(),
    f = fixture(async () => new Promise<Response>(done => {
      resolve = done;
    }));
  t.after(() => f.flow.dispose());
  const work = f.flow.load(r.rental.session_id);
  f.client.setSession(null);
  resolve(ok({
    items: [r.view],
    next_cursor: null
  }));
  await work;
  assert.equal(f.flow.snapshot().items.length, 0);
  assert.equal(f.flow.snapshot().session, '');
});
test('preparation recovery rejects injected routes private fields and different origin', async t => {
  let requests = 0;
  const r = record(),
    f = fixture(async () => {
      requests++;
      return ok(r.view);
    });
  t.after(() => f.flow.dispose());
  const name = 'rental-readiness-pending:' + session.profile.user_id;
  for (const patch of [{
    path: '/admin/approve-everything',
    control_base: '',
    body: {}
  }, {
    path: '/rental-sessions/rental_original/readiness/observations',
    control_base: 'https://other.invalid',
    body: r.bundle
  }, {
    path: '/rental-sessions/rental_original/readiness/observations',
    control_base: '',
    body: {
      ...r.bundle,
      private_key: 'forbidden'
    }
  }]) {
    f.map.set(name, JSON.stringify({
      profile: 'P11_RENTAL_READINESS_COMMAND_1',
      owner: session.profile.user_id,
      session: 'rental_original',
      key: 'cmd_original',
      ...patch
    }));
    await f.flow.recover();
  }
  assert.equal(requests, 0);
  assert.equal(f.map.size, 1);
});
