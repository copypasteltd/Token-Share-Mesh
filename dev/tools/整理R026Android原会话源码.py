"""AR source/contract authoring only. Does not build, test, validate or run products."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-Android原租赁准备与签名控制源码.md'
CONTRACT='docs/技术开发/contracts/android-original-rental-source-v1.json'
TOOL='dev/tools/整理R026Android原会话源码.py'
MARKER='## R026 AR-001—070 原手机租赁会话源码 / Original Android rental source'
JAVA='dev/src/client/android/overlay/app/src/main/java/com/lma/app/'
TEST='dev/src/client/android/overlay/app/src/androidTest/java/com/lma/app/mesh/MeshRentalBoundaryCases.java'
REQ=[
('原C2C主体','本人选择共享，原buyer/seller/order/session/device/resource不可替换'),
('手机资源范围','APP_EXECUTION_SLOT及真实系统型号，不标独占显卡；CPU/Vulkan不静默切换'),
('固定LMA基座','固定0ca9445b1196ebd808b7c186ceda6ca79ffe0831，不改外部仓库/既有手机安装'),
('仅本机执行','实际LocalEngine调用和全部媒体编码都在同一手机，不借其他节点推理'),
('本人批准入口','私有配置须本人核对导入，网络任务和token不能自造批准'),
('独立签发pin','本人固定issuer/kid/public key，平台目录不替代独立信任'),
('设备控制身份','原独立Ed25519身份与私钥Keystore包装，公钥可导出但私钥不展示'),
('原清单字节','manifest_ref及精确UTF8摘要绑定，排版变化也不是同原manifest'),
('LMA准备档位','LMA_LOCAL独立图/视频profile，不能复用ComfyUI执行许可'),
('未发布档位','P11_LMA_IMAGES_NATIVE_1/P11_LMA_VIDEOS_NATIVE_1仍未有可售资格'),
('准备短期','prepare_until规范UTC，剩余不超过两分钟且到期不新准备'),
('已装组合','模型bundle/recipe/engine binary实际摘要与批准一致，不自动下载模型'),
('共享条件','充电/WiFi/屏幕/电量/温控/RAM/磁盘本人明确并持续复核'),
('通知与关闭','要求用户可见通知，停止是明确操作，不显示任务正文'),
('先持久owner','原会话/资源代数/local代数/boot先写AEAD日志再取得槽'),
('原手机门闩','固定ExecutionGate加入mesh_rental，与chat/api/job/自用共唯一执行槽'),
('清理权分离','checkCleanupOwner只核原active票据身份，不能授资源停止后的执行权'),
('原resident引用','准备park resident、持原模型selection；关闭实际子调用后释放'),
('严格JWS','EdDSA/typ/kid固定；header512/payload3072/token4096、无padding且限字段'),
('先独立元数据','设备签名取平台已保存grant元数据，不以收到token的自算摘要自证'),
('固定tuple','grant与本人批准/原双方/订单/资源代数/环境/清单/connection一致'),
('会话版本','固定原session_version，未声明恢复不能自换版本'),
('scope逐操作','INVOKE与EXPORT_SELF分别核；网络成功不自动拥有scope'),
('持久控制序','原requested序号先保存再网络，未知仍用原键原正文'),
('固定控制字节','和Go字段顺序/ASCII/LF/identity严格一致，不签JSON排版'),
('连续窗口','最长45秒且不超过原grant/硬截止，不给重试额外租期'),
('重复不续期','同控制序号/identity保留原单调钟；内容变化拒绝'),
('STOP不可复活','停止墓碑、壁钟/单调回退和期限失权不被迟到ALLOW覆盖'),
('独立截止工作者','200ms检查与2秒控制poll为源码设计，不代表实测延迟'),
('网络与执行分开','控制IO不跑在模型stdout读取线程，断线仅保留已签原窗口'),
('双持久门槛','早期单任务与租赁互查持久owner，不仅检查内存指针'),
('独立根','share-mesh-rental随机installation/Keystore别名/OS锁，不复用任务密钥'),
('日志有界','AEAD日志128KiB、历史16、严格JSON重开；节点总量超限拒绝'),
('未知提交关闭','状态验证/提交未知使owner poisoned，不再执行或释放'),
('未知根拒绝','已有锚点缺日志/丢钥/new/bak不新建或覆盖，不自动reset'),
('代数连续','旧已清owner才允许下一local代；旧清理不可碰新owner'),
('Bearer不持久','只在私有调用内存；不进URL/Intent/UI/普通日志或状态，Java安全擦除不承诺'),
('私有服务','原非导出Service和同UID Binder，不增加公网/局域网正文listener'),
('原模型参数','租内只用已冻结recipe默认和显式请求，不读取本人个性化推理设置'),
('后端锁定','executionBackend必须匹配本人批准，拒绝CPU/Vulkan输入替换'),
('只限当前图视频','STANDARD prompt-only image/video；素材引用/LLM/更多模态仍待'),
('请求有界','当前私有租内输入1—16384字节，严格解析且prompt/参数上限分别核'),
('原调用ID','invocation ID严格且原session/local代内不可替换，不生成假T1 attempt'),
('先登记再提交','RESERVED、目录和密文文件随机名先存，再创建工作区或调用prepare/generate'),
('原键同正文','HMAC以结果root key和原请求域绑定正文；换正文/换结果key冲突'),
('串行收件箱','一个active invocation、每session最多16原调用；满时明确拒绝'),
('结果最坏预留','原最大结果+32字节头/33每分段开销，现存结果总额≤64MiB，预留在执行前'),
('重复不重推理','未完成原调用不自动再submit；SUCCEEDED只核原密文和当前scope返回原receipt'),
('原生实际调用','复用LocalEngine.Context和原selection，保持input/type/parameters冻结'),
('阶段副作用检查','prepare不启动模型；生成前后独立当前权限与installed摘要重验'),
('原目录先登记','私有目录及engine-work预创建hook先持久归属，禁任意路径或全局目录diff猜归属'),
('未知路径碰撞','path_conflict持久关闭；已存在随机路径不自动采用/删除，重启也不删除'),
('原子独占写','结果CREATE_NEW、FileChannel.force、实际close成功后才RESULT_WRITTEN'),
('租内密钥域','HMAC-SHA256(result root,完整原租赁context)派生每invocation数据key，不复用T1域'),
('结果分块','64KiB AES-GCM块、随机prefix+sequence、AAD绑定context/段号/总长/FINAL'),
('文件技术合同','PNG/MP4真实解码、尺寸/帧数/时长/结果字节核原参数；无成功文件则不交付'),
('输出不入历史','不写LMA JobStore/ArtifactStore/相册/个人聊天或WebView'),
('子进程实际归属','记录每个实际Process，上一子进程未停不能开下一个；raw worker路径不回显'),
('停止独立执行','watchdog取消实际子进程，并由独立stopper执行强制停止与join'),
('取消不清回退','canceled/closing单向；子进程join不清除并发取消'),
('子清理不释父','删精确原工作区且保存原cleanup receipt后才清active，父槽/模型仍属session'),
('有界密文取回','同UID EXPORT_SELF，≤64KiB块、合法offset与原长度，无不受控外部OutputStream锁住owner'),
('原结果块索引','先原完整SHA，再局部密文block hash；只对当前root/结果绑定，不是网络E2E'),
('关闭先全取消','先禁新invoke/read、停控制/watch/poll、停子进程与join，再退役注册结果/释放原selection/槽'),
('重启严格信号','只有BOOT_COUNT前进且原tuple/physical一致；不凭进程暂时不见认定清理'),
('重启原文件清理','只删原登记目录/结果，原中断调用记失败再退役，绝不重推理'),
('未知仍保留','清理/join/路径/commit未知保持原owner，不造FREE或新付款'),
('资金分权','结果/清理receipt均无billing/acceptance权，不证双方ready/可用小时或平台资金释放'),
('正式渠道仍关闭','手机产品资格/资金/独立计量/付费续租/最终平台ACK/获准SDK未闭环不启售'),
('全量代码规则','全部56/222代码/实际接线/恢复/测试源码后集中验证；不拆轮，无虚拟化或子代理')]
ITEMS=[
('228','原手机小时准备与独立批准源码','继承AR草稿真实tuple/短准备/已装模型/实际机型；未验证'),
('229','原grant元数据与EdDSA签名控制源码','设备签名独立取原metadata、固定控制字节/原序/重复不续期，未验证'),
('230','原租赁Keystore持久owner源码','独立AEAD根/OS锁/代数/停止/未知关闭；未验证'),
('231','真实共享门闩与清理身份补丁','mesh_rental加入固定LMA补丁；执行check与清理原身份check分离，未物化/编译'),
('232','原租赁owner和服务私有接线','父槽/selection/control/watchdog/本人操作，市场资格仍false'),
('233','原重启恢复与单任务互斥源码','需BOOT_COUNT前进，精确登记路径；不自动恢复执行'),
('234','原AR准备规则测试源码','原16 Android+3 Go定义未编译运行，不冒上游验收'),
('235','AR原批准/控制机器合同与50条基线','补齐暂停时未登记AR001—050来源；源码检查点不算完成'),
('236','原session串行invocation收件箱','原body/key HMAC、先RESERVED、最多16、64MiB最坏结果预留；未运行'),
('237','原父槽内LocalEngine媒体调用','严格recipe/后端/资源，prompt-only image/video实际调用源；未运行'),
('238','租赁结果独立密钥域与落盘屏障','64KiB块/HMAC派生、CREATE_NEW/force/close、原receipt；不是网络E2E'),
('239','有界密文Range与原结果重放源码','一次完整摘要→触及块hash，EXPORT_SELF/64KiB，不新推理'),
('240','原生子进程停止与原路径冲突保留','独立stopper、取消单向、未知path_conflict不删；未运行'),
('241','实际调用后父关闭与重启清理源码','子清理不释父、原结果退役、BOOT_COUNT前进后精确失败清理'),
('242','租内请求/结果/槽边界新增测试源码','原22 Android定义中新增6项，未构建APK/执行'),
('243','AR70约束与全部56/222恢复实施说明','完整任务与未知能力保留；本次非整轮交付')]
TASKS={'DEV-01','DEV-03','DEV-06','DEV-07','DEV-17','DEV-18','DEV-20','DEV-33','DEV-35','DEV-36','DEV-37','DEV-41','DEV-42','DEV-43','DEV-44','DEV-51','DEV-53','DEV-54','DEV-56'}
REMAINING=[
 '受批准网络/SDK到手机私有调用的完整认证输入与原session dispatch；当前没有公开正文监听',
 '素材引用/图编辑/视频reference、Android LLM/音频/3D等实际profile和结果取回映射',
 'JNI网络E2E/独立端点信任/本地分段缓存和媒体随机解密；当前仅STANDARD私有路径+结果密文',
 '双方ready/手机可用区间和独立计量、付费续租附约/容量、平台独立停工/清理ACK及预算释放',
 '同启动周期进程崩溃/路径冲突/未知根/丢钥和历史归档的明确受控恢复；不自动清空',
 '全部生产/测试源码齐备后集中编译/APK/真实内核/真机/密码/性能/渠道组合验证',
 '其余完整56任务/222子项；DEV-55延后、DEV-32无真实证明关闭']
ZH='用户已明确恢复完整开发，Goal ACTIVE，同一R026全56/222保留。AR补齐原手机批准/签名控制和mesh_rental共享门闩，并新增原session持久串行inbox、prompt-only图/视频LocalEngine调用、独立租赁结果密钥域/落盘屏障、有界密文取回/原请求重放、实际子进程停止和BOOT_COUNT前进后的精确清理源码。没有虚构T1租约/attempt，也不增加租内按件收费。所有源码与测试均未编译运行；手机市场资格、billing与acceptance仍关闭。SDK/认证素材/LLM/JNI/ready/可信小时/付费续租/平台清理ACK及全部其余56/222仍待。无SQL/迁移/新媒体；本次是同一R026源码检查点，不是全产品完成。'
EN='The user explicitly resumed full-scope development: ACTIVE, in the same R026 with all 56 tasks/222 steps retained. AR registers the original phone owner approval and signed grant/control source, the actual mesh_rental shared-gate patch, and a session-owned serial invocation inbox. Prompt-only installed image/video engines run through the real LocalEngine.Context without fabricated T1 attempts. Independent rental result-key domains, exclusive force/close before journal result commits, bounded ciphertext ranges/original retries, owned process cancellation/join and boot-count-advanced exact cleanup are source-wired. No per-result rental charge, market qualification, availability, trusted usage, acceptance or fund release is implied. All source and tests remain uncompiled/unexecuted. Public/SDK authenticated dispatch/assets, LLM/JNI/E2E, readiness/hour meters/paid renewal/platform cleanup ACK and the rest of all 56/222 stay open. No SQL/migration/device/model/browser/media ran; this is not a completed development round.'

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,text):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n';p.write_bytes(text.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,v):write(name,json.dumps(v,ensure_ascii=False,indent=2)+'\n')
def prepend(name,title,body):
 old=(ROOT/name).read_text(encoding='utf-8');marker='<!-- R026-AR-CURRENT -->';end='<!-- /R026-AR-CURRENT -->'
 if marker in old:
  start=old.index(marker);stop=old.index(end,start)+len(end);old=old[:start]+old[stop:]
 first,rest=old.split('\n',1);write(name,first+'\n\n'+marker+'\n'+body+'\n'+end+'\n'+rest)

def main():
 if "### 当前AR70约束" in (ROOT/ANNEX).read_text(encoding="utf-8"):
  raise RuntimeError("AR source authoring already materialized; do not replay over later progress. Amend sources or use a new explicitly scoped incremental authoring tool.")
 refs=[ANNEX,CONTRACT,TOOL,'dev/src/client/android/integration-patches.json',TEST,'dev/src/client/protocol/rentalaccess/preparation.go','dev/src/client/protocol/rentalaccess/android_preparation_test.go']
 refs+= [JAVA+n for n in ['MeshRentalOwner.java','MeshRentalMediaRunner.java','MeshRentalRecovery.java','MeshProviderController.java','MeshMediaRequests.java','mesh/MeshRentalStore.java','mesh/MeshResultCipher.java','mesh/MeshRentalCodec.java','mesh/MeshRentalPreparation.java','mesh/MeshRentalAuthority.java','mesh/MeshRentalControlChannel.java']]
 tests=[{'id':'AR-T'+n,'name':name,'source':TEST,'status':'SOURCE_ONLY_NOT_EXECUTED'} for n,name in re.findall(r'test\(root,rows,"AR-T(\d+)",this::(\w+)\)',(ROOT/TEST).read_text(encoding='utf-8'))]
 go='dev/src/client/protocol/rentalaccess/android_preparation_test.go'
 tests += [{'id':f'AR-G{i:03}','name':n,'source':go,'status':'SOURCE_ONLY_NOT_EXECUTED'} for i,n in enumerate(re.findall(r'^func (Test\w+)\(', (ROOT/go).read_text(encoding='utf-8'),re.M),1)]
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'AR001—070','annex':ANNEX,'source_contract':CONTRACT,'source_refs':refs,'test_definition_count':len(tests),'compiled_or_executed':False,'public_listener_or_sdk_dispatch_wired':False,'prompt_only_standard_media_source_wired':True,'result_ciphertext_range_source_wired':True,'android_jni_e2e_or_lma_text_wired':False,'trusted_meter_or_market_or_funds_qualified':False,'sql_changed_or_migrated':False,'full_development_round_complete':False,'remaining':REMAINING}
 dump(CONTRACT,{'schema':'p11.android-original-rental-source/1','authority':ANNEX,'upstream_commit':'0ca9445b1196ebd808b7c186ceda6ca79ffe0831','development_phase':'CODE_FIRST','requirements':[{'id':f'AR-{i:03}','title':title,'constraint':body,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,body) in enumerate(REQ,1)],'tests':tests,'result_key_domain':'HMAC_SHA256(original_32_byte_result_root,ASCII_P11_ANDROID_RENTAL_RESULT_AESGCM_1_LF_order_LF_session_LF_resource_LF_remote_generation_LF_local_generation_LF_manifest_hash_LF_invocation_LF)','private_limits':{'request_bytes':16384,'invocations_per_session':16,'result_budget_bytes':67108864,'result_chunk_bytes':65536,'metadata_bytes':131072,'engine_workspaces_per_invocation':32},**integration})
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for v in [plan,status,stage]:v['android_original_rental_integration']=deepcopy(integration);v['latest_source_notice']=ZH;v['user_resume_snapshot']={'status':'RESUMED_AT_EXPLICIT_USER_REQUEST','source':'Current conversation request to systematically complete all development and deliver','baseline':'a82002e','scope':'same R026 / 56 tasks / 222 steps','validation_started':False}
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['android_original_rental_source_limit']=ZH
   for step in task['steps']:step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+refs))
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['android_original_rental_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+refs));task['current_validation_status']='NOT_EXECUTED'
  if task['id'] in {'DEV-41','DEV-42','DEV-43','DEV-44'}:task['remaining_detail']='AR已有批准/控制/原父槽/串行inbox/图视频实际LocalEngine及原结果/精确重启清理源码；尚未编译运行。'+ '；'.join(REMAINING)
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']='2026-12-02用户明确恢复全部开发；AR001—070 / IMP228—243；'+ZH
 for number,title,detail in ITEMS:
  item={'id':'IMP-R026-'+number,'title':title,'status':detail};stage['implemented_items']=[x for x in stage['implemented_items'] if x['id']!=item['id']]+[item]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'android_original_rental_test_definitions':tests});stage['source_files']=sorted(set(stage.get('source_files',[])+refs))
 for path,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(path,value)
 lines=['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY，未进入统一验证。** 用户已明确恢复全部开发；暂停和缺口快照保留原时点，不作为当前暂停指令。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {x['id']} | {x['title']} | {x['status']} |" for x in stage['implemented_items']]
 lines+=['',ZH,'',f'本次AR共有{len(tests)}项测试定义，仅源未运行；没有新SQL/迁移/媒体。','','实施任务状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|']
 states={t['id']:t for t in status['tasks']}
 for t in plan['tasks']:lines.append(f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 top=['# R026恢复后的全量开发台账','','目标ACTIVE，当前CF-02源码实现；不是最终交付或整轮完成。','','## 本次源码接手与实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+[f"| IMP-R026-{n} | {title} | {detail} |" for n,title,detail in ITEMS]
 top+=['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','','| 编号 | 模块 | 状态 | 未收口子项 |','|---|---|---|---|']
 for t in plan['tasks']:top.append(f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |")
 write('dev/progress/R026-恢复后的全量开发台账.md','\n'.join(top)+'\n')
 for path,body in [('dev/repository/README.zh-CN.md.in',ZH),('dev/repository/README.en.md.in',EN)]:prepend(path,'',body+'\n\n[AR源码约束 / source contract]('+ANNEX+') · [完整56任务 / full backlog](dev/progress/R026-恢复后的全量开发台账.md)')
 for path,body in [('CHANGELOG.zh-CN.md',ZH),('CHANGELOG.md',EN)]:
  old=(ROOT/path).read_text(encoding='utf-8');first,rest=old.split('\n',1);write(path,first+'\n\n- '+body+'\n'+rest)
 for path in ['dev/progress/README.md','dev/src/client/android/README.md']:
  relative='../../' if path=='dev/progress/README.md' else '../../../../'
  prepend(path,'',ZH+'\n\n[原手机会话源码约束]('+relative+ANNEX+')。旧暂停/仅准备段落均保留其原时点，以上AR现状优先；不表示已编译/实机/资金通过。')
 old=(ROOT/ANNEX).read_text(encoding='utf-8');first,rest=old.split('\n',1)
 current='\n\n> **2026-12-02用户已恢复全部开发。当前AR001—070登记已含准备/控制和私有prompt-only图视频invocation源码，全部未验证。** 下方暂停草稿保留原时点；不得用旧的“没有invocation”覆盖新增源码，也不得据新增源码宣称Android产品或全平台已完成。\n\n'+ZH+'\n\n### 当前调用与结果生命周期\n\n原同UIDController.invokeRental → 原MeshRentalOwner → 同一父ExecutionGate票据 → MeshRentalStore.RESERVED原body/key身份及随机路径 → 严格recipe/已装内核 → LocalEngine.Context.generate → 原文件技术合同 → 独立租赁结果context/HMAC数据钥与CREATE_NEW/force/close → RESULT_WRITTEN → 实际子进程与登记工作区清理 → SUCCEEDED → 当前EXPORT_SELF有界密文块读取。子调用清理不释放父会话。停止/到期先取消实际进程，join后只退役登记结果；BOOT_COUNT前进后可按原journal失败清理中断调用。未知路径碰撞和未知提交拒绝自动处理。\n\n当前限制：STANDARD、prompt-only图视频；没有素材引用/LLM/JNI网络E2E/公开SDK dispatch/可信usage/可售资格。结果密文不是网络端点盲转证明。64KiB本机密文块索引也不代表LS本地随机解密缓存或全局4MiB通过。\n\n### 当前AR70约束\n\n| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| AR-{i:03} | {title} | {body} |' for i,(title,body) in enumerate(REQ,1))+'\n\n### 未运行测试定义\n\n| 编号 | 定义 | 状态 |\n|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | 未编译/未运行 |" for t in tests)+'\n\n## 暂停时草稿与原准备说明（历史时点）\n'
 if '### 当前AR70约束' in old:raise RuntimeError('AR authoring already materialized; revise source generator before replay')
 write(ANNEX,first+current+rest)
 print(json.dumps({'operation':'source-document-authoring','requirements':len(REQ),'test_definitions_source_only':len(tests),'implemented_source_entries':len(ITEMS),'all_tasks_retained':len(plan['tasks']),'all_steps_retained':sum(len(t['steps']) for t in plan['tasks']),'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))

if __name__=='__main__':main()
