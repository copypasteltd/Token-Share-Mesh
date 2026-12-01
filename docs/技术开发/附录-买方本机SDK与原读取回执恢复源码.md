# 买方本机 SDK 与原读取回执恢复源码

2026-12-01，R026 BC-001—050 / IMP-R026-172—179。**SOURCE_ONLY，未编译、未测试、未执行原生密码库、模型、设备或浏览器。** 本次继续同一全量代码阶段，56 个任务、222 个子项均未验收。平台控制编号、表和迁移不增加；001—026 双份 SQL/source、已登记端侧 DDL/source 与固定第三方文件保持原字节。

## 本次生产源码调用链

标准 SDK 请求 → 本机独立凭据所绑定的原 C2C 合同 → 严格请求预检 → 原请求键/正文 HMAC 和随机 client_call 先落 AEAD 日志 → 原平台准备 INPUT 上下文与预算 → 对照本机批准/原公钥 → 原密文托管的一次生产 → 原字节分块补传 → 原 E2E 签发与独立 issuer pin 验证 → 等待同一原输出 → 原密文落缓存 → 完整 AEAD/END/EOF 和三协议消费 → 原签名读取回执先落日志 → 原 POST 键/正文发送或恢复 → 同一密文第二遍校验后返回 SDK。

这条调用链已写入实际方法和 CLI，尚未编译运行。平台身份、真实内核、真实资金与资格不会由本机程序补造；无已确认合同、资金资格、本机独立信任或合格设备时，平台路径仍拒绝。

## 模块与责任

| 模块 | 路径，相对于 dev/src/ | 责任 |
|---|---|---|
| 买方状态与恢复 | client/blindbuyer/store.go、types.go | 分离 AEAD 根、固定原配置、64 原命令上限、HMAC 去重、单原命令所有者与真实关闭等待 |
| 交易与输入链路 | client/blindbuyer/invoke.go、binding.go、transfer.go | 原批准、独立 pin、公钥、输入一次加密、原块/原号恢复及签发绑定 |
| 账户控制传输 | client/blindbuyer/transport.go | 原 WEB Cookie/Origin/CSRF 或 MINIAPP Bearer；不重定向、不继承代理、只调用原公开控制/密文路径 |
| 输出与回执 | client/blindbuyer/receive.go | 原输出模板核对、原密文缓存、完整消费、原签名先保存、原 POST 重放及缓存读取 |
| 私有协议消费者 | client/protocol/textconsume/ | Chat、Responses、Messages 的 JSON/SSE；字段、顺序、计数、重复文本和完整成功尾校验 |
| 本机 SDK 入口 | client/blindbuyer/local.go | 三个原生 HTTP 路径、精确回环地址、独立本机凭据、双活动槽、有限读写等待与关闭 |
| 原节点状态归属 | client/node/blind_buyer.go、store.go | 原 OS 根/单写者、独立 BuyerID 锚点、原子 AEAD 文件与未知残留拒绝、先取消全部再逐一等待 |
| 五项 CLI | client/cmd/p11-node/buyer.go | 本机凭据创建、初始化、状态、常驻 SDK、原回执恢复；安全固定诊断 |

## 配置与信任

买方配置档位为 `P11_E2E_BUYER_SDK_1`，包含 control_base、独立核验的 issuer_ed25519_public_key 和 approved_routes。每条 route 包含 route_id、local_credential_sha256、original_approval；original_approval 沿 BE/BH 的 Go 字段名，包括原订单/买卖双方/设备/资源/合同/模型/配方/环境/协议/原公钥及 token 和硬截止上限。

同一配置最多 16 条 route，必须属于同一买方。一把独立本机凭据只映射一条固定 route。当前没有修改已初始化 route 的命令；新增或续期批准的可信 UI/版本化变更仍待后续完整实现，不能改配置文件冒充重批准。该静态批准不是商用资格或硬件增强证明。

本机凭据格式为 `p11b.<32字节随机值的规范base64url>`。日志只保存其 SHA-256，实际凭据由 `buyer-new-key` 一次输出供用户妥善交给 SDK。平台 p11k、设备 p11d 和账户会话不能替代本机凭据；本机凭据也不被转发为平台账户身份。

