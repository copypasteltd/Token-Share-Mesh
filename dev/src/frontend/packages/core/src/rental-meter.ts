import { sha256 } from '@noble/hashes/sha256';
import { object } from './contracts';
import { ControlClient, ApiError, errorText } from './client';
import { newKey, type Storage, type SecureBytes } from './auth';

// Client DTO binding is not signature or physical truth verification. The
// independently configured platform verifier authenticates archived originals.
export type IntervalState = 'PENDING' | 'APPROVED' | 'REJECTED' | 'REVOKED';
export type MeasuredState = 'AVAILABLE' | 'FAULT' | 'UNKNOWN';
export interface MeterScope {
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
export interface MeterSource {
  profile_id: string;
  source_id: string;
  key_id: string;
  authority_id: string;
  reviewer_id: string;
  approval_evidence_ref: string;
  approval_evidence_sha256: string;
  public_key: string;
  device_public_key: string;
  resource_id: string;
  physical_digest: string;
  kernel_environment_digest: string;
  measurement_profile_id: string;
  valid_from: string;
  valid_until: string;
}
export interface MeterSegment {
  starts_at: string;
  ends_at: string;
  state: MeasuredState;
}
export interface IndependentSegment extends MeterSegment {
  owner_outcome: string;
  owner_record_ref: string;
  owner_record_sha256: string;
  endpoint_outcome: string;
  endpoint_record_ref: string;
  endpoint_record_sha256: string;
}
export interface IntervalStatement {
  profile_id: string;
  verification_id: string;
  source_sha256: string;
  scope: MeterScope;
  interval_id: string;
  report_sha256: string;
  independent_record_ref: string;
  independent_record_sha256: string;
  recorded_at: string;
  segments: MeterSegment[];
  signature: string;
}
export interface IndependentRecord {
  profile_id: string;
  independent_record_ref: string;
  authority_id: string;
  interval_id: string;
  report_sha256: string;
  recorded_at: string;
  segments: IndependentSegment[];
}
export interface IntervalBundle {
  statement: IntervalStatement;
  independent_record: IndependentRecord;
}
export interface IntervalView {
  profile_id: string;
  verification_id: string;
  session_id: string;
  interval_id: string;
  version: number;
  state: IntervalState;
  bundle_sha256: string;
  bundle: IntervalBundle;
  candidate: Record<string, unknown>;
  source: MeterSource;
  source_current: boolean;
  submitted_by: string;
  reviewed_by?: string;
  updated_at: string;
  buyer_accepted: false;
  budget_released: false;
}
export interface MeterApplication {
  profile_id: string;
  application_session_id: string;
  source: MeterSource;
  source_sha256: string;
  qualification_record_ref: string;
  qualification_record_sha256: string;
  version: number;
  state: 'PENDING' | 'APPROVED' | 'REJECTED';
  submitted_by: string;
  reviewed_by?: string;
  updated_at: string;
  source_current: boolean;
}
export interface MeterSourceItem {
  source: MeterSource;
  source_sha256: string;
  application?: MeterApplication;
  current: boolean;
}
export interface VerifiedItem {
  sequence: string;
  interval_id: string;
  starts_at: string;
  ends_at: string;
  verification_state: string;
  verification?: IntervalView;
  available_ns: number;
  fault_ns: number;
  unknown_ns: number;
}
export interface VerifiedPage {
  profile_id: string;
  session_id: string;
  resource_lock_generation: string;
  through_sequence: string;
  next_sequence: string | null;
  items: VerifiedItem[];
  page_available_ns: number;
  page_fault_ns: number;
  page_unknown_ns: number;
  observed_at: string;
  page_only: true;
  buyer_accepted: false;
  budget_released: false;
}
function fail(): never {
  throw new ApiError('INVALID_RESPONSE');
}
const id = (x: unknown): x is string => typeof x === 'string' && /^[A-Za-z][A-Za-z0-9_-]{2,127}$/.test(x);
const hash = (x: unknown): x is string => typeof x === 'string' && /^[a-f0-9]{64}$/.test(x);
const seq = (x: unknown, zero = false): x is string => typeof x === 'string' && /^(0|[1-9][0-9]{0,4})$/.test(x) && Number(x) <= 65536 && (zero || Number(x) > 0);
const counter = (x: unknown): x is string => typeof x === 'string' && /^[1-9][0-9]{0,18}$/.test(x) && (x.length < 19 || x <= '9223372036854775807');
const integer = (x: unknown, max = Number.MAX_SAFE_INTEGER): x is number => typeof x === 'number' && Number.isSafeInteger(x) && x >= 0 && x <= max;
const exact = (v: Record<string, unknown>, keys: string[], optional: string[] = []) => {
  if (keys.some(k => !(k in v)) || Object.keys(v).some(k => !keys.includes(k) && !optional.includes(k))) fail();
};
const list = (x: unknown, max: number): unknown[] => {
  if (!Array.isArray(x) || x.length > max) fail();
  return x;
};
export const meterTime = (x: unknown): x is string => {
  if (typeof x !== 'string' || !/^(?:20\d{2}|2100)-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{0,5}[1-9])?Z$/.test(x)) return false;
  const d = new Date(x);
  return Number.isFinite(d.getTime()) && d.toISOString().slice(0, 19) === x.slice(0, 19);
};
const at = (s: string) => Date.parse(s.slice(0, 19) + 'Z') * 1000 + Number((/\.(\d+)Z$/.exec(s)?.[1] || '').padEnd(6, '0'));
const wire = (v: Record<string, unknown>, keys: string[]) => Object.fromEntries(keys.map(k => [k, v[k]]));
const same = (a: unknown, b: unknown) => JSON.stringify(a, sort) === JSON.stringify(b, sort);
function sort(_k: string, x: unknown): unknown {
  return x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)) : x;
}
export function meterDigest(value: unknown): string {
  const text = JSON.stringify(value);
  if (!/^[\x00-\x7f]*$/.test(text)) fail();
  return Array.from(sha256(Uint8Array.from(text, c => c.charCodeAt(0))), v => v.toString(16).padStart(2, '0')).join('');
}
const scopeKeys = ['session_id', 'order_id', 'buyer_id', 'seller_id', 'device_id', 'resource_id', 'resource_lock_generation', 'environment_revision', 'kernel_environment_digest', 'execution_manifest_hash'];
function scopeOf(x: unknown): MeterScope {
  const v = object(x);
  exact(v, scopeKeys);
  if (scopeKeys.filter(k => !['resource_lock_generation', 'kernel_environment_digest', 'execution_manifest_hash'].includes(k)).some(k => !id(v[k])) || v.buyer_id === v.seller_id || !counter(v.resource_lock_generation) || !hash(v.kernel_environment_digest) || !hash(v.execution_manifest_hash)) fail();
  return wire(v, scopeKeys) as unknown as MeterScope;
}
const sourceKeys = ['profile_id', 'source_id', 'key_id', 'authority_id', 'reviewer_id', 'approval_evidence_ref', 'approval_evidence_sha256', 'public_key', 'device_public_key', 'resource_id', 'physical_digest', 'kernel_environment_digest', 'measurement_profile_id', 'valid_from', 'valid_until'];
export function meterSourceOf(x: unknown): MeterSource {
  const v = object(x);
  exact(v, sourceKeys);
  if (v.profile_id !== 'P11_RENTAL_INTERVAL_METER_SOURCE_1' || ['source_id', 'key_id', 'authority_id', 'reviewer_id', 'approval_evidence_ref', 'resource_id'].some(k => !id(v[k])) || ['approval_evidence_sha256', 'physical_digest', 'kernel_environment_digest'].some(k => !hash(v[k])) || ['public_key', 'device_public_key'].some(k => typeof v[k] !== 'string' || !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(String(v[k]))) || v.public_key === v.device_public_key || v.authority_id === v.reviewer_id || !['INDEPENDENT_INTERVAL_RECORD_1', 'INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2'].includes(String(v.measurement_profile_id)) || !meterTime(v.valid_from) || !meterTime(v.valid_until) || at(v.valid_until) <= at(v.valid_from) || at(v.valid_until) - at(v.valid_from) > 366 * 86400000000) fail();
  const approval = Object.fromEntries(Object.entries(v).filter(([k]) => !['approval_evidence_ref', 'approval_evidence_sha256'].includes(k)).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0));
  if (meterDigest(approval) !== v.approval_evidence_sha256) fail();
  return wire(v, sourceKeys) as unknown as MeterSource;
}
function segmentsOf(x: unknown): MeterSegment[] {
  const parts = list(x, 5).map(x => {
    const v = object(x);
    exact(v, ['starts_at', 'ends_at', 'state']);
    if (!meterTime(v.starts_at) || !meterTime(v.ends_at) || at(v.ends_at) <= at(v.starts_at) || !['AVAILABLE', 'FAULT', 'UNKNOWN'].includes(String(v.state))) fail();
    return wire(v, ['starts_at', 'ends_at', 'state']) as unknown as MeterSegment;
  });
  if (!parts.length || at(parts[parts.length - 1].ends_at) - at(parts[0].starts_at) > 10000000 || parts.some((p, i) => i > 0 && (p.starts_at !== parts[i - 1].ends_at || p.state === parts[i - 1].state))) fail();
  return parts;
}
const statementKeys = ['profile_id', 'verification_id', 'source_sha256', 'scope', 'interval_id', 'report_sha256', 'independent_record_ref', 'independent_record_sha256', 'recorded_at', 'segments', 'signature'];
const recordKeys = ['profile_id', 'independent_record_ref', 'authority_id', 'interval_id', 'report_sha256', 'recorded_at', 'segments'];
const witnessKeys = ['starts_at', 'ends_at', 'state', 'owner_outcome', 'owner_record_ref', 'owner_record_sha256', 'endpoint_outcome', 'endpoint_record_ref', 'endpoint_record_sha256'];
export function intervalBundleOf(x: unknown): IntervalBundle {
  const b = object(x);
  exact(b, ['statement', 'independent_record']);
  const s = object(b.statement);
  exact(s, statementKeys);
  const scope = scopeOf(s.scope),
    segments = segmentsOf(s.segments);
  if (s.profile_id !== 'P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1' || ['verification_id', 'interval_id', 'independent_record_ref'].some(k => !id(s[k])) || ['source_sha256', 'report_sha256', 'independent_record_sha256'].some(k => !hash(s[k])) || !meterTime(s.recorded_at) || at(s.recorded_at) < at(segments[segments.length - 1].ends_at) || at(s.recorded_at) - at(segments[segments.length - 1].ends_at) > 86400000000 || typeof s.signature !== 'string' || !/^[A-Za-z0-9_-]{85}[AQgw]$/.test(s.signature)) fail();
  const m = object(b.independent_record);
  exact(m, recordKeys);
  const refs = new Set<string>();
  const witnesses = list(m.segments, 5).map((x, i) => {
    const v = object(x);
    exact(v, witnessKeys);
    if (!segments[i] || !same(wire(v, ['starts_at', 'ends_at', 'state']), segments[i]) || !id(v.owner_record_ref) || !id(v.endpoint_record_ref) || !hash(v.owner_record_sha256) || !hash(v.endpoint_record_sha256) || !['ORIGINAL_OWNER_VERIFIED', 'OWNER_MISMATCH', 'UNRESOLVED'].includes(String(v.owner_outcome)) || !['BOUNDED_ENDPOINT_AVAILABLE', 'ENDPOINT_UNAVAILABLE', 'UNRESOLVED'].includes(String(v.endpoint_outcome))) fail();
    for (const ref of [v.owner_record_ref, v.endpoint_record_ref]) {
      if (refs.has(ref)) fail();
      refs.add(ref);
    }
    const expected = v.owner_outcome === 'OWNER_MISMATCH' || v.endpoint_outcome === 'ENDPOINT_UNAVAILABLE' ? 'FAULT' : v.owner_outcome === 'ORIGINAL_OWNER_VERIFIED' && v.endpoint_outcome === 'BOUNDED_ENDPOINT_AVAILABLE' ? 'AVAILABLE' : 'UNKNOWN';
    if (v.state !== expected) fail();
    return wire(v, witnessKeys) as unknown as IndependentSegment;
  });
  if (m.profile_id !== 'P11_RENTAL_INDEPENDENT_INTERVAL_RECORD_1' || !id(m.authority_id) || m.independent_record_ref !== s.independent_record_ref || m.interval_id !== s.interval_id || m.report_sha256 !== s.report_sha256 || m.recorded_at !== s.recorded_at || witnesses.length !== segments.length) fail();
  const record = {
    ...wire(m, recordKeys),
    segments: witnesses
  } as unknown as IndependentRecord;
  if (meterDigest(record) !== s.independent_record_sha256) fail();
  return {
    statement: {
      ...wire(s, statementKeys),
      scope,
      segments
    } as unknown as IntervalStatement,
    independent_record: record
  };
}
const controlKeys = ['profile_id', 'grant_id', 'grant_digest', 'order_id', 'session_id', 'seller_id', 'device_id', 'resource_id', 'resource_lock_generation', 'terms_revision', 'terms_hash', 'kernel_environment_digest', 'manifest_hash', 'hard_deadline', 'sequence', 'decision', 'issued_at', 'expires_at', 'issuer_key_id', 'signature'];
const reportKeys = ['signature_profile_id', 'sampling_profile_id', 'interval_id', 'scope', 'local_generation', 'physical_digest', 'local_approval_digest', 'capture_id', 'sequence', 'previous_report_sha256', 'starts_at', 'ends_at', 'local_monotonic_begin_us', 'local_monotonic_end_us', 'sample_count', 'maximum_sample_gap_us', 'original_control', 'signature'];
function candidateOf(x: unknown): Record<string, unknown> {
  const v = object(x);
  exact(v, reportKeys);
  const scope = scopeOf(v.scope),
    c = object(v.original_control);
  exact(c, controlKeys);
  if (v.signature_profile_id !== 'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1' || v.sampling_profile_id !== 'P11_RENTAL_SAMPLED_200MS_CANDIDATE_1' || !id(v.interval_id) || !id(v.capture_id) || !counter(v.local_generation) || !seq(v.sequence) || ['physical_digest', 'local_approval_digest', 'previous_report_sha256'].some(k => !hash(v[k])) || !meterTime(v.starts_at) || !meterTime(v.ends_at) || at(v.ends_at) - at(v.starts_at) < 1000 || at(v.ends_at) - at(v.starts_at) > 10000000 || !integer(v.sample_count, 128) || v.sample_count < 2 || !integer(v.maximum_sample_gap_us, 1000000) || v.maximum_sample_gap_us < 1 || typeof v.signature !== 'string' || !/^[A-Za-z0-9_-]{85}[AQgw]$/.test(v.signature)) fail();
  const signed = (z: unknown) => typeof z === 'string' && /^(0|[1-9][0-9]{0,18})$/.test(z) && (z.length < 19 || z <= '9223372036854775807');
  if (!signed(v.local_monotonic_begin_us) || !signed(v.local_monotonic_end_us)) fail();
  const monotonic = BigInt(String(v.local_monotonic_end_us)) - BigInt(String(v.local_monotonic_begin_us));
  if (monotonic < 1000n || monotonic > 10000000n || Math.abs(Number(monotonic) - (at(v.ends_at) - at(v.starts_at))) > 2500 || BigInt(v.maximum_sample_gap_us) > monotonic || BigInt(v.sample_count - 1) * BigInt(v.maximum_sample_gap_us) < monotonic) fail();
  if (c.profile_id !== 'P11_RENTAL_CONTROL_ED25519_1' || c.decision !== 'ALLOW' || ['grant_id', 'issuer_key_id'].some(k => !id(c[k])) || ['grant_digest', 'terms_hash'].some(k => !hash(c[k])) || !counter(c.sequence) || !counter(c.terms_revision) || typeof c.signature !== 'string' || !/^[A-Za-z0-9_-]{85}[AQgw]$/.test(c.signature) || !meterTime(c.issued_at) || !meterTime(c.expires_at) || !meterTime(c.hard_deadline) || at(c.expires_at) <= at(c.issued_at) || at(c.expires_at) - at(c.issued_at) > 45000000 || at(c.expires_at) > at(c.hard_deadline) || at(v.starts_at) < at(c.issued_at) || at(v.ends_at) > at(c.expires_at) || ['order_id', 'session_id', 'seller_id', 'device_id', 'resource_id', 'resource_lock_generation', 'kernel_environment_digest'].some(k => c[k] !== scope[k as keyof MeterScope]) || c.manifest_hash !== scope.execution_manifest_hash) fail();
  return {
    ...wire(v, reportKeys),
    scope,
    original_control: wire(c, controlKeys)
  };
}
export function intervalViewOf(x: unknown): IntervalView {
  const v = object(x);
  exact(v, ['profile_id', 'verification_id', 'session_id', 'interval_id', 'version', 'state', 'bundle_sha256', 'bundle', 'candidate', 'source', 'source_current', 'submitted_by', 'updated_at', 'buyer_accepted', 'budget_released'], ['reviewed_by']);
  const b = intervalBundleOf(v.bundle),
    source = meterSourceOf(v.source),
    c = candidateOf(v.candidate),
    s = b.statement;
  if (v.profile_id !== 'P11_RENTAL_INTERVAL_VERIFICATION_VIEW_1' || v.verification_id !== s.verification_id || v.session_id !== s.scope.session_id || v.interval_id !== s.interval_id || v.bundle_sha256 !== meterDigest(b) || s.source_sha256 !== meterDigest(source) || !same(c.scope, s.scope) || c.interval_id !== s.interval_id || s.report_sha256 !== meterDigest(c) || c.starts_at !== s.segments[0].starts_at || c.ends_at !== s.segments[s.segments.length - 1].ends_at || c.physical_digest !== source.physical_digest || source.resource_id !== s.scope.resource_id || source.kernel_environment_digest !== s.scope.kernel_environment_digest || [s.scope.buyer_id, s.scope.seller_id].includes(source.authority_id) || [s.scope.buyer_id, s.scope.seller_id].includes(source.reviewer_id) || b.independent_record.authority_id !== source.authority_id || at(String(c.starts_at)) < at(source.valid_from) || at(s.recorded_at) >= at(source.valid_until) || typeof v.source_current !== 'boolean' || v.submitted_by !== source.authority_id || !meterTime(v.updated_at) || at(v.updated_at) < at(s.recorded_at) || v.buyer_accepted !== false || v.budget_released !== false) fail();
  if (v.state === 'PENDING' ? v.version !== 1 || v.reviewed_by !== undefined : ['APPROVED', 'REJECTED'].includes(String(v.state)) ? v.version !== 2 || v.reviewed_by !== source.reviewer_id : v.state !== 'REVOKED' || v.version !== 3 || v.reviewed_by !== source.reviewer_id) fail();
  return {
    ...v,
    bundle: b,
    source,
    candidate: c
  } as unknown as IntervalView;
}
export function meterApplicationOf(x: unknown): MeterApplication {
  const v = object(x);
  exact(v, ['profile_id', 'application_session_id', 'source', 'source_sha256', 'qualification_record_ref', 'qualification_record_sha256', 'version', 'state', 'submitted_by', 'updated_at', 'source_current'], ['reviewed_by']);
  const source = meterSourceOf(v.source);
  if (v.profile_id !== 'P11_RENTAL_INTERVAL_SOURCE_APPLICATION_1' || !id(v.application_session_id) || v.source_sha256 !== meterDigest(source) || !id(v.qualification_record_ref) || !hash(v.qualification_record_sha256) || v.submitted_by !== source.authority_id || !meterTime(v.updated_at) || typeof v.source_current !== 'boolean' || (v.state === 'PENDING' ? v.version !== 1 || v.reviewed_by !== undefined || v.source_current : v.state !== 'APPROVED' && v.state !== 'REJECTED' || v.version !== 2 || v.reviewed_by !== source.reviewer_id || v.state === 'REJECTED' && v.source_current)) fail();
  return {
    ...v,
    source
  } as unknown as MeterApplication;
}
function sourcePageOf(x: unknown) {
  const v = object(x);
  exact(v, ['session_id', 'items']);
  if (!id(v.session_id)) fail();
  const items = list(v.items, 80).map(x => {
    const y = object(x);
    exact(y, ['source', 'source_sha256', 'current'], ['application']);
    const source = meterSourceOf(y.source),
      application = y.application === undefined ? undefined : meterApplicationOf(y.application);
    if (y.source_sha256 !== meterDigest(source) || typeof y.current !== 'boolean' || application && (!same(application.source, source) || application.source_current !== y.current) || !application && y.current) fail();
    return {
      source,
      source_sha256: String(y.source_sha256),
      current: y.current as boolean,
      ...(application ? {
        application
      } : {})
    };
  });
  if (new Set(items.map(v => v.source_sha256)).size !== items.length) fail();
  return {
    session_id: v.session_id as string,
    items
  };
}
function intervalPageOf(x: unknown) {
  const v = object(x);
  exact(v, ['items', 'next_cursor']);
  const items = list(v.items, 20).map(intervalViewOf);
  if (v.next_cursor !== null && (!id(v.next_cursor) || !items.length || v.next_cursor !== items[items.length - 1].verification_id) || new Set(items.map(i => i.verification_id)).size !== items.length) fail();
  return {
    items,
    next_cursor: v.next_cursor as string | null
  };
}
export function verifiedPageOf(x: unknown): VerifiedPage {
  const v = object(x);
  exact(v, ['profile_id', 'session_id', 'resource_lock_generation', 'through_sequence', 'next_sequence', 'items', 'page_available_ns', 'page_fault_ns', 'page_unknown_ns', 'observed_at', 'page_only', 'buyer_accepted', 'budget_released']);
  if (v.profile_id !== 'P11_RENTAL_CURRENT_VERIFIED_INTERVAL_PAGE_1' || !id(v.session_id) || !counter(v.resource_lock_generation) || !seq(v.through_sequence, true) || v.next_sequence !== null && !seq(v.next_sequence) || !meterTime(v.observed_at) || v.page_only !== true || v.buyer_accepted !== false || v.budget_released !== false) fail();
  let available = 0,
    faults = 0,
    unknown = 0,
    last = 0;
  const items = list(v.items, 20).map(x => {
    const y = object(x);
    exact(y, ['sequence', 'interval_id', 'starts_at', 'ends_at', 'verification_state', 'available_ns', 'fault_ns', 'unknown_ns'], ['verification']);
    if (!seq(y.sequence) || Number(y.sequence) <= last || Number(y.sequence) > Number(v.through_sequence) || !id(y.interval_id) || !meterTime(y.starts_at) || !meterTime(y.ends_at) || at(y.ends_at) <= at(y.starts_at) || ['available_ns', 'fault_ns', 'unknown_ns'].some(k => !integer(y[k], 10000000000))) fail();
    last = Number(y.sequence);
    const duration = (at(y.ends_at) - at(y.starts_at)) * 1000;
    if (Number(y.available_ns) + Number(y.fault_ns) + Number(y.unknown_ns) !== duration) fail();
    const verification = y.verification === undefined ? undefined : intervalViewOf(y.verification);
    if (verification) {
      if (verification.session_id !== v.session_id || verification.interval_id !== y.interval_id || verification.candidate.sequence !== y.sequence || verification.candidate.starts_at !== y.starts_at || verification.candidate.ends_at !== y.ends_at || verification.bundle.statement.scope.resource_lock_generation !== v.resource_lock_generation || !['PENDING', 'APPROVED', 'REJECTED', 'REVOKED', 'APPROVED_NOT_CURRENT'].includes(String(y.verification_state))) fail();
      const eligible = y.verification_state === 'APPROVED';
      if (eligible) {
        if (verification.state !== 'APPROVED' || !verification.source_current) fail();
        const expected = {
          AVAILABLE: 0,
          FAULT: 0,
          UNKNOWN: 0
        };
        for (const s of verification.bundle.statement.segments) expected[s.state] += (at(s.ends_at) - at(s.starts_at)) * 1000;
        if (y.available_ns !== expected.AVAILABLE || y.fault_ns !== expected.FAULT || y.unknown_ns !== expected.UNKNOWN) fail();
      } else if (y.available_ns !== 0 || y.fault_ns !== 0 || y.unknown_ns !== duration || y.verification_state === 'APPROVED_NOT_CURRENT' && verification.state !== 'APPROVED' || y.verification_state !== 'APPROVED_NOT_CURRENT' && y.verification_state !== verification.state) fail();
    } else if (y.verification_state !== 'UNVERIFIED' || y.available_ns !== 0 || y.fault_ns !== 0 || y.unknown_ns !== duration) fail();
    available += Number(y.available_ns);
    faults += Number(y.fault_ns);
    unknown += Number(y.unknown_ns);
    return {
      ...y,
      ...(verification ? {
        verification
      } : {})
    } as unknown as VerifiedItem;
  });
  if (v.page_available_ns !== available || v.page_fault_ns !== faults || v.page_unknown_ns !== unknown || new Set(items.map(i => i.interval_id)).size !== items.length || v.next_sequence !== null && (!items.length || v.next_sequence !== items[items.length - 1].sequence)) fail();
  return {
    ...v,
    items
  } as unknown as VerifiedPage;
}
interface Pending {
  profile: string;
  owner: string;
  control_base: string;
  session: string;
  path: string;
  key: string;
  body: Record<string, unknown>;
}
function commandBody(path: string, session: string, body: unknown): Record<string, unknown> {
  const b = object(body);
  const root = '/rental-sessions/' + session;
  if (path === root + '/interval-meter-sources/applications') {
    exact(b, ['source_sha256', 'qualification_record_ref', 'qualification_record_sha256', 'independent_method_confirmed']);
    if (!hash(b.source_sha256) || !id(b.qualification_record_ref) || !hash(b.qualification_record_sha256) || b.independent_method_confirmed !== true) fail();
  } else if (path === root + '/interval-verifications') {
    const bundle = intervalBundleOf(b);
    if (bundle.statement.scope.session_id !== session) fail();
    return bundle as unknown as Record<string, unknown>;
  } else if (/^\/admin\/rental-interval-meter-sources\/[a-f0-9]{64}\/review$/.test(path)) {
    exact(b, ['expected_version', 'source_sha256', 'decision', 'reason_code', 'qualification_reviewed']);
    if (b.expected_version !== 1 || b.source_sha256 !== path.split('/')[3] || (b.decision === 'APPROVED' ? b.reason_code !== 'INDEPENDENT_METHOD_QUALIFIED' || b.qualification_reviewed !== true : b.decision !== 'REJECTED' || !['INSUFFICIENT_QUALIFICATION', 'SOURCE_SCOPE_MISMATCH'].includes(String(b.reason_code)) || b.qualification_reviewed !== false)) fail();
  } else if (/^\/admin\/rental-interval-meter-sources\/[a-f0-9]{64}\/revoke$/.test(path)) {
    exact(b, ['reason_code']);
    if (!['SOURCE_KEY_COMPROMISED', 'MEASUREMENT_QUALIFICATION_WITHDRAWN'].includes(String(b.reason_code))) fail();
  } else if (/^\/admin\/rental-interval-verifications\/[A-Za-z][A-Za-z0-9_-]{2,127}\/(review|revoke)$/.test(path)) {
    exact(b, ['expected_version', 'bundle_sha256', 'decision', 'reason_code', 'records_reviewed']);
    if (!hash(b.bundle_sha256) || (path.endsWith('/revoke') ? b.expected_version !== 2 || b.decision !== 'REVOKED' || b.records_reviewed !== false || !['INDEPENDENT_RECORD_WITHDRAWN', 'MEASUREMENT_INTEGRITY_UNRESOLVED'].includes(String(b.reason_code)) : b.expected_version !== 1 || (b.decision === 'APPROVED' ? b.records_reviewed !== true || b.reason_code !== 'INDEPENDENT_INTERVAL_RECORDS_REVIEWED' : b.decision !== 'REJECTED' || b.records_reviewed !== false || !['INSUFFICIENT_INDEPENDENT_RECORDS', 'ORIGINAL_SCOPE_MISMATCH', 'SOURCE_UNAVAILABLE'].includes(String(b.reason_code))))) fail();
  } else fail();
  return b;
}
function pendingOf(x: unknown): Pending {
  const p = object(x);
  exact(p, ['profile', 'owner', 'control_base', 'session', 'path', 'key', 'body']);
  if (p.profile !== 'P11_RENTAL_INTERVAL_COMMAND_1' || !id(p.owner) || !id(p.session) || typeof p.control_base !== 'string' || typeof p.path !== 'string' || typeof p.key !== 'string' || !/^cmd_[A-Za-z0-9_-]{1,120}$/.test(p.key)) fail();
  const body = commandBody(p.path, p.session, p.body);
  if (p.path.endsWith('/interval-verifications') && (body as unknown as IntervalBundle).independent_record.authority_id !== p.owner) fail();
  return {
    ...p,
    body
  } as unknown as Pending;
}
interface State {
  session: string;
  sources: MeterSourceItem[];
  items: IntervalView[];
  next: string | null;
  selected: IntervalView | null;
  page: VerifiedPage | null;
  busy: boolean;
  pending: boolean;
  error: string;
  notice: string;
}
const initial = (): State => ({
  session: '',
  sources: [],
  items: [],
  next: null,
  selected: null,
  page: null,
  busy: false,
  pending: false,
  error: '',
  notice: ''
});
export class RentalMeterFlow {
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
  private current(e: number, owner: string) {
    if (this.epoch !== e || this.client.current()?.profile.user_id !== owner) throw new ApiError('UNAUTHENTICATED', 401);
  }
  private stored(owner: string): Pending | null {
    const raw = this.storage.get('rental-meter-pending:' + owner);
    if (raw === null) return null;
    if (raw.length > 65536) fail();
    const p = pendingOf(JSON.parse(raw));
    if (p.owner !== owner || p.control_base !== this.client.base) fail();
    return p;
  }
  private async work(fn: (e: number, o: string) => Promise<void>) {
    const owner = this.client.current()?.profile.user_id;
    if (!owner || this.state.busy) return;
    const epoch = this.epoch;
    this.update({
      busy: true,
      error: '',
      notice: ''
    });
    try {
      this.update({
        pending: !!this.stored(owner)
      });
      await fn(epoch, owner);
    } catch (error) {
      if (epoch === this.epoch) this.update({
        error: errorText(error)
      });
    } finally {
      if (epoch === this.epoch) {
        let pending = true;
        try {
          pending = !!this.stored(owner);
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
      const root = '/rental-sessions/' + session;
      const sources = await this.client.request('GET', root + '/interval-meter-sources', sourcePageOf);
      this.current(e, o);
      if (sources.session_id !== session) fail();
      this.update({
        sources: sources.items
      });
      const page = await this.client.request('GET', root + '/interval-verifications' + (more && this.state.next ? '?cursor=' + this.state.next : ''), intervalPageOf);
      this.current(e, o);
      if (page.items.some(v => v.session_id !== session)) fail();
      const items = more ? [...this.state.items, ...page.items] : page.items;
      if (items.length > 80) throw new Error('已载入80份核验，请按原记录号查询或重新载入。');
      this.update({
        items: items.filter((v, i, a) => a.findIndex(x => x.verification_id === v.verification_id) === i),
        next: page.next_cursor,
        selected: null
      });
      await this.duration(e, o, false);
    });
  }
  private async duration(e: number, o: string, more: boolean) {
    const session = this.state.session,
      old = this.state.page;
    const suffix = more && old?.next_sequence ? '?after_sequence=' + old.next_sequence + '&through_sequence=' + old.through_sequence : '';
    const page = await this.client.request('GET', '/rental-sessions/' + session + '/verified-availability' + suffix, verifiedPageOf);
    this.current(e, o);
    if (page.session_id !== session || more && old && (page.through_sequence !== old.through_sequence || page.resource_lock_generation !== old.resource_lock_generation || page.items[0] && Number(page.items[0].sequence) <= Number(old.next_sequence))) fail();
    this.update({
      page
    });
  }
  async loadDuration(more = false) {
    await this.work((e, o) => this.duration(e, o, more));
  }
  async open(idValue: string) {
    if (!id(idValue)) return;
    await this.work(async (e, o) => {
      const view = await this.client.request('GET', '/rental-sessions/' + this.state.session + '/interval-verifications/' + idValue, intervalViewOf);
      this.current(e, o);
      if (view.verification_id !== idValue || view.session_id !== this.state.session) fail();
      this.update({
        selected: view
      });
    });
  }
  private async command(e: number, o: string, path: string, body: Record<string, unknown>, session = this.state.session) {
    this.current(e, o);
    body = commandBody(path, session, body);
    let p = this.stored(o);
    if (p) {
      if (p.path !== path || p.session !== session || !same(p.body, body)) throw new Error('请先恢复原计量操作；未知结果保留原键与正文。');
    } else {
      const key = await newKey(this.random);
      this.current(e, o);
      p = pendingOf({
        profile: 'P11_RENTAL_INTERVAL_COMMAND_1',
        owner: o,
        control_base: this.client.base,
        session,
        path,
        key,
        body: JSON.parse(JSON.stringify(body))
      });
      const raw = JSON.stringify(p);
      if (raw.length > 65536) fail();
      this.storage.set('rental-meter-pending:' + o, raw);
    }
    const original = JSON.stringify(p);
    try {
      if (path.endsWith('/interval-meter-sources/applications') || /^\/admin\/rental-interval-meter-sources\/.+\/review$/.test(path)) {
        const v = await this.client.request('POST', path, meterApplicationOf, p.body, p.key);
        this.current(e, o);
        if (v.source_sha256 !== p.body.source_sha256 || v.application_session_id !== p.session || (path.endsWith('/applications') ? v.application_session_id !== p.session || v.state !== 'PENDING' || v.version !== 1 || v.qualification_record_ref !== p.body.qualification_record_ref || v.qualification_record_sha256 !== p.body.qualification_record_sha256 : v.state !== p.body.decision || v.version !== 2)) throw new ApiError('INVALID_RESPONSE', 200, true);
      } else if (/^\/admin\/rental-interval-meter-sources\/.+\/revoke$/.test(path)) {
        const v = await this.client.request('POST', path, x => {
          const v = object(x);
          exact(v, ['revocation_id', 'source_sha256', 'revoked', 'created_at']);
          if (!id(v.revocation_id) || !hash(v.source_sha256) || v.revoked !== true || !meterTime(v.created_at)) fail();
          return v;
        }, p.body, p.key);
        this.current(e, o);
        if (v.source_sha256 !== path.split('/')[3]) throw new ApiError('INVALID_RESPONSE', 200, true);
      } else {
        const v = await this.client.request('POST', path, intervalViewOf, p.body, p.key);
        this.current(e, o);
        if (path.endsWith('/interval-verifications') ? v.session_id !== p.session || !same(v.bundle, p.body) || v.state !== 'PENDING' || v.version !== 1 : v.verification_id !== path.split('/')[3] || v.bundle_sha256 !== p.body.bundle_sha256 || v.state !== p.body.decision || v.version !== Number(p.body.expected_version) + 1) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (v.session_id === this.state.session) this.update({
          selected: v,
          items: this.state.items.map(x => x.verification_id === v.verification_id ? v : x)
        });
      }
      if (this.storage.get('rental-meter-pending:' + o) === original) this.storage.remove('rental-meter-pending:' + o);
      this.update({
        notice: '原计量操作已收件，请刷新当前核验状态。'
      });
    } catch (error) {
      if (e === this.epoch && error instanceof ApiError && !error.uncertain && error.status >= 400 && error.status < 500 && ![401, 403, 429].includes(error.status) && this.storage.get('rental-meter-pending:' + o) === original) this.storage.remove('rental-meter-pending:' + o);
      throw error;
    }
  }
  async apply(source: MeterSourceItem, record: string, digest: string, confirmed: boolean) {
    if (!confirmed || source.application || !id(record) || !hash(digest)) return;
    await this.work(async (e, o) => {
      if (source.source.authority_id !== o) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/rental-sessions/' + this.state.session + '/interval-meter-sources/applications', {
        source_sha256: source.source_sha256,
        qualification_record_ref: record,
        qualification_record_sha256: digest,
        independent_method_confirmed: true
      });
    });
  }
  async reviewSource(item: MeterSourceItem, approve: boolean, confirmed: boolean) {
    if (!confirmed || !item.application || item.application.state !== 'PENDING') return;
    await this.work(async (e, o) => {
      if (o !== item.source.reviewer_id || o === item.source.authority_id) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/admin/rental-interval-meter-sources/' + item.source_sha256 + '/review', {
        expected_version: 1,
        source_sha256: item.source_sha256,
        decision: approve ? 'APPROVED' : 'REJECTED',
        reason_code: approve ? 'INDEPENDENT_METHOD_QUALIFIED' : 'INSUFFICIENT_QUALIFICATION',
        qualification_reviewed: approve
      }, item.application!.application_session_id);
    });
  }
  async revokeSource(item: MeterSourceItem, confirmed: boolean) {
    if (!confirmed || !item.application) return;
    await this.work(async (e, o) => {
      if (o === item.source.authority_id) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/admin/rental-interval-meter-sources/' + item.source_sha256 + '/revoke', {
        reason_code: 'MEASUREMENT_QUALIFICATION_WITHDRAWN'
      }, item.application!.application_session_id);
    });
  }
  async submit(text: string, confirmed: boolean) {
    if (!confirmed) return;
    await this.work(async (e, o) => {
      if (text.length > 24576) fail();
      const b = intervalBundleOf(JSON.parse(text));
      if (b.statement.scope.session_id !== this.state.session || b.independent_record.authority_id !== o) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/rental-sessions/' + this.state.session + '/interval-verifications', b as unknown as Record<string, unknown>);
    });
  }
  async review(approve: boolean, confirmed: boolean) {
    const v = this.state.selected;
    if (!confirmed || !v || v.state !== 'PENDING') return;
    await this.work(async (e, o) => {
      if (o !== v.source.reviewer_id || [v.source.authority_id, v.bundle.statement.scope.buyer_id, v.bundle.statement.scope.seller_id].includes(o) || approve && !v.source_current) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/admin/rental-interval-verifications/' + v.verification_id + '/review', {
        expected_version: 1,
        bundle_sha256: v.bundle_sha256,
        decision: approve ? 'APPROVED' : 'REJECTED',
        reason_code: approve ? 'INDEPENDENT_INTERVAL_RECORDS_REVIEWED' : 'INSUFFICIENT_INDEPENDENT_RECORDS',
        records_reviewed: approve
      });
    });
  }
  async revoke(confirmed: boolean) {
    const v = this.state.selected;
    if (!confirmed || !v || !['APPROVED', 'REJECTED'].includes(v.state)) return;
    await this.work(async (e, o) => {
      if ([v.source.authority_id, v.bundle.statement.scope.buyer_id, v.bundle.statement.scope.seller_id].includes(o)) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, '/admin/rental-interval-verifications/' + v.verification_id + '/revoke', {
        expected_version: 2,
        bundle_sha256: v.bundle_sha256,
        decision: 'REVOKED',
        reason_code: 'INDEPENDENT_RECORD_WITHDRAWN',
        records_reviewed: false
      });
    });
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
