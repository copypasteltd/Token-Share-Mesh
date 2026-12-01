"""BR source/document authoring only. No compiler, test, validator or runtime."""
from collections import Counter
from copy import deepcopy
import importlib.util
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]
ANNEX = 'docs/技术开发/附录-买方原签发与中断读取恢复源码.md'
CONTRACT = 'docs/技术开发/contracts/buyer-original-recovery-source-v1.json'
TOOL = 'dev/tools/整理R026买方原状态恢复源码.py'
MARKER = '## R026 BR-001—050 买方原签发与中断读取恢复 / Original buyer issuance and interrupted read recovery source'
OPERATION = 'getOriginalBlindExecutionEvidence'
PATH = '/blind-calls/{call_id}/execution/evidence'
TESTS = [
    'dev/src/client/protocol/blindexecution/evidence_test.go',
    'dev/src/client/crypto-gateway/ciphercustody/resume_inbound_test.go',
    'dev/src/client/blindbuyer/issuance_recovery_test.go',
    'dev/src/tests/integration/blind_execution_evidence_test.go',
    'dev/src/client/blindbuyer/recovery_native_test.go',
    'dev/src/client/cmd/p11-node/buyer_test.go',
]
REFS = sorted(set(TESTS + [
    ANNEX, CONTRACT, TOOL, 'dev/开发轮次执行规则.md',
    'dev/src/client/protocol/blindexecution/evidence.go',
    'dev/src/internal/blindtransfer/execution_evidence.go',
    'dev/src/api/internal/http/blind_execution.go',
    'dev/src/api/internal/http/routes.go', 'dev/src/api/internal/http/routes.json',
    'dev/src/client/blindbuyer/issuance_recovery.go',
    'dev/src/client/blindbuyer/read_recovery.go',
    'dev/src/client/blindbuyer/invoke.go',
    'dev/src/client/blindbuyer/invoke_native_test.go',
    'dev/src/client/blindbuyer/store.go', 'dev/src/client/blindbuyer/types.go',
    'dev/src/client/blindbuyer/transport.go', 'dev/src/client/blindbuyer/receive.go',
    'dev/src/client/crypto-gateway/ciphercustody/resume_inbound.go',
    'dev/src/client/crypto-gateway/custody.go', 'dev/src/client/node/cipher_custody.go',
    'dev/src/client/cmd/p11-node/buyer.go',
    'scripts/白皮书契约数据.py', 'scripts/技术开发数据.py',
    'dev/planning/编号登记-v1.0.json',
]))
TASKS = {'DEV-02', 'DEV-03', 'DEV-10', 'DEV-11', 'DEV-17', 'DEV-19',
         'DEV-20', 'DEV-29', 'DEV-30', 'DEV-31', 'DEV-37', 'DEV-47',
         'DEV-51', 'DEV-53', 'DEV-54', 'DEV-56'}
