# Android / LMA 派生内核

<!-- R026-ACR-CURRENT -->
ACR在Android实际正常关闭/重启清理完成点接入原设备ASCII/LF业务签名、与Go同序JSON、原控制地址/公钥/完整scope随加密会话历史保留、发送前持久原body/key、UNKNOWN原号恢复、拒绝后明确新版本报告。报送有独立35秒单调期限、一次原网络owner/取消及真实join，服务关闭先取消再排空后关日志/身份；原会话不可重新占位，旧回执不借下一owner，回执容量预留与确定性拒绝回滚、非秘密状态投影/明确恢复选择和16项测试源码已写。平台仍169规划控制/230schema/122表/141控制HTTP，无新SQL；001—030及原端侧DDL/第三方不改。全部未编译运行/未迁移/未真机验收；设备自报不是独立物理证据或资金资格，独立证据生产/审核台、双方ready/可信小时/付费续租/预算账务及全部56任务222子项仍开放。

[ACR source](../../../../docs/技术开发/附录-Android原清理签名回执与恢复源码.md)
<!-- /R026-ACR-CURRENT -->

<!-- R026-ARI-CURRENT -->
ARI在原手机STANDARD租赁父槽内新增认证素材输入：精确请求字节/有序素材集合/原结果root的HMAC身份、INPUT_PENDING先于目录创建、最多4素材/总32MiB/16KiB块、原journal钥分域AEAD暂存、先force/close再提交水位和同原块比对重放。完整摘要与原key校验后持久领取一次RESERVED执行权，实际LocalEngine.Context.input按role读取、技术格式/recipe合同复核，取消/关闭/BOOT_COUNT恢复清理原素材路径。原pin TLS三操作/客户端及12项测试源码已写，全部未编译运行。不是公开标准SDK/跨设备relay/网络E2E、买方缓存或计费资格；全部56/222、LLM/JNI/ready/可信小时/续租/平台清理ACK及其余接线保持开放，无SQL/迁移/模型/真机/浏览器或新媒体验收。

[ARI源码合同](../../../../docs/技术开发/附录-Android原租赁素材分块与完整输入源码.md)。旧AGI/AR无素材段落仅是历史时点，当前增量优先，不授验收资格。
<!-- /R026-ARI-CURRENT -->

<!-- R026-AGI-CURRENT -->
AGI新增原手机STANDARD会话的本人可选回环TLS入口：独立AndroidKeyStore EC证书/原根锁/先CREATING后READY，批准固定端口与证书SHA-256，TLS握手核pin后才发送原Bearer及结果钥。原grant逐scope核验、异步RESERVED先于应答、原请求重放不重推理、持久取消/查询/密文块取回、子reaper和监听实际join后才允许父槽清理，原生客户端总截止与关闭等待、完整AES-GCM结果接收/最终摘要/force/close/末状态及失败暂存清理已有源码。新增18项测试定义全未编译运行。入口仅本机、非公开SDK兼容或网络E2E；无可售/可信小时/资金/签收资格。素材/LLM/JNI/ready/续租/平台清理ACK及全部56/222仍开放，无SQL/迁移/真机/模型/浏览器或新媒体验收。

[AGI原会话认证入口源码](../../../../docs/技术开发/附录-Android原会话认证入口与本机接收源码.md)。下方AR和暂停记录保留原时点；当前AGI为最新增量，不能据源码自授资格。
<!-- /R026-AGI-CURRENT -->

<!-- R026-AR-CURRENT -->
用户已明确恢复完整开发，Goal ACTIVE，同一R026全56/222保留。AR补齐原手机批准/签名控制和mesh_rental共享门闩，并新增原session持久串行inbox、prompt-only图/视频LocalEngine调用、独立租赁结果密钥域/落盘屏障、有界密文取回/原请求重放、实际子进程停止和BOOT_COUNT前进后的精确清理源码。没有虚构T1租约/attempt，也不增加租内按件收费。所有源码与测试均未编译运行；手机市场资格、billing与acceptance仍关闭。SDK/认证素材/LLM/JNI/ready/可信小时/付费续租/平台清理ACK及全部其余56/222仍待。无SQL/迁移/新媒体；本次是同一R026源码检查点，不是全产品完成。

[原手机会话源码约束](../../../../docs/技术开发/附录-Android原租赁准备与签名控制源码.md)。旧暂停/仅准备段落均保留其原时点，以上AR现状优先；不表示已编译/实机/资金通过。
<!-- /R026-AR-CURRENT -->

固定上游 LMA `v1.0.0 / code65`，提交 `0ca9445b1196ebd808b7c186ceda6ca79ffe0831`。源码、适配层和集成工具正在全量代码阶段实现，**尚未编译、测试或通过本项目真机验收**。上游测试和发布记录不是本项目验证证据。

