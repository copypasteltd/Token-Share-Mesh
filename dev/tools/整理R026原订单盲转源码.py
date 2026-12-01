"""BT source/document authoring. Never run a compiler, validator or runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]
ANNEX = 'docs/技术开发/附录-原订单密文授权与无钥转发源码.md'
CONTRACT = 'docs/技术开发/contracts/original-blind-transfer-source-v1.json'
TOOL = 'dev/tools/整理R026原订单盲转源码.py'
MIGRATION = '023_original_blind_transfer.sql'
MARKER = '## R026 BT-001—050 原订单密文授权与无钥转发 / Original order blind transfer source'
OPERATIONS = [
 ('prepareOriginalBlindCall','POST','/orders/{order_id}/blind-calls'),
 ('getOriginalBlindCall','GET','/blind-calls/{call_id}'),
 ('authorizeOriginalBlindObject','POST','/blind-calls/{call_id}/objects'),
 ('getOriginalBlindObject','GET','/blind-calls/{call_id}/objects/{object_id}'),
 ('beginOriginalBlindObject','POST','/blind-calls/{call_id}/objects/{object_id}/begin'),
 ('putOriginalBlindChunk','POST','/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}'),
 ('getOriginalBlindChunk','GET','/blind-calls/{call_id}/objects/{object_id}/chunks/{cipher_chunk_index}'),
 ('sealOriginalBlindObject','POST','/blind-calls/{call_id}/objects/{object_id}/seal'),
 ('revokeOriginalBlindCall','POST','/blind-calls/{call_id}/revoke')]
SCHEMAS = ['OriginalBlind'+v for v in ['Context','Manifest','Prepare','ObjectRequest','Limits','Object','Call','Begin','Chunk','Seal','Revocation','RevocationResult']]
TABLES = {'blind_calls':'DATA-087','blind_objects':'DATA-088','blind_chunks':'DATA-089'}
TESTS = ['dev/src/shared/cipherwire/opaque_test.go','dev/src/shared/blindwire/types_test.go',
         'dev/src/internal/blindtransfer/types_test.go','dev/src/tests/integration/blind_transfer_test.go',
         'dev/src/api/tests/blind_transfer_http_test.go','dev/src/client/protocol/cipherstream/public_wire_native_test.go']
REFS = [ANNEX,CONTRACT,TOOL,'dev/tools/抽取R026公开密文格式.py','dev/开发轮次执行规则.md',
 'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json',
 'docs/白皮书/contracts/openapi-control-v3.0.json','docs/技术开发/database/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v23.json',
 'dev/src/internal/endpointregistry/binding.go','dev/src/internal/identity/sessions.go',
 'dev/src/internal/dispatch/device/auth.go','dev/src/internal/testsupport/cipher_object.go',
 'dev/src/tests/integration/core_test.go','dev/src/tests/integration/machine_payment_test.go',
 'dev/src/api/internal/http/server.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json',
 'dev/src/api/internal/http/blind_transfer.go','dev/src/api/cmd/p11-api/main.go','dev/src/api/cmd/p11-api/blind_transfer.go']+TESTS
for package in ['shared/cipherwire','shared/blindwire','internal/blindtransfer','client/protocol/cipherstream']:
    REFS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT/'dev/src'/package).rglob('*')) if p.suffix in ('.go','.md')]
REFS = sorted(set(REFS))
TASKS = {'DEV-02','DEV-03','DEV-10','DEV-12','DEV-15','DEV-17','DEV-29','DEV-30','DEV-31','DEV-51','DEV-53','DEV-54'}
ITEMS = [
 ('143','原签名密文格式公共隔离源码','BT001—008：公共Context/Header/Manifest、帧与无钥验签；端侧别名/包装沿原字节，未编译运行'),
 ('144','原盲转调用与三表前向约束源码','BT009—017：023/DATA087—089、原JOB/attempt/资金/预算成对绑定和不可改密文；未迁移'),
 ('145','当前原订单准备与预算预留源码','BT018—027：真实会话/设备、原双方指定公钥、当前资金/冻结费率/资格、原client_call恢复；不发执行租约'),
 ('146','原密文分块补传及撤销清理源码','BT028—039：原清单/32KiB块/32块窗口/256MiB配额、完整opaque检查、原字节查询与清理；不证明AEAD/END'),
 ('147','九HTTP与同库原生宿主接线源码','BT040—045：INT122—130、真实scope/CSRF/设备证明、独立块索引/有界响应/维护取消join；OUTPUT无E2E租约关闭'),
 ('148','原订单隔离和密文恢复测试源码','BT046—048：公共结构/原生SQL/HTTP/两项native组合定义；全部未编译、未运行'),
 ('149','BT契约与中英全量待办同步','BT049—050：50约束/编号/接口/双语说明及完整56任务222子项；非开发轮完成')]
REQUIREMENTS = [
 ('格式隔离','shared/cipherwire无vault/sodium ABI/解密/推理依赖'),
 ('原签名字节','原Context/Header/Manifest字段、JCS、签名域和摘要不改变'),
 ('原端侧兼容','公开类型别名及函数包装；私有流密钥/AEAD/记录状态机留端侧'),
 ('固定算法','固定Suite/24字节header/32字节key/48字节sealed额外长度；无替代算法'),
 ('公开完整检查','原header签名、外部连续sequence、长度/总字节/清单签名与实际EOF'),
 ('结构证明边界','Opaque READY不证明私有记录类型、AEAD/END、prompt语义或usage'),
 ('用途边界','INPUT/OUTPUT/CONTROL及方向、原双方结果钥/原期限保留'),
 ('计数与时间','规范十进制字符串与UTC时间；正文/秘密/明文hash无字段'),
 ('新增数据编号','023前向三表DATA087—089，原001—022字节冻结'),
 ('独立调用档位','blind_call_id成对绑定原JOB与P11_BLIND_CALL_1，旧历史不自动取得授权'),
 ('原主体','原buyer/seller/order/contract/payment/funding均固定'),
 ('原执行元数据','原attempt/device/capability/resource/fence/环境固定，资源generation尚未授予'),
 ('预算原子性','原JOB预算和准备同事务；未确认结果沿原请求恢复'),
 ('不可变历史','原call/context/manifest/块不得替换；终态不得复活'),
 ('结构配对','原JOB/attempt/资金/预算延期成对闭合；明文T1guards保持'),
 ('摘要与边界','SQL只核原公开字节SHA/块大小与READY完整块形态；签名仍由应用核验'),
 ('内容清理','清理仅删密文块，原元数据和预算义务留存'),
 ('真实调用主体','创建只允许真实当前BUYER会话；服务不接受SDK API key'),
 ('原提供方','提供侧只接受原设备签名凭据；卖家账户会话不替代设备'),
 ('当前角色','每次操作重查当前角色/会话/设备状态；旧幂等回包不能绕过'),
 ('当前资金','fundguard.CurrentTx每次重查原分配、付款、退款、审批与当前双方'),
 ('原合约能力','沿原listing revision/能力/环境/型号组合资格；不得换卖家或降隐私'),
 ('原公钥','指定buyer/seller recipient与bundle hash；独立信任仍由客户端确认'),
 ('退休与撤销','新调用只用ACTIVE；已绑定调用可明确沿原RETIRED；REVOKED/过期关闭'),
 ('冻结价格','按原M token输入/输出上限及有理费率计算最坏费用'),
 ('范围性准备','只预留预算、PREPARED attempt及INPUT元数据；不锁GPU或发执行权'),
 ('原client_call','长期唯一client_call_id支持换HTTP键查询原调用；元数据变更冲突'),
 ('签名清单先行','Begin先验原发送者清单、密文长度与期限后保留配额'),
 ('原清单恢复','清单只绑定一次；未知不生成新cipher/stream/epoch'),
 ('有界分块','每块32768字节、规范base64url、总数最多2112，首尾长度精确'),
 ('有界重排','最多领先first_missing 31块；只补缺块，状态返回最早缺块'),
 ('原字节重放','同index必须实际密文及摘要都相同，已有块不可重写'),
 ('完整对象屏障','所有块齐备且InspectOpaque成功才READY；部分密文不得读取'),
 ('逐块读取','SQL逐块流式完整检查，不聚合整个对象到内存'),
 ('当前读取','READY原块读取每次仍校验原调用资格、原索引与实际原字节'),
 ('容量限制','每买家最多4 ACTIVE调用、上传/READY密文合计256MiB；每call最多4对象'),
 ('固定原期限','INPUT/CONTROL最长10分钟并裁到原期限和双方钥有效期；不自动延长'),
 ('撤回权限','原参与者可撤回密文，不要求当前资金或内容钥仍可用'),
 ('原生清理','原生宿主15秒有界清理、每批最多32，取消后join；不释放GPU/预算'),
 ('九项接口','INT122—130显式登记/实际handler/同库composition'),
 ('设备和会话安全','cipher:transfer；Cookie写入须原Origin/CSRF，设备使用原签名nonce'),
 ('独立块路径','cipher_chunk_index 0—2111；旧结果chunk_index 0—1023不扩容'),
 ('有界JSON','64KiB请求/响应；只允许确切字段/路径，不接自由URL或额外query'),
 ('输出资格关闭','OUTPUT要求原delivery及P11_E2E_TEXT_ADMISSION_1；该issuer/Host未齐备时关闭'),
 ('执行政策','local_policy_id只绑定声明；实际Host必须独立检查有效本地政策和物理门闩'),
 ('公共测试源码','结构、签名、错方/错context、截断、超界、原帧测试定义未执行'),
 ('SQL/HTTP测试源码','原资金/预算、原号、不可变、角色/设备/CSRF、缺块恢复定义未执行'),
 ('Native边界源码','独立native定义核原格式与私有解密边界；未加载实际库'),
 ('完整未收口范围','全部56任务222子项保留，原私有SDK/Host/JNI/媒体/计量/签收未验收'),
 ('同一代码轮次','CODE_FIRST不拆轮；全部生产接线和测试源码齐备后集中验证；DEV55延后/DEV32无证关闭')]


def load(name): return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
    p=ROOT/name; p.parent.mkdir(parents=True,exist_ok=True)
    ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n'
    p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value): write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,marker,content):
    p=ROOT/name;body=p.read_text(encoding='utf-8') if p.exists() else ''
    if marker in body:
        start=body.index(marker);end=body.find('\n## ',start+len(marker));body=body[:start].rstrip()+('\n\n'+body[end+1:] if end>=0 else '')
    write(name,body.rstrip()+'\n\n'+marker+'\n\n'+content.strip()+'\n')


def register_source():
    spec=importlib.util.spec_from_file_location('bt_contract_authoring',ROOT/'scripts/白皮书契约数据.py')
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    canonical=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json')
    for name in SCHEMAS: api['components']['schemas'][name]=deepcopy(canonical['components']['schemas'][name])
    registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
    for number,(operation,method,path) in enumerate(OPERATIONS,122):
        code=f'INT-{number:03d}'
        if operation in registry['operations'] and registry['operations'][operation]!=code: raise ValueError('Preserve existing operation numbering')
        registry['operations'][operation]=code;api['paths'].setdefault(path,{})[method.lower()]=deepcopy(canonical['paths'][path][method.lower()])
        item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False}
        existing=next((r for r in routes['operations'] if r['operation_id']==operation),None)
        if existing is not None and existing!=item: raise ValueError('Preserve existing route registration')
        if existing is None: routes['operations'].append(item)
    for table,code in TABLES.items():
        if table in registry['tables'] and registry['tables'][table]!=code: raise ValueError('Preserve existing table numbering')
        registry['tables'][table]=code
    routes['scope']='90 explicit original control/content/public-directory/blind-transfer source registrations. No private E2E execution lease/Host completion is implied. SOURCE_ONLY.'
    for name,value in [('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes),('docs/白皮书/contracts/openapi-control-v3.0.json',api)]: dump(name,value)
    raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
    if target.exists() and target.read_bytes()!=raw: raise ValueError('023 is now registered; append 024+ instead')
    if not target.exists(): target.write_bytes(raw)
    digest=hashlib.sha256(raw).hexdigest()
    migration={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'023 original order blind cipher transport; SOURCE_ONLY, unapplied; native plaintext guards retained'}
    name='dev/src/internal/persistence/migrations/source-v23.json'
    if (ROOT/name).exists() and load(name)!=migration: raise ValueError('Preserve registered 023 metadata')
    if not (ROOT/name).exists(): dump(name,migration)
    name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
    body=body.replace('endpoint_public_bundles endpoint_public_key_claims"','endpoint_public_bundles endpoint_public_key_claims blind_calls blind_objects blind_chunks"')
    body=body.replace('30:"registerEnvelope"','30:"registerEnvelope prepareOriginalBlindCall getOriginalBlindCall beginOriginalBlindObject putOriginalBlindChunk sealOriginalBlindObject"')
    body=body.replace('31:"createCipherChannel"','31:"createCipherChannel authorizeOriginalBlindObject getOriginalBlindObject getOriginalBlindChunk revokeOriginalBlindCall"')
    if "'original_blind_transfer_source':" not in body:
        body=body.replace("      'unproven_capabilities':", "      'original_blind_transfer_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','forward_source':'"+MIGRATION+"','migration_executed':False,'original_funded_call_and_blind_cipher_transport_source_wired':True,'private_execution_sdk_host_jni_complete':False,'compiled_or_executed':False},\n      'unproven_capabilities':",1)
    write(name,body)
    name='dev/src/tests/integration/core_test.go';write(name,(ROOT/name).read_text(encoding='utf-8').replace('tables != 86 {','tables != 89 {'))
    return migration,{'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3}


def inventory():
    tests=[]
    for source in TESTS:
        raw=(ROOT/source).read_text(encoding='utf-8')
        for name in re.findall(r'^func (Test\w+)\(',raw,re.M): tests.append({'id':f'BT-T{len(tests)+1:03d}','name':name,'source':source,'native_build_tag':raw.startswith('//go:build p11_sodium &&'),'status':'SOURCE_ONLY_NOT_EXECUTED'})
    return tests


def describe(counts):
    return ('BT新增公开密文格式隔离、原C2C资金/预算与指定双方公钥的原调用准备、原签名清单/32KiB原密文分块/32块窗口补传、'
        '逐块完整opaque检查/原字节读取/撤回与原生有界清理、九HTTP及同DB实际宿主源码。'
        f"023/DATA087—089仅源；当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}平台表/{counts['control_http_operations']}控制HTTP及3个既有SDK入口。"
        'READY只证明原签名密文结构；不授予GPU/执行/私有END/签收/可信usage，不释放原预算。OUTPUT因独立E2E租约/Host未齐备关闭。'
        '实际E2E资源租约和私有推理/SDK受控入口/独立信任配对UI/JNI/媒体、LOCAL_SEGMENTED_1、全局4MiB流控重排、'
        '原签收和独立计量、过期丢钥与未知文件显式恢复/真实资格及全部56/222其余生产接线仍待。'
        '同一R026所有代码与测试源码齐备后集中验证；本次不是开发轮完成。')


def documentation(tests,counts,text):
    zh='R026新增[BT-001—050]('+ANNEX+')：'+text+f' 本次{len(tests)}项测试定义含2项native组合，全部未编译运行；没有新截图/录屏。'
    en=('R026 adds [BT-001–050]('+ANNEX+'): public-only original cipher wire verification, current funded C2C call preparation and frozen worst-case budget reservation, original signed manifest/32KiB immutable chunks/a 32-chunk retry window, streaming opaque inspection, original-byte reads, revocation/expiry cleanup and nine same-store native HTTP registrations. '
        f"023/DATA087–089 are unapplied source: {counts['planned_control_operations']} planned operations/{counts['registered_control_schemas']} schemas/{counts['platform_tables']} tables/{counts['control_http_operations']} control HTTP and three existing SDK entries. "
        f'{len(tests)} new test definitions including two native compositions are uncompiled and unexecuted; no new media. '
        'Transport READY establishes signed opaque structure only. It grants neither GPU/execution nor private END/acceptance/trusted usage and never releases budget. OUTPUT stays closed pending the separate E2E issuer/Host. '
        'Actual private execution/resource leases, local SDK entry, independently trusted pairing UI, JNI/media, LOCAL_SEGMENTED_1, global 4MiB flow/reorder, private receipts/independent metering, explicit lost/expired-key and orphan-file recovery and all other 56 tasks/222 steps remain open in the same CODE_FIRST round. This is not a completed round.')
    for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
        section(name,MARKER,content)
        body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S)
        body=body.replace('以上 ER 说明','以上 BT 说明').replace('The ER notice above','The BT notice above')
        title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-BT-CURRENT -->\n'+content+'\n<!-- /R026-BT-CURRENT -->\n'+rest)
    for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
        body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[BT-001[—–]050\].*\n','',body)
        title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
    for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:
        section(name,MARKER,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
    for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/08-端到端加密协议与密钥实现设计.md']:
        section(name,MARKER,zh.replace('(docs/技术开发/','('))
    for name in ['dev/src/client/README.md','dev/src/client/crypto-gateway/README.md','dev/src/client/node/README.md']:
        prefix='(../../../docs/' if name=='dev/src/client/README.md' else '(../../../../docs/'
        section(name,MARKER,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
    for name in ['AGENTS.md','dev/AGENTS.md']:
        section(name,MARKER,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+
          '\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧ER/IC/KE及此前整理器覆盖当前BT状态。遵守dev/开发轮次执行规则.md：'
          '同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。'
          '001—023平台双份SQL/source、已登记端侧DDL/source、固定JCS源和许可证原字节冻结，只追加024+。'
          '不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
    section(ANNEX,'## BT 编号需求约束索引','| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| BT-{i:03d} | {name} | {constraint} |' for i,(name,constraint) in enumerate(REQUIREMENTS,1)))
    section(ANNEX,'## BT 测试源码定义索引','| 编号 | 定义 | 源码 | Native tag | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['native_build_tag']} | 未编译/未运行 |" for t in tests))


def main():
    migration,counts=register_source();tests=inventory();text=describe(counts)
    integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'BT001—050','annex':ANNEX,'source_contract':CONTRACT,
      'original_funded_call_and_blind_cipher_transfer_source_wired':True,'nine_same_store_native_http_registrations_source_wired':True,
      'private_e2e_issuer_host_sdk_jni_complete':False,'output_execution_authorization_enabled':False,
      'opaque_readiness_proves_private_end_or_execution_or_usage':False,'migration_executed':False,'compiled_or_executed':False,
      'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),**counts,
      'remaining':['实际E2E资源/执行租约与Host私有推理、原SDK受控入口、原OUTPUT和私有签收','独立信任/本机配对UI/Android JNI和媒体/LOCAL_SEGMENTED_1',
       '全局4MiB背压与重排/独立计量/原业务接受与资金及真实资格','丢钥过期/未知文件残留显式恢复、实际固定库/物理机验证','全56任务222子项其余生产接线与测试源码完成后集中验证；DEV55延后/DEV32无证明关闭']}
    dump(CONTRACT,{'profile_id':'P11_ORIGINAL_BLIND_TRANSFER_SOURCE_1','authority':ANNEX,'source_refs':REFS,'source_migration':migration,
       'development_policy':'dev/开发轮次执行规则.md','requirements':[{'id':f'BT-{i:03d}','title':n,'constraint':c,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(n,c) in enumerate(REQUIREMENTS,1)],'tests':tests,**integration})
    plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
    for value in [plan,stage,status]:
        value['original_blind_transfer_integration']=deepcopy(integration)
        value['latest_source_notice']=text
    for task in plan['tasks']:
        if task['id'] in TASKS:
            task['code_status']='IN_PROGRESS';task['original_blind_transfer_source_limit']=text
            for step in task['steps']:
                step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
    for task in status['tasks']:
        if task['id'] in TASKS:
            task['implementation_status']='IN_PROGRESS';task['original_blind_transfer_source_limit']=text
            task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
    status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：BT001—050 / IMP143—149；'+text
    for number,title,state in ITEMS:
        entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
    stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),
        'original_blind_transfer_test_definitions':{'tests':tests,'ids':[t['id'] for t in tests],'status':'SOURCE_ONLY_NOT_EXECUTED'}})
    stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
    for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
    lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线和测试源码后集中验证。143—149仅源码保存，不是整轮完成。',
       '','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']
    lines += [f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
    lines += ['',text,'',f'本次{len(tests)}项BT测试定义含2项native组合，全部未编译运行。023未迁移；001—023双份SQL/source等固定字节保留。',
       '','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。',
       '','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|']
    current={t['id']:t for t in status['tasks']}
    for task in plan['tasks']:
        t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
    write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
    lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。',
      '','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
    for task in plan['tasks']:
        for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
    write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
    documentation(tests,counts,text)
    print(json.dumps({'source_document_generation':'BT001—050 / IMP143—149','unexecuted_test_definitions':len(tests),**counts,
       'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))


if __name__=='__main__':main()
