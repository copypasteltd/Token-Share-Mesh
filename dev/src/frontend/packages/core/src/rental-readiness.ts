import { sha256 } from '@noble/hashes/sha256';
import { object } from './contracts';
import { ControlClient, ApiError, errorText } from './client';
import { newKey, type Storage, type SecureBytes } from './auth';
import type { CleanupScope } from './rental-inspection';

// Client parsing binds safe metadata and wire hashes. Only the server's pinned
// verifier authenticates these three signatures; parsing never proves hardware.
export const readinessStates = {
  PENDING: '待独立审核',
  APPROVED: '原准备记录已审核',
  REJECTED: '准备记录未获批准',
  REVOKED: '准备记录已撤销'
} as const;
export interface ReadyScope {
  original: CleanupScope;
  connection_ref: string;
  actor_id: string;
}
export interface ReadyChallenge {
  profile_id: 'P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1';
  challenge_id: string;
  scope: ReadyScope;
  session_version: number;
  session_state: 'PREPARING' | 'READY_WAIT_BUYER';
  source_digest: string;
  endpoint_certificate_sha256: string;
  issued_at: string;
  expires_at: string;
  issuer_key_id: string;
  signature: string;
}
export interface ReadyReply {
  profile_id: 'P11_RENTAL_PREPARED_REPLY_ED25519_1';
  challenge_id: string;
  challenge_sha256: string;
  scope: ReadyScope;
  local_generation: string;
  physical_digest: string;
  local_approval_digest: string;
  engine_kind: string;
  engine_release: string;
  model_digest: string;
  recipe_digest: string;
  prepared_until: string;
  observed_at: string;
  signature: string;
}
export interface ReadySource {
  profile_id: 'P11_RENTAL_READINESS_SOURCE_1';
  source_id: string;
  key_id: string;
  observer_id: string;
  provisioned_by: string;
  provisioning_digest: string;
  public_key: string;
  device_public_key: string;
  resource_id: string;
  physical_digest: string;
  kernel_environment_digest: string;
  endpoint_certificate_sha256: string;
  valid_from: string;
  valid_until: string;
}
export interface ReadyObservation {
  profile_id: 'P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1';
  observation_id: string;
  source_digest: string;
  observer_id: string;
  challenge_sha256: string;
  reply_sha256: string;
  endpoint_certificate_sha256: string;
  probe_started_at: string;
  probe_completed_at: string;
  signature: string;
}
export interface ReadyBundle {
  challenge: ReadyChallenge;
  reply: ReadyReply;
  observation: ReadyObservation;
}
export interface ReadyView {
  profile_id: 'P11_RENTAL_READINESS_OBSERVATION_VIEW_1';
  observation_id: string;
  session_id: string;
  actor_id: string;
  evidence_type: 'RENTAL_DEVICE_READY' | 'RENTAL_BUYER_READY';
  version: number;
  state: keyof typeof readinessStates;
  bundle_digest: string;
  bundle: ReadyBundle;
  source: ReadySource;
  connection_evidence_ref: string;
  readiness_evidence_ref: string;
  source_current: boolean;
  valid_until: string;
  submitted_by: string;
  reviewed_by?: string;
  updated_at: string;
  rental_started: false;
  budget_released: false;
}
export interface RentalSession {
  session_id: string;
  order_id: string;
  seller_id: string;
  device_id: string;
  version: number;
  state: string;
  environment_revision: string;
  confirmed_budget_fen: number;
  cleanup_state: string;
  started_at?: string;
  hard_deadline_at?: string;
}
interface SourceView {
  source: ReadySource;
  source_digest: string;
  current: boolean;
}
interface Revocation {
  revocation_id: string;
  source_digest: string;
  revoked: true;
  created_at: string;
}
function fail(): never {
  throw new ApiError('INVALID_RESPONSE');
}
const id = (x: unknown): x is string => typeof x === 'string' && /^[A-Za-z][A-Za-z0-9_-]{2,127}$/.test(x);
const hash = (x: unknown): x is string => typeof x === 'string' && /^[a-f0-9]{64}$/.test(x);
const integer = (x: unknown, min = 1, max = 2147483647): x is number => typeof x === 'number' && Number.isSafeInteger(x) && x >= min && x <= max;
const counter = (x: unknown): x is string => typeof x === 'string' && /^[1-9]\d{0,18}$/.test(x) && (x.length < 19 || x <= '9223372036854775807');
const sig = (x: unknown): x is string => typeof x === 'string' && /^[A-Za-z0-9_-]{86}$/.test(x);
const pub = (x: unknown): x is string => typeof x === 'string' && /^[A-Za-z0-9_-]{43}$/.test(x);
const exact = (v: Record<string, unknown>, keys: string[], optional: string[] = []) => {
  if (keys.some(k => !(k in v)) || Object.keys(v).some(k => !keys.includes(k) && !optional.includes(k))) fail();
};
const time = (x: unknown): x is string => {
  if (typeof x !== 'string' || !/^(?:20\d{2}|2100)-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?Z$/.test(x) || /0Z$/.test(x) && x.includes('.')) return false;
  const d = new Date(x);
  return Number.isFinite(d.getTime()) && d.toISOString().slice(0, 19) === x.slice(0, 19);
};
// Microseconds remain exact within JS's safe integer range for 2000..2100.
const at = (x: string) => Date.parse(x.slice(0, 19) + 'Z') * 1000 + Number((/\.(\d+)Z$/.exec(x)?.[1] || '').padEnd(6, '0'));
const same = (a: unknown, b: unknown) => JSON.stringify(a, sortKeys) === JSON.stringify(b, sortKeys);
function sortKeys(_k: string, x: unknown): unknown {
  return x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)) : x;
}
function digest(text: string): string {
  if (!/^[\x00-\x7f]*$/.test(text)) fail();
  const bytes = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++) bytes[i] = text.charCodeAt(i);
  return Array.from(sha256(bytes), v => v.toString(16).padStart(2, '0')).join('');
}
const list = (x: unknown, max: number): unknown[] => {
  if (!Array.isArray(x) || x.length > max) fail();
  return x;
};
function scopeOf(x: unknown): ReadyScope {
  const s = object(x);
  exact(s, ['original', 'connection_ref', 'actor_id']);
  const o = object(s.original);
  const names = ['session_id', 'order_id', 'buyer_id', 'seller_id', 'device_id', 'resource_id', 'environment_revision'];
  exact(o, [...names, 'resource_lock_generation', 'kernel_environment_digest', 'execution_manifest_hash']);
  if (names.some(k => !id(o[k])) || o.buyer_id === o.seller_id || !counter(o.resource_lock_generation) || !hash(o.kernel_environment_digest) || !hash(o.execution_manifest_hash) || !id(s.connection_ref) || ![o.buyer_id, o.seller_id].includes(s.actor_id)) fail();
  return s as unknown as ReadyScope;
}
function scopeWire(s: ReadyScope) {
  const o = s.original;
  return {
    original: {
      session_id: o.session_id,
      order_id: o.order_id,
      buyer_id: o.buyer_id,
      seller_id: o.seller_id,
      device_id: o.device_id,
      resource_id: o.resource_id,
      resource_lock_generation: o.resource_lock_generation,
      environment_revision: o.environment_revision,
      kernel_environment_digest: o.kernel_environment_digest,
      execution_manifest_hash: o.execution_manifest_hash
    },
    connection_ref: s.connection_ref,
    actor_id: s.actor_id
  };
}
export function readyChallengeOf(x: unknown): ReadyChallenge {
  const c = object(x);
  exact(c, ['profile_id', 'challenge_id', 'scope', 'session_version', 'session_state', 'source_digest', 'endpoint_certificate_sha256', 'issued_at', 'expires_at', 'issuer_key_id', 'signature']);
  const scope = scopeOf(c.scope);
  if (c.profile_id !== 'P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1' || !id(c.challenge_id) || !id(c.issuer_key_id) || !integer(c.session_version, 2, 2147483645) || !hash(c.source_digest) || !hash(c.endpoint_certificate_sha256) || !sig(c.signature) || !time(c.issued_at) || !time(c.expires_at) || at(c.expires_at) <= at(c.issued_at) || at(c.expires_at) - at(c.issued_at) > 30000000) fail();
  if (c.session_state === 'PREPARING' ? scope.actor_id !== scope.original.seller_id : c.session_state !== 'READY_WAIT_BUYER' || scope.actor_id !== scope.original.buyer_id) fail();
  return c as unknown as ReadyChallenge;
}
function challengeWire(c: ReadyChallenge) {
  return {
    profile_id: c.profile_id,
    challenge_id: c.challenge_id,
    scope: scopeWire(c.scope),
    session_version: c.session_version,
    session_state: c.session_state,
    source_digest: c.source_digest,
    endpoint_certificate_sha256: c.endpoint_certificate_sha256,
    issued_at: c.issued_at,
    expires_at: c.expires_at,
    issuer_key_id: c.issuer_key_id,
    signature: c.signature
  };
}
export function readySourceOf(x: unknown): ReadySource {
  const s = object(x);
  exact(s, ['profile_id', 'source_id', 'key_id', 'observer_id', 'provisioned_by', 'provisioning_digest', 'public_key', 'device_public_key', 'resource_id', 'physical_digest', 'kernel_environment_digest', 'endpoint_certificate_sha256', 'valid_from', 'valid_until']);
  if (s.profile_id !== 'P11_RENTAL_READINESS_SOURCE_1' || ['source_id', 'key_id', 'observer_id', 'provisioned_by', 'resource_id'].some(k => !id(s[k])) || ['provisioning_digest', 'physical_digest', 'kernel_environment_digest', 'endpoint_certificate_sha256'].some(k => !hash(s[k])) || !pub(s.public_key) || !pub(s.device_public_key) || s.public_key === s.device_public_key || s.observer_id === s.provisioned_by || !time(s.valid_from) || !time(s.valid_until) || at(s.valid_until) <= at(s.valid_from) || at(s.valid_until) - at(s.valid_from) > 366 * 86400000000) fail();
  return s as unknown as ReadySource;
}
function sourceWire(s: ReadySource) {
  return {
    profile_id: s.profile_id,
    source_id: s.source_id,
    key_id: s.key_id,
    observer_id: s.observer_id,
    provisioned_by: s.provisioned_by,
    provisioning_digest: s.provisioning_digest,
    public_key: s.public_key,
    device_public_key: s.device_public_key,
    resource_id: s.resource_id,
    physical_digest: s.physical_digest,
    kernel_environment_digest: s.kernel_environment_digest,
    endpoint_certificate_sha256: s.endpoint_certificate_sha256,
    valid_from: s.valid_from,
    valid_until: s.valid_until
  };
}
function replyOf(x: unknown, c: ReadyChallenge): ReadyReply {
  const r = object(x);
  exact(r, ['profile_id', 'challenge_id', 'challenge_sha256', 'scope', 'local_generation', 'physical_digest', 'local_approval_digest', 'engine_kind', 'engine_release', 'model_digest', 'recipe_digest', 'prepared_until', 'observed_at', 'signature']);
  const scope = scopeOf(r.scope);
  if (r.profile_id !== 'P11_RENTAL_PREPARED_REPLY_ED25519_1' || r.challenge_id !== c.challenge_id || r.challenge_sha256 !== digest(JSON.stringify(challengeWire(c))) || !same(scope, c.scope) || !counter(r.local_generation) || ['physical_digest', 'local_approval_digest', 'model_digest', 'recipe_digest'].some(k => !hash(r[k])) || !['LLAMA_CPP_NATIVE', 'LM_STUDIO', 'COMFYUI', 'LMA_LOCAL'].includes(String(r.engine_kind)) || typeof r.engine_release !== 'string' || !/^[A-Za-z0-9._+-]{1,128}$/.test(r.engine_release) || !time(r.observed_at) || !time(r.prepared_until) || at(r.observed_at) < at(c.issued_at) || at(r.observed_at) >= at(c.expires_at) || at(r.prepared_until) <= at(r.observed_at) || at(r.prepared_until) - at(r.observed_at) > 120000000 || !sig(r.signature)) fail();
  return r as unknown as ReadyReply;
}
function replyWire(r: ReadyReply) {
  return {
    profile_id: r.profile_id,
    challenge_id: r.challenge_id,
    challenge_sha256: r.challenge_sha256,
    scope: scopeWire(r.scope),
    local_generation: r.local_generation,
    physical_digest: r.physical_digest,
    local_approval_digest: r.local_approval_digest,
    engine_kind: r.engine_kind,
    engine_release: r.engine_release,
    model_digest: r.model_digest,
    recipe_digest: r.recipe_digest,
    prepared_until: r.prepared_until,
    observed_at: r.observed_at,
    signature: r.signature
  };
}
export function readyBundleOf(x: unknown): ReadyBundle {
  const b = object(x);
  exact(b, ['challenge', 'reply', 'observation']);
  const challenge = readyChallengeOf(b.challenge),
    reply = replyOf(b.reply, challenge),
    o = object(b.observation);
  exact(o, ['profile_id', 'observation_id', 'source_digest', 'observer_id', 'challenge_sha256', 'reply_sha256', 'endpoint_certificate_sha256', 'probe_started_at', 'probe_completed_at', 'signature']);
  if (o.profile_id !== 'P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1' || !id(o.observation_id) || !id(o.observer_id) || o.source_digest !== challenge.source_digest || o.challenge_sha256 !== reply.challenge_sha256 || o.reply_sha256 !== digest(JSON.stringify(replyWire(reply))) || o.endpoint_certificate_sha256 !== challenge.endpoint_certificate_sha256 || !time(o.probe_started_at) || !time(o.probe_completed_at) || at(o.probe_started_at) < at(challenge.issued_at) || at(o.probe_completed_at) < at(o.probe_started_at) || at(o.probe_completed_at) >= at(challenge.expires_at) || at(o.probe_completed_at) < at(reply.observed_at) || at(o.probe_completed_at) - at(o.probe_started_at) > 5000000 || !sig(o.signature)) fail();
  const out = {
    challenge,
    reply,
    observation: o as unknown as ReadyObservation
  };
  if (bundleWire(out).length > 24576) fail();
  return out;
}
function bundleWire(b: ReadyBundle) {
  const o = b.observation;
  return JSON.stringify({
    challenge: challengeWire(b.challenge),
    reply: replyWire(b.reply),
    observation: {
      profile_id: o.profile_id,
      observation_id: o.observation_id,
      source_digest: o.source_digest,
      observer_id: o.observer_id,
      challenge_sha256: o.challenge_sha256,
      reply_sha256: o.reply_sha256,
      endpoint_certificate_sha256: o.endpoint_certificate_sha256,
      probe_started_at: o.probe_started_at,
      probe_completed_at: o.probe_completed_at,
      signature: o.signature
    }
  });
}
export function readyViewOf(x: unknown): ReadyView {
  const v = object(x);
  exact(v, ['profile_id', 'observation_id', 'session_id', 'actor_id', 'evidence_type', 'version', 'state', 'bundle_digest', 'bundle', 'source', 'connection_evidence_ref', 'readiness_evidence_ref', 'source_current', 'valid_until', 'submitted_by', 'updated_at', 'rental_started', 'budget_released'], ['reviewed_by']);
  const b = readyBundleOf(v.bundle),
    s = readySourceOf(v.source),
    c = b.challenge,
    o = c.scope.original;
  if (v.profile_id !== 'P11_RENTAL_READINESS_OBSERVATION_VIEW_1' || v.observation_id !== b.observation.observation_id || v.session_id !== o.session_id || v.actor_id !== c.scope.actor_id || v.evidence_type !== (c.session_state === 'PREPARING' ? 'RENTAL_DEVICE_READY' : 'RENTAL_BUYER_READY') || !['PENDING', 'APPROVED', 'REJECTED', 'REVOKED'].includes(String(v.state)) || v.version !== (v.state === 'PENDING' ? 1 : v.state === 'REVOKED' ? 3 : 2) || v.bundle_digest !== digest(bundleWire(b)) || c.source_digest !== digest(JSON.stringify(sourceWire(s))) || c.endpoint_certificate_sha256 !== s.endpoint_certificate_sha256 || b.reply.physical_digest !== s.physical_digest || b.observation.observer_id !== s.observer_id || v.submitted_by !== s.observer_id || !id(v.connection_evidence_ref) || !id(v.readiness_evidence_ref) || v.connection_evidence_ref === v.readiness_evidence_ref || typeof v.source_current !== 'boolean' || !time(v.valid_until) || !time(v.updated_at) || at(v.updated_at) < at(b.observation.probe_completed_at) || at(v.valid_until) <= at(b.observation.probe_completed_at) || at(v.valid_until) > at(b.reply.prepared_until) || at(v.valid_until) > at(s.valid_until) || v.rental_started !== false || v.budget_released !== false) fail();
  if (s.resource_id !== o.resource_id || s.kernel_environment_digest !== o.kernel_environment_digest || [s.observer_id, s.provisioned_by].some(x => x === o.buyer_id || x === o.seller_id) || at(c.issued_at) < at(s.valid_from) || at(c.expires_at) > at(s.valid_until)) fail();
  if (v.state === 'PENDING' ? v.reviewed_by !== undefined : !id(v.reviewed_by) || [s.observer_id, s.provisioned_by, o.buyer_id, o.seller_id].includes(v.reviewed_by as string)) fail();
  return {
    ...v,
    bundle: b,
    source: s
  } as unknown as ReadyView;
}
export function rentalSessionOf(x: unknown): RentalSession {
  const v = object(x);
  exact(v, ['session_id', 'order_id', 'seller_id', 'device_id', 'version', 'state', 'environment_revision', 'confirmed_budget_fen', 'cleanup_state'], ['started_at', 'hard_deadline_at', 'verified_available_ms', 'charge_fen']);
  if (['session_id', 'order_id', 'seller_id', 'device_id', 'environment_revision'].some(k => !id(v[k])) || !integer(v.version) || !integer(v.confirmed_budget_fen, 1, 9007199254740991) || !['RESERVED', 'PREPARING', 'READY_WAIT_BUYER', 'ACTIVE', 'FAULTED', 'STOPPING', 'CLEANING', 'CLOSED', 'QUARANTINED'].includes(String(v.state)) || !['NOT_STARTED', 'PENDING', 'ACKED', 'FAILED'].includes(String(v.cleanup_state)) || ['started_at', 'hard_deadline_at'].some(k => v[k] !== undefined && !time(v[k])) || v.verified_available_ms !== undefined && !integer(v.verified_available_ms, 0, 9007199254740991) || v.charge_fen !== undefined && !integer(v.charge_fen, 0, 9007199254740991)) fail();
  if (v.started_at === undefined !== (v.hard_deadline_at === undefined) || v.state === 'ACTIVE' && v.started_at === undefined || v.started_at && v.hard_deadline_at && at(String(v.hard_deadline_at)) <= at(String(v.started_at))) fail();
  return v as unknown as RentalSession;
}
function sourcePageOf(x: unknown) {
  const v = object(x);
  exact(v, ['session_id', 'items']);
  if (!id(v.session_id)) fail();
  const items = list(v.items, 64).map(x => {
    const y = object(x);
    exact(y, ['source', 'source_digest', 'current']);
    const source = readySourceOf(y.source);
    if (y.source_digest !== digest(JSON.stringify(sourceWire(source))) || typeof y.current !== 'boolean') fail();
    return {
      source,
      source_digest: y.source_digest as string,
      current: y.current as boolean
    };
  });
  if (new Set(items.map(i => i.source_digest)).size !== items.length) fail();
  return {
    session_id: v.session_id as string,
    items
  };
}
function pageOf(x: unknown) {
  const v = object(x);
  exact(v, ['items', 'next_cursor']);
  if (v.next_cursor !== null && !id(v.next_cursor)) fail();
  const items = list(v.items, 20).map(readyViewOf);
  if (new Set(items.map(i => i.observation_id)).size !== items.length) fail();
  return {
    items,
    next_cursor: v.next_cursor as string | null
  };
}
function revokeOf(x: unknown): Revocation {
  const v = object(x);
  exact(v, ['revocation_id', 'source_digest', 'revoked', 'created_at']);
  if (!id(v.revocation_id) || !hash(v.source_digest) || v.revoked !== true || !time(v.created_at)) fail();
  return v as unknown as Revocation;
}
interface Pending {
  profile: 'P11_RENTAL_READINESS_COMMAND_1';
  owner: string;
  control_base: string;
  session: string;
  path: string;
  key: string;
  body: Record<string, unknown>;
}
function pendingOf(x: unknown): Pending {
  const p = object(x);
  exact(p, ['profile', 'owner', 'control_base', 'session', 'path', 'key', 'body']);
  if (p.profile !== 'P11_RENTAL_READINESS_COMMAND_1' || !id(p.owner) || !id(p.session) || typeof p.control_base !== 'string' || typeof p.path !== 'string' || typeof p.key !== 'string' || !/^cmd_[A-Za-z0-9_-]{1,120}$/.test(p.key)) fail();
  const path = p.path,
    b = object(p.body);
  if (path === '/rental-sessions/' + p.session + '/readiness/challenges') {
    exact(b, ['expected_version', 'actor_id', 'source_digest']);
    if (!integer(b.expected_version, 2, 2147483645) || !id(b.actor_id) || !hash(b.source_digest)) fail();
  } else if (path === '/rental-sessions/' + p.session + '/readiness/observations') {
    const bundle = readyBundleOf(b);
    if (bundle.challenge.scope.original.session_id !== p.session || bundle.observation.observer_id !== p.owner) fail();
  } else if (/^\/admin\/rental-readiness-observations\/[A-Za-z][A-Za-z0-9_-]{2,127}\/(review|revoke)$/.test(path)) {
    exact(b, ['expected_version', 'bundle_digest', 'decision', 'reason_code', 'probe_reviewed']);
    if (!hash(b.bundle_digest)) fail();
    if (path.endsWith('/review') ? b.expected_version !== 1 || (b.decision === 'APPROVED' ? b.reason_code !== 'ORIGINAL_PREPARATION_PROBE_REVIEWED' || b.probe_reviewed !== true : b.decision !== 'REJECTED' || b.reason_code !== 'INSUFFICIENT_PROBE' || b.probe_reviewed !== false) : b.expected_version !== 2 || b.decision !== 'REVOKED' || b.reason_code !== 'PROBE_WITHDRAWN' || b.probe_reviewed !== false) fail();
  } else if (/^\/admin\/rental-readiness-sources\/[a-f0-9]{64}\/revoke$/.test(path)) {
    exact(b, ['reason_code']);
    if (b.reason_code !== 'READINESS_SOURCE_WITHDRAWN') fail();
  } else if (path === '/rental-sessions/' + p.session + '/ready') {
    exact(b, ['expected_version', 'environment_revision', 'connection_evidence_ref', 'readiness_evidence_ref', 'confirmed_budget_fen']);
    if (!integer(b.expected_version) || !id(b.environment_revision) || !id(b.connection_evidence_ref) || !id(b.readiness_evidence_ref) || b.connection_evidence_ref === b.readiness_evidence_ref || !integer(b.confirmed_budget_fen, 1, 9007199254740991)) fail();
  } else if (path === '/rental-sessions/' + p.session + '/stop') {
    exact(b, ['expected_version', 'reason_code']);
    if (!integer(b.expected_version) || b.reason_code !== 'BUYER_REQUESTED_STOP') fail();
  } else fail();
  return p as unknown as Pending;
}
interface State {
  session: string;
  view: RentalSession | null;
  items: ReadyView[];
  next: string | null;
  sources: SourceView[];
  selected: ReadyView | null;
  challenge: ReadyChallenge | null;
  busy: boolean;
  pending: boolean;
  notice: string;
  error: string;
}
const initial = (): State => ({
  session: '',
  view: null,
  items: [],
  next: null,
  sources: [],
  selected: null,
  challenge: null,
  busy: false,
  pending: false,
  notice: '',
  error: ''
});
export class RentalReadinessFlow {
  private state = initial();
  private epoch = 0;
  private listeners = new Set<() => void>();
  private off: () => void;
  constructor(private client: ControlClient, private storage: Storage, private random: SecureBytes) {
    this.off = client.onSessionChange(() => {
      this.epoch++;
      this.state = initial();
      this.emit();
    });
  }
  subscribe = (f: () => void) => {
    this.listeners.add(f);
    return () => {
      this.listeners.delete(f);
    };
  };
  snapshot = () => this.state;
  private emit() {
    this.listeners.forEach(f => f());
  }
  private update(p: Partial<State>) {
    this.state = {
      ...this.state,
      ...p
    };
    this.emit();
  }
  dispose() {
    this.off();
    this.epoch++;
    this.state = initial();
    this.listeners.clear();
  }
  private current(e: number, o: string) {
    if (e !== this.epoch || this.client.current()?.profile.user_id !== o) throw new ApiError('UNAUTHENTICATED', 401);
  }
  private stored(owner: string): Pending | null {
    const raw = this.storage.get('rental-readiness-pending:' + owner);
    if (raw === null) return null;
    if (raw.length > 65536) fail();
    const p = pendingOf(JSON.parse(raw));
    if (p.owner !== owner || p.control_base !== this.client.base) fail();
    return p;
  }
  private async work(fn: (e: number, o: string) => Promise<void>) {
    const o = this.client.current()?.profile.user_id;
    if (!o || this.state.busy) return;
    const e = this.epoch;
    this.update({
      busy: true,
      error: '',
      notice: ''
    });
    try {
      this.update({
        pending: !!this.stored(o)
      });
      await fn(e, o);
    } catch (error) {
      if (e === this.epoch) this.update({
        error: errorText(error)
      });
    } finally {
      if (e === this.epoch) {
        let pending = true;
        try {
          pending = !!this.stored(o);
        } catch {}
        this.update({
          busy: false,
          pending
        });
      }
    }
  }
  async load(session: string, more = false) {
    if (!id(session) || this.state.busy) return;
    if (session !== this.state.session) {
      this.epoch++;
      this.state = {
        ...initial(),
        session
      };
      this.emit();
    }
    await this.work(async (e, o) => {
      const page = await this.client.request('GET', '/rental-sessions/' + session + '/readiness/observations' + (more && this.state.next ? '?cursor=' + this.state.next : ''), pageOf);
      this.current(e, o);
      if (page.items.some(v => v.session_id !== session)) fail();
      const items = more ? [...this.state.items, ...page.items] : page.items;
      this.update({
        items: items.filter((v, i) => items.findIndex(x => x.observation_id === v.observation_id) === i),
        next: page.next_cursor,
        selected: null,
        challenge: null
      });
      const sources = await this.client.request('GET', '/rental-sessions/' + session + '/readiness/sources', sourcePageOf);
      this.current(e, o);
      if (sources.session_id !== session) fail();
      this.update({
        sources: sources.items
      });
      if (this.client.current()?.profile.roles.some(role => role === 'BUYER' || role === 'SELLER')) {
        const v = await this.client.request('GET', '/rental-sessions/' + session, rentalSessionOf);
        this.current(e, o);
        if (v.session_id !== session) fail();
        this.update({
          view: v
        });
      }
    });
  }
  async open(idValue: string) {
    if (!id(idValue)) return;
    await this.work(async (e, o) => {
      const v = await this.client.request('GET', '/rental-sessions/' + this.state.session + '/readiness/observations/' + idValue, readyViewOf);
      this.current(e, o);
      if (v.observation_id !== idValue || v.session_id !== this.state.session) fail();
      this.update({
        selected: v
      });
    });
  }
  private async command(e: number, o: string, path: string, body: Record<string, unknown>, session = this.state.session) {
    const candidate = pendingOf({
      profile: 'P11_RENTAL_READINESS_COMMAND_1',
      owner: o,
      control_base: this.client.base,
      session,
      path,
      key: 'cmd_validation',
      body: JSON.parse(JSON.stringify(body))
    });
    let p = this.stored(o);
    if (p && (p.path !== path || !same(p.body, candidate.body) || p.session !== candidate.session)) throw new Error('请先恢复原准备操作，不能改用新的参数。');
    if (!p) {
      const key = await newKey(this.random);
      this.current(e, o);
      p = {
        ...candidate,
        key
      };
      const raw = JSON.stringify(p);
      if (raw.length > 65536) fail();
      this.storage.set('rental-readiness-pending:' + o, raw);
    }
    const original = p;
    try {
      if (path.endsWith('/readiness/challenges')) {
        const c = await this.client.request('POST', path, readyChallengeOf, p.body, p.key);
        this.current(e, o);
        if (c.scope.original.session_id !== p.session || c.scope.actor_id !== p.body.actor_id || c.session_version !== p.body.expected_version || c.source_digest !== p.body.source_digest) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (p.session === this.state.session) this.update({
          challenge: c
        });
      } else if (path.includes('/rental-readiness-sources/')) {
        const v = await this.client.request('POST', path, revokeOf, p.body, p.key);
        this.current(e, o);
        if (v.source_digest !== path.split('/')[3]) throw new ApiError('INVALID_RESPONSE', 200, true);
      } else if (path.endsWith('/ready') || path.endsWith('/stop')) {
        const v = await this.client.request('POST', path, rentalSessionOf, p.body, p.key);
        this.current(e, o);
        if (v.session_id !== p.session || v.version !== Number(p.body.expected_version) + 1 || (path.endsWith('/ready') ? v.state !== 'ACTIVE' : !['STOPPING', 'QUARANTINED'].includes(v.state))) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (p.session === this.state.session) this.update({
          view: v
        });
      } else {
        const v = await this.client.request('POST', path, readyViewOf, p.body, p.key);
        this.current(e, o);
        if (path.endsWith('/readiness/observations')) {
          const b = readyBundleOf(p.body);
          if (!same(v.bundle, b) || v.observation_id !== b.observation.observation_id) throw new ApiError('INVALID_RESPONSE', 200, true);
        } else if (v.observation_id !== path.split('/')[3] || v.state !== p.body.decision || v.bundle_digest !== p.body.bundle_digest || v.version !== Number(p.body.expected_version) + 1) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (v.session_id === this.state.session) this.update({
          selected: v,
          items: this.state.items.map(x => x.observation_id === v.observation_id ? v : x)
        });
      }
      if (this.storage.get('rental-readiness-pending:' + o) === JSON.stringify(original)) this.storage.remove('rental-readiness-pending:' + o);
      this.update({
        notice: '原准备操作已收件，请刷新核对当前状态。观察与审核本身不计费。'
      });
    } catch (error) {
      if (e === this.epoch && error instanceof ApiError && error.status >= 400 && error.status < 500 && !error.uncertain && ![401, 403, 429].includes(error.status)) {
        if (this.storage.get('rental-readiness-pending:' + o) === JSON.stringify(original)) this.storage.remove('rental-readiness-pending:' + o);
      }
      throw error;
    }
  }
  async challenge(source: string, actor: string, version: number, confirmed: boolean) {
    if (!confirmed) return;
    await this.work((e, o) => this.command(e, o, '/rental-sessions/' + this.state.session + '/readiness/challenges', {
      expected_version: version,
      actor_id: actor,
      source_digest: source
    }));
  }
  async submit(text: string, confirmed: boolean) {
    if (!confirmed) return;
    await this.work(async (e, o) => {
      if (text.length > 24576) fail();
      const b = readyBundleOf(JSON.parse(text));
      if (b.challenge.scope.original.session_id !== this.state.session || b.observation.observer_id !== o) fail();
      await this.command(e, o, '/rental-sessions/' + this.state.session + '/readiness/observations', b as unknown as Record<string, unknown>);
    });
  }
  async review(approve: boolean, confirmed: boolean) {
    const v = this.state.selected;
    if (!v || !confirmed || v.state !== 'PENDING') return;
    await this.work(async (e, o) => {
      const x = v.bundle.challenge.scope.original;
      if ([v.source.observer_id, v.source.provisioned_by, x.buyer_id, x.seller_id].includes(o) || approve && (!v.source_current || at(v.valid_until) <= Date.now() * 1000)) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/admin/rental-readiness-observations/' + v.observation_id + '/review', {
        expected_version: 1,
        bundle_digest: v.bundle_digest,
        decision: approve ? 'APPROVED' : 'REJECTED',
        reason_code: approve ? 'ORIGINAL_PREPARATION_PROBE_REVIEWED' : 'INSUFFICIENT_PROBE',
        probe_reviewed: approve
      });
    });
  }
  async revoke(confirmed: boolean) {
    const v = this.state.selected;
    if (!v || !confirmed || !['APPROVED', 'REJECTED'].includes(v.state)) return;
    await this.work((e, o) => this.command(e, o, '/admin/rental-readiness-observations/' + v.observation_id + '/revoke', {
      expected_version: 2,
      bundle_digest: v.bundle_digest,
      decision: 'REVOKED',
      reason_code: 'PROBE_WITHDRAWN',
      probe_reviewed: false
    }));
  }
  async revokeSource(digest: string, confirmed: boolean) {
    if (!confirmed || !this.state.sources.some(x => x.source_digest === digest)) return;
    await this.work((e, o) => this.command(e, o, '/admin/rental-readiness-sources/' + digest + '/revoke', {
      reason_code: 'READINESS_SOURCE_WITHDRAWN'
    }));
  }
  async confirmBuyer(idValue: string, confirmed: boolean) {
    const r = this.state.view,
      v = this.state.items.find(x => x.observation_id === idValue);
    if (!r || !v || !confirmed || r.state !== 'READY_WAIT_BUYER') return;
    await this.work(async (e, o) => {
      if (v.actor_id !== o || v.evidence_type !== 'RENTAL_BUYER_READY' || v.state !== 'APPROVED' || !v.source_current || v.bundle.challenge.session_version !== r.version || v.bundle.challenge.scope.original.order_id !== r.order_id || at(v.valid_until) <= Date.now() * 1000) fail();
      await this.command(e, o, '/rental-sessions/' + r.session_id + '/ready', {
        expected_version: r.version,
        environment_revision: r.environment_revision,
        connection_evidence_ref: v.connection_evidence_ref,
        readiness_evidence_ref: v.readiness_evidence_ref,
        confirmed_budget_fen: r.confirmed_budget_fen
      });
    });
  }
  async stop(confirmed: boolean) {
    const r = this.state.view;
    if (!r || !confirmed || !['RESERVED', 'PREPARING', 'READY_WAIT_BUYER', 'ACTIVE', 'FAULTED'].includes(r.state)) return;
    await this.work((e, o) => this.command(e, o, '/rental-sessions/' + r.session_id + '/stop', {
      expected_version: r.version,
      reason_code: 'BUYER_REQUESTED_STOP'
    }));
  }
  async recover() {
    await this.work(async (e, o) => {
      const p = this.stored(o);
      if (p) {
        if (this.state.session !== p.session) this.update({
          ...initial(),
          session: p.session,
          busy: true,
          pending: true
        });
        await this.command(e, o, p.path, p.body, p.session);
      }
    });
  }
}
