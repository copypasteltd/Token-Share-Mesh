"""生成自有控制面与传输设计契约；不是运行中的服务，也非厂商协议替代品。"""
from __future__ import annotations

from copy import deepcopy

DATE = "2026-10-29"
SCHEMA = "https://json-schema.org/draft/2020-12/schema"


def obj(properties: dict, required: list[str] | None = None, **extra) -> dict:
    return {"type": "object", "additionalProperties": False, "properties": properties,
            "required": list(properties) if required is None else required, **extra}


def ref(name: str) -> dict:
    return {"$ref": "#/components/schemas/" + name}


def arr(items: dict, maximum: int = 100, minimum: int = 0) -> dict:
    return {"type": "array", "items": items, "minItems": minimum, "maxItems": maximum}


def enum(*values: str) -> dict:
    return {"type": "string", "enum": list(values)}


ID = {"type": "string", "pattern": "^[A-Za-z][A-Za-z0-9_-]{2,127}$", "maxLength": 128}
TEXT = {"type": "string", "minLength": 1, "maxLength": 512}
HASH = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
UINT = {"type": "integer", "minimum": 0, "maximum": 9007199254740991}
VERSION = {"type": "integer", "minimum": 1, "maximum": 2147483647}
COUNTER = {"type": "string", "pattern": "^(0|[1-9][0-9]{0,19})$"}
TIME = {"type": "string", "format": "date-time"}
BOOL = {"type": "boolean"}
TOKEN = {"type": "string", "minLength": 32, "maxLength": 4096, "writeOnly": True}
SIG = {"type": "string", "minLength": 64, "maxLength": 4096, "pattern": "^[A-Za-z0-9_-]+$"}
MODE = enum("PLAINTEXT", "E2E", "GPU_RENTAL")
PRIVACY = enum("STANDARD", "PLATFORM_BLIND", "ATTESTED_CONFIDENTIAL")


def make_schemas() -> dict:
    s: dict[str, dict] = {}
    s["SafeError"] = obj({"error": obj({"code": TEXT, "message": TEXT, "retryable": BOOL,
        "request_id": ID, "details": obj({"resource_id": ID, "state": TEXT, "retry_after_sec": UINT}, [])})})
    s["Ack"] = obj({"id": ID, "version": VERSION, "status": TEXT, "recorded_at": TIME})
    s["EvidenceRef"] = obj({"evidence_id": ID, "kind": enum("LICENSE", "PAYMENT", "PHYSICAL_TEST", "SDK", "CRYPTO", "ATTESTATION", "CLEANUP", "USAGE", "DISPUTE"),
        "digest": HASH, "valid_until": TIME, "scope_ref": ID}, ["evidence_id", "kind", "digest", "scope_ref"])
    s["PublicSpec"] = obj({"model_id": ID, "workflow_id": ID, "workflow_revision": VERSION,
        "width": {"type": "integer", "minimum": 1, "maximum": 16384}, "height": {"type": "integer", "minimum": 1, "maximum": 16384},
        "duration_ms": UINT, "frame_rate_num": VERSION, "frame_rate_den": VERSION,
        "input_token_limit": UINT, "output_token_limit": UINT, "count": {"type": "integer", "minimum": 1, "maximum": 100},
        "media_format": enum("png", "jpeg", "webp", "mp4", "wav", "mp3", "flac", "glb", "json"),
        "sample_rate_hz": UINT, "audio_channels": {"type": "integer", "minimum": 1, "maximum": 8},
        "max_vertices": UINT, "max_texture_bytes": UINT, "coordinate_profile_id": ID}, [],
        description="仅公开规格，私密prompt、工具内容和媒体URL禁止出现在控制面。SKU另施更严格界限。")
    s["LegacyPrice"] = obj({"currency": {"const": "CNY"}, "unit": enum("REQUEST", "IMAGE", "VIDEO", "TOKEN_1K", "AVAILABLE_MINUTE"),
        "unit_price_fen": UINT, "unit_rate": obj({"numerator_fen": UINT, "denominator_units": VERSION}),
        "commission_bps": {"type": "integer", "minimum": 0, "maximum": 10000},
        "channel_cost_owner": enum("BUYER", "SELLER", "PLATFORM"), "fee_policy_version": ID},
        ["currency", "unit", "commission_bps", "channel_cost_owner", "fee_policy_version"],
        oneOf=[{"required": ["unit_price_fen"], "not": {"required": ["unit_rate"]}},
               {"required": ["unit_rate"], "not": {"required": ["unit_price_fen"]}}],
        description="仅历史合同：以旧unit为基准的整数分/有理分；新售使用NBPrice。")
    s["NBRate"] = obj({"numerator_fen": UINT, "denominator_units": {**UINT, "minimum": 1}})
    s["NBPrice"] = obj({"price_contract_version": {"const": "NB_PRICE_1"}, "currency": {"const": "CNY"},
        "unit": enum("AVAILABLE_HOUR", "TOKEN_1M"), "rounding_profile": {"const": "ORDER_CEIL_FEN_1"},
        "hour_rate": ref("NBRate"), "input_rate": ref("NBRate"), "output_rate": ref("NBRate"),
        "commission_bps": {"type": "integer", "minimum": 0, "maximum": 10000},
        "channel_cost_owner": enum("SELLER", "PLATFORM"), "fee_policy_version": ID},
        ["price_contract_version", "currency", "unit", "rounding_profile", "commission_bps", "channel_cost_owner", "fee_policy_version"],
        oneOf=[{"properties": {"unit": {"const": "AVAILABLE_HOUR"}}, "required": ["hour_rate"],
                "not": {"anyOf": [{"required": ["input_rate"]}, {"required": ["output_rate"]}]}},
               {"properties": {"unit": {"const": "TOKEN_1M"}}, "required": ["input_rate", "output_rate"],
                "not": {"required": ["hour_rate"]}}],
        description="新售小时或十进制百万token双价；原始毫秒/token累计，整单向上取分，含卖方佣金；缓存/推理先消重，未知usage不可收费。")
    s["Price"] = {"oneOf": [ref("LegacyPrice"), ref("NBPrice")],
        "description": "不可变价版联合类型；旧读端不能识别NB_PRICE_1时拒绝而非降价版。"}
    s["Policy"] = obj({"service_mode": MODE, "privacy_profile": PRIVACY, "region": TEXT,
        "protocol_profile_id": ID, "acceptance_policy_id": ID, "disclosure_version": ID},
        allOf=[{"if": {"properties": {"service_mode": {"const": "PLAINTEXT"}}, "required": ["service_mode"]},
                "then": {"properties": {"privacy_profile": {"const": "STANDARD"}}}},
               {"if": {"properties": {"service_mode": {"const": "E2E"}}, "required": ["service_mode"]},
                "then": {"properties": {"privacy_profile": enum("PLATFORM_BLIND", "ATTESTED_CONFIDENTIAL")}}},
               {"if": {"properties": {"service_mode": {"const": "GPU_RENTAL"}}, "required": ["service_mode"]},
                "then": {"properties": {"privacy_profile": enum("STANDARD", "ATTESTED_CONFIDENTIAL")}}}],
        description="GPU_RENTAL的加密组合还需单独证据；schema合法不表示已可售。")
    s["ScheduleWindow"] = obj({"starts_at": TIME, "ends_at": TIME})
    s["SellerApplicationWrite"] = obj({"identity_evidence_ref": ID, "device_rights_evidence_refs": arr(ID, 50, 1),
        "payee_eligibility_ref": ID, "regions": arr(TEXT, 20, 1), "agreement_version": ID,
        "agreement_accepted_at": TIME})
    s["SellerProfile"] = obj({"seller_id": ID, "display_name": TEXT, "qualification_state": enum("DRAFT", "SUBMITTED", "NEEDS_EVIDENCE", "APPROVED", "SUSPENDED", "EXITING", "CLOSED"),
        "public_identity_notice": TEXT, "approved_regions": arr(TEXT), "payee_eligibility_state": enum("UNVERIFIED", "APPROVED", "EXPIRED", "REVOKED"),
        "version": VERSION, "evidence_refs": arr(ref("EvidenceRef"))})
    s["ListingWrite"] = obj({"title": TEXT, "sku_id": ID, "device_ids": arr(ID, 50, 1), "policy": ref("Policy"),
        "public_spec": ref("PublicSpec"), "price": ref("Price"), "windows": arr(ref("ScheduleWindow"), 100, 1),
        "capacity": {"type": "integer", "minimum": 1, "maximum": 100}, "evidence_refs": arr(ID, 50, 1)})
    s["ListingPatch"] = obj(deepcopy(s["ListingWrite"]["properties"]), [], minProperties=1,
        description="只创建未来修订；不能覆盖已售快照。更新同时要求If-Match。")
    s["Listing"] = obj({"listing_id": ID, "seller_id": ID, "revision": VERSION, "state": enum("DRAFT", "SUBMITTED", "REVIEWING", "APPROVED", "PUBLISHED", "PAUSED", "EXPIRED", "REJECTED", "REVOKED", "ARCHIVED"),
        "definition": ref("ListingWrite"), "updated_at": TIME})
    s["DevicePairingWrite"] = obj({"platform": enum("WINDOWS", "LINUX", "ANDROID"), "device_label": TEXT, "owner_confirmed": {"const": True}})
    s["DevicePairing"] = obj({"pairing_id": ID, "one_time_token": {"type": "string", "minLength": 32, "maxLength": 4096, "readOnly": True},
        "expires_at": TIME, "seller_id": ID}, ["pairing_id","expires_at","seller_id"], description="R007：凭据仅首次显示；同键恢复只返回配对元数据，不再披露秘密。5分钟有效，最多3个待配对，5次错误关闭。")
    s["EnrollmentWrite"] = obj({"pairing_id": ID, "device_public_key": {"type": "string", "pattern":"^[A-Za-z0-9_-]{43}$", "description":"ED25519_DEVICE_1的规范无填充base64url 32字节公钥；不可替代内容加密钥"},
        "key_profile_id": {"const":"ED25519_DEVICE_1"}, "os_build": TEXT, "client_release_id": ID, "device_fingerprint_hash": HASH, "resource_kind":enum("GPU_DEVICE","ANDROID_DEVICE","AUTHORIZED_RELAY"), "model_name":{"type":"string","minLength":1,"maxLength":128}}, description="来源为提供方自报，登记不等于硬件/型号/许可/可售已验证；手机必须具体型号。")
    s["Device"] = obj({"device_id": ID, "seller_id": ID, "platform": enum("WINDOWS", "LINUX", "ANDROID"),
        "resource_kind": enum("GPU_DEVICE", "ANDROID_DEVICE", "AUTHORIZED_RELAY"),
        "state": enum("UNPAIRED", "PAIRED", "PROBING", "NEEDS_COMPONENTS", "BENCHMARKING", "QUALIFIED", "ONLINE", "DRAINING", "OFFLINE", "CLEANING", "QUARANTINED", "REVOKED", "RETIRED"),
        "version": VERSION, "last_seen_at": {"anyOf":[TIME,{"type":"null"}]}, "heartbeat_sequence":{"anyOf":[COUNTER,{"type":"null"}]}, "reported_resource_state":enum("IDLE","BUSY","DRAINING","HOT","LOW_BATTERY","LOW_DISK","UNKNOWN"), "active_slots": UINT, "capability_ids": arr(ID), "client_release_id": ID,
        "device_label": TEXT, "model_name":{"anyOf":[{"type":"string","minLength":1,"maxLength":128},{"type":"null"}]}, "identity_profile_id":enum("LEGACY_UNVERIFIED","ED25519_DEVICE_1"),"key_fingerprint":HASH,"resource_policy":{"type":"object","description":"本人或本设备只读策略投影；active_slots是实际锁owner计数，能力准入独立"}})
    s["KernelBinding"] = obj({"device_id": ID, "capability_id": ID,
        "kernel_environment_ref": ID, "kernel_environment_digest": HASH},
        description="不可变已批准环境；同卖家重派只能在已确认设备/能力/环境集合中选择。实际文件/许可/签名/当前资格由应用验证。")
    s["CapabilityWrite"] = obj({"engine": enum("COMFYUI", "LM_STUDIO", "LLAMA_CPP_NATIVE", "LMA", "AUTHORIZED_UPSTREAM"),
        "kernel_environment_ref": ID, "kernel_environment_digest": HASH,
        "engine_version": TEXT, "adapter_version": TEXT, "model_digest": HASH, "execution_location": enum("LOCAL_GPU", "LOCAL_CPU", "LOCAL_ANDROID", "AUTHORIZED_UPSTREAM"),
        "protocol_profile_ids": arr(ID, 20, 1), "benchmark_evidence_ref": ID, "license_evidence_refs": arr(ID, 50, 1),
        "supported_policies": arr(ref("Policy"), 20, 1)})
    s["HeartbeatWrite"] = obj({"sequence": COUNTER, "device_version": VERSION, "recorded_at": TIME,
        "active_attempt_id": ID, "fencing_token": COUNTER, "resource_state": enum("IDLE", "BUSY", "DRAINING", "HOT", "LOW_BATTERY", "LOW_DISK", "UNKNOWN")},
        ["sequence", "device_version", "recorded_at", "resource_state"])
    s["ReasonWrite"] = obj({"reason_code": ID, "expected_version": VERSION, "evidence_refs": arr(ID, 50)}, ["reason_code", "expected_version"])
    s["DeviceDisplay"] = obj({"device_id": ID, "model_name": {"type": "string", "minLength": 1, "maxLength": 128}})
    s["Service"] = obj({"listing_id": ID, "listing_revision": VERSION, "seller_id": ID, "seller_display_name": TEXT,
        "sku_id": ID, "policy": ref("Policy"), "public_spec": ref("PublicSpec"), "price": ref("Price"),
        "kernel_bindings": arr(ref("KernelBinding"), 50, 1),
        "availability": enum("AVAILABLE", "SCHEDULED", "BUSY", "UNAVAILABLE"), "evidence_refs": arr(ref("EvidenceRef")),
        "device_displays": arr(ref("DeviceDisplay"),50,1), "deadline_sec": VERSION},
        ["listing_id", "listing_revision", "seller_id", "seller_display_name", "sku_id", "policy", "public_spec", "price", "kernel_bindings", "availability", "evidence_refs"],
        description="NB新售投影另提供device_displays具体型号与deadline_sec；数据面内容不出现在公开字段。")
    s["QuoteWrite"] = obj({"listing_id": ID, "listing_revision": VERSION, "sku_id": ID, "policy": ref("Policy"),
        "public_spec": ref("PublicSpec"), "budget_fen": UINT, "desired_region": TEXT, "quantity": {"type": "integer", "minimum": 1, "maximum": 100}})
    s["ContractSnapshot"] = obj({"seller_id": ID, "listing_id": ID, "listing_revision": VERSION, "device_ids": arr(ID, 50, 1),
        "sku_id": ID, "policy": ref("Policy"), "public_spec": ref("PublicSpec"), "price": ref("Price"),
        "kernel_bindings": arr(ref("KernelBinding"), 50, 1),
        "total_budget_fen": UINT, "seller_price_fen": UINT, "buyer_fee_fen": UINT,
        "deadline_sec": VERSION, "same_seller_retries": {"const": 1}, "evidence_refs": arr(ref("EvidenceRef")),
        "contract_hash": HASH, "contract_schema_version": {"const": "3.0-draft"}})
    s["Quote"] = obj({"quote_id": ID, "state": enum("VALID", "EXPIRED", "CONSUMED", "CANCELED"), "version": VERSION,
        "contract": ref("ContractSnapshot"), "created_at": TIME, "expires_at": TIME})
    s["OrderWrite"] = obj({"quote_id": ID, "contract_hash": HASH, "disclosure_version": ID, "disclosure_accepted_at": TIME,
        "caller_key": ID, "replaces_order_id": ID}, ["quote_id", "contract_hash", "disclosure_version", "disclosure_accepted_at", "caller_key"])
    s["Order"] = obj({"order_id": ID, "buyer_id": ID, "seller_id": ID, "version": VERSION,
        "state": enum("CREATED", "WAITING_PAYMENT", "READY", "FULFILLING", "DELIVERY_PENDING", "COMPLETED", "CLOSED", "REVIEW"),
        "contract": ref("ContractSnapshot"), "payment_id": ID, "job_id": ID, "rental_session_id": ID,
        "created_at": TIME, "updated_at": TIME}, ["order_id", "buyer_id", "seller_id", "version", "state", "contract", "created_at", "updated_at"])
    s["PaymentIntentWrite"] = obj({"expected_order_version": VERSION, "channel_capability_ref": ID, "return_target_id": ID},
        ["expected_order_version", "channel_capability_ref"], description="return_target为已登记安全引用，不接受任意跳转URL。实际渠道交互另按正式协议。")
    s["Payment"] = obj({"payment_id": ID, "order_id": ID, "seller_id": ID, "version": VERSION,
        "state": enum("CREATED", "PENDING", "AUTHORIZED", "SETTLED", "FAILED", "UNKNOWN", "CLOSED"),
        "environment": enum("SANDBOX", "PRODUCTION"), "amount_fen": UINT, "settled_fen": UINT,
        "channel_reference": {"type": "string", "pattern": "^[A-Za-z0-9_]{1,128}$", "maxLength": 128,
            "description": "原渠道交易参考号；不是本站entity_id，Machine Pay为32位数字trade_no。"},
        "channel_action_ref": {"type": "string", "pattern": "^[A-Za-z0-9_]{1,128}$", "maxLength": 128,
            "description": "原渠道预付参考号，不是URL、付款凭证或小程序trade_no。"}, "updated_at": TIME},
        ["payment_id", "order_id", "seller_id", "version", "state", "environment", "amount_fen", "settled_fen", "updated_at"])
    s["PaymentOption"] = obj({"channel_capability_ref": ID,
        "goods_name": {"type": "string", "minLength": 1, "maxLength": 128}})
    s["PaymentOptions"] = obj({"order_id": ID, "seller_id": ID, "contract_hash": HASH,
        "expected_order_version": VERSION, "amount_fen": {**UINT, "minimum": 1, "maximum": 5000},
        "currency": {"const": "CNY"}, "environment": enum("SANDBOX", "PRODUCTION"),
        "items": arr(ref("PaymentOption"), 8, 1)},
        description="当前本人原订单的可选原卖家收款能力；当前只开放获准的零费用档，未选择/预创建/收款/授予执行权。")
    s["MachineProofRecovery"] = obj({"recovery_id": ID, "payment_id": ID,
        "state": enum("PENDING", "VERIFYING", "VERIFIED", "UNKNOWN", "RETIRED"), "expires_at": TIME},
        description="原凭据恢复元数据，不含Payment-Proof/client_session/预付参考号；提交202不是实付、资金准入或执行。")
    s["MachinePayChallenge"] = obj({"error": obj({"type": {"const": "payment_required"},
        "code": {"const": "payment_required"}, "message": {"type": "string", "minLength": 1, "maxLength": 256},
        "param": {"type": "null"}}), "payment_id": ID,
        "amount": {"type": "string", "pattern": "^(?:0|[1-9][0-9]?)\\.[0-9]{2}$"},
        "currency": {"const": "CNY"}, "pay_before": TIME},
        description="仅本人原PENDING付款的402挑战；amtPaymentLink是同一已提交预付参考号，不是URL/trade_no/执行权。")
    s["AssetWrite"] = obj({"order_id": ID, "kind": enum("PLAINTEXT_INPUT", "CIPHER_INPUT", "PLAINTEXT_RESULT", "CIPHER_RESULT", "SELECTIVE_EVIDENCE"),
        "media_type": TEXT, "size_bytes": {**UINT, "maximum": 67108864}, "sha256": HASH, "attempt_id": ID,
        "fencing_token": COUNTER}, ["order_id", "kind", "media_type", "size_bytes", "sha256"])
    s["Asset"] = obj({"asset_id": ID, "order_id": ID, "version": VERSION,
        "state": enum("REGISTERED", "UPLOADING", "VERIFIED", "REJECTED", "EXPIRED", "DELETED"),
        "size_bytes": UINT, "sha256": HASH, "expires_at": TIME, "transfer_grant_ref": ID},
        ["asset_id", "order_id", "version", "state", "size_bytes", "sha256", "expires_at"])
    s["AssetCompleteWrite"] = obj({"expected_version": VERSION, "sha256": HASH, "size_bytes": UINT,
        "upload_manifest_hash": HASH})
    s["JobWrite"] = obj({"order_id": ID, "expected_order_version": VERSION, "input_asset_refs": arr(ID, 50, 1),
        "encryption_intent_id": ID, "caller_key": ID, "deadline_at": TIME},
        ["order_id", "expected_order_version", "caller_key", "deadline_at"],
        oneOf=[{"required": ["input_asset_refs"], "not": {"required": ["encryption_intent_id"]}},
               {"required": ["encryption_intent_id"], "not": {"required": ["input_asset_refs"]}}],
        description="明文引用已就绪输入；E2E先建立INPUT_PENDING及PREPARED上下文，无执行权、不占GPU。拿到attempt/token/recipient后才认证加密上传并提交envelopes；完成准入才ISSUED。")
    s["Job"] = obj({"job_id": ID, "order_id": ID, "seller_id": ID, "version": VERSION,
        "state": enum("INPUT_PENDING", "QUEUED", "RUNNING", "VALIDATING", "WAITING_BUYER", "ACCEPTED", "FAILED", "CANCELED", "UNVERIFIED"),
        "current_attempt_id": ID, "current_fencing_token": COUNTER, "recipient_id": ID,
        "accepted_attempt_id": ID, "deadline_at": TIME,
        "failure_code": ID}, ["job_id", "order_id", "seller_id", "version", "state", "deadline_at"])
    s["Result"] = obj({"delivery_id": ID, "job_id": ID, "attempt_id": ID, "delivery_revision": VERSION,
        "asset_refs": arr(ID, 50, 1), "manifest_hash": HASH, "acceptance_state": enum("PENDING", "PLATFORM_ACCEPTED", "BUYER_ACCEPTED", "REJECTED", "UNVERIFIED"),
        "expires_at": TIME})
    s["EncryptionIntentWrite"] = obj({"quote_id": ID, "contract_hash": HASH, "buyer_recipient_key_id": ID,
        "seller_recipient_id": ID, "expected_recipient_key_hash": HASH, "trust_policy_ref": ID})
    s["EncryptionIntent"] = obj({"intent_id": ID, "quote_id": ID, "seller_id": ID, "recipient_id": ID,
        "recipient_key_hash": HASH, "buyer_recipient_key_id": ID, "contract_hash": HASH, "expires_at": TIME, "version": VERSION})
    s["AttestationChallengeWrite"] = obj({"encryption_intent_id": ID, "challenge_nonce_b64u": {"type": "string", "pattern": "^[A-Za-z0-9_-]{43,256}$"},
        "recipient_key_hash": HASH, "verifier_policy_id": ID})
    s["AttestationChallenge"] = obj({"challenge_id": ID, "recipient_id": ID, "recipient_key_hash": HASH,
        "challenge_hash": HASH, "policy_id": ID, "expires_at": TIME})
    s["AttestationEvidence"] = obj({"challenge_id": ID, "recipient_id": ID, "evidence_asset_ref": ID,
        "evidence_digest": HASH, "issued_at": TIME, "expires_at": TIME, "revocation_source_ref": ID,
        "is_mock": BOOL}, description="原始证明单独有界对象，买方/可信验证者独立验证；平台返回不代表通过。")
    s["EnvelopeWrite"] = obj({"intent_id": ID, "attempt_id": ID, "fencing_token": COUNTER, "recipient_id": ID,
        "recipient_key_hash": HASH, "envelope_asset_ref": ID, "input_asset_refs": arr(ID, 50),
        "manifest_hash": HASH, "suite_profile_id": ID, "sender_signature": SIG},
        description="完成INPUT_PENDING的当前加密上下文；空asset集合只用于获准流式输入，附件引用须完整。仍需资金/许可/容量准入，不能仅凭封装开始执行。")
    s["ReceiptWrite"] = obj({"receipt_id": ID, "attempt_id": ID, "fencing_token": COUNTER,
        "delivery_id": ID, "delivery_revision": VERSION, "cipher_manifest_hash": HASH,
        "decision": enum("ACCEPT", "REJECT"), "signer_key_id": ID, "signature_profile_id": ID,
        "signed_at": TIME, "signature": SIG}, description="签名绑定合同/路径job等规范上下文；非空字符串不等于签名有效。")
    s["CipherChannelWrite"] = obj({"order_id": ID, "attempt_id": ID, "fencing_token": COUNTER,
        "recipient_id": ID, "transport": enum("WSS", "HTTPS_FRAMES"), "direction": enum("BUYER_TO_SELLER", "SELLER_TO_BUYER")})
    s["CipherChannel"] = obj({"channel_id": ID, "transport": enum("WSS", "HTTPS_FRAMES"),
        "connection_grant_ref": ID, "expires_at": TIME, "max_frame_bytes": {"const": 131072}, "frame_schema_version": {"const": "3.0-draft"}},
        description="引用单次有限授权而非把长效token放URL；帧协议与握手另行冻结。")
    s["RentalWrite"] = obj({"order_id": ID, "expected_order_version": VERSION, "device_id": ID,
        "environment_revision": ID, "max_duration_ms": UINT, "confirmed_budget_fen": UINT,
        "disconnect_policy": enum("STOP_AFTER_GRACE", "CONTINUE_WITHIN_CONFIRMED_LIMIT")})
    s["RentalSession"] = obj({"session_id": ID, "order_id": ID, "seller_id": ID, "device_id": ID,
        "version": VERSION, "state": enum("REQUESTED", "RESERVED", "PREPARING", "READY_WAIT_BUYER", "ACTIVE", "STOPPING", "FAULTED", "RECONCILING", "CLEANING", "CLOSED", "QUARANTINED"),
        "environment_revision": ID, "hard_deadline_at": TIME, "started_at": TIME,
        "confirmed_budget_fen": UINT, "verified_available_ms": UINT, "charge_fen": UINT,
        "cleanup_state": enum("NOT_STARTED", "PENDING", "ACKED", "FAILED")},
        ["session_id", "order_id", "seller_id", "device_id", "version", "state", "environment_revision", "confirmed_budget_fen", "cleanup_state"],
        description="未起表没有hard_deadline_at/started_at；verified_available_ms和charge_fen只在真实不可变计量记录存在时返回，不以零冒充已核实。准备TTL与已付租期分开。")
    s["RentalPreparationWrite"] = obj({"expected_version": VERSION})
    s["RentalPreparation"] = obj({"session": ref("RentalSession"), "manifest_ref": ID, "manifest_hash": HASH,
        "manifest_base64url": {"type": "string", "pattern": "^[A-Za-z0-9_-]+$", "maxLength": 21846},
        "connection_ref": ID, "resource_lock_generation": COUNTER, "prepare_until": TIME},
        description="原签名设备在原占位内领取准备元数据，manifest_hash对应解码后的原始UTF-8字节。不得视作INVOKE授权、设备ACK、真实就绪或自动下载/批准环境。原键重放不延长TTL。")
    rental_counter = {"type": "string", "pattern": "^[1-9][0-9]{0,18}$", "maxLength": 19,
        "description": "规范十进制正数，运行时上限9223372036854775807；拒绝前导零、浮点/指数及溢出，不拓宽SQL围栏。"}
    rental_version = {"type": "integer", "minimum": 1, "maximum": 9223372036854775807}
    s["RentalControlWrite"] = obj({"expected_version": rental_version, "grant_id": ID, "grant_digest": HASH,
        "resource_lock_generation": rental_counter, "terms_revision": rental_counter, "terms_hash": HASH, "sequence": rental_counter},
        description="原签名设备的持续控制元数据，无Bearer；expected_version来自原已提交grant。先落本机加密请求水位再发送，原序号/原键重放不能刷新45秒截止。")
    s["RentalControlReceipt"] = obj({"profile_id": enum("P11_RENTAL_CONTROL_ED25519_1"), "grant_id": ID, "grant_digest": HASH,
        "order_id": ID, "session_id": ID, "seller_id": ID, "device_id": ID, "resource_id": ID,
        "resource_lock_generation": rental_counter, "terms_revision": rental_counter, "terms_hash": HASH,
        "kernel_environment_digest": HASH, "manifest_hash": HASH, "hard_deadline": TIME,
        "sequence": rental_counter, "decision": enum("ALLOW", "STOP"), "issued_at": TIME, "expires_at": TIME,
        "issuer_key_id": ID, "signature": {"type": "string", "pattern": "^[A-Za-z0-9_-]{86}$", "minLength": 86, "maxLength": 86}},
        description="固定LF字段转录的Ed25519签名；有效期最长45秒且不超原JWT/已付hard deadline。STOP不可在同grant恢复；控制响应不付费续租、不代表物理票据、可用区间或清理证据。")
    rental_claims = obj({"profile_id": enum("P11_RENTAL_ACCESS_EDDSA_1"), "iss": ID, "sub": ID, "aud": ID, "jti": ID,
        "iat": UINT, "nbf": UINT, "exp": UINT, "order_id": ID, "session_id": ID, "seller_id": ID, "device_id": ID,
        "resource_id": ID, "resource_lock_generation": rental_counter, "terms_revision": rental_counter,
        "terms_hash": HASH, "environment_revision": ID, "kernel_environment_digest": HASH, "manifest_ref": ID,
        "manifest_hash": HASH, "scope": arr(enum("INVOKE", "QUEUE_SELF", "CANCEL_SELF", "EXPORT_SELF"), 4, 1),
        "hard_deadline": TIME, "mode": enum("GPU_RENTAL"), "privacy": enum("STANDARD")})
    s["RentalGrantExpectation"] = obj({"profile_id": enum("P11_RENTAL_GRANT_EXPECTATION_1"),
        "grant_metadata": obj({"profile_id": enum("P11_RENTAL_ACCESS_EDDSA_1"), "issuer_key_id": ID, "digest": HASH, "safe_claims": rental_claims}),
        "session_version": rental_version, "connection_ref": ID},
        description="原设备从明确配置且认证的控制源独立读取的原DB安全元数据，无Bearer。与本机原批准manifest完整绑定后才验证调用者token；不得哈希调用者token充当独立摘要。只读不构成ALLOW或环境批准。")
    s["RentalReadyWrite"] = obj({"expected_version": VERSION, "environment_revision": ID,
        "connection_evidence_ref": ID, "readiness_evidence_ref": ID, "confirmed_budget_fen": UINT},
        description="设备就绪由设备证据提交，买方ready仍独立确认；服务器原子判断双端条件。")
    s["RentalRenewalWrite"] = obj({"expected_version": VERSION, "quote_id": ID, "new_hard_deadline_at": TIME,
        "new_total_budget_fen": UINT, "payment_capability_ref": ID, "confirmed_at": TIME})
    s["UsageIntervalWrite"] = obj({"expected_version": VERSION, "sequence": COUNTER, "starts_at": TIME,
        "ends_at": TIME, "monotonic_duration_ms": UINT, "source": enum("DEVICE", "PLATFORM", "CORROBORATED"),
        "evidence_ref": ID}, description="服务器验证不未来/不重叠/可信性；不自动相信设备单方面自报。")
    s["ExportWrite"] = obj({"expected_version": VERSION, "asset_refs": arr(ID, 50, 1)},
        description="只申请合法现有对象导出；不接受主机文件路径。")
    s["RouteContractWrite"] = obj({"confirmed_order_id": ID, "seller_id": ID, "listing_id": ID, "listing_revision": VERSION,
        "policy": ref("Policy"), "budget_per_call_fen": UINT, "total_budget_fen": UINT,
        "max_call_count": VERSION, "expires_at": TIME, "purchase_authorization_ref": ID,
        "recipient_id": ID, "recipient_key_hash": HASH},
        ["confirmed_order_id", "seller_id", "listing_id", "listing_revision", "policy", "budget_per_call_fen", "total_budget_fen", "max_call_count", "expires_at", "purchase_authorization_ref"],
        description="confirmed_order_id绑定原订单；purchase_authorization_ref引用同单原始payments.id，不是客户端自报支付。R015仅实现PLAINTEXT/STANDARD和三种native文本profile；E2E/租赁拒绝，不自动降级。配置不授予执行权。",
        allOf=[{"if": {"properties": {"policy": {"properties": {"service_mode": {"const": "E2E"}}, "required": ["service_mode"]}}, "required": ["policy"]},
                "then": {"required": ["recipient_id", "recipient_key_hash"]}}])
    s["RouteContract"] = obj({"route_id": ID, "buyer_id": ID, "version": VERSION,
        "definition": ref("RouteContractWrite"), "state": enum("ACTIVE", "SUSPENDED", "EXPIRED", "REVOKED"),
        "remaining_budget_fen": UINT, "used_calls": UINT, "contract_hash": HASH,
        "public_model": ID, "protocol_profile_revision": TEXT, "order_contract": {"type": "object"}},
        ["route_id", "buyer_id", "version", "definition", "state", "remaining_budget_fen", "used_calls", "contract_hash"],
        description="R015已实现响应额外给出冻结订单快照、模型及profile修订；历史设计示例不构成实际支付/执行资格。used_calls当前为0，调用签发和调用次数约束尚未接通。")
    s["ApiKeyWrite"] = obj({"label": TEXT, "scopes": arr(enum("ROUTE_INVOKE", "ORDER_READ", "ASSET_READ", "MARKET_READ"), 4, 1),
        "route_ids": arr(ID, 50), "expires_at": TIME}, ["label", "scopes", "expires_at"])
    s["ApiKey"] = obj({"key_id": ID, "fingerprint": HASH, "label": TEXT, "scopes": arr(TEXT, 20),
        "route_ids": arr(ID, 50), "expires_at": TIME, "state": enum("ACTIVE", "REVOKED", "EXPIRED")})
    s["ApiKeyCreated"] = obj({"key": ref("ApiKey"), "secret_once": {"type": "string", "minLength": 32, "maxLength": 4096, "readOnly": True}})
    s["RefundWrite"] = obj({"expected_order_version": VERSION, "reason_code": ID, "requested_fen": UINT,
        "evidence_refs": arr(ID, 50)}, ["expected_order_version", "reason_code", "requested_fen"])
    s["Refund"] = obj({"refund_id": ID, "order_id": ID, "payment_id": ID, "version": VERSION,
        "state": enum("REQUESTED", "PROCESSING", "SUCCEEDED", "FAILED", "UNKNOWN"), "requested_fen": UINT,
        "confirmed_fen": UINT, "updated_at": TIME})
    s["Settlement"] = obj({"settlement_id": ID, "seller_id": ID, "version": VERSION,
        "state": enum("PENDING_EVIDENCE", "DISPUTED", "CHANNEL_ELIGIBLE", "SUBMITTED", "SETTLED", "UNKNOWN", "REVERSED", "FAILED"),
        "ledger_refs": arr(ID, 100, 1), "gross_trade_fen": UINT, "commission_fen": UINT, "channel_cost_fen": UINT,
        "seller_net_fen": UINT, "channel_reference": ID, "updated_at": TIME},
        ["settlement_id", "seller_id", "version", "state", "ledger_refs", "gross_trade_fen", "commission_fen", "channel_cost_fen", "seller_net_fen", "updated_at"])
    s["ReviewWrite"] = obj({"rating": {"type": "integer", "minimum": 1, "maximum": 5},
        "comment": {"type": "string", "maxLength": 2000}, "visibility_consent_version": ID})
    s["DisputeWrite"] = obj({"order_id": ID, "reason_code": ID, "statement": {"type": "string", "minLength": 1, "maxLength": 4000},
        "selective_evidence_refs": arr(ID, 20), "requested_resolution": enum("REFUND", "CORRECTION", "EXPLANATION", "OTHER")})
    s["Dispute"] = obj({"dispute_id": ID, "order_id": ID, "version": VERSION,
        "state": enum("OPEN", "WAITING_PARTIES", "REVIEWING", "DECIDED", "APPEALED", "CLOSED"),
        "reason_code": ID, "decision_code": ID, "evidence_refs": arr(ID, 50), "updated_at": TIME},
        ["dispute_id", "order_id", "version", "state", "reason_code", "evidence_refs", "updated_at"])
    s["AppealWrite"] = obj({"expected_version": VERSION, "reason_code": ID,
        "statement": {"type": "string", "minLength": 1, "maxLength": 4000}, "new_evidence_refs": arr(ID, 20)})
    s["NativeRequestSpec"] = obj({"protocol_profile_id":enum("P11_CHAT_TEXT_NATIVE_1","P11_RESPONSES_TEXT_NATIVE_1","P11_MESSAGES_TEXT_NATIVE_1"),"public_model":TEXT,"max_output_tokens":{"type":"integer","minimum":1,"maximum":1048576},"stream":BOOL})
    s["NativeExecutionManifest"] = obj({"profile_id":enum("P11_NATIVE_TEXT_MANIFEST_1"),"execution_manifest_ref":ID,"job_id":ID,"attempt_id":ID,"order_id":ID,"route_id":ID,"seller_id":ID,"device_id":ID,"resource_id":ID,"capability_id":ID,"resource_lock_generation":COUNTER,"fencing_token":COUNTER,"contract_hash":HASH,"kernel_environment_ref":ID,"kernel_environment_digest":HASH,"engine_kind":TEXT,"engine_release":TEXT,"model_digest":HASH,"recipe_digest":HASH,"request_spec":ref("NativeRequestSpec"),"input_token_limit":{"type":"integer","minimum":1,"maximum":9007199254740991},"input_asset_ref":ID,"input_ciphertext_digest":HASH,"input_bytes":{"type":"integer","minimum":1,"maximum":262144},"mode":enum("PLAINTEXT"),"privacy":enum("STANDARD"),"hard_deadline":TIME})
    s["NativeTextInput"] = {"type":"object","description":"原始OpenAI Chat/Responses或Anthropic Messages文本JSON字节，最大262144字节；不封装、不重写、不加入平台字段。三种档位沿gateway协议验证，不是任意JSON许可。"}
    s["LeaseClaimWrite"] = obj({"device_id": ID, "capability_id": ID, "claim_key": {**ID, "minLength":8, "description":"先持久保存的原领取命令ID；必须与Idempotency-Key完全一致；丢回执复用原值，不作lease ID或新轮询键。"}, "expected_device_version": {**VERSION,"maximum":2147483646}})
    s["Lease"] = obj({"lease_id": ID, "job_id": ID, "attempt_id": ID, "order_id": ID, "seller_id": ID, "device_id": ID,
        "resource_id": ID, "resource_lock_generation": COUNTER,
        "capability_id": ID, "execution_manifest_ref": ID, "execution_manifest_hash": HASH,
        "kernel_environment_digest": HASH,
        "lease_revision": VERSION, "issued_at": TIME, "not_before": TIME, "hard_deadline": TIME,
        "fencing_token": COUNTER, "expires_at": TIME, "contract_hash": HASH, "input_asset_refs": arr(ID, 50),
        "envelope_ref": ID, "signature_profile_id": ID, "signature": SIG},
        ["lease_id", "job_id", "attempt_id", "order_id", "seller_id", "device_id", "resource_id", "resource_lock_generation",
         "capability_id", "execution_manifest_ref", "execution_manifest_hash", "kernel_environment_digest", "lease_revision", "issued_at", "not_before", "hard_deadline",
         "fencing_token", "expires_at", "contract_hash", "signature_profile_id", "signature"])
    s["ProgressAck"] = obj({"ack": ref("Ack"), "action": enum("CONTINUE", "STOP", "NO_CHANGE"), "lease": ref("Lease")},
        ["ack", "action"], allOf=[
            {"if": {"properties": {"action": {"const": "CONTINUE"}}, "required": ["action"]},
             "then": {"required": ["lease"]}, "else": {"not": {"required": ["lease"]}}}],
        description="CONTINUE必须携同lease_id/attempt/token/resource代次的较新签名lease_revision；客户端核签/硬截止后才续本地有效权。普通Ack或网络成功不延长执行。STOP撤权；NO_CHANGE不延长。")
    s["ProgressWrite"] = obj({"lease_id": ID, "fencing_token": COUNTER, "sequence": COUNTER,
        "phase": enum("ACKED", "RUNNING", "UPLOADING", "FAILED", "CANCELED"),
        "fraction": {"type": "number", "minimum": 0, "maximum": 1}, "safe_reason_code": ID},
        ["lease_id", "fencing_token", "sequence", "phase"])
    s["DeliveryWrite"] = obj({"lease_id": ID, "fencing_token": COUNTER, "delivery_revision": VERSION,
        "asset_refs": arr(ID, 50, 1), "manifest_hash": HASH, "engine_result_ref": ID})
    s["TokenUsageWrite"] = obj({"lease_id": ID, "fencing_token": COUNTER, "sequence": COUNTER,
        "model_digest": HASH, "tokenizer_profile_id": ID, "input_tokens": UINT, "output_tokens": UINT,
        "cached_tokens": UINT, "reasoning_tokens": UINT, "source_evidence_ref": ID, "is_final": BOOL},
        description="这是待核验用量证据，不因设备提交即变成可收费账。重复计数/估计不得收费。")
    s["CleanupWrite"] = obj({"lease_id": ID, "fencing_token": COUNTER, "cleanup_manifest_hash": HASH,
        "state": enum("ACKED", "FAILED"), "work_stopped": BOOL, "tokens_revoked": BOOL,
        "workspace_cleared": BOOL, "recorded_at": TIME, "signature_profile_id": enum("P11_DEVICE_CLEANUP_1", "P11_DEVICE_CLEANUP_RECOVERY_1"), "signature": SIG,
        "recovery_of": ID}, ["lease_id", "fencing_token", "cleanup_manifest_hash", "state", "work_stopped", "tokens_revoked", "workspace_cleared", "recorded_at", "signature_profile_id", "signature"],
        allOf=[{"if": {"required": ["recovery_of"]}, "then": {"properties": {"signature_profile_id": {"const": "P11_DEVICE_CLEANUP_RECOVERY_1"}, "state": {"const": "ACKED"}, "work_stopped": {"const": True}, "tokens_revoked": {"const": True}, "workspace_cleared": {"const": True}}}, "else": {"properties": {"signature_profile_id": {"const": "P11_DEVICE_CLEANUP_1"}}}}],
        description="原FAILED清理不可改写。recovery_of只引用原失败回执，使用独立域签名并另存恢复历史；全部实际清理事实齐全才释放原owner，原租约保持撤销，不恢复执行或计费。")
    s["EvidenceWrite"] = obj({"kind": s["EvidenceRef"]["properties"]["kind"], "scope_ref": ID, "asset_ref": ID,
        "digest": HASH, "valid_until": TIME, "review_decision": enum("APPROVED", "REJECTED", "NEEDS_REVIEW"),
        "review_reason_code": ID, "is_mock": BOOL})
    s["ReleaseWrite"] = obj({"seller_id": ID, "device_ids": arr(ID, 50, 1), "listing_id": ID,
        "policy": ref("Policy"), "evidence_refs": arr(ID, 50, 1), "release_manifest_hash": HASH,
        "expected_listing_revision": VERSION})
    s["FeatureGateWrite"] = obj({"gate_id": ID, "scope_ref": ID, "enabled": BOOL, "expected_version": VERSION,
        "reason_code": ID, "approved_release_ref": ID},
        ["gate_id", "scope_ref", "enabled", "expected_version", "reason_code"],
        allOf=[{"if": {"properties": {"enabled": {"const": True}}, "required": ["enabled"]}, "then": {"required": ["approved_release_ref"]}}])
    s["SettlementBatchWrite"] = obj({"settlement_ids": arr(ID, 100, 1), "eligibility_evidence_ref": ID,
        "reconciliation_run_ref": ID}, description="金额/收款对象从合格权威账读取，客户端不能提交任意账户金额。")
    s["BatchActionWrite"] = obj({"expected_version": VERSION, "review_evidence_ref": ID})
    s["SettlementBatch"] = obj({"batch_id": ID, "version": VERSION, "state": enum("DRAFT", "REVIEWED", "SUBMITTED", "UNKNOWN", "RECONCILED", "FAILED"),
        "settlement_ids": arr(ID, 100, 1), "created_by": ID, "reviewed_by": ID, "channel_reference": ID},
        ["batch_id", "version", "state", "settlement_ids", "created_by"])
    s["AuditEvent"] = obj({"audit_id": ID, "actor_id": ID, "actor_role": TEXT, "action": ID,
        "resource_ref": ID, "decision": enum("ALLOW", "DENY", "CHANGE", "REVIEW"), "reason_code": ID,
        "evidence_refs": arr(ID, 50), "recorded_at": TIME, "request_id": ID})
    s["SelfProfile"] = obj({"user_id": ID, "roles": arr(enum("BUYER", "SELLER", "SUPPORT", "OPERATOR", "FINANCE", "AUDITOR"), 6, 1),
        "permission_scope_ids": arr(ID, 100), "identity_state": enum("UNVERIFIED", "VERIFIED", "SUSPENDED"), "version": VERSION})
    s["ConsentWrite"] = obj({"document_version": ID, "purpose": enum("TRADE", "PRIVACY", "LAN", "SELECTIVE_DISCLOSURE"),
        "scope_ref": ID, "accepted": BOOL, "confirmed_at": TIME})
    s["ResourcePolicyWrite"] = obj({"expected_version": VERSION, "windows": arr(ref("ScheduleWindow"), 100),
        "sharing_enabled": BOOL, "active_slots": {"const": 1}, "minimum_free_disk_bytes": UINT,
        "minimum_battery_percent": {"type": "integer", "minimum": 0, "maximum": 100},
        "maximum_temperature_celsius": {"type": "number", "minimum": 1, "maximum": 120},
        "charging_required": BOOL, "stop_policy": enum("DRAIN", "FORCE_WITH_RESPONSIBILITY")},
        ["expected_version", "windows", "sharing_enabled", "active_slots", "minimum_free_disk_bytes", "stop_policy"])
    s["CatalogEntry"] = obj({"entry_id": ID, "kind": enum("MODEL", "WORKFLOW", "PROTOCOL_PROFILE", "KERNEL_ENVIRONMENT", "NODE_ALLOWLIST"),
        "revision": VERSION, "name": TEXT, "digest": HASH, "allowed_policy_refs": arr(ID, 20),
        "evidence_refs": arr(ref("EvidenceRef")), "state": enum("DRAFT", "QUALIFIED", "PUBLISHED", "REVOKED")})
    s["Notification"] = obj({"notification_id": ID, "category": enum("ORDER", "RESULT", "FINANCE", "DISPUTE", "DEVICE", "SECURITY"),
        "resource_ref": ID, "safe_message_code": ID, "recorded_at": TIME, "read": BOOL})
    s["Bill"] = obj({"order_id": ID, "version": VERSION, "paid_fen": UINT, "retained_gmv_fen": UINT,
        "commission_fen": UINT, "buyer_fee_fen": UINT, "channel_fee_fen": UINT, "seller_net_fen": UINT,
        "refunded_fen": UINT, "compensation_refs": arr(ID, 50), "ledger_refs": arr(ID, 100),
        "calculation_evidence_refs": arr(ID, 50), "currency": {"const": "CNY"}})
    s["DeletionWrite"] = obj({"scope_ref": ID, "data_categories": arr(enum("INPUT", "RESULT", "CONTENT_DERIVATIVE", "LOCAL_KEY_REFERENCE"), 4, 1),
        "reason_code": ID, "confirmed_at": TIME}, description="可保留合法必要账证；本地私钥不由平台删除/恢复。")
    s["RentalDeviceReadyWrite"] = obj({"expected_version": VERSION, "environment_revision": ID,
        "resource_lock_generation": COUNTER, "connection_evidence_ref": ID, "readiness_evidence_ref": ID})
    s["RentalCleanupWrite"] = obj({"expected_version": VERSION, "resource_lock_generation": COUNTER,
        "work_stopped": {"const": True}, "tokens_revoked": {"const": True}, "workspace_cleared": {"const": True},
        "cleanup_manifest_hash": HASH, "signature_profile_id": ID, "signature": SIG},
        description="这是待核验清理证据；服务端还需当前锁代次和残留验证。失败用安全progress故障报告，不谎报ACK。")
    s["DisputeDecisionWrite"] = obj({"expected_version": VERSION, "decision_code": ID,
        "responsibility": enum("BUYER", "SELLER", "PLATFORM", "CHANNEL", "UNDETERMINED"),
        "evidence_refs": arr(ID, 50, 1), "refund_proposal_ref": ID, "compensation_policy_ref": ID},
        ["expected_version", "decision_code", "responsibility", "evidence_refs"])
    s["AssetGrantWrite"] = obj({"expected_version": VERSION, "purpose": enum("UPLOAD", "DOWNLOAD", "RESUME"),
        "requested_range_start": UINT, "requested_range_end": UINT}, ["expected_version", "purpose"])
    s["AssetGrant"] = obj({"grant_id": ID, "asset_id": ID, "purpose": enum("UPLOAD", "DOWNLOAD", "RESUME"),
        "access_uri": {"type": "string", "format": "uri", "pattern": "^https://", "maxLength": 4096},
        "expires_at": TIME, "cipher_only": BOOL, "allowed_range_start": UINT, "allowed_range_end": UINT},
        ["grant_id", "asset_id", "purpose", "access_uri", "expires_at", "cipher_only"],
        description="本人单对象短时授权，URL不得进入日志/通知；E2E平台只发密文对象，解密端在买方可信域。")
    s["RentalAccessWrite"] = obj({"expected_version": VERSION, "scopes": arr(enum("INVOKE", "QUEUE_SELF", "CANCEL_SELF", "EXPORT_SELF"), 4, 1)})
    s["RentalAccess"] = obj({"grant_id": ID, "session_id": ID, "session_version": VERSION, "scopes": arr(TEXT, 4, 1),
        "expires_at": TIME, "connection_ref": ID, "kernel_environment_digest": HASH,
        "credential_state": enum("ISSUED_ONCE", "NOT_REPLAYABLE"),
        "credential_once": {"type": "string", "minLength": 32, "maxLength": 4096, "readOnly": True}},
        ["grant_id", "session_id", "session_version", "scopes", "expires_at", "connection_ref", "kernel_environment_digest", "credential_state"],
        allOf=[{"if": {"properties": {"credential_state": {"const": "ISSUED_ONCE"}}, "required": ["credential_state"]},
                "then": {"required": ["credential_once"]}, "else": {"not": {"required": ["credential_once"]}}}],
        description="仅本会话受控应用，无主机/shell权限。P11_RENTAL_ACCESS_EDDSA_1 / golang-jwt/jwt v5.3.1/MIT签名绑定原seller/device/resource代次、terms/hash、环境、scope与硬截止。首次提交后返回ISSUED_ONCE；原键重放NOT_REPLAYABLE且没有credential_once，禁止把Bearer放入幂等缓存或事件。丢失首响应须明确新键/当前版本替换授权，旧授权永久撤销。平台事务和HTTP为R026未验证源码，端侧/45秒控制接线与POC-10资格仍待。")
    s["MeterStatement"] = obj({"session_id": ID, "revision": VERSION, "verified_billable_ms": UINT,
        "confirmed_budget_fen": UINT, "charge_fen": UINT, "paid_fen": UINT, "refund_fen": UINT,
        "intervals": arr(obj({"sequence": COUNTER, "starts_at": TIME, "ends_at": TIME, "verified_ms": UINT, "evidence_ref": ID}), 100),
        "interval_cursor": {"type": ["string", "null"], "maxLength": 512},
        "price_segment_refs": arr(ID, 100, 1), "calculation_evidence_ref": ID},
        description="区间分页不改变整会话累计计费；同价续租只累计取整一次，修订追加冲正。")
    s["RecipientWrite"] = obj({"role": enum("BUYER_RETURN", "SELLER_EXECUTION"), "key_profile_id": ID,
        "public_key_b64u": {"type": "string", "minLength": 32, "maxLength": 8192, "pattern": "^[A-Za-z0-9_-]+$"},
        "public_key_hash": HASH, "gateway_identity_ref": ID, "expires_at": TIME, "identity_evidence_ref": ID})
    s["Recipient"] = obj({"recipient_id": ID, "owner_ref": ID, "role": enum("BUYER_RETURN", "SELLER_EXECUTION"),
        "version": VERSION, "key_id": ID, "key_profile_id": ID, "public_key_b64u": {"type": "string", "maxLength": 8192},
        "public_key_hash": HASH, "state": enum("ACTIVE", "EXPIRED", "REVOKED"), "expires_at": TIME, "trust_evidence_refs": arr(ID, 50)},
        description="仅公钥目录；平台声明不代替独立端点信任/增强证明，平台无内容私钥。")
    s["RecipientRotationWrite"] = obj({"expected_version": VERSION, "new_key": ref("RecipientWrite"),
        "rotation_evidence_ref": ID, "old_key_signature": SIG, "reidentity_evidence_ref": ID},
        ["expected_version", "new_key", "rotation_evidence_ref"],
        oneOf=[{"required": ["old_key_signature"], "not": {"required": ["reidentity_evidence_ref"]}},
               {"required": ["reidentity_evidence_ref"], "not": {"required": ["old_key_signature"]}}],
        description="旧钥签新钥或明确重新身份核验；买方仍需独立认可轮换，不静默改在途收件端。")
    # R004: authentication is a distinct, single-use control flow, not an API key.
    s["SelfProfile"]["properties"]["roles"]["minItems"] = 0
    s["AuthChallengeWrite"] = {"oneOf": [
        obj({"client_type": enum("WEB", "MINIAPP"), "code_challenge": {"type": "string", "pattern": "^[A-Za-z0-9_-]{43}$"}, "proof_profile": {"const": ""}}, ["client_type", "code_challenge"]),
        obj({"client_type": {"const": "MINIAPP"}, "proof_profile": {"const": "ALIPAY_NATIVE_NONCE_1"}, "code_challenge": {"const": ""}}, ["client_type", "proof_profile"])],
        "description": "WEB及原有MINIAPP使用客户端PKCE；ALIPAY_NATIVE_NONCE_1仅原生MINIAPP显式选择服务端一次性证明，不冒称客户端PKCE。"}
    s["AuthChallenge"] = obj({"challenge_id": ID, "client_type": enum("WEB", "MINIAPP"),
        "expires_at": TIME, "authorization_url": {"type": "string", "format": "uri", "maxLength": 2048},
        "proof_profile": {"const": "ALIPAY_NATIVE_NONCE_1"},
        "native_code_verifier": {"type": "string", "pattern": "^[A-Za-z0-9_-]{43}$", "readOnly": True}},
        ["challenge_id", "client_type", "expires_at"], allOf=[
            {"if": {"required": ["proof_profile"]}, "then": {"properties": {"client_type": {"const": "MINIAPP"}}, "required": ["native_code_verifier"], "not": {"required": ["authorization_url"]}}},
            {"if": {"required": ["native_code_verifier"]}, "then": {"required": ["proof_profile"]}}])
    s["SessionWrite"] = obj({"challenge_id": ID,
        "auth_code": {"type": "string", "minLength": 1, "maxLength": 512, "writeOnly": True},
        "code_verifier": {"type": "string", "pattern": "^[A-Za-z0-9._~-]{43,128}$", "writeOnly": True},
        "web_state": ID}, ["challenge_id", "auth_code", "code_verifier"])
    s["SessionView"] = obj({"session_id": ID, "client_type": enum("WEB", "MINIAPP"),
        "expires_at": TIME, "profile": ref("SelfProfile"),
        "csrf_token": {"type": "string", "pattern": "^[a-f0-9]{64}$", "readOnly": True},
        "access_token": {"type": "string", "minLength": 32, "maxLength": 256, "readOnly": True}},
        ["session_id", "client_type", "expires_at", "profile"],
        allOf=[{"if": {"properties": {"client_type": {"const": "WEB"}}},
                "then": {"required": ["csrf_token"], "not": {"required": ["access_token"]}}}],
        description="WEB只通过HttpOnly Cookie收会话；MINIAPP仅首次签发返回access_token。GET不重显原值，OAuth令牌从不返回。")
    return s


