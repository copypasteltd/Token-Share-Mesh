# Android原清理签名回执与恢复源码

**ACR001—032 / SOURCE_ONLY / NOT_EXECUTED / 同一R026。**
ACR在Android实际正常关闭/重启清理完成点接入原设备ASCII/LF业务签名、与Go同序JSON、原控制地址/公钥/完整scope随加密会话历史保留、发送前持久原body/key、UNKNOWN原号恢复、拒绝后明确新版本报告。报送有独立35秒单调期限、一次原网络owner/取消及真实join，服务关闭先取消再排空后关日志/身份；原会话不可重新占位，旧回执不借下一owner，回执容量预留与确定性拒绝回滚、非秘密状态投影/明确恢复选择和16项测试源码已写。平台仍169规划控制/230schema/122表/141控制HTTP，无新SQL；001—030及原端侧DDL/第三方不改。全部未编译运行/未迁移/未真机验收；设备自报不是独立物理证据或资金资格，独立证据生产/审核台、双方ready/可信小时/付费续租/预算账务及全部56任务222子项仍开放。

## 原清理报送边界

正常owner.close实际join/原路径清理/store.CLEANED，或advanced BOOT_COUNT恢复真实清理完成后，由同service controller尝试报送。原完整scope/control origin/public保存于原owner，历史记录可补报且不借当前配置或下一物理owner。原固定ASCII/LF与Go字段顺序相同；签名正文及original_key先AEAD持久，再POST。UNKNOWN只发原POST；有PENDING后GET原决定。拒绝需本人明确选择原会话并确认后按原拒绝版新增报告。终态不重推理/重收费，不释放预算。

沿RLC四个现有平台控制合同，不新增INT/DATA/SQL。独立OPERATOR实际停工/残留证据生产工作台尚未齐备，设备报告只是断言。本人UI显示NOT_REPORTED/UNKNOWN/PENDING/REJECTED/CONFIRMED/LEGACY_SCOPE_UNAVAILABLE，但不显示签名正文、路径、钥或端点。原物理释放和资金必须分开；实际屏幕/真机交互仍未验收，旧媒体不能证明新界面。

一次有主use涵盖扫描/本机日志/网络/回执保存，固定35秒单调期限；cancel只断原HTTP，close挡新用并实际join后才能关日志/身份。131072元数据上限、每会话4/全局16报告；未决报告预留32770 JSON字节最终回执容量。确定容量/校验拒绝在写盘前回到lastCommitted，不毒化健康账证；实际提交未知继续poison关闭。

## 源码约束

| 编号 | 项目 | 约束 |
|---|---|---|
| ACR-001 | 原scope | 同原session/order/双方/device/resource/remote generation/environment与执行清单；不是新执行权 |
| ACR-002 | 分离摘要 | 真实cleanup hash独立于execution manifest hash；本机CLEANED事实才可签名 |
| ACR-003 | 固定签名 | 逐原ASCII/LF字段与末尾LF同Go；独立设备Ed25519钥而非grant或TLS钥 |
| ACR-004 | 稳定正文 | CleanupWrite固定Go字段顺序、true事实、canonical generation/signature；排版不改变业务消息 |
| ACR-005 | 独立控制源 | 沿本人批准control origin/原设备公钥，通过原签名设备GET stopped context |
| ACR-006 | 旧scope不借新配置 | cleanup_binding在reserve时保存，保留原transport与scope随owner/history |
| ACR-007 | 旧数据保守 | 旧无binding历史显示LEGACY_SCOPE_UNAVAILABLE，不取新approval补造过去范围 |
| ACR-008 | 旧活动恢复 | 原STOPPING完成清理时只在现存approval精确相同前提补binding |
| ACR-009 | 原历史查询 | 按原session+local_generation读CLEANED历史，绝不查询/取消/更改下一物理owner |
| ACR-010 | 不复活同会话 | 同session已有owner或history时reserve拒绝，不给旧grant第二次占位 |
| ACR-011 | 先持久后POST | cleanup_reports中的原key/exact ASCII正文先原日志AEAD持久，再发送 |
| ACR-012 | 未知重传 | 网络失败/503/截断不换key/body/version，不获取新context或重推理 |
| ACR-013 | 已收件查询 | 保留PENDING回执后GET最新原报告决定，终态本地只读，不重建POST |
| ACR-014 | 拒绝后重报 | 保留原REJECTED及其version后显式重报，旧报告/拒绝不可变，最多4版 |
| ACR-015 | 完整回执 | scope/report/digest/hash/time/会话状态版本/预算字段与原请求绑定，false authority字段仍必填 |
| ACR-016 | 不算资金 | PENDING无physical release，CONFIRMED只原槽，budget_released=false，usage/charge字段拒绝 |
| ACR-017 | 单向进度 | 同原PENDING可到原CONFIRMED/REJECTED；已保存终态不能被迟到回包改写 |
| ACR-018 | 串行有主I/O | 一个report/recoverOne完整use，包括本机历史扫描；关闭不能漏掉前置阶段 |
| ACR-019 | 单调期限 | 每完整use固定35秒总期限，独立deadline worker取消原HTTP，不随分块/重试延长 |
| ACR-020 | 真实关闭 | beginClose先挡新操作/取消，再等待use与deadline executor终止，最后关原journal/identity |
| ACR-021 | 设备原身份 | 发送和读原终态前都核当前identity公钥等于原binding，不因换钥恢复旧签名权 |
| ACR-022 | 真实完成点 | 控制器closeRental实际owner.close完成后、afterReboot实际清理后尝试报送；失败保留原报告 |
| ACR-023 | 不影响本机事实 | 远端未知不伪造成功，不将实际已清理事实回绕成执行，不释放平台预算 |
| ACR-024 | 有界日志 | 16报告全局/4每会话/131072元数据；未知提交poison保守关闭 |
| ACR-025 | 回执容量 | 未完成报告预留32770序列化字节；后续approval/inbox不能挤占恢复空间 |
| ACR-026 | 确定性拒绝 | 校验/配额拒绝在I/O前回到lastCommitted；实际写入不确定仍保留原owner/poison |
| ACR-027 | 安全投影 | 状态只含原session/local代数/report id/verification与false资金，不展示签名正文/endpoint/密钥 |
| ACR-028 | 恢复选择 | 先恢复UNKNOWN/未报，再PENDING；另有逐原报告选择，避免待审核条目阻塞后续补报 |
| ACR-029 | 明确重报UI | 本人选择原REJECTED并确认后新增报告；普通同步不自动进入新报告 |
| ACR-030 | 源码测试 | 16项签名/篡改/AEAD重开/旧历史/拒绝链/真实HTTP截断/关闭join/容量/UNKNOWN定义未运行 |
| ACR-031 | 历史未篡改 | 原RLC与AR/ARI合同是历史时点；本ACR增量覆盖Android清理报告未接通描述，不重跑旧作者 |
| ACR-032 | 完整范围 | 同一R026全56/222保留ACTIVE；独立证据/ready/可信小时/续租/资金仍待，CF02后统一验证 |

