import { useEffect, useState, useSyncExternalStore } from 'react';
import { type AppModel, type InspectionView, inspectionStates } from '@tsm/core';
const checkLabels: Record<string, string> = {
  ORIGINAL_REQUESTS_JOINED: '原请求已停止并等待退出',
  FUTURE_STARTS_REVOKED: '未来启动权限已撤销',
  ORIGINAL_WORKSPACE_CLEARED: '原工作区残留已清理',
  ORIGINAL_CONTENT_KEYS_HANDLED: '原内容密钥已处理'
};
function Inspection({
  model,
  view: v
}: {
  model: AppModel;
  view: InspectionView;
}) {
  const f = model.rentalInspection,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    owner = model.client.current()?.profile.user_id;
  const [checked, setChecked] = useState(false);
  useEffect(() => setChecked(false), [v.inspection_id, v.version, owner]);
  const independent = !!owner && ![v.statement.observer_id, v.source.provisioned_by, v.statement.scope.original.buyer_id, v.statement.scope.original.seller_id].includes(owner);
  return <article className='finance-detail' aria-label='原清理检查工件'><h3>{inspectionStates[v.state]}</h3>
 <p className='break'>检查 {v.inspection_id} · 原报告 {v.report_id} · 证据 {v.evidence_id}</p>
 <p>人工物理检查记录，不是硬件远程证明。签名只认证记录来源；客户端核对摘要，服务端重验原签名。</p>
 <dl className='facts'><dt>原资源及代数</dt><dd className='break'>{v.statement.scope.original.resource_id} / {v.statement.scope.original.resource_lock_generation}</dd><dt>观察者</dt><dd>{v.statement.observer_id}</dd><dt>来源配置批准者</dt><dd>{v.source.provisioned_by}</dd><dt>检查记录有效期</dt><dd>{new Date(v.statement.valid_until).toLocaleString()}</dd><dt>当前来源</dt><dd>{v.source_current ? '当前配置与角色有效' : '已失效、撤销或需要核对'}</dd></dl>
 <p className='break'>原工件摘要 {v.statement.artifact_sha256}</p><p className='break'>完整检查摘要 {v.bundle_digest}</p>
 <ul>{v.artifact.checks.map(c => <li key={c.check_code}>{checkLabels[c.check_code] || c.check_code}：{c.outcome === 'CONFIRMED_CLEAR' ? '人工确认已清理' : '仍未确定'}<ul>{v.witnesses.filter(w => w.check_code === c.check_code).map(w => <li key={w.physical_record_ref} className='break'>独立物理记录 {w.physical_record_ref} · {w.observer_id} · {new Date(w.observed_at).toLocaleString()}</li>)}</ul></li>)}</ul>
 <button className='button' disabled={s.busy} onClick={() => void f.open(v.inspection_id)}>刷新原检查记录</button>
 {independent && <div><label className='disclosure'><input type='checkbox' checked={checked} onChange={e => setChecked(e.target.checked)} />我已独立核对原报告范围及上述物理记录；本次只审核这份人工检查，不确认费用、资金或硬件保密等级。</label>
 {v.state === 'PENDING' && <><button className='button primary' disabled={s.busy || s.pending || !checked || !v.source_current || v.artifact.checks.some(c => c.outcome !== 'CONFIRMED_CLEAR')} onClick={() => void f.review(true, checked)}>批准人工检查记录</button><button className='button' disabled={s.busy || s.pending || !checked} onClick={() => void f.review(false, checked)}>见证不足，拒绝记录</button></>}
 {['APPROVED', 'REJECTED'].includes(v.state) && <button className='button' disabled={s.busy || s.pending || !checked} onClick={() => void f.revoke(checked)}>撤销此检查证据，不改写旧记录</button>}</div>}
 </article>;
}
export function RentalInspectionDesk({
  model
}: {
  model: AppModel;
}) {
  const f = model.rentalInspection,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    session = model.client.current();
  const [rental, setRental] = useState(''),
    [bundle, setBundle] = useState(''),
    [observed, setObserved] = useState(false),
    [confirmed, setConfirmed] = useState(false),
    [stopped, setStopped] = useState(''),
    [residual, setResidual] = useState(''),
    [reading, setReading] = useState(false),
    [error, setError] = useState('');
  useEffect(() => {
    setRental('');
    setBundle('');
    setObserved(false);
    setConfirmed(false);
    setStopped('');
    setResidual('');
    setReading(false);
    setError('');
  }, [session?.session_id]);
  useEffect(() => {
    setConfirmed(false);
    setStopped('');
    setResidual('');
  }, [s.receipt?.report_id, s.receipt?.session.version]);
  if (!session?.profile.roles.includes('OPERATOR')) return null;
  const owner = session.profile.user_id;
  const read = async (file: File | undefined) => {
    if (!file) return;
    setReading(true);
    setError('');
    const original = session.session_id;
    try {
      if (file.size > 32768) throw new Error('检查文件超过32 KiB，未读取。');
      const text = await file.text();
      if (model.client.current()?.session_id === original) {
        setBundle(text);
        setObserved(false);
      }
    } catch {
      if (model.client.current()?.session_id === original) setError('检查文件无法有界读取，请保留原签名文件。');
    } finally {
      if (model.client.current()?.session_id === original) setReading(false);
    }
  };
  const available = s.items.filter(v => v.report_id === s.receipt?.report_id && v.state === 'APPROVED' && v.source_current && Date.parse(v.statement.valid_until) > Date.now());
  return <section className='white-panel' aria-label='独立人工清理检查工作台'><h2>独立人工清理检查</h2>
 <p>观察者、来源配置批准者与检查审核人分开。这里只保存内容无关的人工物理检查记录，不自动观测GPU，不保证高级残留不可恢复，也不是硬件远程证明。</p>
 <label className='field'>完整原租赁会话号<input value={rental} maxLength={128} onChange={e => setRental(e.target.value)} /></label>
 <button className='button' disabled={s.busy || !rental} onClick={() => void f.load(rental)}>核对原清理报告与检查</button>
 {s.error && <p role='alert'>{s.error}</p>}{error && <p role='alert'>{error}</p>}{s.notice && <p role='status'>{s.notice}</p>}
 {s.pending && <div className='notice'><p>原检查操作结果尚未确认；保留原键和正文，不换一份新记录。</p><button className='button' disabled={s.busy} onClick={() => void f.recover()}>恢复原检查操作</button></div>}
 {s.receipt && <><h3>原清理报告：{s.receipt.verification_state === 'PENDING' ? '待独立确认' : s.receipt.verification_state === 'CONFIRMED' ? '原物理槽已确认释放' : '原报告核验未通过'}</h3><p className='break'>{s.receipt.report_id} · {s.receipt.scope.resource_id} / {s.receipt.scope.resource_lock_generation}</p><p>本机清理、人工证据批准、物理槽释放和预算结算是不同状态。此处不会自动退款、计费或释放预算。</p>
 <h3>预先登记的检查来源</h3>{!s.sources.length && <p>未配置独立检查来源，不能导入证据或确认清理。</p>}{s.sources.map(x => <details key={x.source_digest}><summary>{x.source.source_id} · {x.current ? '当前有效' : '不可用于新确认'}</summary><p className='break'>摘要 {x.source_digest}</p><p>观察者 {x.source.observer_id}；配置批准者 {x.source.provisioned_by}</p>{![x.source.observer_id, x.source.provisioned_by, s.receipt!.scope.seller_id].includes(owner) && <button className='button' disabled={s.busy || s.pending || !x.current} onClick={() => {
          if (window.confirm('撤销该来源会阻止所有相关检查用于未来确认，旧记录仍保留；确认撤销？')) void f.revokeSource(x, true);
        }}>撤销原检查来源</button>}</details>)}
 {s.receipt.verification_state === 'PENDING' && <div><h3>导入本人已签名的人工检查</h3><p>先使用明确授权的 inspect-cleanup-sign 命令生成签名文件。此处只导入公有检查工件，绝不输入私钥、客户正文、路径或密钥。</p><label className='field'>原签名JSON文件<input type='file' accept='application/json,.json' disabled={reading || s.busy || s.pending} onChange={e => {
            void read(e.target.files?.[0]);
            e.target.value = '';
          }} /></label><label className='field'>原签名工件<textarea value={bundle} rows={4} maxLength={32768} onChange={e => {
            setBundle(e.target.value);
            setObserved(false);
          }} spellCheck={false} /></label><label className='disclosure'><input type='checkbox' checked={observed} onChange={e => setObserved(e.target.checked)} />我实际完成了工件声明的人工物理检查，并确认原报告、资源、代数及物理记录引用；签名不能替代事实。</label><button className='button' disabled={s.busy || s.pending || reading || !observed || !bundle} onClick={() => void f.submit(bundle, observed).then(() => {
          if (model.client.current()?.session_id === session.session_id && !f.snapshot().pending && !f.snapshot().error) {
            setBundle('');
            setObserved(false);
          }
        })}>保存原检查，等待他人审核</button></div>}
 <h3>原会话的检查记录</h3>{s.items.map(v => <article key={v.inspection_id}><p>{inspectionStates[v.state]} · {v.statement.evidence_type === 'RENTAL_WORK_STOPPED' ? '停止/撤权' : '工作区/密钥'} · {v.inspection_id}</p><button className='button' disabled={s.busy} onClick={() => void f.open(v.inspection_id)}>核对检查与见证</button></article>)}{s.next && <button className='button' disabled={s.busy} onClick={() => void f.load(s.session, true)}>下一页原检查</button>}
 {s.selected && <Inspection key={s.selected.inspection_id} model={model} view={s.selected} />}
 {s.receipt.verification_state === 'PENDING' && <div><h3>按原两类证据确认物理清理</h3><label className='field'>已审核的停止/撤权证据<select value={stopped} onChange={e => {
            setStopped(e.target.value);
            setConfirmed(false);
          }}><option value=''>请选择当前原报告证据</option>{available.filter(v => v.statement.evidence_type === 'RENTAL_WORK_STOPPED').map(v => <option key={v.evidence_id} value={v.evidence_id}>{v.evidence_id}</option>)}</select></label><label className='field'>已审核的残留清理证据<select value={residual} onChange={e => {
            setResidual(e.target.value);
            setConfirmed(false);
          }}><option value=''>请选择当前原报告证据</option>{available.filter(v => v.statement.evidence_type === 'RENTAL_RESIDUALS_CLEARED').map(v => <option key={v.evidence_id} value={v.evidence_id}>{v.evidence_id}</option>)}</select></label><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />我已核对两份当前独立证据；只确认原物理代数清理，不确认小时用量、费用、退款或预算释放。</label><button className='button primary' disabled={s.busy || s.pending || !confirmed || !stopped || !residual} onClick={() => void f.confirm(stopped, residual, confirmed)}>确认原物理槽清理，预算继续保留</button></div>}
 </>}
 </section>;
}