def _make_openapi_before_blind_transfer() -> dict:
    schemas = make_schemas()
    error_codes = {400: "输入/帧结构错误", 401: "未认证或凭据已撤销", 403: "权限/隐私/资格/证据不满足",
        404: "资源不存在或不可见", 409: "状态/幂等/资金或执行未知冲突", 410: "报价或对象已过期",
        413: "输入过大", 415: "媒体类型不支持", 422: "能力或字段不支持", 429: "速率/容量受限",
        502: "后端/加密流不完整", 503: "能力不可用", 504: "已超合同期限"}
    responses = {str(code): {"description": text, "content": {"application/json": {"schema": ref("SafeError")}}}
                 for code, text in error_codes.items()}
    paths: dict = {}

    def add(method: str, path: str, operation: str, tag: str, summary: str, response: str,
            request: str | None = None, scopes: tuple = (), *, list_of: bool = False,
            security: str = "BearerAuth", versioned: bool = False, statuses: tuple = (), description: str = ""):
        import re
        parameters = [{"name": name, "in": "path", "required": True, "schema": ID}
                      for name in re.findall(r"\{([^}]+)\}", path)]
        auth_single_use = operation in ("createAuthChallenge", "createUserSession", "revokeUserSession")
        if method in ("post", "patch", "delete") and not auth_single_use:
            parameters.append({"name": "Idempotency-Key", "in": "header", "required": True,
                "schema": {"type": "string", "minLength": 8, "maxLength": 128},
                "description": "同主体/操作/资源范围同键同输入复用；不同输入409。未知结果先查询。"})
        if versioned:
            parameters.append({"name": "If-Match", "in": "header", "required": True,
                "schema": {"type": "string", "pattern": '^"[1-9][0-9]*"$'}, "description": "当前资源版本ETag；只改未来修订。"})
        if list_of:
            parameters += [{"name": "cursor", "in": "query", "schema": {"type": "string", "maxLength": 512}},
                {"name": "limit", "in": "query", "schema": {"type": "integer", "minimum": 1, "maximum": 100, "default": 20}}]
            response_name = response + "Page"
            schemas[response_name] = obj({"items": arr(ref(response)), "next_cursor": {"type": ["string", "null"], "maxLength": 512}}, ["items", "next_cursor"])
        else:
            response_name = response
        status = "201" if method == "post" and operation.startswith(("create", "register", "enroll")) else "200"
        ok = {"description": "设计响应；不是运行证据。跨对象归属、状态与资金门槛仍在服务端验证。",
            "headers": {"X-Request-ID": {"schema": ID}, "Date": {"schema": {"type": "string"}}},
            "content": {"application/json": {"schema": ref(response_name)}}}
        codes = set((400, 401, 403, 404, 429, 503, *statuses))
        if method != "get":
            codes.update((409, 422))
        op = {"operationId": operation, "tags": [tag], "summary": summary,
            "description": description or "主体scope与资源所有权同时验证；不把元数据合法等同为已经执行/收费成功。",
            "security": ([] if operation in ("createAuthChallenge", "createUserSession") else
                         [{security: []}] + ([{"BrowserCookie": []}] if security == "BearerAuth" else [])),
            "x-required-scopes": list(scopes),
            "parameters": parameters, "responses": {status: ok, **{str(c): {"$ref": "#/components/responses/" + str(c)} for c in sorted(codes)}}}
        if request:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": ref(request)}}}
        if auth_single_use:
            op["x-idempotency-result-policy"] = "SINGLE_USE_AUTH_FLOW"
        if operation in ("createAuthChallenge", "createUserSession"):
            op["x-authentication-flow"] = "CHALLENGE_VERIFIER_AND_VERIFIED_PROVIDER"
        if security == "BearerAuth" and method != "get":
            op["x-browser-csrf"] = "Exact Origin and session-bound X-CSRF-Token for Cookie requests"
        paths.setdefault(path, {})[method] = op

    # 自有scope以x-required-scopes说明，HTTP Bearer security数组不滥用OAuth scope语义。
    add("get", "/me", "getSelfProfile", "Identity", "读取本人角色与安全权限摘要", "SelfProfile", scopes=("identity:read",))
    add("post", "/me/consents", "recordConsent", "Identity", "记录版本化明确同意", "Ack", "ConsentWrite", ("identity:consent",))
    add("post", "/me/deletion-requests", "createDeletionRequest", "Identity", "申请内容删除及跟踪合法保留", "Ack", "DeletionWrite", ("identity:delete",))
    add("post", "/seller/applications", "createSellerApplication", "Seller", "提交个人卖家资格", "SellerProfile", "SellerApplicationWrite", ("seller:apply",))
    add("get", "/seller/profile", "getSellerProfile", "Seller", "读取本人卖家档案", "SellerProfile", scopes=("seller:read",))
    add("post", "/seller/exit", "requestSellerExit", "Seller", "停新售并清理在途和合法尾款", "SellerProfile", "ReasonWrite", ("seller:manage",))
    add("get", "/seller/listings", "listOwnListings", "Market", "读取本人挂牌", "Listing", scopes=("seller:read",), list_of=True)
    add("post", "/seller/listings", "createListing", "Market", "创建本人未来挂牌", "Listing", "ListingWrite", ("listing:write",))
    add("get", "/seller/listings/{listing_id}", "getOwnListing", "Market", "读取本人挂牌详情", "Listing", scopes=("seller:read",))
    add("patch", "/seller/listings/{listing_id}", "updateFutureListing", "Market", "修改未来挂牌修订", "Listing", "ListingPatch", ("listing:write",), versioned=True)
    add("post", "/seller/listings/{listing_id}/submit", "submitListing", "Market", "提交挂牌审查", "Listing", "ReasonWrite", ("listing:write",))
    add("post", "/seller/listings/{listing_id}/pause", "pauseListing", "Market", "停止该挂牌新售", "Listing", "ReasonWrite", ("listing:write",))
    add("get", "/seller/devices", "listOwnDevices", "Device", "读取本人设备", "Device", scopes=("seller:read",), list_of=True)
    add("post", "/devices/pairing-intents", "createPairingIntent", "Device", "建立一次性设备配对", "DevicePairing", "DevicePairingWrite", ("device:pair",))
    add("post", "/device-enrollments", "enrollDevice", "Device", "消耗一次性配对凭据登记设备", "Device", "EnrollmentWrite", ("pairing:consume",), security="PairingToken")
    add("get", "/devices/{device_id}", "getDevice", "Device", "读取本人或本设备状态", "Device", scopes=("device:read",))
    paths["/devices/{device_id}"]["get"]["security"].append({"DeviceProof":[]})
    add("post", "/devices/{device_id}/capabilities", "registerCapability", "Device", "提交本设备待审能力", "Ack", "CapabilityWrite", ("device:capability",), security="DeviceProof")
    add("post", "/devices/{device_id}/heartbeats", "recordDeviceHeartbeat", "Device", "记录当前身份心跳", "Ack", "HeartbeatWrite", ("device:heartbeat",), security="DeviceProof")
    add("post", "/devices/{device_id}/drain", "drainDevice", "Device", "停止设备新任务准入", "Device", "ReasonWrite", ("device:manage",))
    add("post", "/devices/{device_id}/revoke", "revokeDevice", "Device", "撤销设备执行身份", "Device", "ReasonWrite", ("device:manage",))
    add("patch", "/devices/{device_id}/resource-policy", "updateResourcePolicy", "Device", "设置资源/时段及停止策略", "Ack", "ResourcePolicyWrite", ("device:manage",), versioned=True)
    add("get", "/services", "listServices", "Market", "查询已合格实际卖家供给", "Service", scopes=("market:read",), list_of=True)
    add("get", "/catalog", "listCatalogEntries", "Market", "查询已审核模型/工作流/协议档位", "CatalogEntry", scopes=("market:read",), list_of=True)
    add("get", "/notifications", "listNotifications", "Identity", "读取本人安全事件通知", "Notification", scopes=("identity:read",), list_of=True)
    add("post", "/quotes", "createQuote", "Trade", "生成实际卖家/模式不可变报价", "Quote", "QuoteWrite", ("quote:create",), statuses=(410,))
    add("get", "/quotes/{quote_id}", "getQuote", "Trade", "查询本人报价", "Quote", scopes=("quote:read",), statuses=(410,))
    add("get", "/orders", "listOrders", "Trade", "按本人买卖角色查询订单", "Order", scopes=("order:read",), list_of=True)
    add("post", "/orders", "createOrder", "Trade", "确认披露并消耗报价建业务单", "Order", "OrderWrite", ("order:create",), statuses=(410,))
    add("get", "/orders/{order_id}", "getOrder", "Trade", "查询本人不可变合同与独立状态", "Order", scopes=("order:read",))
    add("get", "/orders/{order_id}/bill", "getOrderBill", "Finance", "查询本人可重算分账账单", "Bill", scopes=("order:read",))
    add("post", "/orders/{order_id}/payment-intents", "createPaymentIntent", "Payment", "按获准个人渠道创建支付意向", "Payment", "PaymentIntentWrite", ("payment:create",))
    add("get", "/payments/{payment_id}", "getPayment", "Payment", "查询原支付而非重复创建", "Payment", scopes=("payment:read",))
    add("get", "/orders/{order_id}/payment-options", "listOrderPaymentOptions", "Payment", "核对原卖家当前可选付款方式", "PaymentOptions", scopes=("payment:read",))
    add("get", "/orders/{order_id}/payment", "getOrderPayment", "Payment", "查找本人原订单唯一付款", "Payment", scopes=("payment:read",))
    add("get", "/payments/{payment_id}/challenge", "getPaymentChallenge", "Payment", "读取本人原付款402挑战", "MachinePayChallenge", scopes=("payment:create",))
    challenge_op = paths["/payments/{payment_id}/challenge"]["get"]
    challenge_op["responses"].pop("200", None)
    challenge_op["responses"]["402"] = {"description": "仅原PENDING付款；不发起任何外部渠道请求",
        "headers": {"amtPaymentLink": {"required": True, "schema": {"type": "string", "pattern": "^[A-Za-z0-9_]{1,128}$"},
            "description": "同一原amt_pre_pay_id；不得作为普通my.tradePay的trade_no或跳转URL"}},
        "content": {"application/json": {"schema": ref("MachinePayChallenge")}}}
    add("post", "/payments/{payment_id}/proofs", "submitMachinePaymentProof", "Payment", "提交本人原付款单一凭据头", "MachineProofRecovery", scopes=("payment:create",))
    proof_op = paths["/payments/{payment_id}/proofs"]["post"]
    proof_op["responses"].pop("201", None)
    proof_op["responses"]["202"] = {"description": "凭据已原子保存/恢复；专用worker稍后核验，并非已付或READY",
        "headers": {"Retry-After": {"schema": {"type": "string", "const": "2"}},
                    "Idempotency-Replayed": {"schema": {"type": "string", "const": "true"}}},
        "content": {"application/json": {"schema": ref("MachineProofRecovery")}}}
    proof_op["parameters"].append({"name": "Payment-Proof", "in": "header", "required": True,
        "schema": {"type": "string", "minLength": 4, "maxLength": 16384, "pattern": "^[A-Za-z0-9+/]+={0,2}$", "writeOnly": True},
        "description": "恰好一个Base64 JSON头，严格解析；不得放入URL、JSON体、日志或本地存储；受总HTTP头字节上限约束"})
    proof_op["requestBody"] = {"required": True, "content": {"application/json": {"schema": obj({})}}}
    add("get", "/payments/{payment_id}/proof-recovery", "getMachinePaymentRecovery", "Payment", "读取原付款最新凭据恢复元数据", "MachineProofRecovery", scopes=("payment:read",))
    for checkout_path, checkout_method in [("/orders/{order_id}/payment-options", "get"), ("/orders/{order_id}/payment", "get"),
        ("/payments/{payment_id}/challenge", "get"), ("/payments/{payment_id}/proofs", "post"), ("/payments/{payment_id}/proof-recovery", "get")]:
        paths[checkout_path][checkout_method].update({"x-required-roles": ["BUYER"], "x-current-original-owner": True,
            "x-metadata-only": True, "x-source-annex": "docs/技术开发/附录-原订单付款挑战与双端恢复源码.md"})
    add("post", "/assets", "registerAsset", "Asset", "登记有界单对象传输", "Asset", "AssetWrite", ("asset:write",), statuses=(413, 415))
    add("get", "/assets/{asset_id}", "getAsset", "Asset", "读取本人对象元数据和合法授权引用", "Asset", scopes=("asset:read",), statuses=(410,))
    add("post", "/assets/{asset_id}/complete", "completeAsset", "Asset", "完成并核验上传manifest", "Asset", "AssetCompleteWrite", ("asset:write",), statuses=(413, 415))
    add("post", "/assets/{asset_id}/transfer-grants", "createAssetTransferGrant", "Asset", "签发本人单对象有界传输授权", "AssetGrant", "AssetGrantWrite", ("asset:transfer",), statuses=(410,))
    add("post", "/jobs", "createJob", "Execution", "绑定本人订单和输入申请执行", "Job", "JobWrite", ("job:create",))
    add("get", "/jobs/{job_id}", "getJob", "Execution", "查询当前任务状态", "Job", scopes=("job:read",))
    add("post", "/jobs/{job_id}/cancel", "cancelJob", "Execution", "幂等取消并与接受状态竞争", "Job", "ReasonWrite", ("job:cancel",))
    add("get", "/jobs/{job_id}/results", "listResults", "Asset", "读取有领取权益的正式结果", "Result", scopes=("asset:read",), list_of=True, statuses=(410,))
    add("post", "/encryption-intents", "createEncryptionIntent", "Cipher", "绑定买方信任的接收端", "EncryptionIntent", "EncryptionIntentWrite", ("cipher:intent",))
    add("post", "/recipients", "registerRecipient", "Cipher", "登记本人网关内容接收公钥", "Recipient", "RecipientWrite", ("recipient:manage",))
    add("get", "/recipients/{recipient_id}", "getRecipient", "Cipher", "按合法意向范围读取端点公钥与信任材料", "Recipient", scopes=("recipient:read",))
    add("post", "/recipients/{recipient_id}/rotations", "createRecipientRotation", "Cipher", "记录有证据公钥轮换供买方重新验证", "Recipient", "RecipientRotationWrite", ("recipient:manage",))
    add("post", "/recipients/{recipient_id}/revoke", "revokeRecipient", "Cipher", "撤销本人接收端并停止新放钥", "Recipient", "ReasonWrite", ("recipient:manage",))
    add("post", "/recipients/{recipient_id}/attestation-challenges", "createAttestationChallenge", "Cipher", "生成有界证明挑战", "AttestationChallenge", "AttestationChallengeWrite", ("attestation:request",))
    add("get", "/recipients/{recipient_id}/evidence", "getAttestationEvidence", "Cipher", "读取与挑战绑定的原始证明引用", "AttestationEvidence", scopes=("attestation:read",))
    paths["/recipients/{recipient_id}/evidence"]["get"]["parameters"].append({"name": "challenge_id", "in": "query", "required": True, "schema": ID})
    add("post", "/jobs/{job_id}/envelopes", "registerEnvelope", "Cipher", "当前attempt绑定密钥封装引用", "Ack", "EnvelopeWrite", ("cipher:envelope",))
    add("post", "/jobs/{job_id}/receipts", "recordBuyerReceipt", "Cipher", "验证买方接受/拒绝回执", "Ack", "ReceiptWrite", ("cipher:receipt",))
    add("post", "/cipher/channels", "createCipherChannel", "Cipher", "签发限scope密文通道引用", "CipherChannel", "CipherChannelWrite", ("cipher:connect",))
    add("post", "/rental-sessions", "createRentalSession", "Rental", "按指定设备/合同申请租赁", "RentalSession", "RentalWrite", ("rental:create",))
    add("post", "/runner/rental-sessions/{session_id}/control", "confirmRentalControl", "Rental", "原签名设备核对最长45秒的原租赁控制权", "RentalControlReceipt", "RentalControlWrite", ("device:rental",))
    add("get", "/runner/rental-sessions/{session_id}/access-grants/{grant_id}", "getRentalGrantExpectation", "Rental", "原设备独立读取原DB授权摘要及上下文", "RentalGrantExpectation", scopes=("device:rental",))
    add("post", "/runner/rental-sessions/{session_id}/preparation", "claimRentalPreparation", "Rental", "原签名设备领取原占位准备清单", "RentalPreparation", "RentalPreparationWrite", ("device:rental",))
    add("get", "/rental-sessions/{session_id}", "getRentalSession", "Rental", "查询本人受控租赁", "RentalSession", scopes=("rental:read",))
    add("post", "/rental-sessions/{session_id}/ready", "confirmRentalReady", "Rental", "买方确认就绪和预算后起表", "RentalSession", "RentalReadyWrite", ("rental:ready",))
    add("post", "/rental-sessions/{session_id}/device-ready", "recordRentalDeviceReady", "Rental", "设备提交当前锁代次的准备证据", "RentalSession", "RentalDeviceReadyWrite", ("device:rental",))
    add("post", "/rental-sessions/{session_id}/renewals", "createRentalRenewal", "Rental", "明确确认新预算/期限续租", "RentalSession", "RentalRenewalWrite", ("rental:renew",))
    add("post", "/rental-sessions/{session_id}/stop", "stopRentalSession", "Rental", "停止起表并撤会话工作权", "RentalSession", "ReasonWrite", ("rental:stop",))
    add("post", "/rental-sessions/{session_id}/availability", "recordRentalAvailability", "Rental", "记录待核实可用区间", "Ack", "UsageIntervalWrite", ("device:rental",))
    add("post", "/rental-sessions/{session_id}/exports", "createRentalExport", "Rental", "导出本会话合法产物", "Ack", "ExportWrite", ("rental:export",))
    add("post", "/rental-sessions/{session_id}/cleanup", "recordRentalCleanup", "Rental", "设备提交停工撤权清理证据后待核验解锁", "RentalSession", "RentalCleanupWrite", ("device:rental",))
    add("post", "/rental-sessions/{session_id}/access-grants", "createRentalAccessGrant", "Rental", "签发不超已确认期限的会话受控权限", "RentalAccess", "RentalAccessWrite", ("rental:access",))
    add("get", "/rental-sessions/{session_id}/statement", "getRentalMeterStatement", "Rental", "查询整会话计时与金额证据", "MeterStatement", scopes=("rental:read",))
    add("get", "/route-contracts", "listRouteContracts", "Gateway", "读取本人已确认调用路由", "RouteContract", scopes=("route:read",), list_of=True)
    add("post", "/route-contracts", "createRouteContract", "Gateway", "冻结实际卖家/模式与自动调用授权", "RouteContract", "RouteContractWrite", ("route:create",))
    add("get", "/route-contracts/{route_id}", "getRouteContract", "Gateway", "查询路由授权及剩余预算", "RouteContract", scopes=("route:read",))
    add("get", "/api-keys", "listApiKeys", "Identity", "只读key指纹及scope", "ApiKey", scopes=("key:manage",), list_of=True)
    add("post", "/api-keys", "createApiKey", "Identity", "创建有限授权key且只首次显示secret", "ApiKeyCreated", "ApiKeyWrite", ("key:manage",))
    paths["/api-keys"]["post"]["x-idempotency-result-policy"] = "SECRET_ONCE_WITH_REFERENCE"
    paths["/api-keys"]["post"]["description"] = "仅首次成功响应包含secret_once；同主体同键同输入不再新建或重显密钥，返回409 SECRET_ALREADY_ISSUED并以details.resource_id引用原key。响应丢失时先列出/撤销原key，明确新意图后再创建；数据库和幂等safe_response均不保存原文secret。"
    add("delete", "/api-keys/{key_id}", "revokeApiKey", "Identity", "撤销本人key", "Ack", scopes=("key:manage",))
    add("post", "/orders/{order_id}/refunds", "createRefund", "AfterSales", "申请原单合同内退款", "Refund", "RefundWrite", ("refund:create",))
    add("get", "/refunds/{refund_id}", "getRefund", "AfterSales", "查询原退款请求状态", "Refund", scopes=("refund:read",))
    add("get", "/seller/settlements", "listOwnSettlements", "Finance", "查询本人应结/未知/到账", "Settlement", scopes=("seller:settlement_read",), list_of=True)
    add("get", "/settlements/{settlement_id}", "getSettlement", "Finance", "查询本人结算与原渠道状态", "Settlement", scopes=("seller:settlement_read",))
    add("post", "/orders/{order_id}/reviews", "createReview", "AfterSales", "对有资格真实订单评价", "Ack", "ReviewWrite", ("review:create",))
    add("post", "/disputes", "createDispute", "AfterSales", "创建本人订单争议及选择性举证", "Dispute", "DisputeWrite", ("dispute:create",))
    add("get", "/disputes/{dispute_id}", "getDispute", "AfterSales", "限权读取本人争议进度", "Dispute", scopes=("dispute:read",))
    add("post", "/disputes/{dispute_id}/appeals", "createAppeal", "AfterSales", "按资格申请争议复核", "Dispute", "AppealWrite", ("dispute:appeal",))
    add("post", "/runner/leases/claim", "claimLease", "Runner", "本设备领取当前签名执行租约", "Lease", "LeaseClaimWrite", ("device:execute",))
    paths["/runner/leases/claim"]["post"]["description"] = "仅原生ED25519_DEVICE_1签名证明，不接受本人会话或SDK key代领。claim_key与Idempotency-Key相同；同原键固定原租约，撤权/过期/owner变化后拒绝交付。领取只记录投递意图，不等于设备ACK、模型执行或计费。"
    paths["/runner/leases/claim"]["post"]["security"] = [{"BearerAuth": []}]
    paths["/runner/leases/claim"]["post"].pop("x-browser-csrf", None)
    add("get", "/runner/leases/{lease_id}/manifest", "getExecutionManifest", "Runner", "原签名设备读取原租约执行清单", "NativeExecutionManifest", scopes=("device:execute",), statuses=(409,), description="仅已经领取的原设备；每次读取复核原订单/买方key/资金/资格/预算、物理owner/双围栏及原有效期。只有元数据，不能据此自动信任平台公钥或批准本机内核。")
    add("get", "/runner/leases/{lease_id}/input", "getExecutionInput", "Runner", "原签名设备读取原始有界文本输入", "NativeTextInput", scopes=("device:execute",), statuses=(409,), description="仅PLAINTEXT/STANDARD已领取租约；显式输入解密钥和独立指纹验证钥均可用，AES-GCM/AAD、原始HMAC与同档位Preflight通过后返回原字节。no-store；不接受Range、查询、下载地址或会话代领。此为平台可信明文域经认证连接交付，不是E2E、卖方不可见或原正文的独立签名。")
    for route in ("/runner/leases/{lease_id}/manifest","/runner/leases/{lease_id}/input"):
        paths[route]["get"]["security"]=[{"BearerAuth":[]}]
    for suffix, operation, request in [("progress", "recordAttemptProgress", "ProgressWrite"),
        ("deliveries", "registerAttemptDelivery", "DeliveryWrite"), ("usage", "recordAttemptUsage", "TokenUsageWrite"),
        ("cleanup", "recordAttemptCleanup", "CleanupWrite")]:
        add("post", "/runner/attempts/{attempt_id}/" + suffix, operation, "Runner", "提交当前attempt的" + suffix + "证据", "ProgressAck" if suffix == "progress" else "Ack", request, ("device:execute",))
    add("post", "/admin/evidence", "registerReviewedEvidence", "Admin", "提交限权审核证据与决定", "EvidenceRef", "EvidenceWrite", ("admin:evidence",))
    add("post", "/admin/releases", "createCapabilityRelease", "Admin", "证据齐全才发布具体组合", "Ack", "ReleaseWrite", ("admin:release",))
    add("post", "/admin/disputes/{dispute_id}/decisions", "recordDisputeDecision", "AfterSales", "分权裁定争议并引用退款/责任规则", "Dispute", "DisputeDecisionWrite", ("admin:dispute",))
    add("patch", "/admin/feature-gates", "updateFeatureGate", "Admin", "按scope停新售或引用批准版本开放", "Ack", "FeatureGateWrite", ("admin:gate",))
    add("post", "/admin/settlement-batches", "createSettlementBatch", "Finance", "仅从合格账创建结算批次", "SettlementBatch", "SettlementBatchWrite", ("finance:prepare",))
    add("get", "/admin/settlement-batches/{batch_id}", "getSettlementBatch", "Finance", "查询原结算批次及未知状态", "SettlementBatch", scopes=("finance:read",))
    add("post", "/admin/settlement-batches/{batch_id}/approve", "approveSettlementBatch", "Finance", "独立人员复核结算批次", "SettlementBatch", "BatchActionWrite", ("finance:review",))
    add("post", "/admin/settlement-batches/{batch_id}/submit", "submitSettlementBatch", "Finance", "提交已复核原批次且未知先查", "SettlementBatch", "BatchActionWrite", ("finance:submit",))
    add("get", "/admin/audit-events", "listAuditEvents", "Admin", "限权查询无正文审计元数据", "AuditEvent", scopes=("admin:audit",), list_of=True)
    add("post", "/auth/challenges", "createAuthChallenge", "Identity", "创建限时一次性登录绑定", "AuthChallenge", "AuthChallengeWrite")
    add("post", "/auth/sessions", "createUserSession", "Identity", "核验授权码并签发有限会话", "SessionView", "SessionWrite")
    add("get", "/auth/session", "getCurrentSession", "Identity", "读取本人会话及浏览器CSRF值", "SessionView", scopes=("identity:read",))
    add("delete", "/auth/session", "revokeUserSession", "Identity", "撤销当前会话并提升用户版本", "Ack", scopes=("session:manage",))
    paths["/services"]["get"]["parameters"] += [
        {"name": "mode", "in": "query", "schema": MODE},
        {"name": "region", "in": "query", "schema": {"type": "string", "minLength": 1, "maxLength": 128}}]
    for parameter in paths["/services"]["get"]["parameters"]:
        if parameter["name"] == "limit":
            parameter["schema"]["maximum"] = 50
    return extend_endpoint_directory_contracts(extend_original_result_content_contracts(extend_native_completion_contracts(extend_refund_application_contracts({"openapi": "3.1.0", "jsonSchemaDialect": SCHEMA,
        "info": {"title": "P11 C2C算力共享平台自有控制面设计", "version": "3.0.0-draft",
            "description": "文档设计，所有产品验收未执行。这里只定义本项目控制资源，不复制厂商完整模型API、渠道支付回调或引擎协议。服务地址为保留无效域名，不存在部署。数字/结构验证不代替授权、状态、资金、密码或SDK实测。"},
        "servers": [{"url": "https://p11.invalid/v1/p11", "description": "仅设计占位，不可调用"}],
        "tags": [{"name": name} for name in sorted({op["tags"][0] for ops in paths.values() for op in ops.values()})],
        "paths": paths, "components": {"securitySchemes": {
            "DeviceProof": {"type":"http","scheme":"bearer","description":"仅原生P11_DEVICE_ED25519_1逐请求证明，拒绝Cookie/Origin；不是账户会话。"},
            "BearerAuth": {"type": "http", "scheme": "bearer", "description": "平台有限scope凭据；MINIAPP会话/SDK API key/设备严格分离。设备采用P11_DEVICE_ED25519_1逐请求证明：签入method、authority、精确URI、幂等键、If-Match、Content-Type及原正文SHA256；±60秒、持久化nonce防重放。不是内容密钥、支付宝签名或标准HTTP Message Signatures。"},
            "BrowserCookie": {"type": "apiKey", "in": "cookie", "name": "__Host-p11_session",
                "description": "HttpOnly/Secure/SameSite=Strict；浏览器写同时核Origin和CSRF。显式loopback开发使用p11_session_dev。"},
            "PairingToken": {"type": "http", "scheme": "bearer", "description": "5分钟一次性登记凭据，绑定本人pairing_id；消耗后只允许7日内原键/原规范字段恢复原设备，不能重新登记或换身份。"}},
            "schemas": schemas, "responses": responses},
        "x-design-status": "DESIGN_UNIMPLEMENTED", "x-updated-at": DATE}))))


