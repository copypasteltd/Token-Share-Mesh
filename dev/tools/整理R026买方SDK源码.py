"""BC source/document authoring only. Never compile, test, validate or run native code."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path
import re
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md'
CONTRACT='docs/技术开发/contracts/buyer-local-sdk-source-v1.json'
TOOL='dev/tools/整理R026买方SDK源码.py'
MARKER='## R026 BC-001—050 买方本机SDK与原读取回执恢复 / Buyer local SDK and original receipt recovery source'
GO=[p.relative_to(ROOT).as_posix() for folder in ['dev/src/client/blindbuyer','dev/src/client/protocol/textconsume'] for p in sorted((ROOT/folder).glob('*.go'))]
EXTRA=['dev/src/client/crypto-gateway/custody.go','dev/src/client/crypto-gateway/buyer_consumer_native_test.go','dev/src/client/node/store.go','dev/src/client/node/blind_buyer.go','dev/src/client/node/blind_buyer_test.go','dev/src/client/cmd/p11-node/main.go','dev/src/client/cmd/p11-node/buyer.go','dev/src/client/cmd/p11-node/buyer_test.go']
REFS=sorted(set(GO+EXTRA+[ANNEX,CONTRACT,TOOL,'dev/src/client/blindbuyer/README.md','dev/src/client/protocol/textconsume/README.md','dev/开发轮次执行规则.md','scripts/技术开发数据.py']))
TESTS=[p for p in GO+EXTRA if p.endswith('_test.go')]
TASKS={'DEV-03','DEV-06','DEV-10','DEV-11','DEV-17','DEV-19','DEV-26','DEV-29','DEV-30','DEV-31','DEV-37','DEV-47','DEV-51','DEV-53','DEV-54','DEV-56'}
ITEMS=[('172','买方独立批准与AEAD原命令源码','原OS根/BuyerID分域、固定C2C route、本机凭据摘要、原键/正文HMAC、追加保留与未知结果关闭；未编译运行'),
 ('173','本机三标准SDK入口源码','原Chat/Responses/Messages路径、显式回环/精确Host/独立凭据、双活动槽、有限读写和原owner关闭；非可信LAN完成'),
 ('174','原请求加密上传与签发源码','先日志后准备、独立公钥和批准、原托管一次生产/原块补传、原签发pin与输入绑定；过期未知签发证明恢复仍待'),
 ('175','完整私有三协议消费者源码','严格JSON/SSE、id/model/顺序/索引/usage上限/重复文本、完整EOF前保留成功尾；计数非可信计量'),
 ('176','原输出缓存与读取回执恢复源码','原密文完整消费、签名先保存/原POST键正文重发、现有缓存第二遍输出；READING中断等显式恢复仍待'),
 ('177','原生父节点所有者与五CLI源码','独立买方锚点、未知替换残留拒绝、父级取消/join、五项安全入口；无SQL/DDL改动'),
 ('178','BC协议恢复与原生组合测试源码','协议/日志/账户传输/HTTP边界/CLI/原OS根/native组合定义，全部未编译运行；替身不证明真实模型/资金'),
 ('179','BC完整约束与双语文档进度同步','50项约束、独立本机SDK源合同、双语README/变更、全56任务222子项保留；不是整轮交付')]
REQ=[
 ('独立买方档位','P11_E2E_BUYER_SDK_1，旧明文T1/提供端配置不改含义'),
 ('原C2C绑定','原订单/双方/设备/资源/合同/模式/政策/内核/模型不替换'),
 ('独立issuer pin','本机明确核验的原Ed25519 pin；响应不安装信任'),
 ('独立原公钥','本机真实BUYER角色和已核验SELLER，原bundle hash及期限'),
 ('固定route','最多16条同买方route，单一本机凭据只选一条原合同'),
 ('本机独立凭据','p11b规范32字节随机值，配置只存摘要，非平台会话或SDK key'),
 ('账户只驻进程','WEB Cookie/Origin/CSRF和MINIAPP Bearer保持原规则，不落日志'),
 ('固定控制源','原节点control_base一致，无重定向、代理、任意内容/支付路径'),
 ('原OS根与单写者','原Node持有目录/OS锁/主密钥，BuyerID分域且不自动替代'),
 ('AEAD命令日志','4MiB日志/64原命令，原配置、密文引用和签名回执，无内容'),
 ('三标准路径','BC-SDK01—03保持标准OpenAI/Anthropic请求，不加订单私有字段'),
 ('显式原请求键','Idempotency-Key必填，不自动生成新的模型任务键'),
 ('回环字面地址','只显式IP/非零端口；精确Host及真实回环远端，拒DNS重绑定'),
 ('浏览器隔离','无Cookie/Origin/CORS/query/Payment-Proof/beta/混合凭据'),
 ('有界入口','请求256KiB、双活动槽、header/body/响应写入有限期限'),
 ('原协议预检','本机原route模型/协议及私有max_tokens/stream字段档位逐项检查'),
 ('HMAC去重','key/body分域并绑定route和协议，不公开明文摘要'),
 ('先日志后网络','稳定client_call/原操作键先持久保存；同号改正文拒绝'),
 ('原状态单向','不跳过准入，不将READING或已提交阶段重开为新生产/新签名'),
 ('跨命令不共享','不同原命令不得复用返回的Call/Object/Stream'),
 ('原INPUT比较','上下文双方/模型/合同/环境/政策/方向/期限符合本机批准'),
 ('一次加密生产','ciphercustody原意图先落；READY不读source，WRITING/INT拒新生产'),
 ('生产前容量失败','原托管日志仍无意图时，同号同正文只重试首次生产，不抹去未知状态'),
 ('原块上传','32KiB规范索引/摘要和原字节；终端offset不是新的chunk'),
 ('不逐块重扫','完整原文件检查后顺序处理，网络不持业务数据库锁'),
 ('独立签发验证','原issuer签名和manifest/原输入清单绑定，不恢复执行或新资金权'),
 ('同单等待','只等待同一原call/lease/output，无跨卖家或明文兜底'),
 ('输出模板固定','沿签名INPUT反向推导原OUTPUT，只接受原双方钥和交付上下文'),
 ('原密文缓存','仅INBOUND原字节/原manifest，READY复用不重新生产'),
 ('完整私有屏障','AEAD/FINAL/END/清单/EOF均通过后才取得读完主张'),
 ('Headers原类型','私有200与原JSON/SSE Content-Type，拒ERROR/CANCEL'),
 ('三JSON校验','原id/model、唯一文本内容、终态、usage上限与原档位字段'),
 ('Chat SSE校验','role/content/finish、可选usage及最后DONE顺序，不收重复成功事件'),
 ('Messages SSE校验','start/block/delta/stop顺序，index/stop/usage，不接受tool/media'),
 ('Responses SSE校验','连续sequence、固定item/content index、最终状态和重复文本一致'),
 ('增量私有摘要','重复最终文本仅进程内增量摘要/长度比较，不进公开回执'),
 ('成功尾延迟','JSON或有限SSE成功尾到完整密码EOF及Finish才释放'),
 ('有界协议内存','JSON512KiB、event64KiB、text512KiB、总协议64MiB流处理'),
 ('回执先落盘','原receiptID/签名/正文/POST键保存成功后才允许发送'),
 ('UNKNOWN原字节重发','恢复不改时间/签名/键，不重新消费或创建模型执行'),
 ('精确远端确认','须相同原receipt/context/manifest/交付/结论；不只认state字段'),
 ('二次缓存返回','同原密文重新校验及当前授权，SDK返回不重新签名'),
 ('读完非业务接受','不造可信token/acceptances/预算释放/结算/付款证据'),
 ('父级所有者关闭','listener/请求/密文和钥匙全部取消且实际join后再关OS根'),
 ('可关闭原文件','提前Close取消实际custody文件上下文并解除Read；EOF后保留至Finish'),
 ('未知原状态保留','丢钥/丢文件/未知替换/READING中断不自动重建；显式恢复待'),
 ('五安全CLI','new-key/init/status/run/resume-receipt；固定无内容诊断'),
 ('测试仅源码','原生密码/协议/托管组合不等于真实模型、资金或全SDK真实渠道验收'),
 ('旧字节冻结','本次无SQL/DDL；001—026和登记native/第三方字节保持'),
 ('全量范围保持','全部56/222未收口；LAN/批准更新/JNI/媒体/计量接受/全局流控等待，DEV55延后/DEV32无证关闭')]
def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n';p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,body):
 p=ROOT/name;prior=p.read_text(encoding='utf-8') if p.exists() else ''
 if MARKER in prior:
  start=prior.index(MARKER);end=prior.find('\n## ',start+len(MARKER));prior=prior[:start].rstrip()+('\n\n'+prior[end+1:] if end>=0 else '')
 write(name,prior.rstrip()+'\n\n'+MARKER+'\n\n'+body.strip()+'\n')
def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8')
  for name in re.findall(r'^func (Test\w+)\(',raw,re.M):tests.append({'id':f'BC-T{len(tests)+1:03d}','name':name,'source':source,'native_build_tag':raw.startswith('//go:build p11_sodium &&'),'status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def main():
 registry=load('dev/planning/编号登记-v1.0.json');api=load('docs/白皮书/contracts/openapi-control-v3.0.json');routes=load('dev/src/api/internal/http/routes.json')
 counts={'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
 tests=inventory();native=sum(t['native_build_tag'] for t in tests)
 remaining=['可信配对/批准更新UI与LAN通道','LMA/JNI及ComfyUI媒体全链','独立E2E可信用量/正式业务接受','LOCAL_SEGMENTED_1/全局4MiB背压及跨owner容量预留','签发响应未知后过期历史证明、READING/中断密文/未知文件/丢钥等显式恢复','其余全部56/222生产接线和测试源码，齐备后集中验证']
 text=('BC新增原买方AEAD命令/独立批准与本机凭据、原请求HMAC/输入一次加密及补传/原签发pin、三标准回环SDK入口、完整私有三协议消费者/成功尾屏障、原密文缓存/原签名回执先保存及原POST恢复、原Node父所有者与五CLI源码。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个既有平台SDK、3个独立本机SDK路径；无新SQL/DDL。"
  '读回执不是SDK进程收妥/业务接受/可信计量/资金释放；可信配对与批准更新UI/LAN、JNI/媒体、独立计量接受、LOCAL_SEGMENTED_1/全局流控容量预留、过期签发证明和中断原状态显式恢复及其余全部56/222继续待。'
  '同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'BC001—050','annex':ANNEX,'source_contract':CONTRACT,'buyer_original_invoke_cipher_input_receive_receipt_and_loopback_source_wired':True,'three_private_protocol_consumers_and_terminal_barrier_source_wired':True,'full_scope_or_sdk_jni_usage_acceptance_complete':False,'real_model_device_payment_verified':False,'compiled_or_executed':False,'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),'remaining':remaining,**counts}
 dump(CONTRACT,{'profile_id':'P11_BUYER_LOCAL_SDK_SOURCE_1','authority':ANNEX,'source_refs':REFS,'development_policy':'dev/开发轮次执行规则.md','local_endpoints':[{'id':f'BC-SDK-{i:02d}','method':'POST','path':p,'scope':'EXPLICIT_LOOPBACK_ORIGINAL_E2E_ONLY_SOURCE'} for i,p in enumerate(['/v1/chat/completions','/v1/responses','/v1/messages'],1)],'requirements':[{'id':f'BC-{i:03d}','title':title,'constraint':constraint,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,constraint) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['buyer_local_sdk_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['buyer_local_sdk_source_limit']=text
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['buyer_local_sdk_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：BC001—050 / IMP172—179；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'buyer_local_sdk_test_definitions':{'tests':tests,'ids':[t['id'] for t in tests],'status':'SOURCE_ONLY_NOT_EXECUTED'}});stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。172—179仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项BC测试定义含{native}项native组合，全部未编译运行；无SQL/迁移。001—026双份SQL/source及固定字节保持。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[BC-001—050]({ANNEX})：{text} 本次{len(tests)}项测试定义含{native}项native组合，均未编译运行；替身不证明真实模型/资金，无新截图或录屏。'
 en=(f'R026 adds [BC-001–050]({ANNEX}): an independently approved buyer AEAD command journal, scoped local credentials and key/body HMAC, original input encryption/upload and pinned issuance, three standard loopback SDK paths, complete private JSON/SSE consumers with held success tails, original ciphertext caching, durable signed read receipts before POST and exact-byte recovery, native parent ownership and five CLI entries. '
  f'{len(tests)} test definitions including {native} native compositions remain uncompiled/unexecuted; synthetic platform responses do not prove a real model or payment. No SQL/DDL or new media. '
  'Initialize the existing node/key/cipher roots and independent peer trust, then use buyer-new-key, buyer-init, buyer-status, buyer-run or buyer-resume-receipt. A local p11b credential chooses one original funded C2C route; the SDK sends its standard model/body and a stable Idempotency-Key to the explicit loopback /v1 base. Startup account authorization stays in process; WEB Cookie/Origin/CSRF and MINIAPP Bearer keep their original rules. Retries preserve the original command/input/ciphertext/receipt. Read completion is not SDK delivery, business acceptance, trusted usage or settlement. '
  'Trusted pairing/approval updates/LAN, JNI/media, independent E2E usage/acceptance, LOCAL_SEGMENTED_1/global flow/capacity reservation, expired-issuance and interrupted-state recovery and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; testing waits for all production and test source.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S);body=body.replace('以上 BH 说明','以上 BC 说明').replace('The BH notice above','The BC notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-BC-CURRENT -->\n'+content+'\n<!-- /R026-BC-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[BC-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md']:section(name,zh.replace('(docs/技术开发/','('))
 for name,prefix in [('dev/src/client/README.md','(../../../docs/'),('dev/src/client/node/README.md','(../../../../docs/'),('dev/src/client/crypto-gateway/README.md','(../../../../docs/'),('dev/src/client/blindbuyer/README.md','(../../../../docs/'),('dev/src/client/protocol/textconsume/README.md','(../../../../../docs/')]:section(name,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖当前BC状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—026平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加027+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| BC-{i:03d} | {title} | {constraint} |' for i,(title,constraint) in enumerate(REQ,1))+'\n\n| 测试编号 | 定义 | 源码 | Native | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 if "'buyer_local_sdk_source':" not in body:body=body.replace("      'unproven_capabilities':","      'buyer_local_sdk_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','original_invoke_private_consumer_receipt_loopback_source_wired':True,'full_sdk_jni_usage_acceptance_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'BC001—050 / IMP172—179','unexecuted_test_definitions':len(tests),'native_test_definitions':native,**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
