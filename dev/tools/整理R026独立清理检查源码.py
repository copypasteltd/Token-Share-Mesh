"""RCI one-shot source/document authoring; no product build, validation or tests."""
from collections import Counter
from copy import deepcopy
import hashlib,json,re
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-独立人工清理检查与分权审核源码.md'
CONTRACT='docs/技术开发/contracts/rental-inspection-source-v1.json'
TOOL='dev/tools/整理R026独立清理检查源码.py'
MIGRATION='031_rental_cleanup_inspections.sql'
ZH='RCI补入明确的独立人工物理检查路径：预先批准的原资源/环境公钥来源、固定ASCII/LF签名工件及两类有序检查/内容无关见证、原报告scope/hash完整绑定、待审证据/原字节归档/事件同事务、不同观察者/配置批准者/审核人、明确批准拒绝及不可变撤销。来源撤销/退役/角色变化/过期继续阻止新物理确认；同一原键重放核当前身份和签名归档，来源锁等待后另语句核撤销。新增离线inspect-cleanup-sign明确人工确认、有界文件/CREATE_NEW，七HTTP同原租赁Service、Web审核台与原请求恢复；清理确认只消费原有效签名检查，不接受旧直接APPROVED行。031仅前向源码未迁移，INT170—176/DATA123—126；176规划控制/148控制HTTP/126平台表，schema数以权威生成摘要为准。所有测试源码未编译运行；人工记录签名不等于硬件证明或实际GPU观察，无真实见证/真机/渠道/资金/用量资格。全56任务222子项保持ACTIVE，双方ready/可信小时/付费续租/预算账务及全部其余生产接线仍待。'
EN='RCI adds an explicit independent MANUAL physical-inspection path: independently provisioned public sources pinned to the original resource/environment, fixed ASCII/LF signatures and ordered checks with content-free witness records, exact original cleanup-report scope/hash binding, and atomic PENDING evidence/original-byte archive/events. Observer, source provisioner and reviewer are distinct; approval/rejection and irreversible evidence/source revocation remain separate. Revoked/retired/expired sources and current role changes block new physical release; original-key replay rechecks current identity and signed archives, and source-lock waiters recheck revocation in a fresh statement. The offline inspect-cleanup-sign command requires explicit human confirmation and bounded files/CREATE_NEW; seven HTTP controls use the existing rental Service, with a Web review desk and exact original-command recovery. Cleanup consumes current signed inspection archives, never legacy direct APPROVED rows. Forward 031 is source-only/unapplied; INT170–176/DATA123–126 yield 176 planned controls/148 HTTP controls/126 platform tables, with schemas counted by the canonical generator. Every test definition is uncompiled/unexecuted. A signed human record is not hardware attestation or a real GPU probe; no real witness/device/channel/funds/usage qualification is claimed. All 56 tasks/222 steps remain ACTIVE, including both-ready, trusted hours, paid renewal, budget/billing and remaining production integration.'
REQ=[
('人工观察边界','MANUAL_PHYSICAL_INSPECTION_1认证声明的人工作业，不冒充自动GPU探测/硬件远程证明/严格残留不可恢复'),
('原范围','原session/order/双方/device/resource/generation/environment/execution manifest/cleanup/report/id/digest/time全绑定'),
('来源独立配置','独立部署公钥来源在P11_RENTAL_INSPECTION_SOURCES_FILE预先配置；来件不能选择信任根'),
('分钥','观察签名钥不得复用平台签名pin或设备控制公钥；来源observer与provisioner不同'),
('当前来源','原资源/环境、有效期/摘要/当前观察者与配置批准者OPERATOR必须有效'),
('有界来源','最多64来源，source/key/public唯一且canonical base64url，来源不自动生成'),
('工件结构','原人工Artifact只含profile/method/scope/observer/time及两项有序检查，不含客户内容/路径/密钥'),
('两类检查','WORK_STOPPED含原请求join/未来启动撤权；RESIDUALS含原工作区和原内容钥处理'),
('未明记录','UNRESOLVED可保存待审/拒绝，不能通过Clear或批准/解锁'),
('见证闭合','原Witness全文归档，physical_record_ref仅ID；严格SHA256集合无缺失/额外/重复、按hash排序'),
('签名域','固定ASCII/LF含完整scope/source/id/method/time/artifact hash及末尾LF，非JSON排版签名'),
('稳定正文','工件和见证精确Go JSON字段序，规范原字节摘要，跨端TS显式同序核对'),
('canonical时间','UTC2000—2100、微秒或更粗、无时区和尾零别名；数据库无损，声明最多1小时'),
('离线签名','inspect-cleanup-sign须confirm-manual-observations；不探测/启动/网络/审批/生成身份'),
('有界文件','source/signer只读绝对regular有界文件/identity一致，输出CREATE_NEW/Sync/Close不覆盖旧原工件'),
('先待审','原观察者当前session和OPERATOR提交，PENDING证据/原bundle/安全收据/event同事务'),
('不越权主体','observer/provisioner/reviewer均非原买家/卖家；审核人不等于观察/配置批准者'),
('原报告前置','只向原CLEANING/PENDING当前submitted版本接新检查，保留原设备清理签名重验'),
('不可变提交','同原key/body/resource精确重放；inspection ID换key不得补造新历史'),
('当前重放','每重放重核身份角色/来源/原工件；旧批准在REVOKED或角色撤销后不复活'),
('独立审核','当前不同OPERATOR明确见证已核对，只有全部CONFIRMED_CLEAR且来源有效才批准'),
('明确拒绝','不足见证/范围不符/来源不可用明确拒绝，不改原工件或补造确认事实'),
('不可变撤销','APPROVED/REJECTED后追加REVOKED第3版，证据/事件一起更新；不得删除旧记录'),
('来源撤销','独立非关联actor明确永久撤销原source digest，记录/event同事务，无配置后可按已认证归档撤销'),
('来源锁屏障','source SHARE与撤销UPDATE互斥；等锁后独立READ COMMITTED语句读取撤销，防旧snapshot放行'),
('审核并发','原订单/会话优先锁、inspection/原证据/当前角色/来源保护，原计量与资金不在此修改'),
('提交时有效','deferred约束核当前观察/配置批准/审核角色、有效期、来源撤销和原event/证据状态'),
('SQL见证闭合','数据库补检查代码/顺序/outcome/原scope/见证SHA集合及回执的结构闭合，密码签名仍由服务重验'),
('旧证据保守','旧无authenticated inspection的APPROVED行不再拥有清理释放权；原行保留不自动导入'),
('真实消费','ConfirmCleanup沿inspection归档/public/source重验签名/见证/当前证据，才原物理CAS；不以布尔自报'),
('物理资金分开','inspection view始终physical_released=false/budget_released=false；最终物理确认仍不释放原预算'),
('安全回执','version1待审、2批准拒绝、3撤销；原bundle digest/witnesses/source/actor/time绑定；当前来源有效性独立历史'),
('有界查询','每页20并最多131072记录字节，继续原cursor；每report最多32工件，来源最多64'),
('实际HTTP','七控制HTTP同既有Rentals服务，真实当前会话/CSRF/原幂等，无另起服务'),
('审核台接线','Web实际挂载人工检查来源/导入/见证核对/批准拒绝撤销/选择两证据确认原槽'),
('前端恢复','本会话安全journal保存原path/key/body/control-base，未知回包不换原键，不接受注入路径或私钥字段'),
('账户代次','账户变化清UI并拒迟到读/写/文件读取，安全meta按owner隔离，不借另一原会话配置'),
('配置和退役','当前host可选来源缺省不开检查；部分/错误配置启动拒绝；归档来源退役仍可读/撤销不授新确认'),
('测试定义','协议/回执/离线CLI/host配置/HTTP/SQL原子与真实锁等待/TS原键恢复用例只写源码'),
('完整范围','同一R026全56/222仍ACTIVE；CF02后统一验证，DEV55延后/DEV32无真实证明OFF')]
ITEMS=[('282','独立人工检查签名工件和内容无关见证','原范围/source/method/时间/完整见证闭合，非硬件证明；未验证'),('283','预先批准的独立来源与钥用途隔离','有界配置/当前角色/资源环境、source退役和设备/平台分钥；未验证'),('284','待审检查证据与原字节事务归档','原bundle/key/ID保存、PENDING证据及原事件同事务；未验证'),('285','不同审核人明确审核和不可变撤销','批准/拒绝/撤销原版状态及见证摘要、角色分权；未验证'),('286','来源撤销和锁等待后当前重核','来源不可变撤销、退役归档恢复、fresh statement防旧snapshot；未验证'),('287','原物理清理确认消费检查归档','签名/工件/来源/两证据当前核验，旧直接APPROVED行无权；不释放预算'),('288','离线人工检查签名和七HTTP宿主入口','明确人工确认、bounded regular来源钥和CREATE_NEW输出，同现有服务；未验证'),('289','Web独立检查审核台和原请求恢复','来源/工件/见证/分权审核撤销/原槽确认与owner代次原key恢复；未验证'),('290','检查链测试源码及旧角色夹具补正','协议/SQL/锁等待/CLI/host/HTTP/TS定义未运行，granted_by必填修正'),('291','031双份迁移权威契约与全量台账','INT170—176/DATA123—126，031未迁移，全56/222保持开放')]
REMAINING=['双方ready生产/独立可用区间与可信小时计量、付费续租资金及原附约应用、预算资格和累计账务退款对账',
'人工检查方法/实际人员资格及物理见证真机验收；无真实工件不启用独立证据，自动设备观察和硬件远程证明属于不同能力',
'来源签名钥安全分发/轮换退役、人工现场记录可访问性与独立审核实际流程验收，不以合成工件证明物理事实',
'标准媒体SDK/跨设备原会话relay/独立买方配对、Android LLM音频3D/JNI E2E及分段缓存',
'同启动周期崩溃/旧无binding历史/丢钥/路径冲突/未知root/证书轮换等受控恢复',
'低权限完整运行包、跨平台LM Studio/实际配方、全局内存磁盘背压及其他全56/222生产接线与测试源码',
'CF02全量齐备后统一构建测试集中修复、真实适用设备/渠道/密码性能验收、媒体及最终完整源码包']
TEST_FILES=['dev/src/client/protocol/rentalinspection/inspection_test.go','dev/src/internal/rental/inspection_test.go','dev/src/tests/integration/rental_inspection_test.go','dev/src/client/cmd/p11-node/rental_inspection_test.go','dev/src/api/tests/rental_inspection_http_test.go','dev/src/api/cmd/p11-api/rental_test.go','dev/src/frontend/packages/core/tests/rental-inspection.test.ts']
SOURCES=[ANNEX,CONTRACT,TOOL,'dev/planning/编号登记-v1.0.json','scripts/白皮书契约数据.py','scripts/技术开发数据.py','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v31.json','dev/src/client/protocol/rentalinspection/inspection.go','dev/src/internal/rental/inspection.go','dev/src/internal/rental/inspection_queries.go','dev/src/internal/rental/service.go','dev/src/internal/rental/cleanup.go','dev/src/internal/identity/sessions.go','dev/src/api/cmd/p11-api/rental.go','dev/src/api/internal/http/rental_inspection.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/client/cmd/p11-node/main.go','dev/src/client/cmd/p11-node/rental_inspection.go','dev/src/frontend/packages/core/src/rental-inspection.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts','dev/src/web/src/rental-inspection.tsx','dev/src/web/src/main.tsx','dev/src/tests/integration/rental_cleanup_test.go','dev/src/tests/integration/seller_finance_test.go']+TEST_FILES
AFFECTED={'DEV-01','DEV-02','DEV-04','DEV-17','DEV-18','DEV-20','DEV-27','DEV-33','DEV-35','DEV-36','DEV-40','DEV-48','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(n):return (ROOT/n).read_text(encoding='utf-8')
def load(n):return json.loads(read(n))
def write(n,v):
 p=ROOT/n;p.parent.mkdir(parents=True,exist_ok=True);crlf=chr(13)+NL;ending=crlf if p.exists() and crlf.encode() in p.read_bytes() else NL;p.write_bytes(v.replace(crlf,NL).replace(NL,ending).encode('utf-8'))
def dump(n,v):write(n,json.dumps(v,ensure_ascii=False,indent=2)+NL)
def top(n,v):first,rest=read(n).split(NL,1);write(n,first+NL+NL+'<!-- R026-RCI-CURRENT -->'+NL+v+NL+'<!-- /R026-RCI-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('RCI already materialized; do not replay older progress authoring')
 source='docs/技术开发/database/migrations/'+MIGRATION;target='dev/src/internal/persistence/migrations/'+MIGRATION;manifest='dev/src/internal/persistence/migrations/source-v31.json'
 if (ROOT/target).exists() or (ROOT/manifest).exists():raise RuntimeError('031 already registered: inspect before changing source bytes')
 raw=(ROOT/source).read_bytes();(ROOT/target).write_bytes(raw);digest=hashlib.sha256(raw).hexdigest()
 dump(manifest,{'source':source,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'031 independent MANUAL original cleanup inspection archives, distinct review/revocation/current source and atomic evidence/events; not hardware attestation, usage or funds; SOURCE_ONLY and unapplied'})
 tests=[]
 for f in TEST_FILES:
  names=re.findall(r'^func (Test\w+)\(',read(f),re.M) if f.endswith('.go') else re.findall(r"^test\('([^']+)'",read(f),re.M)
  if f.endswith('p11-api/rental_test.go'):names=[n for n in names if n=='TestRentalInspectionConfigurationRequiresBoundedIndependentSources']
  for name in names:tests.append({'id':f'RCI-T{len(tests)+1:03}','name':name,'source':f,'status':'SOURCE_ONLY_NOT_EXECUTED'})
 dump(CONTRACT,{'schema':'p11.rental-independent-manual-inspection-source/1','authority':ANNEX,'phase':'CODE_FIRST','method':'MANUAL_PHYSICAL_INSPECTION_1','requirements':[{'id':f'RCI-{i:03}','title':t,'constraint':b,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(t,b) in enumerate(REQ,1)],'tests':tests,'controls':['INT-170','INT-171','INT-172','INT-173','INT-174','INT-175','INT-176'],'tables':['DATA-123','DATA-124','DATA-125','DATA-126'],'remaining':REMAINING,'validation':'NOT_RUN'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','method':'MANUAL_PHYSICAL_INSPECTION_1','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'compiled_or_executed':False,'manual_observation_production_source_wired':True,'signed_manual_record_is_hardware_attestation':False,'real_manual_physical_inspection_accepted':False,'migration':MIGRATION,'migration_applied':False,'funds_or_trusted_usage_qualified':False,'full_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for value in [plan,status,stage]:
  value['rental_independent_inspection_integration']=deepcopy(integration);value['latest_source_notice']=ZH
  if 'rental_cleanup_integration' in value:value['rental_cleanup_integration']['independent_manual_inspection_current_source']=CONTRACT;value['rental_cleanup_integration']['remaining']=REMAINING
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['independent_inspection_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['independent_inspection_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='RCI001—040 / IMP282—291；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':t,'status':b} for n,t,b in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['rental_inspection_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for n,v in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(n,v)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF02全量生产接线与测试源码齐备后集中验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试定义未编译运行，031未迁移，无真实观察/模型设备渠道验收/新媒体。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项仍未验收。','']+backlog)+NL)
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF02，尚未统一验证或最终交付。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+rows+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# 独立人工清理检查与分权审核源码','','**RCI001—040 / SOURCE_ONLY / NOT_EXECUTED / 同一R026。**',ZH,'','## 原始事实与授权边界','','本路径是明确配置的独立人工物理检查：观察者须实际核对声明检查项，再用与平台/设备分离的观察签名钥形成原工件。签名只认证声明来源，不自动探测GPU、不证明严格增强保密或高级残留不可恢复。观察者、source配置批准者和审核者三方不同，均当前有效OPERATOR，且不等于原买卖双方。无真实人员和见证工件不得启用这条检查来源。','', '原设备清理报告PENDING → 人工现场检查/原见证记录 → 明确确认的离线签名 → 当前观察者提交工件 → PENDING证据/不可变原字节/event → 不同审核者核对见证并批准或拒绝 → 最终ConfirmCleanup重验原归档/来源/角色/两证据 → 原物理代数CAS。检查批准不等于物理已释放，物理FREE仍不释放预算/确认小时用量/费用/退款。','', '检查来源预先配置P11_RENTAL_INSPECTION_SOURCES_FILE，P11_RENTAL_INSPECTION_SOURCES_1/sources最多64。每来源固定source_id/key_id/observer/provisioner/public/resource/env/time/approvalDigest，不从来件公钥建立信任。独立配置批准仍须真实授权流程；这里只完成代码接线。','', '离线命令：p11-node inspect-cleanup-sign -source <absolute-public-source> -signer <absolute-original-private-signer> -output <new-absolute-bundle> -confirm-manual-observations；stdin仅原inspection_id/evidence_type/scope/observed_at/valid_until及两项check/outcome/physical_record_ref。不会生成钥、自动检查硬件、网络提交或批准。输出CREATE_NEW，Sync/Close；原签名工件须自行保管和核对。私钥文件只在明确签名进程读取，不能上传审核台。','', '原source/witness/artifact按Go精确字段序JSON及固定ASCII/LF签名；只含ASCII IDs/hash/canonical时间，时间为UTC微秒精度或更粗；工件最多8192、单见证4096、全bundle32768字节。每report最多32检查，有界列表20和131072字节；提交/审核/来源撤销均原key/body恢复。来源SHARE与撤销UPDATE互斥，等锁后新语句核撤销。', '', '前向031新增DATA123来源/DATA124来源撤销/DATA125原工件/DATA126动作，001—030原字节保留。031双份SHA登记但未迁移；SQL见证结构闭合不代替服务Ed25519验证。旧直接APPROVED清理证据没有authenticated inspection，将不再作为新清理释放依据，原历史保留，不自动转正。','','## 控制与审核台','','七新增控制INT170—176：submit/get/list/review/revoke原检查，list/revoke原来源；同原Rentals服务，无另起服务。Web当前OPERATOR审核台提供原报告/来源查询、原签名文件有界导入、见证记录核对、明确批准拒绝/撤销和选择两证据确认原物理槽，所有write有CSRF/当前身份和原幂等。原请求journal按owner/control-base隔离，未知回包保留原正文/原key，账户变化拒绝迟到响应。UI仅声明客户端摘要核对、服务端重验签名，不把浏览器parsing当密码证明。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| RCI-{i:03} | {t} | {b} |' for i,(t,b) in enumerate(REQ,1)]+['','## 未执行测试定义','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f"| {t['id']} | {t['name']} | 未编译/未运行 |" for t in tests]+['','## 全量待办','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','[全部56任务222子项台账](../../dev/progress/R026-恢复后的全量开发台账.md)。DEV55延后，DEV32无真实证明OFF；无本地虚拟化或子代理。旧RLC/ACR合同只保留历史状态，当前人工检查增量不回写旧检查点。']
 write(ANNEX,NL.join(notes)+NL)
 for n,b in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(n,b+NL+NL+'[RCI source / 人工检查源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for n,b in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(n).split(NL,1);write(n,first+NL+NL+'- '+b+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[RCI source](../../'+ANNEX+')')
 notice=ZH+NL+NL+'当前唯一增量作者为dev/tools/整理R026独立清理检查源码.py，只生成一次，禁止重跑旧ACR/RLC/ARI等覆盖新进度。031随源码保存后亦冻结，只加032+，原001—030/端侧DDL/第三方源不改。CF02所有56/222生产接线/测试源码齐备前不编译/测试/核验/迁移/真实DB模型设备浏览器；无本地虚拟化或子代理。'
 for n in ['AGENTS.md','dev/AGENTS.md']:write(n,read(n)+NL+NL+'## R026 RCI独立人工清理检查与分权审核（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'migration_source_sha256':digest,'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