def extend_refund_application_contracts(api: dict) -> dict:
    """R026 RA source contract; does not regenerate unrelated source contracts.

    Buyer application, independent reviewer decision and channel financial fact
    have separate states. Current executable policy is UNUSED_BALANCE_1 only;
    full earned-service/fee/commission/renewal/payout scope remains required.
    """
    schemas, paths = api['components']['schemas'], api['paths']
    schemas['Refund']['properties'].update({
        'review_state': enum('PENDING', 'APPROVED', 'REJECTED', 'REVOKED'),
        'review_version': VERSION, 'reason_code': enum('NO_LONGER_NEEDED', 'SERVICE_UNAVAILABLE', 'BILLING_REVIEW'),
        'review_reason_code': ID, 'review_required': {'type': 'boolean'}})
    for key in ['review_state', 'review_version', 'reason_code', 'review_required']:
        if key not in schemas['Refund']['required']:
            schemas['Refund']['required'].append(key)
    schemas['Refund']['description'] = '审核拒绝不等于渠道失败；PENDING/REJECTED 的资金状态仍为 REQUESTED，confirmed_fen=0，尚无渠道退款。REVOKED 不回退已提交或已成功的金融事实。'
    schemas['RefundWrite']['properties']['requested_fen'] = {'type': 'integer', 'minimum': 1, 'maximum': 5000}
    schemas['RefundWrite']['properties']['reason_code'] = enum('NO_LONGER_NEEDED', 'SERVICE_UNAVAILABLE', 'BILLING_REVIEW')
    schemas['RefundApplicationPage'] = obj({'items': arr(ref('Refund'), 50), 'next_cursor': {'anyOf': [ID, {'type': 'null'}]}})
    schemas['RefundReview'] = deepcopy(schemas['Refund'])
    schemas['RefundReview']['properties'].update({
        'buyer_id': ID, 'seller_id': ID, 'order_version': VERSION, 'payment_version': VERSION,
        'evidence_refs': arr(ID, 50), 'refund_route_refs': arr(ID, 128),
        'collected_fen': {'type': 'integer', 'minimum': 1, 'maximum': 5000},
        'held_refund_fen': {'type': 'integer', 'minimum': 0, 'maximum': 5000},
        'maximum_refundable_fen': {'type': 'integer', 'minimum': 0, 'maximum': 5000}})
    schemas['RefundReview']['required'] += ['buyer_id', 'seller_id', 'order_version', 'payment_version', 'evidence_refs', 'refund_route_refs', 'collected_fen', 'held_refund_fen', 'maximum_refundable_fen']
    schemas['RefundReviewInput'] = obj({
        'expected_review_version': {'type': 'integer', 'minimum': 1, 'maximum': 2147483646},
        'expected_order_version': VERSION, 'expected_payment_version': VERSION,
        'decision': enum('APPROVED', 'REJECTED'),
        'review_reason_code': enum('UNUSED_BALANCE_CONFIRMED', 'INSUFFICIENT_EVIDENCE', 'OUTSIDE_CONTRACT', 'DUPLICATE_APPLICATION', 'REQUIRES_FURTHER_REVIEW', 'AUTHORITY_REVOKED'),
        'refund_route_ref': ID, 'maximum_refundable_fen': {'type': 'integer', 'minimum': 1, 'maximum': 5000}},
        ['expected_review_version', 'expected_order_version', 'expected_payment_version', 'decision', 'review_reason_code'])
    schemas['RefundReviewInput']['allOf'] = [
        {'if': {'properties': {'decision': {'const': 'APPROVED'}}},
         'then': {'required': ['refund_route_ref', 'maximum_refundable_fen'], 'properties': {'review_reason_code': {'const': 'UNUSED_BALANCE_CONFIRMED'}}},
         'else': {'not': {'anyOf': [{'required': ['refund_route_ref']}, {'required': ['maximum_refundable_fen']}]},
                  'properties': {'review_reason_code': enum('INSUFFICIENT_EVIDENCE', 'OUTSIDE_CONTRACT', 'DUPLICATE_APPLICATION', 'REQUIRES_FURTHER_REVIEW', 'AUTHORITY_REVOKED')}}}]
    schemas['RefundRevokeInput'] = obj({'expected_review_version': {'type': 'integer', 'minimum': 1, 'maximum': 2147483646}, 'review_reason_code': {'const': 'AUTHORITY_REVOKED'}})
    paths['/orders/{order_id}/refunds']['post']['description'] = '仅原买家当前账户创建售后申请，无收款去向和生成内容。申请不批准、不预留退款、不调用渠道；独立审核批准后才同事务建立原金融意图。当前 UNUSED_BALANCE_1，其他完整售后分支继续待实现。'
    base_get = deepcopy(paths['/refunds/{refund_id}']['get'])
    base_post = deepcopy(paths['/orders/{order_id}/refunds']['post'])
    rows = [
        ('get', '/orders/{order_id}/refunds', 'listOrderRefunds', '原买卖双方分页查看售后申请', 'RefundApplicationPage', None, 'refund:read'),
        ('get', '/finance/refund-reviews', 'listRefundReviews', '独立金融审核人分页读取售后队列', 'RefundApplicationPage', None, 'refund:review'),
        ('get', '/finance/refund-reviews/{refund_id}', 'getRefundReview', '独立金融审核人核对原合同与安全资金元数据', 'RefundReview', None, 'refund:review'),
        ('post', '/finance/refund-reviews/{refund_id}/decisions', 'decideRefundReview', '独立批准或拒绝原退款申请', 'Refund', 'RefundReviewInput', 'refund:review'),
        ('post', '/finance/refund-reviews/{refund_id}/revocations', 'revokeRefundReview', '撤销批准且保留已提交或未知金融义务', 'Refund', 'RefundRevokeInput', 'refund:review')]
    for method, path, operation, summary, response, request, scope in rows:
        item = deepcopy(base_get if method == 'get' else base_post)
        item.update({'operationId': operation, 'summary': summary, 'tags': ['Finance' if scope == 'refund:review' else 'AfterSales'], 'x-required-scopes': [scope],
                     'description': 'SOURCE_ONLY 未编译/运行；当前会话和当前角色复核，审核人须独立于买卖双方。批准/原决策/原退款预留与任务同事务；不伪造渠道成功，不提供生成内容。'})
        parameters = []
        for key in ['order_id', 'refund_id']:
            if '{'+key+'}' in path:
                parameters.append({'name': key, 'in': 'path', 'required': True, 'schema': ID})
        if response == 'RefundApplicationPage':
            parameters += [{'name': 'limit', 'in': 'query', 'schema': {'type': 'integer', 'minimum': 1, 'maximum': 50, 'default': 20}},
                           {'name': 'cursor', 'in': 'query', 'schema': ID}]
        if method == 'post':
            parameters += [p for p in deepcopy(base_post['parameters']) if p['in'] == 'header']
            item['requestBody']['content']['application/json']['schema'] = ref(request)
            success = item['responses'].pop('201')
            item['responses']['200'] = success
        item['parameters'] = parameters
        item['responses']['200']['content']['application/json']['schema'] = ref(response)
        if scope == 'refund:review': item['x-current-independent-role'] = 'PAYMENT_REVIEWER/self'
        paths.setdefault(path, {})[method] = item
    return api