LMA作为可替换内核依赖；项目小程序/Web继续采用NB04新粗野主义。派生包标识使用 `com.tokenshare.mesh.provider`，保留原LMA安装、模型和设置。初始化、模型选择与共享开关由手机提供方明确决定；不自动下载模型、不替换CPU/Vulkan后端，不公开客户任务正文或预览。

代码位于 `overlay/app/src/main/java/com/lma/app/`。`MeshMediaRunner` 直接调用上游 `LocalEngines` 与 `LocalEngine.Context`，共享真实 `ExecutionGate`，绕过普通 `JobStore` / `ArtifactStore` / 相册和聊天历史；正常本机任务仍遵循原LMA执行槽。`MeshLease` 验签和独立本机批准，`MeshJournal` 使用Android Keystore AES-GCM保存最高代次和原owner，`MeshResultCipher` 用64KiB缓冲生成逐块认证密文。

先在项目根目录运行 `python -B -X utf8 dev/tools/准备AndroidLMA.py --fetch`，仅准备固定版本源码及适配层，输出位于 `runtime/android/source/`；已有源树有改动时保留并拒绝覆盖。该命令不构建APK、不启动手机/模拟器、不下载模型。所有代码待办完成后才统一编译与测试。

当前公开入口只接受PLAINTEXT/STANDARD；应用私有目录与Android系统文件加密不能作为平台盲转或显卡所有者不可见的证明。加密传输、设备控制接线、完整资产/续租/恢复及Android真机验收继续列入全量待办，不以该适配库冒称完整可售手机。MIT与各内核、模型许可分别保留，见 `LICENSE.upstream.txt`、固定源码中的第三方notice。

# Android / LMA derived kernel

Upstream is pinned to LMA v1.0.0, code65, commit `0ca9445b1196ebd808b7c186ceda6ca79ffe0831`. This is **unverified source in the full-scope code phase**. No APK compilation, phone execution, model quality or commercial eligibility is claimed. Upstream evidence retains its original identity.

The overlay calls the installed upstream image/video engines through their private Context and the actual shared ExecutionGate. Platform jobs bypass user-visible task/artifact/chat histories. A Keystore-wrapped metadata journal retains original ownership and both fences; ciphertext output streams through a 64 KiB buffer. The derived application ID protects an existing LMA installation. Model downloads and CPU/Vulkan selection remain explicit owner choices.

The preparation tool fetches pinned source only and never downloads trained weights or invokes virtualization. Full code completion precedes batch compilation/testing. Control transport, complete encrypted modes, asset handling, lease renewal/recovery and physical-device acceptance remain open in the complete numbered plan. App sandboxing is not TEE or end-to-end secrecy from the device owner.


## 本机提供方链路（已写源码，尚未构建APK）

1. `MeshProviderActivity` 为派生应用入口，采用NB04黑边框/粗字/明确操作按钮；机型来自系统实际型号。原LMA工作台保留为内部模型管理入口，不为平台任务创建预览或普通历史。
2. 本人明确创建设备控制身份，仅复制公钥到设备绑定流程；Ed25519私钥种子由独立Android Keystore密钥包装保存。打开服务不自动创建身份或恢复推理，开机接单默认关闭。
3. 本人导入、核对并批准配置，固定原seller/device/resource/contract、签发公钥、本机已安装模型及CPU/Vulkan后端、任务类型/尺寸上限和充电/WiFi/电量/温控/内存条件。任务不能更新该配置。
4. 开启共享准备后，`MeshProviderController` 通过原LmaService、不可导出的本机Binder和同一ExecutionGate接收私有控制适配器交付的原签名任务。UI不接受客户正文或密钥Intent，也不声称设备已取得市场资格。平台M1签发/领取/上传通道仍须接通。
5. 独立进度通道最多缓存一条最新安全进度，以不短于2秒间隔发送原回执；网络等待不阻塞原生stdout读取。清理签名采用与Go一致的原字段顺序，先持久建立原owner再ACK，并先冻结回执正文/原键再请求。HTTP未知时只恢复原报告，不新建执行。
6. 正常停止只删除事先登记的本任务目录，确认进程退出后释放本机槽；失败保留原进程、模型租约、围栏和目录。重启恢复需系统启动计数已前进；没有该信号时拒绝猜测清理。同次进程内只允许明确重试原清理。
7. 长任务端侧仅接受同租约连续revision的真实签名续租，保持全部原合同/设备/模型/清单/双围栏/硬截止；落盘新revision后才延长时间窗。T1平台签发和本机接收已有未验证源码，M1全链准入仍待；普通进度200不能续租。同一份已接受续租的重复响应保留原计时起点；确认的清理终态会取代更早的待确认进度，原正文/键保留。模型不会因此再次执行。

