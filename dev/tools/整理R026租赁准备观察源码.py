"""RRP one-shot source/document authoring only; no product verification."""
from collections import Counter
from copy import deepcopy
import hashlib,json,re
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原租赁准备连接观察与双方就绪源码.md'
CONTRACT='docs/技术开发/contracts/rental-readiness-source-v1.json'
TOOL='dev/tools/整理R026租赁准备观察源码.py'
MIGRATION='032_rental_readiness_observations.sql'
ZH='RRP补入原租赁准备连接观察生产路径：原平台短期挑战、原设备已准备进程回应和独立观察三份固定域签名；预先批准来源固定资源/环境/物理摘要/设备公钥/TLS证书，原生llama与Comfy真实握手存活状态/原门闩/较早准备截止；显式私网或loopback TLS、无代理重定向或重试/无Bearer正文，原进程与父节点关闭取消并等待请求及监听退出。平台原挑战/完整观察不可变归档、成对PENDING证据/不同审核人明确批准拒绝/观察或来源撤销及事件原子，双方就绪重验原三签名/当前来源角色/原版本截止，旧直接APPROVED证据不授新启动权。提供方先存AEAD原键正文/批准回执再POST，未知重开不重建执行；Web审核台和Web/Taro买方就绪/停止/恢复实际挂载。新增INT177—184/DATA127—131/前向032仅源码，184规划控制/156控制HTTP/131平台表，全部测试定义未编译运行，032未迁移。观察不证明真实GPU/买方本地路径/硬件证明/可信小时或资金；独立买方配对与Android对应探测仍待。全部56任务222子项和同一R026保持ACTIVE，可信可用区间/小时接受账务/付费续租及其余生产接线仍待。'
EN='RRP adds the original rental-preparation observation production path: a bounded platform challenge, an original device reply from a successfully handshaken prepared process, and an independent observer record, each with a separate fixed-domain signature. Provisioned public sources pin resource/environment/physical identity/device key/TLS certificate; native llama.cpp and Comfy check current original owners, successful handshakes and the earlier preparation deadline. Explicit private-IP/loopback TLS uses no proxy, redirect, retry, task Bearer or task content; runtime/node shutdown cancels and joins accepted requests/listeners before identity release. Immutable original challenges and full observations, paired PENDING evidence, distinct explicit review/rejection, observation/source revocation and events commit atomically. Both-ready consumption re-verifies all three signatures/current roles/source/original version/deadline; legacy direct APPROVED rows cannot start new work. Provider reporting saves exact original body/key/approved metadata in AEAD before POST; unknown restart recovery never recreates execution. Web review and Web/Taro buyer-ready/stop/recovery pages are wired. INT177–184/DATA127–131/forward 032 are SOURCE_ONLY: 184 planned controls/156 HTTP controls/131 tables, all test definitions uncompiled/unexecuted and 032 unapplied. Observations do not prove real GPU behavior, a buyer-local route, hardware attestation, trusted hours or funds; independent buyer pairing and Android equivalents remain pending. All 56 tasks/222 steps remain ACTIVE in the same R026, including availability intervals, hourly acceptance/billing, paid renewal and other production integration.'
REQ=[
('三层签名','原平台challenge、原设备reply和独立observer记录分别固定ASCII/LF签名，完整scope/hash绑定'),
('原范围','原session/order/双方/device/resource/generation/environment/manifest/connection/actor精确绑定'),
('非执行挑战','challenge只有metadata，非Bearer/输入/放钥/推理/付费可用区间/清理或资金授权'),
('短期原挑战','最多30秒、不超原prepare/source期限，原key重放原字节不延时；session最多64'),
('观察来源','独立配置P11_RENTAL_READINESS_SOURCES_FILE最多64来源，原公开metadata不从来件建立信任根'),
('来源绑定','source固定原resource/env/physical/deviceKey/TLS leaf摘要、observer/provisioner和授权摘要/有效期'),
('主体分离','observer/provisioner/reviewer彼此不同且非原买家卖家，均当前有效OPERATOR'),
('分钥','observer签名钥不复用设备控制/平台签名pin或已有清理观察钥；设备钥原登记复核'),
('固定域','签名固定ASCII/LF及末尾LF，不以JSON排版作为签名message'),
('原字节摘要','source/challenge/reply/bundle采用明确Go JSON字段序；TS显式同序核摘要，不冒充客户端验签'),
('时间规范','2000—2100 UTC微秒或更粗，无offset/尾零/超微秒别名，数据库无损'),
('真实原准备','设备只回应成功原生READY握手、当前原准备门闩、未授INVOKE/未清理、进程存活'),
('原准备截止','设备签入actual local monotonic guard与owner批准prepare cutoff较早值，最多2分钟'),
('存活重核','签名前重新核原runtime存活与截止，不用启动过缓存状态回答当前就绪'),
('原进程组合','NativeRental/ComfyRental挂明确ServePreparationTLS及ReportReady，进程life停止即撤销监听'),
('显式监听','本人独立批准的literal private/loopback TCPListener和固定证书由调用者传入，不自动bind或下载'),
('监听TLS','TLS1.3、原证书hash/SAN/有效期核对，固定HTTP1元路径，不带任务Bearer/cookie/正文'),
('网络前pin','观察端TLS VerifyConnection在发送原challenge前核leaf hash/host/time'),
('受限目标','只允许显式canonical private/loopback IP+端口，不解析任务域名，不接任意URL/代理/重定向/降档'),
('不重探','一次探测无HTTP GetBody重传，无连接失败重试；新输出CREATE_NEW先于网络，失败残留明确保留'),
('观察期限','单原probe最多5秒，challenge有效内开始完成，response header/body有界，禁止压缩/过大响应'),
('监听背压','TLS前最多8socket、4handler、32短期原challenge缓存；重复请求原bytes但重核当前准备'),
('取消真实汇合','context取消实际Body.Close/网络中断，回收等待请求/连接/读回调退出；未知不释放原钥/门闩'),
('先待审','原observer提交，原challenge/bundle及成对CONNECTION+DEVICE或BUYER PENDING证据/事件同事务'),
('原归档','challenge immutable、每challenge一observation、每session最多32，改ID/key/body不得替换'),
('完整重验','服务重核platform/device/observer三签名、原challenge bytes、原manifest/物理摘要/同两证据'),
('分权审核','原bundle digest/version显式批准拒绝，reviewer非observer/provisioner/买家卖家'),
('审核提交分离','不能一事务submit并review，也不能一事务append多动作；记录不是自动批准'),
('观察撤销','批准或拒绝后只追加REVOKED第3版，旧记录仍保留，不能回APPROVED'),
('来源撤销','独立actor不可变撤销原source，来源退役后可按原归档撤销，当前角色重核'),
('等锁后核撤销','source SHARE/UPDATE互斥，等锁后fresh READ COMMITTED statement观察已提交撤销'),
('提交时屏障','原挑战/观察/证据对/审核/event、当前角色source和原prepare版本截止deferred闭合'),
('旧证据关闭','旧直接APPROVED readiness行保历史但不能成为新就绪起点，不自动导入'),
('双方就绪消费','DeviceReady/ConfirmReady真实消费原archive；买方确认同时重核原设备证据；只一次开始'),
('不倒记开始','最终就绪转换前重读clock_timestamp，锁等待不倒记开始；截止后不启动'),
('物理预算分离','观察view一直rental_started=false/budget_released=false；开始/计量/资金和清理分别处理'),
('提供方恢复','AEAD journal先存原观察回执/key/body再POST，未知或重开精确重传，不重建prepared owner'),
('恢复有界','最多8原ready回报、共享未来receipt容量预留，错scope/pin/内容/别的观察拒绝；父journal取消join'),
('双端实际入口','Web独立观察审核/撤销及Web+Taro本人ready/stop页实际挂载，安全原键journal和账户epoch'),
('范围如实','literal endpoint观察不证明buyer-local route，独立买方信任配对/Android对应端/可信时段仍待'),
('测试只源码','协议/属性/TLS/CLI/node/host配置/HTTP/SQL并发/前端恢复定义均NOT_RUN，无实机媒体结论'),
('原冻结范围','001—031和端侧DDL/upstream保原字节；032双份只源码未迁移，后续只新增'),
('完整待办','同一R026全56/222继续ACTIVE，CF02后统一验证，DEV55延后/DEV32无真实证明OFF')]
ITEMS=[('292','原准备挑战及设备回应固定域签名','完整原scope/source/证书/版本和实际准备截止签名，非执行或计量授权；未验证'),('293','独立准备观察来源与三签名归档协议','固定原resource/env/physical/deviceKey/TLS，source/key分权；未验证'),('294','固定TLS真实原连接探测与元数据监听','private/loopback pin-before-body、禁proxy/redirect/retry，原进程活性和有界缓存；未验证'),('295','原进程与父节点取消等待实际汇合','TLSsocket/handler/读回调原life和owner关闭，原钥门闩保留至join；未验证'),('296','平台原挑战及成对PENDING观察事务','immutable challenge/bundle/两证据/event同事务，容量/时间/原版本限制；未验证'),('297','独立准备审核与不可变观察来源撤销','不同观察配置审核主体、fresh source-lock撤销重验、批准拒绝撤销；未验证'),('298','双方就绪消费三签名原归档','旧direct APPROVED不授新启动，当前两方来源/版本/准备截止和最终时间重核；未验证'),('299','提供方ready回报AEAD原键恢复与命令','独立pin/本机进程核验后保存原body/key/receipt，重开未知只原控制重传；未验证'),('300','Web观察审核与Web小程序原买方就绪','真实挂载原观察查询/审核/ready/stop/账户epoch与原请求恢复；未验证'),('301','准备链签名网络事务及恢复测试源码','协议属性/TLS/取消join/CLI/host/HTTP/SQL锁等待/TS原键恢复及旧夹具升级；未执行'),('302','032双份迁移权威契约和完整台账','INT177—184/DATA127—131，032未迁移；全56/222继续开放')]
REMAINING=['可信可用区间独立生产/小时累计计量、原接受资格/预算账务结算及付费续租资金/附约应用/退款对账',
'独立买方本地信任配对和实际原路由探测、受控跨设备relay；当前private/loopback observer连接不代替买方路径',
'Android LMA对应三签名准备探测/就绪回报和真机退出恢复；本批native生产支持llama.cpp与Comfy，不宣称Android或LM Studio就绪已交付',
'观察来源/批准者/审核者实际资格及人工操作、真实物理GPU/手机/密码/性能/渠道验收；合成三签名不能作此依据',
'公开媒体SDK/流式与工具转换、Android LLM音频3D/JNI E2E/分段缓存及controlled旧boot/缺钥/路径/TLS恢复',
'低权限完整实际可替换运行包、跨平台LM Studio/原配方、全局内存磁盘背压及其他全56/222生产接线/测试源码',
'CF02全量代码齐备后统一构建测试集中修复、真实适用组合验收/媒体和最终完整源码包']
TEST_FILES=['dev/src/client/protocol/rentalaccess/readiness_test.go','dev/src/client/protocol/rentalready/probe_test.go','dev/src/client/protocol/rentalready/view_test.go','dev/src/client/node/rental_readiness_test.go','dev/src/client/node/rental_ready_report_test.go','dev/src/client/cmd/p11-node/rental_readiness_test.go','dev/src/tests/integration/rental_readiness_test.go','dev/src/api/tests/rental_readiness_http_test.go','dev/src/api/cmd/p11-api/rental_test.go','dev/src/frontend/packages/core/tests/rental-readiness.test.ts']
SOURCES=[ANNEX,CONTRACT,TOOL,'dev/planning/编号登记-v1.0.json','scripts/白皮书契约数据.py','scripts/技术开发数据.py','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v32.json','dev/src/client/protocol/rentalaccess/readiness.go','dev/src/client/protocol/rentalready/record.go','dev/src/client/protocol/rentalready/probe.go','dev/src/client/protocol/rentalready/view.go','dev/src/client/protocol/rentalready/device.go','dev/src/client/protocol/devicecontrol/rental_readiness.go','dev/src/client/node/rental_readiness.go','dev/src/client/node/rental_readiness_owned.go','dev/src/client/node/rental_ready_report.go','dev/src/client/node/rental_journal.go','dev/src/client/node/rental_native.go','dev/src/client/node/store.go','dev/src/client/adapters/llamaworker/adapter.go','dev/src/client/adapters/llamaworker/rental.go','dev/src/client/adapters/comfyworker/process.go','dev/src/client/adapters/comfyworker/rental_media.go','dev/src/client/cmd/p11-node/rental_readiness.go','dev/src/client/cmd/p11-node/main.go','dev/src/internal/rental/ready_source.go','dev/src/internal/rental/ready_observation.go','dev/src/internal/rental/ready_queries.go','dev/src/internal/rental/service.go','dev/src/internal/rental/readiness.go','dev/src/internal/rental/store.go','dev/src/internal/identity/sessions.go','dev/src/api/cmd/p11-api/rental.go','dev/src/api/internal/http/rental_readiness.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/frontend/packages/core/src/rental-readiness.ts','dev/src/frontend/packages/core/src/index.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/web/src/rental-readiness.tsx','dev/src/web/src/main.tsx','dev/src/miniapp/src/components/rental-readiness.tsx','dev/src/miniapp/src/pages/order/index.tsx','dev/src/miniapp/src/pages/share/index.tsx','dev/src/tests/integration/rental_test.go']+TEST_FILES
AFFECTED={'DEV-01','DEV-02','DEV-04','DEV-17','DEV-18','DEV-20','DEV-22','DEV-24','DEV-27','DEV-33','DEV-34','DEV-35','DEV-36','DEV-40','DEV-41','DEV-42','DEV-43','DEV-44','DEV-53','DEV-54','DEV-56'}
NL=chr(10)
def read(n):return (ROOT/n).read_text(encoding='utf-8')
def load(n):return json.loads(read(n))
def write(n,v):
 p=ROOT/n;p.parent.mkdir(parents=True,exist_ok=True);crlf=chr(13)+NL;ending=crlf if p.exists() and crlf.encode() in p.read_bytes() else NL;p.write_bytes(v.replace(crlf,NL).replace(NL,ending).encode('utf-8'))