def extend_native_completion_contracts(api: dict) -> dict:
    """R026 DA source contracts only. Plaintext metadata is not E2E acceptance."""
    schemas, paths = api['components']['schemas'], api['paths']
    positive = {'type': 'integer', 'minimum': 1, 'maximum': 2147483646}
    token_count = {'type': 'integer', 'minimum': 0, 'maximum': 2147483647}
    counter = {'type': 'string', 'pattern': '^[1-9][0-9]{0,18}$'}
    signature = {'type': 'string', 'pattern': '^[A-Za-z0-9_-]{86}$'}
    scope = obj({**{key: ID for key in ['job_id', 'attempt_id', 'lease_id', 'order_id', 'seller_id', 'device_id', 'resource_id']},
                 'resource_lock_generation': counter, 'fencing_token': counter,
                 **{key: HASH for key in ['contract_hash', 'execution_manifest_hash', 'kernel_environment_digest']}})
    schemas['OriginalBillingOutcome'] = obj({
        'state': enum('HELD_PENDING_EVIDENCE', 'HELD_FINANCIAL_REVIEW', 'QUALIFIED_CHANNEL_COST_UNKNOWN'),
        'qualification_id': ID, 'journal_id': ID, 'gross_fen': UINT, 'commission_fen': UINT, 'provisional_seller_fen': UINT},
        ['state', 'gross_fen', 'commission_fen', 'provisional_seller_fen'],
        description='成交镜像不表示渠道到账；gross=commission+provisional_seller。缺证保留预算，已核验零价不创建空分录。')
    schemas['OriginalResultMetadata'] = obj({'delivery_id': ID, 'attempt_id': ID, 'revision': {'const': 1},
        'manifest_hash': HASH, 'output_digest': HASH, 'output_bytes': {'type': 'integer', 'minimum': 0, 'maximum': 33554432},
        'state': enum('REGISTERED', 'VALIDATING', 'WAITING_BUYER', 'VALID', 'INVALID', 'STALE'),
        'decision_deadline': TIME, 'usage_state': enum('VERIFIED', 'UNVERIFIED')},
        description='仅元数据，无正文/URL。签收窗口=min(完成+120秒,原任务总期限)；清理及物理资源复用不改变原结果归属。')
    schemas['OriginalJobCompletion'] = obj({'job_id': ID, 'order_id': ID, 'seller_id': ID,
        'state': enum('INPUT_PENDING', 'QUEUED', 'RUNNING', 'VALIDATING', 'WAITING_BUYER', 'ACCEPTED', 'FAILED', 'CANCELED', 'UNVERIFIED'),
        'version': VERSION, 'current_attempt_id': ID, 'accepted_delivery_id': ID, 'deadline_at': TIME,
        'results': arr(ref('OriginalResultMetadata'), 3), 'billing': ref('OriginalBillingOutcome')},
        ['job_id', 'order_id', 'seller_id', 'state', 'version', 'deadline_at', 'results', 'billing'])
    schemas['OriginalOrderBill'] = obj({'order_id': ID, 'version': VERSION,
        **{key: UINT for key in ['gross_fen', 'commission_fen', 'provisional_seller_fen', 'reserved_fen', 'unverified_fen']},
        'channel_cost_state': {'const': 'UNKNOWN'}, 'payout_state': {'const': 'NOT_QUALIFIED'}, 'is_final': {'const': False}, 'as_of': TIME},
        description='当前原订单水位投影，未消费余额退款/已赚取冲正/渠道费/到账对账尚未合并为最终账单。')
    schemas['OriginalCompletionAck'] = obj({'job_id': ID, 'delivery_id': ID, 'id': ID, 'version': VERSION,
        'state': enum('VERIFIED', 'ACCEPTED', 'FAILED', 'CANCELED'), 'billing': ref('OriginalBillingOutcome')},
        ['job_id', 'id', 'version', 'state', 'billing'])
    schemas['OriginalBuyerDecision'] = obj({'expected_job_version': positive, 'delivery_id': ID, 'revision': {'const': 1},
        'manifest_hash': HASH, 'reviewed_output_digest': HASH, 'decision': enum('ACCEPT', 'REJECT')},
        description='本档仅原买家当前账户对已取得并核对的PLAINTEXT/STANDARD结果决策。不得以浏览元数据生成本地回执；不冒充E2E签名。')
    schemas['OriginalCancel'] = obj({'expected_job_version': positive, 'reason_code': enum('BUYER_REQUEST', 'SERVICE_UNAVAILABLE')},
        description='与接受共享order/job锁及版本竞争；只撤权/请求原拥有者停止，不推断清理、零用量或自动退款。')
    schemas['NativeResultDeclaration'] = obj({'profile_id': {'const': 'P11_NATIVE_RESULT_DELIVERY_1'}, 'scope': scope,
        'local_result_id': ID, 'revision': {'const': 1}, 'output_digest': HASH,
        'output_bytes': {'type': 'integer', 'minimum': 0, 'maximum': 33554432},
        'reported_input_tokens': {'type': 'integer', 'minimum': 1, 'maximum': 2147483647},
        'reported_output_tokens': token_count, 'finish_reason': enum('eog', 'limit', 'stop'), 'completed_at': TIME, 'signature': signature},
        description='原设备Ed25519签名元数据；按UTF-8输出字节拼接摘要，不依赖SSE分块，不含内容；设备数量不是可信计费数量。')
    raw_counts = obj({key: token_count for key in ['input_tokens', 'output_tokens', 'cache_read_tokens', 'cache_creation_tokens', 'reasoning_tokens']}, ['input_tokens', 'output_tokens'])
    candidate = obj({'model_digest': HASH, 'tokenizer_digest': HASH, 'template_digest': HASH, 'backend_id': ID,
        'counter_profile_id': enum('OPENAI_TOTALS_1', 'ANTHROPIC_DISJOINT_1'), 'raw_counts': raw_counts})
    schemas['IndependentTokenStatement'] = obj({'profile_id': {'const': 'P11_INDEPENDENT_TOKEN_USAGE_1'}, 'scope': deepcopy(scope),
        'delivery_digest': HASH, 'meter_key_id': ID, 'authority_evidence_ref': ID, 'candidate': candidate, 'recorded_at': TIME, 'signature': signature},
        description='独立计量签名+精确原交付+当前独立审批/角色+固定计量配方。OpenAI缓存/推理仅子集；Anthropic输入按disjoint缓存读写合计。不加载模型/解E2E/估扣，未配置即拒绝核验。')
    rows = [('/jobs/{job_id}', 'get', 'getJob', None, 'OriginalJobCompletion', 'job:read'),
        ('/jobs/{job_id}/cancel', 'post', 'cancelJob', 'OriginalCancel', 'OriginalCompletionAck', 'job:cancel'),
        ('/jobs/{job_id}/receipts', 'post', 'recordBuyerReceipt', 'OriginalBuyerDecision', 'OriginalCompletionAck', 'job:decide'),
        ('/orders/{order_id}/bill', 'get', 'getOrderBill', None, 'OriginalOrderBill', 'bill:read'),
        ('/runner/attempts/{attempt_id}/deliveries', 'post', 'registerAttemptDelivery', 'NativeResultDeclaration', 'OriginalResultMetadata', 'device:execute'),
        ('/runner/attempts/{attempt_id}/usage', 'post', 'recordAttemptUsage', 'IndependentTokenStatement', 'OriginalCompletionAck', 'device:execute')]
    for path, method, operation, request, response, scope_id in rows:
        item = paths[path][method]
        item['operationId'] = operation
        item['x-required-scopes'] = [scope_id]
        item['x-source-status'] = 'SOURCE_ONLY_UNCOMPILED_UNEXECUTED'
        item['x-implemented-source-scope'] = 'Original PLAINTEXT/STANDARD text metadata only; E2E/media signatures, automatic expiry, same-seller retry and full refund/payout/reconciliation remain open.'
        success = next((deepcopy(v) for k, v in item['responses'].items() if k.startswith('2')), {'description': 'Original safe metadata'})
        for key in list(item['responses']):
            if key.startswith('2'): del item['responses'][key]
        success['content'] = {'application/json': {'schema': ref(response)}}
        item['responses']['200'] = success
        if request: item['requestBody'] = {'required': True, 'content': {'application/json': {'schema': ref(request)}}}
        if scope_id == 'device:execute': item['security'] = [{'DeviceProof': []}]
        item['description'] = schemas[response].get('description', '原主体/合同/版本作用域、独立可信证据和不自动释放预算。') + ' 当前仅源码，未编译/迁移/运行或完成真实资格；没有自动开始模型或付款。'
    return api


def extend_original_result_content_contracts(api: dict) -> dict:
    """R026 DC auxiliary content transport; not a replacement model API or E2E."""
    s, paths = api['components']['schemas'], api['paths']
    s['OriginalResultContentInfo'] = obj({'head_digest': HASH, 'state': enum('UPLOADING', 'READY', 'RETIRED'), 'expires_at': TIME})
    s['OriginalResultMetadata']['properties']['content'] = ref('OriginalResultContentInfo')
    s['OriginalResultContentTerminal'] = obj({'stop_sequence': {'type': 'string', 'maxLength': 256}},
        description='内容字段：仅finish_reason=stop时携带实际匹配停止串；其余必须为空。不得进入元数据journal/outbox/日志。')
    scope = deepcopy(s['NativeResultDeclaration']['properties']['scope'])
    manifest = obj({**{k: ID for k in ['execution_manifest_ref', 'job_id', 'attempt_id', 'order_id', 'route_id', 'seller_id', 'device_id', 'resource_id', 'capability_id', 'kernel_environment_ref', 'engine_release', 'input_asset_ref']},
        'profile_id': {'const': 'P11_NATIVE_TEXT_MANIFEST_1'},
        **{k: HASH for k in ['contract_hash', 'kernel_environment_digest', 'model_digest', 'recipe_digest', 'input_ciphertext_digest']},
        **{k: {'type': 'string', 'pattern': '^[1-9][0-9]{0,18}$'} for k in ['resource_lock_generation', 'fencing_token']},
        'engine_kind': TEXT, 'input_token_limit': {'type': 'integer', 'minimum': 1, 'maximum': 2147483647},
        'input_bytes': UINT, 'mode': {'const': 'PLAINTEXT'}, 'privacy': {'const': 'STANDARD'}, 'hard_deadline': TIME,
        'request_spec': obj({'protocol_profile_id': enum('P11_CHAT_TEXT_NATIVE_1', 'P11_RESPONSES_TEXT_NATIVE_1', 'P11_MESSAGES_TEXT_NATIVE_1'),
            'public_model': TEXT, 'max_output_tokens': {'type': 'integer', 'minimum': 1, 'maximum': 2147483647}, 'stream': BOOL})})
    s['OriginalResultExecutionManifest'] = manifest
    s['OriginalResultContentHead'] = obj({'profile_id': {'const': 'P11_ORIGINAL_TEXT_CONTENT_1'}, 'delivery_id': ID,
        'declaration': ref('NativeResultDeclaration'), 'provider_public_key': {'type': 'string', 'pattern': '^[A-Za-z0-9_-]{43}$'},
        'execution_manifest': ref('OriginalResultExecutionManifest'), 'include_usage': BOOL, 'chunk_bytes': {'const': 32768},
        'chunk_count': {'type': 'integer', 'minimum': 0, 'maximum': 1024}, 'expires_at': TIME,
        'state': enum('UPLOADING', 'READY', 'RETIRED'), 'terminal': ref('OriginalResultContentTerminal')},
        ['profile_id', 'delivery_id', 'declaration', 'provider_public_key', 'execution_manifest', 'include_usage', 'chunk_bytes', 'chunk_count', 'expires_at', 'state'],
        description='原设备签名声明+平台认证清单；head_digest按Go规范JSON的UPLOADING/无terminal版本计算，READY响应须带terminal。完成+30分钟固定截止。公开钥快照依赖平台信任，不是E2E独立信任。')
    s['OriginalResultContentBegin'] = obj({'scope': scope, 'delivery_id': ID, 'include_usage': BOOL})
    s['OriginalResultContentChunk'] = obj({'profile_id': {'const': 'P11_ORIGINAL_TEXT_CONTENT_1'}, 'scope': deepcopy(scope), 'delivery_id': ID,
        'head_digest': HASH, 'index': {'type': 'integer', 'minimum': 0, 'maximum': 1023}, 'content_digest': HASH,
        'content': {'type': 'string', 'contentEncoding': 'base64', 'minLength': 4, 'maxLength': 43692}},
        description='内部原结果内容传输：每块32768原始字节，末块精确余数；整段SHA256不使用JSON/base64摘要。原设备HTTP证明，不含上游凭据。')
    s['OriginalResultContentSeal'] = obj({'scope': deepcopy(scope), 'delivery_id': ID, 'head_digest': HASH, 'terminal': ref('OriginalResultContentTerminal')})
    s['OriginalResultContentAck'] = obj({'delivery_id': ID, 'head_digest': HASH, 'index': {'type': 'integer', 'minimum': 0, 'maximum': 1023},
        'content_digest': HASH, 'state': enum('UPLOADING', 'READY')}, ['delivery_id', 'head_digest', 'state'])
    s['OriginalResultReadRequest'] = obj({'head_digest': HASH})
    s['OriginalResultReadGrant'] = obj({'profile_id': {'const': 'P11_ORIGINAL_RESULT_READ_1'}, 'grant_id': ID,
        **{k: ID for k in ['order_id', 'job_id', 'seller_id', 'delivery_id']}, 'head_digest': HASH, 'expires_at': TIME},
        description='原买家当前session/version/角色绑定；5分钟且不超过内容保留期；退出登录即无效。无执行、付款、签收或计量权限。')
    secret = {'type': 'string', 'pattern': '^[A-Za-z0-9_-]{43}$', 'x-sensitive': True}
    s['OriginalResultReadIssued'] = obj({'grant': ref('OriginalResultReadGrant'), 'read_secret': secret},
        description='提交后单独派生只读秘密；原幂等safe_response只保存grant元数据，读取秘密不得进入Storage/日志/URL。')
    s['OriginalResultReadPacket'] = obj({'grant': ref('OriginalResultReadGrant'), 'read_secret': deepcopy(secret), 'api_origin': {'type': 'string', 'maxLength': 2048}},
        description='用户显式交给本地接收程序；仅HTTPS服务源或HTTP数字回环/localhost，无路径/查询/用户信息；无账号会话。')
    s['OriginalLocalReview'] = obj({'profile_id': {'const': 'P11_LOCAL_RESULT_REVIEW_1'}, 'job_id': ID, 'delivery_id': ID,
        'revision': {'const': 1}, 'manifest_hash': HASH, 'output_digest': HASH},
        description='完整接收、校验并加密入缓存后生成；是本地核对元数据，不是独立计量、E2E签名或自动接受。')
    api['components']['securitySchemes']['ResultReadOnly'] = {'type': 'http', 'scheme': 'bearer',
        'description': '仅两个/result-content读取端点接受p11r.<grant_id>.<32-byte-secret>；拒绝Cookie/Origin，不是账号session。'}
    rows = [
        ('/runner/attempts/{attempt_id}/content/begin', 'post', 'beginOriginalResultContent', 'OriginalResultContentBegin', 'OriginalResultContentAck', 'device:execute'),
        ('/runner/attempts/{attempt_id}/content/chunks', 'post', 'putOriginalResultChunk', 'OriginalResultContentChunk', 'OriginalResultContentAck', 'device:execute'),
        ('/runner/attempts/{attempt_id}/content/seal', 'post', 'sealOriginalResultContent', 'OriginalResultContentSeal', 'OriginalResultContentAck', 'device:execute'),
        ('/jobs/{job_id}/results/{delivery_id}/read-grants', 'post', 'createOriginalResultReadGrant', 'OriginalResultReadRequest', 'OriginalResultReadIssued', 'job:read'),
        ('/result-content/{delivery_id}/manifest', 'get', 'getOriginalResultContent', None, 'OriginalResultContentHead', 'result:read-only'),
        ('/result-content/{delivery_id}/chunks/{chunk_index}', 'get', 'getOriginalResultChunk', None, 'OriginalResultContentChunk', 'result:read-only'),
        ('/runner/attempts/{attempt_id}/content/{delivery_id}/status', 'get', 'getOriginalResultUploadStatus', None, 'OriginalResultContentAck', 'device:execute')]
    for path, method, operation, request, response, scope_id in rows:
        parameters = [{'in': 'path', 'name': key, 'required': True, 'schema': ({'type': 'integer', 'minimum': 0, 'maximum': 1023} if key == 'chunk_index' else ID)}
                      for key in __import__('re').findall(r'\{([^}]+)\}', path)]
        if method == 'post': parameters.append({'in': 'header', 'name': 'Idempotency-Key', 'required': True, 'schema': {'type': 'string', 'minLength': 8, 'maxLength': 128}})
        item = {'operationId': operation, 'tags': ['OriginalResultContent'], 'summary': operation, 'parameters': parameters,
            'description': 'DC内部原内容辅助传输，仅PLAINTEXT/STANDARD。模型调用仍通过OpenAI/Anthropic兼容入口；不创建新推理或延长GPU锁。SOURCE_ONLY，未编译/迁移/运行。',
            'x-required-scopes': [scope_id], 'x-source-status': 'SOURCE_ONLY_UNCOMPILED_UNEXECUTED', 'x-content-policy': 'NO_BODY_LOGGING_OR_METADATA_JOURNAL',
            'security': ([{'DeviceProof': []}] if scope_id == 'device:execute' else [{'ResultReadOnly': []}] if scope_id == 'result:read-only' else [{'BearerAuth': []}, {'BrowserCookie': []}]),
            'responses': {'200': {'description': '原结果范围；读取不会签收/收费', 'content': {'application/json': {'schema': ref(response)}}},
                **{str(code): {'$ref': '#/components/responses/'+str(code)} for code in [400, 401, 403, 404, 409, 429, 503]}}
        }
        if request: item['requestBody'] = {'required': True, 'content': {'application/json': {'schema': ref(request)}}}
        if scope_id == 'job:read': item['x-browser-csrf'] = 'Exact Origin and session-bound X-CSRF-Token for Cookie requests'
        paths.setdefault(path, {})[method] = item
    return api


def extend_endpoint_directory_contracts(api: dict) -> dict:
    """ER source-only account/device public directory. Legacy recipients stay separate."""
    s, paths = api['components']['schemas'], api['paths']
    public = {'type': 'string', 'pattern': '^[A-Za-z0-9_-]{43}$'}
    signature = {'type': 'string', 'pattern': '^[A-Za-z0-9_-]{86}$'}
    s['EndpointPublicKey'] = obj({'key_id': ID, 'algorithm': enum('Ed25519', 'X25519_SEALED_BOX'),
        'public_key': public, 'fingerprint': HASH}, description='仅公钥；fingerprint=SHA256(decoded32bytes)。不证明内容私钥持有或执行资格。')
    def purpose(algorithm):
        return {'allOf': [ref('EndpointPublicKey'), {'properties': {'algorithm': {'const': algorithm}}}]}
    fields = {'profile_id': {'const': 'P11_ENDPOINT_PUBLIC_1'}, 'owner_id': ID, 'endpoint_id': ID,
        'role': enum('BUYER', 'SELLER'), 'version': {'type': 'string', 'pattern': '^([1-9]|[12][0-9]|3[0-2])$'},
        'identity_signing_key': purpose('Ed25519'), 'content_receiving_key': purpose('X25519_SEALED_BOX'),
        'buyer_receipt_key': purpose('Ed25519'), 'not_before': TIME, 'expires_at': TIME,
        'signature_profile_id': {'const': 'ED25519_JCS_1'}, 'signature': signature}
    s['EndpointPublicBundle'] = obj(fields, [k for k in fields if k != 'buyer_receipt_key'],
        allOf=[{'if': {'properties': {'role': {'const': 'BUYER'}}}, 'then': {'required': ['buyer_receipt_key']},
            'else': {'not': {'required': ['buyer_receipt_key']}}}],
        description='原P11_ENDPOINT_PUBLIC_1签名字节未变。JCS/domain/Ed25519、严格UTC时间与<=90天有效窗、各用途不复用由Go核验；结构合法不等于账户/设备/独立信任。')
    s['EndpointPublicRotation'] = obj({'profile_id': {'const': 'P11_ENDPOINT_ROTATION_1'}, 'previous_bundle_hash': HASH,
        'next_bundle': ref('EndpointPublicBundle'), 'recorded_at': TIME, 'old_identity_signature': signature},
        description='原旧身份钥签名的连续版本；同owner/endpoint/role，全部用途钥与历史claim不复用，不分叉。重复发布复用原证明，不重新签名。')
    s['EndpointBundleRegistration'] = obj({'bundle': ref('EndpointPublicBundle')},
        description='初始version=1；BUYER只允许当前账户session，SELLER只允许当前原设备逐请求签名。API key不管理公钥。')
    s['EndpointBundleRotationWrite'] = obj({'transition': ref('EndpointPublicRotation')})
    s['EndpointBundleRevocation'] = obj({'expected_bundle_hash': HASH},
        description='只撤销明确指向的版本，保留历史；不隐式撤销整个轮换链或删除本地私钥，不冒称活动内容消费者已join。')
    fields = {'profile_id': {'const': 'P11_ACCOUNT_ENDPOINT_DIRECTORY_1'}, 'recipient_id': ID,
        'bundle': ref('EndpointPublicBundle'), 'bundle_hash': HASH, 'state': enum('ACTIVE', 'RETIRED', 'REVOKED', 'EXPIRED'),
        'previous_recipient_id': ID, 'rotation_hash': HASH, 'rotation': ref('EndpointPublicRotation'),
        'independent_trust_required': {'const': True}, 'replayed': BOOL}
    s['EndpointDirectoryRecord'] = obj(fields, [k for k in fields if k not in ('previous_recipient_id', 'rotation_hash', 'rotation')],
        description='仅公钥元数据；EXPIRED为当前时刻投影。重放只存recipient_id并重新查当前状态；不是独立信任、私钥持有证明、资金、密文通道或执行租约。')
    s['EndpointDirectoryPage'] = obj({'items': arr(ref('EndpointDirectoryRecord'), 2),
        'next_cursor': {'oneOf': [{'type': 'string', 'minLength': 1, 'maxLength': 512}, {'type': 'null'}]}},
        description='仅本人当前角色的每endpoint最新保留版本，撤销不退回旧版；固定每页2，64KiB回复上界。cursor绑定账户及设备。')
    rows = [
        ('/endpoint-bundles', 'post', 'registerEndpointBundle', 'EndpointBundleRegistration', 'EndpointDirectoryRecord', 'recipient:manage', '201'),
        ('/endpoint-bundles', 'get', 'listOwnEndpointBundles', None, 'EndpointDirectoryPage', 'recipient:read', '200'),
        ('/endpoint-bundles/{recipient_id}', 'get', 'getOwnEndpointBundle', None, 'EndpointDirectoryRecord', 'recipient:read', '200'),
        ('/endpoint-bundles/{recipient_id}/rotations', 'post', 'rotateEndpointBundle', 'EndpointBundleRotationWrite', 'EndpointDirectoryRecord', 'recipient:manage', '201'),
        ('/endpoint-bundles/{recipient_id}/revoke', 'post', 'revokeEndpointBundle', 'EndpointBundleRevocation', 'EndpointDirectoryRecord', 'recipient:manage', '200'),
        ('/orders/{order_id}/endpoint-bundles/{recipient_id}', 'get', 'getOrderEndpointBundle', None, 'EndpointDirectoryRecord', 'recipient:read', '200')]
    for path, method, operation, request, response, scope, success in rows:
        params = [{'in': 'path', 'name': key, 'required': True, 'schema': ID} for key in __import__('re').findall(r'\{([^}]+)\}', path)]
        if method == 'post': params.append({'in': 'header', 'name': 'Idempotency-Key', 'required': True, 'schema': {'type': 'string', 'minLength': 8, 'maxLength': 128}})
        if operation == 'listOwnEndpointBundles': params.append({'in': 'query', 'name': 'cursor', 'required': False, 'schema': {'type': 'string', 'maxLength': 512}})
        item = {'operationId': operation, 'tags': ['EndpointDirectory'], 'summary': operation, 'parameters': params,
            'description': 'ER公钥控制面SOURCE_ONLY，022未迁移/源码未编译运行。账户session或原设备证明分权；不接受SDK API key。原C2C订单查询只能当前买家、原卖家及原合同设备，不能据此执行、改隐私或跳过资金/资格/独立核验。',
            'x-required-scopes': [scope], 'x-source-status': 'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'x-response-max-bytes': 65536, 'x-account-endpoints-per-role-max': 32, 'x-retained-versions-per-endpoint-max': 32,
            'security': [{'BrowserCookie': []}, {'BearerAuth': []}]+([] if operation == 'getOrderEndpointBundle' else [{'DeviceProof': []}]),
            'responses': {success: {'description': '原公钥当前状态；独立信任仍必需', 'content': {'application/json': {'schema': ref(response)}}},
                **{str(code): {'$ref': '#/components/responses/'+str(code)} for code in [400, 401, 403, 404, 409, 429, 503]}}}
        if request:
            item['requestBody'] = {'required': True, 'content': {'application/json': {'schema': ref(request)}}}
            item['x-browser-csrf'] = 'Exact Origin and session-bound X-CSRF-Token for Cookie requests'
        paths.setdefault(path, {})[method] = item
    return api


def make_openapi() -> dict:
    return extend_rental_gap_contracts(extend_rental_complete_meter_contracts(extend_rental_interval_meter_contracts(extend_rental_availability_contracts(extend_rental_readiness_contracts(extend_rental_inspection_contracts(extend_rental_cleanup_contracts(extend_original_seller_finance_contracts(extend_original_dispute_contracts(extend_trade_reputation_contracts(extend_blind_execution_recovery_contracts(extend_blind_output_contracts(extend_blind_execution_contracts(extend_blind_transfer_contracts(_make_openapi_before_blind_transfer()))))))))))))))


def extend_blind_transfer_contracts(api: dict) -> dict:
    """BT source contracts. No SQL, compiler, validator or native runtime."""
    s, paths = api['components']['schemas'], api['paths']
    counter = {'type': 'string', 'pattern': '^(0|[1-9][0-9]{0,19})$', 'maxLength': 20}
    context = {k: ID for k in ['order_id', 'job_id', 'attempt_id', 'seller_id', 'buyer_id', 'seller_endpoint_id',
        'buyer_endpoint_id', 'buyer_result_key_id', 'sender_endpoint_id', 'sender_signing_key_id',
        'receiver_endpoint_id', 'receiver_encryption_key_id', 'local_policy_id', 'object_id', 'stream_id']}
    context.update({k: HASH for k in ['contract_hash', 'buyer_result_key_fingerprint', 'receiver_key_fingerprint', 'kernel_environment_digest']})
    context.update({'profile_id': {'const': 'BINARY_STREAM_1'},
        'suite_id': {'const': 'P11_SODIUM_1_0_22_SEAL_SECRETSTREAM_ED25519_JCS_1'},
        'canonicalization_id': {'const': 'RFC8785_JCS_1'}, 'service_mode': {'const': 'E2E'},
        'privacy_profile': {'const': 'PLATFORM_BLIND'}, 'api_profile_id': enum('P11_CHAT_TEXT_NATIVE_1', 'P11_RESPONSES_TEXT_NATIVE_1', 'P11_MESSAGES_TEXT_NATIVE_1'),
        'fencing_token': counter, 'epoch': counter, 'deadline': TIME, 'original_hard_deadline': TIME,
        'direction': enum('BUYER_TO_SELLER', 'SELLER_TO_BUYER'), 'purpose': enum('INPUT', 'OUTPUT', 'CONTROL'),
        'stream_header': {'const': ''}, 'delivery_id': ID, 'delivery_revision': counter})
    s['OriginalBlindContext'] = obj(context, [k for k in context if k not in ('delivery_id', 'delivery_revision')],
        description='平台授予的无stream_header模板，客户端加密后带真实header的Context必须逐字段匹配；不是执行授权。')
    s['OriginalBlindManifest'] = obj({'profile_id': {'const': 'P11_CIPHER_MANIFEST_1'}, 'context_hash': HASH,
        'header_hash': HASH, 'cipher_bytes': counter, 'cipher_sha256': HASH, 'signer_key_id': ID,
        'expires_at': TIME, 'signature_profile_id': {'const': 'ED25519_JCS_1'},
        'signature': {'type': 'string', 'minLength': 86, 'maxLength': 86}})
    s['OriginalBlindPrepare'] = obj({'original_client_call_id': ID, 'buyer_recipient_id': ID, 'buyer_bundle_hash': HASH,
        'seller_recipient_id': ID, 'seller_bundle_hash': HASH, 'local_policy_id': ID},
        description='无内容原调用意图；local_policy_id只绑定买家声明，执行端必须独立检查当前本地政策。')
    s['OriginalBlindObjectRequest'] = obj({'purpose': enum('OUTPUT', 'CONTROL'), 'delivery_id': ID}, ['purpose'])
    s['OriginalBlindLimits'] = obj({'data_limit_bytes': counter, 'wire_limit_bytes': counter, 'record_limit': counter})
    fields = {'profile_id': {'const': 'P11_ORIGINAL_BLIND_TRANSFER_1'}, 'call_id': ID,
        'state': enum('GRANTED', 'UPLOADING', 'READY', 'REVOKED', 'EXPIRED'), 'original_context': ref('OriginalBlindContext'),
        'limits': ref('OriginalBlindLimits'), 'original_public_model': ID, 'original_buyer_bundle': ref('EndpointPublicBundle'),
        'original_seller_bundle': ref('EndpointPublicBundle'), 'original_manifest': ref('OriginalBlindManifest'),
        'original_manifest_hash': HASH, 'next_missing_chunk': counter, 'total_chunks': counter,
        'independent_trust_required': {'const': True}, 'replayed': {'type': 'boolean'}}
    s['OriginalBlindObject'] = obj(fields, [k for k in fields if k not in ('original_manifest', 'original_manifest_hash')])
    s['OriginalBlindCall'] = obj({'profile_id': {'const': 'P11_BLIND_CALL_1'}, 'call_id': ID,
        'state': enum('ACTIVE', 'REVOKED', 'EXPIRED'), 'input': ref('OriginalBlindObject'),
        'reservation_id': ID, 'reserved_fen': counter, 'replayed': {'type': 'boolean'}})
    s['OriginalBlindBegin'] = obj({'original_manifest': ref('OriginalBlindManifest')})
    s['OriginalBlindChunk'] = obj({'chunk_index': counter, 'cipher_sha256': HASH,
        'ciphertext': {'type': 'string', 'minLength': 2, 'maxLength': 43691, 'pattern': '^[A-Za-z0-9_-]+$'}},
        description='仅原密文：规范无padding base64url、最多32768字节、索引0—2111、原摘要和实际保留字节必须相同。')
    s['OriginalBlindSeal'] = obj({'original_manifest_hash': HASH})
    s['OriginalBlindRevocation'] = obj({'reason': enum('BUYER_CANCELED', 'SELLER_STOPPED', 'PERMISSION_REVOKED')})
    s['OriginalBlindRevocationResult'] = obj({'call_id': ID, 'state': {'const': 'REVOKED_OR_EXPIRED'},
        'execution_cleanup_and_budget_resolution': {'const': 'SEPARATELY_REQUIRED'}})
    rows = [
        ('/orders/{order_id}/blind-calls', 'post', 'prepareOriginalBlindCall', 'OriginalBlindPrepare', 'OriginalBlindCall', '201'),
        ('/blind-calls/{call_id}', 'get', 'getOriginalBlindCall', None, 'OriginalBlindCall', '200'),
        ('/blind-calls/{call_id}/objects', 'post', 'authorizeOriginalBlindObject', 'OriginalBlindObjectRequest', 'OriginalBlindObject', '201'),
        ('/blind-calls/{call_id}/objects/{object_id}', 'get', 'getOriginalBlindObject', None, 'OriginalBlindObject', '200'),
        ('/blind-calls/{call_id}/objects/{object_id}/begin', 'post', 'beginOriginalBlindObject', 'OriginalBlindBegin', 'OriginalBlindObject', '200'),
        ('/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}', 'post', 'putOriginalBlindChunk', 'OriginalBlindChunk', 'OriginalBlindObject', '200'),
        ('/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}', 'get', 'getOriginalBlindChunk', None, 'OriginalBlindChunk', '200'),
        ('/blind-calls/{call_id}/objects/{object_id}/seal', 'post', 'sealOriginalBlindObject', 'OriginalBlindSeal', 'OriginalBlindObject', '200'),
        ('/blind-calls/{call_id}/revoke', 'post', 'revokeOriginalBlindCall', 'OriginalBlindRevocation', 'OriginalBlindRevocationResult', '200')]
    for path, method, operation, request, response, success in rows:
        params = [{'in': 'path', 'name': key, 'required': True, 'schema':
            ({'type': 'string', 'pattern': '^(0|[1-9][0-9]{0,3})$', 'x-maximum-value': 2111} if key == 'cipher_chunk_index' else ID)}
            for key in __import__('re').findall(r'\{([^}]+)\}', path)]
        if method == 'post': params.append({'in': 'header', 'name': 'Idempotency-Key', 'required': True,
            'schema': {'type': 'string', 'minLength': 8, 'maxLength': 128}})
        item = {'operationId': operation, 'tags': ['OriginalBlindTransfer'], 'summary': operation, 'parameters': params,
            'description': 'BT源码未编译运行/023未迁移。当前原C2C资金/角色/公钥版本/设备/预算每次重查；不接SDK API key。READY只证明原签名密文结构，未证明AEAD/END/执行/可信usage。OUTPUT等待独立E2E租约；不允许明文T1替代。',
            'x-required-scopes': ['cipher:transfer'], 'x-response-max-bytes': 65536,
            'x-source-status': 'SOURCE_ONLY_UNCOMPILED_UNEXECUTED', 'x-cipher-chunk-bytes': 32768,
            'security': [{'BrowserCookie': []}, {'BearerAuth': []}, {'DeviceProof': []}],
            'responses': {success: {'description': '原调用/原密文的当前状态', 'content': {'application/json': {'schema': ref(response)}}},
                **{str(code): {'$ref': '#/components/responses/'+str(code)} for code in [400, 401, 403, 404, 409, 429, 503]}}}
        if request:
            item['requestBody'] = {'required': True, 'content': {'application/json': {'schema': ref(request)}}}
            item['x-browser-csrf'] = 'Exact Origin and session-bound X-CSRF-Token for Cookie requests'
        paths.setdefault(path, {})[method] = item
    return api


