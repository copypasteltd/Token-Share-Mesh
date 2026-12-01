# Original ciphertext delivery / 原密文输出交付

SOURCE_ONLY，未编译、未测试。`View` 绑定预加密输出意图和真实密文交付；`Receipt` 使用原买方独立 Receipt Ed25519 密钥，JCS 域 `P11/E2E/PRIVATE_READ_RECEIPT/1\0`。签名字段只含原公开上下文和密文摘要。

`READ_COMPLETE` 是本地程序在完整 AEAD/FINAL/END/manifest/EOF 与可信协议消费者完成后签出的读取主张；平台不能据此独立证明推理或 usage。`REJECTED` 是显式原买方决定，网络失败不自动生成它。两者都不等于正式验收、付款、退款、预算释放或结算。

Production paths: `internal/blindtransfer` reserves once, seals actual ciphertext and persists the original signed claim; `client/crypto-gateway` owns scoped private consumption/signing. Neither a public READY object nor metadata returned by HTTP grants local trust. Persist original receipt bytes before POST; an unknown outcome must recover those bytes. Resident Host/SDK journaling and independent E2E business acceptance remain open.

详细约束：[BO 技术附录](../../../../docs/技术开发/附录-原密文输出交付与本地读取回执源码.md)。
