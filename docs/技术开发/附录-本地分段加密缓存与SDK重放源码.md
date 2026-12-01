# 本地分段加密缓存与 SDK 重放源码

2026-12-02，R026，LS-001—060 / IMP-R026-220—227。**SOURCE_ONLY / 未验证。** 本文记录原生买方文本缓存的实际源码接口及失败恢复语义。全部 56 个任务、222 个子项仍未验收；本次没有编译、测试、核验器、数据库迁移、设备运行、截图或录屏。

## 范围和现有链路

`LOCAL_SEGMENTED_1` 的本次存储 suite 为 `AES256GCM_64K_1`。它服务于原生买方已经完成私有校验且原 `READ_COMPLETE` 回执已经登记的文本响应。网络仍为原 `BINARY_STREAM_1` 顺序 secretstream；本地缓存采用独立 AES-GCM 分段，供本机受控程序按范围读取。平台没有该缓存的解密密钥。

早期文档中的“1 MiB 段、每段独立 secretstream header、桌面四段 LRU、64 KiB manifest”是尚未发布的本地存储草案。本次用明确 suite 细化为 64 KiB 段、全 Store 两个明文 LRU 槽和独立 AEAD 元数据日志。旧草案没有已发布的本地缓存文件；程序不接受它，也不自动转换未知文件。网络密码格式、原签名清单和原密文不因此改写。

当前接入三种既有原生文本 profile 的 JSON/SSE：OpenAI Chat Completions、OpenAI Responses、Anthropic Messages。未接入 Android/JNI、媒体 Range、ComfyUI 随机文件接口、跨语言缓存读取、可信配对 UI 或增强档证明。不能把库的 `ReadAt` 视作这些功能已完成。

```mermaid
flowchart LR
    A[原输出密文与签名清单] --> B[完整顺序 AEAD / END / EOF 与协议校验]
    B --> C[原签名 READ_COMPLETE 先保存并登记]
    C --> D[原 SDK 返回遍：验证前缀并写分段缓存]
    D --> E[成功尾只写缓存]
    E --> F[文件 Sync / 精确长度 / Close / READY 提交]
    F --> G[从本地缓存读成功尾给 SDK]
    F --> H[同键同正文重试：当前授权重核后读完整本地缓存]
```

首遍完整校验及回执步骤继续保留。构建本地缓存的是原本用于返回 SDK 的第二遍消费：已认证的 SSE 前缀一边送 SDK、一边加密写入缓存；成功尾及非流式 JSON 全文先仅交缓存 writer。只有完整私有消费结束、文件同步且关闭成功、READY 日志确认后，才从缓存读出被扣留的成功尾。失败不会补发成功终态。

READY 重试不再打开原网络密文，也不调用模型、不重新签发执行、不重新创建读取回执。每次重试仍重核原远端交付记录与同一签名回执，并在当前端点密钥/对端信任的 `CONTENT_LIFETIME` 所有者内读取。缓存存在不能绕过当前撤销或到期。

## 源码模块

| 路径，相对项目根目录 | 责任 |
|---|---|
| `dev/src/client/segmentedcache/types.go` | 存储档位、完整原 scope、精确 handle、策略上限和元数据接口 |
| `dev/src/client/segmentedcache/store.go` | AEAD 日志、原根重开、历史/容量约束、实际使用者和全局 LRU 生命周期 |
| `dev/src/client/segmentedcache/write.go` | 完整预留、WRITING 先记、独立段加密、文件同步关闭、READY 提交 |
| `dev/src/client/segmentedcache/read.go` | 完成对象 `ReadAt`、逐段认证、两槽 LRU、受控范围复制 |
| `dev/src/client/segmentedcache/retire.go` | 精确原代数退役、取消/等待、删除未知结果恢复、空闲过期清理 |
| `dev/src/client/blindbuyer/segmented.go` | 原回执 scope、成功尾屏障、READY 重放及监听器拥有的清理 worker |
| `dev/src/client/blindbuyer/receive.go` | 原完整回执链后显式进入缓存；未启用时保留既有路径 |
| `dev/src/client/node/segmented_cache.go` | 同一原 OS 根/锁、独立 SegmentID、文件权限和日志替换适配 |
| `dev/src/client/node/store.go`、`blind_buyer.go` | 父所有者接线、先全体取消再等待、锚定缓存损坏时拒绝降级 |
| `dev/src/client/cmd/p11-node/buyer_cache.go` | 四个仅收元数据的 CLI，不接受 prompt、内容钥、模型请求或任意文件名 |

