import { useEffect, useState, useSyncExternalStore } from 'react';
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
    [actor, setActor] = useState(''),
    [version, setVersion] = useState(''),
    [source, setSource] = useState(''),
    [text, setText] = useState(''),
    [confirmed, setConfirmed] = useState(false),
    [selected, setSelected] = useState('');
  useEffect(() => {
    setSession('');
    setActor('');
    setVersion('');
    setSource('');
    setText('');
    setConfirmed(false);
    setSelected('');
  }, [user?.session_id]);
  useEffect(() => {
    setConfirmed(false);
    setSelected('');
  }, [s.session, s.view?.version, s.selected?.observation_id, s.selected?.version]);
  if (!user) return null;
  const operator = user.profile.roles.includes('OPERATOR'),
    owner = user.profile.user_id;
  const approved = s.items.filter(v => v.actor_id === owner && v.state === 'APPROVED' && v.source_current && Date.parse(v.valid_until) > Date.now() && v.evidence_type === 'RENTAL_BUYER_READY');
  const decision = s.selected,
    independent = decision && ![decision.source.observer_id, decision.source.provisioned_by, decision.bundle.challenge.scope.original.buyer_id, decision.bundle.challenge.scope.original.seller_id].includes(owner);
  return <section className='white-panel' aria-label='租赁准备与双方就绪'><h2>租赁准备与双方就绪</h2><p>准备完成和连接核对不会自动计费。买方确认就绪后才开始原租赁时段；可信用量、最终费用与退款分别核对。</p>
 <label className='field'>完整租赁会话号<input value={session} maxLength={128} onChange={e => setSession(e.target.value)} /></label><button className='button' disabled={s.busy || !session} onClick={() => void flow.load(session)}>核对原准备状态</button>
 {s.error && <p role='alert'>{s.error}</p>}{s.notice && <p role='status'>{s.notice}</p>}{s.pending && <div className='notice'><p>原准备操作结果尚未确认，保留原请求后继续核对。</p><button className='button' disabled={s.busy} onClick={() => void flow.recover()}>恢复原准备操作</button></div>}
 {s.session && <p className='break'>当前原会话 {s.session}</p>}
 {s.view && <><dl className='facts'><dt>原卖家 / 原设备</dt><dd className='break'>{s.view.seller_id} / {s.view.device_id}</dd><dt>会话状态</dt><dd>{s.view.state}</dd><dt>已确认预算上限</dt><dd>{yuan(s.view.confirmed_budget_fen)}</dd><dt>开始时间</dt><dd>{s.view.started_at ? new Date(s.view.started_at).toLocaleString() : '双方尚未确认'}</dd></dl><p>预算上限不是已消费金额。未知用量和费用继续等待独立确认。</p></>}
 {operator && s.session && <><h3>独立准备观察</h3><p>签名记录只能说明原入口返回了已准备元数据，不是硬件证明或计费时段。请先在受信观察程序中核对来源、固定证书和原挑战。</p><label className='field'>预先批准的来源<select value={source} onChange={e => {
          setSource(e.target.value);
          setConfirmed(false);
        }}><option value=''>请选择</option>{s.sources.map(x => <option key={x.source_digest} value={x.source_digest} disabled={!x.current}>{x.source.source_id} · 观察者 {x.source.observer_id}</option>)}</select></label><label className='field'>本次就绪主体账号<input maxLength={128} value={actor} onChange={e => {
          setActor(e.target.value);
          setConfirmed(false);
        }} /></label><label className='field'>原会话版本<input inputMode='numeric' value={version} maxLength={10} onChange={e => {
          setVersion(e.target.value);
          setConfirmed(false);
        }} /></label><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />已核对原会话、就绪主体、来源和版本。</label><button className='button' disabled={s.busy || s.pending || !confirmed || !source || !actor || !version} onClick={() => void flow.challenge(source, actor, Number(version), confirmed)}>保存原准备挑战</button>
 {s.challenge && <details open><summary>原签名挑战 · {s.challenge.challenge_id}</summary><p>有效至 {new Date(s.challenge.expires_at).toLocaleString()}。复制到受信观察程序，过期后应重新核对原准备状态。</p><textarea aria-label='原签名准备挑战' rows={5} readOnly value={JSON.stringify(s.challenge)} /></details>}
 <label className='field'>原签名观察记录<textarea value={text} rows={5} maxLength={24576} spellCheck={false} onChange={e => setText(e.target.value)} placeholder='只粘贴观察程序生成的公开签名记录，禁止输入私钥或任务内容' /></label><button className='button' disabled={s.busy || s.pending || !confirmed || !text} onClick={() => void flow.submit(text, confirmed).then(() => {
        if (model.client.current()?.session_id === user.session_id && !flow.snapshot().pending && !flow.snapshot().error) setText('');
      })}>提交原观察记录，等待独立审核</button>
 {s.sources.map(x => <details key={x.source_digest}><summary>{x.source.source_id} · {x.current ? '当前可核对' : '来源失效或已撤销'}</summary><p className='break'>证书摘要 {x.source.endpoint_certificate_sha256}</p><p>配置批准者 {x.source.provisioned_by}</p>{![x.source.observer_id, x.source.provisioned_by].includes(owner) && <button className='button' disabled={s.busy || s.pending || !x.current} onClick={() => {
          if (window.confirm('撤销此来源将阻止相关记录用于未来就绪确认；原记录仍保留。确认撤销？')) void flow.revokeSource(x.source_digest, true);
        }}>撤销原观察来源</button>}</details>)}
 </>}
 {s.session && <><h3>原准备记录</h3>{s.items.map(v => <article key={v.observation_id}><p>{readinessStates[v.state]} · {v.evidence_type === 'RENTAL_DEVICE_READY' ? '提供方准备' : '买方连接'} · {v.actor_id}</p><button className='button' disabled={s.busy} onClick={() => void flow.open(v.observation_id)}>核对原记录</button></article>)}{s.next && <button className='button' disabled={s.busy} onClick={() => void flow.load(s.session, true)}>下一页</button>}</>}
 {decision && <article aria-label='原准备观察详情'><h3>{readinessStates[decision.state]}</h3><p className='break'>观察 {decision.observation_id} · 挑战 {decision.bundle.challenge.challenge_id}</p><p>观察者 {decision.source.observer_id}；配置批准者 {decision.source.provisioned_by}；记录有效至 {new Date(decision.valid_until).toLocaleString()}。</p><p className='break'>原设备 / 资源代数 {decision.bundle.reply.scope.original.device_id} / {decision.bundle.reply.scope.original.resource_id} / {decision.bundle.reply.scope.original.resource_lock_generation}</p><p>已准备内核 {decision.bundle.reply.engine_kind} · {decision.bundle.reply.engine_release}</p><p className='break'>记录摘要 {decision.bundle_digest}</p><p>页面核对范围与摘要；服务端重验原平台、设备和独立观察签名。</p>
 {operator && independent && <><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />已独立核对原挑战、固定证书、三份签名记录及准备截止，不据此确认硬件、用量或资金。</label>{decision.state === 'PENDING' && <><button className='button primary' disabled={s.busy || s.pending || !confirmed || !decision.source_current} onClick={() => void flow.review(true, confirmed)}>批准原准备记录</button><button className='button' disabled={s.busy || s.pending || !confirmed} onClick={() => void flow.review(false, confirmed)}>记录不足，拒绝</button></>}{['APPROVED', 'REJECTED'].includes(decision.state) && <button className='button' disabled={s.busy || s.pending || !confirmed} onClick={() => void flow.revoke(confirmed)}>撤销原准备记录</button>}</>}
 </article>}
 {s.view?.state === 'READY_WAIT_BUYER' && <><h3>买方确认原租赁就绪</h3><label className='field'>本人已审核的连接记录<select value={selected} onChange={e => {
          setSelected(e.target.value);
          setConfirmed(false);
        }}><option value=''>请选择当前原记录</option>{approved.map(v => <option key={v.observation_id} value={v.observation_id}>{v.observation_id}</option>)}</select></label><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />我已核对原卖家、设备和预算，同意从本次双方就绪确认起进入原租赁时段。</label><button className='button primary' disabled={s.busy || s.pending || !confirmed || !selected} onClick={() => void flow.confirmBuyer(selected, confirmed)}>确认本人就绪并开始原租赁时段</button></>}
 {s.view && ['RESERVED', 'PREPARING', 'READY_WAIT_BUYER', 'ACTIVE', 'FAULTED'].includes(s.view.state) && s.view.seller_id !== owner && <button className='button' disabled={s.busy || s.pending} onClick={() => {
      if (window.confirm('请求停止原租赁。实际停算、清理和退款会分别核对，确认请求停止？')) void flow.stop(true);
    }}>请求停止原租赁</button>}
 </section>;
}
