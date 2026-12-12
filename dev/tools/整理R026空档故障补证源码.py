"""One-shot RGF source and document inventory. Never executes product code."""
from pathlib import Path
import hashlib,json,re
ROOT=Path(__file__).resolve().parents[2]
MIG='036_rental_gap_faults.sql'
SQL='docs/技术开发/database/migrations/'+MIG
COPY='dev/src/internal/persistence/migrations/'+MIG
INDEX='dev/src/internal/persistence/migrations/source-v36.json'
ANNEX='docs/技术开发/附录-租赁采样空档独立故障补证源码.md'
CONTRACT='docs/技术开发/contracts/rental-gap-fault-source-v1.json'
PLAN='dev/progress/code-first-plan.json'
STATUS='dev/progress/implementation-status.json'
STAGE='dev/progress/R026-code-stage.json'
LEDGER='dev/progress/R026-恢复后的全量开发台账.md'
PROGRESS='dev/progress/R026-全量代码阶段进展.md'
T=['client/protocol/rentalmeter/gap_test.go','client/cmd/p11-node/rental_gap_meter_test.go','internal/rental/meter_gaps_test.go','tests/integration/rental_gaps_test.go','api/tests/rental_gaps_http_test.go','frontend/packages/core/tests/rental-gap.test.ts']
CODE=['client/protocol/rentalmeter/gap.go','client/protocol/rentalmeter/record.go','client/cmd/p11-node/rental_gap_meter.go','client/cmd/p11-node/main.go','internal/rental/gap_prepared.go','internal/rental/gap_queries.go','internal/rental/gap_verification.go','internal/rental/meter_gaps.go','internal/rental/meter_history.go','internal/rental/meter_history_store.go','internal/rental/meter_history_validation.go','internal/rental/meter_statement.go','internal/rental/meter_acceptance.go','internal/rental/service.go','api/internal/http/rental_gaps.go','api/internal/http/routes.go','api/internal/http/routes.json','frontend/packages/core/src/rental-gap.ts','frontend/packages/core/src/rental-billing.ts','frontend/packages/core/src/rental-meter.ts','frontend/packages/core/src/index.ts','frontend/packages/core/src/model.ts','web/src/main.tsx','web/src/rental-gap.tsx','web/src/rental-billing.tsx','miniapp/src/components/rental-billing.tsx','tests/integration/rental_intervals_test.go','internal/rental/meter_history_test.go','frontend/packages/core/tests/rental-billing.test.ts']
REFS=[SQL,COPY,INDEX,ANNEX,CONTRACT,'dev/tools/'+Path(__file__).name,'scripts/白皮书契约数据.py','scripts/技术开发数据.py','dev/planning/编号登记-v1.0.json']+['dev/src/'+name for name in CODE+T]
ITEMS=[('原会话采样空档','限已启动且停止的原会话；固定版本、时限、首尾及左右原报告。'),('独立故障方法资格','明确预批新方法，原普通候选计量资格不追溯升级；复核准备设备与物理摘要。'),('离线独立记录签名','独立签名域、原记录和分段绑定，新建文件，不执行设备探测。'),('补证归档与审核','原计量人提交、原独立审核人后续事务审批，拒绝或撤销后显式更正，保留事件。'),('双链整会话计算','候选和空档分别串联，补证只核实故障；完全未知不生成零费用。'),('账单原时钟和状态','分开起点和硬截止，原会话查询只投影已有接受账务；旧版只读。'),('实际补证接口','INT-202—208 同一租赁服务，按原角色、会话和原键处理。'),('Web 审核台与双端账单','展示外部记录编号、摘要及故障时长；按页联核两链左右相邻报告，错误页游标不推进。'),('036 前向存储','DATA-142—144，独立分段与账务核对，前向修正 035 未初始化记录别名。'),('跨层回归源码','协议/CLI/Go 计量/数据库事务/HTTP/双端共享 TS 测试定义；未执行。')]
REQ=[
'空档只在原租赁已启动且停止后按 min(stopped, hard) 确定；原时钟不可延长。',
'前导、内部、尾部和全程无候选均绑定原报告总数、末报告摘要及左右相邻报告；缺侧为 64 位零。',
'原买方、卖方、设备、资源、远端代数、环境与清单不可替换；设备准备档原始签名独立核对。',
'方法 INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2 需另行预批，旧方法仅对原候选有效。',
'来源资格在原空档开始前获批；资格、角色、原设备和宿主配置当前仍有效。',
'外部归属及端点原记录分开引用，分段内和段间记录编号不同，不上传业务内容。',
'仅 FAULT 或 UNKNOWN；正向可用记录不能在无候选时补计收费。',
'归属错配或端点不可用才是故障；仅未知时原预算保持，暂计金额也缺省。',
'每份记录 1—5 个连续、交替、无重叠的分段覆盖整段原空档，UTC 最多微秒。',
'独立记录、提交、批准不得超过原空档结束后 24 小时，超窗继续待独立处置。',
'签名 transcript 为固定 ASCII/LF，原上下文、来源、记录摘要和每段时间状态均被签入。',
'离线签名使用绝对路径、有限文件、显式确认，输出 CREATE_NEW，不自动上报或发款。',
'每会话最多 64 份空档记录，单一原空档最多 4 次提交；拒绝或撤销后才可显式更正。',
'提交者不能自审；审批和提交分属不同事务；审核、撤销、事件和原字节只追加。',
'读取空档边界每页 20，审核记录每页 10，账单空档每页 16，设备候选每页 32。',
'原始计算上下文分别锚定候选和补证链；v2 汇总追加补证计数、资格计数、故障纳秒与末摘要。',
'仅当前合格补证中的故障减少未知及未报告时长；可用纳秒、费率和计价原合同不变。',
'计费毫秒只在整会话累计后 floor 一次，原小时有理价格只 ceil 一次，绝不按页或媒体件数计费。',
'全程已证实故障可形成已知零费待确认，不是买方已接受、退款成功、渠道到账或物理释放。',
'锁等待后按同一时点核对资格，后续新增原报告、审核、更正、撤销、版本或配置变化使旧声明不可再接受。',
'旧 v1 保留原字节和摘要算法可读；新计算只用 v2，已接受事实不静默冲销。',
'计算只允许原买卖方；末修订仅供原买方对已停止且证据完整的账单使用。',
'账单内两条链分别分页核对，补证边界须匹配原候选两侧摘要及端点；失败页不推进。',
'原操作保存后才发出，恢复固定 owner/base/会话/路径/正文和键；登出后晚到回执不复原账户。',
'补证读取、审核及回执不接触资金，接受仍由原买方明确决定，物理锁仍须原清理事实。',
'001—035、端侧 DDL 与上游冻结，036 只登记未迁移；同一 R026 全范围后统一验证。']
ZH='RGF｜租赁采样空档已接入独立故障补证、分权审核和双链账单。空档不能增加收费时长；完全未知不显示金额，也不释放预算。已核实的全程故障仍须原买方确认。新增 INT-202—208、DATA-142—144；036 仅源码，未迁移、未编译、未执行测试，暂无真实设备、独立计量或支付资格结论。'
EN='RGF | Rental gaps now have a separate fault-only evidence and review path. The Web and Taro bill checks both history chains and their adjacent reports. Missing samples never add billable time. An entirely unknown period has no amount and keeps the reservation; a verified full outage still requires buyer acceptance. INT-202–208 and DATA-142–144 are source only. Migration 036, builds, tests, hardware, meter and payment qualification remain unverified.'
NL=chr(10)
def read(name):return (ROOT/name).read_text(encoding='utf-8')
def write(name,text):
 p=ROOT/name;ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else NL;p.write_bytes(text.replace('\r\n',NL).replace(NL,ending).encode())