## 根、密钥和认证字节

缓存不创建第二个设备身份、OS 秘密存储或进程写锁。原 Node 加密状态新增可选 `buyer_segment_cache_id`；随机 32 字节十六进制锚点先保存到原状态，再创建缓存日志。锚点绑定 `Installation / CryptoID / CipherID / BuyerID / SegmentID`，另加 `LOCAL_SEGMENTED_1` 域后做 SHA-256，得到 root binding。

| 用途 | 本次源码定义 |
|---|---|
| Node 缓存根钥 | `HMAC-SHA256(OS master, "P11_BUYER_SEGMENT_CACHE_ROOT_1\0" + root_binding)` |
| 元数据钥 | `HMAC-SHA256(cache_root_key, "P11/LOCAL_SEGMENTED/METADATA/1\0" + root_binding)` |
| 每次对象数据钥 | `HMAC-SHA256(cache_root_key, "P11/LOCAL_SEGMENTED/DATA/1\0" + random_object_id + "\0" + scope_hash)` |
| 元数据 AEAD | AES-256-GCM，随机 12 字节 nonce；AAD 为 profile、suite、root binding，以零字节分隔 |
| 数据段 nonce | 12 字节：ASCII `SG01` 四字节 + 段号 `uint64be` 八字节；段号从 0 开始 |
| 数据段 AAD | `encoding/json` 编码的 `Profile, Suite, Root, ID, Scope, Index, Bytes` 有序 struct；Bytes 是该段真实明文长度 |
| 原 scope hash | `SHA256("P11/LOCAL_SEGMENTED/SCOPE/1\0" + Scope struct JSON)` |

每次对象使用 `crypto/rand` 新生成的 16 字节随机 ID，并与全部本根保留历史检查重名；同 scope 退役重建也必须新 ID、新派生钥域和递增代数。数据钥由秘密根 PRF 派生，不是独立抽样并保存的随机对象钥，不能据此宣称删除对象后实现密码学擦除。只有唯一对象钥下的段号可以从零开始；同一对象禁止原地覆写或续写明文生产。

数据文件只包含逐段 `ciphertext || 16-byte tag`；普通段明文 65536 字节，末段为剩余字节。每段密文起点是 `index * (65536 + 16)`；日志中的总明文长度确定最后一段的长度、段数和精确总密文长度。GCM AAD 的原对象/scope/段号/长度与完整 AEAD 日志共同阻止换段、跨对象混拼和尾部截断/追加。请求段认证前不向调用者交该段明文。

本次 AAD/元数据的实际 Go 字节定义以源码和机器约束为准；跨 Go/C++/JNI 黄金向量、独立密码审查及正式 suite 发布未完成。它不是网络 JCS 的替代实现，也不能把新的本地 Go 编码当已冻结的跨语言格式。

## 原 scope 与重放身份

缓存 scope 包含：profile、原 buyer command、买方/卖方、订单、调用、交付、合同摘要、原请求正文 HMAC、原输出签名清单 hash、精确签名读取回执 digest、本方/对方 bundle hash、原协议 profile、原清单到期时间、最大明文字节数。买卖双方不能相同，两端 bundle 不能相同；ID、hash 和时间均严格验证。

没有 prompt、响应正文、SDK 凭据、内容私钥或未加钥的明文内容 hash 写入 scope。原请求 HMAC 不是普通正文 SHA-256；原网络清单 hash 是密文清单身份。handle 则只含随机 cache ID、scope hash、cache generation。读取及退役必须精确匹配本根最新原 handle；旧 handle 不能读取、删除或退役新代数。

