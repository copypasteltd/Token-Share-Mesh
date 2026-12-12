import { useEffect, useState, useSyncExternalStore } from 'react';
import { type AppModel } from '@tsm/core';
export function RentalGapDesk({
  model
}: {
  model: AppModel;
}) {
  const f = model.rentalGap,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    u = model.client.current();
  const [session, setSession] = useState(''),
    [id, setID] = useState(''),
    [body, setBody] = useState(''),
    [confirmed, setConfirmed] = useState(false);
  useEffect(() => {
    setSession('');
    setID('');
    setBody('');
    setConfirmed(false);
  }, [u?.session_id]);
  useEffect(() => setConfirmed(false), [s.view?.verification_id, s.view?.version, session, id, body]);
  if (!u) return null;
  const v = s.view?.session_id === session ? s.view : null,
    authority = u.profile.roles.includes('METER_AUTHORITY'),
    reviewer = u.profile.roles.includes('METER_REVIEWER');
  return <section className='white-panel' aria-label='采样空档独立补证'><h2>采样空档独立补证</h2><p>采样首尾或断线空档继续保留未知。具备预先批准资格的独立计量方可提交外部故障记录；审核只确认故障，不增加收费时长。</p><label className='field'>原会话号<input maxLength={128} value={session} onChange={e => setSession(e.target.value)} /></label><button className='button' disabled={s.busy || !session} onClick={() => void f.contexts(session)}>读取原会话空档</button>{s.error && <p role='alert'>{s.error}</p>}{s.notice && <p role='status'>{s.notice}</p>}
 {s.session === session && s.contexts.map(g => <article key={g.left_sequence}><h3>原报告 {g.left_sequence} 后的空档</h3><p>{g.starts_at} — {g.ends_at}</p><p>绑定原会话版本 {g.session_version}、{g.candidate_count} 条报告和原双方设备。</p><details><summary>复制原空档上下文供独立计量核对</summary><pre className='code'>{JSON.stringify(g)}</pre></details></article>)}{s.next !== null && <button className='button' disabled={s.busy} onClick={() => void f.contexts(session, true)}>下一页原空档</button>}
 {(authority || reviewer) && <><label className='field'>原补证编号<input value={id} maxLength={128} onChange={e => setID(e.target.value)} /></label><button className='button' disabled={s.busy || !session || !id} onClick={() => void f.read(session, id)}>读取原独立补证</button><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />已独立核对原来源资格、原空档及外部记录，明确确认本次操作。</label></>}
 {authority && <><label className='field'>原签名空档补证工件<textarea value={body} maxLength={24576} rows={7} onChange={e => setBody(e.target.value)} /></label><button className='button' disabled={s.busy || s.pending || !session || !body || !confirmed} onClick={() => void f.submit(body, confirmed, session)}>提交原独立故障补证</button></>}
 {s.pending && <button className='button' disabled={s.busy} onClick={() => void f.recover()}>恢复原空档操作</button>}
 {v && <><h3>原补证 {v.state}</h3><p className='break'>原会话 {v.session_id} · 补证 {v.verification_id} · 修订 {v.gap_revision}</p>
 <p className='break'>来源 {v.source.source_id} · 提交方 {v.submitted_by} · 审核人 {v.source.reviewer_id}</p>
 <details><summary>核对外部记录编号和摘要</summary><p className='break'>签名工件摘要 {v.bundle_sha256}</p>{v.bundle.independent_record.segments.map(part => <dl key={part.starts_at} className='facts'><dt>资源归属记录</dt><dd className='break'>{part.owner_record_ref} · {part.owner_outcome} · {part.owner_record_sha256}</dd><dt>服务端点记录</dt><dd className='break'>{part.endpoint_record_ref} · {part.endpoint_outcome} · {part.endpoint_record_sha256}</dd></dl>)}</details><p>来源资格 {v.source_current ? '当前有效' : '已失效'} · 原空档 {v.original_gap_current ? '仍匹配' : '已变化'}</p>{v.bundle.statement.segments.map((g, i) => <p key={i}>{g.starts_at} — {g.ends_at}：{g.state === 'FAULT' ? '独立记录为故障' : '仍未知'}</p>)}
 {reviewer && u.profile.user_id !== v.source.authority_id && v.state === 'PENDING' && <><button className='button primary' disabled={s.busy || s.pending || id !== '' && id !== v.verification_id || !confirmed || u.profile.user_id !== v.source.reviewer_id || !v.source_current || !v.original_gap_current} onClick={() => void f.decide('APPROVED', confirmed)}>确认独立故障记录充分</button><button className='button' disabled={s.busy || s.pending || id !== '' && id !== v.verification_id || !confirmed || u.profile.user_id !== v.source.reviewer_id} onClick={() => void f.decide('REJECTED', confirmed)}>记录不足，拒绝补证</button></>}
 {reviewer && u.profile.user_id !== v.source.authority_id && v.version === 2 && <button className='button' disabled={s.busy || s.pending || id !== '' && id !== v.verification_id || !confirmed} onClick={() => void f.decide('REVOKED', confirmed)}>撤销原补证资格</button>}<p>补证结果需重新生成整会话账单并由原买方确认；不会直接退款、结算或清理设备。</p></>}
 </section>;
}
