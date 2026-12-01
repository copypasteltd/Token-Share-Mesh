"""DS source/document authoring only. Never compile, test, validate or run product."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原订单争议与有限举证源码.md'
CONTRACT='docs/技术开发/contracts/original-order-disputes-source-v1.json'
TOOL='dev/tools/整理R026原订单争议源码.py'
MIGRATION='028_original_order_disputes.sql'
MARKER='## R026 DS-001—060 原订单争议与有限举证 / Original order disputes and limited disclosure source'
OPERATIONS=[('getDisputePolicy','GET','/dispute-policy'),('listOrderDisputes','GET','/orders/{order_id}/disputes'),
 ('listDisputeQueue','GET','/admin/disputes'),('claimDisputeReview','POST','/admin/disputes/{dispute_id}/claim'),
 ('replyDispute','POST','/disputes/{dispute_id}/statements'),('closeDispute','POST','/disputes/{dispute_id}/close'),
 ('createDisputeCopy','POST','/disputes/{dispute_id}/copies'),('readDisputeCopy','GET','/disputes/{dispute_id}/copies/{copy_id}/content'),
 ('confirmDisputeCopyRead','POST','/disputes/{dispute_id}/copies/{copy_id}/read-confirmations'),('revokeDisputeCopy','POST','/disputes/{dispute_id}/copies/{copy_id}/revocations'),
 ('getDisputeHistory','GET','/disputes/{dispute_id}/history'),('recoverDisputeCopy','POST','/disputes/{dispute_id}/copy-recoveries'),
 ('abandonDisputeCopy','POST','/disputes/{dispute_id}/copy-abandonments')]
ACTIVE=[('createDispute','POST','/disputes'),('getDispute','GET','/disputes/{dispute_id}'),('createAppeal','POST','/disputes/{dispute_id}/appeals'),
 ('recordDisputeDecision','POST','/admin/disputes/{dispute_id}/decisions')]+OPERATIONS
SCHEMAS=['DisputePolicy','DisputePolicyView','DisputeFact','DisputeFacts','DisputeStatementPreview','DisputeHold','DisputeCopy',
 'DisputeRefundRecommendation','DisputeDecision','DisputePage','DisputeVersionWrite','DisputeStatementWrite','DisputeCopyWrite',
 'DisputeCopyActionWrite','DisputeCopyRecoveryWrite','DisputeCopyAbandonWrite','DisputeCopyRecovery','DisputeCopyContent','DisputeHistoryEntry','DisputeHistoryPage',
 'Dispute','DisputeWrite','AppealWrite','DisputeDecisionWrite','Refund','RefundWrite','RefundReview']
TABLES=dict(zip(['dispute_contexts','dispute_statements','dispute_decisions','dispute_appeal_contexts','dispute_holds','dispute_copy_grants',
 'dispute_copy_reads','dispute_refund_recommendations','refund_application_dispute_links','dispute_actions','dispute_copy_abandonments'],[f'DATA-{i:03d}' for i in range(101,112)]))
TESTS=['dev/src/internal/disputes/types_test.go','dev/src/tests/integration/disputes_test.go','dev/src/api/tests/disputes_http_test.go',
 'dev/src/api/cmd/p11-api/disputes_test.go','dev/src/frontend/packages/core/tests/disputes.test.ts']
REFS=sorted(set([p.relative_to(ROOT).as_posix() for p in (ROOT/'dev/src/internal/disputes').glob('*.go')]+TESTS+[
 ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/source-v28.json','dev/src/api/internal/http/disputes.go','dev/src/api/internal/http/server.go','dev/src/api/internal/http/routes.go',
 'dev/src/api/internal/http/routes.json','dev/src/api/cmd/p11-api/disputes.go','dev/src/api/cmd/p11-api/main.go','dev/src/internal/identity/sessions.go',
 'dev/src/internal/payments/refund_application.go','dev/src/internal/payments/refund_application_store.go','dev/src/internal/payments/refund_dispute.go',
 'dev/src/frontend/packages/core/src/disputes.ts','dev/src/frontend/packages/core/src/refund.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts',
 'dev/src/web/src/disputes.tsx','dev/src/web/src/main.tsx','dev/src/web/src/refund.tsx','dev/src/web/src/styles.css',
 'dev/src/miniapp/src/components/disputes.tsx','dev/src/miniapp/src/components/refund.tsx','dev/src/miniapp/src/pages/order/index.tsx','dev/src/miniapp/src/app.css',
 'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json']))
TASKS={'DEV-01','DEV-02','DEV-03','DEV-10','DEV-14','DEV-39','DEV-45','DEV-46','DEV-48','DEV-49','DEV-50','DEV-51','DEV-53','DEV-54','DEV-56'}
ITEMS=[('196','原订单争议及已公布处理规则源码','原C2C双方、不可变合同/诉求/政策快照、一单一活动争议，双方追加说明；仅源码未验证'),
 ('197','独立审核与有限申诉源码','当前SUPPORT独立领取、元数据/选定副本边界、不同人复核、最多三轮政策上限与原版本历史；未运行'),
 ('198','原单有界暂缓及原生清理源码','仅拦新卖家结算，保留SENT/UNKNOWN真实结果；跨争议累计期限、超时升级、宿主取消/等待清理退出；028未迁移'),
 ('199','自愿选定副本加密及撤回源码','4096字或256KiB/1MP PNG、逐授权AES-GCM/原scope绑定、角色撤销/有效期/配额/确认查看、基础授权撤销立即拒读'),
 ('200','副本未知恢复及明确结束授权源码','仅存原号元数据、正文驻内存；原号只读查询、显式放弃与迟到请求互斥围栏；不另造授权'),
 ('201','十七HTTP及退款建议关联源码','四既有编号保留加INT146—158，同DB/会话/CSRF；建议只关联原退款申请，资金仍独立审核'),
 ('202','React/Taro原订单争议及Web审核台源码','既定NB04、双端说明/申诉/文字和PNG授权/内存查看/退出清理、Web独立审核；未渲染验证'),
 ('203','DS测试源码及完整双语登记','原生SQL/权限/HTTP/密码范围/原号恢复/隐私生命周期测试定义，60约束与56/222台账；未编译运行，非整轮完成')]
REQ=[
 ('原成交主体','从原订单读取buyer/seller/contract/mode/privacy；既有成交双方不能被支持账号或新挂牌替换'),
 ('保留售后权利','退出SELLER角色不抹去原卖家的读取/说明/申诉权；当前账户有效及原归属仍复核'),
 ('当前发布政策','新受理必须有精确policy/digest/scope及当前独立AUDITOR批准DISPUTE_POLICY_1证据'),
 ('无默认SLA','受理/答复/处理/申诉/暂缓/轮数/副本TTL必须完整显式配置，不把开发样例当商业承诺'),
 ('原冻结政策','每案保存policy_raw/digest、原诉求及开案事实；新政策或证据撤销不追改原案权利'),
 ('受理窗口','以原订单deadline加明确opening_window_seconds计算；本案不重写订单deadline或执行时长'),
 ('活动争议去重','原订单锁及唯一部分索引，一单最多一活动案、32个历史案；不同键并发也不能多开'),
 ('原诉求','REFUND/CORRECTION/EXPLANATION/OTHER只说明诉求，不授权退款/赔偿/换卖家'),
 ('双方可见说明','4000 Unicode字符、严格UTF8/控制字符/空白、明确dispute_statement_v1同意，原文不可覆盖'),
 ('最小原交易事实','只读原合同/付款/退款/任务/交付/租赁安全元数据，最大32项并显式截断；无推理正文/渠道敏感号码'),
 ('独立当前审核人','SUPPORT当前角色及会话复核，不得是原买卖方；普通API key/设备凭据不能充当审核账号'),
 ('明确领取','当前案版本领取，其他有效审核人在处理期限内不能被抢占；撤权或超时才可重派'),
 ('指派代数','assignment_version锚定实际ASSIGN动作；换人和首次申诉撤回旧副本，旧人不能读新材料'),
 ('裁定代码','六类代码/五类责任白名单；INSUFFICIENT_EVIDENCE只能UNDETERMINED，不假造确定性结论'),
 ('元数据依据','引用本案当前实际事实ID，保存服务器事实快照及域分离摘要，客户端不能补造资金事实'),
 ('选定副本依据','SELECTIVE_COPY_FINDING必须同原scope/当前授权/当前指派且实际查看后明确确认，结论仅限选定片段'),
 ('申诉锚定','每方针对原当前decision/expected_version一次；双方说明保留，不覆盖原决定'),
 ('不同人复核','不能由被申诉原审核人领取/裁定；UPHELD保留代码与责任，CHANGED须实际改变其一'),
 ('同轮双方权利','第一方申诉启动新轮；第二方在原窗口内仍可补入同原决定，不撤销已领取的新审核人'),
 ('有限复核','政策最多1—3轮，下一轮重置答复/处理期限但不延长原订单累计暂缓硬上限'),
 ('不伪造超时结论','超时只记录升级/停止到期暂缓/清理副本，不自动胜诉、退款、扣罚、成交或支付'),
 ('明确关闭','有原决定且申诉期限结束后关闭，释放暂缓/清理副本；无决定不能用关闭绕过双方权利'),
 ('只暂缓新结算','current_dispute_hold只限制新ELIGIBLE/BATCHED、批准批次、SETTLEMENT INTENT及INTENT→SENT'),
 ('保留真实渠道结果','已SENT/UNKNOWN的查询/实际结果继续记录；不回滚已成功资金，不让暂缓影响原付款/退款核对'),
 ('跨案累计期限','最早原案hold_limit_at约束后续案，开新案或申诉不能无限锁定卖家收益；到期读投影立即EXPIRED'),
 ('结算与执行分离','暂缓不停止GPU/延长租赁、不释放预算/资源/原用量，也不替代实际DEV40渠道结算'),
 ('原锁顺序','案修改先锁原订单；跨案审核队列和结算批次按order_id排序锁定，再读当前暂缓避免反向循环'),
 ('有限举证独立同意','明确dispute_selected_copy_v1，授权指定当前审核人及有限TTL；原端到端任务模式不降档'),
 ('披露范围透明','平台服务会解密处理用户自愿副本；只对该单独副本授权，不宣称平台仍不可见此副本'),
 ('无全部密钥','不请求批量内容钥/原输入输出全量，不自动抓取prompt或生成结果；只允许主动裁选字段/PNG'),
 ('文字副本边界','最多4096 Unicode字符；与PNG互斥、无未知字段，不经普通争议说明隐式授权副本'),
 ('PNG有界解码','严格规范base64、输入<=256KiB、1MP；完整PNG解码重编码去附加元数据，输出超限拒绝'),
 ('独立服务密钥','显式原生32B key文件、唯一key ID、最多三钥；不写日志/README/源码；缺钥不自动重建'),
 ('逐授权加密','AES-256-GCM随机nonce，HMAC域分离逐授权派生；AAD含案/原单/双方/指定人/指派/标签/类型/钥/到期'),
 ('只公开密文摘要','cipher_hash是带域密文摘要；不返回选定明文hash，内部幂等请求指纹不进入公开DTO'),
 ('副本配额','每案64历史、8活动，原owner跨单8MiB活动密文；owner事务锁串行配额检查，满额拒绝'),
 ('当前读取权','仅owner预览或当前有效指定SUPPORT，原基础grant撤销/过期/指派变化立即拒读；他方及其他支持账号不可读'),
 ('最小清单','对非owner/非指定审核人屏蔽字段label；其他人只能看到限量授权元数据，不含正文/密文/钥'),
 ('独立查看确认','owner预览无reviewer receipt；审核人稳定read_receipt后明确POST确认，普通GET不自动代表实际审核'),
 ('最小访问审计','记录原案/副本/receipt及actor，不含正文；同grant首次读取只追加一次访问元数据'),
 ('逻辑撤回','撤回/过期/关闭/失权空置cipher_body并撤回基础grant，保留不可变原授权元数据和历史'),
 ('不假称物理抹除','不能撤回已经被看过/截图内容；SQL逻辑清除和JS/Go内存释放不等于备份或内存物理擦除'),
 ('源端驻内存','React/Taro只在临时内存保留字段/PNG，永久记录仅原操作号/案/owner/指派/标签等元数据'),
 ('原副本未知状态','NOT_OBSERVED不是失败，不另建新key；有RAM才用原内容原key重试，丢内容先查原号'),
 ('原号长期恢复','copy_grants保存原operation key digest，即使通用幂等记录到期仍能读回原历史copy_id'),
 ('明确结束未知授权','owner明确选择后用新控制命令记录原key不可变放弃标记；与旧grant在同原订单锁互斥'),
 ('放弃不是撤回','已提交的原副本只返回原ID，用户仍需明确撤回该副本；放弃不能伪造新body摘要或抹去旧成功'),
 ('退出和晚到隔离','隐藏/卸载/换账号/换案/换指派/到期清内容，独立隐私代数拒绝隐藏后的晚到内容；不回填别的主体'),
 ('原控制命令恢复','双方主动共享说明和审核元数据按owner/control_base隔离持久原method/path/key/body，损坏记录拒绝而非新发'),
 ('退款建议非资金批准','REFUND_REVIEW_RECOMMENDED只在原确认付款存在时创建financial_authorization=false记录，无财务权限'),
 ('原退款历史关联','买方可把recommendation_ref附在原退款申请，强绑定原order/buyer/seller/decision，不能改他单或收款账户'),
 ('独立资金审核','退款仍经原PAYMENT_REVIEWER/原路/未消费累计/资格/UNKNOWN流程；审核建议不会创建refund/channel intent'),
 ('历史建议可解释','原建议在申诉/被新决定替代后作为历史上下文返回待复核状态，不隐藏、不冒称当前批准'),
 ('原生宿主所有权','可选显式配置同DB/原会话，32步/5秒有界清理循环，子调用10秒；主程序取消并实际join后清钥'),
 ('原生SQL新增','028十一新表/原生约束/触发器/索引，既有disputes/appeals/evidence_grants主记录保持；001—027及端侧原字节不动'),
 ('完整HTTP','四既有编号不换，13新INT146—158；Cookie写含恢复POST必须CSRF，MINIAPP Bearer/SDK/设备严格隔离'),
 ('请求响应边界','普通JSON仍64KiB，选定副本独立393216B严格JSON；20页上限、连续数值历史cursor、重复未知query拒绝；内容no-store'),
 ('双端设计与使用','React/Vite与React/Taro支付宝小程序原单完整处理，NB04；Web独立审核，PNG base64内存预览不写解密临时文件'),
 ('仅测试源码','Go/原生SQL/HTTP/配置/TS定义不编译运行；SANDBOX/合成审核或内存渠道不证明生产资金/真机/性能'),
 ('全量门槛保持','同R026全56/222生产接线及测试源码齐备再集中验证；DEV32无真实证明OFF、DEV55延后；不调度虚拟化/子代理')]

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n'
 p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,body):
 p=ROOT/name;prior=p.read_text(encoding='utf-8') if p.exists() else ''
 if MARKER in prior:
  start=prior.index(MARKER);end=prior.find('\n## ',start+len(MARKER));prior=prior[:start].rstrip()+('\n\n'+prior[end+1:] if end>=0 else '')
 write(name,prior.rstrip()+'\n\n'+MARKER+'\n\n'+body.strip()+'\n')
def register():
 spec=importlib.util.spec_from_file_location('ds_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 authored=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS:api['components']['schemas'][schema]=deepcopy(authored['components']['schemas'][schema])
 for number,(operation,_,_) in enumerate(OPERATIONS,146):
  code=f'INT-{number:03d}'
  if operation in registry['operations'] and registry['operations'][operation]!=code:raise ValueError('Keep existing operation number')
  if any(k!=operation and v==code for k,v in registry['operations'].items()):raise ValueError('Do not reuse INT')
  registry['operations'][operation]=code
 for operation,method,path in ACTIVE:
  api['paths'].setdefault(path,{})[method.lower()]=deepcopy(authored['paths'][path][method.lower()])
  item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False};prior=next((r for r in routes['operations'] if r['operation_id']==operation),None)
  if prior is not None and prior!=item:raise ValueError('Keep existing route identity')
  if prior is None:routes['operations'].append(item)
 for table,code in TABLES.items():
  if table in registry['tables'] and registry['tables'][table]!=code:raise ValueError('Keep DATA number')
  if any(k!=table and v==code for k,v in registry['tables'].items()):raise ValueError('Do not reuse DATA')
  registry['tables'][table]=code
 routes['scope']='123 original control/content/E2E/reputation/dispute source HTTP registrations. Explicit selected copies and support recommendations confer no financial authority. SOURCE_ONLY.'
 for name,value in [('docs/白皮书/contracts/openapi-control-v3.0.json',api),('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('028 registered bytes frozen; append 029+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();meta={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'028 original-order disputes/selected-copy consent/bounded new-settlement hold/independent refund context; SOURCE_ONLY and unapplied'}
 name='dev/src/internal/persistence/migrations/source-v28.json'
 if (ROOT/name).exists() and load(name)!=meta:raise ValueError('Keep registered 028 source metadata')
 if not (ROOT/name).exists():dump(name,meta)
 return {'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8');names=re.findall(r'^func (Test\w+)\(',raw,re.M) if source.endswith('.go') else re.findall(r"^test\('([^']+)'",raw,re.M)
  for name in names:tests.append({'id':f'DS-T{len(tests)+1:03d}','name':name,'source':source,'kind':'TYPESCRIPT_SOURCE' if source.endswith('.ts') else 'NATIVE_SQL_SOURCE' if '/integration/' in source else 'HTTP_SOURCE' if '/api/tests/' in source else 'GO_SOURCE','status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def main():
 counts=register();tests=inventory()
 text=('DS新增原C2C订单争议/冻结发布政策/双向说明、独立审核与不同人有限复核、有界原单新结算暂缓、独立自愿字段或PNG副本加密/确认/撤回/原号恢复/明确放弃围栏、十七HTTP同宿主及React/Taro原单页面和Web审核台源码。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径；028/DATA101—111仅源码未迁移。"
  '退款建议仅关联原退款申请并保留独立金融审核，不自动出款；DEV40实际个人卖家结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 remaining=['实际个人卖家渠道结算及其独立批准/原号恢复，已有暂缓门槛不能替代DEV40','真实政策/审核证据、完整退款争议交叉链、真实超时/并发/重启和真机界面/性能验证',
  'Sub2API源码裁剪、LMA/JNI/媒体、可信配对/批准更新、独立计量/正式接受、密文未知状态恢复/全局流控及全部其余56/222生产接线与测试源码']
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'DS001—060','annex':ANNEX,'source_contract':CONTRACT,'original_dispute_policy_review_copy_recovery_refund_context_http_ui_source_wired':True,
  'support_decision_is_financial_authority':False,'actual_personal_seller_settlement_complete':False,'source_migration':MIGRATION,'migration_applied':False,
  'compiled_or_executed':False,'real_policy_payment_device_verified':False,'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),'remaining':remaining,**counts}
 registry=load('dev/planning/编号登记-v1.0.json');operations=[{'id':registry['operations'][o],'operation_id':o,'method':m,'path':p} for o,m,p in ACTIVE]
 dump(CONTRACT,{'profile_id':'P11_ORIGINAL_ORDER_DISPUTE_SOURCE_1','authority':ANNEX,'source_refs':REFS,'development_policy':'dev/开发轮次执行规则.md',
  'policy_profile_id':'P11_ORIGINAL_DISPUTE_POLICY_1','statement_consent_version':'dispute_statement_v1','selected_copy_consent_version':'dispute_selected_copy_v1',
  'copy_limits':{'maximum_text_codepoints':4096,'maximum_png_bytes':262144,'maximum_png_pixels':1048576,'maximum_request_bytes':393216,'maximum_active_copies_per_case':8,'maximum_historical_copies_per_case':64,'maximum_owner_active_cipher_bytes':8388608,'maximum_copy_ttl_seconds':86400},
  'operations':operations,'tables':TABLES,'requirements':[{'id':f'DS-{i:03d}','title':title,'constraint':constraint,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,constraint) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['original_order_dispute_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['original_order_dispute_source_limit']=text
   for step in task['steps']:
    step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
    if task['id']=='DEV-49':step['code_status']='IN_PROGRESS'
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['original_order_dispute_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：DS001—060 / IMP196—203；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'original_order_dispute_test_definitions':{'tests':tests,'status':'SOURCE_ONLY_NOT_EXECUTED'}});stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。196—203仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项新增测试定义全部未编译运行；028未迁移，无新截图录像。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[DS-001—060]({ANNEX})：{text} 本次{len(tests)}项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明真实政策、生产资金或设备性能，无新截图/录屏。'
 en=(f'R026 adds [DS-001–060]({ANNEX}): original C2C disputes with pinned independently published policy, mutual immutable statements, independent current support assignment, bounded appeals by another reviewer, and an order-wide finite hold on NEW seller settlement. '
  'Explicitly selected text (4096 code points) or normalized PNG (256KiB/1MP) copies use scoped per-grant AES-256-GCM, finite consent, current reviewer authorization, explicit read confirmation and logical revocation/retirement. The platform processes only the separately consented copy; the original encrypted inference remains unchanged. '
  'React/Vite and React/Taro provide original-order statements, appeals, copy selection and in-memory previews; Web provides the independent review desk. Selected content never enters the persistent browser journal. Unknown uploads query the original key; explicit abandonment fences a late original request rather than inventing another grant. Already created copies require separate revocation. '
  'Support refund recommendations bind only historical context to the original buyer refund application; existing independent financial review, unused-balance and original-route constraints remain. No recommendation authorizes or submits money. '
  f'{len(tests)} new test definitions are uncompiled/unexecuted. Migration 028 and DATA101–111 are source only and unapplied. {counts["planned_control_operations"]} planned controls / {counts["registered_control_schemas"]} schemas / {counts["platform_tables"]} tables / {counts["control_http_operations"]} source control handlers, plus three platform and three local SDK paths. '
  'All 56 tasks/222 steps remain unaccepted. Actual seller settlement, Sub2API, JNI/media, independent metering/acceptance, pairing, bounded flow and full recovery still require source completion and unified validation. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; no compilation, test, migration or product runtime was started.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S);body=body.replace('以上 RP 说明','以上 DS 说明').replace('The RP notice above','The DS notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-DS-CURRENT -->\n'+content+'\n<!-- /R026-DS-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[DS-001[—–]060\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/14-前端路由状态与接口集成.md','docs/技术开发/13-支付退款账务与渠道结算.md']:section(name,zh.replace('(docs/技术开发/','('))
 for name,prefix in [('dev/src/internal/disputes/README.md','(../../../../docs/'),('dev/src/frontend/README.md','(../../../docs/')]:section(name,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧RP/BR/BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖DS状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—028平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加029+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| DS-{i:03d} | {title} | {constraint} |' for i,(title,constraint) in enumerate(REQ,1))+'\n\n| 控制编号 | 方法 | 路径 | 操作 |\n|---|---|---|---|\n'+'\n'.join(f"| {o['id']} | {o['method']} | {o['path']} | {o['operation_id']} |" for o in operations)+'\n\n| 测试编号 | 定义 | 源码 | 类型 | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['kind']} | 未编译/未运行 |" for t in tests))
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8').replace('review_contexts review_decisions review_appeals review_appeal_outcomes"','review_contexts review_decisions review_appeals review_appeal_outcomes '+' '.join(TABLES)+'"').replace('49:"createDispute getDispute createAppeal recordDisputeDecision"','49:"'+' '.join(o for o,_,_ in ACTIVE)+'"')
 if "'original_order_dispute_source':" not in body:body=body.replace("      'unproven_capabilities':","      'original_order_dispute_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','policy_review_selected_copy_hold_refund_context_http_ui_source_wired':True,'migration_applied':False,'compiled_or_executed':False,'full_scope_complete':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'DS001—060 / IMP196—203','unexecuted_test_definitions':len(tests),'requirement_rows':len(REQ),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