公共状态仅返回 handle、WRITING/READY/RETIRING/RETIRED、明文长度、到期时间、预留量、策略及正在等待退役的 handle。原主体/请求绑定等完整 scope 留在加密日志中。这个本机元数据状态不是公共资产接口。

## 容量、内存与文件所有权

| 项目 | 源码上限/规则 |
|---|---|
| 固定段大小 | 64 KiB；无可任意传入的段长 |
| 最大对象明文 | 64 MiB；当前非流式进一步取 512 KiB 上限 |
| 买方最大缓存预留 | `min(原签名清单 CipherBytes, 64 MiB)`；非流式再取严格较小值 |
| 密文预留计算 | `maximum_plain + ceil(maximum_plain/65536) * 16` |
| 容量策略 | 1 MiB 至 512 MiB，规范十进制字符串 |
| 活动对象策略 | 1—64；按最新非 RETIRED 原 scope 计数 |
| 历史 | 最多 256 代记录；退役历史保留，达到上限关闭新写入，不静默重置 |
| 加密日志 | 最多 2 MiB，严格 JSON 解码；未知字段/状态/历史冲突拒绝 |
| 实际并发 | 最多两个 producer/reader 总活动所有者；同一对象同时只允许一个 |
| 明文 LRU | 全 Store 只有两个槽，合计最多 128 KiB；不是每个 reader 两槽 |
| 其余缓存缓冲 | 每 producer 一个 64 KiB 明文组段 buffer；每次 CopyRange 一个 64 KiB buffer；段密文临时缓冲另计 |
| 文件名 | 只允许 `segment-object-<32位小写十六进制>.bin`，禁止任意路径或外部目录 |
| 目录枚举 | 最多扫描 8192 条，原缓存文件不超过 256 条，未知暂存/孤儿拒绝采用 |

完整最坏密文容量和对象槽必须在 producer、文件创建前预留；对象完成后仍保留最坏预留，退役确认后才释放。预算满时拒绝，不靠先写部分再驱逐未知对象来凑容量。原网络密文托管另有自己的预留，两个副本同时存在；本次没有证明所有副本/所有模块的统一磁盘预算。

LRU 与生命周期锁分离。阻塞的实际文件读取不持有阻止取消的生命周期锁；取消会关闭精确原文件 handle，之后等待该使用者结束。淘汰和 reader 结束会清零本库保留的明文片段；父关闭等实际使用者和退役等待者全部结束后才清钥、释放原 OS 根和锁。Go 运行时、调用者副本、AES 扩展轮密钥及 OS 缓存不构成已验证安全擦除承诺。

没有增加模型副本、RAM 盘、虚拟机、容器或 GPU 调度层。该缓存位于买方结果消费侧，不插入推理内核。CPU、磁盘开销、首遍写入延迟及 RSS 均未测量；两槽限制不能替代整条链路 4 MiB 流控/重排预算证明。

## 状态机与失败恢复