平台账户授权只在本次进程启动时从标准输入接收。WEB 保留原控制 API 的 Cookie、Origin 和 CSRF；MINIAPP 保留原 Bearer 且不混入 Origin/Cookie。程序不获得自动登录、刷新账户会话、付款或新增合同的权限。账户 token、本机 token、原 prompt 和响应正文均不写买方日志。

## 实际入口与使用逻辑

先沿原 `p11-node init` 建立项目 runtime 下的原生私有节点目录，初始化原端点密钥库、原买方身份和独立卖方信任，并初始化原密文托管库。无需把买方伪装成已经登记的卖方设备；打开节点或创建本机角色不代表平台账户公钥登记已经通过。

| 命令 | 输入与用途 |
|---|---|
| buyer-new-key | 无参数；只生成本机 SDK 凭据及其摘要，不打开节点或调用平台 |
| buyer-init --state <私有绝对目录> | 标准输入为独立买方 Config；要求 control_base 与原节点一致，先保存随机 BuyerID，再创建分域 AEAD 日志 |
| buyer-status --state <同一目录> | 只显示原命令编号、route、原 call、阶段和已有 receipt_id；不显示凭据、请求 HMAC、私有协议设置或内容 |
| buyer-run --state <同一目录> | 标准输入为 P11_E2E_BUYER_RUNTIME_1，含 local 和 account_authorization；只在显式回环地址启动原生 SDK 服务 |
| buyer-resume-receipt --state <同一目录> | 标准输入为 command_id 和 account_authorization；仅发送/查询已持久保存的原签名回执，不重新消费、签名、加密、签发或执行 |

local 的 profile_id 为 `P11_LOOPBACK_E2E_SDK_1`，listen 例如 `127.0.0.1:4189` 或明确的 IPv6 回环地址，maximum_wait_seconds 默认 120、上限 600。`localhost` 名称、任意地址、LAN 地址、通配地址和端口 0 均不在本次入口内；可信 LAN 配对与通道继续待，不恢复部署/HTTPS规划。

| 本机编号 | 方法/路径 | 标准凭据 |
|---|---|---|
| BC-SDK-01 | POST /v1/chat/completions | Authorization: Bearer p11b.… |
| BC-SDK-02 | POST /v1/responses | Authorization: Bearer p11b.… |
| BC-SDK-03 | POST /v1/messages | 单一 Bearer 或 X-Api-Key，且显式 Anthropic-Version |

标准 SDK 的 base_url 指向该回环 `/v1`，model 使用原 route 的公开模型；传入同一稳定 Idempotency-Key。请求保持原 OpenAI/Anthropic JSON，不增加私有订单字段。缺少原请求键会拒绝，程序不会替用户生成一个新任务键。调用方若配置 SDK 自动重试，必须保留原键与原正文。

入口只接受本机远端地址和精确 Host，无浏览器 Cookie/Origin/CORS、无查询参数、无混合凭据/Payment-Proof/beta。请求至多 256 KiB，两个活动 SDK 请求，有限 header/body 时间和每次响应写入 5 秒期限；本次没有新增内容日志或观测系统。

## 原命令和加密输入

状态为 PREPARING → PREPARED → SEALING → INPUT_READY → ISSUING → WAITING → RECEIVING → READING → RECEIPT_PENDING → RECEIPT_RECORDED。每次网络效果之前保存其原随机编号和稳定请求键。SDK key 与请求正文使用不同域的本机 HMAC，并绑定 route 和协议；本机也不暴露公开明文摘要。

同 key/同正文只找回同一原命令；改正文拒绝。已有原订单、Call/Object/Stream、公钥、租约、输出和回执不能在状态更新中替换。不同原命令不能共享平台返回的 Call/Object/Stream，以免把旧密文误配给新请求。

平台 INPUT companion 只提供动态原编号；其双方、合同、政策、模型、环境、方向和期限必须符合独立本机批准。本机依然要求钥库中实际原 BUYER 角色和已独立核验的 SELLER 公钥，不将 HTTP companion 安装为信任。

原输入只通过原 ciphercustody 生产一次。READY 重试不会读取原正文或再加密；WRITING/INTERRUPTED 拒绝新生产者。若生产之前的容量不足且原托管日志证实尚无意图，同 key/正文可重试首次生产；不能据此删除或重建未知意图。输入和输出传输均按原索引、32 KiB、摘要和原字节，上传先完整检查一次原文件再顺序处理，不每块重扫整对象。

