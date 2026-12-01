# System design / 系统方案

R026继续补齐[小时租赁源码 RN-001—110](../../docs/技术开发/附录-小时租赁授权与累计计量源码细则.md)：原本机批准/加密journal/共享物理门闩/串行inbox之外，新增独立原grant认证、三标准文本协议预检、仅驻内存的随机AES-GCM一次输入、租赁专用llama私有管道适配、不等SQL的本机到期循环与节点有主关闭。不假造T1 job/attempt，不换卖家/设备/模型/隐私档；真实原同步/清理回执及进程/管道join后才可能释放本机槽。参见[租赁执行模块](../src/client/rentalruntime/README.md)。

**SOURCE_ONLY / UNVERIFIED.** All 67 rental test definitions remain unexecuted; no compilation, migration, model/GPU/phone run occurred. This RAM AEAD covers GPU_RENTAL/STANDARD text and provides neither network E2E nor provider blindness. Unknown stop/cleanup retains the original owner; unjoined shutdown retains the node lock/master key. Public SDK/model listeners, owner approval UI/independent readiness, real acquiring/paid renewal, confirmed metering, Android rental media, E2E/LP and platform cleanup/budget release remain open. Counts stay at 48 control/nine rental HTTP handlers, 98 planned operations and 71 platform tables. Published DDL bytes are unchanged. All 56 tasks/222 steps remain open until full-scope code precedes batch validation.

## R021 · 原生 C API worker 与受限管道

本轮增加可替换的 llama.cpp 原生 C++ worker 与 Go InputAdapter：独立本机批准包/模型/模板及逐文件摘要；三文本请求严格映射到同一模型模板与真实 tokenizer；受限匿名内容管道、独立取消、两个64KiB输出缓冲及原 owner 一次提交。模型权重可复用，每任务同步、清KV并释放上下文后才发原清理回执；进程退出保持 UNKNOWN。

`本机批准包 → 独占资源准备 → Open暖机 → 可信HostKernel注册 → 原ticket.Start → 授权sink读取 → native同步清理 → 原凭证投影`。当前节点CLI执行仍关闭；对外输出/SSE/ACK、可信usage、真实模型/GPU、独立低权限服务、E2E、LM Studio兼容内核及其他设备路线继续待验。合成 C ABI 动态库测试证明实际进程接线，不证明真实推理或LP等级。

[42条内核约束](../../docs/技术开发/附录-原生LLM受限管道与可替换worker.md) · [本轮证据](../tests/evidence/R021-验证报告.md) · [全部56任务与222子项](../progress/R021-本轮实现与完整待办.md)。原R016/R019/R020时序与归档限制继续保留，最终交付目标ACTIVE。

## R021 · Native C API worker and bounded private pipes

This round adds a replaceable llama.cpp C++ worker and Go InputAdapter. Locally approved pack/model/template hashes control loading; three strict text profiles preserve their semantics before the approved chat template and actual tokenizer. Directed anonymous content pipes, a separate cancellation pipe, two 64-KiB output buffers and original-owner once-only submission bound execution. Model weights are reused; each task synchronizes, clears KV and frees its context before its original cleanup receipt. Process exit remains UNKNOWN.

`Owner-approved pack → exclusive resource preparation → Open/warm-up → trusted HostKernel → original ticket.Start → authorized content sink → native synchronization/clear → original cleanup projection`. Node CLI execution remains disabled. Public output/SSE/ACK, trusted usage, real models/GPUs, a separate low-privilege service, E2E, LM Studio compatibility and other device kernels still need implementation/qualification. Tests with a synthetic C ABI DLL exercise the actual Windows process; they are not real inference or LP acceptance.

[42 kernel constraints](../../docs/技术开发/附录-原生LLM受限管道与可替换worker.md) · [Current evidence](../tests/evidence/R021-验证报告.md) · [All 56 tasks and 222 open steps](../progress/R021-本轮实现与完整待办.md). Historical R016/R019/R020 timing and archive limitations remain; the delivery goal is ACTIVE.

## R020 原生宿主 / Persistent native host

R020新增持久原生执行宿主：独立issuer公钥与原订单/本机内核批准，原领取命令在网络前加密保存，丢回执和重启始终恢复原编号。清单/输入有界接收，正文仅在内存，通过显式InputAdapter交给原生一次提交监督器；旧receipt不能重送正文。清理状态只投影原执行账本的同lease/metadata凭证。损坏索引不能隐藏原命令，缺库/错绑定拒绝重建。Windows DPAPI/私有ACL复用，Linux仅交叉构建及既有钥环协议夹具。新增host-init/host-status，不自动安装或运行模型，execution_enabled仍false。只覆盖PLAINTEXT/STANDARD三文本profile，元数据加密不等于E2E或设备所有者不可见。真实tokenizer/内核、输出回传/usage/ACK/续期、支付渠道、LP/PE/租赁和完整验收仍待；37/95控制操作及65表/664列/113外键保持，旧SQL001—010与原执行DDL字节不变，新宿主SQLite独立首发。全部56任务/222子项及R016/R019慢元数据未证明根因风险保留，目标ACTIVE。

R020 adds a persistent native execution host with an independently provisioned issuer public pin and original order/kernel approval. The original claim is encrypted and committed before networking; missing replies and restarts retain that exact command. Bounded manifest/input reads produce an in-memory ticket. An explicit InputAdapter hands original bytes to the existing once-only native supervisor; an old receipt cannot submit content again. Cleanup is projected only from the original execution journal with the same lease and metadata hash. Corrupted selectors cannot hide unfinished commands, and missing or mismatched anchored state is never recreated. Windows reuses actual DPAPI/private ACLs; Linux remains cross-built with protocol fixtures. CLI host-init/host-status do not install or run models; execution_enabled remains false. This covers three PLAINTEXT/STANDARD text profiles. Metadata encryption does not provide content E2E or provider blindness. Real tokenizers/kernels, output/usage/ACK/renewal, payment channels, LP/PE/rental and complete acceptance remain open. The 37/95 control-operation and 65-table/664-column/113-FK counts are unchanged. Previously published SQL001–010 and execution DDL bytes are preserved; a separate native host SQLite schema is new. All 56 tasks/222 development steps and unresolved R016/R019 slow-metadata timing risks remain open; the goal stays ACTIVE.

[配置字段/原生命令/恢复状态/36条约束](../../docs/技术开发/附录-原生执行宿主与内容适配接线.md) · [本轮完整待办](../progress/R020-本轮实现与完整待办.md)。先结束监督循环再关闭父节点；批准和密钥配置仅放忽略runtime。

R020首次完整回归177过/73失/0跳过：旧预算升级子数据库执行001时触发原statement_timeout，同期检查点sync110.501秒，后续多例耗尽原220秒包级上下文；H5旅程另在237.63秒后终止且无最终收据，保留失败画面。存储底层原因与浏览器终止原因仍未证明。验证现将独立原生测试移到PG启动前，明确等待Taro确认控件可用/勾选及提前保存失败收据；未改变产品源码、旧SQL、既有断言或时间上限。后续通过不能证明时序稳定或抹除首轮失败。

The first R020 complete run passed 177 / failed 73 / skipped 0. Migration 001 in a legacy-upgrade child DB hit the existing statement timeout; a contemporaneous checkpoint reported 110.501s sync, and later cases exhausted the unchanged 220s package context. The H5 journey separately terminated after 237.63s without a final receipt; its failure screenshot is retained. Underlying storage and browser causes remain unproven. Validation now runs independent native tests before starting PG, explicitly observes enabled/checked Taro consent, and journals failure evidence earlier. Product source, published SQL, existing assertions and time bounds are unchanged. Later passing runs do not establish timing stability or erase these failures. [Full failure archive / 完整失败归档](../tests/evidence/R020-full-attempt1-archive.json)。

R020第二次运行只完成原生组：113过/2失/0跳过，两项既有监督器测试在原清理期限内返回ErrShutdown；该失败运行未独立观察最终磁盘owner。随后两个数据库测试程序编译成功，但验证脚本错误地假定test2json是独立exe，准备阶段中断；PG及两个浏览器分组均未启动。修正为锁定Go的标准tool入口，不改Go产品源码、既有断言/SQL/运行期限。失败原始事件、当时脚本及构建摘要保留；后续通过不证明清理时序稳定。

The second R020 run completed only the native segment: 113 passed / 2 failed / 0 skipped. Two existing supervisor cases returned ErrShutdown within the unchanged cleanup bound; the failed run did not independently observe final disk ownership. Both database test executables compiled, but the runner incorrectly expected test2json to be a standalone executable and stopped during preparation. PostgreSQL and both browser segments never started. The runner now uses the pinned Go tool entry; product Go source, assertions, SQL and runtime deadlines are unchanged. Original events, the runner and build digests are retained. A later pass does not establish cleanup timing stability. [Partial failure archive / 部分失败归档](../tests/evidence/R020-full-attempt2-archive.json)。

R020第四次完整运行中的五项旧迁移测试因验证工具未保留go test的包工作目录而失败，fixture未读取到五份真实pre-006 SQL；该测试启动问题已定位，修正工作目录而不改夹具、产品或旧SQL。此问题不同于首轮SQL超时及第二轮监督器清理失败，后两者根因仍未证明。

Five legacy-migration tests in the fourth complete R020 run failed because the precompiled-test runner did not preserve go test package working directories; their fixture could not read the five real pre-006 SQL files. The test-launch cause is identified and corrected by restoring package working directories, without changing fixtures, product source or published SQL. This is separate from the first-run SQL timeout and second-run supervisor cleanup failures, whose underlying causes remain unproven. [Failure archive / 失败归档](../tests/evidence/R020-full-attempt4-archive.json)。

R020第五次完整运行249过/1失/0跳过：原生115项、数据库core及Web通过，H5页面操作本身也通过并关闭浏览器，但测试专用合成设备批量保活UPDATE与市场FOR SHARE事务发生40P01死锁，包级清理报告失败。PG日志保留双方等待与批量语句。将合成保活改为逐设备独立自动提交，保持原5秒节拍、45秒在线规则、全部设备及失败断言，不重试/吞掉错误。该测试夹具修正不证明生产死锁不存在，也不修复此前未证明根因的清理/存储/H5时序风险。

