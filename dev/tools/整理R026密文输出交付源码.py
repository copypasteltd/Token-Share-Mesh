"""BO source/document authoring only: no compiler, tests, validation or runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原密文输出交付与本地读取回执源码.md'
CONTRACT='docs/技术开发/contracts/blind-output-delivery-source-v1.json'
TOOL='dev/tools/整理R026密文输出交付源码.py'
MIGRATION='025_blind_output_delivery.sql'
MARKER='## R026 BO-001—050 原密文输出交付与本地读取回执 / Original blind output delivery source'
OPERATIONS=[('reserveOriginalBlindDelivery','POST','/blind-calls/{call_id}/delivery'),
 ('getOriginalBlindDelivery','GET','/blind-calls/{call_id}/delivery'),
 ('recordOriginalBlindReadReceipt','POST','/blind-calls/{call_id}/delivery/receipt')]
SCHEMAS=['BlindPrivateReadReceipt','BlindOutputDelivery','BlindOutputReservation']
TABLES={'blind_delivery_intents':'DATA-093','blind_delivery_receipts':'DATA-094'}
TESTS=['dev/src/shared/blinddelivery/types_test.go','dev/src/tests/integration/blind_output_test.go',
 'dev/src/client/crypto-gateway/blind_output_native_test.go','dev/src/api/tests/blind_output_http_test.go',
 'dev/src/client/protocol/devicecontrol/blind_output_test.go']
REFS=[ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','scripts/白皮书契约数据.py','scripts/技术开发数据.py','scripts/构建技术开发文档.py',
 'dev/planning/编号登记-v1.0.json','docs/白皮书/contracts/openapi-control-v3.0.json',
 'docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/source-v25.json','dev/src/shared/blinddelivery/README.md',
 'dev/src/internal/blindtransfer/README.md','dev/src/shared/cipherwire/opaque.go',
 'dev/src/internal/blindtransfer/output.go','dev/src/internal/blindtransfer/output_authority.go',
 'dev/src/internal/blindtransfer/output_seal.go','dev/src/internal/blindtransfer/transfer.go',
 'dev/src/internal/blindtransfer/objects.go','dev/src/internal/blindtransfer/retire.go',
 'dev/src/internal/blindtransfer/execution_reports.go','dev/src/internal/testsupport/endpoint_directory.go',
 'dev/src/tests/integration/blind_transfer_test.go','dev/src/tests/integration/core_test.go',
 'dev/src/client/crypto-gateway/blind_output.go','dev/src/client/protocol/devicecontrol/blind_output.go',
 'dev/src/api/internal/http/blind_output.go','dev/src/api/internal/http/routes.go',
 'dev/src/api/internal/http/routes.json']+TESTS
REFS+=[p.relative_to(ROOT).as_posix() for p in sorted((ROOT/'dev/src/shared/blinddelivery').glob('*.go'))]
REFS=sorted(set(REFS))
TASKS={'DEV-02','DEV-03','DEV-10','DEV-12','DEV-15','DEV-17','DEV-18','DEV-19','DEV-20','DEV-21',
 'DEV-23','DEV-29','DEV-30','DEV-31','DEV-37','DEV-38','DEV-39','DEV-51','DEV-53','DEV-54'}
ITEMS=[('157','原密文输出预留与独立输送授权源码','BO001—012：原设备/原E2E子档位/原物理代数预留，正式交付不造占位摘要；未编译运行'),
 ('158','完整密文封存及原资产交付登记源码','BO013—022：真实Header/manifest/chunks/EOF与assets/envelopes/deliveries原子登记；025未迁移'),
 ('159','原输出保留期与停算清理分离源码','BO023—032：既有输出有界宽限、自然到期/清理后领取、撤销/原钥匙关闭、预算保留；未运行'),
 ('160','私有完整读取与独立签名回执源码','BO033—040：完整AEAD/END/可信消费者后签名，公开撤销监听、显式拒收、无业务接受；未调用密码库'),
 ('161','原签名回执持久化及三HTTP源码','BO041—045：INT135—137、同Service、原字节幂等和永久终态；常驻Host/SDK日志仍待'),
 ('162','输出边界与失败恢复测试源码','BO046—048：公开签名/原生私有/SQL/HTTP/设备命令定义全部未编译运行'),
 ('163','BO完整技术约束与双语进度同步','BO049—050：50项约束、025双份源、双语README/变更、56任务222子项持续开放；非整轮完成')]
REQUIREMENTS=[
 ('原C2C主体','同一原买方/卖家/设备/订单/合同，不选替代提供方'),
 ('原子档位','E2E子表+base.blind_admission_id成对，原UNBOUND不自授E2E或T1含义'),
 ('原claim','实际原领取设备和永久claim绑定，未领取不能预留'),
 ('本地代数','原local_generation已由顺序报告绑定，未RUNNING不能预留'),
 ('物理双围栏','当前原resource owner/远端generation/job fence都匹配'),
 ('当前资金准入','首次输出预留仍须原当前资金/退款资格/预算'),
 ('预留独立表','正式delivery真实摘要生成前只建意图，不插虚假digest'),
 ('原delivery编号','单call/lease唯一原delivery_id和revision=1'),
 ('预加密上下文','原OUTPUT object/stream/epoch/双方公钥和delivery固定'),
 ('幂等原引用','相同或新HTTP键均找回原意图，不增代数或重启推理'),
 ('无替代密钥','沿原买方Content/result_key和原卖方Identity版本'),
 ('旧对象接口','AuthorizeObject OUTPUT只解析既有意图，不创建新输出'),
 ('原cipher格式','继续BINARY_STREAM_1，不改原帧/签名/JCS定义'),
 ('真实头摘要','InspectOpaque只附带已检验公开Header，不引入私钥'),
 ('原块重传','32KiB、32块窗口、原索引摘要和实际原密文一致'),
 ('总容量','实际UPLOADING/READY密文256MiB买方额度继续含保留输出'),
 ('完整封存','全部帧/清单/字节/签名/EOF通过才同事务READY'),
 ('真实资产','既有asset使用CIPHERTEXT和实际cipher hash/bytes'),
 ('真实信封','既有envelope登记实际sealed/header/signature/原买方recipient'),
 ('真实交付','既有delivery使用原manifest hash/唯一asset，不造私有成功'),
 ('内存与上限','平台逐块读取；仅成对密文允许66MiB含framing，明文/输入64MiB不扩'),
 ('原子互证','意图/对象/asset/envelope/delivery延迟约束且公开元数据不可替换'),
 ('计算与输送','仅已有OUTPUT独立输送，不延长计算硬截止'),
 ('宽限公式','min(预留+30分钟,原hard+30分钟,原双方bundle到期)'),
 ('原计算授权','INPUT/CONTROL仍走原当前fund/lease/call授权'),
 ('停算后领取','原CLEANED/资源FREE后既有输出仍可领取，不触碰后来owner'),
 ('自然到期','call自然EXPIRED不提前删除未到期原OUTPUT'),
 ('无新销售门槛','旧原输出输送不要求重新开售或重新获取当前资金资格'),
 ('原身份有效','实际当前原买方会话或原设备认证继续检查'),
 ('公钥撤权','原bundle/设备撤销到期关闭；退役旧版本仅显式原工作可用'),
 ('显式撤回','原对象撤销/载荷删除，原财务义务不释放'),
 ('有界过期清理','按原OUTPUT自己的截止删除原载荷，元数据保留'),
 ('独立本机Binding','HTTP companion不构成信任/原政策/消费批准'),
 ('私有完整屏障','AEAD/FINAL/END/数据总摘要/原清单/EOF全部通过'),
 ('可信消费者','成功私有HTTP状态/无ERROR CANCEL/成功END/消费者Finish后才签READ_COMPLETE'),
 ('独立receipt钥匙','原买方Receipt Ed25519，与内容/Identity密钥分离'),
 ('签名域','JCS和P11/E2E/PRIVATE_READ_RECEIPT/1域覆盖原公开范围'),
 ('不暴露内容','无prompt/输出片段/明文摘要/内容密钥在公开回执'),
 ('公开监听','CONTENT_LIFETIME跨读取/验证/签名，撤销取消；不复制私钥'),
 ('有界关闭','独占可关闭reader、取消解除Read、关闭回调join、失败Abort且不自动拒收'),
 ('显式拒收','REJECTED只能原买方明确签名，不将网络UNKNOWN推断为拒收'),
 ('原回执登记','实际原买方会话+原receipt公钥签名和ready后/截止前时间'),
 ('永久原结论','唯一原delivery只写一次签名正文/hash，终态不可替换'),
 ('原响应未知','同原键/原正文/原签名恢复，不更新创建时间或重新签名'),
 ('三HTTP原宿主','INT135—137沿原DB/Service/身份/CSRF，no-query和严格正文'),
 ('不冒业务验收','不写acceptances/accepted_delivery、不释放budget、不造usage/账本'),
 ('旧通用验收关闭','025阻止旧原生或通用业务路径把读回执当E2E正式接受'),
 ('源测试定义','公开/SQL/私有native/HTTP/设备定义仅源码，未执行'),
 ('冻结迁移','001—024及端侧登记DDL/source/第三方字节冻结，仅追加025'),
 ('全量范围','同56/222未收口，Host输出排空/三协议/SDK日志/JNI/计量等继续待，DEV55延后/DEV32无证关闭')]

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
 spec=importlib.util.spec_from_file_location('bo_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 canonical=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS:api['components']['schemas'][schema]=deepcopy(canonical['components']['schemas'][schema])
 for number,(operation,method,path) in enumerate(OPERATIONS,135):
  code=f'INT-{number:03d}'
  if operation in registry['operations'] and registry['operations'][operation]!=code:raise ValueError('Preserve registered operation IDs')
  registry['operations'][operation]=code;api['paths'].setdefault(path,{})[method.lower()]=deepcopy(canonical['paths'][path][method.lower()])
  item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False};prior=next((r for r in routes['operations'] if r['operation_id']==operation),None)
  if prior is not None and prior!=item:raise ValueError('Preserve prior HTTP registration')
  if prior is None:routes['operations'].append(item)
 for table,code in TABLES.items():
  if table in registry['tables'] and registry['tables'][table]!=code:raise ValueError('Preserve registered DATA IDs')
  registry['tables'][table]=code
 routes['scope']='97 explicit original control/content/public-directory/blind-transfer/E2E-admission/output source registrations. Private read claims are not E2E business acceptance, trusted usage or complete Host/SDK integration. SOURCE_ONLY.'
 for name,value in [('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes),('docs/白皮书/contracts/openapi-control-v3.0.json',api)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('Registered 025 immutable; append 026+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();migration={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'025 original blind output intent/delivery/private-read receipt SOURCE_ONLY/unapplied; native T1 and independent business acceptance remain separate'}
 name='dev/src/internal/persistence/migrations/source-v25.json'
 if (ROOT/name).exists() and load(name)!=migration:raise ValueError('Preserve registered migration metadata')
 if not (ROOT/name).exists():dump(name,migration)
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 body=body.replace('blind_execution_leases blind_execution_reports blind_lease_revisions"','blind_execution_leases blind_execution_reports blind_lease_revisions blind_delivery_intents blind_delivery_receipts"')
 body=body.replace('17:"createJob getJob issueOriginalBlindExecution getOriginalBlindExecution"','17:"createJob getJob issueOriginalBlindExecution getOriginalBlindExecution reserveOriginalBlindDelivery getOriginalBlindDelivery recordOriginalBlindReadReceipt"')
 if "'blind_output_delivery_source':" not in body:body=body.replace("      'unproven_capabilities':","      'blind_output_delivery_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','forward_source':'"+MIGRATION+"','migration_executed':False,'original_output_reservation_cipher_delivery_private_read_claim_source_wired':True,'resident_host_sdk_journal_independent_acceptance_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':",1)
 write(name,body)
 name='dev/src/tests/integration/core_test.go';write(name,(ROOT/name).read_text(encoding='utf-8').replace('tables != 92 {','tables != 94 {'))
 return migration,{'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3}

def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8')
  for name in re.findall(r'^func (Test\w+)\(',raw,re.M):tests.append({'id':f'BO-T{len(tests)+1:03d}','name':name,'source':source,'native_build_tag':raw.startswith('//go:build p11_sodium &&'),'status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def describe(counts):
 return ('BO新增原E2E输出预留/独立有界输送、完整密文封存后的真实asset/envelope/delivery原子登记、私有完整消费/独立receipt签名及原字节最终登记、三项同Service HTTP源码。'
  f"025/DATA093—094仅源；当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}平台表/{counts['control_http_operations']}控制HTTP及3个既有SDK入口。"
  '读回执不是业务接受或可信usage；不释放原预算、不延长计算；旧验收路径关闭。常驻E2E Host命令日志/恢复/CLI和输出排空/三协议、SDK本机入口/买方回执持久命令日志、JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量与正式接受、显式密钥/未知文件恢复及全部其余56/222生产接线仍待。'
  '同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')

def documentation(tests,counts,text):
 native=sum(t['native_build_tag'] for t in tests)
 zh='R026新增[BO-001—050]('+ANNEX+')：'+text+f' 本次{len(tests)}项新测试定义含{native}项native组合，全部未编译运行；无新截图/录屏。'
 en=('R026 adds [BO-001–050]('+ANNEX+'): original E2E output reservation/bounded transport, real asset/envelope/delivery registration after complete ciphertext inspection, scoped private consumption/separate buyer receipt signatures, immutable original read-claim persistence and three same-service HTTP routes. '
  f"025/DATA093–094 are unapplied source: {counts['planned_control_operations']} planned operations/{counts['registered_control_schemas']} schemas/{counts['platform_tables']} tables/{counts['control_http_operations']} control HTTP and three existing SDK entries. {len(tests)} new test definitions including {native} native compositions are uncompiled/unexecuted; no new media. "
  'Read claims never grant business acceptance, trusted usage, budget release or longer compute; legacy acceptance remains closed. Resident E2E Host journal/recovery/CLI/native output drain/three-protocol encoding, local SDK entry/buyer receipt command journal, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow, independent usage/business acceptance, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,MARKER,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S)
  body=body.replace('以上 BE 说明','以上 BO 说明').replace('The BE notice above','The BO notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-BO-CURRENT -->\n'+content+'\n<!-- /R026-BO-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[BO-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,MARKER,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md']:section(name,MARKER,zh.replace('(docs/技术开发/','('))
 for name in ['dev/src/client/README.md','dev/src/client/crypto-gateway/README.md','dev/src/client/node/README.md']:
  prefix='(../../../docs/' if name=='dev/src/client/README.md' else '(../../../../docs/';section(name,MARKER,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,MARKER,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧BE/BT/ER/IC/KE及此前整理器覆盖当前BO状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—025平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加026+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'## BO 编号需求约束索引','| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| BO-{i:03d} | {n} | {c} |' for i,(n,c) in enumerate(REQUIREMENTS,1)))
 section(ANNEX,'## BO 测试源码定义索引','| 编号 | 定义 | 源码 | Native tag | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))
 name='dev/src/internal/blindtransfer/README.md';body=(ROOT/name).read_text(encoding='utf-8')
 body=body.replace('OUTPUT 要求真实独立 `P11_E2E_TEXT_ADMISSION_1` 租约及原 delivery，当前该签发器/Host 路径仍未完成，故关闭；不能使用现有明文 T1 租约。','OUTPUT 现沿原独立 E2E 子档位与预加密意图预留，在完整原密文封存后登记真实 delivery；不使用明文 T1。实际常驻 Host/输出编码与 SDK 组合仍待接线。')
 write(name,body);section(name,MARKER,zh.replace('(docs/','(../../../../docs/')+'\n\n'+en.replace('(docs/','(../../../../docs/'))

def main():
 migration,counts=register();tests=inventory();text=describe(counts)
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'BO001—050','annex':ANNEX,'source_contract':CONTRACT,
  'original_output_intent_opaque_delivery_transport_source_wired':True,'private_read_and_original_signed_receipt_source_wired':True,
  'resident_host_output_codec_sdk_receipt_journal_independent_acceptance_complete':False,'private_physical_execution_or_usage_verified':False,
  'migration_executed':False,'compiled_or_executed':False,'new_media_captured':False,'full_development_round_complete':False,
  'test_definition_count':len(tests),**counts,'remaining':['常驻E2E Host命令日志/恢复/CLI与原输出排空/三协议编码','SDK本机入口/买方回执持久命令日志、JNI/媒体','LOCAL_SEGMENTED_1/全局4MiB流控、独立计量/正式业务接受','显式原密钥/未知文件恢复及全56/222其余生产接线','全部生产及测试源码齐备后集中验证，DEV55延后/DEV32无证关闭']}
 dump(CONTRACT,{'profile_id':'P11_BLIND_OUTPUT_DELIVERY_SOURCE_1','authority':ANNEX,'source_refs':REFS,'source_migration':migration,'development_policy':'dev/开发轮次执行规则.md','requirements':[{'id':f'BO-{i:03d}','title':n,'constraint':c,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(n,c) in enumerate(REQUIREMENTS,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['blind_output_delivery_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['blind_output_delivery_source_limit']=text
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['blind_output_delivery_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：BO001—050 / IMP157—163；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'blind_output_delivery_test_definitions':{'tests':tests,'ids':[t['id'] for t in tests],'status':'SOURCE_ONLY_NOT_EXECUTED'}})
 stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。157—163仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']
 lines += [f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines += ['',text,'',f'本次{len(tests)}项BO测试定义含{sum(t["native_build_tag"] for t in tests)}项native组合，全部未编译运行。025未迁移；001—025双份SQL/source及固定字节保留。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|']
 current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n');documentation(tests,counts,text)
 print(json.dumps({'source_document_generation':'BO001—050 / IMP157—163','unexecuted_test_definitions':len(tests),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
