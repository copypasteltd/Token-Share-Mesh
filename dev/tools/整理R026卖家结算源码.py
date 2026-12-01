"""SF source/document authoring only; no product compilation/test/validator/runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re
ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原卖家收益与渠道核对源码.md'
CONTRACT='docs/技术开发/contracts/original-seller-finance-source-v1.json'
TOOL='dev/tools/整理R026卖家结算源码.py'
MIGRATION='029_original_seller_finance.sql'
MARKER='## R026 SF-001—060 原卖家收益与渠道核对 / Original seller finance source'
OPERATIONS=[('closeSellerFinanceOrder','POST','/orders/{order_id}/finance-close'),('getOrderSellerFinance','GET','/orders/{order_id}/seller-finance'),
 ('listSettlementBatchQueue','GET','/admin/settlement-batches'),('listSellerFinanceRoutes','GET','/admin/settlement-routes'),('querySettlementBatch','POST','/admin/settlement-batches/{batch_id}/query'),
 ('getSellerFinanceHistory','GET','/settlement-batches/{batch_id}/history'),('getSellerFinanceItems','GET','/settlement-batches/{batch_id}/items'),('getSellerFinanceIssues','GET','/settlement-batches/{batch_id}/issues')]
ACTIVE=[('listOwnSettlements','GET','/seller/settlements'),('getSettlement','GET','/settlements/{settlement_id}'),('createSettlementBatch','POST','/admin/settlement-batches'),
 ('getSettlementBatch','GET','/admin/settlement-batches/{batch_id}'),('approveSettlementBatch','POST','/admin/settlement-batches/{batch_id}/approve'),('submitSettlementBatch','POST','/admin/settlement-batches/{batch_id}/submit')]+OPERATIONS
SCHEMAS=['SellerFinanceSnapshot','SellerFinancePage','SellerFinanceClosure','SellerFinanceOrder','SellerFinanceRoute','SellerFinanceRoutePage','SellerFinanceReviewWrite','SellerFinanceVersionWrite','SellerFinanceHistoryEntry','SellerFinanceHistoryPage','SellerFinanceItem','SellerFinanceItemsPage','SellerFinanceIssue','SellerFinanceIssuesPage','Settlement','SettlementBatch','SettlementBatchWrite']
TABLES=dict(zip(['finance_order_closures','finance_batch_contexts','finance_item_contexts','finance_batch_decisions','finance_observations','finance_actions','finance_refund_mirrors','finance_issues','finance_dispatches'],[f'DATA-{i:03d}' for i in range(112,121)]))
TESTS=['dev/src/internal/payments/seller_finance_test.go','dev/src/tests/integration/seller_finance_test.go','dev/src/api/tests/seller_finance_http_test.go','dev/src/frontend/packages/core/tests/seller-finance.test.ts']
REFS=sorted(set([p.relative_to(ROOT).as_posix() for p in (ROOT/'dev/src/internal/payments').glob('seller_finance*.go')]+TESTS+[
 ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','docs/技术开发/database/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v29.json',
 'dev/src/internal/payments/alipay.go','dev/src/internal/payments/refund_store.go','dev/src/internal/identity/sessions.go','dev/src/internal/paymenthost/config.go','dev/src/internal/paymenthost/host.go',
 'dev/src/api/internal/http/seller_finance.go','dev/src/api/internal/http/server.go','dev/src/api/internal/http/routes.go','dev/src/api/internal/http/routes.json','dev/src/api/cmd/p11-api/main.go',
 'dev/src/tests/integration/completion_billing_test.go','dev/src/tests/integration/original_refund_test.go','dev/src/frontend/packages/core/src/seller-finance.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts',
 'dev/src/web/src/seller-finance.tsx','dev/src/web/src/main.tsx','dev/src/web/src/styles.css','dev/src/miniapp/src/components/seller-finance.tsx','dev/src/miniapp/src/pages/order/index.tsx','dev/src/miniapp/src/pages/share/index.tsx','dev/src/miniapp/src/app.css',
 'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json']))
TASKS={'DEV-01','DEV-02','DEV-03','DEV-10','DEV-13','DEV-14','DEV-15','DEV-16','DEV-38','DEV-39','DEV-40','DEV-45','DEV-46','DEV-48','DEV-49','DEV-51','DEV-52','DEV-53','DEV-54','DEV-56'}
ITEMS=[('204','原单明确结束与实际空闲门槛源码','原买方明确结束/原截止后空闲关闭，检查任务/租赁/双租约/资源/预算；不自动退款或出款，未运行'),
 ('205','原卖家应结资格与退款追加镜像源码','正额接受/独立计量/原journal、已核原付款及完整未消费原路退款、快照/逐项绑定；未编译运行'),
 ('206','三人分权批次及原号码源码','FINANCE制单、不同PAYMENT_REVIEWER复核、第三名OPERATOR提交；当前角色/原scope/争议hold再核，029未迁移'),
 ('207','卖家原收款核对及不二付源码','独立alipay.trade.query签名适配、原交易/金额/商户配置、实收与退款分列；不宣称银行卡到账'),
 ('208','独立条件分账协议源码','原订单服务费settle/原号query与单一精确明细；受理不等于成功，当前新售和批次仍只允许直收无费，分账新售关闭'),
 ('209','原渠道恢复与完整回执归档源码','先提交水位、只查原号、代数/期限/128次门槛、只领取本host登记route、完整签名AEAD及实际宿主取消/join'),
 ('210','React/Taro收益与Web独立工作台源码','原订单结束、本人应结/原收款分列、完整项/历史/差异分页、控制原号恢复及账号代数；未渲染验证'),
 ('211','SF测试源码及双语完整登记','原生合成签名链/HTTP/协议/归档/TS测试定义和60约束；56任务222子项仍开放，本次不是整轮完成')]
REQ=[
 ('原C2C主体','订单、原buyer/seller、合同、付款用途及原应用/服务绑定不被新批次或平台商户替换'),
 ('直收不二付','SELLER_DIRECT_RECEIPT_1只调用原alipay.trade.query，不生成平台向卖家的普通转账'),
 ('原买方明确结束','当前原买方/原版本主动关闭未来调用；不能替别人关闭、自动退款或自动出款'),
 ('原截止后关闭','只有原订单deadline已到且实际空闲时，制单可记录无actor的截止关闭，不能回写旧deadline'),
 ('空闲检查','无活动任务/未CLEANED尝试/未关闭租约/租赁/资源owner/未解决预算，reserved与unverified均为0'),
 ('保留原资金义务','CLOSED阻止新执行但保留原付款/退款/历史读取与资金恢复，关闭不是无债务声明'),
 ('只用正额接受来源','原accepted_usage与qualification/journal/acceptance/usage/evidence一致，0额样本不制造可结项'),
 ('完整预算守恒','消费=合格成交=原预算已消费=本案正额来源合计；混入未知旧资格则拒绝'),
 ('退款先核','原已确认未消费退款合计必须等于原预付减已接受服务额；在途/UNKNOWN/待审核申请阻止新批次'),
 ('付款原包重验','从独立归档钥解密完整原支付回执，再以原支付宝公钥复验签名、金额、原号/交易号'),
 ('退款原包重验','完整原退款签名查询、refund/trade/out_request/total/amount及REFUND_SUCCESS精确核对，缺配置或回执拒绝'),
 ('不伪造已赚取冲销','当前仅未消费原退款镜像；已赚取价款/复杂费用/佣金冲销与其他完整退款分支仍待'),
 ('追加平衡镜像','原refund唯一、两条非托管借贷净额为0，保留原证据；不改接受用量、原journal或外部账户'),
 ('来源规模有界','50元原单、最多5000正额来源/5000确认退款；快照只存数量/总额/摘要，逐项表保留原引用'),
 ('冻结金额快照','原订单版本/合同/资金/资格及退款摘要固定；制单、审核、提交再读原事实，变化不得沿旧批准出新副作用'),
 ('原账项唯一','settlement_items.journal_id与finance_item_contexts原qualification/usage唯一，不能重复入其他有效批次'),
 ('制单角色','FINANCE当前有效、独立于原双方，金额/原收款账户由服务读取，客户端只选原单和已登记路线'),
 ('复核角色','PAYMENT_REVIEWER当前有效且不同制单人/双方；明确APPROVED或REJECTED及原snapshot digest'),
 ('提交第三人','OPERATOR当前有效且不同制单/复核/双方；角色叠加不能绕过三人分权'),
 ('提交前当前性','重新核制单/复核角色、原发布证据、原事实与争议暂缓；旧键重放也先核当前调用者'),
 ('拒绝不是渠道失败','REJECTED保持审核状态和原DRAFT，不能假称渠道退款/分账失败或产生副作用'),
 ('已发结果仍记录','新争议、资格撤销不阻止记录已SENT/UNKNOWN原请求的真实结果，不回滚已知成功'),
 ('独立渠道路线','ORIGINAL_SELLER_FINANCE_ROUTE_1当前独立批准，绑定原capability/app/service/seller/环境/密钥摘要/路由hash'),
 ('明确零费用','当前批次只在已批准EXPLICIT_ZERO_CHANNEL_COST_1且原合同/政策为直收无费时可用，不从缺失字段猜0费'),
 ('不扩大收款产品','Machine Pay公开能力仍只有precreate/verify；新financeOnly RPC独立拥有，不能借分账SDK扩展新售'),
 ('直收查询原号','同时带原trade_no/out_trade_no，验签后精确比对；买方/卖方不能提交任意账号/交易号/金额'),
 ('直收证据边界','必须成功交易状态、原总额、receipt_amount及send_pay_date，缺失不造到账；日期不取前端成功页'),
 ('费用与币种差异','报告非0 charge_amount或实收不符记差异，非CNY/非法数字拒绝；不偷改冻结净额'),
 ('实收与退款分列','沙箱/正式逐笔标识；原收款与已确认退款分列，不宣称实收就是净额或银行余额'),
 ('独立条件分账','ORIGINAL_SELLER_ROYALTY_1适配只处理原seller已约定平台服务费，非平台采购后普通私转'),
 ('分账新售仍关闭','当前SalePolicy/funds/退款及批次只承接直收无费；条件适配器不代表已完成全部分账/带费新售接线'),
 ('分账原请求','原trade及固定out_request_no、明确async/单一原收款方；平台费只能从冻结服务额和原费率计算'),
 ('受理不是成功','settle_no及成功响应仅记SHARING_ACCEPTED_NOT_SETTLED，不能按HTTP200或code10000宣告分账完成'),
 ('原号查询分账','使用原trade_no与out_request_no，精确查询同一请求，不用别的settle_no覆盖归属'),
 ('单明细完整核对','只接受单一transfer明细、当前命名空间、原recipient/金额/detail_id；多余/缺失/异账号拒绝'),
 ('明确明细状态','SUCCESS/FAIL/PROCESSING分别记录，退款/补差不当普通transfer成功；缺失状态保留UNKNOWN'),
 ('账户命名空间','不把trans_in_open_id静默当16位userId，不支持的命名空间继续关闭'),
 ('先提交水位','原批次/意图/原号/三actor/durable job及SENT先提交，再在3秒提交准备窗内外调'),
 ('未知只查原号','进程中断或响应未知不生成新付款/分账号，恢复只查询原请求；未证明未发送时不盲目重提'),
 ('代数与迟到','每次领取先加query_generation并记录水位，旧回复可归档但不覆盖新代数当前头，成功不降级'),
 ('限定宿主范围','恢复只领取本Host当前登记的finance route，不能把别的host未登记旧路线标死或抢走'),
 ('自动次数与期限','15秒查询间隔/10秒调用/每次原角色准入，128次或原resolve期限止自动循环并转人工，不吞款'),
 ('人工原查询','当前FINANCE可明确按当前版本继续原只读查询，不改变原route/账号/金额/原号或自动新出款'),
 ('完整签名归档','保存完整原签名包为AEAD密文，绑定batch/intent/generation/kind/method/evidence/amount/time，不只存hash'),
 ('独立钥所有权','沿原财务归档keyring，与proof钥分离；finance关闭先取消/实际join，原Host最后才释放共享钥'),
 ('最小安全事件','outbox/audit只含批次/版本/动作/原引用，无账号、token、完整签名包、prompt或生成内容'),
 ('原生持久源码','029九表/原始scope/金额/连续动作/不可变原号/只追加/一次dispatch守卫，尚未迁移'),
 ('已发布字节冻结','001—028及端侧DDL/固定第三方源不改；029登记后冻结，只追加030+'),
 ('十四HTTP','六既有INT保留，新增159—166；同Machine/DB/会话，Cookie所有写与query保留CSRF'),
 ('严格控制字段','金额/收款账号/secret/approved布尔值等未知正文拒绝，普通JSON64KiB；query重复/非规范cursor拒绝'),
 ('分页完整读取','本人/独立队列/原项/历史/差异均20上限，稳定原ID/连续版本游标，当前页替换保持内存有界'),
 ('本人历史权利','只读当前账号及原归属，退出SELLER角色仍可看旧收益；SDK/API key/设备不能作为用户财务会话'),
 ('独立工作台','Web后台只读原安全元数据，三名不同角色操作，不提供私密推理内容或改收款人入口'),
 ('双端原单页面','Taro小程序与React/Vite展示服务额/原退款/业务净额/渠道状态，保持NB04/小时或M token'),
 ('无钱包与银行卡宣称','内部金额不是可提现现金余额；原支付宝收款与银行卡提现、平台垫付分别处理'),
 ('原控制日志','owner/control_base隔离存原path/key/body等非内容元数据，未知先恢复，不清空后另发一笔'),
 ('晚到与账号隔离','换账号/订单/批次递增代数，旧回复不能填回其他主体；关闭订单后刷新原版本供售后使用'),
 ('仅测试定义','Go签名向量/原生合成完整链/HTTP/TS均未编译运行，不伪称真实审批、资金、手机或性能'),
 ('原阶段保持','同一R026全56/222生产和测试源码齐备才集中验证；不是开发轮完成，无新截图/录像'),
 ('全量剩余保留','正式带费/分账收款及退款/租赁最终计量/对账修复、Sub2API/JNI/媒体/其他全量接线继续待；DEV32无证明OFF、DEV55延后')]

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
 spec=importlib.util.spec_from_file_location('sf_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 authored=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS:api['components']['schemas'][schema]=deepcopy(authored['components']['schemas'][schema])
 for number,(operation,_,_) in enumerate(OPERATIONS,159):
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
 routes['scope']='137 original control/content/E2E/reputation/dispute/seller-finance source HTTP registrations. Direct receipt is not a second seller payout or bank transfer. SOURCE_ONLY.'
 for name,value in [('docs/白皮书/contracts/openapi-control-v3.0.json',api),('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('029 registered bytes frozen; append 030+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();meta={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'029 original seller finance: closed original order, qualified items, direct receipt, independent review and immutable original recovery; SOURCE_ONLY and unapplied'}
 name='dev/src/internal/persistence/migrations/source-v29.json'
 if (ROOT/name).exists() and load(name)!=meta:raise ValueError('Keep registered 029 source metadata')
 if not (ROOT/name).exists():dump(name,meta)
 return {'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8');names=re.findall(r'^func (Test\w+)\(',raw,re.M) if source.endswith('.go') else re.findall(r"^test\('([^']+)'",raw,re.M)
  for name in names:tests.append({'id':f'SF-T{len(tests)+1:03d}','name':name,'source':source,'kind':'TYPESCRIPT_SOURCE' if source.endswith('.ts') else 'NATIVE_SQL_SOURCE' if '/integration/' in source else 'HTTP_SOURCE' if '/api/tests/' in source else 'GO_SOURCE','status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests

def main():
 counts=register();tests=inventory()
 text=('SF新增原买方明确结束/原截止空闲关闭、正额接受及独立计量资格/原付款与退款完整签名重验、未消费原退款追加平衡镜像、三人分权批次、独立原收款查询和条件分账适配、原号有界恢复与完整AEAD回执、十四HTTP同宿主及React/Taro原单收益和Web财务台源码。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径；029/DATA112—120仅源码未迁移。"
  '直收不再次付款；沙箱/正式、已接受服务/退款/原收款分别展示，不宣称钱包或银行卡到账。条件分账适配不开放带费新售，DEV40完整分账/带费退款/租赁和对账修复等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 remaining=['正式带费/分账新售及退款合同、个人seller/应用/服务/平台费与费用资格，已赚取服务退款和佣金冲销、租赁最终计费来源、全量对账与双人受控修复',
  '真实原付款/退款/收款及条件分账授权、超时/并发/重启/撤权恢复、完整HTTP/UI跨模块组合与真机性能证据；本次不执行',
  'Sub2API源码裁剪、LMA/JNI/媒体、可信配对/批准更新、E2E独立计量/正式接受、密文流控和中断恢复及其余全部56/222生产接线与测试源码；DEV32无真实证明OFF、DEV55延后']
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'SF001—060','annex':ANNEX,'source_contract':CONTRACT,
  'original_closure_sources_review_direct_query_recovery_host_http_ui_source_wired':True,'direct_receipt_creates_second_seller_payment':False,
  'current_new_batch_collection':'SELLER_DIRECT_NO_FEE','royalty_adapter_is_new_sale_authority':False,'bank_payout_or_wallet_proven':False,
  'source_migration':MIGRATION,'migration_applied':False,'compiled_or_executed':False,'real_policy_payment_device_verified':False,
  'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),'remaining':remaining,**counts}
 registry=load('dev/planning/编号登记-v1.0.json');operations=[{'id':registry['operations'][o],'operation_id':o,'method':m,'path':p} for o,m,p in ACTIVE]
 dump(CONTRACT,{'profile_id':'P11_ORIGINAL_SELLER_FINANCE_SOURCE_1','authority':ANNEX,'source_refs':REFS,'development_policy':'dev/开发轮次执行规则.md',
  'finance_profile_id':'P11_ORIGINAL_SELLER_FINANCE_1','route_evidence_type':'ORIGINAL_SELLER_FINANCE_ROUTE_1',
  'route_kinds':['SELLER_DIRECT_RECEIPT_1','ORIGINAL_SELLER_ROYALTY_1'],'current_new_batch_kinds':['SELLER_DIRECT_RECEIPT_1'],
  'independent_roles':['FINANCE','PAYMENT_REVIEWER','OPERATOR'],'receipt_profile':'P11_SELLER_FINANCE_SIGNED_RECEIPT_1',
  'limits':{'maximum_collected_fen':5000,'maximum_positive_source_rows':5000,'maximum_confirmed_refunds':5000,'maximum_page_size':20,'maximum_routes_per_host':128,
    'initial_submission_window_seconds':3,'query_timeout_seconds':10,'query_interval_seconds':15,'maximum_automatic_query_attempts':128,'maximum_json_write_bytes':65536},
  'rpc_methods':{'SELLER_DIRECT_RECEIPT_1':['alipay.trade.query'],'ORIGINAL_SELLER_ROYALTY_1':['alipay.trade.query','alipay.trade.order.settle','alipay.trade.order.settle.query']},
  'operations':operations,'tables':TABLES,'requirements':[{'id':f'SF-{i:03d}','title':title,'constraint':constraint,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,constraint) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['original_seller_finance_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['original_seller_finance_source_limit']=text
   for step in task['steps']:
    step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
    if task['id']=='DEV-40':step['code_status']='IN_PROGRESS'
 for task in status['tasks']:
  if task['id'] in TASKS:
   task['implementation_status']='IN_PROGRESS';task['original_seller_finance_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
  if task['id']=='DEV-40':task['remaining_detail']='原单空闲关闭、正额资格/完整退款、三人分权/独立直收核对/条件分账/原号恢复/双端收益已有未运行源码。正式带费或分账新售、资金及退款合同、已赚取服务退款/佣金冲销、租赁最终来源、正式费用与个人seller资格、全量对账/受控修复及统一组合验证继续待；全部原四子项未验收。'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-02 CODE_FIRST：SF001—060 / IMP204—211；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'original_seller_finance_test_definitions':{'tests':tests,'status':'SOURCE_ONLY_NOT_EXECUTED'}})
 stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。204—211仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项新增测试定义全部未编译运行；029未迁移，无新截图录像。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[SF-001—060]({ANNEX})：{text} 本次{len(tests)}项新测试定义全部未编译运行；合成SANDBOX/审核/渠道替身不证明正式授权、生产资金、银行卡到账或设备性能，无新截图/录屏。'
 en=(f'R026 adds [SF-001–060]({ANNEX}): original buyer end-of-use or actual deadline/idle closure; positive accepted and independently metered sources; full original payment/refund signature re-verification; balanced unused-refund mirrors; and three different preparation, review and dispatch actors. '
  'Direct collection only queries the original Alipay seller receipt and never pays the seller twice. A separate original commission-sharing adapter distinguishes request acceptance from the single exact final detail; current new sales and batches remain direct/no-fee only. The royalty adapter does not authorize royalty collection, ordinary transfers or fee-bearing sales. '
  'Committed original dispatch watermarks, scoped bounded recovery, complete AEAD signed receipts, actual host cancellation/join and fourteen same-service HTTP handler sources connect the original workflow. React/Taro show original service/refund/net/channel amounts and sandbox labels; React/Vite provides the independent finance desk. Owner/control-origin journals and account epochs preserve original unknown commands without private financial or inference content. '
  f'{len(tests)} new test definitions remain uncompiled/unexecuted; migration 029 and DATA112–120 are source only and unapplied. {counts["planned_control_operations"]} planned controls / {counts["registered_control_schemas"]} schemas / {counts["platform_tables"]} tables / {counts["control_http_operations"]} source control handlers, plus three platform and three local SDK paths. '
  'Internal earnings, original Alipay receipt, refunds and bank payout remain distinct; no wallet or bank-credit proof is claimed. Formal fee/royalty sales and refund contracts, earned-service reversals, rental final accounting and controlled reconciliation remain open, along with Sub2API, JNI/media, trusted pairing, independent E2E metering/acceptance, flow control and full recovery. '
  'All 56 tasks/222 steps remain unaccepted. The same CODE_FIRST round is incomplete; no compilation, tests, validators, migration, product runtime or new screenshot/recording was performed. DEV32 stays off without real proof; DEV55 remains deferred.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S)
  body=body.replace('以上 DS 说明','以上 SF 说明').replace('The DS notice above','The SF notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1)
  write(name,title+'\n\n<!-- R026-SF-CURRENT -->\n'+content+'\n<!-- /R026-SF-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[SF-001[—–]060\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/14-前端路由状态与接口集成.md','docs/技术开发/13-支付退款账务与渠道结算.md']:section(name,zh.replace('(docs/技术开发/','('))
 for name,prefix in [('dev/src/internal/payments/README.md','(../../../../docs/'),('dev/src/internal/paymenthost/README.md','(../../../../docs/'),('dev/src/frontend/README.md','(../../../docs/')]:section(name,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧DS/RP/BR/BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖SF状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—029平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加030+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| SF-{i:03d} | {title} | {constraint} |' for i,(title,constraint) in enumerate(REQ,1))+'\n\n| 控制编号 | 方法 | 路径 | 操作 |\n|---|---|---|---|\n'+'\n'.join(f"| {o['id']} | {o['method']} | {o['path']} | {o['operation_id']} |" for o in operations)+'\n\n| 测试编号 | 定义 | 源码 | 类型 | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['kind']} | 未编译/未运行 |" for t in tests))
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 old='trade_qualifications ledger_accounts journal_transactions journal_entries settlements settlement_items settlement_batches batch_items accepted_usage_settlements'
 if 'finance_order_closures' not in body:body=body.replace(old,old+' '+' '.join(TABLES),1)
 body=body.replace('"LedgerService SettlementEligibility Reconciler"','"LedgerService SettlementEligibility Reconciler SellerFinanceService AlipaySellerFinance"',1)
 body=body.replace('40:"listOwnSettlements getSettlement createSettlementBatch getSettlementBatch approveSettlementBatch submitSettlementBatch"','40:"'+' '.join(o for o,_,_ in ACTIVE)+'"',1)
 if "'original_seller_finance_source':" not in body:body=body.replace("      'unproven_capabilities':","      'original_seller_finance_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','closure_qualified_snapshot_direct_receipt_conditional_royalty_review_recovery_http_ui_source_wired':True,'new_royalty_sale_enabled':False,'migration_applied':False,'compiled_or_executed':False,'full_scope_complete':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'SF001—060 / IMP204—211','unexecuted_test_definitions':len(tests),'requirement_rows':len(REQ),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