def dump(name,obj):write(name,json.dumps(obj,ensure_ascii=False,indent=2)+NL)
def main():
 if any((ROOT/n).exists() for n in [COPY,INDEX,ANNEX,CONTRACT]):raise RuntimeError('RGF already materialized; do not replay')
 plan,status,stage=[json.loads(read(n)) for n in [PLAN,STATUS,STAGE]]
 if stage['implemented_items'][-1]['id']!='IMP-R026-334':raise RuntimeError('later progress must not be overwritten')
 append=[dict(id=f'IMP-R026-{i}',title=title,status=body+' 仅源码。') for i,(title,body) in enumerate(ITEMS,335)]
 tests=[]
 for name in T:
  path='dev/src/'+name
  pattern=r'^func (Test\w+|Fuzz\w+)\(' if name.endswith('.go') else r"^test\('([^']+)'"
  for case in re.findall(pattern,read(path),re.M):tests.append(dict(id=f'RGF-T{len(tests)+1:03}',name=case,source=path,status='SOURCE_ONLY_NOT_EXECUTED'))
 pending=list(status['rental_complete_meter_integration']['remaining']);pending[0]='真实独立观测器、原始物理记录、方法资格和超窗/超限故障归责、争议复核；证据不足时继续保留 UNKNOWN 及预算。'
 raw=(ROOT/SQL).read_bytes();sha=hashlib.sha256(raw).hexdigest();(ROOT/COPY).write_bytes(raw)
 dump(INDEX,dict(source=SQL,source_sha256=sha,migration=MIG,migration_sha256=sha,policy='036 fault-only gaps, independent prequalification, two immutable history chains; source only, unapplied; never create billable time or physical release'))
 dump(CONTRACT,dict(schema='p11.rental-gap-fault-source/1',authority=ANNEX,phase='CODE_FIRST',controls=[f'INT-{i}' for i in range(202,209)],tables=[f'DATA-{i}' for i in range(142,145)],requirements=[dict(id=f'RGF-{i:03}',constraint=x,status='SOURCE_ONLY_UNVERIFIED') for i,x in enumerate(REQ,1)],tests=tests,remaining=pending,validation='NOT_RUN'))
 integration=dict(status='SOURCE_ONLY_UNVERIFIED',annex=ANNEX,source_contract=CONTRACT,source_refs=REFS,test_definition_count=len(tests),compiled_or_executed=False,independent_unreported_gap_evidence_wired=True,automatic_gap_charging=False,paid_renewal_production_complete=False,actual_meter_or_funds_qualified=False,migration=MIG,migration_applied=False,full_round_complete=False,remaining=pending)
 for doc in [plan,status,stage]:
  doc['rental_gap_fault_integration']=integration;doc['latest_source_notice']=ZH
  doc['rental_complete_meter_integration'].update(independent_unreported_gap_evidence_wired=True,remaining=pending)
 for tasks in [plan['tasks'],status['tasks']]:
  for task in tasks:
   if task['id'] in {'DEV-12','DEV-14','DEV-33','DEV-34','DEV-35','DEV-36','DEV-38','DEV-39','DEV-45','DEV-46','DEV-53','DEV-56'}:
    task.update(gap_fault_source_limit=ZH,current_validation_status='NOT_EXECUTED',current_source_refs=sorted(set(task.get('current_source_refs',[])+REFS)))
 status['activity_source']='RGF / IMP-R026-335—344；'+ZH
 stage['implemented_items']+=append;stage['tasks']=status['tasks'];stage['source_files']=sorted(set(stage['source_files']+REFS));stage['rental_gap_fault_test_definitions']=tests
 for path,value in [(PLAN,plan),(STATUS,status),(STAGE,stage)]:dump(path,value)
 rows=NL.join(f"| {v['id']} | {v['title']} | {v['status']} |" for v in append)
 todo=NL.join(f'{i}. {x}' for i,x in enumerate(pending,1));summary=f'新增 {len(tests)} 项测试定义，均未编译执行。208 个规划控制，182 个 HTTP 控制，144 张平台表。'
 for name in [PROGRESS,LEDGER]:
  text=read(name);end=text.index(NL,text.index('| IMP-R026-334 |'));after=text.index('实施状态：' if name==PROGRESS else '## 全部56项原任务仍保留',end)
  part=ZH+NL+NL+summary if name==PROGRESS else '## 本阶段仍待完整接线'+NL+NL+todo
  write(name,text[:end]+NL+rows+NL+NL+part+NL+NL+text[after:])
 notes=['# 租赁采样空档独立故障补证','',ZH,'',summary,'','## 如何处理一份空档','','1. 原设备准备后、空档开始前，独立来源必须以新增方法申请并经不同审核人批准。既有时段资格不自动升级。','2. 原会话实际进入停止流程后，在 Web 账户页读取空档，使用相邻报告元数据对应的规范上下文。左侧序号 0 指会话起点。','3. 独立计量方自行核对、保管外部归属和端点原记录。离线命令只签外部记录，不采集或合成测量，输出必须是新文件。','','    p11-node sign-rental-gap -source <absolute-source> -signer <absolute-signer> -gap-context <absolute-context> -output <new-absolute-bundle> -confirm-independent-records','','4. 将签名工件交给原计量方提交；指定审核人核对编号、摘要和原记录后批准或拒绝。更正需要前次拒绝或撤销。','5. 买方或卖方重新生成整会话账单。先读空档链，再按原报告顺序对两侧边界。接受前服务端重新计算，历史签名不代表物理真值。','','## 计量与兼容','','原设备核实可用时长不变。累计故障等于候选故障加合格空档故障，剩余未报告时长等于原会话窗口减候选覆盖再减已证实空档故障。仅未知分段不产生金额。历史 v1 只读，新增声明使用 v2；036 前向替换 035 的账单触发器，不回写旧 SQL。','','## 约束','']+[f'- RGF-{i:03}　{x}' for i,x in enumerate(REQ,1)]+['','## 回归定义（NOT_RUN）','']+[f"- {x['id']}　{x['name']}" for x in tests]+['','## 后续完整工作','',todo]
 write(ANNEX,NL.join(notes)+NL)
 for name,body in [('dev/repository/README.en.md.in',EN),('dev/repository/README.zh-CN.md.in',ZH),('dev/progress/README.md',ZH),('CHANGELOG.md',EN),('CHANGELOG.zh-CN.md',ZH)]:
  head,other=read(name).split(NL,1);prefix='../../' if name.startswith('dev/progress') else ''
  section='- '+body if name.startswith('CHANGELOG') else body+NL+NL+f'[RGF / 故障补证]({prefix}{ANNEX}) · [R026 / 56 tasks]({prefix}{LEDGER})'
  write(name,head+NL+NL+section+NL+other)
 print(json.dumps(dict(ledger='IMP-R026-335..344',tasks=len(plan['tasks']),steps=sum(len(x['steps']) for x in plan['tasks']),tests_not_run=len(tests),migration_source_sha256=sha),ensure_ascii=False))
if __name__=='__main__':main()
