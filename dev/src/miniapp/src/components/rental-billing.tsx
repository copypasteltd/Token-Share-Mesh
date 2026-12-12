import { useEffect, useState, useSyncExternalStore } from 'react';
import { View, Text, Input, Button, Switch } from '@tarojs/components';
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
  useEffect(() => setConfirmed(false), [s.session, s.bill?.calculation_id, s.bill?.original_history_current, s.bill?.buyer_decision?.decision_id, s.reviewComplete, s.sessionVersion, session]);
  if (!user) return null;
  const bill = s.bill,
    h = bill?.summary,
    buyer = h?.scope.buyer_id === user.profile.user_id;
  return <View className='ticket panel'><Text className='section-title'>整会话小时账单</Text><Text>完整历史统一累计取整。未知时段待核验，预算继续保留；账单接受、退款和卖家到账分别核对。</Text><Input aria-label='原租赁会话号' value={session} maxlength={128} placeholder='原租赁会话号' onInput={e => setSession(e.detail.value)} /><Button className='nb-button' disabled={s.busy || !session} onClick={() => void f.load(session)}>读取原会话账单</Button>{s.error && <Text role='alert'>{s.error}</Text>}{s.notice && <Text>{s.notice}</Text>}{s.pending && <Button className='nb-button' disabled={s.busy} onClick={() => void f.recover()}>恢复原账单操作</Button>}
 {s.session && <View><Switch checked={confirmed} onChange={e => setConfirmed(e.detail.value)} /><Text>已核对原会话、计量状态和本次金额，明确确认本人操作。</Text><Button className='nb-button' disabled={s.busy || s.pending || session !== s.session || !confirmed || !s.sessionVersion || !!bill?.buyer_decision?.billing} onClick={() => void f.calculate(confirmed)}>按完整历史生成新计算</Button></View>}
 {bill && h && <View><Text className='section-title'>{bill.buyer_decision ? bill.buyer_decision.decision === 'ACCEPT' ? '账单已接受' : '账单有异议' : rentalBillStates[h.state]}</Text><Text>原卖家 {h.scope.seller_id} · 原设备 {h.scope.device_id}</Text><Text>小时单价 {rateText(h.price.hour_rate!)} / 小时</Text><Text>预算 {yuan(h.confirmed_budget_fen)} · 已付 {yuan(h.paid_fen)}</Text><Text>核实可用 {rentalNanoHours(h.available_ns)} 小时</Text><Text>故障 {rentalNanoHours(h.fault_ns)} 小时 · 未知 {rentalNanoHours(h.unknown_ns)} 小时</Text><Text>未报告空档 {rentalNanoHours(h.unreported_ns)} 小时</Text><Text>当前计算金额 {h.charge_fen === undefined ? '待完整独立证据' : yuan(h.charge_fen)}</Text><Text>待退 {h.refund_fen === undefined ? '尚未确定' : yuan(h.refund_fen)}，实际渠道结果另核对。</Text>{!bill.original_history_current && !bill.buyer_decision && <Text>历史或来源资格已变化，请刷新并重新计算。</Text>}{bill.buyer_decision && <Text>{bill.buyer_decision.decision === 'ACCEPT' ? '本人已接受原账单，退款、到账和物理清理仍须独立确认。' : '本人已拒绝原计算，预算仍持有，等待补证或争议处理。'}</Text>}
 {h.gap_fault_ns !== undefined && <Text>空档已核实故障 {rentalNanoHours(h.gap_fault_ns)} 小时</Text>}<Text>完整历史核对 {s.reviewed} / {h.candidate_count}</Text>{s.items.map(item => <View key={item.sequence}><Text>原候选 {item.sequence} · {item.verification_state}</Text><Text>{item.starts_at} — {item.ends_at}</Text><Text>可用 {rentalNanoHours(String(item.available_ns))} 小时，故障 {rentalNanoHours(String(item.fault_ns))} 小时，未知 {rentalNanoHours(String(item.unknown_ns))} 小时</Text></View>)}<Text>空档补证核对 {s.gapReviewed} / {h.gap_count ?? 0}</Text>{s.gapItems.map(item => <View key={item.sequence}><Text>原空档补证 {item.sequence} · {item.verification_state}</Text><Text>已核实故障 {rentalNanoHours(item.fault_ns)} 小时，仍未知 {rentalNanoHours(item.unknown_ns)} 小时</Text></View>)}{!s.reviewComplete && <Button className='nb-button' disabled={s.busy} onClick={() => void f.nextPage()}>{s.gapComplete ? '核对下一页设备报告' : '核对下一页空档补证'}</Button>}{s.reviewComplete && <Text>整份原计算历史摘要链已核对。</Text>}
 {buyer && !bill.buyer_decision && <View><Button className='nb-button primary' disabled={s.busy || s.pending || session !== bill.session_id || !confirmed || !s.reviewComplete || !bill.original_history_current || h.state !== 'PENDING_BUYER'} onClick={() => void f.decide(true, confirmed)}>接受本人完整小时账单</Button><Button className='nb-button' disabled={s.busy || s.pending || session !== bill.session_id || !confirmed || !s.reviewComplete} onClick={() => void f.decide(false, confirmed)}>时长有异议，拒绝本份计算</Button></View>}
 </View>}</View>;
}
