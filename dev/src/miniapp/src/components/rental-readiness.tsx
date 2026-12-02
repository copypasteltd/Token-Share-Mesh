import { useEffect, useState, useSyncExternalStore } from 'react';
import { View, Text, Input, Button, Picker, Switch } from '@tarojs/components';
import { type AppModel, readinessStates, yuan } from '@tsm/core';
export function RentalReadinessPanel({
  model
}: {
  model: AppModel;
}) {
  const flow = model.rentalReadiness,
    s = useSyncExternalStore(flow.subscribe, flow.snapshot),
    user = model.client.current();
  const [session, setSession] = useState(''),
    [choice, setChoice] = useState(''),
    [confirmed, setConfirmed] = useState(false);
  useEffect(() => {
    setSession('');
    setChoice('');
    setConfirmed(false);
  }, [user?.session_id]);
  useEffect(() => {
    setChoice('');
    setConfirmed(false);
  }, [s.session, s.view?.version]);
  if (!user) return null;
  const approved = s.items.filter(v => v.actor_id === user.profile.user_id && v.evidence_type === 'RENTAL_BUYER_READY' && v.state === 'APPROVED' && v.source_current && Date.parse(v.valid_until) > Date.now());
  return <View className='ticket panel'><Text className='section-title'>租赁准备与双方就绪</Text><Text>准备和连接核对不会自动计费；本人确认就绪后才进入原租赁时段。用量、费用、清理和退款分别核对。</Text><Input value={session} maxlength={128} placeholder='完整原租赁会话号' onInput={e => setSession(e.detail.value)} /><Button className='nb-button' disabled={s.busy || !session} onClick={() => void flow.load(session)}>核对原准备状态</Button>
 {s.error && <Text role='alert'>{s.error}</Text>}{s.notice && <Text>{s.notice}</Text>}{s.pending && <Button className='nb-button' disabled={s.busy} onClick={() => void flow.recover()}>恢复原准备操作</Button>}
 {s.view && <View><Text>原卖家 {s.view.seller_id} · 原设备 {s.view.device_id}</Text><Text>状态 {s.view.state} · 预算上限 {yuan(s.view.confirmed_budget_fen)}</Text><Text>{s.view.started_at ? '已记录双方就绪时间 ' + s.view.started_at : '双方尚未确认，尚未开始'}</Text></View>}
 {s.items.map(v => <View key={v.observation_id}><Text>{readinessStates[v.state]} · {v.actor_id}</Text><Button className='nb-button' disabled={s.busy} onClick={() => void flow.open(v.observation_id)}>核对原观察记录</Button></View>)}{s.next && <Button className='nb-button' disabled={s.busy} onClick={() => void flow.load(s.session, true)}>下一页</Button>}
 {s.selected && <View><Text>原观察 {s.selected.observation_id}</Text><Text>原设备 {s.selected.bundle.challenge.scope.original.device_id} · 资源代数 {s.selected.bundle.challenge.scope.original.resource_lock_generation}</Text><Text>观察者 {s.selected.source.observer_id} · 审核人 {s.selected.reviewed_by || '待独立审核'}</Text><Text>记录截止 {s.selected.valid_until}</Text><Text>此记录不是硬件证明或已确认用量。私钥和任务内容留在受信程序。</Text></View>}
 {s.view?.state === 'READY_WAIT_BUYER' && <View><Picker mode='selector' range={approved.map(v => v.observation_id)} onChange={e => {
        setChoice(approved[Number(e.detail.value)]?.observation_id || '');
        setConfirmed(false);
      }}><Text>本人当前连接记录：{choice || '请选择'}</Text></Picker><View><Switch checked={confirmed} onChange={e => setConfirmed(e.detail.value)} /><Text>已核对原卖家、设备和预算，同意从本次双方就绪确认起进入原租赁时段。</Text></View><Button className='nb-button' disabled={s.busy || s.pending || !confirmed || !choice} onClick={() => void flow.confirmBuyer(choice, confirmed)}>确认本人就绪并开始原租赁</Button></View>}
 {s.view && ['RESERVED', 'PREPARING', 'READY_WAIT_BUYER', 'ACTIVE', 'FAULTED'].includes(s.view.state) && s.view.seller_id !== user.profile.user_id && <View><Switch checked={confirmed} onChange={e => setConfirmed(e.detail.value)} /><Text>确认请求停止原租赁，实际停算、清理与退款分别核对。</Text><Button className='nb-button' disabled={s.busy || s.pending || !confirmed} onClick={() => void flow.stop(confirmed)}>请求停止原租赁</Button></View>}
 </View>;
}
