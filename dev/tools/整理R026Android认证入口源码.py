"""AGI incremental source/document authoring. Never builds, tests or validates products."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-Android原会话认证入口与本机接收源码.md'
CONTRACT='docs/技术开发/contracts/android-authenticated-ingress-source-v1.json'
TOOL='dev/tools/整理R026Android认证入口源码.py'
JAVA='dev/src/client/android/overlay/app/src/main/java/com/lma/app/'
AT='dev/src/client/android/overlay/app/src/androidTest/java/com/lma/app/'
ZH='AGI新增原手机STANDARD会话的本人可选回环TLS入口：独立AndroidKeyStore EC证书/原根锁/先CREATING后READY，批准固定端口与证书SHA-256，TLS握手核pin后才发送原Bearer及结果钥。原grant逐scope核验、异步RESERVED先于应答、原请求重放不重推理、持久取消/查询/密文块取回、子reaper和监听实际join后才允许父槽清理，原生客户端总截止与关闭等待、完整AES-GCM结果接收/最终摘要/force/close/末状态及失败暂存清理已有源码。新增18项测试定义全未编译运行。入口仅本机、非公开SDK兼容或网络E2E；无可售/可信小时/资金/签收资格。素材/LLM/JNI/ready/续租/平台清理ACK及全部56/222仍开放，无SQL/迁移/真机/模型/浏览器或新媒体验收。'
EN='AGI source wires an owner-opted-in STANDARD loopback TLS ingress for the original Android rental: an independently initialized AndroidKeyStore EC certificate with an OS root lock and CREATING/READY anchor, explicit port/certificate SHA-256 approval, and a pinned TLS handshake before sending the original bearer or result key. Per-scope checks, durable RESERVED before asynchronous replies, read-only original replays, durable cancellation/status/ciphertext chunks, owned listener/child reaper joins, bounded native client deadlines and close, and complete AES-GCM reception with final digest/force/close/current-state barriers are implemented in source. All 18 added test definitions remain uncompiled/unexecuted. This is loopback only, not public SDK compatibility, network E2E, marketplace/meter/acceptance/fund qualification. Assets, LLM/JNI, readiness, paid renewal, platform cleanup ACK and every remaining 56-task/222-step obligation stay open. No SQL, migration, device/model/browser or new media validation ran.'
REQ=[
('范围','仅原GPU_RENTAL/STANDARD手机父会话，不制造T1租约或租内单件收费'),
('本人启用','缺local_ingress不启动监听；必须明确enabled及固定127.0.0.1/port'),
('独立TLS身份','单独显式初始化AndroidKeyStore EC用途钥；不复用控制签名钥、内容钥或个人API key'),
('身份预登记','原根OS锁；CREATING先写，READY后可用，未知提交/丢锚/丢钥不静默自建'),
('独立pin','本人核对证书完整DER SHA-256；不从正文入口发现可信证书'),
('安全握手','TLS1.2/1.3，客户端握手核pin后才发送Bearer/结果key；不回落明文'),
('回环边界','不绑定LAN/通配/默认端口，不借DNS/代理/redirect/Cookie'),
('输入前限额','固定HTTP补丁在分配前限制16KiB，最多3连接，保留个人API默认行为'),
('HTTP解析','上游有界ASCII头/唯一header/query/Content-Length，body严格UTF8/JSON'),
('原scope路径','精确session/invocation，拒绝额外query、编码路径和未知字段'),
('浏览器隔离','Origin/Referer/Cookie/代理/Range头拒绝，不添加CORS或WebView桥'),
('原token','常量时间原digest核对，签名和目录来自独立原设备控制；token只驻内存'),
('权限分离','INVOKE/QUEUE_SELF/CANCEL_SELF/EXPORT_SELF逐操作检查'),
('激活恢复','同原grant/token恢复既有窗口，不创建新grant或按重放延长截止'),
('网络归属','激活中的原控制client先交父owner持有，停止可cancel并等迟到激活结束'),
('持久先接单','RESERVED/HMAC原body/key在HTTP202前提交，进程worker属于session'),
('断线语义','HTTP断线不取消已接任务，不重推理；原ID改body/key冲突'),
('单调用','父槽内串行；最多16个原记录；完整结果最坏预算先预留'),
('取消持久','cancel_requested先持久，先真实停工再清理；成功终态取消只读'),
('父槽不释放','子取消不释租赁父槽；老cleanup票据不能碰下一owner'),
('reaper等待','原child-stop工作者结束后才能写清理终态'),
('关闭屏障','先拒绝/取消接单，再join监听/控制/调用/stopper，未知保留owner'),
('旧journal','原记录没有cancel_requested时按false读取；不篡改旧归档'),
('原状态查询','只返回原安全元数据；无prompt/key/日志/path/个人历史'),
('内容限流','控制120次/分钟；已认证密文2048块/128MiB每分钟，单块<=64KiB'),
('应答鉴权','实际Body.write前重核原scope，撤权无伪造成功正文'),
('原客户端','明确原订单/session/resource/双代数/manifest/invocation及批准pin'),
('客户端限制','直接literal loopback TLS，3秒connect/12秒read/15秒总截止/最多2活动线程'),
('原号未知','发送后失败按原响应未知，不自动新号/新支付/新调用'),
('接收前状态','必须SUCCEEDED且未取消，原字节摘要长度及scope完整绑定'),
('接收分帧','MESHRES1/64KiB/连续序号/最终位/总长/AEAD context严格核验'),
('结果密钥域','HMAC-SHA256原32byte结果root与原租赁完整context派生数据钥'),
('完整成功','完整密文SHA/无多余尾/force/实际close/末状态及当前权威后才返回'),
('私有暂存','CREATE_NEW无符号链接、原父目录；失败删本次创建；不覆写既有文件'),
('明确发布','本次返回私有暂存，不自动共享/导出/签收/记账'),
('客户端关闭','关闭原socket/阻止新操作并等待接收清理及截止线程，未知保留owner'),
('界面说明','独立证书初始化、pin公开展示、导入批准范围和原调用状态；不展示token'),
('测试源码','6项AR新增及12项AIG组合定义；生成边界域逆性质和篡改测试，未运行'),
('统一验证','CF-02全部代码/依赖/测试源码后才编译/核验/迁移/真机/浏览器验证'),
('完整待办','全部56/222保留；DEV55延后/DEV32无证明OFF，本批不是最终交付')]
ITEMS=[
('244','独立本机TLS身份和本人pin批准源码','原根OS锁/CREATING→READY/证书固定；不自建失锚身份，未运行'),
('245','明确批准的回环TLS及固定HTTP边界','16KiB分配前拒绝/3连接/现代TLS/原监听join；未物化编译'),
('246','原Bearer逐scope与激活恢复源码','原digest/窗口/原grant恢复；实际应答前再核权限，未验证'),
('247','session异步接单与原请求只读重放','持久RESERVED先于202；断线不重推理，未验证'),
('248','持久取消查询与reaper关闭屏障','取消先提交/实际子stop工作者join/不释父槽，未验证'),
('249','原激活网络归属及迟到关闭源码','父owner先持有原网络client；停止可撤权/取消/等待，未验证'),
('250','本机认证客户端与请求截止源码','独立pin先于秘密写出/固定原路径/原响应UNKNOWN/实际close，未验证'),
('251','完整租赁结果接收与失败暂存源码','原scope/每帧AEAD/最终摘要/force/close/末状态屏障，未验证'),
('252','本机证书与租内状态本人界面源码','公开pin初始化/明确批准范围/原busy投影；新媒体验收未执行'),
('253','AR新增六项鉴权取消和接收逆性质测试源码','AR-T023—028含边界域/篡改/独占创建；全部未编译运行'),
('254','AIG十二项实际TLS传输组合测试源码','认证/请求/范围/监听join/错pin/客户端收尾；全部未运行'),
('255','AGI40合同与完整56/222进度记录','同一R026全量代码阶段；平台操作/SQL和验收状态不变')]
REMAINING=[
'公开标准SDK媒体兼容/买方UI及跨设备无钥relay到手机执行；当前回环库和专用原会话端点不替代该接线',
'认证素材引用、图编辑与视频reference、Android LLM/音频/3D实际profile和媒体映射',
'Android JNI网络E2E/独立买方信任与配对、本地分段加密随机读取缓存及全局预算',
'双方ready/真实可用区间/独立可信小时计量、付费续租/资金与平台独立清理ACK及预算释放',
'同启动周期进程崩溃、未知根/丢钥/路径冲突/身份轮换与证书到期的受控恢复和历史归档',
'全部其余56任务/222子项生产接线/依赖/测试源码；之后集中编译/测试/真机/密码/性能/渠道与实际媒体验收']
REFS=[ANNEX,CONTRACT,TOOL,'dev/src/client/android/integration-patches.json',AT+'MeshRentalIngressCases.java',AT+'mesh/MeshRentalBoundaryCases.java',AT+'mesh/MeshBoundaryInstrumentation.java']+[JAVA+n for n in ['MeshRentalOwner.java','MeshRentalMediaRunner.java','MeshRentalLocalGateway.java','MeshProviderActivity.java','MeshProviderController.java','mesh/MeshRentalIngressPolicy.java','mesh/MeshRentalLocalClient.java','mesh/MeshRentalResultReceiver.java','mesh/MeshRentalTls.java','mesh/MeshRentalStore.java','mesh/MeshRentalAuthority.java','mesh/MeshRentalPreparation.java','mesh/MeshRentalControlChannel.java']]
TESTS=[('AR-T023','originalDataCredential'),('AR-T024','ingressApproval'),('AR-T025','cancelIntent'),('AR-T026','receiverRoundtrip'),('AR-T027','receiverRejectsMutation'),('AR-T028','receiverExclusiveAndCancel')]+[(f'AIG-{i:03}',n) for i,n in enumerate(['authentication','requestShape','dispatchAndRange','ownedClose','duplicateHeader','writeTimeRevocation','bodyLimit','clientRoundtrip','wrongPin','originalTlsRoot','clientResultReceive','clientCloseDuringRead'],1)]
AFFECTED={'DEV-03','DEV-04','DEV-29','DEV-30','DEV-31','DEV-33','DEV-34','DEV-37','DEV-41','DEV-42','DEV-43','DEV-44','DEV-52','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
CRLF=chr(13)+NL
def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,text):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending=CRLF if p.exists() and CRLF.encode() in p.read_bytes() else NL;p.write_bytes(text.replace(CRLF,NL).replace(NL,ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+NL)
def top(name,body):
 old=(ROOT/name).read_text(encoding='utf-8');first,rest=old.split(NL,1);write(name,first+NL+NL+'<!-- R026-AGI-CURRENT -->'+NL+body+NL+'<!-- /R026-AGI-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('AGI already authored: do not replay over later source progress')
 tests=[{'id':id,'name':name,'source':AT+('mesh/MeshRentalBoundaryCases.java' if id.startswith('AR-') else 'MeshRentalIngressCases.java'),'status':'SOURCE_ONLY_NOT_EXECUTED'} for id,name in TESTS]
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'AGI001—040','annex':ANNEX,'source_contract':CONTRACT,'source_refs':REFS,'test_definition_count':18,'android_cumulative_test_definition_count':43,'compiled_or_executed':False,'loopback_tls_dispatch_source_wired':True,'independent_local_certificate_pin_source_wired':True,'public_sdk_compatible_or_cross_device_relay':False,'private_native_receiver_source_wired':True,'market_meter_acceptance_or_funds_qualified':False,'platform_control_or_sql_changed':False,'full_development_round_complete':False,'remaining':REMAINING}
 routes=[{'method':method,'path':'/v1/p11/local/rental-sessions/{session}'+path,'scope':scope,'status':'SOURCE_ONLY_NOT_EXECUTED'} for method,path,scope in [('POST','/activate','ORIGINAL_GRANT_AND_INVOKE'),('POST','/invocations/{invocation}','INVOKE+QUEUE_SELF+EXPORT_SELF'),('GET','/invocations/{invocation}','QUEUE_SELF'),('DELETE','/invocations/{invocation}','CANCEL_SELF'),('GET','/invocations/{invocation}/ciphertext?offset={offset}&maximum={maximum}','EXPORT_SELF')]]
 dump(CONTRACT,{'schema':'p11.android-authenticated-ingress-source/1','authority':ANNEX,'upstream_commit':'0ca9445b1196ebd808b7c186ceda6ca79ffe0831','development_phase':'CODE_FIRST','requirements':[{'id':f'AGI-{i:03}','title':title,'constraint':body,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,body) in enumerate(REQ,1)],'local_dispatch':routes,'owner_optional_policy':{'profile_id':'P11_ANDROID_RENTAL_LOOPBACK_TLS_1','enabled':True,'host':'127.0.0.1','port':'EXPLICIT_1024_65535','certificate_sha256':'INDEPENDENTLY_APPROVED_64_LOWER_HEX'},'tests':tests,'limits':{'request_bytes':16384,'connections':3,'cipher_chunk':65536,'client_connect_ms':3000,'client_read_ms':12000,'client_request_ms':15000,'client_close_ms':15000,'control_requests_per_minute':120,'cipher_requests_per_minute':2048,'cipher_bytes_per_minute':134217728},'remaining':REMAINING,'product_validation':'NOT_RUN'})
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for value in [plan,status,stage]:value['android_authenticated_ingress_integration']=deepcopy(integration);value['latest_source_notice']=ZH
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['android_authenticated_ingress_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['android_authenticated_ingress_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
  if task['id'] in {'DEV-41','DEV-42','DEV-43','DEV-44'}:task['remaining_detail']='AGI已有原会话可选回环TLS/客户端/完整结果接收源码；未编译运行。'+'；'.join(REMAINING)
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='AGI001—040 / IMP244—255；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':title,'status':detail} for n,title,detail in ITEMS];stage['source_files']=sorted(set(stage.get('source_files',[])+REFS));stage['tasks']=deepcopy(status['tasks']);stage['android_authenticated_ingress_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for path,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(path,value)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 lines=['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF-02全量生产接线/依赖/测试源码前不统一验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {x['id']} | {x['title']} | {x['status']} |" for x in stage['implemented_items']]+['',ZH,'','本批18项新增定义均未运行；AR28+Go3+AIG12共43项定义不等于通过。无SQL/迁移/新媒体。','','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','']+backlog
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(lines)+NL)
 lines=['# R026恢复后的全量开发台账','','目标ACTIVE，当前CF-02源码实现；不是最终交付或整轮完成。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+[f"| {x['id']} | {x['title']} | {x['status']} |" for x in stage['implemented_items'] if int(x['id'].split('-')[-1])>=228]+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(lines)+NL)
 appendix=['# Android原会话认证入口与本机接收源码','','**AGI001—040 / 同一R026 / SOURCE_ONLY / NOT_EXECUTED。**',ZH,'','## 原调用路径','','本人初始化独立证书 → 独立核对pin并导入可选local_ingress配置 → 原租赁prepare持有原手机父槽 → 仅127.0.0.1 TLS listener → 客户端先核证书再发送原grant/Bearer → 独立设备控制元数据/签名窗口 → 原scope逐操作 → RESERVED后202 → session worker实际LocalEngine → 原cipher结果/真实子cleanup → 当前EXPORT_SELF → 原接收端分帧认证/完整摘要/force/close/末状态 → 返回私有暂存。此内部dispatch不是公开OpenAI/Anthropic兼容层；外层公开SDK与跨设备密文relay继续待补。','','## 本机五操作（不增加平台INT/Schema登记）','','| 方法 | 原路径 | 权限 |','|---|---|---|']+[f"| {r['method']} | {chr(96)}{r['path']}{chr(96)} | {r['scope']} |" for r in routes]+['','激活正文仅grant_id；提交正文是严格原媒体JSON，Idempotency-Key必须等于invocation路径，X-P11-Result-Key为独立32byte base64url root，Authorization为原租赁Bearer。凭据不能放URL/UI/日志。GET密文仅offset/maximum且maximum<=65536。未知提交重用原ID/body/key查询/重放，不换号重算。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| AGI-{i:03} | {title} | {body} |' for i,(title,body) in enumerate(REQ,1)]+['','## 新增未运行测试源码','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f'| {id} | {name} | 未编译/未运行 |' for id,name in TESTS]+['','生成边界域包含1/2/31/65535/65536/65537/131089字节及17byte短读；独立字节夹具覆盖两帧TLS接收。只登记测试源码，不证明AndroidKeyStore/真机TLS/内核/密码或性能已通过。','','## 完整剩余范围','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','新界面和流程尚未运行或录制；历史截图/GIF保持其原APK/来源，不能充当本次验收。独立证书到期/丢钥受控轮换和买方私有缓存/明确导出仍待完整接线。平台001—029双份SQL与已登记端侧DDL/第三方原文未改；DEV55延后、DEV32无证明OFF，无本地虚拟化/子代理。']
 write(ANNEX,NL.join(appendix)+NL)
 for path,body in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(path,body+NL+NL+'[AGI源码约束 / source](%s) · [完整56任务 / backlog](dev/progress/R026-恢复后的全量开发台账.md)'%ANNEX)
 for path,body in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:old=(ROOT/path).read_text(encoding='utf-8');first,rest=old.split(NL,1);write(path,first+NL+NL+'- '+body+NL+rest)
 for path,prefix in [('dev/progress/README.md','../../'),('dev/src/client/android/README.md','../../../../')]:top(path,ZH+NL+NL+'[AGI原会话认证入口源码]('+prefix+ANNEX+')。下方AR和暂停记录保留原时点；当前AGI为最新增量，不能据源码自授资格。')
 notice='AGI001—040/IMP244—255补入本人可选回环TLS/独立本机证书pin/原Bearer逐scope、异步原inbox、持久取消查询/密文块、实际关闭join与原客户端完整结果接收源码。新增18测试定义未编译运行；原AR25定义为上次时点，现相关定义累计43项并非通过。完整56/222仍开放，市场/可信计量/签收/资金及公开标准SDK/跨设备relay不因回环库完成。最新一次性源码文档整理器为dev/tools/整理R026Android认证入口源码.py，不重跑旧AR/LS等覆盖新状态。001—029/端侧已登记DDL/第三方原文不改；CF-02齐备前不编译/核验/测试/迁移/内核/真机/浏览器。无虚拟化/子代理，DEV55延后、DEV32无证明OFF；媒体待集中验证重录。'
 for path in ['AGENTS.md','dev/AGENTS.md']:
  old=(ROOT/path).read_text(encoding='utf-8');write(path,old+NL+NL+'## R026 AGI原手机认证入口源码检查点（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','new_source_entries':len(ITEMS),'requirements':len(REQ),'added_test_definitions':len(tests),'all_tasks_retained':len(plan['tasks']),'all_steps_retained':sum(len(t['steps']) for t in plan['tasks']),'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
