# Original C2C Machine Pay boundaries / 原支付边界

`CODE_FIRST / SOURCE_ONLY_UNVERIFIED`. This package contains an actual RSA2
precreate/verify adapter, strict original Payment-Proof handling, AES-GCM proof
recovery, a native ciphertext-only artifact store, bounded A402 responses and
payment/refund/reconciliation domain rules. All new tests remain source only.

Seller/app/service/authority/environment and both public-key fingerprints are
independently configured. Precreation is PENDING, never paid. Verification
requires the signed original node, active=true, exact original trade/amount and
out_trade_no. Unknown operations retain the original number and obligations.
There is no automatic retry, implicit refund/capture/settlement API, wallet,
platform merchant substitution or engine/GPU execution grant.

The native Machine source now includes DB intent/outbox transactions, complete
signed-envelope encryption and same-transaction receipt/payment persistence,
encrypted original-proof QUERY/jobs, and a dedicated recovery processor. Proof
and receipt keyrings must use different key material. Forward016 and these test
definitions have not been compiled, migrated or executed. The optional native
file artifact store is not the Machine service's transactional proof store.

PH now adds source wiring for an explicit rooted host registry, independent
secrets/keyrings, API create/get handlers and a dedicated original-proof worker.
None has been built or run. SDK/PayLauncher, uniquely usable funds and order
admission, full refund/payout/commission/reconciliation capabilities, paid
renewal and actual secret/qualification evidence remain **not complete**.
No actual merchant, channel, funds or SDK qualification has been established;
charging remains closed. See the PH annex for current scope and remaining work.

完整 MP-001—040、使用顺序、当前官方字段、秘密持有与恢复、资金/退款限制及全部后续
接线见[技术附录](../../../../docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md)。
代码、实际依赖接线和测试源码全部齐备后，统一开展编译、测试、调试和真实组合验收。

## R026 MP-001—040 原支付边界与凭证恢复源码 / Original-payment boundaries and recovery source

R026新增[MP-001—040](../../../../docs/技术开发/附录-MachinePay原支付边界与凭证恢复源码.md)：实际个人seller原支付范围/双公钥pin、原生RSA2 precreate/verify及有界A402、严格原Payment-Proof/AES-GCM/原生密文工件、付款单调/迟到实付/资金资格/退款累计和原范围对账源码。49项新测试定义全部未编译/运行；合成签名夹具已按固定标准库的双结果接口修正惰性初始化。平台支付事务/同事务outbox/唯一消费/已核原签名回包归档/秘密与授权注册撤销、本人HTTP/SDK/PayLauncher、独占宿主及持久原凭据恢复worker、真实退款/到账/佣金/对账单与可信usage/小时水位/账务仍待。尚无真实个人收单资格或渠道验收，不开放收费。全部56任务222子项开放；无SQL变更或迁移。完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PT-001—040 支付事务与原凭据恢复源码 / Original-payment transactions and recovery source

R026新增[PT-001—040](../../../../docs/技术开发/附录-MachinePay支付事务与原凭据恢复源码.md)：原个人卖家支付/PAY意图/上下文/outbox事务、独立审核四证/销售开关、提交后一次precreate、完整签名envelope与独立归档钥环、同事务receipt/payment/channel/outbox、原Proof密文/QUERY/专用job、原capability过滤/generation恢复与实际调用关闭源码。新增前向016/DATA072—074，当前源码98规划操作/74平台表/48控制HTTP；16项新测试定义未编译/运行，SQL未迁移。正式API/worker宿主/秘密注册轮换、本人HTTP/SDK/A402/PayLauncher、原可执行资金/退款/设备/截止准入、完整退款/到账/佣金/对账单/付费续租/可信计量接受账务与真实资格仍待。全部56任务222子项开放；完整生产代码/实际依赖接线/测试源码后统一验证，本次不是开发轮完成。

## R026 PH-001—040 原生支付宿主与本人接口 / Native payment host and owner HTTP source

