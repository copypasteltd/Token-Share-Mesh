# Shared frontend / 共享前端

This package contains the implemented **control UI subset**, not an inference gateway. React/Taro Alipay pages and React/Vite Web share validated HTTP DTOs, exact BigInt price previews, auth transports, an owner-partitioned pending-command journal and an asynchronous view model. The server's immutable contract remains authoritative. No prompts, inference results, payment credentials or decryption keys are collected here.

本目录为两端共享控制逻辑；小程序优先，Web同合同。计价只为小时、输入/输出分别M token；资源明确个人卖家和具体型号。端对端服务在可信本地网关配对完成前保持关闭。当前实际建单只到WAITING_PAYMENT，不付款、不计时、不执行设备。

Run from the repository root / 从仓库根执行（原生Node22.14.0、npm10.9.2）：

```powershell
python -X utf8 dev/tools/前端开发.py bootstrap
python -X utf8 dev/tools/前端开发.py check
python -X utf8 dev/tools/前端开发.py test
python -X utf8 dev/tools/前端开发.py build
```

The wrapper stages these tracked sources in `runtime/frontend/workspace`; all dependencies/cache/builds remain under `runtime/`. `bootstrap` uses the committed lockfile with install scripts disabled. `lock` is an explicit dependency-update action. Individual `alipay`, `h5`, `web` commands are available. Build outputs: `runtime/frontend/builds/miniapp-alipay`, `miniapp-h5`, `web`. Do not run npm directly in `dev/src` or commit generated dependencies.

原生小程序构建前明确提供控制服务地址；此选项是编译配置，不规划部署。空地址会阻止原生登录；Web/H5空地址代表与控制面同源。

```powershell
$env:P11_FRONTEND_API_BASE = 'https://your-authorized-control.example'
python -X utf8 dev/tools/前端开发.py alipay
Remove-Item Env:P11_FRONTEND_API_BASE
```

A real application ID, registered OAuth callback and native Alipay developer-tool/device checks are still required. No application ID or real channel credentials are supplied by this repository. H5 is a browser preview and uses Web cookie auth; it does not validate native `my.getAuthCode`. Windows native development is covered by the current wrapper; Linux frontend runtime is not claimed.

浏览器使用WebCrypto S256、一次性state/绑定Cookie，回调后删授权参数及临时证明；会话HttpOnly Cookie、写请求CSRF。原生小程序显式选`ALIPAY_NATIVE_NONCE_1`服务端一次性随机证明，`my.getAuthCode`后仅内存保留Bearer；不假设支付宝支持WebCrypto、不用Math.random。命令号使用独立内存种子与单调HMAC计数，重启重新授权。该证明不称客户端PKCE或内容加密。

Usage / 使用顺序：

1. Authorize, browse/filter personal sellers, read concrete models and the privacy boundary / 授权后查看个人设备与卖家。
2. Select a resource, enter bounded duration/usage and budget, request an authoritative quote / 填用量和预算，取得正式合同。
3. Explicitly check disclosure and create the order / 主动勾选确认，建单后仍等待付款。
4. If the reply is lost, reload and use “核对原请求”; the original key and body are reused / 未知不换参数、不新购，后台再次核验当前权限与原单。
5. Read the current account's orders/profile/listings. Local recent IDs are not complete history. Approved sellers can pair their own device, set conditions, drain and revoke; full listing editing/earnings remain pending / 配对不冒充审核或开售。

`core/tests/core.test.ts` is the actual 21-case unit entry. The Go browser integration harness installs synthetic OAuth/qualification only in the test binary, serves compiled real UI, exercises the real HTTP/DB chain and closes its native browser. Run `python -X utf8 dev/tools/原生数据库验证.py --round R009` **after building**; it creates/stops a disposable native PostgreSQL instance and uses an existing Edge/Chrome plus native FFmpeg. It performs no payment or device execution. Never use Docker/WSL/emulators.

See [implementation constraints / 完整实施细则](../../../docs/技术开发/附录-双端交易页面与授权恢复实施约束.md), [source progress / 编号进度](../../progress/README.md) and [actual media / 真实媒体来源](../../repository/MEDIA.md). Full product acceptance, true Alipay authorization, GPU/Android, crypto interoperability and performance remain unexecuted.

## R009 provider controls / 提供方控制

Both clients share provider.ts validation, account-bound projections and original POST/PATCH recovery including strong If-Match. A once-only pairing secret is page-memory only, masked by default and removed on hide/leave/expiry/authority loss; late replies cannot restore it. Policy ACK is saved configuration, not device execution. Refresh the device version before further writes. Drain/revocation require explicit owner responsibility and never claim actual cleanup.

