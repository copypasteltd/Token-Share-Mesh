import { useEffect,useState,useSyncExternalStore } from 'react';
import { type AppModel,type Review,type ReviewDimensions,sampleLabels,appealReasons,reviewReasonLabels,reviewFinancialLabels } from '@tsm/core';

const ratingNames={reliability:'服务稳定性',communication:'沟通体验',description_accuracy:'描述一致性'} as const;
function Rating({label,value,onChange}:{label:string;value:number;onChange:(n:number)=>void}){return <label className='field'>{label}<select value={value} onChange={e=>onChange(Number(e.target.value))}>{[1,2,3,4,5].map(n=><option key={n} value={n}>{n} 分</option>)}</select></label>;}
function Feedback({model}:{model:AppModel}){const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot);return <>{s.error&&<p role='alert'>{s.error}</p>}{s.notice&&<p role='status'>{s.notice}</p>}{s.pending&&<div className='notice'><p>有待确认评价操作，请保留原内容并恢复原操作。</p><button className='button' disabled={s.busy} onClick={()=>void flow.recover()}>恢复原评价操作</button></div>}</>;}
function History({model,review}:{model:AppModel;review:Review}){const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot),h=s.history;return <><button className='button' disabled={s.busy} onClick={()=>void flow.history(review.review_id)}>查看处理记录</button>{h?.review_id===review.review_id&&<div>{h.items.map(x=><article key={x.event_id}><p>{x.kind==='APPEAL'?'申诉':x.kind==='APPEAL_OUTCOME'?'复核结果':'处理决定'} · 版本 {x.version}</p><p>{reviewReasonLabels[x.reason_code]||'原处理说明'} · {x.statement}</p>{x.appeal_id&&<p className='break'>申诉编号 {x.appeal_id}</p>}</article>)}{h.next_cursor&&<button className='button' disabled={s.busy} onClick={()=>void flow.history(review.review_id,true)}>继续读取历史记录</button>}</div>}</>;}
function ReviewCard({model,review:r}:{model:AppModel;review:Review}){
 const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot),session=model.client.current();
 const [reason,setReason]=useState<keyof typeof appealReasons>('MODERATION_DISAGREEMENT'),[statement,setStatement]=useState('');
 useEffect(()=>{setStatement('');setReason('MODERATION_DISAGREEMENT');},[r.review_id,r.version,session?.session_id]);
 return <article><h4>{r.author_role==='BUYER'?'买方评价':'卖方评价'} · {r.rating} 分</h4><p>{sampleLabels[r.sample_class]} · {reviewFinancialLabels[r.financial_state]}{r.dispute_open?' · 争议处理中':''} · {r.state==='VISIBLE'?'公开展示':r.state==='HELD'?'待人工复核':'已停止公开展示'}</p><p>{r.comment||'本条文字当前不向此账号展示。'}</p>
  <p>{Object.entries(r.dimensions).map(([k,n])=>`${ratingNames[k as keyof ReviewDimensions]} ${n} 分`).join(' · ')}</p>{r.signals.length>0&&<p>关联信号：{r.signals.map(x=>x==='SELF_DECLARED_ASSOCIATION'?'交易方已声明关联':'30天内存在重复交易').join('、')}。信号不等于刷单结论。</p>}
  {r.last_decision&&<p>最新处理：{reviewReasonLabels[r.last_decision.reason_code]||'原处理说明'} · {r.last_decision.statement}</p>}
  <label className='field'>申诉原因<select value={reason} onChange={e=>setReason(e.target.value as keyof typeof appealReasons)}>{Object.entries(appealReasons).map(([key,label])=><option key={key} value={key}>{label}</option>)}</select></label>
  <label className='field'>补充说明（不提交生成内容或密钥）<textarea className='review-textarea' value={statement} maxLength={1000} onChange={e=>setStatement(e.target.value)} /></label>
  <button className='button' disabled={s.busy||s.pending||!statement.trim()||r.open_appeals.some(a=>a.author_id===session?.profile.user_id&&a.decision_version===r.version)} onClick={()=>void flow.appeal(r,reason,statement.trim())}>提交本版本申诉</button><History model={model} review={r}/>
 </article>;
}
export function ReviewPanel({model,order}:{model:AppModel;order:{order_id:string}}){
 const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot),session=model.client.current();
 const [rating,setRating]=useState(5),[comment,setComment]=useState(''),[dims,setDims]=useState<ReviewDimensions>({reliability:5,communication:5,description_accuracy:5}),[related,setRelated]=useState(false),[consent,setConsent]=useState(false);
 useEffect(()=>{setRating(5);setComment('');setDims({reliability:5,communication:5,description_accuracy:5});setRelated(false);setConsent(false);flow.selectOrder(order.order_id);void flow.refreshOrder();return()=>flow.selectOrder('');},[flow,order.order_id,session?.session_id]);
 if(s.order!==order.order_id)return null;
 return <section aria-label='真实交易评价'><h3>真实交易评价</h3><p>只对已确认成交和付款的原订单开放，每个交易方一单一次。测试、关联、退款和争议样本单独展示。</p>
  {s.details?.can_review&&<div><Rating label='总体体验' value={rating} onChange={setRating}/>{(Object.keys(ratingNames) as (keyof ReviewDimensions)[]).map(k=><Rating key={k} label={ratingNames[k]} value={dims[k]} onChange={n=>setDims({...dims,[k]:n})}/>)}
   <label className='field'>公开评价文字<textarea className='review-textarea' maxLength={2000} value={comment} onChange={e=>setComment(e.target.value)}/></label><p>请只描述服务体验，勿填写Prompt、生成结果、个人信息或密钥。</p>
   <label><input type='checkbox' checked={related} onChange={e=>setRelated(e.target.checked)}/>我与对方存在关联关系</label><label><input type='checkbox' checked={consent} onChange={e=>setConsent(e.target.checked)}/>我同意公开本次服务评价</label>
   <button className='button' disabled={s.busy||s.pending||!consent} onClick={()=>void flow.create(rating,comment.trim(),dims,related,consent)}>发布一次评价</button></div>}
  {s.details&&!s.details.can_review&&<p>{s.details.reason_codes.includes('ALREADY_REVIEWED')?'本账号已评价，原评价和处理记录保留。':'原订单尚不满足评价资格，请等待成交及付款事实确认。'}</p>}
  {s.details?.items.map(r=><ReviewCard key={r.review_id} model={model} review={r}/>)}<Feedback model={model}/><button className='button' disabled={s.busy} onClick={()=>void flow.refreshOrder()}>刷新评价资格</button>
 </section>;
}
export function SellerReputation({model,seller}:{model:AppModel;seller:string}){
 const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot),session=model.client.current();
 useEffect(()=>{void flow.showSeller(seller);},[flow,seller,session?.session_id]);const v=s.seller===seller?s.public:null;
 return <section aria-label='卖家服务评价'><h3>卖家服务评价</h3><p>近180天，每名买方最近一条正常成交评价参与评分；其他样本分别展示。评价不代表设备、隐私认证或收益保证。</p>
  {v&&<><strong>{v.scored_buyers?`${(v.score_hundredths/100).toFixed(2)} / 5`:'暂无参与评分的买方样本'}</strong><p>{v.scored_buyers} 名独立买方参与评分</p><p>待复核 {v.withheld_counts.HELD} 条 · 停止公开展示 {v.withheld_counts.REMOVED} 条</p><p>{Object.entries(v.sample_counts).map(([key,n])=>`${sampleLabels[key as keyof typeof sampleLabels]} ${n}`).join(' · ')}</p>
   <p>{Object.entries(v.financial_counts).map(([key,n])=>`${reviewFinancialLabels[key as keyof typeof reviewFinancialLabels]} ${n}`).join(' · ')} · 争议样本 {v.disputed_samples}</p>{v.items.map(r=><article key={r.review_id}><p>{r.rating} 分 · {sampleLabels[r.sample_class]} · {reviewFinancialLabels[r.financial_state]}{r.dispute_open?' · 争议处理中':''}</p><p>{r.comment}</p></article>)}{v.next_cursor&&<button className='button' disabled={s.busy} onClick={()=>void flow.showSeller(seller,true)}>继续读取评价</button>}</>}
  <Feedback model={model}/><button className='button' disabled={s.busy} onClick={()=>void flow.showSeller(seller)}>刷新卖家评价</button>
 </section>;
}
const reasonOptions:Record<string,string[]>={HOLD:['CONTENT_REVIEW','ASSOCIATION_REVIEW'],REMOVE:['PERSONAL_DATA','THREATS_OR_SPAM','UNRELATED_CONTENT','PROVEN_MANIPULATION'],RESTORE:['REVIEW_CLEARED','APPEAL_UPHELD'],CONFIRM:['ORIGINAL_DECISION_CONFIRMED']};
export function ReviewModerationDesk({model}:{model:AppModel}){
 const flow=model.reputation,s=useSyncExternalStore(flow.subscribe,flow.snapshot),session=model.client.current();
 const [review,setReview]=useState(''),[action,setAction]=useState('HOLD'),[reason,setReason]=useState('CONTENT_REVIEW'),[statement,setStatement]=useState(''),[appeal,setAppeal]=useState(''),[outcome,setOutcome]=useState('OVERTURNED'),[evidence,setEvidence]=useState(''),[confirm,setConfirm]=useState(false);
 useEffect(()=>{setStatement('');setAppeal('');setEvidence('');setConfirm(false);setAction('HOLD');setReason('CONTENT_REVIEW');setOutcome('OVERTURNED');},[s.selected?.review_id,s.selected?.version,session?.session_id]);
 if(!session?.profile.permission_scope_ids.includes('perm_review_moderate'))return null;const r=s.selected;
 const submit=()=>r&&flow.decide(r,{action,reason_code:reason,statement:statement.trim(),...(appeal?{appeal_id:appeal,appeal_outcome:outcome}:{}),...(reason==='PROVEN_MANIPULATION'?{decision_evidence_ref:evidence}:{})});
 return <section className='white-panel' aria-label='独立评价复核'><h2>独立评价复核</h2><p>买卖双方不能处理自己的交易；申诉复核须由不同人员处理。处理评价不改付款、退款或成交记录。</p>
  <button className='button' disabled={s.busy} onClick={()=>void flow.queue()}>读取待复核队列</button>{s.queue.map(v=><p key={v.review_id}>{v.review_id} · {v.state}<button className='button' disabled={s.busy} onClick={()=>void flow.open(v.review_id)}>核对原评价</button></p>)}{s.queueCursor&&<button className='button' disabled={s.busy} onClick={()=>void flow.queue(true)}>继续读取队列</button>}
  <label className='field'>原评价编号<input value={review} maxLength={128} onChange={e=>setReview(e.target.value)}/></label><button className='button' disabled={s.busy||!review} onClick={()=>void flow.open(review)}>读取指定原评价</button>
  {r&&<><p>{r.review_id} · 版本 {r.version} · {r.state}</p><p>{r.comment}</p><p>{r.signals.join('、')||'无已返回关联信号'}</p><History model={model} review={r}/>
   {r.open_appeals.map(a=><article key={a.appeal_id}><p>{reviewReasonLabels[a.reason_code]||'原申诉说明'} · {a.statement}</p><button className='button' onClick={()=>setAppeal(a.appeal_id)}>选择原申诉</button></article>)}
   <label className='field'>处理动作<select value={action} onChange={e=>{setAction(e.target.value);setReason(reasonOptions[e.target.value][0]);if(e.target.value==='CONFIRM')setOutcome('UPHELD');else setOutcome('OVERTURNED');setConfirm(false);}}>{[['HOLD','暂缓展示'],['REMOVE','停止公开展示'],['RESTORE','恢复展示'],['CONFIRM','确认原处理']].map(([k,label])=><option key={k} value={k}>{label}</option>)}</select></label>
   <label className='field'>解释原因<select value={reason} onChange={e=>setReason(e.target.value)}>{reasonOptions[action].map(x=><option key={x} value={x}>{reviewReasonLabels[x]||x}</option>)}</select></label><label className='field'>向双方说明<textarea className='review-textarea' maxLength={500} value={statement} onChange={e=>setStatement(e.target.value)}/></label>
   <label className='field'>原申诉编号（处理申诉时填写）<input maxLength={128} value={appeal} onChange={e=>setAppeal(e.target.value)}/></label>{appeal&&<label className='field'>申诉结论<select value={outcome} onChange={e=>setOutcome(e.target.value)}><option value='UPHELD'>维持原处理</option><option value='OVERTURNED'>改变展示处理</option></select></label>}
   {reason==='PROVEN_MANIPULATION'&&<label className='field'>独立审核通过的原关联证据编号<input value={evidence} maxLength={128} onChange={e=>setEvidence(e.target.value)}/></label>}
   <label><input type='checkbox' checked={confirm} onChange={e=>setConfirm(e.target.checked)}/>已核对原记录与处理理由</label><button className='button' disabled={s.busy||s.pending||!confirm||!statement.trim()||(action==='CONFIRM'&&!appeal)||(reason==='PROVEN_MANIPULATION'&&!evidence)} onClick={()=>void submit()}>保存本版本处理决定</button>
  </>}<Feedback model={model}/>
 </section>;
}
