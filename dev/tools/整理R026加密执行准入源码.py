"""BE source/document authoring only. No compiler/test/validator/runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-加密执行租约与私有输入准入源码.md'
CONTRACT='docs/技术开发/contracts/blind-execution-admission-source-v1.json'
TOOL='dev/tools/整理R026加密执行准入源码.py'
MIGRATION='024_blind_execution_admission.sql'
MARKER='## R026 BE-001—050 加密执行租约与私有输入准入 / Blind execution admission source'
OPERATIONS=[('issueOriginalBlindExecution','POST','/blind-calls/{call_id}/execution'),
 ('getOriginalBlindExecution','GET','/blind-calls/{call_id}/execution'),
 ('claimOriginalBlindExecution','POST','/runner/blind-leases/claim'),
 ('reportOriginalBlindExecution','POST','/runner/blind-leases/{lease_id}/reports')]
SCHEMAS=['BlindTextExecution'+v for v in ['Manifest','Delivery','Cleanup','Report','Ack','Issue']]
TABLES={'blind_execution_leases':'DATA-090','blind_execution_reports':'DATA-091','blind_lease_revisions':'DATA-092'}
TESTS=['dev/src/client/protocol/blindexecution/manifest_test.go','dev/src/internal/blindtransfer/execution_test.go',
 'dev/src/tests/integration/blind_execution_test.go','dev/src/api/tests/blind_execution_http_test.go',
 'dev/src/client/crypto-gateway/endpoint/lifetime_test.go','dev/src/client/crypto-gateway/blind_input_native_test.go',
 'dev/src/client/protocol/devicecontrol/blind_execution_test.go','dev/src/client/supervisor/blind_input_test.go',
 'dev/src/client/adapters/llamaworker/blind_test.go']
REFS=[ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','scripts/白皮书契约数据.py','scripts/技术开发数据.py',
 'dev/planning/编号登记-v1.0.json','docs/白皮书/contracts/openapi-control-v3.0.json',
 'docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/source-v24.json','dev/src/client/protocol/blindexecution/README.md',
 'dev/src/internal/blindtransfer/README.md','dev/src/internal/blindtransfer/types.go','dev/src/internal/blindtransfer/types_test.go',
 'dev/src/client/crypto-gateway/blind_input.go','dev/src/client/crypto-gateway/endpoint/vault.go',
 'dev/src/client/supervisor/supervisor.go','dev/src/client/supervisor/blind_input.go',
 'dev/src/client/adapters/llamaworker/blind.go','dev/src/client/protocol/devicecontrol/blind_execution.go',
 'dev/src/internal/testsupport/blind_execution.go','dev/src/internal/testsupport/market.go',
 'dev/src/tests/integration/blind_transfer_test.go','dev/src/tests/integration/core_test.go',
 'dev/src/api/internal/http/blind_execution.go','dev/src/api/internal/http/server.go','dev/src/api/internal/http/routes.go',
 'dev/src/api/internal/http/routes.json','dev/src/api/cmd/p11-api/main.go','dev/src/api/cmd/p11-api/blind_execution.go']+TESTS
for package in ['client/protocol/blindexecution']:
 REFS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT/'dev/src'/package).rglob('*.go'))]
REFS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT/'dev/src/internal/blindtransfer').glob('execution*.go'))]
REFS=sorted(set(REFS))
TASKS={'DEV-02','DEV-03','DEV-10','DEV-12','DEV-15','DEV-17','DEV-18','DEV-20','DEV-21','DEV-23','DEV-29','DEV-30','DEV-31','DEV-51','DEV-53','DEV-54'}
ITEMS=[('150','独立E2E准入与本机批准契约源码','BE001—008：独立公开manifest/Approval、原双方公钥与密文绑定、不可伪造Accepted；未编译运行'),
 ('151','原资源签发领取与当前恢复源码','BE009—016：既有attempt/resource_locks双围栏、原预算资金、原claim绑定、只读原结果；未运行'),
 ('152','原租约续期停止及清理源码','BE017—028：45秒/硬截止、顺序原报告、追加revision、撤权隔离/精确清理且保留预算；024未迁移'),
 ('153','私有输入完整屏障与无钥监听源码','BE029—038：完整AEAD/END/预检后一次能力、正文清除、公开撤销监听/两payload槽及join；未调用密码库'),
 ('154','原Supervisor及原生推理桥接源码','BE039—044：独立typed提交、共用原inbox/物理门闩、真实安装检查/受控管道；常驻E2E Host/CLI仍待'),
 ('155','四HTTP宿主接线及安全边界测试源码','BE045—048：INT131—134、独立默认关闭issuer配置、原设备客户端和源测试定义；全部未执行'),
 ('156','原格式修正与BE全量文档同步','BE049—050：沿原Ed25519名称修正、合成桌面限额夹具、50约束/双语/全56任务222子项；非整轮完成')]
REQUIREMENTS=[
 ('独立准入','P11_E2E_TEXT_ADMISSION_1对子档位，原公共租约容器与原T1意义保持'),
 ('独立manifest','P11_E2E_TEXT_MANIFEST_1，不转换为PLAINTEXT/STANDARD manifest'),
 ('原双围栏','原call/attempt/device/resource、远端generation与本地generation各自保留'),
 ('原摘要域','JCS及P11/E2E/EXECUTION/MANIFEST域绑定原输入公开元数据与cipher清单'),
 ('本机独立批准','原Order/双方/环境/模型/政策/上限/硬截止来自本机Approval'),
 ('独立公钥信任','双方原bundle hash及独立issuer pin，incoming companion不自授信任'),
 ('私有实际请求','平台只见原冻结上限，prompt/实际max_tokens/stream不进新公开manifest'),
 ('不可变接受','Accepted不能由JSON构造，元数据和租约访问返回副本'),
 ('原FREE资源','只锁原资源，在线/新鲜/明确接单且无JOB/租赁owner时签发'),
 ('一次签发','同call换HTTP键仍返回同租约/代数，未知不替换设备或另发'),
 ('当前原资金预算','原call权限、当前资金/退款/资格/指定公钥与原预算每次重查'),
 ('原设备领取','真实设备签名且原capability，首次当前版本、已绑定按原版本恢复'),
 ('领取不可重绑','claim_key/body/device/capability固定，未知新nonce沿原请求'),
 ('024原子配对','新三表/原lease关联列延期闭合，001—023保持字节'),
 ('明确模式边界','底层UNBOUND_LEASE须新子档位才有E2E意义，旧数据不自动授权'),
 ('当前读取','失效或闭合只给STOP_REQUIRED，无历史可执行lease回包'),
 ('未过期才能续','原当前owner/lease及原角色资金公钥资格有效时追加'),
 ('原上下文固定','续期不得改订单/manifest/input/资源/任一围栏/硬截止'),
 ('有限期限','单租约最长45秒，初始裁到输入期限，续期不越原硬截止'),
 ('最终截止','已达最终截止仅可回原同lease；不重置本地单调截止'),
 ('顺序报告','原sequence单调连续，语义请求与安全回执持久化一次'),
 ('回执失效','旧进度重放不续期，已失效/被新revision取代则STOP'),
 ('终态关闭','CLOSED/REVOKED/EXPIRED不得成为新执行权限'),
 ('撤权到期隔离','保留原owner，STOPPING或QUARANTINED，不自动FREE'),
 ('完整原清理','原设备原claim、本地generation/manifest及三项完成标记'),
 ('精确代数释放','仅原owner和generation可清锁，不碰后来的租赁或JOB'),
 ('容量清理槽','报告最多16384，末段停止续期并保留最终清理槽'),
 ('财务不混淆','停止/清理不证明私有结果、独立usage或接受，原预算不释放'),
 ('默认关闭配置','独立显式P11_E2E_EXECUTION_FILE，无端点内容钥或自动信任'),
 ('有限维护','有界到期隔离/取消join，不运行内核或支付渠道'),
 ('完整输入屏障','完整AEAD/私有END/原清单/摘要/EOF后才发布一次输入能力'),
 ('原端点上下文','本机原SELLER内容钥/独立BUYER pin/原template/limits/model一致'),
 ('私有预检','完整原请求规范和实际max_tokens在本机检查，不先调用模型'),
 ('有界正文清除','单输入缓冲最多2MiB，使用及失败清除，不存明文hash'),
 ('一次消费','同原能力仅一次，原inbox未知不重新Submit正文'),
 ('无内容监听','新路径不创建明文文件、localhost内容HTTP或虚拟环境'),
 ('公开监听','CONTENT_LIFETIME无私钥副本，最多32，不占两payload密码槽'),
 ('撤销关联join','原本机key/peer撤销取消lifetime及原生原请求，结束等待join'),
 ('原监督器','SubmitBlindInput沿同一Receive/BeginSubmit/本地物理门闩'),
 ('专用typed适配','普通元数据和T1 InputAdapter不能代替BlindInputAdapter'),
 ('真实安装检查','原模型/配方/环境/能力与本地Config精确匹配，token总上限受控'),
 ('不降模式','E2E manifest身份和摘要一路保留，不伪造T1输入绑定'),
 ('受控进程管道','复用原llama.cpp原生worker和原请求取消，不新增TCP明文入口'),
 ('实际私有参数','实际输出上限/stream由私有预检决定并裁到冻结上限'),
 ('四HTTP接线','INT131—134显式编号、实际handler与同Service宿主'),
 ('权限与边界','cipher:transfer/原设备nonce/Cookie Origin-CSRF/64KiB JSON，无SDK key'),
 ('源码测试边界','公开/原生SQL/HTTP/设备/监听/typed拒绝定义，不冒充实测'),
 ('native组合定义','三项固定库私有输入组合定义，未编译或加载ABI'),
 ('沿原格式修正','新BT路径使用原Ed25519名称；合成桌面限额/费率夹具不改原公钥格式'),
 ('完整范围未验收','全56/222保留；Host/CLI、输出/SDK/JNI/计量等仍待；DEV55延后/DEV32无证明关闭')]

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n'
 p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,marker,content):
 p=ROOT/name;body=p.read_text(encoding='utf-8') if p.exists() else ''
 if marker in body:
  start=body.index(marker);end=body.find('\n## ',start+len(marker));body=body[:start].rstrip()+('\n\n'+body[end+1:] if end>=0 else '')
 write(name,body.rstrip()+'\n\n'+marker+'\n\n'+content.strip()+'\n')
def register():
 spec=importlib.util.spec_from_file_location('be_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 canonical=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS:api['components']['schemas'][schema]=deepcopy(canonical['components']['schemas'][schema])
 for number,(operation,method,path) in enumerate(OPERATIONS,131):
  code=f'INT-{number:03d}'
  if operation in registry['operations'] and registry['operations'][operation]!=code:raise ValueError('Preserve registered operation IDs')
  registry['operations'][operation]=code;api['paths'].setdefault(path,{})[method.lower()]=deepcopy(canonical['paths'][path][method.lower()])
  item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False};prior=next((r for r in routes['operations'] if r['operation_id']==operation),None)
  if prior is not None and prior!=item:raise ValueError('Preserve prior HTTP registration')
  if prior is None:routes['operations'].append(item)
 for table,code in TABLES.items():
  if table in registry['tables'] and registry['tables'][table]!=code:raise ValueError('Preserve registered DATA IDs')
  registry['tables'][table]=code
 routes['scope']='94 explicit original control/content/public-directory/blind-transfer/E2E-admission source registrations. Conditional E2E admission is not complete resident Host/output/SDK/JNI integration. SOURCE_ONLY.'
 for name,value in [('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes),('docs/白皮书/contracts/openapi-control-v3.0.json',api)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('Registered 024 immutable; append 025+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();migration={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'024 independent E2E admission and original progress, SOURCE_ONLY/unapplied; native T1 guards retained'}
 name='dev/src/internal/persistence/migrations/source-v24.json'
 if (ROOT/name).exists() and load(name)!=migration:raise ValueError('Preserve registered migration metadata')
 if not (ROOT/name).exists():dump(name,migration)
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 body=body.replace('native_cleanup_recoveries native_result_deliveries"','native_cleanup_recoveries native_result_deliveries blind_execution_leases blind_execution_reports blind_lease_revisions"')
 body=body.replace('17:"createJob getJob"','17:"createJob getJob issueOriginalBlindExecution getOriginalBlindExecution"')
 body=body.replace('18:"claimLease getExecutionManifest getExecutionInput recordAttemptProgress"','18:"claimLease getExecutionManifest getExecutionInput recordAttemptProgress claimOriginalBlindExecution"')
 body=body.replace('20:"cancelJob recordAttemptCleanup"','20:"cancelJob recordAttemptCleanup reportOriginalBlindExecution"')
 if "'blind_execution_admission_source':" not in body:body=body.replace("      'unproven_capabilities':","      'blind_execution_admission_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','forward_source':'"+MIGRATION+"','migration_executed':False,'conditional_issuer_claim_renew_cleanup_private_input_native_bridge_source_wired':True,'resident_host_output_sdk_jni_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':",1)
 write(name,body);name='dev/src/tests/integration/core_test.go';write(name,(ROOT/name).read_text(encoding='utf-8').replace('tables != 89 {','tables != 92 {'))
 return migration,{'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3}
def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8')
  for name in re.findall(r'^func (Test\w+)\(',raw,re.M):tests.append({'id':f'BE-T{len(tests)+1:03d}','name':name,'source':source,'native_build_tag':raw.startswith('//go:build p11_sodium &&'),'status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def describe(counts):
 return ('BE新增独立E2E manifest/本机批准、原物理门闩原子签发/领取/恢复、45秒顺序追加续期/停止隔离/原代数清理、完整私有输入一次能力/公开撤销监听、原Supervisor与llama.cpp专用提交桥及四HTTP同Service宿主源码。'
  f"024/DATA090—092仅源；当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}平台表/{counts['control_http_operations']}控制HTTP及3个既有SDK入口。"
  '条件性租约仍要求私有AEAD/END/本机政策；清理不释放原预算或证明usage/接受。常驻E2E Host命令日志/恢复/配置CLI、私有输出/delivery/签收、SDK本机入口/JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量、显式密钥/未知文件恢复和其余56/222生产接线仍待。'
  '同一R026全量生产接线和测试源码齐备后集中验证；本次不是开发轮完成。')
def documentation(tests,counts,text):
 zh='R026新增[BE-001—050]('+ANNEX+')：'+text+f' 本次{len(tests)}项新测试定义含3项native组合，均未编译运行；没有新截图/录屏。'
 en=('R026 adds [BE-001–050]('+ANNEX+'): independent E2E manifest/local approval, original physical-lock issuance/claim/recovery, append-only 45-second revisions, revocation/quarantine/exact-generation cleanup, complete private-input capability/public-only revocation watch, original Supervisor/native llama.cpp submission bridge and four same-service HTTP bindings. '
  f"024/DATA090–092 are unapplied source: {counts['planned_control_operations']} planned operations/{counts['registered_control_schemas']} schemas/{counts['platform_tables']} tables/{counts['control_http_operations']} control HTTP and three existing SDK entries. "
  f'{len(tests)} new test definitions including three native compositions are uncompiled/unexecuted; no new media. '
  'A lease still requires private AEAD/END/local-policy checks. Cleanup grants no usage, acceptance or budget release. Resident E2E Host journal/recovery/configuration/CLI, private output/delivery/receipts, local SDK entry, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow/independent metering, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,MARKER,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S)
  body=body.replace('以上 BT 说明','以上 BE 说明').replace('The BT notice above','The BE notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-BE-CURRENT -->\n'+content+'\n<!-- /R026-BE-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[BE-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,MARKER,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md']:section(name,MARKER,zh.replace('(docs/技术开发/','('))
 for name in ['dev/src/client/README.md','dev/src/client/crypto-gateway/README.md','dev/src/client/node/README.md']:
  prefix='(../../../docs/' if name=='dev/src/client/README.md' else '(../../../../docs/';section(name,MARKER,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,MARKER,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧BT/ER/IC/KE及此前整理器覆盖当前BE状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—024平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加025+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'## BE 编号需求约束索引','| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| BE-{i:03d} | {n} | {c} |' for i,(n,c) in enumerate(REQUIREMENTS,1)))
 section(ANNEX,'## BE 测试源码定义索引','| 编号 | 定义 | 源码 | Native tag | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))
 for name in ['dev/src/internal/blindtransfer/README.md','dev/src/client/protocol/blindexecution/README.md']:section(name,MARKER,zh.replace('(docs/','(../../../../docs/')+'\n\n'+en.replace('(docs/','(../../../../docs/'))
def main():
 migration,counts=register();tests=inventory();text=describe(counts)
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'BE001—050','annex':ANNEX,'source_contract':CONTRACT,
  'conditional_issuer_claim_renew_stop_cleanup_source_wired':True,'private_input_supervisor_native_bridge_source_wired':True,
  'resident_host_journal_cli_private_output_sdk_jni_complete':False,'private_physical_execution_or_usage_verified':False,
  'migration_executed':False,'compiled_or_executed':False,'new_media_captured':False,'full_development_round_complete':False,
  'test_definition_count':len(tests),**counts,'remaining':['常驻E2E Host命令日志/恢复/配置CLI与物理组合','私有输出/delivery/签收和本机SDK受控入口','JNI/媒体/LOCAL_SEGMENTED_1/全局4MiB流控/独立计量','显式密钥/未知文件恢复与全56/222其余生产接线','全量生产及测试源码齐备后集中验证，DEV55延后/DEV32无证关闭']}
 dump(CONTRACT,{'profile_id':'P11_BLIND_EXECUTION_ADMISSION_SOURCE_1','authority':ANNEX,'source_refs':REFS,'source_migration':migration,'development_policy':'dev/开发轮次执行规则.md','requirements':[{'id':f'BE-{i:03d}','title':n,'constraint':c,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(n,c) in enumerate(REQUIREMENTS,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['blind_execution_admission_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['blind_execution_admission_source_limit']=text
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['blind_execution_admission_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：BE001—050 / IMP150—156；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'blind_execution_admission_test_definitions':{'tests':tests,'ids':[t['id'] for t in tests],'status':'SOURCE_ONLY_NOT_EXECUTED'}})
 stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。150—156仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']
 lines += [f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines += ['',text,'',f'本次{len(tests)}项BE测试定义含3项native组合，全部未编译运行。024未迁移；001—024双份SQL/source及固定字节保留。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|']
 current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n');documentation(tests,counts,text)
 print(json.dumps({'source_document_generation':'BE001—050 / IMP150—156','unexecuted_test_definitions':len(tests),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
