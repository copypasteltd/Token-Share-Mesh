import { object, priceOf, type Price } from './contracts';
import { ApiError, ControlClient, errorText } from './client';
import { newKey, type SecureBytes, type Storage } from './auth';
import { meterDigest, meterTime, type MeterScope, type MeterSegment } from './rental-meter';
import { gapCalculationPageOf, gapTimeNS, type GapCalculationItem } from './rental-gap';
export const rentalBillStates = {
  PROVISIONAL: '运行中暂计',
  AWAITING_INDEPENDENT_EVIDENCE: '等待完整独立证据',
  PENDING_BUYER: '完整计量待本人确认'
} as const;
export interface RentalHistory {
  profile_id: string;
  scope: MeterScope;
  session_version: number;
  started_at?: string;
  upper_bound: string;
  hard_deadline_at?: string;
  observed_at: string;
  terms_refs: string[];
  price: Price;
  confirmed_budget_fen: number;
  paid_fen: number;
  funding_snapshot_sha256: string;
  candidate_count: number;
  qualified_candidate_count: number;
  last_report_sha256: string;
  available_ns: string;
  fault_ns: string;
  unknown_ns: string;
  unreported_ns: string;
  verified_billable_ms?: number;
  discarded_submillisecond_ns?: number;
  charge_fen?: number;
  refund_fen?: number;
  context_sha256: string;
  last_item_sha256: string;
  gap_count?: number;
  qualified_gap_count?: number;
  gap_fault_ns?: string;
  gap_history_sha256?: string;
  history_sha256: string;
  state: keyof typeof rentalBillStates;
  original_session_stopped: boolean;
  buyer_accepted: false;
  budget_released: false;
}
export interface RentalBilling {
  profile_id: string;
  qualification_id: string;
  final_meter_id: string;
  journal_id?: string;
  gross_fen: number;
  commission_fen: number;
  provisional_seller_fen: number;
  refund_due_fen: number;
  meaning: string;
}
export interface RentalMeterDecision {
  decision_id: string;
  calculation_id: string;
  decision: 'ACCEPT' | 'REJECT';
  reason_code: string;
  buyer_id: string;
  created_at: string;
  billing?: RentalBilling;
}
export interface RentalBill {
  profile_id: string;
  calculation_id: string;
  session_id: string;
  revision: number;
  calculation_sha256: string;
  summary: RentalHistory;
  original_history_current: boolean;
  buyer_decision?: RentalMeterDecision;
  created_at: string;
}
export interface RentalCalculationItem {
  profile_id: string;
  session_id: string;
  sequence: string;
  interval_id: string;
  report_sha256: string;
  verification_id?: string;
  verification_version?: number;
  bundle_sha256?: string;
  source_sha256?: string;
  verification_state: string;
  source_configured: boolean;
  eligible: boolean;
  starts_at: string;
  ends_at: string;
  segments: MeterSegment[];
  within_window_ns: number;
  available_ns: number;
  fault_ns: number;
  unknown_ns: number;
  previous_item_sha256: string;
}
export interface RentalCalculationPage {
  calculation_id: string;
  items: RentalCalculationItem[];
  next_sequence: string | null;
}
const PROFILE = 'P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1';
const GAP_PROFILE = 'P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2';
function fail(): never {
  throw new ApiError('INVALID_RESPONSE');
}
const id = (v: unknown): v is string => typeof v === 'string' && /^[A-Za-z][A-Za-z0-9_-]{2,127}$/.test(v);
const hash = (v: unknown): v is string => typeof v === 'string' && /^[a-f0-9]{64}$/.test(v);
const num = (v: unknown, max = Number.MAX_SAFE_INTEGER): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 && v <= max;
const exact = (v: Record<string, unknown>, required: string[], optional: string[] = []) => {
  if (required.some(k => !(k in v)) || Object.keys(v).some(k => !required.includes(k) && !optional.includes(k))) fail();
};
const counter = (v: unknown, max = 9223372036854775807n): bigint => {
  if (typeof v !== 'string' || !/^(0|[1-9][0-9]{0,18})$/.test(v)) fail();
  const n = BigInt(v);
  if (n > max) fail();
  return n;
};
const nanos = (v: unknown) => counter(v, 31536000000000000n);
const timeNS = (v: unknown): bigint => {
  if (!meterTime(v)) fail();
  const seconds = BigInt(Date.parse(v.slice(0, 19) + 'Z')) * 1000000n;
  const micro = BigInt((/\.(\d+)Z$/.exec(v)?.[1] || '').padEnd(6, '0'));
  return seconds + micro * 1000n;
};
const scopeKeys = ['session_id', 'order_id', 'buyer_id', 'seller_id', 'device_id', 'resource_id', 'resource_lock_generation', 'environment_revision', 'kernel_environment_digest', 'execution_manifest_hash'];
const ordered = (v: Record<string, unknown>, keys: string[]) => Object.fromEntries(keys.filter(k => v[k] !== undefined).map(k => [k, v[k]]));
function scopeOf(value: unknown): MeterScope {
  const v = object(value);
  exact(v, scopeKeys);
  if (scopeKeys.filter(k => !['resource_lock_generation', 'kernel_environment_digest', 'execution_manifest_hash'].includes(k)).some(k => !id(v[k])) || counter(v.resource_lock_generation) < 1n || !hash(v.kernel_environment_digest) || !hash(v.execution_manifest_hash) || v.buyer_id === v.seller_id) fail();
  return ordered(v, scopeKeys) as unknown as MeterScope;
}
function priceWire(p: Price) {
  const r = p.hour_rate!;
  return {
    price_contract_version: p.price_contract_version,
    currency: p.currency,
    unit: p.unit,
    rounding_profile: p.rounding_profile,
    hour_rate: {
      numerator_fen: r.numerator_fen,
      denominator_units: r.denominator_units
    },
    commission_bps: p.commission_bps,
    channel_cost_owner: p.channel_cost_owner,
    fee_policy_version: p.fee_policy_version
  };
}
export function rentalHistoryContext(v: RentalHistory) {
  return {
    profile_id: v.profile_id,
    scope: v.scope,
    session_version: v.session_version,
    ...(v.started_at ? {
      started_at: v.started_at
    } : {}),
    upper_bound: v.upper_bound,
    ...(v.hard_deadline_at ? {
      hard_deadline_at: v.hard_deadline_at
    } : {}),
    price: priceWire(v.price),
    confirmed_budget_fen: v.confirmed_budget_fen,
    paid_fen: v.paid_fen,
    terms_refs: v.terms_refs,
    funding_snapshot_sha256: v.funding_snapshot_sha256,
    original_session_stopped: v.original_session_stopped
  };
}
export function rentalHistorySeal(v: RentalHistory) {
  const fields = ['P11/RENTAL/COMPLETE_HISTORY/1', v.context_sha256, v.last_item_sha256, String(v.candidate_count), String(v.qualified_candidate_count), v.last_report_sha256, v.available_ns, v.fault_ns, v.unknown_ns, v.unreported_ns, v.state, String(v.verified_billable_ms ?? ''), String(v.discarded_submillisecond_ns ?? ''), String(v.charge_fen ?? ''), String(v.refund_fen ?? '')];
  if (v.profile_id === GAP_PROFILE) {
    fields[0] = 'P11/RENTAL/COMPLETE_HISTORY/2';
    fields.push(String(v.gap_count), String(v.qualified_gap_count), String(v.gap_fault_ns), String(v.gap_history_sha256));
  }
  return asciiDigest(fields.join('\n') + '\n');
}
import { sha256 } from '@noble/hashes/sha256';
function asciiDigest(text: string) {
  if (!/^[\x00-\x7f]*$/.test(text)) fail();
  const bytes = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++) bytes[i] = text.charCodeAt(i);
  return Array.from(sha256(bytes), b => b.toString(16).padStart(2, '0')).join('');
}
const summaryKeys = ['profile_id', 'scope', 'session_version', 'started_at', 'upper_bound', 'hard_deadline_at', 'observed_at', 'terms_refs', 'price', 'confirmed_budget_fen', 'paid_fen', 'funding_snapshot_sha256', 'candidate_count', 'qualified_candidate_count', 'last_report_sha256', 'available_ns', 'fault_ns', 'unknown_ns', 'unreported_ns', 'verified_billable_ms', 'discarded_submillisecond_ns', 'charge_fen', 'refund_fen', 'context_sha256', 'last_item_sha256', 'gap_count', 'qualified_gap_count', 'gap_fault_ns', 'gap_history_sha256', 'history_sha256', 'state', 'original_session_stopped', 'buyer_accepted', 'budget_released'];
export function rentalHistoryOf(value: unknown): RentalHistory {
  const v = object(value),
    optional = ['started_at', 'hard_deadline_at', 'verified_billable_ms', 'discarded_submillisecond_ns', 'charge_fen', 'refund_fen', 'gap_count', 'qualified_gap_count', 'gap_fault_ns', 'gap_history_sha256'];
  exact(v, summaryKeys.filter(k => !optional.includes(k)), optional);
  const scope = scopeOf(v.scope),
    price = priceOf(v.price);
  if (v.profile_id !== PROFILE && v.profile_id !== GAP_PROFILE || !num(v.session_version) || v.session_version < 1 || price.unit !== 'AVAILABLE_HOUR' || !id(price.fee_policy_version) || typeof v.original_session_stopped !== 'boolean' || v.buyer_accepted !== false || v.budget_released !== false || !num(v.confirmed_budget_fen) || v.confirmed_budget_fen < 1 || !num(v.paid_fen) || v.paid_fen < v.confirmed_budget_fen || !num(v.candidate_count, 65536) || !num(v.qualified_candidate_count, v.candidate_count) || ['funding_snapshot_sha256', 'last_report_sha256', 'context_sha256', 'last_item_sha256', 'history_sha256'].some(k => !hash(v[k])) || !Array.isArray(v.terms_refs) || !v.terms_refs.length || v.terms_refs.length > 128 || v.terms_refs.some(x => !id(x)) || new Set(v.terms_refs).size !== v.terms_refs.length) fail();
  const upper = timeNS(v.upper_bound),
    observed = timeNS(v.observed_at);
  if (upper > observed) fail();
  const available = nanos(v.available_ns),
    faults = nanos(v.fault_ns),
    unknown = nanos(v.unknown_ns),
    gap = nanos(v.unreported_ns);
  let elapsed = 0n;
  if (v.started_at === undefined) {
    if (v.hard_deadline_at !== undefined || v.candidate_count !== 0 || available + faults + unknown + gap !== 0n) fail();
  } else {
    const start = timeNS(v.started_at),
      hard = timeNS(v.hard_deadline_at);
    if (hard < start || hard - start > 31536000000000000n || upper < start || upper > hard) fail();
    elapsed = upper - start;
  }
  if (available + faults + unknown !== elapsed || gap > unknown || v.candidate_count === 0 && (v.last_report_sha256 !== '0'.repeat(64) || v.last_item_sha256 !== v.context_sha256)) fail();
  if (v.profile_id === GAP_PROFILE) {
    if (!num(v.gap_count, 64) || !num(v.qualified_gap_count, v.gap_count) || !hash(v.gap_history_sha256)) fail();
    const fault = nanos(v.gap_fault_ns);
    if (!v.original_session_stopped && v.gap_count !== 0 || fault > faults || v.gap_count === 0 && v.gap_history_sha256 !== v.context_sha256 || v.qualified_gap_count === 0 && fault !== 0n || v.started_at === undefined && (v.gap_count !== 0 || fault !== 0n)) fail();
    if (v.candidate_count === 0 && (unknown !== gap || faults !== fault) || v.qualified_candidate_count === 0 && (available !== 0n || faults !== fault)) fail();
  } else if (['gap_count', 'qualified_gap_count', 'gap_fault_ns', 'gap_history_sha256'].some(k => v[k] !== undefined)) fail();
  if (v.candidate_count === 0 && gap !== unknown) fail();
  if (v.profile_id === PROFILE && v.qualified_candidate_count === 0 && (available !== 0n || faults !== 0n)) fail();
  const known = (v.profile_id === PROFILE ? v.qualified_candidate_count > 0 : available + faults > 0n) || v.original_session_stopped && v.started_at === undefined && v.candidate_count === 0;
  if (!known) {
    if (v.state !== 'AWAITING_INDEPENDENT_EVIDENCE' || ['verified_billable_ms', 'discarded_submillisecond_ns', 'charge_fen', 'refund_fen'].some(k => v[k] !== undefined)) fail();
  } else {
    if (!num(v.verified_billable_ms) || BigInt(v.verified_billable_ms) !== available / 1000000n || !num(v.discarded_submillisecond_ns, 999999) || BigInt(v.discarded_submillisecond_ns) !== available % 1000000n || !num(v.charge_fen)) fail();
    const n = BigInt(v.verified_billable_ms) * BigInt(price.hour_rate!.numerator_fen),
      d = 3600000n * BigInt(price.hour_rate!.denominator_units),
      charge = (n + d - 1n) / d,
      expected = charge > BigInt(v.confirmed_budget_fen) ? BigInt(v.confirmed_budget_fen) : charge;
    if (BigInt(v.charge_fen) !== expected) fail();
    const state = v.original_session_stopped ? unknown === 0n ? 'PENDING_BUYER' : 'AWAITING_INDEPENDENT_EVIDENCE' : 'PROVISIONAL';
    if (v.state !== state || (state === 'PENDING_BUYER' ? v.refund_fen === undefined || !num(v.refund_fen) || v.refund_fen !== v.paid_fen - v.charge_fen : v.refund_fen !== undefined)) fail();
  }
  const out = {
    ...ordered(v, summaryKeys),
    scope,
    price: priceWire(price)
  } as unknown as RentalHistory;
  if (meterDigest(rentalHistoryContext(out)) !== out.context_sha256 || rentalHistorySeal(out) !== out.history_sha256) fail();
  return out;
}
export function rentalBillingOf(value: unknown): RentalBilling {
  const v = object(value);
  exact(v, ['profile_id', 'qualification_id', 'final_meter_id', 'gross_fen', 'commission_fen', 'provisional_seller_fen', 'refund_due_fen', 'meaning'], ['journal_id']);
  if (v.profile_id !== 'P11_ACCEPTED_RENTAL_HISTORY_1' || !id(v.qualification_id) || !id(v.final_meter_id) || ['gross_fen', 'commission_fen', 'provisional_seller_fen', 'refund_due_fen'].some(k => !num(v[k])) || Number(v.gross_fen) !== Number(v.commission_fen) + Number(v.provisional_seller_fen) || (Number(v.gross_fen) > 0 ? !id(v.journal_id) : v.journal_id !== undefined) || v.meaning !== 'ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE') fail();
  return v as unknown as RentalBilling;
}
export function rentalMeterDecisionOf(value: unknown): RentalMeterDecision {
  const v = object(value);
  exact(v, ['decision_id', 'calculation_id', 'decision', 'reason_code', 'buyer_id', 'created_at'], ['billing']);
  if (!id(v.decision_id) || !id(v.calculation_id) || !id(v.buyer_id) || !meterTime(v.created_at)) fail();
  if (v.decision === 'ACCEPT') {
    if (v.reason_code !== 'ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED') fail();
    v.billing = rentalBillingOf(v.billing);
  } else if (v.decision !== 'REJECT' || !['ORIGINAL_DURATION_DISPUTED', 'INDEPENDENT_EVIDENCE_DISPUTED'].includes(String(v.reason_code)) || v.billing !== undefined) fail();
  return v as unknown as RentalMeterDecision;
}
export function rentalBillOf(value: unknown): RentalBill {
  const v = object(value);
  exact(v, ['profile_id', 'calculation_id', 'session_id', 'revision', 'calculation_sha256', 'summary', 'original_history_current', 'created_at'], ['buyer_decision']);
  const summary = rentalHistoryOf(v.summary);
  if (v.profile_id !== 'P11_RENTAL_METER_CALCULATION_1' || !id(v.calculation_id) || v.session_id !== summary.scope.session_id || !num(v.revision, 128) || v.revision < 1 || v.calculation_sha256 !== meterDigest(summary) || typeof v.original_history_current !== 'boolean' || v.created_at !== summary.observed_at) fail();
  let decision: RentalMeterDecision | undefined;
  if (v.buyer_decision !== undefined) {
    decision = rentalMeterDecisionOf(v.buyer_decision);
    if (decision.calculation_id !== v.calculation_id || decision.buyer_id !== summary.scope.buyer_id || timeNS(decision.created_at) < timeNS(v.created_at)) fail();
    if (decision.billing && (summary.state !== 'PENDING_BUYER' || decision.billing.gross_fen !== summary.charge_fen || decision.billing.refund_due_fen !== summary.refund_fen || BigInt(decision.billing.commission_fen) !== BigInt(decision.billing.gross_fen) * BigInt(summary.price.commission_bps) / 10000n)) fail();
  }
  return {
    ...v,
    summary,
    ...(decision ? {
      buyer_decision: decision
    } : {})
  } as unknown as RentalBill;
}
const itemKeys = ['profile_id', 'session_id', 'sequence', 'interval_id', 'report_sha256', 'verification_id', 'verification_version', 'bundle_sha256', 'source_sha256', 'verification_state', 'source_configured', 'eligible', 'starts_at', 'ends_at', 'segments', 'within_window_ns', 'available_ns', 'fault_ns', 'unknown_ns', 'previous_item_sha256'];
export function rentalCalculationItemOf(value: unknown): RentalCalculationItem {
  const v = object(value);
  const optional = ['verification_id', 'verification_version', 'bundle_sha256', 'source_sha256'];
  exact(v, itemKeys.filter(k => !optional.includes(k)), optional);
  const begin = timeNS(v.starts_at),
    end = timeNS(v.ends_at);
  if (v.profile_id !== PROFILE && v.profile_id !== GAP_PROFILE || !id(v.session_id) || counter(v.sequence, 65536n) < 1n || !id(v.interval_id) || !hash(v.report_sha256) || !hash(v.previous_item_sha256) || typeof v.eligible !== 'boolean' || typeof v.source_configured !== 'boolean' || end <= begin || end - begin > 10000000000n || ['within_window_ns', 'available_ns', 'fault_ns', 'unknown_ns'].some(k => !num(v[k], 10000000000)) || Number(v.available_ns) + Number(v.fault_ns) + Number(v.unknown_ns) !== v.within_window_ns || BigInt(Number(v.within_window_ns)) > end - begin || !Array.isArray(v.segments) || v.segments.length > 5) fail();
  const parts = v.segments.map(x => {
    const s = object(x);
    exact(s, ['starts_at', 'ends_at', 'state']);
    if (timeNS(s.ends_at) <= timeNS(s.starts_at) || !['AVAILABLE', 'FAULT', 'UNKNOWN'].includes(String(s.state))) fail();
    return ordered(s, ['starts_at', 'ends_at', 'state']) as unknown as MeterSegment;
  });
  if (v.verification_id === undefined) {
    if (optional.some(k => v[k] !== undefined) || v.verification_state !== 'UNVERIFIED' || v.eligible || v.source_configured || parts.length) fail();
  } else if (!id(v.verification_id) || !num(v.verification_version, 3) || v.verification_version < 1 || !hash(v.bundle_sha256) || !hash(v.source_sha256) || !parts.length || parts[0].starts_at !== v.starts_at || parts[parts.length - 1].ends_at !== v.ends_at || parts.some((s, i) => i > 0 && (s.starts_at !== parts[i - 1].ends_at || s.state === parts[i - 1].state)) || !['PENDING', 'APPROVED', 'REJECTED', 'REVOKED', 'APPROVED_NOT_CURRENT'].includes(String(v.verification_state))) fail();
  if (v.verification_id !== undefined && (v.verification_state === 'PENDING' ? v.verification_version !== 1 : v.verification_state === 'REVOKED' ? v.verification_version !== 3 : v.verification_version !== 2)) fail();
  if (v.verification_state === 'APPROVED' !== v.eligible) fail();
  if (v.eligible) {
    if (!v.source_configured || v.verification_state !== 'APPROVED' || v.verification_version !== 2 || BigInt(Number(v.within_window_ns)) !== end - begin) fail();
    const sum = {
      AVAILABLE: 0n,
      FAULT: 0n,
      UNKNOWN: 0n
    };
    for (const s of parts) sum[s.state] += timeNS(s.ends_at) - timeNS(s.starts_at);
    if (BigInt(Number(v.available_ns)) !== sum.AVAILABLE || BigInt(Number(v.fault_ns)) !== sum.FAULT || BigInt(Number(v.unknown_ns)) !== sum.UNKNOWN) fail();
  } else if (v.available_ns !== 0 || v.fault_ns !== 0 || v.unknown_ns !== v.within_window_ns) fail();
  return {
    ...ordered(v, itemKeys),
    segments: parts
  } as unknown as RentalCalculationItem;
}
export function rentalCalculationPageOf(value: unknown): RentalCalculationPage {
  const v = object(value);
  exact(v, ['calculation_id', 'items', 'next_sequence']);
  if (!id(v.calculation_id) || !Array.isArray(v.items) || v.items.length > 32) fail();
  const items = v.items.map(rentalCalculationItemOf);
  if (v.next_sequence !== null && (counter(v.next_sequence, 65536n) < 1n || !items.length || v.next_sequence !== items[items.length - 1].sequence)) fail();
  return {
    calculation_id: v.calculation_id,
    items,
    next_sequence: v.next_sequence as string | null
  };
}
export function rentalNanoHours(text: string): string {
  const n = nanos(text),
    whole = n / 3600000000000n,
    fraction = n % 3600000000000n * 1000000000n / 3600000000000n;
  return whole.toString() + '.' + fraction.toString().padStart(9, '0');
}
interface Pending {
  profile: string;
  owner: string;
  base: string;
  session: string;
  kind: 'CALCULATE' | 'DECIDE';
  key: string;
  body: Record<string, unknown>;
}
function pendingOf(value: unknown): Pending {
  const v = object(value);
  exact(v, ['profile', 'owner', 'base', 'session', 'kind', 'key', 'body']);
  if (v.profile !== 'P11_RENTAL_BILL_COMMAND_1' || !id(v.owner) || !id(v.session) || typeof v.base !== 'string' || typeof v.key !== 'string' || !/^cmd_[A-Za-z0-9_-]{1,120}$/.test(v.key)) fail();
  const b = object(v.body);
  if (v.kind === 'CALCULATE') {
    exact(b, ['expected_session_version']);
    if (!num(b.expected_session_version) || b.expected_session_version < 1) fail();
  } else if (v.kind === 'DECIDE') {
    exact(b, ['calculation_id', 'expected_revision', 'calculation_sha256', 'history_sha256', 'decision', 'reason_code', 'complete_history_reviewed']);
    if (!id(b.calculation_id) || !num(b.expected_revision, 128) || b.expected_revision < 1 || !hash(b.calculation_sha256) || !hash(b.history_sha256) || b.complete_history_reviewed !== true || !(b.decision === 'ACCEPT' && b.reason_code === 'ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED' || b.decision === 'REJECT' && ['ORIGINAL_DURATION_DISPUTED', 'INDEPENDENT_EVIDENCE_DISPUTED'].includes(String(b.reason_code)))) fail();
  } else fail();
  return {
    ...v,
    body: b
  } as unknown as Pending;
}
interface State {
  session: string;
  sessionVersion: number;
  bill: RentalBill | null;
  items: RentalCalculationItem[];
  gapItems: GapCalculationItem[];
  gapReviewed: number;
  candidateComplete: boolean;
  gapComplete: boolean;
  next: string | null;
  reviewed: number;
  reviewComplete: boolean;
  busy: boolean;
  pending: boolean;
  error: string;
  notice: string;
}
const initial = (): State => ({
  session: '',
  sessionVersion: 0,
  bill: null,
  gapItems: [],
  gapReviewed: 0,
  candidateComplete: false,
  gapComplete: false,
  items: [],
  next: null,
  reviewed: 0,
  reviewComplete: false,
  busy: false,
  pending: false,
  error: '',
  notice: ''
});
export class RentalBillingFlow {
  private state = initial();
  private epoch = 0;
  private tail = '';
  private gapTail = '';
  // Only the at-most-64 gap boundaries must survive a page change. The
  // candidate chain stays streaming, including a neighbor on the next page.
  private boundaries = new Map<number, Pick<GapCalculationItem['context'], 'starts_at' | 'ends_at' | 'left_report_sha256' | 'right_report_sha256'>>();
  private gapFault = 0n;
  private gapQualified = 0;
  private lastGapEnd: bigint | null = null;
  private lastGapLeft = -1n;
  private available = 0n;
  private faults = 0n;
  private unknown = 0n;
  private covered = 0n;
  private qualified = 0;
  private lastEnd: bigint | null = null;
  private listeners = new Set<() => void>();
  private off: () => void;
  constructor(private client: ControlClient, private storage: Storage, private random: SecureBytes) {
    const existing = () => {
      const owner = client.current()?.profile.user_id;
      if (!owner) return false;
      try {
        return storage.get('rental-billing-pending:' + owner) !== null;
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
      this.resetChain();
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
  private resetChain() {
    this.tail = '';
    this.gapTail = '';
    this.boundaries.clear();
    this.gapFault = 0n;
    this.gapQualified = 0;
    this.lastGapEnd = null;
    this.lastGapLeft = -1n;
    this.available = 0n;
    this.faults = 0n;
    this.unknown = 0n;
    this.covered = 0n;
    this.qualified = 0;
    this.lastEnd = null;
  }
  dispose() {
    this.off();
    this.epoch++;
    this.state = initial();
    this.resetChain();
    this.listeners.clear();
  }
  private current(e: number, o: string) {
    if (e !== this.epoch || this.client.current()?.profile.user_id !== o) throw new ApiError('UNAUTHENTICATED', 401);
  }
  private stored(owner: string) {
    const raw = this.storage.get('rental-billing-pending:' + owner);
    if (raw === null) return null;
    if (raw.length > 4096) fail();
    const p = pendingOf(JSON.parse(raw));
    if (JSON.stringify(p) !== raw) fail();
    if (p.owner !== owner || p.base !== this.client.base) fail();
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
  private setBill(bill: RentalBill) {
    this.resetChain();
    this.tail = bill.summary.context_sha256;
    this.gapTail = bill.summary.context_sha256;
    this.update({
      bill,
      items: [],
      next: null,
      reviewed: 0,
      gapItems: [],
      gapReviewed: 0,
      candidateComplete: bill.summary.candidate_count === 0,
      gapComplete: !bill.summary.gap_count,
      reviewComplete: bill.summary.candidate_count === 0 && !bill.summary.gap_count
    });
  }
  async load(session: string) {
    if (!id(session) || this.state.busy) return;
    this.epoch++;
    this.state = {
      ...initial(),
      session
    };
    this.resetChain();
    this.emit();
    await this.work(async (e, o) => {
      const root = '/rental-sessions/' + session;
      const version = await this.client.request('GET', root, x => {
        const v = object(x);
        if (v.session_id !== session || !num(v.version) || v.version < 1) fail();
        return v.version;
      });
      this.current(e, o);
      this.update({
        sessionVersion: version
      });
      let bill: RentalBill;
      try {
        bill = await this.client.request('GET', root + '/statement', rentalBillOf);
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) {
          this.current(e, o);
          this.setBillEmpty();
          this.update({
            notice: '本会话尚无整会话计算，请显式生成。'
          });
          return;
        }
        throw error;
      }
      this.current(e, o);
      if (bill.session_id !== session) fail();
      this.setBill(bill);
      if (bill.summary.gap_count) await this.readGapPage(e, o);else if (bill.summary.candidate_count) await this.readPage(e, o);
    });
  }
  private setBillEmpty() {
    this.resetChain();
    this.update({
      bill: null,
      items: [],
      next: null,
      reviewed: 0,
      reviewComplete: false,
      gapItems: [],
      gapReviewed: 0,
      candidateComplete: false,
      gapComplete: false
    });
  }
  private async readPage(e: number, o: string) {
    const bill = this.state.bill;
    if (!bill || !this.state.gapComplete || this.state.candidateComplete) return;
    const after = String(this.state.reviewed),
      page = await this.client.request('GET', '/rental-sessions/' + bill.session_id + '/meter-calculations/' + bill.calculation_id + '/items?after_sequence=' + after, rentalCalculationPageOf);
    this.current(e, o);
    if (page.calculation_id !== bill.calculation_id || !page.items.length) fail();
    let count = this.state.reviewed,
      tail = this.tail,
      available = this.available,
      faults = this.faults,
      unknown = this.unknown,
      covered = this.covered,
      qualified = this.qualified,
      lastEnd = this.lastEnd;
    for (const item of page.items) {
      if (item.profile_id !== bill.summary.profile_id || item.session_id !== bill.session_id || Number(item.sequence) !== count + 1 || item.previous_item_sha256 !== tail || lastEnd !== null && timeNS(item.starts_at) < lastEnd || !bill.summary.started_at || timeNS(item.starts_at) < timeNS(bill.summary.started_at) || timeNS(item.ends_at) > timeNS(bill.summary.hard_deadline_at)) fail();
      const begin = timeNS(item.starts_at),
        end = timeNS(item.ends_at),
        lower = timeNS(bill.summary.started_at),
        upper = timeNS(bill.summary.upper_bound),
        a = begin < lower ? lower : begin,
        b = end > upper ? upper : end,
        window = b > a ? b - a : 0n;
      if (BigInt(item.within_window_ns) !== window) fail();
      const before = this.boundaries.get(count),
        after = this.boundaries.get(count + 1);
      if (before && (before.right_report_sha256 !== item.report_sha256 || timeNS(before.ends_at) !== (begin < upper ? begin : upper))) fail();
      if (after && (after.left_report_sha256 !== item.report_sha256 || timeNS(after.starts_at) !== end)) fail();
      tail = meterDigest(item);
      available += BigInt(item.available_ns);
      faults += BigInt(item.fault_ns);
      unknown += BigInt(item.unknown_ns);
      covered += window;
      if (item.eligible) qualified++;
      lastEnd = end;
      count++;
    }
    if (count > bill.summary.candidate_count || page.next_sequence !== null && count >= bill.summary.candidate_count || page.next_sequence === null && count !== bill.summary.candidate_count) fail();
    const done = page.next_sequence === null;
    if (done) {
      const elapsed = bill.summary.started_at ? timeNS(bill.summary.upper_bound) - timeNS(bill.summary.started_at) : 0n;
      if (page.items[page.items.length - 1].report_sha256 !== bill.summary.last_report_sha256 || tail !== bill.summary.last_item_sha256 || available !== nanos(bill.summary.available_ns) || faults !== nanos(bill.summary.fault_ns) - nanos(bill.summary.gap_fault_ns ?? '0') || qualified !== bill.summary.qualified_candidate_count || elapsed - covered - nanos(bill.summary.gap_fault_ns ?? '0') !== nanos(bill.summary.unreported_ns) || unknown + elapsed - covered - nanos(bill.summary.gap_fault_ns ?? '0') !== nanos(bill.summary.unknown_ns)) fail();
    }
    this.tail = tail;
    this.available = available;
    this.faults = faults;
    this.unknown = unknown;
    this.covered = covered;
    this.qualified = qualified;
    this.lastEnd = lastEnd;
    this.update({
      items: page.items,
      next: page.next_sequence,
      reviewed: count,
      candidateComplete: done,
      reviewComplete: done && this.state.gapComplete
    });
  }
  async nextPage() {
    await this.work((e, o) => this.state.gapComplete ? this.readPage(e, o) : this.readGapPage(e, o));
  }
  private async readGapPage(e: number, o: string) {
    const bill = this.state.bill;
    if (!bill || this.state.gapComplete) return;
    const page = await this.client.request('GET', '/rental-sessions/' + bill.session_id + '/meter-calculations/' + bill.calculation_id + '/gaps?after_sequence=' + this.state.gapReviewed, gapCalculationPageOf);
    this.current(e, o);
    if (page.calculation_id !== bill.calculation_id || !page.items.length) fail();
    let count = this.state.gapReviewed,
      tail = this.gapTail,
      fault = this.gapFault,
      qualified = this.gapQualified,
      lastEnd = this.lastGapEnd,
      lastLeft = this.lastGapLeft;
    for (const item of page.items) {
      const g = item.context,
        begin = gapTimeNS(g.starts_at),
        end = gapTimeNS(g.ends_at),
        left = BigInt(g.left_sequence);
      if (item.session_id !== bill.session_id || Number(item.sequence) !== count + 1 || item.previous_item_sha256 !== tail || JSON.stringify(g.scope) !== JSON.stringify(bill.summary.scope) || g.session_version !== bill.summary.session_version || g.started_at !== bill.summary.started_at || g.upper_bound !== bill.summary.upper_bound || g.hard_deadline_at !== bill.summary.hard_deadline_at || g.candidate_count !== String(bill.summary.candidate_count) || g.last_report_sha256 !== bill.summary.last_report_sha256 || lastEnd !== null && begin < lastEnd || left <= lastLeft) fail();
      tail = meterDigest(item);
      fault += nanos(item.fault_ns);
      if (item.eligible) qualified++;
      lastEnd = end;
      lastLeft = left;
      count++;
    }
    if (count > Number(bill.summary.gap_count) || page.next_sequence !== null && count >= Number(bill.summary.gap_count) || page.next_sequence === null && count !== bill.summary.gap_count) fail();
    const done = page.next_sequence === null;
    if (done && (tail !== bill.summary.gap_history_sha256 || fault !== nanos(bill.summary.gap_fault_ns) || qualified !== bill.summary.qualified_gap_count)) fail();
    // Do not advance a single cursor or boundary on a failed page.
    for (const {
      context: g
    } of page.items) this.boundaries.set(Number(g.left_sequence), {
      starts_at: g.starts_at,
      ends_at: g.ends_at,
      left_report_sha256: g.left_report_sha256,
      right_report_sha256: g.right_report_sha256
    });
    this.gapTail = tail;
    this.gapFault = fault;
    this.gapQualified = qualified;
    this.lastGapEnd = lastEnd;
    this.lastGapLeft = lastLeft;
    this.update({
      gapItems: page.items,
      gapReviewed: count,
      gapComplete: done,
      reviewComplete: done && this.state.candidateComplete
    });
  }
  private async command(e: number, o: string, kind: Pending['kind'], body: Record<string, unknown>, session = this.state.session) {
    this.current(e, o);
    let p = this.stored(o);
    if (p) {
      if (p.session !== session || p.kind !== kind || JSON.stringify(p.body) !== JSON.stringify(body)) throw new Error('先恢复原账单操作，未知结果不能换键重建。');
    } else {
      const key = await newKey(this.random);
      this.current(e, o);
      p = pendingOf({
        profile: 'P11_RENTAL_BILL_COMMAND_1',
        owner: o,
        base: this.client.base,
        session,
        kind,
        key,
        body: JSON.parse(JSON.stringify(body))
      });
      this.storage.set('rental-billing-pending:' + o, JSON.stringify(p));
      if (this.storage.get('rental-billing-pending:' + o) !== JSON.stringify(p)) throw new Error('账单操作未能保存，未提交。');
    }
    const original = JSON.stringify(p),
      path = '/rental-sessions/' + p.session + (p.kind === 'CALCULATE' ? '/meter-calculations' : '/meter-decision');
    let receiptReceived = false;
    try {
      if (p.kind === 'CALCULATE') {
        const v = await this.client.request('POST', path, rentalBillOf, p.body, p.key);
        this.current(e, o);
        if (v.session_id !== p.session || v.summary.session_version !== p.body.expected_session_version) throw new ApiError('INVALID_RESPONSE', 200, true);
        // Never use the original POST receipt as a statement of current authority.
        receiptReceived = true;
        const current = await this.client.request('GET', '/rental-sessions/' + p.session + '/meter-calculations/' + v.calculation_id, rentalBillOf);
        this.current(e, o);
        if (current.calculation_id !== v.calculation_id || current.session_id !== v.session_id || current.calculation_sha256 !== v.calculation_sha256 || current.revision !== v.revision) fail();
        this.setBill(current);
      } else {
        const v = await this.client.request('POST', path, rentalMeterDecisionOf, p.body, p.key);
        receiptReceived = true;
        this.current(e, o);
        if (v.calculation_id !== p.body.calculation_id || v.buyer_id !== o || v.decision !== p.body.decision || v.reason_code !== p.body.reason_code) throw new ApiError('INVALID_RESPONSE', 200, true);
        let originalBill = this.state.bill?.calculation_id === v.calculation_id ? this.state.bill : null;
        if (!originalBill) {
          originalBill = await this.client.request('GET', '/rental-sessions/' + p.session + '/meter-calculations/' + v.calculation_id, rentalBillOf);
          this.current(e, o);
        }
        if (originalBill.session_id !== p.session || originalBill.calculation_sha256 !== p.body.calculation_sha256 || originalBill.summary.history_sha256 !== p.body.history_sha256 || originalBill.revision !== p.body.expected_revision || originalBill.summary.scope.buyer_id !== o) throw new ApiError('INVALID_RESPONSE', 200, true);
        if (originalBill.buyer_decision && meterDigest(originalBill.buyer_decision) !== meterDigest(v)) fail();
        const verified = rentalBillOf({
          ...originalBill,
          buyer_decision: v
        });
        if (this.state.bill?.calculation_id === v.calculation_id) this.update({
          bill: verified
        });else this.setBill(verified);
      }
      if (this.storage.get('rental-billing-pending:' + o) === original) this.storage.remove('rental-billing-pending:' + o);
      this.update({
        notice: '原操作已确认，刷新可核对当前证据与账务。'
      });
    } catch (error) {
      if (!receiptReceived && e === this.epoch && error instanceof ApiError && !error.uncertain && error.status >= 400 && error.status < 500 && ![401, 403, 429].includes(error.status) && this.storage.get('rental-billing-pending:' + o) === original) this.storage.remove('rental-billing-pending:' + o);
      throw error;
    }
  }
  async calculate(confirmed: boolean) {
    if (!confirmed || !this.state.sessionVersion) return;
    await this.work((e, o) => this.command(e, o, 'CALCULATE', {
      expected_session_version: this.state.sessionVersion
    }));
  }
  async decide(accept: boolean, confirmed: boolean) {
    const bill = this.state.bill;
    if (!confirmed || !bill || bill.buyer_decision || !this.state.reviewComplete || accept && (!bill.original_history_current || bill.summary.state !== 'PENDING_BUYER')) return;
    await this.work(async (e, o) => {
      if (o !== bill.summary.scope.buyer_id) throw new ApiError('FORBIDDEN', 403);
      await this.command(e, o, 'DECIDE', {
        calculation_id: bill.calculation_id,
        expected_revision: bill.revision,
        calculation_sha256: bill.calculation_sha256,
        history_sha256: bill.summary.history_sha256,
        decision: accept ? 'ACCEPT' : 'REJECT',
        reason_code: accept ? 'ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED' : 'ORIGINAL_DURATION_DISPUTED',
        complete_history_reviewed: true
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
        this.resetChain();
        this.emit();
      }
      await this.command(e, o, p.kind, p.body, p.session);
    });
  }
}
