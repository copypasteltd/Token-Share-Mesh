# Android原会话认证入口与本机接收源码

**AGI001—040 / 同一R026 / SOURCE_ONLY / NOT_EXECUTED。**
AGI新增原手机STANDARD会话的本人可选回环TLS入口：独立AndroidKeyStore EC证书/原根锁/先CREATING后READY，批准固定端口与证书SHA-256，TLS握手核pin后才发送原Bearer及结果钥。原grant逐scope核验、异步RESERVED先于应答、原请求重放不重推理、持久取消/查询/密文块取回、子reaper和监听实际join后才允许父槽清理，原生客户端总截止与关闭等待、完整AES-GCM结果接收/最终摘要/force/close/末状态及失败暂存清理已有源码。新增18项测试定义全未编译运行。入口仅本机、非公开SDK兼容或网络E2E；无可售/可信小时/资金/签收资格。素材/LLM/JNI/ready/续租/平台清理ACK及全部56/222仍开放，无SQL/迁移/真机/模型/浏览器或新媒体验收。

## 原调用路径

本人初始化独立证书 → 独立核对pin并导入可选local_ingress配置 → 原租赁prepare持有原手机父槽 → 仅127.0.0.1 TLS listener → 客户端先核证书再发送原grant/Bearer → 独立设备控制元数据/签名窗口 → 原scope逐操作 → RESERVED后202 → session worker实际LocalEngine → 原cipher结果/真实子cleanup → 当前EXPORT_SELF → 原接收端分帧认证/完整摘要/force/close/末状态 → 返回私有暂存。此内部dispatch不是公开OpenAI/Anthropic兼容层；外层公开SDK与跨设备密文relay继续待补。

## 本机五操作（不增加平台INT/Schema登记）

| 方法 | 原路径 | 权限 |
|---|---|---|
| POST | `/v1/p11/local/rental-sessions/{session}/activate` | ORIGINAL_GRANT_AND_INVOKE |
| POST | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}` | INVOKE+QUEUE_SELF+EXPORT_SELF |
| GET | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}` | QUEUE_SELF |
| DELETE | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}` | CANCEL_SELF |
| GET | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}/ciphertext?offset={offset}&maximum={maximum}` | EXPORT_SELF |

激活正文仅grant_id；提交正文是严格原媒体JSON，Idempotency-Key必须等于invocation路径，X-P11-Result-Key为独立32byte base64url root，Authorization为原租赁Bearer。凭据不能放URL/UI/日志。GET密文仅offset/maximum且maximum<=65536。未知提交重用原ID/body/key查询/重放，不换号重算。

## 源码约束

| 编号 | 项目 | 约束 |
|---|---|---|
| AGI-001 | 范围 | 仅原GPU_RENTAL/STANDARD手机父会话，不制造T1租约或租内单件收费 |
| AGI-002 | 本人启用 | 缺local_ingress不启动监听；必须明确enabled及固定127.0.0.1/port |
| AGI-003 | 独立TLS身份 | 单独显式初始化AndroidKeyStore EC用途钥；不复用控制签名钥、内容钥或个人API key |
| AGI-004 | 身份预登记 | 原根OS锁；CREATING先写，READY后可用，未知提交/丢锚/丢钥不静默自建 |
| AGI-005 | 独立pin | 本人核对证书完整DER SHA-256；不从正文入口发现可信证书 |
| AGI-006 | 安全握手 | TLS1.2/1.3，客户端握手核pin后才发送Bearer/结果key；不回落明文 |
| AGI-007 | 回环边界 | 不绑定LAN/通配/默认端口，不借DNS/代理/redirect/Cookie |
| AGI-008 | 输入前限额 | 固定HTTP补丁在分配前限制16KiB，最多3连接，保留个人API默认行为 |
| AGI-009 | HTTP解析 | 上游有界ASCII头/唯一header/query/Content-Length，body严格UTF8/JSON |
| AGI-010 | 原scope路径 | 精确session/invocation，拒绝额外query、编码路径和未知字段 |
| AGI-011 | 浏览器隔离 | Origin/Referer/Cookie/代理/Range头拒绝，不添加CORS或WebView桥 |
| AGI-012 | 原token | 常量时间原digest核对，签名和目录来自独立原设备控制；token只驻内存 |
| AGI-013 | 权限分离 | INVOKE/QUEUE_SELF/CANCEL_SELF/EXPORT_SELF逐操作检查 |
| AGI-014 | 激活恢复 | 同原grant/token恢复既有窗口，不创建新grant或按重放延长截止 |
| AGI-015 | 网络归属 | 激活中的原控制client先交父owner持有，停止可cancel并等迟到激活结束 |
| AGI-016 | 持久先接单 | RESERVED/HMAC原body/key在HTTP202前提交，进程worker属于session |
| AGI-017 | 断线语义 | HTTP断线不取消已接任务，不重推理；原ID改body/key冲突 |
| AGI-018 | 单调用 | 父槽内串行；最多16个原记录；完整结果最坏预算先预留 |
| AGI-019 | 取消持久 | cancel_requested先持久，先真实停工再清理；成功终态取消只读 |
| AGI-020 | 父槽不释放 | 子取消不释租赁父槽；老cleanup票据不能碰下一owner |
| AGI-021 | reaper等待 | 原child-stop工作者结束后才能写清理终态 |
| AGI-022 | 关闭屏障 | 先拒绝/取消接单，再join监听/控制/调用/stopper，未知保留owner |
| AGI-023 | 旧journal | 原记录没有cancel_requested时按false读取；不篡改旧归档 |
| AGI-024 | 原状态查询 | 只返回原安全元数据；无prompt/key/日志/path/个人历史 |
| AGI-025 | 内容限流 | 控制120次/分钟；已认证密文2048块/128MiB每分钟，单块<=64KiB |
| AGI-026 | 应答鉴权 | 实际Body.write前重核原scope，撤权无伪造成功正文 |
| AGI-027 | 原客户端 | 明确原订单/session/resource/双代数/manifest/invocation及批准pin |
| AGI-028 | 客户端限制 | 直接literal loopback TLS，3秒connect/12秒read/15秒总截止/最多2活动线程 |
| AGI-029 | 原号未知 | 发送后失败按原响应未知，不自动新号/新支付/新调用 |
| AGI-030 | 接收前状态 | 必须SUCCEEDED且未取消，原字节摘要长度及scope完整绑定 |
| AGI-031 | 接收分帧 | MESHRES1/64KiB/连续序号/最终位/总长/AEAD context严格核验 |
| AGI-032 | 结果密钥域 | HMAC-SHA256原32byte结果root与原租赁完整context派生数据钥 |
| AGI-033 | 完整成功 | 完整密文SHA/无多余尾/force/实际close/末状态及当前权威后才返回 |
| AGI-034 | 私有暂存 | CREATE_NEW无符号链接、原父目录；失败删本次创建；不覆写既有文件 |
| AGI-035 | 明确发布 | 本次返回私有暂存，不自动共享/导出/签收/记账 |
| AGI-036 | 客户端关闭 | 关闭原socket/阻止新操作并等待接收清理及截止线程，未知保留owner |
| AGI-037 | 界面说明 | 独立证书初始化、pin公开展示、导入批准范围和原调用状态；不展示token |
| AGI-038 | 测试源码 | 6项AR新增及12项AIG组合定义；生成边界域逆性质和篡改测试，未运行 |
| AGI-039 | 统一验证 | CF-02全部代码/依赖/测试源码后才编译/核验/迁移/真机/浏览器验证 |
| AGI-040 | 完整待办 | 全部56/222保留；DEV55延后/DEV32无证明OFF，本批不是最终交付 |

