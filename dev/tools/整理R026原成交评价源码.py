"""RP source/document authoring only. No compiler/test/validator/runtime."""
from collections import Counter
from copy import deepcopy
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-原成交评价信誉与独立申诉源码.md'
CONTRACT='docs/技术开发/contracts/original-trade-reputation-source-v1.json'
TOOL='dev/tools/整理R026原成交评价源码.py'
MIGRATION='027_original_trade_reputation.sql'
MARKER='## R026 RP-001—050 原成交评价信誉与独立申诉 / Original trade reputation and independent appeal source'
OPERATIONS=[('getOrderReviews','GET','/orders/{order_id}/reviews'),('getTradeReview','GET','/reviews/{review_id}'),
 ('getSellerReputation','GET','/sellers/{seller_id}/reputation'),('createReviewAppeal','POST','/reviews/{review_id}/appeals'),
 ('listReviewModerationQueue','GET','/support/reviews'),('decideReviewModeration','POST','/support/reviews/{review_id}/decisions'),
 ('getReviewHistory','GET','/reviews/{review_id}/history')]
ACTIVE=[('createReview','POST','/orders/{order_id}/reviews')]+OPERATIONS
SCHEMAS=['ReviewDimensions','ReviewDecision','ReviewAppeal','TradeReview','OrderReviewEligibility','PublicTradeReview',
 'SellerReputation','ReviewAppealInput','ReviewModerationInput','ReviewHistoryEntry','ReviewHistoryPage','ReviewModerationPage']
TABLES={'review_contexts':'DATA-097','review_decisions':'DATA-098','review_appeals':'DATA-099','review_appeal_outcomes':'DATA-100'}
TESTS=['dev/src/internal/reputation/types_test.go','dev/src/tests/integration/reputation_test.go',
 'dev/src/api/tests/reputation_http_test.go','dev/src/frontend/packages/core/tests/reputation.test.ts']
REFS=sorted(set([p.relative_to(ROOT).as_posix() for p in (ROOT/'dev/src/internal/reputation').glob('*.go')]+TESTS+[
 ANNEX,CONTRACT,TOOL,'dev/开发轮次执行规则.md','docs/技术开发/database/migrations/'+MIGRATION,
 'dev/src/internal/persistence/migrations/'+MIGRATION,'dev/src/internal/persistence/migrations/source-v27.json',
 'dev/src/api/internal/http/reputation.go','dev/src/api/internal/http/server.go','dev/src/api/internal/http/routes.go',
 'dev/src/api/internal/http/routes.json','dev/src/api/cmd/p11-api/main.go','dev/src/internal/identity/sessions.go',
 'dev/src/frontend/packages/core/src/reputation.ts','dev/src/frontend/packages/core/src/model.ts','dev/src/frontend/packages/core/src/index.ts',
 'dev/src/web/src/reputation.tsx','dev/src/web/src/main.tsx','dev/src/web/src/styles.css',
 'dev/src/miniapp/src/components/reputation.tsx','dev/src/miniapp/src/pages/order/index.tsx','dev/src/miniapp/src/pages/service/index.tsx','dev/src/miniapp/src/app.css',
 'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json']))
TASKS={'DEV-03','DEV-08','DEV-10','DEV-45','DEV-46','DEV-48','DEV-50','DEV-51','DEV-53','DEV-54','DEV-56'}
ITEMS=[('188','原成交双方评价与真实资格源码','原C2C双方、正额资格/原已确认付款、明确公开同意与三维评分，一方一单一次；未编译运行'),
 ('189','可解释信誉及独立资金分类源码','180天每买方最近合格可见样本一票；测试/关联/退款/争议、独立资金和隐藏数量，零样本不造五星'),
 ('190','独立人工治理及证据门槛源码','SUPPORT不能处理自己的交易；白名单动作/理由，确认操纵需独立当前AUDITOR证据，不改资金/设备资格'),
 ('191','双方申诉与原生追加历史源码','当前版本申诉、不同审核人、维持/改变原处理、完整历史分页；027四表/视图/触发器与索引仅源码'),
 ('192','八HTTP与同原生宿主接线源码','既有createReview和INT139—145、同DB/当前会话角色、CSRF/严格字段/分页/原键恢复；027未迁移'),
 ('193','React与Taro评价信誉页面源码','原订单评价申诉/服务页信誉/Web独立复核，严格DTO/账号隔离/原正文未知恢复/晚到拒绝；未渲染验证'),
 ('194','RP资格治理恢复测试源码','39项新增Go/原生SQL/HTTP/TypeScript测试定义全部未编译运行；合成SANDBOX不证明生产成交或真实渠道'),
 ('195','RP完整约束及双语源码台账','50项约束、独立源合同、双语README/更新与56任务222子项完整登记；不是全量轮次完成')]
