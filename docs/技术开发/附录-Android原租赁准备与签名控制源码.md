# Android 原租赁准备与签名控制源码

> **20261202暂停时草稿。** AR001—050 / IMP228—235尚未完成正式编号登记、机器契约和全部接线；integration-patches尚未加入mesh_rental。以下包含计划/源码意图，不是已实现闭环或通过证据。真实暂停状态见[进度说明](../../20261202进度说明文档.md)。

2026-12-02，R026，AR-001—050 / IMP-R026-228—235。**SOURCE_ONLY，尚未编译、测试或运行 APK。** 本次接入手机的原租赁批准、凭据/控制协议、实际共享执行门闩和本机准备生命周期。全部 56 个任务、222 个子项继续保留。

## 当前能力与边界

上游仍固定为 LMA `0ca9445b1196ebd808b7c186ceda6ca79ffe0831`、v1.0.0/code65；原文件、锁、许可不修改。本次新增代码在派生 overlay，原生 Go 只补入 `LMA_LOCAL` 的原准备清单解析规则。没有把手机伪装成 Windows/ComfyUI，也不生成假的 job/attempt/fencing token。

当前实际调用链：本人导入并核对原租赁配置 → 独立签发钥和原设备身份 → 核已安装的模型/配方/引擎二进制与 CPU/Vulkan 选择 → 原 Keystore/文件锁下记录 owner_session_id 对应的原会话、资源代数和本机代数 → 原 LMA `ExecutionGate` 取得唯一准备槽 → park 原 resident、持有模型文件引用 → 私有同 UID 适配器提供原授权凭据 → 原设备签名查询平台已保存的 grant 元数据 → 严格 JWS 验签与原 tuple 核对 → 原序号先持久化，再请求/验证平台签名控制回执 → 独立控制和截止工作者 → 明确停止、等待实际工作者、原代数清理、最后释放原门闩。

**这条链路只完成租赁准备和控制源码。** 租内图片/视频实际调用、输入素材、invocation inbox、结果缓存/交付、平台双方 ready/可用小时/计量/付费续租/最终清理 ACK、生产资格与支付闭环仍未接入。`invocation_enabled=false`、`market_qualified=false`、`billing_authority=false`；不能因为 JWS 或控制 ALLOW 成功而开放这些功能。

现有 `MeshMediaRunner` 的早期单任务图片/视频执行继续与本模块分开。本模块没有调用它，没有为适配旧接口伪造 T1 原租约，也不按图片/视频作品另收费。下一步须把实际 LMA 引擎接入原会话下的串行 invocation 和完整原结果生命周期。

## 范围、机型与计费语义

手机由其他个人用户自发提供。界面显示 `Build.MANUFACTURER + Build.MODEL` 的实际机型，例如摩托罗拉 X30、努比亚 Z20；不使用笼统“Android 设备”商品名称。本机用户明确选择共享、安装模型和 CPU/Vulkan 后端，任务不能更改配置。

内部已有小时合同/授权枚举仍为 `GPU_RENTAL`，本次未新增计费枚举或改变历史合同。对 LMA 手机它仅承接尚未发布的小时会话准备，资源范围明确为 **APP_EXECUTION_SLOT**，`dedicated_gpu=false`。CPU 不能标成 GPU，手机应用执行槽不能宣传为独占整卡租赁。公开售卖/能力证据和完整手机小时产品准入仍关闭。LLM 的 M token 及 GPU 小时收费规则不因本模块改变。

仅接受 `STANDARD`；不会把 Android 应用私有目录、Keystore 或系统磁盘加密当作 E2E、TEE 或机主不可见证明。本模块完全不接收 prompt/生成正文；原生密码 JNI、端点信任和加密内容通道仍在原 DEV-30/44 范围。

## 模块和实际接线

| 路径，相对 dev/src/ | 责任 |
|---|---|
| `client/android/overlay/.../mesh/MeshRentalCodec.java` | 严格字段/UTF-8 后的 Unicode、规范 uint64/SQL63/时间、Base64URL、固定 Ed25519 |
| `.../MeshRentalPreparation.java` | 原生公共 manifest 原字节 hash、独立本人批准、原实体/内核/期限与小时语义 |
| `.../MeshRentalAuthority.java` | 独立元数据后的原 JWS、固定序控制签名、持久序号、重复不续期、壁钟/单调钟门槛 |
| `.../MeshRentalStore.java` | Keystore 独立根、OS 文件锁、AEAD 日志、原会话/本机代数、停止墓碑及未知状态拒绝 |
| `.../MeshRentalControlChannel.java` | 既有原设备签名 HTTP 查询/控制；与 Go 相同的原请求字节和键 |
| `client/android/overlay/.../MeshRentalOwner.java` | 原 LMA 实际共享门闩、模型文件引用、控制/截止工作者、真实 join 和准备清理 |
| `.../MeshRentalRecovery.java` | 严格增加的 BOOT_COUNT 下，只恢复从未启动 invocation 的原准备所有者 |
| `.../MeshProviderController.java` | 私有同 UID 提交入口、原 UI 批准、两类模式持久占用互斥、父关闭归属 |
| `.../MeshProviderActivity.java` | NB04 导入/准备/同步/暂停/重启恢复，显示实际型号，不暴露凭据或正文 |
| `client/android/integration-patches.json` | 原 ExecutionGate 加 `mesh_rental`、原服务持有控制器和通知；待源码准备工具物化 |
| `client/protocol/rentalaccess/preparation.go` | `LMA_LOCAL` 独立图片/视频原准备档位；不扩大 ComfyUI 执行许可 |

