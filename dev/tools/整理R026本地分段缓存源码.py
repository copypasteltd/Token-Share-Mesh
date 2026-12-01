"""LS source/document authoring only. No build, test, validator, migration or runtime."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-本地分段加密缓存与SDK重放源码.md'
CONTRACT='docs/技术开发/contracts/local-segmented-cache-source-v1.json'
TOOL='dev/tools/整理R026本地分段缓存源码.py'
MARKER='## R026 LS-001—060 本地分段加密缓存 / Local segmented cache source'
TASKS={'DEV-01','DEV-03','DEV-11','DEV-17','DEV-29','DEV-30','DEV-31','DEV-37','DEV-47','DEV-51','DEV-52','DEV-53','DEV-54','DEV-56'}
TESTS=['dev/src/client/segmentedcache/cache_test.go','dev/src/client/blindbuyer/segmented_native_test.go','dev/src/client/node/segmented_cache_test.go','dev/src/client/cmd/p11-node/buyer_cache_test.go']
ITEMS=[('220','64KiB独立认证分段存储源码','独立AES256GCM_64K_1、本地随机ID/派生钥/AAD；原网络密文格式不变，未运行'),
 ('221','原根AEAD日志与完整预留源码','原scope/代数、WRITING先记、完整最坏容量、文件Sync/Close与READY；中断不自动再生产'),
 ('222','原完成对象随机读取源码','逐段认证、全Store两明文LRU槽、64KiB范围复制；同scope/原handle、期限及实际文件取消等待'),
 ('223','买方三协议成功尾与SDK重放接线','原读取回执登记后构建缓存，认证前缀照常、成功尾等READY；重试不读原密文/不重推理/不重签回执'),
 ('224','精确本地退役与空闲过期清理源码','原代数取消/join、RETIRING后精确删除、超时保留门闩；新副本新ID/钥域、监听器worker实际等待'),
 ('225','原Node父归属与四元数据CLI源码','显式启用/原买方日志预核、独立锚点、同OS根/锁和全owner先取消；未知锚定状态拒绝降级'),
 ('226','缓存/三协议/根与CLI测试定义','实际AES/临时文件、native-tag原密文/三SSE成功尾、故障/撤销/关闭/SDK断线等源码；全部未编译运行'),
 ('227','LS约束及全量双语交付说明','60约束、机器契约/文档/双语README及完整56任务222子项；Android/媒体/全局预算/未知根恢复仍待')]
REQ=[
 ('原C2C范围','原买卖双方/订单/合同/调用/设备信任不被缓存替换，不新增资金或计算权'),
 ('本次实际范围','只接原生Go买方三文本JSON/SSE；不冒称Android/JNI/媒体/ComfyUI已接通'),
 ('显式启用','原根无SegmentID保持旧行为；通过buyer-cache-init明确启用，不自动迁移'),
 ('同一OS根与锁','使用既有Node私有目录/master/单写者锁，不另建锁或秘密库'),
 ('锚点先记','独立随机SegmentID先写原Node AEAD状态，再建缓存日志；未知不重置'),
 ('原买方日志预核','启用前认证原BuyerID对应日志/配置，临时元数据owner关闭后才保存新锚点'),
 ('独立根派生','root binding含Installation/CryptoID/CipherID/BuyerID/SegmentID及profile，HMAC独立域'),
 ('元数据数据钥分离','metadata与data分别HMAC域；不复用API认证、网络内容或回执签名钥'),
 ('套件明确','LOCAL_SEGMENTED_1/AES256GCM_64K_1替代未发布1MiB本地草案，原网络suite不改'),
 ('每对象新域','16字节crypto/rand随机ID，与所有保留历史查重；数据钥包含ID和scopehash'),
 ('固定独立段','每段64KiB明文，末段真实长度；AES256-GCM每段独立16字节tag'),
 ('nonce唯一约束','SG01四字节加段号uint64be；同对象不续写明文或原地覆写，不复用ID/钥域'),
 ('AAD绑定','Profile/Suite/Root/ID/Scope/Index/Bytes有序Go struct JSON，跨对象/段号/长度不可混拼'),
 ('跨语言未冻结','Go字节定义明确；没有黄金向量/独立审查前不宣称Cpp/JNI格式资格'),
 ('完整原scope','绑定原command、双方、order/call/delivery/contract、请求HMAC、原manifest/receipt、两端bundle、协议、到期及上限'),
 ('不持久正文','scope不含prompt/结果/内容钥/SDK凭据或普通明文hash；日志整体AEAD'),
 ('规范字段','ID/hash/双方不同/规范时间/字节上限严格校验，错scope和旧handle拒绝'),
 ('当前权限','每次SDK重放核原远端交付和精确原回执，并置于当前本方/对方CONTENT_LIFETIME内'),
 ('原网络先完整','先完整顺序AEAD/END/EOF/协议校验及原签名READ_COMPLETE登记，缓存不替代它'),
 ('原读取回执分权','READ_COMPLETE不代表SDK进程收妥、业务接受、可信usage或资金释放'),
 ('最坏容量预留','按maximum+ceil(maximum/65536)*16完整预留，producer/文件创建前持久WRITING'),
 ('策略有界','1—512MiB容量、1—64活动原scope；规范十进制，满时拒绝不自动驱逐未知'),
 ('历史有界','最多256代历史，原scope代数连续、前代须RETIRED；达到上限拒绝不清历史'),
 ('对象字节上限','每对象最大64MiB，实际买方取原签名CipherBytes更小值，非流式再取512KiB'),
 ('日志有界','加密日志最多2MiB，严格JSON，未知字段/状态、重复ID/非法预留/代数拒绝'),
 ('完整预留保留','READY仍持有最坏预留，只有确认RETIRED释放；不同副本总预算另待'),
 ('先建意图再生产','随机原handle/WRITING提交后独占创建精确文件；失败保留原记录'),
 ('原生产失败','取消/部分写/超限/空结果保留WRITING；普通重试与重开都不能再调producer'),
 ('真实文件完成','完整消费后flush、Sync、普通文件精确长度、实际Close，再提交READY'),
 ('未知提交关闭','AEAD替换/提交未知使当前owner poisoned并取消活动者；不发成功尾'),
 ('重开按真实原状态','只采用可认证的原日志；WRITING明确退役，实际已READY可原号重放，不重生成'),
 ('前缀流行为','第二消费遍已认证SSE前缀先写缓存后送SDK；不宣称零额外CPU/磁盘/延迟'),
 ('成功尾屏障','consumer.Finish的成功SSE尾或JSON全文先仅入缓存；确认READY后才从缓存交SDK'),
 ('READY原样重放','同键同正文再核当前权限后从偏移0读本地对象，producer/原网络解密不再调用'),
 ('不增加推理回执','缓存重试/退役重建不新建执行、模型调用或签名读取回执，不增加账单'),
 ('全局两明文槽','一个Store全局两槽LRU共128KiB，不是每个reader两槽；先清旧再解新段'),
 ('逐段认证后交付','ReadAt只对已完成对象的请求段做AEAD，tag错不返回该段明文'),
 ('范围严格','offset/length不越总明文，负数/溢出拒绝，CopyRange单64KiB buffer且关闭清零'),
 ('精确文件长度','打开READY核普通文件及cipherSize(实际明文)；截断和追加拒绝，不靠EOF补成功'),
 ('两个活动所有者','producer/reader合计最多二；同对象互斥，预算前拒绝第三人'),
 ('实际文件取消','上下文关闭精确原文件handle；IO不持生命周期锁，等待实际关闭/回调后释放'),
 ('明文清理边界','淘汰/使用者结束清本库保留段；不承诺Go/调用者/OS/扩展轮钥安全擦除'),
 ('注册文件白名单','只在原OS根处理segment-object-32小写hex.bin，禁路径穿越/外目录/符号替换'),
 ('枚举有界','原目录最多8192条，cache文件最多256条；未知segment-next/孤儿拒绝，不自动采用删除'),
 ('精确退役','仅原handle和明确RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD；旧代数不得碰新代数'),
 ('退役先门闩等待','同Store暂停新使用、取消实际cache使用者并join，然后落RETIRING再删精确文件'),
 ('退役超时保留门闩','超时保留同原handle maintenance gate/等待者；只同原handle明确重试可继续'),
 ('未知删除可恢复','RETIRING后才授权精确删除；未知保留状态，仅该代数原文件已无可继续记RETIRED'),
 ('重建新本地域','明确退役后从同一原密文重新消费，产生新ID/代数/派生钥；不改原网络密文'),
 ('自动清理不扰读','每秒最多一个过期原对象；空闲检查与维护门闩同锁判定，不取消活跃SDK缓存读取'),
 ('worker归属','一个listener-owned worker，停止取消且实际join后监听器owner才返回，不额外常驻守护'),
 ('父全体先取消','Node先BeginClose buyer/cache/cipher/key等，再逐一实际join，最后清master/根/OS锁'),
 ('锚定坏状态拒绝降级','有SegmentID但日志缺失/错误不能回旧解密路径/新建根；无自动修复清空'),
 ('四仅元数据CLI','init/status/retire/clean，stdin16KiB严格JSON，固定安全诊断，不收正文/钥/生成/任意文件名'),
 ('状态最小化','只报handle/state/bytes/expiry/reservation/policy及正在等的原handle，不报正文/完整scope/钥'),
 ('不加模型GPU层','买方消费侧存储，不新增模型副本/RAM盘/虚拟化/GPU调度层，不承诺性能实测'),
 ('独立资源证明待','两槽/各缓冲上限不构成全局4MiB、统一多副本磁盘预算或RSS/时延通过证据'),
 ('恢复与媒体仍待','未知根/暂存/孤儿/丢钥精确恢复、Android/JNI/媒体Range/配对UI继续在原任务内'),
 ('测试定义仅源','原生临时文件/AES、三协议native组合/OS根/CLI测试源码未编译运行，不生成通过报告'),
 ('同一全量代码轮','全部56任务222子项未验收；不拆轮测试/调试，DEV32无真实证明OFF、DEV55延后')]

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n';p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,body):
 p=ROOT/name;prior=p.read_text(encoding='utf-8') if p.exists() else ''
 if MARKER in prior:
  start=prior.index(MARKER);end=prior.find('\n## ',start+len(MARKER));prior=prior[:start].rstrip()+('\n\n'+prior[end+1:] if end>=0 else '')
 write(name,prior.rstrip()+'\n\n'+MARKER+'\n\n'+body.strip()+'\n')

def main():
 registry=load('dev/planning/编号登记-v1.0.json');api=load('docs/白皮书/contracts/openapi-control-v3.0.json');routes=load('dev/src/api/internal/http/routes.json')
 counts={'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
 refs=sorted(set([p.relative_to(ROOT).as_posix() for p in (ROOT/'dev/src/client/segmentedcache').rglob('*') if p.is_file()]+[
  ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','scripts/端对端加密数据.py','scripts/技术开发数据.py',
  'dev/src/client/blindbuyer/segmented.go','dev/src/client/blindbuyer/segmented_native_test.go','dev/src/client/blindbuyer/receive.go','dev/src/client/blindbuyer/store.go','dev/src/client/blindbuyer/local.go','dev/src/client/blindbuyer/invoke_native_test.go','dev/src/client/blindbuyer/README.md',
  'dev/src/client/node/segmented_cache.go','dev/src/client/node/segmented_cache_test.go','dev/src/client/node/store.go','dev/src/client/node/blind_buyer.go',
  'dev/src/client/cmd/p11-node/buyer.go','dev/src/client/cmd/p11-node/buyer_cache.go','dev/src/client/cmd/p11-node/buyer_cache_test.go']))
 tests=[]
 for path in TESTS:
  for name in re.findall(r'^func (Test\w+)\(', (ROOT/path).read_text(encoding='utf-8'),re.M):tests.append({'id':f'LS-T{len(tests)+1:03d}','name':name,'source':path,'kind':'NATIVE_CRYPTO_PROTOCOL_COMPOSITION_SOURCE' if '/blindbuyer/' in path else 'NATIVE_FILE_AES_OR_CLI_SOURCE','status':'SOURCE_ONLY_NOT_EXECUTED'})
 text=('LS新增原OS根下显式启用的LOCAL_SEGMENTED_1/AES256GCM_64K_1买方文本缓存：独立64KiB段/原scope与回执/完整最坏预留/WRITING先记、全Store两明文LRU槽、真实文件Sync/Close/READY后成功尾及三原生协议SDK原结果重放、原代数明确退役/空闲过期清理/父取消join及四元数据CLI源码。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径不变，无新SQL。"
  '原网络密文格式不改；1MiB存储旧草案未发布，以本suite细化。Android/JNI/媒体Range、跨语言审查、全局内存/多副本磁盘预算、未知根/暂存/孤儿/丢钥精确恢复及全部56/222其余接线继续待。全部子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'LS001—060','annex':ANNEX,'source_contract':CONTRACT,'profile_id':'LOCAL_SEGMENTED_1','suite_id':'AES256GCM_64K_1',
  'native_buyer_original_receipt_sdk_tail_cache_node_cli_source_wired':True,'opt_in_required':True,'network_cipher_format_changed':False,'android_or_media_wired':False,'cross_language_vectors_or_review_passed':False,'all_disk_copies_unified_budget_proven':False,'whole_system_4mib_proven':False,'unknown_root_staging_or_orphan_reset_implemented':False,'migration_added_or_applied':False,'compiled_or_executed':False,'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),
  'remaining':['Android/JNI/媒体Range和ComfyUI受控文件适配、跨语言向量/独立审查、可信UI/LAN配对','整个Node多副本磁盘容量/全局4MiB流控重排与真实设备/性能验证','未知根/暂存/孤儿/丢钥精确恢复与保留历史达到上限的受控归档','同一全56/222其余生产接线和测试源码；DEV32无证明OFF、DEV55延后'],**counts}
 dump(CONTRACT,{'profile_id':'LOCAL_SEGMENTED_1','suite_id':'AES256GCM_64K_1','authority':ANNEX,'source_refs':refs,'development_policy':'dev/开发轮次执行规则.md',
  'key_domains':{'root':'P11_BUYER_SEGMENT_CACHE_ROOT_1','metadata':'P11/LOCAL_SEGMENTED/METADATA/1','object_data':'P11/LOCAL_SEGMENTED/DATA/1','scope_hash':'P11/LOCAL_SEGMENTED/SCOPE/1','domain_separator':'ZERO_BYTE','object_key_kind':'HMAC_SHA256_ROOT_RANDOM_128BIT_ID_SCOPE','nonce':'ASCII_SG01_UINT64BE_SEGMENT_INDEX','tag_bytes':16,'aad_order':['Profile','Suite','Root','ID','Scope','Index','Bytes'],'aad_encoding':'GO_ENCODING_JSON_STRUCT_NATIVE_SUITE_SOURCE_ONLY'},
  'scope_fields':['profile_id','command_id','buyer_id','seller_id','order_id','call_id','delivery_id','contract_hash','original_request_body_mac','original_output_manifest_hash','original_read_receipt_hash','local_bundle_hash','peer_bundle_hash','protocol_profile_id','expires_at','maximum_plain_bytes'],
  'limits':{'segment_plain_bytes':65536,'maximum_plain_object_bytes':67108864,'native_nonstream_plain_limit_bytes':524288,'global_plain_lru_slots':2,'global_plain_lru_bytes':131072,'copy_buffer_bytes':65536,'maximum_active_uses':2,'maximum_policy_capacity_bytes':536870912,'maximum_active_objects':64,'maximum_history':256,'maximum_encrypted_journal_bytes':2097152,'maximum_native_directory_entries':8192,'cli_input_bytes':16384,'expiry_retirement_per_listener_pass':1,'expiry_pass_interval_seconds':1},
  'states':['WRITING','READY','RETIRING','RETIRED'],'retirement_decision':'RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD',
  'cli':['buyer-cache-init','buyer-cache-status','buyer-cache-retire','buyer-cache-clean'],
  'requirements':[{'id':f'LS-{i:03d}','title':title,'constraint':rule,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,rule) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['local_segmented_cache_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['local_segmented_cache_source_limit']=text
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+refs))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['local_segmented_cache_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+refs));task['current_validation_status']='NOT_EXECUTED'
  if task['id']=='DEV-30':task['remaining_detail']='原网络密码流、原密文托管/补传、买方原回执/SDK和本次原生买方64KiB分段缓存/两槽LRU已有未运行接线源码；全部原四子项未验收。Android/JNI/媒体受控随机读、跨语言冻结向量/独立审查、全局内存/多副本磁盘预算、可信配对UI/LAN、密钥丢失与未知根/暂存/孤儿精确恢复和其余生产接线继续待。'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-02 CODE_FIRST：LS001—060 / IMP220—227；'+text
 for number,title,state in ITEMS:
  item={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[v for v in stage['implemented_items'] if v['id']!=item['id']]+[item]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'local_segmented_cache_test_definitions':{'tests':tests,'status':'SOURCE_ONLY_NOT_EXECUTED'}});stage['source_files']=sorted(set(stage.get('source_files',[])+refs))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。220—227仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项新增测试定义全部未编译运行；无新SQL/迁移/截图录像。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  v=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {v['implementation_status']} | {'、'.join(v['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[LS-001—060]({ANNEX})：{text} 本次{len(tests)}项新测试定义未编译运行；没有真实设备/性能、密码审查、支付或SDK联调通过证据，无新截图或录屏。'
 en=(f'R026 adds [LS-001–060]({ANNEX}): an explicit opt-in native buyer text cache under the same OS-locked node root. LOCAL_SEGMENTED_1 / AES256GCM_64K_1 uses independently authenticated 64 KiB segments, a unique random object ID and separately derived key, original command/request/receipt/endpoint scope, full durable reservation and an encrypted journal. '
  'Only two plaintext LRU slots exist across the entire cache Store. Original network secretstream stays sequential and byte-identical. After complete private verification and the recorded original read receipt, the ordinary SDK return pass also writes this cache. Verified SSE prefixes retain their behavior; successful JSON/SSE tails wait for file sync, exact length, actual close and the READY commit. Same-request retries recheck current original authority and read the cache without another original-cipher pass, inference or receipt signature. '
  'Explicit exact-generation retirement cancels/joins actual local uses before registered-file removal; interrupted writes never rerun automatically, retirement timeouts retain the original gate and new local copies require new IDs/key domains. One listener-owned idle-only expiry worker is joined on close. Native parent cancellation precedes every join/key/root release; four metadata-only CLI actions expose init/status/retire/clean. Missing or bad anchored journals and unknown staging/orphan files fail closed without a reset or plaintext fallback. '
  f'{len(tests)} new test definitions are uncompiled/unexecuted. The unpublished 1 MiB storage draft is superseded for this suite. No SQL/control API/table was added: {counts["planned_control_operations"]} planned controls / {counts["registered_control_schemas"]} schemas / {counts["platform_tables"]} tables / {counts["control_http_operations"]} control handler sources, plus three platform and three local SDK paths. '
  'Android/JNI, media Range/ComfyUI, cross-language vectors/review, global 4 MiB and all-copy disk budgets, unknown-root/staging/orphan/lost-key recovery, physical-device/performance evidence and the rest of all 56 tasks/222 steps remain open. No compiler, test, validator, migration, runtime or new media ran. The same CODE_FIRST round remains incomplete; DEV32 stays off without real proof and DEV55 is deferred.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S);body=body.replace('以上 SB 说明','以上 LS 说明').replace('The SB notice above','The LS notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-LS-CURRENT -->\n'+content+'\n<!-- /R026-LS-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[LS-001[—–]060\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md','docs/技术开发/15-文件媒体与对象存储.md','docs/技术开发/附录-低开销隐私执行完整方案.md','docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md']:section(name,zh.replace('(docs/技术开发/','('))
 for name in ['dev/src/client/blindbuyer/README.md','dev/src/client/node/README.md','dev/src/client/crypto-gateway/README.md']:section(name,zh.replace('(docs/','(../../../../docs/')+'\n\n'+en.replace('(docs/','(../../../../docs/'))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧SB/SF/DS/RP/BR/BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖LS状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—029平台双份SQL/source、已登记端侧DDL/source、固定JCS和Sub2API原文/许可证保持原字节；平台只追加030+。本地缓存没有新SQL；只限原生买方文本，Android/媒体/全局预算和未知根恢复继续待。禁Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| LS-{i:03d} | {title} | {rule} |' for i,(title,rule) in enumerate(REQ,1))+'\n\n| 测试编号 | 定义 | 源码 | 状态 |\n|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | 未编译/未运行 |" for t in tests))
 refine_storage_documents()
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 if "'local_segmented_cache_source':" not in body:body=body.replace("      'unproven_capabilities':","      'local_segmented_cache_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','suite_id':'AES256GCM_64K_1','native_buyer_text_cache_tail_replay_node_cli_source_wired':True,'android_or_media_wired':False,'global_resource_budgets_proven':False,'unknown_root_reset_implemented':False,'compiled_or_executed':False,'full_scope_complete':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'LS001—060 / IMP220—227','unexecuted_test_definitions':len(tests),'requirement_rows':len(REQ),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))

def refine_storage_documents():
 replacements={
  'docs/技术开发/08-端到端加密协议与密钥实现设计.md':[
   ('LOCAL_SEGMENTED_1对完成对象提供只读随机访问：每对象随机32字节root key、1MiB明文段；每段新随机secretstream header、单条TAG_FINAL流，AAD绑storage profile/object/合同/attempt/用途/段号/长度。manifest另用新header、认证加密及独立用途域，含总长/段数/各段密文hash。manifest完整认证后才解码，每段先认证后释放；不原地覆写，修改产生新对象/钥/manifest。','LOCAL_SEGMENTED_1本地存储细化为AES256GCM_64K_1：64KiB独立AES-GCM段，原OS秘密根/独立域按新随机对象ID和原scope派生32字节数据钥，AAD绑定根/profile/suite/对象/scope/段号/真实长度；SG01加uint64be段号nonce只在唯一对象钥下使用。加密日志绑定总长/完整原scope和文件长度，不原地覆写。旧1MiB/独立secretstream-header方案是未发布草案，本suite不采用。实际接线仅原生买方三文本；详见LS附录。'),
   ('manifest元数据候选≤64KiB，校段大小/总段数/总长与安全乘加；64MiB输入最多64段，中间展开另受明确预算，不因压缩小就放任解码。桌面LRU最多4段、Android2段，计入全局内容缓冲，并发读取共享缓存。','本suite加密元数据日志≤2MiB，单对象≤64MiB，最多1024个64KiB段；64活动scope/256历史和完整最坏容量预留受限。每Store并发读取共享两个明文LRU槽共128KiB，copy/producer/密文/协议/元数据缓冲另计，尚未证明全局4MiB。Android两槽和媒体解码仍为未接线需求，不能据本机文本缓存认定完成。')],
  'docs/技术开发/15-文件媒体与对象存储.md':[
   ('已规划独立LOCAL_SEGMENTED_1本地完成对象只读分段格式，仍待评审/实现；它不改变网络secretstream的顺序性质，不提供边接收边任意Range的承诺。','LOCAL_SEGMENTED_1/AES256GCM_64K_1已有原生买方文本缓存未运行源码；媒体Range及Android适配仍待。它不改变网络secretstream顺序性质，不提供边接收边任意Range的承诺。'),
   ('LOCAL_SEGMENTED_1每对象独立32字节钥、1MiB段、每段新header/单消息FINAL，AAD绑定对象/合同/attempt/用途/段号/长度。manifest另有独立header/用途域，≤64KiB候选限额；完整认证清单后逐段读，桌面4段/Android2段LRU共享总缓冲。只读完成对象，修改产生新对象/钥，旧片段/旧manifest不能混拼。目录只有随机名/密文；中间展开和并发读受磁盘/内存预算，不能绕过64MiB输入限制。','LOCAL_SEGMENTED_1本次细化为AES256GCM_64K_1独立64KiB段/16字节tag，原根按随机对象ID/原scope与独立用途域派生32字节钥，AAD绑定根/对象/scope/段号/真实长度。完整原网络认证后再构建；加密日志≤2MiB绑定真实总长和原回执，READY/文件精确长度验证后按段读，全Store两个明文LRU槽。只读完成对象，原代数明确退役后新对象/新钥域，不能原地续写。旧1MiB secretstream存储草案未发布。本次仅原生买方文本，媒体/Android/解码预算及公开Range入口仍待；64MiB输入和展开上限不能绕过。')],
  'docs/技术开发/附录-低开销隐私执行完整方案.md':[
   ('`LOCAL_SEGMENTED_1`本地缓存设计：每对象独立随机32字节钥，固定1MiB明文段；每段以全新secretstream header作为独立单消息FINAL流加密，AAD绑定对象ID、合同/attempt、用途、段号与明文长度。随机header及状态不得复用，不在此层手造nonce。终态manifest也是独立认证加密对象，绑定总长、段数及各段密文摘要；完整输入manifest核验前不交解码器。每段先认证再向解码器交字节，拒绝跨对象替换和截断。','`LOCAL_SEGMENTED_1`的未发布1MiB/逐段secretstream草案现由`AES256GCM_64K_1`细化：64KiB独立AES-GCM段，原OS根/独立域按新随机对象ID和原scope派生32字节数据钥，SG01加uint64be段号nonce仅在该唯一对象钥下使用，AAD绑定根/profile/suite/对象/scope/段号/真实长度。独立AEAD日志绑定真实总长、原manifest/回执与原scope；完整网络认证后构建，文件同步/关闭/READY后读取，每段认证后释放。完整定义见LS附录。'),
   ('此格式是待评审的本地封装，不是把一个长secretstream任意seek；只支持完成对象的只读随机访问，不提供原地覆写。读取端最多缓存桌面4段/Android2段、LRU有界；改写产生新对象/钥/manifest，不复用旧位置。数据目录只有随机对象名、密文段和密文manifest，状态库只保存不可逆内容之外的身份/围栏/后端ID/密文引用。','此格式不是把网络secretstream任意seek；当前未验证源码只接原生买方三文本完成响应，Android/JNI和媒体解码/Range仍待。全Store两个明文LRU槽共128KiB，额外buffer另计，日志≤2MiB；同原scope必须明确退役后才新ID/钥域重建，旧片段不能混拼。不提供原地覆写、密码学擦除、全局4MiB/RSS或性能已通过承诺。目录只有随机密文文件和加密日志，不先落正文再加密。')]
 }
 for name,pairs in replacements.items():
  body=(ROOT/name).read_text(encoding='utf-8')
  for before,after in pairs:body=body.replace(before,after)
  write(name,body)

if __name__=='__main__':main()
