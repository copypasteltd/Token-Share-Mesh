# Android原租赁素材分块与完整输入源码

**ARI001—032 / 同一R026 / SOURCE_ONLY / NOT_EXECUTED。**
ARI在原手机STANDARD租赁父槽内新增认证素材输入：精确请求字节/有序素材集合/原结果root的HMAC身份、INPUT_PENDING先于目录创建、最多4素材/总32MiB/16KiB块、原journal钥分域AEAD暂存、先force/close再提交水位和同原块比对重放。完整摘要与原key校验后持久领取一次RESERVED执行权，实际LocalEngine.Context.input按role读取、技术格式/recipe合同复核，取消/关闭/BOOT_COUNT恢复清理原素材路径。原pin TLS三操作/客户端及12项测试源码已写，全部未编译运行。不是公开标准SDK/跨设备relay/网络E2E、买方缓存或计费资格；全部56/222、LLM/JNI/ready/可信小时/续租/平台清理ACK及其余接线保持开放，无SQL/迁移/模型/真机/浏览器或新媒体验收。

## 原调用及清理链

原pin TLS/Bearer → prepare-inputs精确request/asset/key身份 → INPUT_PENDING持久目录预登记 → 原journal钥分域request/16KiB块AEAD → 原块force/close→水位提交 → 完整每asset SHA/length和原key → 一次RESERVED → 私有工作区/实际MediaInspector/InputSpec → LocalEngine.Context.input(role)/原recipe → 原结果AEAD/实际子清理和素材目录退役 → SUCCEEDED。子取消不释放父槽，原父close需实际join；BOOT_COUNT前进后只清原登记路径。

## 本机三操作（不增加平台控制INT/Schema数量）

| 方法 | 原路径 |
|---|---|
| POST | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}/prepare-inputs` |
| POST | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}/inputs/{asset}?offset={offset}` |
| POST | `/v1/p11/local/rental-sessions/{session}/invocations/{invocation}/commit-inputs` |

准备正文：profile_id=P11_ANDROID_RENTAL_INPUT_UPLOAD_1、original_request_utf8（原JSON UTF8，<=8192byte）、input_assets列表（asset_ref/role/payload_sha256/bytes）。原Idempotency-Key等于invocation且X-P11-Result-Key为原32byte base64url root。上传明确application/octet-stream，原asset+对齐offset，不再传结果钥；最后块可短。提交为空正文+原ID/key。每项仍核原Bearer及当前窗口；不是标准SDK私有扩展字段。

metadata仅持久描述/HMAC、随机目录/进度。AEAD AAD为P11_ANDROID_RENTAL_INPUT_SEGMENT_1及原order/session/resource/远端代数/本地代数/manifest/invocation/输入HMAC/asset域/offset/length的LF序列。request与asset:ID分域。原输入身份为P11_ANDROID_RENTAL_INPUTS_1+canonical有序描述+原request后再经既有输入HMAC。原结果root不落库。

## 源码约束

