"""RLC one-shot source/document authoring. Never builds/runs/tests products."""
from collections import Counter
from copy import deepcopy
import json,re
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原租赁清理签名与独立物理确认源码.md'
CONTRACT='docs/技术开发/contracts/rental-cleanup-source-v1.json'
TOOL='dev/tools/整理R026租赁清理源码.py'
ZH='RLC新增原设备固定ASCII/LF清理签名、完整原会话scope与独立控制上下文、不可变报告/决定及同事务history/outbox/撤权、当前独立OPERATOR停工和残留证据核验、原物理代数CAS释放；拒绝保留隔离，预算不释放。原生端仅凭本机CLEANED历史准备报告，原加密journal网络前保存签名正文和幂等键、UNKNOWN重传原请求、拒绝后显式新报告、父关闭取消并实际join。030仅前向源码、未迁移；新增INT167—169/DATA121—122，169规划控制/230 schema/122平台表/141控制HTTP。所有测试定义未编译运行，完整56任务222子项仍开放；Android报告、独立证据生产/审核台、双方ready/可信小时/付费续租/资金结算及其余完整接线继续待。'
EN='RLC adds the original device ASCII/LF cleanup signature and complete original session scope, authenticated cleanup context, immutable reports/decisions with atomic history/outbox/revocation, current independent OPERATOR stopped-work and residual evidence, and physical release by the original generation CAS. Rejection retains quarantine; budget stays held. Native reporting requires retained local CLEANED history; the encrypted journal saves exact signed body/key before network I/O, UNKNOWN resends the original request, explicit retry after rejection creates a new report, and parent close cancels and joins report I/O. Forward migration 030 is source-only/unapplied; INT167–169 and DATA121–122 are registered, with 169 planned controls/230 schemas/122 platform tables/141 HTTP controls. Every new test definition is uncompiled/unexecuted. All 56 tasks/222 steps remain open, including Android reporting, independent evidence production/review, both-ready, trusted hourly usage, paid renewal, financial closure and all remaining production integration.'
REQ=[
('原C2C范围','原order/buyer/seller/device/session/resource/generation/environment/manifest完整绑定，禁止跨卖家或新执行'),
('签名分域','P11_RENTAL_DEVICE_CLEANUP_ED25519_1固定ASCII/LF，有序完整scope、version、真事实及cleanup SHA，末尾LF'),
('独立摘要','执行manifest hash与真实cleanup hash分义，不以两个相同hash冒充真实清理'),
('原设备钥','独立控制Ed25519当前公钥与fingerprint复核；私钥公私半部一致，base64url64签名'),
('原版本','公开VERSION2147483647上限，报告最多2147483645，决定保留下一版；generation canonical BIGINT'),
('报告前置','只接受原已STOPPING/QUARANTINED并有durable stopped_at的owner，不凭TTL或连接退出'),
('真实本机账证','原生端只从CLEANED历史及完整原manifest/approval生成报告，不借后续物理owner'),
('独立控制context','原签名设备通过预先批准control origin读取，逐字段核原scope；不是平台回包签名/执行权'),
('当前角色','写报告及原重放都重新核当前设备/卖家角色/公钥；拒绝匿名买方伪造'),
('原幂等','原主体/operation/resource/key/body；同版本换key或改body冲突'),
('先保存后发送','原生AEAD日志持久保存精确签名business body和原key，才允许网络发送'),
('UNKNOWN','未知或503保留原记录；不刷新context、不换原key、不重新推理/收费'),
('transport proof','每次传输新nonce和完整method/URI/body/header绑定，business signature不变'),
('原报告','不可变report保存原public/fingerprint/request digest/signed bytes、安全收据和原tuple'),
('待核验','报告仅转CLEANING/PENDING，撤所有应用grant；保留原物理owner和全预算'),
('独立审核','当前OPERATOR及rental:cleanup:review，审核人不得等于buyer或seller'),
('两份证据','RENTAL_WORK_STOPPED与RENTAL_RESIDUALS_CLEARED distinct current APPROVED引用'),
('原证据scope','完整session/order/双方/device/resource/gen/env/plan/cleanup/report/digest绑定'),
('证据时序','证据created_at不早于报告，valid_from/valid_until覆盖审核与提交；无证据不能成功'),
('证据审核人','每份证据reviewed_by为当前独立OPERATOR，非buyer/seller且当前有效'),
('审核锁','原order/session/resource与证据/审核人/角色行锁保证撤销不能与决定穿插'),
('不变决定','每报告只允许一条不可变CONFIRMED/REJECTED决定，明确reason与原version'),
('确认原子','归档重验签名、原cleanup摘要、submitted version、未决定、当前CLEANING及全部grant已撤销'),
('精准释放','同事务先原决定与CLOSED，再原resource/session/generation/CLEANING CAS FREE，无代数回绕'),
('提交屏障','数据库deferred检查原会话/history/outbox/revocation/physical；提交时证据/角色仍有效'),
('拒绝隔离','REJECTED保留QUARANTINED/FAILED及原物理owner，明确不足证据或残留未明原因'),
('显式重报','只有持久原REJECTED及同原清理账证/current version，明确重报新签名；旧报告保留'),
('资金分离','无budget release/可信usage/费用/退款/支付状态写；物理FREE不代表资金成功'),
('安全回执','固定profile/scope/report/digest/clock，PENDING/CONFIRMED/REJECTED版本及字段严格一致'),
('完整字段','false physical/budget也要求出现，拒绝重复/unknown/null/scalar别名，bounded16384'),
('原回执变化','只允许原PENDING向同原终态前进，已保存终态不得由迟到回包改写'),
('只读状态','原当前身份查询latest immutable receipt，归档业务签名重验；状态读取不授执行/资金'),
('日志容量','最多16原报告/最多4在途control调用/35秒总期限，满或poisoned停新操作'),
('父关闭','同journal关闭先阻止新报告/撤权并取消全部报告请求，实际WaitGroup后释放钥和根'),
('真实入口','四清理HTTP同已有rental Service，原生两个明确CLI命令，无另起产品服务'),
('契约权威','改scripts白皮书契约源，INT167—169 DATA121—122追加不回收，重新生成映射'),
('前向迁移','030双份原字节和SHA source登记；001—029及端侧DDL原字节不改'),
('测试源码','协议签名/回执、当前鉴权/重放、原生AEAD/UNKNOWN/join、数据库原子和预算分别定义'),
('未代替生产证据','构造approved SQL或合成HTTP不证明真实停工/残留/可售/真实资金；证据生产工作台仍待'),
('完整范围','同一R026完整56/222保持ACTIVE；CF02后统一验证，DEV55延后/DEV32无证明OFF')]
ITEMS=[('265','原设备固定域清理签名和完整scope','业务签名独立JSON排版，原执行/清理摘要分离；未验证'),('266','不可变清理报告和待核验事务','原设备/角色/幂等、全grant撤销和CLEANING/PENDING保留物理/预算；未验证'),('267','独立清理确认与原物理代数CAS','当前OPERATOR及两证据/提交有效性、CONFIRMED释放原槽/REJECTED隔离；未验证'),('268','原清理上下文及归档回执恢复','原scope/version读取、原报告/决定重放重验业务签名、安全收据；未验证'),('269','原生真实清理历史与加密报告日志','本机CLEANED/原批准、网络前原body/key、UNKNOWN重传、拒绝后显式重报；未验证'),('270','原生报告生命周期和CLI','父关闭取消/join，bounded并发/期限、report与retry-rejected元数据命令；未验证'),('271','清理协议HTTP原生和数据库测试源码','测试定义只有源码，合成证据不构成真实停工/资金或验收'),('272','030前向双份迁移和权威接口登记','INT167—169/DATA121—122、同源生成契约；030未迁移'),('273','RLC合同及完整56任务台账','全部222子项未验收，后续Android/证据生产/计量续租等保持开放')]
REMAINING=['Android原已清理会话的business signature/journal原报告重传及真实owner/controller消费者；本RLC不声称Android清理ACK已接通',
'独立物理停工/残留证据实际生产、审核和撤销工作台；不能以设备自报或测试SQL构造证据代替',
'双方ready生产/独立可用区间和可信小时计量、付费续租及其资金和原条款应用',
'预算/计量资格/累计账务/费用退款与真实个人卖家收款佣金到账对账；物理槽释放不代替资金关闭',
'公开标准媒体SDK/跨设备原会话relay/买方配对UI，Android LLM/音频/3D/JNI E2E及本地分段缓存',
'低权限完整原生运行包、跨平台LM Studio/实际配方、全局内存磁盘背压、旧进程/丢钥/路径冲突/历史明确恢复',
'同一R026其余全56/222生产/接线和测试源码；CF02全量后集中构建测试修复/适用真实组合/媒体及最终源码交付']
TEST_FILES=['dev/src/client/protocol/rentalaccess/cleanup_test.go','dev/src/client/protocol/devicecontrol/rental_cleanup_test.go','dev/src/internal/rental/cleanup_test.go','dev/src/client/node/rental_cleanup_test.go','dev/src/tests/integration/rental_cleanup_test.go','dev/src/api/tests/rental_cleanup_http_test.go']
SOURCES=[ANNEX,CONTRACT,TOOL,'dev/planning/编号登记-v1.0.json','scripts/白皮书契约数据.py','scripts/技术开发数据.py','docs/技术开发/database/migrations/030_rental_cleanup_confirmation.sql','dev/src/internal/persistence/migrations/030_rental_cleanup_confirmation.sql','dev/src/internal/persistence/migrations/source-v30.json','dev/src/api/internal/http/rental.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/internal/rental/cleanup.go','dev/src/internal/rental/service.go','dev/src/internal/rental/session.go','dev/src/internal/rental/session_test.go','dev/src/internal/identity/sessions.go','dev/src/client/protocol/rentalaccess/cleanup.go','dev/src/client/protocol/rentalaccess/session_view.go','dev/src/client/protocol/devicecontrol/rental_cleanup.go','dev/src/client/execution/rental_history.go','dev/src/client/node/rental_cleanup.go','dev/src/client/node/rental_journal.go','dev/src/client/cmd/p11-node/main.go','dev/src/client/cmd/p11-node/rental_cleanup.go']+TEST_FILES
AFFECTED={'DEV-01','DEV-04','DEV-17','DEV-18','DEV-20','DEV-24','DEV-27','DEV-33','DEV-35','DEV-36','DEV-38','DEV-40','DEV-41','DEV-42','DEV-43','DEV-44','DEV-48','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(n):return (ROOT/n).read_text(encoding='utf-8')
def load(n):return json.loads(read(n))
def write(n,s):
 p=ROOT/n;p.parent.mkdir(parents=True,exist_ok=True);crlf=chr(13)+NL;ending=crlf if p.exists() and crlf.encode() in p.read_bytes() else NL;p.write_bytes(s.replace(crlf,NL).replace(NL,ending).encode('utf-8'))
def dump(n,v):write(n,json.dumps(v,ensure_ascii=False,indent=2)+NL)
def top(n,body):
 first,rest=read(n).split(NL,1);write(n,first+NL+NL+'<!-- R026-RLC-CURRENT -->'+NL+body+NL+'<!-- /R026-RLC-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('RLC already materialized; use a new scoped increment; do not replay old progress')
 tests=[]
 for f in TEST_FILES:
  for name in re.findall(r'^func (Test[A-Za-z0-9_]+)\(',read(f),re.M):tests.append({'id':f'RLC-T{len(tests)+1:03}','name':name,'source':f,'status':'SOURCE_ONLY_NOT_EXECUTED'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':f'RLC001—{len(REQ):03}','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'compiled_or_executed':False,'original_device_report_and_independent_confirmation_source_wired':True,'native_cleaned_history_report_recovery_source_wired':True,'android_report_source_wired':False,'independent_evidence_production_source_complete':False,'budget_or_funds_released':False,'migration':'030_rental_cleanup_confirmation.sql','migration_applied':False,'full_development_round_complete':False,'remaining':REMAINING}
 contract={'schema':'p11.rental-cleanup-source/1','authority':ANNEX,'phase':'CODE_FIRST','requirements':[{'id':f'RLC-{i:03}','title':t,'constraint':b,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(t,b) in enumerate(REQ,1)],'tests':tests,'platform_controls':[{'operation_id':'recordRentalCleanup','id':'INT-072'},{'operation_id':'confirmRentalCleanup','id':'INT-167'},{'operation_id':'getRentalCleanup','id':'INT-168'},{'operation_id':'getRentalCleanupContext','id':'INT-169'}],'tables':['DATA-121','DATA-122'],'remaining':REMAINING,'product_validation':'NOT_RUN'}
 dump(CONTRACT,contract)
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for v in [plan,status,stage]:v['rental_cleanup_integration']=deepcopy(integration);v['latest_source_notice']=ZH
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['rental_cleanup_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['rental_cleanup_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='RLC001—040 / IMP265—273；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':t,'status':b} for n,t,b in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['rental_cleanup_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for name,v in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(name,v)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF-02全量生产代码/接线/测试源码齐备前不统一验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试定义未编译运行；030双份迁移仅源未执行，无真实设备/模型/渠道/新媒体验收。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','']+backlog)+NL)
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF-02，未进入最终交付或统一验证。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+rows+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# 原租赁清理签名与独立物理确认源码','','**同一R026 / RLC001—040 / SOURCE_ONLY / NOT_EXECUTED。**',ZH,'','## 状态与信任边界','','本机真实CLEANED原历史 → 原控制context/原scope核对 → 固定ASCII/LF设备签名 → 原加密journal先保存精确body/key → 原设备POST收件 → CLEANING/PENDING并撤grant、保留物理/预算 → 当前独立OPERATOR与两份原报告停工/残留证据 → 同事务CONFIRMED/CLOSED + 原物理CAS FREE；不足证据REJECTED/QUARANTINED。','', '独立证据的实际生产与审核工作台尚未齐备；这里只实现消费与验证约束。设备自报、本地布尔值、合成SQL/HTTP均不等于独立物理证明。确认后预算仍RESERVED，不产生可信小时、服务接受、费用或资金事实。','','## 控制与持久化','','| 操作 | 编号 |','|---|---|','| POST /rental-sessions/{session_id}/cleanup | INT-072 |','| POST /rental-sessions/{session_id}/cleanup/confirm | INT-167 |','| GET /rental-sessions/{session_id}/cleanup | INT-168 |','| GET /runner/rental-sessions/{session_id}/cleanup-context | INT-169 |','','前向030新增DATA121报告与DATA122决定。001—029原字节保留；030双份和source-v30.json已登记但未迁移。签名消息为profile、session/order/buyer/seller/device/resource/generation/environment/environmentHash/executionManifestHash/version、WORK_STOPPED/TOKENS_REVOKED/WORKSPACE_CLEARED、cleanup hash，逐项LF分隔并含末尾LF。Report digest为规范字段顺序Go JSON签名正文的SHA256；客户端恢复须原body原key。','', '原生CLI：rental-cleanup-report -state <original-private-state>，stdin仅session_id；rental-cleanup-retry-rejected是原持久REJECTED后的显式新报告。两者不启动内核/模型/内容监听，不自动审核，不释放资金。原报告日志bounded16、并发4、35秒总期限；父关闭撤权/取消并join后才关闭根/钥。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| RLC-{i:03} | {t} | {b} |' for i,(t,b) in enumerate(REQ,1)]+['','## 未运行测试定义','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f"| {v['id']} | {v['name']} | 未编译/未运行 |" for v in tests]+['','## 剩余完整开发','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','[全部56任务和222子项](../../dev/progress/R026-恢复后的全量开发台账.md)。DEV55延后、DEV32无真实证明OFF，不使用本地虚拟化或子代理。']
 write(ANNEX,NL.join(notes)+NL)
 for n,b in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(n,b+NL+NL+'[RLC source / 原清理源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for n,b in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(n).split(NL,1);write(n,first+NL+NL+'- '+b+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[RLC source](../../'+ANNEX+')')
 notice=ZH+NL+NL+'本次唯一增量作者工具为dev/tools/整理R026租赁清理源码.py；只生成一次，不重跑旧AR/ARI/AGI/SF等工具覆盖新状态。030随源码保存后亦冻结，后续只加031+；001—029和全部原端侧DDL/第三方源不改。CF02全量未齐备不编译/测试/核验/迁移/模型/设备/浏览器，无本地虚拟化或子代理。'
 for n in ['AGENTS.md','dev/AGENTS.md']:write(n,read(n)+NL+NL+'## R026 RLC原租赁清理签名与独立物理确认（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','requirements':len(REQ),'new_source_entries':len(ITEMS),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
