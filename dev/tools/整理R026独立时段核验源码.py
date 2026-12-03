"""RIV one-shot source/document authoring only. Never run product validation."""
from collections import Counter
from copy import deepcopy
from pathlib import Path
import hashlib,json,re
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-独立时段核验与来源分权源码.md'
CONTRACT='docs/技术开发/contracts/rental-interval-verification-source-v1.json'
TOOL='dev/tools/整理R026独立时段核验源码.py'
MIGRATION='034_rental_interval_verifications.sql'
ZH='RIV补入独立时段核验生产接线：预先配置分用途计量公钥/原设备/资源环境物理摘要，独立来源申请及后续不同METER_REVIEWER资格批准，必须在原候选时段开始前获批；候选固定原scope/hash与独立所有权/端点原记录签名绑定，1—5个交替可用/故障/未知分段完整覆盖原候选。PENDING原字节与事件同事务，原指定审核人批准拒绝、不可变撤销及最多4份显式更正保留全部历史；设备候选仍CLAIMED。来源撤销/过期/角色设备变化不计当前时长；有界20行/131072字节分页，返回前同一DB快照/时间复核所有来源，纳秒不分页面取整，不补未上报空档。11项HTTP同原租赁宿主、离线sign-rental-interval显式原记录确认/独立pin/CREATE_NEW、共享TS原键正文恢复和Web工作台实际挂载。INT187—197/DATA133—137；197规划控制/170控制HTTP/137平台表，034双份只源码未迁移。测试定义均未编译运行，无新截图录屏；签名只认证外部计量记录，独立观测器/资格材料和真实物理事实未获验证，不产生最终账单、接受、收费、预算或物理释放。整会话累计账单/接受账务/付费续租、Android/独立买方路径/完整运行包及其余56任务222子项仍待，同一R026目标ACTIVE。'
EN='RIV wires independent interval verification: explicitly provisioned meter public keys with distinct purposes and original device/resource/environment/physical identity; source applications and a different current METER_REVIEWER qualification must commit before the original candidate begins. Signed original candidate/scope/hash bind external independent owner and endpoint record references/hashes. One to five alternating AVAILABLE/FAULT/UNKNOWN segments cover exactly that candidate. PENDING bytes/event commit together; original independent review, append-only withdrawal and at most four explicit corrections retain all history while DEVICE candidates stay CLAIMED. Expired/revoked sources or changed current roles/device identity cannot contribute current time. Bounded 20-row/131072-byte pages recheck all included sources at one final database snapshot/time; nanoseconds are not rounded by page and unreported gaps are never filled. Eleven HTTP controls use the existing rental host; offline sign-rental-interval requires explicit independent records, public pins and CREATE_NEW output; shared TS exact-key/body recovery and a mounted Web desk are wired. INT187–197/DATA133–137 bring 197 planned controls/170 HTTP controls/137 tables. Forward 034 is source-only/unapplied, every test definition uncompiled/unexecuted, with no new screenshots. Signatures authenticate external records, not qualified independent observer operation or physical truth. No final bill, buyer acceptance, charge, budget or physical release. Cumulative session billing/acceptance/accounting, paid renewal, Android, buyer-local trust/path, full runtime packs and the remaining complete 56 tasks/222 steps remain open in the same ACTIVE R026.'
ITEMS=[('313','独立时段核验固定签名与原记录协议','完整原候选/scope/来源/独立原记录摘要和1—5分段签名，未验证'),('314','计量来源独立配置和资格分权','事前来源申请、不同计量角色后续批准/拒绝、分钥/原设备环境/原证据，未验证'),('315','独立核验归档与分权审核事务','原PENDING字节/事件、原指定审核人和当前来源、原键正文恢复，未验证'),('316','来源与核验撤销及显式更正','不可变历史、原人角色和4份候选更正上限，不改设备CLAIMED，未验证'),('317','当前时段有界读取与最终快照','20行/131072字节、单DB时点复核、纳秒守恒、不分页取整或生成账单，未验证'),('318','独立原记录离线签名命令','显式记录/资格确认、独立platform pins、原candidate、CREATE_NEW无网络，未验证'),('319','共享TS恢复与Web计量工作台','11实际HTTP、owner/epoch/原控制源/原键正文、来源资格/时段审核页挂载，未验证'),('320','签名分段撤销及恢复测试源码','协议Fuzz/原生CLI/真实SQL事务/HTTP鉴权/前端晚到和守恒定义，未执行'),('321','034双份迁移与权威接口登记','INT187—197/DATA133—137、原字节摘要/分权/事件原子，不产生资金，未迁移'),('322','完整56任务222子项和双语同步','当前R026/CF02保持ACTIVE；累计账单/接受账务/真实资格仍待')]
REQ=[
('独立资格','设备签名采样只为CLAIMED，独立计量事实不得由候选自批或同人代替'),
('显式来源','宿主最多16份预装公有来源，不从来件安装公钥或自动选来源'),
('完整原范围','session/order/双方/device/resource/remote generation/environment/manifest及原报告SHA保持一致'),
('本机身份','原candidate local generation/physical/local approval与原准备三签名归档一致'),
('分钥','计量公钥与所有平台/检查/观察/设备钥分开，严格base64url公钥与原私钥匹配'),
('资格申请','原METER_AUTHORITY提交方法资格原记录引用/摘要与明确确认，初始PENDING不授权'),
('后续事务','来源申请/审核分属已提交事务，原不同METER_REVIEWER明确批准/拒绝，不同角色和主体'),
('时段前资格','来源须在原候选begins前已获批准，后来补批不能追认过去时段'),
('原批准scope','ApprovalScope的排序JSON摘要仅排自身evidence ref/hash，避免循环；exact证据类型/主体/期限/原字节联核'),
('当前资格','新核验和批准/旧键恢复重核原角色、当前设备公钥、有效期及来源撤销'),
('记录分层','独立方法和外部原记录由合格人员明确核对；工具不采集物理GPU证据，不把签名当事实'),
('双类原记录','每分段独立owner和endpoint原记录引用/SHA不同，跨段不重用引用；不存任务正文/私钥/凭据/私密路径'),
('固定签名','Statement固定ASCII/LF/末尾LF，完整域和值，设备/平台原签名独立重验'),
('原记录摘要','独立measurement原字节<=12288，bundle<=24576，保存完整metadata而不只非空ref'),
('分段完整','1—5个交替state、严格canonical UTC微秒，连续非重叠且首尾与原candidate精确相同'),
('结果规范','owner mismatch或endpoint unavailable为FAULT，存在unresolved为UNKNOWN，双项确认为AVAILABLE'),
('未知空档','既不跨candidate填未观察间隙，也不按签名/控制ALLOW补时'),
('计量窗口','recorded>=原end，提交与首次批准<=end+24h，来源有效期不超过366天'),
('原PENDING','原bundle/measurement bytes/hash、candidate/source/原回执、安全事件同事务，不改变candidate'),
('独立审核','v1 PENDING只能由原配置reviewer转v2批准/拒绝，不能本人/买家/卖家自审'),
('不可变撤销','v2只追加v3 REVOKED，保留原审核人和每笔原事件；撤销不重新收费或释放'),
('更正有界','同candidate最多4次核验，只有已提交REJECTED/REVOKED后才能新签新原记录，更正不删历史'),
('来源撤销','当前独立METER_REVIEWER撤销source只追加，不需要仍有效source，原key恢复，不复活旧资格'),
('只读历史','来源过期/撤销不删原签名或审核历史；当前时长另核资格，不借历史授当前执行或资金权'),
('锁后新读','订单/会话后按原证据/来源锁序，等待后独立语句读当前revocation/role/time'),
('最终时点','时长页全部included sources在同一最终DB快照/时间重核，早先行过期不能继续计时'),
('纳秒守恒','原分段纳秒可用/故障/未知和为该candidate时长，页面不floor成独立毫秒或按页舍入金额'),
('分页有界','单页20条和131072行字节，序号canonical1..65536、固定through；游标不得超过原报告高水'),
('分页非账单','through只冻结候选范围，不冻结未来审核；当前页不能当整会话meter/接受/资金'),
('来源有界','最多64历史来源/原资源加16预配置；最多80行/小于1MiB，不回退旧来源'),
('本人可读','原双方/原签名设备或当前独立角色有界读，兼任多角色本人不被误判独立审核人'),
('实际HTTP','11控制由既有routes manifest挂载到同一个rental.Service，cookie写仍Origin/CSRF'),
('离线签名','sign-rental-interval明确外部原记录确认、绝对路径/有界regular文件、原platform pins，不联网/探设备'),
('新建输出','签名前不覆盖source/signer/pins/candidate，输出CREATE_NEW，I/O未知留原工件不重签重投'),
('原键恢复','前端在POST前持久原body/key/source/owner/session，未知或401/403/429仍保原请求，不新造核验'),
('晚到隔离','session变更清投影、epoch拒晚到响应、不同control base/owner不能恢复，跨会话恢复先清旧页面'),
('明确false','view/时长页buyer_accepted=false/budget_released=false显式字段，任何记录不直接入账/释放'),
('前向冻结','001—033和既有端侧DDL/upstream保原字节，034只源未迁移，源码保存后也冻结'),
('真实资格','标准库/SQL/前端合成夹具不当真实人员/物理/GPU/手机/渠道/费用资格或80/96验收'),
('完整门槛','同一R026全56/222保留，CF02齐备前不编译测试核验迁移/密码模型设备浏览器；无虚拟化/子代理')]
REMAINING=[
'完整独立原计量观测器/证据材料生产与真实来源资格；当前签名只认证外部独立记录，不证明实际物理事实',
'整会话完整核验历史/故障累计meter statement、买方接受资格、预算实际消耗与追加镜像账/退款对账；不得把当前分页相加当账单',
'原付费续租quote/payment/addendum与本机应用；普通45秒ALLOW不是付费续租',
'候选原上传恢复后仍存活runtime显式恢复采集/本人UI；Android准备与候选/独立本地信任配对/真实买方路径/JNI E2E/音频3D与分段缓存',
'公开媒体SDK/实时流式和工具转换、完整低权限可替换实际运行包/LM Studio/全局资源背压、崩溃缺钥旧boot恢复及其他全部56/222生产接线',
'真实人员/来源、物理机手机、密码/性能、真实渠道资格和旧夹具升级；CF02齐备后的统一构建测试集中修复/适用组合验收、新媒体及最终完整源码包']
TEST_FILES=['dev/src/client/protocol/rentalmeter/record_test.go','dev/src/client/cmd/p11-node/rental_interval_meter_test.go','dev/src/tests/integration/rental_intervals_test.go','dev/src/api/tests/rental_intervals_http_test.go','dev/src/frontend/packages/core/tests/rental-meter.test.ts']
SOURCES=[ANNEX,CONTRACT,TOOL,'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v34.json','dev/src/client/protocol/rentalmeter/record.go','dev/src/client/protocol/rentalmeter/measurement.go','dev/src/client/protocol/rentalmeter/view.go','dev/src/internal/rental/interval_source.go','dev/src/internal/rental/interval_source_application.go','dev/src/internal/rental/interval_verification.go','dev/src/internal/rental/interval_queries.go','dev/src/internal/rental/service.go','dev/src/internal/identity/sessions.go','dev/src/api/cmd/p11-api/rental.go','dev/src/api/internal/http/rental_intervals.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/client/cmd/p11-node/rental_interval_meter.go','dev/src/client/cmd/p11-node/main.go','dev/src/frontend/packages/core/src/rental-meter.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts','dev/src/web/src/rental-meter.tsx','dev/src/web/src/main.tsx','dev/src/tests/integration/rental_test.go']+TEST_FILES
AFFECTED={'DEV-01','DEV-02','DEV-03','DEV-04','DEV-12','DEV-18','DEV-20','DEV-33','DEV-34','DEV-35','DEV-36','DEV-38','DEV-39','DEV-40','DEV-41','DEV-42','DEV-44','DEV-45','DEV-46','DEV-49','DEV-51','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(name):return (ROOT/name).read_text(encoding='utf-8')
def load(name):return json.loads(read(name))
def write(name,value):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending=chr(13)+NL if p.exists() and bytes([13,10]) in p.read_bytes() else NL;p.write_bytes(value.replace(chr(13)+NL,NL).replace(NL,ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+NL)
def top(name,value):first,rest=read(name).split(NL,1);write(name,first+NL+NL+'<!-- R026-RIV-CURRENT -->'+NL+value+NL+'<!-- /R026-RIV-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('RIV already materialized; do not replay this progress author')
 source='docs/技术开发/database/migrations/'+MIGRATION;target='dev/src/internal/persistence/migrations/'+MIGRATION;manifest='dev/src/internal/persistence/migrations/source-v34.json'
 if (ROOT/target).exists() or (ROOT/manifest).exists():raise RuntimeError('034 already saved; inspect before further change')
 raw=(ROOT/source).read_bytes();(ROOT/target).write_bytes(raw);digest=hashlib.sha256(raw).hexdigest()
 dump(manifest,{'source':source,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'034 immutable independent interval/source qualification/review/revocation records and original atomic events; current duration only, no buyer bill/acceptance/funds/release; SOURCE_ONLY/unapplied'})
 tests=[]
 for name in TEST_FILES:
  pattern=r'^func (Test\w+|Fuzz\w+)\(' if name.endswith('.go') else r"^test\('([^']+)'"
  for case in re.findall(pattern,read(name),re.M):tests.append({'id':f'RIV-T{len(tests)+1:03}','name':case,'source':name,'status':'SOURCE_ONLY_NOT_EXECUTED'})
 dump(CONTRACT,{'schema':'p11.rental-interval-verification-source/1','authority':ANNEX,'phase':'CODE_FIRST','requirements':[{'id':f'RIV-{i:03}','title':title,'constraint':body,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,body) in enumerate(REQ,1)],'tests':tests,'controls':[f'INT-{i}' for i in range(187,198)],'tables':[f'DATA-{i}' for i in range(133,138)],'remaining':REMAINING,'validation':'NOT_RUN'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'compiled_or_executed':False,'independent_external_record_archive_and_original_review_source_wired':True,'actual_independent_observer_or_qualified_meter_proven':False,'current_page_not_session_bill':True,'hourly_acceptance_accounting_or_paid_renewal_complete':False,'billable_hours_or_funds_qualified':False,'web_desk_mounted':True,'migration':MIGRATION,'migration_applied':False,'full_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for value in [plan,status,stage]:value['rental_interval_verification_integration']=deepcopy(integration);value['latest_source_notice']=ZH
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['interval_verification_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['interval_verification_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']=f'RIV001—{len(REQ):03} / IMP313—322；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':title,'status':body} for n,title,body in ITEMS]
 stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['rental_interval_verification_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(name,value)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF02全部生产接线与测试源码齐备后集中验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试定义未编译运行，034未迁移；没有实际独立计量、设备、渠道/资金资格或新媒体。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；全部222子项继续未验收。','']+backlog)+NL)
 recent=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF02，尚未统一验证或最终交付。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+recent+['','## 本阶段仍待完整接线','']+[f'{i}. {body}' for i,body in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# 独立时段核验与来源分权源码','',f'**RIV-001—{len(REQ):03} / SOURCE_ONLY / NOT_EXECUTED / 同一R026。**',ZH,'','## 已接线的完整路径','','预先安装公有来源配置 → 原计量方提交独立方法资格记录 → 后续不同审核人批准来源 → 仅该批准之后开始的原设备候选可提交独立记录 → 固定域计量签名/完整独立元记录归档 → 原指定审核人批准或拒绝 → 当前有效分段有界读取。来源撤销/核验撤销和新显式更正只追加，设备候选仍CLAIMED。','', '这条链的签名认证的是独立人员对外部原记录的声明。当前工具不产生GPU物理观察，owner/endpoint记录引用必须由具备资格的来源独立取得和保管，不能从设备自报合成。原方法、资格材料、物理真值仍需实际独立审核/验证；没有真实来源时不建立可信小时。','', '## 角色、期限与来源','','P11_RENTAL_INTERVAL_METER_SOURCES_FILE为可选原宿主配置，profile P11_RENTAL_INTERVAL_METER_SOURCES_1，最多16个source。计量钥与平台、检查、准备观察和设备钥分开。Source固定设备公钥/resource/physical/environment，有效期最多366天，ApprovalScope精确排序JSON摘要排除自身证据ref/hash。来源申请和资格证据PENDING/事件同事务；来源审核必须不同主体的当前METER_REVIEWER在后续已提交事务执行，且必须先于候选starts_at。不能用事后补批追认旧时段。','', '来源withdrawal在失效后仍允许当前独立审核人追加，禁止计量方或原买卖方自撤。当前role/device/source/expiry/原停工及撤权边界分别核验。旧记录仍读其原签名，不因当前资格失效删除历史。','', '## 原候选与独立记录','','Statement固定ASCII/LF/末尾LF签完整scope/source/candidate SHA/independent-record SHA/1—5分段。候选与原平台控制/准备设备存档分别验签；签名和摘要不是可信持续可用证明。分段严格UTC、最多微秒、连续/非重叠、首尾等于原候选、相邻状态交替；每段不同owner与endpoint记录ref/SHA。双confirmed为AVAILABLE；mismatch/unavailable为FAULT；其余UNKNOWN。未上报空档不补。提交和首次批准最迟原end+24小时；source自身窗口不能延长。','', 'PENDING1→APPROVED/REJECTED2→REVOKED3，原buyer/seller/计量方不可批准；原来源指定reviewer负责首次审核。每候选最多4份显式核验，只有先前已提交拒绝/撤销之后可追加更正；旧v/签名/字节和事件不改。','', '## 当前时长页与账务分界','','本人双方/原签名设备及当前独立角色受限读取，单页最多20条/131072行字节，canonical序号/原through高水；最多65536原候选。单页source投影经过锁等待后，在同一最终DB快照/时间复核全部纳入原核验。来源过期/撤销/角色改变或原STOP边界失效归UNKNOWN，不从旧APPROVED外观计时。','', '页内按纳秒保持AVAILABLE+FAULT+UNKNOWN等于该候选时长；不分页面floor毫秒，不按页计算费用。through只限制原候选范围，不冻结跨页审核快照；当前页不是完整整会话statement/接受/收费。整会话完整历史、累计一次取整、本人接受、预算消耗和追加镜像账仍待下一步生产接线。','', '## 实际入口与原请求恢复','','11控制INT187—197由既有rental.Service/原生API宿主实际挂载，cookie写仍Origin/CSRF，source digest路径严格小写64hex。共享TS严格字段/公有摘要/原范围/分段守恒校验，不能代替服务端签名核验；POST前保存原owner/base/session/path/body/key，未知/401/403/429不换键，epoch防晚到，跨会话恢复先清旧投影。Web账户页挂载来源申请/批准撤销、原工件导入/核验/撤销和替换式时段分页。','', '离线命令：p11-node sign-rental-interval -source <absolute-public-source> -signer <absolute-original-meter-signer> -pins <absolute-platform-pins> -candidate <absolute-original-canonical-report> -output <absolute-new-bundle> -confirm-independent-records。stdin只有verification_id和independent_record。签名工具只处理外部原记录，不生成物理事实/新钥、不联网、不自动批准，输出CREATE_NEW。私钥只在本地受控原文件读取，不进入页面/平台/日志。','', '## 034仅前向源码','','DATA133—137保存source/application/review/withdrawal与原核验/决策。原字节摘要、exact投影、同一原事务事件、后续分权审核、当前资格和原cutoff在触发器联核。SQL无法证明Ed25519或真实物理事实；Go仍独立验签。001—033和原native DDL/upstream保原字节，034未迁移；源码保存后同样冻结，后续只加035+。','', '## 需求逐项','','| 编号 | 主题 | 源码约束 |','|---|---|---|']+[f'| RIV-{i:03} | {title} | {body} |' for i,(title,body) in enumerate(REQ,1)]+['','## 测试定义，仅源码','','| 编号 | 定义 | 源码 | 状态 |','|---|---|---|']+[f"| {v['id']} | {v['name']} | {v['source']} | NOT_RUN |" for v in tests]+['','## 剩余完整范围','']+[f'{i}. {body}' for i,body in enumerate(REMAINING,1)]
 write(ANNEX,NL.join(notes)+NL)
 for name,body in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(name,body+NL+NL+'[RIV source / 独立时段核验源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for name,body in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(name).split(NL,1);write(name,first+NL+NL+'- '+body+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[RIV source](../../'+ANNEX+')')
 notice=ZH+NL+NL+'本批唯一增量作者为dev/tools/整理R026独立时段核验源码.py，仅生成一次，不重跑旧RAC/RRP/RCI等作者覆盖新版进度。034源码保存后也冻结，只加035+；001—033/端侧DDL/upstream原字节保留。CF02同一R026全部56/222生产接线与测试源码齐备前不编译/测试/核验/迁移/运行DB密码库模型设备APK浏览器；无本地虚拟化或子代理。'
 for name in ['AGENTS.md','dev/AGENTS.md']:write(name,read(name)+NL+NL+'## R026 RIV独立时段核验与来源分权（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'migration_source_sha256':digest,'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
