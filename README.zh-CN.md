# Token Share Mesh · 算力共享平台

<!-- Generated from dev/repository/README.zh-CN.md.in; run dev/tools/构建仓库文档.py. -->

<!-- R026-BO-CURRENT -->
R026新增[BO-001—050](docs/技术开发/附录-原密文输出交付与本地读取回执源码.md)：BO新增原E2E输出预留/独立有界输送、完整密文封存后的真实asset/envelope/delivery原子登记、私有完整消费/独立receipt签名及原字节最终登记、三项同Service HTTP源码。025/DATA093—094仅源；当前137控制规划/179schema/94平台表/97控制HTTP及3个既有SDK入口。读回执不是业务接受或可信usage；不释放原预算、不延长计算；旧验收路径关闭。常驻E2E Host命令日志/恢复/CLI和输出排空/三协议、SDK本机入口/买方回执持久命令日志、JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量与正式接受、显式密钥/未知文件恢复及全部其余56/222生产接线仍待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次27项新测试定义含6项native组合，全部未编译运行；无新截图/录屏。
<!-- /R026-BO-CURRENT -->

<!-- R026-SOURCE-HISTORY -->
以下保留此前源码检查点的范围说明和当时统计；当前状态以以上 BO 说明和全量进度表为准。
<!-- /R026-SOURCE-HISTORY -->

R026继续补齐[小时租赁源码 RN-001—110](docs/技术开发/附录-小时租赁授权与累计计量源码细则.md)：原本机批准/加密journal/共享物理门闩/串行inbox之外，新增独立原grant认证、三标准文本协议预检、仅驻内存的随机AES-GCM一次输入、租赁专用llama私有管道适配、不等SQL的本机到期循环与节点有主关闭。不假造T1 job/attempt，不换卖家/设备/模型/隐私档；真实原同步/清理回执及进程/管道join后才可能释放本机槽。参见[租赁执行模块](dev/src/client/rentalruntime/README.md)。

**SOURCE_ONLY / 未验证。** 共67项租赁测试定义均未运行，没有编译/迁移/设备验证。本机AEAD仅限GPU_RENTAL/STANDARD文本，不是网络E2E或设备所有者不可见；停止超时/回执未知保留原owner，父节点未实际join时保留OS锁/主密钥。公开SDK/模型入口、完整本人批准UI/独立ready、真实收单/付费续租、确认计量、Android租内媒体、E2E/LP及平台独立清理回执/原owner和预算释放仍待。48控制HTTP/9租赁、98规划操作/71平台表不变，已发布DDL原字节保留。全56任务222子项未收口，全部代码齐备后统一测试。

2026-11-06：进入 **R026 全量代码优先阶段（SOURCE_ONLY / 未验证）**。先补齐全部待办生产代码，再集中编译、测试和调试；[完整56项/222子项清单](dev/全量代码优先实施清单.md)分别登记代码与验收状态。已固定最新LMA v1.0.0/code65源码，并开发[Android多模态派生层](dev/src/client/android/README.md)，用于私有生图/视频执行及分块加密产物；Android控制接线、完整加密/恢复和真机验收仍在全量范围内。以下R025测试数字仅对应原R025提交，不验证当前新增源码。

Android派生源码进一步加入本机提供方页面、原前台服务/私有Binder、独立设备身份与批准配置、原号控制回执、单条进度通道、目录创建前归属登记、保守重启清理和端侧签名续租。使用逻辑与未接通边界见[Android说明](dev/src/client/android/README.md)和[LM-035—058](docs/技术开发/附录-LMA多模态派生内核与全量代码阶段.md)。8项真机边界测试目前只有源码，尚未构建/运行。 端侧还固定了“原owner先落盘再ACK”、同签名续租不重置计时、清理终态取代旧待确认进度的重放语义，均待集中验证。

原任务短执行权续签与独立失败清理恢复已有未验证源码：T1平台重核原准入后签连续revision，前向012保存原/新签名历史；013另存绑定原FAILED回执的恢复报告，原失败和REVOKED租约保留。Android按独立公钥/批准、稳定签名身份和持久revision接收续期，并定期回报。M1媒体完整准入、桌面接线及全部其余代码仍待，不据此认定媒体已闭环或GPU租赁付费续租已完成。

R025：新增原生Host会话，把本机批准、原物理显卡、原任务、加密结果仓与三协议交付接通。正文使用仅驻内存的原租约校验凭据；宿主关闭时等待worker退出并回收结果读取句柄。300项常规、6项合成ABI、3项直接真实CUDA及3项真实Host CUDA顶层用例分开记录，实际付款/平台签发仍未联调。完整平台、E2E/LP、SDK、可信usage/ACK与资金资格保持开放。见[本轮](dev/progress/R025-本轮实现与完整待办.md)及[NH规范](docs/技术开发/附录-原生宿主内核接线与输入驻留绑定.md)。

## 当前实现状态

仓库包含可运行的 **React/Taro支付宝小程序页面、React/Vite Web、共享控制逻辑及Go/PostgreSQL后端子集**，配有完整需求和技术细则。沿选定的新粗野主义，已实现市场、正式报价、本人待付款订单和提供方设备控制：配对、共享条件、停止与撤销。模型服务、完整设备执行端、内容端到端加密、真实支付和完整平台仍待完成。产品截图明确使用合成授权/卖家资格，Taro画面为H5预览；提供方控制另联调真实Windows命令程序，不代表GPU执行。

[NB-R1需求推进](docs/需求推进/NB-1.0/README.md)将[五页最终设计](dev/design/新粗野主义-v1.0/README.md)接入十辅助界面、48项需求细化、96个未执行验收场景和六项开放缺口。新售GPU按小时，LLM输入/输出分别按M token（1,000,000 token）；媒体在受控GPU租赁内执行且不另按作品收费。R003已实现NB_PRICE_1价格合同、精确计算和报价建单应用服务，R004接入身份及HTTP子集，R005加入卖家申请与挂牌版本控制；任意小时价租赁/续租/账单、可信usage和生产预算准入接线仍待完成，旧订单价版不改。

| 项目 | 证据/状态 |
| --- | --- |
| 开发基线 | 20模块 / 56任务 / 222子项 / 47约束 |
| 实施任务 | 50项进行中 · 4项待开发 · 1项条件能力 · 1项延后 |
| 最新源码轮次 | R025 · PASSED_FOR_CONTROL_AND_RELAY_SUBSET_ONLY |
| 原生测试证据 | 300项通过，仅控制/原生/转发源码子集 |
| 完整产品验收 | 80项全部未执行 |
| 源码目标 | ACTIVE |

R017接通原生文本输入和首租约内部服务：实际校验正文后以AES-256-GCM加密保存；重新核对原订单、当前scoped key/资格/同单资金和已占整笔预算，再原子取得明确FREE的原生设备资源，签发最多45秒且受原硬截止约束的首租约，连同双围栏、元数据manifest、安全事件和持久投递意图提交。原键恢复不换输入/owner、不续租；到期/撤销/未知保留原预算与资源。该加密仅保护PLAINTEXT模式落盘，不是客户E2E或提供方不可见；尚未挂载模型入口、接通实际领取/内容交付、生产密钥/独立信任、真实内核/usage/支付或LP/PE。009仅追加7列/1外键，001—008及端侧DDL原字节保留；仍34/93操作、65表。平台围栏受signed-bigint上限约束，达到上限关闭。 [EI-001–030](docs/技术开发/附录-原生输入加密与首租约原子准入.md) · [R017](dev/tests/evidence/R017-验证报告.md) · [56/222](dev/progress/R017-本轮实现与完整待办.md)。