## 新增未运行测试源码

| 编号 | 定义 | 状态 |
|---|---|---|
| AR-T023 | originalDataCredential | 未编译/未运行 |
| AR-T024 | ingressApproval | 未编译/未运行 |
| AR-T025 | cancelIntent | 未编译/未运行 |
| AR-T026 | receiverRoundtrip | 未编译/未运行 |
| AR-T027 | receiverRejectsMutation | 未编译/未运行 |
| AR-T028 | receiverExclusiveAndCancel | 未编译/未运行 |
| AIG-001 | authentication | 未编译/未运行 |
| AIG-002 | requestShape | 未编译/未运行 |
| AIG-003 | dispatchAndRange | 未编译/未运行 |
| AIG-004 | ownedClose | 未编译/未运行 |
| AIG-005 | duplicateHeader | 未编译/未运行 |
| AIG-006 | writeTimeRevocation | 未编译/未运行 |
| AIG-007 | bodyLimit | 未编译/未运行 |
| AIG-008 | clientRoundtrip | 未编译/未运行 |
| AIG-009 | wrongPin | 未编译/未运行 |
| AIG-010 | originalTlsRoot | 未编译/未运行 |
| AIG-011 | clientResultReceive | 未编译/未运行 |
| AIG-012 | clientCloseDuringRead | 未编译/未运行 |

生成边界域包含1/2/31/65535/65536/65537/131089字节及17byte短读；独立字节夹具覆盖两帧TLS接收。只登记测试源码，不证明AndroidKeyStore/真机TLS/内核/密码或性能已通过。

## 完整剩余范围

1. 公开标准SDK媒体兼容/买方UI及跨设备无钥relay到手机执行；当前回环库和专用原会话端点不替代该接线
2. 认证素材引用、图编辑与视频reference、Android LLM/音频/3D实际profile和媒体映射
3. Android JNI网络E2E/独立买方信任与配对、本地分段加密随机读取缓存及全局预算
4. 双方ready/真实可用区间/独立可信小时计量、付费续租/资金与平台独立清理ACK及预算释放
5. 同启动周期进程崩溃、未知根/丢钥/路径冲突/身份轮换与证书到期的受控恢复和历史归档
6. 全部其余56任务/222子项生产接线/依赖/测试源码；之后集中编译/测试/真机/密码/性能/渠道与实际媒体验收

新界面和流程尚未运行或录制；历史截图/GIF保持其原APK/来源，不能充当本次验收。独立证书到期/丢钥受控轮换和买方私有缓存/明确导出仍待完整接线。平台001—029双份SQL与已登记端侧DDL/第三方原文未改；DEV55延后、DEV32无证明OFF，无本地虚拟化/子代理。
