import { object } from './contracts';
import { ControlClient, ApiError, errorText } from './client';
import { newKey, type SecureBytes, type Storage } from './auth';

export const reputationPolicy = 'P11_TRADE_REPUTATION_1';
export const reviewConsent = 'review_public_v1';
export const sampleLabels = { QUALIFIED:'正常成交样本',SANDBOX:'测试交易样本',ASSOCIATED:'已声明关联样本',REFUND_PENDING:'退款处理中',REFUNDED:'已退款样本',DISPUTED:'争议处理中',UNVERIFIED:'事实待核对' } as const;
export const appealReasons = { PRIVACY_CONCERN:'涉及个人信息',UNRELATED_CONTENT:'与本次服务无关',ASSOCIATION_DISAGREEMENT:'关联信号需要核对',MODERATION_DISAGREEMENT:'请求复核处理决定' } as const;
export const reviewReasonLabels:Record<string,string>={CONTENT_REVIEW:'内容待人工核对',ASSOCIATION_REVIEW:'关联情况待复核',PERSONAL_DATA:'涉及个人信息',THREATS_OR_SPAM:'骚扰或垃圾内容',PROVEN_MANIPULATION:'独立证据确认操纵交易',REVIEW_CLEARED:'复核后恢复展示',APPEAL_UPHELD:'申诉后恢复展示',ORIGINAL_DECISION_CONFIRMED:'复核后维持原处理',APPEAL_EVIDENCE_CONFIRMED:'申诉证据已确认',...appealReasons};
export const reviewFinancialLabels={PAID:'原付款已确认',REFUND_PENDING:'退款结果待确认',PARTIAL_REFUND:'已确认部分退款',FULL_REFUND:'已确认全额退款',FINANCIAL_REVIEW:'资金事实待核对',UNCONFIRMED:'原付款尚未确认'} as const;
export type ReviewFinancialState=keyof typeof reviewFinancialLabels;
export type SampleClass = keyof typeof sampleLabels;
export interface ReviewDimensions { reliability:number; communication:number; description_accuracy:number }
export interface ReviewDecision { decision_id:string;version:number;actor_id:string;action:string;reason_code:string;statement:string;from_state:Review['state'];to_state:Review['state'];created_at:string }
export interface ReviewAppeal { appeal_id:string;review_id:string;decision_version:number;author_id:string;reason_code:keyof typeof appealReasons;statement:string;created_at:string }
export interface Review {
 review_id:string;order_id:string;author_id:string;subject_id:string;author_role:'BUYER'|'SELLER';version:number;
 rating:number;comment:string;dimensions:ReviewDimensions;state:'VISIBLE'|'HELD'|'REMOVED';sample_class:SampleClass;transaction_environment:'SANDBOX'|'PRODUCTION'|'UNVERIFIED';financial_state:ReviewFinancialState;dispute_open:boolean;
 signals:string[];policy_id:typeof reputationPolicy;created_at:string;last_decision?:ReviewDecision;open_appeals:ReviewAppeal[];
}
export interface OrderReviews { order_id:string;order_version:number;can_review:boolean;reason_codes:string[];policy_id:typeof reputationPolicy;visibility_consent_version:typeof reviewConsent;items:Review[] }
export interface PublicReview { review_id:string;rating:number;comment:string;dimensions:ReviewDimensions;sample_class:SampleClass;transaction_environment:'SANDBOX'|'PRODUCTION'|'UNVERIFIED';financial_state:ReviewFinancialState;dispute_open:boolean;signals:string[];created_at:string }
export interface SellerReputation { seller_id:string;policy_id:typeof reputationPolicy;window_days:180;score_hundredths:number;scored_buyers:number;sample_counts:Record<SampleClass,number>;financial_counts:Record<ReviewFinancialState,number>;withheld_counts:{HELD:number;REMOVED:number};disputed_samples:number;dimension_hundredths:ReviewDimensions;evidence_meaning:string;items:PublicReview[];next_cursor:string|null }
export interface ReviewHistoryEntry { event_id:string;kind:'DECISION'|'APPEAL'|'APPEAL_OUTCOME';version:number;action:string;reason_code:string;statement:string;appeal_id?:string;created_at:string }
interface History { review_id:string;items:ReviewHistoryEntry[];next_cursor:string|null }
interface Queue { items:Review[];next_cursor:string|null }
interface Pending { profile:'P11_REVIEW_COMMAND_1';owner:string;path:string;key:string;body:Record<string,unknown> }
interface State { order:string;details:OrderReviews|null;seller:string;public:SellerReputation|null;queue:Review[];queueCursor:string|null;selected:Review|null;history:History|null;busy:boolean;pending:boolean;error:string;notice:string }
const initial=():State=>({order:'',details:null,seller:'',public:null,queue:[],queueCursor:null,selected:null,history:null,busy:false,pending:false,error:'',notice:''});
const id=(v:unknown):v is string=>typeof v==='string' && /^[A-Za-z][A-Za-z0-9_-]{2,127}$/.test(v);
const integer=(v:unknown,min=0,max=Number.MAX_SAFE_INTEGER):v is number=>typeof v==='number' && Number.isSafeInteger(v) && v>=min && v<=max;
const time=(v:unknown):v is string=>typeof v==='string' && v.length<=64 && Number.isFinite(Date.parse(v));
const text=(v:unknown,min:number,max:number):v is string=>typeof v==='string' && [...v].length>=min && [...v].length<=max && v.trim()===v && ![...v].some(c=>{const n=c.codePointAt(0)!;return n>=0xd800&&n<=0xdfff;}) && !/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f-\u009f]/.test(v);
const one=(v:unknown,allowed:readonly string[]):v is string=>typeof v==='string'&&allowed.includes(v);
const fail=():never=>{throw new ApiError('INVALID_RESPONSE');};
function exact(v:Record<string,unknown>,keys:string[]):void { if(Object.keys(v).some(k=>!keys.includes(k)))fail(); }
function list(value:unknown,max:number):unknown[] { if(!Array.isArray(value)||value.length>max)fail();return value; }
function dimensions(value:unknown,max=5,min=1):ReviewDimensions {const v=object(value);exact(v,['reliability','communication','description_accuracy']);if(!integer(v.reliability,min,max)||!integer(v.communication,min,max)||!integer(v.description_accuracy,min,max))fail();return v as unknown as ReviewDimensions;}
function signals(value:unknown):string[]{const v=list(value,3);if(v.some(x=>!one(x,['SELF_DECLARED_ASSOCIATION','COUNTERPART_DECLARED_ASSOCIATION','REPEAT_COUNTERPART_30D']))||new Set(v).size!==v.length)fail();return v as string[];}
function sampleFacts(v:Record<string,unknown>):boolean {
 if(!one(v.transaction_environment,['SANDBOX','PRODUCTION','UNVERIFIED'])||!one(v.financial_state,Object.keys(reviewFinancialLabels))||typeof v.dispute_open!=='boolean')return false;
 if(v.sample_class==='QUALIFIED'&&(v.transaction_environment!=='PRODUCTION'||v.financial_state!=='PAID'||v.dispute_open))return false;
 if(v.sample_class==='SANDBOX'&&v.transaction_environment!=='SANDBOX'||v.sample_class==='REFUNDED'&&!one(v.financial_state,['PARTIAL_REFUND','FULL_REFUND'])||v.sample_class==='REFUND_PENDING'&&v.financial_state!=='REFUND_PENDING'||v.sample_class==='DISPUTED'&&!v.dispute_open)return false;
 return true;
}
const states=['VISIBLE','HELD','REMOVED'];
function decisionOf(value:unknown):ReviewDecision {const v=object(value);exact(v,['decision_id','version','actor_id','action','reason_code','statement','from_state','to_state','created_at']);if(!id(v.decision_id)||!integer(v.version,2,2147483646)||(v.actor_id!==''&&!id(v.actor_id))||!one(v.action,['HOLD','REMOVE','RESTORE','CONFIRM'])||!id(v.reason_code)||!text(v.statement,1,500)||!one(v.from_state,states)||!one(v.to_state,states)||!time(v.created_at))fail();return v as unknown as ReviewDecision;}
function appealOf(value:unknown):ReviewAppeal {const v=object(value);exact(v,['appeal_id','review_id','decision_version','author_id','reason_code','statement','created_at']);if(!id(v.appeal_id)||!id(v.review_id)||!id(v.author_id)||!integer(v.decision_version,1,2147483645)||!one(v.reason_code,Object.keys(appealReasons))||!text(v.statement,1,1000)||!time(v.created_at))fail();return v as unknown as ReviewAppeal;}
export function reviewOf(value:unknown):Review {
 const v=object(value);exact(v,['review_id','order_id','author_id','subject_id','author_role','version','rating','comment','dimensions','state','sample_class','transaction_environment','financial_state','dispute_open','signals','policy_id','created_at','last_decision','open_appeals']);
 if(!id(v.review_id)||!id(v.order_id)||!id(v.author_id)||!id(v.subject_id)||v.author_id===v.subject_id||!one(v.author_role,['BUYER','SELLER'])||!integer(v.version,1,2147483646)||!integer(v.rating,1,5)||!text(v.comment,0,2000)||!one(v.state,states)||!one(v.sample_class,Object.keys(sampleLabels))||!sampleFacts(v)||v.policy_id!==reputationPolicy||!time(v.created_at))fail();
 const appeals=list(v.open_appeals,10).map(appealOf), decision=v.last_decision===undefined?undefined:decisionOf(v.last_decision);
 if(appeals.some(a=>a.review_id!==v.review_id||a.decision_version>Number(v.version))||new Set(appeals.map(a=>a.appeal_id)).size!==appeals.length||decision&&decision.version!==v.version||v.version===1&&decision||Number(v.version)>1&&!decision)fail();
 return {...v,dimensions:dimensions(v.dimensions),signals:signals(v.signals),open_appeals:appeals,...(decision?{last_decision:decision}:{})} as unknown as Review;
}
export function orderReviewsOf(value:unknown):OrderReviews {
 const v=object(value);exact(v,['order_id','order_version','can_review','reason_codes','policy_id','visibility_consent_version','items']);
 const reasons=list(v.reason_codes,5);if(!id(v.order_id)||!integer(v.order_version,1,2147483646)||typeof v.can_review!=='boolean'||v.policy_id!==reputationPolicy||v.visibility_consent_version!==reviewConsent||reasons.some(r=>!one(r,['ALREADY_REVIEWED','NO_QUALIFIED_TRADE','NO_CONFIRMED_ORIGINAL_PAYMENT','FINANCIAL_FACTS_REQUIRE_REVIEW']))||v.can_review!==(reasons.length===0))fail();
 const items=list(v.items,2).map(reviewOf);if(items.some(r=>r.order_id!==v.order_id)||new Set(items.map(r=>r.author_id)).size!==items.length)fail();return {...v,items} as unknown as OrderReviews;
}
export function sellerReputationOf(value:unknown):SellerReputation {
 const v=object(value);exact(v,['seller_id','policy_id','window_days','score_hundredths','scored_buyers','sample_counts','financial_counts','withheld_counts','disputed_samples','dimension_hundredths','evidence_meaning','items','next_cursor']);
 const counts=object(v.sample_counts);exact(counts,Object.keys(sampleLabels));if(Object.keys(sampleLabels).some(k=>!integer(counts[k])))fail();
 if(!id(v.seller_id)||v.policy_id!==reputationPolicy||v.window_days!==180||!integer(v.score_hundredths,0,500)||!integer(v.scored_buyers)||v.evidence_meaning!=='SUBJECTIVE_SERVICE_ONLY_NOT_DEVICE_PRIVACY_OR_INCOME_PROOF'||v.next_cursor!==null&&!id(v.next_cursor)||Number(v.scored_buyers)>Number(counts.QUALIFIED)||(v.scored_buyers===0)!==(v.score_hundredths===0))fail();
 const financial=object(v.financial_counts);exact(financial,Object.keys(reviewFinancialLabels));if(Object.keys(reviewFinancialLabels).some(k=>!integer(financial[k])))fail();
 const withheld=object(v.withheld_counts);exact(withheld,['HELD','REMOVED']);if(!integer(withheld.HELD)||!integer(withheld.REMOVED))fail();
 const samples=Object.values(counts).reduce<number>((n,x)=>n+Number(x),0), funds=Object.values(financial).reduce<number>((n,x)=>n+Number(x),0);if(!integer(samples)||samples!==funds||!integer(v.disputed_samples,0,samples))fail();
 const dims=dimensions(v.dimension_hundredths,500,0);if(v.scored_buyers===0&&Object.values(dims).some(n=>n!==0)||Number(v.scored_buyers)>0&&Object.values(dims).some(n=>n<100)||Number(v.scored_buyers)>0&&Number(v.score_hundredths)<100)fail();
 const items=list(v.items,50).map(value=>{const r=object(value);exact(r,['review_id','rating','comment','dimensions','sample_class','transaction_environment','financial_state','dispute_open','signals','created_at']);if(!id(r.review_id)||!integer(r.rating,1,5)||!text(r.comment,0,2000)||!one(r.sample_class,Object.keys(sampleLabels))||!sampleFacts(r)||!time(r.created_at))fail();return {...r,dimensions:dimensions(r.dimensions),signals:signals(r.signals)} as unknown as PublicReview;});
 if(new Set(items.map(r=>r.review_id)).size!==items.length)fail();return {...v,sample_counts:counts,financial_counts:financial,withheld_counts:withheld,dimension_hundredths:dims,items} as unknown as SellerReputation;
}
function queueOf(value:unknown):Queue {const v=object(value);exact(v,['items','next_cursor']);if(v.next_cursor!==null&&!id(v.next_cursor))fail();return {items:list(v.items,50).map(reviewOf),next_cursor:v.next_cursor as string|null};}
function historyOf(value:unknown):History {const v=object(value);exact(v,['review_id','items','next_cursor']);if(!id(v.review_id)||v.next_cursor!==null&&!id(v.next_cursor))fail();const items=list(v.items,50).map(value=>{const h=object(value);exact(h,['event_id','kind','version','action','reason_code','statement','appeal_id','created_at']);if(!id(h.event_id)||!one(h.kind,['DECISION','APPEAL','APPEAL_OUTCOME'])||!integer(h.version,1,2147483646)||!id(h.action)||!id(h.reason_code)||!text(h.statement,1,1000)||h.appeal_id!==undefined&&!id(h.appeal_id)||!time(h.created_at))fail();return h as unknown as ReviewHistoryEntry;});return {review_id:v.review_id,items,next_cursor:v.next_cursor as string|null};}
function validatePending(p:Pending):void {
 if(p.profile!=='P11_REVIEW_COMMAND_1'||!id(p.owner)||!/^cmd_[A-Za-z0-9_-]{1,120}$/.test(p.key))throw new ApiError('INVALID_REQUEST');
 const b=object(p.body);
 if(/^\/orders\/[A-Za-z][A-Za-z0-9_-]{2,127}\/reviews$/.test(p.path)){exact(b,['expected_order_version','rating','comment','visibility_consent_version','dimensions','relationship_declared']);dimensions(b.dimensions);if(integer(b.expected_order_version,1,2147483645)&&integer(b.rating,1,5)&&text(b.comment,0,2000)&&b.visibility_consent_version===reviewConsent&&typeof b.relationship_declared==='boolean')return;}
 if(/^\/reviews\/[A-Za-z][A-Za-z0-9_-]{2,127}\/appeals$/.test(p.path)){exact(b,['expected_review_version','reason_code','statement']);if(integer(b.expected_review_version,1,2147483645)&&one(b.reason_code,Object.keys(appealReasons))&&text(b.statement,1,1000))return;}
 if(/^\/support\/reviews\/[A-Za-z][A-Za-z0-9_-]{2,127}\/decisions$/.test(p.path)){
  exact(b,['expected_review_version','action','reason_code','statement','appeal_id','appeal_outcome','decision_evidence_ref']);
  const reasons:Record<string,string[]>={HOLD:['CONTENT_REVIEW','ASSOCIATION_REVIEW'],REMOVE:['PERSONAL_DATA','THREATS_OR_SPAM','UNRELATED_CONTENT','PROVEN_MANIPULATION'],RESTORE:['REVIEW_CLEARED','APPEAL_UPHELD'],CONFIRM:['ORIGINAL_DECISION_CONFIRMED']};
  if(integer(b.expected_review_version,1,2147483645)&&text(b.statement,1,500)&&typeof b.action==='string'&&one(b.reason_code,reasons[b.action]??[])&&
   (b.appeal_id===undefined?b.appeal_outcome===undefined:id(b.appeal_id)&&one(b.appeal_outcome,['UPHELD','OVERTURNED']))&&
   (b.action!=='CONFIRM'||id(b.appeal_id)&&b.appeal_outcome==='UPHELD')&&(b.reason_code==='PROVEN_MANIPULATION'?id(b.decision_evidence_ref):b.decision_evidence_ref===undefined))return;
 }
 throw new ApiError('INVALID_REQUEST');
}
const canonical=(v:unknown):string=>JSON.stringify(v,(_k,x)=>x&&typeof x==='object'&&!Array.isArray(x)?Object.fromEntries(Object.entries(x).sort(([a],[b])=>a.localeCompare(b))):x);

