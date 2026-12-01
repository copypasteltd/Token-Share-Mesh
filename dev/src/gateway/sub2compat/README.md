# Bounded Sub2API protocol bridge / 有界 Sub2API 协议桥

`SOURCE_ONLY_UNVERIFIED` · fixed upstream `f53641e53c8da5efd959595c1eac696bdc0a3a57` · LGPL-3.0-or-later. Read [NOTICE.md](NOTICE.md), [SOURCE.json](SOURCE.json) and [BUILDING.md](BUILDING.md).

This library converts the approved plain-text intersection of OpenAI Chat, stateless Responses and Anthropic Messages. Its three functions have no account, payment, network, database, filesystem, credential or model execution authority:

| Function | Input and result | Boundary |
|---|---|---|
| `Pair.Request` | Already selected client dialect → exact backend dialect | Strict fields; unchanged text/order, maximum, sampling and stops; no default token floor or extra system prompt |
| `Pair.Response` | Validated original final document → client document | Original nonmissing basic token counts, exact text; no invented optional breakdown |
| `Pair.Frames` | Validated final client document → bounded standard SSE frames | Explicitly buffered; complete final document and terminal are required first |

The real integration is `gateway/core/bridge.go` and `http.go`. The same original seller/contract/route grant and secret lookup run after strict preflight. The endpoint is fixed to the backend dialect's exact path. Buyer keys, payment proofs and cookies are not forwarded. No retry, redirect, account pool or secondary wallet is introduced.

Six new profile IDs contain `TEXT_BUFFERED_1`. They are source capabilities and are **not currently admitted by the original route-contract/native manifest publishers**. A profile must receive its own mapping/SDK/engine/funding evidence before becoming sellable. These IDs do not silently widen the three existing `TEXT_NATIVE_1` profiles, their signed plans or E2E permissions.

For a converted profile, the backend is requested in nonstream mode. The caller may receive JSON or standard SSE after the complete document is validated. This has completion-time first output and is disclosed as BUFFERED. It does not claim native incremental SSE or complete tool/media/reasoning/cache compatibility. Native profiles retain their existing incremental path. Complete incremental conversion, all extended fields and qualified production engine/route publication remain in the original full-scope backlog.

Limits: request 256KiB; original and converted final document each 512KiB; each rendered event 64KiB including its small framing allowance; at most 1024 rendered frames and 2MiB retained frame data. Smaller core limits apply first. Overflow rejects the profile/result without truncation or automatic generation retry. These are code bounds, not measured end-to-end RSS, latency or the whole system's 4MiB flow-budget proof.

No request tools, arbitrary URL, stateful Responses reference, remote prompt template, reasoning signature or unsupported field is silently dropped. An unrepresentable stop/role/content combination is rejected before admission. Responses with nonzero cache/reasoning/audio/other detailed usage are outside this basic-total bridge; unknown usage never becomes zero evidence. Protocol token totals are candidates only and grant no billable qualification or resource release.

本包只处理批准范围内的协议转换，不管理账户池、钱包、鉴权或推理。转换使用独立 BUFFERED 档位，完整响应后才能输出 SSE；现有原生增量通道保留。固定源码、原文、许可、精确字段、用量和终态约束见[技术附录](../../../../docs/技术开发/附录-Sub2API固定源码与有界协议转换.md)。全量代码及测试源码完成前，不编译或运行本包。
