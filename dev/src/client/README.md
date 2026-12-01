# Native provider control / 原生提供方控制

## R020 宿主库与初始化 / Native host

独立pin/原订单批准和持久claim journal已接到InputAdapter及既有双围栏。CLI仅host-init/host-status，实际引擎仍未提供；先停止监督循环再关闭父Store。Windows DPAPI/ACL原生验证与Linux交叉构建分开登记。

[完整EH约束与准确JSON字段](../../../docs/技术开发/附录-原生执行宿主与内容适配接线.md) · [当前源码证据](../../tests/evidence/R020-验证报告.md)。历史R008—R019命令和边界保留，当前检查使用--round R020。

R011 adds client/supervisor: a running watchdog, frozen exact backend bindings, one-shot submission, original-query recovery, expiry/cancel/cleanup retries and bounded shutdown. node.NewSupervisor/RunSupervised retains the same OS lock and couples control failure/drain to cleanup. The adapters in tests are synthetic metadata components; production engine adapters, process isolation and content handling remain pending.

R011新增执行监督与原生控制联动；仍不开放CLI任务领取/内核/信任配置，不授GPU资格。详见[监督实施细则](../../../docs/技术开发/附录-原生执行监督与后端恢复实施细则.md)，核验当前源码使用--round R011。

R010 adds a native SQLite metadata inbox, signed Lease verification, one physical-resource gate and conservative stop/cleanup recovery. Explicit execution-init/status initialize/read only; no kernel, lease claimant, content decryption or paid execution is enabled. The original OS lock and encrypted node journal anchor the new database once; lost files are never recreated automatically.

R010新增client/execution与protocol/executionlease：原命令去重、双围栏、受管本地/任务/维护共门闩、到期/重开隔离和owner比较清理。SQLite只存限定元数据，prompt/输出/内容钥不进入库；它不是加密内容库。完整RuntimeSupervisor、平台发行/信任钥、真实适配器/停止/清理和租赁父owner仍待。

| New path / 新路径 | Responsibility / 职责 |
| --- | --- |
| execution | Bounded SQLite inbox, generations, one-shot submit reservation and cleanup CAS / 有界收件箱、代次、一次提交与清理比较更新 |
| protocol/executionlease | Strict signed Lease + independent approved plan binding / 严格签名租约及独立计划绑定 |
| node/execution.go | Once-only encrypted anchor and private SQLite lifecycle / 加密一次锚定及私有库生命周期 |

See [R010 details](../../../docs/技术开发/附录-原生执行收件箱与资源门闩实施细则.md) and [all remaining tasks](../../progress/README.md). Compile current sources with 核验原生源码.py --round R010; historical R008 commands below describe the original control baseline.

R008 implements the p11-node control foundation in the shared Go module. Windows current-user DPAPI is locally exercised; Linux Secret Service is implemented but has protocol-fixture/cross-build evidence only. This is not an inference engine, resource scheduler, content encryption gateway or complete provider release.

R008实现原生控制基座：本人显式初始化/登记/前台运行，加密本地状态及原命令恢复。当前心跳只报UNKNOWN，execution_enabled=false，不自授可售资格，不接受任务、下载模型、启动内核或打开监听端口。

| Path / 路径 | Responsibility / 职责 |
| --- | --- |
| cmd/p11-node | Foreground CLI; bounded stdin, safe output and cancellation / 前台命令、受控标准输入、安全状态和取消 |
| node | OS key adapters, AEAD journal, process locks, recovery and heartbeat / 系统钥库、加密日志、进程锁、恢复及心跳 |
| protocol/devicecontrol | Shared API/native DTOs, enrollment transport and request proofs / 服务端共用DTO、登记传输及签名证明 |

Build from the repository root / 从项目根构建：

```text
python -X utf8 dev/tools/核验原生源码.py --round R008
```

Outputs remain under runtime/bin. Explicit commands are init, enroll, recover, status, heartbeat and run, all requiring --state with an absolute private directory. init consumes public JSON on piped stdin; enroll consumes the once-only owner pairing token on piped stdin. No secret arguments/environment or plaintext fallback are supported. Never initialize over existing state after an unknown result.