原签发响应必须通过独立 issuer pin 和本机批准，且其 manifest 引用本机已保存输入清单及原上下文。只保存原签名；之后领取结果不恢复本机计算权，不切换卖家或降为明文。

## 私有完整消费与 SDK 返回

已确认原输出先保存原密文，再在真实本机钥库下完整 AEAD/FINAL/END/密文清单/EOF 校验。textconsume 在进程内处理私有 Headers/Data/End，仅接受已批准的文本档位。

- Chat 校验原 id/model、唯一 choice、assistant 文本、finish、usage 和完整 [DONE]。
- Messages 校验 message_start/content block/delta/stop 顺序、原 id/model、文本块、stop 与 token 上限，不接收 tool/media。
- Responses 校验连续 sequence_number、固定 item/content index、原 id/model、最终状态和重复最终文本的一致性；重复文本以有界长度和增量摘要比较。
- JSON 单响应上限 512 KiB，SSE 单事件 64 KiB、文本 512 KiB、累计私有协议体不超过 64 MiB；流转发不为总量分配等大内存。完整 JSON 或有限成功尾事件一直保留到完整密码流结束及消费者 Finish。

第一次消费不向 SDK 输出正文。成功读取主张签名后，先保存原签名和原 POST 键，再发到原控制 API。UNKNOWN 重发原字节；平台只返回相同原 receipt 才登记完成。第二遍只读同一原密文缓存，重新核对当前读取资格和完整协议，再返回标准响应；SSE 可输出已验证前缀，成功尾仍须等完整 EOF。

READ_COMPLETE 只表示买方本机程序读完并验证了原响应，不表示 SDK 调用进程已经收到、买方业务接受、原生实际执行证明、可信 token、付款成功、预算释放或卖家结算。私有 token 候选不会被登记为可信计费。

## 关闭、容量与显式恢复

买方所有者最多保存 64 条原命令，AEAD 日志不超过 4 MiB；真实任务与回执去重历史不自动删除。缓存沿原 ciphercustody 的对象/容量/过期规则，容量不足拒绝继续生产或读取，保留原编号；当前不能宣称已实现跨 Host/买方的统一容量预留和全局 4 MiB 流控。

原 Node 关闭先同时取消买方、钥库和密文托管，再等待所有实际所有者结束，才关闭根目录、OS 锁和主密钥。回环 listener 本身也登记为买方原 owner，父级取消会关闭 listener、请求和写入，并等待实际返回。

READING 已开始但未保存签名、部分写入的原密文、未知替换残留、过期且尚未保存原签发证明、丢钥和丢原文件等不能自动重签或重建。buyer-resume-receipt 仅覆盖已有签名的原回执未知恢复；其余显式恢复仍在完整待办中。无原文件、无原批准或当前权限失效时拒绝，不自动换钥或换端。

## 仍待实现与验证

可信配对/批准更新 UI 与 LAN 通道、SDK/端侧媒体和 Android JNI 全链、独立 E2E 可信计量和正式接受、LOCAL_SEGMENTED_1 与全局流控/容量预留、签发响应未知后过期的历史证明恢复、READING/中断密文/未知文件/丢钥等显式恢复、真实平台/设备/资金和全量组合验证，以及其余全部 56/222 生产接线继续待。DEV-32 无真实证明关闭；DEV-55 部署、HTTPS、运维和可观测性延后。

本次新增测试定义含原生密码/托管/协议组合；其中平台传输采用明确的测试替身、输出为固定测试文本，没有真实模型或资金动作。全部测试源码均未编译或运行；没有新增页面截图、录屏或 GIF。

## R026 BC-001—050 买方本机SDK与原读取回执恢复 / Buyer local SDK and original receipt recovery source