R016首轮完整回归183通过/1失败，既有续租清理在原400ms截止内未确认，资源保留；源码/时限未改的三次独立复跑通过，但根因未确定。后续全量通过也不代表时序稳定性已验收，DEV-53继续开放。详见[开发记录](dev/tests/evidence/R016-development-attempts.json)。

历史R016新增原调用准备库：当前scoped key/原订单/同单资金事实重新核对后，将INPUT_PENDING、整笔单次预算、次数占用及安全事件在同一事务提交。原键恢复不重复占用；改参数/key冲突；取消/过期/未知保留原记录和占用。请求摘要只以版本化HMAC持久保存。前向008追加六列，001—007和端侧DDL原字节不改；仍34/93操作、65表。仅三个原生文本档位的PLAINTEXT/STANDARD；没有挂载模型入口、签发Lease/Grant或运行模型。输入就绪/资源原子准入、可信usage、真实支付、E2E和路由UI仍待。见[RI-001—024](docs/技术开发/附录-原调用准备与次数预算原子接线.md)、[R016证据](dev/tests/evidence/R016-验证报告.md)和[56任务/222未收口子项](dev/progress/R016-本轮实现与完整待办.md)。

历史R015新增已确认订单路由与标准SDK key绑定：明确原订单/同单支付引用，固定个人卖家、商品版本、模型、文本协议、价格、预算、次数上限和有效期。三个本人控制接口使已实现操作增至34/93；ResolveTx仅在key绑定范围内精确解析，同名歧义/失效/协议误配拒绝，不跨卖家兜底。007只追加5列，旧路由隔离；API启动改为核对所有内嵌迁移登记。当前只实现PLAINTEXT/STANDARD及三种native文本profile，路由不是执行或资金授权，调用签发/次数记账、真实付款、E2E和UI路由配置仍待完成。见[RC-001—022](docs/技术开发/附录-已确认订单路由与标准SDK绑定实施细则.md)、[R015实际证据](dev/tests/evidence/R015-验证报告.md)及[全部56任务/222未收口子项](dev/progress/R015-本轮实现与完整待办.md)。

R014补齐订单内部预算事务：原purpose一次预留，从已有不可变成交资格取得实际额消耗，只有已资格化零费用才释放。父订单真实更新阻止普通SQL并发和旧高隔离快照超分配。前向006新增8列，旧任意状态预留均全额保留为未核实占用，历史超额则整笔升级失败。容量不代表钱包、已付资金、路由/租约执行权或GPU释放；真实资格生产、验付和生产准入接线仍待完成。见[OBC-001—017](docs/技术开发/附录-订单预算预留与资格化消耗实施细则.md)、[R014实际源码证据](dev/tests/evidence/R014-验证报告.md)及[全部56任务/222未收口子项](dev/progress/R014-本轮实现与完整待办.md)。

R013修正原生元数据排队取消、SQL开始前误毒化、事务耗时延租及后端截止漂移。新增独立逐步骤MetadataTimeout，默认2秒、范围20毫秒—5秒，受退出绝对截止压缩；原签名租期和后端调用上限不变。相同后端映射及已持久停止阶段避免重复写；持久清理完成且内部占用释放后唤醒退出，避免轮询误判超时，不扩大截止。五项受控负向复现及中途失败均保留，当前完整回归与浏览器证据单列；CLI仍不开推理或自授资格。见[NMD-001—013细则](docs/技术开发/附录-原生元数据事务与执行截止修正.md)、[R013源码证据](dev/tests/evidence/R013-验证报告.md)、[当前双端证据](dev/tests/evidence/R013-frontend-checks.json)和[全部56任务/222子项](dev/progress/R013-本轮实现与完整待办.md)。

历史R012新增固定卖家/合同/路由的原生文本转发核：Chat Completions、无状态Responses和Messages三种JSON/SSE子集，精确字段校验、独立流终态、受限头/凭据、无重试和有界取消/截止/背压。新增21项Go用例（20项转发与1项监督竞态），累计134项；只用原生loopback合成后端与显式准入/凭据夹具，不发布付费模型入口，不代表真实SDK/内核停算/计费或内容E2E通过。前端21项TS/三目标构建按原字节摘要复核复用，双端浏览器和当前Windows节点命令重新运行。另修复清理后旧快照误判退出失败的竞态，原owner围栏与下一使用者不受影响。平台31/93操作、65表及001—005字节保持。见[历史源码证据](dev/tests/evidence/R012-验证报告.md)、[双端证据](dev/tests/evidence/R012-frontend-checks.json)、[BRC-001—024细则](docs/技术开发/附录-固定路由协议转发核心实施细则.md)和[全部56任务/222子项](dev/progress/README.md)。 字段白名单按完整名称精确相等比较，含分隔符伪字段在请求/响应负向回归中拒绝。

**R012历史补充验证：**初次R012完整回归134项通过，已发布于`694f9be`。字段补充修复仅改转发包三份Go文件，当前20项转发全部通过；其他114项只复用源码/模块/输入字节一致的不可变对照。R012末次全量复跑127项通过、7项已有短时限用例失败，串行诊断另有6项失败，全部保留。主机繁忙只是观察，尚未证明逐项根因；未放宽租约、清理或测试时限，不能声称R012补充修复后134项全量通过。失败及复用依据见上方源码报告。

新价合同把AVAILABLE_HOUR的hour_rate，或TOKEN_1M的input_rate/output_rate明确分开；每项均含整数分子/正整数分母、费用承担、佣金和取整版。360分/小时的30分钟最坏180分；80分/M输入加160分/M输出，1M输入与0.25M输出共120分。报价冻结卖家、环境、政策、价格及预算，建单复核后只进入WAITING_PAYMENT；订单、报价消费、同意审计和outbox同事务。它不代表已支付、已锁GPU或已执行。350分/小时不能舍入写进旧整数分/分钟列。

## 当前身份与HTTP使用逻辑

本机控制命令为`p11-api`，先显式配置所选开发数据库、应用身份和密钥文件并执行迁移；[完整环境变量及调用顺序](dev/repository/USAGE.md)提供步骤。命令只监听loopback，不自动启用任何测试登录、模型或支付。实际34项操作由[源码登记](dev/src/api/internal/http/routes.json)驱动，与93操作权威契约逐项核对；其余操作仍待开发。

卖家申请只到SUBMITTED，不自动授予SELLER或开售。新挂牌要求已批准地区、本人具体型号/能力及显式平台费用；修改只产生未来修订，保留已售合同。退出只停新准入，原资金和资源记录等待各自善后。当前提供方页面已接入本人配对/策略/停止撤销，完整挂牌写页面、真实审核、物理资格、执行端和受控发布仍待完成。

原生小程序显式选ALIPAY_NATIVE_NONCE_1：服务端签发32字节一次性随机证明、数据库仅存摘要，再my.getAuthCode→POST兑换→仅内存保留Bearer；重启重新授权。它不冒称客户端PKCE，不使用Math.random或时间戳。命令号由独立内存种子与HMAC计数派生，不作内容密钥。Web/H5使用WebCrypto S256、绑定Cookie/state及实际回调，兑换后会话只在HttpOnly/Strict Cookie，写操作另带Origin/CSRF；回调即删URL参数及临时证明。登录不等于KYC/卖家资格，新账号只获BUYER；未知兑换重新授权，不重发原码。

