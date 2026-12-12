# P11 v3.0机器可读设计契约

P11｜v3.0｜2026-10-29｜设计草案；没有已部署服务。仅检查结构不能证明SDK、签名、密码、状态、安全或资金正确。

| 文件 | 范围 |
| --- | --- |
| [控制面OpenAPI](openapi-control-v3.0.json) | 自有控制面：权限、请求响应、幂等、归属与错误。地址p11.invalid为保留占位 |
| [密文帧Schema](cipher-frame-v3.0.schema.json) | 认证上下文与密文外层；payload类型/终态在密文内，suite仍待冻结 |
| [事件信封Schema](event-envelope-v3.0.schema.json) | outbox事件、关联、版本和安全载荷；生产者权限另核 |
| [路由合同Schema](route-contract-v3.0.schema.json) | 标准请求之外绑定卖家/模式/预算的已确认路由 |
| [配置目录](config-catalog-v3.0.json) | CFG01—31设计初值、未定参数与默认关闭的证据门槛 |
| [虚构示例](examples-v3.0.json) | schema形状夹具；签名/密文不是真实有效报文，金额不代表价格 |

完整厂商模型/媒体API、OAuth登录、支付宝支付签名/回调和ComfyUI/LM Studio/LMA原生协议未被这份控制面取代；必须冻结实际版本并用官方规范/真实环境验证。未知个人渠道不以私有模拟接口冒充。

## 操作目录