输出在runtime/bin。所有命令均显式指定本人绝对状态目录；新建目录的父目录须已存在。Windows用本人/SYSTEM ACL和DPAPI；Linux需本人已解锁且运行中的Secret Service。缺钥、坏状态、重复写进程均停止，不静默重建身份。对外只输出不含秘密的型号/设备/版本/序号投影。临时数据、模型及凭据不能进入本源码目录。

See [bilingual usage](../../repository/USAGE.md), [complete recovery specification](../../../docs/技术开发/附录-原生提供方控制代理与本地恢复.md) and [R008 evidence](../../tests/evidence/R008-验证报告.md). Future Windows/Linux engine adapters and LMA-derived Android execution remain separate pending work. No local virtualization is used or required.

## R021 原生LLM源码

[42项原生worker/管道细则](../../../docs/技术开发/附录-原生LLM受限管道与可替换worker.md)；源码在client/adapters/llamaworker与client/kernels/llama-worker。本机批准原物理资源/模型/模板，原提交一次、独立取消、128KiB输出、同步后清理；空上下文和退出保持UNKNOWN，撤销不能被迟到完成回执覆盖。合成C ABI实进程测试不是实际模型/GPU/LP/E2E资格，节点CLI执行保持关闭。

## R026 KE-001—050 端点密钥与签名密文流 / Endpoint keys and signed cipher source

R026新增[KE-001—050](../../../docs/技术开发/附录-端点密钥与签名二进制密文流源码.md)：固定libsodium/JCS依赖、原OS秘密根/单写者AEAD密钥库、分用途钥与八项元数据CLI、独立pin/原轮换回执恢复/撤销及join、签名BINARY_STREAM_1/加密END/仅密文摘要清单/无钥结构检查、原双方用途组合/完整输入屏障/同库预检/独立传输期限源码。31项新测试定义未编译/运行，依赖工具未调用。新增独立未发布envelope Schema，115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。平台E2E授权/盲转持久化及原密文补传、本机SDK/实际Host/LOCAL_SEGMENTED_1、Android JNI/媒体/有界重排、原签收/独立计量及真实资格仍待；不能称完整可用或合格E2E。全部56任务222子项继续保留，先完整生产接线/测试源码再集中验证和重录媒体；本次不是开发轮完成。

R026 adds [KE-001–050](../../../docs/技术开发/附录-端点密钥与签名二进制密文流源码.md): pinned libsodium/JCS source, original OS-root/single-writer AEAD key vault, separate key purposes and eight metadata CLI operations, independent pins/original rotation-receipt recovery/revocation/join, signed BINARY_STREAM_1/encrypted END/ciphertext-only manifest/opaque structural inspection, exact-party composition/full INPUT barrier/shared preflight and separate transport deadlines. 31 new test definitions are uncompiled/unexecuted; the dependency tool has not run. An independent unpublished envelope schema is added; 115 planned control operations/150 existing registered schemas/84 tables/75 control HTTP and three SDK data-plane registrations stay unchanged, with no SQL/migration. Platform E2E authorization/blind storage/original retransmission, local SDK/actual Host/LOCAL_SEGMENTED_1, Android JNI/media/bounded reorder, original acceptance/independent meters and real qualification remain open. This is not a usable or qualified complete E2E path. All 56 tasks/222 steps stay open; complete production wiring/test source precede batch validation and new media. This is not a completed development round.

## R026 IC-001—050 原密文托管与不可变补传 / Original cipher custody and retry source