The fifth complete R020 run passed 249 / failed 1 / skipped 0. Native 115 cases, database core and Web passed; H5 page interactions also passed and the browser closed, but the test-only multi-device heartbeat UPDATE deadlocked with the market FOR SHARE transaction (40P01), reported by test cleanup. Both waits and the batch statement are retained. Synthetic heartbeats now use independent per-device autocommit statements, preserving the 5s tick, real 45s freshness, every fixture device and all error assertions, without retries or ignored failures. This fixture correction does not prove production deadlocks absent or resolve earlier unproven cleanup/storage/H5 timing causes. [Failure archive / 失败归档](../tests/evidence/R020-full-attempt5-archive.json)。


## R019 原清单与原始输入 / Restricted original delivery

R019接通已领取原租约的执行清单和原始输入受限交付，当前37/95显式控制操作、65表/664列/113外键。INT-094/095先登记权威契约与固定编号；两个GET仅接受原签名设备，不隐式领取。每次读取沿同一原订单优先锁序复核原买方key/路由/同单资金/资格、完整已占预算、原设备版本、输入、物理owner/双围栏和原期限。独立交付服务无签发私钥，输入必须通过原AES-GCM/AAD、独立版本化HMAC和同档位Preflight，按原始字节返回。客户端用独立公钥、原订单/路由/模式及本机内核批准核验清单和租约，有界接收输入；不自动批准内核或提交模型。此为PLAINTEXT/STANDARD可信平台经认证连接交付，密文摘要不能当原文明文签名，不是E2E或卖方不可见。领取/读取均不ACK、不续期、不重派、不完成DELIVER任务、不计费/清锁。001—010及端侧DDL原字节保持；真实宿主持久命令、tokenizer/内核/usage/渠道、E2E/LP/PE/租赁和完整验收仍待。

R019 adds restricted manifest and exact original input delivery for an already claimed lease: 37/95 explicitly registered control operations, 65 tables / 664 columns / 113 foreign keys. INT-094/095 are added to the authoritative contract and permanent registry first. Both GETs require the original signed device and recheck its original buyer key/route/order, same-payment funds, qualification, full existing hold, device version, input, physical owner, both fences and unchanged expiry using the shared order-first lock sequence. The delivery service has no issuer private key. Input requires original AES-GCM/AAD, separately keyed versioned HMAC and same-profile Preflight, then returns the original bytes. The native receiver requires an independent issuer pin and original order/route/mode plus locally approved kernel facts; it neither approves nor starts a kernel. This is a trusted PLAINTEXT/STANDARD authenticated transport hop: a ciphertext digest is not a signed plaintext commitment, E2E or provider blindness. Reads never ACK execution, renew, reassign, complete delivery jobs, bill or release a resource. Published 001–010 and client SQLite bytes remain unchanged. Durable host commands, real tokenizer/kernels/usage/channel, E2E/LP/PE/rental and complete acceptance remain open.

[DG细则](../../docs/技术开发/附录-原设备清单与输入受限交付.md) · [本轮完整待办](../progress/R019-本轮实现与完整待办.md)。配置只在忽略runtime，原生CLI执行仍关闭；buffer交给真实适配器/持久宿主前还有独立门槛。

## R018 原设备签名领取 / Native original-lease claim

R018新增原设备签名领取原租约：35/93个控制操作、65表/664列/113外键。仅原设备ED25519证明可领取；原命令编号与header相同，010将其固定绑定原lease并和安全事件原子提交。每次包括重试都重新核原买方scoped key/route、原订单与同单资金、资格、完整已占预算、加密输入元数据、原owner/双围栏和原期限；不换单、不重签/续租。领取服务只有显式公钥，不解密输入、不确认实际执行或计费；DELIVER任务、预算和资源保持原状。通用元数据队列仅认领/耗尽标记自身白名单类型，不能处理独立的执行投递意图。设备独立公钥/批准计划、输入/manifest交付、宿主持久执行命令、真实内核/usage/渠道及E2E/LP/PE/租赁仍待。001—009及端侧DDL保持原字节，历史UNBOUND_CLAIM。

R018 adds authenticated native delivery of the original signed lease: 35/93 registered control operations and 65 tables / 664 columns / 113 foreign keys. Only the original device proof can claim; its original command ID equals Idempotency-Key and is permanently bound to the same lease by forward migration 010 with one atomic safe event. Every recovery rechecks the original scoped buyer key/route, order and same-payment funds, eligibility, full existing hold, encrypted input metadata, physical owner, both fences and unchanged expiry. The delivery service has explicit public verifiers only: it cannot decrypt, issue, renew, reassign, ACK execution, complete delivery tasks or bill. Generic metadata workers can claim or exhaust only their supported kinds, leaving execution-delivery intents untouched. Independent device pins/approved plans, input/manifest transport, durable host execution commands, real kernels/usage/channel, E2E/LP/PE and rental remain open. Published 001–009 and client SQLite bytes are unchanged; history stays UNBOUND_CLAIM.

`POST /v1/p11/runner/leases/claim` 的随机原claim_key必须先由宿主保存，并与Idempotency-Key完全一致；库只冻结内存命令，不冒称已接通持久宿主队列。收到响应丢失时保留原正文/键，仅更换签名证明。新领取不能抢已绑定lease，过期/撤权不能重发旧凭证。

原生配置公钥文件只含 `profile_id=P11_LEASE_VERIFIERS_1` 与 `keys` 映射（ID→规范base64url 32字节Ed25519公钥），上限8192字节、1—16把。置于忽略runtime内，保持原issuer公钥可用；不从外来lease自动信任任何公钥。

[CL详细约束](../../docs/技术开发/附录-原设备签名领取与原租约交付.md) · [全部待办](../progress/R018-本轮实现与完整待办.md)。专项：`python -B -X utf8 dev/tools/原生数据库验证.py --round R018 --suite claim`，完整回归去掉suite；数据库/浏览器结束关闭，无本地虚拟化。

## R017 Native input and initial lease / 原生输入与首租约

R017接通原生文本输入和首租约内部服务：实际校验正文后以AES-256-GCM加密保存；重新核对原订单、当前scoped key/资格/同单资金和已占整笔预算，再原子取得明确FREE的原生设备资源，签发最多45秒且受原硬截止约束的首租约，连同双围栏、元数据manifest、安全事件和持久投递意图提交。原键恢复不换输入/owner、不续租；到期/撤销/未知保留原预算与资源。该加密仅保护PLAINTEXT模式落盘，不是客户E2E或提供方不可见；尚未挂载模型入口、接通实际领取/内容交付、生产密钥/独立信任、真实内核/usage/支付或LP/PE。009仅追加7列/1外键，001—008及端侧DDL原字节保留；仍34/93操作、65表。平台围栏受signed-bigint上限约束，达到上限关闭。

R017 connects internal native-text input and initial lease admission: the actual body is strictly validated and stored with AES-256-GCM. The original order, current scoped key/qualification, same-order funding and existing full per-call hold are rechecked before an explicitly FREE native-device resource, dual fences, metadata manifest, signed first lease (at most 45 seconds within the original hard deadline), safe event and durable delivery intent commit atomically. Original-key recovery never replaces input/owner or renews authority; expiry, revocation and unknown outcomes retain budget and ownership. This protects PLAINTEXT storage only, not customer E2E or provider blindness. Model listeners, actual claim/content delivery, production secrets/independent trust, real engines/usage/payments and LP/PE remain pending. Forward009 adds seven columns/one FK; 001–008 and native SQLite DDL retain their bytes. The scope remains 34/93 operations and 65 tables. Platform generations stop at the persisted signed-bigint limit.

[EI细则](../../docs/技术开发/附录-原生输入加密与首租约原子准入.md) · [本轮全部待办](../progress/R017-本轮实现与完整待办.md)。

`core.Preflight → Execution.Ready → Execution.Issue` 是内部有界文本流程；未接公开模型端口。`ReadyTx/IssueTx`仅组合SQL，提交确认前不能对外发送或运行。用 `python -B -X utf8 dev/tools/原生数据库验证.py --round R017 --suite execution` 运行专项，移除suite运行全部204项；先编译当前原生程序和前端。

## Historical R016 original-call preparation / 历史原调用准备

Current scoped API key → exact original route → original order write lock → current same-order funding/qualification → original-key recovery or atomic INPUT_PENDING + full per-call hold + call slot + safe outbox. This is preparation metadata; input-ready, physical owner/dual fences and qualified Lease/Grant issuance must precede execution. The count measures accepted preparation intents, including later cancellation/expiry, not successful paid generations.

同原键同参数恢复原job/预算且不重复计数；改参数/key冲突。只保存版本化HMAC，不保存正文或原始正文摘要；缺原指纹钥关闭。001—007和端侧DDL保原字节，008前向追加，仍34/93操作、65表。UI继续NB04、React/Taro优先与React/Vite，价格按小时或输入/输出分别M token。完整[RI-001—024](../../docs/技术开发/附录-原调用准备与次数预算原子接线.md)及[全部56任务/222子项](../progress/R016-本轮实现与完整待办.md)约束后续工作。

## R014 capacity accounting / 订单容量

Order-local counters conserve maximum = reserved + consumed + unverified + remaining. Forward 006 makes parent updates and reservation outcomes atomic, preserves legacy uncertainty, and binds consumption to an existing immutable trade qualification and original purpose. / 不由转发usage、HTTP EOF或取消推导费用/释放，不发送渠道付款、退款或执行授权。见[OBC-001—017](../../docs/技术开发/附录-订单预算预留与资格化消耗实施细则.md)。

R011 implementation: [native supervisor and backend recovery](../../docs/技术开发/附录-原生执行监督与后端恢复实施细则.md). A bounded watchdog uses the existing SQLite owner/fences, frozen backend bindings and original command IDs. Control drain/revocation closes admission and waits for confirmed stop/cleanup. Synthetic metadata adapters do not prove production engines, process isolation, E2E or GPU performance. Platform remains 31/93 operations and 65 tables.

R011实施为执行监督循环与原生控制联动；原请求恢复期间的提供方资料加载时序已在Web/Taro修正。真实内核、完整KernelRegistry、内容加密/支付及56任务/222子项仍待收口。

The detailed requirements and technical chapters are authoritative; this guide
connects them into a single system. Data-plane behavior below remains planned.
The delivered Go foundation is identified separately in the implementation tracker.

完整需求和技术章节为权威；本文串起完整链路。下述数据面仍为待实现方案，已交付 Go 基础以实施进度和真实测试证据单独登记。

## Actors and boundaries / 角色与边界