| 边界 | 持久状态与后续行为 |
|---|---|
| 开始前 | 原根/策略/当前 scope 校验和完整预留；随机 ID 没有历史冲突 |
| producer 前 | 原 handle 和完整预留以 WRITING 先写 AEAD 日志；之后才独占创建原文件 |
| 分段写入 | 64 KiB 满段即加密；部分写/取消/超限/空结果失败保留 WRITING 和原预留 |
| 成功准备 | 完整消费、段 flush、文件 Sync、普通文件/精确长度检查、实际 Close 成功 |
| 发布本地 READY | 真实明文长度和 READY 日志提交确认后才返回 Result；成功尾此后才读取给 SDK |
| READY 重试 | 精确原 scope/handle，逐段认证并读本地副本，producer 完全不调用 |
| WRITING 重试/重开 | 拒绝自动重调 producer，保留原记录与文件；即使文件尚未创建也不自动重置 |
| READY 提交未知 | 当前 owner poisoned 并取消活动者；不发成功尾。重开只接受真实已提交状态：若仍 WRITING 必须退役；若实际 READY 则可重放原对象 |
| 文件坏 tag/替换/缺失 | 读取失败；不降为明文、不换目录、不发新模型调用、不自动修补原对象 |
| 显式退役 | 本根暂停新 cache 使用，取消并等实际活动者；先记 RETIRING，后删精确注册文件，已知结果后记 RETIRED/释放预留 |
| 退役等待超时 | 当前进程保留 maintenance gate 和原 handle，仍等实际使用者结束；仅同 handle 显式重试可以继续 |
| 删除结果未知 | 保留 RETIRING；重新明确退役同原代数。原 RETIRING 授权下“该精确文件已不存在”可视作删除进展 |
| 过期清理 | 一个 listener-owned worker，每秒最多处理一个已过期原对象；空闲检查与维护门闩原子衔接，不取消活跃 SDK 读取 |
| 父关闭 | 先取消 buyer/cache/cipher/key 等所有 owner，再逐一实际等待；cache 关闭不能先释放根 |

显式退役会暂停该缓存 Store 的使用并取消它拥有的本地缓存读/写；它没有 GPU、租约、支付、模型控制权。需要重建时只从同一已确认原网络密文重新消费并再次校验，得到新本地 ID/代数/派生钥域；这不重新推理、不新建签名读取回执，也不改变原网络密文。

有 SegmentID 而日志缺失/错误、未知 `segment-next-*`、未知缓存孤儿文件、锚点初始化中断或 master 丢失时，程序保守拒绝。**本次没有提供这些未知根状态的一键修复/清空功能。** 继续保留原状态等待后续精确恢复方案；普通 retire 只能处理可认证日志中已经注册的精确对象。用户自行删除文件不能当恢复流程。

## 显式启用与使用逻辑

以下为源码接口使用说明，当前 CODE_FIRST 阶段没有执行这些命令或构建二进制。先完成既有原 Node/key/cipher/buyer 初始化和独立信任，退出旧 buyer owner 后再启用缓存；`--state` 必须是原绝对私有目录。一个 Node 根由同一 OS 写锁保护，不与正在运行的 buyer 争抢文件。

| CLI | stdin | 含义 |
|---|---|---|
| `p11-node buyer-cache-init --state <原目录>` | `{"profile_id":"LOCAL_SEGMENTED_1","capacity_bytes":"134217728","maximum_objects":16}` | 首次显式启用；锚点先落盘；拒绝覆盖/重置既有状态 |
| `p11-node buyer-cache-status --state <原目录>` | `{}` | 只返回本机元数据状态，不读取响应正文 |
| `p11-node buyer-cache-retire --state <原目录>` | 下例 | 明确退役一个原 handle；操作会等待本 Store 的实际使用者 |
| `p11-node buyer-cache-clean --state <原目录>` | `{}` | 空闲时最多退役一个过期对象；不改调用/回执/订单 |

```json
{
  "original_cache": {
    "cache_id": "原状态中32位小写十六进制ID",
    "scope_hash": "原状态中64位小写十六进制摘要",
    "cache_generation": 1
  },
  "decision": "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"
}
```

示例 ID/hash 为文字占位说明，不能直接提交。CLI 对输入实行 16 KiB 限额及严格 JSON/策略/精确 handle 校验；错误输出为固定安全提示，不回显输入。启用完成后，既有 `buyer-run` 会按原锚点装配缓存及其清理 worker，SDK 路径和请求格式不增加 cache 参数。已有根没有 SegmentID 时保持旧行为；已有 SegmentID 无法打开时拒绝启动，不静默退出缓存档位。

## 验证定义和仍未完成的交付

新增测试源覆盖原生临时文件/AES-GCM、边界随机读、两人共享 LRU、篡改/交换/截断/追加、跨原 scope、预留/容量、WRITING 重开、未知 READY、精确退役/代数、原根缺失和孤儿、到期/取消/实际文件关闭；native-tag 组合覆盖原网络密码流和三协议成功尾、原回执、密钥撤销、重试不读原密文、SDK 断线。Node/CLI 定义覆盖显式启用、独立锚点、原写锁、坏状态关闭和不回显正文。定义清单由下方 LS-T 编号登记，**全部未编译运行**。

