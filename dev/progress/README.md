# 开发实施进度

RGF｜租赁采样空档已接入独立故障补证、分权审核和双链账单。空档不能增加收费时长；完全未知不显示金额，也不释放预算。已核实的全程故障仍须原买方确认。新增 INT-202—208、DATA-142—144；036 仅源码，未迁移、未编译、未执行测试，暂无真实设备、独立计量或支付资格结论。

[RGF / 故障补证](../../docs/技术开发/附录-租赁采样空档独立故障补证源码.md) · [R026 / 56 tasks](../../dev/progress/R026-恢复后的全量开发台账.md)

<!-- R026-RCM-CURRENT -->
RCM接通原会话完整历史累计计量与明确买方接受源码：原资金分配/验付回执和不可变条款、原准备三签名/设备候选连续sequence/hash/capture及grant签发快照逐批32行联核；宿主配置和当前独立计量资格双重快照，逐候选计算记录有界32条流水写入，同一事务保存全部item/context/资金原字节、摘要链及声明事件。AVAILABLE纳秒全会话累计后只floor一次毫秒、原有理小时价只ceil一次，UNKNOWN与未报告空档不补零、不推断最终退款；未启动且已停止为明确已知零。最新完整已停止且未知/未报告均零的声明才能由当前原BUYER接受，接受前重算原history hash；唯一决定/最终meter/成交资格/预算消耗或已知零释放/平衡非托管镜像账/事件原子，物理owner和渠道资金仍分开。已接受小时费用接入原卖家财务及原未消费余额退款资格读取，拒绝保持预算。5实际HTTP包含原INT045及新增INT198—201；DATA138—141，201规划/175控制HTTP/141平台表。Web账户与Taro订单页挂载完整摘要链逐页核对、原键正文恢复与owner/epoch隔离。035仅双份源码未迁移，全部测试定义未编译执行，无新截图录屏或真实GPU/手机/计量/渠道资金资格。同一R026全56任务222子项保持开放。下一步独立首尾/中断空档补证与故障归责；付费续租/独立计量实际生产/Android/完整运行包及其余跨模块接线仍待，未知预算不擅释。

[RCM source](../../docs/技术开发/附录-完整历史小时计量与买方接受源码.md)
<!-- /R026-RCM-CURRENT -->

<!-- R026-RIV-CURRENT -->
RIV补入独立时段核验生产接线：预先配置分用途计量公钥/原设备/资源环境物理摘要，独立来源申请及后续不同METER_REVIEWER资格批准，必须在原候选时段开始前获批；候选固定原scope/hash与独立所有权/端点原记录签名绑定，1—5个交替可用/故障/未知分段完整覆盖原候选。PENDING原字节与事件同事务，原指定审核人批准拒绝、不可变撤销及最多4份显式更正保留全部历史；设备候选仍CLAIMED。来源撤销/过期/角色设备变化不计当前时长；有界20行/131072字节分页，返回前同一DB快照/时间复核所有来源，纳秒不分页面取整，不补未上报空档。11项HTTP同原租赁宿主、离线sign-rental-interval显式原记录确认/独立pin/CREATE_NEW、共享TS原键正文恢复和Web工作台实际挂载。INT187—197/DATA133—137；197规划控制/170控制HTTP/137平台表，034双份只源码未迁移。测试定义均未编译运行，无新截图录屏；签名只认证外部计量记录，独立观测器/资格材料和真实物理事实未获验证，不产生最终账单、接受、收费、预算或物理释放。整会话累计账单/接受账务/付费续租、Android/独立买方路径/完整运行包及其余56任务222子项仍待，同一R026目标ACTIVE。

[RIV source](../../docs/技术开发/附录-独立时段核验与来源分权源码.md)
<!-- /R026-RIV-CURRENT -->

<!-- R026-RAC-CURRENT -->
RAC补入原租赁设备采样时段候选的生产接线：原native llama.cpp/Comfy进程、实际RENTAL门闩/本机代数、原签名ALLOW及未到截止的本机状态采样；200ms采样、最大1秒相邻缺口和10秒报告，原控制变更/失权/采样失败截到最后有效采样，墙钟与单调时钟异常锁住本capture，不补未知空档。固定ASCII/LF设备签名绑定完整原范围、准备批准/物理摘要/控制回执、capture/连续sequence/原报告hash链；候选先保存AEAD原键正文再上传，网络失败只停止并汇合采集，不改独立租赁监督或真实清理证明，原报告以原键正文显式恢复。父节点在I/O前登记采集与恢复owner，取消后实际join才释放原钥/根锁；本机journal有界，确认后只前移原锚，不重建运行时。平台原设备当前身份/原准备三签名归档/历史grant与ALLOW/停止撤权边界重核，CLAIMED行/不可变报告/event同事务；本人或独立角色有界查询，后续停止不删除历史回执。INT071接入，INT185—186和DATA132显式追加；186规划控制/159控制HTTP/132平台表，033双份只源码未迁移。全部测试定义未编译运行，没有新设备/计量/资金/页面媒体资格。设备候选不是独立计量、持续可用证明、可信小时、签收、费用、预算或物理释放；独立计量生产核验/小时账务/付费续租/Android及其他完整56任务222子项继续待，同一R026目标ACTIVE。

[RAC source](../../docs/技术开发/附录-原租赁采样时段候选与原报告恢复源码.md)
<!-- /R026-RAC-CURRENT -->

<!-- R026-RRP-CURRENT -->
RRP补入原租赁准备连接观察生产路径：原平台短期挑战、原设备已准备进程回应和独立观察三份固定域签名；预先批准来源固定资源/环境/物理摘要/设备公钥/TLS证书，原生llama与Comfy真实握手存活状态/原门闩/较早准备截止；显式私网或loopback TLS、无代理重定向或重试/无Bearer正文，原进程与父节点关闭取消并等待请求及监听退出。平台原挑战/完整观察不可变归档、成对PENDING证据/不同审核人明确批准拒绝/观察或来源撤销及事件原子，双方就绪重验原三签名/当前来源角色/原版本截止，旧直接APPROVED证据不授新启动权。提供方先存AEAD原键正文/批准回执再POST，未知重开不重建执行；Web审核台和Web/Taro买方就绪/停止/恢复实际挂载。新增INT177—184/DATA127—131/前向032仅源码，184规划控制/156控制HTTP/131平台表，全部测试定义未编译运行，032未迁移。观察不证明真实GPU/买方本地路径/硬件证明/可信小时或资金；独立买方配对与Android对应探测仍待。全部56任务222子项和同一R026保持ACTIVE，可信可用区间/小时接受账务/付费续租及其余生产接线仍待。

[RRP source](../../docs/技术开发/附录-原租赁准备连接观察与双方就绪源码.md)
<!-- /R026-RRP-CURRENT -->

<!-- R026-RCI-CURRENT -->
RCI补入明确的独立人工物理检查路径：预先批准的原资源/环境公钥来源、固定ASCII/LF签名工件及两类有序检查/内容无关见证、原报告scope/hash完整绑定、待审证据/原字节归档/事件同事务、不同观察者/配置批准者/审核人、明确批准拒绝及不可变撤销。来源撤销/退役/角色变化/过期继续阻止新物理确认；同一原键重放核当前身份和签名归档，来源锁等待后另语句核撤销。新增离线inspect-cleanup-sign明确人工确认、有界文件/CREATE_NEW，七HTTP同原租赁Service、Web审核台与原请求恢复；清理确认只消费原有效签名检查，不接受旧直接APPROVED行。031仅前向源码未迁移，INT170—176/DATA123—126；176规划控制/148控制HTTP/126平台表，schema数以权威生成摘要为准。所有测试源码未编译运行；人工记录签名不等于硬件证明或实际GPU观察，无真实见证/真机/渠道/资金/用量资格。全56任务222子项保持ACTIVE，双方ready/可信小时/付费续租/预算账务及全部其余生产接线仍待。

