"""SB source/document authoring only. No build/test/check/migration/runtime."""
from collections import Counter
from copy import deepcopy
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[2]
ANNEX='docs/技术开发/附录-Sub2API固定源码与有界协议转换.md'
CONTRACT='docs/技术开发/contracts/sub2api-bounded-source-v1.json'
TOOL='dev/tools/整理R026Sub2API源码.py'
MARKER='## R026 SB-001—050 Sub2API固定源码与有界转换 / Pinned Sub2API protocol bridge source'
COMMIT='f53641e53c8da5efd959595c1eac696bdc0a3a57'
PROFILES=[('P11_CHAT_TO_RESPONSES_TEXT_BUFFERED_1','OPENAI_CHAT','OPENAI_RESPONSES'),('P11_CHAT_TO_MESSAGES_TEXT_BUFFERED_1','OPENAI_CHAT','ANTHROPIC_MESSAGES'),
 ('P11_RESPONSES_TO_CHAT_TEXT_BUFFERED_1','OPENAI_RESPONSES','OPENAI_CHAT'),('P11_RESPONSES_TO_MESSAGES_TEXT_BUFFERED_1','OPENAI_RESPONSES','ANTHROPIC_MESSAGES'),
 ('P11_MESSAGES_TO_CHAT_TEXT_BUFFERED_1','ANTHROPIC_MESSAGES','OPENAI_CHAT'),('P11_MESSAGES_TO_RESPONSES_TEXT_BUFFERED_1','ANTHROPIC_MESSAGES','OPENAI_RESPONSES')]
TESTS=['dev/src/gateway/sub2compat/bridge_test.go','dev/src/gateway/core/bridge_test.go']
TASKS={'DEV-01','DEV-07','DEV-11','DEV-17','DEV-25','DEV-26','DEV-28','DEV-30','DEV-31','DEV-52','DEV-53','DEV-54','DEV-56'}
ITEMS=[('212','Sub2API固定来源及原文源码','固定commit/blob/SHA-256和27原文；原字节及许可冻结，未构建'),
 ('213','协议依赖裁剪源码','21协议派生Go文件及两份纯辅助选择；不继承账户池/钱包/OAuth/正文捕获/上游服务器和依赖'),
 ('214','六对请求转换与语义预检源码','独立BUFFERED档位；保留文本/角色/上限/采样/停止条件，原摘要不变，缺等价在准入前拒绝'),
 ('215','原始响应和基础用量转换源码','原生及目标双重解析、文字/终态/真实总量相同；不补0详情或丢非零细分'),
 ('216','有界完整响应及标准SSE源码','完整原文档后才渲染；全帧/成功尾预编码并校目标状态，64KiB事件/2MiB帧/1024帧，未测性能'),
 ('217','固定卖家转发核生产库接线','原Binding/Grant/secret_ref、精确后端路径/认证、取消与不重试；旧原生profile不扩大，新转换尚未发布'),
 ('218','测试定义及原生源码交付材料','新增协议/真实原生HTTP夹具测试定义、源码构建说明和LGPL通知；全部未编译运行，无二进制'),
 ('219','SB约束与完整进度双语说明','50约束、双语README/日志与全56/222；DEV28进行中，真正增量/完整profile/全量其余接线继续待')]