契约：[本人批准配置schema](../../../../docs/技术开发/contracts/android-owner-config-v1.0.schema.json)、[M1媒体清单schema](../../../../docs/技术开发/contracts/android-media-manifest-v1.0.schema.json)、[LM-001—051技术约束](../../../../docs/技术开发/附录-LMA多模态派生内核与全量代码阶段.md)。固定版本补丁见 `integration-patches.json`，不直接修改上游仓库。

`overlay/app/src/androidTest/` 已写AIB-001—008真机边界测试源码：身份与配置、双围栏/隔离、连续续租、先登记再创建目录、分块认证和未知报告原号恢复。当前未构建测试APK、未执行这些测试，亦未运行真实图像/视频模型或测得性能。它们不能替代完整设备/模型/交易验收。

## Provider-side operation defined by this unverified source

The derived launcher opens an NB04 owner panel displaying the actual manufacturer/model, safe state and explicit sharing/recovery controls. The original LMA workbench remains an internal model-management screen. Opening the app neither enables sharing nor restores an inference engine; boot-driven sharing is disabled.

The owner creates a local Ed25519 identity, exports only its public key, and separately approves a configuration binding their seller/device/resource/contract, independently checked issuer pin, installed model/engine/backend, limits and phone conditions. Tasks cannot rewrite that approval. The private service Binder rejects other UIDs and does not accept customer payloads through exported Intents.

Platform media calls run through the existing service and execution gate. Progress uses one coalescing metadata slot on a separate worker, keeping network waits out of the native stdout reader. Control requests sign exact bytes with fresh proof nonces; durable report bodies and original idempotency keys survive unknown replies. Cleanup reports match the Go signing format and confer no usage, acceptance or charge authority.

A synchronous pre-create hook records each owned engine directory before any work is written. Cleanup never infers ownership by comparing global directory listings. Failed cleanup retains original process/model/gate references. Restart recovery requires an advanced OS boot count and deletes only the original recorded directories. This is a conservative non-root recovery signal, not hardware attestation. Signed, contiguous renewals must preserve the original identity/contract/model/manifest/fences/hard deadline and persist before the time window changes; the T1 platform continuation issuer is now source-only; full M1 media admission remains pending.

Both contract schemas and eight physical-device boundary test definitions are included. No APK, phone/model execution or new test result is claimed. The full platform media dispatcher, key/grant/result lifecycle, other modalities, encrypted modes and commercial acceptance remain in the numbered full-code scope.

Original ownership is persisted before ACK and first submission. Repeated identical signed renewals keep the original monotonic clock. Confirmed cleanup supersedes earlier pending progress without fabricating its ACK or rewriting its original request bytes. These rules and the expanded boundary test definitions remain unverified source.


## R026 新增原任务执行权续签与失败清理恢复（未验证）

Go与Android使用 `P11_EXECUTION_LEASE_IDENTITY_1` 对固定顺序签名消息及签名计算稳定身份；JSON排版变化不重新接受租期。原JSON字节SHA保留原用途。平台通过现有进度接口，在重核原订单/预算/设备后签同任务连续revision，保存原/新签名历史并原子延长原占位；独立原签发钥需明确配置，普通Ack不能续期。Android在首ACK后每2秒发送元数据，不依赖模型持续产出进度，验签/独立批准/持久revision都通过后才使用新窗。

原FAILED清理报告、键和回执保留。实际完成本机清理后，另签 `P11_DEVICE_CLEANUP_RECOVERY_1` 并绑定 `recovery_of` 原失败回执；断线只重发同一恢复正文/键。平台前向013另存恢复事实，只清原owner，旧租约仍REVOKED，不重新执行、释放预算或记费。

This is execution-authority continuation, not paid GPU-rental renewal. The T1 platform service and Android continuation/recovery protocol are unverified source; current platform authorization still rejects unimplemented M1 admission. Eight device-boundary definitions and Go/integration test sources have not run. No APK, media dispatch, E2E, trusted usage or commercial qualification is implied.

## Hourly rental ownership / 小时租赁归属

媒体交易在小时租赁会话内执行，不套用owner_attempt_id的普通任务，也不在租内按图片、视频或token加收。新Go会话领域规则、受限JWS和活性窗口见[RN-001—070](../../../../docs/技术开发/附录-小时租赁授权与累计计量源码细则.md)。当前Android尚未接入这些令牌、原session manifest/素材、控制回执、invocation inbox或真实物理会话owner；原M1平台闭环仍待，不能据此开放挂牌执行。

Media trades belong to hourly rental sessions with no per-result/token surcharge. The new Go domain/JWS/control sources are not yet connected to this Android overlay, original rental manifests/assets, control receipts, child-invocation inbox or physical session ownership. M1 production admission stays closed. All 42 rental boundary cases and eight Android boundary cases are source definitions only, with no build/test/device acceptance.