[RCI source](../../docs/技术开发/附录-独立人工清理检查与分权审核源码.md)
<!-- /R026-RCI-CURRENT -->

<!-- R026-ACR-CURRENT -->
ACR在Android实际正常关闭/重启清理完成点接入原设备ASCII/LF业务签名、与Go同序JSON、原控制地址/公钥/完整scope随加密会话历史保留、发送前持久原body/key、UNKNOWN原号恢复、拒绝后明确新版本报告。报送有独立35秒单调期限、一次原网络owner/取消及真实join，服务关闭先取消再排空后关日志/身份；原会话不可重新占位，旧回执不借下一owner，回执容量预留与确定性拒绝回滚、非秘密状态投影/明确恢复选择和16项测试源码已写。平台仍169规划控制/230schema/122表/141控制HTTP，无新SQL；001—030及原端侧DDL/第三方不改。全部未编译运行/未迁移/未真机验收；设备自报不是独立物理证据或资金资格，独立证据生产/审核台、双方ready/可信小时/付费续租/预算账务及全部56任务222子项仍开放。

[ACR source](../../docs/技术开发/附录-Android原清理签名回执与恢复源码.md)
<!-- /R026-ACR-CURRENT -->

<!-- R026-RLC-CURRENT -->
RLC新增原设备固定ASCII/LF清理签名、完整原会话scope与独立控制上下文、不可变报告/决定及同事务history/outbox/撤权、当前独立OPERATOR停工和残留证据核验、原物理代数CAS释放；拒绝保留隔离，预算不释放。原生端仅凭本机CLEANED历史准备报告，原加密journal网络前保存签名正文和幂等键、UNKNOWN重传原请求、拒绝后显式新报告、父关闭取消并实际join。030仅前向源码、未迁移；新增INT167—169/DATA121—122，169规划控制/230 schema/122平台表/141控制HTTP。所有测试定义未编译运行，完整56任务222子项仍开放；Android报告、独立证据生产/审核台、双方ready/可信小时/付费续租/资金结算及其余完整接线继续待。

[RLC source](../../docs/技术开发/附录-原租赁清理签名与独立物理确认源码.md)
<!-- /R026-RLC-CURRENT -->

<!-- R026-ARI-CURRENT -->
ARI在原手机STANDARD租赁父槽内新增认证素材输入：精确请求字节/有序素材集合/原结果root的HMAC身份、INPUT_PENDING先于目录创建、最多4素材/总32MiB/16KiB块、原journal钥分域AEAD暂存、先force/close再提交水位和同原块比对重放。完整摘要与原key校验后持久领取一次RESERVED执行权，实际LocalEngine.Context.input按role读取、技术格式/recipe合同复核，取消/关闭/BOOT_COUNT恢复清理原素材路径。原pin TLS三操作/客户端及12项测试源码已写，全部未编译运行。不是公开标准SDK/跨设备relay/网络E2E、买方缓存或计费资格；全部56/222、LLM/JNI/ready/可信小时/续租/平台清理ACK及其余接线保持开放，无SQL/迁移/模型/真机/浏览器或新媒体验收。

[ARI源码合同](../../docs/技术开发/附录-Android原租赁素材分块与完整输入源码.md)。旧AGI/AR无素材段落仅是历史时点，当前增量优先，不授验收资格。
<!-- /R026-ARI-CURRENT -->

<!-- R026-AGI-CURRENT -->
AGI新增原手机STANDARD会话的本人可选回环TLS入口：独立AndroidKeyStore EC证书/原根锁/先CREATING后READY，批准固定端口与证书SHA-256，TLS握手核pin后才发送原Bearer及结果钥。原grant逐scope核验、异步RESERVED先于应答、原请求重放不重推理、持久取消/查询/密文块取回、子reaper和监听实际join后才允许父槽清理，原生客户端总截止与关闭等待、完整AES-GCM结果接收/最终摘要/force/close/末状态及失败暂存清理已有源码。新增18项测试定义全未编译运行。入口仅本机、非公开SDK兼容或网络E2E；无可售/可信小时/资金/签收资格。素材/LLM/JNI/ready/续租/平台清理ACK及全部56/222仍开放，无SQL/迁移/真机/模型/浏览器或新媒体验收。

[AGI原会话认证入口源码](../../docs/技术开发/附录-Android原会话认证入口与本机接收源码.md)。下方AR和暂停记录保留原时点；当前AGI为最新增量，不能据源码自授资格。
<!-- /R026-AGI-CURRENT -->

<!-- R026-AR-CURRENT -->
用户已明确恢复完整开发，Goal ACTIVE，同一R026全56/222保留。AR补齐原手机批准/签名控制和mesh_rental共享门闩，并新增原session持久串行inbox、prompt-only图/视频LocalEngine调用、独立租赁结果密钥域/落盘屏障、有界密文取回/原请求重放、实际子进程停止和BOOT_COUNT前进后的精确清理源码。没有虚构T1租约/attempt，也不增加租内按件收费。所有源码与测试均未编译运行；手机市场资格、billing与acceptance仍关闭。SDK/认证素材/LLM/JNI/ready/可信小时/付费续租/平台清理ACK及全部其余56/222仍待。无SQL/迁移/新媒体；本次是同一R026源码检查点，不是全产品完成。

[原手机会话源码约束](../../docs/技术开发/附录-Android原租赁准备与签名控制源码.md)。旧暂停/仅准备段落均保留其原时点，以上AR现状优先；不表示已编译/实机/资金通过。
<!-- /R026-AR-CURRENT -->

> 2026-12-02 当前覆盖说明：产品已按用户要求暂停；下方旧ACTIVE与早期统计保留历史，不代表恢复。完整现状见[暂停快照](../../20261202进度说明文档.md)。本次仅整理[56/222未完成总表与50组缺口](未完成内容与代码缺口总表-2026-12-02.md)、[Excel待办](未完成内容与代码缺口总表-2026-12-02.xlsx)和[JSON](未完成内容与代码缺口总表-2026-12-02.json)；没有生产代码、测试或运行验收。

目标：按全部开发细则交付成体系源码。当前源码目标 ACTIVE，源码实施进展与需求/设计工作分别记录。

当前为[R026全量代码阶段](R026-全量代码阶段进展.md)，SOURCE_ONLY / 未验证；14项实现登记及全部56任务/222子项保持开放。新增小时租赁原订单事务、前向014、7项HTTP和一次授权响应源码，共28项租赁测试定义未运行。先完成全部生产代码/真实依赖接线/测试源码，再统一编译、测试和调试。下述R025仅为历史验证身份。

R025接通独立批准的原生Host会话、原物理GPU与持久任务、加密结果仓和三协议交付；密文资产摘要保持原义，解密正文另以仅驻内存的原租约/清单/字节凭据校验。宿主拥有worker和结果读取句柄并在关闭时排空、撤权及等待退出，未知原owner不释放。当前限PLAINTEXT/STANDARD；生产资金/usage/ACK/SDK、崩溃恢复、完整LM Studio/ComfyUI/LMA、E2E/LP/性能与80/96完整验收仍待，全56任务222子项保持开放。 [本轮完整证据](../tests/evidence/R025-验证报告.md)。

