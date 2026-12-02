import { sha256 } from '@noble/hashes/sha256';
import { object } from './contracts';
import { ControlClient, ApiError, errorText } from './client';
import { newKey, type Storage, type SecureBytes } from './auth';

// Manual observation signatures are verified by the configured server. These
// client checks bind safe metadata/hashes; they do not claim a hardware proof.
export const inspectionStates = {
  PENDING: '待独立审核',
  APPROVED: '人工记录已审核',
  REJECTED: '检查记录未获批准',
  REVOKED: '检查记录已撤销'
} as const;
export interface CleanupScope {
  session_id: string;
  order_id: string;
  buyer_id: string;
  seller_id: string;
  device_id: string;
  resource_id: string;
  resource_lock_generation: string;
  environment_revision: string;
  kernel_environment_digest: string;
  execution_manifest_hash: string;
}
export interface InspectionScope {
  original: CleanupScope;
  report_id: string;
  report_digest: string;
  cleanup_manifest_hash: string;
  reported_at: string;
}
export interface InspectionSource {
  profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1';
  source_id: string;
  key_id: string;
  observer_id: string;
  provisioned_by: string;
  provisioning_digest: string;
  public_key: string;
  resource_id: string;
  kernel_environment_digest: string;
  method: 'MANUAL_PHYSICAL_INSPECTION_1';
  valid_from: string;
  valid_until: string;
}
export interface InspectionCheck {
  check_code: string;
  outcome: 'CONFIRMED_CLEAR' | 'UNRESOLVED';
  witness_sha256: string[];
}
export interface InspectionArtifact {
  profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1';
  method: 'MANUAL_PHYSICAL_INSPECTION_1';
  scope: InspectionScope;
  observer_id: string;
  observed_at: string;
  checks: InspectionCheck[];
}
export interface InspectionWitness {
  profile_id: 'P11_RENTAL_MANUAL_CHECK_WITNESS_1';
  scope: InspectionScope;
  observer_id: string;
  observed_at: string;
  check_code: string;
  outcome: InspectionCheck['outcome'];
  physical_record_ref: string;
}
export interface InspectionStatement {
  profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_ED25519_1';
  inspection_id: string;
  source_id: string;
  key_id: string;
  source_digest: string;
  observer_id: string;
  evidence_type: 'RENTAL_WORK_STOPPED' | 'RENTAL_RESIDUALS_CLEARED';
  method: 'MANUAL_PHYSICAL_INSPECTION_1';
  scope: InspectionScope;
  observed_at: string;
  valid_until: string;
  artifact_sha256: string;
  signature: string;
}
export interface InspectionBundle {
  statement: InspectionStatement;
  artifact_utf8: string;
  witnesses_utf8: string[];
}
export interface InspectionView {
  profile_id: 'P11_RENTAL_CLEANUP_INSPECTION_VIEW_1';
  inspection_id: string;
  session_id: string;
  report_id: string;
  evidence_id: string;
  version: number;
  state: keyof typeof inspectionStates;
  bundle_digest: string;
  statement: InspectionStatement;
  artifact: InspectionArtifact;
  witnesses: InspectionWitness[];
  source: InspectionSource;
  source_current: boolean;
  submitted_by: string;
  reviewed_by?: string;
  updated_at: string;
  physical_released: false;
  budget_released: false;
}
export interface CleanupReceipt {
  profile_id: 'P11_RENTAL_CLEANUP_REPORT_1';
  report_id: string;
  scope: CleanupScope;
  session: {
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
  };
  verification_state: 'PENDING' | 'CONFIRMED' | 'REJECTED';
  cleanup_manifest_hash: string;
  report_digest: string;
  reported_at: string;
  decision_id?: string;
  physical_released: boolean;
  budget_released: false;
}
export interface InspectionSourceView {
  source: InspectionSource;
  source_digest: string;
  current: boolean;
}
interface Page {
  items: InspectionView[];
  next_cursor: string | null;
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
const n = (x: unknown, min = 1, max = 2147483647): x is number => typeof x === 'number' && Number.isSafeInteger(x) && x >= min && x <= max;
const time = (x: unknown): x is string => {
  if (typeof x !== 'string' || !/^(?:20\d{2}|2100)-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?Z$/.test(x)) return false;
  const fraction = /\.(\d+)Z$/.exec(x)?.[1];
  if (fraction?.endsWith('0')) return false;
  const at = new Date(x);
  return Number.isFinite(at.getTime()) && at.toISOString().slice(0, 19) === x.slice(0, 19);
};
const one = (x: unknown, v: readonly string[]): x is string => typeof x === 'string' && v.includes(x);
const exact = (v: Record<string, unknown>, required: string[], optional: string[] = []) => {
  if (required.some(k => !(k in v)) || Object.keys(v).some(k => !required.includes(k) && !optional.includes(k))) fail();
};
const list = (v: unknown, max: number, min = 0): unknown[] => {
  if (!Array.isArray(v) || v.length < min || v.length > max) fail();
  return v as unknown[];
};
const same = (a: unknown, b: unknown) => canonical(a) === canonical(b);
const canonical = (x: unknown): string => JSON.stringify(x, (_k, v) => v && typeof v === 'object' && !Array.isArray(v) ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)) : v);
const digest = (text: string): string => {
  if (!/^[\x00-\x7f]*$/.test(text)) fail();
  const bytes = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++) bytes[i] = text.charCodeAt(i);
  return Array.from(sha256(bytes), b => b.toString(16).padStart(2, '0')).join('');
};
function scopeOf(x: unknown): CleanupScope {
  const v = object(x);
  const ids = ['session_id', 'order_id', 'buyer_id', 'seller_id', 'device_id', 'resource_id', 'environment_revision'];
  exact(v, [...ids, 'resource_lock_generation', 'kernel_environment_digest', 'execution_manifest_hash']);
  if (ids.some(k => !id(v[k])) || v.buyer_id === v.seller_id || typeof v.resource_lock_generation !== 'string' || !/^[1-9]\d{0,18}$/.test(v.resource_lock_generation) || v.resource_lock_generation.length === 19 && v.resource_lock_generation > '9223372036854775807' || !hash(v.kernel_environment_digest) || !hash(v.execution_manifest_hash)) fail();
  return v as unknown as CleanupScope;
}
function inspectionScopeOf(x: unknown): InspectionScope {
  const v = object(x);
  exact(v, ['original', 'report_id', 'report_digest', 'cleanup_manifest_hash', 'reported_at']);
  const original = scopeOf(v.original);
  if (!id(v.report_id) || !hash(v.report_digest) || !hash(v.cleanup_manifest_hash) || !time(v.reported_at)) fail();
  return {
    ...v,
    original
  } as unknown as InspectionScope;
}
export function inspectionSourceOf(x: unknown): InspectionSource {
  const v = object(x);
  exact(v, ['profile_id', 'source_id', 'key_id', 'observer_id', 'provisioned_by', 'provisioning_digest', 'public_key', 'resource_id', 'kernel_environment_digest', 'method', 'valid_from', 'valid_until']);
  if (v.profile_id !== 'P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1' || v.method !== 'MANUAL_PHYSICAL_INSPECTION_1' || ['source_id', 'key_id', 'observer_id', 'provisioned_by', 'resource_id'].some(k => !id(v[k])) || v.observer_id === v.provisioned_by || !hash(v.provisioning_digest) || !hash(v.kernel_environment_digest) || typeof v.public_key !== 'string' || !/^[A-Za-z0-9_-]{43}$/.test(v.public_key) || !time(v.valid_from) || !time(v.valid_until) || Date.parse(v.valid_until) <= Date.parse(v.valid_from) || Date.parse(v.valid_until) - Date.parse(v.valid_from) > 366 * 86400000) fail();
  return v as unknown as InspectionSource;
}
function sourceWire(v: InspectionSource) {
  return JSON.stringify({
    profile_id: v.profile_id,
    source_id: v.source_id,
    key_id: v.key_id,
    observer_id: v.observer_id,
    provisioned_by: v.provisioned_by,
    provisioning_digest: v.provisioning_digest,
    public_key: v.public_key,
    resource_id: v.resource_id,
    kernel_environment_digest: v.kernel_environment_digest,
    method: v.method,
    valid_from: v.valid_from,
    valid_until: v.valid_until
  });
}
function originalWire(s: CleanupScope) {
  return {
    session_id: s.session_id,
    order_id: s.order_id,
    buyer_id: s.buyer_id,
    seller_id: s.seller_id,
    device_id: s.device_id,
    resource_id: s.resource_id,
    resource_lock_generation: s.resource_lock_generation,
    environment_revision: s.environment_revision,
    kernel_environment_digest: s.kernel_environment_digest,
    execution_manifest_hash: s.execution_manifest_hash
  };
}
function scopeWire(s: InspectionScope) {
  return {
    original: originalWire(s.original),
    report_id: s.report_id,
    report_digest: s.report_digest,
    cleanup_manifest_hash: s.cleanup_manifest_hash,
    reported_at: s.reported_at
  };
}
function statementOf(x: unknown): InspectionStatement {
  const v = object(x);
  exact(v, ['profile_id', 'inspection_id', 'source_id', 'key_id', 'source_digest', 'observer_id', 'evidence_type', 'method', 'scope', 'observed_at', 'valid_until', 'artifact_sha256', 'signature']);
  const scope = inspectionScopeOf(v.scope);
  if (v.profile_id !== 'P11_RENTAL_CLEANUP_INSPECTION_ED25519_1' || v.method !== 'MANUAL_PHYSICAL_INSPECTION_1' || ['inspection_id', 'source_id', 'key_id', 'observer_id'].some(k => !id(v[k])) || !one(v.evidence_type, ['RENTAL_WORK_STOPPED', 'RENTAL_RESIDUALS_CLEARED']) || !hash(v.source_digest) || !hash(v.artifact_sha256) || !time(v.observed_at) || !time(v.valid_until) || Date.parse(v.observed_at) < Date.parse(scope.reported_at) || Date.parse(v.valid_until) <= Date.parse(v.observed_at) || Date.parse(v.valid_until) - Date.parse(v.observed_at) > 3600000 || typeof v.signature !== 'string' || !/^[A-Za-z0-9_-]{86}$/.test(v.signature)) fail();
  return {
    ...v,
    scope
  } as unknown as InspectionStatement;
}
function required(kind: InspectionStatement['evidence_type']) {
  return kind === 'RENTAL_WORK_STOPPED' ? ['ORIGINAL_REQUESTS_JOINED', 'FUTURE_STARTS_REVOKED'] : ['ORIGINAL_WORKSPACE_CLEARED', 'ORIGINAL_CONTENT_KEYS_HANDLED'];
}
function artifactOf(x: unknown, st: InspectionStatement): InspectionArtifact {
  const v = object(x);
  exact(v, ['profile_id', 'method', 'scope', 'observer_id', 'observed_at', 'checks']);
  const scope = inspectionScopeOf(v.scope),
    codes = required(st.evidence_type);
  if (v.profile_id !== 'P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1' || v.method !== st.method || !same(scope, st.scope) || v.observer_id !== st.observer_id || v.observed_at !== st.observed_at) fail();
  const checks = list(v.checks, 2, 2).map((x, i) => {
    const c = object(x);
    exact(c, ['check_code', 'outcome', 'witness_sha256']);
    const hs = list(c.witness_sha256, 8, 1);
    if (c.check_code !== codes[i] || !one(c.outcome, ['CONFIRMED_CLEAR', 'UNRESOLVED']) || hs.some((h, j) => !hash(h) || j > 0 && String(hs[j - 1]) >= String(h))) fail();
    return c as unknown as InspectionCheck;
  });
  return {
    ...v,
    scope,
    checks
  } as unknown as InspectionArtifact;
}
function artifactWire(a: InspectionArtifact) {
  return JSON.stringify({
    profile_id: a.profile_id,
    method: a.method,
    scope: scopeWire(a.scope),
    observer_id: a.observer_id,
    observed_at: a.observed_at,
    checks: a.checks.map(c => ({
      check_code: c.check_code,
      outcome: c.outcome,
      witness_sha256: c.witness_sha256
    }))
  });
}
function witnessOf(x: unknown, artifact: InspectionArtifact): InspectionWitness {
  const v = object(x);
  exact(v, ['profile_id', 'scope', 'observer_id', 'observed_at', 'check_code', 'outcome', 'physical_record_ref']);
  const scope = inspectionScopeOf(v.scope);
  if (v.profile_id !== 'P11_RENTAL_MANUAL_CHECK_WITNESS_1' || !same(scope, artifact.scope) || v.observer_id !== artifact.observer_id || v.observed_at !== artifact.observed_at || !artifact.checks.some(c => c.check_code === v.check_code && c.outcome === v.outcome) || !id(v.physical_record_ref)) fail();
  return {
    ...v,
    scope
  } as unknown as InspectionWitness;
}
function witnessWire(w: InspectionWitness) {
  return JSON.stringify({
    profile_id: w.profile_id,
    scope: scopeWire(w.scope),
    observer_id: w.observer_id,
    observed_at: w.observed_at,
    check_code: w.check_code,
    outcome: w.outcome,
    physical_record_ref: w.physical_record_ref
  });
}
function statementWire(st: InspectionStatement) {
  return {
    profile_id: st.profile_id,
    inspection_id: st.inspection_id,
    source_id: st.source_id,
    key_id: st.key_id,
    source_digest: st.source_digest,
    observer_id: st.observer_id,
    evidence_type: st.evidence_type,
    method: st.method,
    scope: scopeWire(st.scope),
    observed_at: st.observed_at,
    valid_until: st.valid_until,
    artifact_sha256: st.artifact_sha256,
    signature: st.signature
  };
}
export function inspectionBundleOf(x: unknown): InspectionBundle {
  const v = object(x);
  exact(v, ['statement', 'artifact_utf8', 'witnesses_utf8']);
  const statement = statementOf(v.statement);
  if (typeof v.artifact_utf8 !== 'string' || v.artifact_utf8.length > 8192) fail();
  const artifact = artifactOf(JSON.parse(v.artifact_utf8), statement);
  if (artifactWire(artifact) !== v.artifact_utf8 || digest(v.artifact_utf8) !== statement.artifact_sha256) fail();
  const needed = new Map(artifact.checks.flatMap(c => c.witness_sha256.map(h => [h, c.check_code] as const)));
  let previous = '';
  const witnesses = list(v.witnesses_utf8, 8, 2).map(x => {
    if (typeof x !== 'string' || x.length > 4096) fail();
    const text = x as string,
      w = witnessOf(JSON.parse(text), artifact),
      h = digest(text);
    if (witnessWire(w) !== text || h <= previous || needed.get(h) !== w.check_code) fail();
    previous = h;
    needed.delete(h);
    return text;
  });
  if (needed.size) fail();
  const b = {
    statement,
    artifact_utf8: v.artifact_utf8 as string,
    witnesses_utf8: witnesses
  };
  if (bundleWire(b).length > 32768) fail();
  return b;
}
function bundleWire(b: InspectionBundle) {
  return JSON.stringify({
    statement: statementWire(b.statement),
    artifact_utf8: b.artifact_utf8,
    witnesses_utf8: b.witnesses_utf8
  });
}
export function inspectionViewOf(x: unknown): InspectionView {
  const v = object(x);
  exact(v, ['profile_id', 'inspection_id', 'session_id', 'report_id', 'evidence_id', 'version', 'state', 'bundle_digest', 'statement', 'artifact', 'witnesses', 'source', 'source_current', 'submitted_by', 'updated_at', 'physical_released', 'budget_released'], ['reviewed_by']);
  const st = statementOf(v.statement),
    source = inspectionSourceOf(v.source),
    artifact = artifactOf(v.artifact, st);
  const witnesses = list(v.witnesses, 8, 2).map(w => witnessOf(w, artifact));
  const bundle = inspectionBundleOf({
    statement: st,
    artifact_utf8: artifactWire(artifact),
    witnesses_utf8: witnesses.map(witnessWire)
  });
  if (v.profile_id !== 'P11_RENTAL_CLEANUP_INSPECTION_VIEW_1' || v.inspection_id !== st.inspection_id || v.session_id !== st.scope.original.session_id || v.report_id !== st.scope.report_id || !id(v.evidence_id) || !n(v.version) || !one(v.state, Object.keys(inspectionStates)) || v.bundle_digest !== digest(bundleWire(bundle)) || st.source_digest !== digest(sourceWire(source)) || st.source_id !== source.source_id || st.key_id !== source.key_id || st.observer_id !== source.observer_id || v.submitted_by !== st.observer_id || v.physical_released !== false || v.budget_released !== false || typeof v.source_current !== 'boolean' || !time(v.updated_at) || Date.parse(v.updated_at) < Date.parse(st.observed_at)) fail();
  const o = st.scope.original;
  if ([source.observer_id, source.provisioned_by].some(p => p === o.buyer_id || p === o.seller_id) || source.resource_id !== o.resource_id || source.kernel_environment_digest !== o.kernel_environment_digest || Date.parse(st.observed_at) < Date.parse(source.valid_from) || Date.parse(st.valid_until) > Date.parse(source.valid_until)) fail();
  if (v.state === 'PENDING' ? v.version !== 1 || v.reviewed_by !== undefined : v.version !== (v.state === 'REVOKED' ? 3 : 2) || !id(v.reviewed_by) || [source.observer_id, source.provisioned_by, o.buyer_id, o.seller_id].includes(v.reviewed_by as string)) fail();
  if (v.state === 'APPROVED' && artifact.checks.some(c => c.outcome !== 'CONFIRMED_CLEAR')) fail();
  return {
    ...v,
    statement: st,
    artifact,
    witnesses,
    source
  } as unknown as InspectionView;
}
export function cleanupReceiptOf(x: unknown): CleanupReceipt {
  const v = object(x);
  exact(v, ['profile_id', 'report_id', 'scope', 'session', 'verification_state', 'cleanup_manifest_hash', 'report_digest', 'reported_at', 'physical_released', 'budget_released'], ['decision_id']);
  const scope = scopeOf(v.scope),
    s = object(v.session);
  exact(s, ['session_id', 'order_id', 'seller_id', 'device_id', 'version', 'state', 'environment_revision', 'confirmed_budget_fen', 'cleanup_state'], ['started_at', 'hard_deadline_at']);
  if (v.profile_id !== 'P11_RENTAL_CLEANUP_REPORT_1' || !id(v.report_id) || !hash(v.cleanup_manifest_hash) || !hash(v.report_digest) || !time(v.reported_at) || typeof v.physical_released !== 'boolean' || v.budget_released !== false || !n(s.version) || !n(s.confirmed_budget_fen, 1, 9007199254740991) || ['session_id', 'order_id', 'seller_id', 'device_id', 'environment_revision'].some(k => s[k] !== scope[k as keyof CleanupScope]) || ['started_at', 'hard_deadline_at'].some(k => s[k] !== undefined && !time(s[k]))) fail();
  if (v.verification_state === 'PENDING') {
    if (s.state !== 'CLEANING' || s.cleanup_state !== 'PENDING' || v.physical_released || v.decision_id !== undefined) fail();
  } else if (v.verification_state === 'CONFIRMED') {
    if (s.state !== 'CLOSED' || s.cleanup_state !== 'ACKED' || !v.physical_released || !id(v.decision_id)) fail();
  } else if (v.verification_state === 'REJECTED') {
    if (s.state !== 'QUARANTINED' || s.cleanup_state !== 'FAILED' || v.physical_released || !id(v.decision_id)) fail();
  } else fail();
  return {
    ...v,
    scope,
    session: s
  } as unknown as CleanupReceipt;
}
function pageOf(x: unknown): Page {
  const v = object(x);
  exact(v, ['items', 'next_cursor']);
  if (v.next_cursor !== null && !id(v.next_cursor)) fail();
  const items = list(v.items, 20).map(inspectionViewOf);
  if (new Set(items.map(i => i.inspection_id)).size !== items.length) fail();
  return {
    items,
    next_cursor: v.next_cursor as string | null
  };
}
function sourcesOf(x: unknown): {
  session_id: string;
  items: InspectionSourceView[];
} {
  const v = object(x);
  exact(v, ['session_id', 'items']);
  if (!id(v.session_id)) fail();
  const items = list(v.items, 64).map(x => {
    const r = object(x);
    exact(r, ['source', 'source_digest', 'current']);
    const source = inspectionSourceOf(r.source);
    if (r.source_digest !== digest(sourceWire(source)) || typeof r.current !== 'boolean') fail();
    return {
      source,
      source_digest: r.source_digest as string,
      current: r.current as boolean
    };
  });
  return {
    session_id: v.session_id as string,
    items
  };
}
function revocationOf(x: unknown): Revocation {
  const v = object(x);
  exact(v, ['revocation_id', 'source_digest', 'revoked', 'created_at']);
  if (!id(v.revocation_id) || !hash(v.source_digest) || v.revoked !== true || !time(v.created_at)) fail();
  return v as unknown as Revocation;
}
interface Pending {
  profile: 'P11_RENTAL_INSPECTION_COMMAND_1';
  owner: string;
  control_base: string;
  path: string;
  key: string;
  body: Record<string, unknown>;
}
function pendingOf(x: unknown): Pending {
  const p = object(x);
  exact(p, ['profile', 'owner', 'control_base', 'path', 'key', 'body']);
  if (p.profile !== 'P11_RENTAL_INSPECTION_COMMAND_1' || !id(p.owner) || typeof p.control_base !== 'string' || typeof p.path !== 'string' || typeof p.key !== 'string' || !/^cmd_[A-Za-z0-9_-]{1,120}$/.test(p.key)) fail();
  const b = object(p.body),
    path = p.path as string;
  if (/^\/rental-sessions\/[A-Za-z][A-Za-z0-9_-]{2,127}\/cleanup\/inspections$/.test(path)) {
    const bundle = inspectionBundleOf(b);
    if (bundle.statement.scope.original.session_id !== path.split('/')[2]) fail();
  } else if (/^\/admin\/rental-cleanup-inspections\/[A-Za-z][A-Za-z0-9_-]{2,127}\/(review|revoke)$/.test(path)) {
    exact(b, ['expected_version', 'bundle_digest', 'decision', 'reason_code', 'witnesses_reviewed']);
    if (!n(b.expected_version, 1, 2147483646) || !hash(b.bundle_digest) || typeof b.witnesses_reviewed !== 'boolean') fail();
    if (path.endsWith('/review') ? b.decision === 'APPROVED' ? b.reason_code !== 'INDEPENDENT_PHYSICAL_CHECK_CONFIRMED' || b.witnesses_reviewed !== true : b.decision !== 'REJECTED' || !one(b.reason_code, ['INSUFFICIENT_WITNESSES', 'SCOPE_MISMATCH', 'SOURCE_UNAVAILABLE']) || b.witnesses_reviewed !== false : b.decision !== 'REVOKED' || !one(b.reason_code, ['EVIDENCE_WITHDRAWN', 'WITNESS_INTEGRITY_UNRESOLVED']) || b.witnesses_reviewed !== false) fail();
  } else if (/^\/admin\/rental-cleanup-inspection-sources\/[a-f0-9]{64}\/revoke$/.test(path)) {
    exact(b, ['reason_code']);
    if (!one(b.reason_code, ['SOURCE_KEY_COMPROMISED', 'INSPECTION_SOURCE_WITHDRAWN'])) fail();
  } else if (/^\/rental-sessions\/[A-Za-z][A-Za-z0-9_-]{2,127}\/cleanup\/confirm$/.test(path)) {
    exact(b, ['expected_version', 'report_id', 'decision', 'reason_code', 'stopped_evidence_ref', 'residual_evidence_ref']);
    if (!n(b.expected_version, 2, 2147483646) || !id(b.report_id) || !id(b.stopped_evidence_ref) || !id(b.residual_evidence_ref) || b.stopped_evidence_ref === b.residual_evidence_ref || b.decision !== 'CONFIRMED' || b.reason_code !== 'ORIGINAL_CLEANUP_CORROBORATED') fail();
  } else fail();
  return p as unknown as Pending;
}
interface State {
  session: string;
  receipt: CleanupReceipt | null;
  items: InspectionView[];
  next: string | null;
  sources: InspectionSourceView[];
  selected: InspectionView | null;
  busy: boolean;
  pending: boolean;
  notice: string;
  error: string;
}
const initial = (): State => ({
  session: '',
  receipt: null,
  items: [],
  next: null,
  sources: [],
  selected: null,
  busy: false,
  pending: false,
  notice: '',
  error: ''
});
export class RentalInspectionFlow {
  private state = initial();
  private epoch = 0;
  private listeners = new Set<() => void>();
  private unsubscribe: () => void;
  constructor(private client: ControlClient, private storage: Storage, private random: SecureBytes) {
    this.unsubscribe = client.onSessionChange(() => {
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
    this.unsubscribe();
    this.epoch++;
    this.listeners.clear();
    this.state = initial();
  }
  private current(e: number, owner: string) {
    if (e !== this.epoch || this.client.current()?.profile.user_id !== owner) throw new ApiError('UNAUTHENTICATED', 401);
  }
  private pending(owner: string): Pending | null {
    const raw = this.storage.get('rental-inspection-pending:' + owner);
    if (raw === null) return null;
    if (raw.length > 65536) throw new ApiError('INVALID_REQUEST');
    const p = pendingOf(JSON.parse(raw));
    if (p.owner !== owner || p.control_base !== this.client.base) throw new ApiError('INVALID_REQUEST');
    return p;
  }
  private async work(action: (e: number, owner: string) => Promise<void>) {
    const owner = this.client.current()?.profile.user_id;
    if (!owner || this.state.busy) return;
    const e = this.epoch;
    this.update({
      busy: true,
      error: '',
      notice: ''
    });
    try {
      this.update({
        pending: !!this.pending(owner)
      });
      await action(e, owner);
    } catch (error) {
      if (e === this.epoch) this.update({
        error: errorText(error)
      });
    } finally {
      if (e === this.epoch) {
        let pending = true;
        try {
          pending = !!this.pending(owner);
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
    await this.work(async (e, owner) => {
      const receipt = await this.client.request('GET', '/rental-sessions/' + session + '/cleanup', cleanupReceiptOf);
      this.current(e, owner);
      if (receipt.scope.session_id !== session || [receipt.scope.buyer_id, receipt.scope.seller_id].includes(owner)) throw new ApiError('INVALID_RESPONSE');
      this.update({
        receipt
      });
      const source = await this.client.request('GET', '/rental-sessions/' + session + '/cleanup/inspection-sources', sourcesOf);
      this.current(e, owner);
      if (source.session_id !== session) throw new ApiError('INVALID_RESPONSE');
      this.update({
        sources: source.items
      });
      const cursor = more ? this.state.next : null;
      if (more && !cursor) return;
      const page = await this.client.request('GET', '/rental-sessions/' + session + '/cleanup/inspections' + (cursor ? '?cursor=' + cursor : ''), pageOf);
      this.current(e, owner);
      if (page.items.some(v => v.session_id !== session)) throw new ApiError('INVALID_RESPONSE');
      const items = more ? [...this.state.items, ...page.items] : page.items;
      this.update({
        items: items.filter((v, i) => items.findIndex(a => a.inspection_id === v.inspection_id) === i),
        next: page.next_cursor
      });
    });
  }
  async open(idValue: string) {
    if (!id(idValue)) return;
    await this.work(async (e, owner) => {
      const v = await this.client.request('GET', '/admin/rental-cleanup-inspections/' + idValue, inspectionViewOf);
      this.current(e, owner);
      if (v.inspection_id !== idValue || v.session_id !== this.state.session) throw new ApiError('INVALID_RESPONSE');
      this.update({
        selected: v
      });
    });
  }
  private async command(e: number, owner: string, path: string, body: Record<string, unknown>) {
    const candidate = pendingOf({
      profile: 'P11_RENTAL_INSPECTION_COMMAND_1',
      owner,
      control_base: this.client.base,
      path,
      key: 'cmd_validation',
      body: JSON.parse(JSON.stringify(body))
    });
    let p = this.pending(owner);
    if (p && (p.path !== path || !same(p.body, candidate.body))) throw new Error('请先核对原检查操作，不能用新参数替换未知请求。');
    if (!p) {
      const key = await newKey(this.random);
      this.current(e, owner);
      p = {
        ...candidate,
        key
      };
      const raw = JSON.stringify(p);
      if (raw.length > 65536) throw new ApiError('INVALID_REQUEST');
      this.storage.set('rental-inspection-pending:' + owner, raw);
    }
    const remove = () => {
      if (this.storage.get('rental-inspection-pending:' + owner) === JSON.stringify(p)) this.storage.remove('rental-inspection-pending:' + owner);
    };
    try {
      if (p.path.includes('/rental-cleanup-inspection-sources/')) {
        const v = await this.client.request('POST', p.path, revocationOf, p.body, p.key);
        this.current(e, owner);
        if (v.source_digest !== p.path.split('/')[3]) throw new ApiError('INVALID_RESPONSE', 200, true);
      } else if (p.path.endsWith('/cleanup/confirm')) {
        const v = await this.client.request('POST', p.path, cleanupReceiptOf, p.body, p.key);
        this.current(e, owner);
        if (v.report_id !== p.body.report_id || v.scope.session_id !== p.path.split('/')[2] || v.verification_state !== 'CONFIRMED' || v.session.version !== Number(p.body.expected_version) + 1) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (v.scope.session_id === this.state.session) this.update({
          receipt: v
        });
      } else {
        const v = await this.client.request('POST', p.path, inspectionViewOf, p.body, p.key);
        this.current(e, owner);
        if (p.path.endsWith('/inspections')) {
          const b = inspectionBundleOf(p.body);
          if (v.inspection_id !== b.statement.inspection_id || !same(v.statement, b.statement) || v.submitted_by !== owner) throw new ApiError('INVALID_RESPONSE', 200, true);
        } else if (v.inspection_id !== p.path.split('/')[3] || v.state !== p.body.decision || v.bundle_digest !== p.body.bundle_digest || v.version !== Number(p.body.expected_version) + 1) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (v.session_id === this.state.session) this.update({
          selected: v,
          items: this.state.items.map(item => item.inspection_id === v.inspection_id ? v : item)
        });
      }
      remove();
      this.update({
        notice: '原检查操作已收件。请刷新核对当前证据；人工审核、物理槽释放与预算分别确认。'
      });
    } catch (error) {
      if (e === this.epoch && error instanceof ApiError && error.status >= 400 && error.status < 500 && !error.uncertain && ![401, 403, 429].includes(error.status)) remove();
      throw error;
    }
  }
  async submit(text: string, confirmed: boolean) {
    if (!confirmed) return;
    await this.work(async (e, owner) => {
      if (text.length > 32768) throw new ApiError('INVALID_REQUEST');
      const bundle = inspectionBundleOf(JSON.parse(text)),
        receipt = this.state.receipt;
      if (!receipt || receipt.verification_state !== 'PENDING' || bundle.statement.observer_id !== owner || !same(bundle.statement.scope.original, receipt.scope) || bundle.statement.scope.report_id !== receipt.report_id || bundle.statement.scope.report_digest !== receipt.report_digest || bundle.statement.scope.cleanup_manifest_hash !== receipt.cleanup_manifest_hash || bundle.statement.scope.reported_at !== receipt.reported_at) throw new ApiError('INVALID_REQUEST');
      await this.command(e, owner, '/rental-sessions/' + receipt.scope.session_id + '/cleanup/inspections', bundle as unknown as Record<string, unknown>);
    });
  }
  async review(approve: boolean, confirmed: boolean) {
    const v = this.state.selected;
    if (!v || !confirmed || v.state !== 'PENDING') return;
    await this.work(async (e, owner) => {
      if ([v.statement.observer_id, v.source.provisioned_by].includes(owner)) throw new ApiError('FORBIDDEN', 403);
      if (approve && (!v.source_current || v.artifact.checks.some(c => c.outcome !== 'CONFIRMED_CLEAR') || Date.parse(v.statement.valid_until) <= Date.now())) throw new ApiError('CONFLICT', 409);
      await this.command(e, owner, '/admin/rental-cleanup-inspections/' + v.inspection_id + '/review', {
        expected_version: v.version,
        bundle_digest: v.bundle_digest,
        decision: approve ? 'APPROVED' : 'REJECTED',
        reason_code: approve ? 'INDEPENDENT_PHYSICAL_CHECK_CONFIRMED' : 'INSUFFICIENT_WITNESSES',
        witnesses_reviewed: approve
      });
    });
  }
  async revoke(confirmed: boolean) {
    const v = this.state.selected;
    if (!v || !confirmed || !['APPROVED', 'REJECTED'].includes(v.state)) return;
    await this.work((e, o) => this.command(e, o, '/admin/rental-cleanup-inspections/' + v.inspection_id + '/revoke', {
      expected_version: v.version,
      bundle_digest: v.bundle_digest,
      decision: 'REVOKED',
      reason_code: 'EVIDENCE_WITHDRAWN',
      witnesses_reviewed: false
    }));
  }
  async revokeSource(source: InspectionSourceView, confirmed: boolean) {
    if (!confirmed || !this.state.sources.some(v => v.source_digest === source.source_digest)) return;
    await this.work((e, o) => this.command(e, o, '/admin/rental-cleanup-inspection-sources/' + source.source_digest + '/revoke', {
      reason_code: 'INSPECTION_SOURCE_WITHDRAWN'
    }));
  }
  async confirm(stopped: string, residual: string, confirmed: boolean) {
    const r = this.state.receipt;
    if (!r || !confirmed || r.verification_state !== 'PENDING') return;
    await this.work(async (e, o) => {
      const a = this.state.items.find(v => v.evidence_id === stopped),
        b = this.state.items.find(v => v.evidence_id === residual);
      if (!a || !b || a === b || a.report_id !== r.report_id || b.report_id !== r.report_id || a.statement.evidence_type !== 'RENTAL_WORK_STOPPED' || b.statement.evidence_type !== 'RENTAL_RESIDUALS_CLEARED' || [a, b].some(v => v.state !== 'APPROVED' || !v.source_current || Date.parse(v.statement.valid_until) <= Date.now())) throw new ApiError('INVALID_REQUEST');
      await this.command(e, o, '/rental-sessions/' + r.scope.session_id + '/cleanup/confirm', {
        expected_version: r.session.version,
        report_id: r.report_id,
        decision: 'CONFIRMED',
        reason_code: 'ORIGINAL_CLEANUP_CORROBORATED',
        stopped_evidence_ref: stopped,
        residual_evidence_ref: residual
      });
    });
  }
  async recover() {
    await this.work(async (e, o) => {
      const p = this.pending(o);
      if (p) await this.command(e, o, p.path, p.body);
    });
  }
}
