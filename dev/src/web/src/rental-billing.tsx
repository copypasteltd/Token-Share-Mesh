import { useEffect, useState, useSyncExternalStore } from 'react';
import { type AppModel, rentalBillStates, rentalNanoHours, yuan, rateText } from '@tsm/core';
export function RentalBillingPanel({
  model
}: {
  model: AppModel;
}) {
  const f = model.rentalBilling,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    user = model.client.current();
  const [session, setSession] = useState(''),
    [confirmed, setConfirmed] = useState(false);
  useEffect(() => {
    setSession('');
    setConfirmed(false);
  }, [user?.session_id]);
  useEffect(() => setConfirmed(false), [s.bill?.calculation_id, s.bill?.original_history_current, s.bill?.buyer_decision?.decision_id, s.reviewComplete, s.sessionVersion, session]);
  if (!user) return null;
  const bill = s.bill,
    h = bill?.summary,
    buyer = h?.scope.buyer_id === user.profile.user_id;
  return <section className='white-panel' aria-label='整会话小时账单'><h2>整会话小时账单</h2><p>按原会话完整历史累计可用时长并统一取整。未知时段继续待核验，预算仍保留；接受账单与实际退款、卖家到账分别处理。</p>
 <label className='field'>原租赁会话号<input value={session} maxLength={128} onChange={e => setSession(e.target.value)} /></label><button className='button' disabled={s.busy || !session} onClick={() => void f.load(session)}>读取原会话账单</button>
 {s.error && <p role='alert'>{s.error}</p>}{s.notice && <p role='status'>{s.notice}</p>}{s.pending && <div className='notice'><p>一笔原账单操作结果待确认，请保留原参数恢复。</p><button className='button' disabled={s.busy} onClick={() => void f.recover()}>恢复原账单操作</button></div>}
 {s.session && <><p>当前原会话版本 {s.sessionVersion || '待核对'}</p><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />已核对本次操作的原会话、计量状态和金额；计算仅保存快照，接受只确认本人的完整小时账单。</label><button className='button' disabled={s.busy || s.pending || session !== s.session || !confirmed || !s.sessionVersion || !!bill?.buyer_decision?.billing} onClick={() => void f.calculate(confirmed)}>按当前完整历史生成新计算</button></>}
 {bill && h && <><h3>{bill.buyer_decision ? bill.buyer_decision.decision === 'ACCEPT' ? '账单已接受' : '账单有异议' : rentalBillStates[h.state]}</h3><p className='break'>原卖家 {h.scope.seller_id} · 原设备 {h.scope.device_id} · 资源代数 {h.scope.resource_lock_generation}</p><p className='break'>计算 {bill.calculation_id} / 修订 {bill.revision}</p><dl className='facts'><dt>小时单价</dt><dd>{rateText(h.price.hour_rate!)} / 小时</dd><dt>预算上限</dt><dd>{yuan(h.confirmed_budget_fen)}</dd><dt>已付原价款</dt><dd>{yuan(h.paid_fen)}</dd><dt>核实可用时长</dt><dd>{rentalNanoHours(h.available_ns)} 小时</dd><dt>故障时长</dt><dd>{rentalNanoHours(h.fault_ns)} 小时</dd><dt>未知时长</dt><dd>{rentalNanoHours(h.unknown_ns)} 小时</dd><dt>其中未报告空档</dt><dd>{rentalNanoHours(h.unreported_ns)} 小时</dd><dt>{bill.buyer_decision?.decision === 'ACCEPT' ? '已接受费用' : '当前计算金额'}</dt><dd>{h.charge_fen === undefined ? '证据不足，金额未定' : yuan(h.charge_fen)}</dd><dt>待退金额</dt><dd>{bill.buyer_decision?.billing ? yuan(bill.buyer_decision.billing.refund_due_fen) : h.refund_fen === undefined ? '完整计量未定' : yuan(h.refund_fen) + '，须先确认账单'}</dd></dl>
 {!bill.original_history_current && !bill.buyer_decision && <p className='notice'>原历史或资格已变化，请刷新会话并重新计算后确认。</p>}
 {bill.buyer_decision && <p className='notice'>{bill.buyer_decision.decision === 'ACCEPT' ? '本人已接受本份账单；实际退款、渠道到账与物理清理另行核对。' : '本人已拒绝本份账单，预算仍持有，请补证或走争议流程。'}</p>}
 {h.gap_fault_ns !== undefined && <p>其中空档已核实故障 {rentalNanoHours(h.gap_fault_ns)} 小时；未补证部分继续未知。</p>}
 <h3>完整计算历史核对</h3><p>已核对 {s.reviewed} / {h.candidate_count} 条候选。每页替换展示，完整链核对结束后才能接受。</p>{s.items.map(item => <article key={item.sequence}><p className='break'>候选 {item.sequence} · {item.interval_id} · {item.verification_state}</p><p>{item.starts_at} — {item.ends_at}</p><p>可用 {rentalNanoHours(String(item.available_ns))} 小时 · 故障 {rentalNanoHours(String(item.fault_ns))} 小时 · 未知 {rentalNanoHours(String(item.unknown_ns))} 小时</p></article>)}<p>空档补证已核对 {s.gapReviewed} / {h.gap_count ?? 0} 条。</p>{s.gapItems.map(item => <article key={item.sequence}><p>原空档补证 {item.sequence} · {item.verification_state}</p><p>{item.context.starts_at} — {item.context.ends_at}</p><p>已核实故障 {rentalNanoHours(item.fault_ns)} 小时 · 仍未知 {rentalNanoHours(item.unknown_ns)} 小时</p></article>)}{!s.reviewComplete && <button className='button' disabled={s.busy} onClick={() => void f.nextPage()}>{s.gapComplete ? '核对下一页设备报告' : '核对下一页空档补证'}</button>}{s.reviewComplete && <p role='status'>整份原计算历史摘要链已核对。</p>}
 {buyer && !bill.buyer_decision && <div><button className='button primary' disabled={s.busy || s.pending || session !== bill.session_id || !confirmed || !s.reviewComplete || !bill.original_history_current || h.state !== 'PENDING_BUYER'} onClick={() => void f.decide(true, confirmed)}>接受本人完整小时账单</button><button className='button' disabled={s.busy || s.pending || session !== bill.session_id || !confirmed || !s.reviewComplete} onClick={() => void f.decide(false, confirmed)}>时长有异议，拒绝本份计算</button></div>}
 <p className='caption break'>历史摘要 {h.history_sha256} · 核对时刻 {h.observed_at}</p></>}
 </section>;
}
