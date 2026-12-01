"""BH source/document authoring only; no compiler/test/validator/runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md'
CONTRACT='docs/技术开发/contracts/blind-resident-host-source-v1.json'
TOOL='dev/tools/整理R026常驻加密执行源码.py'
MIGRATION='026_blind_claim_receipts.sql'
MARKER='## R026 BH-001—050 常驻加密执行与原密文生产接线 / Resident blind execution host source'
OPERATIONS=[]
SCHEMAS=['BlindTextExecutionDelivery']
TABLES={'blind_claim_receipts':'DATA-095','blind_claim_cursors':'DATA-096'}
TESTS=['dev/src/client/protocol/devicecontrol/blind_poll_test.go','dev/src/tests/integration/blind_claim_poll_test.go',
 'dev/src/client/node/host_blind_state_test.go','dev/src/client/node/host_blind_input_test.go',
 'dev/src/client/protocol/textoutput/blind_test.go','dev/src/client/adapters/llamaworker/blind_output_test.go',
 'dev/src/client/cmd/p11-node/blind_test.go','dev/src/client/supervisor/blind_output_test.go',
 'dev/src/client/crypto-gateway/custody_stream_native_test.go']
REFS=[ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','scripts/白皮书契约数据.py','scripts/技术开发数据.py',
 'docs/白皮书/contracts/openapi-control-v3.0.json','dev/planning/编号登记-v1.0.json',
 'docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/source-v26.json','dev/src/internal/blindtransfer/execution_read.go',
 'dev/src/internal/blindtransfer/claim_receipt.go','dev/src/internal/testsupport/blind_text.go',
 'dev/src/tests/integration/core_test.go','dev/src/client/node/host_policy.go','dev/src/client/node/host_store.go',
 'dev/src/client/node/host_commands.go','dev/src/client/node/host_agent.go','dev/src/client/node/host_native.go',
 'dev/src/client/node/provider.go','dev/src/client/node/provider_blind.go','dev/src/client/supervisor/supervisor.go',
 'dev/src/client/supervisor/blind_input.go','dev/src/client/supervisor/blind_output.go',
 'dev/src/client/execution/blind_result.go','dev/src/client/adapters/llamaworker/adapter.go',
 'dev/src/client/adapters/llamaworker/blind.go','dev/src/client/adapters/llamaworker/blind_output.go',
 'dev/src/client/protocol/textoutput/render.go','dev/src/client/protocol/textoutput/blind.go',
 'dev/src/client/protocol/devicecontrol/blind_poll.go','dev/src/client/crypto-gateway/custody_stream.go',
 'dev/src/client/crypto-gateway/ciphercustody/recover.go','dev/src/client/cmd/p11-node/main.go',
 'dev/src/client/cmd/p11-node/blind.go']+TESTS
REFS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT/'dev/src/client/node').glob('host_blind*.go'))]
REFS=sorted(set(REFS))
TASKS={'DEV-02','DEV-03','DEV-06','DEV-07','DEV-10','DEV-15','DEV-17','DEV-18','DEV-19','DEV-20',
 'DEV-21','DEV-23','DEV-24','DEV-26','DEV-27','DEV-29','DEV-30','DEV-31','DEV-37','DEV-51','DEV-53','DEV-54'}
ITEMS=[('164','独立常驻E2E配置与原Host日志源码','BH001—010：独立批准/pin/公钥/物理绑定、AEAD原命令分支、原生DDL保持；未编译运行'),
 ('165','原领取回执与有界空轮询源码','BH011—020：永久原BOUND、按设备能力单调空轮询、原正文/原号、高水位和已知空记录压缩；026未迁移'),
 ('166','原输入接收续期与一次提交源码','BH021—030：先RECEIVE、预期请求撤销、原块私有完整屏障、原始/当前签名分离与一次BeginSubmit；未运行'),
 ('167','原生私有三协议输出源码','BH031—034：独立E2E输出能力、一次排空、共用JSON/SSE编码、成功尾边界；无T1转换'),
 ('168','受控加密管道与原密文补传源码','BH035—042：首个原intent才开生产者、公开监听/pipe join、原文件一次检查/分块补传、READY恢复、过期容量暂停；未调用密码库'),
 ('169','常驻控制清理及五CLI源码','BH043—047：同门闩/原生slot、单控制循环、实际原清理与所有者join、五项原生CLI；特殊未知恢复继续待'),
 ('170','BH安全边界与失败恢复测试源码','BH048：公开/SQL/Host元数据/编码/适配器/CLI/私有native组合定义；全部未编译运行'),
 ('171','BH完整约束与双语文档进度同步','BH049—050：50项约束、026双份SQL/source、双语README/变更及56任务222子项；非整轮完成')]
REQUIREMENTS=[
 ('独立Host档位','P11_E2E_EXECUTION_HOST_1，旧明文配置继续分离'),
 ('独立issuer pin','本机明确核验的Ed25519 pin，响应不安装信任'),
 ('独立合同公钥','原C2C双方/订单/合同/政策/原双方bundle hash和上限'),
 ('真实本机安装','实际模型/配方/环境/内核版本逐字段符合本机批准'),
 ('物理资源绑定','实际GPU UUID/PCI/选择和唯一physical digest一致'),
 ('单常驻所有者','原Host同时一个原生Session，切换须实际关闭'),
 ('共用物理门闩','原执行账本与JOB/租赁/个人/维护门闩保持共用'),
 ('无T1转换','E2E私有输入/输出能力不构造PLAINTEXT/STANDARD manifest'),
 ('原AEAD日志','仅固定原元数据/密文引用，配置与命令绑定原Host'),
 ('端侧DDL冻结','旧Host/执行账本/登记DDL/source原字节不修改'),
 ('原领取请求','真实原设备、原键/正文/版本/能力稳定绑定'),
 ('BOUND永久回执','实际原租约领取结果不替换、不复用给别的执行'),
 ('明确NO_OFFER','无lease/manifest/issuer的原空结果不授执行'),
 ('单调空轮询','bseq完整能力hash和规范正整数，按设备/能力递增'),
 ('原正文不可改','同空结果/同号只重放同正文，改body拒绝'),
 ('旧号不复活','过期空号/跳号/换能力/畸形保留前缀不授新租约'),
 ('已知空结果压缩','仅已确认NO_OFFER可压缩，本机高水位AEAD及事务保存'),
 ('真实历史保留','实际任务/BOUND/未知响应和财务义务不压缩删除'),
 ('有界容量','空轮询不无限增表；随机兼容历史和真实命令仍有显式额度'),
 ('当前设备资格','首次新领取当前版本和真实原调用/资金/资源授权'),
 ('先原RECEIVE','下载前记录原租约/本地代数与单调guard，无内容执行'),
 ('预期原请求','无内容expected tombstone仅服务未进入请求的精确撤销'),
 ('真实ABSENT门槛','仍可未来开始时只UNKNOWN；Cancel后才ABSENT/空清理'),
 ('原端点私有输入','原独立本机钥库/原peer，缺失或撤销不换钥匙'),
 ('原密文读取','32KiB原索引/长度/规范base64url/hash，原请求有界超时'),
 ('完整输入屏障','AEAD/FINAL/END/原manifest/EOF/预检后一次私有能力'),
 ('原报告日志','先保存原顺序报告/key/body，再发；ACK先持久再应用'),
 ('原45秒续期','当前真实授权内顺序追加，原硬截止/本机单调guard不延长'),
 ('原始与当前分离','RECEIVE摘要不替换，current签名必须原owner/manifest并实际应用'),
 ('一次BeginSubmit','仅原已收到的RECEIVED owner可一次提交；未知和重开不重跑'),
 ('独立私有输出','BlindTextOutput绑定原hold/manifest/native请求且一次排空'),
 ('三协议共享编码','Chat/Responses/Messages分别验证准入后共享JSON/SSE格式化'),
 ('私有stop边界','原stop内容仅内存、按原index取、清理清除'),
 ('不伪成功尾','原生失败/取消/UTF8/字节溢出或缺终态不输出成功END/尾事件'),
 ('一次密文意图','首个cipher intent先持久化，原stream/epoch不重建'),
 ('惰性私有生产','只有首次生产才打开原生输出/私有Content-Type，READY不再调用'),
 ('撤销与pipe join','CONTENT_LIFETIME跨生产/加密，两端pipe和生产者全部join'),
 ('无明文持久层','无明文结果库/内容端口/VM；仅有界编码与原密文文件'),
 ('原输出模板','原BO delivery/object/stream/双方公钥/上下文完整校验并冻结hash'),
 ('有界原字节上传','原文件整体检查后顺序读取32KiB，不每块重扫整文件'),
 ('READY恢复无执行','仅已有原密文恢复，不开模型/明文reader或新intent'),
 ('容量到期处理','过期取消/join原文件清理，容量不足BUSY/接单暂停'),
 ('实际停止证据','原watchdog/adapter确认后清理，PID丢失/TTL/CancelACK不是证明'),
 ('原清理报告','本机原命令CLEANED和manifest hash通过才报告；不释放预算'),
 ('所有者join','控制/报告/input/output/watchdog/原生进程结束后才关Store'),
 ('五CLI安全入口','配置/状态/run/原输出恢复/清理报告，固定无内容诊断'),
 ('未知显式关闭','过期未RECEIVE/孤进程/丢钥/未知文件不推断不存在或自动重建'),
 ('测试定义仅源','公开/SQL/元数据/编码/适配器/CLI/native组合均未编译运行'),
 ('不冒资金资格','无实际GPU/手机/支付/商用许可/硬件增强/可信usage或正式接受结论'),
 ('完整范围保持','同56任务222子项仍待；SDK/JNI/媒体/全局流控/独立计量接受继续，DEV55延后/DEV32无证关闭')]

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True)
 ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n'
 p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,marker,content):
 p=ROOT/name;body=p.read_text(encoding='utf-8') if p.exists() else ''
 if marker in body:
  start=body.index(marker);end=body.find('\n## ',start+len(marker));body=body[:start].rstrip()+('\n\n'+body[end+1:] if end>=0 else '')
 write(name,body.rstrip()+'\n\n'+marker+'\n\n'+content.strip()+'\n')

def register():
 spec=importlib.util.spec_from_file_location('bh_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 canonical=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS:api['components']['schemas'][schema]=deepcopy(canonical['components']['schemas'][schema])
 for number,(operation,method,path) in enumerate(OPERATIONS,138):
  code=f'INT-{number:03d}'
  if operation in registry['operations'] and registry['operations'][operation]!=code:raise ValueError('Preserve registered operation IDs')
  registry['operations'][operation]=code;api['paths'].setdefault(path,{})[method.lower()]=deepcopy(canonical['paths'][path][method.lower()])
  item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False};prior=next((r for r in routes['operations'] if r['operation_id']==operation),None)
  if prior is not None and prior!=item:raise ValueError('Preserve prior HTTP registration')
  if prior is None:routes['operations'].append(item)
 for table,code in TABLES.items():
  if table in registry['tables'] and registry['tables'][table]!=code:raise ValueError('Preserve registered DATA IDs')
  registry['tables'][table]=code
 routes['scope']='97 explicit original control/content/E2E source registrations, now with resident E2E Host/CLI/private output production and permanent bounded claim polls. SOURCE_ONLY; no completed SDK/JNI/usage/acceptance.'
 for name,value in [('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes),('docs/白皮书/contracts/openapi-control-v3.0.json',api)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('Registered 026 immutable; append 027+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();migration={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'026 permanent original claims and bounded empty-poll cursors SOURCE_ONLY/unapplied; no native DDL change or execution/payment qualification'}
 name='dev/src/internal/persistence/migrations/source-v26.json'
 if (ROOT/name).exists() and load(name)!=migration:raise ValueError('Preserve registered migration metadata')
 if not (ROOT/name).exists():dump(name,migration)
 name='scripts/技术开发数据.py';data=(ROOT/name).read_text(encoding='utf-8')
 data=data.replace('blind_delivery_intents blind_delivery_receipts"','blind_delivery_intents blind_delivery_receipts blind_claim_receipts blind_claim_cursors"')
 if "'blind_resident_host_source':" not in data:data=data.replace("      'unproven_capabilities':","      'blind_resident_host_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','forward_source':'"+MIGRATION+"','migration_executed':False,'resident_host_cli_private_encoder_cipher_producer_retransmission_source_wired':True,'sdk_jni_global_flow_independent_acceptance_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':",1)
 write(name,data)
 name='dev/src/tests/integration/core_test.go';write(name,(ROOT/name).read_text(encoding='utf-8').replace('tables != 94 {','tables != 96 {'))
 return migration,{'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3}

def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8')
  for name in re.findall(r'^func (Test\w+)\(',raw,re.M):tests.append({'id':f'BH-T{len(tests)+1:03d}','name':name,'source':source,'native_build_tag':raw.startswith('//go:build p11_sodium &&'),'status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def describe(counts):
 return ('BH新增独立E2E常驻Host配置/AEAD日志、原领取回执与有界空轮询、预先RECEIVE/续期/私有输入一次提交、原生私有三协议输出/受控加密管道/原密文生产补传、实际清理及五CLI源码。'
  f"026/DATA095—096仅源；当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}平台表/{counts['control_http_operations']}控制HTTP及3个既有SDK入口。"
  '旧T1仍分离，无明文结果库/内容端口或虚拟化。SDK可信入口/买方回执日志/完整协议消费、JNI/媒体、独立E2E计量/正式接受、LOCAL_SEGMENTED_1/全局4MiB流控、过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余全部56/222继续待。'
  '同一R026全部生产及测试源码齐备后集中验证，本次不是整轮完成。')

def documentation(tests,counts,text):
 native=sum(t['native_build_tag'] for t in tests)
 zh='R026新增[BH-001—050]('+ANNEX+')：'+text+f' 本次{len(tests)}项新测试定义含{native}项native组合，全部未编译运行；无新截图/录屏。'
 en=('R026 adds [BH-001–050]('+ANNEX+'): independent resident E2E Host configuration/AEAD commands, permanent original claim outcomes and bounded monotonic empty polls, early RECEIVE/original signed renewals/once-only private submit, native private three-protocol output, owned encryption pipes/original ciphertext production and retransmission, actual cleanup and five CLI entries. '
  f"026/DATA095–096 are unapplied source: {counts['planned_control_operations']} planned operations/{counts['registered_control_schemas']} schemas/{counts['platform_tables']} tables/{counts['control_http_operations']} control HTTP and three existing SDK entries. {len(tests)} new test definitions including {native} native crypto compositions remain uncompiled/unexecuted; no new media. "
  'Native T1 stays separate; no plaintext result database, content listener or virtualization is added. Trusted buyer SDK/receipt journal/complete protocol consumer, JNI/media, independent E2E usage/business acceptance, LOCAL_SEGMENTED_1/global 4MiB flow, expired-unreceived/orphan/key/original-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,MARKER,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S)
  body=body.replace('以上 BO 说明','以上 BH 说明').replace('The BO notice above','The BH notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-BH-CURRENT -->\n'+content+'\n<!-- /R026-BH-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[BH-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,MARKER,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md']:section(name,MARKER,zh.replace('(docs/技术开发/','('))
 for name in ['dev/src/client/README.md','dev/src/client/crypto-gateway/README.md','dev/src/client/node/README.md']:
  prefix='(../../../docs/' if name=='dev/src/client/README.md' else '(../../../../docs/';section(name,MARKER,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,MARKER,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧BO/BE/BT/ER/IC/KE及此前整理器覆盖当前BH状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—026平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加027+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'## BH 编号需求约束索引','| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| BH-{i:03d} | {n} | {c} |' for i,(n,c) in enumerate(REQUIREMENTS,1)))
 section(ANNEX,'## BH 测试源码定义索引','| 编号 | 定义 | 源码 | Native tag | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))
 for name in ['dev/src/internal/blindtransfer/README.md','dev/src/client/protocol/textoutput/README.md','dev/src/client/adapters/llamaworker/README.md']:
  prefix='(../../../../../docs/' if '/adapters/' in name or '/protocol/' in name else '(../../../../docs/'
  section(name,MARKER,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))

def main():
 migration,counts=register();tests=inventory();text=describe(counts)
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'BH001—050','annex':ANNEX,'source_contract':CONTRACT,
  'resident_e2e_host_cli_and_original_renew_submit_cleanup_source_wired':True,'native_private_protocol_cipher_producer_upload_recovery_source_wired':True,
  'sdk_jni_global_flow_independent_acceptance_complete':False,'private_physical_execution_or_usage_verified':False,
  'migration_executed':False,'compiled_or_executed':False,'new_media_captured':False,'full_development_round_complete':False,
  'test_definition_count':len(tests),**counts,'remaining':['SDK可信入口/买方回执日志/完整私有协议消费','LMA/JNI/ComfyUI媒体组合与全局有界流控/LOCAL_SEGMENTED_1','独立E2E可信用量与正式业务接受','过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余56/222生产接线','全量生产及测试源码齐备后集中验证，DEV55延后/DEV32无证关闭']}
 dump(CONTRACT,{'profile_id':'P11_BLIND_RESIDENT_HOST_SOURCE_1','authority':ANNEX,'source_refs':REFS,'source_migration':migration,'development_policy':'dev/开发轮次执行规则.md','requirements':[{'id':f'BH-{i:03d}','title':n,'constraint':c,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(n,c) in enumerate(REQUIREMENTS,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['blind_resident_host_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['blind_resident_host_source_limit']=text
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['blind_resident_host_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：BH001—050 / IMP164—171；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'blind_resident_host_test_definitions':{'tests':tests,'ids':[t['id'] for t in tests],'status':'SOURCE_ONLY_NOT_EXECUTED'}})
 stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。164—171仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']
 lines += [f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines += ['',text,'',f'本次{len(tests)}项BH测试定义含{sum(t["native_build_tag"] for t in tests)}项native组合，全部未编译运行。026未迁移；001—026双份SQL/source及固定字节保留。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|']
 current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n');documentation(tests,counts,text)
 print(json.dumps({'source_document_generation':'BH001—050 / IMP164—171','unexecuted_test_definitions':len(tests),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