| 编号 | 项目 | 源码约束 |
|---|---|---|
| BC-001 | 独立买方档位 | P11_E2E_BUYER_SDK_1，旧明文T1/提供端配置不改含义 |
| BC-002 | 原C2C绑定 | 原订单/双方/设备/资源/合同/模式/政策/内核/模型不替换 |
| BC-003 | 独立issuer pin | 本机明确核验的原Ed25519 pin；响应不安装信任 |
| BC-004 | 独立原公钥 | 本机真实BUYER角色和已核验SELLER，原bundle hash及期限 |
| BC-005 | 固定route | 最多16条同买方route，单一本机凭据只选一条原合同 |
| BC-006 | 本机独立凭据 | p11b规范32字节随机值，配置只存摘要，非平台会话或SDK key |
| BC-007 | 账户只驻进程 | WEB Cookie/Origin/CSRF和MINIAPP Bearer保持原规则，不落日志 |
| BC-008 | 固定控制源 | 原节点control_base一致，无重定向、代理、任意内容/支付路径 |
| BC-009 | 原OS根与单写者 | 原Node持有目录/OS锁/主密钥，BuyerID分域且不自动替代 |
| BC-010 | AEAD命令日志 | 4MiB日志/64原命令，原配置、密文引用和签名回执，无内容 |
| BC-011 | 三标准路径 | BC-SDK01—03保持标准OpenAI/Anthropic请求，不加订单私有字段 |
| BC-012 | 显式原请求键 | Idempotency-Key必填，不自动生成新的模型任务键 |
| BC-013 | 回环字面地址 | 只显式IP/非零端口；精确Host及真实回环远端，拒DNS重绑定 |
| BC-014 | 浏览器隔离 | 无Cookie/Origin/CORS/query/Payment-Proof/beta/混合凭据 |
| BC-015 | 有界入口 | 请求256KiB、双活动槽、header/body/响应写入有限期限 |
| BC-016 | 原协议预检 | 本机原route模型/协议及私有max_tokens/stream字段档位逐项检查 |
| BC-017 | HMAC去重 | key/body分域并绑定route和协议，不公开明文摘要 |
| BC-018 | 先日志后网络 | 稳定client_call/原操作键先持久保存；同号改正文拒绝 |
| BC-019 | 原状态单向 | 不跳过准入，不将READING或已提交阶段重开为新生产/新签名 |
| BC-020 | 跨命令不共享 | 不同原命令不得复用返回的Call/Object/Stream |
| BC-021 | 原INPUT比较 | 上下文双方/模型/合同/环境/政策/方向/期限符合本机批准 |
| BC-022 | 一次加密生产 | ciphercustody原意图先落；READY不读source，WRITING/INT拒新生产 |
| BC-023 | 生产前容量失败 | 原托管日志仍无意图时，同号同正文只重试首次生产，不抹去未知状态 |
| BC-024 | 原块上传 | 32KiB规范索引/摘要和原字节；终端offset不是新的chunk |
| BC-025 | 不逐块重扫 | 完整原文件检查后顺序处理，网络不持业务数据库锁 |
| BC-026 | 独立签发验证 | 原issuer签名和manifest/原输入清单绑定，不恢复执行或新资金权 |
| BC-027 | 同单等待 | 只等待同一原call/lease/output，无跨卖家或明文兜底 |
| BC-028 | 输出模板固定 | 沿签名INPUT反向推导原OUTPUT，只接受原双方钥和交付上下文 |
| BC-029 | 原密文缓存 | 仅INBOUND原字节/原manifest，READY复用不重新生产 |
| BC-030 | 完整私有屏障 | AEAD/FINAL/END/清单/EOF均通过后才取得读完主张 |
| BC-031 | Headers原类型 | 私有200与原JSON/SSE Content-Type，拒ERROR/CANCEL |
| BC-032 | 三JSON校验 | 原id/model、唯一文本内容、终态、usage上限与原档位字段 |
| BC-033 | Chat SSE校验 | role/content/finish、可选usage及最后DONE顺序，不收重复成功事件 |
| BC-034 | Messages SSE校验 | start/block/delta/stop顺序，index/stop/usage，不接受tool/media |
| BC-035 | Responses SSE校验 | 连续sequence、固定item/content index、最终状态和重复文本一致 |
| BC-036 | 增量私有摘要 | 重复最终文本仅进程内增量摘要/长度比较，不进公开回执 |
| BC-037 | 成功尾延迟 | JSON或有限SSE成功尾到完整密码EOF及Finish才释放 |
| BC-038 | 有界协议内存 | JSON512KiB、event64KiB、text512KiB、总协议64MiB流处理 |
| BC-039 | 回执先落盘 | 原receiptID/签名/正文/POST键保存成功后才允许发送 |
| BC-040 | UNKNOWN原字节重发 | 恢复不改时间/签名/键，不重新消费或创建模型执行 |
| BC-041 | 精确远端确认 | 须相同原receipt/context/manifest/交付/结论；不只认state字段 |
| BC-042 | 二次缓存返回 | 同原密文重新校验及当前授权，SDK返回不重新签名 |
| BC-043 | 读完非业务接受 | 不造可信token/acceptances/预算释放/结算/付款证据 |
| BC-044 | 父级所有者关闭 | listener/请求/密文和钥匙全部取消且实际join后再关OS根 |
| BC-045 | 可关闭原文件 | 提前Close取消实际custody文件上下文并解除Read；EOF后保留至Finish |
| BC-046 | 未知原状态保留 | 丢钥/丢文件/未知替换/READING中断不自动重建；显式恢复待 |
| BC-047 | 五安全CLI | new-key/init/status/run/resume-receipt；固定无内容诊断 |
| BC-048 | 测试仅源码 | 原生密码/协议/托管组合不等于真实模型、资金或全SDK真实渠道验收 |
| BC-049 | 旧字节冻结 | 本次无SQL/DDL；001—026和登记native/第三方字节保持 |
| BC-050 | 全量范围保持 | 全部56/222未收口；LAN/批准更新/JNI/媒体/计量接受/全局流控等待，DEV55延后/DEV32无证关闭 |