表中省略号表示既有 `app/src/main/java/com/lma/app/`，不是另外创建的项目目录。原公开 HTTP、SQL、表和 SDK 路径数不增加；平台 migration 001—029 和既有端侧 DDL 保持原字节。

## 本人批准的配置

配置档位为 `P11_ANDROID_RENTAL_OWNER_APPROVAL_1`，由本人从可信来源核对并在系统文件选择器中明确导入。任务请求和收到的 Bearer 不能生成该配置。

| 字段 | 约束 |
|---|---|
| control_origin / allow_development_http | 本人明确批准的单一原控制 origin；开发 HTTP 仅显式私网数字地址；不跟随重定向 |
| device_public_key / device_version | 本机独立控制身份的公钥和当前版本；私钥仍由原身份 Keystore 包装 |
| issuer_id / issuer_key_id / issuer_public_key | 从独立渠道核对的固定 Ed25519 签发身份；不从 token header 下载钥 |
| connection_ref / physical_digest | 原会话连接及软件可核的本机物理描述摘要；不是硬件证明 |
| prepare_until | 规范 UTC；只有当前时间到期前且剩余不超过两分钟才允许新准备 |
| original_manifest_utf8 / manifest_hash | 原公共 manifest 的精确 UTF-8 文本及 SHA-256；语义相同但原字节变化仍拒绝 |
| kernel | 已安装 bundle/配方/引擎二进制 hash、CPU/Vulkan、任务、公开别名和尺寸/帧/时长/结果上限 |
| conditions | 本人充电、Wi-Fi、屏幕、电量、温控、保留 RAM、预计峰值及磁盘条件，沿用严格 SharePolicy |

公共 manifest 沿用 `P11_RENTAL_EXECUTION_MANIFEST_1` 的原字段，固定 `engine_kind=LMA_LOCAL`、本次 `engine_release=LMA-1.0.0-code65`、`service_mode=GPU_RENTAL`、`privacy_profile=STANDARD`。必须选择 workflow_id/revision 和正 duration_ms，不得带 LLM 模型选择或非零 token 上限。

本次本地准备 profile 为 `P11_LMA_IMAGES_NATIVE_1` 或 `P11_LMA_VIDEOS_NATIVE_1`，分别绑定 image.generate / OPENAI_IMAGES_GENERATIONS_V1、video.generate / OPENAI_VIDEOS_V1。它们没有发布为平台可售路由，也不授予 Go 的 ComfyUI MediaPolicy；图编辑、素材引用和其他模态须另接实际 invocation 约束。

## 原授权和签名控制

只解析 `EdDSA / p11-rental-access+jwt / 本人固定 kid`；header ≤512 B、payload ≤3072 B、完整 token ≤4096 B，严格三段、无填充 Base64URL，签名恰为 64 B。未知/重复字段、错误 Unicode、非整数 NumericDate、非规范计数器或时间均拒绝。

原设备先从 `/runner/rental-sessions/{session}/access-grants/{grant}` 取得平台已提交的 `P11_RENTAL_GRANT_EXPECTATION_1`。grant 是原查找键；digest 不以收到 token 自己的 hash 代替平台记录。记录必须绑定本人批准的原会话/双方/订单/设备/资源/代数/环境/manifest/connection、当前 session_version 与固定 issuer。之后才比较原 token digest、原 claims 和真实 Ed25519 签名。

控制请求序号在网络前写 AEAD 日志。HTTP body 使用 Go `devicecontrol.PrepareRentalControl` 同样的固定字段顺序；键为：`rctrl_ + SHA256("P11_RENTAL_CONTROL_REQUEST_1\n" + session + "\n" + exact_body)`。未知响应时仍使用原序号、原正文和原键；传输证明 nonce 可以更新。

控制回执沿 `P11_RENTAL_CONTROL_ED25519_1`，原 Go 19 个字段固定 ASCII 顺序且每字段恰一 LF；identity 为 `SHA256(message || signature_base64url || LF)`。控制签名不能换原 grant/terms/环境/manifest/硬截止；最长 45 秒，且不超过原 JWS 的 exp。签名 STOP 持久终止；HTTP 错误可以关闭，不能产生 ALLOW。