剩余：Android/JNI 和媒体/ComfyUI 端侧适配、正式受控 Range 入口、跨语言向量/独立审查、整个 Node 所有磁盘副本容量协调、全局 4 MiB 背压重排、性能/真实设备数据、未知暂存/孤儿和丢钥的精确恢复、可信 UI/局域网配对，以及全部 56/222 其余生产接线。读取回执和本地成功仅代表相应步骤，不能替代业务接受、独立可信 usage、计费或资金释放。DEV-32 无真实证明仍关闭，DEV-55 按要求延后。

## English implementation note

This unverified source increment adds an opt-in native buyer text cache under the original OS-locked node root. `LOCAL_SEGMENTED_1 / AES256GCM_64K_1` uses independent 64 KiB AES-GCM segments, a unique random object ID and a separately derived per-object key, an encrypted metadata journal, full worst-case reservation, and only two global plaintext LRU slots per Store. Network secretstream remains sequential and byte-identical.

After the original complete private verification and recorded signed read receipt, the ordinary SDK return pass also constructs the local encrypted cache. Verified SSE prefixes may flow as before; successful JSON/SSE tails remain withheld until file sync, exact-length check, actual close and the READY commit succeed. Subsequent same-request SDK retries recheck current original authority and read this immutable local object without another original-cipher consumption, model execution or receipt signature. Explicit original-generation retirement is required before rebuilding an interrupted local copy under a new ID/key domain. Unknown root/staging/orphan states fail closed; no automatic reset or plaintext fallback is supplied.

The earlier unpublished 1 MiB secretstream-per-segment storage draft is superseded for this suite. This is source wiring for native Go buyer text only; Android, media Range, cross-language vectors, independent crypto review, global resource proofs and physical-device/performance validation remain open. No tests or runtimes ran, and the full 56-task/222-step CODE_FIRST round is still incomplete.

## R026 LS-001—060 本地分段加密缓存 / Local segmented cache source