R026新增[IC-001—050](../../../docs/技术开发/附录-原密文托管与不可变补传源码.md)：原OS根/单写者AEAD密文托管、完整预留/WRITING先于加密生产、READY原清单重放/中断不重加密、原签名对象完整检查/原字节范围补传、无私钥副本公钥用途与撤销、串行过期清理/满双槽仍可取消/实际join、父节点双owner先同时取消、四原生组合API/三元数据CLI源码。26项新测试定义未编译/运行，含4项独立native-tag组合。本地托管不是LOCAL_SEGMENTED_1、私有END/执行/签收/可信usage；平台E2E原授权与无钥持久化/真实网络恢复、SDK/Host私有执行/Android JNI/媒体/全局4MiB背压重排/独立计量与真实资格、未知替换残留显式恢复仍待。115控制规划/150既有schema登记/84表/75控制HTTP及3个SDK入口不变，无SQL/迁移。全56任务222子项保留，先完整生产接线及测试源码再集中验证/重录媒体；本次不是开发轮完成。

R026 adds [IC-001–050](../../../docs/技术开发/附录-原密文托管与不可变补传源码.md): original OS-root/single-writer AEAD ciphertext custody, full reservation/durable WRITING before encryption, original READY-manifest replay/no re-encryption after interruption, complete signed opaque checks/exact-byte ranges, public-only key custody/revocation, serial expiry/full-slot cancellation/actual join, both parent owners canceled before either join, four native APIs and three metadata CLI operations. 26 new test definitions are uncompiled/unexecuted, including four separate native-tag compositions. This is not LOCAL_SEGMENTED_1, private END, execution, acceptance or trusted usage. Platform E2E grants/blind persistence/actual network recovery, local SDK/private Host/Android JNI/media/global 4 MiB flow and reorder/independent meters/real qualification and explicit unknown-replacement recovery remain open. 115 planned control operations/150 existing registered schemas/84 tables/75 control HTTP and three SDK data-plane registrations stay unchanged; no SQL/migration. All 56 tasks/222 steps remain in the same CODE_FIRST round; complete production wiring/test source precede batch validation and new media. This is not a completed round.

## R026 ER-001—050 账户设备公钥目录 / Account and device public endpoint directory source

R026新增[ER-001—050](../../../docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md)：ER补入公共公钥/轮换验签隔离、原账户设备绑定与历史key用途占用、当前角色和设备证明、原请求引用重放后查当前、连续无分叉轮换/明确版本撤销、本人有界列表和原C2C订单发现、六HTTP及同DB原生宿主接线、客户端AEAD原意图/原证明发布和五元数据CLI源码。022/DATA085—086仅源；当前121控制规划/158schema/86平台表/81控制HTTP及3个SDK入口。账户登记不是独立信任、内容私钥持有或执行/资金/密文通道授权；旧明文租约不放开。平台E2E grant/无钥持久化/SDK与实际Host私有推理/独立信任及本机配对UI/JNI/媒体、全局4MiB流控/有界重排/LOCAL_SEGMENTED_1/独立计量/原签收与真实资格、过期或丢钥显式恢复/未知文件残留恢复和全部其余56/222生产接线继续待。测试源码未编译运行、022未迁移；同一R026全量代码及测试源码齐备后集中验证，不是开发轮完成。 本次35项新测试定义未执行，其中2项独立native组合；无新截图或录屏。

R026 adds [ER-001–050](../../../docs/技术开发/附录-账户设备公钥目录与原请求发布源码.md): public-only bundle/rotation verification, current account/device binding, immutable public-key purpose claims, reference-only idempotency with current rereads, non-forking signed rotation, explicit version revocation, bounded own listings, original C2C order discovery, six HTTP registrations/the same native DB host, original AEAD client publication intents and five metadata CLI actions. 022/DATA085–086 are source only: 121 planned operations/158 schemas/86 tables/81 control HTTP and three SDK entries. 35 new test definitions including two independent native compositions are uncompiled/unexecuted; 022 is unapplied and no new media is captured. Account binding proves neither independent endpoint trust nor content-key possession, funds, execution or a cipher-channel grant. Existing plaintext lease guards stay closed to E2E. Platform E2E grants/blind storage, private SDK/Host execution, trusted pairing UI, JNI/media, global 4MiB flow/reorder, LOCAL_SEGMENTED_1, independent meters/receipts/real qualification, explicit expired/lost-key and unknown-file recovery and all other production wiring remain open. All 56 tasks/222 steps stay in the same CODE_FIRST round; this is not a completed round.