| 方法 | 相对/v1/p11路径 | 用途 | 操作ID |
| --- | --- | --- | --- |
| GET | `/me` | 读取本人角色与安全权限摘要 | `getSelfProfile` |
| POST | `/me/consents` | 记录版本化明确同意 | `recordConsent` |
| POST | `/me/deletion-requests` | 申请内容删除及跟踪合法保留 | `createDeletionRequest` |
| POST | `/seller/applications` | 提交个人卖家资格 | `createSellerApplication` |
| GET | `/seller/profile` | 读取本人卖家档案 | `getSellerProfile` |
| POST | `/seller/exit` | 停新售并清理在途和合法尾款 | `requestSellerExit` |
| GET | `/seller/listings` | 读取本人挂牌 | `listOwnListings` |
| POST | `/seller/listings` | 创建本人未来挂牌 | `createListing` |
| GET | `/seller/listings/{listing_id}` | 读取本人挂牌详情 | `getOwnListing` |
| PATCH | `/seller/listings/{listing_id}` | 修改未来挂牌修订 | `updateFutureListing` |
| POST | `/seller/listings/{listing_id}/submit` | 提交挂牌审查 | `submitListing` |
| POST | `/seller/listings/{listing_id}/pause` | 停止该挂牌新售 | `pauseListing` |
| GET | `/seller/devices` | 读取本人设备 | `listOwnDevices` |
| POST | `/devices/pairing-intents` | 建立一次性设备配对 | `createPairingIntent` |
| POST | `/device-enrollments` | 消耗一次性配对凭据登记设备 | `enrollDevice` |
| GET | `/devices/{device_id}` | 读取本人或本设备状态 | `getDevice` |
| POST | `/devices/{device_id}/capabilities` | 提交本设备待审能力 | `registerCapability` |
| POST | `/devices/{device_id}/heartbeats` | 记录当前身份心跳 | `recordDeviceHeartbeat` |
| POST | `/devices/{device_id}/drain` | 停止设备新任务准入 | `drainDevice` |
| POST | `/devices/{device_id}/revoke` | 撤销设备执行身份 | `revokeDevice` |
| PATCH | `/devices/{device_id}/resource-policy` | 设置资源/时段及停止策略 | `updateResourcePolicy` |
| GET | `/services` | 查询已合格实际卖家供给 | `listServices` |
| GET | `/catalog` | 查询已审核模型/工作流/协议档位 | `listCatalogEntries` |
| GET | `/notifications` | 读取本人安全事件通知 | `listNotifications` |
| POST | `/quotes` | 生成实际卖家/模式不可变报价 | `createQuote` |
| GET | `/quotes/{quote_id}` | 查询本人报价 | `getQuote` |
| GET | `/orders` | 按本人买卖角色查询订单 | `listOrders` |
| POST | `/orders` | 确认披露并消耗报价建业务单 | `createOrder` |
| GET | `/orders/{order_id}` | 查询本人不可变合同与独立状态 | `getOrder` |
| GET | `/orders/{order_id}/bill` | 查询本人可重算分账账单 | `getOrderBill` |
| POST | `/orders/{order_id}/payment-intents` | 按获准个人渠道创建支付意向 | `createPaymentIntent` |
| GET | `/payments/{payment_id}` | 查询原支付而非重复创建 | `getPayment` |
| GET | `/orders/{order_id}/payment-options` | 核对原卖家当前可选付款方式 | `listOrderPaymentOptions` |
| GET | `/orders/{order_id}/payment` | 查找本人原订单唯一付款 | `getOrderPayment` |
| GET | `/payments/{payment_id}/challenge` | 读取本人原付款402挑战 | `getPaymentChallenge` |
| POST | `/payments/{payment_id}/proofs` | 提交本人原付款单一凭据头 | `submitMachinePaymentProof` |
| GET | `/payments/{payment_id}/proof-recovery` | 读取原付款最新凭据恢复元数据 | `getMachinePaymentRecovery` |
| POST | `/assets` | 登记有界单对象传输 | `registerAsset` |
| GET | `/assets/{asset_id}` | 读取本人对象元数据和合法授权引用 | `getAsset` |
| POST | `/assets/{asset_id}/complete` | 完成并核验上传manifest | `completeAsset` |
| POST | `/assets/{asset_id}/transfer-grants` | 签发本人单对象有界传输授权 | `createAssetTransferGrant` |
| POST | `/jobs` | 绑定本人订单和输入申请执行 | `createJob` |
| GET | `/jobs/{job_id}` | 查询当前任务状态 | `getJob` |
| POST | `/jobs/{job_id}/cancel` | 幂等取消并与接受状态竞争 | `cancelJob` |
| GET | `/jobs/{job_id}/results` | 读取有领取权益的正式结果 | `listResults` |
| POST | `/encryption-intents` | 绑定买方信任的接收端 | `createEncryptionIntent` |
| POST | `/recipients` | 登记本人网关内容接收公钥 | `registerRecipient` |
| GET | `/recipients/{recipient_id}` | 按合法意向范围读取端点公钥与信任材料 | `getRecipient` |
| POST | `/recipients/{recipient_id}/rotations` | 记录有证据公钥轮换供买方重新验证 | `createRecipientRotation` |
| POST | `/recipients/{recipient_id}/revoke` | 撤销本人接收端并停止新放钥 | `revokeRecipient` |
| POST | `/recipients/{recipient_id}/attestation-challenges` | 生成有界证明挑战 | `createAttestationChallenge` |
| GET | `/recipients/{recipient_id}/evidence` | 读取与挑战绑定的原始证明引用 | `getAttestationEvidence` |
| POST | `/jobs/{job_id}/envelopes` | 当前attempt绑定密钥封装引用 | `registerEnvelope` |
| POST | `/jobs/{job_id}/receipts` | 验证买方接受/拒绝回执 | `recordBuyerReceipt` |
| POST | `/cipher/channels` | 签发限scope密文通道引用 | `createCipherChannel` |
| POST | `/rental-sessions` | 按指定设备/合同申请租赁 | `createRentalSession` |
| POST | `/runner/rental-sessions/{session_id}/control` | 原签名设备核对最长45秒的原租赁控制权 | `confirmRentalControl` |
| GET | `/runner/rental-sessions/{session_id}/access-grants/{grant_id}` | 原设备独立读取原DB授权摘要及上下文 | `getRentalGrantExpectation` |
| POST | `/runner/rental-sessions/{session_id}/preparation` | 原签名设备领取原占位准备清单 | `claimRentalPreparation` |
| GET | `/rental-sessions/{session_id}` | 查询本人受控租赁 | `getRentalSession` |
| POST | `/rental-sessions/{session_id}/ready` | 买方确认就绪和预算后起表 | `confirmRentalReady` |
| POST | `/rental-sessions/{session_id}/device-ready` | 设备提交当前锁代次的准备证据 | `recordRentalDeviceReady` |
| POST | `/rental-sessions/{session_id}/renewals` | 明确确认新预算/期限续租 | `createRentalRenewal` |
| POST | `/rental-sessions/{session_id}/stop` | 停止起表并撤会话工作权 | `stopRentalSession` |
| POST | `/rental-sessions/{session_id}/availability` | recordRentalAvailability | `recordRentalAvailability` |
| GET | `/rental-sessions/{session_id}/availability` | listRentalAvailabilityCandidates | `listRentalAvailabilityCandidates` |
| POST | `/rental-sessions/{session_id}/exports` | 导出本会话合法产物 | `createRentalExport` |
| POST | `/rental-sessions/{session_id}/cleanup` | recordRentalCleanup | `recordRentalCleanup` |
| GET | `/rental-sessions/{session_id}/cleanup` | getRentalCleanup | `getRentalCleanup` |
| POST | `/rental-sessions/{session_id}/access-grants` | 签发不超已确认期限的会话受控权限 | `createRentalAccessGrant` |
| GET | `/rental-sessions/{session_id}/statement` | getRentalMeterStatement | `getRentalMeterStatement` |
| GET | `/route-contracts` | 读取本人已确认调用路由 | `listRouteContracts` |
| POST | `/route-contracts` | 冻结实际卖家/模式与自动调用授权 | `createRouteContract` |
| GET | `/route-contracts/{route_id}` | 查询路由授权及剩余预算 | `getRouteContract` |
| GET | `/api-keys` | 只读key指纹及scope | `listApiKeys` |
| POST | `/api-keys` | 创建有限授权key且只首次显示secret | `createApiKey` |
| DELETE | `/api-keys/{key_id}` | 撤销本人key | `revokeApiKey` |
| POST | `/orders/{order_id}/refunds` | 申请原单合同内退款 | `createRefund` |
| GET | `/orders/{order_id}/refunds` | 原买卖双方分页查看售后申请 | `listOrderRefunds` |
| GET | `/refunds/{refund_id}` | 查询原退款请求状态 | `getRefund` |
| GET | `/seller/settlements` | listOwnSettlements | `listOwnSettlements` |
| GET | `/settlements/{settlement_id}` | getSettlement | `getSettlement` |
| POST | `/orders/{order_id}/reviews` | createReview | `createReview` |
| GET | `/orders/{order_id}/reviews` | getOrderReviews | `getOrderReviews` |
| POST | `/disputes` | createDispute | `createDispute` |
| GET | `/disputes/{dispute_id}` | getDispute | `getDispute` |
| POST | `/disputes/{dispute_id}/appeals` | createAppeal | `createAppeal` |
| POST | `/runner/leases/claim` | 本设备领取当前签名执行租约 | `claimLease` |
| GET | `/runner/leases/{lease_id}/manifest` | 原签名设备读取原租约执行清单 | `getExecutionManifest` |
| GET | `/runner/leases/{lease_id}/input` | 原签名设备读取原始有界文本输入 | `getExecutionInput` |
| POST | `/runner/attempts/{attempt_id}/progress` | 提交当前attempt的progress证据 | `recordAttemptProgress` |
| POST | `/runner/attempts/{attempt_id}/deliveries` | 提交当前attempt的deliveries证据 | `registerAttemptDelivery` |
| POST | `/runner/attempts/{attempt_id}/usage` | 提交当前attempt的usage证据 | `recordAttemptUsage` |
| POST | `/runner/attempts/{attempt_id}/cleanup` | 提交当前attempt的cleanup证据 | `recordAttemptCleanup` |
| POST | `/admin/evidence` | 提交限权审核证据与决定 | `registerReviewedEvidence` |
| POST | `/admin/releases` | 证据齐全才发布具体组合 | `createCapabilityRelease` |
| POST | `/admin/disputes/{dispute_id}/decisions` | recordDisputeDecision | `recordDisputeDecision` |
| PATCH | `/admin/feature-gates` | 按scope停新售或引用批准版本开放 | `updateFeatureGate` |
| POST | `/admin/settlement-batches` | createSettlementBatch | `createSettlementBatch` |
| GET | `/admin/settlement-batches` | listSettlementBatchQueue | `listSettlementBatchQueue` |
| GET | `/admin/settlement-batches/{batch_id}` | getSettlementBatch | `getSettlementBatch` |
| POST | `/admin/settlement-batches/{batch_id}/approve` | approveSettlementBatch | `approveSettlementBatch` |
| POST | `/admin/settlement-batches/{batch_id}/submit` | submitSettlementBatch | `submitSettlementBatch` |
| GET | `/admin/audit-events` | 限权查询无正文审计元数据 | `listAuditEvents` |
| POST | `/auth/challenges` | 创建限时一次性登录绑定 | `createAuthChallenge` |
| POST | `/auth/sessions` | 核验授权码并签发有限会话 | `createUserSession` |
| GET | `/auth/session` | 读取本人会话及浏览器CSRF值 | `getCurrentSession` |
| DELETE | `/auth/session` | 撤销当前会话并提升用户版本 | `revokeUserSession` |
| GET | `/finance/refund-reviews` | 独立金融审核人分页读取售后队列 | `listRefundReviews` |
| GET | `/finance/refund-reviews/{refund_id}` | 独立金融审核人核对原合同与安全资金元数据 | `getRefundReview` |
| POST | `/finance/refund-reviews/{refund_id}/decisions` | 独立批准或拒绝原退款申请 | `decideRefundReview` |
| POST | `/finance/refund-reviews/{refund_id}/revocations` | 撤销批准且保留已提交或未知金融义务 | `revokeRefundReview` |
| POST | `/runner/attempts/{attempt_id}/content/begin` | beginOriginalResultContent | `beginOriginalResultContent` |
| POST | `/runner/attempts/{attempt_id}/content/chunks` | putOriginalResultChunk | `putOriginalResultChunk` |
| POST | `/runner/attempts/{attempt_id}/content/seal` | sealOriginalResultContent | `sealOriginalResultContent` |
| POST | `/jobs/{job_id}/results/{delivery_id}/read-grants` | createOriginalResultReadGrant | `createOriginalResultReadGrant` |
| GET | `/result-content/{delivery_id}/manifest` | getOriginalResultContent | `getOriginalResultContent` |
| GET | `/result-content/{delivery_id}/chunks/{chunk_index}` | getOriginalResultChunk | `getOriginalResultChunk` |
| GET | `/runner/attempts/{attempt_id}/content/{delivery_id}/status` | getOriginalResultUploadStatus | `getOriginalResultUploadStatus` |
| POST | `/endpoint-bundles` | registerEndpointBundle | `registerEndpointBundle` |
| GET | `/endpoint-bundles` | listOwnEndpointBundles | `listOwnEndpointBundles` |
| GET | `/endpoint-bundles/{recipient_id}` | getOwnEndpointBundle | `getOwnEndpointBundle` |
| POST | `/endpoint-bundles/{recipient_id}/rotations` | rotateEndpointBundle | `rotateEndpointBundle` |
| POST | `/endpoint-bundles/{recipient_id}/revoke` | revokeEndpointBundle | `revokeEndpointBundle` |
| GET | `/orders/{order_id}/endpoint-bundles/{recipient_id}` | getOrderEndpointBundle | `getOrderEndpointBundle` |
| POST | `/orders/{order_id}/blind-calls` | prepareOriginalBlindCall | `prepareOriginalBlindCall` |
| GET | `/blind-calls/{call_id}` | getOriginalBlindCall | `getOriginalBlindCall` |
| POST | `/blind-calls/{call_id}/objects` | authorizeOriginalBlindObject | `authorizeOriginalBlindObject` |
| GET | `/blind-calls/{call_id}/objects/{object_id}` | getOriginalBlindObject | `getOriginalBlindObject` |
| POST | `/blind-calls/{call_id}/objects/{object_id}/begin` | beginOriginalBlindObject | `beginOriginalBlindObject` |
| POST | `/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}` | putOriginalBlindChunk | `putOriginalBlindChunk` |
| GET | `/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}` | getOriginalBlindChunk | `getOriginalBlindChunk` |
| POST | `/blind-calls/{call_id}/objects/{object_id}/seal` | sealOriginalBlindObject | `sealOriginalBlindObject` |
| POST | `/blind-calls/{call_id}/revoke` | revokeOriginalBlindCall | `revokeOriginalBlindCall` |
| POST | `/blind-calls/{call_id}/execution` | issueOriginalBlindExecution | `issueOriginalBlindExecution` |
| GET | `/blind-calls/{call_id}/execution` | getOriginalBlindExecution | `getOriginalBlindExecution` |
| POST | `/runner/blind-leases/claim` | claimOriginalBlindExecution | `claimOriginalBlindExecution` |
| POST | `/runner/blind-leases/{lease_id}/reports` | reportOriginalBlindExecution | `reportOriginalBlindExecution` |
| POST | `/blind-calls/{call_id}/delivery` | reserveOriginalBlindDelivery | `reserveOriginalBlindDelivery` |
| GET | `/blind-calls/{call_id}/delivery` | getOriginalBlindDelivery | `getOriginalBlindDelivery` |
| POST | `/blind-calls/{call_id}/delivery/receipt` | recordOriginalBlindReadReceipt | `recordOriginalBlindReadReceipt` |
| GET | `/blind-calls/{call_id}/execution/evidence` | Read retained original E2E issuance evidence | `getOriginalBlindExecutionEvidence` |
| GET | `/reviews/{review_id}` | getTradeReview | `getTradeReview` |
| GET | `/sellers/{seller_id}/reputation` | getSellerReputation | `getSellerReputation` |
| POST | `/reviews/{review_id}/appeals` | createReviewAppeal | `createReviewAppeal` |
| GET | `/support/reviews` | listReviewModerationQueue | `listReviewModerationQueue` |
| POST | `/support/reviews/{review_id}/decisions` | decideReviewModeration | `decideReviewModeration` |
| GET | `/reviews/{review_id}/history` | getReviewHistory | `getReviewHistory` |
| GET | `/dispute-policy` | getDisputePolicy | `getDisputePolicy` |
| GET | `/orders/{order_id}/disputes` | listOrderDisputes | `listOrderDisputes` |
| GET | `/admin/disputes` | listDisputeQueue | `listDisputeQueue` |
| POST | `/admin/disputes/{dispute_id}/claim` | claimDisputeReview | `claimDisputeReview` |
| POST | `/disputes/{dispute_id}/statements` | replyDispute | `replyDispute` |
| POST | `/disputes/{dispute_id}/close` | closeDispute | `closeDispute` |
| POST | `/disputes/{dispute_id}/copies` | createDisputeCopy | `createDisputeCopy` |
| GET | `/disputes/{dispute_id}/copies/{copy_id}/content` | readDisputeCopy | `readDisputeCopy` |
| POST | `/disputes/{dispute_id}/copies/{copy_id}/read-confirmations` | confirmDisputeCopyRead | `confirmDisputeCopyRead` |
| POST | `/disputes/{dispute_id}/copies/{copy_id}/revocations` | revokeDisputeCopy | `revokeDisputeCopy` |
| GET | `/disputes/{dispute_id}/history` | getDisputeHistory | `getDisputeHistory` |
| POST | `/disputes/{dispute_id}/copy-recoveries` | recoverDisputeCopy | `recoverDisputeCopy` |
| POST | `/disputes/{dispute_id}/copy-abandonments` | abandonDisputeCopy | `abandonDisputeCopy` |
| POST | `/orders/{order_id}/finance-close` | closeSellerFinanceOrder | `closeSellerFinanceOrder` |
| GET | `/orders/{order_id}/seller-finance` | getOrderSellerFinance | `getOrderSellerFinance` |
| GET | `/admin/settlement-routes` | listSellerFinanceRoutes | `listSellerFinanceRoutes` |
| POST | `/admin/settlement-batches/{batch_id}/query` | querySettlementBatch | `querySettlementBatch` |
| GET | `/settlement-batches/{batch_id}/history` | getSellerFinanceHistory | `getSellerFinanceHistory` |
| GET | `/settlement-batches/{batch_id}/items` | getSellerFinanceItems | `getSellerFinanceItems` |
| GET | `/settlement-batches/{batch_id}/issues` | getSellerFinanceIssues | `getSellerFinanceIssues` |
| POST | `/rental-sessions/{session_id}/cleanup/confirm` | confirmRentalCleanup | `confirmRentalCleanup` |
| GET | `/runner/rental-sessions/{session_id}/cleanup-context` | getRentalCleanupContext | `getRentalCleanupContext` |
| POST | `/rental-sessions/{session_id}/cleanup/inspections` | submitRentalCleanupInspection | `submitRentalCleanupInspection` |
| GET | `/rental-sessions/{session_id}/cleanup/inspections` | listRentalCleanupInspections | `listRentalCleanupInspections` |
| GET | `/admin/rental-cleanup-inspections/{inspection_id}` | getRentalCleanupInspection | `getRentalCleanupInspection` |
| POST | `/admin/rental-cleanup-inspections/{inspection_id}/review` | reviewRentalCleanupInspection | `reviewRentalCleanupInspection` |
| POST | `/admin/rental-cleanup-inspections/{inspection_id}/revoke` | revokeRentalCleanupInspection | `revokeRentalCleanupInspection` |
| GET | `/rental-sessions/{session_id}/cleanup/inspection-sources` | listRentalCleanupInspectionSources | `listRentalCleanupInspectionSources` |
| POST | `/admin/rental-cleanup-inspection-sources/{source_digest}/revoke` | revokeRentalCleanupInspectionSource | `revokeRentalCleanupInspectionSource` |
| POST | `/rental-sessions/{session_id}/readiness/challenges` | createRentalReadinessChallenge | `createRentalReadinessChallenge` |
| POST | `/rental-sessions/{session_id}/readiness/observations` | submitRentalReadinessObservation | `submitRentalReadinessObservation` |
| GET | `/rental-sessions/{session_id}/readiness/observations` | listRentalReadinessObservations | `listRentalReadinessObservations` |
| GET | `/rental-sessions/{session_id}/readiness/observations/{observation_id}` | getRentalReadinessObservation | `getRentalReadinessObservation` |
| POST | `/admin/rental-readiness-observations/{observation_id}/review` | reviewRentalReadinessObservation | `reviewRentalReadinessObservation` |
| POST | `/admin/rental-readiness-observations/{observation_id}/revoke` | revokeRentalReadinessObservation | `revokeRentalReadinessObservation` |
| GET | `/rental-sessions/{session_id}/readiness/sources` | listRentalReadinessSources | `listRentalReadinessSources` |
| POST | `/admin/rental-readiness-sources/{source_digest}/revoke` | revokeRentalReadinessSource | `revokeRentalReadinessSource` |
| GET | `/rental-sessions/{session_id}/availability/{interval_id}` | getRentalAvailabilityCandidate | `getRentalAvailabilityCandidate` |
| POST | `/rental-sessions/{session_id}/interval-meter-sources/applications` | applyRentalIntervalMeterSource | `applyRentalIntervalMeterSource` |
| GET | `/rental-sessions/{session_id}/interval-meter-sources/{source_digest}` | getRentalIntervalMeterSourceApplication | `getRentalIntervalMeterSourceApplication` |
| GET | `/rental-sessions/{session_id}/interval-meter-sources` | listRentalIntervalMeterSources | `listRentalIntervalMeterSources` |
| POST | `/admin/rental-interval-meter-sources/{source_digest}/review` | reviewRentalIntervalMeterSource | `reviewRentalIntervalMeterSource` |
| POST | `/admin/rental-interval-meter-sources/{source_digest}/revoke` | revokeRentalIntervalMeterSource | `revokeRentalIntervalMeterSource` |
| POST | `/rental-sessions/{session_id}/interval-verifications` | submitRentalIntervalVerification | `submitRentalIntervalVerification` |
| GET | `/rental-sessions/{session_id}/interval-verifications` | listRentalIntervalVerifications | `listRentalIntervalVerifications` |
| GET | `/rental-sessions/{session_id}/interval-verifications/{verification_id}` | getRentalIntervalVerification | `getRentalIntervalVerification` |
| POST | `/admin/rental-interval-verifications/{verification_id}/review` | reviewRentalIntervalVerification | `reviewRentalIntervalVerification` |
| POST | `/admin/rental-interval-verifications/{verification_id}/revoke` | revokeRentalIntervalVerification | `revokeRentalIntervalVerification` |
| GET | `/rental-sessions/{session_id}/verified-availability` | getRentalVerifiedAvailability | `getRentalVerifiedAvailability` |
| POST | `/rental-sessions/{session_id}/meter-calculations` | calculateRentalMeterStatement | `calculateRentalMeterStatement` |
| GET | `/rental-sessions/{session_id}/meter-calculations/{calculation_id}` | getRentalMeterCalculation | `getRentalMeterCalculation` |
| GET | `/rental-sessions/{session_id}/meter-calculations/{calculation_id}/items` | listRentalMeterCalculationItems | `listRentalMeterCalculationItems` |
| POST | `/rental-sessions/{session_id}/meter-decision` | decideRentalMeterStatement | `decideRentalMeterStatement` |
| GET | `/rental-sessions/{session_id}/gaps` | listRentalGapContexts | `listRentalGapContexts` |
| POST | `/rental-sessions/{session_id}/gap-verifications` | submitRentalGapVerification | `submitRentalGapVerification` |
| GET | `/rental-sessions/{session_id}/gap-verifications` | listRentalGapVerifications | `listRentalGapVerifications` |
| GET | `/rental-sessions/{session_id}/gap-verifications/{verification_id}` | getRentalGapVerification | `getRentalGapVerification` |
| POST | `/admin/rental-gap-verifications/{verification_id}/review` | reviewRentalGapVerification | `reviewRentalGapVerification` |
| POST | `/admin/rental-gap-verifications/{verification_id}/revoke` | revokeRentalGapVerification | `revokeRentalGapVerification` |
| GET | `/rental-sessions/{session_id}/meter-calculations/{calculation_id}/gaps` | listRentalMeterCalculationGaps | `listRentalMeterCalculationGaps` |

## 实施前必须验证的语义

对象归属、合同/价版不变、当前fencing_token、容量互斥、状态竞争、资金资格/未知先查、证据有效、签名真实性、完整终块和清理后解锁均非JSON Schema能自动证明。禁止把结构合格当作允许付款或放钥。

E2E先生成INPUT_PENDING/PREPARED上下文用于绑定attempt/token，再加密上传和提交封装；此时无执行权且不锁GPU。资金、输入/封装、端点身份和资源准入全部满足后才签ISSUED租约。换端先换上下文并由买方核验重封。

[详细接口事件规则](../10-接口事件与错误契约.md)；[需求逐项规格](../15-需求逐项实施规格.md)；[配置与外部证据](../14-决策记录配置与待验证事项.md)。