| 编号 | 项目 | 源码约束 |
|---|---|---|
| LS-001 | 原C2C范围 | 原买卖双方/订单/合同/调用/设备信任不被缓存替换，不新增资金或计算权 |
| LS-002 | 本次实际范围 | 只接原生Go买方三文本JSON/SSE；不冒称Android/JNI/媒体/ComfyUI已接通 |
| LS-003 | 显式启用 | 原根无SegmentID保持旧行为；通过buyer-cache-init明确启用，不自动迁移 |
| LS-004 | 同一OS根与锁 | 使用既有Node私有目录/master/单写者锁，不另建锁或秘密库 |
| LS-005 | 锚点先记 | 独立随机SegmentID先写原Node AEAD状态，再建缓存日志；未知不重置 |
| LS-006 | 原买方日志预核 | 启用前认证原BuyerID对应日志/配置，临时元数据owner关闭后才保存新锚点 |
| LS-007 | 独立根派生 | root binding含Installation/CryptoID/CipherID/BuyerID/SegmentID及profile，HMAC独立域 |
| LS-008 | 元数据数据钥分离 | metadata与data分别HMAC域；不复用API认证、网络内容或回执签名钥 |
| LS-009 | 套件明确 | LOCAL_SEGMENTED_1/AES256GCM_64K_1替代未发布1MiB本地草案，原网络suite不改 |
| LS-010 | 每对象新域 | 16字节crypto/rand随机ID，与所有保留历史查重；数据钥包含ID和scopehash |
| LS-011 | 固定独立段 | 每段64KiB明文，末段真实长度；AES256-GCM每段独立16字节tag |
| LS-012 | nonce唯一约束 | SG01四字节加段号uint64be；同对象不续写明文或原地覆写，不复用ID/钥域 |
| LS-013 | AAD绑定 | Profile/Suite/Root/ID/Scope/Index/Bytes有序Go struct JSON，跨对象/段号/长度不可混拼 |
| LS-014 | 跨语言未冻结 | Go字节定义明确；没有黄金向量/独立审查前不宣称Cpp/JNI格式资格 |
| LS-015 | 完整原scope | 绑定原command、双方、order/call/delivery/contract、请求HMAC、原manifest/receipt、两端bundle、协议、到期及上限 |
| LS-016 | 不持久正文 | scope不含prompt/结果/内容钥/SDK凭据或普通明文hash；日志整体AEAD |
| LS-017 | 规范字段 | ID/hash/双方不同/规范时间/字节上限严格校验，错scope和旧handle拒绝 |
| LS-018 | 当前权限 | 每次SDK重放核原远端交付和精确原回执，并置于当前本方/对方CONTENT_LIFETIME内 |
| LS-019 | 原网络先完整 | 先完整顺序AEAD/END/EOF/协议校验及原签名READ_COMPLETE登记，缓存不替代它 |
| LS-020 | 原读取回执分权 | READ_COMPLETE不代表SDK进程收妥、业务接受、可信usage或资金释放 |
| LS-021 | 最坏容量预留 | 按maximum+ceil(maximum/65536)*16完整预留，producer/文件创建前持久WRITING |
| LS-022 | 策略有界 | 1—512MiB容量、1—64活动原scope；规范十进制，满时拒绝不自动驱逐未知 |
| LS-023 | 历史有界 | 最多256代历史，原scope代数连续、前代须RETIRED；达到上限拒绝不清历史 |
| LS-024 | 对象字节上限 | 每对象最大64MiB，实际买方取原签名CipherBytes更小值，非流式再取512KiB |
| LS-025 | 日志有界 | 加密日志最多2MiB，严格JSON，未知字段/状态、重复ID/非法预留/代数拒绝 |
| LS-026 | 完整预留保留 | READY仍持有最坏预留，只有确认RETIRED释放；不同副本总预算另待 |
| LS-027 | 先建意图再生产 | 随机原handle/WRITING提交后独占创建精确文件；失败保留原记录 |
| LS-028 | 原生产失败 | 取消/部分写/超限/空结果保留WRITING；普通重试与重开都不能再调producer |
| LS-029 | 真实文件完成 | 完整消费后flush、Sync、普通文件精确长度、实际Close，再提交READY |
| LS-030 | 未知提交关闭 | AEAD替换/提交未知使当前owner poisoned并取消活动者；不发成功尾 |
| LS-031 | 重开按真实原状态 | 只采用可认证的原日志；WRITING明确退役，实际已READY可原号重放，不重生成 |
| LS-032 | 前缀流行为 | 第二消费遍已认证SSE前缀先写缓存后送SDK；不宣称零额外CPU/磁盘/延迟 |
| LS-033 | 成功尾屏障 | consumer.Finish的成功SSE尾或JSON全文先仅入缓存；确认READY后才从缓存交SDK |
| LS-034 | READY原样重放 | 同键同正文再核当前权限后从偏移0读本地对象，producer/原网络解密不再调用 |
| LS-035 | 不增加推理回执 | 缓存重试/退役重建不新建执行、模型调用或签名读取回执，不增加账单 |
| LS-036 | 全局两明文槽 | 一个Store全局两槽LRU共128KiB，不是每个reader两槽；先清旧再解新段 |
| LS-037 | 逐段认证后交付 | ReadAt只对已完成对象的请求段做AEAD，tag错不返回该段明文 |
| LS-038 | 范围严格 | offset/length不越总明文，负数/溢出拒绝，CopyRange单64KiB buffer且关闭清零 |
| LS-039 | 精确文件长度 | 打开READY核普通文件及cipherSize(实际明文)；截断和追加拒绝，不靠EOF补成功 |
| LS-040 | 两个活动所有者 | producer/reader合计最多二；同对象互斥，预算前拒绝第三人 |
| LS-041 | 实际文件取消 | 上下文关闭精确原文件handle；IO不持生命周期锁，等待实际关闭/回调后释放 |
| LS-042 | 明文清理边界 | 淘汰/使用者结束清本库保留段；不承诺Go/调用者/OS/扩展轮钥安全擦除 |
| LS-043 | 注册文件白名单 | 只在原OS根处理segment-object-32小写hex.bin，禁路径穿越/外目录/符号替换 |
| LS-044 | 枚举有界 | 原目录最多8192条，cache文件最多256条；未知segment-next/孤儿拒绝，不自动采用删除 |
| LS-045 | 精确退役 | 仅原handle和明确RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD；旧代数不得碰新代数 |
| LS-046 | 退役先门闩等待 | 同Store暂停新使用、取消实际cache使用者并join，然后落RETIRING再删精确文件 |
| LS-047 | 退役超时保留门闩 | 超时保留同原handle maintenance gate/等待者；只同原handle明确重试可继续 |
| LS-048 | 未知删除可恢复 | RETIRING后才授权精确删除；未知保留状态，仅该代数原文件已无可继续记RETIRED |
| LS-049 | 重建新本地域 | 明确退役后从同一原密文重新消费，产生新ID/代数/派生钥；不改原网络密文 |
| LS-050 | 自动清理不扰读 | 每秒最多一个过期原对象；空闲检查与维护门闩同锁判定，不取消活跃SDK缓存读取 |
| LS-051 | worker归属 | 一个listener-owned worker，停止取消且实际join后监听器owner才返回，不额外常驻守护 |
| LS-052 | 父全体先取消 | Node先BeginClose buyer/cache/cipher/key等，再逐一实际join，最后清master/根/OS锁 |
| LS-053 | 锚定坏状态拒绝降级 | 有SegmentID但日志缺失/错误不能回旧解密路径/新建根；无自动修复清空 |
| LS-054 | 四仅元数据CLI | init/status/retire/clean，stdin16KiB严格JSON，固定安全诊断，不收正文/钥/生成/任意文件名 |
| LS-055 | 状态最小化 | 只报handle/state/bytes/expiry/reservation/policy及正在等的原handle，不报正文/完整scope/钥 |
| LS-056 | 不加模型GPU层 | 买方消费侧存储，不新增模型副本/RAM盘/虚拟化/GPU调度层，不承诺性能实测 |
| LS-057 | 独立资源证明待 | 两槽/各缓冲上限不构成全局4MiB、统一多副本磁盘预算或RSS/时延通过证据 |
| LS-058 | 恢复与媒体仍待 | 未知根/暂存/孤儿/丢钥精确恢复、Android/JNI/媒体Range/配对UI继续在原任务内 |
| LS-059 | 测试定义仅源 | 原生临时文件/AES、三协议native组合/OS根/CLI测试源码未编译运行，不生成通过报告 |
| LS-060 | 同一全量代码轮 | 全部56任务222子项未验收；不拆轮测试/调试，DEV32无真实证明OFF、DEV55延后 |

