# Native text protocol output

`Render(ctx, sink, originalOutput, DefaultLimits())` consumes an already authorized `supervisor.TextOutput`. It renders original OpenAI Chat, OpenAI Responses or Anthropic Messages as JSON/SSE. It creates no listener, route grant, execution permission or credential. The caller supplies a bounded context-aware Sink; `NewHTTPSink` requires real write-deadline support on an already authorized response writer.

Split UTF-8 is reassembled; invalid/truncated bytes, missing authenticated END, invalid counts/stop metadata, cancellation, writer failure and size overflow cannot produce a successful terminal sequence. Chat honors original include_usage. Messages starts with actual input count and returns the actual matched stop string. Responses preserves sequence/item/content identity, store=false and completed/incomplete output.

Defaults: JSON 512 KiB; each SSE JSON 64 KiB; aggregate plaintext 512 KiB. Responses repeats full text in final events, so its serialized event limit can fail earlier. Capability admission must explicitly budget this before public execution; that production wiring remains pending. All final events are encoded/bounded before any terminal event is emitted. A Receipt confirms local writes only; counts are protocol candidates, not trusted billing, final buyer ACK or settlement.

Read handles always close. Result lifetime and compute lifetime remain separately managed. Current tests use real controlled HTTP and the existing strict relay plus separate synthetic native ABI integration; independent official SDK/real model/GPU/privacy qualification remains pending.

[完整 RC 规范](../../../../../docs/技术开发/附录-原生文本结果加密保管与标准协议交付.md)。

## R026 BH-001—050 常驻加密执行与原密文生产接线 / Resident blind execution host source

R026新增[BH-001—050](../../../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md)：BH新增独立E2E常驻Host配置/AEAD日志、原领取回执与有界空轮询、预先RECEIVE/续期/私有输入一次提交、原生私有三协议输出/受控加密管道/原密文生产补传、实际清理及五CLI源码。026/DATA095—096仅源；当前137控制规划/179schema/96平台表/97控制HTTP及3个既有SDK入口。旧T1仍分离，无明文结果库/内容端口或虚拟化。SDK可信入口/买方回执日志/完整协议消费、JNI/媒体、独立E2E计量/正式接受、LOCAL_SEGMENTED_1/全局4MiB流控、过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余全部56/222继续待。同一R026全部生产及测试源码齐备后集中验证，本次不是整轮完成。 本次32项新测试定义含3项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BH-001–050](../../../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md): independent resident E2E Host configuration/AEAD commands, permanent original claim outcomes and bounded monotonic empty polls, early RECEIVE/original signed renewals/once-only private submit, native private three-protocol output, owned encryption pipes/original ciphertext production and retransmission, actual cleanup and five CLI entries. 026/DATA095–096 are unapplied source: 137 planned operations/179 schemas/96 tables/97 control HTTP and three existing SDK entries. 32 new test definitions including 3 native crypto compositions remain uncompiled/unexecuted; no new media. Native T1 stays separate; no plaintext result database, content listener or virtualization is added. Trusted buyer SDK/receipt journal/complete protocol consumer, JNI/media, independent E2E usage/business acceptance, LOCAL_SEGMENTED_1/global 4MiB flow, expired-unreceived/orphan/key/original-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.
