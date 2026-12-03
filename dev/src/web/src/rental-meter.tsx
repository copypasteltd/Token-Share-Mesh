import { useEffect, useState, useSyncExternalStore } from 'react';
import { type AppModel, type MeterSourceItem, type IntervalView } from '@tsm/core';
const stateName: Record<string, string> = {
  PENDING: '待审核',
  APPROVED: '核验记录已批准',
  REJECTED: '记录未获批准',
  REVOKED: '已撤销',
  UNVERIFIED: '尚无独立核验',
  APPROVED_NOT_CURRENT: '已批准记录当前失效'
};
const hours = (ns: number) => (ns / 3_600_000_000_000).toLocaleString(undefined, {
  maximumFractionDigits: 9
});
function Source({
  model,
  item
}: {
  model: AppModel;
  item: MeterSourceItem;
}) {
  const f = model.rentalMeter,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    owner = model.client.current()?.profile.user_id;
  const [record, setRecord] = useState(''),
    [digest, setDigest] = useState(''),
    [checked, setChecked] = useState(false);
  useEffect(() => {
    setRecord('');
    setDigest('');
    setChecked(false);
  }, [owner, item.source_sha256, item.application?.version, item.application?.state]);
  const source = item.source,
    application = item.application;
  return <details><summary>{source.source_id} · {application ? stateName[application.state] : '尚未申请资格'} · {item.current ? '当前有效' : '不可用于新核验'}</summary>
 <dl className='facts'><dt>计量方</dt><dd>{source.authority_id}</dd><dt>独立审核人</dt><dd>{source.reviewer_id}</dd><dt>有效期</dt><dd>{new Date(source.valid_from).toLocaleString()} — {new Date(source.valid_until).toLocaleString()}</dd><dt>原资源</dt><dd className='break'>{source.resource_id}</dd></dl>
 <p className='break'>来源摘要 {item.source_sha256}</p>
 {application && <p className='break'>资格原记录 {application.qualification_record_ref} · {application.qualification_record_sha256}</p>}
 {owner === source.authority_id && !application && <><label className='field'>独立方法资格记录号<input value={record} maxLength={128} onChange={e => {
          setRecord(e.target.value);
          setChecked(false);
        }} /></label><label className='field'>该资格原记录的 SHA-256<input value={digest} maxLength={64} onChange={e => {
          setDigest(e.target.value);
          setChecked(false);
        }} /></label><label className='disclosure'><input type='checkbox' checked={checked} onChange={e => setChecked(e.target.checked)} />我已准备与设备自报分开的原所有权和端点可用性计量方法及资格材料，申请由另一位审核人核对。</label><button className='button' disabled={s.busy || s.pending || !checked || !record || !digest} onClick={() => void f.apply(item, record, digest, checked)}>申请原计量来源资格</button></>}
 {owner === source.reviewer_id && application?.state === 'PENDING' && <><label className='disclosure'><input type='checkbox' checked={checked} onChange={e => setChecked(e.target.checked)} />我已独立核对计量方法和资格原记录，确认其与设备自报分开；此操作不批准任何历史时段。</label><button className='button primary' disabled={s.busy || s.pending || !checked} onClick={() => void f.reviewSource(item, true, checked)}>批准来源资格</button><button className='button' disabled={s.busy || s.pending || !checked} onClick={() => void f.reviewSource(item, false, checked)}>材料不足，拒绝来源</button></>}
 {application && owner !== source.authority_id && model.client.current()?.profile.roles.includes('METER_REVIEWER') && <button className='button' disabled={s.busy || s.pending} onClick={() => {
      if (window.confirm('撤销来源后，相关记录将不能用于当前时长核验。原记录和审核历史仍保留。确认撤销？')) void f.revokeSource(item, true);
    }}>撤销此计量来源</button>}
 </details>;
}
function Verification({
  model,
  view: v
}: {
  model: AppModel;
  view: IntervalView;
}) {
  const f = model.rentalMeter,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    owner = model.client.current()?.profile.user_id;
  const [checked, setChecked] = useState(false);
  useEffect(() => setChecked(false), [owner, v.verification_id, v.version, v.source_current]);
  const original = v.bundle.statement.scope,
    reviewer = owner === v.source.reviewer_id && owner !== v.source.authority_id && ![original.buyer_id, original.seller_id].includes(owner || '');
  const mayWithdraw = !!owner && model.client.current()?.profile.roles.includes('METER_REVIEWER') && ![v.source.authority_id, original.buyer_id, original.seller_id].includes(owner);
  return <article className='finance-detail' aria-label='原时段独立核验'><h3>{stateName[v.state]}</h3><p className='break'>{v.verification_id} · 原候选 {v.interval_id}</p><p className='break'>原资源 {original.resource_id} / 代数 {original.resource_lock_generation}</p><p>来源当前{v.source_current ? '有效' : '不可用于计时'}。下列分段是计量记录，费用和账单接受仍需单独确认。</p>
 <p className='break'>原独立记录 {v.bundle.statement.independent_record_ref} · {v.bundle.statement.independent_record_sha256}</p>
 <div className='table-wrap'><table><caption>独立核验分段</caption><thead><tr><th>时段</th><th>结论</th><th>所有权记录</th><th>端点记录</th></tr></thead><tbody>{v.bundle.independent_record.segments.map((x, i) => <tr key={i}><td>{x.starts_at}<br />{x.ends_at}</td><td>{x.state === 'AVAILABLE' ? '可用' : x.state === 'FAULT' ? '故障' : '未知'}</td><td className='break'>{x.owner_record_ref}<br />{x.owner_record_sha256}</td><td className='break'>{x.endpoint_record_ref}<br />{x.endpoint_record_sha256}</td></tr>)}</tbody></table></div>
 {(reviewer && v.state === 'PENDING' || mayWithdraw && ['APPROVED', 'REJECTED'].includes(v.state)) && <label className='disclosure'><input type='checkbox' checked={checked} onChange={e => setChecked(e.target.checked)} />我已独立核对原候选、资源代数及每个分段的两类原记录。本次只处理这份核验，不确认收费、退款或资源释放。</label>}
 {reviewer && v.state === 'PENDING' && <><button className='button primary' disabled={s.busy || s.pending || !checked || !v.source_current} onClick={() => void f.review(true, checked)}>批准原分段核验</button><button className='button' disabled={s.busy || s.pending || !checked} onClick={() => void f.review(false, checked)}>独立记录不足，拒绝核验</button></>}
 {mayWithdraw && ['APPROVED', 'REJECTED'].includes(v.state) && <button className='button' disabled={s.busy || s.pending || !checked} onClick={() => void f.revoke(checked)}>撤销原核验，保留旧记录</button>}
 <button className='button' disabled={s.busy} onClick={() => void f.open(v.verification_id)}>刷新原核验</button></article>;
}
export function RentalMeterDesk({
  model
}: {
  model: AppModel;
}) {
  const f = model.rentalMeter,
    s = useSyncExternalStore(f.subscribe, f.snapshot),
    session = model.client.current();
  const [rental, setRental] = useState(''),
    [text, setText] = useState(''),
    [confirmed, setConfirmed] = useState(false),
    [reading, setReading] = useState(false),
    [readError, setReadError] = useState(''),
    [recordID, setRecordID] = useState('');
  useEffect(() => {
    setRental('');
    setText('');
    setConfirmed(false);
    setReading(false);
    setReadError('');
    setRecordID('');
  }, [session?.session_id]);
  useEffect(() => {
    setConfirmed(false);
    setText('');
    setRecordID('');
  }, [s.session]);
  if (!session || !session.profile.roles.some(r => ['BUYER', 'SELLER', 'OPERATOR', 'METER_AUTHORITY', 'METER_REVIEWER'].includes(r))) return null;
  const meter = session.profile.roles.includes('METER_AUTHORITY');
  const read = async (file: File | undefined) => {
    if (!file) return;
    const original = session.session_id,
      originalRental = s.session;
    setReading(true);
    setReadError('');
    try {
      if (file.size > 24576) throw new Error();
      const value = await file.text();
      if (model.client.current()?.session_id === original && f.snapshot().session === originalRental) {
        setText(value);
        setConfirmed(false);
      }
    } catch {
      if (model.client.current()?.session_id === original) setReadError('文件无法读取或超过24 KiB，请保留原签名记录。');
    } finally {
      if (model.client.current()?.session_id === original) setReading(false);
    }
  };
  return <section className='white-panel' aria-label='租赁独立计量工作台'><h2>租赁时段核验</h2><p>设备自报先作为候选保存。计量来源须事前获批，由独立审核人核对原记录后，可用分段才参与时长读取。来源或记录撤销后保留历史。</p>
 <label className='field'>原租赁会话号<input value={rental} maxLength={128} onChange={e => setRental(e.target.value)} /></label><button className='button' disabled={s.busy || !rental} onClick={() => void f.load(rental)}>读取计量来源与核验</button>
 {s.error && <p role='alert'>{s.error}</p>}{readError && <p role='alert'>{readError}</p>}{s.notice && <p role='status'>{s.notice}</p>}
 {s.pending && <div className='notice'><p>一笔原计量操作结果待确认。继续使用原键与原正文核对，不能重新创建一笔。</p><button className='button' disabled={s.busy} onClick={() => void f.recover()}>恢复原计量操作</button></div>}
 {s.session && <><h3>独立计量来源</h3>{!s.sources.length && <p>尚无适用于原资源与环境的预先配置来源，不能批准时段。</p>}{s.sources.map(item => <Source key={item.source_sha256} model={model} item={item} />)}
 {meter && <><h3>导入本人已签名的独立时段记录</h3><p>先用已配置的离线签名命令处理独立原记录。这里只接收公有元数据，不输入私钥、任务内容或凭据。</p><label className='field'>原签名文件<input type='file' accept='application/json,.json' disabled={s.busy || s.pending || reading} onChange={e => {
            void read(e.target.files?.[0]);
            e.target.value = '';
          }} /></label><label className='field'>原签名记录<textarea rows={5} maxLength={24576} value={text} spellCheck={false} onChange={e => {
            setText(e.target.value);
            setConfirmed(false);
          }} /></label><label className='disclosure'><input type='checkbox' checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />我实际核对了每个分段的独立所有权和端点记录，确认原范围与来源资格；设备自报和签名本身不能替代这些事实。</label><button className='button' disabled={s.busy || s.pending || reading || !confirmed || !text} onClick={() => void f.submit(text, confirmed).then(() => {
          if (model.client.current()?.session_id === session.session_id && !f.snapshot().error && !f.snapshot().pending) {
            setText('');
            setConfirmed(false);
          }
        })}>保存原记录，等待独立审核</button></>}
 <h3>原会话的核验历史</h3>{s.items.map(v => <article key={v.verification_id}><p>{stateName[v.state]} · {v.verification_id}</p><button className='button' disabled={s.busy} onClick={() => void f.open(v.verification_id)}>核对原分段记录</button></article>)}{s.next && <button className='button' disabled={s.busy || s.items.length >= 80} onClick={() => void f.load(s.session, true)}>下一页核验历史</button>}
 <label className='field'>直接查询原核验号<input maxLength={128} value={recordID} onChange={e => setRecordID(e.target.value)} /></label><button className='button' disabled={s.busy || !recordID} onClick={() => void f.open(recordID)}>查询原核验</button>
 {s.selected && <Verification key={s.selected.verification_id} model={model} view={s.selected} />}
 <h3>当前有效时段</h3><p>每次只展示一页候选范围。未上报空档不补时，分页数字不能拼成最终账单；费用须按完整会话统一计算。</p>
 {s.page && <><dl className='facts'><dt>本页可用</dt><dd>{hours(s.page.page_available_ns)} 小时</dd><dt>本页故障</dt><dd>{hours(s.page.page_fault_ns)} 小时</dd><dt>本页未知</dt><dd>{hours(s.page.page_unknown_ns)} 小时</dd><dt>核对时刻</dt><dd>{new Date(s.page.observed_at).toLocaleString()}</dd></dl>{s.page.items.map(i => <p key={i.interval_id} className='break'>候选 {i.sequence} · {i.interval_id} · {stateName[i.verification_state] || i.verification_state}</p>)}<button className='button' disabled={s.busy} onClick={() => void f.loadDuration(false)}>重新核对当前时段</button>{s.page.next_sequence && <button className='button' disabled={s.busy} onClick={() => void f.loadDuration(true)}>下一页时段，替换本页数字</button>}</>}
 </>}
 </section>;
}