| Actor / 角色 | Responsibility / 职责 |
| --- | --- |
| Buyer / 买方 | Confirm seller, capability, privacy, price, payment and acceptance / 确认卖家、能力、隐私、价格、支付和验收 |
| Seller / 卖方 | Voluntary device sharing, installation consent, price and fulfillment / 自愿共享设备、确认安装、自主定价并履约 |
| Platform / 平台 | Marketplace, immutable contracts, scheduling, routing and transaction evidence / 市场、不可变合同、调度、转发和交易证据 |
| Local gateways / 本地网关 | Bind credentials, protect content and preserve supported standard API semantics / 绑定凭据、保护内容并保留已支持的标准接口语义 |
| Native engine / 原生内核 | Execute only approved model/workflow under an issued lease / 仅凭已签发租约执行获准模型或工作流 |
| Payment channel / 支付渠道 | Actual authorized collection, verification and supported refunds/settlement / 实际获准的收单、验付及其支持的退款、结算 |

The platform does not become the compute seller by pooling devices. Every order
retains its seller. Upstream subscription access is eligible only where the
provider's terms and authorization permit this use.

平台不通过设备池变为算力自营方。每单保留实际卖家；上游订阅只有明确许可和授权允许时才能挂牌。

## State and authority / 状态与执行权

```mermaid
flowchart LR
    Quote[Accepted quote / 已确认报价] --> Order[Immutable order / 不可变订单]
    Order --> Prepared[INPUT_PENDING / PREPARED]
    Prepared --> Checks[Input + funds + permission + capacity]
    Checks --> Lease[ISSUED signed execution lease]
    Lease --> Run[Native execution / 原生执行]
    Run --> Stop[Actual stop + cleanup]
    Run --> Delivery[Encrypted/plain result delivery]
    Delivery --> Receipt[Acceptance + usage evidence]
    Receipt --> Ledger[Accounting + eligible settlement]
```

`PREPARED` is not a GPU reservation. A lease includes both job fencing and the
physical resource generation. Releasing a GPU requires actual stop/cleanup;
delivery can continue under its own scope after compute ownership ends. A stale
worker cannot stop or clean a newer owner's work. Rentals retain their session
lock across subtasks and release it only at the session's actual termination.

`PREPARED` 不占 GPU；租约绑定任务围栏及物理资源代次。设备释放以实际停算、清理为准，交付可独立继续；旧 worker 不得停止或清理新所有者。租赁子任务保留父会话资源锁。

## Forwarding and privacy / 转发与隐私

Plaintext: SDK → contract-bound platform gateway → same-seller adapter → engine.
Encrypted: SDK → buyer-local gateway → platform ciphertext relay → seller-local
gateway → private pipe/JNI engine. Responses reverse the path. All media uses an
explicitly approved OpenAI/Anthropic-compatible profile; unsupported tool or event
semantics are rejected.

明文：SDK → 合同绑定平台网关 → 同卖家适配器 → 内核。加密：SDK → 买方本地网关 → 平台盲转 → 卖方本地网关 → 私有管道/JNI 内核；结果反向返回。媒体同样须经批准的兼容档位，不静默丢弃工具或事件语义。

The crypto candidate combines independently verified endpoint identity, separate
Ed25519 signatures, sealed stream keys and authenticated secretstream records.
Key purposes, directions and object/attempt contexts are distinct. Sequential
streaming and locally segmented random reads are different formats. Authentication
failure, replay, truncation or an unknown profile fails closed. No automatic
plaintext downgrade is permitted. See the [protocol authority](../../docs/技术开发/08-端到端加密协议与密钥实现设计.md).

密码候选组合独立身份核验、独立 Ed25519 签名、封装流钥和认证 secretstream；用途、方向、对象/attempt 分离。网络顺序流与本地随机分段分别定义。认证失败、重放、截断或未知档位拒绝，不能自动降为明文。精确版本和跨端验证仍未完成。

## Provider execution / 提供方执行

Native GPU calls remain native. Private LLM workers embed llama.cpp; the LM Studio
compatibility branch retains `lms`, llmster and runtime as replaceable layers.
ComfyUI runs a complete approved environment with a private bridge and finite node
allowlist. Android is a real LMA fork using internal JNI. Shared content is kept
out of ordinary UI/history/log/loopback interfaces; task files are encrypted,
while model files retain normal native loading. No VM/RAM disk/model duplicate is
introduced by the design.

GPU 调用保持原生；隐私 LLM 嵌入 llama.cpp，LM Studio 三层兼容保留。ComfyUI 完整环境、私有桥和有限白名单；Android 真实 LMA 二开走内部 JNI。任务正文不开放给普通 UI/历史/日志/loopback API；任务文件加密，模型正常原生加载，不引入 VM、RAM 盘或重复常驻模型。

## Payment and acceptance / 支付与成交

Payment proof is not execution permission and not result acceptance. Verify the
original payment reference and its binding before funding qualification; issue
execution rights only after all other checks. Unknown financial outcomes query
the original operation. Trusted consumption, result acceptance, journal entries,
refund obligations and seller settlement remain separate. Do not invent an
unverified channel settlement endpoint or assume C2C seller onboarding is approved.

支付凭据不等于执行权或结果验收。先按原号核验支付及绑定，再形成资金资格；其余检查通过后才授权执行。资金未知查原操作。可信用量、接受、记账、退款义务和卖家结算分开，不虚构未证实的渠道结算接口或假定个人准入已获准。

## Authority map / 权威入口

| Topic / 主题 | Source / 来源 |
| --- | --- |
| Requirements / 需求 | [Whitepaper navigation](../../docs/白皮书/00-阅读导航与需求基线.md) |
| Gateway / 网关 | [Protocol forwarding](../../docs/技术开发/07-统一协议网关与Sub2API改造.md) |
| Provider / 提供方 | [Kernel packaging](../../docs/技术开发/附录-供给端内核封装与替换规范.md) |
| Local protection / 本地保护 | [Low-overhead design](../../docs/技术开发/附录-低开销隐私执行完整方案.md) |
| Payments / 支付 | [Collection and settlement](../../docs/技术开发/13-支付退款账务与渠道结算.md) |
| Development / 开发 | [56 tasks / 222 steps](../开发细则总表.md) |
| Actual evidence / 实际证据 | [Implementation progress](../progress/README.md) |


## Current identity implementation / 当前身份实施

R004 separates verified Alipay identity exchange, single-use challenge state, current user/role/session checks and a 13-route native HTTP adapter. Authorization codes and channel tokens are not stored; session/API-key digests use HMAC. WEB uses HttpOnly/Strict Cookie plus Origin/CSRF; MINIAPP uses memory-held Bearer sessions. The transports are not interchangeable. Trade mutations recheck credentials and roles before replay. Registration is BUYER only, never KYC or seller approval.

R004将支付宝验签适配、一次性挑战、当前用户/角色/会话及13操作原生HTTP分层。渠道码/令牌不落库，凭据摘要用HMAC。Web只读Cookie加Origin/CSRF，小程序内存Bearer，禁止混用；交易回放前重核身份/角色。初始仅BUYER，不能冒称KYC或卖家资格。

The embedded route manifest is checked against 93 canonical operations. Forward 003 adds two identity tables to the immutable 60-table base (62 current). All 34 local cases passed with signed synthetic provider responses; real Alipay authorization, UI, payment and provider execution remain pending. See [identity/HTTP authority](../../docs/技术开发/附录-身份登录与HTTP交易实施约束.md).

嵌入路由对照93操作权威契约；003前向新增2身份表，基础60表原字节保留，当前62表。34项局部测试使用签名合成响应通过，真实授权、UI、支付及提供方执行仍待完成，不能将有限注册当全平台可用。


## R005 seller submissions and future revisions / 卖家申请与未来修订

Account-owned seller applications retain submitted claims without granting SELLER or copying requested regions into approved regions. New listing definitions resolve owned model/capability rows, validate the explicit platform fee policy, create immutable revisions and use strong resource ETags for concurrent changes. Submission rechecks exact scope approvals and remains SUBMITTED; controlled review/publication is still required. Exiting atomically disables new admission while retaining sold contracts, money records and resource fences.

本人申请仅留待审材料，不授SELLER或批准地区；挂牌从本人设备/能力推导具体型号与环境，核对显式平台费用，新增不可变修订，以强ETag处理并发。提交重核组合证据后仍待审，受控审核发布未完成。退出原子停止新准入并保留已售合同、资金和资源围栏。详见[实施细则](../../docs/技术开发/附录-卖家申请与挂牌版本实施约束.md)。R006阶段为64表、23/93操作，45项Go与13项TS局部验证；已有实际Web/Taro H5交易控制页，支付宝原生仅编译，真实渠道/设备、完整前端与产品仍未验收。


## R007 provider control / 提供方身份控制

The current catalog has 65 tables and 31/93 control operations. An approved account owner creates an explicit short-lived pairing credential; the native installation registers a unique Ed25519 public key and a concrete self-reported model. The credential is disclosed only once, registration starts PAIRED with sharing off, and original enrollment recovery returns the same identity. No capability or permission is inferred from a model name.

当前65表、31/93操作。本人合格卖家明确配对，本机登记独立公钥与具体自报型号；秘密只显一次，原登记意图恢复同设备。默认PAIRED/不开共享，型号不等于许可或可售资格。

P11_DEVICE_ED25519_1 proofs bind exact routing/body and command headers, ±60-second timestamps and persistent nonces. Device heartbeats carry strictly increasing uint64 decimal sequences and current policy versions; server receipt time governs liveness. Neither IDLE nor replayed Ack renews authority or clears resource locks. Account-owned policy updates, drain and revoke preserve existing attempt owners/generations, including quarantine. Device identity keys are separate from E2E content keys.

签名绑定原路由/正文/幂等键/ETag/媒体类型，nonce持久防重放。心跳严格递增且绑定当前版本，服务端时钟决定在线；IDLE/原Ack回放不续权、不清锁。本人策略/停止/撤销保留在途owner/代次与隔离；控制钥与E2E内容钥分离。

At R007 the native package was a bounded signing/HTTP transport. R008 below adds a persistent native control agent and OS key adapters; hardware qualification, execution inbox/stop/cleanup and LMA/engine integration remain pending. R009 implements the owner control UI; full execution remains independent. See [R007 control specification](../../docs/技术开发/附录-设备配对身份与控制协议实施约束.md) and [historical local evidence](../tests/evidence/R007-验证报告.md); real channel/device/product acceptance remains unexecuted.