ITEMS = [
    ('180', '原revision-one签发凭证类型与独立核验源码', '独立Historical档位/显式execution_permitted=false/原issued时刻与pin；不暴露执行凭证，未编译运行'),
    ('181', '原签发只读HTTP及固定契约编号源码', 'INT-138读取024既有original_payload；原买方/设备鉴权，过期/清理/资金变化不改资源、预算或签名，无新SQL'),
    ('182', '买方未知及过期签发恢复源码', 'ISSUING先读历史凭证，原lease/manifest/hash落原AEAD日志；独立恢复命令绝不POST新执行，未编译运行'),
    ('183', '原入站密文文件有界续传源码', '只恢复已登记INBOUND意图，完整比较原前缀再追加/完整opaque验证；无新文件名、流密钥或出站加密重启'),
    ('184', '中断读取的明确版本化恢复源码', 'READING无已存签名须原买方明确决定/最多8次审计；核原缓存和远端、采用同原签名或一次重读后先保存再POST'),
    ('185', '原父所有者与七项CLI接线源码', '两项恢复加入原Node/账户内存传输，安全元数据状态含预定回执/输出hash/恢复版本；原SDK不自动重开READING'),
    ('186', 'BR恢复边界及原生组合测试源码', '29项新增定义含6项native组合，全部未编译运行；替身与构造崩溃快照不证明真实崩溃/模型/资金'),
    ('187', 'BR约束及双语文档与完整台账', '50项约束、原恢复合同、双语README/更新、全56任务222子项保留；同一R026仍未完成'),
]
REQ = [
    ('独立历史档位', 'P11_E2E_EXECUTION_EVIDENCE_1，与当前执行Delivery/领取/续期类型分离'),
    ('显式无执行权', 'execution_permitted必须存在且严格为false，action固定HISTORICAL_METADATA_ONLY'),
    ('固定原调用', 'call/lease/manifest及原C2C订单、买卖双方、设备、资源、合同不可换绑'),
    ('首版原字节', '只读取024已冻结original_payload的revision=1；不以最新续期签名覆盖原记录'),
    ('独立公钥核验', '本机原issuer pin核验；响应issuer_key_id不能安装信任或替换pin'),
    ('原签发时刻', '签名/批准按原issued_at核验，created=issued=not_before；不是放宽当前执行期限'),
    ('历史摘要', '原verified digest及manifest digest作独立域摘要；观察到的当前state不改变身份'),
    ('历史类型能力隔离', 'Historical不提供当前Verified能力出口；独立本机执行入口仍要真实当前租约'),
    ('同原身份读取', '原当前BUYER session或原设备身份/指纹，cipher:transfer；不接受普通SDK key'),
    ('冻结授权一致', '沿既有原订单身份锁序frozenTx，只读校验原manifest的scope和hard deadline'),
    ('资金变化后查询', '历史证据读取不要求恢复资金资格；不能借此新预留、补款、延时或执行'),
    ('过期清理后查询', '允许读ISSUED/ACKED/EXPIRED/REVOKED/CLOSED元数据，不恢复资源owner/代数'),
    ('控制API界限', 'INT-138固定GET，无query/body/写幂等头；64KiB响应，设备仍沿原nonce认证'),
    ('无持久结构变更', '无新SQL/迁移/native DDL；001—026/source与固定第三方字节保持'),
    ('先查询后签发', '普通SDK处于ISSUING时先GET原证据，已有原记录则不POST执行'),
    ('独立恢复不签发', 'RecoverIssuance/buyer-recover-issuance只读取；404保留ISSUING且返回待定'),
    ('未知POST只查原号', '普通SDK原issue未知后查同call证据；恢复流程不产生第二个模型执行'),
    ('确认成功亦留首版', '正常issue成功后仍取原首版凭证，避免并发续期把原日志替换成新revision'),
    ('原输入清单比对', '证据须匹配已存原INPUT context、双方bundle与本机原密文manifest'),
    ('原批准限额', '原模型/协议/环境/政策/recipe核验不跳过；输入上限只收窄，输出不扩大'),
    ('ISSUING单向保存', '仅原ISSUING且未存lease时保存原lease/manifest/evidence hash并进入WAITING'),
    ('已有记录幂等', '已有原lease/manifest只核对历史有效性；不新增签名、预算、清理或网络写'),
    ('入站专用恢复', 'ResumeInbound只接INBOUND；OUTBOUND中断不可重启secretstream生产'),
    ('已登记原意图', '同object/descriptor/manifest/有效期与原quota reservation，不能创建第二个意图'),
    ('原manifest先核验', '追加前核验原发送者Ed25519签名、总密文字节和当前边界'),
    ('原文件受控打开', '原OS根及单写者、固定文件名、常规文件/同文件身份检查，拒绝符号链接替换'),
    ('非空文件丢失', '登记字节大于0但原文件不在则拒绝，不能以空文件冒称恢复'),
    ('零字节原名', '登记0字节且原文件未创建时只允许排他创建已经分配的原文件名'),
    ('完整前缀比较', '新source自offset=0读起，与本机已登记全部前缀逐字节比对；不截断或覆盖'),
    ('比较失败不追加', '前缀不符/短读在WRITING前返回，保持原INTERRUPTED文件与引用'),
    ('同一owner互斥', '同原意图有活动使用者则拒绝；生命周期到期/取消关闭source与实际文件并join'),
    ('追加前记录', '原意图INTERRUPTED→WRITING先持久化，再有界追加剩余原字节'),
    ('有界内存', '前缀比较2×64KiB，加写64KiB复用缓冲；不装入完整文件、模型或生成结果'),
    ('严格完整长度', '累计字节必须等于原manifest总长，短/多/无进展/取消均不标READY'),
    ('完整opaque复核', 'Sync后回到0检查签名、上下文、帧序、manifest/hash和EOF；不解密内容'),
    ('READY原文件复用', '已READY恢复只核原文件，不读取新的source；不发新流/密钥'),
    ('已知中断保留', '错误留同意图INTERRUPTED/实际字节，不删除前缀；未知替换与丢钥仍关闭'),
    ('买方接收接线', '原输出Import遇ErrInterrupted后仅以同原清单/新原字节读取器续传一次'),
    ('普通READING关闭', '一般SDK/receipt重放不能自动重新签一个尚未保存的读取回执'),
    ('明确恢复决定', 'P11_BUYER_UNPUBLISHED_READ_RECOVERY_1固定RETRY_UNPUBLISHED_ORIGINAL_READ'),
    ('恢复预期版本', '同原command/输出manifest hash/预定receipt ID/规范0—7 revision及独立原恢复键'),
    ('最多八次审计', '追加不可改的原请求、授权时刻、观察view摘要与采用标记；新决定只从READING进入'),
    ('当前原输出核对', '先GET同原delivery，call/lease/ID/context/manifest完全一致，输出仍READY'),
    ('采用既有原回执', '仅同预定receipt ID/READ_COMPLETE/当前可验原签名；保存相同原回执且不重新签名或POST'),
    ('重读前完整缓存', '原key/peer当前授权与完整opaque文件复核后才保存READ_AUTHORIZED'),
    ('一次私有重读', '先记READING，再完整AEAD/FINAL/END/EOF与三协议消费；失败不生成成功回执'),
    ('先保存再发送', '新读取回执先保存RECEIPT_PENDING，再原POST键/正文发送；已存回执只重放原字节'),
    ('恢复键幂等', '同键改决定拒绝；旧未完成键不能打开第二次读；再次中断要新明确revision'),
    ('七CLI与安全状态', '原五CLI加recover-issuance/recover-read；仅元数据状态，账户授权只驻进程，无prompt输入'),
    ('验收与范围保留', 'SOURCE_ONLY未编译未运行；读完非SDK收妥/业务接受/可信usage/结算。56/222保持，DEV55延后/DEV32无证明关闭'),
]