REQ=[
 ('原C2C主体','从原订单读取双方；评价对方，卖方评价买方不混入自身公开分'),
 ('正额真实资格','原trade_qualifications正额记录；只付款、读回执或自报usage均不授资格'),
 ('原确认付款','读取同原订单SETTLED及一致环境，不接受截图、布尔成功或新的外部账户'),
 ('同订单版本','创建引用当前原订单版本；未确认写入保留原方法/路径/键/正文'),
 ('每方一次','原reviews(order_id,author_id)唯一及同订单锁序；新键不能重复'),
 ('明确公开同意','review_public_v1本人明确勾选，不默认同意、不代替生成内容授权'),
 ('明确关联声明','relationship_declared必须明确true/false；同单任一方声明影响关联分类'),
 ('总体及三维','总体/稳定性/沟通/描述一致性各1—5，不伪造默认缺失维度'),
 ('文字边界','最多2000 Unicode字符/有效UTF8，无控制字符；不收推理正文或密钥字段'),
 ('普通文字渲染','React/Text转义渲染，评价与申诉无HTML注入入口'),
 ('当前角色','创建需原方当前角色；读取/申诉沿当前账号及原订单当事人保留，普通SDK key/设备不可用'),
 ('重放前授权','原用户/会话和订单归属在幂等回复前复核，创建复核当前角色，退出供给不抹去原申诉权'),
 ('幂等原回复','原键改正文拒绝；旧回复是原确认，展示再查当前投影'),
 ('测试样本隔离','SANDBOX单独展示、不进入普通生产评分，不冒充真实成交证据'),
 ('关联样本隔离','SELF/COUNTERPART声明单独显示并排除普通评分，不等于刷单判决'),
 ('重复交易信号','30天至少三笔正额资格订单标识REPEAT_COUNTERPART_30D，不自动惩罚'),
 ('独立资金维度','PAID/待退款/部分/全额/异常/未确认独立于样本类，测试退款不互相覆盖'),
 ('独立争议维度','dispute_open及disputed_samples保留，不被关联或测试类别遮盖'),
 ('当前退款事实','从原refunds读取，不删评价、不改资格、不在评价服务重复退款'),
 ('180天窗口','事务同一时刻、同数据库快照；不声明终身累计或收益保证'),
 ('每买方一票','只取每买方最近一条VISIBLE/QUALIFIED评价，重复订单不造独立买方'),
 ('零样本明确','分数为0且明确暂无样本，不造默认五星或借测试样本补分'),
 ('整数精度','分数按百分位整数返回；总体/三维/样本数交叉校验'),
 ('公开最小身份','公开条目无原订单/买方/付款/审核人标识或申诉说明'),
 ('隐藏数量透明','HELD/REMOVED仅返回数量，隐藏文字不进入公开条目或分数'),
 ('评价不作资格','服务体验与设备/模式/隐私/内核/许可/收入证据分离'),
 ('独立人工角色','SUPPORT当前有效且非原双方；不新增财务或设备权限'),
 ('动作理由白名单','HOLD/REMOVE/RESTORE/CONFIRM与理由对应，不接受付费删评/任意金额'),
 ('操纵结论有证据','PROVEN_MANIPULATION须同原scope、当前独立AUDITOR批准证据，保留ID/digest'),
 ('原评分文字不可改','原review/order/author/subject/contract/qualification不被新请求覆盖'),
 ('连续治理版本','每次决定引用当前head并追加下一版本；展示状态须匹配最新决定'),
 ('双方可申诉','每方针对同版本一次，有限理由与1000字符说明，不强交内容密钥'),
 ('不同人复核','申诉结论不得由被申诉/当前决定处理人或原交易双方作出'),
 ('维持不假改判','UPHELD用CONFIRM保留状态并追加版本；OVERTURNED须改变展示'),
 ('原历史不可删','决定/申诉/结果追加不可覆盖，解除限制追加新版本'),
 ('完整历史分页','最大50/页，按不可变ID升序非时间序；详情最多10待处理申诉'),
 ('队列当前权限','只读HELD/未处理申诉且排除本人交易，不把队列访问当审核批准'),
 ('资金只读','评价治理不写付款/退款/预算/成交资格/镜像账，不产生二次出款'),
 ('事件最小化','同事务审计/outbox只有review/版本/政策，无评价正文或推理内容'),
 ('原生持久化','仅027四表/只读视图/触发器/索引，主评价仍沿原reviews'),
 ('原冻结字节','001—026及端侧/第三方不改；027/source登记后也冻结，只追加028+'),
 ('八HTTP实际接线','既有createReview编号保留，INT139—145显式登记，同原DB宿主'),
 ('账户传输规则','原WEB Cookie/Origin/CSRF或MINIAPP Bearer，写入必须原幂等键'),
 ('严格请求响应','未知正文/重复及非规范query拒绝；DTO不将数组等强转成权限字符串'),
 ('账号原记录','只保存明确公开/本人申诉的原控制正文；不存session token/prompt/生成结果/钥'),
 ('未知结果保留','恢复原键/正文；损坏/越权/未知记录不清空后重发一条'),
 ('晚到响应隔离','账号/原订单/卖家切换拒绝旧回复，不填回其他主体界面'),
 ('双端既定设计','Taro优先/React Vite、新粗野主义既定组件；小时/M token单位保持'),
 ('仅源码测试定义','39项定义未编译运行，SANDBOX/合成身份不证明真实资金/模型/评分'),
 ('完整范围保持','56任务222子项未验收；DEV49/40等未被评价申诉代替，DEV55延后/DEV32无证明关闭')]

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
 spec=importlib.util.spec_from_file_location('rp_contract_authoring',ROOT/'scripts/白皮书契约数据.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
 authored=module.make_openapi();api=load('docs/白皮书/contracts/openapi-control-v3.0.json');registry=load('dev/planning/编号登记-v1.0.json');routes=load('dev/src/api/internal/http/routes.json')
 for schema in SCHEMAS+['ReviewWrite']:api['components']['schemas'][schema]=deepcopy(authored['components']['schemas'][schema])
 for number,(operation,_,_) in enumerate(OPERATIONS,139):
  code=f'INT-{number:03d}'
  if operation in registry['operations'] and registry['operations'][operation]!=code:raise ValueError('Keep registered operation numbers')
  if any(k!=operation and v==code for k,v in registry['operations'].items()):raise ValueError('Do not reuse existing INT')
  registry['operations'][operation]=code
 for operation,method,path in ACTIVE:
  api['paths'].setdefault(path,{})[method.lower()]=deepcopy(authored['paths'][path][method.lower()])
  item={'operation_id':operation,'method':method,'path':path,'handler':operation,'anonymous':False};prior=next((r for r in routes['operations'] if r['operation_id']==operation),None)
  if prior is not None and prior!=item:raise ValueError('Keep existing HTTP registration')
  if prior is None:routes['operations'].append(item)
 for table,code in TABLES.items():
  if table in registry['tables'] and registry['tables'][table]!=code:raise ValueError('Keep registered table numbers')
  if any(k!=table and v==code for k,v in registry['tables'].items()):raise ValueError('Do not reuse existing DATA')
  registry['tables'][table]=code
 routes['scope']='106 original control/content/E2E/reputation source HTTP registrations; subjective trade reviews never grant device/privacy/usage/payment authority. SOURCE_ONLY.'
 for name,value in [('docs/白皮书/contracts/openapi-control-v3.0.json',api),('dev/planning/编号登记-v1.0.json',registry),('dev/src/api/internal/http/routes.json',routes)]:dump(name,value)
 raw=(ROOT/'docs/技术开发/database/migrations'/MIGRATION).read_bytes();target=ROOT/'dev/src/internal/persistence/migrations'/MIGRATION
 if target.exists() and target.read_bytes()!=raw:raise ValueError('027 registered original bytes frozen; append 028+')
 if not target.exists():target.write_bytes(raw)
 digest=hashlib.sha256(raw).hexdigest();meta={'source':'docs/技术开发/database/migrations/'+MIGRATION,'source_sha256':digest,'migration':MIGRATION,'migration_sha256':digest,'policy':'027 original trade review/independent governance, SOURCE_ONLY/unapplied; existing payment and qualification facts read-only'}
 name='dev/src/internal/persistence/migrations/source-v27.json'
 if (ROOT/name).exists() and load(name)!=meta:raise ValueError('Keep registered 027 source metadata')
 if not (ROOT/name).exists():dump(name,meta)
 return {'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
def inventory():
 tests=[]
 for source in TESTS:
  raw=(ROOT/source).read_text(encoding='utf-8');names=re.findall(r'^func (Test\w+)\(',raw,re.M) if source.endswith('.go') else re.findall(r"^test\('([^']+)'",raw,re.M)
  for name in names:tests.append({'id':f'RP-T{len(tests)+1:03d}','name':name,'source':source,'kind':'TYPESCRIPT_SOURCE' if source.endswith('.ts') else 'NATIVE_SQL_SOURCE' if '/integration/' in source else 'HTTP_SOURCE' if '/api/tests/' in source else 'GO_SOURCE','status':'SOURCE_ONLY_NOT_EXECUTED'})
 return tests
def main():
 counts=register();tests=inventory()
 remaining=['DEV49通用订单争议/选择性内容披露','DEV40实际个人卖家渠道结算','真实审核证据/退款争议交叉链/生产评分及真机性能页面验证',
 'Sub2API、LMA/JNI/媒体、可信配对/批准更新、独立用量/正式接受、密文未知状态恢复/全局流控及全部其他56/222生产接线与测试源码']
 text=('RP新增原成交双方评价/公开同意/原资格与付款校验、一单去重、独立资金/争议/关联信号与180天每买方一票信誉、独立治理证据门槛/追加申诉历史、八HTTP同宿主及React/Taro原操作恢复源码。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径；027/DATA097—100仅源码未迁移。"
  '评价不是设备/隐私/收益证据，不改资金/资格；通用争议及实际结算等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'RP001—050','annex':ANNEX,'source_contract':CONTRACT,'original_trade_review_eligibility_projection_governance_http_ui_source_wired':True,
  'subjective_review_is_device_privacy_income_or_money_evidence':False,'general_dispute_or_settlement_implemented':False,'source_migration':MIGRATION,'migration_applied':False,
  'compiled_or_executed':False,'real_production_trade_device_payment_verified':False,'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),'remaining':remaining,**counts}
 registry=load('dev/planning/编号登记-v1.0.json')
 operations=[{'id':registry['operations'][o],'operation_id':o,'method':m,'path':p} for o,m,p in ACTIVE]
 dump(CONTRACT,{'profile_id':'P11_ORIGINAL_TRADE_REPUTATION_SOURCE_1','authority':ANNEX,'source_refs':REFS,'development_policy':'dev/开发轮次执行规则.md',
  'policy_id':'P11_TRADE_REPUTATION_1','visibility_consent_version':'review_public_v1','public_window_days':180,'maximum_public_rows':50,'operations':operations,
  'requirements':[{'id':f'RP-{i:03d}','title':title,'constraint':constraint,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,constraint) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['original_trade_reputation_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['original_trade_reputation_source_limit']=text
   for step in task['steps']:
    step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+REFS))
    if task['id']=='DEV-50':step['code_status']='IN_PROGRESS'
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['original_trade_reputation_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+REFS));task['current_validation_status']='NOT_EXECUTED'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-01 CODE_FIRST：RP001—050 / IMP188—195；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'original_trade_reputation_test_definitions':{'tests':tests,'status':'SOURCE_ONLY_NOT_EXECUTED'}});stage['source_files']=sorted(set(stage.get('source_files',[])+REFS))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。188—195仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项新增测试定义全部未编译运行；027未迁移，无新截图录像。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[RP-001—050]({ANNEX})：{text} 本次{len(tests)}项新测试定义全部未编译运行；合成SANDBOX签名链不证明真实生产成交、模型或资金，无新截图/录屏。'
 en=(f'R026 adds [RP-001–050]({ANNEX}): original paid/qualified C2C mutual reviews with explicit public consent and service dimensions, one review per party/order, independent financial/dispute classifications, explainable association signals, one newest eligible vote per buyer over 180 days, independent manual moderation and append-only appeal history. '
  'Eight original HTTP handlers are wired into the same database/native host and current account roles. React/Vite and React/Taro expose original-order reviews/appeals and seller reputation, plus an independent Web review desk. Pending writes retain the original key/path/body in an owner-partitioned public-review journal; credentials and inference content are not stored. '
  'Use the existing original order to read eligibility, explicitly consent to public service text and submit once; use the original pending operation after an unknown reply. Seller pages separate test/association/refund/dispute samples and disclose withheld counts. Zero samples show no score. Staff must be independent of both original parties; appeal reconsideration requires another reviewer. A manipulation verdict requires current independently approved original-scope evidence. '
  f'{len(tests)} new test definitions remain uncompiled/unexecuted. Migration 027 (four tables/view/guards/indexes) is source only and unapplied. Synthetic SANDBOX funding/admission/metering fixtures prove no real trade, production score, model, device or payment. '
  f"Current counts: {counts['planned_control_operations']} planned controls / {counts['registered_control_schemas']} schemas / {counts['platform_tables']} tables / {counts['control_http_operations']} control HTTP handlers, plus three platform and three local SDK paths. "
  'Reviews grant no device/privacy/income qualification and never move money. General order disputes/selective disclosure, actual seller settlement, JNI/media, independent usage/acceptance, unknown-state recovery, global flow/capacity and all 56 tasks/222 steps remain open. No new screenshots/recordings. The same CODE_FIRST round remains incomplete; batch validation waits for all production and test source.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S);body=body.replace('以上 BR 说明','以上 RP 说明').replace('The BR notice above','The RP notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-RP-CURRENT -->\n'+content+'\n<!-- /R026-RP-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[RP-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/14-前端路由状态与接口集成.md']:section(name,zh.replace('(docs/技术开发/','('))
 for name,prefix in [('dev/src/internal/reputation/README.md','(../../../../docs/'),('dev/src/frontend/README.md','(../../../docs/')]:section(name,zh.replace('(docs/',prefix)+'\n\n'+en.replace('(docs/',prefix))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧BR/BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖RP状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—027平台双份SQL/source、已登记端侧DDL/source及固定JCS源/许可证原字节冻结，只追加028+。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| RP-{i:03d} | {title} | {constraint} |' for i,(title,constraint) in enumerate(REQ,1))+'\n\n| 控制编号 | 方法 | 路径 | 操作 |\n|---|---|---|---|\n'+'\n'.join(f"| {o['id']} | {o['method']} | {o['path']} | {o['operation_id']} |" for o in operations)+'\n\n| 测试编号 | 定义 | 源码 | 类型 | 状态 |\n|---|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | {t['kind']} | 未编译/未运行 |" for t in tests))
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8').replace('reviews disputes appeals evidence_grants"','reviews disputes appeals evidence_grants review_contexts review_decisions review_appeals review_appeal_outcomes"').replace('50:"createReview"','50:"createReview getOrderReviews getTradeReview getSellerReputation createReviewAppeal listReviewModerationQueue decideReviewModeration getReviewHistory"')
 if "'original_trade_reputation_source':" not in body:body=body.replace("      'unproven_capabilities':","      'original_trade_reputation_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','original_eligibility_projection_governance_http_ui_source_wired':True,'migration_applied':False,'compiled_or_executed':False,'full_scope_complete':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'RP001—050 / IMP188—195','unexecuted_test_definitions':len(tests),'requirement_rows':len(REQ),**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