当前HTTP及页面交易止于市场查询→报价冻结→本人确认建单→读取WAITING_PAYMENT订单。未知写按账号保存原键/原参数，刷新后核对原请求；会话/角色撤销在服务端回放前再次核查，API key不能代购。尚无推理HTTP入口或付款成功处理，完整前端仍在推进。

## 提供方设备控制的实际使用逻辑

先以合格卖家本人会话创建配对，5分钟凭据只显示一次；本机生成独立Ed25519安装钥，携配对凭据提交公钥、系统、发行版、资源类型与具体型号（如摩托罗拉 X30）。登记仅到PAIRED，共享关闭。相同原登记键/原字段可恢复一个设备，不重显秘密；重新安装必须生成新钥和新配对。

设备后续以P11_DEVICE_ED25519_1签入方法、Host、精确URI、原正文摘要、幂等键、If-Match和Content-Type，时间±60秒，nonce持久去重。控制身份与客户内容加密钥分离；本项目封装不是标准HTTP Message Signatures。Go调用库提供NewClient→Prepare→Send→Close；写回执未知只按原Prepare显式恢复，每次使用新签名，不自动重试或换命令号。主人通过本人会话设置时段/单槽/磁盘和手机电量、温度、充电条件；修改须强ETag。停止/撤销先关新准入，原任务仍须执行端真实停算清理，不因心跳或断线释放GPU锁。

API使用独立P11_DEVICE_PAIRING_PEPPER_FILE，缺配置关闭配对。p11-node提供init/enroll/recover/status/heartbeat/run，秘密仅走受控标准输入；Windows本人DPAPI与Linux Secret Service保护主钥，AES-GCM日志与进程锁在发送前保存原命令。当前只报UNKNOWN、execution_enabled=false，不启动内核/监听。共享页由已审核SELLER选择系统、名称并主动确认，凭据显式显示后在本人程序使用；离开不能找回，首次丢回执只恢复安全元数据，如需另开须再确认。设置北京时间时段、整数MB与手机条件须强ETag和责任确认；保存后刷新，停止/撤销不代表已清理GPU。R010已补元数据inbox/共门闩；完整RuntimeSupervisor/实际内核、签名租赁父owner、独立平台信任发行、Linux钥库实机及内容E2E仍待完成。详见[中英使用步骤](dev/repository/USAGE.md)、[双端细则](docs/技术开发/附录-提供方双端设备管理与原请求恢复.md)及[原生代理规范](docs/技术开发/附录-原生提供方控制代理与本地恢复.md)。

## 原生执行元数据与资源归属

本人完成显式登记后，execution-init先在既有OS钥库/AES-GCM日志中保存随机锚，再建唯一SQLite库；execution-status读取原库，只输出资源状态/代次和收据数量。缺库、坏库、错误绑定不重建，每次重开都隔离上一owner。CLI不接受租约/prompt、不启动内核或付费工作，execution_enabled继续为false。

底层库依据独立批准计划及另行受信的平台Ed25519公钥核验既有Lease，原命令/完整uint64任务与资源围栏/backend映射先于外部副作用持久化。受管本地使用、任务、维护共物理摘要和本地owner代次，不能伪造租赁权；重复或未知提交只查询原请求。续约必须有完整新签名及更高修订、固定环境/合同/硬截止，绝对或单调截止、回拨均关闭执行。只有当前backend确认停算、撤权和工作区清理全项通过且owner代次相符，才允许复用；本状态机本身不证明真实停算，也未实施显存/文件/密钥删除。

SQLite只保存有限控制元数据，不含prompt/输出/媒体/内容钥，页缓存2MiB、mmap关闭、16384个4KiB页上限；它不是加密内容库。固定CGO-free依赖及内嵌第三方许可，无新增VM或模型副本。完整设备发现、平台发行/信任生命周期、真实引擎定时停止循环、租赁父会话、内容E2E和物理机性能仍待完成。[完整编号细则](docs/技术开发/附录-原生执行收件箱与资源门闩实施细则.md) · [操作与恢复](dev/repository/USAGE.md)。

## 执行监督与后端恢复

监督器只处理限定元数据，不接受prompt、路径、URL、任意参数或内容钥。按环境/能力/清单精确绑定后端，禁止失败后换引擎兜底。适配器须遵守有界context、原请求权威查询/取消和真实STOPPED语义，完整清理后再按owner代次释放。取消ACK、断网、PID消失和退出超时都不能释放资源。控制命令未知或设备停止/撤销时关闭准入，仍允许旧任务恢复。可信宿主接入为NewSupervisor → RunSupervised；CLI尚不开放付费任务或生产引擎配置。见[使用说明](dev/repository/USAGE.md)与[NSV-001—020](docs/技术开发/附录-原生执行监督与后端恢复实施细则.md)。

## 检查本机原生显卡包

先按下文准备固定原生工具链，再构建 worker、显式下载/校验研究输入并构建节点：

```powershell
python dev/tools/构建原生LLM内核.py --fetch
python dev/tools/准备真实LLM验证包.py --fetch --model-mirror hf-mirror
python dev/tools/核验原生源码.py --round R024
$meshPackage = Get-Content runtime/native-llama/preparation.json -Raw | ConvertFrom-Json
@{ package=$meshPackage.package; package_sha256=$meshPackage.package_sha256 } | ConvertTo-Json -Compress | & ./runtime/bin/p11-node.exe gpu-discover --runtime-root "$PWD/runtime"
```

使用 PowerShell 7 和 UTF-8 输入。显式 fetch 可能下载约1.2 GB固定内核/模型及额外编译器，全部留在被忽略的 runtime/。探测验证文件摘要并返回实际显卡元数据，固定标记 execution_enabled=false、qualification=NOT_GRANTED；不加载模型、不开内容服务。随后由所有者选择准确 UUID/PCI 并独立批准环境，kernel-inspect 可在不推理的情况下检查该选择。当前原生执行通过嵌入库/测试使用，节点未开放公共推理命令；正式 Host 与挂牌审批仍待接通。详见[32项身份约束](docs/技术开发/附录-物理显卡身份探测与启动绑定.md)。

## 页面截图、录屏与 GIF

![实际React Web市场与合同：明确合成授权/卖家资格/设备心跳，无真实支付或设备](dev/media/R025/screenshots/web-market.png)

![实际Taro H5发现页：不是支付宝原生容器截图](dev/media/R025/screenshots/miniapp-market.png)

![实际Taro H5提供方共享条件：具体型号、时段、磁盘和责任确认](dev/media/R025/screenshots/miniapp-provider-conditions.png)

[Web共享条件](dev/media/R025/screenshots/web-provider-conditions.png) · [撤销后状态](dev/media/R025/screenshots/miniapp-provider-revoked.png)

![实际Taro H5交易与提供方设备控制录制](dev/media/R025/recordings/miniapp-transaction.gif)

[Web操作MP4](dev/media/R025/recordings/web-transaction.mp4) · [Taro H5操作MP4](dev/media/R025/recordings/miniapp-transaction.mp4) · [Web GIF](dev/media/R025/recordings/web-transaction.gif) · [订单待确认](dev/media/R025/screenshots/web-order-pending.png) · [产品媒体来源](dev/media/frontend-manifest.json)