def extend_blind_execution_contracts(api: dict) -> dict:
    """BE source contracts; no native, database or test execution."""
    s, paths = api['components']['schemas'], api['paths']
    counter = {'type': 'string', 'pattern': '^[1-9][0-9]{0,19}$', 'maxLength': 20}
    fields = {key: ID for key in ['execution_manifest_ref','call_id','order_id','buyer_id','seller_id','device_id',
        'resource_id','capability_id','attempt_id','kernel_environment_ref','local_policy_id','public_model']}
    fields.update({key: HASH for key in ['contract_hash','kernel_environment_digest','model_digest','recipe_digest']})
    fields.update({'profile_id': {'const': 'P11_E2E_TEXT_MANIFEST_1'}, 'fencing_token': counter,
        'resource_lock_generation': counter, 'engine_kind': {'const': 'LLAMA_CPP_NATIVE'},
        'engine_release': {'type':'string','minLength':3,'maxLength':128},
        'protocol_profile_id': enum('P11_CHAT_TEXT_NATIVE_1','P11_RESPONSES_TEXT_NATIVE_1','P11_MESSAGES_TEXT_NATIVE_1'),
        'input_token_limit': {'type':'integer','minimum':1,'maximum':1048576},
        'output_token_limit': {'type':'integer','minimum':1,'maximum':32768},
        'original_input': ref('OriginalBlindObject'), 'created_at': TIME, 'original_hard_deadline': TIME})
    s['BlindTextExecutionManifest'] = obj(fields,
        description='原公开输入和物理generation的独立E2E执行清单；真实prompt/实际max_tokens/stream留密文；需独立本机批准、私有END/原请求检查和实际资源门闩。')
    fields = {'profile_id': {'const':'P11_E2E_TEXT_ADMISSION_1'},'call_id':{'anyOf':[ID,{'const':''}]},
        'state':enum('ISSUED','ACKED','REVOKED','EXPIRED','CLOSED','NO_OFFER'),
        'action':enum('STOP_REQUIRED','EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY','NO_ORIGINAL_LEASE'),
        'lease':ref('Lease'),'original_manifest':ref('BlindTextExecutionManifest'),'issuer_key_id':ID,'replayed':{'type':'boolean'}}
    s['BlindTextExecutionDelivery'] = obj(fields,[k for k in fields if k not in ('lease','original_manifest','issuer_key_id')])
    s['BlindTextExecutionDelivery']['oneOf']=[
        {'properties':{'action':{'const':'NO_ORIGINAL_LEASE'},'call_id':{'const':''},'state':{'const':'NO_OFFER'}},'not':{'anyOf':[{'required':[k]} for k in ['lease','original_manifest','issuer_key_id']]}},
        {'properties':{'action':enum('STOP_REQUIRED','EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY'),'call_id':ID}}]
    s['BlindTextExecutionCleanup'] = obj({'request_id':ID,'manifest_hash':HASH,
        'work_stopped':{'const':True},'tokens_revoked':{'const':True},'workspace_cleared':{'const':True}})
    s['BlindTextExecutionReport'] = obj({'lease_id':ID,'lease_revision':{**VERSION,'maximum':2147483647},
        'sequence':counter,'local_generation':counter,'phase':enum('ACKED','RUNNING','CLEANED'),
        'cleanup':ref('BlindTextExecutionCleanup')},['lease_id','lease_revision','sequence','local_generation','phase'])
    s['BlindTextExecutionAck'] = obj({'profile_id':{'const':'P11_E2E_TEXT_ADMISSION_1'},'lease_id':ID,
        'sequence':counter,'action':enum('CONTINUE','STOP','CLEANED'),'lease':ref('Lease'),'replayed':{'type':'boolean'}},
        ['profile_id','lease_id','sequence','action','replayed'])
    s['BlindTextExecutionIssue'] = obj({})
    rows = [
        ('/blind-calls/{call_id}/execution','post','issueOriginalBlindExecution','BlindTextExecutionIssue','BlindTextExecutionDelivery','201'),
        ('/blind-calls/{call_id}/execution','get','getOriginalBlindExecution',None,'BlindTextExecutionDelivery','200'),
        ('/runner/blind-leases/claim','post','claimOriginalBlindExecution','LeaseClaimWrite','BlindTextExecutionDelivery','200'),
        ('/runner/blind-leases/{lease_id}/reports','post','reportOriginalBlindExecution','BlindTextExecutionReport','BlindTextExecutionAck','200')]
    for path,method,operation,request,response,success in rows:
        params=[{'in':'path','name':key,'required':True,'schema':ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'tags':['BlindTextExecution'],'summary':operation,'parameters':params,
            'description':'BE源码未编译运行/024未迁移。独立子档位与既有JOB/attempt/resource_locks共门闩；原密文、公钥与本机批准仍必需。初始/续期最多45秒，不因到期自动释放物理资源或预算；原设备完整清理后才可复用。提供端常驻Host/私有输出/SDK/JNI等仍未完成。',
            'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','x-required-scopes':['cipher:transfer'],
            'x-response-max-bytes':65536,'security':([{'DeviceProof':[]}] if '/runner/' in path else [{'BrowserCookie':[]},{'BearerAuth':[]}]+([{'DeviceProof':[]}] if method=='get' else [])),
            'responses':{success:{'description':'原E2E执行的当前条件性权限或停止/清理状态','content':{'application/json':{'schema':ref(response)}}},
                **{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin/session-bound CSRF for Cookie writes'
        paths.setdefault(path,{})[method]=item
    return api


def extend_blind_execution_recovery_contracts(api: dict) -> dict:
    """Historical read-only proof; no execution grant or migration."""
    s=api['components']['schemas']
    s['OriginalBlindExecutionEvidence']=obj({
        'profile_id':{'const':'P11_E2E_EXECUTION_EVIDENCE_1'},'call_id':ID,'lease_id':ID,
        'observed_lease_state':enum('ISSUED','ACKED','EXPIRED','REVOKED','CLOSED'),
        'action':{'const':'HISTORICAL_METADATA_ONLY'},'execution_permitted':{'const':False},
        'original_signed_lease':ref('Lease'),'original_manifest':ref('BlindTextExecutionManifest'),'issuer_key_id':ID},
        description='原024 original_payload中的revision=1签名及原manifest。仅历史恢复，按原issued_at核验；不是当前租约、领取、续期、执行/清理权或资金资格，不能延长截止。')
    api['paths'].setdefault('/blind-calls/{call_id}/execution/evidence',{})['get']={
        'operationId':'getOriginalBlindExecutionEvidence','tags':['BlindTextExecutionRecovery'],
        'summary':'Read retained original E2E issuance evidence',
        'description':'原买方会话或原设备当前身份下只读恢复。可在计算过期/清理或资金资格变化后读取原签名元数据；没有新签名、资源占用、预算变更或密文内容许可。',
        'parameters':[{'in':'path','name':'call_id','required':True,'schema':ID}],
        'security':[{'BrowserCookie':[]},{'BearerAuth':[]},{'DeviceProof':[]}],
        'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','x-required-scopes':['cipher:transfer'],
        'x-response-max-bytes':65536,'x-recovery-only':True,
        'responses':{'200':{'description':'Original revision-one signed metadata; execution_permitted=false',
            'content':{'application/json':{'schema':ref('OriginalBlindExecutionEvidence')}}},
            **{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
    return api


def extend_trade_reputation_contracts(api: dict) -> dict:
    """RP authoring: original C2C review and append-only governance, source only."""
    s=api['components']['schemas']
    classes=enum('QUALIFIED','SANDBOX','ASSOCIATED','REFUND_PENDING','REFUNDED','DISPUTED','UNVERIFIED')
    financial=enum('PAID','REFUND_PENDING','PARTIAL_REFUND','FULL_REFUND','FINANCIAL_REVIEW','UNCONFIRMED')
    state=enum('VISIBLE','HELD','REMOVED')
    signals=arr(enum('SELF_DECLARED_ASSOCIATION','COUNTERPART_DECLARED_ASSOCIATION','REPEAT_COUNTERPART_30D'),3)
    score={'type':'integer','minimum':1,'maximum':5}
    s['ReviewDimensions']=obj({'reliability':score,'communication':score,'description_accuracy':score})
    s['ReviewWrite']=obj({'expected_order_version':VERSION,'rating':score,'comment':{'type':'string','maxLength':2000},
        'visibility_consent_version':{'const':'review_public_v1'},'dimensions':ref('ReviewDimensions'),'relationship_declared':BOOL},
        description='双方各一单一次，原已确认付款及成交资格；公开服务文字由本人明确同意。不能提交prompt、生成结果、款项或身份权限。')
    s['ReviewDecision']=obj({'decision_id':ID,'version':VERSION,'actor_id':{'anyOf':[ID,{'const':''}]},
        'action':enum('HOLD','REMOVE','RESTORE','CONFIRM'),'reason_code':ID,'statement':{'type':'string','minLength':1,'maxLength':500},
        'from_state':state,'to_state':state,'created_at':TIME},description='普通交易方响应隐藏审核人身份；原追加历史不覆盖。')
    s['ReviewAppeal']=obj({'appeal_id':ID,'review_id':ID,'decision_version':VERSION,'author_id':ID,
        'reason_code':enum('PRIVACY_CONCERN','UNRELATED_CONTENT','ASSOCIATION_DISAGREEMENT','MODERATION_DISAGREEMENT'),
        'statement':{'type':'string','minLength':1,'maxLength':1000},'created_at':TIME})
    sample_facts={'sample_class':classes,'transaction_environment':enum('SANDBOX','PRODUCTION','UNVERIFIED'),
        'financial_state':financial,'dispute_open':BOOL,'signals':signals}
    s['TradeReview']=obj({'review_id':ID,'order_id':ID,'author_id':ID,'subject_id':ID,'author_role':enum('BUYER','SELLER'),
        'version':VERSION,'rating':score,'comment':{'type':'string','maxLength':2000},'dimensions':ref('ReviewDimensions'),
        'state':state,**sample_facts,'policy_id':{'const':'P11_TRADE_REPUTATION_1'},'created_at':TIME,
        'last_decision':ref('ReviewDecision'),'open_appeals':arr(ref('ReviewAppeal'),10)},
        ['review_id','order_id','author_id','subject_id','author_role','version','rating','comment','dimensions','state',*sample_facts,'policy_id','created_at','open_appeals'])
    s['OrderReviewEligibility']=obj({'order_id':ID,'order_version':VERSION,'can_review':BOOL,
        'reason_codes':arr(enum('ALREADY_REVIEWED','NO_QUALIFIED_TRADE','NO_CONFIRMED_ORIGINAL_PAYMENT','FINANCIAL_FACTS_REQUIRE_REVIEW'),5),
        'policy_id':{'const':'P11_TRADE_REPUTATION_1'},'visibility_consent_version':{'const':'review_public_v1'},'items':arr(ref('TradeReview'),2)})
    s['PublicTradeReview']=obj({'review_id':ID,'rating':score,'comment':{'type':'string','maxLength':2000},
        'dimensions':ref('ReviewDimensions'),**sample_facts,'created_at':TIME},description='不含买方/订单/支付/审核人身份或申诉文字。')
    s['SellerReputation']=obj({'seller_id':ID,'policy_id':{'const':'P11_TRADE_REPUTATION_1'},'window_days':{'const':180},
        'score_hundredths':{'type':'integer','minimum':0,'maximum':500},'scored_buyers':UINT,
        'sample_counts':obj({k:UINT for k in classes['enum']}),'financial_counts':obj({k:UINT for k in financial['enum']}),'withheld_counts':obj({'HELD':UINT,'REMOVED':UINT}),'disputed_samples':UINT,
        'dimension_hundredths':obj({k:{'type':'integer','minimum':0,'maximum':500} for k in ['reliability','communication','description_accuracy']}),
        'evidence_meaning':{'const':'SUBJECTIVE_SERVICE_ONLY_NOT_DEVICE_PRIVACY_OR_INCOME_PROOF'},
        'items':arr(ref('PublicTradeReview'),50),'next_cursor':{'anyOf':[ID,{'type':'null'}]}},
        description='180天窗口，每买方最新正常合格可见评价一票。测试/关联/退款/争议不计普通评分；资金与样本分类独立统计，同一数据库快照。零样本为0，不伪造默认五星。')
    s['ReviewAppealInput']=obj({'expected_review_version':VERSION,'reason_code':enum('PRIVACY_CONCERN','UNRELATED_CONTENT','ASSOCIATION_DISAGREEMENT','MODERATION_DISAGREEMENT'),
        'statement':{'type':'string','minLength':1,'maxLength':1000}})
    s['ReviewModerationInput']=obj({'expected_review_version':VERSION,'action':enum('HOLD','REMOVE','RESTORE','CONFIRM'),
        'reason_code':enum('CONTENT_REVIEW','ASSOCIATION_REVIEW','PERSONAL_DATA','THREATS_OR_SPAM','UNRELATED_CONTENT','PROVEN_MANIPULATION','REVIEW_CLEARED','APPEAL_UPHELD','ORIGINAL_DECISION_CONFIRMED'),
        'statement':{'type':'string','minLength':1,'maxLength':500},'appeal_id':ID,'appeal_outcome':enum('UPHELD','OVERTURNED'),'decision_evidence_ref':ID},
        ['expected_review_version','action','reason_code','statement'],
        description='SUPPORT独立当前角色，原双方不得处理自身交易。申诉须不同审核人；CONFIRM只可维持原申诉。PROVEN_MANIPULATION需当前独立AUDITOR批准、同原review/order/contract的REPUTATION_ASSOCIATION_1证据。无支付删评或款项字段。')
    s['ReviewHistoryEntry']=obj({'event_id':ID,'kind':enum('DECISION','APPEAL','APPEAL_OUTCOME'),'version':VERSION,
        'action':ID,'reason_code':ID,'statement':{'type':'string','minLength':1,'maxLength':1000},'appeal_id':ID,'created_at':TIME},
        ['event_id','kind','version','action','reason_code','statement','created_at'])
    s['ReviewHistoryPage']=obj({'review_id':ID,'items':arr(ref('ReviewHistoryEntry'),50),'next_cursor':{'anyOf':[ID,{'type':'null'}]}},
        description='按不可变随机ID升序分页，不承诺为时间排序；原created_at和version保留。')
    s['ReviewModerationPage']=obj({'items':arr(ref('TradeReview'),50),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    rows=[('/orders/{order_id}/reviews','post','createReview','ReviewWrite','TradeReview','201','review:create'),
        ('/orders/{order_id}/reviews','get','getOrderReviews',None,'OrderReviewEligibility','200','review:read'),
        ('/reviews/{review_id}','get','getTradeReview',None,'TradeReview','200','review:read'),
        ('/sellers/{seller_id}/reputation','get','getSellerReputation',None,'SellerReputation','200','market:read'),
        ('/reviews/{review_id}/appeals','post','createReviewAppeal','ReviewAppealInput','TradeReview','201','review:appeal'),
        ('/support/reviews','get','listReviewModerationQueue',None,'ReviewModerationPage','200','review:moderate'),
        ('/support/reviews/{review_id}/decisions','post','decideReviewModeration','ReviewModerationInput','TradeReview','200','review:moderate'),
        ('/reviews/{review_id}/history','get','getReviewHistory',None,'ReviewHistoryPage','200','review:read')]
    paged={'getSellerReputation','listReviewModerationQueue','getReviewHistory'}
    for path,method,operation,request,response,success,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation in paged:params += [{'in':'query','name':'cursor','schema':ID},{'in':'query','name':'limit','schema':{'type':'integer','minimum':1,'maximum':50,'default':20}}]
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'tags':['TradeReputation'],'summary':operation,'parameters':params,
            'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],'x-required-scopes':[scope],
            'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','x-reputation-policy':'P11_TRADE_REPUTATION_1',
            'description':'RP原C2C评价源码/027未迁移。主观评价不证明内核、隐私或收益，不改成交/资金/设备资格。原会话、当前角色、原订单和幂等恢复。',
            'responses':{success:{'description':'原评价或只读主观服务投影','content':{'application/json':{'schema':ref(response)}}},
            **{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin/session-bound CSRF for Cookie writes'
        api['paths'].setdefault(path,{})[method]=item
    return api


def extend_original_dispute_contracts(api: dict) -> dict:
    """DS original-order disputes, limited disclosure and separate finance source."""
    s, paths = api['components']['schemas'], api['paths']
    reason=enum('SERVICE_UNAVAILABLE','DELIVERY_OR_SPECIFICATION','BILLING_OR_PAYMENT','PRIVACY_OR_ACCESS','OTHER_CONTRACT_ISSUE')
    state=enum('OPEN','WAITING_PARTIES','REVIEWING','DECIDED','APPEALED','CLOSED')
    version={'type':'integer','minimum':1,'maximum':2147483645}
    text4000={'type':'string','minLength':1,'maxLength':4000}
    consent={'const':'dispute_statement_v1'}
    def bounded(low,high):return {'type':'integer','minimum':low,'maximum':high}
    fields={'profile_id':{'const':'P11_ORIGINAL_DISPUTE_POLICY_1'},'policy_id':ID,'publication_evidence_ref':ID,
        'opening_window_seconds':bounded(1,90*86400),'response_seconds':bounded(1,7*86400),'decision_seconds':bounded(1,7*86400),
        'appeal_seconds':bounded(1,30*86400),'hold_seconds':bounded(1,7*86400),'maximum_order_hold_seconds':bounded(1,30*86400),
        'maximum_appeal_rounds':bounded(1,3),'maximum_copy_ttl_seconds':bounded(1,86400)}
    s['DisputePolicy']=obj(fields,description='Explicit independently published policy; response<=decision<=order hold cap, hold<=order hold cap. No implicit published SLA.')
    s['DisputePolicyView']=obj({'policy':ref('DisputePolicy'),'policy_digest':HASH,'selected_copies_available':{'type':'boolean'}})
    s['DisputeFact']=obj({'reference_id':ID,'kind':enum('CONTRACT','PAYMENT','REFUND','JOB','DELIVERY','RENTAL'),'state':ID,'amount_fen':UINT,'environment':enum('SANDBOX','PRODUCTION')},['reference_id','kind','state'])
    s['DisputeFacts']=obj({'order_id':ID,'contract_hash':HASH,'observed_at':TIME,'items':arr(ref('DisputeFact'),32,1),'truncated':{'type':'boolean'}})
    s['DisputeStatementPreview']=obj({'statement_id':ID,'actor_role':enum('BUYER','SELLER'),'preview':{'type':'string','maxLength':384},'created_at':TIME})
    s['DisputeHold']=obj({'state':enum('ACTIVE','RELEASED','EXPIRED'),'expires_at':TIME,'order_hold_limit_at':TIME,'meaning':{'const':'BOUNDED_ORIGINAL_ORDER_NEW_SELLER_SETTLEMENT_ONLY'}})
    s['DisputeCopy']=obj({'copy_id':ID,'owner_id':ID,'reviewer_id':ID,'assignment_version':VERSION,'version':VERSION,'kind':enum('TEXT_FIELD','PNG_SCREENSHOT'),
        'field_label':{'type':'string','minLength':1,'maxLength':64},'state':enum('ACTIVE','EXPIRED'),'expires_at':TIME,'cipher_bytes':bounded(29,262172)},
        description='Selected copy metadata only. Field label is masked for other parties/unassigned support. Retired ciphertext is absent from active list.')
    s['DisputeRefundRecommendation']=obj({'recommendation_id':ID,'order_id':ID,'decision_id':ID,'financial_authorization':{'const':False},
        'state':enum('INDEPENDENT_REFUND_REVIEW_REQUIRED','HISTORICAL_RECOMMENDATION_UNDER_APPEAL')})
    code=enum('INSUFFICIENT_EVIDENCE','METADATA_FINDING','SELECTIVE_COPY_FINDING','REFUND_REVIEW_RECOMMENDED','CORRECTION_REQUESTED','NO_ADDITIONAL_ACTION')
    responsibility=enum('BUYER','SELLER','PLATFORM','CHANNEL','UNDETERMINED')
    findings=enum('ORIGINAL_FACTS_REVIEWED','LIMITED_COPY_REVIEWED','FACTS_INSUFFICIENT','INDEPENDENT_FINANCE_REQUIRED')
    fields={'decision_id':ID,'case_version':VERSION,'appeal_round':bounded(0,3),'decision_code':code,'responsibility':responsibility,
        'finding_scope':enum('METADATA_ONLY','SELECTED_COPY_ONLY'),'reason_code':findings,'statement':{'type':'string','minLength':1,'maxLength':2000},
        'evidence_refs':arr(ID,20,1),'facts_digest':HASH,'appeal_resolution':enum('UPHELD','CHANGED'),'refund_recommendation':ref('DisputeRefundRecommendation'),'created_at':TIME}
    s['DisputeDecision']=obj(fields,[k for k in fields if k not in ('appeal_resolution','refund_recommendation')],
        description='Immutable support assessment. Selected-copy finding requires current explicit read confirmation. A refund suggestion never authorizes money.')
    fields={'dispute_id':ID,'order_id':ID,'buyer_id':ID,'seller_id':ID,'opened_by':ID,'requested_resolution':enum('REFUND','CORRECTION','EXPLANATION','OTHER'),
        'version':VERSION,'state':state,'reason_code':reason,'service_mode':enum('PLAINTEXT','E2E','GPU_RENTAL'),'privacy_profile':enum('STANDARD','PLATFORM_BLIND','ATTESTED_CONFIDENTIAL'),
        'policy':ref('DisputePolicy'),'assigned_reviewer_id':ID,'assignment_version':bounded(0,2147483646),'appeal_round':bounded(0,3),
        'response_due_at':TIME,'decision_due_at':TIME,'appeal_due_at':TIME,'escalated':{'type':'boolean'},'settlement_hold':ref('DisputeHold'),
        'facts':ref('DisputeFacts'),'statement_previews':arr(ref('DisputeStatementPreview'),2),'active_copies':arr(ref('DisputeCopy'),8),
        'latest_decision':ref('DisputeDecision'),'updated_at':TIME,'selected_copies_available':{'type':'boolean'}}
    s['Dispute']=obj(fields,[k for k in fields if k not in ('assigned_reviewer_id','appeal_due_at','latest_decision')],description='Original immutable C2C parties/contract and frozen policy. No inference content or decryption keys.')
    s['DisputePage']=obj({'items':arr(ref('Dispute'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    s['DisputeWrite']=obj({'order_id':ID,'expected_order_version':version,'policy_id':ID,'reason_code':reason,'statement':text4000,'visibility_consent_version':consent,'requested_resolution':enum('REFUND','CORRECTION','EXPLANATION','OTHER')})
    s['DisputeVersionWrite']=obj({'expected_version':version})
    s['DisputeStatementWrite']=obj({'expected_version':version,'reason_code':reason,'statement':text4000,'visibility_consent_version':consent})
    s['AppealWrite']=obj({'expected_version':version,'decision_ref':ID,'reason_code':enum('FACTS_INCOMPLETE','DECISION_DISAGREEMENT','PRIVACY_CONCERN'),'statement':text4000,'visibility_consent_version':consent})
    fields={'expected_version':version,'decision_code':code,'responsibility':responsibility,'reason_code':findings,'statement':{'type':'string','minLength':1,'maxLength':2000},'evidence_refs':arr(ID,20,1),'appeal_resolution':enum('UPHELD','CHANGED')}
    s['DisputeDecisionWrite']=obj(fields,[k for k in fields if k!='appeal_resolution'])
    fields={'expected_version':version,'expected_reviewer_id':ID,'kind':enum('TEXT_FIELD','PNG_SCREENSHOT'),'field_label':{'type':'string','minLength':1,'maxLength':64},'visibility_consent_version':{'const':'dispute_selected_copy_v1'},'expires_in_seconds':bounded(1,86400),
        'selected_text':{'type':'string','minLength':1,'maxLength':4096},'png_base64':{'type':'string','minLength':12,'maxLength':349528,'pattern':'^iVBORw0KGgo[A-Za-z0-9+/]*={0,2}$'}}
    s['DisputeCopyWrite']=obj(fields,[k for k in fields if k not in ('selected_text','png_base64')],
        allOf=[{'if':{'properties':{'kind':{'const':'TEXT_FIELD'}}},'then':{'required':['selected_text'],'not':{'required':['png_base64']}},'else':{'required':['png_base64'],'not':{'required':['selected_text']}}}],
        description='Optional independently consented copy only: 4096 Unicode characters or PNG <=256KiB/1048576 pixels, normalized without ancillary metadata. JSON request <=393216 bytes. Finite policy TTL.')
    s['DisputeCopyActionWrite']=obj({'expected_version':version,'expected_copy_version':version,'read_receipt_id':ID},['expected_version','expected_copy_version'])
    operationkey={'type':'string','minLength':8,'maxLength':128,'pattern':'^[!-~]+$'}
    s['DisputeCopyRecoveryWrite']=obj({'original_operation_key':operationkey})
    s['DisputeCopyAbandonWrite']=obj({'original_operation_key':operationkey,'expected_version':version})
    s['DisputeCopyRecovery']=obj({'state':enum('ORIGINAL_CONFIRMED','ABANDONED','NOT_OBSERVED','ORIGINAL_PENDING'),'original_copy_id':ID,'dispute':ref('Dispute')},['state','dispute'],
        description='NOT_OBSERVED is not failure; explicit original-key abandonment serializes with grant creation. Confirmed response identifies the original historical copy.')
    s['DisputeCopyContent']=obj({'copy':ref('DisputeCopy'),'read_receipt_id':{'type':'string','maxLength':128},'mime_type':enum('text/plain; charset=utf-8','image/png'),
        'selected_text':{'type':'string','minLength':1,'maxLength':4096},'png_base64':{'type':'string','maxLength':349528},
        'meaning':enum('OWNER_PREVIEW_NOT_REVIEWER_CONFIRMATION','SELECTED_COPY_ACCESS_NOT_COMPLETE_RESULT_OR_FINANCIAL_PROOF')},['copy','read_receipt_id','mime_type','meaning'],
        description='No-store selected copy response, never persisted as safe idempotent reply. Empty read receipt for owner preview; separate current reviewer confirmation required.')
    s['DisputeHistoryEntry']=obj({'action_id':ID,'case_version':VERSION,'action':ID,'reason_code':ID,'reference_id':ID,'state':state,'statement':text4000,'created_at':TIME},['action_id','case_version','action','reason_code','state','created_at'])
    s['DisputeHistoryPage']=obj({'dispute_id':ID,'items':arr(ref('DisputeHistoryEntry'),20),'next_cursor':{'anyOf':[{'type':'string','pattern':'^[1-9][0-9]{0,9}$','maxLength':10},{'type':'null'}]}})
    for name in ['Refund','RefundReview']:
        s[name]['properties'].update({'dispute_recommendation_ref':ID,'dispute_recommendation_state':enum('INDEPENDENT_REFUND_REVIEW_REQUIRED','HISTORICAL_RECOMMENDATION_UNDER_APPEAL')})
        s[name]['dependentRequired']={'dispute_recommendation_ref':['dispute_recommendation_state'],'dispute_recommendation_state':['dispute_recommendation_ref']}
    s['RefundWrite']['properties']['dispute_recommendation_ref']=ID
    rows=[('/disputes','post','createDispute','DisputeWrite','Dispute','201','dispute:create'),('/disputes/{dispute_id}','get','getDispute',None,'Dispute','200','dispute:read'),
        ('/disputes/{dispute_id}/appeals','post','createAppeal','AppealWrite','Dispute','201','dispute:appeal'),('/admin/disputes/{dispute_id}/decisions','post','recordDisputeDecision','DisputeDecisionWrite','Dispute','200','admin:dispute'),
        ('/dispute-policy','get','getDisputePolicy',None,'DisputePolicyView','200','dispute:read'),('/orders/{order_id}/disputes','get','listOrderDisputes',None,'DisputePage','200','dispute:read'),
        ('/admin/disputes','get','listDisputeQueue',None,'DisputePage','200','admin:dispute'),('/admin/disputes/{dispute_id}/claim','post','claimDisputeReview','DisputeVersionWrite','Dispute','200','admin:dispute'),
        ('/disputes/{dispute_id}/statements','post','replyDispute','DisputeStatementWrite','Dispute','201','dispute:respond'),('/disputes/{dispute_id}/close','post','closeDispute','DisputeVersionWrite','Dispute','200','dispute:read'),
        ('/disputes/{dispute_id}/copies','post','createDisputeCopy','DisputeCopyWrite','Dispute','201','dispute:evidence'),('/disputes/{dispute_id}/copies/{copy_id}/content','get','readDisputeCopy',None,'DisputeCopyContent','200','dispute:read'),
        ('/disputes/{dispute_id}/copies/{copy_id}/read-confirmations','post','confirmDisputeCopyRead','DisputeCopyActionWrite','Dispute','200','admin:dispute'),
        ('/disputes/{dispute_id}/copies/{copy_id}/revocations','post','revokeDisputeCopy','DisputeCopyActionWrite','Dispute','200','dispute:evidence'),
        ('/disputes/{dispute_id}/history','get','getDisputeHistory',None,'DisputeHistoryPage','200','dispute:read'),
        ('/disputes/{dispute_id}/copy-recoveries','post','recoverDisputeCopy','DisputeCopyRecoveryWrite','DisputeCopyRecovery','200','dispute:evidence'),
        ('/disputes/{dispute_id}/copy-abandonments','post','abandonDisputeCopy','DisputeCopyAbandonWrite','Dispute','200','dispute:evidence')]
    for path,method,operation,request,response,success,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation in ('listOrderDisputes','listDisputeQueue','getDisputeHistory'):
            cursor={'type':'string','pattern':'^[1-9][0-9]{0,9}$','maxLength':10} if operation=='getDisputeHistory' else ID
            params += [{'in':'query','name':'cursor','schema':cursor},{'in':'query','name':'limit','schema':{'type':'integer','minimum':1,'maximum':20,'default':10}}]
        if method=='post' and operation!='recoverDisputeCopy':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':operationkey})
        item={'operationId':operation,'summary':operation,'tags':['OriginalDisputes'],'parameters':params,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],
            'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'description':'Original immutable C2C context, current account/independent reviewer, strict fields. Optional selected copies require separate explicit finite consent. Bounded hold only gates NEW seller settlement. Support decisions never pay or authorize refunds.',
            'responses':{success:{'description':'Original dispute metadata or explicitly authorized copy','content':{'application/json':{'schema':ref(response)}}},
                **{str(c):{'$ref':'#/components/responses/'+str(c)} for c in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}}
        if method=='post':item['x-browser-csrf']='Exact Origin/session-bound CSRF, including read-only POST recovery'
        if operation=='readDisputeCopy':item['x-cache-policy']='no-store; no idempotency response copy or private content journal'
        paths.setdefault(path,{})[method]=item
    return api


def extend_original_seller_finance_contracts(api: dict) -> dict:
    """SF original seller direct-receipt reconciliation and gated royalty source."""
    s,paths=api['components']['schemas'],api['paths']
    money={'type':'integer','minimum':0,'maximum':5000}
    version={'type':'integer','minimum':1,'maximum':2147483645}
    state=enum('DRAFT','REVIEWING','APPROVED','SUBMITTED','SETTLED','UNKNOWN','FAILED')
    kind=enum('SELLER_DIRECT_RECEIPT_1','ORIGINAL_SELLER_ROYALTY_1')
    fields={key:ID for key in ['order_id','payment_id','buyer_id','seller_id']}
    fields.update({'order_version':VERSION,'contract_hash':HASH,**{k:money for k in ['collected_fen','gross_fen','commission_fen','seller_net_fen','confirmed_refund_fen']},
        'positive_qualification_count':{'type':'integer','minimum':1,'maximum':5000},'qualification_digest':HASH,
        'confirmed_refund_count':{'type':'integer','minimum':0,'maximum':5000},'refund_digest':HASH})
    s['SellerFinanceSnapshot']=obj(fields,description='Original closed order, positive accepted/independently metered qualifications, balanced journals and confirmed signed unused-balance refunds. collected=gross+refund; gross=commission+net. No caller amounts.')
    fields={key:ID for key in ['batch_id','settlement_id','order_id','seller_id','payment_id','finance_route_ref','prepared_by','approved_by','submitted_by']}
    fields.update({'version':VERSION,'state':state,'review_state':enum('PENDING','APPROVED','REJECTED'),'finance_kind':kind,'environment':enum('SANDBOX','PRODUCTION'),'snapshot':ref('SellerFinanceSnapshot'),
        'snapshot_digest':HASH,'review_required':{'type':'boolean'},'confirmed_original_credit_fen':money,'confirmed_commission_fen':money,
        'financial_meaning':enum('EARNED_MIRROR_NOT_WALLET_OR_BANK_CREDIT','ORIGINAL_ALIPAY_SELLER_CREDIT_REFUNDS_SEPARATE_NO_SECOND_PAYOUT','ORIGINAL_PLATFORM_COMMISSION_SHARED_NOT_NEW_SELLER_OR_BANK_PAYOUT'),'updated_at':TIME})
    s['SettlementBatch']=obj(fields,[k for k in fields if k not in ('approved_by','submitted_by')],description='Three distinct current actors for preparation/review/dispatch. Direct collection only queries the original Alipay seller credit. Original credit and refunds are separate; not a wallet, new seller payment or bank payout.')
    s['Settlement']=deepcopy(s['SettlementBatch'])
    s['SellerFinancePage']=obj({'items':arr(ref('SettlementBatch'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    s['SellerFinanceClosure']=obj({'order_id':ID,'order_version':VERSION,'closed':{'const':True},'meaning':{'const':'ORIGINAL_ORDER_CLOSED_NO_AUTOMATIC_REFUND_OR_PAYOUT'}})
    fields={'order_id':ID,'order_version':VERSION,'environment':enum('SANDBOX','PRODUCTION'),'closed':{'type':'boolean'},**{k:money for k in ['earned_gross_fen','accrued_commission_fen','provisional_seller_fen','confirmed_refund_fen']},
        'batch':ref('SettlementBatch'),'meaning':{'const':'EARNED_PROVISIONAL_AND_ORIGINAL_CHANNEL_FACTS_ARE_SEPARATE'}}
    s['SellerFinanceOrder']=obj(fields,[k for k in fields if k not in ('batch','environment')])
    s['SellerFinanceRoute']=obj({'finance_route_ref':ID,'finance_kind':kind,'seller_id':ID,'commission_bps':{'type':'integer','minimum':0,'maximum':10000},'new_batch_supported':{'type':'boolean'},'valid_until':TIME},
        description='No channel account identifier, credentials or private route snapshot. Current new batches support only independently approved direct/no-fee original collection; formal royalty sales remain disabled.')
    s['SellerFinanceRoutePage']=obj({'order_id':ID,'items':arr(ref('SellerFinanceRoute'),128)})
    s['SettlementBatchWrite']=obj({'order_id':ID,'expected_order_version':version,'finance_route_ref':ID},description='Server selects original qualifications, journals, amounts, actual seller and channel. No arbitrary settlement IDs, amount, payee or ordinary transfer.')
    s['SellerFinanceReviewWrite']=obj({'expected_version':version,'snapshot_digest':HASH,'decision':enum('APPROVED','REJECTED'),
        'reason_code':enum('ORIGINAL_FACTS_CONFIRMED','INSUFFICIENT_EVIDENCE','ORIGINAL_ROUTE_UNAVAILABLE','REQUIRES_RECONCILIATION')})
    s['SellerFinanceVersionWrite']=obj({'expected_version':version})
    s['SellerFinanceHistoryEntry']=obj({'action_id':ID,'case_version':VERSION,'action':enum('PREPARE','REVIEW','DISPATCH','QUERY','OBSERVE','REQUIRE_REVIEW'),'state':state,'created_at':TIME})
    s['SellerFinanceHistoryPage']=obj({'batch_id':ID,'items':arr(ref('SellerFinanceHistoryEntry'),20),'next_cursor':{'anyOf':[{'type':'string','pattern':'^[1-9][0-9]{0,9}$','maxLength':10},{'type':'null'}]}})
    s['SellerFinanceItem']=obj({'item_id':ID,'qualification_id':ID,'journal_id':ID,**{k:money for k in ['gross_fen','commission_fen','channel_cost_fen','seller_net_fen']},'state':enum('HELD','ELIGIBLE','BATCHED','SETTLED','REVERSED')})
    s['SellerFinanceItemsPage']=obj({'batch_id':ID,'items':arr(ref('SellerFinanceItem'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    s['SellerFinanceIssue']=obj({'issue_id':ID,'reason_code':enum('DIRECT_RECEIPT_DISCREPANCY','ORIGINAL_QUERY_UNRESOLVED','ORIGINAL_ROUTE_REVOKED','ORIGINAL_FACTS_CHANGED','ORIGINAL_QUERY_HORIZON_EXCEEDED','SHARING_FAILED'),'query_generation':VERSION,'created_at':TIME})
    s['SellerFinanceIssuesPage']=obj({'batch_id':ID,'items':arr(ref('SellerFinanceIssue'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    rows=[('/seller/settlements','get','listOwnSettlements',None,'SellerFinancePage','finance:read'),('/settlements/{settlement_id}','get','getSettlement',None,'Settlement','finance:read'),
        ('/admin/settlement-batches','post','createSettlementBatch','SettlementBatchWrite','SettlementBatch','finance:prepare'),('/admin/settlement-batches/{batch_id}','get','getSettlementBatch',None,'SettlementBatch','finance:read'),
        ('/admin/settlement-batches/{batch_id}/approve','post','approveSettlementBatch','SellerFinanceReviewWrite','SettlementBatch','finance:review'),('/admin/settlement-batches/{batch_id}/submit','post','submitSettlementBatch','SellerFinanceVersionWrite','SettlementBatch','finance:submit'),
        ('/orders/{order_id}/finance-close','post','closeSellerFinanceOrder','SellerFinanceVersionWrite','SellerFinanceClosure','finance:close'),('/orders/{order_id}/seller-finance','get','getOrderSellerFinance',None,'SellerFinanceOrder','finance:read'),
        ('/admin/settlement-batches','get','listSettlementBatchQueue',None,'SellerFinancePage','finance:read'),('/admin/settlement-routes','get','listSellerFinanceRoutes',None,'SellerFinanceRoutePage','finance:prepare'),
        ('/admin/settlement-batches/{batch_id}/query','post','querySettlementBatch','SellerFinanceVersionWrite','SettlementBatch','finance:query'),
        ('/settlement-batches/{batch_id}/history','get','getSellerFinanceHistory',None,'SellerFinanceHistoryPage','finance:read'),('/settlement-batches/{batch_id}/items','get','getSellerFinanceItems',None,'SellerFinanceItemsPage','finance:read'),('/settlement-batches/{batch_id}/issues','get','getSellerFinanceIssues',None,'SellerFinanceIssuesPage','finance:read')]
    paged={'listOwnSettlements','listSettlementBatchQueue','getSellerFinanceHistory','getSellerFinanceItems','getSellerFinanceIssues'}
    for path,method,operation,request,response,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation in paged:
            cursor={'type':'string','pattern':'^[1-9][0-9]{0,9}$','maxLength':10} if operation=='getSellerFinanceHistory' else ID
            params += [{'in':'query','name':'cursor','schema':cursor},{'in':'query','name':'limit','schema':{'type':'integer','minimum':1,'maximum':20,'default':10}}]
        if operation=='listSellerFinanceRoutes':params.append({'in':'query','name':'order_id','required':True,'schema':ID})
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'summary':operation,'tags':['OriginalSellerFinance'],'parameters':params,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],
            'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'description':'Original C2C seller finance with current roles, independent source snapshots, bounded dispute holds and exact original-query recovery. Direct/no-fee collection is never paid to the seller twice. Royalty adapter source does not enable a new collection/sale capability. No ordinary transfer or bank payout.',
            'responses':{'200':{'description':'Original financial metadata; request acceptance, actual original credit, refund and bank payout remain distinct','content':{'application/json':{'schema':ref(response)}}},
                **{str(c):{'$ref':'#/components/responses/'+str(c)} for c in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and current session-bound CSRF'
        paths.setdefault(path,{})[method]=item
    return api



def extend_rental_cleanup_contracts(api: dict) -> dict:
    """RLC original device assertions and separately reviewed physical cleanup.
    Source-only. No evidence production, trusted meter, budget or funds release.
    """
    s,paths=api['components']['schemas'],api['paths']
    version={'type':'integer','minimum':1,'maximum':2147483645}
    generation={'type':'string','pattern':'^[1-9][0-9]{0,18}$','maxLength':19,
        'description':'Canonical positive BIGINT, at most 9223372036854775807.'}
    s['RentalCleanupWrite']=obj({'expected_version':version,'resource_lock_generation':generation,
        'work_stopped':{'const':True},'tokens_revoked':{'const':True},'workspace_cleared':{'const':True},
        'cleanup_manifest_hash':HASH,'signature_profile_id':{'const':'P11_RENTAL_DEVICE_CLEANUP_ED25519_1'},
        'signature':{'type':'string','pattern':'^[A-Za-z0-9_-]{86}$','minLength':86,'maxLength':86}},
        description='Original current device ED25519 business signature over fixed ASCII/LF scope and original cleanup digest. This is only a device assertion: receipt is CLEANING/PENDING; it cannot release physical ownership or budget. Failure never fabricates this successful assertion.')
    s['RentalCleanupScope']=obj({**{key:ID for key in ['session_id','order_id','buyer_id','seller_id','device_id','resource_id','environment_revision']},
        'resource_lock_generation':generation,'kernel_environment_digest':HASH,'execution_manifest_hash':HASH})
    s['RentalCleanupContext']=obj({'profile_id':{'const':'P11_RENTAL_CLEANUP_CONTEXT_1'},'scope':ref('RentalCleanupScope'),
        'session_version':version,'state':enum('STOPPING','QUARANTINED'),'cleanup_state':enum('PENDING','FAILED'),'stopped_at':TIME},
        description='Read over independently provisioned control origin by original signed device; not a platform-signed response or execution/cleanup authority. Must match independently approved original scope.')
    fields={'profile_id':{'const':'P11_RENTAL_CLEANUP_REPORT_1'},'report_id':ID,'scope':ref('RentalCleanupScope'),
        'session':ref('RentalSession'),'verification_state':enum('PENDING','CONFIRMED','REJECTED'),
        'cleanup_manifest_hash':HASH,'report_digest':HASH,'reported_at':TIME,'decision_id':ID,
        'physical_released':BOOL,'budget_released':{'const':False}}
    s['RentalCleanupReceipt']=obj(fields,[key for key in fields if key!='decision_id'],
        description='Immutable original report or independent decision. PENDING cannot release; CONFIRMED releases only the matching physical generation after current independent stopped-work/residual evidence, revocation and same-transaction history/event. Budget/meter/charge/refund stay separate.')
    decision_version={'type':'integer','minimum':2,'maximum':2147483646}
    s['RentalCleanupReviewWrite']=obj({'expected_version':decision_version,'report_id':ID,'decision':enum('CONFIRMED','REJECTED'),
        'reason_code':enum('ORIGINAL_CLEANUP_CORROBORATED','INSUFFICIENT_EVIDENCE','ORIGINAL_RESIDUALS_UNRESOLVED'),
        'stopped_evidence_ref':ID,'residual_evidence_ref':ID},['expected_version','report_id','decision','reason_code'],
        oneOf=[{'properties':{'decision':{'const':'CONFIRMED'},'reason_code':{'const':'ORIGINAL_CLEANUP_CORROBORATED'}},'required':['stopped_evidence_ref','residual_evidence_ref']},
            {'properties':{'decision':{'const':'REJECTED'},'reason_code':enum('INSUFFICIENT_EVIDENCE','ORIGINAL_RESIDUALS_UNRESOLVED')},'not':{'anyOf':[{'required':['stopped_evidence_ref']},{'required':['residual_evidence_ref']}]}}],
        description='Independent current OPERATOR user, different from original buyer and seller. Confirmation requires two distinct current approved evidence refs fully bound to original report/plan/generation and reviewer roles. No direct device approval.')
    rows=[('/rental-sessions/{session_id}/cleanup','post','recordRentalCleanup','RentalCleanupWrite','RentalCleanupReceipt','device:rental'),
        ('/rental-sessions/{session_id}/cleanup/confirm','post','confirmRentalCleanup','RentalCleanupReviewWrite','RentalCleanupReceipt','rental:cleanup:review'),
        ('/rental-sessions/{session_id}/cleanup','get','getRentalCleanup',None,'RentalCleanupReceipt','rental:read'),
        ('/runner/rental-sessions/{session_id}/cleanup-context','get','getRentalCleanupContext',None,'RentalCleanupContext','device:rental')]
    for path,method,operation,request,response,scope in rows:
        params=[{'in':'path','name':'session_id','required':True,'schema':ID}]
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'tags':['Rental'],'summary':operation,'description':'Original rental cleanup: signed device assertion, independent physical confirmation, original immutable recovery; no budget or fund release.',
            'security':[{'BearerAuth':[]}]+([{'BrowserCookie':[]}] if scope!='device:rental' else []),
            'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','parameters':params,
            'responses':{'200':{'description':'Safe original cleanup metadata; receipt, independent verification and financial qualification are separate.','content':{'application/json':{'schema':ref(response)}}},
                **{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}}
        if scope=='device:rental':item['x-device-proof-profile']='P11_DEVICE_ED25519_1'
        if operation=='getRentalCleanup':item['x-scope-alternatives']=['current original signed device: device:rental','current independent OPERATOR: rental:cleanup:review','current original buyer/seller: rental:read']
        if scope!='device:rental':item['x-browser-csrf']='Exact Origin and current session-bound CSRF on writes'
        paths.setdefault(path,{})[method]=item
    return api


def extend_rental_inspection_contracts(api: dict) -> dict:
    """RCI explicit independent MANUAL inspection, not hardware attestation."""
    s,paths=api['components']['schemas'],api['paths']
    timestamp={'type':'string','format':'date-time','pattern':r'^(?:20[0-9]{2}|2100)-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{0,5}[1-9])?Z$',
        'description':'Canonical UTC RFC3339, microsecond precision or coarser; no trailing fractional zero or timezone alias.'}
    method={'const':'MANUAL_PHYSICAL_INSPECTION_1'}
    s['RentalInspectionScope']=obj({'original':ref('RentalCleanupScope'),'report_id':ID,'report_digest':HASH,'cleanup_manifest_hash':HASH,'reported_at':timestamp})
    s['RentalInspectionSource']=obj({'profile_id':{'const':'P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1'},
        **{k:ID for k in ['source_id','key_id','observer_id','provisioned_by']},'provisioning_digest':HASH,
        'public_key':{'type':'string','pattern':'^[A-Za-z0-9_-]{43}$','minLength':43,'maxLength':43},'resource_id':ID,
        'kernel_environment_digest':HASH,'method':method,'valid_from':timestamp,'valid_until':timestamp},
        description='Pre-provisioned public source, at most 366 days. Observer and provisioner distinct; both current independent OPERATOR users. Key cannot equal platform/device keys. Incoming statements cannot choose a trust root.')
    code=enum('ORIGINAL_REQUESTS_JOINED','FUTURE_STARTS_REVOKED','ORIGINAL_WORKSPACE_CLEARED','ORIGINAL_CONTENT_KEYS_HANDLED')
    outcome=enum('CONFIRMED_CLEAR','UNRESOLVED')
    s['RentalInspectionCheck']=obj({'check_code':code,'outcome':outcome,'witness_sha256':arr(HASH,8,1)},
        description='Exactly two ordered checks per evidence type; witness hashes strictly sorted, unique and closed over archived witness bytes.')
    s['RentalInspectionArtifact']=obj({'profile_id':{'const':'P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1'},'method':method,
        'scope':ref('RentalInspectionScope'),'observer_id':ID,'observed_at':timestamp,'checks':arr(ref('RentalInspectionCheck'),2,2)})
    s['RentalInspectionWitness']=obj({'profile_id':{'const':'P11_RENTAL_MANUAL_CHECK_WITNESS_1'},'scope':ref('RentalInspectionScope'),
        'observer_id':ID,'observed_at':timestamp,'check_code':code,'outcome':outcome,'physical_record_ref':ID},
        description='Content-free original manual physical-record reference; never customer content, private keys, paths, shell commands or URLs. Not an automatic GPU probe.')
    s['RentalInspectionStatement']=obj({'profile_id':{'const':'P11_RENTAL_CLEANUP_INSPECTION_ED25519_1'},
        **{k:ID for k in ['inspection_id','source_id','key_id']},'source_digest':HASH,'observer_id':ID,
        'evidence_type':enum('RENTAL_WORK_STOPPED','RENTAL_RESIDUALS_CLEARED'),'method':method,'scope':ref('RentalInspectionScope'),
        'observed_at':timestamp,'valid_until':timestamp,'artifact_sha256':HASH,
        'signature':{'type':'string','pattern':'^[A-Za-z0-9_-]{86}$','minLength':86,'maxLength':86}},
        description='Fixed ASCII/LF original complete scope, source and artifact signature. Record lifetime at most one hour. Authenticates a declared human observation; never hardware attestation.')
    s['RentalInspectionBundle']=obj({'statement':ref('RentalInspectionStatement'),
        'artifact_utf8':{'type':'string','minLength':1,'maxLength':8192},
        'witnesses_utf8':arr({'type':'string','minLength':1,'maxLength':4096},8,2)},
        description='At most 32768 serialized bytes. Artifact and witness strings are exact canonical Go JSON bytes; witnesses sorted by SHA256, every referenced witness present exactly once. Server re-verifies independent source Ed25519 signature.')
    fields={'profile_id':{'const':'P11_RENTAL_CLEANUP_INSPECTION_VIEW_1'},**{k:ID for k in ['inspection_id','session_id','report_id','evidence_id']},
        'version':{'type':'integer','minimum':1,'maximum':3},'state':enum('PENDING','APPROVED','REJECTED','REVOKED'),'bundle_digest':HASH,
        'statement':ref('RentalInspectionStatement'),'artifact':ref('RentalInspectionArtifact'),'witnesses':arr(ref('RentalInspectionWitness'),8,2),
        'source':ref('RentalInspectionSource'),'source_current':BOOL,'submitted_by':ID,'reviewed_by':ID,'updated_at':timestamp,
        'physical_released':{'const':False},'budget_released':{'const':False}}
    s['RentalInspectionView']=obj(fields,[k for k in fields if k!='reviewed_by'],
        description='Safe immutable original record/current decision plus current source validity. Submission=PENDING/version1; review=APPROVED or REJECTED/version2; revocation=REVOKED/version3. Approval requires a different current OPERATOR from observer/provisioner/buyer/seller and explicit witness review. Does not itself release resources or funds.')
    s['RentalInspectionPage']=obj({'items':arr(ref('RentalInspectionView'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}},
        description='Also bounded to 131072 total record bytes; continue exact next_cursor, empty page never claims absence beyond scope.')
    s['RentalInspectionSourceView']=obj({'source':ref('RentalInspectionSource'),'source_digest':HASH,'current':BOOL})
    s['RentalInspectionSourcePage']=obj({'session_id':ID,'items':arr(ref('RentalInspectionSourceView'),64)})
    s['RentalInspectionReviewWrite']=obj({'expected_version':{'type':'integer','minimum':1,'maximum':2},'bundle_digest':HASH,
        'decision':enum('APPROVED','REJECTED','REVOKED'),
        'reason_code':enum('INDEPENDENT_PHYSICAL_CHECK_CONFIRMED','INSUFFICIENT_WITNESSES','SCOPE_MISMATCH','SOURCE_UNAVAILABLE','EVIDENCE_WITHDRAWN','WITNESS_INTEGRITY_UNRESOLVED'),
        'witnesses_reviewed':BOOL},description='Explicit original version/digest decision, no caller amount or mutable scope. Review and revoke endpoints constrain their own allowed decision/reason/boolean combinations.')
    s['RentalInspectionSourceRevokeWrite']=obj({'reason_code':enum('SOURCE_KEY_COMPROMISED','INSPECTION_SOURCE_WITHDRAWN')})
    s['RentalInspectionSourceRevocation']=obj({'revocation_id':ID,'source_digest':HASH,'revoked':{'const':True},'created_at':timestamp},
        description='Irreversible original source revocation; excludes source observer/provisioner, resource seller and buyers associated with that source. Retired configured sources remain revocable from authenticated archives. No clearing of history.')
    rows=[('/rental-sessions/{session_id}/cleanup/inspections','post','submitRentalCleanupInspection','RentalInspectionBundle','RentalInspectionView','rental:cleanup:inspect'),
        ('/admin/rental-cleanup-inspections/{inspection_id}','get','getRentalCleanupInspection',None,'RentalInspectionView','rental:cleanup:review'),
        ('/rental-sessions/{session_id}/cleanup/inspections','get','listRentalCleanupInspections',None,'RentalInspectionPage','rental:cleanup:review'),
        ('/admin/rental-cleanup-inspections/{inspection_id}/review','post','reviewRentalCleanupInspection','RentalInspectionReviewWrite','RentalInspectionView','rental:cleanup:review'),
        ('/admin/rental-cleanup-inspections/{inspection_id}/revoke','post','revokeRentalCleanupInspection','RentalInspectionReviewWrite','RentalInspectionView','rental:cleanup:review'),
        ('/rental-sessions/{session_id}/cleanup/inspection-sources','get','listRentalCleanupInspectionSources',None,'RentalInspectionSourcePage','rental:cleanup:review'),
        ('/admin/rental-cleanup-inspection-sources/{source_digest}/revoke','post','revokeRentalCleanupInspectionSource','RentalInspectionSourceRevokeWrite','RentalInspectionSourceRevocation','rental:cleanup:review')]
    for path,method_name,operation,request,response,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':HASH if key=='source_digest' else ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation=='listRentalCleanupInspections':params.append({'in':'query','name':'cursor','required':False,'schema':ID})
        if method_name=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'tags':['Rental'],'summary':operation,'security':[{'BearerAuth':[]},{'BrowserCookie':[]}],
            'parameters':params,'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'description':'Independent original MANUAL physical inspection record, not hardware remote attestation. Current roles and exact original signed bundle are checked. Immutable evidence/actions/outbox commit together. No inference, paid hours, new charge, refund or budget release.',
            'responses':{'200':{'description':'Original inspection metadata, separate from physical/financial authority.','content':{'application/json':{'schema':ref(response)}}},
                **{str(c):{'$ref':'#/components/responses/'+str(c)} for c in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and session-bound CSRF on writes'
        if method_name=='get':item['x-scope-alternatives']=['rental:cleanup:inspect or rental:cleanup:review; current independent OPERATOR only']
        paths.setdefault(path,{})[method_name]=item
    api['paths']['/rental-sessions/{session_id}/cleanup/confirm']['post']['description']+=' Requires two current original signed manual inspection archives, complete witnesses and a different independent reviewer; legacy direct APPROVED rows have no release authority.'
    return api


def extend_rental_readiness_contracts(api: dict) -> dict:
    """RRP original bounded preparation connection observations, no metering."""
    s,paths=api['components']['schemas'],api['paths']
    timestamp={'type':'string','format':'date-time','pattern':r'^(?:20[0-9]{2}|2100)-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{0,5}[1-9])?Z$','description':'Canonical UTC, microseconds or coarser, no trailing fractional zero.'}
    signature={'type':'string','minLength':86,'maxLength':86,'pattern':'^[A-Za-z0-9_-]{86}$'}
    public={'type':'string','minLength':43,'maxLength':43,'pattern':'^[A-Za-z0-9_-]{43}$'}
    generation={'type':'string','maxLength':19,'pattern':'^[1-9][0-9]{0,18}$','description':'Positive canonical BIGINT, at most 9223372036854775807.'}
    s['RentalReadinessScope']=obj({'original':ref('RentalCleanupScope'),'connection_ref':ID,'actor_id':ID},description='Exact original rental tuple and original buyer or seller being checked. No work authority.')
    s['RentalReadinessSource']=obj({'profile_id':{'const':'P11_RENTAL_READINESS_SOURCE_1'},**{k:ID for k in ['source_id','key_id','observer_id','provisioned_by']},'provisioning_digest':HASH,'public_key':public,'device_public_key':public,'resource_id':ID,'physical_digest':HASH,'kernel_environment_digest':HASH,'endpoint_certificate_sha256':HASH,'valid_from':timestamp,'valid_until':timestamp},description='Independently configured public source bound to original resource/environment/physical digest/device public key/TLS certificate. Observer/provisioner distinct current independent OPERATOR users. At most 64 sources; incoming records cannot choose the trust root. This does not prove a buyer-local network route or hardware execution.')
    s['RentalReadinessChallengeWrite']=obj({'expected_version':{'type':'integer','minimum':2,'maximum':2147483645},'actor_id':ID,'source_digest':HASH})
    s['RentalReadinessChallenge']=obj({'profile_id':{'const':'P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1'},'challenge_id':ID,'scope':ref('RentalReadinessScope'),'session_version':{'type':'integer','minimum':2,'maximum':2147483645},'session_state':enum('PREPARING','READY_WAIT_BUYER'),'source_digest':HASH,'endpoint_certificate_sha256':HASH,'issued_at':timestamp,'expires_at':timestamp,'issuer_key_id':ID,'signature':signature},description='Fixed ASCII/LF signature, at most 30 seconds and never beyond original preparation deadline or source expiry. Original key replay returns identical signed bytes without extending time. A challenge is not a Bearer, model request or paid interval.')
    s['RentalPreparedReply']=obj({'profile_id':{'const':'P11_RENTAL_PREPARED_REPLY_ED25519_1'},'challenge_id':ID,'challenge_sha256':HASH,'scope':ref('RentalReadinessScope'),'local_generation':generation,'physical_digest':HASH,'local_approval_digest':HASH,'engine_kind':enum('LLAMA_CPP_NATIVE','LM_STUDIO','COMFYUI','LMA_LOCAL'),'engine_release':{'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9._+-]+$'},'model_digest':HASH,'recipe_digest':HASH,'prepared_until':timestamp,'observed_at':timestamp,'signature':signature},description='Original device signature over current successfully handshaken native preparation, original local owner/generation/approval and physical/runtime identity. prepared_until is the earlier of actual local guard and approved preparation cutoff, at most two minutes after observation. Current producer supports native llama.cpp and Comfy; enum is protocol vocabulary, not qualification of every engine.')
    s['RentalPreparationObservation']=obj({'profile_id':{'const':'P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1'},'observation_id':ID,'source_digest':HASH,'observer_id':ID,'challenge_sha256':HASH,'reply_sha256':HASH,'endpoint_certificate_sha256':HASH,'probe_started_at':timestamp,'probe_completed_at':timestamp,'signature':signature},description='Independent observer signature over one actual fixed-TLS metadata request, maximum five seconds. No proxy, redirect, retry, cookie, task content, task credential or network fallback. Not hardware attestation or availability accounting.')
    s['RentalReadinessBundle']=obj({'challenge':ref('RentalReadinessChallenge'),'reply':ref('RentalPreparedReply'),'observation':ref('RentalPreparationObservation')},description='At most 24576 serialized bytes. Exact canonical Go JSON source/challenge/reply/bundle digests, complete fixed ASCII/LF signature closure. Platform re-verifies all three signatures and its immutable original challenge archive.')
    fields={'profile_id':{'const':'P11_RENTAL_READINESS_OBSERVATION_VIEW_1'},**{k:ID for k in ['observation_id','session_id','actor_id']},'evidence_type':enum('RENTAL_DEVICE_READY','RENTAL_BUYER_READY'),'version':{'type':'integer','minimum':1,'maximum':3},'state':enum('PENDING','APPROVED','REJECTED','REVOKED'),'bundle_digest':HASH,'bundle':ref('RentalReadinessBundle'),'source':ref('RentalReadinessSource'),'connection_evidence_ref':ID,'readiness_evidence_ref':ID,'source_current':BOOL,'valid_until':timestamp,'submitted_by':ID,'reviewed_by':ID,'updated_at':timestamp,'rental_started':{'const':False},'budget_released':{'const':False}}
    s['RentalReadinessView']=obj(fields,[k for k in fields if k!='reviewed_by'],description='Original immutable observation plus paired evidence and current independent decision. PENDING version1, APPROVED/REJECTED version2, REVOKED version3. Current source validity remains separate from historical approval. Neither archive nor review starts rental time. Same source/actor/report metadata cannot mix evidence pairs.')
    s['RentalReadinessPage']=obj({'items':arr(ref('RentalReadinessView'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}},description='Also bounded to 131072 record bytes; continue the exact returned cursor. At most 32 observations and 64 challenges per original session.')
    s['RentalReadinessSourceView']=obj({'source':ref('RentalReadinessSource'),'source_digest':HASH,'current':BOOL})
    s['RentalReadinessSourcePage']=obj({'session_id':ID,'items':arr(ref('RentalReadinessSourceView'),64)})
    s['RentalReadinessReviewWrite']=obj({'expected_version':{'type':'integer','minimum':1,'maximum':2},'bundle_digest':HASH,'decision':enum('APPROVED','REJECTED','REVOKED'),'reason_code':enum('ORIGINAL_PREPARATION_PROBE_REVIEWED','INSUFFICIENT_PROBE','ORIGINAL_SCOPE_MISMATCH','SOURCE_UNAVAILABLE','PROBE_WITHDRAWN','SOURCE_INTEGRITY_UNRESOLVED'),'probe_reviewed':BOOL},description='Separate original review/revoke commands constrain exact decision/reason/boolean combinations. Reviewer differs from buyer/seller/observer/provisioner. Submission and review cannot share a transaction; evidence pair, immutable action and event commit together.')
    s['RentalReadinessSourceRevokeWrite']=obj({'reason_code':enum('SOURCE_KEY_COMPROMISED','READINESS_SOURCE_WITHDRAWN')})
    s['RentalReadinessSourceRevocation']=obj({'revocation_id':ID,'source_digest':HASH,'revoked':{'const':True},'created_at':timestamp},description='Irreversible original source revocation; source SHARE/UPDATE lock and fresh post-wait snapshot prevent stale approval or start. Retired archived sources remain explicitly revocable. Interested actors cannot revoke.')
    rows=[('/rental-sessions/{session_id}/readiness/challenges','post','createRentalReadinessChallenge','RentalReadinessChallengeWrite','RentalReadinessChallenge','rental:readiness:observe'),
     ('/rental-sessions/{session_id}/readiness/observations','post','submitRentalReadinessObservation','RentalReadinessBundle','RentalReadinessView','rental:readiness:observe'),
     ('/rental-sessions/{session_id}/readiness/observations/{observation_id}','get','getRentalReadinessObservation',None,'RentalReadinessView','rental:read'),
     ('/rental-sessions/{session_id}/readiness/observations','get','listRentalReadinessObservations',None,'RentalReadinessPage','rental:read'),
     ('/admin/rental-readiness-observations/{observation_id}/review','post','reviewRentalReadinessObservation','RentalReadinessReviewWrite','RentalReadinessView','rental:readiness:review'),
     ('/admin/rental-readiness-observations/{observation_id}/revoke','post','revokeRentalReadinessObservation','RentalReadinessReviewWrite','RentalReadinessView','rental:readiness:review'),
     ('/rental-sessions/{session_id}/readiness/sources','get','listRentalReadinessSources',None,'RentalReadinessSourcePage','rental:read'),
     ('/admin/rental-readiness-sources/{source_digest}/revoke','post','revokeRentalReadinessSource','RentalReadinessSourceRevokeWrite','RentalReadinessSourceRevocation','rental:readiness:review')]
    for path,method,operation,request,response,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':HASH if key=='source_digest' else ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation=='listRentalReadinessObservations':params.append({'in':'query','name':'cursor','required':False,'schema':ID})
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'summary':operation,'tags':['Rental'],'parameters':params,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','description':'Original bounded preparation observations. Current identities/roles, exact original tuple, platform/device/observer signatures and current independently configured sources are rechecked. No automatic inference, paid availability, charge, refund, cleanup or budget release.','responses':{'200':{'description':'Original safe preparation metadata, separate from current invocation and financial authority.','content':{'application/json':{'schema':ref(response)}}},**{str(c):{'$ref':'#/components/responses/'+str(c)} for c in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and current session-bound CSRF'
        if method=='get':item['x-scope-alternatives']=['original buyer/seller rental:read; original signed device device:rental; independent OPERATOR rental:readiness:observe or rental:readiness:review']
        paths.setdefault(path,{})[method]=item
    for path in ['/rental-sessions/{session_id}/device-ready','/rental-sessions/{session_id}/ready']:
        paths[path]['post']['description']+=' Requires the original approved three-signature observation/evidence pair, current source/roles and preparation cutoff. Legacy directly approved evidence cannot start a new rental. Buyer confirmation rechecks both parties; observing or reviewing a probe is not itself paid time.'
    return api


def extend_rental_availability_contracts(api: dict) -> dict:
    """RAC authenticated sampled DEVICE candidates, not accepted/billable hours."""
    s,paths=api['components']['schemas'],api['paths']
    timestamp={'type':'string','format':'date-time','pattern':r'^(?:20[0-9]{2}|2100)-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{0,5}[1-9])?Z$','description':'Canonical UTC, at most microseconds and no trailing fractional zero.'}
    positive={'type':'string','pattern':'^[1-9][0-9]{0,18}$','maxLength':19,'description':'Canonical positive signed BIGINT, at most 9223372036854775807.'}
    zero={'type':'string','pattern':'^(0|[1-9][0-9]{0,18})$','maxLength':19,'description':'Canonical nonnegative signed BIGINT, at most 9223372036854775807.'}
    sequence={'type':'string','pattern':'^[1-9][0-9]{0,4}$','maxLength':5,'description':'Original session-wide contiguous candidate sequence 1..65536; unknown gaps cannot be filled.'}
    s['RentalSampledIntervalCandidate']=obj({'signature_profile_id':{'const':'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1'},'sampling_profile_id':{'const':'P11_RENTAL_SAMPLED_200MS_CANDIDATE_1'},'interval_id':ID,'scope':ref('RentalCleanupScope'),'local_generation':positive,'physical_digest':HASH,'local_approval_digest':HASH,'capture_id':ID,'sequence':sequence,'previous_report_sha256':HASH,'starts_at':timestamp,'ends_at':timestamp,'local_monotonic_begin_us':zero,'local_monotonic_end_us':zero,'sample_count':{'type':'integer','minimum':2,'maximum':128},'maximum_sample_gap_us':{'type':'integer','minimum':1,'maximum':1000000},'original_control':ref('RentalControlReceipt'),'signature':{'type':'string','pattern':'^[A-Za-z0-9_-]{86}$','minLength':86,'maxLength':86}},description='At most 8192 original canonical Go JSON bytes; device signs a fixed ASCII/LF transcript including the original platform control hash, complete original scope, local owner/generation/physical/approval/capture, sequence/hash chain and sampled wall/monotonic endpoints. Every span is 1ms..10s, sampled gaps <=1s, observed cadence 200ms and wall/monotonic drift <=2500us. Cut at last valid sample on control change, failure or stop; never fill unknown gaps. The platform control must be the exact archived signed original ALLOW and its immutable original grant issue snapshot. Candidate binds the original independently observed prepared process. Signature authenticates a DEVICE CLAIM, never continuous GPU availability, independent usage, accepted/billable hours, task success, cleanup, budget release or funds.')
    s['RentalIntervalCandidateReceipt']=obj({'profile_id':{'const':'P11_RENTAL_INTERVAL_CANDIDATE_RECEIPT_1'},'interval_id':ID,'session_id':ID,'sequence':sequence,'report_sha256':HASH,'state':{'const':'CLAIMED'},'received_at':timestamp,'billable_confirmed':{'const':False},'budget_released':{'const':False}},description='Immutable original receipt only. Exact original key/body recovery returns this receipt, not a new observation, renewed authority, accepted duration, fee or budget release. Later stop/revocation checks new admission separately from historical receipt reads.')
    s['RentalIntervalCandidateView']=obj({'report':ref('RentalSampledIntervalCandidate'),'receipt':ref('RentalIntervalCandidateReceipt')})
    s['RentalIntervalCandidatePage']=obj({'items':arr(ref('RentalIntervalCandidateView'),20),'next_sequence':{'anyOf':[sequence,{'type':'null'}]}},description='Maximum 20 rows and 131072 serialized row bytes; use exact original numeric after_sequence cursor. Maximum 65536 candidate records and 64 capture IDs per original rental. Source-only metadata, not a bill or accepted meter statement.')
    rows=[('/rental-sessions/{session_id}/availability','post','recordRentalAvailability','RentalSampledIntervalCandidate','RentalIntervalCandidateReceipt','device:rental'),('/rental-sessions/{session_id}/availability/{interval_id}','get','getRentalAvailabilityCandidate',None,'RentalIntervalCandidateView','rental:read'),('/rental-sessions/{session_id}/availability','get','listRentalAvailabilityCandidates',None,'RentalIntervalCandidatePage','rental:read')]
    for path,method,operation,request,response,scope in rows:
        params=[{'in':'path','name':key,'required':True,'schema':ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if operation=='listRentalAvailabilityCandidates':params.append({'in':'query','name':'after_sequence','required':False,'schema':sequence})
        if method=='post':params.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'summary':operation,'tags':['Rental'],'parameters':params,'security':[{'BearerAuth':[]}] if method=='post' else [{'BrowserCookie':[]},{'BearerAuth':[]}],'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','description':'Original signed sampled DEVICE candidates. Current actor/device roles and original C2C tuple, immutable prepared-device identity/platform ALLOW/grant snapshot and candidate sequence/hash chain are resolved from the same original store. New admission observes actual server time, stop and revoke cutoffs; exact original-key receipt recovery and retained history are distinct. CLAIMED never means accepted/billable hours, task success, money, physical or budget release. No Bearer or content stored in reports.','responses':{'200':{'description':'Original candidate metadata only; no accepted time, charge, budget or physical release.','content':{'application/json':{'schema':ref(response)}}},**{str(c):{'$ref':'#/components/responses/'+str(c)} for c in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-native-auth']='Current original ED25519 device proof; original signed body/key and fresh per-request proof nonce. No browser or API key writes.'
        else:item['x-scope-alternatives']=['original buyer/seller rental:read; original signed device device:rental; independent OPERATOR rental:availability:read']
        paths.setdefault(path,{})[method]=item
    return api

def extend_rental_interval_meter_contracts(api: dict) -> dict:
    """RIV independently qualified records; no accepted bill, funds or reuse."""
    s, paths = api['components']['schemas'], api['paths']
    stamp = {'type':'string','format':'date-time','pattern':r'^(?:20[0-9]{2}|2100)-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{0,5}[1-9])?Z$'}
    public = {'type':'string','pattern':'^[A-Za-z0-9_-]{43}$'}
    signature = {'type':'string','pattern':'^[A-Za-z0-9_-]{86}$'}
    seq = {'type':'string','pattern':'^(0|[1-9][0-9]{0,4})$','description':'Canonical original candidate sequence 0..65536; zero is a page bound only.'}
    duration = {'type':'integer','minimum':0,'maximum':10000000000}
    s['RentalIntervalMeterSource'] = obj({'profile_id':{'const':'P11_RENTAL_INTERVAL_METER_SOURCE_1'},
        **{k:ID for k in ['source_id','key_id','authority_id','reviewer_id','approval_evidence_ref','resource_id']},
        'approval_evidence_sha256':HASH,'public_key':public,'device_public_key':public,'physical_digest':HASH,'kernel_environment_digest':HASH,
        'measurement_profile_id':{'const':'INDEPENDENT_INTERVAL_RECORD_1'},'valid_from':stamp,'valid_until':stamp},
        description='Explicitly installed public configuration, maximum 16 per host and 64 historical applications per resource. Exact approval scope hash excludes only its own evidence reference/digest; distinct device/platform/observer/meter keys and independent METER_AUTHORITY/METER_REVIEWER. Source application is PENDING, qualification requires a separately committed independent review BEFORE the original interval starts. No automatic measurement, hardware attestation or billing authority.')
    segment = {'starts_at':stamp,'ends_at':stamp,'state':enum('AVAILABLE','FAULT','UNKNOWN')}
    s['RentalIndependentIntervalSegment'] = obj(segment,description='Complete contiguous nonoverlapping partition of one original 1ms..10s candidate, 1..5 alternating states. Unknown gaps outside a candidate remain unknown; no gap fill or per-page rounding.')
    s['RentalIndependentMeasurementSegment'] = obj({**segment,'owner_outcome':enum('ORIGINAL_OWNER_VERIFIED','OWNER_MISMATCH','UNRESOLVED'),
        'owner_record_ref':ID,'owner_record_sha256':HASH,'endpoint_outcome':enum('BOUNDED_ENDPOINT_AVAILABLE','ENDPOINT_UNAVAILABLE','UNRESOLVED'),
        'endpoint_record_ref':ID,'endpoint_record_sha256':HASH},description='Distinct original independent owner and endpoint record references/hashes for EVERY segment; qualified authority explicitly attests externally obtained original records. Signature authenticates a record, not physical truth. Any mismatch/unavailable is FAULT; unresolved is UNKNOWN; only both verified outcomes are AVAILABLE.')
    s['RentalIndependentIntervalStatement'] = obj({'profile_id':{'const':'P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1'},'verification_id':ID,
        'source_sha256':HASH,'scope':ref('RentalCleanupScope'),'interval_id':ID,'report_sha256':HASH,'independent_record_ref':ID,
        'independent_record_sha256':HASH,'recorded_at':stamp,'segments':arr(ref('RentalIndependentIntervalSegment'),5),'signature':signature},
        description='Fixed ASCII/LF Ed25519 original transcript with terminal LF; original device/platform candidate signatures and full C2C scope, physical/local generation/control/capture remain immutable. Canonical record hashes use Go field-order JSON; arbitrary input layout never changes signed identity. Recorded/submitted/reviewed within 24h of the original end and bounded source validity.')
    s['RentalIndependentIntervalRecord'] = obj({'profile_id':{'const':'P11_RENTAL_INDEPENDENT_INTERVAL_RECORD_1'},'independent_record_ref':ID,
        'authority_id':ID,'interval_id':ID,'report_sha256':HASH,'recorded_at':stamp,'segments':arr(ref('RentalIndependentMeasurementSegment'),5)})
    s['RentalIndependentIntervalBundle'] = obj({'statement':ref('RentalIndependentIntervalStatement'),'independent_record':ref('RentalIndependentIntervalRecord')},
        description='At most 24576 canonical original bytes, independent record <=12288. Owner/endpoint original records must be acquired independently, not synthesized from device self-reports. Offline p11-node sign-rental-interval requires explicit confirmation, public source/platform pins and original meter key, CREATE_NEW output; no network or automatic source approval.')
    view = {'profile_id':{'const':'P11_RENTAL_INTERVAL_VERIFICATION_VIEW_1'},'verification_id':ID,'session_id':ID,'interval_id':ID,
        'version':{'type':'integer','minimum':1,'maximum':3},'state':enum('PENDING','APPROVED','REJECTED','REVOKED'),'bundle_sha256':HASH,
        'bundle':ref('RentalIndependentIntervalBundle'),'candidate':ref('RentalSampledIntervalCandidate'),'source':ref('RentalIntervalMeterSource'),
        'source_current':BOOL,'submitted_by':ID,'reviewed_by':ID,'updated_at':stamp,'buyer_accepted':{'const':False},'budget_released':{'const':False}}
    s['RentalIndependentIntervalView'] = obj(view,[k for k in view if k!='reviewed_by'],description='Immutable PENDING v1; independently configured reviewer APPROVED/REJECTED v2; independent withdrawal REVOKED v3. Current source, roles, device identity and frozen original cutoff are checked separately. Old signatures/records remain readable after withdrawal; no duration/bill/charge/physical release side effect. Original request key/body recovers immutable receipt, then refresh current state.')
    s['RentalIndependentIntervalPage'] = obj({'items':arr(ref('RentalIndependentIntervalView'),20),'next_cursor':{'anyOf':[ID,{'type':'null'}]}},description='At most 20 rows / 131072 serialized row bytes. Cursor is last actual row; maximum four explicitly appended verification attempts for one original candidate after previously committed rejection/revocation.')
    s['RentalIntervalSourceApply'] = obj({'source_sha256':HASH,'qualification_record_ref':ID,'qualification_record_sha256':HASH,'independent_method_confirmed':{'const':True}})
    s['RentalIntervalSourceReview'] = obj({'expected_version':{'const':1},'source_sha256':HASH,'decision':enum('APPROVED','REJECTED'),
        'reason_code':enum('INDEPENDENT_METHOD_QUALIFIED','INSUFFICIENT_QUALIFICATION','SOURCE_SCOPE_MISMATCH'),'qualification_reviewed':BOOL})
    application = {'profile_id':{'const':'P11_RENTAL_INTERVAL_SOURCE_APPLICATION_1'},'application_session_id':ID,'source':ref('RentalIntervalMeterSource'),
        'source_sha256':HASH,'qualification_record_ref':ID,'qualification_record_sha256':HASH,'version':{'type':'integer','minimum':1,'maximum':2},
        'state':enum('PENDING','APPROVED','REJECTED'),'submitted_by':ID,'reviewed_by':ID,'updated_at':stamp,'source_current':BOOL}
    s['RentalIntervalSourceApplication'] = obj(application,[k for k in application if k!='reviewed_by'],description='Original source application, qualification evidence, immutable request and safe event are atomic. Approval requires different current original reviewer in a later transaction. Original source public config is required independently; request cannot install a key or self-approve.')
    item = obj({'source':ref('RentalIntervalMeterSource'),'source_sha256':HASH,'application':ref('RentalIntervalSourceApplication'),'current':BOOL},['source','source_sha256','current'])
    s['RentalIntervalSourcePage'] = obj({'session_id':ID,'items':arr(item,80)},description='At most 64 original resource archives plus 16 current configured sources, bounded 1MiB JSON. Missing configuration, expiry or revocation never falls back to another source/key.')
    s['RentalIntervalSourceRevoke'] = obj({'reason_code':enum('SOURCE_KEY_COMPROMISED','MEASUREMENT_QUALIFICATION_WITHDRAWN')})
    s['RentalIntervalSourceRevocation'] = obj({'revocation_id':ID,'source_sha256':HASH,'revoked':{'const':True},'created_at':stamp},description='Independent current METER_REVIEWER withdrawal, append-only original key recovery. Historical signatures and review retained; no retroactive destruction or resource/funds release.')
    s['RentalIndependentIntervalReview'] = obj({'expected_version':{'type':'integer','minimum':1,'maximum':2},'bundle_sha256':HASH,
        'decision':enum('APPROVED','REJECTED','REVOKED'),'reason_code':enum('INDEPENDENT_INTERVAL_RECORDS_REVIEWED','INSUFFICIENT_INDEPENDENT_RECORDS','ORIGINAL_SCOPE_MISMATCH','SOURCE_UNAVAILABLE','INDEPENDENT_RECORD_WITHDRAWN','MEASUREMENT_INTEGRITY_UNRESOLVED'),'records_reviewed':BOOL})
    verified = {'sequence':seq,'interval_id':ID,'starts_at':stamp,'ends_at':stamp,'verification_state':enum('UNVERIFIED','PENDING','APPROVED','REJECTED','REVOKED','APPROVED_NOT_CURRENT'),
        'verification':ref('RentalIndependentIntervalView'),'available_ns':duration,'fault_ns':duration,'unknown_ns':duration}
    s['RentalCurrentVerifiedInterval'] = obj(verified,[k for k in verified if k!='verification'],description='Exact nanosecond partition of one candidate only. Latest approved/current original verification contributes measured segments; every other case remains unknown. Unreported gaps are not filled.')
    s['RentalCurrentVerifiedIntervalPage'] = obj({'profile_id':{'const':'P11_RENTAL_CURRENT_VERIFIED_INTERVAL_PAGE_1'},'session_id':ID,
        'resource_lock_generation':COUNTER,'through_sequence':seq,'next_sequence':{'anyOf':[seq,{'type':'null'}]},'items':arr(ref('RentalCurrentVerifiedInterval'),20),
        **{k:{'type':'integer','minimum':0,'maximum':200000000000} for k in ['page_available_ns','page_fault_ns','page_unknown_ns']},
        'observed_at':stamp,'page_only':{'const':True},'buyer_accepted':{'const':False},'budget_released':{'const':False}},
        description='At most 20 rows / 131072 row bytes, one final database snapshot/time rechecks all included current authorities after lock waits. Page totals are exact nanoseconds, not a complete session statement or bill. Do NOT sum separately floored milliseconds across pages. through_sequence bounds original reports only and is not a frozen review snapshot; refresh rather than accept stale pages.')
    rows = [
        ('/rental-sessions/{session_id}/interval-meter-sources/applications','post','applyRentalIntervalMeterSource','RentalIntervalSourceApply','RentalIntervalSourceApplication','rental:meter:submit'),
        ('/rental-sessions/{session_id}/interval-meter-sources/{source_digest}','get','getRentalIntervalMeterSourceApplication',None,'RentalIntervalSourceApplication','rental:meter:read'),
        ('/rental-sessions/{session_id}/interval-meter-sources','get','listRentalIntervalMeterSources',None,'RentalIntervalSourcePage','rental:meter:read'),
        ('/admin/rental-interval-meter-sources/{source_digest}/review','post','reviewRentalIntervalMeterSource','RentalIntervalSourceReview','RentalIntervalSourceApplication','rental:meter:review'),
        ('/admin/rental-interval-meter-sources/{source_digest}/revoke','post','revokeRentalIntervalMeterSource','RentalIntervalSourceRevoke','RentalIntervalSourceRevocation','rental:meter:review'),
        ('/rental-sessions/{session_id}/interval-verifications','post','submitRentalIntervalVerification','RentalIndependentIntervalBundle','RentalIndependentIntervalView','rental:meter:submit'),
        ('/rental-sessions/{session_id}/interval-verifications/{verification_id}','get','getRentalIntervalVerification',None,'RentalIndependentIntervalView','rental:meter:read'),
        ('/rental-sessions/{session_id}/interval-verifications','get','listRentalIntervalVerifications',None,'RentalIndependentIntervalPage','rental:meter:read'),
        ('/admin/rental-interval-verifications/{verification_id}/review','post','reviewRentalIntervalVerification','RentalIndependentIntervalReview','RentalIndependentIntervalView','rental:meter:review'),
        ('/admin/rental-interval-verifications/{verification_id}/revoke','post','revokeRentalIntervalVerification','RentalIndependentIntervalReview','RentalIndependentIntervalView','rental:meter:review'),
        ('/rental-sessions/{session_id}/verified-availability','get','getRentalVerifiedAvailability',None,'RentalCurrentVerifiedIntervalPage','rental:meter:read')]
    for path,method,operation,request,response,scope in rows:
        parameters=[{'in':'path','name':key,'required':True,'schema':HASH if key=='source_digest' else ID} for key in __import__('re').findall(r'\{([^}]+)\}',path)]
        if method=='post':parameters.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        if operation=='listRentalIntervalVerifications':parameters.append({'in':'query','name':'cursor','required':False,'schema':ID})
        if operation=='getRentalVerifiedAvailability':parameters += [{'in':'query','name':key,'required':False,'schema':seq} for key in ['after_sequence','through_sequence']]
        item={'operationId':operation,'summary':operation,'tags':['Rental'],'parameters':parameters,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],
            'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'description':'Current original independent meter roles and original C2C session/resource/environment/device binding required. Explicit source application/qualification, signed interval/independent record archive and distinct review/revocation commit with safe events. All authority and time facts rechecked after waits. Device candidates stay CLAIMED; no accepted bill, fee, budget, funds or physical release.',
            'responses':{'200':{'description':'Original qualification/verification metadata only','content':{'application/json':{'schema':ref(response)}}},**{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and session-bound X-CSRF-Token for Cookie writes'
        else:item['x-scope-alternatives']=['original buyer/seller rental:read','original signed device device:rental','independent current METER_AUTHORITY/METER_REVIEWER or OPERATOR rental:availability:read']
        paths.setdefault(path,{})[method]=item
    return api


def extend_rental_complete_meter_contracts(api: dict) -> dict:
    """RCM complete original session history and separate explicit buyer billing."""
    s, paths = api['components']['schemas'], api['paths']
    stamp={'type':'string','format':'date-time','pattern':r'^(?:20[0-9]{2}|2100)-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{0,5}[1-9])?Z$'}
    nanos={'type':'string','pattern':'^(0|[1-9][0-9]{0,16})$','description':'Exact nonnegative full-session nanoseconds <=31536000000000000; decimal string avoids JS precision loss.'}
    bounded_ns={'type':'integer','minimum':0,'maximum':10000000000}
    count={'type':'integer','minimum':0,'maximum':65536}
    summary={'profile_id':{'const':'P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1'},'scope':ref('RentalCleanupScope'),'session_version':VERSION,
        'started_at':stamp,'upper_bound':stamp,'hard_deadline_at':stamp,'observed_at':stamp,'terms_refs':arr(ID,128,1),'price':ref('NBPrice'),
        'confirmed_budget_fen':UINT,'paid_fen':UINT,'funding_snapshot_sha256':HASH,'candidate_count':count,'qualified_candidate_count':count,
        'last_report_sha256':HASH,**{k:nanos for k in ['available_ns','fault_ns','unknown_ns','unreported_ns']},
        'verified_billable_ms':UINT,'discarded_submillisecond_ns':{'type':'integer','minimum':0,'maximum':999999},'charge_fen':UINT,'refund_fen':UINT,
        'context_sha256':HASH,'last_item_sha256':HASH,'history_sha256':HASH,'state':enum('PROVISIONAL','AWAITING_INDEPENDENT_EVIDENCE','PENDING_BUYER'),
        'original_session_stopped':BOOL,'buyer_accepted':{'const':False},'budget_released':{'const':False}}
    optional={'started_at','hard_deadline_at','verified_billable_ms','discarded_submillisecond_ns','charge_fen','refund_fen'}
    s['RentalCompleteHistorySummary']=obj(summary,[k for k in summary if k not in optional],description='Entire original contiguous sequence/hash/capture chain, at most65536 candidates; <=32 joined original reports/bundles and <=32 ordered pending INSERTs in memory. Original platform/device/prepared signatures, grant issue session/expiry and exact source configuration/current independent qualifications are rechecked. Available/fault/unknown nanoseconds conserve the complete session window; unreported gaps remain UNKNOWN. Milliseconds floor ONCE over all AVAILABLE nanoseconds; original hourly rational amount ceilings ONCE and caps original reservation. Monetary fields absent when no qualified evidence; final refund absent unless stopped and complete known time. Never-started stopped session is independently explicit zero. Context anchor plus every item hash-chain and fixed ASCII/LF footer produce history_sha256; observed_at is excluded from original history identity. No acceptance, channel operation or physical release here.')
    billing={'profile_id':{'const':'P11_ACCEPTED_RENTAL_HISTORY_1'},'qualification_id':ID,'final_meter_id':ID,'journal_id':ID,
        'gross_fen':UINT,'commission_fen':UINT,'provisional_seller_fen':UINT,'refund_due_fen':UINT,
        'meaning':{'const':'ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE'}}
    s['RentalAcceptedBilling']=obj(billing,[k for k in billing if k!='journal_id'],description='One original buyer ACCEPT, final meter, FINAL_RENTAL_METER qualification, reserved-capacity consumption and balanced noncustodial mirror commit together. Zero releases financial capacity only and has no journal; positive gross equals seller+commission. Refund due is NOT successful refund, wallet or channel credit; original physical cleanup/owner stays separate.')
    decision={'decision_id':ID,'calculation_id':ID,'decision':enum('ACCEPT','REJECT'),
        'reason_code':enum('ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED','ORIGINAL_DURATION_DISPUTED','INDEPENDENT_EVIDENCE_DISPUTED'),
        'buyer_id':ID,'created_at':stamp,'billing':ref('RentalAcceptedBilling')}
    s['RentalMeterBuyerDecision']=obj(decision,[k for k in decision if k!='billing'],description='Original current BUYER only, later transaction than calculation, one immutable decision per calculation. Accept requires latest complete stopped current calculation, exact hashes and fresh recomputation, no unknown or unreported time, and no refund/dispute hold. Reject preserves full reservation. Same original key/body replays original historical receipt without new calculations/billing. HTTP200 or UI parse cannot prove channel funds.')
    view={'profile_id':{'const':'P11_RENTAL_METER_CALCULATION_1'},'calculation_id':ID,'session_id':ID,'revision':{'type':'integer','minimum':1,'maximum':128},
        'calculation_sha256':HASH,'summary':ref('RentalCompleteHistorySummary'),'original_history_current':BOOL,
        'buyer_decision':ref('RentalMeterBuyerDecision'),'created_at':stamp}
    s['MeterStatement']=obj(view,[k for k in view if k!='buyer_decision'],description='Existing INT getRentalMeterStatement now returns an explicit persisted full-session calculation. GET never calculates or accepts. Empty history returns404 until original explicit POST; max128 immutable revisions. Original safe receipt is replayable; currentness is separately refreshed. Source revocation/config removal, new reports/reviews/terms/version or financial hold invalidate original acceptance eligibility. Full historical bytes stay readable; accepted fact stays historical after later source revocation.')
    item={'profile_id':{'const':'P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1'},'session_id':ID,'sequence':COUNTER,'interval_id':ID,'report_sha256':HASH,
        'verification_id':ID,'verification_version':{'type':'integer','minimum':1,'maximum':3},'bundle_sha256':HASH,'source_sha256':HASH,
        'verification_state':enum('UNVERIFIED','PENDING','APPROVED','REJECTED','REVOKED','APPROVED_NOT_CURRENT'),'source_configured':BOOL,'eligible':BOOL,
        'starts_at':stamp,'ends_at':stamp,'segments':arr(ref('RentalIndependentIntervalSegment'),5),
        **{k:bounded_ns for k in ['within_window_ns','available_ns','fault_ns','unknown_ns']},'previous_item_sha256':HASH}
    s['RentalMeterCalculationItem']=obj(item,[k for k in item if k not in {'verification_id','verification_version','bundle_sha256','source_sha256'}],description='Immutable original candidate decision used in ONE complete calculation. Ordered original item hash chain, exact candidate report, latest original review and independent segments. Host source_configured is retained separately from DB eligibility; missing/revoked/expired source remains UNKNOWN. SQL independently recomputes clipped candidate/segment nanoseconds and conserved sums. No mutation or append to committed calculations.')
    s['RentalMeterCalculationItems']=obj({'calculation_id':ID,'items':arr(ref('RentalMeterCalculationItem'),32),'next_sequence':{'anyOf':[COUNTER,{'type':'null'}]}},description='<=32 original items <=8192 bytes each. Decimal after_sequence0..65536; no cursor beyond original count. Pages never alter total duration/rounding. Shared frontend uses BigInt full-session totals, atomic page validation, original context/tail and exact totals before buyer acceptance; only current page is retained.')
    s['RentalMeterCalculateWrite']=obj({'expected_session_version':VERSION},description='Explicit current original session version; POST with original idempotency key. Calculation source/config/funding/terms/history and item/event archives are one transaction. Result UNKNOWN recovers same key/body, never new calculation identity.')
    s['RentalMeterDecideWrite']=obj({'calculation_id':ID,'expected_revision':{'type':'integer','minimum':1,'maximum':128},'calculation_sha256':HASH,'history_sha256':HASH,
        'decision':enum('ACCEPT','REJECT'),'reason_code':enum('ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED','ORIGINAL_DURATION_DISPUTED','INDEPENDENT_EVIDENCE_DISPUTED'),
        'complete_history_reviewed':{'const':True}},description='No amount supplied by caller. Original hashes and whole history confirmation only. Current calculation is recomputed from independently qualified original evidence at ACCEPT. Amount/hash/source/version changes reject old statement; no implicit retry, automatic acceptance or physical release.')
    rows=[
        ('/rental-sessions/{session_id}/meter-calculations','post','calculateRentalMeterStatement','RentalMeterCalculateWrite','MeterStatement','rental:read'),
        ('/rental-sessions/{session_id}/statement','get','getRentalMeterStatement',None,'MeterStatement','rental:read'),
        ('/rental-sessions/{session_id}/meter-calculations/{calculation_id}','get','getRentalMeterCalculation',None,'MeterStatement','rental:read'),
        ('/rental-sessions/{session_id}/meter-calculations/{calculation_id}/items','get','listRentalMeterCalculationItems',None,'RentalMeterCalculationItems','rental:read'),
        ('/rental-sessions/{session_id}/meter-decision','post','decideRentalMeterStatement','RentalMeterDecideWrite','RentalMeterBuyerDecision','rental:meter:decide')]
    for path,method,operation,request,response,scope in rows:
        parameters=[{'in':'path','name':name,'required':True,'schema':ID} for name in __import__('re').findall(r'\{([^}]+)\}',path)]
        if method=='post':parameters.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        if operation=='listRentalMeterCalculationItems':parameters.append({'in':'query','name':'after_sequence','required':False,'schema':{'type':'string','pattern':'^(0|[1-9][0-9]{0,4})$','description':'Canonical0..65536 bounded by actual original calculation count.'}})
        item={'operationId':operation,'summary':operation,'tags':['Rental'],'parameters':parameters,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],
            'x-required-scopes':[scope],'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED',
            'description':'Complete original hourly history/explicit buyer bill, not a sum of current-page millisecond totals. Original C2C session/scope/price/terms/funding and independent source/current eligibility required. All immutable item/calculation/decision/qualification/ledger/event writes atomic. Same original key/body recovers original receipt. No channel calls or physical owner release.',
            'responses':{'200':{'description':'Original complete calculation or buyer decision','content':{'application/json':{'schema':ref(response)}}},**{str(code):{'$ref':'#/components/responses/'+str(code)} for code in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and session-bound X-CSRF-Token for Cookie writes'
        if operation=='calculateRentalMeterStatement':item['x-scope-alternatives']=['current original buyer or seller only; final revision reserved to original buyer after stop']
        if method=='get':item['x-scope-alternatives']=['original buyer/seller rental:read','original signed device device:rental','current independent meter/operator with original scope']
        paths.setdefault(path,{})[method]=item
    return api


def extend_rental_gap_contracts(api: dict) -> dict:
    """RGF independent fault-only original unreported gaps; source, never qualification."""
    s,paths=api['components']['schemas'],api['paths']
    stamp=deepcopy(s['RentalCompleteHistorySummary']['properties']['observed_at'])
    nanos=deepcopy(s['RentalCompleteHistorySummary']['properties']['available_ns'])
    signature={'type':'string','minLength':86,'maxLength':86,'pattern':'^[A-Za-z0-9_-]{85}[AQgw]$'}
    sequence={'type':'string','pattern':'^(0|[1-9][0-9]{0,4})$','description':'Canonical decimal0..65536, never a fee/clock authorization.'}
    s['RentalIntervalMeterSource']['properties']['measurement_profile_id']=enum('INDEPENDENT_INTERVAL_RECORD_1','INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2')
    s['RentalIntervalMeterSource']['description']+=' Gap fault evidence requires separately and explicitly preapproved INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2. Existing interval-only sources never gain gap authority.'
    context={'profile_id':{'const':'P11_RENTAL_UNREPORTED_GAP_CONTEXT_1'},'scope':ref('RentalCleanupScope'),'session_version':VERSION,
        'started_at':stamp,'upper_bound':stamp,'hard_deadline_at':stamp,'candidate_count':sequence,'last_report_sha256':HASH,'left_sequence':sequence,
        'left_report_sha256':HASH,'right_report_sha256':HASH,'starts_at':stamp,'ends_at':stamp}
    s['RentalGapContext']=obj(context,description='Exact started/stopped original rental and min(stopped,hard) upper; frozen session version, total original reports and last report hash, left boundary0..candidate_count plus exact adjacent original report hashes. Left0 begins at original start; trailing right hash0 ends at upper. Reportless session has one whole gap with all three zero hashes. Any version/late report/boundary change invalidates it. GET computes current metadata only; no implicit sampling, authority, bill or trust root.')
    s['RentalGapContexts']=obj({'profile_id':{'const':'P11_RENTAL_GAP_CONTEXT_PAGE_1'},'session_id':ID,'items':arr(ref('RentalGapContext'),20),'next_sequence':{'anyOf':[sequence,{'type':'null'}]}},description='Twenty actual missing boundaries per page, original canonical after_sequence cursor. Gaps never overlap original candidate windows; no money in page totals.')
    segment={'starts_at':stamp,'ends_at':stamp,'state':enum('FAULT','UNKNOWN')}
    s['RentalGapSegment']=obj(segment,description='Exact contiguous alternating1..5-part partition of the ENTIRE original missing interval. AVAILABLE is forbidden. Only independent FAULT can reduce unknown; unresolved remains unknown.')
    s['RentalGapMeasurementSegment']=obj({**segment,'owner_outcome':enum('ORIGINAL_OWNER_VERIFIED','OWNER_MISMATCH','UNRESOLVED'),'owner_record_ref':ID,'owner_record_sha256':HASH,'endpoint_outcome':enum('BOUNDED_ENDPOINT_AVAILABLE','ENDPOINT_UNAVAILABLE','UNRESOLVED'),'endpoint_record_ref':ID,'endpoint_record_sha256':HASH},description='Externally obtained independent owner and endpoint original refs/hashes, unique per segment. Mismatch or unavailable maps FAULT; otherwise UNKNOWN. Positive owner+available endpoint cannot manufacture an unreported device candidate. Signature authenticates the external statement, not physical truth.')
    s['RentalGapStatement']=obj({'profile_id':{'const':'P11_RENTAL_INDEPENDENT_GAP_FAULT_ED25519_1'},'verification_id':ID,'source_sha256':HASH,'context':ref('RentalGapContext'),'independent_record_ref':ID,'independent_record_sha256':HASH,'recorded_at':stamp,'segments':arr(ref('RentalGapSegment'),5,1),'signature':signature},description='Independent Ed25519 fixed ASCII/LF transcript with final LF binds explicit gap method/source, exact canonical context SHA, external record SHA and all partition endpoints/states. Recorded/submitted/approved within24h of original end and source valid then/current. Source approval precedes the missing period; no retroactive qualification.')
    s['RentalGapIndependentRecord']=obj({'profile_id':{'const':'P11_RENTAL_INDEPENDENT_GAP_FAULT_RECORD_1'},'independent_record_ref':ID,'authority_id':ID,'gap_context_sha256':HASH,'recorded_at':stamp,'segments':arr(ref('RentalGapMeasurementSegment'),5,1)})
    s['RentalGapBundle']=obj({'statement':ref('RentalGapStatement'),'independent_record':ref('RentalGapIndependentRecord')},description='<=24576 canonical original bytes; independent record<=12288. Offline sign-rental-gap needs explicit confirmation, original public source, original signer and exact gap context, CREATE_NEW output. It generates no measurements and sends no network/funds. Gatekeeping never accepts user-supplied AVAILABLE gap time.')
    view={'profile_id':{'const':'P11_RENTAL_GAP_VERIFICATION_VIEW_1'},'verification_id':ID,'session_id':ID,'gap_revision':{'type':'integer','minimum':1,'maximum':4},'version':{'type':'integer','minimum':1,'maximum':3},'state':enum('PENDING','APPROVED','REJECTED','REVOKED'),'bundle_sha256':HASH,'bundle':ref('RentalGapBundle'),'source':ref('RentalIntervalMeterSource'),'source_current':BOOL,'original_gap_current':BOOL,'submitted_by':ID,'reviewed_by':ID,'updated_at':stamp,'buyer_accepted':{'const':False},'budget_released':{'const':False}}
    s['RentalGapView']=obj(view,[k for k in view if k!='reviewed_by'],description='Original authority PENDING v1, different designated independently current reviewer APPROVED/REJECTED v2 in later transaction, independent current reviewer withdrawal REVOKED v3. Exact source-method approval/physical prepared archive/pins and current original context required. Correction needs prior rejection/revocation, <=4 attempts per exact gap, <=64 original records per session. Every original bundle/action/event immutable; same original key/body recovery returns old receipt then currentness separately read. No automatic acceptance, cleanup or funds.')
    s['RentalGapVerificationPage']=obj({'items':arr(ref('RentalGapView'),10),'next_cursor':{'anyOf':[ID,{'type':'null'}]}})
    s['RentalGapReviewWrite']=obj({'expected_version':{'type':'integer','minimum':1,'maximum':2},'bundle_sha256':HASH,'decision':enum('APPROVED','REJECTED','REVOKED'),'reason_code':enum('INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED','INDEPENDENT_GAP_RECORDS_INSUFFICIENT','GAP_RECORD_QUALIFICATION_WITHDRAWN'),'records_reviewed':BOOL},description='Explicit original review; APPROVED needs expected1 and records_reviewed true, REJECTED expected1, REVOKED expected2. Original source authority and C2C parties cannot review themselves. Withdrawal remains available after source expiry; no restore from REVOKED.')
    item={'profile_id':{'const':'P11_RENTAL_GAP_CALCULATION_ITEM_1'},'session_id':ID,'sequence':{'type':'string','pattern':'^[1-9][0-9]?$'},'verification_id':ID,'verification_version':{'type':'integer','minimum':1,'maximum':3},'bundle_sha256':HASH,'source_sha256':HASH,'context':ref('RentalGapContext'),'verification_state':enum('PENDING','APPROVED','REJECTED','REVOKED','APPROVED_NOT_CURRENT'),'source_configured':BOOL,'eligible':BOOL,'segments':arr(ref('RentalGapSegment'),5,1),'fault_ns':nanos,'unknown_ns':nanos,'previous_item_sha256':HASH}
    s['RentalGapCalculationItem']=obj(item,description='One selected latest original context/current correction in a separate immutable gap hash chain anchored at SAME calculation context SHA. <=64 original gap items; configured flag retained apart from DB current approval/roles/expiry. SQL independently checks partition and conserved fault+unknown. No AVAILABLE; raw original bundle/context/action kept separately. Changes invalidate unaccepted old calculation; accepted history never silently reversed.')
    s['RentalGapCalculationPage']=obj({'calculation_id':ID,'items':arr(ref('RentalGapCalculationItem'),16),'next_sequence':{'anyOf':[sequence,{'type':'null'}]}},description='<=16 original gap calculation items per page. Both entire candidate and gap chains must be checked by shared Web/Taro BigInt review; failed page keeps prior cursor/counters. Original known-zero and candidate hash field order stay compatible.')
    old=deepcopy(s['RentalCompleteHistorySummary']);old['description']+=' Original v1 preserved byte-for-byte; no gap fields.'
    new=deepcopy(old);new['properties']['profile_id']={'const':'P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2'}
    new['properties'].update({'gap_count':{'type':'integer','minimum':0,'maximum':64},'qualified_gap_count':{'type':'integer','minimum':0,'maximum':64},'gap_fault_ns':nanos,'gap_history_sha256':HASH})
    new['required']+=['gap_count','qualified_gap_count','gap_fault_ns','gap_history_sha256']
    new['description']='V2 preserves original candidate semantics and once-per-session floor/ceil, adding separately hashed current independent fault-only gap history. fault_ns includes qualified gap fault; unknown/unreported subtract only those independently corroborated fault ns. No-report stopped session can become known zero only with full prequalified independent fault evidence; unresolved gaps still hold budget and final refund absent. Fixed v2 ASCII/LF footer appends gap count/qualified/fault/hash. v1 receipts stay canonical readable; no implicit financial reversal.'
    s['RentalCompleteHistorySummary']={'oneOf':[old,new]}
    s['RentalMeterCalculationItem']['properties']['profile_id']=enum('P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1','P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2')
    rows=[('/rental-sessions/{session_id}/gaps','get','listRentalGapContexts',None,'RentalGapContexts','after_sequence'),('/rental-sessions/{session_id}/gap-verifications','post','submitRentalGapVerification','RentalGapBundle','RentalGapView',None),('/rental-sessions/{session_id}/gap-verifications/{verification_id}','get','getRentalGapVerification',None,'RentalGapView',None),('/rental-sessions/{session_id}/gap-verifications','get','listRentalGapVerifications',None,'RentalGapVerificationPage','cursor'),('/admin/rental-gap-verifications/{verification_id}/review','post','reviewRentalGapVerification','RentalGapReviewWrite','RentalGapView',None),('/admin/rental-gap-verifications/{verification_id}/revoke','post','revokeRentalGapVerification','RentalGapReviewWrite','RentalGapView',None),('/rental-sessions/{session_id}/meter-calculations/{calculation_id}/gaps','get','listRentalMeterCalculationGaps',None,'RentalGapCalculationPage','after_sequence')]
    for path,method,operation,request,response,cursor in rows:
        parameters=[{'in':'path','name':k,'required':True,'schema':ID} for k in __import__('re').findall(r'\{([^}]+)\}',path)]
        if cursor:parameters.append({'in':'query','name':cursor,'required':False,'schema':ID if cursor=='cursor' else sequence})
        if method=='post':parameters.append({'in':'header','name':'Idempotency-Key','required':True,'schema':{'type':'string','minLength':8,'maxLength':128}})
        item={'operationId':operation,'summary':operation,'tags':['Rental'],'parameters':parameters,'security':[{'BrowserCookie':[]},{'BearerAuth':[]}],
            'x-source-status':'SOURCE_ONLY_UNCOMPILED_UNEXECUTED','x-required-scopes':['rental:meter:review' if operation in ['reviewRentalGapVerification','revokeRentalGapVerification'] else 'rental:meter:submit' if operation=='submitRentalGapVerification' else 'rental:read'],
            'description':'Original stopped rental gap metadata or fault-only independent review, never chargeable availability. Exact original context, prequalified distinct method, prepared physical identity and original independent records are verified. Every immutable bundle/action/item/event atomic. Current original scope and original key/body recovery; no device cleanup/physical owner/channel side effect.',
            'responses':{'200':{'description':'Original bounded gap metadata/record','content':{'application/json':{'schema':ref(response)}}},**{str(n):{'$ref':'#/components/responses/'+str(n)} for n in [400,401,403,404,409,429,503]}}}
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}};item['x-browser-csrf']='Exact Origin and session-bound X-CSRF-Token for Cookie writes'
        paths.setdefault(path,{})[method]=item
    return api


def make_cipher_schema() -> dict:
    context = obj({"contract_hash": HASH, "order_id": ID, "seller_id": ID, "recipient_id": ID,
        "recipient_key_id": ID, "buyer_key_id": ID, "job_id": ID, "attempt_id": ID,
        "fencing_token": COUNTER, "delivery_revision": VERSION, "stream_id": ID, "object_id": ID})
    return {"$schema": SCHEMA, "$id": "https://p11.invalid/design/cipher-frame-v3.0.schema.json",
        "title": "P11 opaque cipher frame v3.0 draft", "description": "外层有界密文帧，仅说明结构。HEADERS/DATA/USAGE/ERROR/END/CANCEL类型与终态承诺均放密文内部。认证关联数据必须覆盖上下文；hash仅密文摘要，不允许公开prompt明文hash。suite/nonce/握手/签名须另冻结及安全评审。",
        **obj({"frame_version": {"const": "3.0-draft"}, "channel_id": ID, "context": context,
            "direction": enum("BUYER_TO_SELLER", "SELLER_TO_BUYER"), "suite_profile_id": ID,
            "epoch": COUNTER, "sequence": COUNTER, "expires_at": TIME,
            "ciphertext_b64u": {"type": "string", "minLength": 22, "maxLength": 120000, "pattern": "^[A-Za-z0-9_-]+$"},
            "ciphertext_sha256": HASH}),
        "x-limits": {"encoded_frame_max_bytes": 131072, "plaintext_data_chunk_max_bytes": 65536,
            "reorder_max_frames": 32, "reorder_max_bytes": 2097152, "send_buffer_max_bytes": 4194304},
        "x-semantic-checks": ["总编码字节、上下文/有效执行权、AEAD/身份验证独立检查", "seq/epoch不复用nonce；重连仅重传原密文或换安全epoch/key", "终块类型、总数/摘要/完整状态在认证密文内，不以socket关闭或外层flag判成功", "未知字段/重复JSON键拒绝；大计数器按规范十进制字符串"]}


EVENT_TYPES = ["SellerApproved", "CapabilityQualified", "ListingPublished", "ListingPaused", "LicenseRevoked",
    "QuoteConsumed", "PaymentAuthorized", "PaymentSettled", "PaymentUnknown", "RefundConfirmed",
    "AttemptIssued", "AttemptExpired", "DeliveryAvailable", "PlatformAccepted", "BuyerAccepted", "BuyerRejected",
    "RecipientRevoked", "AttestationExpired", "RewrapRequired", "SessionReady", "SessionStarted", "SessionStopped",
    "AvailabilityConfirmed", "CleanupAck", "CleanupFailed", "TradeQualified", "CommissionAdjusted",
    "SellerSettlementEligible", "SellerSettlementUnknown", "DisputeOpened", "DisputeResolved"]


def make_event_schema() -> dict:
    payload = obj({"order_id": ID, "seller_id": ID, "device_id": ID, "listing_id": ID, "capability_id": ID,
        "quote_id": ID, "payment_id": ID, "refund_id": ID, "job_id": ID, "attempt_id": ID, "delivery_id": ID,
        "session_id": ID, "settlement_id": ID, "dispute_id": ID, "recipient_id": ID,
        "fencing_token": COUNTER, "safe_reason_code": ID, "manifest_hash": HASH,
        "amount_fen": UINT, "verified_available_ms": UINT}, [])
    return {"$schema": SCHEMA, "$id": "https://p11.invalid/design/event-envelope-v3.0.schema.json",
        "title": "P11 transactional outbox event draft", "description": "只能由有权限服务从已提交状态产生；设备不能伪造资金/验收事件。schema不代替生产者授权与聚合版本校验。不得包含内容/key/KYC/私密URL。",
        **obj({"event_id": ID, "event_type": enum(*EVENT_TYPES), "schema_version": {"const": "3.0-draft"},
            "occurred_at": TIME, "recorded_at": TIME, "producer_service": ID, "actor_ref": ID,
            "aggregate_type": enum("SELLER", "CAPABILITY", "LISTING", "QUOTE", "PAYMENT", "REFUND", "JOB", "ATTEMPT", "DELIVERY", "RECIPIENT", "SESSION", "TRADE", "SETTLEMENT", "DISPUTE"),
            "aggregate_id": ID, "aggregate_version": VERSION, "correlation_id": ID, "causation_id": ID,
            "idempotency_ref": ID, "evidence_refs": arr(ID, 50), "payload": payload}),
        "allOf": [{"if": {"properties": {"event_type": {"enum": ["PaymentAuthorized", "PaymentSettled", "PaymentUnknown"]}}},
                    "then": {"properties": {"payload": {"required": ["order_id", "payment_id"]}}}},
                  {"if": {"properties": {"event_type": {"enum": ["BuyerAccepted", "BuyerRejected", "PlatformAccepted"]}}},
                    "then": {"properties": {"payload": {"required": ["job_id", "attempt_id", "delivery_id", "fencing_token"]}}}}],
        "x-delivery": "at-least-once; consumer deduplicates event_id and compares aggregate_version; authority state wins"}


def make_route_schema() -> dict:
    schemas = make_schemas()
    def localize(value):
        if isinstance(value, dict):
            return {key: item.replace("#/components/schemas/", "#/$defs/") if key == "$ref" else localize(item) for key, item in value.items()}
        if isinstance(value, list):
            return [localize(item) for item in value]
        return value
    definitions = {name: localize(schemas[name]) for name in ("RouteContractWrite", "RouteContract", "Policy")}
    return {"$schema": SCHEMA, "$id": "https://p11.invalid/design/route-contract-v3.0.schema.json",
        "title": "P11 confirmed route contract draft", "$ref": "#/$defs/RouteContract", "$defs": definitions,
        "description": "标准SDK请求外的已确认控制合同。不能凭schema合法自动购付或跨卖家；签名/支付/设备与证据另验证。"}


CONFIG_VALUES = [
    ("quote_ttl_sec", 900, "仅新报价"), ("admission_ttl_sec", 90, "资金/输入就绪"),
    ("lease_sec", 45, "当前token"), ("heartbeat_sec", 10, "重传不加费"),
    ("node_active_slots", 1, "所有引擎/模式共锁"), ("buyer_active_jobs", 2, "按买方主体"),
    ("sku_queue_cap", "min(20,2*qualified_online)", "扣除租赁/清理占用"), ("same_seller_retries", 1, "已披露同卖家设备"),
    ("image_total_deadline_sec", 300, "含验收不延长"), ("e2e_rewrap_window_sec", 120, "取总期剩余更小值"),
    ("e2e_accept_window_sec", 120, "无回执不自动成交"), ("rental_reserve_sec", 90, "准备阶段设置新截止"),
    ("rental_prepare_sec", 120, "未就绪零费"), ("rental_ready_wait_sec", 120, "未确认零费"),
    ("rental_disconnect_grace_sec", 60, "可用且预算内"), ("result_retention_days", 7, "权益及删除同步"),
    ("download_url_ttl_sec", 300, "本人单对象"), ("platform_input_cleanup_hours", 24, "终态后及含内容衍生对象"),
    ("node_success_cleanup_hours", 1, "清完再复用"), ("node_failure_reconnect_cleanup_hours", 24, "离线重连补清"),
    ("app_log_retention_days", 30, "无正文/key"), ("rolling_backup_days", 7, "恢复不复活删除对象"),
    ("recovery_targets_hours", {"rpo": 24, "rto": 4}, "须真实恢复演练"),
    ("json_request_max_bytes", 2097152, "含base64编码后"), ("media_object_max_bytes", 67108864, "SKU可更低"),
    ("decoded_image_max_pixels", 40000000, "解压内存另限"), ("cipher_data_chunk_max_bytes", 65536, "成熟库认证分块"),
    ("cipher_frame_max_bytes", 131072, "含编码元数据"),
    ("reorder_limits", {"frames": 32, "bytes": 2097152}, "较严者生效"),
    ("stream_send_buffer_bytes", 4194304, "有界背压"), ("pagination", {"default": 20, "max": 100}, "稳定cursor"),
]


def make_configs() -> dict:
    gated = [
        ("commission_bps", None, "H", ["E01", "E13"]), ("channel_cost_owner", None, "E", ["E01", "E02"]),
        ("settlement_cycle_minimum_hold", None, "E", ["E01", "E02"]), ("payment_provider_product_scope", None, "E", ["E01", "E02"]),
        ("subscription_supply_enabled", False, "E", ["E05", "E11"]), ("enhanced_e2e_enabled", False, "E", ["E08", "E09"]),
        ("android_sale_enabled", False, "E", ["E01", "E04", "E10", "E11"]), ("video_sale_enabled", False, "E", ["E02", "E04", "E07"]),
        ("sub2api_commit_license_bundle", None, "E", ["E06"]), ("api_sdk_profile_versions", None, "E", ["E07"]),
        ("crypto_suite_library_signature_profile", None, "E", ["E08"]), ("model_context_output_timeouts", None, "E", ["E04", "E07", "E11"]),
        ("lan_cert_pairing_profile", None, "D", ["E08"]),
    ]
    return {"version": "3.0-draft", "date": DATE, "status": "DESIGN_UNIMPLEMENTED",
        "description": "D为设计初值，未证明运行控制已实现；H/E未定项不能从示例金额补默认。其他模式也必须通过资金/许可/物理测试后可售。",
        "defaults": [{"id": f"CFG{index:02d}", "key": key, "value": value, "status": "D", "current_phase_scope": "DEFERRED" if index in (21,22,23) else "CURRENT", "constraint": constraint}
                     for index, (key, value, constraint) in enumerate(CONFIG_VALUES, 1)],
        "gated": [{"key": key, "value": value, "status": status, "required_evidence": evidence}
                  for key, value, status, evidence in gated],
        "candidate_source": {"sub2api_repo": "https://github.com/Wei-Shaw/sub2api", "frozen_commit": None},
        "external_evidence_ids": [f"E{i:02d}" for i in range(1, 16)]}


def extend_blind_output_contracts(api: dict) -> dict:
    """BO original output metadata and signed private-read claim source only."""
    from copy import deepcopy
    s, paths = api['components']['schemas'], api['paths']
    counter = {'type':'string','pattern':'^[1-9][0-9]{0,18}$','maxLength':19}
    fields = {k: ID for k in ['receipt_id','call_id','order_id','buyer_id','seller_id','buyer_endpoint_id',
        'receipt_key_id','delivery_id','attempt_id','object_id']}
    fields.update({k: HASH for k in ['contract_hash','buyer_bundle_hash','cipher_context_hash','cipher_manifest_hash']})
    fields.update({'profile_id':{'const':'P11_PRIVATE_READ_RECEIPT_1'},'delivery_revision':{'const':'1'},
        'fencing_token':counter,'outcome':enum('READ_COMPLETE','REJECTED'),'created_at':TIME,
        'signature_profile_id':{'const':'ED25519_JCS_1'},'signature':{'type':'string','minLength':86,'maxLength':86}})
    s['BlindPrivateReadReceipt'] = obj(fields, description='原买方独立receipt密钥的读取主张；无明文摘要，不是业务验收、可信usage或结算授权。')
    fields = {'profile_id':{'const':'P11_BLIND_DELIVERY_1'},'delivery_id':ID,'call_id':ID,'lease_id':ID,
        'state':enum('RESERVED','READY','READ_COMPLETE','REJECTED'),'original_output':ref('OriginalBlindObject'),
        'asset_id':ID,'envelope_id':ID,'private_read_receipt':ref('BlindPrivateReadReceipt'),'replayed':{'type':'boolean'}}
    s['BlindOutputDelivery'] = obj(fields,[k for k in fields if k not in ('asset_id','envelope_id','private_read_receipt')],
        description='先预留原delivery/context，再完整封存真实密文登记；计算结束与结果输送各有独立有界期限。')
    s['BlindOutputReservation'] = obj({})
    rows = [('/blind-calls/{call_id}/delivery','post','reserveOriginalBlindDelivery','BlindOutputReservation','201'),
        ('/blind-calls/{call_id}/delivery','get','getOriginalBlindDelivery',None,'200'),
        ('/blind-calls/{call_id}/delivery/receipt','post','recordOriginalBlindReadReceipt','BlindPrivateReadReceipt','200')]
    for path,method,operation,request,status in rows:
        item = deepcopy(paths['/blind-calls/{call_id}/execution'][method])
        item['operationId']=operation;item['summary']=operation;item['tags']=['OriginalBlindOutput']
        if request:item['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request)}}}
        item['responses'].pop('201',None);item['responses'].pop('200',None)
        item['responses'][status]={'description':'原订单密文交付或原买方读取主张，不能替代业务验收与独立计量',
            'content':{'application/json':{'schema':ref('BlindOutputDelivery')}}}
        paths.setdefault(path,{})[method]=item
    return api
