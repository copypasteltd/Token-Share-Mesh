# MOD-15 财务账与结算开发细则

P11｜开发细则 v1.0｜MOD-15｜2026-10-30｜需求 v3.0 / 技术 v1.0。

> 由 dev/planning/开发细则源数据.py 与既有技术契约生成；修改源后重建，不手改本文件。本套为冻结设计拆解：55 任务 DESIGN、DEV-55 DEFERRED；真实源码进展见 dev/progress/README.md，完整产品/设备/支付/密码/性能验收不能据此记为通过。

[返回开发总表](../开发细则总表.md)；[模块边界总表](../docs/01-模块划分与职责边界.md)。

## 1. 职责与边界

| 字段 | 约定 |
| --- | --- |
| 职责 | 维护成交证据、平衡账和卖家结算 |
| 输入 | 接受/计量/支付/退款事实 |
| 输出 | 资格记录、分录、对账差异、结算结果 |
| 禁止承担 | 不修改旧账或重复出款，不把直收当待平台再付 |
| 岗位/人员 | 财务工程；实际负责人/工期未分配 |
| 计划路径 | dev/src/internal/finance |
| 协作模块 | [MOD-04](MOD-04-合同订单路由预算.md)、[MOD-05](MOD-05-支付退款适配.md)、[MOD-14](MOD-14-用量计量.md) |
| 应用服务 | LedgerService、SettlementEligibility、Reconciler、SellerFinanceService、AlipaySellerFinance |
| 权威表 | trade_qualifications、ledger_accounts、journal_transactions、journal_entries、settlements、settlement_items、settlement_batches、batch_items、accepted_usage_settlements、accepted_rental_settlements、finance_order_closures、finance_batch_contexts、finance_item_contexts、finance_batch_decisions、finance_observations、finance_actions、finance_refund_mirrors、finance_issues、finance_dispatches |
| 适用约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-016](../docs/02-表格化需求约束.md#CON-016)、[CON-017](../docs/02-表格化需求约束.md#CON-017)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 核心规范 | [13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md) |

## 2. 控制接口归属

| 索引 | operationId | 方法/路径 | 任务 | scope | 事务/幂等 |
| --- | --- | --- | --- | --- | --- |
| INT-001 | approveSettlementBatch | POST /admin/settlement-batches/{batch_id}/approve | [DEV-40](../开发细则总表.md#DEV-40) | finance:review | TX-12 / 必需稳定键 |
| INT-030 | createSettlementBatch | POST /admin/settlement-batches | [DEV-40](../开发细则总表.md#DEV-40) | finance:prepare | TX-12 / 必需稳定键 |
| INT-050 | getSettlement | GET /settlements/{settlement_id} | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-051 | getSettlementBatch | GET /admin/settlement-batches/{batch_id} | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-059 | listOwnSettlements | GET /seller/settlements | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-086 | submitSettlementBatch | POST /admin/settlement-batches/{batch_id}/submit | [DEV-40](../开发细则总表.md#DEV-40) | finance:submit | TX-12 / 必需稳定键 |
| INT-159 | closeSellerFinanceOrder | POST /orders/{order_id}/finance-close | [DEV-40](../开发细则总表.md#DEV-40) | finance:close | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-160 | getOrderSellerFinance | GET /orders/{order_id}/seller-finance | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-161 | listSettlementBatchQueue | GET /admin/settlement-batches | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-162 | listSellerFinanceRoutes | GET /admin/settlement-routes | [DEV-40](../开发细则总表.md#DEV-40) | finance:prepare | READ_PROJECTION / 见权威契约 |
| INT-163 | querySettlementBatch | POST /admin/settlement-batches/{batch_id}/query | [DEV-40](../开发细则总表.md#DEV-40) | finance:query | TX-12 / 必需稳定键 |
| INT-164 | getSellerFinanceHistory | GET /settlement-batches/{batch_id}/history | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-165 | getSellerFinanceItems | GET /settlement-batches/{batch_id}/items | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |
| INT-166 | getSellerFinanceIssues | GET /settlement-batches/{batch_id}/issues | [DEV-40](../开发细则总表.md#DEV-40) | finance:read | READ_PROJECTION / 见权威契约 |

[完整控制面、数据表与需求追踪](../docs/04-接口数据与需求追踪.md)；请求/响应 Schema 和响应码沿用既有 OpenAPI。

## 3. 开发任务与子项

<a id="DEV-16"></a>

### DEV-16 对账与资金异常

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-15](MOD-15-财务账与结算.md) / 财务工程；实际负责人未分配 |
| 计划路径 | `dev/src/internal/finance` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-13](../开发细则总表.md#DEV-13)、[DEV-14](../开发细则总表.md#DEV-14) |
| 需求/主验收 | P11-F18、P11-F19、P11-F20、P11-F53；P11-T18、P11-T19、P11-T20、P11-T53 |
| 实施目标 | 实现支付/退款/佣金/卖家到账的原号核对、差额队列和双人受控修复。 |
| 原完成证据 | 渠道事实与镜像账逐日匹配；异常不改删历史，不把GMV当平台收入。 |
| 门槛 | POC-06、E14 |
| 控制操作 | 无独立控制操作；通过端口/协议/测试交付 |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-016](../docs/02-表格化需求约束.md#CON-016)、[CON-017](../docs/02-表格化需求约束.md#CON-017)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-16.01 | 原号对账 | 按支付/退款/卖家到账/佣金原号和金额周期核对 | 渠道事实和本地账对照 |
| DEV-16.02 | 差异分类 | 处理中/UNKNOWN/重复/缺失分开，事件不覆盖权威事实 | 差异队列与重复回调用例 |
| DEV-16.03 | 受控修复 | 修复意图/复核/执行分权，保留前后追加记录 | 双人复核和无重复资金验证 |
| DEV-16.04 | 查询售后 | 后台能查原交易进展，错误只最小安全信息 | 权限/隐私与状态查询报告 |

NB-R1需求增量：NB-R041；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)。

<a id="DEV-39"></a>

### DEV-39 成交资格与追加镜像账

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-15](MOD-15-财务账与结算.md) / 财务工程；实际负责人未分配 |
| 计划路径 | `dev/src/internal/finance` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-14](../开发细则总表.md#DEV-14)、[DEV-19](../开发细则总表.md#DEV-19)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-38](../开发细则总表.md#DEV-38) |
| 需求/主验收 | P11-F14、P11-F18、P11-F19、P11-F39、P11-F53；P11-T14、P11-T18、P11-T19、P11-T39、P11-T53 |
| 实施目标 | 实现接受/最终租时/真实用量成交资格、平衡分录和累计退款差额冲正。 |
| 原完成证据 | 一源唯一journal，历史entry不可追加修改；部分退款/重复事件金额守恒。 |
| 门槛 | POC-06 |
| 控制操作 | 无独立控制操作；通过端口/协议/测试交付 |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-016](../docs/02-表格化需求约束.md#CON-016)、[CON-017](../docs/02-表格化需求约束.md#CON-017)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-39.01 | 成交资格 | 只以唯一接受/最终可用租时/真实用量产生qualification | 已付未接受/缺回执/重复事件拒绝 |
| DEV-39.02 | 平衡追加账 | 按唯一来源写journal及借贷分录，不修改历史 | 平衡/重复源/并发入账检查 |
| DEV-39.03 | 退款冲正 | 按累计差额追加逆向账，区分渠道费/佣金/卖家净额 | 多次部分退款后金额守恒 |
| DEV-39.04 | 账单投影 | GMV/平台费/净收益/待结算/已到账分别显示 | 业务/财务账一致性报告 |

NB-R1需求增量：NB-R015、NB-R024、NB-R033、NB-R035、NB-R041；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)。

<a id="DEV-40"></a>

### DEV-40 个人卖家渠道结算

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-15](MOD-15-财务账与结算.md) / 财务工程；实际负责人未分配 |
| 计划路径 | `dev/src/internal/finance` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-15](../开发细则总表.md#DEV-15)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-39](../开发细则总表.md#DEV-39) |
| 需求/主验收 | P11-F19、P11-F20、P11-F53、P11-F55；P11-T19、P11-T20、P11-T53、P11-T55 |
| 实施目标 | 按实际seller渠道绑定实现到账/成交资格/争议hold、渠道结算能力及原号查询；直收路径只记录到账不重复平台出款。 |
| 原完成证据 | 个人收款/平台费资格有正式证据；同源不双出款，UNKNOWN先查；模拟金额不算正式销量。 |
| 门槛 | POC-06、E01、E02 |
| 控制操作 | listOwnSettlements、getSettlement、createSettlementBatch、listSettlementBatchQueue、getSettlementBatch、approveSettlementBatch、submitSettlementBatch、closeSellerFinanceOrder、getOrderSellerFinance、listSellerFinanceRoutes、querySettlementBatch、getSellerFinanceHistory、getSellerFinanceItems、getSellerFinanceIssues |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-002](../docs/02-表格化需求约束.md#CON-002)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-012](../docs/02-表格化需求约束.md#CON-012)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-015](../docs/02-表格化需求约束.md#CON-015)、[CON-016](../docs/02-表格化需求约束.md#CON-016)、[CON-017](../docs/02-表格化需求约束.md#CON-017)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-035](../docs/02-表格化需求约束.md#CON-035)、[CON-036](../docs/02-表格化需求约束.md#CON-036)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-047](../docs/02-表格化需求约束.md#CON-047) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-40.01 | 渠道资格 | 本人seller渠道及佣金/出款能力逐项核实 | 个人卖家/应用/service授权证据 |
| DEV-40.02 | 结算资格 | 接受/退款/争议hold/计量都满足才可结 | 未接受/争议中/已退款不得结算 |
| DEV-40.03 | 批次原号 | 制单/复核/提交分权，UNKNOWN查原batch/item | 重复提交/部分失败/查原号报告 |
| DEV-40.04 | 直收与到账 | 渠道直收只记到账，不再平台二付，到账状态非仅请求受理 | 实收/净额/重复出款对照 |

NB-R1需求增量：NB-R024、NB-R035；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[13-支付退款账务与渠道结算.md](../../docs/技术开发/13-支付退款账务与渠道结算.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)。

## 4. 需求与主验收覆盖

| 需求/主验收 | 功能 | 优先级/范围 | 关联任务 |
| --- | --- | --- | --- |
| P11-F14 / P11-T14 | 产物验收与单次有效交付 | P0 / CURRENT | [DEV-02](../开发细则总表.md#DEV-02)、[DEV-19](../开发细则总表.md#DEV-19)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-54](../开发细则总表.md#DEV-54) |
| P11-F18 / P11-T18 | 计量、成交额及费用账单 | P0 / CURRENT | [DEV-12](../开发细则总表.md#DEV-12)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-38](../开发细则总表.md#DEV-38)、[DEV-39](../开发细则总表.md#DEV-39) |
| P11-F19 / P11-T19 | 卖家成交收益与结算状态 | P0 / CURRENT | [DEV-05](../开发细则总表.md#DEV-05)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-40](../开发细则总表.md#DEV-40)、[DEV-46](../开发细则总表.md#DEV-46) |
| P11-F20 / P11-T20 | 个人卖家渠道结算与对账 | P0 / CURRENT | [DEV-02](../开发细则总表.md#DEV-02)、[DEV-13](../开发细则总表.md#DEV-13)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-40](../开发细则总表.md#DEV-40)、[DEV-48](../开发细则总表.md#DEV-48)、[DEV-51](../开发细则总表.md#DEV-51)、[DEV-55](../开发细则总表.md#DEV-55) |
| P11-F39 / P11-T39 | 加密接受与C2C风险分担 | P0 / CURRENT | [DEV-19](../开发细则总表.md#DEV-19)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-45](../开发细则总表.md#DEV-45)、[DEV-49](../开发细则总表.md#DEV-49) |
| P11-F53 / P11-T53 | C2C成交、佣金、卖家款与补偿分账 | P0 / CURRENT | [DEV-02](../开发细则总表.md#DEV-02)、[DEV-14](../开发细则总表.md#DEV-14)、[DEV-16](../开发细则总表.md#DEV-16)、[DEV-38](../开发细则总表.md#DEV-38)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-40](../开发细则总表.md#DEV-40) |
| P11-F55 / P11-T55 | 按卖家能力与资金证据发布 | P0 / CURRENT | [DEV-05](../开发细则总表.md#DEV-05)、[DEV-07](../开发细则总表.md#DEV-07)、[DEV-13](../开发细则总表.md#DEV-13)、[DEV-15](../开发细则总表.md#DEV-15)、[DEV-40](../开发细则总表.md#DEV-40)、[DEV-48](../开发细则总表.md#DEV-48)、[DEV-52](../开发细则总表.md#DEV-52) |

## 5. 完成规则

适用 CHK-01—08，分别提交实现、失败恢复、权限/幂等和真实证据。模块代码完成不意味着对应组合可售；无证据的引擎、许可、隐私档位、支付资格保持关闭。[验收交付规则](../docs/06-验收交付与证据规则.md)。