以上为编译源码连接真实本地HTTP/数据库的页面；合成OAuth、资格和设备心跳仅存在于测试二进制中，无真实支付宝授权、付款或设备执行。以下文档阅读器媒体单独保留来源。

![真实白皮书阅读器：全文检索与需求章节](dev/media/screenshots/whitepaper-desktop.png)

![真实技术阅读器：架构、协议和实施设计](dev/media/screenshots/technical-desktop.png)

![真实文档阅读器搜索、跳转操作录制](dev/media/recordings/readers-tour.gif)

[查看/下载 MP4 录屏](dev/media/recordings/readers-tour.mp4) · [搜索画面](dev/media/screenshots/whitepaper-search.png) · [窄屏阅读画面](dev/media/screenshots/whitepaper-mobile.png) · [媒体来源及复现](dev/repository/MEDIA.md)

阅读器录制仅展示本地检索/跳转；产品录制与文档录制分别登记，均不演示模型结果、支付成功或真机算力。

## 三种服务模式

| 模式 | 买方购买的权益 | 内容处理 | 执行与验收 |
| --- | --- | --- | --- |
| 明文模式 | 指定模型调用或受批准的媒体工作流 | 平台网关、履约卖家及已披露上游可以处理明文 | 合同约束执行，凭可信用量/结果证据验收 |
| 端对端加密模式 | 指定卖家端点处理的任务 | 买方本机网关加密、平台盲转、卖方服务解密计算并反向加密结果 | 绑定身份、认证流和买方签名回执 |
| 显卡租赁模式 | 受批准 GPU 应用环境的一段有界可用时间 | 内容权限遵循选定环境及隐私政策 | 双方就绪后形成可用计费区间，到期硬停止并确认清理 |

加密链路与隐私强度分别管理。`PLATFORM_BLIND` 对平台隐藏正文，执行设备仍需处理明文。本地防护提高初级、中级用户通过普通界面、文件、日志、API、抓包读取的门槛，不承诺抵御高级内存/GPU 提取或完整系统接管。`ATTESTED_CONFIDENTIAL` 是独立条件能力，必须取得真实完整硬件路径证据，目前关闭。

## 请求转发与标准接口

规划的数据面支持 **OpenAI Chat Completions、OpenAI Responses、Anthropic Messages**，以及逐项获准的媒体、音频接口子集。兼容档位明确模型、字段、工具调用、流事件和限额；不支持的语义明确拒绝，不悄悄丢字段。

```text
明文：
应用 / 标准 SDK → 平台 Sub2API 类网关
                → 合同确认的卖方适配器 → 原生内核 / 授权上游

加密：
应用 / 标准 SDK → 买方本机或已配对可信局域网网关
                → 平台密文中转 → 卖方私有网关 → 原生 worker
结果           ← 本地认证解密 ← 密文中转 ← 卖方加密
```

路由配置绑定实际卖家、不可变合同、模式、模型/工作流、预算和期限。标准 SDK 不需要私有必填 JSON 字段；没有确认路由时，不默认明文或自动购买算力。同一订单最多一次在同卖家已披露合格设备内重派；跨卖家须买家确认新交易。

明文核心计划复用或改造 Sub2API 类服务，先冻结源码版本、许可与依赖；账户池、跨卖家轮换、钱包收费和内容遥测不能绕开 C2C 合同。加密链路的买卖双方均运行本地转发内核，平台不能接管解密。详见[协议网关细则](docs/技术开发/07-统一协议网关与Sub2API改造.md)。

## 算力提供方运行什么

| 提供方 | 规划在本机运行的内容 | 内核替换边界 |
| --- | --- | --- |
| Windows/Linux 隐私 LLM | 原生管理服务、嵌入 llama.cpp C API 的 C++ worker、受控管道 | 核准内核/模型/模板/后端版本，隐私路径不经过明文 HTTP 推理端口 |
| Windows/Linux 兼容 LLM | LM Studio CLI（lms）、llmster、实际推理 runtime | 三层分别版本化；兼容成功不自动获得本地隐私资格 |
| Windows/Linux 媒体 | 完整原生 ComfyUI、PrivacyBridge、图像/视频/音频/3D 能力包 | 提供方明确确认，有限节点/依赖白名单，暂存验证、排空后切换 |
| Android | 固定 LMA 源码二开、Java/Kotlin 基座及内部 JNI 推理桥 | 可执行代码随受签 APK 更新；模型独立下载，不任意热加载可执行代码 |

提供方决定是否共享、资源和时段上限、可用内核、安装授权及挂牌价格。调度器只在已同意资源与买方接受的合同范围内选执行端。提供方界面展示资源、组件版本、任务阶段、收益及停止控制；隐私任务不通过普通 UI、历史或日志 API 展示 prompt 和结果。显卡、手机支持仍是开发目标，尚未取得真实设备验收。

## 端对端加密技术方案

当前候选为 libsodium sealed box 封装每对象流钥，`secretstream_xchacha20poly1305` 认证顺序记录，独立 Ed25519 签名绑定端点身份和上下文。库版本、语言绑定、跨端黄金字节向量及独立评审尚待完成。sealed box 本身不认证发送者，必须另核签名和独立可信端点身份。

1. 先确认实际卖家、接收身份/公钥版本、环境及合同，披露首次信任过程。平台同时给公钥和指纹不能充当独立核验。
2. 建立绑定 order/job/attempt/token/recipient 的 `INPUT_PENDING/PREPARED` 上下文，此时无执行权、不锁 GPU。
3. 买方加密输入，平台仅转密文及必要路由信息。输入、资金、许可和容量均通过后，才签发执行租约。
4. 卖方同时检查任务 token 与物理资源锁代次，在受控原生路径解密并调用获准内核。
5. 结果首次落盘前即加密；买方认证、解密并签名接受/拒绝。GPU 清理释放后可继续补传合法密文，交付恢复不产生新执行权。

`BINARY_STREAM_1` 候选格式为有界流头与顺序认证记录（`uint32be 长度 + uint64be 序号 + 密文`）。明文记录最多 64KiB，包含 8 字节内部头；单流各阶段共享 4MiB 缓冲预算。这些是设计约束，不是性能实测。业务 `END` 自身使用 `TAG_FINAL`，断开连接不代表成功结束。恢复只重传原密文，不盲目重跑推理。

仅加密任务数据，模型保留只读、mmap 兼容的原生加载路径，不引入虚拟机、RAM 盘或常驻第二份模型。随机读取使用完整对象核验后的独立认证本地分段，不在一个 secretstream 中任意 seek。实施权威为[完整加密协议](docs/技术开发/08-端到端加密协议与密钥实现设计.md)和[低开销本地方案](docs/技术开发/附录-低开销隐私执行完整方案.md)。

## 合同、调度与资金逻辑

- 报价和订单冻结买卖双方、挂牌版本、设备集合、内核环境、能力/协议档位、价格、平台费、预算、期限和验收政策。
- 同一物理 GPU 的全部内核和模式共用资源门闩；任务围栏与跨任务资源代次分开、持久且单调递增。租赁子任务不释放父会话锁。
- 取消、超时或断线后，必须实际停算和清理确认才能复用设备。旧交付回执不能清理新的资源所有者。
- 金额使用有界整数分及有理累计计价，不对每个流块重复向上舍入。结果接受、消费证据、记账和卖家结算分别成立。
- 资金操作保留原业务号。未知状态按原号查询，不盲目新建；通用后台任务只接受批准的查询、清理和通知。