def dump(n,v):write(n,json.dumps(v,ensure_ascii=False,indent=2)+NL)
def top(n,v):first,rest=read(n).split(NL,1);write(n,first+NL+NL+'<!-- R026-RRP-CURRENT -->'+NL+v+NL+'<!-- /R026-RRP-CURRENT -->'+NL+rest)
def main():
 if (ROOT/CONTRACT).exists():raise RuntimeError('RRP already materialized; do not replay previous source progress authors')
 source='docs/技术开发/database/migrations/'+MIGRATION;target='dev/src/internal/persistence/migrations/'+MIGRATION;manifest='dev/src/internal/persistence/migrations/source-v32.json'
 if (ROOT/target).exists() or (ROOT/manifest).exists():raise RuntimeError('032 already registered: inspect source before changing original bytes')
 raw=(ROOT/source).read_bytes();(ROOT/target).write_bytes(raw);digest=hashlib.sha256(raw).hexdigest()
 dump(manifest,{'source':source,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'032 original triple-signed preparation observations, paired pending evidence, distinct review/revocation/current source and atomic both-ready transition; not hardware attestation, billable intervals or funds; SOURCE_ONLY and unapplied'})
 tests=[]
 for f in TEST_FILES:
  names=re.findall(r'^func (Test\w+|Fuzz\w+)\(',read(f),re.M) if f.endswith('.go') else re.findall(r"^test\('([^']+)'",read(f),re.M)
  if f.endswith('p11-api/rental_test.go'):names=[n for n in names if n=='TestRentalReadinessConfigurationRequiresIndependentBoundedPublicSources']
  for name in names:tests.append({'id':f'RRP-T{len(tests)+1:03}','name':name,'source':f,'status':'SOURCE_ONLY_NOT_EXECUTED'})
 dump(CONTRACT,{'schema':'p11.rental-preparation-observation-source/1','authority':ANNEX,'phase':'CODE_FIRST','requirements':[{'id':f'RRP-{i:03}','title':t,'constraint':b,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(t,b) in enumerate(REQ,1)],'tests':tests,'controls':[f'INT-{i}' for i in range(177,185)],'tables':[f'DATA-{i}' for i in range(127,132)],'remaining':REMAINING,'validation':'NOT_RUN'})
 integration={'status':'SOURCE_ONLY_UNVERIFIED','annex':ANNEX,'source_contract':CONTRACT,'source_refs':SOURCES,'test_definition_count':len(tests),'compiled_or_executed':False,'native_preparation_probe_source_wired':True,'android_equivalent_wired':False,'independent_buyer_local_route_accepted':False,'real_preparation_observation_accepted':False,'billable_interval_or_funds_qualified':False,'migration':MIGRATION,'migration_applied':False,'full_round_complete':False,'remaining':REMAINING}
 plan=load('dev/progress/code-first-plan.json');status=load('dev/progress/implementation-status.json');stage=load('dev/progress/R026-code-stage.json')
 for value in [plan,status,stage]:value['rental_preparation_observation_integration']=deepcopy(integration);value['latest_source_notice']=ZH
 for task in plan['tasks']:
  if task['id'] in AFFECTED:task['preparation_observation_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES))
 for task in status['tasks']:
  if task['id'] in AFFECTED:task['preparation_observation_source_limit']=ZH;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+SOURCES));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['current_activity']='CODE_FIRST_FULL_SCOPE_RESUMED';status['activity_source']=f'RRP001—{len(REQ):03} / IMP292—302；'+ZH
 stage['implemented_items'] += [{'id':'IMP-R026-'+n,'title':t,'status':b} for n,t,b in ITEMS];stage['tasks']=deepcopy(status['tasks']);stage['source_files']=sorted(set(stage.get('source_files',[])+SOURCES));stage['rental_preparation_observation_test_definitions']=tests;stage['complete']=False;stage['validation_started_after_user_policy']=False
 for n,v in [('dev/progress/code-first-plan.json',plan),('dev/progress/implementation-status.json',status),('dev/progress/R026-code-stage.json',stage)]:dump(n,v)
 states={t['id']:t for t in status['tasks']};backlog=['| 编号 | 全部任务 | 当前状态 | 未收口子项 |','|---|---|---|---|']+[f"| {t['id']} | {t['title']} | {states[t['id']]['implementation_status']} | {'、'.join(states[t['id']]['remaining_step_ids'])} |" for t in plan['tasks']]
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items']]
 write('dev/progress/R026-全量代码阶段进展.md',NL.join(['# R026 全量代码阶段进展','','**ACTIVE / 同一R026 / SOURCE_ONLY；CF02全量生产接线与测试源码齐备后集中验证。**','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+rows+['',ZH,'',f'本批{len(tests)}项测试定义未编译运行，032未迁移，无真实GPU/手机观察或渠道资金资格、新媒体。','实施状态：'+'；'.join(f'{k} {n}' for k,n in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项仍未验收。','']+backlog)+NL)
 rows=[f"| {v['id']} | {v['title']} | {v['status']} |" for v in stage['implemented_items'] if int(v['id'].split('-')[-1])>=228]
 write('dev/progress/R026-恢复后的全量开发台账.md',NL.join(['# R026恢复后的全量开发台账','','目标ACTIVE；同一R026 CF02，尚未统一验证或最终交付。','','## 恢复后的源码实现','','| 编号 | 内容 | 状态 |','|---|---|---|']+rows+['','## 本阶段仍待完整接线','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','## 全部56项原任务仍保留','']+backlog)+NL)
 notes=['# 原租赁准备连接观察与双方就绪源码','',f'**RRP001—{len(REQ):03} / SOURCE_ONLY / NOT_EXECUTED / 同一R026。**',ZH,'','## 事实和授权边界','','原平台挑战 → 原已准备进程固定证书TLS回应 → 独立观察签名 → 当前原观察者提交 → 成对PENDING证据/原bundle/event → 不同审核者明确核对 → 提供方原device-ready → 买方独立记录和本人ready → 同原资源开始时点。观察/审核本身不计费，ACTIVE开始时点仍不是可信可用小时；独立可用区间核验、计量接受、预算账务/资金另行完成。','','本profile支持显式loopback/私网literal IP的原入口，仅观察这个独立来源到原入口的连接。它不证明原买方本地到提供方的真实路由，也不提供买方信任配对、网络relay、GPU硬件证明或严格残留不可恢复保证；这些能力仍在完整待办内。Android对应三签名探测/回报仍待，本批不改变原Android清理/媒体能力的验收状态。','','准备listener由可信本机调用者显式提供原私网/loopback TCPListener和固定单证书；NativeRental.ServePreparationTLS / ComfyRental.ServePreparationTLS在原runtime之上组合，节点和runtime关闭取消并join。当前原生生产支持llama.cpp与Comfy；协议enum含其他引擎不等于其实际接线/资格。新手动原节点命令不自动启动listener或模型。','','## 独立来源与原始记录','','P11_RENTAL_READINESS_SOURCES_FILE使用P11_RENTAL_READINESS_SOURCES_1/sources，最多64。每来源Source固定public observer key、原device control public key、physical/env/resource/leaf cert摘要、独立provisioner和当前有效时间。不从外部记录中的public key自动纳入信任，不生成钥、不替代真实资格/批准流程。来源退役/撤销不删除原归档，只阻止新批准/就绪。','','固定ASCII/LF签名域分别为P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1、P11_RENTAL_PREPARED_REPLY_ED25519_1、P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1。source/challenge/reply/bundle hash为Go明确定序JSON原字节；浏览器只核数据范围/hash，服务端和原生端重验独立pins与三签名。canonical UTC时间为微秒或更粗。','','## 显式使用与恢复','','独立观察者通过createRentalReadinessChallenge保存原actor/session版本/source，挑战最多30秒且不超原prepare cutoff。原observer运行：p11-node probe-rental-preparation -source <absolute-public-source> -signer <absolute-original-observer-key> -pins <absolute-platform-pins> -challenge <absolute-original-challenge> -endpoint https://<approved-literal-IP>:<port> -output <new-original-observation> -observation-id <retained-original-ID> -confirm-endpoint。一次固定TLS探测无proxy/redirect/retry，先CREATE_NEW再联网；失败残留文件保留，不覆盖、不自动重探。输出只安全摘要，不含任务或私钥。','','观察记录在Web独立审核台提交待审；不同当前OPERATOR核对原scope/截止/cert/source/三签名后明确批准或拒绝。平台成对evidence、原action与event同事务，submit和review不能同事务。原source SHARE/UPDATE互斥，等锁后fresh语句核撤销。查询最多20条/131072记录字节、session最多64challenge和32observation。','','原提供方对已准备NativeRental/ComfyRental.ReportReady明确传入原observation；首次回报重新核当前本机进程/原门闩/批准及独立pins，再把原approved view/body/key写AEAD journal后发送。未知状态用Store.ReportRentalReady或p11-node rental-ready-report -state <absolute-original-node-root> -pins <absolute-original-platform-pins>，stdin只有session_id/observation_id；只能原body/key恢复，不重开native process、不重建执行权。最多8原回报，预留其最终receipt和未决cleanup receipt容量，实际I/O未知保守关闭。','','买方通过Web/Taro本人原session页面查询已审核的本人连接记录，明确核原卖家/设备/环境/预算后调用ready；服务重核两方原观察及当前source/role/cutoff，最终clock_timestamp不会把锁等待倒记开始。停止请求仍保留物理owner/预算，真实清理/退款另行核验。','','## 前向迁移与合同','','032新增DATA127来源、DATA128来源撤销、DATA129挑战、DATA130观察、DATA131审核动作；001—031/端侧DDL和第三方源保原字节。032双份SHA登记，未迁移。旧直接APPROVED readiness证据不转正、不删除，不授新启动权。SQL做结构/关系/事务闭合，不代替三签名密码核验。','','INT177—184提供八控制HTTP：challenge/submit/get/list/review/revoke observation/list/revoke source；同原Rentals服务，不另起平台truth。全部原身份/设备签名/CSRF/幂等门槛继续有效。','','## 源码约束','','| 编号 | 项目 | 约束 |','|---|---|---|']+[f'| RRP-{i:03} | {t} | {b} |' for i,(t,b) in enumerate(REQ,1)]+['','## 未执行测试定义','','| 编号 | 定义 | 状态 |','|---|---|---|']+[f"| {t['id']} | {t['name']} | 未编译/未运行 |" for t in tests]+['','## 完整剩余范围','']+[f'{i}. {v}' for i,v in enumerate(REMAINING,1)]+['','[全部56任务222子项台账](../../dev/progress/R026-恢复后的全量开发台账.md)。DEV55延后，DEV32无真实证明OFF；无本地虚拟化、模拟器或子代理。历史媒体不证明本批界面，新截图/录屏按CF02统一验证阶段补。']
 write(ANNEX,NL.join(notes)+NL)
 for n,b in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH)]:top(n,b+NL+NL+'[RRP source / 准备链源码]('+ANNEX+') · [Full 56-task backlog / 全量待办](dev/progress/R026-恢复后的全量开发台账.md)')
 for n,b in [('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:first,rest=read(n).split(NL,1);write(n,first+NL+NL+'- '+b+NL+rest)
 top('dev/progress/README.md',ZH+NL+NL+'[RRP source](../../'+ANNEX+')')
 notice=ZH+NL+NL+'本次唯一作者为dev/tools/整理R026租赁准备观察源码.py，只生成一次，禁止重跑旧RCI/ACR/RLC等覆盖新元数据。032源码保存后也冻结，只加033+；原001—031/端侧DDL/upstream保原字节。CF02同一R026全部56/222生产接线/测试源码齐备前不编译/测试/核验/迁移/运行DB、密码模型设备浏览器。无本地虚拟化或子代理。'
 for n in ['AGENTS.md','dev/AGENTS.md']:write(n,read(n)+NL+NL+'## R026 RRP原准备连接观察与双方就绪（仍未验证）'+NL+NL+notice+NL)
 print(json.dumps({'operation':'source_document_authoring_only','source_entries':len(ITEMS),'requirements':len(REQ),'test_definitions_not_run':len(tests),'tasks_retained':len(plan['tasks']),'steps_retained':sum(len(t['steps']) for t in plan['tasks']),'migration_source_sha256':digest,'product_validation':'NOT_RUN','goal':'ACTIVE'},ensure_ascii=False))
if __name__=='__main__':main()