| 测试编号 | 定义 | 源码 | Native | 状态 |
|---|---|---|---|---|
| BC-T001 | TestBuyerNativeOriginalInvokeRecoversUnknownReceiptWithoutReexecution | dev/src/client/blindbuyer/invoke_native_test.go | True | 未编译/未运行 |
| BC-T002 | TestBuyerNativeReopenedJournalResumesExactReceiptWithNoPrivateConsumer | dev/src/client/blindbuyer/invoke_native_test.go | True | 未编译/未运行 |
| BC-T003 | TestBuyerNativeAuthenticatedWrongProtocolCannotProduceReadReceipt | dev/src/client/blindbuyer/invoke_native_test.go | True | 未编译/未运行 |
| BC-T004 | TestBuyerLocalListenerRequiresLiteralLoopbackAndExactPort | dev/src/client/blindbuyer/local_test.go | False | 未编译/未运行 |
| BC-T005 | TestBuyerLocalSDKRejectsBrowserRebindingAndQueryBeforeCallingRemote | dev/src/client/blindbuyer/local_test.go | False | 未编译/未运行 |
| BC-T006 | TestBuyerLocalSDKRejectsMixedCredentialsAndMissingAnthropicVersion | dev/src/client/blindbuyer/local_test.go | False | 未编译/未运行 |
| BC-T007 | TestBuyerChunkCursorPermitsTerminalOffsetButNotAsChunkPath | dev/src/client/blindbuyer/local_test.go | False | 未编译/未运行 |
| BC-T008 | TestBuyerClosedLocalHandlerCannotBeginAnotherOriginalCommand | dev/src/client/blindbuyer/local_test.go | False | 未编译/未运行 |
| BC-T009 | TestBuyerJournalBindsOriginalSDKKeyAndBodyWithoutPlaintextPersistence | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T010 | TestBuyerJournalRejectsWrongRootAndPreservesOriginalCommandAfterReopen | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T011 | TestBuyerJournalCommitUnknownPoisonsFurtherAdmission | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T012 | TestBuyerIndependentRoutesRejectMixedPartiesAndDuplicateCredentials | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T013 | TestBuyerLocalCredentialsCannotUseAccountOrProviderTokens | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T014 | TestBuyerOriginalTransitionRejectsRetargetingOrReopening | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T015 | TestBuyerCloseCancelsAndJoinsTheOriginalOwnerBeforeErasingRoot | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T016 | TestBuyerSnapshotContainsNoLocalKeyOrPrivateRequestBinding | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T017 | TestBuyerJournalRejectsOneReturnedCallForTwoOriginalSDKRequests | dev/src/client/blindbuyer/store_test.go | False | 未编译/未运行 |
| BC-T018 | TestBuyerAccountTransportPreservesWebCookieOriginAndCSRFOnlyAtOriginalControl | dev/src/client/blindbuyer/transport_test.go | False | 未编译/未运行 |
| BC-T019 | TestBuyerAccountTransportPreservesNativeMiniappBearerWithoutCookie | dev/src/client/blindbuyer/transport_test.go | False | 未编译/未运行 |
| BC-T020 | TestBuyerAccountTransportRejectsRedirectsAndAmbiguousOriginOrCredential | dev/src/client/blindbuyer/transport_test.go | False | 未编译/未运行 |
| BC-T021 | TestBuyerTransportCannotSendArbitraryContentOrPaymentToOtherPaths | dev/src/client/blindbuyer/transport_test.go | False | 未编译/未运行 |
| BC-T022 | TestBuyerTransportErrorsDoNotIncludeCredentialOrReceivedBody | dev/src/client/blindbuyer/transport_test.go | False | 未编译/未运行 |
| BC-T023 | TestPrivateConsumerAcceptsAllThreeCompleteNativeJSONAndSSEProfiles | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T024 | TestPrivateConsumerHoldsEverySuccessTailUntilFullCipherFinish | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T025 | TestPrivateConsumerRejectsTruncatedSSEAndClearsRetainedPrivateTail | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T026 | TestPrivateConsumerRejectsDifferentOriginalModelAndExcessiveUsage | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T027 | TestPrivateConsumerRejectsResponsesSequenceGapAndRepeatedTextSubstitution | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T028 | TestPrivateConsumerRejectsEventsAfterSuccessOrErrorRecords | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T029 | TestPrivateConsumerRejectsDuplicateFieldsUnknownToolsAndUnpairedUnicode | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T030 | TestPrivateConsumerCanceledFinishCannotReleaseJSON | dev/src/client/protocol/textconsume/consumer_test.go | False | 未编译/未运行 |
| BC-T031 | TestBuyerConcreteNativeConsumerSignsOnlyCompleteOriginalPrivateProtocol | dev/src/client/crypto-gateway/buyer_consumer_native_test.go | True | 未编译/未运行 |
| BC-T032 | TestBuyerConcreteNativeConsumerRejectsAuthenticatedDifferentModel | dev/src/client/crypto-gateway/buyer_consumer_native_test.go | True | 未编译/未运行 |
| BC-T033 | TestBuyerConcreteNativeConsumerCannotSignMissingFinalCipherByte | dev/src/client/crypto-gateway/buyer_consumer_native_test.go | True | 未编译/未运行 |
| BC-T034 | TestBuyerNativeJournalHasSeparateAnchorAndSameOSRootOwner | dev/src/client/node/blind_buyer_test.go | False | 未编译/未运行 |
| BC-T035 | TestBuyerNativeUnknownStagingFileBlocksAutomaticJournalCreation | dev/src/client/node/blind_buyer_test.go | False | 未编译/未运行 |
| BC-T036 | TestBuyerNativeMissingCommittedJournalCannotMintReplacementAnchor | dev/src/client/node/blind_buyer_test.go | False | 未编译/未运行 |
| BC-T037 | TestBuyerCLIRejectsUnknownCommandWithoutEchoingArguments | dev/src/client/cmd/p11-node/buyer_test.go | False | 未编译/未运行 |
| BC-T038 | TestBuyerCLIRejectsWildcardRuntimeAndPrivateUnknownFieldsBeforeNodeOpen | dev/src/client/cmd/p11-node/buyer_test.go | False | 未编译/未运行 |
| BC-T039 | TestBuyerCredentialGenerationRejectsArgumentsThatCouldExposeSecrets | dev/src/client/cmd/p11-node/buyer_test.go | False | 未编译/未运行 |

## R026 LS-001—060 本地分段加密缓存 / Local segmented cache source

R026新增[LS-001—060](附录-本地分段加密缓存与SDK重放源码.md)：LS新增原OS根下显式启用的LOCAL_SEGMENTED_1/AES256GCM_64K_1买方文本缓存：独立64KiB段/原scope与回执/完整最坏预留/WRITING先记、全Store两明文LRU槽、真实文件Sync/Close/READY后成功尾及三原生协议SDK原结果重放、原代数明确退役/空闲过期清理/父取消join及四元数据CLI源码。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径不变，无新SQL。原网络密文格式不改；1MiB存储旧草案未发布，以本suite细化。Android/JNI/媒体Range、跨语言审查、全局内存/多副本磁盘预算、未知根/暂存/孤儿/丢钥精确恢复及全部56/222其余接线继续待。全部子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义未编译运行；没有真实设备/性能、密码审查、支付或SDK联调通过证据，无新截图或录屏。