def load(name):
    return json.loads((ROOT / name).read_text(encoding='utf-8'))


def write(name, body):
    target = ROOT / name
    target.parent.mkdir(parents=True, exist_ok=True)
    ending = '\r\n' if target.exists() and b'\r\n' in target.read_bytes() else '\n'
    target.write_bytes(body.replace('\r\n', '\n').replace('\n', ending).encode('utf-8'))


def dump(name, value):
    write(name, json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def section(name, body):
    target = ROOT / name
    prior = target.read_text(encoding='utf-8') if target.exists() else ''
    if MARKER in prior:
        start = prior.index(MARKER)
        end = prior.find('\n## ', start + len(MARKER))
        prior = prior[:start].rstrip() + ('\n\n' + prior[end + 1:] if end >= 0 else '')
    write(name, prior.rstrip() + '\n\n' + MARKER + '\n\n' + body.strip() + '\n')


def register():
    # This calls the existing contract AUTHOR, never a validator or native tool.
    spec = importlib.util.spec_from_file_location('br_contract_authoring', ROOT / 'scripts/白皮书契约数据.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    authored = module.make_openapi()
    api = load('docs/白皮书/contracts/openapi-control-v3.0.json')
    registry = load('dev/planning/编号登记-v1.0.json')
    routes = load('dev/src/api/internal/http/routes.json')
    api['components']['schemas']['OriginalBlindExecutionEvidence'] = deepcopy(authored['components']['schemas']['OriginalBlindExecutionEvidence'])
    api['paths'].setdefault(PATH, {})['get'] = deepcopy(authored['paths'][PATH]['get'])
    if OPERATION in registry['operations'] and registry['operations'][OPERATION] != 'INT-138':
        raise ValueError('Keep registered operation IDs')
    if any(k != OPERATION and v == 'INT-138' for k, v in registry['operations'].items()):
        raise ValueError('Do not reuse a registered number')
    registry['operations'][OPERATION] = 'INT-138'
    item = {'operation_id': OPERATION, 'method': 'GET', 'path': PATH, 'handler': OPERATION, 'anonymous': False}
    prior = next((r for r in routes['operations'] if r['operation_id'] == OPERATION), None)
    if prior is not None and prior != item:
        raise ValueError('Keep prior HTTP registration')
    if prior is None:
        routes['operations'].append(item)
    routes['scope'] = '98 explicit original control/content/public-directory/E2E source HTTP registrations; includes historical read-only issuance recovery, not an execution grant. SOURCE_ONLY.'
    for name, value in [('dev/planning/编号登记-v1.0.json', registry), ('dev/src/api/internal/http/routes.json', routes), ('docs/白皮书/contracts/openapi-control-v3.0.json', api)]:
        dump(name, value)
    return {'planned_control_operations': len(registry['operations']), 'registered_control_schemas': len(api['components']['schemas']),
            'platform_tables': len(registry['tables']), 'control_http_operations': len(routes['operations']),
            'native_sdk_data_plane_operations': 3, 'local_buyer_sdk_operations': 3}


def inventory():
    definitions = []
    for source in TESTS:
        raw = (ROOT / source).read_text(encoding='utf-8')
        for name in re.findall(r'^func (Test\w+)\(', raw, re.M):
            # Three pre-existing CLI definitions belong to BC, not new BR work.
            if source.endswith('/buyer_test.go') and not name.startswith('TestBuyerRecoveryCLI'):
                continue
            definitions.append({'id': f'BR-T{len(definitions) + 1:03d}', 'name': name, 'source': source,
                                'native_build_tag': raw.startswith('//go:build p11_sodium &&'), 'status': 'SOURCE_ONLY_NOT_EXECUTED'})
    return definitions


ANNEX_BODY = '''# 买方原签发与中断读取恢复源码

2026-12-01，R026 BR-001—050 / IMP-R026-180—187。**SOURCE_ONLY：未编译、未运行测试、未执行迁移或原生密码/模型/设备。** 本次仍是同一全量代码阶段，全部56任务222子项保留，源码保存不构成整轮交付。

## 问题与实际源码链路

平台已签发但买方未收到响应时，不能通过创建新订单或新的模型执行解决。原`GET execution`的当前执行期限与历史恢复目的不同。本次增加独立只读凭证，把已冻结024表中的首版签名与原manifest取回；买方验证独立pin和原输入后只恢复原命令日志，不恢复执行权。

原输出接收中断时，恢复已有INBOUND意图和同一文件：从源offset=0逐字节核对已存全部前缀，之后追加余下密文，完整复核原签名、结构、长度、摘要及EOF后才标READY。不会重启OUTBOUND加密、换流密钥或产生新的任务。

本机已进入READING而没有持久回执时，普通SDK继续返回中断。买方须明确选择原命令、原输出hash、预定回执号和当前恢复revision。核原缓存与远端后，采用已存在的同原签名回执，或持久保存一次读取授权，再进行完整私有消费。回执先保存，再发送原POST；该流程不调用模型。

## 模块分工

| 模块，相对dev/src/ | 责任 |
|---|---|
| client/protocol/blindexecution/evidence.go | 独立历史profile、严格false标志、首版签名/原批准验证及稳定摘要 |
| internal/blindtransfer/execution_evidence.go | 原当前身份、冻结订单授权、024既有首版签名/manifest只读查询 |
| api/internal/http/blind_execution.go、routes.go/json | INT-138实际HTTP处理与原Service接线 |
| client/blindbuyer/issuance_recovery.go | SDK先查原记录、未知签发恢复及只读恢复命令 |
| client/crypto-gateway/ciphercustody/resume_inbound.go | 同原入站意图/文件的完整前缀比较与有界追加 |
| client/node/cipher_custody.go、client/crypto-gateway/custody.go | 原OS根文件操作、公开钥授权与原托管恢复接线 |
| client/blindbuyer/read_recovery.go、store.go | 版本化明确决定、追加审计、同原回执采用及一次完整私有重读 |
| client/blindbuyer/receive.go、types.go | 原输出恢复、签名先保存、精确远端比对与安全状态 |
| client/cmd/p11-node/buyer.go | 原父所有者下的两项恢复命令及七CLI总入口 |

## INT-138与历史凭证

实际路径为`GET /v1/p11/blind-calls/{call_id}/execution/evidence`，权威OpenAPI相对路径不含`/v1/p11`。原买方会话或原设备证明、当前身份及`cipher:transfer`仍必须满足；普通SDK key不适用。无query或请求正文。404说明尚无原签发；429/409/服务暂不可用保持待定，不以404自动清空原日志。

返回`P11_E2E_EXECUTION_EVIDENCE_1`、原call/lease/issuer、观察state、原首版signed lease及manifest，`execution_permitted=false`和`action=HISTORICAL_METADATA_ONLY`必填。首版revision严格为1，按原issued时刻核验pin/批准与原上下文。`Historical`不提供可提交给执行器的Verified出口。观察到的state用于说明，不参与稳定原身份摘要。

查询可在原计算过期、实际清理或资金资格变化后读取原元数据；沿原身份和锁序读取，不创建资源锁、预算、签名、任务或事件。它不允许重新读取已失效的私有密文，不延长原密文/key期限，不恢复计算授权。旧平台001—026双份SQL/source、端侧DDL/source及固定JCS源码和许可证均不修改，无新迁移。

## 本机日志与恢复状态

| 原状态 | 明确动作 | 保存状态及后果 |
|---|---|---|
| ISSUING，无本机lease | 普通SDK先查原凭证；只有不存在时可继续原幂等issue | 查到首版则保存同原lease/manifest/evidence hash，进入WAITING |
| ISSUING，无原凭证 | buyer-recover-issuance | 只读返回待定，不能POST或创造租约 |
| INBOUND/INTERRUPTED | 同原descriptor/manifest和完整原源流 | 核全部前缀→持久WRITING→追加→完整opaque检查→同ID READY |
| INBOUND缓存已READY | 接收重试 | 只核同原文件，不读新source，不新加密 |
| READING，无持久签名 | 普通SDK重试 | 保留中断，不能自动重签 |
| READING，无持久签名 | 明确原revision/回执/manifest/决定 | 追加不可改审计→READ_AUTHORIZED→READING→持久RECEIPT_PENDING→原POST |
| READING，远端已有同原签名 | 同样明确决定且当前完整验证 | 保存相同原回执→RECEIPT_RECORDED，无新签名/POST |
| RECEIPT_PENDING | buyer-resume-receipt或已授权恢复重放 | 仅发送原回执/原POST key/原正文，精确核对原delivery/context/manifest |
| 再次中断的READING | 原恢复键重放 | 不再打开一次读；需新明确决定及下一个revision，最多8次 |

状态输出新增`planned_receipt_id`、`original_output_manifest_hash`和`read_recovery_revision`。预定回执号不是已生成签名；已签回执字段仍仅在持久保存后出现。审计包含原恢复请求、授权时刻、完整观察view的摘要和是否采用原回执，不含prompt、输出文本或账户凭据。

## 七CLI的使用逻辑

先按BC方案初始化原Node、endpoint keys、cipher custody与独立买卖双方信任，再创建本机凭据和固定原C2C route。原五项`buyer-new-key / buyer-init / buyer-status / buyer-run / buyer-resume-receipt`保留，新增以下两项。均使用显式`--state`原目录；JSON通过标准输入，账户授权只在进程内存在，不放命令行、日志或配置。

`buyer-recover-issuance`输入结构为`{"command_id":"<原命令>","account_authorization":<原WEB或MINIAPP授权>}`。它只恢复首版元数据；随后普通SDK须使用同原Idempotency-Key和正文继续读取已有任务。

`buyer-recover-read`输入结构如下，所有值取自原`buyer-status`，必须由买方明确决定。此示意不是可直接执行的账户配置，也未运行。

```json
{
  "original_recovery_request": {
    "profile_id": "P11_BUYER_UNPUBLISHED_READ_RECOVERY_1",
    "command_id": "<原command_id>",
    "recovery_key": "<本次稳定恢复键>",
    "expected_read_recovery_revision": "0",
    "expected_output_manifest_hash": "<原64位小写hex摘要>",
    "expected_receipt_id": "<planned_receipt_id>",
    "decision": "RETRY_UNPUBLISHED_ORIGINAL_READ"
  },
  "account_authorization": {
    "client_type": "MINIAPP",
    "token": "<原有效买方会话token，非p11b/p11k/p11d凭据>"
  }
}
```

使用WEB会话时，`client_type`为`WEB`，`token`为原会话值，同时按原规则提供精确`origin`和`csrf_token`；MINIAPP不携带这两个字段。新恢复命令成功输出安全状态；失败仅固定诊断，保留原键、正文、日志和密文。重新读取只产生原读取完毕主张；不能证明SDK调用进程收妥、用户业务接受、可信token用量或资金可结算。

## 资源边界与关闭

前缀核对用两个64KiB缓冲，追加用一个64KiB缓冲；前缀函数返回后释放，不缓存完整密文/明文。恢复期间同原意图只有一个owner，原quota保留，不新占GPU或加载模型。source与原文件受同截止/取消约束，提前关闭解除读取，并在owner结束前等待关闭完成。原节点父所有者、原密钥/peer撤权和现有有限并发边界保持。

原非空文件消失、替换、尺寸与登记不一致、未知文件、丢失OS主密钥、过期原钥/密文均拒绝；不自动修复。登记0字节的原意图只可排他创建已分配的同原文件名。完整opaque校验只证明原公开签名密文结构，私有AEAD/FINAL/END/EOF和协议成功仍由完整消费者负责。

## 未验证与剩余范围

新增测试定义仅是源码：公开协议、元数据日志、原SQL身份/资金变化/清理后查询、入站托管边界、CLI输入和6项原生密码组合。组合里的平台为替身，崩溃边界为构造日志快照，不是实际崩溃/GPU/模型/手机/资金证据。未编译、未加载原生密码ABI、未执行SQL、未新增截图/录像/GIF。

仍需完成OUTBOUND中断/未知替换与丢钥明确恢复、提供方未预先RECEIVE的过期租约和孤进程清理、可信配对/批准更新UI/LAN、LMA/JNI/媒体、独立可信usage/业务接受、LOCAL_SEGMENTED_1/全局4MiB背压/跨owner容量预留及全56/222其他生产接线和测试源码。DEV55延后，DEV32无真实证明关闭；不启动本地虚拟化或子代理。全部生产代码完成后才统一编译测试，当前目标保持ACTIVE。
'''


def main():
    counts = register()
    tests = inventory()
    native = sum(t['native_build_tag'] for t in tests)
    remaining = ['OUTBOUND加密中断、未知替换/文件与丢钥的明确恢复',
                 '提供方过期未RECEIVE/孤进程实际停止清理', '可信配对/批准更新UI/LAN',
                 'LMA/JNI与ComfyUI媒体全链', '独立可信usage/正式业务接受及真实渠道结算',
                 'LOCAL_SEGMENTED_1/全局4MiB背压和跨owner容量预留', '全部其余56任务222子项生产接线及测试源码后集中验证']
    text = ('BR新增原首版签发只读证据/INT-138、未知与过期签发原日志恢复、同原INBOUND文件完整前缀比较后续传、'
            'READING中断的明确版本化决定/追加审计/采用同原签名或一次完整私有重读，以及原父所有者下七CLI源码。'
            f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径；无新SQL/DDL。"
            '历史证明不恢复执行权；普通SDK不自动重开READING，出站加密中断仍关闭；读完不是业务接受/可信计量/资金释放。'
            '全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
    integration = {'status': 'SOURCE_ONLY_UNVERIFIED', 'requirements': 'BR001—050', 'annex': ANNEX, 'source_contract': CONTRACT,
                   'historical_original_issuance_read_and_sdk_adoption_source_wired': True,
                   'same_original_inbound_cipher_prefix_resume_source_wired': True,
                   'explicit_unpublished_read_recovery_and_original_receipt_adoption_source_wired': True,
                   'outbound_cipher_restart_allowed': False, 'read_receipt_is_business_acceptance': False,
                   'full_scope_complete': False, 'real_crash_model_device_payment_verified': False,
                   'compiled_or_executed': False, 'new_media_captured': False, 'full_development_round_complete': False,
                   'test_definition_count': len(tests), 'native_test_definition_count': native, 'remaining': remaining, **counts}
    dump(CONTRACT, {'profile_id': 'P11_BUYER_ORIGINAL_RECOVERY_SOURCE_1', 'authority': ANNEX, 'source_refs': REFS,
                    'development_policy': 'dev/开发轮次执行规则.md',
                    'control_operation': {'id': 'INT-138', 'operation_id': OPERATION, 'method': 'GET', 'path': PATH},
                    'historical_profile': 'P11_E2E_EXECUTION_EVIDENCE_1', 'execution_permitted': False,
                    'read_recovery_profile': 'P11_BUYER_UNPUBLISHED_READ_RECOVERY_1', 'maximum_read_recoveries': 8,
                    'cli_commands_added': ['buyer-recover-issuance', 'buyer-recover-read'], 'buyer_cli_command_count': 7,
                    'requirements': [{'id': f'BR-{i:03d}', 'title': title, 'constraint': constraint, 'status': 'SOURCE_ONLY_UNVERIFIED'}
                                     for i, (title, constraint) in enumerate(REQ, 1)], 'tests': tests, **integration})
    plan = load('dev/progress/code-first-plan.json')
    stage = load('dev/progress/R026-code-stage.json')
    status = load('dev/progress/implementation-status.json')
    for value in [plan, stage, status]:
        value['buyer_original_recovery_integration'] = deepcopy(integration)
        value['latest_source_notice'] = text
    for task in plan['tasks']:
        if task['id'] in TASKS:
            task['code_status'] = 'IN_PROGRESS'
            task['buyer_original_recovery_source_limit'] = text
            for step in task['steps']:
                step['implementation_refs'] = sorted(set(step.get('implementation_refs', []) + REFS))
    for task in status['tasks']:
        if task['id'] in TASKS:
            task['implementation_status'] = 'IN_PROGRESS'
            task['buyer_original_recovery_source_limit'] = text
            task['current_source_refs'] = sorted(set(task.get('current_source_refs', []) + REFS))
            task['current_validation_status'] = 'NOT_EXECUTED'
    status['goal_status'] = 'ACTIVE'
    status['activity_source'] = '2026-12-01 CODE_FIRST：BR001—050 / IMP180—187；' + text
    for number, title, state in ITEMS:
        entry = {'id': 'IMP-R026-' + number, 'title': title, 'status': state}
        stage['implemented_items'] = [i for i in stage['implemented_items'] if i['id'] != entry['id']] + [entry]
    stage.update({'complete': False, 'validation_started_after_user_policy': False, 'tasks': deepcopy(status['tasks']),
                  'buyer_original_recovery_test_definitions': {'tests': tests, 'ids': [t['id'] for t in tests], 'status': 'SOURCE_ONLY_NOT_EXECUTED'}})
    stage['source_files'] = sorted(set(stage.get('source_files', []) + REFS))
    for name, value in [('dev/progress/code-first-plan.json', plan), ('dev/progress/R026-code-stage.json', stage), ('dev/progress/implementation-status.json', status)]:
        dump(name, value)
    lines = ['# R026 全量代码阶段进展', '', '**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。180—187仅源码保存，不是整轮完成。', '',
             '| 编号 | 已写内容 | 实际状态 |', '|---|---|---|']
    lines += [f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
    lines += ['', text, '', f'本次{len(tests)}项BR测试定义含{native}项native组合，全部未编译运行；无SQL/迁移或新截图录像。', '',
              '实施状态：' + '；'.join(f'{k} {v}' for k, v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items())) + '；222子项均未验收。', '',
              '| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |', '|---|---|---|---|']
    current = {t['id']: t for t in status['tasks']}
    for task in plan['tasks']:
        t = current[task['id']]
        lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
    write('dev/progress/R026-全量代码阶段进展.md', '\n'.join(lines) + '\n')
    lines = ['# 全量代码优先实施清单', '', text, '', '执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。', '',
             '| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |', '|---|---|---|---|---|']
    for task in plan['tasks']:
        for step in task['steps']:
            lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
    write('dev/全量代码优先实施清单.md', '\n'.join(lines) + '\n')
    zh = f'R026新增[BR-001—050]({ANNEX})：{text} 本次{len(tests)}项新测试定义含{native}项native组合，均未编译运行；构造日志/替身不证明真实崩溃、模型或资金，无新截图/录屏。'
    en = (f'R026 adds [BR-001–050]({ANNEX}): read-only retained revision-one issuance evidence (INT-138), original buyer journal recovery after an unknown or expired response, bounded prefix-verified resume of the same INBOUND ciphertext file, and explicit versioned recovery of an interrupted unpublished read. '
          'Historical evidence grants no execution permission. Ordinary SDK retries keep READING closed; a bounded explicit decision adopts the same existing signed receipt or authorizes one complete original private read, durably saves its receipt before the original POST, and retains all original order/device/ciphertext/receipt identities. '
          'Use buyer-status to obtain the original command/output hash/planned receipt/recovery revision, then buyer-recover-issuance for metadata only or buyer-recover-read with the explicit original recovery request. Together with the five existing entries there are seven buyer CLI commands. Account authorization stays in process; retain the same SDK key/body for any subsequent response retry. '
          f'{len(tests)} new test definitions including {native} native compositions remain uncompiled/unexecuted. Synthetic platform replies and constructed crash snapshots prove neither real crashes nor model/device/payment behavior. '
          f"Current source counts: {counts['planned_control_operations']} planned controls / {counts['registered_control_schemas']} schemas / {counts['platform_tables']} platform tables / {counts['control_http_operations']} control HTTP handlers, plus three platform SDK and three local SDK paths. No SQL/DDL, migration or new media. "
          'OUTBOUND encryption restart remains closed. Unknown file/key recovery, provider orphan stopping, trusted pairing/approval UI/LAN, JNI/media, independent usage/business acceptance/settlement, global flow/capacity and all 56 tasks/222 steps remain open. The same CODE_FIRST round is incomplete; batch validation waits for all production and test source.')
    for name, content in [('dev/repository/README.zh-CN.md.in', zh), ('dev/repository/README.en.md.in', en)]:
        section(name, content)
        body = (ROOT / name).read_text(encoding='utf-8')
        body = re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n', '\n', body, flags=re.S)
        body = body.replace('以上 BC 说明', '以上 BR 说明').replace('The BC notice above', 'The BR notice above')
        title, rest = re.sub(r'\n{3,}', '\n\n', body).split('\n', 1)
        write(name, title + '\n\n<!-- R026-BR-CURRENT -->\n' + content + '\n<!-- /R026-BR-CURRENT -->\n' + rest)
    for name, content in [('CHANGELOG.zh-CN.md', zh), ('CHANGELOG.md', en)]:
        body = (ROOT / name).read_text(encoding='utf-8')
        body = re.sub(r'(?m)^- R026(?:新增| adds )\[BR-001[—–]050\].*\n', '', body)
        title, rest = body.split('\n', 1)
        write(name, title + '\n\n- ' + content + '\n' + rest)
    for name in ['dev/repository/USAGE.md', 'dev/repository/SYSTEM_DESIGN.md', 'dev/progress/README.md']:
        section(name, zh.replace('(docs/', '(../../docs/') + '\n\n' + en.replace('(docs/', '(../../docs/'))
    for name in ['docs/技术开发/00-技术文档导航与实施基线.md', 'docs/技术开发/08-端到端加密协议与密钥实现设计.md']:
        section(name, zh.replace('(docs/技术开发/', '('))
    for name, prefix in [('dev/src/client/README.md', '(../../../docs/'), ('dev/src/client/node/README.md', '(../../../../docs/'),
                         ('dev/src/client/crypto-gateway/README.md', '(../../../../docs/'), ('dev/src/client/blindbuyer/README.md', '(../../../../docs/'),
                         ('dev/src/client/crypto-gateway/ciphercustody/README.md', '(../../../../../docs/'),
                         ('dev/src/client/protocol/blindexecution/README.md', '(../../../../../docs/'),
                         ('dev/src/internal/blindtransfer/README.md', '(../../../../docs/')]:
        section(name, zh.replace('(docs/', prefix) + '\n\n' + en.replace('(docs/', prefix))
    for name in ['AGENTS.md', 'dev/AGENTS.md']:
        section(name, zh.replace('(docs/', '(../docs/' if name.startswith('dev/') else '(docs/') + '\n\n最新唯一增量整理器为' + TOOL +
                '；禁止重跑旧BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖当前BR状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—026平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加027+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
    write(ANNEX, ANNEX_BODY)
    section(ANNEX, '| 编号 | 项目 | 源码约束 |\n|---|---|---|\n' +
            '\n'.join(f'| BR-{i:03d} | {title} | {constraint} |' for i, (title, constraint) in enumerate(REQ, 1)) +
            '\n\n| 测试编号 | 定义 | 源码 | Native | 状态 |\n|---|---|---|---|---|\n' +
            '\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))
    name = 'scripts/技术开发数据.py'
    body = (ROOT / name).read_text(encoding='utf-8')
    body = body.replace('getOriginalBlindExecution reserveOriginalBlindDelivery', 'getOriginalBlindExecution getOriginalBlindExecutionEvidence reserveOriginalBlindDelivery')
    if "'buyer_original_recovery_source':" not in body:
        body = body.replace("      'unproven_capabilities':", "      'buyer_original_recovery_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'" + ANNEX +
                            "','source_contract':'" + CONTRACT + "','original_issuance_inbound_cipher_explicit_read_recovery_source_wired':True,'full_scope_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':", 1)
    write(name, body)
    print(json.dumps({'source_document_generation': 'BR001—050 / IMP180—187', 'unexecuted_test_definitions': len(tests),
                      'native_test_definitions': native, 'requirement_rows': len(REQ), **counts,
                      'compiler_test_validator_migration_runtime': 'NOT_RUN', 'all_tasks_open': len(plan['tasks']),
                      'all_steps_open': sum(len(t['steps']) for t in plan['tasks'])}, ensure_ascii=False))


if __name__ == '__main__':
    main()