双端配对、本人设备分页、北京时区时段、MB及手机电量/温度/充电条件、停止/撤销均接入既有设备API。旧设备只读，跨卖家/错设备/错版本回执关闭处理；凭据不入存储/URL/自动剪贴板。真实Windows控制CLI经页面/HTTP/临时PG登记后仍报UNKNOWN，不启动内核。完整规则见[提供方双端细则](../../../docs/技术开发/附录-提供方双端设备管理与原请求恢复.md)。

## R026 CK-001—040 原付款挑战与双端恢复 / Original checkout challenge and recovery source

R026新增[CK-001—040](../../../docs/技术开发/附录-原订单付款挑战与双端恢复源码.md)：原卖家当前付款选项、原订单唯一付款查找、原402挑战、单Proof头提交/恢复五接口，React/Taro与React/Vite原订单付款页、安全元数据journal和会话代次隔离源码。当前55控制HTTP/103规划/124 schema/75平台表；26项新增测试定义未编译/运行，无SQL变更或迁移。真实获准PayLauncher/小程序付款能力、SDK付款前原买方授权及数据面重试、跨端回调恢复、完整费用退款到账佣金对账/付费续租/可信计量接受账务、旧正向夹具与真实资格仍待。当前端未安装获准PayLauncher，付款唤起按钮保持关闭。历史截图/GIF不能证明本次新页面；按全量代码后集中验证要求暂未重录。全部56任务222子项开放，本次不是整轮完成。

## R026 RP-001—050 原成交评价信誉与独立申诉 / Original trade reputation and independent appeal source

R026新增[RP-001—050](../../../docs/技术开发/附录-原成交评价信誉与独立申诉源码.md)：RP新增原成交双方评价/公开同意/原资格与付款校验、一单去重、独立资金/争议/关联信号与180天每买方一票信誉、独立治理证据门槛/追加申诉历史、八HTTP同宿主及React/Taro原操作恢复源码。当前145控制规划/192schema/100表/106控制HTTP及3个平台SDK/3个本机SDK路径；027/DATA097—100仅源码未迁移。评价不是设备/隐私/收益证据，不改资金/资格；通用争议及实际结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义全部未编译运行；合成SANDBOX签名链不证明真实生产成交、模型或资金，无新截图/录屏。

R026 adds [RP-001–050](../../../docs/技术开发/附录-原成交评价信誉与独立申诉源码.md): original paid/qualified C2C mutual reviews with explicit public consent and service dimensions, one review per party/order, independent financial/dispute classifications, explainable association signals, one newest eligible vote per buyer over 180 days, independent manual moderation and append-only appeal history. Eight original HTTP handlers are wired into the same database/native host and current account roles. React/Vite and React/Taro expose original-order reviews/appeals and seller reputation, plus an independent Web review desk. Pending writes retain the original key/path/body in an owner-partitioned public-review journal; credentials and inference content are not stored. Use the existing original order to read eligibility, explicitly consent to public service text and submit once; use the original pending operation after an unknown reply. Seller pages separate test/association/refund/dispute samples and disclose withheld counts. Zero samples show no score. Staff must be independent of both original parties; appeal reconsideration requires another reviewer. A manipulation verdict requires current independently approved original-scope evidence. 39 new test definitions remain uncompiled/unexecuted. Migration 027 (four tables/view/guards/indexes) is source only and unapplied. Synthetic SANDBOX funding/admission/metering fixtures prove no real trade, production score, model, device or payment. Current counts: 145 planned controls / 192 schemas / 100 tables / 106 control HTTP handlers, plus three platform and three local SDK paths. Reviews grant no device/privacy/income qualification and never move money. General order disputes/selective disclosure, actual seller settlement, JNI/media, independent usage/acceptance, unknown-state recovery, global flow/capacity and all 56 tasks/222 steps remain open. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; batch validation waits for all production and test source.

## R026 DS-001—060 原订单争议与有限举证 / Original order disputes and limited disclosure source

R026新增[DS-001—060](../../../docs/技术开发/附录-原订单争议与有限举证源码.md)：DS新增原C2C订单争议/冻结发布政策/双向说明、独立审核与不同人有限复核、有界原单新结算暂缓、独立自愿字段或PNG副本加密/确认/撤回/原号恢复/明确放弃围栏、十七HTTP同宿主及React/Taro原单页面和Web审核台源码。当前158控制规划/212schema/111表/123控制HTTP及3个平台SDK/3个本机SDK路径；028/DATA101—111仅源码未迁移。退款建议仅关联原退款申请并保留独立金融审核，不自动出款；DEV40实际个人卖家结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次52项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明真实政策、生产资金或设备性能，无新截图/录屏。