## R008 native control agent / 原生控制代理

p11-node is an explicit foreground, outbound-only control process. Current-user DPAPI on Windows or an unlocked Linux Secret Service protects a random state master. The bounded AES-GCM journal retains the installation seed, exact pending enrollment/heartbeat and counter high water; an OS writer lock spans network operations. A write reaches the network only after its original intent is durably saved. Restart/unknown replies preserve the original identity/body/key and sign fresh nonces. Windows DPAPI, ACLs and actual process termination/recovery are locally exercised; Linux keyring behavior remains protocol-fixture/cross-compilation evidence only.

本人决定初始化、登记和前台运行，status提供不含秘密的型号/设备/版本/序号投影。明确原心跳拒绝后先查当前身份/版本/序号，才允许下一心跳；未知结果不换命令。当前只报UNKNOWN，不启动内核、不接受任务、不报空闲、不清锁或产可信usage。同用户存储保护不是客户内容防护，独立低权限执行、SQLite inbox、统一资源门闩及内容网关仍待完成。详见[完整本地恢复规范](../../docs/技术开发/附录-原生提供方控制代理与本地恢复.md)。

原生Go包只交付签名/HTTP库；系统钥库、设备资格、本机执行/停止清理与LMA/内核仍待完成。R009接入提供方配对/策略/停止撤销，完整执行另行验证。真实渠道/设备与完整产品验收不因局部控制测试改变。

## R009 owner control UI / 本人设备控制界面

React/Taro and React/Vite share owner-bound DTOs and a strict non-secret command allowlist. Pairing secrets stay in page memory and are removed on lifecycle/authority changes. Original POST/PATCH method, key, body and strong If-Match survive lost replies. Policy ACK and current device state are separate projections; stale versions require a fresh read. Drain/revoke never release an execution fence or assert cleanup. The actual local Windows CLI journey is evidence of control identity only; GPU/Android, content E2E, payments and full acceptance remain pending.

设计承接NB04共享页，详见[完整双端细则](../../docs/技术开发/附录-提供方双端设备管理与原请求恢复.md)；不新增API/数据表/迁移，31/93操作、65表、001—005原字节保持。

## R010 native metadata gate / 原生执行元数据门闩

The existing Lease DTO is verified against independent approved order/manifest/kernel state and a separately trusted platform public key. The native gate persists inbox/receipt, uint64 job/resource high waters, local owner generation and original backend mapping in one bounded SQLite store. The same node OS lock protects both the encrypted control anchor and database lifecycle. Managed local work, maintenance and jobs share the physical resource; signed rental ownership remains pending.

重开、双截止或回拨关闭执行并保留owner；重复提交只查原backend。签名新修订才可续短截止，当前backend确认停算和完整清理经owner比较更新后才FREE。SQLite不存正文/内容钥且不是加密内容库；状态机不代替实际停止/删除，也不开启完整执行。具体流程/编号/固定签名域与剩余门槛见[原生执行细则](../../docs/技术开发/附录-原生执行收件箱与资源门闩实施细则.md)。

## R012 bound text relay / 固定路由文本转发核

A core owns one immutable seller, route, contract, profile, model mapping and upstream endpoint. Exact JSON/text preflight precedes the explicit durable admission port; upstream secrets are separately resolved by seller/reference. Native dialect state machines preserve actual terminals and bounded usage candidates. No pool, redirect, environment proxy, POST replay or cross-mode fallback is inherited.

平台STANDARD明文域与未来卖方E2E_BASIC解密域由可信配置区分，CipherRelay不使用正文核。库仅取消HTTP并返回Outcome，原执行停止/清理、可信计费和入站租约由其他生产模块接入；未挂载可售入口。详见[完整BRC细则](../../docs/技术开发/附录-固定路由协议转发核心实施细则.md)。

Exact-field follow-up: request/response field names use whole-name equality, including delimiter-bearing negative cases. All 20 current relay cases pass, while the latest full rerun failed seven existing short-deadline cases. The 114 unchanged-package cases use only immutable, identical-source baseline evidence; six serialized diagnostic failures are retained too. / 当前补充验证受限，不能宣称全量通过，见[逐项证据和失败](../tests/evidence/R012-验证报告.md)。

## R013 metadata budgets / 元数据预算与固定截止

A cancellable native metadata gate distinguishes pre-SQL cancellation from ambiguous SQL/commit failures. Receive/Renew anchor a fixed monotonic deadline before transaction work; Activity returns that deadline and recalculates remaining authority after commit. Each metadata step has independent bounded I/O, while adapters retain their original call/lease limits.

MetadataTimeout默认2秒、20毫秒—5秒，受退出总截止约束；已知相同映射和已持久停止阶段不重复写。停止、清理及owner比较规则保持，详见[NMD约束](../../docs/技术开发/附录-原生元数据事务与执行截止修正.md)。


## R015 confirmed-route control / 已确认路由控制

R015新增已确认订单路由与标准SDK key绑定：明确原订单/同单支付引用，固定个人卖家、商品版本、模型、文本协议、价格、预算、次数上限和有效期。三个本人控制接口使已实现操作增至34/93；ResolveTx仅在key绑定范围内精确解析，同名歧义/失效/协议误配拒绝，不跨卖家兜底。007只追加5列，旧路由隔离；API启动改为核对所有内嵌迁移登记。当前只实现PLAINTEXT/STANDARD及三种native文本profile，路由不是执行或资金授权，调用签发/次数记账、真实付款、E2E和UI路由配置仍待完成。见[RC-001—022](../../docs/技术开发/附录-已确认订单路由与标准SDK绑定实施细则.md)、[R015实际证据](../../dev/tests/evidence/R015-验证报告.md)及[全部56任务/222未收口子项](../../dev/progress/R015-本轮实现与完整待办.md)。

## R022 original result scope

Original native output now moves into a separate AES-256-GCM result store before compute cleanup. Defaults reserve 16 × 8 MiB for five minutes. Synchronized original compute can release its GPU while its exact order/local-generation result remains readable. Process-only keys, one reader, reserved quotas and expiration bound custody; key loss or ambiguous submission never reruns inference. PIPE_2 adds actual input counts and the matched original stop index.

An authorized original result renders OpenAI Chat, Responses or Anthropic Messages as JSON/SSE with UTF-8, usage options, stop semantics and bounded writes. Defaults are 512 KiB JSON and 64 KiB per event. Responses repeats final text and needs explicit capability budgeting before public activation; overflow cannot emit a false success tail. A local write Receipt is not buyer ACK, trusted usage or payment evidence.

This is a PLAINTEXT/STANDARD source subset, not E2E/LP. Node CLI execution stays disabled. Seventeen new regular Go cases bring the manifest to 275; six separately tagged actual Windows worker/synthetic C ABI cases include encrypted custody and all three protocol outputs. Real models/GPUs, a separate execution identity, independent official SDK certification, public result transport, funds and full acceptance remain pending. The early supervisor shutdown timeout and first tagged failure are preserved; later passing runs do not resolve historical timing risks.

[RC-001—060](../../docs/技术开发/附录-原生文本结果加密保管与标准协议交付.md) · [R022 evidence](../tests/evidence/R022-验证报告.md) · [All 56 tasks](../progress/R022-本轮实现与完整待办.md).

## R023 / Pinned native package and explicit CUDA verification

R023实现固定真实LLM包的本机校验、独立环境摘要、只读检查与提供方安全元数据；PIPE_3分开主库/注册库/基础库，并提供不含正文的固定启动阶段错误。固定官方b11960/CUDA12.4与Qwen0.5B实际验证通过三协议JSON/SSE六组合、模型复用、token上限、取消、硬截止和缺失显卡不降档；只覆盖本机小模型的PLAINTEXT/STANDARD路径，不授予物理资源映射、全层卸载/性能、LP/E2E、SDK、可信usage、ACK或资金资格。CLI内容执行继续关闭，全56任务222子项和80/96完整验收保持开放。

See [NF constraints](../../docs/技术开发/附录-真实原生LLM包校验与本机接入.md), [real result](../tests/evidence/R023-native-real-summary.json), [CLI checks](../tests/evidence/R023-native-kernel-cli.json) and [complete task ledger](../progress/R023-本轮实现与完整待办.md). Package inspection starts no worker, returns execution_enabled=false and qualification=NOT_GRANTED. Inputs remain ignored downloads; old failures retain their exact archives.

## R024 / Physical GPU binding

R024增加Windows NVIDIA整卡UUID/PCI探测及PIPE_4启动复核；显式GPU选择和环境摘要绑定实际身份，同UUID别名不能绕过共享门闩。只读gpu-discover不加载模型、不准入共享，LocalInfo仅含安全元数据。本机观测不构成远程证明或LP/E2E/性能/usage/ACK/资金资格；Linux/AMD/手机实际接入与完整LM Studio隔离封装仍待。全56任务222子项、80/96完整验收保持开放。

See [GI constraints](../../docs/技术开发/附录-物理显卡身份探测与启动绑定.md), [current evidence](../tests/evidence/R024-验证报告.md), and [all task IDs](../progress/R024-本轮实现与完整待办.md). GPU discovery accepts a pinned local package and returns metadata only. Owner approval and the physical Host binding remain independent; no first-device auto-selection. The complete LM Studio CLI/daemon/runtime compatibility path is still required.

## R025 / Original Host and transient input custody

R025接通独立批准的原生Host会话、原物理GPU与持久任务、加密结果仓和三协议交付；密文资产摘要保持原义，解密正文另以仅驻内存的原租约/清单/字节凭据校验。宿主拥有worker和结果读取句柄并在关闭时排空、撤权及等待退出，未知原owner不释放。当前限PLAINTEXT/STANDARD；生产资金/usage/ACK/SDK、崩溃恢复、完整LM Studio/ComfyUI/LMA、E2E/LP/性能与80/96完整验收仍待，全56任务222子项保持开放。

Trusted embedding sequence: restore the original Host and independently provisioned approval; prepare the original command; call Host.OpenNative with local pins and exact UUID/PCI; run NativeSession and wait for Ready; start only the same Host ticket; reconcile original cleanup; read the original result; close the session/Host. The session owns outstanding result readers, revokes them and closes their handles before releasing its store. No CLI or public content listener is added. Manifest ciphertext digest and private in-memory plaintext check are different facts. Historical metadata cannot authorize new work, restart cannot replay a prompt, and unknown warm-up/work retains the original gate. Resident model memory is retained until explicit session close; switching engines/unloading and production scheduling remain separate work.