REQ=[
 ('原C2C不变','原卖家、合同、路由、模型和scope由原Binding决定，转换器不能换主体'),
 ('不引入账户池','没有跨seller选择、轮转、限流兜底或自动代购'),
 ('不引入钱包','不复用上游订阅扣费/独立余额/定价/第二账本'),
 ('不捕获正文','无正文日志/遥测/缓存服务，错误不回显模型包或私钥'),
 ('固定源码版本','固定f53641e53c8da5efd959595c1eac696bdc0a3a57，不把latest当激活版本'),
 ('原始出处记录','原Git tree/blob及SHA-256、路径和修改边界写SOURCE.json；这不是运行测试'),
 ('原始字节冻结','27原文位于Go模块外；不格式化或覆盖，升级须新快照'),
 ('明确21份派生','21 apicompat Go文件仅增通知和改本地import，保留原源码与来源'),
 ('纯辅助闭包','只抽所引用模型函数及反向map，不导入默认头、OAuth或嵌入系统指令'),
 ('模型启发式隔离','封装临时不透明模型名，不能按名字改采样/推理或添加系统内容'),
 ('依赖闭包独立','仅标准库及既有strictjson，不继承上游go.mod依赖、Gin/Redis/DB'),
 ('不用虚拟化安装','不执行Docker/WSL/VM/模拟器/容器及上游一键安装，native recipe仅源'),
 ('保留许可','固定README LGPL-3.0-or-later、上游署名、完整LGPL/GPL文本'),
 ('修改通知','派生和新增封装明确日期/变更；无关项目许可不被擅自覆盖'),
 ('源码与二进制区分','当前提供原/修改源码和构建材料；后续组合二进制须符合LGPL4源码或重链接义务'),
 ('纯转换无执行权','Pair不提供网络/文件/身份/付款/凭据/推理授权端口'),
 ('原权威接线','严格预检后调用原Authorizer/Grant，再lookup原seller/secret_ref'),
 ('六对显式映射','Chat/Responses/Messages两两映射，用标准路径及JSON，不新增私有模型入口'),
 ('独立档位ID','六个TEXT_BUFFERED_1各有客户端/后端方言，不冒称原生直通'),
 ('原生ID不替换','三既有TEXT_NATIVE_1及其原签名/当前批准不被新映射继承'),
 ('未发布仍关闭','当前route-contract/原生manifest发布只认旧原生三档，新映射不自动可售'),
 ('原生增量保留','原native SSE仍走原路径，不因加入依赖整体改缓冲'),
 ('缓冲语义披露','转换后端stream=false，完整文档后再输出客户端JSON/SSE；不宣称增量低首包延迟'),
 ('标准SDK正文','客户端仍只交标准OpenAI/Anthropic字段，不必填seller/route私有JSON'),
 ('严格输入','重复键、非法UTF-8/孤立代理项、null/未知效果字段和工具不默默忽略'),
 ('准入前限额','请求256KiB及core更小限额，失败不预留/授权或发后端'),
 ('原意图摘要','保留原请求摘要与稳定键，不以转换后的正文替换原幂等身份'),
 ('原最大输出','原max=1保持1，floor显式1，不沿上游默认提高到128'),
 ('文本角色等价','比较原文本/角色/顺序，不能把developer静默降成system或拼接丢字'),
 ('采样停止等价','temperature/top_p/stop无法等价时在准入前拒绝，不偷删付费意图'),
 ('含糊意图关闭','未知字段、重复model、两种max并存、状态化Responses或附件无授权不转换'),
 ('额外默认移除','不继承forced include/reasoning/always-stream或外部系统提示词'),
 ('实际模型固定','临时opaque只用于转换，发送仍恢复原绑定BackendModel，不猜厂商映射'),
 ('原生响应先验','先验原后端文档，再转换，再核客户端原生格式'),
 ('原响应文本不丢','精确比较纯文本，工具/推理等不支持项不得消失后报成功'),
 ('真实基础用量','实际原input/output和必要total存在并守恒；数值安全范围明确'),
 ('非零详情关闭','缓存/推理/音频等非零细分不静默丢掉，不合基本档返回未完成结果'),
 ('不补未知零详情','目标只投影原实际总量，不生成未报告的cached/reasoning/audio零值'),
 ('真终态相同','原始与目标completed/incomplete/refused分类相同；不用EOF Finalize补成功'),
 ('安全错误','固定安全码按客户端方言返回；无上游包、账号、正文或秘密'),
 ('全帧预编码','完整原始结果后编码全部SSE帧，先验证成功尾再写客户端成功头'),
 ('流资源有界','最终文档512KiB、事件64KiB、保留2MiB/1024帧，core更小限制取严'),
 ('UTF8切片','每片最多2048字节，字符边界完整，不截断或降画质/压规格'),
 ('目标状态机','所有帧经原生目标状态机，终态及必要usage与原文档相同才发送'),
 ('固定精确后端','Endpoint只能原绑定且恰好后端方言路径；无query/suffix/redirect或用户URL覆盖'),
 ('原号与取消','原授权硬截止/撤权继续取消原HTTP；不自动再POST/拼接另一次答案'),
 ('协议不是成交','候选usage/HTTP200/SSE不是独立计量/业务接受/资金释放或GPU停算证据'),
 ('E2E域不变','仅端侧可信明文域转换，平台盲转无钥；不授增强档、JNI或未完成内核资格'),
 ('仅源码定义','所有新增测试/构建recipe未运行，不称原生构建、SDK、性能、支付或许可全审通过'),
 ('全量阶段保留','56任务222子项继续开放；真正增量/完整字段/引擎发布/全局流控仍待，DEV32无证明OFF、DEV55延后')]

