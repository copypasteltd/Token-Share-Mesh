"""ACR one-shot source/document authoring; never executes products or tests."""
from collections import Counter
from copy import deepcopy
import json,re
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-Android原清理签名回执与恢复源码.md'
CONTRACT='docs/技术开发/contracts/android-rental-cleanup-source-v1.json'
TOOL='dev/tools/整理R026Android清理回执源码.py'
JAVA='dev/src/client/android/overlay/app/src/main/java/com/lma/app/'
TEST='dev/src/client/android/overlay/app/src/androidTest/java/com/lma/app/mesh/'
ZH='ACR在Android实际正常关闭/重启清理完成点接入原设备ASCII/LF业务签名、与Go同序JSON、原控制地址/公钥/完整scope随加密会话历史保留、发送前持久原body/key、UNKNOWN原号恢复、拒绝后明确新版本报告。报送有独立35秒单调期限、一次原网络owner/取消及真实join，服务关闭先取消再排空后关日志/身份；原会话不可重新占位，旧回执不借下一owner，回执容量预留与确定性拒绝回滚、非秘密状态投影/明确恢复选择和16项测试源码已写。平台仍169规划控制/230schema/122表/141控制HTTP，无新SQL；001—030及原端侧DDL/第三方不改。全部未编译运行/未迁移/未真机验收；设备自报不是独立物理证据或资金资格，独立证据生产/审核台、双方ready/可信小时/付费续租/预算账务及全部56任务222子项仍开放。'
EN='ACR wires Android original cleanup reporting after real normal-close or reboot-cleanup completion: original device ASCII/LF business signatures and Go-ordered JSON, original control origin/public key/full scope retained with encrypted session history, exact body/key durable before POST, UNKNOWN original-request recovery and explicit new-version reporting only after an independent rejection. Reporting owns a bounded 35-second monotonic lifetime, cancellation and actual join before journal/identity close. The same session cannot reserve again; old receipts never borrow the next owner. Receipt-space reservation, deterministic rejection rollback, safe UI status/explicit report selection and 16 test definitions are source-wired. Counts remain 169 planned controls/230 schemas/122 platform tables/141 HTTP controls; no new SQL or changes to frozen 001–030/native DDL/upstream bytes. All source and test definitions remain uncompiled/unexecuted, with no migration or phone acceptance. Device assertions are not independent physical evidence or financial qualification. Independent evidence production/review, both-ready, trusted hours, paid renewals, budget/billing and all 56 tasks/222 steps remain open.'
REQ=[
('原scope','同原session/order/双方/device/resource/remote generation/environment与执行清单；不是新执行权'),
('分离摘要','真实cleanup hash独立于execution manifest hash；本机CLEANED事实才可签名'),
('固定签名','逐原ASCII/LF字段与末尾LF同Go；独立设备Ed25519钥而非grant或TLS钥'),
('稳定正文','CleanupWrite固定Go字段顺序、true事实、canonical generation/signature；排版不改变业务消息'),
('独立控制源','沿本人批准control origin/原设备公钥，通过原签名设备GET stopped context'),
('旧scope不借新配置','cleanup_binding在reserve时保存，保留原transport与scope随owner/history'),
('旧数据保守','旧无binding历史显示LEGACY_SCOPE_UNAVAILABLE，不取新approval补造过去范围'),
('旧活动恢复','原STOPPING完成清理时只在现存approval精确相同前提补binding'),
('原历史查询','按原session+local_generation读CLEANED历史，绝不查询/取消/更改下一物理owner'),
('不复活同会话','同session已有owner或history时reserve拒绝，不给旧grant第二次占位'),
('先持久后POST','cleanup_reports中的原key/exact ASCII正文先原日志AEAD持久，再发送'),
('未知重传','网络失败/503/截断不换key/body/version，不获取新context或重推理'),
('已收件查询','保留PENDING回执后GET最新原报告决定，终态本地只读，不重建POST'),
('拒绝后重报','保留原REJECTED及其version后显式重报，旧报告/拒绝不可变，最多4版'),
('完整回执','scope/report/digest/hash/time/会话状态版本/预算字段与原请求绑定，false authority字段仍必填'),
('不算资金','PENDING无physical release，CONFIRMED只原槽，budget_released=false，usage/charge字段拒绝'),
('单向进度','同原PENDING可到原CONFIRMED/REJECTED；已保存终态不能被迟到回包改写'),
('串行有主I/O','一个report/recoverOne完整use，包括本机历史扫描；关闭不能漏掉前置阶段'),
('单调期限','每完整use固定35秒总期限，独立deadline worker取消原HTTP，不随分块/重试延长'),
('真实关闭','beginClose先挡新操作/取消，再等待use与deadline executor终止，最后关原journal/identity'),
('设备原身份','发送和读原终态前都核当前identity公钥等于原binding，不因换钥恢复旧签名权'),
('真实完成点','控制器closeRental实际owner.close完成后、afterReboot实际清理后尝试报送；失败保留原报告'),
('不影响本机事实','远端未知不伪造成功，不将实际已清理事实回绕成执行，不释放平台预算'),
('有界日志','16报告全局/4每会话/131072元数据；未知提交poison保守关闭'),
('回执容量','未完成报告预留32770序列化字节；后续approval/inbox不能挤占恢复空间'),
('确定性拒绝','校验/配额拒绝在I/O前回到lastCommitted；实际写入不确定仍保留原owner/poison'),
('安全投影','状态只含原session/local代数/report id/verification与false资金，不展示签名正文/endpoint/密钥'),
('恢复选择','先恢复UNKNOWN/未报，再PENDING；另有逐原报告选择，避免待审核条目阻塞后续补报'),
('明确重报UI','本人选择原REJECTED并确认后新增报告；普通同步不自动进入新报告'),
('源码测试','16项签名/篡改/AEAD重开/旧历史/拒绝链/真实HTTP截断/关闭join/容量/UNKNOWN定义未运行'),
('历史未篡改','原RLC与AR/ARI合同是历史时点；本ACR增量覆盖Android清理报告未接通描述，不重跑旧作者'),
('完整范围','同一R026全56/222保留ACTIVE；独立证据/ready/可信小时/续租/资金仍待，CF02后统一验证')]
ITEMS=[('274','Android原清理固定域签名与Go正文','同原完整scope和真实cleanup hash，严格receipt；未验证'),('275','原清理范围与报告加密历史','原transport/public/scope、原body/key与拒绝链持久，旧范围不借下一owner；未验证'),('276','原报告报送与UNKNOWN恢复','原签名control context、网络前保存、原POST/GET恢复，35秒单调总期限；未验证'),('277','实际关闭及重启清理完成报送','controller真实完成消费者、服务取消/join后关闭日志身份；未验证'),('278','日志恢复容量和确定性拒绝回滚','回执空间预留、lastCommitted回退、未知commit仍poison，单会话不重入；未验证'),('279','安全状态投影与本人明确恢复入口','原报告选择/独立拒绝确认重报、非资金提示、不展示body/凭据；未验证'),('280','手机清理恢复十六项测试源码','签名/旧owner/AEAD/HTTP截断/拒绝UNKNOWN/join/容量定义，未编译运行'),('281','ACR32合同与完整56任务台账','RLC24+ACR16定义累计40不等于通过；全222子项仍未验收')]
REMAINING=['独立物理停工/残留证据实际生产、审核和撤销工作台；设备自报和测试SQL不代替独立核验',
'双方ready生产、独立可用区间/可信小时、付费续租及其资金与原条款应用',
'预算/计量资格/累计账务/含费退款/个人卖家佣金到账对账与恢复；物理FREE不代表资金关闭',
'Android同启动周期崩溃、旧无binding清理历史/丢钥/路径冲突/未知root/证书轮换等明确受控恢复',
'标准媒体SDK与跨设备原会话relay/独立买方配对、Android LLM/音频/3D/JNI E2E及分段缓存',
'完整低权限原生运行包/LM Studio兼容与跨平台、全局内存磁盘背压及其余全56/222生产和测试源码',
'CF02全量源码齐备后集中构建测试修复/适用真机真实渠道密码性能验收/新媒体及最终源码交付']
SOURCES=[ANNEX,CONTRACT,TOOL,JAVA+'mesh/MeshRentalCleanup.java',JAVA+'mesh/MeshRentalCleanupReporter.java',JAVA+'mesh/MeshRentalStore.java',JAVA+'MeshProviderController.java',JAVA+'MeshProviderActivity.java',TEST+'MeshRentalCleanupCases.java',TEST+'MeshRentalBoundaryCases.java',TEST+'MeshBoundaryInstrumentation.java']
AFFECTED={'DEV-17','DEV-18','DEV-20','DEV-24','DEV-27','DEV-33','DEV-35','DEV-36','DEV-41','DEV-42','DEV-43','DEV-44','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(n):return (ROOT/n).read_text(encoding='utf-8')
def load(n):return json.loads(read(n))
def write(n,v):
 p=ROOT/n;p.parent.mkdir(parents=True,exist_ok=True);crlf=chr(13)+NL;ending=crlf if p.exists() and crlf.encode() in p.read_bytes() else NL;p.write_bytes(v.replace(crlf,NL).replace(NL,ending).encode('utf-8'))
def dump(n,v):write(n,json.dumps(v,ensure_ascii=False,indent=2)+NL)
def top(n,v):
 first,rest=read(n).split(NL,1);write(n,first+NL+NL+'<!-- R026-ACR-CURRENT -->'+NL+v+NL+'<!-- /R026-ACR-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('ACR already materialized; do not replay old source progress')
 tests=[{'id':id,'name':name,'source':TEST+'MeshRentalCleanupCases.java','status':'SOURCE_ONLY_NOT_EXECUTED'} for id,name in re.findall(r'item\(root,rows,"(ACR-[0-9]{3})",MeshRentalCleanupCases::([A-Za-z]+)\)',read(TEST+'MeshRentalCleanupCases.java'))]
 dump(CONTRACT,{'schema':'p11.android-rental-cleanup-source/1','authority':ANNEX,'phase':'CODE_FIRST','upstream_commit':'0ca9445b1196ebd808b7c186ceda6ca79ffe0831','requirements':[{'id':f'ACR-{i:03}','title':t,'constraint':b,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(t,b) in enumerate(REQ,1)],'tests':tests,'remaining':REMAINING,'product_validation':'NOT_RUN'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'related_cleanup_test_definitions':24+len(tests),'compiled_or_executed':False,'android_original_report_source_wired':True,'independent_physical_evidence_production_complete':False,'trusted_usage_or_funds_qualified':False,'platform_control_or_sql_changed':False,'full_development_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for v in [plan,status,stage]:
  v['android_rental_cleanup_integration']=deepcopy(integration);v['latest_source_notice']=ZH
  if 'rental_cleanup_integration' in v:v['rental_cleanup_integration']['android_report_source_wired']=True;v['rental_cleanup_integration']['android_report_current_source']=CONTRACT;v['rental_cleanup_integration']['remaining']=REMAINING
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['android_cleanup_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['android_cleanup_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='ACR001—032 / IMP274—281；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':t,'status':b} for n,t,b in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['android_rental_cleanup_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for n,v in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(n,v)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF02全部生产接线和测试源码齐备后集中验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试源码未编译运行，无SQL/迁移/真实模型设备渠道验收或新媒体。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','']+backlog)+NL)
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF02，尚未统一验证或最终交付。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+rows+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# Android原清理签名回执与恢复源码','','**ACR001—032 / SOURCE_ONLY / NOT_EXECUTED / 同一R026。**',ZH,'','## 原清理报送边界','','正常owner.close实际join/原路径清理/store.CLEANED，或advanced BOOT_COUNT恢复真实清理完成后，由同service controller尝试报送。原完整scope/control origin/public保存于原owner，历史记录可补报且不借当前配置或下一物理owner。原固定ASCII/LF与Go字段顺序相同；签名正文及original_key先AEAD持久，再POST。UNKNOWN只发原POST；有PENDING后GET原决定。拒绝需本人明确选择原会话并确认后按原拒绝版新增报告。终态不重推理/重收费，不释放预算。','', '沿RLC四个现有平台控制合同，不新增INT/DATA/SQL。独立OPERATOR实际停工/残留证据生产工作台尚未齐备，设备报告只是断言。本人UI显示NOT_REPORTED/UNKNOWN/PENDING/REJECTED/CONFIRMED/LEGACY_SCOPE_UNAVAILABLE，但不显示签名正文、路径、钥或端点。原物理释放和资金必须分开；实际屏幕/真机交互仍未验收，旧媒体不能证明新界面。','', '一次有主use涵盖扫描/本机日志/网络/回执保存，固定35秒单调期限；cancel只断原HTTP，close挡新用并实际join后才能关日志/身份。131072元数据上限、每会话4/全局16报告；未决报告预留32770 JSON字节最终回执容量。确定容量/校验拒绝在写盘前回到lastCommitted，不毒化健康账证；实际提交未知继续poison关闭。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| ACR-{i:03} | {t} | {b} |' for i,(t,b) in enumerate(REQ,1)]+['','## 未运行测试定义','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f"| {v['id']} | {v['name']} | 未编译/未运行 |" for v in tests]+['','## 剩余完整开发','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','[完整56任务和222子项台账](../../dev/progress/R026-恢复后的全量开发台账.md)。原RLC/AR/ARI描述只保留历史时点，ACR增量覆盖手机清理报告未接通；不得重跑旧作者覆盖当前状态。平台001—030及原端侧DDL/第三方源不改，无本地虚拟化/子代理；DEV55延后、DEV32无真实证明OFF。']
 write(ANNEX,NL.join(notes)+NL)
 for n,b in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(n,b+NL+NL+'[ACR source / 手机清理源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for n,b in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(n).split(NL,1);write(n,first+NL+NL+'- '+b+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[ACR source](../../'+ANNEX+')');top('dev/src/client/android/README.md',ZH+NL+NL+'[ACR source](../../../../'+ANNEX+')')
 notice=ZH+NL+NL+'当前唯一增量作者是dev/tools/整理R026Android清理回执源码.py，只生成一次，不重跑旧RLC/ARI/AGI/AR等作者覆盖新元数据。CF02所有56/222生产和测试源码未齐备继续不编译/测试/核验/迁移/模型/设备/APK/浏览器；无本地虚拟化或子代理，原冻结SQL/DDL/第三方源不改。'
 for n in ['AGENTS.md','dev/AGENTS.md']:write(n,read(n)+NL+NL+'## R026 ACR手机原清理报告与回执恢复（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