## R026 BT-001—050 原订单密文授权与无钥转发 / Original order blind transfer source

R026新增[BT-001—050](../../../docs/技术开发/附录-原订单密文授权与无钥转发源码.md)：BT新增公开密文格式隔离、原C2C资金/预算与指定双方公钥的原调用准备、原签名清单/32KiB原密文分块/32块窗口补传、逐块完整opaque检查/原字节读取/撤回与原生有界清理、九HTTP及同DB实际宿主源码。023/DATA087—089仅源；当前130控制规划/170schema/89平台表/90控制HTTP及3个既有SDK入口。READY只证明原签名密文结构；不授予GPU/执行/私有END/签收/可信usage，不释放原预算。OUTPUT因独立E2E租约/Host未齐备关闭。实际E2E资源租约和私有推理/SDK受控入口/独立信任配对UI/JNI/媒体、LOCAL_SEGMENTED_1、全局4MiB流控重排、原签收和独立计量、过期丢钥与未知文件显式恢复/真实资格及全部56/222其余生产接线仍待。同一R026所有代码与测试源码齐备后集中验证；本次不是开发轮完成。 本次27项测试定义含2项native组合，全部未编译运行；没有新截图/录屏。

R026 adds [BT-001–050](../../../docs/技术开发/附录-原订单密文授权与无钥转发源码.md): public-only original cipher wire verification, current funded C2C call preparation and frozen worst-case budget reservation, original signed manifest/32KiB immutable chunks/a 32-chunk retry window, streaming opaque inspection, original-byte reads, revocation/expiry cleanup and nine same-store native HTTP registrations. 023/DATA087–089 are unapplied source: 130 planned operations/170 schemas/89 tables/90 control HTTP and three existing SDK entries. 27 new test definitions including two native compositions are uncompiled and unexecuted; no new media. Transport READY establishes signed opaque structure only. It grants neither GPU/execution nor private END/acceptance/trusted usage and never releases budget. OUTPUT stays closed pending the separate E2E issuer/Host. Actual private execution/resource leases, local SDK entry, independently trusted pairing UI, JNI/media, LOCAL_SEGMENTED_1, global 4MiB flow/reorder, private receipts/independent metering, explicit lost/expired-key and orphan-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BE-001—050 加密执行租约与私有输入准入 / Blind execution admission source

R026新增[BE-001—050](../../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md)：BE新增独立E2E manifest/本机批准、原物理门闩原子签发/领取/恢复、45秒顺序追加续期/停止隔离/原代数清理、完整私有输入一次能力/公开撤销监听、原Supervisor与llama.cpp专用提交桥及四HTTP同Service宿主源码。024/DATA090—092仅源；当前134控制规划/176schema/92平台表/94控制HTTP及3个既有SDK入口。条件性租约仍要求私有AEAD/END/本机政策；清理不释放原预算或证明usage/接受。常驻E2E Host命令日志/恢复/配置CLI、私有输出/delivery/签收、SDK本机入口/JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量、显式密钥/未知文件恢复和其余56/222生产接线仍待。同一R026全量生产接线和测试源码齐备后集中验证；本次不是开发轮完成。 本次26项新测试定义含3项native组合，均未编译运行；没有新截图/录屏。

R026 adds [BE-001–050](../../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md): independent E2E manifest/local approval, original physical-lock issuance/claim/recovery, append-only 45-second revisions, revocation/quarantine/exact-generation cleanup, complete private-input capability/public-only revocation watch, original Supervisor/native llama.cpp submission bridge and four same-service HTTP bindings. 024/DATA090–092 are unapplied source: 134 planned operations/176 schemas/92 tables/94 control HTTP and three existing SDK entries. 26 new test definitions including three native compositions are uncompiled/unexecuted; no new media. A lease still requires private AEAD/END/local-policy checks. Cleanup grants no usage, acceptance or budget release. Resident E2E Host journal/recovery/configuration/CLI, private output/delivery/receipts, local SDK entry, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow/independent metering, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BO-001—050 原密文输出交付与本地读取回执 / Original blind output delivery source