成功回执必须先提交接受序号与 identity，才建立本机窗口。相同序号/identity 重复不重新计算期限；不同内容拒绝。壁钟回退、单调钟回退或任一已接受期限经过都会停止。临时网络失败只能保留已经接受的原有窗口，不能额外获得 45 秒。所有这些均不代表资金、双方 ready、可用时长或计费证据。

Java 的 token 字符串可能由运行时暂留；本模块承诺不写日志/文件/状态/Intent/UI，不承诺 Java 字符串或 OS 内存的安全擦除。公开 pin/签名是元数据；Bearer 不是。

## 持久归属和停止

原 `share-mesh-rental` 目录使用自己的随机 installation/Keystore alias、OS owner.lock 和 AEAD state.aead，AAD 绑定 profile/installation。初始化必须是明确导入操作；锚点先保存，未知 `.new/.bak`、丢钥、已锚定日志缺失均拒绝覆盖。日志最多 128 KiB、16 条已清理历史；达到上限拒绝，不清历史冒充首次启动。

原 owner 包含 session/resource/resource_generation/local_generation/manifest/connection/physical/boot_count、PREPARED/CONTROLLED/STOPPING/CLEANED、控制序号墓碑和清理 hash。它不包含 prompt、媒体、Bearer、内容钥、虚构 attempt 或可信 usage。当前与历史代数须连续，前代清理后才可开始下一代；未知提交的 owner 保持占用。

准备先记录 owner，再独占原 ExecutionGate，park resident 并 acquireAll 保留原模型文件；不下载模型，不复制权重，不启动推理。每 200 ms 的截止检查和每 2 秒的控制工作者是设计周期，未测量实时性能。磁盘/系统调用阻塞和完整原生调用截止仍需后续组合验证；本次没有运行 invocation。

关闭先停止接受、取消实际 HTTP、停止两个工作者，等待实际退出；等原模型引用释放后记录“CONTROL_STOPPED / NO_INVOCATION_STARTED”的准备清理，最后关闭精确原门闩和恢复 resident。等待未知、文件提交未知或归属不明时保留 owner/锁，不伪造 FREE。此清理 hash 没有按平台计量/停工 ACK 发布，不能解除平台预算或确认已服务小时。

早期单任务与新租赁准备双向检查对方持久日志，不仅检查内存字段；重开进程不能绕过未清 owner。重启恢复要求 BOOT_COUNT 严格增加、原配置及实际 physical digest 匹配，再取同一执行门闩处理原准备记录。当前没有任何 invocation/文件工作区，因此恢复明确断言 NO_INVOCATION_STARTED；实际执行接入后必须扩充真实进程/目录归属恢复，不能沿用该断言。

## 本机操作与下一步

本人创建原设备公钥后，导入小时租赁配置、核对独立签发指纹，允许可见通知并选择准备原会话。暂停共享会停止原准备及控制。重新同步只重试已经存在的原控制，不接受新 token，不重开旧窗口。凭据激活只提供给私有同 UID 控制适配器，没有 URL token、WebView bridge 或导出 Intent。

下一步必须补齐：实际手机小时产品的资格/资金/双方 ready、受控本机 SDK 与 token 交接、原会话 invocation inbox、实际 LMA 生图/视频及素材/结果/导出/取消/崩溃恢复、可用小时证据/续租与清理 ACK、Android LLM/更多模态/E2E/JNI，以及剩余 56/222 接线。现有代码不会用旧单任务路径代替这些功能。

新增 16 个 Android 边界定义接入原 Instrumentation runner，另有 3 个 Go 准备规则定义。覆盖严格编码、独立批准/签名/记录、无控制不可用、原序号、重复不续期、范围、时钟回退、提交未知、Keystore/文件锁、日志缺失、旧 owner 和固定控制请求字节。**19 项均未编译运行，不是原生引擎/资金/性能通过证据。**

## English source note

This unverified overlay increment introduces original hourly preparation and control for LMA phones, under the already defined `LMA_LOCAL` engine kind. Explicit owner approval, an independently pinned issuer, exact original manifest bytes and device-authenticated stored grant metadata precede strict EdDSA JWS verification. Signed control sequences persist before network IO; duplicate receipts never extend their original wall/monotonic deadlines. A Keystore-wrapped, OS-locked journal retains original session/resource/local generations and unknown-state tombstones.

The provider controller and NB04 owner UI now connect to the real shared LMA execution gate, resident parking, installed model references, owned control/deadline workers, actual shutdown joins and preparation-only reboot recovery. CPU/Vulkan is explicit; the resource is an application execution slot, never a dedicated GPU claim. No T1 attempt is fabricated. Invocation, public sale, availability, billing, paid renewal, media delivery and Android E2E/JNI remain disabled/incomplete. The new profiles are unpublished; existing platform SQL, tables and control/SDK counts are unchanged. Nineteen new test definitions have not run. The complete 56-task/222-step CODE_FIRST scope remains open.