支付设计沿用支付宝黑客松 Machine Pay/A402：预下单、支付挑战、买方付款、凭据验付后才授权交付。普通 OpenAI/Anthropic SDK 不会自动支付 `402`，需要小程序/Web 或明确具备支付能力的本地程序承接。个人卖家准入、服务注册、抽佣、退款及结算能力仍须渠道单独确认；当前未创建真实交易或证明 C2C 结算资格。详见[支付细则和带日期的官方来源](docs/技术开发/13-支付退款账务与渠道结算.md)。

## 构建并使用当前前端

使用原生Node22.14.0/npm10.9.2，从克隆根执行；依赖、编译产物和缓存只在runtime。

```powershell
python -X utf8 dev/tools/前端开发.py bootstrap
python -X utf8 dev/tools/前端开发.py check
python -X utf8 dev/tools/前端开发.py test
python -X utf8 dev/tools/前端开发.py build
```

支付宝原生产物在runtime/frontend/builds/miniapp-alipay；H5在miniapp-h5，Web在web。原生构建须显式配置P11_FRONTEND_API_BASE及实际应用身份，空地址阻止登录；Web/H5空地址使用同源控制面。登录→选个人卖家/型号/模式→填用量预算→取正式报价→主动确认合同→等待付款。回执未知刷新后点击“核对原请求”，不换参数或新下单。共享页可操作本人配对/策略/停止撤销；资格/挂牌只读，付款关闭。见[双语前端使用说明](dev/src/frontend/README.md)。

实际本地联调可在构建后运行下列原生数据库验证命令；Go测试二进制临时提供合成OAuth/资格/设备心跳及编译页面，自动截图录制、验证原请求恢复，并停止浏览器/数据库。该夹具不能用于真实开售；Taro H5不代表真机通过。

## 运行当前已有内容

以下命令在克隆根目录执行。原生下载和数据库验证入口目前面向 **Windows amd64**；固定文档 wheel 推荐 **Python 3.13**。Node.js22.14.0/npm10.9.2用于当前前端、阅读器与录制。所有下载、缓存和临时数据库留在 `runtime/`。

```powershell
git clone git@github.com:copypasteltd/Token-Share-Mesh.git
cd Token-Share-Mesh

# 固定文档依赖、重建、结构核验
python -X utf8 dev/tools/文档工具.py bootstrap
python -X utf8 dev/tools/文档工具.py build
python -X utf8 dev/tools/文档工具.py check

# 本机真实阅读器；Ctrl+C 停止
python -X utf8 dev/tools/预览文档.py --port 8765
```

打开 `http://127.0.0.1:8765/`，按需求编号或关键词检索并跳转章节，也可直接打开生成的 HTML。预览只读公开文档，不开放 `runtime/`、`.git` 和目录列表；这属于本地文档阅读入口。

```powershell
# 显式下载固定原生工具，不安装系统数据库服务
python -X utf8 dev/tools/获取原生工具链.py
python -X utf8 dev/tools/原生开发.py mod download

# 临时 loopback PostgreSQL → 真实测试 → 确认关闭
python -X utf8 dev/tools/核验原生源码.py --round R017
python -X utf8 dev/tools/原生数据库验证.py --round R017
python -X utf8 dev/tools/核验前端源码.py --round R017
python -X utf8 dev/tools/整理原生验证证据.py --round R017
```

以上检查显式选择R017，保留历史记录；完整回归将核心、Web、H5分为三个独立进程，双端各用独立迁移并删除的临时数据库，须204个唯一顶层用例及全部双端子场景通过；严格整理器遇本轮失败即拒绝。150ms短租约记录实际零提交安全拒绝或单次有界提交分支，不扩大租约或元数据预算，旧R012补充工具不能替代R017全量验证。前端先构建，原生二进制先编译，再运行数据库联调。直接运行 `go test` 而未配置数据库时，数据库场景会明确跳过，不能当原生集成通过。Linux admin/API/node命令仅交叉编译，尚无Linux运行或GPU验收结论。对明确选择的PostgreSQL17，可用`P11_DATABASE_URL`环境变量运行`migrate`、`check-schema`，见[详细使用及恢复说明](dev/repository/USAGE.md)。

可选专项：`python -X utf8 dev/tools/原生数据库验证.py --round R017 --suite route`、`--suite budget`或`--suite execution`。它们独立输出`R017-route-*`、`R017-budget-*`或`R017-execution-*`，不能替代完整204项回归或产品验收。

## 买卖双方未来使用逻辑

**买方：**选择卖家/能力 → 确认模式、隐私、价格及限额 → 接受不可变报价/订单 → 完成授权支付 → 配置合同路由和 SDK → 执行任务或租赁 → 认证并接受结果 → 按最小必要证据处理售后。加密任务发送正文前须先安装、配对本地网关。

**卖方：**入驻 → 配对设备 → 同意内核/模型/节点和资源政策 → 通过对应能力/许可核验 → 自主挂牌定价 → 开启接单 → 查看阶段、资源及收益 → 退出或换内核时停新单并排空。Android 另受本人同意、充电、网络、温度和前台生命周期约束。

以上为已规格化的用户旅程，对应实施项完成并取得证据后才可真实使用。

## 仓库组织

```text
README.md / README.zh-CN.md       英文与中文完整入口
CHANGELOG*.md                    同步更新说明
dev/src/go.mod                   单 Go 模块
dev/src/api/cmd/p11-admin/        原生迁移/检查命令
dev/src/api/cmd/p11-api/          原生本机身份/控制接口
dev/src/api/internal/http/       34操作注册与鉴权适配
dev/src/internal/                数据库、密钥、计价、市场、报价订单、幂等与任务
dev/src/shared/                  ID、安全错误、时钟、金额
dev/src/tests/integration/       真实 PostgreSQL 测试
dev/planning/ + dev/contracts/   人工细则源及生成的56任务清单
dev/modules/ + dev/docs/         20模块细则、222开发子项
dev/progress/                    每轮实现表和完整待办快照
dev/tools/                       原生、文档、媒体及仓库工具
dev/repository/                  双语补充指南及README人工模板
dev/media/                       真实截图、MP4、GIF及来源
dev/src/frontend/ + miniapp/ + web/  共享TS及双端页面源
dev/src/client/                 原生控制CLI、日志、系统钥库及协议
dev/licenses/                    当前Go与前端依赖许可
docs/白皮书/                     完整需求及离线阅读器
docs/技术开发/                   架构、协议、SQL及离线阅读器
scripts/                        既有权威文档生成器
runtime/                        本机数据、工具、模型、缓存，不入Git
```

支付宝小程序使用 React + Taro，Web 使用 React + Vite；桌面采用原生进程，Android 基于真实 LMA 二开。本地 Docker、WSL、QEMU/虚拟机、Android 模拟器均不使用。服务器部署、公网 HTTPS、运维与可观测性工程明确延后。

## 后续开发与同步