| 轮次 | 内容与完整待办 | 验证状态 |
| --- | --- | --- |
| R001 | [原生后端基础、数据库与授权核心](R001-本轮实现与完整待办.md) | PASSED_FOR_FOUNDATION_ONLY |
| R003 | [NB价格合同、市场资格与报价建单应用服务](R003-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R004 | [身份授权适配、一次性会话与13操作原生HTTP子集](R004-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R005 | [卖家申请、同意与未来挂牌版本及23操作控制子集](R005-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R006 | [NB双端交易控制页面、原生授权证明与原请求恢复](R006-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R007 | [提供方配对登记、设备签名与共享控制，保留执行与资源安全边界](R007-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R008 | [原生提供方控制代理、系统钥适配与本地原命令恢复，保留完整执行边界](R008-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R009 | [双端提供方设备管理、一次性配对及原POST/PATCH控制恢复](R009-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R010 | [原生签名租约、SQLite执行元数据收件箱与共资源门闩](R010-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R011 | [原生执行监督、原后端恢复与双端恢复加载修复](R011-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_SERVICES_ONLY |
| R012 | [固定路由原生文本转发、独立流终态与有界I/O](R012-本轮实现与完整待办.md) | VERIFIED_CHANGED_RELAY_WITH_UNCHANGED_BASELINE_FULL_RERUN_FAILED |
| R013 | [原生元数据事务与执行截止修正](R013-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R014 | [订单预算预留与资格化消耗](R014-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R015 | [已确认原订单路由与标准SDK绑定](R015-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R016 | [原调用准备、次数与订单预算原子接线](R016-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R017 | [实际原生输入加密与首租约原子准入](R017-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R018 | [原设备签名领取与原租约交付](R018-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R019 | [原清单与输入受限交付](R019-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R020 | [持久原生执行宿主与内容适配接线](R020-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R021 | [原生LLM可替换worker与受限管道](R021-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R022 | [原生文本结果加密保管与三协议交付](R022-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R023 | [真实原生LLM包校验、本机检查与CUDA验证](R023-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R024 | [物理显卡探测、启动绑定与同卡别名防绕过](R024-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| R025 | [原生宿主、输入驻留校验与实际模型结果接线](R025-本轮实现与完整待办.md) | PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |

任务现状：CONDITIONAL=1；DEFERRED=1；IN_PROGRESS=31；NOT_STARTED=23。

[人工维护的机器进度](implementation-status.json)；[完整开发规范](../开发细则总表.md)。

R026现登记10项源码进展，含小时租赁领域规则、成熟JWS/控制活性和完整确认历史计量；[本轮进展](R026-全量代码阶段进展.md)列出完整56项，[全量代码清单](../全量代码优先实施清单.md)列出222子项。18项租赁测试和8项Android测试只有源码；平台实际会话/资金/Android与物理owner仍待接通，代码阶段未完成，测试阶段未开放。

## R026 CE-001—036 源码检查点

R026新增[CE-001—036](../../docs/技术开发/附录-ComfyUI完整环境安装与原节点登记源码.md)：独立签名/本人许可节点同意、固定完整目录、有限节点依赖、有界ZIP安装/全树复核、原节点AEAD登记、原物理维护共槽切换和五项本机管理入口源码。官方ComfyUI固定v0.44.0/2c75dc1b379a59e0880619d029607af5169a62ef，尚未制作完整实际运行包；31项新测试定义全部未编译/运行。没有ComfyUI媒体执行/首写加密/租内接线或资格/性能结论。RN-110/67租赁测试、全部56任务222子项保持开放，代码齐备后统一验证；无SQL变更/迁移。

## R026 MW-001—044 私有媒体源码继续 / Private media source

R026新增[MW-001—044](../../docs/技术开发/附录-ComfyUI私有媒体执行与本地加密源码.md)：固定原生私有Comfy执行器、GPU UUID/PCI复核、有限配方、PNG/分片MP4/PCM WAV/几何GLB编码、原锚/加密预登记/分块GCM及Go一次原scope凭据/私有帧源码。44项新测试定义未编译/运行；正式原宿主启动器/租内媒体/完整运行包/公开交付/低权限/E2E与性能仍待。CE31/RN67及全部56任务222子项仍未收口，代码齐备后统一验证；本次无SQL变更。

## R026 CH-001—036 原环境与宿主源码继续 / Original environment and host source

R026新增[CH-001—036](../../docs/技术开发/附录-ComfyUI原环境持有与本机进程接线源码.md)：原Comfy环境运行持有、固定原生进程/三管道、PIPE_2准备/一次原授权ACK/单调截止和原ProviderRental准备接线。29项新测试定义未编译/运行；CH-033—036正式租内媒体Backend、认证工作区/恢复清理、公开交付、完整包/低权限/E2E、独立ready/计量/付费续租/平台释放仍待。全56任务/222子项开放，无SQL变更、迁移或真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

## R026 WS-001—030 原媒体工作区与结果托管源码 / Original media workspace and custody source

R026新增[WS-001—030](../../docs/技术开发/附录-租内媒体工作区与结果托管源码.md)：原租赁媒体工作区/native003元数据预留、原节点目录持有/退役删除/清理专用恢复、认证RAM媒体输入、专用子调用适配器和结果钥托管/读取撤销。23项新测试定义均未编译/运行；公开SDK、完整媒体会话监督/独立停工对账/ready/续租/可信水位/平台释放、完整实际包/低权限/E2E/性能仍待。全56任务/222子项开放，只登记native003源，未迁移/真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

## R026 MS-001—036 原媒体会话监督与停止回收源码 / Original media-session supervision source

R026新增[MS-001—036](../../docs/技术开发/附录-原租赁媒体会话监督与停止回收源码.md)：原节点持有的本机媒体会话监督/独立单调截止、真实Comfy叶子、一次原授权/单份输入及实际join、先停工后回收、两类会话共关闭、原媒体结果保留/撤销和本机会话清理CAS源码。27项新增测试定义均未编译/运行；公开媒体SDK/最终ACK、双方ready/可信小时水位/付费续租/平台资金释放、独立物理停工恢复及完整实际运行包/低权限/E2E/性能仍待。全部56任务222子项开放；本次无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，源码检查点不是开发轮完成。

## R026 MG-001—036 原租赁媒体入口与加密缓存源码 / Original-rental media gateway source

R026新增[MG-001—036](../../docs/技术开发/附录-原租赁媒体兼容入口与加密缓存源码.md)：原租赁本机STANDARD媒体入口、Images/明确旧版Videos/WAV speech/Responses资产映射、严格请求/独立scope、AES-GCM暂存/原HMAC幂等/提交前缓存配额、完整认证结果后加密缓存/本人单Range和原节点真实join源码。37项新增测试定义均未编译/运行。公开SDK/网络监听/E2E媒体传输/最终ACK、双方ready/可信小时计量/付费续租/物理停工对账/平台资金释放、完整实际配方/低权限/性能仍待。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，本次不是开发轮完成。

## R026 MP-001—040 原支付边界与凭证恢复源码 / Original-payment boundaries and recovery source

R026新增[MP-001—040](../../docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md)：实际个人seller原支付范围/双公钥pin、原生RSA2 precreate/verify及有界A402、严格原Payment-Proof/AES-GCM/原生密文工件、付款单调/迟到实付/资金资格/退款累计和原范围对账源码。49项新测试定义全部未编译/运行；合成签名夹具已按固定标准库的双结果接口修正惰性初始化。平台支付事务/同事务outbox/唯一消费/已核原签名回包归档/秘密与授权注册撤销、本人HTTP/SDK/PayLauncher、独占宿主及持久原凭据恢复worker、真实退款/到账/佣金/对账单与可信usage/小时水位/账务仍待。尚无真实个人收单资格或渠道验收，不开放收费。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PT-001—040 支付事务与原凭据恢复源码 / Original-payment transactions and recovery source

R026新增[PT-001—040](../../docs/技术开发/附录-MachinePay支付事务与原凭据恢复源码.md)：原个人卖家支付/PAY意图/上下文/outbox事务、独立审核四证/销售开关、提交后一次precreate、完整签名envelope与独立归档钥环、同事务receipt/payment/channel/outbox、原Proof密文/QUERY/专用job、原capability过滤/generation恢复与实际调用关闭源码。新增前向016/DATA072—074，当前源码98规划操作/74平台表/48控制HTTP；16项新测试定义未编译/运行，SQL未迁移。正式API/worker宿主/秘密注册轮换、本人HTTP/SDK/A402/PayLauncher、原可执行资金/退款/设备/截止准入、完整退款/到账/佣金/对账单/付费续租/可信计量接受账务与真实资格仍待。全部56任务222子项开放；完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PH-001—040 原生支付宿主与本人接口 / Native payment host and owner HTTP source

R026新增[PH-001—040](../../docs/技术开发/附录-MachinePay原生宿主与本人支付接口源码.md)：原生显式注册/独立秘密/双钥环、有界文件与原scope、专用恢复和到期原退役宿主、实际join后关闭、既有本人支付create/get两个HTTP及正式API/worker入口源码。当前50控制HTTP/98规划/74平台表，无SQL变更；12项新测试定义及既有全部R026源码均未编译/运行。SDK/Proof/A402/实际PayLauncher、原资金唯一消费/当前退款设备截止准入、完整渠道退款到账佣金对账/续租/可信计量接受账务与真实资格仍待。全部56/222开放，完整生产代码/实际接线/测试源码后统一验证；本次不是开发轮完成。

## R026 GF-001—040 原订单资金分配与当前准入 / Original allocation and current admission source

R026新增[GF-001—040](../../docs/技术开发/附录-原订单资金唯一分配与当前准入源码.md)：原订单唯一资金分配DATA075/前向017、原验签后独立元任务和原子READY/outbox、当前主体四证/gate/退款/期限及路由/小时租赁/密钥三消费者源码。当前50控制HTTP/98规划/75平台表；14项新增测试定义未编译/运行，017未迁移。当前仅显式零费用档；旧正向付款标记夹具升级、SDK/Proof/A402/实际PayLauncher、完整费用退款到账佣金对账/付费续租/可信计量接受账务和真实资格仍待。全部56任务222子项开放，完整生产代码/实际依赖接线/测试源码后集中验证；本次不是整轮完成。

## R026 CK-001—040 原付款挑战与双端恢复 / Original checkout challenge and recovery source

R026新增[CK-001—040](../../docs/技术开发/附录-原订单付款挑战与双端恢复源码.md)：原卖家当前付款选项、原订单唯一付款查找、原402挑战、单Proof头提交/恢复五接口，React/Taro与React/Vite原订单付款页、安全元数据journal和会话代次隔离源码。当前55控制HTTP/103规划/124 schema/75平台表；26项新增测试定义未编译/运行，无SQL变更或迁移。真实获准PayLauncher/小程序付款能力、SDK付款前原买方授权及数据面重试、跨端回调恢复、完整费用退款到账佣金对账/付费续租/可信计量接受账务、旧正向夹具与真实资格仍待。当前端未安装获准PayLauncher，付款唤起按钮保持关闭。历史截图/GIF不能证明本次新页面；按全量代码后集中验证要求暂未重录。全部56任务222子项开放，本次不是整轮完成。

## R026 RF-001—040 原退款适配与加密归档 / Original refund adapter and encrypted archive source

R026新增[RF-001—040](../../docs/技术开发/附录-原退款协议与渠道恢复源码.md)：独立条件原退款profile/原意图、原生RSA2退款及原号查询、提交前UNKNOWN/3秒提交及10秒查询准备/generation/成功保持、完整原签名回执AES-GCM归档源码。refund_fee按整笔累计额处理，签名提交本身不能确认本次部分退款；原号查询完整归属及明确成功才记金融事实。32项新增测试定义未编译/运行，103规划/124 schema/75平台表/55控制HTTP不变，无SQL变更/迁移。默认Machine Pay仍仅precreate/verify；真实原交易退款资格、持久累计锁/提交水位/任务、退款host/worker/HTTP和完整费用/佣金/到账/对账链继续待补。CK真实PayLauncher与SDK付款前授权/数据面恢复、GF031旧正向夹具及全56任务222子项继续开放。先完整源码/实际接线/测试源码，再集中验证和重录媒体；本次不是开发轮完成。

## R026 RT-001—040 原退款事务与宿主恢复 / Original refund transactions and native host recovery source

R026新增[RT-001—040](../../docs/技术开发/附录-原退款持久事务与宿主恢复源码.md)：原退款服务/独立当前未消费价款审批、原实付解密后RSA重验、执行清理/预算/累计守恒、同事务原退款意图/渠道/job/outbox/幂等和提交前UNKNOWN、原号恢复/双代次及原生宿主可选配置源码。新增018及DATA076/077，当前103规划/124 schema/77平台表/55控制HTTP；23项新测试定义未编译/运行，018未迁移。当前未消费价款分支不代替完整含费/已赚取价款冲销/佣金/续租/到账对账；公开退款API、审批工作台/双端售后、独立复核重试、真实原交易资格及CK/GF等仍待。全部56任务222子项开放；先完整生产源码/实际接线/测试源码，再集中验证和重录媒体。本次不是开发轮完成。

## R026 RA-001—040 退款申请与双端审核 / Refund applications and independent review source

R026新增[RA-001—040](../../docs/技术开发/附录-退款申请独立审核与双端售后源码.md)：原买家申请/双方查询、当前独立金融审核和原退款同事务批准、拒绝/协调撤销、七项控制HTTP/同原生宿主、Taro/React售后与Web审核台、安全原请求恢复和会话代次源码。019/DATA078仅源码，当前108规划/128 schema/78平台表/62控制HTTP；32项新测试定义未编译/运行，019未迁移。申请不是批准/渠道结果；完整费用冲销/佣金/续租/到账结算对账、独立复核重试/历史导入、完整争议举证/运营生命周期、CK/GF与真实资格仍待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 DA-001—040 交付签收与可信账务 / Original delivery, independent usage and billing source

R026新增[DA-001—040](../../docs/技术开发/附录-交付签收独立计量与镜像账源码.md)：原交付/本地签名报告恢复、当前原买家唯一签收与取消、独立计量核验、整单有理累计费用/佣金差额、同事务成交资格/原预算/追加镜像账，六既有控制HTTP/同原生宿主及Taro/React暂计账单源码。020/DATA079—081仅源码，当前108规划/137 schema/81平台表/68控制HTTP；42项新增/扩展测试定义未编译/运行，020未迁移。实际结果传输/本地签收程序、独立计量生产端/真实资格、同卖家重派/E2E换端/媒体/持久超时/争议、完整费用冲正/续租/到账对账、历史恢复、CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 DC-001—045 原结果传输与本地接收 / Original result transport and local receipt source

R026新增[DC-001—045](../../docs/技术开发/附录-原结果分块传输与本地接收源码.md)：PLAINTEXT/STANDARD原结果分块AEAD保存/完整核验、原提供方上传与原状态恢复、当前买家session绑定短时只读授权、原生加密接收和明确导出、React/Taro与Web显式本地核对签收、取消拒绝/过期退役及七HTTP源码。021/DATA082—084仅源码，当前115规划/150 schema/84平台表/75控制HTTP；40项新测试定义未编译/运行，021未迁移。平台能解密此档内容，不是E2E盲转；SDK/提供方守护编排、独立计量生产/真实资格、E2E/媒体/同卖家重派/持久超时、完整费用冲正/续租/到账对账、历史恢复与CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 SI-001—040 标准SDK原订单入口 / Original native SDK ingress source

R026新增[SI-001—040](../../docs/技术开发/附录-标准SDK原订单文本入口源码.md)：三协议非流式原生JSON入口、原请求幂等、同原订单/预算/加密输入/首次租约事务、原API key只读结果/完整校验、有界等待/并发和可选原生宿主实际join源码。31项新测试定义全部未编译/运行。115规划控制操作/150 schema/84平台表/75控制HTTP不变，另有3个数据面入口；无SQL或迁移。实时SSE/提供方常驻编排、SDK付款前授权/获准PayLauncher、E2E/媒体/独立计量/真实资格、持久签收超时/争议、完整结算对账及CK/GF仍待。全部56任务222子项保留，按CF-01—05先完整生产源码/实际依赖/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 PD-001—045 原生提供方常驻编排 / Original native provider orchestration source

R026新增[PD-001—045](../../docs/技术开发/附录-原生提供方常驻接单与签名续期源码.md)：原生host-run常驻接单、独立本地批准/GPU维护预热、冻结内核和逐原manifest绑定、单控制owner/实际本地资源心跳、原进度回执/签名续期、原RECEIVE与当前摘要分离、原结果上传/清理及READY和原清理ACK后本地缓存退役、关闭实际join源码。31项新测试定义全部未编译/运行，1项历史定义改名。115规划控制操作/150 schema/84平台表/75控制HTTP及3个SDK数据面入口不变，无SQL或迁移。当前仅PLAINTEXT/STANDARD原生文本；其他内核守护编排/实时SSE/E2E/媒体/独立计量与真实资格、SDK付款前授权/获准PayLauncher、原空claim版本恢复/旧进程托管/容量轮换/崩溃密文回收、同卖家重派/持久超时/争议、完整结算对账和CK/GF仍待。全56任务222子项保留；CF01—05要求全量生产接线及测试源码后集中验证/重录媒体；本次不是开发轮完成。

## R026 KE-001—050 端点密钥与签名密文流 / Endpoint keys and signed cipher source

R026新增[KE-001—050](../../docs/技术开发/附录-端点密钥与签名二进制密文流源码.md)：固定libsodium/JCS依赖、原OS秘密根/单写者AEAD密钥库、分用途钥与八项元数据CLI、独立pin/原轮换回执恢复/撤销及join、签名BINARY_STREAM_1/加密END/仅密文摘要清单/无钥结构检查、原双方用途组合/完整输入屏障/同库预检/独立传输期限源码。31项新测试定义未编译/运行，依赖工具未调用。新增独立未发布envelope Schema，115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。平台E2E授权/盲转持久化及原密文补传、本机SDK/实际Host/LOCAL_SEGMENTED_1、Android JNI/媒体/有界重排、原签收/独立计量及真实资格仍待；不能称完整可用或合格E2E。全部56任务222子项继续保留，先完整生产接线/测试源码再集中验证和重录媒体；本次不是开发轮完成。

## R026 IC-001—050 原密文托管与不可变补传 / Original cipher custody and retry source

R026新增[IC-001—050](../../docs/技术开发/附录-原密文托管与不可变补传源码.md)：原OS根/单写者AEAD密文托管、完整预留/WRITING先于加密生产、READY原清单重放/中断不重加密、原签名对象完整检查/原字节范围补传、无私钥副本公钥用途与撤销、串行过期清理/满双槽仍可取消/实际join、父节点双owner先同时取消、四原生组合API/三元数据CLI源码。26项新测试定义未编译/运行，含4项独立native-tag组合。本地托管不是LOCAL_SEGMENTED_1、私有END/执行/签收/可信usage；平台E2E原授权与无钥持久化/真实网络恢复、SDK/Host私有执行/Android JNI/媒体/全局4MiB背压重排/独立计量与真实资格、未知替换残留显式恢复仍待。115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。全56任务222子项保留，先完整生产接线及测试源码再集中验证/重录媒体；本次不是开发轮完成。

## R026 ER-001—050 账户设备公钥目录 / Account and device public endpoint directory source

R026新增[ER-001—050](../../docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md)：ER补入公共公钥/轮换验签隔离、原账户设备绑定与历史key用途占用、当前角色和设备证明、原请求引用重放后查当前、连续无分叉轮换/明确版本撤销、本人有界列表和原C2C订单发现、六HTTP及同DB原生宿主接线、客户端AEAD原意图/原证明发布和五元数据CLI源码。022/DATA085—086仅源；当前121控制规划/158schema/86平台表/81控制HTTP及3个SDK入口。账户登记不是独立信任、内容私钥持有或执行/资金/密文通道授权；旧明文租约不放开。平台E2E grant/无钥持久化/SDK与实际Host私有推理/独立信任及本机配对UI/JNI/媒体、全局4MiB流控/有界重排/LOCAL_SEGMENTED_1/独立计量/原签收与真实资格、过期或丢钥显式恢复/未知文件残留恢复和全部其余56/222生产接线继续待。测试源码未编译运行、022未迁移；同一R026全量代码及测试源码齐备后集中验证，不是开发轮完成。 本次35项新测试定义未执行，其中2项独立native组合；无新截图或录屏。

## R026 BT-001—050 原订单密文授权与无钥转发 / Original order blind transfer source

R026新增[BT-001—050](../../docs/技术开发/附录-原订单密文授权与无钥转发源码.md)：BT新增公开密文格式隔离、原C2C资金/预算与指定双方公钥的原调用准备、原签名清单/32KiB原密文分块/32块窗口补传、逐块完整opaque检查/原字节读取/撤回与原生有界清理、九HTTP及同DB实际宿主源码。023/DATA087—089仅源；当前130控制规划/170schema/89平台表/90控制HTTP及3个既有SDK入口。READY只证明原签名密文结构；不授予GPU/执行/私有END/签收/可信usage，不释放原预算。OUTPUT因独立E2E租约/Host未齐备关闭。实际E2E资源租约和私有推理/SDK受控入口/独立信任配对UI/JNI/媒体、LOCAL_SEGMENTED_1、全局4MiB流控重排、原签收和独立计量、过期丢钥与未知文件显式恢复/真实资格及全部56/222其余生产接线仍待。同一R026所有代码与测试源码齐备后集中验证；本次不是开发轮完成。 本次27项测试定义含2项native组合，全部未编译运行；没有新截图/录屏。

R026 adds [BT-001–050](../../docs/技术开发/附录-原订单密文授权与无钥转发源码.md): public-only original cipher wire verification, current funded C2C call preparation and frozen worst-case budget reservation, original signed manifest/32KiB immutable chunks/a 32-chunk retry window, streaming opaque inspection, original-byte reads, revocation/expiry cleanup and nine same-store native HTTP registrations. 023/DATA087–089 are unapplied source: 130 planned operations/170 schemas/89 tables/90 control HTTP and three existing SDK entries. 27 new test definitions including two native compositions are uncompiled and unexecuted; no new media. Transport READY establishes signed opaque structure only. It grants neither GPU/execution nor private END/acceptance/trusted usage and never releases budget. OUTPUT stays closed pending the separate E2E issuer/Host. Actual private execution/resource leases, local SDK entry, independently trusted pairing UI, JNI/media, LOCAL_SEGMENTED_1, global 4MiB flow/reorder, private receipts/independent metering, explicit lost/expired-key and orphan-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BE-001—050 加密执行租约与私有输入准入 / Blind execution admission source

R026新增[BE-001—050](../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md)：BE新增独立E2E manifest/本机批准、原物理门闩原子签发/领取/恢复、45秒顺序追加续期/停止隔离/原代数清理、完整私有输入一次能力/公开撤销监听、原Supervisor与llama.cpp专用提交桥及四HTTP同Service宿主源码。024/DATA090—092仅源；当前134控制规划/176schema/92平台表/94控制HTTP及3个既有SDK入口。条件性租约仍要求私有AEAD/END/本机政策；清理不释放原预算或证明usage/接受。常驻E2E Host命令日志/恢复/配置CLI、私有输出/delivery/签收、SDK本机入口/JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量、显式密钥/未知文件恢复和其余56/222生产接线仍待。同一R026全量生产接线和测试源码齐备后集中验证；本次不是开发轮完成。 本次26项新测试定义含3项native组合，均未编译运行；没有新截图/录屏。

R026 adds [BE-001–050](../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md): independent E2E manifest/local approval, original physical-lock issuance/claim/recovery, append-only 45-second revisions, revocation/quarantine/exact-generation cleanup, complete private-input capability/public-only revocation watch, original Supervisor/native llama.cpp submission bridge and four same-service HTTP bindings. 024/DATA090–092 are unapplied source: 134 planned operations/176 schemas/92 tables/94 control HTTP and three existing SDK entries. 26 new test definitions including three native compositions are uncompiled/unexecuted; no new media. A lease still requires private AEAD/END/local-policy checks. Cleanup grants no usage, acceptance or budget release. Resident E2E Host journal/recovery/configuration/CLI, private output/delivery/receipts, local SDK entry, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow/independent metering, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BO-001—050 原密文输出交付与本地读取回执 / Original blind output delivery source

R026新增[BO-001—050](../../docs/技术开发/附录-原密文输出交付与本地读取回执源码.md)：BO新增原E2E输出预留/独立有界输送、完整密文封存后的真实asset/envelope/delivery原子登记、私有完整消费/独立receipt签名及原字节最终登记、三项同Service HTTP源码。025/DATA093—094仅源；当前137控制规划/179schema/94平台表/97控制HTTP及3个既有SDK入口。读回执不是业务接受或可信usage；不释放原预算、不延长计算；旧验收路径关闭。常驻E2E Host命令日志/恢复/CLI和输出排空/三协议、SDK本机入口/买方回执持久命令日志、JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量与正式接受、显式密钥/未知文件恢复及全部其余56/222生产接线仍待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次27项新测试定义含6项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BO-001–050](../../docs/技术开发/附录-原密文输出交付与本地读取回执源码.md): original E2E output reservation/bounded transport, real asset/envelope/delivery registration after complete ciphertext inspection, scoped private consumption/separate buyer receipt signatures, immutable original read-claim persistence and three same-service HTTP routes. 025/DATA093–094 are unapplied source: 137 planned operations/179 schemas/94 tables/97 control HTTP and three existing SDK entries. 27 new test definitions including 6 native compositions are uncompiled/unexecuted; no new media. Read claims never grant business acceptance, trusted usage, budget release or longer compute; legacy acceptance remains closed. Resident E2E Host journal/recovery/CLI/native output drain/three-protocol encoding, local SDK entry/buyer receipt command journal, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow, independent usage/business acceptance, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BH-001—050 常驻加密执行与原密文生产接线 / Resident blind execution host source

R026新增[BH-001—050](../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md)：BH新增独立E2E常驻Host配置/AEAD日志、原领取回执与有界空轮询、预先RECEIVE/续期/私有输入一次提交、原生私有三协议输出/受控加密管道/原密文生产补传、实际清理及五CLI源码。026/DATA095—096仅源；当前137控制规划/179schema/96平台表/97控制HTTP及3个既有SDK入口。旧T1仍分离，无明文结果库/内容端口或虚拟化。SDK可信入口/买方回执日志/完整协议消费、JNI/媒体、独立E2E计量/正式接受、LOCAL_SEGMENTED_1/全局4MiB流控、过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余全部56/222继续待。同一R026全部生产及测试源码齐备后集中验证，本次不是整轮完成。 本次32项新测试定义含3项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BH-001–050](../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md): independent resident E2E Host configuration/AEAD commands, permanent original claim outcomes and bounded monotonic empty polls, early RECEIVE/original signed renewals/once-only private submit, native private three-protocol output, owned encryption pipes/original ciphertext production and retransmission, actual cleanup and five CLI entries. 026/DATA095–096 are unapplied source: 137 planned operations/179 schemas/96 tables/97 control HTTP and three existing SDK entries. 32 new test definitions including 3 native crypto compositions remain uncompiled/unexecuted; no new media. Native T1 stays separate; no plaintext result database, content listener or virtualization is added. Trusted buyer SDK/receipt journal/complete protocol consumer, JNI/media, independent E2E usage/business acceptance, LOCAL_SEGMENTED_1/global 4MiB flow, expired-unreceived/orphan/key/original-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BC-001—050 买方本机SDK与原读取回执恢复 / Buyer local SDK and original receipt recovery source

R026新增[BC-001—050](../../docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md)：BC新增原买方AEAD命令/独立批准与本机凭据、原请求HMAC/输入一次加密及补传/原签发pin、三标准回环SDK入口、完整私有三协议消费者/成功尾屏障、原密文缓存/原签名回执先保存及原POST恢复、原Node父所有者与五CLI源码。当前137控制规划/179schema/96表/97控制HTTP及3个既有平台SDK、3个独立本机SDK路径；无新SQL/DDL。读回执不是SDK进程收妥/业务接受/可信计量/资金释放；可信配对与批准更新UI/LAN、JNI/媒体、独立计量接受、LOCAL_SEGMENTED_1/全局流控容量预留、过期签发证明和中断原状态显式恢复及其余全部56/222继续待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项测试定义含6项native组合，均未编译运行；替身不证明真实模型/资金，无新截图或录屏。

R026 adds [BC-001–050](../../docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md): an independently approved buyer AEAD command journal, scoped local credentials and key/body HMAC, original input encryption/upload and pinned issuance, three standard loopback SDK paths, complete private JSON/SSE consumers with held success tails, original ciphertext caching, durable signed read receipts before POST and exact-byte recovery, native parent ownership and five CLI entries. 39 test definitions including 6 native compositions remain uncompiled/unexecuted; synthetic platform responses do not prove a real model or payment. No SQL/DDL or new media. Initialize the existing node/key/cipher roots and independent peer trust, then use buyer-new-key, buyer-init, buyer-status, buyer-run or buyer-resume-receipt. A local p11b credential chooses one original funded C2C route; the SDK sends its standard model/body and a stable Idempotency-Key to the explicit loopback /v1 base. Startup account authorization stays in process; WEB Cookie/Origin/CSRF and MINIAPP Bearer keep their original rules. Retries preserve the original command/input/ciphertext/receipt. Read completion is not SDK delivery, business acceptance, trusted usage or settlement. Trusted pairing/approval updates/LAN, JNI/media, independent E2E usage/acceptance, LOCAL_SEGMENTED_1/global flow/capacity reservation, expired-issuance and interrupted-state recovery and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; testing waits for all production and test source.

## R026 BR-001—050 买方原签发与中断读取恢复 / Original buyer issuance and interrupted read recovery source

R026新增[BR-001—050](../../docs/技术开发/附录-买方原签发与中断读取恢复源码.md)：BR新增原首版签发只读证据/INT-138、未知与过期签发原日志恢复、同原INBOUND文件完整前缀比较后续传、READING中断的明确版本化决定/追加审计/采用同原签名或一次完整私有重读，以及原父所有者下七CLI源码。当前138控制规划/180schema/96表/98控制HTTP及3个平台SDK/3个本机SDK路径；无新SQL/DDL。历史证明不恢复执行权；普通SDK不自动重开READING，出站加密中断仍关闭；读完不是业务接受/可信计量/资金释放。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次29项新测试定义含6项native组合，均未编译运行；构造日志/替身不证明真实崩溃、模型或资金，无新截图/录屏。

R026 adds [BR-001–050](../../docs/技术开发/附录-买方原签发与中断读取恢复源码.md): read-only retained revision-one issuance evidence (INT-138), original buyer journal recovery after an unknown or expired response, bounded prefix-verified resume of the same INBOUND ciphertext file, and explicit versioned recovery of an interrupted unpublished read. Historical evidence grants no execution permission. Ordinary SDK retries keep READING closed; a bounded explicit decision adopts the same existing signed receipt or authorizes one complete original private read, durably saves its receipt before the original POST, and retains all original order/device/ciphertext/receipt identities. Use buyer-status to obtain the original command/output hash/planned receipt/recovery revision, then buyer-recover-issuance for metadata only or buyer-recover-read with the explicit original recovery request. Together with the five existing entries there are seven buyer CLI commands. Account authorization stays in process; retain the same SDK key/body for any subsequent response retry. 29 new test definitions including 6 native compositions remain uncompiled/unexecuted. Synthetic platform replies and constructed crash snapshots prove neither real crashes nor model/device/payment behavior. Current source counts: 138 planned controls / 180 schemas / 96 platform tables / 98 control HTTP handlers, plus three platform SDK and three local SDK paths. No SQL/DDL, migration or new media. OUTBOUND encryption restart remains closed. Unknown file/key recovery, provider orphan stopping, trusted pairing/approval UI/LAN, JNI/media, independent usage/business acceptance/settlement, global flow/capacity and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; batch validation waits for all production and test source.

## R026 RP-001—050 原成交评价信誉与独立申诉 / Original trade reputation and independent appeal source

R026新增[RP-001—050](../../docs/技术开发/附录-原成交评价信誉与独立申诉源码.md)：RP新增原成交双方评价/公开同意/原资格与付款校验、一单去重、独立资金/争议/关联信号与180天每买方一票信誉、独立治理证据门槛/追加申诉历史、八HTTP同宿主及React/Taro原操作恢复源码。当前145控制规划/192schema/100表/106控制HTTP及3个平台SDK/3个本机SDK路径；027/DATA097—100仅源码未迁移。评价不是设备/隐私/收益证据，不改资金/资格；通用争议及实际结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义全部未编译运行；合成SANDBOX签名链不证明真实生产成交、模型或资金，无新截图/录屏。

R026 adds [RP-001–050](../../docs/技术开发/附录-原成交评价信誉与独立申诉源码.md): original paid/qualified C2C mutual reviews with explicit public consent and service dimensions, one review per party/order, independent financial/dispute classifications, explainable association signals, one newest eligible vote per buyer over 180 days, independent manual moderation and append-only appeal history. Eight original HTTP handlers are wired into the same database/native host and current account roles. React/Vite and React/Taro expose original-order reviews/appeals and seller reputation, plus an independent Web review desk. Pending writes retain the original key/path/body in an owner-partitioned public-review journal; credentials and inference content are not stored. Use the existing original order to read eligibility, explicitly consent to public service text and submit once; use the original pending operation after an unknown reply. Seller pages separate test/association/refund/dispute samples and disclose withheld counts. Zero samples show no score. Staff must be independent of both original parties; appeal reconsideration requires another reviewer. A manipulation verdict requires current independently approved original-scope evidence. 39 new test definitions remain uncompiled/unexecuted. Migration 027 (four tables/view/guards/indexes) is source only and unapplied. Synthetic SANDBOX funding/admission/metering fixtures prove no real trade, production score, model, device or payment. Current counts: 145 planned controls / 192 schemas / 100 tables / 106 control HTTP handlers, plus three platform and three local SDK paths. Reviews grant no device/privacy/income qualification and never move money. General order disputes/selective disclosure, actual seller settlement, JNI/media, independent usage/acceptance, unknown-state recovery, global flow/capacity and all 56 tasks/222 steps remain open. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; batch validation waits for all production and test source.

## R026 DS-001—060 原订单争议与有限举证 / Original order disputes and limited disclosure source

R026新增[DS-001—060](../../docs/技术开发/附录-原订单争议与有限举证源码.md)：DS新增原C2C订单争议/冻结发布政策/双向说明、独立审核与不同人有限复核、有界原单新结算暂缓、独立自愿字段或PNG副本加密/确认/撤回/原号恢复/明确放弃围栏、十七HTTP同宿主及React/Taro原单页面和Web审核台源码。当前158控制规划/212schema/111表/123控制HTTP及3个平台SDK/3个本机SDK路径；028/DATA101—111仅源码未迁移。退款建议仅关联原退款申请并保留独立金融审核，不自动出款；DEV40实际个人卖家结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次52项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明真实政策、生产资金或设备性能，无新截图/录屏。

R026 adds [DS-001–060](../../docs/技术开发/附录-原订单争议与有限举证源码.md): original C2C disputes with pinned independently published policy, mutual immutable statements, independent current support assignment, bounded appeals by another reviewer, and an order-wide finite hold on NEW seller settlement. Explicitly selected text (4096 code points) or normalized PNG (256KiB/1MP) copies use scoped per-grant AES-256-GCM, finite consent, current reviewer authorization, explicit read confirmation and logical revocation/retirement. The platform processes only the separately consented copy; the original encrypted inference remains unchanged. React/Vite and React/Taro provide original-order statements, appeals, copy selection and in-memory previews; Web provides the independent review desk. Selected content never enters the persistent browser journal. Unknown uploads query the original key; explicit abandonment fences a late original request rather than inventing another grant. Already created copies require separate revocation. Support refund recommendations bind only historical context to the original buyer refund application; existing independent financial review, unused-balance and original-route constraints remain. No recommendation authorizes or submits money. 52 new test definitions are uncompiled/unexecuted. Migration 028 and DATA101–111 are source only and unapplied. 158 planned controls / 212 schemas / 111 tables / 123 source control handlers, plus three platform and three local SDK paths. All 56 tasks/222 steps remain unaccepted. Actual seller settlement, Sub2API, JNI/media, independent metering/acceptance, pairing, bounded flow and full recovery still require source completion and unified validation. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; no compilation, test, migration or product runtime was started.

## R026 SF-001—060 原卖家收益与渠道核对 / Original seller finance source

R026新增[SF-001—060](../../docs/技术开发/附录-原卖家收益与渠道核对源码.md)：SF新增原买方明确结束/原截止空闲关闭、正额接受及独立计量资格/原付款与退款完整签名重验、未消费原退款追加平衡镜像、三人分权批次、独立原收款查询和条件分账适配、原号有界恢复与完整AEAD回执、十四HTTP同宿主及React/Taro原单收益和Web财务台源码。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径；029/DATA112—120仅源码未迁移。直收不再次付款；沙箱/正式、已接受服务/退款/原收款分别展示，不宣称钱包或银行卡到账。条件分账适配不开放带费新售，DEV40完整分账/带费退款/租赁和对账修复等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明正式授权、生产资金、银行卡到账或设备性能，无新截图/录屏。

R026 adds [SF-001–060](../../docs/技术开发/附录-原卖家收益与渠道核对源码.md): original buyer end-of-use or actual deadline/idle closure; positive accepted and independently metered sources; full original payment/refund signature re-verification; balanced unused-refund mirrors; and three different preparation, review and dispatch actors. Direct collection only queries the original Alipay seller receipt and never pays the seller twice. A separate original commission-sharing adapter distinguishes request acceptance from the single exact final detail; current new sales and batches remain direct/no-fee only. The royalty adapter does not authorize royalty collection, ordinary transfers or fee-bearing sales. Committed original dispatch watermarks, scoped bounded recovery, complete AEAD signed receipts, actual host cancellation/join and fourteen same-service HTTP handler sources connect the original workflow. React/Taro show original service/refund/net/channel amounts and sandbox labels; React/Vite provides the independent finance desk. Owner/control-origin journals and account epochs preserve original unknown commands without private financial or inference content. 39 new test definitions remain uncompiled/unexecuted; migration 029 and DATA112–120 are source only and unapplied. 166 planned controls / 226 schemas / 120 tables / 137 source control handlers, plus three platform and three local SDK paths. Internal earnings, original Alipay receipt, refunds and bank payout remain distinct; no wallet or bank-credit proof is claimed. Formal fee/royalty sales and refund contracts, earned-service reversals, rental final accounting and controlled reconciliation remain open, along with Sub2API, JNI/media, trusted pairing, independent E2E metering/acceptance, flow control and full recovery. All 56 tasks/222 steps remain unaccepted. The same CODE_FIRST round is incomplete; no compilation, tests, validators, migration, product runtime or new screenshot/recording was performed. DEV32 stays off without real proof; DEV55 remains deferred.

## R026 SB-001—050 Sub2API固定源码与有界转换 / Pinned Sub2API protocol bridge source

R026新增[SB-001—050](../../docs/技术开发/附录-Sub2API固定源码与有界协议转换.md)：SB固定Sub2API f53641e53c8da5efd959595c1eac696bdc0a3a57，保留27原文/21协议派生及两份纯模型辅助源码、LGPL/GPL与来源/原生构建材料；六对显式BUFFERED文本转换接入固定卖家转发核，核原请求等价/文字/实际基础用量/终态、完整响应后有界SSE和原授权/精确后端/取消。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径不变，无新SQL。新转换档位未发布，旧原生增量路径不扩大；真正增量跨方言、完整工具/缓存/媒体和合格引擎/路线接线等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次23项新测试定义全部未编译运行；合成授权/原生HTTP不证明真实SDK、模型、支付、独立构建、许可全审或性能，无新截图/录屏。

R026 adds [SB-001–050](../../docs/技术开发/附录-Sub2API固定源码与有界协议转换.md): pinned Sub2API f53641e53c8da5efd959595c1eac696bdc0a3a57, 27 immutable original files, 21 protocol derivatives and two pure model helpers, LGPL/GPL notices and native corresponding-source instructions. Six explicit BUFFERED Chat/Responses/Messages conversion profiles now connect to the same bound seller relay core. Strict preflight preserves original text/roles/limits/sampling/stops and the original request identity before admission; opaque local model spelling prevents inherited prompt/effort defaults. Original and converted responses retain exact text, real basic token totals and terminal classification. Missing usage or nonzero unsupported breakdown never becomes fabricated zero evidence. A bounded complete backend document precedes converted JSON/SSE; all SSE frames and terminals are checked before success headers. This is disclosed buffered SSE, not native incremental conversion. The original native incremental profiles remain distinct. Exact backend path, original seller grant/secret, cancellation and no-retry rules remain; account pools, wallet/debit, OAuth, content logs, telemetry, Redis/Gin/DB and install/container scripts are excluded. 23 new test definitions are uncompiled/unexecuted. All six new profiles remain unpublished under the existing route/manifest admission gates. No SQL, control API or platform table was added: 166 planned controls / 226 schemas / 120 tables / 137 control handler sources, plus three platform and three local SDK paths. True incremental conversion, full tool/cache/reasoning/media semantics, qualified engine/route publication, native builds/SDK/license delivery checks, global flow control and the rest of all 56 tasks/222 steps remain open. No compilation, tests, validators, migration, runtime or new media occurred. The same CODE_FIRST round is incomplete; DEV32 stays off without real proof and DEV55 remains deferred.

## R026 LS-001—060 本地分段加密缓存 / Local segmented cache source

R026新增[LS-001—060](../../docs/技术开发/附录-本地分段加密缓存与SDK重放源码.md)：LS新增原OS根下显式启用的LOCAL_SEGMENTED_1/AES256GCM_64K_1买方文本缓存：独立64KiB段/原scope与回执/完整最坏预留/WRITING先记、全Store两明文LRU槽、真实文件Sync/Close/READY后成功尾及三原生协议SDK原结果重放、原代数明确退役/空闲过期清理/父取消join及四元数据CLI源码。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径不变，无新SQL。原网络密文格式不改；1MiB存储旧草案未发布，以本suite细化。Android/JNI/媒体Range、跨语言审查、全局内存/多副本磁盘预算、未知根/暂存/孤儿/丢钥精确恢复及全部56/222其余接线继续待。全部子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义未编译运行；没有真实设备/性能、密码审查、支付或SDK联调通过证据，无新截图或录屏。

R026 adds [LS-001–060](../../docs/技术开发/附录-本地分段加密缓存与SDK重放源码.md): an explicit opt-in native buyer text cache under the same OS-locked node root. LOCAL_SEGMENTED_1 / AES256GCM_64K_1 uses independently authenticated 64 KiB segments, a unique random object ID and separately derived key, original command/request/receipt/endpoint scope, full durable reservation and an encrypted journal. Only two plaintext LRU slots exist across the entire cache Store. Original network secretstream stays sequential and byte-identical. After complete private verification and the recorded original read receipt, the ordinary SDK return pass also writes this cache. Verified SSE prefixes retain their behavior; successful JSON/SSE tails wait for file sync, exact length, actual close and the READY commit. Same-request retries recheck current original authority and read the cache without another original-cipher pass, inference or receipt signature. Explicit exact-generation retirement cancels/joins actual local uses before registered-file removal; interrupted writes never rerun automatically, retirement timeouts retain the original gate and new local copies require new IDs/key domains. One listener-owned idle-only expiry worker is joined on close. Native parent cancellation precedes every join/key/root release; four metadata-only CLI actions expose init/status/retire/clean. Missing or bad anchored journals and unknown staging/orphan files fail closed without a reset or plaintext fallback. 39 new test definitions are uncompiled/unexecuted. The unpublished 1 MiB storage draft is superseded for this suite. No SQL/control API/table was added: 166 planned controls / 226 schemas / 120 tables / 137 control handler sources, plus three platform and three local SDK paths. Android/JNI, media Range/ComfyUI, cross-language vectors/review, global 4 MiB and all-copy disk budgets, unknown-root/staging/orphan/lost-key recovery, physical-device/performance evidence and the rest of all 56 tasks/222 steps remain open. No compiler, test, validator, migration, runtime or new media ran. The same CODE_FIRST round remains incomplete; DEV32 stays off without real proof and DEV55 is deferred.

## 20261202 用户暂停 / User-requested pause

用户明确要求先完成[20261202进度说明文档.md](../../20261202进度说明文档.md)，然后暂停开发。当前Goal为PAUSED；未经用户明确恢复，不继续生产代码、测试或运行验收。恢复先读暂停快照，保留全部56任务222子项和Android在制改动。最新正式增量整理器仍为dev/tools/整理R026本地分段缓存源码.py；AR草稿尚未正式登记，不重跑旧整理器覆盖现状。
