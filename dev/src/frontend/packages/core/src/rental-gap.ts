import { object } from './contracts';
import { ApiError, ControlClient, errorText } from './client';
import { newKey, type Storage, type SecureBytes } from './auth';
import { meterDigest, meterTime, meterSourceOf, type MeterScope, type MeterSource, type MeterSegment, type IndependentSegment } from './rental-meter';
export const gapMethod = 'INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2';
export interface GapContext {
  profile_id: string;
  scope: MeterScope;
  session_version: number;
  started_at: string;
  upper_bound: string;
  hard_deadline_at: string;
  candidate_count: string;
  last_report_sha256: string;
  left_sequence: string;
  left_report_sha256: string;
  right_report_sha256: string;
  starts_at: string;
  ends_at: string;
}
export interface GapStatement {
  profile_id: string;
  verification_id: string;
  source_sha256: string;
  context: GapContext;
  independent_record_ref: string;
  independent_record_sha256: string;
  recorded_at: string;
  segments: MeterSegment[];
  signature: string;
}
export interface GapRecord {
  profile_id: string;
  independent_record_ref: string;
  authority_id: string;
  gap_context_sha256: string;
  recorded_at: string;
  segments: IndependentSegment[];
}
export interface GapBundle {
  statement: GapStatement;
  independent_record: GapRecord;
}
export interface GapView {
  profile_id: string;
  verification_id: string;
  session_id: string;
  gap_revision: number;
  version: number;
  state: 'PENDING' | 'APPROVED' | 'REJECTED' | 'REVOKED';
  bundle_sha256: string;
  bundle: GapBundle;
  source: MeterSource;
  source_current: boolean;
  original_gap_current: boolean;
  submitted_by: string;
  reviewed_by?: string;
  updated_at: string;
  buyer_accepted: false;
  budget_released: false;
}
export interface GapCalculationItem {
  profile_id: string;
  session_id: string;
  sequence: string;
  verification_id: string;
  verification_version: number;
  bundle_sha256: string;
  source_sha256: string;
  context: GapContext;
  verification_state: string;
  source_configured: boolean;
  eligible: boolean;
  segments: MeterSegment[];
  fault_ns: string;
  unknown_ns: string;
  previous_item_sha256: string;
}
function fail(): never {
  throw new ApiError('INVALID_RESPONSE');
}
const id = (v: unknown): v is string => typeof v === 'string' && /^[A-Za-z][A-Za-z0-9_-]{2,127}$/.test(v);
const hash = (v: unknown): v is string => typeof v === 'string' && /^[a-f0-9]{64}$/.test(v);
const integer = (v: unknown, max = Number.MAX_SAFE_INTEGER): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 && v <= max;
const exact = (v: Record<string, unknown>, required: string[], optional: string[] = []) => {
  if (required.some(k => !(k in v)) || Object.keys(v).some(k => !required.includes(k) && !optional.includes(k))) fail();
};
const wire = (v: Record<string, unknown>, keys: string[]) => Object.fromEntries(keys.filter(k => v[k] !== undefined).map(k => [k, v[k]]));
export const gapCounter = (v: unknown, max = 31536000000000000n): bigint => {
  if (typeof v !== 'string' || !/^(0|[1-9][0-9]{0,16})$/.test(v)) fail();
  const n = BigInt(v);
  if (n > max) fail();
  return n;
};
export const gapTimeNS = (v: unknown): bigint => {
  if (!meterTime(v)) fail();
  return BigInt(Date.parse(v.slice(0, 19) + 'Z')) * 1000000n + BigInt((/\.(\d+)Z$/.exec(v)?.[1] || '').padEnd(6, '0')) * 1000n;
};
const scopeKeys = ['session_id', 'order_id', 'buyer_id', 'seller_id', 'device_id', 'resource_id', 'resource_lock_generation', 'environment_revision', 'kernel_environment_digest', 'execution_manifest_hash'];
const contextKeys = ['profile_id', 'scope', 'session_version', 'started_at', 'upper_bound', 'hard_deadline_at', 'candidate_count', 'last_report_sha256', 'left_sequence', 'left_report_sha256', 'right_report_sha256', 'starts_at', 'ends_at'];
export function gapContextOf(value: unknown): GapContext {
  const v = object(value);
  exact(v, contextKeys);
  const scope = object(v.scope);
  exact(scope, scopeKeys);
  if (v.profile_id !== 'P11_RENTAL_UNREPORTED_GAP_CONTEXT_1' || !integer(v.session_version, 2147483647) || v.session_version < 1 || scopeKeys.filter(k => !['resource_lock_generation', 'kernel_environment_digest', 'execution_manifest_hash'].includes(k)).some(k => !id(scope[k])) || scope.buyer_id === scope.seller_id || !hash(scope.kernel_environment_digest) || !hash(scope.execution_manifest_hash) || typeof scope.resource_lock_generation !== 'string' || !/^[1-9][0-9]{0,18}$/.test(scope.resource_lock_generation) || BigInt(scope.resource_lock_generation) > 9223372036854775807n) fail();
  const count = gapCounter(v.candidate_count, 65536n),
    left = gapCounter(v.left_sequence, count),
    zero = '0'.repeat(64);
  if (['last_report_sha256', 'left_report_sha256', 'right_report_sha256'].some(k => !hash(v[k])) || count === 0n !== (v.last_report_sha256 === zero) || left === 0n !== (v.left_report_sha256 === zero) || left === count !== (v.right_report_sha256 === zero) || left === count && count > 0n && v.left_report_sha256 !== v.last_report_sha256) fail();
  const start = gapTimeNS(v.started_at),
    upper = gapTimeNS(v.upper_bound),
    hard = gapTimeNS(v.hard_deadline_at),
    begin = gapTimeNS(v.starts_at),
    end = gapTimeNS(v.ends_at);
  if (upper < start || upper > hard || hard - start > 31536000000000000n || end <= begin || begin < start || end > upper || left === 0n && begin !== start || left === count && end !== upper) fail();
  return {
    ...wire(v, contextKeys),
    scope: wire(scope, scopeKeys)
  } as unknown as GapContext;
}
const segmentKeys = ['starts_at', 'ends_at', 'state'];
function faultSegments(value: unknown, g: GapContext): MeterSegment[] {
  if (!Array.isArray(value) || value.length < 1 || value.length > 5) fail();
  let previous = g.starts_at;
  const segments = value.map((x, i) => {
    const v = object(x);
    exact(v, segmentKeys);
    if (v.starts_at !== previous || gapTimeNS(v.ends_at) <= gapTimeNS(v.starts_at) || !['FAULT', 'UNKNOWN'].includes(String(v.state)) || i > 0 && object(value[i - 1]).state === v.state) fail();
    previous = String(v.ends_at);
    return wire(v, segmentKeys) as unknown as MeterSegment;
  });
  if (previous !== g.ends_at) fail();
  return segments;
}
const statementKeys = ['profile_id', 'verification_id', 'source_sha256', 'context', 'independent_record_ref', 'independent_record_sha256', 'recorded_at', 'segments', 'signature'];
const recordKeys = ['profile_id', 'independent_record_ref', 'authority_id', 'gap_context_sha256', 'recorded_at', 'segments'];
export function gapBundleOf(value: unknown): GapBundle {
  const b = object(value);
  exact(b, ['statement', 'independent_record']);
  const v = object(b.statement);
  exact(v, statementKeys);
  const context = gapContextOf(v.context),
    segments = faultSegments(v.segments, context);
  const at = gapTimeNS(v.recorded_at),
    end = gapTimeNS(context.ends_at);
  if (v.profile_id !== 'P11_RENTAL_INDEPENDENT_GAP_FAULT_ED25519_1' || !id(v.verification_id) || !hash(v.source_sha256) || !id(v.independent_record_ref) || !hash(v.independent_record_sha256) || typeof v.signature !== 'string' || !/^[A-Za-z0-9_-]{85}[AQgw]$/.test(v.signature) || at < end || at - end > 86400000000000n) fail();
  const r = object(b.independent_record);
  exact(r, recordKeys);
  if (r.profile_id !== 'P11_RENTAL_INDEPENDENT_GAP_FAULT_RECORD_1' || r.independent_record_ref !== v.independent_record_ref || !id(r.authority_id) || r.gap_context_sha256 !== meterDigest(context) || r.recorded_at !== v.recorded_at || !Array.isArray(r.segments) || r.segments.length !== segments.length) fail();
  const refs = new Set<string>();
  const records = r.segments.map((x, i) => {
    const part = object(x);
    const keys = [...segmentKeys, 'owner_outcome', 'owner_record_ref', 'owner_record_sha256', 'endpoint_outcome', 'endpoint_record_ref', 'endpoint_record_sha256'];
    exact(part, keys);
    if (part.starts_at !== segments[i].starts_at || part.ends_at !== segments[i].ends_at || part.state !== segments[i].state || !['ORIGINAL_OWNER_VERIFIED', 'OWNER_MISMATCH', 'UNRESOLVED'].includes(String(part.owner_outcome)) || !['BOUNDED_ENDPOINT_AVAILABLE', 'ENDPOINT_UNAVAILABLE', 'UNRESOLVED'].includes(String(part.endpoint_outcome)) || !hash(part.owner_record_sha256) || !hash(part.endpoint_record_sha256)) fail();
    for (const name of ['owner_record_ref', 'endpoint_record_ref']) {
      if (!id(part[name]) || refs.has(String(part[name]))) fail();
      refs.add(String(part[name]));
    }
    const expected = part.owner_outcome === 'OWNER_MISMATCH' || part.endpoint_outcome === 'ENDPOINT_UNAVAILABLE' ? 'FAULT' : 'UNKNOWN';
    if (part.state !== expected || part.owner_outcome === 'ORIGINAL_OWNER_VERIFIED' && part.endpoint_outcome === 'BOUNDED_ENDPOINT_AVAILABLE') fail();
    return wire(part, keys) as unknown as IndependentSegment;
  });
  const record = {
    ...wire(r, recordKeys),
    segments: records
  } as unknown as GapRecord;
  if (meterDigest(record) !== v.independent_record_sha256) fail();
  return {
    statement: {
      ...wire(v, statementKeys),
      context,
      segments
    } as unknown as GapStatement,
    independent_record: record
  };
}
export function gapViewOf(value: unknown): GapView {
  const v = object(value);
  exact(v, ['profile_id', 'verification_id', 'session_id', 'gap_revision', 'version', 'state', 'bundle_sha256', 'bundle', 'source', 'source_current', 'original_gap_current', 'submitted_by', 'updated_at', 'buyer_accepted', 'budget_released'], ['reviewed_by']);
  const bundle = gapBundleOf(v.bundle),
    source = meterSourceOf(v.source),
    g = bundle.statement.context;
  if (v.profile_id !== 'P11_RENTAL_GAP_VERIFICATION_VIEW_1' || v.verification_id !== bundle.statement.verification_id || v.session_id !== g.scope.session_id || !integer(v.gap_revision, 4) || v.gap_revision < 1 || v.bundle_sha256 !== meterDigest(bundle) || source.measurement_profile_id !== gapMethod || meterDigest(source) !== bundle.statement.source_sha256 || source.resource_id !== g.scope.resource_id || source.kernel_environment_digest !== g.scope.kernel_environment_digest || [source.authority_id, source.reviewer_id].some(x => x === g.scope.buyer_id || x === g.scope.seller_id) || v.submitted_by !== source.authority_id || bundle.independent_record.authority_id !== source.authority_id || typeof v.source_current !== 'boolean' || typeof v.original_gap_current !== 'boolean' || v.buyer_accepted !== false || v.budget_released !== false || gapTimeNS(v.updated_at) < gapTimeNS(bundle.statement.recorded_at) || gapTimeNS(g.starts_at) < gapTimeNS(source.valid_from) || gapTimeNS(bundle.statement.recorded_at) >= gapTimeNS(source.valid_until)) fail();
  if (v.state === 'PENDING') {
    if (v.version !== 1 || v.reviewed_by !== undefined) fail();
  } else if (['APPROVED', 'REJECTED'].includes(String(v.state))) {
    if (v.version !== 2 || v.reviewed_by !== source.reviewer_id) fail();
  } else if (v.state !== 'REVOKED' || v.version !== 3 || v.reviewed_by !== source.reviewer_id) fail();
  return {
    ...v,
    bundle,
    source
  } as unknown as GapView;
}
const gapItemKeys = ['profile_id', 'session_id', 'sequence', 'verification_id', 'verification_version', 'bundle_sha256', 'source_sha256', 'context', 'verification_state', 'source_configured', 'eligible', 'segments', 'fault_ns', 'unknown_ns', 'previous_item_sha256'];
export function gapCalculationItemOf(value: unknown): GapCalculationItem {
  const v = object(value);
  exact(v, gapItemKeys);
  const g = gapContextOf(v.context),
    parts = faultSegments(v.segments, g),
    fault = gapCounter(v.fault_ns),
    unknown = gapCounter(v.unknown_ns);
  if (v.profile_id !== 'P11_RENTAL_GAP_CALCULATION_ITEM_1' || v.session_id !== g.scope.session_id || gapCounter(v.sequence, 64n) < 1n || !id(v.verification_id) || !integer(v.verification_version, 3) || v.verification_version < 1 || !hash(v.bundle_sha256) || !hash(v.source_sha256) || !hash(v.previous_item_sha256) || typeof v.source_configured !== 'boolean' || typeof v.eligible !== 'boolean' || !['PENDING', 'APPROVED', 'REJECTED', 'REVOKED', 'APPROVED_NOT_CURRENT'].includes(String(v.verification_state)) || fault + unknown !== gapTimeNS(g.ends_at) - gapTimeNS(g.starts_at)) fail();
  let expected = 0n;
  if (v.eligible) {
    if (!v.source_configured || v.verification_state !== 'APPROVED' || v.verification_version !== 2) fail();
    for (const part of parts) if (part.state === 'FAULT') expected += gapTimeNS(part.ends_at) - gapTimeNS(part.starts_at);
  }
  if (v.verification_state === 'APPROVED' !== v.eligible || fault !== expected || (v.verification_state === 'PENDING' ? v.verification_version !== 1 : v.verification_state === 'REVOKED' ? v.verification_version !== 3 : v.verification_version !== 2)) fail();
  return {
    ...wire(v, gapItemKeys),
    context: g,
    segments: parts
  } as unknown as GapCalculationItem;
}
export function gapCalculationPageOf(value: unknown) {
  const v = object(value);
  exact(v, ['calculation_id', 'items', 'next_sequence']);
  if (!id(v.calculation_id) || !Array.isArray(v.items) || v.items.length > 16) fail();
  const items = v.items.map(gapCalculationItemOf);
  if (v.next_sequence !== null && (gapCounter(v.next_sequence, 64n) < 1n || !items.length || v.next_sequence !== items[items.length - 1].sequence)) fail();
  return {
    calculation_id: v.calculation_id,
    items,
    next_sequence: v.next_sequence as string | null
  };
}
function contextPageOf(value: unknown) {
  const v = object(value);
  exact(v, ['profile_id', 'session_id', 'items', 'next_sequence']);
  if (v.profile_id !== 'P11_RENTAL_GAP_CONTEXT_PAGE_1' || !id(v.session_id) || !Array.isArray(v.items) || v.items.length > 20) fail();
  const items = v.items.map(gapContextOf);
  if (items.some(x => x.scope.session_id !== v.session_id) || v.next_sequence !== null && (!items.length || v.next_sequence !== items[items.length - 1].left_sequence)) fail();
  return {
    session: v.session_id,
    items,
    next: v.next_sequence as string | null
  };
}
interface Pending {
  profile: string;
  owner: string;
  base: string;
  session: string;
  method: 'POST';
  path: string;
  body: unknown;
  key: string;
}
interface GapState {
  session: string;
  contexts: GapContext[];
  next: string | null;
  view: GapView | null;
  busy: boolean;
  pending: boolean;
  error: string;
  notice: string;
}
const initial = (): GapState => ({
  session: '',
  contexts: [],
  next: null,
  view: null,
  busy: false,
  pending: false,
  error: '',
  notice: ''
});
function pendingOf(value: unknown): Pending {
  const v = object(value);
  exact(v, ['profile', 'owner', 'base', 'session', 'method', 'path', 'body', 'key']);
  if (v.profile !== 'P11_RENTAL_GAP_COMMAND_1' || !id(v.owner) || typeof v.base !== 'string' || !id(v.session) || v.method !== 'POST' || typeof v.path !== 'string' || typeof v.key !== 'string' || !/^cmd_[A-Za-z0-9_-]{1,120}$/.test(v.key)) fail();
  if (v.path === '/rental-sessions/' + v.session + '/gap-verifications') {
    const b = gapBundleOf(v.body);
    if (b.statement.context.scope.session_id !== v.session || b.independent_record.authority_id !== v.owner) fail();
  } else {
    if (!/^\/admin\/rental-gap-verifications\/[A-Za-z][A-Za-z0-9_-]{2,127}\/(review|revoke)$/.test(v.path)) fail();
    const b = object(v.body);
    exact(b, ['expected_version', 'bundle_sha256', 'decision', 'reason_code', 'records_reviewed']);
    if (!hash(b.bundle_sha256) || typeof b.records_reviewed !== 'boolean' || !(v.path.endsWith('/review') && b.expected_version === 1 && (b.decision === 'APPROVED' && b.records_reviewed && b.reason_code === 'INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED' || b.decision === 'REJECTED' && b.reason_code === 'INDEPENDENT_GAP_RECORDS_INSUFFICIENT') || v.path.endsWith('/revoke') && b.expected_version === 2 && b.decision === 'REVOKED' && b.reason_code === 'GAP_RECORD_QUALIFICATION_WITHDRAWN')) fail();
  }
  return v as unknown as Pending;
}
export class RentalGapFlow {
  private state = initial();
  private epoch = 0;
  private listeners = new Set<() => void>();
  private off: () => void;
  constructor(private client: ControlClient, private storage: Storage, private random: SecureBytes) {
    const existing = () => {
      const owner = client.current()?.profile.user_id;
      if (!owner) return false;
      try {
        return storage.get('rental-gap-pending:' + owner) !== null;
      } catch {
        return true;
      }
    };
    this.state.pending = existing();
    this.off = client.onSessionChange(() => {
      this.epoch++;
      this.state = {
        ...initial(),
        pending: existing()
      };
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
  private update(p: Partial<GapState>) {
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
    if (e !== this.epoch || owner !== this.client.current()?.profile.user_id) throw new ApiError('UNAUTHENTICATED', 401);
  }
  private stored(owner: string) {
    const raw = this.storage.get('rental-gap-pending:' + owner);
    if (raw === null) return null;
    if (raw.length > 32768) fail();
    const p = pendingOf(JSON.parse(raw));
    if (p.owner !== owner || p.base !== this.client.base) fail();
    return p;
  }
  private async work(fn: (e: number, owner: string) => Promise<void>) {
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
        pending: !!this.stored(owner)
      });
      await fn(e, owner);
    } catch (error) {
      if (e === this.epoch) this.update({
        error: errorText(error)
      });
    } finally {
      if (e === this.epoch) {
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
  async contexts(session: string, next = false) {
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
      const cursor = next ? this.state.next : null;
      if (next && cursor === null) return;
      const page = await this.client.request('GET', '/rental-sessions/' + session + '/gaps' + (cursor !== null ? '?after_sequence=' + cursor : ''), contextPageOf);
      this.current(e, o);
      if (page.session !== session || cursor !== null && page.items.some(x => gapCounter(x.left_sequence) <= gapCounter(cursor))) fail();
      this.update({
        contexts: page.items,
        next: page.next
      });
    });
  }
  async read(session: string, idValue: string) {
    if (!id(session) || !id(idValue) || this.state.busy) return;
    if (session !== this.state.session) {
      this.epoch++;
      this.state = {
        ...initial(),
        session
      };
      this.emit();
    }
    await this.work(async (e, o) => {
      const view = await this.client.request('GET', '/rental-sessions/' + session + '/gap-verifications/' + idValue, gapViewOf);
      this.current(e, o);
      if (view.session_id !== session || view.verification_id !== idValue) fail();
      this.update({
        view
      });
    });
  }
  private async send(e: number, o: string, p: Pending) {
    this.current(e, o);
    const original = JSON.stringify(p);
    if (this.storage.get('rental-gap-pending:' + o) !== original) throw new Error('补证操作未能保存，未提交。');
    try {
      const v = await this.client.request('POST', p.path, gapViewOf, p.body, p.key);
      this.current(e, o);
      if (v.session_id !== p.session) throw new ApiError('INVALID_RESPONSE', 200, true);
      if (p.path.endsWith('/gap-verifications')) {
        const b = gapBundleOf(p.body);
        if (v.verification_id !== b.statement.verification_id || v.bundle_sha256 !== meterDigest(b) || v.version !== 1 || v.state !== 'PENDING') throw new ApiError('INVALID_RESPONSE', 200, true);
      } else {
        const b = object(p.body),
          parts = p.path.split('/');
        if (v.verification_id !== parts[3] || v.bundle_sha256 !== b.bundle_sha256 || v.version !== Number(b.expected_version) + 1 || v.state !== b.decision) throw new ApiError('INVALID_RESPONSE', 200, true);
      }
      this.update({
        view: v,
        notice: '原空档记录操作已确认；重新生成整会话账单后核对影响。'
      });
      if (this.storage.get('rental-gap-pending:' + o) === original) this.storage.remove('rental-gap-pending:' + o);
    } catch (error) {
      if (e === this.epoch && error instanceof ApiError && !error.uncertain && error.status >= 400 && error.status < 500 && ![401, 403, 429].includes(error.status) && this.storage.get('rental-gap-pending:' + o) === original) this.storage.remove('rental-gap-pending:' + o);
      throw error;
    }
  }
  private async command(e: number, o: string, session: string, path: string, body: unknown) {
    let p = this.stored(o);
    if (p) {
      if (p.session !== session || p.path !== path || JSON.stringify(p.body) !== JSON.stringify(body)) throw Error('先恢复原空档操作；未知结果不能换键重建。');
    } else {
      const key = await newKey(this.random);
      this.current(e, o);
      p = pendingOf({
        profile: 'P11_RENTAL_GAP_COMMAND_1',
        owner: o,
        base: this.client.base,
        session,
        method: 'POST',
        path,
        body: JSON.parse(JSON.stringify(body)),
        key
      });
      this.storage.set('rental-gap-pending:' + o, JSON.stringify(p));
    }
    await this.send(e, o, p);
  }
  async submit(text: string, confirmed: boolean, expectedSession?: string) {
    if (!confirmed || text.length > 24576) return;
    await this.work(async (e, o) => {
      const b = gapBundleOf(JSON.parse(text));
      if (b.independent_record.authority_id !== o) throw new ApiError('FORBIDDEN', 403);
      const session = b.statement.context.scope.session_id;
      if (expectedSession !== undefined && session !== expectedSession) throw new ApiError('INVALID_REQUEST', 400);
      if (this.state.session !== session) {
        this.state = {
          ...initial(),
          session,
          busy: true
        };
        this.emit();
      }
      await this.command(e, o, session, '/rental-sessions/' + session + '/gap-verifications', b);
    });
  }
  async decide(decision: 'APPROVED' | 'REJECTED' | 'REVOKED', confirmed: boolean) {
    const v = this.state.view;
    if (!confirmed || !v || (decision === 'REVOKED' ? v.version !== 2 : v.state !== 'PENDING')) return;
    await this.work(async (e, o) => {
      if (o === v.source.authority_id || decision !== 'REVOKED' && o !== v.source.reviewer_id) throw new ApiError('FORBIDDEN', 403);
      const reason = decision === 'APPROVED' ? 'INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED' : decision === 'REJECTED' ? 'INDEPENDENT_GAP_RECORDS_INSUFFICIENT' : 'GAP_RECORD_QUALIFICATION_WITHDRAWN';
      await this.command(e, o, v.session_id, '/admin/rental-gap-verifications/' + v.verification_id + (decision === 'REVOKED' ? '/revoke' : '/review'), {
        expected_version: v.version,
        bundle_sha256: v.bundle_sha256,
        decision,
        reason_code: reason,
        records_reviewed: decision === 'APPROVED'
      });
    });
  }
  async recover() {
    await this.work(async (e, o) => {
      const p = this.stored(o);
      if (!p) return;
      if (this.state.session !== p.session) {
        this.state = {
          ...initial(),
          session: p.session,
          busy: true,
          pending: true
        };
        this.emit();
      }
      await this.send(e, o, p);
    });
  }
}
