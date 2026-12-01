// SOURCE_ONLY: typed DTO/recovery definitions; not executed or rendered.
import test from 'node:test';
import assert from 'node:assert/strict';
import {ReputationFlow,reviewOf,orderReviewsOf,sellerReputationOf,reputationPolicy,reviewConsent,type Review} from '../src/reputation';
import {ControlClient,ApiError,type Transport,type Response,type Request} from '../src/client';
import {type Session} from '../src/contracts';
import {type Storage} from '../src/auth';
const session:Session={session_id:'session_review',client_type:'WEB',expires_at:'2099-01-01T00:00:00Z',csrf_token:'synthetic_csrf',profile:{user_id:'user_buyer',roles:['BUYER'],permission_scope_ids:['perm_review_create','perm_review_read'],identity_state:'ACTIVE',version:1}};
const dims={reliability:4,communication:3,description_accuracy:5};
const review=(patch:Partial<Review>={}):Review=>({review_id:'review_original',order_id:'order_original',author_id:'user_buyer',subject_id:'seller_original',author_role:'BUYER',version:1,rating:4,comment:'服务体验',dimensions:dims,state:'VISIBLE',sample_class:'SANDBOX',transaction_environment:'SANDBOX',financial_state:'PAID',dispute_open:false,signals:[],policy_id:reputationPolicy,created_at:'2026-12-01T00:00:00Z',open_appeals:[],...patch});
const details=()=>({order_id:'order_original',order_version:3,can_review:true,reason_codes:[],policy_id:reputationPolicy,visibility_consent_version:reviewConsent,items:[]});
const publicPage=()=>({seller_id:'seller_original',policy_id:reputationPolicy,window_days:180,score_hundredths:0,scored_buyers:0,sample_counts:{QUALIFIED:0,SANDBOX:1,ASSOCIATED:0,REFUND_PENDING:0,REFUNDED:0,DISPUTED:0,UNVERIFIED:0},withheld_counts:{HELD:0,REMOVED:0},financial_counts:{PAID:1,REFUND_PENDING:0,PARTIAL_REFUND:0,FULL_REFUND:0,FINANCIAL_REVIEW:0,UNCONFIRMED:0},disputed_samples:0,dimension_hundredths:{reliability:0,communication:0,description_accuracy:0},evidence_meaning:'SUBJECTIVE_SERVICE_ONLY_NOT_DEVICE_PRIVACY_OR_INCOME_PROOF',items:[{review_id:'review_original',rating:4,comment:'服务体验',dimensions:dims,sample_class:'SANDBOX',transaction_environment:'SANDBOX',financial_state:'PAID',dispute_open:false,signals:[],created_at:'2026-12-01T00:00:00Z'}],next_cursor:null});
const ok=(data:unknown):Response=>({status:200,headers:{},data});
function fixture(transport:Transport){const map=new Map<string,string>();const storage:Storage={get:k=>map.get(k)??null,set:(k,v)=>{map.set(k,v);},remove:k=>{map.delete(k);}};const client=new ControlClient('',transport,'WEB');client.setSession(session);const flow=new ReputationFlow(client,storage,async n=>new Uint8Array(n).fill(17));flow.selectOrder('order_original');return {flow,client,map};}
test('review DTO rejects private fields and array-coerced authority labels',()=>{
 assert.deepEqual(reviewOf(review()),review());for(const bad of [{...review(),prompt:'private'},{...review(),author_role:['BUYER']},{...review(),signals:[['REPEAT_COUNTERPART_30D']]},{...review(),sample_class:['QUALIFIED']},{...review(),version:2}])assert.throws(()=>reviewOf(bad));
});
test('review eligibility cannot contradict reasons or retarget its returned order',()=>{
 assert.equal(orderReviewsOf(details()).can_review,true);assert.throws(()=>orderReviewsOf({...details(),reason_codes:['NO_QUALIFIED_TRADE']}));assert.throws(()=>orderReviewsOf({...details(),items:[review({order_id:'order_other'})]}));
});
test('sandbox samples cannot masquerade as independent scored production buyers',()=>{
 const p=publicPage();assert.equal(sellerReputationOf(p).scored_buyers,0);assert.throws(()=>sellerReputationOf({...p,scored_buyers:1,score_hundredths:400}));assert.throws(()=>sellerReputationOf({...p,scored_buyers:0,score_hundredths:400}));assert.throws(()=>sellerReputationOf({...p,payout_guarantee:true}));
});
test('public reputation rejects buyer identity or order linkage in public review items',()=>{
 const p=publicPage();assert.throws(()=>sellerReputationOf({...p,items:[{...p.items[0],author_id:'private_buyer'}]}));assert.throws(()=>sellerReputationOf({...p,items:[{...p.items[0],order_id:'private_order'}]}));
});
test('review publication requires an explicit current public consent decision',async()=>{
 const calls:Request[]=[];const f=fixture(async r=>{calls.push(r);return ok(details());});await f.flow.refreshOrder();await f.flow.create(4,'服务体验',dims,false,false);assert.equal(calls.filter(r=>r.method==='POST').length,0);assert.equal(f.map.size,0);
});
test('unknown review result retains original key and complete original public body',async()=>{
 const calls:Request[]=[];let post=0;const f=fixture(async r=>{calls.push(r);if(r.method==='GET')return ok(details());if(++post===1)throw new ApiError('UNAVAILABLE',0,true);return ok(review());});await f.flow.refreshOrder();await f.flow.create(4,'服务体验',dims,false,true);assert.equal(f.flow.snapshot().pending,true);assert.equal(f.map.size,1);await f.flow.recover();const writes=calls.filter(r=>r.method==='POST');assert.equal(writes.length,2);assert.equal(writes[0].body,writes[1].body);assert.equal(writes[0].headers['Idempotency-Key'],writes[1].headers['Idempotency-Key']);assert.equal(f.map.size,0);
});
test('a second changed review cannot replace an unknown original operation',async()=>{
 const calls:Request[]=[];const f=fixture(async r=>{calls.push(r);if(r.method==='GET')return ok(details());throw new ApiError('UNAVAILABLE',0,true);});await f.flow.refreshOrder();await f.flow.create(4,'服务体验',dims,false,true);await f.flow.create(1,'改变的评价',dims,false,true);assert.equal(calls.filter(r=>r.method==='POST').length,1);assert.equal(f.map.size,1);
});
test('late response after account change cannot repopulate another buyer screen',async()=>{
 let resolve!:(v:Response)=>void;const f=fixture(async()=>new Promise<Response>(done=>{resolve=done;}));const work=f.flow.refreshOrder();f.client.setSession(null);resolve(ok(details()));await work;assert.equal(f.flow.snapshot().details,null);assert.equal(f.flow.snapshot().order,'');
});
test('owner partition prevents another account from replaying the previous review',async()=>{
 let posts=0;const f=fixture(async r=>{if(r.method==='GET')return ok(details());posts++;throw new ApiError('UNAVAILABLE',0,true);});await f.flow.refreshOrder();await f.flow.create(4,'服务体验',dims,false,true);f.client.setSession({...session,session_id:'session_other',profile:{...session.profile,user_id:'user_other'}});await f.flow.recover();assert.equal(posts,1);assert.equal(f.map.size,1);
});
test('wrong returned original review reference retains pending request instead of acknowledging it',async()=>{
 const f=fixture(async r=>r.method==='GET'?ok(details()):ok(review({order_id:'order_other'})));await f.flow.refreshOrder();await f.flow.create(4,'服务体验',dims,false,true);assert.equal(f.flow.snapshot().pending,true);assert.equal(f.map.size,1);
});
test('client refuses unapproved manipulation verdict before creating a command journal',async()=>{
 let posts=0;const f=fixture(async()=>{posts++;return ok(review());});await f.flow.decide(review(),{action:'REMOVE',reason_code:'PROVEN_MANIPULATION',statement:'没有独立证据'});assert.equal(posts,0);assert.equal(f.map.size,0);
});
test('late seller reputation reply cannot replace newly selected seller state',async()=>{
 let old!:(v:Response)=>void;const f=fixture(async r=>r.url.includes('seller_old')?new Promise<Response>(done=>{old=done;}):ok(publicPage()));const first=f.flow.showSeller('seller_old');await f.flow.showSeller('seller_original');old(ok({...publicPage(),seller_id:'seller_old'}));await first;assert.equal(f.flow.snapshot().seller,'seller_original');assert.equal(f.flow.snapshot().public?.seller_id,'seller_original');
});
test('sandbox and refund facts remain independent axes instead of hiding one another',()=>{
 const p=publicPage();const v=sellerReputationOf({...p,financial_counts:{...p.financial_counts,PAID:0,PARTIAL_REFUND:1},items:[{...p.items[0],financial_state:'PARTIAL_REFUND'}]});assert.equal(v.sample_counts.SANDBOX,1);assert.equal(v.financial_counts.PARTIAL_REFUND,1);assert.equal(v.scored_buyers,0);assert.throws(()=>sellerReputationOf({...p,financial_counts:{...p.financial_counts,PAID:0}}));
});