See [NH constraints](../../docs/技术开发/附录-原生宿主内核接线与输入驻留绑定.md), [current evidence](../tests/evidence/R025-验证报告.md), and [all task IDs](../progress/R025-本轮实现与完整待办.md). Actual CUDA Host tests still use a synthetic platform issuer/order/payment fixture; no real funds or production qualification is implied.


## 2026-11-06：全量代码阶段 / Full-code phase

当前进入CODE_FIRST。先完成全部待办生产代码，再统一编译、测试和调试；[全量清单](../全量代码优先实施清单.md)与[R026进展](../progress/R026-全量代码阶段进展.md)分别记录代码和验收。最新固定LMA v1.0.0多模态内核及[Android派生源码](../src/client/android/README.md)纳入本项目；[技术细则](../../docs/技术开发/附录-LMA多模态派生内核与全量代码阶段.md)明确私有任务、共享槽、Keystore与分块密文、尚未接通的控制/加密/恢复边界。现阶段没有新增源码的编译/手机/模型验收记录，R025证据保留原身份。

Complete all production code before batch compilation, tests and debugging. LMA v1.0.0 image/video source is pinned and the private Android overlay is being implemented; it is not an APK, phone-performance or commercial-eligibility claim. Historical R025 evidence does not validate the new source.


## Android私有执行链 / Android private execution source

| 组件 / Component | 责任 / Responsibility |
|---|---|
| MeshProviderActivity + MeshServiceBinder | 本人启停/批准、真实型号、安全状态；只供本应用UID控制 / Explicit owner controls and same-UID access |
| MeshDeviceIdentity + MeshOwnerConfig | 独立控制身份与签发pin/本机批准的Keystore封装 / Wrapped control identity and independently approved pins |
| MeshProviderController + 原LmaService | 单控制worker，复用原驻留内核与执行槽 / One owned controller using the actual LMA service/gate |
| MeshProgressPump + MeshControlReporter | 单条最新进度、原键原正文持久回执，不产生续租/计费权 / Bounded progress and durable original reports |
| MeshWorkspaceOwnership + MeshJournal | 创建前持久归属、最高代次和原owner；失败保留占用 / Durable ownership before creation and retained fences |
| MeshMediaRecovery + MeshLease | 保守重启清理、原租约连续签名续租，不重新生成 / Conservative cleanup and signed original-lease continuation |

这些组件仍属R026源码阶段。完整平台媒体准入、控制/资产/续租和加密接线未收口；当前允许的PLAINTEXT/STANDARD不能改称E2E或硬件证明。Two versioned Android schemas and seven unexecuted boundary test definitions accompany this source. They do not qualify a model, device or transaction.


R026 source-only continuation: verifier-only Claims and explicit signing Continuations share the original authority. Forward 012 retains previous/new signed metadata and commits its response with the existing progress receipt and physical expiry. Forward 013 separately records recovery of an original failed cleanup; the failure remains and its lease stays REVOKED. Android uses stable signed identity, independent pin/approval, durable monotonic revisions and bounded periodic metadata. These remain uncompiled/unexecuted; the current platform authorizer is T1-only, full M1/desktop/funds/encrypted-mode integration remains in scope.

## R026 原授权持续控制与本机加密元数据

INT-097从当前原DB会话/资金/资格/完整预算/物理owner事实签发至多45秒控制回复；DATA-071/前向015保存原请求及签名回复与安全event，重放原回复不续时，STOP在原grant内永久。INT-098允许原设备独立读取原DB安全grant metadata/digest；来客token不能同时定义自己的可信摘要。本机必须核原批准manifest/connection，再验独立公钥pin/JWS。

原节点OS锁/OS主密钥＋独立域派生AES-GCM journal保存元组/控制序号/停止标记，最多64份grant水位、8份原本机准备批准、256KiB总密文；文件原子替换及flush先于占位或请求外发。进程恢复没有ALLOW，存储未知关闭。新增端侧schema-002前向源码保留旧DDL和原占用/双水位，以同resources行管理JOB/个人使用/维护/RENTAL；每会话最多一个未清理租内调用，提交前存一次意图。ProviderRental将原加密批准/原DB摘要/签名控制提交共门闩，原子提交耗时不延长窗口。子清理不释放父占位；旧历史不能控制下一owner。

实际磁盘/签名开销没有测量，不主张管理员快照防回滚或硬件TEE。真实租赁内核适配、认证输入/参考素材、独立停止watchdog/反回滚水位、安全容量回收、Android会话及平台独立清理确认/owner/预算释放仍待。控制活性不是付费续租、可用时间计量或单独执行权；内部清理事实不得由提供方HTTP布尔制造。源码未编译/测试/迁移，53项租赁用例均只有源码定义，完整56/222保持开放。

## R026 ComfyUI source checkpoint / 源码检查点

R026新增[CE-001—036](../../docs/技术开发/附录-ComfyUI完整环境安装与原节点登记源码.md)：独立签名/本人许可节点同意、固定完整目录、有限节点依赖、有界ZIP安装/全树复核、原节点AEAD登记、原物理维护共槽切换和五项本机管理入口源码。官方ComfyUI固定v0.44.0/2c75dc1b379a59e0880619d029607af5169a62ef，尚未制作完整实际运行包；31项新测试定义全部未编译/运行。没有ComfyUI媒体执行/首写加密/租内接线或资格/性能结论。RN-110/67租赁测试、全部56任务222子项保持开放，代码齐备后统一验证；无SQL变更/迁移。

R026 adds [CE-001–036](../../docs/技术开发/附录-ComfyUI完整环境安装与原节点登记源码.md): independently pinned/signed complete catalogs and local license/node consent, bounded immutable ZIP installation and whole-tree checks, the original node AEAD registry, shared physical maintenance selection and five metadata-only local CLI operations. Official source is pinned to ComfyUI v0.44.0/2c75dc1b379a59e0880619d029607af5169a62ef; no complete actual runtime archive ships yet. All 31 new test definitions remain uncompiled/unexecuted. Media worker/first-write encryption/rental integration, actual qualification and performance remain open. RN-110/67 rental tests and every 56/222 task/step remain open until full-scope code precedes batch validation. No DDL change/migration.

## R026 MW-001—044 私有媒体源码继续 / Private media source

R026新增[MW-001—044](../../docs/技术开发/附录-ComfyUI私有媒体执行与本地加密源码.md)：固定原生私有Comfy执行器、GPU UUID/PCI复核、有限配方、PNG/分片MP4/PCM WAV/几何GLB编码、原锚/加密预登记/分块GCM及Go一次原scope凭据/私有帧源码。44项新测试定义未编译/运行；正式原宿主启动器/租内媒体/完整运行包/公开交付/低权限/E2E与性能仍待。CE31/RN67及全部56任务222子项仍未收口，代码齐备后统一验证；本次无SQL变更。

R026 adds [MW-001–044](../../docs/技术开发/附录-ComfyUI私有媒体执行与本地加密源码.md): a fixed native private Comfy worker, exact CUDA UUID/PCI, finite recipes, PNG/fragmented MP4/PCM WAV/geometry GLB encoders, original workspace anchors, encrypted pre-create reservations, chunked GCM and a Go single-use original-scope receipt/private-frame boundary. All 44 new test definitions remain uncompiled/unexecuted. The actual host launcher, rental-media Backend, complete runtime archives, public delivery, OS low-privilege/E2E and performance remain open. CE31/RN67 and all 56 tasks/222 steps remain open until full-scope code precedes batch validation. No SQL change.

## R026 CH-001—036 原环境与宿主源码继续 / Original environment and host source

R026新增[CH-001—036](../../docs/技术开发/附录-ComfyUI原环境持有与本机进程接线源码.md)：原Comfy环境运行持有、固定原生进程/三管道、PIPE_2准备/一次原授权ACK/单调截止和原ProviderRental准备接线。29项新测试定义未编译/运行；CH-033—036正式租内媒体Backend、认证工作区/恢复清理、公开交付、完整包/低权限/E2E、独立ready/计量/付费续租/平台释放仍待。全56任务/222子项开放，无SQL变更、迁移或真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

R026 adds [CH-001–036](../../docs/技术开发/附录-ComfyUI原环境持有与本机进程接线源码.md): original Comfy environment lifetime references, fixed native process/three pipes, PIPE_2 preparation/one-shot original grant ACK/monotonic deadlines and original ProviderRental preparation wiring. All 29 new test definitions are uncompiled/unexecuted. CH-033–036 rental-media Backend, authenticated workspace/recovery cleanup, public delivery, complete runtime archives/OS low privilege/E2E, independent readiness/metering/paid renewal/platform release remain open. All 56 tasks/222 steps remain open; no SQL change, migration or engine run. Full-scope source precedes batch validation; a source checkpoint is not a completed development round.

## R026 WS-001—030 原媒体工作区与结果托管源码 / Original media workspace and custody source

R026新增[WS-001—030](../../docs/技术开发/附录-租内媒体工作区与结果托管源码.md)：原租赁媒体工作区/native003元数据预留、原节点目录持有/退役删除/清理专用恢复、认证RAM媒体输入、专用子调用适配器和结果钥托管/读取撤销。23项新测试定义均未编译/运行；公开SDK、完整媒体会话监督/独立停工对账/ready/续租/可信水位/平台释放、完整实际包/低权限/E2E/性能仍待。全56任务/222子项开放，只登记native003源，未迁移/真实执行；完整代码后统一验证，源码检查点不是开发轮完成。

R026 adds [WS-001–030](../../docs/技术开发/附录-租内媒体工作区与结果托管源码.md): original rental media workspace reservations/native migration 003 source, node-owned directory lifetimes/retirement/cleanup-only recovery, authenticated RAM media input, typed child adapter and result-key custody/revocation. All 23 new test definitions are uncompiled/unexecuted. Public SDK/media sessions, independent stopped-work reconciliation/readiness/paid renewal/hour meters/platform release, complete runtime archives/OS low privilege/E2E/performance remain open. All 56 tasks/222 steps remain unaccepted. Native 003 is registered as source only; no migration or runtime was executed. Complete all source before batch validation; this source checkpoint is not a completed development round.

## R026 MS-001—036 原媒体会话监督与停止回收源码 / Original media-session supervision source