| 编号 | 项目 | 约束 |
|---|---|---|
| ARI-001 | 原范围 | GPU_RENTAL/STANDARD，原buyer/seller/order/session/resource/双代数；不伪造T1或租内收费 |
| ARI-002 | 独立入口 | 沿AGI本人批准127.0.0.1 TLS证书pin和原Bearer，不扩LAN或添加匿名监听 |
| ARI-003 | 原身份 | 精确原request UTF8+有序asset描述以独立输入前缀HMAC绑定原32byte结果root |
| ARI-004 | 素材描述 | asset_ref/role/payload_sha256/bytes固定字段，ID和role唯一，不允许URL/path/历史引用 |
| ARI-005 | 有界容量 | request<=8192、1至4素材/总<=32MiB；最坏密文空间先登记；不是全局实测预算 |
| ARI-006 | 父槽 | 待输入也在已取得的原租赁父槽内；不申请第二物理代数 |
| ARI-007 | 持久待输入 | 原INPUT_PENDING持久先于目录/文件创建及HTTP接收应答 |
| ARI-008 | 精确目录 | 随机目录名先登记；创建后再保存directory_created；未知已有路径保留隔离 |
| ARI-009 | 原请求密文 | request.aead原journal钥AEAD；不将prompt或原结果钥落入元数据 |
| ARI-010 | 分域AAD | 绑定order/session/resource/远本地代数/manifest/invocation/HMAC身份/asset/offset/length |
| ARI-011 | 块边界 | 16KiB对齐、仅最后块可短，原长度/role/asset复核；不接受空块或跳水位 |
| ARI-012 | 首写 | CREATE_NEW/NOFOLLOW，force/真实close后才提交原received水位 |
| ARI-013 | 原块重放 | 已落盘未记水位时只认证并比对原块；已提交块丢失不补造，不覆盖重加密 |
| ARI-014 | 旧幂等 | 同原调用改body/key/描述冲突；完整后原请求仅查原状态，不新推理 |
| ARI-015 | 完整屏障 | 全部块与完整每素材SHA/字节通过后才提交执行；HTTP成功不代替输入核验 |
| ARI-016 | 原结果key | 独立key_identity HMAC与原输入identity；提交换key拒绝，原key不持久 |
| ARI-017 | 一次执行 | INPUT_PENDING→RESERVED仅一次；RESERVED/RUNNING后提交只读返回，不补派 |
| ARI-018 | 真实内核 | 复用已装LocalEngine原recipe/后端和Context.input(role)，不接公共历史仓 |
| ARI-019 | 完整引用 | 图编辑/视频参考的file_id集合等于原描述集合；漏余/重复/未知role不丢弃 |
| ARI-020 | 输入技术检查 | 私有独占明文文件落盘关闭后检查摘要/MediaInspector/InputSpec；完整后才generate |
| ARI-021 | 序列不降档 | mask/未声明adapters/混合正文/后端切换拒绝，不把素材失败当prompt-only |
| ARI-022 | 本机上传 | prepare-inputs严格JSON封装；inputs/{asset}?offset明确二进制；commit-inputs空正文+原结果key |
| ARI-023 | 逐权限 | INVOKE及准备/提交所需QUEUE_SELF/EXPORT_SELF逐原Bearer复核，写应答前再复核 |
| ARI-024 | 本机客户端 | 明确prepare/chunk/commit，无自动重试支付或新号；原状态输入水位严格解析 |
| ARI-025 | 原进度 | 只公开request_ready及每asset已提交bytes；不公开路径/摘要/plaintext/key |
| ARI-026 | 取消持久 | cancel先持久，待输入安排原cleanup；晚到块/commit不复活 |
| ARI-027 | 输入流归属 | 原stream登记/关闭；读取和close同步，实际join后清理终态 |
| ARI-028 | 父关闭 | 待输入/调用/stop工作者实际join，精确素材目录清理后才本地父槽释放 |
| ARI-029 | 原重启恢复 | BOOT_COUNT必须前进且原tuple一致；精确登记输入路径清理，绝不重推理 |
| ARI-030 | 未知保留 | 未知根、路径冲突、丢钥、提交不明保持原owner；不凭TTL清空 |
| ARI-031 | 旧数据 | 无input_upload旧调用仍可读；旧SQL/端侧DDL/第三方源原字节不改 |
| ARI-032 | 未验证 | ARI12测试定义全未编译运行；全量CF-02后统一构建验收，不授可售/计量/资金资格 |

## 新增未运行测试源码

| 编号 | 定义 | 状态 |
|---|---|---|
| ARI-001 | inputDescriptors | 未编译/未运行 |
| ARI-002 | inputChunks | 未编译/未运行 |
| ARI-003 | inputOneExecution | 未编译/未运行 |
| ARI-004 | inputMissingAndChanged | 未编译/未运行 |
| ARI-005 | inputCancelAndReopen | 未编译/未运行 |
| ARI-006 | inputPathConflict | 未编译/未运行 |
| ARI-007 | clientInputUpload | 未编译/未运行 |
| ARI-008 | inputHttpShape | 未编译/未运行 |
| ARI-009 | referenceBindings | 未编译/未运行 |
| ARI-010 | privateMediaInput | 未编译/未运行 |
| ARI-011 | diskBeforeInputJournal | 未编译/未运行 |
| ARI-012 | inputCipherScope | 未编译/未运行 |

真实TLS传输夹具和构造2x2 PNG输入定义不是生成模型/真机性能验收。测试资源有独立清理，冲突夹具只能释放测试句柄，不把生产owner改成FREE。

## 仍待完整接线

1. 公开标准SDK媒体兼容和买方UI、跨设备原会话relay及独立配对；当前为明确本机内部dispatch与客户端库
2. Android LLM/音频/3D实际profile、媒体mask/更全标准协议字段、JNI网络E2E/独立身份与本地分段加密缓存
3. 双方ready/实际可用区间/独立可信小时、付费续租资金与平台独立停工/清理ACK及预算释放
4. 同启动周期崩溃、路径冲突/未知根/丢钥、证书到期轮换及历史归档的明确受控恢复
5. 全局内存磁盘背压/实际低权限封装/所有内核真实运行包及其余56任务222子项生产/测试源码
6. CF-02全部代码齐备后集中编译测试修复/真机/密码/性能/真实可用渠道/截图录屏和最终源码交付

保留旧AR/AGI时点合同；新ARI source合同表达增量，不回写已发布SQL/DDL/第三方原文。旧图/录屏不证明当前界面或素材API。无网络E2E/可信计量/接受/资金结论；DEV55延后、DEV32无证明关闭。
