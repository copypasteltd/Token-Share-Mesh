# Sub2API 固定源码与有界协议转换

2026-12-02，R026 同一全量代码阶段，**SOURCE_ONLY / 未编译、未运行**。本附录承接 DEV-25—28、原 C2C 路由及协议约束，不替换原交易、账务、执行授权或内容加密真相。所有 56 项任务、222 个未验收子项仍保留；源码检查点不是完成开发轮次。

## 1. 固定来源及实际裁剪

固定 [Wei-Shaw/sub2api 提交 f53641e53c8da5efd959595c1eac696bdc0a3a57](https://github.com/Wei-Shaw/sub2api/tree/f53641e53c8da5efd959595c1eac696bdc0a3a57)。本次读取该原始 Git tree 和 blob，按其 blob ID 取得原文件并写入本项目；不在构建时获取 `main/latest`，也不执行上游安装脚本。

| 内容 | 本项目位置 | 用途 |
|---|---|---|
| 27 份固定原文 | `dev/vendor-source/sub2api/<commit>/` | 21 份协议 Go 文件、3 份模型辅助原文件、原 LICENSE/README/go.mod；原字节冻结，位于 Go 模块外 |
| 21 份协议派生文件 | `dev/src/gateway/sub2compat/internal/apicompat/` | 保留协议类型和转换实现；增加署名/修改说明并改本地 import |
| 两份纯模型辅助派生文件 | `internal/openai/`、`internal/claude/` | 仅保留所引用的模型拼写函数和反向名字表 |
| 有界封装 | `gateway/sub2compat/bridge.go`、`buffered_sse.go` | 严格语义检查、原用量及明确的缓冲 SSE |
| 实际接线 | `gateway/core/bridge.go`、`types.go`、`json.go`、`http.go` | 固定卖家、原授权、固定后端、原生与转换档位分开 |
| 来源及义务 | `SOURCE.json`、`NOTICE.md`、`COPYING.LESSER`、`COPYING`、`BUILDING.md` | commit/blob/SHA-256、修改范围、许可及后续原生构建入口 |

源字节记录属于源码取得和生成依据，不是产品测试、独立安全评审或原生构建通过证据。派生依赖闭包只使用标准库和本项目既有 `shared/strictjson`；不继承上游 `go.mod` 中的服务器依赖。上游账户池、OAuth、客户端指纹伪装、嵌入系统指令、订阅额度扣费、钱包、定价、正文日志、遥测、Gin、Redis、数据库和容器/安装体系均未进入本组件。

## 2. 许可和源码交付

固定 README 声明 LGPL v3 或更新版本，署名 Copyright (c) 2026 Wesley Liddick。保留原署名及 GNU LGPL/GPL 文本；派生协议和本组件新增封装使用 LGPL-3.0-or-later。未给无关项目文件改许可。

当前交付为源码：原文、修改版、来源记录、许可、构建说明及应用现有源码/锁文件均在仓库中。未来若分发组合二进制，须按 LGPL 第 4 节保留通知、调试修改本库所需的权利，并提供相应源码或合适的重链接机制。当前没有本组件二进制发布、重链接实验或全项目许可审查通过记录。细节以组件 NOTICE 和原许可文本为准。

原始快照及许可冻结；升级须新建固定快照、重新阅读差异和更新修改说明，不能覆盖旧字节。格式化只作用于派生 Go 文件。原快照的 Markdown 原始行尾空格以限定目录属性保留，不全局放松源码格式要求。

## 3. 明确的六种转换档位

| 档位 | 标准客户端入口 | 固定后端入口 |
|---|---|---|
| `P11_CHAT_TO_RESPONSES_TEXT_BUFFERED_1` | `/v1/chat/completions` | `/v1/responses` |
| `P11_CHAT_TO_MESSAGES_TEXT_BUFFERED_1` | `/v1/chat/completions` | `/v1/messages` |
| `P11_RESPONSES_TO_CHAT_TEXT_BUFFERED_1` | `/v1/responses` | `/v1/chat/completions` |
| `P11_RESPONSES_TO_MESSAGES_TEXT_BUFFERED_1` | `/v1/responses` | `/v1/messages` |
| `P11_MESSAGES_TO_CHAT_TEXT_BUFFERED_1` | `/v1/messages` | `/v1/chat/completions` |
| `P11_MESSAGES_TO_RESPONSES_TEXT_BUFFERED_1` | `/v1/messages` | `/v1/responses` |

这些是新增、**尚未发布**的源码档位。当前 route-contract 的 `supported` 和原生 manifest 发布链仍只接纳三种既有原生文本档位。新档位不能沿旧批准变成已售能力，也不能靠更改客户端 model JSON 获得。

转换档位的后端调用明确使用 `stream=false`，先取得有界完整响应，验证后再输出客户端 JSON 或标准 SSE。SSE 首次输出在后端完成之后，必须在后续服务能力说明中披露 BUFFERED；它不冒称原生增量 SSE。三种既有 `TEXT_NATIVE_1` 的原生增量路径继续按原协议处理，不被自动替换。真正的增量跨方言转换、完整工具/媒体/缓存/推理字段及所有合格引擎组合仍属原全量待办。

`sub2compat.Pair` 仅含 Client/Backend 方言。它没有 seller/account、付款、网络、文件、凭据或推理授权端口。真正的 C2C 授权仍由原 BoundRelayCore 的不可变 Binding、当前 Authorizer/Grant、secret_ref 和硬截止负责；转换器不能自行选卖家或产生授权。

## 4. 请求语义及预检顺序

1. 按客户端原生方言严格解析模型、消息、输出上限及流式选择；拒绝重复键、非法 Unicode、未知字段和体积越界。
2. 保留原请求字节对应的本地语义摘要及原幂等键。摘要只在允许接触明文的域内使用，不给平台盲转暴露内容摘要。
3. 协议转换暂用一个私有不透明模型名，避免上游根据 `gpt-*` 名字自行加推理设置、丢采样或改变系统指令；完成后恢复原绑定后端模型，不改变实际模型选择。
4. 使用固定上游的类型/转换函数，将默认 token floor 明确设为 1，取消额外 include/reasoning 默认。原上限 1 必须保持 1；不替客户增加输出预算。
5. 独立比较原与目标的文本顺序、角色、最大输出、采样、停止条件及流式意图。无法等价的角色、块组合或停止条件在准入前拒绝，不静默删字段。
6. 原生目标解析器再次检查转换结果。Responses 的可省略 `type=message` 包装可去除，模型、角色和文本不被替换。后端完整响应载体的 `stream=false` 仅属于明确的 BUFFERED 档位。
7. 所有预检通过后才调用原 Authorizer，沿原卖家/合同/路由/预算取得执行授权，再查原 seller 的 secret_ref。没有第二本计费账。

客户端仍使用 OpenAI 或 Anthropic 标准 JSON，不增加私有必填 seller/route 字段。未知 `upstream_url`、tools、状态化 Responses 引用、服务端工具、任意图或附件不进入当前文本转换。比如 Responses 目标档位不能表达的 stop 条件，必须在执行前拒绝。

## 5. 原始结果、真实用量和终态

完整原始响应先通过后端原生验证，核模型、响应结构、角色、文字、终态及原协议用量；再调用转换函数，再通过客户端原生验证。原始与转换后的文本必须一致，终态分类和输入/输出总量必须相同。不以 HTTP 200、EOF 或上游转换器默认值代替真正终态。

当前转换仅提供原始基础 token 总量。必须实际存在 input/prompt 与 output/completion 数值；非 Messages 还要核原 total 守恒。缺失字段拒绝，不变成 0。目标 usage 由这些实际数值按方言投影；不会因原数据缺失而新增 cached/reasoning/audio 的 0 值。非零缓存、推理、音频或其他细分量不能静默丢掉，当前基础转换档位拒绝该结果，等待对应完整 profile。

这些数值仍为协议候选，不代表独立可信计量、业务接受、成交资格、退款或释放资源。某后端若不能稳定提供该基础口径，就不能以本档位售卖。转换后发现不支持的实际结果时保留原执行/预算未决状态，不自动再生成一遍或猜账。

## 6. 有界的客户端 SSE

只有完整、有效的原始最终文档才能渲染 SSE。全部帧（包括成功尾）先编码并按目标原生状态机核对；过大、缺失终态或用量不符时，在写出客户端成功头之前拒绝。上游的 EOF `Finalize*` 方法没有被接入。

Chat 按原 finish_reason 结束，include_usage 仅按原客户端选择输出，最后才有 `[DONE]`。Messages 保留实际输入/输出用量和原 stop_reason/stop_sequence，块闭合后才输出 message_stop。Responses 保留 completed/incomplete 和完整文本，严格递增本地转换序号；纯文本块按原顺序折为一个客户端文本消息，不引入工具、推理或新内容。生成的协议序号/消息包装不是供应商签名凭证或额外执行。

| 对象 | 固定上限 | 超限行为 |
|---|---|---|
| 原始/转换请求 | 256KiB | 准入前拒绝 |
| 原始/转换最终文档 | 各 512KiB | 不截短、不伪造成功 |
| 单 SSE 事件 | 64KiB，含保守帧头余量 | 编码前后检查，成功头前拒绝 |
| 保留帧总量 | 2MiB | 不无界缓存或排队 |
| 帧数 | 1024 | 拒绝结果，不自动重算 |
| 文本切片 | 每片最多 2048 字节，UTF-8 边界 | 不拆半个字符 |

原 core 配置更小限额时取更严值。上述是源码资源限制，不是全系统 4MiB 共享背压、峰值 RSS、手机 PSS 或真实性能通过证据。整系统容量预留及性能验证仍保留。BUFFERED 档位不保留第二份模型，不做 GPU 加密或虚拟化。

## 7. 固定目标、取消及错误

后端地址只能来自原不可变 Binding，且必须恰好匹配后端方言路径；客户端方言路径、额外子路径、查询参数或重定向不能改目标。转换不能改 original seller/contract/route 或 lookup 的 seller/secret_ref。无环境代理、账号池、跨卖家重试或可重放模型 POST。

客户端认证按其方言处理，后端认证按后端方言由原 seller 凭据构造。Cookie、买方 key、Payment-Proof、上游调试正文及私有地址不透传。错误只用本地安全码，并按客户端方言返回。新档位的 Messages 错误不能因其 profile ID 变长而误写成 OpenAI 结构。

取消/撤权继续传播到实际 HTTP 调用，读取、完整响应处理和写出均受原 grant 硬截止约束。不追加成功尾、不自动换号或重新推理。取消网络请求不等于 GPU 停算、内核清理或资源归还；原设备监督及清理证明仍独立负责。

E2E 中，本库只能在买方本机/可信 LAN 或卖方受控解密域处理正文；平台盲转不调用它解密或转换。封装不授予增强档标签，不自动接通 JNI/Android/ComfyUI/LM Studio 的未完成分支。

## 8. 测试定义、构建材料和剩余工作

新增测试源码覆盖六对协议的原意图、单 token 上限、模型名隔离、未知字段/重复键/Unicode、原始用量/缓存、响应文字、SSE 终态/帧大小、固定卖家凭据、预检先于准入、完整文档前无成功头、真实原请求取消及精确后端路径。全部未编译、未执行；合成授权/本地 HTTP 不能证明真实模型、资金或 SDK 兼容。

单 Go 模块的独立包目标为 `./gateway/sub2compat`，组合目标 `./gateway/core`。源码构建说明使用项目原生工具，当前 gate 未开放，不执行 build/test/check/迁移、数据库、内核或浏览器。此次没有新 SQL、平台数据表、控制接口、模型监听、截图、GIF 或录屏。

仍须补齐真正增量跨方言、完整工具/缓存/推理/媒体、正式 profile 发布和引擎/密钥生产接线、全局流控、原执行未知恢复、实际 native 构建/SDK/物理设备/许可交付验证，以及其余全部 56/222 原待办。DEV-28 从未开始变为进行中；四个子项均未验收。DEV-32 无真实证明继续关闭，DEV-55 仍延后。

## R026 SB-001—050 Sub2API固定源码与有界转换 / Pinned Sub2API protocol bridge source

| 编号 | 项目 | 源码约束 |
|---|---|---|
| SB-001 | 原C2C不变 | 原卖家、合同、路由、模型和scope由原Binding决定，转换器不能换主体 |
| SB-002 | 不引入账户池 | 没有跨seller选择、轮转、限流兜底或自动代购 |
| SB-003 | 不引入钱包 | 不复用上游订阅扣费/独立余额/定价/第二账本 |
| SB-004 | 不捕获正文 | 无正文日志/遥测/缓存服务，错误不回显模型包或私钥 |
| SB-005 | 固定源码版本 | 固定f53641e53c8da5efd959595c1eac696bdc0a3a57，不把latest当激活版本 |
| SB-006 | 原始出处记录 | 原Git tree/blob及SHA-256、路径和修改边界写SOURCE.json；这不是运行测试 |
| SB-007 | 原始字节冻结 | 27原文位于Go模块外；不格式化或覆盖，升级须新快照 |
| SB-008 | 明确21份派生 | 21 apicompat Go文件仅增通知和改本地import，保留原源码与来源 |
| SB-009 | 纯辅助闭包 | 只抽所引用模型函数及反向map，不导入默认头、OAuth或嵌入系统指令 |
| SB-010 | 模型启发式隔离 | 封装临时不透明模型名，不能按名字改采样/推理或添加系统内容 |
| SB-011 | 依赖闭包独立 | 仅标准库及既有strictjson，不继承上游go.mod依赖、Gin/Redis/DB |
| SB-012 | 不用虚拟化安装 | 不执行Docker/WSL/VM/模拟器/容器及上游一键安装，native recipe仅源 |
| SB-013 | 保留许可 | 固定README LGPL-3.0-or-later、上游署名、完整LGPL/GPL文本 |
| SB-014 | 修改通知 | 派生和新增封装明确日期/变更；无关项目许可不被擅自覆盖 |
| SB-015 | 源码与二进制区分 | 当前提供原/修改源码和构建材料；后续组合二进制须符合LGPL4源码或重链接义务 |
| SB-016 | 纯转换无执行权 | Pair不提供网络/文件/身份/付款/凭据/推理授权端口 |
| SB-017 | 原权威接线 | 严格预检后调用原Authorizer/Grant，再lookup原seller/secret_ref |
| SB-018 | 六对显式映射 | Chat/Responses/Messages两两映射，用标准路径及JSON，不新增私有模型入口 |
| SB-019 | 独立档位ID | 六个TEXT_BUFFERED_1各有客户端/后端方言，不冒称原生直通 |
| SB-020 | 原生ID不替换 | 三既有TEXT_NATIVE_1及其原签名/当前批准不被新映射继承 |
| SB-021 | 未发布仍关闭 | 当前route-contract/原生manifest发布只认旧原生三档，新映射不自动可售 |
| SB-022 | 原生增量保留 | 原native SSE仍走原路径，不因加入依赖整体改缓冲 |
| SB-023 | 缓冲语义披露 | 转换后端stream=false，完整文档后再输出客户端JSON/SSE；不宣称增量低首包延迟 |
| SB-024 | 标准SDK正文 | 客户端仍只交标准OpenAI/Anthropic字段，不必填seller/route私有JSON |
| SB-025 | 严格输入 | 重复键、非法UTF-8/孤立代理项、null/未知效果字段和工具不默默忽略 |
| SB-026 | 准入前限额 | 请求256KiB及core更小限额，失败不预留/授权或发后端 |
| SB-027 | 原意图摘要 | 保留原请求摘要与稳定键，不以转换后的正文替换原幂等身份 |
| SB-028 | 原最大输出 | 原max=1保持1，floor显式1，不沿上游默认提高到128 |
| SB-029 | 文本角色等价 | 比较原文本/角色/顺序，不能把developer静默降成system或拼接丢字 |
| SB-030 | 采样停止等价 | temperature/top_p/stop无法等价时在准入前拒绝，不偷删付费意图 |
| SB-031 | 含糊意图关闭 | 未知字段、重复model、两种max并存、状态化Responses或附件无授权不转换 |
| SB-032 | 额外默认移除 | 不继承forced include/reasoning/always-stream或外部系统提示词 |
| SB-033 | 实际模型固定 | 临时opaque只用于转换，发送仍恢复原绑定BackendModel，不猜厂商映射 |
| SB-034 | 原生响应先验 | 先验原后端文档，再转换，再核客户端原生格式 |
| SB-035 | 原响应文本不丢 | 精确比较纯文本，工具/推理等不支持项不得消失后报成功 |
| SB-036 | 真实基础用量 | 实际原input/output和必要total存在并守恒；数值安全范围明确 |
| SB-037 | 非零详情关闭 | 缓存/推理/音频等非零细分不静默丢掉，不合基本档返回未完成结果 |
| SB-038 | 不补未知零详情 | 目标只投影原实际总量，不生成未报告的cached/reasoning/audio零值 |
| SB-039 | 真终态相同 | 原始与目标completed/incomplete/refused分类相同；不用EOF Finalize补成功 |
| SB-040 | 安全错误 | 固定安全码按客户端方言返回；无上游包、账号、正文或秘密 |
| SB-041 | 全帧预编码 | 完整原始结果后编码全部SSE帧，先验证成功尾再写客户端成功头 |
| SB-042 | 流资源有界 | 最终文档512KiB、事件64KiB、保留2MiB/1024帧，core更小限制取严 |
| SB-043 | UTF8切片 | 每片最多2048字节，字符边界完整，不截断或降画质/压规格 |
| SB-044 | 目标状态机 | 所有帧经原生目标状态机，终态及必要usage与原文档相同才发送 |
| SB-045 | 固定精确后端 | Endpoint只能原绑定且恰好后端方言路径；无query/suffix/redirect或用户URL覆盖 |
| SB-046 | 原号与取消 | 原授权硬截止/撤权继续取消原HTTP；不自动再POST/拼接另一次答案 |
| SB-047 | 协议不是成交 | 候选usage/HTTP200/SSE不是独立计量/业务接受/资金释放或GPU停算证据 |
| SB-048 | E2E域不变 | 仅端侧可信明文域转换，平台盲转无钥；不授增强档、JNI或未完成内核资格 |
| SB-049 | 仅源码定义 | 所有新增测试/构建recipe未运行，不称原生构建、SDK、性能、支付或许可全审通过 |
| SB-050 | 全量阶段保留 | 56任务222子项继续开放；真正增量/完整字段/引擎发布/全局流控仍待，DEV32无证明OFF、DEV55延后 |

| 测试编号 | 定义 | 源码 | 状态 |
|---|---|---|---|
| SB-T001 | TestSixConversionsKeepOneTokenLimitAndExplicitBufferedCarrier | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T002 | TestConversionNeverMutatesCallerInput | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T003 | TestNativeAndUnknownPairsAreNotImplicitConversionPlans | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T004 | TestModelNameCannotInjectReasoningSystemTextOrRaiseOutputFloor | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T005 | TestConversionRejectsPrivateRoutingToolsDuplicateAndInvalidUnicode | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T006 | TestMissingOrConflictingOutputLimitDoesNotUseUpstreamDefaults | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T007 | TestResponseSixPairsRetainExactTextAndOriginalCounts | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T008 | TestMissingUsageCannotBecomeZeroTokenEvidence | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T009 | TestToolOrReasoningOutputCannotDisappearDuringTextConversion | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T010 | TestBufferedSSEHasActualTerminalAndValidUtf8ForEveryPair | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T011 | TestNoBufferedSuccessForMissingTerminalOrOversizedFinalEvent | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T012 | TestFramesClearOnlyOwnedBytes | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T013 | TestUnrepresentableStopIsRejectedBeforeBackendSubmission | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T014 | TestNonzeroCacheReasoningOrOtherUsageCannotDisappearIntoBasicTotals | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T015 | TestMissingOptionalBreakdownDoesNotProduceInventedZeroDetails | dev/src/gateway/sub2compat/bridge_test.go | 未编译/未运行 |
| SB-T016 | TestBridgedPreflightKeepsOriginalSdkBodyAndRequestDigest | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T017 | TestBridgedHttpPinsOriginalSellerGrantEndpointAndBackendCredential | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T018 | TestConvertedJsonAndSseUseSameRealUsageAndNativeTerminal | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T019 | TestUnsupportedConversionFieldsNeverReachAdmissionOrBackend | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T020 | TestMissingOriginalUsageOrMalformedSuccessCannotProduceBridgedSuccess | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T021 | TestBufferedProfileDoesNotExposeHeadersBeforeOriginalDocumentCompletes | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T022 | TestBridgeCancellationKeepsOneOriginalSubmissionWithoutSuccessfulTail | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
| SB-T023 | TestBridgeEndpointCannotBeReplacedByClientDialectPathOrArbitrarySuffix | dev/src/gateway/core/bridge_test.go | 未编译/未运行 |
