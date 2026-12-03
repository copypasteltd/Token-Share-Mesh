"""RCM source/document authoring, exactly once. No product builds/tests."""
from collections import Counter
from copy import deepcopy
from pathlib import Path
import hashlib,json,re
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-完整历史小时计量与买方接受源码.md'
CONTRACT='docs/技术开发/contracts/rental-complete-meter-source-v1.json'
MIGRATION='035_rental_complete_meter.sql'
TOOL='dev/tools/整理R026累计小时账务源码.py'
ZH='RCM接通原会话完整历史累计计量与明确买方接受源码：原资金分配/验付回执和不可变条款、原准备三签名/设备候选连续sequence/hash/capture及grant签发快照逐批32行联核；宿主配置和当前独立计量资格双重快照，逐候选计算记录有界32条流水写入，同一事务保存全部item/context/资金原字节、摘要链及声明事件。AVAILABLE纳秒全会话累计后只floor一次毫秒、原有理小时价只ceil一次，UNKNOWN与未报告空档不补零、不推断最终退款；未启动且已停止为明确已知零。最新完整已停止且未知/未报告均零的声明才能由当前原BUYER接受，接受前重算原history hash；唯一决定/最终meter/成交资格/预算消耗或已知零释放/平衡非托管镜像账/事件原子，物理owner和渠道资金仍分开。已接受小时费用接入原卖家财务及原未消费余额退款资格读取，拒绝保持预算。5实际HTTP包含原INT045及新增INT198—201；DATA138—141，201规划/175控制HTTP/141平台表。Web账户与Taro订单页挂载完整摘要链逐页核对、原键正文恢复与owner/epoch隔离。035仅双份源码未迁移，全部测试定义未编译执行，无新截图录屏或真实GPU/手机/计量/渠道资金资格。同一R026全56任务222子项保持开放。下一步独立首尾/中断空档补证与故障归责；付费续租/独立计量实际生产/Android/完整运行包及其余跨模块接线仍待，未知预算不擅释。'
EN='RCM wires complete original rental-history metering and explicit buyer acceptance. Original allocated VERIFIED_PAID facts, immutable terms, prepared/device/platform signatures, contiguous report hash/capture sequence and grant-issue snapshots are checked in bounded32-row batches. Host meter configuration and current independent qualifications are separate; <=32 ordered pending item inserts, context/funding bytes, chained item hashes and calculation/event commit together. AVAILABLE nanoseconds floor to milliseconds once per complete session, then the original rational hourly rate ceilings once. UNKNOWN and unreported gaps never become free time or a final refund; a never-started stopped session is explicit known zero. Only a latest complete stopped/current statement with no unknown/unreported time can be accepted by its current original BUYER, with fresh original-history recomputation. One decision/final meter/qualification/financial capacity consumption or known-zero resolution/balanced noncustodial journal/event are atomic, independently of physical cleanup/channel funds. Accepted hourly mirrors join original seller-finance reads and unused-refund qualification. Five actual HTTP controls include originalINT045 and newINT198–201; DATA138–141, 201 planned/175 HTTP controls/141 tables. Shared TS complete-chain page review and exact-key/body recovery are mounted in Web/Taro. Forward035 is source-only/unapplied; all tests uncompiled/unexecuted, no new screenshots or physical/channel qualifications. All56 tasks/222 steps stay open in the same R026; independent gap/fault evidence, paid renewals, actual metering production, Android/runtime packs and the remaining complete cross-module scope still require implementation.'
ITEMS=[('323','原资金与条款完整历史累计读取','保留原付款回执/分配和初条款摘要，按32行候选/原grant存档有界联核，未验证'),('324','整会话纳秒计量与摘要链','可用故障未知守恒、全会话只取整一次，context/item/footer联核，未验证'),('325','不可变计算声明与原键恢复','显式计算与只读GET分开，128修订/65536候选上限，原字节item/资金/事件原子，未验证'),('326','当前资格与旧声明失效','宿主source配置/当前DB角色撤销时间双重核对，新增报告审核/版本不复用旧声明，未验证'),('327','原买方完整账单唯一决定','不同事务原BUYER明确接受拒绝、最新修订/原摘要/重算、未知预算保持，未验证'),('328','小时成交资格预算及平衡镜像账','接受/最终meter/原预算/财务镜像账/安全事件同事务，物理和渠道分离，未验证'),('329','原卖家财务及退款资格消费者','兼容文本原历史，小时已接受来源接财务读取/准备及原未用余额退款规则，未验证'),('330','五实际计量账务HTTP入口','原INT045加INT198—201同租赁Service；cookie仍Origin/CSRF，未验证'),('331','Web与Taro完整账单挂载','BigInt时长/原context和末尾报告摘要、逐页核对、原键正文owner/epoch恢复，未验证'),('332','累计账务性质与恢复测试源码','领域Fuzz/真实SQL事务夹具/HTTP权限/前端链和晚到恢复，未执行'),('333','035前向迁移和权威登记','DATA138—141、逐项分段独立重算/原资金/接受预算事件约束，仅源码未迁移'),('334','完整范围及双语源码检查点','全56/222保留，v0.1.0原样，首尾空档补证/续租/跨端及全部后续仍待')]
REQ=[
('完整原范围','原C2C订单/双方/device/resource/remote generation/environment/manifest不换方不补造执行'),
('原资金','只读原SETTLED与VERIFIED_PAID及唯一order_funding原字节/SHA，历史读取不授新执行权'),
('初条款','version1原Session/初terms hash由原Reserve规范复算，原合同保持不变'),
('续租历史','只读APPLIED续租原支付/条款链、same-price/environment/递增budget/deadline；完整付费续租生产仍待'),
('完整候选链','1..65536原sequence连续/hash/capture不倒退，原报告bytes/signature/准备档/ALLOW/grant/session全部绑定'),
('有界读取','最多32条原report/bundle同时读取，最多64来源128角色；无全会话大数组'),
('有界写入','最多32计算item待写，SendBatch保持有序且逐结果收齐，错误回滚整声明'),
('历史摘要','原context SHA→逐item previous/hash→固定ASCII/LF汇总seal，尾report/hash/计数精确联核'),
('来源配置','宿主source配置与数据库审批角色/设备/期限/撤销分别核验并保留source_configured快照'),
('时间窗口','统一观测时点、原started/hard/stopped较早上界，未启动停止固定stop，读写耗时不延租'),
('逐项守恒','SQL独立复核原candidate夹取窗口及每个独立分段AVAILABLE/FAULT/UNKNOWN数值和状态'),
('全会话守恒','可用+故障+未知=原会话窗口；未报告空档<=未知，未上报不填空'),
('统一取整','全会话AVAILABLE纳秒只floor一次毫秒，费率只ceil一次，commission按原BPS一次floor'),
('精确时长','整会话ns以canonical decimal string传输，JS用BigInt；单item<=10秒安全整数'),
('未知金额','无qualified证据则金额/verified_ms缺省，不把未知当零；部分已核金额可暂计但退款缺省'),
('已知零','原从未started且已停止、无候选为明确零，不等于物理清理或渠道退款'),
('显式计算','POST显式expected session version/idempotency key；GET只读、不创建或更新计算'),
('版本有界','每会话最多128immutable计算修订、原每条计算最多65536item；超限明确拒绝不删旧账'),
('当前失效','原source/config/角色期限、新报告/审核/条款/版本/退款变化使旧声明不能新接受'),
('历史读取','计算/接受回执原字节保留，后来失效不删历史或回滚已接受金融事实'),
('买方权限','仅原current BUYER本人明确review complete history，不取caller amount或acceptance bool替证据'),
('独立提交','原计算须先提交，后来决定另事务；latest计算/原revision/hash需完整匹配'),
('接受重算','ACCEPT前完整重算history hash，unknown/unreported非零或原状态不完整保留整预算'),
('拒绝保留','REJECT只记原决定和事件，无金融资格/预算/退款/物理释放，补证后显式新计算'),
('唯一接受','每calculation唯一决定、每session唯一accepted settlement和final meter；并发只一winner'),
('原子账务','原buyer decision/final meter/FINAL_RENTAL_METER qualification/预算完成/镜像账/event同事务'),
('镜像账守恒','positive gross=seller+commission平衡、原非托管账户；zero无journal；不是钱包/银行到账'),
('待退分层','refund_due只是完整已接受账单后待退目标，退款审批/渠道原号恢复实际成功另核对'),
('物理分层','财务预算零释放或消耗不能释放resource owner、断言停工/清理或清下一代次'),
('财务消费者','小时已接受来源与既有accepted token用量分支并列，历史token snapshot字段不改'),
('原退款消费者','已有未用余额退款规则继续要求CLOSED/实际清理/已解预算/qualification守恒，无隐式退款'),
('真实channel限制','仍显式零费用SELLER_DIRECT_NO_FEE的当前Machine资格，不借镜像账开放未获准费用或出款'),
('五HTTP','既有INT045与新增INT198—201由同原Service挂载，严格body/query/原路径/current角色'),
('双端账单','Web账户和Taro订单真实挂载共模型，小时/M token单位和个人seller固定'),
('完整页面核对','逐页<=32原item/context/tail/最后report hash/全会话BigInt总量核对后才允许accept'),
('页面原子','失败页不推进chain/counters，不把不完整页总量当账单；只保留当前页'),
('恢复原键','POST前保存owner/base/session/body/key，UNKNOWN/401/403/429保留，不随机重建原业务'),
('晚到隔离','owner/epoch拒绝登出/换会话晚到，跨session恢复先清旧投影，回执再读原calculation核金额'),
('前向冻结','001—034/native DDL/upstream不改；035仅双份source未迁移，保存后也冻结只增036+'),
('全量门槛','同一R026/56任务222子项仍未收口，先全部生产接线测试源码后统一验证；无虚拟化子代理'),
('真实资格','现有签名只认证外部record，不证明物理真值；所有fixture/tests源码不当真实计量渠道或80/96验收'),
('后续空档','正常采样首尾/断网空档保留UNKNOWN，独立空档证据与故障归责下一步补齐，不能强行accept')]
REMAINING=[
'独立原计量观测器/物理证据实际生产和来源资格；原采样首尾/断线未报告空档的独立有界补证及故障归责/复核，当前UNKNOWN预算继续持有',
'原付费续租quote/payment/addendum/独立资金及预算扩展、本机新terms应用与断线/迟到/原键恢复，不能用普通45秒ALLOW代替',
'完整含费用渠道资格、收益冲正/争议/已接受后证据失效的复核账务、退款累计/到账/分佣对账；当前原Machine直收零费用限制保留',
'候选补传后still-live runtime显式恢复采集与本人UI；完整低权限原生运行包/LM Studio/Comfy能力包/Android准备采样JNI E2E音频3D及生命周期恢复',
'独立买方配对/真实route或受控relay、SDK实时SSE/工具和媒体E2E、LOCAL_SEGMENTED_1/全局背压重排/崩溃缺钥旧boot恢复及所有其余生产接线',
'旧正向夹具/范围追踪升级、CF02齐备后的统一编译测试集中修复、适用真实物理机手机/模型/密码性能渠道组合、新媒体/许可及最终完整交付；DEV55延后/DEV32无证明关闭']
TEST_FILES=['dev/src/internal/rental/meter_history_test.go','dev/src/tests/integration/rental_meter_test.go','dev/src/api/tests/rental_meter_http_test.go','dev/src/frontend/packages/core/tests/rental-billing.test.ts']
SOURCES=[ANNEX,CONTRACT,TOOL,'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v35.json','dev/src/internal/rental/meter_history.go','dev/src/internal/rental/meter_history_validation.go','dev/src/internal/rental/meter_history_store.go','dev/src/internal/rental/meter_history_batch.go','dev/src/internal/rental/meter_item_writer.go','dev/src/internal/rental/meter_statement.go','dev/src/internal/rental/meter_acceptance.go','dev/src/internal/identity/sessions.go','dev/src/internal/payments/seller_finance_store.go','dev/src/internal/payments/seller_finance_queries.go','dev/src/internal/payments/seller_finance_commands.go','dev/src/api/internal/http/rental_meter.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/frontend/packages/core/src/rental-billing.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts','dev/src/web/src/rental-billing.tsx','dev/src/web/src/main.tsx','dev/src/miniapp/src/components/rental-billing.tsx','dev/src/miniapp/src/pages/order/index.tsx','dev/src/tests/integration/rental_test.go']+TEST_FILES
AFFECTED={'DEV-01','DEV-02','DEV-03','DEV-04','DEV-12','DEV-14','DEV-15','DEV-16','DEV-18','DEV-20','DEV-33','DEV-34','DEV-35','DEV-36','DEV-38','DEV-39','DEV-40','DEV-45','DEV-46','DEV-48','DEV-49','DEV-51','DEV-52','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(name):return (ROOT/name).read_text(encoding='utf-8')
def load(name):return json.loads(read(name))
def write(name,value):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending=chr(13)+NL if p.exists() and bytes([13,10]) in p.read_bytes() else NL;p.write_bytes(value.replace(chr(13)+NL,NL).replace(NL,ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+NL)
def top(name,value):first,rest=read(name).split(NL,1);write(name,first+NL+NL+'<!-- R026-RCM-CURRENT -->'+NL+value+NL+'<!-- /R026-RCM-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('RCM already materialized; do not replay progress author')
 source='docs/技术开发/database/migrations/'+MIGRATION;target='dev/src/internal/persistence/migrations/'+MIGRATION;manifest='dev/src/internal/persistence/migrations/source-v35.json'
 if (ROOT/target).exists() or (ROOT/manifest).exists():raise RuntimeError('035 already saved; inspect instead of replay')
 raw=(ROOT/source).read_bytes();(ROOT/target).write_bytes(raw);digest=hashlib.sha256(raw).hexdigest()
 dump(manifest,{'source':source,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'035 immutable complete rental calculations/items/buyer decisions/accepted financial mirrors and safe events, whole-session rounding, current original evidence/funding/qualification; SOURCE_ONLY/unapplied; no channel call or physical release'})
 tests=[]
 for name in TEST_FILES:
  pattern=r'^func (Test\w+|Fuzz\w+)\(' if name.endswith('.go') else r"^test\('([^']+)'"
  for case in re.findall(pattern,read(name),re.M):tests.append({'id':f'RCM-T{len(tests)+1:03}','name':case,'source':name,'status':'SOURCE_ONLY_NOT_EXECUTED'})
 dump(CONTRACT,{'schema':'p11.rental-complete-meter-source/1','authority':ANNEX,'phase':'CODE_FIRST','requirements':[{'id':f'RCM-{i:03}','title':title,'constraint':body,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,body) in enumerate(REQ,1)],'tests':tests,'controls':['INT-045']+[f'INT-{i}' for i in range(198,202)],'tables':[f'DATA-{i}' for i in range(138,142)],'remaining':REMAINING,'validation':'NOT_RUN'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'compiled_or_executed':False,'complete_history_and_explicit_buyer_acceptance_wired':True,'whole_session_single_floor_ceil_wired':True,'unknown_gaps_keep_budget':True,'independent_unreported_gap_evidence_wired':False,'paid_renewal_production_complete':False,'web_and_taro_billing_mounted':True,'actual_meter_or_funds_qualified':False,'migration':MIGRATION,'migration_applied':False,'full_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for value in [plan,status,stage]:value['rental_complete_meter_integration']=deepcopy(integration);value['latest_source_notice']=ZH
 for collection in [plan['tasks'],status['tasks']]:
  for task in collection:
   if task['id'] in AFFECTED:task['complete_meter_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']=f'RCM001—{len(REQ):03}/IMP323—334；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':title,'status':body} for n,title,body in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['rental_complete_meter_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(name,value)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE/同一R026/CF02/SOURCE_ONLY；全部生产接线与测试源码齐备后集中验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试定义未编译运行，035未迁移；无新真实资格或媒体。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；全部222子项继续未验收。','']+backlog)+NL)
 recent=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF02，尚未统一验证或最终交付。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+recent+['','## 本阶段仍待完整接线','']+[f'{i}. {body}' for i,body in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# 完整历史小时计量与买方接受源码','',f'**RCM-001—{len(REQ):03}/SOURCE_ONLY/NOT_EXECUTED/同一R026。**',ZH,'','## 完整生产路径','','明确计算POST→原资金/条款和完整候选核验history→32行有界读取与32条有序流水写入→原context/资金/逐item摘要链/声明event同事务→本人读取全链与金额→原current BUYER另事务决定→ACCEPT重算原hash→final meter/qualification/预算消耗或已知零释放/镜像账/event原子。REJECT及UNKNOWN保持预算。','', '## 金额和证据边界','','AVAILABLE/FAULT/UNKNOWN纳秒守恒，unknown包括未报告空档，不因控制ALLOW/设备签名补时。全会话可用ns floor一次ms，再按原小时有理价ceil一次；退款仅完整已知停止时有值。原从未started的已停止会话为明确零，但仍不释放物理owner。接受前重读全部原报告/核验/source/current配置并复算原history hash；任何变化要求新声明。','', '实际采样自然存在首尾/控制切换/断线空档，当前保守保持UNKNOWN，尚未提供这些空档的独立补证路径，因此不能宣称一般运行租赁已能完成最终账单。下一批补独立gap/fault证据，禁止为可接受而把未知填成零或可用。','', '## 原记录与恢复','','候选/平台控制/device/准备三签名、grant issue原session/version/expiry/state SHA、metadata、funding原验付/分配及初terms/SHA分别核对。公开源码字段不含Bearer/内容钥。每声明最多65536候选、128修订，单批32行/待写32条，页32条；原namespace和序号不变。原body/key持久后POST，UNKNOWN恢复同原键，不重建执行或第二次账务。当前scope/身份始终重验，历史回执不因后来撤销丢失。','', '## 摘要与分页','','historyContext固定Go field order JSON摘要锚，首条previous=context SHA，每条item固定JSON自身SHA，末尾固定ASCII/LF seal绑定context/tail/count/qualified/last original report/available/fault/unknown/gap/state/ms/remainder/charge/refund。声明SHA包括observed_at，history SHA排除只读观测时刻；停止窗口和current资格未变时可复算。整会话ns用canonical string，TS用BigInt，最后页核对全部计数/总量/context/tail/last report；失败页不推进游标；保留当前页而非无限积累。','', '## 接受与财务','','本人最新原calculation后续事务决定一次，接受必须stopped/PENDING_BUYER且无UNKNOWN/unreported、无资金退款争议hold。gross=seller+commission，平衡NON_CUSTODIAL_MIRROR；zero无journal。预算完成只消费原trade_qualification；待退金额、原退款审批/成功、seller实际channel credit/sharing分别确认。小时原已接受来源接seller_finance现有读取和准备，原token来源历史字段保留。Machine当前仍仅显式直收零费用资格，不能借新增财务分支开放分佣收单或真实转账。','', '## 物理和真实资格','','接受账单不改SessionState/resource_lock/cleanup。UNKNOWN停工、隔离或未清理owner仍由原清理证据链处理。当前外部独立records尚无真实meter production/qualification，本批synthetic签名/SQL/前端fixture未运行，不能代替实际计量/渠道资格。v0.1.0既有tag/release原样。','', '## 实际入口','','原INT045读取整声明；INT198显式计算、INT199读取指定原声明、INT200原item分页、INT201原buyer决定；same rental.Service/manifest。Web账户页与Taro订单页挂载明确确认和原操作恢复。新增035/DATA138—141，001—034和native/upstream保原字节；035未迁移，保存后只加036+。','', '## 逐项约束','','| 编号 | 主题 | 约束 |','|---|---|---|']+[f'| RCM-{i:03} | {title} | {body} |' for i,(title,body) in enumerate(REQ,1)]+['','## 测试定义，仅源码','','| 编号 | 定义 | 源码 | 状态 |','|---|---|---|']+[f"| {v['id']} | {v['name']} | {v['source']} | NOT_RUN |" for v in tests]+['','## 未收口范围','']+[f'{i}. {body}' for i,body in enumerate(REMAINING,1)]
 write(ANNEX,NL.join(notes)+NL)
 for name,body in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(name,body+NL+NL+'[RCM source / 累计小时账务源码]('+ANNEX+') · [Full56-task backlog / 完整待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for name,body in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(name).split(NL,1);write(name,first+NL+NL+'- '+body+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[RCM source](../../'+ANNEX+')')
 for name in ['AGENTS.md','dev/AGENTS.md']:write(name,read(name)+NL+NL+'## R026 RCM完整历史小时计量与买方接受（仍未验证）'+NL+NL+ZH+NL+NL+'唯一作者dev/tools/整理R026累计小时账务源码.py只运行一次，不重跑旧RIV/RAC等覆盖新进度。035随源码保存后冻结，只增036+；001—034/native DDL/upstream原字节保留。CF02全56/222生产接线与测试源码齐备前不编译测试核验迁移或运行DB/密码模型设备APK浏览器，无本地虚拟化或子代理。'+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'migration_source_sha256':digest,'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
