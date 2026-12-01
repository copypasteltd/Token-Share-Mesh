# Local pinned native LLM adapter / 本机批准原生 LLM 适配器

`LoadPackage` accepts a locally installed `P11_LLAMA_PACK_1` document with an independently supplied SHA-256, owner selection and approved environment digest. It rejects ambiguous JSON, escaping/nonportable paths, unlisted or changed libraries, changed weights/templates and mismatched environments. It starts no process. `PackageEnvironment` calculates an identity only; it grants no device, marketplace or execution permission.

本机批准参数包括具体原生显卡名、GPU 层数、上下文、批量和线程数。它们全部参与环境摘要；资源和能力由原 Host 规则再次核验。GPU 选择失败不能继承原批准退到 CPU；明确 CPU 选择产生另一份摘要。安装更新先停止旧进程、准备新目录并重新批准，不能在运行中换 DLL。

`Open` rechecks every pin, starts one owned process and uses `P11_LLAMA_PIPE_3`. INIT explicitly separates the llama main library, backend registry and backend core. The official frozen Windows build uses `llama.dll`, `ggml.dll` and `ggml-base.dll`; a synthetic combined DLL cannot establish that real packaging contract. The same exact library-directory allowlist contains CUDA dependencies and CPU support libraries; supporting CPU operators is not permission to silently replace the selected GPU.

`LocalInfo` exposes this owned PID and approved engine/model/template/environment/GPU metadata. It contains no prompt, generated content, IPC handles or key. Selected GPU metadata and loaded module observations do not prove physical resource mapping, all-layer offload or performance qualification.

The trusted embedding obtains original preparation authority before `Open`. `Host.OpenNative` now owns package/approval verification, physical gate, worker, encrypted result custodian and frozen supervisor as one closeable session. Only that Host's original durable ticket can be submitted. Use the original work for start/query/cancel/cleanup and the separate original result binding for output. Package loading and inspection grant none of those capabilities.

实现边界及可复现步骤见 [NF 约束](../../../../../docs/技术开发/附录-真实原生LLM包校验与本机接入.md)、[NK 管道](../../../../../docs/技术开发/附录-原生LLM受限管道与可替换worker.md) 和 [RC 结果保管](../../../../../docs/技术开发/附录-原生文本结果加密保管与标准协议交付.md)。真实模型测试为显式独立标签；常规测试不自动下载、启动模型或占用显卡。节点控制执行仍默认关闭，LP/E2E、可信 usage、最终 ACK 和资金资格分别验收。

## R024 current contract

Current PIPE_4 and environment v2 add independently selected GPU UUID/PCI. Metadata-only PROBE returns a bounded inventory through owned directed pipes and exits before any model/context load. Windows system CUDA Driver metadata is cross-checked against the selected GGML backend PCI before model loading, and READY is independently checked in Go. LocalInfo now contains observed physical identity; this is not remote attestation, performance or privacy qualification. Linux GPU identity is not implemented in this round. See [GI requirements](../../../../../docs/技术开发/附录-物理显卡身份探测与启动绑定.md). The older PIPE_3 wording above describes the R023 baseline; GI supersedes the current wire details.

## R025 input custody

`CheckInput(ctx, ...)` and `SubmitInput(ctx, ...)` require the accepted delivery's transient `PlaintextBinding`. It binds exact bytes to the verified original lease and frozen manifest through private context values, including across the result custodian. Missing/zero/canceled/expired or changed bindings fail before native content entry. The platform asset ciphertext digest is never compared with a plaintext SHA-256 or overwritten; no plaintext hash is persisted or exposed by ordinary formatting. Direct adapter test fixtures explicitly obtain synthetic signed delivery authority. This is a local custody check under PLAINTEXT/STANDARD, not E2E, a new wire signature or a qualification grant.

## R026 RN-091—110：租赁文本与独立停止源码

RN-091—110追加租赁专用文本接线源码：独立原grant/当前物理门闩、本人TextPolicy与三协议预检，随机AES-256-GCM仅RAM一次输入；不构造T1 job/attempt。独立本机截止循环不等SQL即发原取消，真实同步清理回执及进程/管道join后才可能释放本机槽；未知或超时保留owner，父节点未join则保留OS锁/密钥。输入/输出调用者仍负责本人持有的明文切片。

当前只限GPU_RENTAL/STANDARD文本。没有网络E2E、提供方不可见、TEE或实际性能结论；平台独立清理回执/资金释放、Android租内媒体、公开SDK/模型入口与全56/222其余代码仍待。累计67项租赁测试定义均未编译/运行。本段更新早期源码检查点的“租赁内核/watchdog仍待”状态，不追认历史验收。

Source only, unverified. Typed original rental input and private native pipes reuse encoding, not T1 authority. A separate monotonic deadline loop cancels without SQL; original cleanup facts plus actual joins gate local release. Unknown outcomes retain ownership. Local RAM encryption is not network E2E, provider blindness or a platform funds-release proof. No builds, tests, migration or device execution occurred.

## R026 BH-001—050 常驻加密执行与原密文生产接线 / Resident blind execution host source

R026新增[BH-001—050](../../../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md)：BH新增独立E2E常驻Host配置/AEAD日志、原领取回执与有界空轮询、预先RECEIVE/续期/私有输入一次提交、原生私有三协议输出/受控加密管道/原密文生产补传、实际清理及五CLI源码。026/DATA095—096仅源；当前137控制规划/179schema/96平台表/97控制HTTP及3个既有SDK入口。旧T1仍分离，无明文结果库/内容端口或虚拟化。SDK可信入口/买方回执日志/完整协议消费、JNI/媒体、独立E2E计量/正式接受、LOCAL_SEGMENTED_1/全局4MiB流控、过期未RECEIVE/孤进程/丢钥/未知文件显式恢复及其余全部56/222继续待。同一R026全部生产及测试源码齐备后集中验证，本次不是整轮完成。 本次32项新测试定义含3项native组合，全部未编译运行；无新截图/录屏。

R026 adds [BH-001–050](../../../../../docs/技术开发/附录-常驻加密执行与原密文生产接线源码.md): independent resident E2E Host configuration/AEAD commands, permanent original claim outcomes and bounded monotonic empty polls, early RECEIVE/original signed renewals/once-only private submit, native private three-protocol output, owned encryption pipes/original ciphertext production and retransmission, actual cleanup and five CLI entries. 026/DATA095–096 are unapplied source: 137 planned operations/179 schemas/96 tables/97 control HTTP and three existing SDK entries. 32 new test definitions including 3 native crypto compositions remain uncompiled/unexecuted; no new media. Native T1 stays separate; no plaintext result database, content listener or virtualization is added. Trusted buyer SDK/receipt journal/complete protocol consumer, JNI/media, independent E2E usage/business acceptance, LOCAL_SEGMENTED_1/global 4MiB flow, expired-unreceived/orphan/key/original-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.