R026新增[MS-001—036](../../docs/技术开发/附录-原租赁媒体会话监督与停止回收源码.md)：原节点持有的本机媒体会话监督/独立单调截止、真实Comfy叶子、一次原授权/单份输入及实际join、先停工后回收、两类会话共关闭、原媒体结果保留/撤销和本机会话清理CAS源码。27项新增测试定义均未编译/运行；公开媒体SDK/最终ACK、双方ready/可信小时水位/付费续租/平台资金释放、独立物理停工恢复及完整实际运行包/低权限/E2E/性能仍待。全部56任务222子项开放；本次无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，源码检查点不是开发轮完成。

R026 adds [MS-001–036](../../docs/技术开发/附录-原租赁媒体会话监督与停止回收源码.md): node-owned original media-session supervision, independent monotonic withdrawal, the actual typed Comfy leaf, once-only original authorization/one pending input, actual joins, stop-before-cleanup, combined text/media node closure, result retention/revocation and local-session cleanup CAS source. All 27 new test definitions are uncompiled/unexecuted. Public media SDK/final ACK, independent readiness/hour meters/paid renewal/platform fund release, physical crash reconciliation, complete runtime archives/OS low privilege/E2E/performance remain open. All 56 tasks/222 steps remain unaccepted. No SQL changes or migrations. Complete all production source, dependency wiring and test source before batch validation. This source checkpoint is not a completed development round.

## R026 MG-001—036 原租赁媒体入口与加密缓存源码 / Original-rental media gateway source

R026新增[MG-001—036](../../docs/技术开发/附录-原租赁媒体兼容入口与加密缓存源码.md)：原租赁本机STANDARD媒体入口、Images/明确旧版Videos/WAV speech/Responses资产映射、严格请求/独立scope、AES-GCM暂存/原HMAC幂等/提交前缓存配额、完整认证结果后加密缓存/本人单Range和原节点真实join源码。37项新增测试定义均未编译/运行。公开SDK/网络监听/E2E媒体传输/最终ACK、双方ready/可信小时计量/付费续租/物理停工对账/平台资金释放、完整实际配方/低权限/性能仍待。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖/测试源码齐备后统一验证，本次不是开发轮完成。

R026 adds [MG-001–036](../../docs/技术开发/附录-原租赁媒体兼容入口与加密缓存源码.md): an original-rental local STANDARD media handler, approved Images/explicit legacy Videos/WAV speech/Responses assets, strict requests and independent scopes, AES-GCM staging, original-id HMAC replay, result capacity reserved before submission, complete authenticated results before encrypted caching/ranges, and actual node-owned HTTP/callback/cache joins. All 37 new test definitions remain uncompiled/unexecuted. Public SDK/listeners/E2E media transport/final ACK, independent readiness/hour meters/paid renewal/physical reconciliation/platform fund release, complete real recipes/low privilege/performance remain open. All 56 tasks/222 steps remain unaccepted. No SQL changes or migrations. Complete all production source, dependency wiring and test source before batch validation. This is a source checkpoint, not a completed development round.

## R026 MP-001—040 原支付边界与凭证恢复源码 / Original-payment boundaries and recovery source

R026新增[MP-001—040](../../docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md)：实际个人seller原支付范围/双公钥pin、原生RSA2 precreate/verify及有界A402、严格原Payment-Proof/AES-GCM/原生密文工件、付款单调/迟到实付/资金资格/退款累计和原范围对账源码。49项新测试定义全部未编译/运行；合成签名夹具已按固定标准库的双结果接口修正惰性初始化。平台支付事务/同事务outbox/唯一消费/已核原签名回包归档/秘密与授权注册撤销、本人HTTP/SDK/PayLauncher、独占宿主及持久原凭据恢复worker、真实退款/到账/佣金/对账单与可信usage/小时水位/账务仍待。尚无真实个人收单资格或渠道验收，不开放收费。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

R026 adds [MP-001–040](../../docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md): original personal-seller payment bindings and two key pins, a native RSA2 precreate/verify adapter, bounded A402, strict original Payment-Proof, AES-GCM/native ciphertext artifacts, monotonic and late-paid facts, funding guards, refund capacity and original-scope reconciliation. All 49 new test definitions remain uncompiled/unexecuted; synthetic-key lazy initialization now uses the pinned standard library two-result interface. Platform transactions/outbox/unique consumption/signed receipt archive/secret and authority registry, authenticated HTTP/SDK/PayLauncher, exclusive host and durable recovery workers, actual refund/payout/commission/statements and trusted usage/hour meters/ledger remain unwired. No real personal-seller/channel qualification or charging is enabled. All 56 tasks/222 steps remain open. No SQL changes/migrations. Complete all production source, actual dependency wiring and test source before batch validation. This is a source checkpoint, not a completed development round.

## R026 PT-001—040 支付事务与原凭据恢复源码 / Original-payment transactions and recovery source

R026新增[PT-001—040](../../docs/技术开发/附录-MachinePay支付事务与原凭据恢复源码.md)：原个人卖家支付/PAY意图/上下文/outbox事务、独立审核四证/销售开关、提交后一次precreate、完整签名envelope与独立归档钥环、同事务receipt/payment/channel/outbox、原Proof密文/QUERY/专用job、原capability过滤/generation恢复与实际调用关闭源码。新增前向016/DATA072—074，当前源码98规划操作/74平台表/48控制HTTP；16项新测试定义未编译/运行，SQL未迁移。正式API/worker宿主/秘密注册轮换、本人HTTP/SDK/A402/PayLauncher、原可执行资金/退款/设备/截止准入、完整退款/到账/佣金/对账单/付费续租/可信计量接受账务与真实资格仍待。全部56任务222子项开放；完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

R026 adds [PT-001–040](../../docs/技术开发/附录-MachinePay支付事务与原凭据恢复源码.md): original personal-seller payment/PAY-intent/context/outbox transactions, independent reviewer evidence and sale gates, commit-before-once precreate, complete signed envelopes and separate archive keys, atomic receipt/payment/channel/outbox updates, encrypted original-proof QUERY/jobs, capability-filtered generation recovery and actual operation joins. Forward016/DATA072–074 yields 98 planned operations/74 platform tables/48 control HTTP operations. All 16 new test definitions remain uncompiled/unexecuted; no migration ran. API/worker hosts and secret registry/rotation, HTTP/SDK/A402/PayLauncher, uniquely usable funds/current refund-device-deadline admission, full refunds/payouts/fees/statements/paid renewal/trusted metering/acceptance/ledger and real qualification remain open. All 56 tasks/222 steps remain unaccepted. Complete all production source, actual dependency wiring and test source before batch validation. This is a source checkpoint, not a completed development round.

## R026 PH-001—040 原生支付宿主与本人接口 / Native payment host and owner HTTP source

R026新增[PH-001—040](../../docs/技术开发/附录-MachinePay原生宿主与本人支付接口源码.md)：原生显式注册/独立秘密/双钥环、有界文件与原scope、专用恢复和到期原退役宿主、实际join后关闭、既有本人支付create/get两个HTTP及正式API/worker入口源码。当前50控制HTTP/98规划/74平台表，无SQL变更；12项新测试定义及既有全部R026源码均未编译/运行。SDK/Proof/A402/实际PayLauncher、原资金唯一消费/当前退款设备截止准入、完整渠道退款到账佣金对账/续租/可信计量接受账务与真实资格仍待。全部56/222开放，完整生产代码/实际接线/测试源码后统一验证；本次不是开发轮完成。

R026 adds [PH-001–040](../../docs/技术开发/附录-MachinePay原生宿主与本人支付接口源码.md): explicit native registration, independent secrets and proof/receipt keyrings, bounded rooted files, dedicated original recovery/expiry, actual joins before key release, two existing authenticated payment create/get HTTP operations and API/worker entrypoints. Current source: 50 control HTTP operations/98 planned operations/74 platform tables; no SQL changes. All 12 new test definitions and earlier R026 source remain uncompiled/unexecuted. SDK/Proof/A402/PayLauncher, unique funds/current refund-device-deadline admission, full qualified refunds/payouts/fees/statements/renewal/trusted metering/acceptance/ledger and real qualification remain open. All 56 tasks/222 steps are unaccepted. Complete all production source, actual wiring and test source before batch validation; this is not a completed round.

## R026 GF-001—040 原订单资金分配与当前准入 / Original allocation and current admission source

R026新增[GF-001—040](../../docs/技术开发/附录-原订单资金唯一分配与当前准入源码.md)：原订单唯一资金分配DATA075/前向017、原验签后独立元任务和原子READY/outbox、当前主体四证/gate/退款/期限及路由/小时租赁/密钥三消费者源码。当前50控制HTTP/98规划/75平台表；14项新增测试定义未编译/运行，017未迁移。当前仅显式零费用档；旧正向付款标记夹具升级、SDK/Proof/A402/实际PayLauncher、完整费用退款到账佣金对账/付费续租/可信计量接受账务和真实资格仍待。全部56任务222子项开放，完整生产代码/实际依赖接线/测试源码后集中验证；本次不是整轮完成。

R026 adds [GF-001–040](../../docs/技术开发/附录-原订单资金唯一分配与当前准入源码.md): unique original-order allocation DATA075/forward source 017, metadata-only admission after verified payment, atomic READY/outbox, current parties/four approvals/gate/refund/deadline guard and route/rental/scoped-key consumers. Current source: 50 control HTTP operations/98 planned operations/75 platform tables; 14 new test definitions remain uncompiled/unexecuted, and 017 is unapplied. Only the explicit zero-fee profile is wired. Legacy positive flag fixtures, SDK/Proof/A402/PayLauncher, full qualified fees/refunds/payouts/statements/renewal/trusted metering/acceptance/ledger and real qualification remain open. All 56 tasks/222 steps are unaccepted. Complete all production source, actual dependency wiring and test source before batch validation; this is not a completed round.

## R026 CK-001—040 原付款挑战与双端恢复 / Original checkout challenge and recovery source

R026新增[CK-001—040](../../docs/技术开发/附录-原订单付款挑战与双端恢复源码.md)：原卖家当前付款选项、原订单唯一付款查找、原402挑战、单Proof头提交/恢复五接口，React/Taro与React/Vite原订单付款页、安全元数据journal和会话代次隔离源码。当前55控制HTTP/103规划/124 schema/75平台表；26项新增测试定义未编译/运行，无SQL变更或迁移。真实获准PayLauncher/小程序付款能力、SDK付款前原买方授权及数据面重试、跨端回调恢复、完整费用退款到账佣金对账/付费续租/可信计量接受账务、旧正向夹具与真实资格仍待。当前端未安装获准PayLauncher，付款唤起按钮保持关闭。历史截图/GIF不能证明本次新页面；按全量代码后集中验证要求暂未重录。全部56任务222子项开放，本次不是整轮完成。

