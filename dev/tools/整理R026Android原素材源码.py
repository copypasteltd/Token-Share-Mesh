"""ARI source/document authoring only. Does not run products, builds or tests."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-Android原租赁素材分块与完整输入源码.md'
CONTRACT='docs/技术开发/contracts/android-original-input-source-v1.json'
TOOL='dev/tools/整理R026Android原素材源码.py'
JAVA='dev/src/client/android/overlay/app/src/main/java/com/lma/app/'
TEST='dev/src/client/android/overlay/app/src/androidTest/java/com/lma/app/'
ZH='ARI在原手机STANDARD租赁父槽内新增认证素材输入：精确请求字节/有序素材集合/原结果root的HMAC身份、INPUT_PENDING先于目录创建、最多4素材/总32MiB/16KiB块、原journal钥分域AEAD暂存、先force/close再提交水位和同原块比对重放。完整摘要与原key校验后持久领取一次RESERVED执行权，实际LocalEngine.Context.input按role读取、技术格式/recipe合同复核，取消/关闭/BOOT_COUNT恢复清理原素材路径。原pin TLS三操作/客户端及12项测试源码已写，全部未编译运行。不是公开标准SDK/跨设备relay/网络E2E、买方缓存或计费资格；全部56/222、LLM/JNI/ready/可信小时/续租/平台清理ACK及其余接线保持开放，无SQL/迁移/模型/真机/浏览器或新媒体验收。'
EN='ARI source wires original authenticated media inputs within the same Android STANDARD rental owner: exact request bytes, ordered asset descriptors and the original result root are HMAC-bound; INPUT_PENDING precedes directory creation; up to four assets/32 MiB total use 16 KiB blocks; the original journal key seals domain-bound segments, force/close precedes committed progress, and retries compare immutable original blocks. Complete input hashes and the original key precede one durable RESERVED execution claim; the real LocalEngine.Context resolves private input roles with actual media/recipe checks. Cancellation, parent close and boot-count recovery clean only registered original input paths. Three pinned-loopback TLS operations, their native client and 12 test definitions are source-wired, all uncompiled/unexecuted. This is not public SDK/cross-device relay/network E2E, buyer caching or billing qualification. Every remaining 56-task/222-step obligation, LLM/JNI/readiness/trusted hours/renewal/platform cleanup ACK remains open; no SQL, migration, model/device/browser or new media validation ran.'
REQ=[
('原范围','GPU_RENTAL/STANDARD，原buyer/seller/order/session/resource/双代数；不伪造T1或租内收费'),
('独立入口','沿AGI本人批准127.0.0.1 TLS证书pin和原Bearer，不扩LAN或添加匿名监听'),
('原身份','精确原request UTF8+有序asset描述以独立输入前缀HMAC绑定原32byte结果root'),
('素材描述','asset_ref/role/payload_sha256/bytes固定字段，ID和role唯一，不允许URL/path/历史引用'),
('有界容量','request<=8192、1至4素材/总<=32MiB；最坏密文空间先登记；不是全局实测预算'),
('父槽','待输入也在已取得的原租赁父槽内；不申请第二物理代数'),
('持久待输入','原INPUT_PENDING持久先于目录/文件创建及HTTP接收应答'),
('精确目录','随机目录名先登记；创建后再保存directory_created；未知已有路径保留隔离'),
('原请求密文','request.aead原journal钥AEAD；不将prompt或原结果钥落入元数据'),
('分域AAD','绑定order/session/resource/远本地代数/manifest/invocation/HMAC身份/asset/offset/length'),
('块边界','16KiB对齐、仅最后块可短，原长度/role/asset复核；不接受空块或跳水位'),
('首写','CREATE_NEW/NOFOLLOW，force/真实close后才提交原received水位'),
('原块重放','已落盘未记水位时只认证并比对原块；已提交块丢失不补造，不覆盖重加密'),
('旧幂等','同原调用改body/key/描述冲突；完整后原请求仅查原状态，不新推理'),
('完整屏障','全部块与完整每素材SHA/字节通过后才提交执行；HTTP成功不代替输入核验'),
('原结果key','独立key_identity HMAC与原输入identity；提交换key拒绝，原key不持久'),
('一次执行','INPUT_PENDING→RESERVED仅一次；RESERVED/RUNNING后提交只读返回，不补派'),
('真实内核','复用已装LocalEngine原recipe/后端和Context.input(role)，不接公共历史仓'),
('完整引用','图编辑/视频参考的file_id集合等于原描述集合；漏余/重复/未知role不丢弃'),
('输入技术检查','私有独占明文文件落盘关闭后检查摘要/MediaInspector/InputSpec；完整后才generate'),
('序列不降档','mask/未声明adapters/混合正文/后端切换拒绝，不把素材失败当prompt-only'),
('本机上传','prepare-inputs严格JSON封装；inputs/{asset}?offset明确二进制；commit-inputs空正文+原结果key'),
('逐权限','INVOKE及准备/提交所需QUEUE_SELF/EXPORT_SELF逐原Bearer复核，写应答前再复核'),
('本机客户端','明确prepare/chunk/commit，无自动重试支付或新号；原状态输入水位严格解析'),
('原进度','只公开request_ready及每asset已提交bytes；不公开路径/摘要/plaintext/key'),
('取消持久','cancel先持久，待输入安排原cleanup；晚到块/commit不复活'),
('输入流归属','原stream登记/关闭；读取和close同步，实际join后清理终态'),
('父关闭','待输入/调用/stop工作者实际join，精确素材目录清理后才本地父槽释放'),
('原重启恢复','BOOT_COUNT必须前进且原tuple一致；精确登记输入路径清理，绝不重推理'),
('未知保留','未知根、路径冲突、丢钥、提交不明保持原owner；不凭TTL清空'),
('旧数据','无input_upload旧调用仍可读；旧SQL/端侧DDL/第三方源原字节不改'),
('未验证','ARI12测试定义全未编译运行；全量CF-02后统一构建验收，不授可售/计量/资金资格')]
ITEMS=[
('256','原素材描述与精确请求HMAC身份','1—4角色唯一/32MiB/原bytes+有序描述+结果root；源码未验证'),
('257','原收件箱INPUT_PENDING与一次提交屏障','先持久待输入/目录创建水位/完整进度再RESERVED；未验证'),
('258','原素材分域AEAD分块暂存','16KiB/CREATE_NEW/force/close→journal，原块比对重放；未验证'),
('259','原key/完整SHA与一次执行领取','校原结果key/每素材总长hash；重复commit只查原状态；未验证'),
('260','真实内核私有role输入与引用集合','LocalEngine.Context.input及InputSpec/MediaInspector；不接个人历史'),
('261','原pin TLS素材三操作与客户端','明确prepare/chunk/commit和安全水位；未编译运行'),
('262','待素材取消父关闭与重启精确回收','原stream/待输入cleanup/join及BOOT_COUNT清理，未知保留'),
('263','素材故障与TLS组合十二项测试源码','ARI001—012含独占/原块/一次执行/丢失/取消/role；未运行'),
('264','ARI32合同与全量台账当前覆盖','同一R026全56/222仍开放；无平台SQL或验收变化')]
REMAINING=[
'公开标准SDK媒体兼容和买方UI、跨设备原会话relay及独立配对；当前为明确本机内部dispatch与客户端库',
'Android LLM/音频/3D实际profile、媒体mask/更全标准协议字段、JNI网络E2E/独立身份与本地分段加密缓存',
'双方ready/实际可用区间/独立可信小时、付费续租资金与平台独立停工/清理ACK及预算释放',
'同启动周期崩溃、路径冲突/未知根/丢钥、证书到期轮换及历史归档的明确受控恢复',
'全局内存磁盘背压/实际低权限封装/所有内核真实运行包及其余56任务222子项生产/测试源码',
'CF-02全部代码齐备后集中编译测试修复/真机/密码/性能/真实可用渠道/截图录屏和最终源码交付']
SOURCES=[ANNEX,CONTRACT,TOOL]+[JAVA+n for n in ['MeshMediaAssets.java','MeshMediaRequests.java','MeshRentalLocalGateway.java','MeshRentalMediaRunner.java','MeshRentalOwner.java','MeshRentalRecovery.java','mesh/MeshLease.java','mesh/MeshRentalInputs.java','mesh/MeshRentalInputStorage.java','mesh/MeshRentalStore.java','mesh/MeshRentalPreparation.java','mesh/MeshRentalLocalClient.java']]+[TEST+'MeshRentalIngressCases.java',TEST+'mesh/MeshRentalBoundaryCases.java']
TESTS=[(f'ARI-{i:03}',name,TEST+('MeshRentalIngressCases.java' if i in {7,8} else 'mesh/MeshRentalBoundaryCases.java')) for i,name in enumerate(['inputDescriptors','inputChunks','inputOneExecution','inputMissingAndChanged','inputCancelAndReopen','inputPathConflict','clientInputUpload','inputHttpShape','referenceBindings','privateMediaInput','diskBeforeInputJournal','inputCipherScope'],1)]
AFFECTED={'DEV-17','DEV-18','DEV-20','DEV-27','DEV-30','DEV-31','DEV-33','DEV-36','DEV-37','DEV-41','DEV-42','DEV-43','DEV-44','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
CRLF=chr(13)+NL
def read(name):return (ROOT/name).read_text(encoding='utf-8')
def load(name):return json.loads(read(name))
def write(name,text):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending=CRLF if p.exists() and CRLF.encode() in p.read_bytes() else NL;p.write_bytes(text.replace(CRLF,NL).replace(NL,ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+NL)
def top(name,body):
 first,rest=read(name).split(NL,1);write(name,first+NL+NL+'<!-- R026-ARI-CURRENT -->'+NL+body+NL+'<!-- /R026-ARI-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('ARI already materialized; use a new scoped authoring increment, never replay old progress')
 tests=[{'id':id,'name':name,'source':source,'status':'SOURCE_ONLY_NOT_EXECUTED'} for id,name,source in TESTS]
 routes=[{'method':'POST','path':'/v1/p11/local/rental-sessions/{session}/invocations/{invocation}'+path,'scope':'ORIGINAL_INVOKE','status':'SOURCE_ONLY_NOT_EXECUTED'} for path in ['/prepare-inputs','/inputs/{asset}?offset={offset}','/commit-inputs']]
 contract={'schema':'p11.android-original-input-source/1','authority':ANNEX,'upstream_commit':'0ca9445b1196ebd808b7c186ceda6ca79ffe0831','phase':'CODE_FIRST','requirements':[{'id':f'ARI-{i:03}','title':title,'constraint':body,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,body) in enumerate(REQ,1)],'tests':tests,'local_dispatch':routes,'limits':{'request_bytes':8192,'assets':4,'total_asset_bytes':33554432,'chunk_bytes':16384,'complete_result_budget_bytes':67108864},'remaining':REMAINING,'product_validation':'NOT_RUN'}
 dump(CONTRACT,contract)
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'ARI001—032','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':12,'related_cumulative_test_definitions':55,'compiled_or_executed':False,'original_input_pending_and_authenticated_chunks_source_wired':True,'actual_context_input_source_wired':True,'network_e2e_or_public_sdk_compatible':False,'market_meter_acceptance_or_funds_qualified':False,'platform_control_or_sql_changed':False,'full_development_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for v in [plan,status,stage]:v['android_original_input_integration']=deepcopy(integration);v['latest_source_notice']=ZH
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['android_original_input_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['android_original_input_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
  if task['id'] in {'DEV-41','DEV-42','DEV-43','DEV-44'}:task['remaining_detail']='ARI已有原素材准备/分域AEAD块/一次领取和实际role输入源码，未编译运行。'+'；'.join(REMAINING)
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='ARI001—032 / IMP256—264；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':title,'status':body} for n,title,body in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['android_original_input_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(name,value)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF-02全量生产代码/接线/测试源码齐备前不统一验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'','本批ARI12项测试定义未编译运行；AR28+Go3+AIG12+ARI12相关定义累计55项不等于通过，无SQL/迁移/真实运行/新媒体。','','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','']+backlog)+NL)
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF-02，未进入最终交付或统一验证。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+rows+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# Android原租赁素材分块与完整输入源码','','**ARI001—032 / 同一R026 / SOURCE_ONLY / NOT_EXECUTED。**',ZH,'','## 原调用及清理链','','原pin TLS/Bearer → prepare-inputs精确request/asset/key身份 → INPUT_PENDING持久目录预登记 → 原journal钥分域request/16KiB块AEAD → 原块force/close→水位提交 → 完整每asset SHA/length和原key → 一次RESERVED → 私有工作区/实际MediaInspector/InputSpec → LocalEngine.Context.input(role)/原recipe → 原结果AEAD/实际子清理和素材目录退役 → SUCCEEDED。子取消不释放父槽，原父close需实际join；BOOT_COUNT前进后只清原登记路径。','','## 本机三操作（不增加平台控制INT/Schema数量）','','| 方法 | 原路径 |','|---|---|']+[f"| POST | {chr(96)}{r['path']}{chr(96)} |" for r in routes]+['','准备正文：profile_id=P11_ANDROID_RENTAL_INPUT_UPLOAD_1、original_request_utf8（原JSON UTF8，<=8192byte）、input_assets列表（asset_ref/role/payload_sha256/bytes）。原Idempotency-Key等于invocation且X-P11-Result-Key为原32byte base64url root。上传明确application/octet-stream，原asset+对齐offset，不再传结果钥；最后块可短。提交为空正文+原ID/key。每项仍核原Bearer及当前窗口；不是标准SDK私有扩展字段。','','metadata仅持久描述/HMAC、随机目录/进度。AEAD AAD为P11_ANDROID_RENTAL_INPUT_SEGMENT_1及原order/session/resource/远端代数/本地代数/manifest/invocation/输入HMAC/asset域/offset/length的LF序列。request与asset:ID分域。原输入身份为P11_ANDROID_RENTAL_INPUTS_1+canonical有序描述+原request后再经既有输入HMAC。原结果root不落库。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| ARI-{i:03} | {title} | {body} |' for i,(title,body) in enumerate(REQ,1)]+['','## 新增未运行测试源码','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f'| {id} | {name} | 未编译/未运行 |' for id,name,source in TESTS]+['','真实TLS传输夹具和构造2x2 PNG输入定义不是生成模型/真机性能验收。测试资源有独立清理，冲突夹具只能释放测试句柄，不把生产owner改成FREE。','','## 仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','保留旧AR/AGI时点合同；新ARI source合同表达增量，不回写已发布SQL/DDL/第三方原文。旧图/录屏不证明当前界面或素材API。无网络E2E/可信计量/接受/资金结论；DEV55延后、DEV32无证明关闭。']
 write(ANNEX,NL.join(notes)+NL)
 for name,body in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(name,body+NL+NL+'[ARI source / 原素材源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for name,body in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(name).split(NL,1);write(name,first+NL+NL+'- '+body+NL+rest)
 for name,prefix in [('dev/progress/README.md','../../'),('dev/src/client/android/README.md','../../../../')]:top(name,ZH+NL+NL+'[ARI源码合同]('+prefix+ANNEX+')。旧AGI/AR无素材段落仅是历史时点，当前增量优先，不授验收资格。')
 notice='ARI001—032/IMP256—264新增原素材INPUT_PENDING/分域AEAD暂存/16KiB原块重传/完整SHA和原key一次执行屏障、实际LocalEngine.Context.input(role)、原pin TLS三操作及客户端和取消/关闭/重启回收源码。12项新增测试未编译运行；相关定义累计55项不等于通过。最新增量工具dev/tools/整理R026Android原素材源码.py只生成一次；不重跑AGI/AR/LS旧工具覆盖新状态。平台001—029和已登记端侧DDL/第三方原文不改，无SQL或真实运行/新媒体。完整56/222与CF-02未齐备继续禁编译/测试/核验/模型/设备/浏览器；DEV55延后/DEV32无证明OFF，无本地虚拟化/子代理；公开SDK/跨设备relay/LLM/JNI/ready/可信小时/续租/平台清理ACK及其余全部待办保留。'
 for name in ['AGENTS.md','dev/AGENTS.md']:write(name,read(name)+NL+NL+'## R026 ARI原手机素材输入源码检查点（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'all_tasks_retained':len(plan['tasks']),'all_steps_retained':sum(len(t['steps']) for t in plan['tasks']),'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
