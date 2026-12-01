# MOD-16 售后与信誉开发细则

P11｜开发细则 v1.0｜MOD-16｜2026-10-30｜需求 v3.0 / 技术 v1.0。

> 由 dev/planning/开发细则源数据.py 与既有技术契约生成；修改源后重建，不手改本文件。本套为冻结设计拆解：55 任务 DESIGN、DEV-55 DEFERRED；真实源码进展见 dev/progress/README.md，完整产品/设备/支付/密码/性能验收不能据此记为通过。

[返回开发总表](../开发细则总表.md)；[模块边界总表](../docs/01-模块划分与职责边界.md)。

## 1. 职责与边界

| 字段 | 约定 |
| --- | --- |
| 职责 | 处理争议、申诉、评价和信誉 |
| 输入 | 本人真实订单、受权证据、双方陈述 |
| 输出 | 裁决/申诉、限时披露、评价/信誉记录 |
| 禁止承担 | 不索全部历史私钥，不以付费删差评 |
| 岗位/人员 | 售后后端；实际负责人/工期未分配 |
| 计划路径 | dev/src/internal/support |
| 协作模块 | [MOD-01](MOD-01-身份授权.md)、[MOD-04](MOD-04-合同订单路由预算.md)、[MOD-13](MOD-13-文件媒体.md) |
| 应用服务 | ReviewEligibility、DisputeService、AppealService |
| 权威表 | reviews、disputes、appeals、evidence_grants、review_contexts、review_decisions、review_appeals、review_appeal_outcomes、dispute_contexts、dispute_statements、dispute_decisions、dispute_appeal_contexts、dispute_holds、dispute_copy_grants、dispute_copy_reads、dispute_refund_recommendations、refund_application_dispute_links、dispute_actions、dispute_copy_abandonments |
| 适用约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-014](../docs/02-表格化需求约束.md#CON-014)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-046](../docs/02-表格化需求约束.md#CON-046) |
| 核心规范 | [14-前端路由状态与接口集成.md](../../docs/技术开发/14-前端路由状态与接口集成.md) |

## 2. 控制接口归属

| 索引 | operationId | 方法/路径 | 任务 | scope | 事务/幂等 |
| --- | --- | --- | --- | --- | --- |
| INT-007 | createAppeal | POST /disputes/{dispute_id}/appeals | [DEV-49](../开发细则总表.md#DEV-49) | dispute:appeal | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-013 | createDispute | POST /disputes | [DEV-49](../开发细则总表.md#DEV-49) | dispute:create | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-027 | createReview | POST /orders/{order_id}/reviews | [DEV-50](../开发细则总表.md#DEV-50) | review:create | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-036 | getDispute | GET /disputes/{dispute_id} | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | READ_PROJECTION / 见权威契约 |
| INT-070 | recordDisputeDecision | POST /admin/disputes/{dispute_id}/decisions | [DEV-49](../开发细则总表.md#DEV-49) | admin:dispute | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-139 | getOrderReviews | GET /orders/{order_id}/reviews | [DEV-50](../开发细则总表.md#DEV-50) | review:read | READ_PROJECTION / 见权威契约 |
| INT-140 | getTradeReview | GET /reviews/{review_id} | [DEV-50](../开发细则总表.md#DEV-50) | review:read | READ_PROJECTION / 见权威契约 |
| INT-141 | getSellerReputation | GET /sellers/{seller_id}/reputation | [DEV-50](../开发细则总表.md#DEV-50) | market:read | READ_PROJECTION / 见权威契约 |
| INT-142 | createReviewAppeal | POST /reviews/{review_id}/appeals | [DEV-50](../开发细则总表.md#DEV-50) | review:appeal | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-143 | listReviewModerationQueue | GET /support/reviews | [DEV-50](../开发细则总表.md#DEV-50) | review:moderate | READ_PROJECTION / 见权威契约 |
| INT-144 | decideReviewModeration | POST /support/reviews/{review_id}/decisions | [DEV-50](../开发细则总表.md#DEV-50) | review:moderate | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-145 | getReviewHistory | GET /reviews/{review_id}/history | [DEV-50](../开发细则总表.md#DEV-50) | review:read | READ_PROJECTION / 见权威契约 |
| INT-146 | getDisputePolicy | GET /dispute-policy | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | READ_PROJECTION / 见权威契约 |
| INT-147 | listOrderDisputes | GET /orders/{order_id}/disputes | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | READ_PROJECTION / 见权威契约 |
| INT-148 | listDisputeQueue | GET /admin/disputes | [DEV-49](../开发细则总表.md#DEV-49) | admin:dispute | READ_PROJECTION / 见权威契约 |
| INT-149 | claimDisputeReview | POST /admin/disputes/{dispute_id}/claim | [DEV-49](../开发细则总表.md#DEV-49) | admin:dispute | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-150 | replyDispute | POST /disputes/{dispute_id}/statements | [DEV-49](../开发细则总表.md#DEV-49) | dispute:respond | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-151 | closeDispute | POST /disputes/{dispute_id}/close | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-152 | createDisputeCopy | POST /disputes/{dispute_id}/copies | [DEV-49](../开发细则总表.md#DEV-49) | dispute:evidence | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-153 | readDisputeCopy | GET /disputes/{dispute_id}/copies/{copy_id}/content | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | READ_PROJECTION / 见权威契约 |
| INT-154 | confirmDisputeCopyRead | POST /disputes/{dispute_id}/copies/{copy_id}/read-confirmations | [DEV-49](../开发细则总表.md#DEV-49) | admin:dispute | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-155 | revokeDisputeCopy | POST /disputes/{dispute_id}/copies/{copy_id}/revocations | [DEV-49](../开发细则总表.md#DEV-49) | dispute:evidence | TX-01_OR_MODULE_LOCAL / 必需稳定键 |
| INT-156 | getDisputeHistory | GET /disputes/{dispute_id}/history | [DEV-49](../开发细则总表.md#DEV-49) | dispute:read | READ_PROJECTION / 见权威契约 |
| INT-157 | recoverDisputeCopy | POST /disputes/{dispute_id}/copy-recoveries | [DEV-49](../开发细则总表.md#DEV-49) | dispute:evidence | TX-01_OR_MODULE_LOCAL / 见权威契约 |
| INT-158 | abandonDisputeCopy | POST /disputes/{dispute_id}/copy-abandonments | [DEV-49](../开发细则总表.md#DEV-49) | dispute:evidence | TX-01_OR_MODULE_LOCAL / 必需稳定键 |

[完整控制面、数据表与需求追踪](../docs/04-接口数据与需求追踪.md)；请求/响应 Schema 和响应码沿用既有 OpenAPI。

## 3. 开发任务与子项

<a id="DEV-49"></a>

### DEV-49 争议申诉与最小披露

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-16](MOD-16-售后与信誉.md) / 售后后端；实际负责人未分配 |
| 计划路径 | `dev/src/internal/support` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-04](../开发细则总表.md#DEV-04)、[DEV-14](../开发细则总表.md#DEV-14)、[DEV-19](../开发细则总表.md#DEV-19) |
| 需求/主验收 | P11-F21、P11-F39、P11-F40、P11-F46、P11-F50；P11-T21、P11-T39、P11-T40、P11-T46、P11-T50 |
| 实施目标 | 实现双方证据/责任/决定/申诉，争议hold与限时内容授权。 |
| 原完成证据 | 不索私钥/全量prompt；未知资金不凭客服按钮改成功，申诉保留旧决定。 |
| 门槛 | E12 |
| 控制操作 | createDispute、getDispute、createAppeal、recordDisputeDecision、getDisputePolicy、listOrderDisputes、listDisputeQueue、claimDisputeReview、replyDispute、closeDispute、createDisputeCopy、readDisputeCopy、confirmDisputeCopyRead、revokeDisputeCopy、getDisputeHistory、recoverDisputeCopy、abandonDisputeCopy |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-014](../docs/02-表格化需求约束.md#CON-014)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-046](../docs/02-表格化需求约束.md#CON-046) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-49.01 | 争议申请 | 本人真实订单、期限/责任/费用事实关联，不以截图代渠道事实 | 双方举证和错误主体拒绝 |
| DEV-49.02 | 最小披露 | 买方可选择坏包/字段/截图独立授权，不能强交全部正文钥 | 证据grant/撤销/到期访问 |
| DEV-49.03 | 处理与hold | 裁决/退款/卖家款暂缓分权，内容不可见时只裁可验证事项 | 理由/证据来源和资金关联记录 |
| DEV-49.04 | 申诉恢复 | 记录决定版本和申诉，不覆盖原事实/账证 | 申诉改判的追加记录与冲正 |

NB-R1需求增量：NB-R042；[正反向验收及契约缺口](../../docs/需求推进/NB-1.0/06-需求追踪与验收矩阵.md)。源码实施见进度登记，子场景仍未执行。

规范来源：[14-前端路由状态与接口集成.md](../../docs/技术开发/14-前端路由状态与接口集成.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)；[附录-供给端内核封装与替换规范.md](../../docs/技术开发/附录-供给端内核封装与替换规范.md)。

<a id="DEV-50"></a>

### DEV-50 评价信誉与反关联

| 字段 | 细则 |
| --- | --- |
| 模块/岗位 | [MOD-16](MOD-16-售后与信誉.md) / 售后后端；实际负责人未分配 |
| 计划路径 | `dev/src/internal/support` |
| 范围/状态 | CURRENT / DESIGN / NOT_EXECUTED |
| 依赖 | [DEV-08](../开发细则总表.md#DEV-08)、[DEV-19](../开发细则总表.md#DEV-19)、[DEV-49](../开发细则总表.md#DEV-49) |
| 需求/主验收 | P11-F07、P11-F29、P11-F30；P11-T07、P11-T29、P11-T30 |
| 实施目标 | 实现仅真实成交主体评价、关联/刷单信号和可申诉可解释限制。 |
| 原完成证据 | 测试/关联/退款交易分开统计；不能购买删差评或把长期包当收益保底。 |
| 门槛 | E13 |
| 控制操作 | createReview、getOrderReviews、getTradeReview、getSellerReputation、createReviewAppeal、listReviewModerationQueue、decideReviewModeration、getReviewHistory |
| 需求约束 | [CON-001](../docs/02-表格化需求约束.md#CON-001)、[CON-006](../docs/02-表格化需求约束.md#CON-006)、[CON-007](../docs/02-表格化需求约束.md#CON-007)、[CON-008](../docs/02-表格化需求约束.md#CON-008)、[CON-009](../docs/02-表格化需求约束.md#CON-009)、[CON-013](../docs/02-表格化需求约束.md#CON-013)、[CON-014](../docs/02-表格化需求约束.md#CON-014)、[CON-018](../docs/02-表格化需求约束.md#CON-018)、[CON-038](../docs/02-表格化需求约束.md#CON-038)、[CON-039](../docs/02-表格化需求约束.md#CON-039)、[CON-041](../docs/02-表格化需求约束.md#CON-041)、[CON-042](../docs/02-表格化需求约束.md#CON-042)、[CON-043](../docs/02-表格化需求约束.md#CON-043)、[CON-046](../docs/02-表格化需求约束.md#CON-046) |
| 统一交付 | 适用 CHK-01—08；不适用项注明理由；证据规则见 DOC-06 |

| 子项编号 | 开发项 | 实现要求与失败边界 | 交付/证据 |
| --- | --- | --- | --- |
| DEV-50.01 | 评价资格 | 只对真实成交双方开放，一单去重，退款关系按规则处理 | 未成交/冒名/重复评价拒绝 |
| DEV-50.02 | 信誉投影 | 展示可解释服务维度，设备/模式证据与主观评价区分 | 样本/异常值/状态投影测试 |
| DEV-50.03 | 反关联信号 | 识别关联成交/刷单信号，不假造机器学习结论 | 规则来源与人工复核路径 |
| DEV-50.04 | 申诉和治理 | 限制可解释可申诉，不付费删差评或改历史成交 | 评价纠纷/撤限和审计记录 |

规范来源：[14-前端路由状态与接口集成.md](../../docs/技术开发/14-前端路由状态与接口集成.md)；[21-开发任务分解与需求追踪.md](../../docs/技术开发/21-开发任务分解与需求追踪.md)；[18-测试工程与故障验证.md](../../docs/技术开发/18-测试工程与故障验证.md)；[附录-本轮范围与端侧选型修订.md](../../docs/技术开发/附录-本轮范围与端侧选型修订.md)。

## 4. 需求与主验收覆盖

| 需求/主验收 | 功能 | 优先级/范围 | 关联任务 |
| --- | --- | --- | --- |
| P11-F07 / P11-T07 | C2C能力市场、卖家选择与预检 | P0 / CURRENT | [DEV-08](../开发细则总表.md#DEV-08)、[DEV-09](../开发细则总表.md#DEV-09)、[DEV-45](../开发细则总表.md#DEV-45)、[DEV-50](../开发细则总表.md#DEV-50) |
| P11-F21 / P11-T21 | 买卖双方争议、责任与申诉 | P0 / CURRENT | [DEV-48](../开发细则总表.md#DEV-48)、[DEV-49](../开发细则总表.md#DEV-49) |
| P11-F29 / P11-T29 | C2C基础信誉、评价与反串通 | P0 / CURRENT | [DEV-08](../开发细则总表.md#DEV-08)、[DEV-46](../开发细则总表.md#DEV-46)、[DEV-50](../开发细则总表.md#DEV-50) |
| P11-F30 / P11-T30 | 用户之间长期预订与能力包 | P2-AUTH / CURRENT | [DEV-10](../开发细则总表.md#DEV-10)、[DEV-15](../开发细则总表.md#DEV-15)、[DEV-50](../开发细则总表.md#DEV-50)、[DEV-56](../开发细则总表.md#DEV-56) |
| P11-F39 / P11-T39 | 加密接受与C2C风险分担 | P0 / CURRENT | [DEV-19](../开发细则总表.md#DEV-19)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-39](../开发细则总表.md#DEV-39)、[DEV-45](../开发细则总表.md#DEV-45)、[DEV-49](../开发细则总表.md#DEV-49) |
| P11-F40 / P11-T40 | 加密内容治理与能力限制 | P0 / CURRENT | [DEV-04](../开发细则总表.md#DEV-04)、[DEV-31](../开发细则总表.md#DEV-31)、[DEV-32](../开发细则总表.md#DEV-32)、[DEV-49](../开发细则总表.md#DEV-49)、[DEV-52](../开发细则总表.md#DEV-52)、[DEV-53](../开发细则总表.md#DEV-53) |
| P11-F46 / P11-T46 | 租赁故障、早退和退款 | P0 / CURRENT | [DEV-14](../开发细则总表.md#DEV-14)、[DEV-34](../开发细则总表.md#DEV-34)、[DEV-35](../开发细则总表.md#DEV-35)、[DEV-36](../开发细则总表.md#DEV-36)、[DEV-49](../开发细则总表.md#DEV-49) |
| P11-F50 / P11-T50 | 明文访问分权与授权排障 | P0 / CURRENT | [DEV-03](../开发细则总表.md#DEV-03)、[DEV-04](../开发细则总表.md#DEV-04)、[DEV-48](../开发细则总表.md#DEV-48)、[DEV-49](../开发细则总表.md#DEV-49)、[DEV-53](../开发细则总表.md#DEV-53) |

## 5. 完成规则

适用 CHK-01—08，分别提交实现、失败恢复、权限/幂等和真实证据。模块代码完成不意味着对应组合可售；无证据的引擎、许可、隐私档位、支付资格保持关闭。[验收交付规则](../docs/06-验收交付与证据规则.md)。