R026 adds [CK-001–040](../../docs/技术开发/附录-原订单付款挑战与双端恢复源码.md): original-seller payment options, unique original-order payment lookup, original 402 challenge, single-header proof submission/recovery, React/Taro and React/Vite original checkout panels, a metadata-only recovery journal and session-generation guards. Current source: 55 control HTTP operations/103 planned operations/124 schemas/75 platform tables; 26 new test definitions are uncompiled/unexecuted. No SQL changes or migrations. The approved actual PayLauncher/miniapp integration, prepayment original-buyer SDK authority, SDK data-plane recovery, cross-client wallet recovery, full fees/refunds/payouts/commission/statements/renewal/trusted metering/acceptance/ledger, legacy positive fixtures and real qualification remain open. No approved PayLauncher is installed: payment launch stays disabled. Existing screenshots/GIFs predate these source changes; fresh captures wait for full-source batch validation. All 56 tasks/222 steps remain open; this is not a completed round.

## R026 RF-001—040 原退款适配与加密归档 / Original refund adapter and encrypted archive source

R026新增[RF-001—040](../../docs/技术开发/附录-原退款协议与渠道恢复源码.md)：独立条件原退款profile/原意图、原生RSA2退款及原号查询、提交前UNKNOWN/3秒提交及10秒查询准备/generation/成功保持、完整原签名回执AES-GCM归档源码。refund_fee按整笔累计额处理，签名提交本身不能确认本次部分退款；原号查询完整归属及明确成功才记金融事实。32项新增测试定义未编译/运行，103规划/124 schema/75平台表/55控制HTTP不变，无SQL变更/迁移。默认Machine Pay仍仅precreate/verify；真实原交易退款资格、持久累计锁/提交水位/任务、退款host/worker/HTTP和完整费用/佣金/到账/对账链继续待补。CK真实PayLauncher与SDK付款前授权/数据面恢复、GF031旧正向夹具及全56任务222子项继续开放。先完整源码/实际接线/测试源码，再集中验证和重录媒体；本次不是开发轮完成。

R026 adds [RF-001–040](../../docs/技术开发/附录-原退款协议与渠道恢复源码.md): a separate conditional original-refund profile/intent, native RSA2 submit/query, pre-dispatch UNKNOWN preparation, three-second submit and ten-second query boundaries, generations, monotonic success and encrypted complete signed refund archives. Submit refund_fee is the original trade cumulative total; only an exact signed original-refund query can confirm this partial refund. 32 new test definitions are uncompiled/unexecuted. Counts stay at 103 planned operations/124 schemas/75 platform tables/55 control HTTP operations; no SQL changes or migrations. Default Machine Pay still exposes only precreate/verify. Actual original-transaction refund qualification, durable cumulative locks/dispatch watermarks/jobs, refund host/worker/HTTP and full fees/commission/payout/reconciliation remain open. The CK approved PayLauncher/prepayment SDK authority/data-plane recovery, GF031 legacy positive fixtures and all 56 tasks/222 steps remain open. Complete production source, actual dependency wiring and test source precede batch validation and fresh media capture; this is not a completed development round.

## R026 RT-001—040 原退款事务与宿主恢复 / Original refund transactions and native host recovery source

R026新增[RT-001—040](../../docs/技术开发/附录-原退款持久事务与宿主恢复源码.md)：原退款服务/独立当前未消费价款审批、原实付解密后RSA重验、执行清理/预算/累计守恒、同事务原退款意图/渠道/job/outbox/幂等和提交前UNKNOWN、原号恢复/双代次及原生宿主可选配置源码。新增018及DATA076/077，当前103规划/124 schema/77平台表/55控制HTTP；23项新测试定义未编译/运行，018未迁移。当前未消费价款分支不代替完整含费/已赚取价款冲销/佣金/续租/到账对账；公开退款API、审批工作台/双端售后、独立复核重试、真实原交易资格及CK/GF等仍待。全部56任务222子项开放；先完整生产源码/实际接线/测试源码，再集中验证和重录媒体。本次不是开发轮完成。

R026 adds [RT-001–040](../../docs/技术开发/附录-原退款持久事务与宿主恢复源码.md): original-refund service/current independent unused-consideration decisions, offline RSA reverification after paid-archive decryption, work/cleanup/budget/cumulative guards, atomic refund intents/channel requests/jobs/outbox/idempotency, pre-dispatch UNKNOWN, original-number recovery/dual generations and optional native host composition. New 018 and DATA076/077 keep counts at 103 planned operations/124 schemas/77 platform tables/55 control HTTP operations; 23 new test definitions are uncompiled/unexecuted and 018 is unapplied. The unused-consideration branch does not complete fees/earned-service reversals/commission/renewal/payout/reconciliation. Public refund HTTP, reviewer/aftersale UI, reviewed retries, actual original-transaction qualification and CK/GF follow-ups remain open. All 56 tasks/222 steps stay open. Complete production source, actual wiring and test source precede batch validation and fresh media; this is not a completed development round.

## R026 RA-001—040 退款申请与双端审核 / Refund applications and independent review source

R026新增[RA-001—040](../../docs/技术开发/附录-退款申请独立审核与双端售后源码.md)：原买家申请/双方查询、当前独立金融审核和原退款同事务批准、拒绝/协调撤销、七项控制HTTP/同原生宿主、Taro/React售后与Web审核台、安全原请求恢复和会话代次源码。019/DATA078仅源码，当前108规划/128 schema/78平台表/62控制HTTP；32项新测试定义未编译/运行，019未迁移。申请不是批准/渠道结果；完整费用冲销/佣金/续租/到账结算对账、独立复核重试/历史导入、完整争议举证/运营生命周期、CK/GF与真实资格仍待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

R026 adds [RA-001–040](../../docs/技术开发/附录-退款申请独立审核与双端售后源码.md): original buyer applications/participant reads, current independent financial review atomically composed with the original refund, rejection/coordinated revocation, seven control HTTP operations/same native host, Taro/React aftersale views/Web review desk and safe original-command recovery/session epochs. 019/DATA078 are source only; 108 planned operations/128 schemas/78 platform tables/62 control HTTP operations. 32 new test definitions remain uncompiled/unexecuted; 019 is unapplied. An application is neither approval nor a channel result. Full fee/earned-service reversals, commission/renewal/payout/reconciliation, reviewed retries/historical imports, dispute disclosure/reviewer lifecycle, CK/GF and actual qualification remain open. All 56 tasks/222 steps remain open. Complete production source, actual wiring and test source precede batch validation and fresh media; this is not a completed round.

## R026 DA-001—040 交付签收与可信账务 / Original delivery, independent usage and billing source

R026新增[DA-001—040](../../docs/技术开发/附录-交付签收独立计量与镜像账源码.md)：原交付/本地签名报告恢复、当前原买家唯一签收与取消、独立计量核验、整单有理累计费用/佣金差额、同事务成交资格/原预算/追加镜像账，六既有控制HTTP/同原生宿主及Taro/React暂计账单源码。020/DATA079—081仅源码，当前108规划/137 schema/81平台表/68控制HTTP；42项新增/扩展测试定义未编译/运行，020未迁移。实际结果传输/本地签收程序、独立计量生产端/真实资格、同卖家重派/E2E换端/媒体/持久超时/争议、完整费用冲正/续租/到账对账、历史恢复、CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

R026 adds [DA-001–040](../../docs/技术开发/附录-交付签收独立计量与镜像账源码.md): original delivery/local signed-report recovery, unique current-buyer acceptance/cancellation, independent metering verification, cumulative rational price/commission deltas, atomic qualification/original budget/append-only mirrors, six existing control operations/same native host and Taro/React provisional bills. 020/DATA079–081 are source only; 108 planned operations/137 schemas/81 platform tables/68 control HTTP operations. 42 new/extended test definitions remain uncompiled/unexecuted; 020 is unapplied. Actual result transport/local buyer receipt, the independent meter producer/real qualification, same-seller retry/E2E rewrap/media/durable expiry/disputes, full fee reversals/renewal/payout/reconciliation, reviewed history recovery and CK/GF remain open. All 56 tasks/222 steps remain open. Complete production source, actual wiring and test source precede batch validation and fresh media; this is not a completed round.

## R026 DC-001—045 原结果传输与本地接收 / Original result transport and local receipt source

R026新增[DC-001—045](../../docs/技术开发/附录-原结果分块传输与本地接收源码.md)：PLAINTEXT/STANDARD原结果分块AEAD保存/完整核验、原提供方上传与原状态恢复、当前买家session绑定短时只读授权、原生加密接收和明确导出、React/Taro与Web显式本地核对签收、取消拒绝/过期退役及七HTTP源码。021/DATA082—084仅源码，当前115规划/150 schema/84平台表/75控制HTTP；40项新测试定义未编译/运行，021未迁移。平台能解密此档内容，不是E2E盲转；SDK/提供方守护编排、独立计量生产/真实资格、E2E/媒体/同卖家重派/持久超时、完整费用冲正/续租/到账对账、历史恢复与CK/GF继续待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

R026 adds [DC-001–045](../../docs/技术开发/附录-原结果分块传输与本地接收源码.md): original PLAINTEXT/STANDARD chunked AEAD storage/full verification, provider upload/original status recovery, current-session scoped read-only delegation, native encrypted receipt/explicit export, React/Taro and Web local review, cancellation/rejection/expiry retirement and seven HTTP operations. 021/DATA082–084 are source only; 115 planned operations/150 schemas/84 tables/75 control HTTP operations. 40 new test definitions are uncompiled/unexecuted; 021 is unapplied. The platform can decrypt this profile: it is not E2E. SDK/provider-daemon wiring, the independent meter producer/real qualification, E2E/media/same-seller retry/durable expiry, full fee reversals/renewals/payout/reconciliation, reviewed history and CK/GF remain open. All 56 tasks/222 steps remain open. Complete source/actual wiring/test source precede batch validation and fresh media; this is not a completed round.

## R026 SI-001—040 标准SDK原订单入口 / Original native SDK ingress source