export class ReputationFlow {
 private state=initial();private epoch=0;private listeners=new Set<()=>void>();private unsubscribe:()=>void;
 constructor(private client:ControlClient,private storage:Storage,private random:SecureBytes){this.unsubscribe=client.onSessionChange(()=>{this.epoch++;this.state=initial();this.emit();});}
 subscribe=(fn:()=>void)=>{this.listeners.add(fn);return()=>{this.listeners.delete(fn);};};snapshot=()=>this.state;
 private emit(){this.listeners.forEach(fn=>fn());}private update(p:Partial<State>){this.state={...this.state,...p};this.emit();}
 dispose(){this.unsubscribe();this.epoch++;this.state=initial();this.listeners.clear();}
 selectOrder(id:string){if(id!==''&&!id.match(/^[A-Za-z][A-Za-z0-9_-]{2,127}$/))return;if(id===this.state.order)return;this.epoch++;this.update({order:id,details:null,selected:null,history:null,busy:false,error:'',notice:''});}
 private current(epoch:number,owner:string){if(epoch!==this.epoch||this.client.current()?.profile.user_id!==owner)throw new ApiError('UNAUTHENTICATED',401);}
 private pending(owner:string):Pending|null {const raw=this.storage.get('review-pending:'+owner);if(raw===null)return null;if(raw.length>32768)throw new ApiError('INVALID_REQUEST');const p=object(JSON.parse(raw));exact(p,['profile','owner','path','key','body']);if(p.owner!==owner||typeof p.path!=='string')throw new ApiError('INVALID_REQUEST');validatePending(p as unknown as Pending);return p as unknown as Pending;}
 private pendingExists(owner:string){try{return !!this.pending(owner);}catch{return true;}}
 private async work(fn:(e:number,owner:string)=>Promise<void>){if(this.state.busy)return;const owner=this.client.current()?.profile.user_id;if(!owner)return;const e=this.epoch;this.update({busy:true,error:'',notice:''});try{this.update({pending:!!this.pending(owner)});await fn(e,owner);}catch(error){if(e===this.epoch)this.update({error:errorText(error)});}finally{if(e===this.epoch)this.update({busy:false,pending:this.pendingExists(owner)});}}
 async refreshOrder(){const id=this.state.order;if(!id)return;await this.work(async(e,owner)=>{const v=await this.client.request('GET','/orders/'+id+'/reviews',orderReviewsOf);this.current(e,owner);if(v.order_id!==id)throw new ApiError('INVALID_RESPONSE');this.update({details:v});});}
 async showSeller(seller:string,more=false){if(!id(seller))return;if(seller!==this.state.seller){this.epoch++;this.update({seller,public:null,busy:false,error:'',notice:''});}await this.work(async(e,owner)=>{const previous=this.state.public,after=more?previous?.next_cursor:null;if(more&&!after)return;const v=await this.client.request('GET','/sellers/'+seller+'/reputation?limit=20'+(after?'&cursor='+encodeURIComponent(after):''),sellerReputationOf);this.current(e,owner);if(v.seller_id!==seller)throw new ApiError('INVALID_RESPONSE');if(more&&previous){v.items=[...new Map([...previous.items,...v.items].map(r=>[r.review_id,r])).values()];}this.update({seller,public:v});});}
 private async command(e:number,owner:string,path:string,body:Record<string,unknown>){const candidate:Pending={profile:'P11_REVIEW_COMMAND_1',owner,path,key:'cmd_validation',body:JSON.parse(JSON.stringify(body))};validatePending(candidate);let p=this.pending(owner);if(p&&(p.path!==path||canonical(p.body)!==canonical(candidate.body)))throw new Error('存在待确认评价操作，请先恢复原操作。');if(!p){const key=await newKey(this.random);this.current(e,owner);p={...candidate,key};this.storage.set('review-pending:'+owner,JSON.stringify(p));}return this.send(e,owner,p);}
 private async send(e:number,owner:string,p:Pending){this.current(e,owner);const remove=()=>{if(this.storage.get('review-pending:'+owner)===JSON.stringify(p))this.storage.remove('review-pending:'+owner);};try{const v=await this.client.request('POST',p.path,reviewOf,p.body,p.key);this.current(e,owner);const parts=p.path.split('/');if(parts[1]==='orders'?v.order_id!==parts[2]:v.review_id!==(parts[1]==='support'?parts[3]:parts[2]))throw new ApiError('INVALID_RESPONSE',200,true);remove();this.update({selected:v,notice:'原操作已确认，评价不代表设备隐私认证或资金到账。'});return v;}catch(error){if(e===this.epoch&&error instanceof ApiError&&error.status>=400&&error.status<500&&!error.uncertain&&![401,403,429].includes(error.status))remove();throw error;}}
 async create(rating:number,comment:string,dims:ReviewDimensions,related:boolean,consented:boolean){const details=this.state.details;if(!details?.can_review||!consented)return;await this.work(async(e,owner)=>{await this.command(e,owner,'/orders/'+details.order_id+'/reviews',{expected_order_version:details.order_version,rating,comment,visibility_consent_version:reviewConsent,dimensions:dims,relationship_declared:related});});if(!this.state.pending&&!this.state.error)await this.refreshOrder();}
 async appeal(review:Review,reason:keyof typeof appealReasons,statement:string){await this.work(async(e,owner)=>{await this.command(e,owner,'/reviews/'+review.review_id+'/appeals',{expected_review_version:review.version,reason_code:reason,statement});});if(!this.state.pending&&!this.state.error)await this.refreshOrder();}
 async recover(){await this.work(async(e,owner)=>{const p=this.pending(owner);if(p)await this.send(e,owner,p);});if(this.state.order&&!this.state.pending&&!this.state.error)await this.refreshOrder();}
 async queue(more=false){await this.work(async(e,owner)=>{const after=more?this.state.queueCursor:null;if(more&&!after)return;const v=await this.client.request('GET','/support/reviews?limit=20'+(after?'&cursor='+encodeURIComponent(after):''),queueOf);this.current(e,owner);this.update({queue:more?[...new Map([...this.state.queue,...v.items].map(r=>[r.review_id,r])).values()]:v.items,queueCursor:v.next_cursor});});}
 async open(review:string){if(!id(review))return;await this.work(async(e,owner)=>{const v=await this.client.request('GET','/reviews/'+review,reviewOf);this.current(e,owner);if(v.review_id!==review)throw new ApiError('INVALID_RESPONSE');this.update({selected:v,history:null});});}
 async decide(review:Review,body:Record<string,unknown>){await this.work(async(e,owner)=>{await this.command(e,owner,'/support/reviews/'+review.review_id+'/decisions',{...body,expected_review_version:review.version});});}
 async history(review:string,more=false){if(!id(review))return;await this.work(async(e,owner)=>{const old=this.state.history,after=more&&old?.review_id===review?old.next_cursor:null;if(more&&!after)return;const v=await this.client.request('GET','/reviews/'+review+'/history?limit=20'+(after?'&cursor='+encodeURIComponent(after):''),historyOf);this.current(e,owner);if(v.review_id!==review)throw new ApiError('INVALID_RESPONSE');if(more&&old)v.items=[...new Map([...old.items,...v.items].map(h=>[h.event_id,h])).values()];this.update({history:v});});}
}