| 测试编号 | 定义 | 源码 | 状态 |
|---|---|---|---|
| LS-T001 | TestSegmentRandomAccessAuthenticatesBoundariesAndNeverPersistsPlaintext | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T002 | TestSegmentLRUHasOnlyTwoGlobalSlotsAndErasesEvictedAndReleasedBuffers | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T003 | TestSegmentTwoReadersShareTwoSlotsAndThirdAdmissionDoesNotOpenFile | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T004 | TestSegmentTamperSwapTruncateAndAppendNeverBecomeReadableSuccess | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T005 | TestSegmentScopeAndHandleCannotCrossOriginalPartiesRequestOrReceipt | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T006 | TestSegmentFullReservationPrecedesProducerAndInterruptedWriteCannotReplayProducer | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T007 | TestSegmentCapacityRefusesBeforeAnyProducerAndRetiredObjectsFreeAdmission | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T008 | TestSegmentOverrunCannotPublishREADYOrAutomaticallyStartAgain | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T009 | TestSegmentREADYReplaysWithoutProducerAndSurvivesOriginalRootReopen | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T010 | TestSegmentExplicitRetirementUsesNewKeyDomainAndRejectsLateOldHandle | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T011 | TestSegmentInterruptedReopenKeepsWRITINGUntilExplicitRetirement | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T012 | TestSegmentMissingJournalWrongRootAndOrphanFailClosed | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T013 | TestSegmentUnknownREADYCommitPoisonsLiveOwnerWithoutReleasingSuccessfulTail | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T014 | TestSegmentExpiredCleanupIsIdleOnlyAndCannotCancelAnotherSDKReader | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T015 | TestSegmentRetireTimeoutRetainsGateAndResumesOnlyExactOriginalGeneration | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T016 | TestSegmentCloseCancelsActualBlockingFileAndJoinsBeforeErasingRoot | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T017 | TestSegmentExpiredScopeAndOutOfBoundsNeverReturnUnverifiedBytes | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T018 | TestSegmentAuthenticatedInvalidHistoryCannotUnderReserveOrReuseGeneration | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T019 | TestSegmentMissingREADYFileNeverReexecutesProducer | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T020 | TestSegmentEmptyProducerLeavesInterruptedIntentInsteadOfREADY | dev/src/client/segmentedcache/cache_test.go | 未编译/未运行 |
| LS-T021 | TestBuyerNativeSegmentReplayDoesNotOpenOriginalCipherOrCreateAnotherReceipt | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T022 | TestBuyerNativeThreeSSETailsWaitForDurableSegmentCacheThenReplayExactly | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T023 | TestBuyerNativeUnknownSegmentREADYNeverReleasesJSONOrSSESuccessfulTail | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T024 | TestBuyerNativeSegmentReplayStillRequiresCurrentPeerAndOriginalRemoteReceipt | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T025 | TestBuyerNativeExplicitLocalRetirementRebuildsOnlySameOriginalOutput | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T026 | TestBuyerNativeClosedSegmentCacheFailsWithoutNewExecutionOrPlainFallback | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T027 | TestBuyerNativeSDKDisconnectAfterREADYKeepsExactLocalReplayAndOriginalReceipt | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T028 | TestBuyerSegmentMaintenanceWorkerIsOwnedAndJoinedWithoutStartingListener | dev/src/client/blindbuyer/segmented_native_test.go | 未编译/未运行 |
| LS-T029 | TestNodeSegmentCacheRequiresOriginalBuyerAndValidPolicyBeforeNewAnchor | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T030 | TestNodeSegmentCacheInitAuthenticatesOriginalBuyerJournalBeforeAddingRoot | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T031 | TestNodeSegmentCacheIsExplicitOptInAndSharesOriginalRootAfterReopen | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T032 | TestNodeSegmentMissingAnchoredJournalBlocksBuyerAndCannotMintAnotherRoot | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T033 | TestNodeSegmentUnknownStagingAndOrphanAreRetainedWithoutAdoption | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T034 | TestNodeSegmentREADYFileSurvivesOriginalOwnerAndCorruptionDoesNotRebuild | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T035 | TestNodeCloseCancelsAndJoinsSegmentOwnerBeforeMasterAndOSRootRelease | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T036 | TestNodeSegmentFilesRejectTraversalAndNonOriginalFileNames | dev/src/client/node/segmented_cache_test.go | 未编译/未运行 |
| LS-T037 | TestBuyerCacheCLIRejectsUnknownPrivateArgumentsWithoutEcho | dev/src/client/cmd/p11-node/buyer_cache_test.go | 未编译/未运行 |
| LS-T038 | TestBuyerCacheCLIRejectsNonCanonicalPolicyAndUnscopedRetirementBeforeOpen | dev/src/client/cmd/p11-node/buyer_cache_test.go | 未编译/未运行 |
| LS-T039 | TestBuyerCacheCLIRejectsDuplicateKeysOversizedMetadataAndPositionalContent | dev/src/client/cmd/p11-node/buyer_cache_test.go | 未编译/未运行 |