## 未运行测试定义

| 编号 | 定义 | 状态 |
|---|---|---|
| ACR-001 | fixedMessageAndWire | 未编译/未运行 |
| ACR-002 | allScopeBound | 未编译/未运行 |
| ACR-003 | strictReceipt | 未编译/未运行 |
| ACR-004 | encryptedOriginalReopen | 未编译/未运行 |
| ACR-005 | rejectedVersionChain | 未编译/未运行 |
| ACR-006 | historyNotNextOwner | 未编译/未运行 |
| ACR-007 | onlyLocalCleaned | 未编译/未运行 |
| ACR-008 | lostReplyOriginalNetwork | 未编译/未运行 |
| ACR-009 | closeCancelsAndJoins | 未编译/未运行 |
| ACR-010 | legacyScopeUnavailable | 未编译/未运行 |
| ACR-011 | capacityRetainsHealthyJournal | 未编译/未运行 |
| ACR-012 | sameSessionCannotReadmit | 未编译/未运行 |
| ACR-013 | immutableTerminalReceipt | 未编译/未运行 |
| ACR-014 | invalidContextAndUnknownJournal | 未编译/未运行 |
| ACR-015 | reservedReceiptSpace | 未编译/未运行 |
| ACR-016 | retryUnknownUsesOriginalReport | 未编译/未运行 |

## 剩余完整开发

1. 独立物理停工/残留证据实际生产、审核和撤销工作台；设备自报和测试SQL不代替独立核验
2. 双方ready生产、独立可用区间/可信小时、付费续租及其资金与原条款应用
3. 预算/计量资格/累计账务/含费退款/个人卖家佣金到账对账与恢复；物理FREE不代表资金关闭
4. Android同启动周期崩溃、旧无binding清理历史/丢钥/路径冲突/未知root/证书轮换等明确受控恢复
5. 标准媒体SDK与跨设备原会话relay/独立买方配对、Android LLM/音频/3D/JNI E2E及分段缓存
6. 完整低权限原生运行包/LM Studio兼容与跨平台、全局内存磁盘背压及其余全56/222生产和测试源码
7. CF02全量源码齐备后集中构建测试修复/适用真机真实渠道密码性能验收/新媒体及最终源码交付

[完整56任务和222子项台账](../../dev/progress/R026-恢复后的全量开发台账.md)。原RLC/AR/ARI描述只保留历史时点，ACR增量覆盖手机清理报告未接通；不得重跑旧作者覆盖当前状态。平台001—030及原端侧DDL/第三方源不改，无本地虚拟化/子代理；DEV55延后、DEV32无真实证明OFF。