遵守[贡献约定](CONTRIBUTING.md)和[更新同步流程](dev/repository/SYNCHRONIZATION.md)。每轮维护 README 人工模板、中英更新说明及全部 56 项进度，重建受影响规范；界面或使用逻辑变化同步更新真实媒体；核验后提交并推送配置的 `main`，不强推覆盖其他贡献者历史。

已执行迁移和内容寻址文件按原字节检出，`.gitattributes` 防止换行转换破坏摘要；后续迁移只能新增版本。运行数据、秘密、下载内核/模型及编译产物不入库。第三方许可证单独登记，不据此推导上游 API 或模型转售资格。

## 完整文档入口

- [开发细则总表及编号约束](dev/开发细则总表.md)
- [完整白皮书导航](docs/白皮书/00-阅读导航与需求基线.md)
- [技术开发导航](docs/技术开发/00-技术文档导航与实施基线.md)
- [系统方案](dev/repository/SYSTEM_DESIGN.md)
- [使用指南](dev/repository/USAGE.md)
- [演示媒体](dev/repository/MEDIA.md)
- [实施证据及全部待办](dev/progress/README.md)

## R026 ComfyUI source checkpoint / 源码检查点

R026新增[CE-001—036](docs/技术开发/附录-ComfyUI完整环境安装与原节点登记源码.md)：独立签名/本人许可节点同意、固定完整目录、有限节点依赖、有界ZIP安装/全树复核、原节点AEAD登记、原物理维护共槽切换和五项本机管理入口源码。官方ComfyUI固定v0.44.0/2c75dc1b379a59e0880619d029607af5169a62ef，尚未制作完整实际运行包；31项新测试定义全部未编译/运行。没有ComfyUI媒体执行/首写加密/租内接线或资格/性能结论。RN-110/67租赁测试、全部56任务222子项保持开放，代码齐备后统一验证；无SQL变更/迁移。

## R026 MW-001—044 私有媒体源码继续 / Private media source

R026新增[MW-001—044](docs/技术开发/附录-ComfyUI私有媒体执行与本地加密源码.md)：固定原生私有Comfy执行器、GPU UUID/PCI复核、有限配方、PNG/分片MP4/PCM WAV/几何GLB编码、原锚/加密预登记/分块GCM及Go一次原scope凭据/私有帧源码。44项新测试定义未编译/运行；正式原宿主启动器/租内媒体/完整运行包/公开交付/低权限/E2E与性能仍待。CE31/RN67及全部56任务222子项仍未收口，代码齐备后统一验证；本次无SQL变更。

## R026 CH-001—036 原环境与宿主源码继续 / Original environment and host source

R026新增[CH-001—036](docs/技术开发/附录-ComfyUI原环境持有与本机进程接线源码.md)：原Comfy环境运行持有、固定原生进程/三管道、PIPE_2准备/一次原授权ACK/单调截止和原ProviderRental准备接线。29项新测试定义未编译/运行；CH-033—036正式租内媒体Backend、认证工作区/恢复清理、公开交付、完整包/低权限/E2E、独立ready/计量/付费续租/平台释放仍待。全56任务/222子项开放，无SQL变更、迁移或真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

## R026 WS-001—030 原媒体工作区与结果托管源码 / Original media workspace and custody source

R026新增[WS-001—030](docs/技术开发/附录-租内媒体工作区与结果托管源码.md)：原租赁媒体工作区/native003元数据预留、原节点目录持有/退役删除/清理专用恢复、认证RAM媒体输入、专用子调用适配器和结果钥托管/读取撤销。23项新测试定义均未编译/运行；公开SDK、完整媒体会话监督/独立停工对账/ready/续租/可信水位/平台释放、完整实际包/低权限/E2E/性能仍待。全56任务/222子项开放，只登记native003源，未迁移/真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

## R026 MS-001—036 原媒体会话监督与停止回收源码 / Original media-session supervision source

R026新增[MS-001—036](docs/技术开发/附录-原租赁媒体会话监督与停止回收源码.md)：原节点持有的本机媒体会话监督/独立单调截止、真实Comfy叶子、一次原授权/单份输入及实际join、先停工后回收、两类会话共关闭、原媒体结果保留/撤销和本机会话清理CAS源码。27项新增测试定义均未编译/运行；公开媒体SDK/最终ACK、双方ready/可信小时水位/付费续租/平台资金释放、独立物理停工恢复及完整实际运行包/低权限/E2E/性能仍待。全部56任务222子项开放；本次无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，源码检查点不是开发轮完成。

## R026 MG-001—036 原租赁媒体入口与加密缓存源码 / Original-rental media gateway source

R026新增[MG-001—036](docs/技术开发/附录-原租赁媒体兼容入口与加密缓存源码.md)：原租赁本机STANDARD媒体入口、Images/明确旧版Videos/WAV speech/Responses资产映射、严格请求/独立scope、AES-GCM暂存/原HMAC幂等/提交前缓存配额、完整认证结果后加密缓存/本人单Range和原节点真实join源码。37项新增测试定义均未编译/运行。公开SDK/网络监听/E2E媒体传输/最终ACK、双方ready/可信小时计量/付费续租/物理停工对账/平台资金释放、完整实际配方/低权限/性能仍待。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，本次不是开发轮完成。

## R026 MP-001—040 原支付边界与凭证恢复源码 / Original-payment boundaries and recovery source

R026新增[MP-001—040](docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md)：实际个人seller原支付范围/双公钥pin、原生RSA2 precreate/verify及有界A402、严格原Payment-Proof/AES-GCM/原生密文工件、付款单调/迟到实付/资金资格/退款累计和原范围对账源码。49项新测试定义全部未编译/运行；合成签名夹具已按固定标准库的双结果接口修正惰性初始化。平台支付事务/同事务outbox/唯一消费/已核原签名回包归档/秘密与授权注册撤销、本人HTTP/SDK/PayLauncher、独占宿主及持久原凭据恢复worker、真实退款/到账/佣金/对账单与可信usage/小时水位/账务仍待。尚无真实个人收单资格或渠道验收，不开放收费。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PT-001—040 支付事务与原凭据恢复源码 / Original-payment transactions and recovery source

R026新增[PT-001—040](docs/技术开发/附录-MachinePay支付事务与原凭据恢复源码.md)：原个人卖家支付/PAY意图/上下文/outbox事务、独立审核四证/销售开关、提交后一次precreate、完整签名envelope与独立归档钥环、同事务receipt/payment/channel/outbox、原Proof密文/QUERY/专用job、原capability过滤/generation恢复与实际调用关闭源码。新增前向016/DATA072—074，当前源码98规划操作/74平台表/48控制HTTP；16项新测试定义未编译/运行，SQL未迁移。正式API/worker宿主/秘密注册轮换、本人HTTP/SDK/A402/PayLauncher、原可执行资金/退款/设备/截止准入、完整退款/到账/佣金/对账单/付费续租/可信计量接受账务与真实资格仍待。全部56任务222子项开放；完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PH-001—040 原生支付宿主与本人接口 / Native payment host and owner HTTP source

R026新增[PH-001—040](docs/技术开发/附录-MachinePay原生宿主与本人支付接口源码.md)：原生显式注册/独立秘密/双钥环、有界文件与原scope、专用恢复和到期原退役宿主、实际join后关闭、既有本人支付create/get两个HTTP及正式API/worker入口源码。当前50控制HTTP/98规划/74平台表，无SQL变更；12项新测试定义及既有全部R026源码均未编译/运行。SDK/Proof/A402/实际PayLauncher、原资金唯一消费/当前退款设备截止准入、完整渠道退款到账佣金对账/续租/可信计量接受账务与真实资格仍待。全部56/222开放，完整生产代码/实际接线/测试源码后统一验证；本次不是开发轮完成。