R026新增[BO-001—050](../../../docs/技术开发/附录-原密文输出交付与本地读取回执源码.md)：BO新增原E2E输出预留/独立有界输送、完整密文封存后的真实asset/envelope/delivery原子登记、私有完整消费/独立receipt签名及原字节最终登记、三项同Service HTTP源码。025/DATA093—094仅源；当前137控制规划/179schema/94平台表/97控制HTTP及3个既有SDK入口。读回执不是业务接受或可信usage；不释放原预算、不延长计算；旧验收路径关闭。常驻E2E Host命令日志/恢复/CLI和输出排空/三协议、SDK本机入口/买方回执持久命令日志、JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量与正式接受、显式密钥/未知文件恢复及全部其余56/222生产接线仍待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次27项新测试定义含6项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BO-001–050](../../../docs/技术开发/附录-原密文输出交付与本地读取回执源码.md): original E2E output reservation/bounded transport, real asset/envelope/delivery registration after complete ciphertext inspection, scoped private consumption/separate buyer receipt signatures, immutable original read-claim persistence and three same-service HTTP routes. 025/DATA093–094 are unapplied source: 137 planned operations/179 schemas/94 tables/97 control HTTP and three existing SDK entries. 27 new test definitions including 6 native compositions are uncompiled/unexecuted; no new media. Read claims never grant business acceptance, trusted usage, budget release or longer compute; legacy acceptance remains closed. Resident E2E Host journal/recovery/CLI/native output drain/three-protocol encoding, local SDK entry/buyer receipt command journal, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow, independent usage/business acceptance, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BH-001—050 常驻加密执行与原密文生产接线 / Resident blind execution host source

R026新增[BH-001—050](../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md)：BH新增独立E2E常驻Host配置/AEAD日志、原领取回执与有界空轮询、预先RECEIVE/续期/私有输入一次提交、原生私有三协议输出/受控加密管道/原密文生产补传、实际清理及五CLI源码。026/DATA095—096仅源；当前137控制规划/179schema/96平台表/97控制HTTP及3个既有SDK入口。旧T1仍分离，无明文结果库/内容端口或虚拟化。SDK可信入口/买方回执日志/完整协议消费、JNI/媒体、独立E2E计量/正式接受、LOCAL_SEGMENTED_1/全局4MiB流控、过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余全部56/222继续待。同一R026全部生产及测试源码齐备后集中验证，本次不是整轮完成。 本次32项新测试定义含3项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BH-001–050](../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md): independent resident E2E Host configuration/AEAD commands, permanent original claim outcomes and bounded monotonic empty polls, early RECEIVE/original signed renewals/once-only private submit, native private three-protocol output, owned encryption pipes/original ciphertext production and retransmission, actual cleanup and five CLI entries. 026/DATA095–096 are unapplied source: 137 planned operations/179 schemas/96 tables/97 control HTTP and three existing SDK entries. 32 new test definitions including 3 native crypto compositions remain uncompiled/unexecuted; no new media. Native T1 stays separate; no plaintext result database, content listener or virtualization is added. Trusted buyer SDK/receipt journal/complete protocol consumer, JNI/media, independent E2E usage/business acceptance, LOCAL_SEGMENTED_1/global 4MiB flow, expired-unreceived/orphan/key/original-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.

## R026 BC-001—050 买方本机SDK与原读取回执恢复 / Buyer local SDK and original receipt recovery source

R026新增[BC-001—050](../../../docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md)：BC新增原买方AEAD命令/独立批准与本机凭据、原请求HMAC/输入一次加密及补传/原签发pin、三标准回环SDK入口、完整私有三协议消费者/成功尾屏障、原密文缓存/原签名回执先保存及原POST恢复、原Node父所有者与五CLI源码。当前137控制规划/179schema/96表/97控制HTTP及3个既有平台SDK、3个独立本机SDK路径；无新SQL/DDL。读回执不是SDK进程收妥/业务接受/可信计量/资金释放；可信配对与批准更新UI/LAN、JNI/媒体、独立计量接受、LOCAL_SEGMENTED_1/全局流控容量预留、过期签发证明和中断原状态显式恢复及其余全部56/222继续待。同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项测试定义含6项native组合，均未编译运行；替身不证明真实模型/资金，无新截图或录屏。

