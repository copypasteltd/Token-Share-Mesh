# Android 原租赁准备与签名控制源码

> **2026-12-02用户已恢复全部开发。当前AR001—070登记已含准备/控制和私有prompt-only图视频invocation源码，全部未验证。** 下方暂停草稿保留原时点；不得用旧的“没有invocation”覆盖新增源码，也不得据新增源码宣称Android产品或全平台已完成。

用户已明确恢复完整开发，Goal ACTIVE，同一R026全56/222保留。AR补齐原手机批准/签名控制和mesh_rental共享门闩，并新增原session持久串行inbox、prompt-only图/视频LocalEngine调用、独立租赁结果密钥域/落盘屏障、有界密文取回/原请求重放、实际子进程停止和BOOT_COUNT前进后的精确清理源码。没有虚构T1租约/attempt，也不增加租内按件收费。所有源码与测试均未编译运行；手机市场资格、billing与acceptance仍关闭。SDK/认证素材/LLM/JNI/ready/可信小时/付费续租/平台清理ACK及全部其余56/222仍待。无SQL/迁移/新媒体；本次是同一R026源码检查点，不是全产品完成。

### 当前调用与结果生命周期

原同UIDController.invokeRental → 原MeshRentalOwner → 同一父ExecutionGate票据 → MeshRentalStore.RESERVED原body/key身份及随机路径 → 严格recipe/已装内核 → LocalEngine.Context.generate → 原文件技术合同 → 独立租赁结果context/HMAC数据钥与CREATE_NEW/force/close → RESULT_WRITTEN → 实际子进程与登记工作区清理 → SUCCEEDED → 当前EXPORT_SELF有界密文块读取。子调用清理不释放父会话。停止/到期先取消实际进程，join后只退役登记结果；BOOT_COUNT前进后可按原journal失败清理中断调用。未知路径碰撞和未知提交拒绝自动处理。

当前限制：STANDARD、prompt-only图视频；没有素材引用/LLM/JNI网络E2E/公开SDK dispatch/可信usage/可售资格。结果密文不是网络端点盲转证明。64KiB本机密文块索引也不代表LS本地随机解密缓存或全局4MiB通过。

### 当前AR70约束