R026新增[PH-001—040](../../../../docs/技术开发/附录-MachinePay原生宿主与本人支付接口源码.md)：原生显式注册/独立秘密/双钥环、有界文件与原scope、专用恢复和到期原退役宿主、实际join后关闭、既有本人支付create/get两个HTTP及正式API/worker入口源码。当前50控制HTTP/98规划/74平台表，无SQL变更；12项新测试定义及既有全部R026源码均未编译/运行。SDK/Proof/A402/实际PayLauncher、原资金唯一消费/当前退款设备截止准入、完整渠道退款到账佣金对账/续租/可信计量接受账务与真实资格仍待。全部56/222开放，完整生产代码/实际接线/测试源码后统一验证；本次不是开发轮完成。

## R026 GF-001—040 原订单资金分配与当前准入 / Original allocation and current admission source

R026新增[GF-001—040](../../../../docs/技术开发/附录-原订单资金唯一分配与当前准入源码.md)：原订单唯一资金分配DATA075/前向017、原验签后独立元任务和原子READY/outbox、当前主体四证/gate/退款/期限及路由/小时租赁/密钥三消费者源码。当前50控制HTTP/98规划/75平台表；14项新增测试定义未编译/运行，017未迁移。当前仅显式零费用档；旧正向付款标记夹具升级、SDK/Proof/A402/实际PayLauncher、完整费用退款到账佣金对账/付费续租/可信计量接受账务和真实资格仍待。全部56任务222子项开放，完整生产代码/实际依赖接线/测试源码后集中验证；本次不是整轮完成。

## R026 CK-001—040 原付款挑战与双端恢复 / Original checkout challenge and recovery source

R026新增[CK-001—040](../../../../docs/技术开发/附录-原订单付款挑战与双端恢复源码.md)：原卖家当前付款选项、原订单唯一付款查找、原402挑战、单Proof头提交/恢复五接口，React/Taro与React/Vite原订单付款页、安全元数据journal和会话代次隔离源码。当前55控制HTTP/103规划/124 schema/75平台表；26项新增测试定义未编译/运行，无SQL变更或迁移。真实获准PayLauncher/小程序付款能力、SDK付款前原买方授权及数据面重试、跨端回调恢复、完整费用退款到账佣金对账/付费续租/可信计量接受账务、旧正向夹具与真实资格仍待。当前端未安装获准PayLauncher，付款唤起按钮保持关闭。历史截图/GIF不能证明本次新页面；按全量代码后集中验证要求暂未重录。全部56任务222子项开放，本次不是整轮完成。

## R026 RF-001—040 原退款适配与加密归档 / Original refund adapter and encrypted archive source

R026新增[RF-001—040](../../../../docs/技术开发/附录-原退款协议与渠道恢复源码.md)：独立条件原退款profile/原意图、原生RSA2退款及原号查询、提交前UNKNOWN/3秒提交及10秒查询准备/generation/成功保持、完整原签名回执AES-GCM归档源码。refund_fee按整笔累计额处理，签名提交本身不能确认本次部分退款；原号查询完整归属及明确成功才记金融事实。32项新增测试定义未编译/运行，103规划/124 schema/75平台表/55控制HTTP不变，无SQL变更/迁移。默认Machine Pay仍仅precreate/verify；真实原交易退款资格、持久累计锁/提交水位/任务、退款host/worker/HTTP和完整费用/佣金/到账/对账链继续待补。CK真实PayLauncher与SDK付款前授权/数据面恢复、GF031旧正向夹具及全56任务222子项继续开放。先完整源码/实际接线/测试源码，再集中验证和重录媒体；本次不是开发轮完成。

## R026 RT-001—040 原退款事务与宿主恢复 / Original refund transactions and native host recovery source