## R026 GF-001—040 原订单资金分配与当前准入 / Original allocation and current admission source

R026新增[GF-001—040](docs/技术开发/附录-原订单资金唯一分配与当前准入源码.md)：原订单唯一资金分配DATA075/前向017、原验签后独立元任务和原子READY/outbox、当前主体四证/gate/退款/期限及路由/小时租赁/密钥三消费者源码。当前50控制HTTP/98规划/75平台表；14项新增测试定义未编译/运行，017未迁移。当前仅显式零费用档；旧正向付款标记夹具升级、SDK/Proof/A402/实际PayLauncher、完整费用退款到账佣金对账/付费续租/可信计量接受账务和真实资格仍待。全部56任务222子项开放，完整生产代码/实际依赖接线/测试源码后集中验证；本次不是整轮完成。

## R026 CK-001—040 原付款挑战与双端恢复 / Original checkout challenge and recovery source

R026新增[CK-001—040](docs/技术开发/附录-原订单付款挑战与双端恢复源码.md)：原卖家当前付款选项、原订单唯一付款查找、原402挑战、单Proof头提交/恢复五接口，React/Taro与React/Vite原订单付款页、安全元数据journal和会话代次隔离源码。当前55控制HTTP/103规划/124 schema/75平台表；26项新增测试定义未编译/运行，无SQL变更或迁移。真实获准PayLauncher/小程序付款能力、SDK付款前原买方授权及数据面重试、跨端回调恢复、完整费用退款到账佣金对账/付费续租/可信计量接受账务、旧正向夹具与真实资格仍待。当前端未安装获准PayLauncher，付款唤起按钮保持关闭。历史截图/GIF不能证明本次新页面；按全量代码后集中验证要求暂未重录。全部56任务222子项开放，本次不是整轮完成。

## R026 RF-001—040 原退款适配与加密归档 / Original refund adapter and encrypted archive source

R026新增[RF-001—040](docs/技术开发/附录-原退款协议与渠道恢复源码.md)：独立条件原退款profile/原意图、原生RSA2退款及原号查询、提交前UNKNOWN/3秒提交及10秒查询准备/generation/成功保持、完整原签名回执AES-GCM归档源码。refund_fee按整笔累计额处理，签名提交本身不能确认本次部分退款；原号查询完整归属及明确成功才记金融事实。32项新增测试定义未编译/运行，103规划/124 schema/75平台表/55控制HTTP不变，无SQL变更/迁移。默认Machine Pay仍仅precreate/verify；真实原交易退款资格、持久累计锁/提交水位/任务、退款host/worker/HTTP和完整费用/佣金/到账/对账链继续待补。CK真实PayLauncher与SDK付款前授权/数据面恢复、GF031旧正向夹具及全56任务222子项继续开放。先完整源码/实际接线/测试源码，再集中验证和重录媒体；本次不是开发轮完成。

## R026 RT-001—040 原退款事务与宿主恢复 / Original refund transactions and native host recovery source

R026新增[RT-001—040](docs/技术开发/附录-原退款持久事务与宿主恢复源码.md)：原退款服务/独立当前未消费价款审批、原实付解密后RSA重验、执行清理/预算/累计守恒、同事务原退款意图/渠道/job/outbox/幂等和提交前UNKNOWN、原号恢复/双代次及原生宿主可选配置源码。新增018及DATA076/077，当前103规划/124 schema/77平台表/55控制HTTP；23项新测试定义未编译/运行，018未迁移。当前未消费价款分支不代替完整含费/已赚取价款冲销/佣金/续租/到账对账；公开退款API、审批工作台/双端售后、独立复核重试、真实原交易资格及CK/GF等仍待。全部56任务222子项开放；先完整生产源码/实际接线/测试源码，再集中验证和重录媒体。本次不是开发轮完成。

## R026 RA-001—040 退款申请与双端审核 / Refund applications and independent review source

R026新增[RA-001—040](docs/技术开发/附录-退款申请独立审核与双端售后源码.md)：原买家申请/双方查询、当前独立金融审核和原退款同事务批准、拒绝/协调撤销、七项控制HTTP/同原生宿主、Taro/React售后与Web审核台、安全原请求恢复和会话代次源码。019/DATA078仅源码，当前108规划/128 schema/78平台表/62控制HTTP；32项新测试定义未编译/运行，019未迁移。申请不是批准/渠道结果；完整费用冲销/佣金/续租/到账结算对账、独立复核重试/历史导入、完整争议举证/运营生命周期、CK/GF与真实资格仍待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 DA-001—040 交付签收与可信账务 / Original delivery, independent usage and billing source

R026新增[DA-001—040](docs/技术开发/附录-交付签收独立计量与镜像账源码.md)：原交付/本地签名报告恢复、当前原买家唯一签收与取消、独立计量核验、整单有理累计费用/佣金差额、同事务成交资格/原预算/追加镜像账，六既有控制HTTP/同原生宿主及Taro/React暂计账单源码。020/DATA079—081仅源码，当前108规划/137 schema/81平台表/68控制HTTP；42项新增/扩展测试定义未编译/运行，020未迁移。实际结果传输/本地签收程序、独立计量生产端/真实资格、同卖家重派/E2E换端/媒体/持久超时/争议、完整费用冲正/续租/到账对账、历史恢复、CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 DC-001—045 原结果传输与本地接收 / Original result transport and local receipt source

R026新增[DC-001—045](docs/技术开发/附录-原结果分块传输与本地接收源码.md)：PLAINTEXT/STANDARD原结果分块AEAD保存/完整核验、原提供方上传与原状态恢复、当前买家session绑定短时只读授权、原生加密接收和明确导出、React/Taro与Web显式本地核对签收、取消拒绝/过期退役及七HTTP源码。021/DATA082—084仅源码，当前115规划/150 schema/84平台表/75控制HTTP；40项新测试定义未编译/运行，021未迁移。平台能解密此档内容，不是E2E盲转；SDK/提供方守护编排、独立计量生产/真实资格、E2E/媒体/同卖家重派/持久超时、完整费用冲正/续租/到账对账、历史恢复与CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 SI-001—040 标准SDK原订单入口 / Original native SDK ingress source

R026新增[SI-001—040](docs/技术开发/附录-标准SDK原订单文本入口源码.md)：三协议非流式原生JSON入口、原请求幂等、同原订单/预算/加密输入/首次租约事务、原API key只读结果/完整校验、有界等待/并发和可选原生宿主实际join源码。31项新测试定义全部未编译/运行。115规划控制操作/150 schema/84平台表/75控制HTTP不变，另有3个数据面入口；无SQL或迁移。实时SSE/提供方常驻编排、SDK付款前授权/获准PayLauncher、E2E/媒体/独立计量/真实资格、持久签收超时/争议、完整结算对账及CK/GF仍待。全部56任务222子项保留，按CF-01—05先完整生产源码/实际依赖/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 PD-001—045 原生提供方常驻编排 / Original native provider orchestration source