| 编号 | 项目 | 源码约束 |
|---|---|---|
| AR-001 | 原C2C主体 | 本人选择共享，原buyer/seller/order/session/device/resource不可替换 |
| AR-002 | 手机资源范围 | APP_EXECUTION_SLOT及真实系统型号，不标独占显卡；CPU/Vulkan不静默切换 |
| AR-003 | 固定LMA基座 | 固定0ca9445b1196ebd808b7c186ceda6ca79ffe0831，不改外部仓库/既有手机安装 |
| AR-004 | 仅本机执行 | 实际LocalEngine调用和全部媒体编码都在同一手机，不借其他节点推理 |
| AR-005 | 本人批准入口 | 私有配置须本人核对导入，网络任务和token不能自造批准 |
| AR-006 | 独立签发pin | 本人固定issuer/kid/public key，平台目录不替代独立信任 |
| AR-007 | 设备控制身份 | 原独立Ed25519身份与私钥Keystore包装，公钥可导出但私钥不展示 |
| AR-008 | 原清单字节 | manifest_ref及精确UTF8摘要绑定，排版变化也不是同原manifest |
| AR-009 | LMA准备档位 | LMA_LOCAL独立图/视频profile，不能复用ComfyUI执行许可 |
| AR-010 | 未发布档位 | P11_LMA_IMAGES_NATIVE_1/P11_LMA_VIDEOS_NATIVE_1仍未有可售资格 |
| AR-011 | 准备短期 | prepare_until规范UTC，剩余不超过两分钟且到期不新准备 |
| AR-012 | 已装组合 | 模型bundle/recipe/engine binary实际摘要与批准一致，不自动下载模型 |
| AR-013 | 共享条件 | 充电/WiFi/屏幕/电量/温控/RAM/磁盘本人明确并持续复核 |
| AR-014 | 通知与关闭 | 要求用户可见通知，停止是明确操作，不显示任务正文 |
| AR-015 | 先持久owner | 原会话/资源代数/local代数/boot先写AEAD日志再取得槽 |
| AR-016 | 原手机门闩 | 固定ExecutionGate加入mesh_rental，与chat/api/job/自用共唯一执行槽 |
| AR-017 | 清理权分离 | checkCleanupOwner只核原active票据身份，不能授资源停止后的执行权 |
| AR-018 | 原resident引用 | 准备park resident、持原模型selection；关闭实际子调用后释放 |
| AR-019 | 严格JWS | EdDSA/typ/kid固定；header512/payload3072/token4096、无padding且限字段 |
| AR-020 | 先独立元数据 | 设备签名取平台已保存grant元数据，不以收到token的自算摘要自证 |
| AR-021 | 固定tuple | grant与本人批准/原双方/订单/资源代数/环境/清单/connection一致 |
| AR-022 | 会话版本 | 固定原session_version，未声明恢复不能自换版本 |
| AR-023 | scope逐操作 | INVOKE与EXPORT_SELF分别核；网络成功不自动拥有scope |
| AR-024 | 持久控制序 | 原requested序号先保存再网络，未知仍用原键原正文 |
| AR-025 | 固定控制字节 | 和Go字段顺序/ASCII/LF/identity严格一致，不签JSON排版 |
| AR-026 | 连续窗口 | 最长45秒且不超过原grant/硬截止，不给重试额外租期 |
| AR-027 | 重复不续期 | 同控制序号/identity保留原单调钟；内容变化拒绝 |
| AR-028 | STOP不可复活 | 停止墓碑、壁钟/单调回退和期限失权不被迟到ALLOW覆盖 |
| AR-029 | 独立截止工作者 | 200ms检查与2秒控制poll为源码设计，不代表实测延迟 |
| AR-030 | 网络与执行分开 | 控制IO不跑在模型stdout读取线程，断线仅保留已签原窗口 |
| AR-031 | 双持久门槛 | 早期单任务与租赁互查持久owner，不仅检查内存指针 |
| AR-032 | 独立根 | share-mesh-rental随机installation/Keystore别名/OS锁，不复用任务密钥 |
| AR-033 | 日志有界 | AEAD日志128KiB、历史16、严格JSON重开；节点总量超限拒绝 |
| AR-034 | 未知提交关闭 | 状态验证/提交未知使owner poisoned，不再执行或释放 |
| AR-035 | 未知根拒绝 | 已有锚点缺日志/丢钥/new/bak不新建或覆盖，不自动reset |
| AR-036 | 代数连续 | 旧已清owner才允许下一local代；旧清理不可碰新owner |
| AR-037 | Bearer不持久 | 只在私有调用内存；不进URL/Intent/UI/普通日志或状态，Java安全擦除不承诺 |
| AR-038 | 私有服务 | 原非导出Service和同UID Binder，不增加公网/局域网正文listener |
| AR-039 | 原模型参数 | 租内只用已冻结recipe默认和显式请求，不读取本人个性化推理设置 |
| AR-040 | 后端锁定 | executionBackend必须匹配本人批准，拒绝CPU/Vulkan输入替换 |
| AR-041 | 只限当前图视频 | STANDARD prompt-only image/video；素材引用/LLM/更多模态仍待 |
| AR-042 | 请求有界 | 当前私有租内输入1—16384字节，严格解析且prompt/参数上限分别核 |
| AR-043 | 原调用ID | invocation ID严格且原session/local代内不可替换，不生成假T1 attempt |
| AR-044 | 先登记再提交 | RESERVED、目录和密文文件随机名先存，再创建工作区或调用prepare/generate |
| AR-045 | 原键同正文 | HMAC以结果root key和原请求域绑定正文；换正文/换结果key冲突 |
| AR-046 | 串行收件箱 | 一个active invocation、每session最多16原调用；满时明确拒绝 |
| AR-047 | 结果最坏预留 | 原最大结果+32字节头/33每分段开销，现存结果总额≤64MiB，预留在执行前 |
| AR-048 | 重复不重推理 | 未完成原调用不自动再submit；SUCCEEDED只核原密文和当前scope返回原receipt |
| AR-049 | 原生实际调用 | 复用LocalEngine.Context和原selection，保持input/type/parameters冻结 |
| AR-050 | 阶段副作用检查 | prepare不启动模型；生成前后独立当前权限与installed摘要重验 |
| AR-051 | 原目录先登记 | 私有目录及engine-work预创建hook先持久归属，禁任意路径或全局目录diff猜归属 |
| AR-052 | 未知路径碰撞 | path_conflict持久关闭；已存在随机路径不自动采用/删除，重启也不删除 |
| AR-053 | 原子独占写 | 结果CREATE_NEW、FileChannel.force、实际close成功后才RESULT_WRITTEN |
| AR-054 | 租内密钥域 | HMAC-SHA256(result root,完整原租赁context)派生每invocation数据key，不复用T1域 |
| AR-055 | 结果分块 | 64KiB AES-GCM块、随机prefix+sequence、AAD绑定context/段号/总长/FINAL |
| AR-056 | 文件技术合同 | PNG/MP4真实解码、尺寸/帧数/时长/结果字节核原参数；无成功文件则不交付 |
| AR-057 | 输出不入历史 | 不写LMA JobStore/ArtifactStore/相册/个人聊天或WebView |
| AR-058 | 子进程实际归属 | 记录每个实际Process，上一子进程未停不能开下一个；raw worker路径不回显 |
| AR-059 | 停止独立执行 | watchdog取消实际子进程，并由独立stopper执行强制停止与join |
| AR-060 | 取消不清回退 | canceled/closing单向；子进程join不清除并发取消 |
| AR-061 | 子清理不释父 | 删精确原工作区且保存原cleanup receipt后才清active，父槽/模型仍属session |
| AR-062 | 有界密文取回 | 同UID EXPORT_SELF，≤64KiB块、合法offset与原长度，无不受控外部OutputStream锁住owner |
| AR-063 | 原结果块索引 | 先原完整SHA，再局部密文block hash；只对当前root/结果绑定，不是网络E2E |
| AR-064 | 关闭先全取消 | 先禁新invoke/read、停控制/watch/poll、停子进程与join，再退役注册结果/释放原selection/槽 |
| AR-065 | 重启严格信号 | 只有BOOT_COUNT前进且原tuple/physical一致；不凭进程暂时不见认定清理 |
| AR-066 | 重启原文件清理 | 只删原登记目录/结果，原中断调用记失败再退役，绝不重推理 |
| AR-067 | 未知仍保留 | 清理/join/路径/commit未知保持原owner，不造FREE或新付款 |
| AR-068 | 资金分权 | 结果/清理receipt均无billing/acceptance权，不证双方ready/可用小时或平台资金释放 |
| AR-069 | 正式渠道仍关闭 | 手机产品资格/资金/独立计量/付费续租/最终平台ACK/获准SDK未闭环不启售 |
| AR-070 | 全量代码规则 | 全部56/222代码/实际接线/恢复/测试源码后集中验证；不拆轮，无虚拟化或子代理 |