R026 adds [DS-001–060](../../../docs/技术开发/附录-原订单争议与有限举证源码.md): original C2C disputes with pinned independently published policy, mutual immutable statements, independent current support assignment, bounded appeals by another reviewer, and an order-wide finite hold on NEW seller settlement. Explicitly selected text (4096 code points) or normalized PNG (256KiB/1MP) copies use scoped per-grant AES-256-GCM, finite consent, current reviewer authorization, explicit read confirmation and logical revocation/retirement. The platform processes only the separately consented copy; the original encrypted inference remains unchanged. React/Vite and React/Taro provide original-order statements, appeals, copy selection and in-memory previews; Web provides the independent review desk. Selected content never enters the persistent browser journal. Unknown uploads query the original key; explicit abandonment fences a late original request rather than inventing another grant. Already created copies require separate revocation. Support refund recommendations bind only historical context to the original buyer refund application; existing independent financial review, unused-balance and original-route constraints remain. No recommendation authorizes or submits money. 52 new test definitions are uncompiled/unexecuted. Migration 028 and DATA101–111 are source only and unapplied. 158 planned controls / 212 schemas / 111 tables / 123 source control handlers, plus three platform and three local SDK paths. All 56 tasks/222 steps remain unaccepted. Actual seller settlement, Sub2API, JNI/media, independent metering/acceptance, pairing, bounded flow and full recovery still require source completion and unified validation. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; no compilation, test, migration or product runtime was started.

## R026 SF-001—060 原卖家收益与渠道核对 / Original seller finance source

R026新增[SF-001—060](../../../docs/技术开发/附录-原卖家收益与渠道核对源码.md)：SF新增原买方明确结束/原截止空闲关闭、正额接受及独立计量资格/原付款与退款完整签名重验、未消费原退款追加平衡镜像、三人分权批次、独立原收款查询和条件分账适配、原号有界恢复与完整AEAD回执、十四HTTP同宿主及React/Taro原单收益和Web财务台源码。当前166控制规划/226schema/120表/137控制HTTP及3个平台SDK/3个本机SDK路径；029/DATA112—120仅源码未迁移。直收不再次付款；沙箱/正式、已接受服务/退款/原收款分别展示，不宣称钱包或银行卡到账。条件分账适配不开放带费新售，DEV40完整分账/带费退款/租赁和对账修复等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。 本次39项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明正式授权、生产资金、银行卡到账或设备性能，无新截图/录屏。

R026 adds [SF-001–060](../../../docs/技术开发/附录-原卖家收益与渠道核对源码.md): original buyer end-of-use or actual deadline/idle closure; positive accepted and independently metered sources; full original payment/refund signature re-verification; balanced unused-refund mirrors; and three different preparation, review and dispatch actors. Direct collection only queries the original Alipay seller receipt and never pays the seller twice. A separate original commission-sharing adapter distinguishes request acceptance from the single exact final detail; current new sales and batches remain direct/no-fee only. The royalty adapter does not authorize royalty collection, ordinary transfers or fee-bearing sales. Committed original dispatch watermarks, scoped bounded recovery, complete AEAD signed receipts, actual host cancellation/join and fourteen same-service HTTP handler sources connect the original workflow. React/Taro show original service/refund/net/channel amounts and sandbox labels; React/Vite provides the independent finance desk. Owner/control-origin journals and account epochs preserve original unknown commands without private financial or inference content. 39 new test definitions remain uncompiled/unexecuted; migration 029 and DATA112–120 are source only and unapplied. 166 planned controls / 226 schemas / 120 tables / 137 source control handlers, plus three platform and three local SDK paths. Internal earnings, original Alipay receipt, refunds and bank payout remain distinct; no wallet or bank-credit proof is claimed. Formal fee/royalty sales and refund contracts, earned-service reversals, rental final accounting and controlled reconciliation remain open, along with Sub2API, JNI/media, trusted pairing, independent E2E metering/acceptance, flow control and full recovery. All 56 tasks/222 steps remain unaccepted. The same CODE_FIRST round is incomplete; no compilation, tests, validators, migration, product runtime or new screenshot/recording was performed. DEV32 stays off without real proof; DEV55 remains deferred.
