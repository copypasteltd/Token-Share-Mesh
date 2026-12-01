# Original blind transfer / 原密文转发

SOURCE_ONLY，未编译、未运行，023 未迁移。入口为原生 API 同一数据库的 `Service`，九项 HTTP 位于 `/v1/p11/orders/{order_id}/blind-calls` 和 `/v1/p11/blind-calls/...`。

`Prepare` 绑定真实当前买家会话、原卖家设备、原合同能力/内核环境、当前资金资格和双方指定公钥版本；以原冻结输入/输出 M token 上限计算最坏费用，并在同一事务预留原订单预算。独立 `blind_calls` 档位通过 `jobs.blind_call_id` 与原 JOB/attempt 成对绑定，旧 `UNBOUND_JOB` 历史不自动获得权限，旧 `ROUTE_PREPARE_1` 明文 guards 不变。

`Begin → Put → Seal → ReadChunk` 只处理原签名清单与密文。32 KiB 分块，窗口最多 32 块，原索引重传须摘要与实际原字节一致；平台通过 `shared/cipherwire` 检查完整对象、签名和有界帧。数据库保留单份原密文，完整检查使用逐块读取，密文 READY 不证明私有 AEAD/END、执行资格或可信 usage。

每位买家最多四个 ACTIVE 调用、合计 256 MiB 进行中/READY 密文；每调用最多 INPUT、OUTPUT、双向 CONTROL 四个对象。每个对象固定 ID/stream/epoch、双方、公钥、原上下文和原 manifest。提交结果未知时沿原 client_call_id、对象、清单、分块查询/补传，不重新生成密文。撤销与原生过期清理仅删除密文载荷，保留原合同与预算义务。

OUTPUT 要求真实独立 `P11_E2E_TEXT_ADMISSION_1` 租约及原 delivery，当前该签发器/Host 路径仍未完成，故关闭；不能使用现有明文 T1 租约。SDK 本地受控入口、实际私有推理、Android JNI/媒体、LOCAL_SEGMENTED_1、全局 4 MiB 背压/重排、私有签收与独立计量仍待完成。参见 [BT 技术约束](../../../../docs/技术开发/附录-原订单密文授权与无钥转发源码.md)。

This is original C2C ciphertext transport source, not a completed E2E execution product. It contains public keys and ciphertext only, preserves original funding/budget obligations, and never invokes a decryptor, kernel, GPU, payment channel or replacement seller. All authored tests remain uncompiled and unexecuted under CODE_FIRST.

## R026 BE-001—050 加密执行租约与私有输入准入 / Blind execution admission source

R026新增[BE-001—050](../../../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md)：BE新增独立E2E manifest/本机批准、原物理门闩原子签发/领取/恢复、45秒顺序追加续期/停止隔离/原代数清理、完整私有输入一次能力/公开撤销监听、原Supervisor与llama.cpp专用提交桥及四HTTP同Service宿主源码。024/DATA090—092仅源；当前134控制规划/176schema/92平台表/94控制HTTP及3个既有SDK入口。条件性租约仍要求私有AEAD/END/本机政策；清理不释放原预算或证明usage/接受。常驻E2E Host命令日志/恢复/配置CLI、私有输出/delivery/签收、SDK本机入口/JNI/媒体、LOCAL_SEGMENTED_1/全局4MiB流控/独立计量、显式密钥/未知文件恢复和其余56/222生产接线仍待。同一R026全量生产接线和测试源码齐备后集中验证；本次不是开发轮完成。 本次26项新测试定义含3项native组合，均未编译运行；没有新截图/录屏。

R026 adds [BE-001–050](../../../../docs/技术开发/附录-加密执行租约与私有输入准入源码.md): independent E2E manifest/local approval, original physical-lock issuance/claim/recovery, append-only 45-second revisions, revocation/quarantine/exact-generation cleanup, complete private-input capability/public-only revocation watch, original Supervisor/native llama.cpp submission bridge and four same-service HTTP bindings. 024/DATA090–092 are unapplied source: 134 planned operations/176 schemas/92 tables/94 control HTTP and three existing SDK entries. 26 new test definitions including three native compositions are uncompiled/unexecuted; no new media. A lease still requires private AEAD/END/local-policy checks. Cleanup grants no usage, acceptance or budget release. Resident E2E Host journal/recovery/configuration/CLI, private output/delivery/receipts, local SDK entry, JNI/media, LOCAL_SEGMENTED_1/global 4MiB flow/independent metering, explicit key/orphan recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.