R026新增[SI-001—040](../../docs/技术开发/附录-标准SDK原订单文本入口源码.md)：三协议非流式原生JSON入口、原请求幂等、同原订单/预算/加密输入/首次租约事务、原API key只读结果/完整校验、有界等待/并发和可选原生宿主实际join源码。31项新测试定义全部未编译/运行。115规划控制操作/150 schema/84平台表/75控制HTTP不变，另有3个数据面入口；无SQL或迁移。实时SSE/提供方常驻编排、SDK付款前授权/获准PayLauncher、E2E/媒体/独立计量/真实资格、持久签收超时/争议、完整结算对账及CK/GF仍待。全部56任务222子项保留，按CF-01—05先完整生产源码/实际依赖/测试源码，再集中验证和重录媒体；本次不是整轮完成。

R026 adds [SI-001–040](../../docs/技术开发/附录-标准SDK原订单文本入口源码.md): three non-streaming native text SDK endpoints, original request idempotency, atomic original-order/budget/encrypted-input/first-lease admission, same-key read-only fully verified results, bounded waiting/concurrency and optional native host with actual caller join. 31 new test definitions are uncompiled/unexecuted. The 115 planned control operations/150 schemas/84 tables/75 control HTTP registrations stay unchanged; three data-plane endpoints are separate. No SQL changes or migrations. Live SSE/provider-daemon orchestration, SDK pre-payment authorization/approved PayLauncher, E2E/media/independent meters/real qualification, durable buyer deadlines/disputes, complete settlement/reconciliation and CK/GF remain open. All 56 tasks/222 steps stay in the same round. CF-01–05 require complete source/actual wiring/test source before batch validation and new media; this is not a completed round.

## R026 PD-001—045 原生提供方常驻编排 / Original native provider orchestration source

R026新增[PD-001—045](../../docs/技术开发/附录-原生提供方常驻接单与签名续期源码.md)：原生host-run常驻接单、独立本地批准/GPU维护预热、冻结内核和逐原manifest绑定、单控制owner/实际本地资源心跳、原进度回执/签名续期、原RECEIVE与当前摘要分离、原结果上传/清理及READY和原清理ACK后本地缓存退役、关闭实际join源码。31项新测试定义全部未编译/运行，1项历史定义改名。115规划控制操作/150 schema/84平台表/75控制HTTP及3个SDK数据面入口不变，无SQL或迁移。当前仅PLAINTEXT/STANDARD原生文本；其他内核守护编排/实时SSE/E2E/媒体/独立计量与真实资格、SDK付款前授权/获准PayLauncher、原空claim版本恢复/旧进程托管/容量轮换/崩溃密文回收、同卖家重派/持久超时/争议、完整结算对账和CK/GF仍待。全56任务222子项保留；CF01—05要求全量生产接线及测试源码后集中验证/重录媒体；本次不是开发轮完成。

R026 adds [PD-001–045](../../docs/技术开发/附录-原生提供方常驻接单与签名续期源码.md): explicit native host-run orchestration, independently approved local GPU warm-up, frozen resident kernels and per-original-manifest binding, one control owner with actual local-gate heartbeat, durable original progress/signed continuation, immutable RECEIVE versus current lease hashes, original output/cleanup recovery, local cache retirement after remote READY and cleanup ACK, and joined shutdown source. 31 new test definitions are uncompiled/unexecuted; one historical definition is renamed. The 115 planned control operations/150 schemas/84 tables/75 control HTTP and three SDK data-plane registrations stay unchanged; no SQL/migration. Only PLAINTEXT/STANDARD native text is wired. Other engine daemons/live SSE/E2E/media/independent meters/real qualification, SDK pre-payment authorization/approved PayLauncher, empty-claim version recovery/old-process custody/capacity rotation/crash-ciphertext cleanup, same-seller retry/durable deadlines/disputes, full settlement/reconciliation and CK/GF remain open. All 56 tasks/222 steps stay in this round. Complete production wiring and test source precede batch validation and new media under CF01–05; this is not a completed development round.

## R026 KE-001—050 端点密钥与签名密文流 / Endpoint keys and signed cipher source

R026新增[KE-001—050](../../docs/技术开发/附录-端点密钥与签名二进制密文流源码.md)：固定libsodium/JCS依赖、原OS秘密根/单写者AEAD密钥库、分用途钥与八项元数据CLI、独立pin/原轮换回执恢复/撤销及join、签名BINARY_STREAM_1/加密END/仅密文摘要清单/无钥结构检查、原双方用途组合/完整输入屏障/同库预检/独立传输期限源码。31项新测试定义未编译/运行，依赖工具未调用。新增独立未发布envelope Schema，115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。平台E2E授权/盲转持久化及原密文补传、本机SDK/实际Host/LOCAL_SEGMENTED_1、Android JNI/媒体/有界重排、原签收/独立计量及真实资格仍待；不能称完整可用或合格E2E。全部56任务222子项继续保留，先完整生产接线/测试源码再集中验证和重录媒体；本次不是开发轮完成。

R026 adds [KE-001–050](../../docs/技术开发/附录-端点密钥与签名二进制密文流源码.md): pinned libsodium/JCS source, original OS-root/single-writer AEAD key vault, separate key purposes and eight metadata CLI operations, independent pins/original rotation-receipt recovery/revocation/join, signed BINARY_STREAM_1/encrypted END/ciphertext-only manifest/opaque structural inspection, exact-party composition/full INPUT barrier/shared preflight and separate transport deadlines. 31 new test definitions are uncompiled/unexecuted; the dependency tool has not run. An independent unpublished envelope schema is added; 115 planned control operations/150 existing registered schemas/84 tables/75 control HTTP and three SDK data-plane registrations stay unchanged, with no SQL/migration. Platform E2E authorization/blind storage/original retransmission, local SDK/actual Host/LOCAL_SEGMENTED_1, Android JNI/media/bounded reorder, original acceptance/independent meters and real qualification remain open. This is not a usable or qualified complete E2E path. All 56 tasks/222 steps stay open; complete production wiring/test source precede batch validation and new media. This is not a completed development round.

## R026 IC-001—050 原密文托管与不可变补传 / Original cipher custody and retry source

R026新增[IC-001—050](../../docs/技术开发/附录-原密文托管与不可变补传源码.md)：原OS根/单写者AEAD密文托管、完整预留/WRITING先于加密生产、READY原清单重放/中断不重加密、原签名对象完整检查/原字节范围补传、无私钥副本公钥用途与撤销、串行过期清理/满双槽仍可取消/实际join、父节点双owner先同时取消、四原生组合API/三元数据CLI源码。26项新测试定义未编译/运行，含4项独立native-tag组合。本地托管不是LOCAL_SEGMENTED_1、私有END/执行/签收/可信usage；平台E2E原授权与无钥持久化/真实网络恢复、SDK/Host私有执行/Android JNI/媒体/全局4MiB背压重排/独立计量与真实资格、未知替换残留显式恢复仍待。115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。全56任务222子项保留，先完整生产接线及测试源码再集中验证/重录媒体；本次不是开发轮完成。

R026 adds [IC-001–050](../../docs/技术开发/附录-原密文托管与不可变补传源码.md): original OS-root/single-writer AEAD ciphertext custody, full reservation/durable WRITING before encryption, original READY-manifest replay/no re-encryption after interruption, complete signed opaque checks/exact-byte ranges, public-only key custody/revocation, serial expiry/full-slot cancellation/actual join, both parent owners canceled before either join, four native APIs and three metadata CLI operations. 26 new test definitions are uncompiled/unexecuted, including four separate native-tag compositions. This is not LOCAL_SEGMENTED_1, private END, execution, acceptance or trusted usage. Platform E2E grants/blind persistence/actual network recovery, local SDK/private Host/Android JNI/media/global 4 MiB flow and reorder/independent meters/real qualification and explicit unknown-replacement recovery remain open. 115 planned control operations/150 existing registered schemas/84 tables/75 control HTTP and three SDK data-plane registrations stay unchanged; no SQL/migration. All 56 tasks/222 steps remain in the same CODE_FIRST round; complete production wiring/test source precede batch validation and new media. This is not a completed round.

## R026 ER-001—050 账户设备公钥目录 / Account and device public endpoint directory source

R026新增[ER-001—050](../../docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md)：ER补入公共公钥/轮换验签隔离、原账户设备绑定与历史key用途占用、当前角色和设备证明、原请求引用重放后查当前、连续无分叉轮换/明确版本撤销、本人有界列表和原C2C订单发现、六HTTP及同DB原生宿主接线、客户端AEAD原意图/原证明发布和五元数据CLI源码。022/DATA085—086仅源；当前121控制规划/158schema/86平台表/81控制HTTP及3个SDK入口。账户登记不是独立信任、内容私钥持有或执行/资金/密文通道授权；旧明文租约不放开。平台E2E grant/无钥持久化/SDK与实际Host私有推理/独立信任及本机配对UI/JNI/媒体、全局4MiB流控/有界重排/LOCAL_SEGMENTED_1/独立计量/原签收与真实资格、过期或丢钥显式恢复/未知文件残留恢复和全部其余56/222生产接线继续待。测试源码未编译运行、022未迁移；同一R026全量代码及测试源码齐备后集中验证，不是开发轮完成。 本次35项新测试定义未执行，其中2项独立native组合；无新截图或录屏。

R026 adds [ER-001–050](../../docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md): public-only bundle/rotation verification, current account/device binding, immutable public-key purpose claims, reference-only idempotency with current rereads, non-forking signed rotation, explicit version revocation, bounded own listings, original C2C order discovery, six HTTP registrations/the same native DB host, original AEAD client publication intents and five metadata CLI actions. 022/DATA085–086 are source only: 121 planned operations/158 schemas/86 tables/81 control HTTP and three SDK entries. 35 new test definitions including two independent native compositions are uncompiled/unexecuted; 022 is unapplied and no new media is captured. Account binding proves neither independent endpoint trust nor content-key possession, funds, execution or a cipher-channel grant. Existing plaintext lease guards stay closed to E2E. Platform E2E grants/blind storage, private SDK/Host execution, trusted pairing UI, JNI/media, global 4MiB flow/reorder, LOCAL_SEGMENTED_1, independent meters/receipts/real qualification, explicit expired/lost-key and unknown-file recovery and all other production wiring remain open. All 56 tasks/222 steps stay in the same CODE_FIRST round; this is not a completed round.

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