R026 adds [BC-001–050](../../../docs/技术开发/附录-买方本机SDK与原读取回执恢复源码.md): an independently approved buyer AEAD command journal, scoped local credentials and key/body HMAC, original input encryption/upload and pinned issuance, three standard loopback SDK paths, complete private JSON/SSE consumers with held success tails, original ciphertext caching, durable signed read receipts before POST and exact-byte recovery, native parent ownership and five CLI entries. 39 test definitions including 6 native compositions remain uncompiled/unexecuted; synthetic platform responses do not prove a real model or payment. No SQL/DDL or new media. Initialize the existing node/key/cipher roots and independent peer trust, then use buyer-new-key, buyer-init, buyer-status, buyer-run or buyer-resume-receipt. A local p11b credential chooses one original funded C2C route; the SDK sends its standard model/body and a stable Idempotency-Key to the explicit loopback /v1 base. Startup account authorization stays in process; WEB Cookie/Origin/CSRF and MINIAPP Bearer keep their original rules. Retries preserve the original command/input/ciphertext/receipt. Read completion is not SDK delivery, business acceptance, trusted usage or settlement. Trusted pairing/approval updates/LAN, JNI/media, independent E2E usage/acceptance, LOCAL_SEGMENTED_1/global flow/capacity reservation, expired-issuance and interrupted-state recovery and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; testing waits for all production and test source.

## R026 BR-001—050 买方原签发与中断读取恢复 / Original buyer issuance and interrupted read recovery source

R026新增[BR-001—050](../../../docs/技术开发/附录-买方原签发与中断读取恢复源码.md)：BR新增原首版签发只读证据/INT-138、未知与过期签发原日志恢复、同原INBOUND文件完整前缀比较后续传、READING中断的明确版本化决定/追加审计/采用同原签名或一次完整私有重读，以及原父所有者下七CLI源码。当前138控制规划/180schema/96表/98控制HTTP及3个平台SDK/3个本机SDK路径；无新SQL/DDL。历史证明不恢复执行权；普通SDK不自动重开READING，出站加密中断仍关闭；读完不是业务接受/可信计量/资金释放。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次29项新测试定义含6项native组合，均未编译运行；构造日志/替身不证明真实崩溃、模型或资金，无新截图/录屏。

R026 adds [BR-001–050](../../../docs/技术开发/附录-买方原签发与中断读取恢复源码.md): read-only retained revision-one issuance evidence (INT-138), original buyer journal recovery after an unknown or expired response, bounded prefix-verified resume of the same INBOUND ciphertext file, and explicit versioned recovery of an interrupted unpublished read. Historical evidence grants no execution permission. Ordinary SDK retries keep READING closed; a bounded explicit decision adopts the same existing signed receipt or authorizes one complete original private read, durably saves its receipt before the original POST, and retains all original order/device/ciphertext/receipt identities. Use buyer-status to obtain the original command/output hash/planned receipt/recovery revision, then buyer-recover-issuance for metadata only or buyer-recover-read with the explicit original recovery request. Together with the five existing entries there are seven buyer CLI commands. Account authorization stays in process; retain the same SDK key/body for any subsequent response retry. 29 new test definitions including 6 native compositions remain uncompiled/unexecuted. Synthetic platform replies and constructed crash snapshots prove neither real crashes nor model/device/payment behavior. Current source counts: 138 planned controls / 180 schemas / 96 platform tables / 98 control HTTP handlers, plus three platform SDK and three local SDK paths. No SQL/DDL, migration or new media. OUTBOUND encryption restart remains closed. Unknown file/key recovery, provider orphan stopping, trusted pairing/approval UI/LAN, JNI/media, independent usage/business acceptance/settlement, global flow/capacity and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; batch validation waits for all production and test source.