R026新增[RT-001—040](../../../../docs/技术开发/附录-原退款持久事务与宿主恢复源码.md)：原退款服务/独立当前未消费价款审批、原实付解密后RSA重验、执行清理/预算/累计守恒、同事务原退款意图/渠道/job/outbox/幂等和提交前UNKNOWN、原号恢复/双代次及原生宿主可选配置源码。新增018及DATA076/077，当前103规划/124 schema/77平台表/55控制HTTP；23项新测试定义未编译/运行，018未迁移。当前未消费价款分支不代替完整含费/已赚取价款冲销/佣金/续租/到账对账；公开退款API、审批工作台/双端售后、独立复核重试、真实原交易资格及CK/GF等仍待。全部56任务222子项开放；先完整生产源码/实际接线/测试源码，再集中验证和重录媒体。本次不是开发轮完成。

## R026 RA-001—040 退款申请与双端审核 / Refund applications and independent review source

R026新增[RA-001—040](../../../../docs/技术开发/附录-退款申请独立审核与双端售后源码.md)：原买家申请/双方查询、当前独立金融审核和原退款同事务批准、拒绝/协调撤销、七项控制HTTP/同原生宿主、Taro/React售后与Web审核台、安全原请求恢复和会话代次源码。019/DATA078仅源码，当前108规划/128 schema/78平台表/62控制HTTP；32项新测试定义未编译/运行，019未迁移。申请不是批准/渠道结果；完整费用冲销/佣金/续租/到账结算对账、独立复核重试/历史导入、完整争议举证/运营生命周期、CK/GF与真实资格仍待。全部56任务222子项开放，先全部生产源码/实际接线/测试源码，再集中验证和重录媒体；本次不是整轮完成。

## R026 SF-001—060 原卖家收益与渠道核对 / Original seller finance source

R026新增[SF-001—060](../../../../docs/技术开发/附录-原卖家收益与渠道核对源码.md)：SF新增原买方明确结束/原截止空闲关闭、正额接受及独立计量资格/原付款与退款完整签名重验、未消费原退款追加平衡镜像、三人分权批次、独立原收款查询和条件分账适配、原号有界恢复与完整AEAD回执、十四HTTP同宿主及React/Taro原单收益和Web财务台源码。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径；029/DATA112—120仅源码未迁移。直收不再次付款；沙箱/正式、已接受服务/退款/原收款分别展示，不宣称钱包或银行卡到账。条件分账适配不开放带费新售，DEV40完整分账/带费退款/租赁和对账修复等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明正式授权、生产资金、银行卡到账或设备性能，无新截图/录屏。

R026 adds [SF-001–060](../../../../docs/技术开发/附录-原卖家收益与渠道核对源码.md): original buyer end-of-use or actual deadline/idle closure; positive accepted and independently metered sources; full original payment/refund signature re-verification; balanced unused-refund mirrors; and three different preparation, review and dispatch actors. Direct collection only queries the original Alipay seller receipt and never pays the seller twice. A separate original commission-sharing adapter distinguishes request acceptance from the single exact final detail; current new sales and batches remain direct/no-fee only. The royalty adapter does not authorize royalty collection, ordinary transfers or fee-bearing sales. Committed original dispatch watermarks, scoped bounded recovery, complete AEAD signed receipts, actual host cancellation/join and fourteen same-service HTTP handler sources connect the original workflow. React/Taro show original service/refund/net/channel amounts and sandbox labels; React/Vite provides the independent finance desk. Owner/control-origin journals and account epochs preserve original unknown commands without private financial or inference content. 39 new test definitions remain uncompiled/unexecuted; migration 029 and DATA112–120 are source only and unapplied. 166 planned controls / 226 schemas / 120 tables / 137 source control handlers, plus three platform and three local SDK paths. Internal earnings, original Alipay receipt, refunds and bank payout remain distinct; no wallet or bank-credit proof is claimed. Formal fee/royalty sales and refund contracts, earned-service reversals, rental final accounting and controlled reconciliation remain open, along with Sub2API, JNI/media, trusted pairing, independent E2E metering/acceptance, flow control and full recovery. All 56 tasks/222 steps remain unaccepted. The same CODE_FIRST round is incomplete; no compilation, tests, validators, migration, product runtime or new screenshot/recording was performed. DEV32 stays off without real proof; DEV55 remains deferred.