R026新增[PD-001—045](docs/技术开发/附录-原生提供方常驻接单与签名续期源码.md)：原生host-run常驻接单、独立本地批准/GPU维护预热、冻结内核和逐原manifest绑定、单控制owner/实际本地资源心跳、原进度回执/签名续期、原RECEIVE与当前摘要分离、原结果上传/清理及READY和原清理ACK后本地缓存退役、关闭实际join源码。31项新测试定义全部未编译/运行，1项历史定义改名。115规划控制操作/150 schema/84平台表/75控制HTTP及3个SDK数据面入口不变，无SQL或迁移。当前仅PLAINTEXT/STANDARD原生文本；其他内核守护编排/实时SSE/E2E/媒体/独立计量与真实资格、SDK付款前授权/获准PayLauncher、原空claim版本恢复/旧进程托管/容量轮换/崩溃密文回收、同卖家重派/持久超时/争议、完整结算对账和CK/GF仍待。全56任务222子项保留；CF01—05要求全量生产接线及测试源码后集中验证/重录媒体；本次不是开发轮完成。

## R026 KE-001—050 端点密钥与签名密文流 / Endpoint keys and signed cipher source

R026新增[KE-001—050](docs/技术开发/附录-端点密钥与签名二进制密文流源码.md)：固定libsodium/JCS依赖、原OS秘密根/单写者AEAD密钥库、分用途钥与八项元数据CLI、独立pin/原轮换回执恢复/撤销及join、签名BINARY_STREAM_1/加密END/仅密文摘要清单/无钥结构检查、原双方用途组合/完整输入屏障/同库预检/独立传输期限源码。31项新测试定义未编译/运行，依赖工具未调用。新增独立未发布envelope Schema，115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。平台E2E授权/盲转持久化及原密文补传、本机SDK/实际Host/LOCAL_SEGMENTED_1、Android JNI/媒体/有界重排、原签收/独立计量及真实资格仍待；不能称完整可用或合格E2E。全部56任务222子项继续保留，先完整生产接线/测试源码再集中验证和重录媒体；本次不是开发轮完成。

## R026 IC-001—050 原密文托管与不可变补传 / Original cipher custody and retry source

R026新增[IC-001—050](docs/技术开发/附录-原密文托管与不可变补传源码.md)：原OS根/单写者AEAD密文托管、完整预留/WRITING先于加密生产、READY原清单重放/中断不重加密、原签名对象完整检查/原字节范围补传、无私钥副本公钥用途与撤销、串行过期清理/满双槽仍可取消/实际join、父节点双owner先同时取消、四原生组合API/三元数据CLI源码。26项新测试定义未编译/运行，含4项独立native-tag组合。本地托管不是LOCAL_SEGMENTED_1、私有END/执行/签收/可信usage；平台E2E原授权与无钥持久化/真实网络恢复、SDK/Host私有执行/Android JNI/媒体/全局4MiB背压重排/独立计量与真实资格、未知替换残留显式恢复仍待。115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。全56任务222子项保留，先完整生产接线及测试源码再集中验证/重录媒体；本次不是开发轮完成。

## R026 ER-001—050 账户设备公钥目录 / Account and device public endpoint directory source

R026新增[ER-001—050](docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md)：ER补入公共公钥/轮换验签隔离、原账户设备绑定与历史key用途占用、当前角色和设备证明、原请求引用重放后查当前、连续无分叉轮换/明确版本撤销、本人有界列表和原C2C订单发现、六HTTP及同DB原生宿主接线、客户端AEAD原意图/原证明发布和五元数据CLI源码。022/DATA085—086仅源；当前121控制规划/158schema/86平台表/81控制HTTP及3个SDK入口。账户登记不是独立信任、内容私钥持有或执行/资金/密文通道授权；旧明文租约不放开。平台E2E grant/无钥持久化/SDK与实际Host私有推理/独立信任及本机配对UI/JNI/媒体、全局4MiB流控/有界重排/LOCAL_SEGMENTED_1/独立计量/原签收与真实资格、过期或丢钥显式恢复/未知文件残留恢复和全部其余56/222生产接线继续待。测试源码未编译运行、022未迁移；同一R026全量代码及测试源码齐备后集中验证，不是开发轮完成。 本次35项新测试定义未执行，其中2项独立native组合；无新截图或录屏。

## R026 BT-001—050 原订单密文授权与无钥转发 / Original order blind transfer source

R026新增[BT-001—050](docs/技术开发/附录-原订单密文授权与无钥转发源码.md)：BT新增公开密文格式隔离、原C2C资金/预算与指定双方公钥的原调用准备、原签名清单/32KiB原密文分块/32块窗口补传、逐块完整opaque检查/原字节读取/撤回与原生有界清理、九HTTP及同DB实际宿主源码。023/DATA087—089仅源；当前130控制规划/170schema/89平台表/90控制HTTP及3个既有SDK入口。READY只证明原签名密文结构；不授予GPU/执行/私有END/签收/可信usage，不释放原预算。OUTPUT因独立E2E租约/Host未齐备关闭。实际E2E资源租约和私有推理/SDK受控入口/独立信任配对UI/JNI/媒体、LOCAL_SEGMENTED_1、全局4MiB流控重排、原签收和独立计量、过期丢钥与未知文件显式恢复/真实资格及全部56/222其余生产接线仍待。同一R026所有代码与测试源码齐备后集中验证；本次不是开发轮完成。 本次27项测试定义含2项native组合，全部未编译运行；没有新截图/录屏。

## R026 BE-001—050 加密执行租约与私有输入准入 / Blind execution admission source

R026新增[BE-001—050](docs/技术开发/附录-加密执行租约与私有输入准入源码.md)：BE新增独立E2E manifest/本机批准、原物理门闩原子签发/领取/恢复、45秒顺序追加续期/停止隔离/原代数清理、完整私有输入一次能力/公开撤销监听、原Supervisor与llama.cpp专用提交桥及四HTTP同Service宿主源码。024/DATA090—092仅源；当前134控制规划/176schema/92平台表/94控制HTTP及3个既有SDK入口。条件性租约仍要求私有AEAD/END/本机政策；清理不释放原预算或证明usage/接受。常驻E2E Host命令日志/恢复/配置CLI、私有输出/delivery/签收、SDK本机入口/JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量、显式密钥/未知文件恢复和其余56/222生产接线仍待。同一R026全量生产接线和测试源码齐备后集中验证；本次不是开发轮完成。 本次26项新测试定义含3项native组合，均未编译运行；没有新截图/录屏。

## R026 BO-001—050 原密文输出交付与本地读取回执 / Original blind output delivery source

R026新增[BO-001—050](docs/技术开发/附录-原密文输出交付与本地读取回执源码.md)：BO新增原E2E输出预留/独立有界输送、完整密文封存后的真实asset/envelope/delivery原子登记、私有完整消费/独立receipt签名及原字节最终登记、三项同Service HTTP源码。025/DATA093—094仅源；当前137控制规划/179schema/94平台表/97控制HTTP及3个既有SDK入口。读回执不是业务接受或可信usage；不释放原预算、不延长计算；旧验收路径关闭。常驻E2E Host命令日志/恢复/CLI和输出排空/三协议、SDK本机入口/买方回执持久命令日志、JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量与正式接受、显式密钥/未知文件恢复及全部其余56/222生产接线仍待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次27项新测试定义含6项native组合，全部未编译运行；无新截图/录屏。