def load(name):return json.loads((ROOT/name).read_text(encoding='utf-8'))
def write(name,body):
 p=ROOT/name;p.parent.mkdir(parents=True,exist_ok=True);ending='\r\n' if p.exists() and b'\r\n' in p.read_bytes() else '\n';p.write_bytes(body.replace('\r\n','\n').replace('\n',ending).encode('utf-8'))
def dump(name,value):write(name,json.dumps(value,ensure_ascii=False,indent=2)+'\n')
def section(name,body):
 p=ROOT/name;prior=p.read_text(encoding='utf-8') if p.exists() else ''
 if MARKER in prior:
  start=prior.index(MARKER);end=prior.find('\n## ',start+len(MARKER));prior=prior[:start].rstrip()+('\n\n'+prior[end+1:] if end>=0 else '')
 write(name,prior.rstrip()+'\n\n'+MARKER+'\n\n'+body.strip()+'\n')

def main():
 source=load('dev/src/gateway/sub2compat/SOURCE.json');registry=load('dev/planning/编号登记-v1.0.json');api=load('docs/白皮书/contracts/openapi-control-v3.0.json');routes=load('dev/src/api/internal/http/routes.json')
 counts={'planned_control_operations':len(registry['operations']),'registered_control_schemas':len(api['components']['schemas']),'platform_tables':len(registry['tables']),'control_http_operations':len(routes['operations']),'native_sdk_data_plane_operations':3,'local_buyer_sdk_operations':3}
 refs=sorted(set([p.relative_to(ROOT).as_posix() for p in (ROOT/'dev/src/gateway/sub2compat').rglob('*') if p.is_file()]+[v['original'] for v in source['files']]+[
  '.gitattributes',ANNEX,CONTRACT,TOOL,'dev/tools/固定Sub2API协议源码.py','dev/开发轮次执行规则.md','dev/src/gateway/core/bridge.go','dev/src/gateway/core/bridge_test.go','dev/src/gateway/core/types.go','dev/src/gateway/core/json.go','dev/src/gateway/core/http.go','dev/src/gateway/core/README.md','dev/src/internal/routecontract/service.go','scripts/技术开发数据.py']))
 tests=[]
 for path in TESTS:
  for name in re.findall(r'^func (Test\w+)\(', (ROOT/path).read_text(encoding='utf-8'),re.M):tests.append({'id':f'SB-T{len(tests)+1:03d}','name':name,'source':path,'kind':'GO_NATIVE_HTTP_SOURCE' if '/core/' in path else 'GO_PROTOCOL_SOURCE','status':'SOURCE_ONLY_NOT_EXECUTED'})
 text=('SB固定Sub2API '+COMMIT+'，保留27原文/21协议派生及两份纯模型辅助源码、LGPL/GPL与来源/原生构建材料；六对显式BUFFERED文本转换接入固定卖家转发核，核原请求等价/文字/实际基础用量/终态、完整响应后有界SSE和原授权/精确后端/取消。'
  f"当前{counts['planned_control_operations']}控制规划/{counts['registered_control_schemas']}schema/{counts['platform_tables']}表/{counts['control_http_operations']}控制HTTP及3个平台SDK/3个本机SDK路径不变，无新SQL。"
  '新转换档位未发布，旧原生增量路径不扩大；真正增量跨方言、完整工具/缓存/媒体和合格引擎/路线接线等仍待。全部56任务222子项未验收，同一R026全量生产及测试源码齐备后集中验证，本次不是整轮完成。')
 integration={'status':'SOURCE_ONLY_UNVERIFIED','requirements':'SB001—050','annex':ANNEX,'source_contract':CONTRACT,'upstream_commit':COMMIT,'upstream_license':'LGPL-3.0-or-later','original_source_files':len(source['files']),'protocol_derivative_files':21,'new_profile_count':6,
  'source_fixed_semantic_bridge_original_bound_core_wired':True,'new_profiles_published':False,'converted_stream_kind':'BOUNDED_BUFFERED_SSE_AFTER_VALID_ORIGINAL_FINAL_DOCUMENT',
  'incremental_cross_dialect_complete':False,'migration_added_or_applied':False,'compiled_or_executed':False,'standalone_native_build_verified':False,'real_sdk_engine_payment_verified':False,
  'new_media_captured':False,'full_development_round_complete':False,'test_definition_count':len(tests),'remaining':['真正增量跨方言与工具/缓存/推理/媒体全字段及资格化原生引擎/路线发布','实际native构建/SDK/设备/性能/完整许可交付和全局4MiB资源证明，当前不运行','全56/222其余生产接线、LMA/JNI/媒体、独立E2E计量接受、配对/密文流控恢复、带费金融和对账等继续待；DEV32无证明关闭/DEV55延后'],**counts}
 dump(CONTRACT,{'profile_id':'P11_SUB2API_BOUNDED_SOURCE_1','authority':ANNEX,'source_refs':refs,'development_policy':'dev/开发轮次执行规则.md','source_manifest':'dev/src/gateway/sub2compat/SOURCE.json',
  'profiles':[{'id':id,'client_dialect':client,'backend_dialect':backend,'status':'SOURCE_ONLY_UNPUBLISHED','backend_stream':False,'client_json_or_buffered_sse':True} for id,client,backend in PROFILES],
  'limits':{'request_bytes':262144,'original_and_converted_document_bytes_each':524288,'event_bytes_with_allowance':65536,'retained_frame_bytes':2097152,'maximum_frames':1024,'maximum_text_slice_bytes':2048,'whole_system_4mib_proven':False},
  'requirements':[{'id':f'SB-{i:03d}','title':title,'constraint':rule,'status':'SOURCE_ONLY_UNVERIFIED'} for i,(title,rule) in enumerate(REQ,1)],'tests':tests,**integration})
 plan=load('dev/progress/code-first-plan.json');stage=load('dev/progress/R026-code-stage.json');status=load('dev/progress/implementation-status.json')
 for value in [plan,stage,status]:value['sub2api_protocol_integration']=deepcopy(integration);value['latest_source_notice']=text
 for task in plan['tasks']:
  if task['id'] in TASKS:
   task['code_status']='IN_PROGRESS';task['sub2api_protocol_source_limit']=text
   for step in task['steps']:
    step['implementation_refs']=sorted(set(step.get('implementation_refs',[])+refs))
    if task['id']=='DEV-28':step['code_status']='IN_PROGRESS'
 for task in status['tasks']:
  if task['id'] in TASKS:task['implementation_status']='IN_PROGRESS';task['sub2api_protocol_source_limit']=text;task['current_source_refs']=sorted(set(task.get('current_source_refs',[])+refs));task['current_validation_status']='NOT_EXECUTED'
  if task['id']=='DEV-28':task['remaining_detail']='固定commit/原文/许可/纯协议依赖裁剪及六对BUFFERED转换的原卖家转发库接线已有未运行源码。真正增量跨协议、完整工具/缓存/媒体、合格引擎及路由发布、实际原生独立构建/SDK/许可交付与全量组合验证仍待，原四子项均未验收。'
 status['goal_status']='ACTIVE';status['activity_source']='2026-12-02 CODE_FIRST：SB001—050 / IMP212—219；'+text
 for number,title,state in ITEMS:
  entry={'id':'IMP-R026-'+number,'title':title,'status':state};stage['implemented_items']=[i for i in stage['implemented_items'] if i['id']!=entry['id']]+[entry]
 stage.update({'complete':False,'validation_started_after_user_policy':False,'tasks':deepcopy(status['tasks']),'sub2api_protocol_test_definitions':{'tests':tests,'status':'SOURCE_ONLY_NOT_EXECUTED'}});stage['source_files']=sorted(set(stage.get('source_files',[])+refs))
 for name,value in [('dev/progress/code-first-plan.json',plan),('dev/progress/R026-code-stage.json',stage),('dev/progress/implementation-status.json',status)]:dump(name,value)
 lines=['# R026 全量代码阶段进展','','**进行中，SOURCE_ONLY / 未验证。** 同一56/222全部生产接线及测试源码后集中验证。212—219仅源码保存，不是整轮完成。','','| 编号 | 已写内容 | 实际状态 |','|---|---|---|']+[f"| {i['id']} | {i['title']} | {i['status']} |" for i in stage['implemented_items']]
 lines+=['',text,'',f'本次{len(tests)}项新增测试定义全部未编译运行；无新SQL/迁移或截图录像。','','实施状态：'+'；'.join(f'{k} {v}' for k,v in sorted(Counter(t['implementation_status'] for t in status['tasks']).items()))+'；222子项均未验收。','','| 编号 | 全部任务 | 当前状态 | 全部仍待收口子项 |','|---|---|---|---|'];current={t['id']:t for t in status['tasks']}
 for task in plan['tasks']:
  t=current[task['id']];lines.append(f"| {task['id']} | {task['title']} | {t['implementation_status']} | {'、'.join(t['remaining_step_ids'])} |")
 write('dev/progress/R026-全量代码阶段进展.md','\n'.join(lines)+'\n')
 lines=['# 全量代码优先实施清单','',text,'','执行规则：[CF-01—05](开发轮次执行规则.md)。同一R026不拆轮，全部未收口子项保留。','','| 子项 | 任务 | 未收口需求 | 代码状态 | 验收 |','|---|---|---|---|---|']
 for task in plan['tasks']:
  for step in task['steps']:lines.append(f"| {step['id']} | {task['title']} | {step['code_requirement']} | {step['code_status']} | {step['acceptance_status']} |")
 write('dev/全量代码优先实施清单.md','\n'.join(lines)+'\n')
 zh=f'R026新增[SB-001—050]({ANNEX})：{text} 本次{len(tests)}项新测试定义全部未编译运行；合成授权/原生HTTP不证明真实SDK、模型、支付、独立构建、许可全审或性能，无新截图/录屏。'
 en=(f'R026 adds [SB-001–050]({ANNEX}): pinned Sub2API {COMMIT}, 27 immutable original files, 21 protocol derivatives and two pure model helpers, LGPL/GPL notices and native corresponding-source instructions. '
  'Six explicit BUFFERED Chat/Responses/Messages conversion profiles now connect to the same bound seller relay core. Strict preflight preserves original text/roles/limits/sampling/stops and the original request identity before admission; opaque local model spelling prevents inherited prompt/effort defaults. Original and converted responses retain exact text, real basic token totals and terminal classification. Missing usage or nonzero unsupported breakdown never becomes fabricated zero evidence. '
  'A bounded complete backend document precedes converted JSON/SSE; all SSE frames and terminals are checked before success headers. This is disclosed buffered SSE, not native incremental conversion. The original native incremental profiles remain distinct. Exact backend path, original seller grant/secret, cancellation and no-retry rules remain; account pools, wallet/debit, OAuth, content logs, telemetry, Redis/Gin/DB and install/container scripts are excluded. '
  f'{len(tests)} new test definitions are uncompiled/unexecuted. All six new profiles remain unpublished under the existing route/manifest admission gates. No SQL, control API or platform table was added: {counts["planned_control_operations"]} planned controls / {counts["registered_control_schemas"]} schemas / {counts["platform_tables"]} tables / {counts["control_http_operations"]} control handler sources, plus three platform and three local SDK paths. '
  'True incremental conversion, full tool/cache/reasoning/media semantics, qualified engine/route publication, native builds/SDK/license delivery checks, global flow control and the rest of all 56 tasks/222 steps remain open. No compilation, tests, validators, migration, runtime or new media occurred. The same CODE_FIRST round is incomplete; DEV32 stays off without real proof and DEV55 remains deferred.')
 for name,content in [('dev/repository/README.zh-CN.md.in',zh),('dev/repository/README.en.md.in',en)]:
  section(name,content);body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'\n<!-- R026-[A-Z-]+-CURRENT -->.*?<!-- /R026-[A-Z-]+-CURRENT -->\n','\n',body,flags=re.S);body=body.replace('以上 SF 说明','以上 SB 说明').replace('The SF notice above','The SB notice above');title,rest=re.sub(r'\n{3,}','\n\n',body).split('\n',1);write(name,title+'\n\n<!-- R026-SB-CURRENT -->\n'+content+'\n<!-- /R026-SB-CURRENT -->\n'+rest)
 for name,content in [('CHANGELOG.zh-CN.md',zh),('CHANGELOG.md',en)]:
  body=(ROOT/name).read_text(encoding='utf-8');body=re.sub(r'(?m)^- R026(?:新增| adds )\[SB-001[—–]050\].*\n','',body);title,rest=body.split('\n',1);write(name,title+'\n\n- '+content+'\n'+rest)
 for name in ['dev/repository/USAGE.md','dev/repository/SYSTEM_DESIGN.md','dev/progress/README.md']:section(name,zh.replace('(docs/','(../../docs/')+'\n\n'+en.replace('(docs/','(../../docs/'))
 for name in ['docs/技术开发/00-技术文档导航与实施基线.md','docs/技术开发/07-统一协议网关与Sub2API改造.md']:section(name,zh.replace('(docs/技术开发/','('))
 section('dev/src/gateway/core/README.md',zh.replace('(docs/','(../../../../docs/')+'\n\n'+en.replace('(docs/','(../../../../docs/'))
 for name in ['AGENTS.md','dev/AGENTS.md']:
  section(name,zh.replace('(docs/','(../docs/' if name.startswith('dev/') else '(docs/')+'\n\n最新唯一增量整理器为'+TOOL+'；禁止重跑旧SF/DS/RP/BR/BC/BH/BO/BE/BT/ER/IC/KE及此前整理器覆盖SB状态。遵守dev/开发轮次执行规则.md：同一R026全56/222生产接线和测试源码齐备前，不编译/测试/核验/迁移或启动DB、密码库、内核、模型、GPU、手机、APK或浏览器；源码保存不拆轮。001—029平台双份SQL/source、端侧已登记DDL/source、固定JCS及Sub2API原始快照/许可证保持原字节，平台只追加030+。固定Sub2API原文在dev/vendor-source/，不对其格式化；派生文件可在保留修改说明后调整。新转换BUFFERED档位未发布，不扩大旧原生/隐私/收款资格。不调度Docker/WSL/QEMU/VM/模拟器或子代理；DEV55延后/DEV32无真实证明关闭；浏览器用后关闭不用页。')
 section(ANNEX,'| 编号 | 项目 | 源码约束 |\n|---|---|---|\n'+'\n'.join(f'| SB-{i:03d} | {title} | {rule} |' for i,(title,rule) in enumerate(REQ,1))+'\n\n| 测试编号 | 定义 | 源码 | 状态 |\n|---|---|---|---|\n'+'\n'.join(f"| {t['id']} | {t['name']} | {t['source']} | 未编译/未运行 |" for t in tests))
 name='scripts/技术开发数据.py';body=(ROOT/name).read_text(encoding='utf-8')
 if "'sub2api_protocol_source':" not in body:body=body.replace("      'unproven_capabilities':","      'sub2api_protocol_source':{'status':'SOURCE_ONLY_UNVERIFIED','annex':'"+ANNEX+"','source_contract':'"+CONTRACT+"','upstream_commit':'"+COMMIT+"','pinned_protocol_bounded_buffered_bridge_core_source_wired':True,'new_profiles_published':False,'incremental_conversion_complete':False,'compiled_or_executed':False,'full_scope_complete':False},\n      'unproven_capabilities':",1)
 write(name,body)
 print(json.dumps({'source_document_generation':'SB001—050 / IMP212—219','unexecuted_test_definitions':len(tests),'requirement_rows':len(REQ),'upstream_commit':COMMIT,**counts,'compiler_test_validator_migration_runtime':'NOT_RUN','all_tasks_open':len(plan['tasks']),'all_steps_open':sum(len(t['steps']) for t in plan['tasks'])},ensure_ascii=False))
if __name__=='__main__':main()
