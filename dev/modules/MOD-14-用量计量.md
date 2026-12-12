# MOD-14 用量计量开发细则

P11｜开发细则 v1.0｜MOD-14｜2026-10-30｜需求 v3.0 / 技术 v1.0。

> 由 dev/planning/开发细则源数据.py 与既有技术契约生成；修改源后重建，不手改本文件。本套为冻结设计拆解：55 任务 DESIGN、DEV-55 DEFERRED；真实源码进展见 dev/progress/README.md，完整产品/设备/支付/密码/性能验收不能据此记为通过。

[返回开发总表](../开发细则总表.md)；[模块边界总表](../docs/01-模块划分与职责边界.md)。

## 1. 职责与边界

| 字段 | 约定 |
| --- | --- |
| 职责 | 核实用量并给出可解释的价格 |
| 输入 | 真实usage/可用区间、合同费率、来源版本 |
| 输出 | 用量证据、计量清单、最终价格候选 |
| 禁止承担 | 不把设备自报直接当资金扣款 |
| 岗位/人员 | 计量工程；实际负责人/工期未分配 |
| 计划路径 | dev/src/internal/metering |
| 协作模块 | [MOD-04](MOD-04-合同订单路由预算.md)、[MOD-06](MOD-06-调度资源租约.md)、[MOD-12](MOD-12-GPU租赁.md) |
| 应用服务 | UsageVerifier、MeterStatement、PriceCalculator、CompleteRentalHistoryCalculator、OriginalBuyerMeterDecision |
| 权威表 | usage_evidence、meter_statements、native_usage_verifications、rental_meter_calculations、rental_meter_calculation_items、rental_meter_decisions、rental_meter_calculation_gaps |
| 适用约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 核心规范 | [13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md) |

## 2. 控制接口归属

| 索引 | operationId | 方法/路径 | 任务 | scope | 事务/幂等 |
| --- | --- | --- | --- | --- | --- |
| INT-039 | getOrderBill | GET /orders/{order_id}/bill | [DEV-38](../开发细则总表.md#DEV-38) | bill:read | READ_PROJECTION / 见权威契约 |
| INT-066 | recordAttemptUsage | POST /runner/attempts/{attempt_id}/usage | [DEV-38](../开发细则总表.md#DEV-38) | device:execute | TX-01_OR_MODULE_LOCAL / 必需稳定键 |

[完整控制面、数据表与需求追踪](../docs/04-接口数据与需求追踪.md)；请求/响应 Schema 和响应码沿用既有 OpenAPI。

## 3. 开发任务与子项

<a id="DEV-38"></a>

### DEV-38 可信usage与价格计算

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-14](MOD-14-用量计量.md) / 计量工程；实际负责人未分配 |
| 计划路径 | `dev/src/internal/metering` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-19](../开发细则总表.md#DEV-19)、[DEV-23](../开发细则总表.md#DEV-23) |
| 需求/主验收 | P11-F18、P11-F27、P11-F44、P11-F53、P11-F61；P11-T18、P11-T27、P11-T44、P11-T53、P11-T61 |
| 实施目标 | 实现固定tokenizer/模板/缓存口径、输入输出M token双价、原始数量/有理费率和证据版；当前/最终账单与净额投影有水位。 |
| 原完成证据 | 本地/手机/上游自报非默认可信；无可信usage关闭新售按量，不估扣/伪造0/暗改固定价；旧合同原版保留。 |
| 门槛 | E11 |
| 控制操作 | getOrderBill、recordAttemptUsage |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-38.01 | 用量来源 | 保留真实模型/tokenizer/模板/后端和原始字段口径 | 来源版本及原始/规范usage对照 |
| DEV-38.02 | 口径核验 | 输入/输出/缓存命中/创建/推理不重复计数 | 固定样例和跨引擎计量报告 |
| DEV-38.03 | 价格计算 | 按合同有理费率/累计取整给清单，不回平台解E2E算token | 金额边界和账单解释 |
| DEV-38.04 | 缺证处理 | 缺可信usage用已约定有界固定价或禁售，不编造0/估扣 | 不可验证用量拒绝/退款分支 |

NB-R1需求增量：NB-R008、NB-R031、NB-R033、NB-R034、NB-R041；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)。

## 4. 需求与主验收覆盖

| 需求/主验收 | 功能 | 优先级/范围 | 关联任务 |
| --- | --- | --- | --- |
| P11-F18 / P11-T18 | 计量、成交额及费用账单 | P0 / CURRENT | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-38](../开发细则总表.md#DEV-38)、[DEV-39](../开发细则总表.md#DEV-39) |
| P11-F27 / P11-T27 | 模型用量与流式计费 | P1-AUTH / CURRENT | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-25](../开发细则总表.md#DEV-25)、[DEV-38](../开发细则总表.md#DEV-38) |
| P11-F44 / P11-T44 | 可用租时计量、取整与预算 | P0 / CURRENT | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-38](../开发细则总表.md#DEV-38) |
| P11-F53 / P11-T53 | C2C成交、佣金、卖家款与补偿分账 | P0 / CURRENT | [DEV-02](../开发细则总表.md#DEV-02)、[DEV-14](../开发细则总表.md#DEV-14)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-38](../开发细则总表.md#DEV-38)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-40](../开发细则总表.md#DEV-40) |
| P11-F61 / P11-T61 | 本地LLM与手机计价证据 | P0 / CURRENT | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-23](../开发细则总表.md#DEV-23)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-38](../开发细则总表.md#DEV-38)、[DEV-42](../开发细则总表.md#DEV-42) |

## 5. 完成规则

适用 CHK-01—08，分别提交实现、失败恢复、权限/幂等和真实证据。模块代码完成不意味着对应组合可售；无证据的引擎、许可、隐私档位、支付资格保持关闭。[验收交付规则](../docs/06-验收交付与证据规则.md)。
