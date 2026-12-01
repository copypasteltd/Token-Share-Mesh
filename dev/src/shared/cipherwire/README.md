# Public original cipher wire / 公开原密文格式

`BINARY_STREAM_1` 的 Context/Header/Manifest、JCS/domain、Ed25519 公钥核验、计数与时间、原帧读取及 `InspectOpaque`。只依赖标准库、固定 JCS 与 ID 包；没有 vault、OS 秘密、libsodium ABI、解密器或推理依赖。原客户端采用类型别名和函数包装，私有流密钥、AEAD 与加密记录状态机仍由端侧处理。

Opaque 检查可在任意原生平台代码中使用；它仅说明原签名密文与外部结构一致，无法检查加密记录类型、私有 END、原 prompt、生成结果、可信 usage 或业务接受。

SOURCE_ONLY：公共结构夹具故意不具备可解密 AEAD；两个独立 native-tag 定义检查原生流格式兼容及此边界，尚未编译或运行。固定算法没有新增替代或明文回退。

Public-only verification preserves the original signature bytes and format. Native client encryption and private authenticated completion remain separate. Structural ciphertext readiness is not execution, acceptance or trusted metering.