### 未运行测试定义

| 编号 | 定义 | 状态 |
|---|---|---|
| AR-T001 | strictJson | 未编译/未运行 |
| AR-T002 | preparation | 未编译/未运行 |
| AR-T003 | grantBeforeControl | 未编译/未运行 |
| AR-T004 | signatureAndDigest | 未编译/未运行 |
| AR-T005 | protectedHeader | 未编译/未运行 |
| AR-T006 | metadataBinding | 未编译/未运行 |
| AR-T007 | requestBeforeNetwork | 未编译/未运行 |
| AR-T008 | duplicateWindow | 未编译/未运行 |
| AR-T009 | changedControl | 未编译/未运行 |
| AR-T010 | scope | 未编译/未运行 |
| AR-T011 | clockRollback | 未编译/未运行 |
| AR-T012 | unknownSave | 未编译/未运行 |
| AR-T013 | rootLock | 未编译/未运行 |
| AR-T014 | missingAndUnknown | 未编译/未运行 |
| AR-T015 | heldOwner | 未编译/未运行 |
| AR-T016 | requestBytes | 未编译/未运行 |
| AR-T017 | invocationInbox | 未编译/未运行 |
| AR-T018 | invocationScope | 未编译/未运行 |
| AR-T019 | rentalResultContext | 未编译/未运行 |
| AR-T020 | invocationCapacity | 未编译/未运行 |
| AR-T021 | invocationResultCommit | 未编译/未运行 |
| AR-T022 | cleanupOwnerGate | 未编译/未运行 |
| AR-G001 | TestAndroidRentalPreparationRequiresDistinctMediaEngineProfilesAndOriginalApproval | 未编译/未运行 |
| AR-G002 | TestAndroidRentalPreparationRejectsTextBillingModelAndUnpublishedDialectSubstitution | 未编译/未运行 |
| AR-G003 | TestAndroidPreparationDoesNotGrantAnExecutionOrTrustIncomingMetadataAsApproval | 未编译/未运行 |

## 暂停时草稿与原准备说明（历史时点）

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
