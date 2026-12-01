# Completed local segmented cache / 原完成响应分段缓存

`LOCAL_SEGMENTED_1 / AES256GCM_64K_1` — **SOURCE_ONLY, uncompiled and unexecuted**. See the [complete source contract](../../../../docs/技术开发/附录-本地分段加密缓存与SDK重放源码.md) and [machine constraints](../../../../docs/技术开发/contracts/local-segmented-cache-source-v1.json).

This package provides an immutable, independently authenticated 64 KiB local storage format under the existing native buyer root. It is not a network cipher format. The original network response must first complete private AEAD/END/EOF/protocol verification and the original signed read-receipt process. Only the buyer adapter derives a cache scope from those facts; neither an SDK body nor a public URL can choose it.

`OpenOwned` receives the original locked-root journal/files, a distinct 32-byte cache root key and binding. `Produce` reserves the complete upper bound and commits WRITING before opening a file or invoking its producer. File sync, length verification, actual close and a confirmed READY commit precede success. A READY replay skips the producer; WRITING cannot automatically invoke it again. `WithReader` requires the exact current original handle/scope and authorizing context. `ReadAt` authenticates each requested segment and shares two plaintext LRU slots across the whole Store; `CopyRange` uses one additional 64 KiB copy buffer and opens no listener.

`Retire` is an explicit decision about one original generation: gate/cancel/join local uses, persist RETIRING, remove only the registered exact file, then persist RETIRED and release reservation. A subsequent rebuild gets a new random ID, key domain and generation. A retirement timeout retains the gate until that same handle is explicitly resumed. `RetireExpiredOne` is idle-only and processes at most one expired object; the buyer listener owns and joins its worker. `BeginClose` cancels real handles before `Close` joins all active and retirement owners, clears retained buffers/key material and permits parent root release.

The node exposes `buyer-cache-init`, `buyer-cache-status`, `buyer-cache-retire` and `buyer-cache-clean`. These metadata-only controls do not accept prompts, keys, arbitrary paths or model requests. Initialization is explicit; an anchored bad/missing cache fails closed. Unknown staging/orphan/root-recovery reset is not implemented.

本次仅接入原生买方三文本协议。每对象最大 64 MiB，非流式当前进一步取 512 KiB；容量策略 1—512 MiB、最多 64 活动原对象和 256 历史。全 Store 两槽不是全系统内存证明；密钥清零/删除不构成 TEE 或密码学擦除承诺。Android/JNI、媒体 Range、全局容量/背压、未知根恢复、向量审查和实测继续待。全部 56/222 子项保持未验收，先全量生产/测试源码，再集中验证。
