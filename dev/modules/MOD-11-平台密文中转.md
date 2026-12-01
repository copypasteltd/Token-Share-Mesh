# MOD-11 平台密文中转开发细则

P11｜开发细则 v1.0｜MOD-11｜2026-10-30｜需求 v3.0 / 技术 v1.0。

> 由 dev/planning/开发细则源数据.py 与既有技术契约生成；修改源后重建，不手改本文件。本套为冻结设计拆解：55 任务 DESIGN、DEV-55 DEFERRED；真实源码进展见 dev/progress/README.md，完整产品/设备/支付/密码/性能验收不能据此记为通过。

[返回开发总表](../开发细则总表.md)；[模块边界总表](../docs/01-模块划分与职责边界.md)。

## 1. 职责与边界

| 字段 | 约定 |
| --- | --- |
| 职责 | 实现平台无钥密文传输和交付协调 |
| 输入 | 最小路由上下文、密文对象/帧、交付权限 |
| 输出 | 原密文转发/补传、水位、签名回执登记 |
| 禁止承担 | 不解密、不算内容token、不缓存明文响应 |
| 岗位/人员 | 网关/安全工程；实际负责人/工期未分配 |
| 计划路径 | dev/src/gateway/cipher-relay |
| 协作模块 | [MOD-01](MOD-01-身份授权.md)、[MOD-06](MOD-06-调度资源租约.md)、[MOD-10](MOD-10-端侧加密.md) |
| 应用服务 | CipherChannel、OpaqueObjectRelay、FrameQuota |
| 权威表 | cipher_channels |
| 适用约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-003](../docs/02-表格化需求约束.md#CON-003)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-020](../docs/02-表格化需求约束.md#CON-020)、[CON-021](../docs/02-表格化需求约束.md#CON-021)、[CON-022](../docs/02-表格化需求约束.md#CON-022)、[CON-023](../docs/02-表格化需求约束.md#CON-023)、[CON-024](../docs/02-表格化需求约束.md#CON-024)、[CON-025](../docs/02-表格化需求约束.md#CON-025)、[CON-026](../docs/02-表格化需求约束.md#CON-026)、[CON-027](../docs/02-表格化需求约束.md#CON-027)、[CON-033](../docs/02-表格化需求约束.md#CON-033)、[CON-034](../docs/02-表格化需求约束.md#CON-034)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-044](../docs/02-表格化需求约束.md#CON-044)、[CON-046](../docs/02-表格化需求约束.md#CON-046) |
| 核心规范 | [08-端到端加密协议与密钥实现设计.md](../../docs/技术开发/08-端到端加密协议与密钥实现设计.md) |

## 2. 控制接口归属

| 索引 | operationId | 方法/路径 | 任务 | scope | 事务/幂等 |
| --- | --- | --- | --- | --- | --- |
| INT-011 | createCipherChannel | POST /cipher/channels | [DEV-31](../开发细则总表.md#DEV-31) | cipher:connect | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-124 | authorizeOriginalBlindObject | POST /blind-calls/{call_id}/objects | [DEV-31](../开发细则总表.md#DEV-31) | cipher:transfer | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-125 | getOriginalBlindObject | GET /blind-calls/{call_id}/objects/{object_id} | [DEV-31](../开发细则总表.md#DEV-31) | cipher:transfer | READ_PROJECTION / 见权威契约 |
| INT-128 | getOriginalBlindChunk | GET /blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index} | [DEV-31](../开发细则总表.md#DEV-31) | cipher:transfer | READ_PROJECTION / 见权威契约 |
| INT-130 | revokeOriginalBlindCall | POST /blind-calls/{call_id}/revoke | [DEV-31](../开发细则总表.md#DEV-31) | cipher:transfer | TX-01_OR_MODULE_LOCAL / 必需稳定键 |

[完整控制面、数据表与需求追踪](../docs/04-接口数据与需求追踪.md)；请求/响应 Schema 和响应码沿用既有 OpenAPI。

## 3. 开发任务与子项

<a id="DEV-31"></a>

### DEV-31 盲转分块与本地接受

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-11](MOD-11-平台密文中转.md) / 网关/安全工程；实际负责人未分配 |
| 计划路径 | `dev/src/gateway/cipher-relay` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-19](../开发细则总表.md#DEV-19)、[DEV-27](../开发细则总表.md#DEV-27)、[DEV-30](../开发细则总表.md#DEV-30) |
| 需求/主验收 | P11-F34、P11-F35、P11-F39、P11-F40、P11-F74、P11-F76；P11-T34、P11-T35、P11-T39、P11-T40、P11-T74、P11-T76 |
| 实施目标 | 实现平台opaque frame/channel、配额/有界重排、已认证本地媒体缓存/Range和签名收据。实现二进制盲转、4MiB共享配额/8ms聚合、原密文补传、完整认证后Range及签名回执唯一终态。 |
| 原完成证据 | 平台不解密/猜token；无回执不自动成交；乱序/断流/缓存清理/重传有证据。E2E-07—13/15；原合法交付不因释放GPU失效，交付scope无计算权，无回执不自动成功。 |
| 门槛 | POC-04、POC-09、E08 |
| 控制操作 | createCipherChannel、authorizeOriginalBlindObject、getOriginalBlindObject、getOriginalBlindChunk、revokeOriginalBlindCall |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-003](../docs/02-表格化需求约束.md#CON-003)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-020](../docs/02-表格化需求约束.md#CON-020)、[CON-021](../docs/02-表格化需求约束.md#CON-021)、[CON-022](../docs/02-表格化需求约束.md#CON-022)、[CON-023](../docs/02-表格化需求约束.md#CON-023)、[CON-024](../docs/02-表格化需求约束.md#CON-024)、[CON-025](../docs/02-表格化需求约束.md#CON-025)、[CON-026](../docs/02-表格化需求约束.md#CON-026)、[CON-027](../docs/02-表格化需求约束.md#CON-027)、[CON-033](../docs/02-表格化需求约束.md#CON-033)、[CON-034](../docs/02-表格化需求约束.md#CON-034)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-044](../docs/02-表格化需求约束.md#CON-044)、[CON-046](../docs/02-表格化需求约束.md#CON-046) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-31.01 | 盲转通道 | 只看允许外层身份/配额/签名，平台无解密/内容转换模块 | 平台抓包/对象/错误无正文钥 |
| DEV-31.02 | 有界传输 | 4MiB整流共享/重排32条且2MiB，原密文补传和背压 | 重复冲突/缺帧/超窗/慢消费者报告 |
| DEV-31.03 | 本地领取 | 买方按序认证完整媒体后Range，SSE认证前缀实时交但非最终接受 | 终块/清单/本地缓存鉴权测试 |
| DEV-31.04 | 签名回执 | 原attempt/交付版/清单签收，唯一终态且交付无计算权 | 释放GPU后补传、旧回执/取消竞态 |

NB-R1需求增量：NB-R028、NB-R040；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[08-端到端加密协议与密钥实现设计.md](../../docs/技术开发/08-端到端加密协议与密钥实现设计.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)；[附录-低开销隐私执行完整方案.md](../../docs/技术开发/附录-低开销隐私执行完整方案.md)。

## 4. 需求与主验收覆盖

| 需求/主验收 | 功能 | 优先级/范围 | 关联任务 |
| --- | --- | --- | --- |
| P11-F34 / P11-T34 | 密文对象与加密分块 | P0 / CURRENT | [DEV-17](../开发细则总表.md#DEV-17)、[DEV-30](../开发细则总表.md#DEV-30)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-37](../开发细则总表.md#DEV-37) |
| P11-F35 / P11-T35 | 加密执行、回传与本地验收 | P0 / CURRENT | [DEV-19](../开发细则总表.md#DEV-19)、[DEV-30](../开发细则总表.md#DEV-30)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-44](../开发细则总表.md#DEV-44) |
| P11-F39 / P11-T39 | 加密接受与C2C风险分担 | P0 / CURRENT | [DEV-19](../开发细则总表.md#DEV-19)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-45](../开发细则总表.md#DEV-45)、[DEV-49](../开发细则总表.md#DEV-49) |
| P11-F40 / P11-T40 | 加密内容治理与能力限制 | P0 / CURRENT | [DEV-04](../开发细则总表.md#DEV-04)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-32](../开发细则总表.md#DEV-32)、[DEV-49](../开发细则总表.md#DEV-49)、[DEV-52](../开发细则总表.md#DEV-52)、[DEV-53](../开发细则总表.md#DEV-53) |
| P11-F74 / P11-T74 | 密文分块、SSE与错误终态 | P0 / CURRENT | [DEV-27](../开发细则总表.md#DEV-27)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-54](../开发细则总表.md#DEV-54) |
| P11-F76 / P11-T76 | 媒体标准接口与加密附件 | P0 / CURRENT | [DEV-27](../开发细则总表.md#DEV-27)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-37](../开发细则总表.md#DEV-37) |

## 5. 完成规则

适用 CHK-01—08，分别提交实现、失败恢复、权限/幂等和真实证据。模块代码完成不意味着对应组合可售；无证据的引擎、许可、隐私档位、支付资格保持关闭。[验收交付规则](../docs/06-验收交付与证据规则.md)。
