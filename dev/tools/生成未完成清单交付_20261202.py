"""Generate the requested pending-work documents only; never run product code/tests."""
from __future__ import annotations
import collections
import hashlib
import json
import math
import os
import re
from pathlib import Path
from urllib.parse import quote
from openpyxl import Workbook, load_workbook
from openpyxl.styles import Alignment, Font, PatternFill
from openpyxl.worksheet.datavalidation import DataValidation
from openpyxl.utils import get_column_letter

ROOT = Path(__file__).resolve().parents[2]
P = ROOT / 'dev' / 'progress'
BASENAME = '未完成内容与代码缺口总表-2026-12-02'

def load(name):
    return json.loads((P / name).read_text(encoding='utf-8'))

raw = load('未完成事项整理底稿-2026-12-02.json')
analysis = load('任务差距分析-2026-12-02.json')
gapdata = load('代码与接线缺口目录-2026-12-02.json')
integration = load('已登记集成缺口底稿-2026-12-02.json')
by_id = {x['id']: x for x in analysis['tasks']}
gaps = gapdata['gaps']
gap_by_id = {x['id']: x for x in gaps}
state_labels = {'IN_PROGRESS': '进行中/未收口', 'OPEN': '开放/待重核', 'CONDITIONAL': '条件关闭', 'DEFERRED': '明确延后', 'NOT_EXECUTED': '未执行'}

def source(ref, label=None):
    file, sep, anchor = ref.partition('#')
    full = ROOT / file
    if not full.is_file():
        raise RuntimeError('Report source link missing: ' + ref)
    target = full.as_posix() + (sep + anchor if sep else '')
    return '[' + (label or full.name) + '](<' + target + '>)'

def safe(x):
    if x is None:
        return '—'
    if isinstance(x, list):
        return '；'.join(str(v) for v in x) or '—'
    return str(x).replace('|', '\\|').replace('\n', '<br>')

def table(headers, rows):
    out = ['| ' + ' | '.join(headers) + ' |', '|' + '|'.join('---' for _ in headers) + '|']
    out.extend('| ' + ' | '.join(safe(c) for c in row) + ' |' for row in rows)
    return '\n'.join(out) + '\n'

# Preserve the original ids and statuses. No original plan/status file is rewritten.
tasks = []
steps = []
for t in raw['tasks']:
    a = by_id[t['id']]
    current = t['state']['implementation_status']
    task = {
        'id': t['id'], 'title': t['title'], 'implementation_status': current,
        'code_plan_status': t['code_status'], 'acceptance_status': 'NOT_EXECUTED',
        'current': a['current'], 'remaining': a['remaining'],
        'owner_role': a['owner_role'], 'suggested_phase': a['recommended_phase'],
        'related_gap_ids': a['related_gap_ids'], 'original_requirement': t['requirement'],
        'code_closure': a['code_close_gate'], 'acceptance_closure': a['acceptance_close_gate'],
        'original_source_target_hint': t.get('source_target'),
        'source_refs': [f"dev/progress/code-first-plan.json#L{t['source_line']}", f"dev/progress/implementation-status.json#L{t['state']['source_line']}"]
    }
    task['status_note'] = ('两字段属于不同清单且未同步：保留原值，不据OPEN断言无源码。' if t['code_status'] != current else '整体任务仍未验收；进行中不是完成百分比。')
    task['step_ids'] = [s['id'] for s in t['steps']]
    tasks.append(task)
    for s in t['steps']:
        step = {
            'id': s['id'], 'task_id': t['id'], 'task_title': t['title'], 'title': s['title'],
            'code_plan_status': s['code_status'], 'acceptance_status': s['acceptance_status'],
            'original_requirement': s['code_requirement'],
            'latest_task_remaining': a['remaining'],
            'next_action': '逐项核对本行原始要求与父任务最新增量；保留已有实现，补齐关联缺口中适用于本行的生产实现、实际接线、恢复及测试源码。未独立判定本行代码全部缺失。',
            'related_gap_ids': a['related_gap_ids'], 'owner_role': a['owner_role'],
            'source_ref': f"dev/progress/code-first-plan.json#L{s['source_line']}",
            'registered_ref_count': s.get('implementation_ref_count', 0),
            'representative_refs': s.get('representative_refs', []),
            'closure': '代码齐备按CF-02评审；之后统一验证保存本行真实适用证据。',
            'tracking_status': '条件关闭' if t['id']=='DEV-32' else '明确延后' if t['id']=='DEV-55' else '未收口（产品暂停）'
        }
        steps.append(step)

expected = [f'DEV-{i:02}' for i in range(1, 57)]
if [t['id'] for t in tasks] != expected or len(steps) != 222 or len({x['id'] for x in steps}) != 222:
    raise RuntimeError('Document extraction does not cover all original 56/222 ids')
if len(gaps) != 50 or len(gap_by_id) != 50:
    raise RuntimeError('Gap catalogue id mismatch')
for t in tasks:
    if not set(t['related_gap_ids']) <= set(gap_by_id):
        raise RuntimeError('Unknown gap reference')

phases = [
    ('TODO-00','当前','保留暂停，仅维护本清单','无','不改生产代码/状态；不执行产品编译、测试、迁移、内核、模型、手机或浏览器验收','用户明确恢复才进入TODO-01','负责人/用户','本轮已完成文档整理；产品仍PAUSED'),
    ('TODO-01','恢复后的第一步','核对HEAD、完整56/222、LS基线和Android草稿','用户明确恢复','保留c59641a暂停材料与所有在制代码；对齐状态漂移与实际路径','基线/在制清单明确，不丢号或重置原阶段','负责人/架构','待恢复'),
    ('TODO-02','恢复首批','补齐Android原准备门闩及AR正式登记','TODO-01','G-001/G-002；固定ExecutionGate补丁、编号/机器合同/源生成关系','准备入口真正接到同一槽，草稿与正式登记吻合','Android/契约','待恢复'),
    ('TODO-03','代码阶段','完成Android原session实际调用及结果/停止恢复','TODO-02','G-003—010；串行inbox、生图视频/LLM、原素材/结果/导出/取消、JNI与运行后恢复','不以prepare代执行，仍不运行局部测试或开售','Android/媒体','待恢复'),
    ('TODO-04','代码阶段并行规划','身份/许可/同意/卖家/证据与可信配对','TODO-01','G-016/G-026/G-038—040；独立批准、发布撤销、尾单和开发者key','真实角色、内容与管理凭据分域，缺证关闭','后端/治理/前端','待恢复'),
    ('TODO-05','代码阶段','收口付费、独立计量、接受和金融恢复','TODO-04；外部资格并行核查','G-025—030/G-033/G-035—037；PayLauncher、带费退款、佣金、全量对账','唯一原资金事实可追溯；无授权不销售','支付/财务/计量','待恢复'),
    ('TODO-06','代码阶段','完成双ready/付费续租/租时与平台清理释放','TODO-03/05的稳定端口','G-005/G-031/G-032/G-034；准备、可用计时、独立控制和父owner','短执行权续签不代付费续租；UNKNOWN保留占用','租赁/客户端','待恢复'),
    ('TODO-07','代码阶段','桌面两OS/Comfy/LM兼容/媒体原生链','TODO-04/06的稳定端口','G-011—017；完整运行包/低权限/公开媒体SDK/实际关闭恢复','不接管其他项目引擎，保留原环境摘要/共享门闩','桌面/媒体','待恢复'),
    ('TODO-08','代码阶段','三协议与Sub2API完整档位','TODO-05/07的稳定端口','G-023/G-024；实时转换、工具/缓存/推理/媒体和profile发布','不能BUFFERED冒充增量；拒绝不支持字段','网关/SDK','待恢复'),
    ('TODO-09','代码阶段','完整E2E/JNI/媒体/缓存/资源及未知恢复','TODO-03/06/07/08稳定端口','G-009/G-010/G-018—022/G-026；全局4MiB/多副本磁盘/独立接受','私钥不上平台，不能以读回执或局部LRU证明完成','加密/客户端','待恢复'),
    ('TODO-10','代码阶段','双端全部页面与运营售后治理收口','TODO-04—09稳定合同','G-039—043；完整API动作、权限/弱网/原号恢复、财务争议交叉链','页面不代后端权限；不先录合成媒体冒验收','小程序/Web','待恢复'),
    ('TODO-11','CF-02评审','全56/222生产/依赖/恢复/测试源码逐项齐备','TODO-02—10全部适用范围','G-044/G-046/G-047；逐项审源码与调用方，条件/延后保留','正式审定代码完成；测试才产生的证据不作循环前置','架构/各模块负责人','未达到，验证仍禁止'),
    ('TODO-12','CF-03/04','统一编译测试/数据库/SDK/真机/渠道组合并集中修复','TODO-11；获准设备和真实渠道','G-045/G-048；保留所有失败、源码摘要、资格和环境','不放宽断言或租约；局部/合成/真实证据分开','测试/安全/各端','未进入'),
    ('TODO-13','CF-05','真实媒体、文档/许可/最终交付矩阵及Git同步','TODO-12适用验证与复核','80主验收/96场景/56任务/222子项分别回填；双语材料真实','分别裁定代码完成、产品通过、可售资格','交付/产品','未进入'),
    ('TODO-14','条件保留','增强档DEV-32保持无证明OFF','独立真实证明与用户范围','G-049；完成验证/拒绝源码，不伪造硬件全链保护','合格证明到位前不可启用','安全/证明','条件关闭'),
    ('TODO-15','明确延后','部署/HTTPS/备份运维/可观测性DEV-55','用户将来明确恢复该范围','G-050；保留两个子项，不自动恢复','不作为当前交易/恢复责任的借口','运维/负责人','DEFERRED')
]

# Reports preserve snapshots of all registered integration remainders. Earlier
# stage claims may have later partial source coverage; they are not absence verdicts.
superseded = {
 'machine_pay_source_integration':'PT/PH/GF/CK/RF/RT/RA/DA/SF已分别补部分事务/宿主/付款/退款/财务源码；不能仍称这些全部无源码。',
 'machine_payment_transaction_source_integration':'PH/GF/CK/RA/DA/SF后续部分覆盖；以50组归并缺口为当前待办。',
 'machine_payment_host_source_integration':'GF/CK/DA/SF已有后续接线；保留获准付款、费用和真实资格剩余。',
 'original_refund_source_integration':'RT/RA/SF已有持久意图/审核/宿主/财务子集，不应原样重列全为缺失。',
 'original_refund_transaction_source_integration':'RA/DS/SF后续部分覆盖；完整含费/历史恢复/渠道资格仍待。',
 'original_refund_application_source_integration':'DS/SF已补争议有限披露/财务子集，不等于组合闭环。',
 'native_completion_billing_source_integration':'DC/SI/PD/BT/BE/BO/BH/BC/BR/LS/SF已有后续局部源码；独立计量/接受/全费用仍待。',
 'original_result_content_source_integration':'SI/PD与后续加密系列已有入口和常驻源码，不能概括成完全没有SDK/提供方。',
 'native_sdk_source_integration':'PD/BH/BC和SB/LS已有常驻/本机SDK/转换/缓存源码；实时完整协议与组合仍待。',
 'endpoint_cipher_source_integration':'IC/ER/BT/BE/BO/BH/BC/BR/LS后续分别补盲转、执行、Host、SDK和缓存；不能用KE早期remaining认定现状不存在。',
 'original_cipher_custody_source_integration':'ER/BT/BE/BO/BH/BC/BR/LS后续部分覆盖；完整资源预算/JNI/未知恢复仍待。',
 'account_endpoint_directory_source_integration':'BT/BE/BO/BH/BC/BR/LS后续部分覆盖；独立信任UI和全链资格未完成。',
 'original_blind_transfer_integration':'BE/BO/BH/BC/BR/LS已补部分执行/输出/Host/SDK/缓存源码；并不代表全E2E可用。',
 'blind_execution_admission_integration':'BO/BH/BC/BR/LS后续已补部分输出/常驻/本机恢复缓存，未验证。',
 'blind_output_delivery_integration':'BH/BC/BR/LS后续已补常驻/买方命令/缓存源码，业务接受/计量仍不同。',
 'blind_resident_host_integration':'BC/BR/LS已有买方SDK/回执日志/缓存源码；JNI/资源与未知恢复仍待。',
 'buyer_local_sdk_integration':'BR已补部分签发/入站/READING恢复，LS已补本机文本分段；完整JNI/媒体/全局预算仍待。',
 'buyer_original_recovery_integration':'LS已补本机文本缓存；OUTBOUND/未知根/孤进程等仍开放。',
 'original_trade_reputation_integration':'DS已有通用争议/有限披露源码，SF已有财务子集；不能继续称整个模块未写。',
 'original_order_dispute_integration':'SF已有部分卖家财务源码，SB已有协议裁剪；正式资金/全组合尚未齐备。',
 'original_seller_finance_integration':'SB已有Sub2API源码裁剪，因此SF旧remaining中的该短语只能按未收口理解；带费金融/对账等仍待。',
 'comfy_environment_source_integration':'MW/CH/WS/MS/MG已有后续Worker/宿主/工作区/会话/本机Handler源码；完整实际包/公开媒体/资格仍待。',
 'comfy_media_source_integration':'CH/WS/MS/MG已有后续接线，不再说完全无本机进程/媒体backend；公开/真实组合未完成。',
 'comfy_host_source_integration':'WS/MS/MG已有typed backend/工作区/本机会话子集；全链仍待。',
 'media_workspace_source_integration':'MS/MG已有监督和本机Handler源码；独立停工/公开媒体/资源仍待。',
 'media_session_source_integration':'MG已有本机STANDARD入口，不能自动视为公开SDK/网络媒体/ACK通过。'
}

integrations = []
for g in integration['groups']:
    remaining = g.get('remaining')
    if not remaining:
        continue
    rg = g.get('requirements') or g.get('requirement_ids') or g['key']
    label = (str(rg[0]) + '—' + str(rg[-1])) if isinstance(rg, list) else str(rg)
    integrations.append({
        'key':g['key'], 'requirements':label, 'source_ref':f"dev/progress/code-first-plan.json#L{g['source_line']}",
        'annex':g.get('annex'), 'remaining':remaining,
        'reading_note':superseded.get(g['key'], '原登记剩余范围；仍须与最新LS/暂停快照及具体源码一起判读，不以布尔值直接推断不存在。')
    })

state_count = collections.Counter(t['implementation_status'] for t in tasks)
code_count = collections.Counter(t['code_plan_status'] for t in tasks)
step_count = collections.Counter(s['code_plan_status'] for s in steps)
drift = [t for t in tasks if t['implementation_status'] != t['code_plan_status']]
# Cross-link coverage; these are checks of the requested document, not product validators.
for g in gaps:
    for tid in g['task_ids']:
        if tid not in by_id:
            raise RuntimeError('Unknown DEV reference in gap')
    for ref in g['source_refs']:
        source(ref)

summary = {
    'project':'Token Share Mesh / 算力共享平台','date':'2026-12-02','baseline_commit':'c59641a',
    'branch':'codex/full-scope-code-first','goal_status':'PAUSED','round_in_progress':'R026','previous_verified_round':'R025',
    'latest_formal_increment':'LS001—060 / IMP-R026-220—227',
    'task_count':len(tasks),'step_count':len(steps),'gap_group_count':len(gaps),
    'implementation_status_counts':dict(state_count),'code_plan_task_status_counts':dict(code_count),
    'code_plan_step_status_counts':dict(step_count),
    'all_steps_acceptance_status':'NOT_EXECUTED','test_admission':'DENIED_UNTIL_ALL_IN_SCOPE_CODE_COMPLETE',
    'scope':'覆盖已登记全部未完成范围；不声称已穷尽所有潜在代码缺陷。不是独立逐需求全调用链合规审计或安全审计。',
    'no_product_changes':True,'no_product_build_tests_validators_migrations_runtime':True,
    'counts_not_completion_percentage':True,
    'owner_and_dates':'责任角色为建议；实际负责人、工期与开始时间尚未分派，不虚构人日或截止日期。'
}
source_records = []
for path in ['dev/progress/code-first-plan.json','dev/progress/implementation-status.json','20261202进度说明文档.md','dev/开发轮次执行规则.md']:
    f = ROOT/path
    source_records.append({'path':path,'sha256':hashlib.sha256(f.read_bytes()).hexdigest(),'bytes':f.stat().st_size})
report = {'schema':'p11.unfinished-inventory/1','summary':summary,'sources':source_records,'type_legend':gapdata['typeLegend'],'tasks':tasks,'steps':steps,'gap_groups':gaps,'registered_integration_remainders':integrations,'suggested_todos':[dict(zip(['id','phase','action','depends','scope','exit','owner_role','status'],x)) for x in phases],'status_drift':[{'id':t['id'],'implementation_status':t['implementation_status'],'code_plan_status':t['code_plan_status'],'source_refs':t['source_refs']} for t in drift]}

md = ['# 算力共享平台：未完成内容、代码缺口与进度待办总表', '',
      '> 2026-12-02；基线 c59641a；仅文档整理，产品保持 PAUSED。R026 是同一全量代码阶段，尚未开放集中验证。', '',
      '## 1. 范围与结论', '',
      '**这不是“所有代码都没写”，也不是“只差测试”。大量源码和部分历史局部证据存在，但仍有生产实现、跨模块接线、故障恢复、真实资格及统一验证缺口。**', '',
      '本表覆盖当前已登记的全部56项任务和222个原子项，另将交叉缺口归并为50组。没有逐项独立验证全部调用链，不能据此承诺所有潜在缺陷均已发现。项目规则不允许子代理或提前运行验证器，因此本轮没有执行自动合规审计、产品编译、测试、迁移、GPU/模型/手机/APK或浏览器验收。', '',
      '机器清单中的实现引用计数只用于追溯，零引用也可能是登记落后；目录为空或相邻文件有同名模块都不能单独证明功能不存在。原始要求、当前源码状态、验证和外部授权分列。', '',
      table(['口径','事实'],[
          ['产品状态','PAUSED；本轮只增文档/表格，不恢复开发'],['实施任务状态','54进行中、DEV-32条件保留、DEV-55明确延后'],
          ['代码计划原标记','52 IN_PROGRESS、3 OPEN、1 DEFERRED；不直接覆盖实施状态'],
          ['原子项原标记','182 IN_PROGRESS、38 OPEN、2 DEFERRED；222项整体验收均NOT_EXECUTED'],
          ['最新正式增量','LS001—060 / IMP220—227；Android AR仍为未完整接线/登记草稿'],
          ['规模不能变完成率','166规划控制/226 schema/120平台表/137控制HTTP、3平台SDK和3本机SDK；不能直接相减推断缺29接口'],
          ['历史证据','R025只覆盖其原版本控制/转发/原生子集；不能验证R026新增源码'],
          ['排期','下文顺序是建议，无已授权开始时间、无实际负责人和工期承诺']]),
      '依据：'+source('20261202进度说明文档.md#L1-L25')+'；'+source('dev/开发轮次执行规则.md#L3-L17')+'。', '',
      '## 2. 缺口类型与关闭标准', '',
      table(['类型','含义'],gapdata['typeLegend'].items()),
      '代码关闭：生产实现、实际依赖/入口/调用方、原状态恢复和测试源码齐备并逐项评审。验证关闭：CF-02全范围完成后集中执行相应测试，记录版本、OS、模型/内核、模式、协议、渠道及真假证据。可售关闭：再取得适用许可、资金、隐私、真实设备和发布资格。三者不得混写。', '',
      '## 3. 当前最关键的交叉代码缺口：50组', '',
      'G编号是本报告的索引，不替代原DEV/F/T/IMP编号。所有“待补”均指完整范围未收口，不默认整模块从零缺失；V/E/F不应计作纯代码缺失。', '',
      table(['缺口编号','未完成事项','类型','已有/边界','下一步动作','关闭条件','关联DEV','证据'],[
          [g['id'],g['title'],'/'.join(g['types']),g['current'],g['next_action'],g['closure'],'、'.join(g['task_ids']),'；'.join(source(ref) for ref in g['source_refs'])] for g in gaps]),
      '## 4. 全部56项任务进度与待办', '',
      '逐项保留实施状态和代码计划原状态；表中“验收”均指该任务整体未通过，不否认对应历史子集已有通过证据。当前责任人为角色建议，未分派到个人。', '',
      table(['原编号','模块','实施/代码原标记','已有进度','尚需完成','关联缺口','责任角色','来源'],[
          [t['id'],t['title'],t['implementation_status']+' / '+t['code_plan_status'],t['current'],t['remaining'],'、'.join(t['related_gap_ids']),t['owner_role'],'；'.join(source(ref) for ref in t['source_refs'])] for t in tasks]),
      '## 5. 全部222个原子项逐项待办', '',
      '这里逐行列原始代码要求，而不是把全部原子项重新判定为“代码不存在”。具体新增缺口回查对应父任务与G编号；OPEN/IN_PROGRESS可能未随后续增量同步。实现引用数不代表实现质量或覆盖率。', '',
      table(['原子编号','模块/子项','代码计划原状态','原始要求/仍需逐项闭合的合同','父任务最新待办','关联G编号','验收','来源'],[
          [s['id'],s['task_title']+' / '+s['title'],s['code_plan_status'],s['original_requirement'],s['latest_task_remaining'],'、'.join(s['related_gap_ids']),s['acceptance_status'],source(s['source_ref'])] for s in steps]),
      '## 6. 已登记集成组：保留剩余声明与后续覆盖关系', '',
      '以下完整保留机器清单各集成组的remaining。**这些声明有历史时间层次，不能把早期列表全部视为当前不存在。** 例如MP的事务/HTTP已有PT/PH/GF/CK后续源码，RP/DS/SF的后续模块也已有部分接线。当前归并待办以第3—5节为准。', '',
      table(['集成组/原规格','源记录','登记remaining（历史原文）','后续覆盖/判读限制'],[
          [g['requirements'],source(g['source_ref']),'<br>'.join(f'{i+1}. {v}' for i,v in enumerate(g['remaining'])),g['reading_note']] for g in integrations]),
      '## 7. 进度待办执行顺序与依赖', '',
      '**以下不构成恢复授权或新增排期。产品仍暂停；只有用户明确恢复后，才能按CF-01/02继续生产代码。外部证据可在获准范围并行核验，不能用假数据替代。**', '',
      table(['待办编号','阶段','动作','依赖','具体范围','退出条件','责任角色','当前状态'],phases),
      '## 8. 关键状态差异、未核验与禁止误判', '',
      table(['编号','差异/限制','处理方式'],[
          ['DOC-01','DEV-04：代码计划OPEN，实施状态IN_PROGRESS','已有同意源码，保持两列原值，不改成未写或完成。'],
          ['DOC-02','DEV-05：代码计划OPEN，实施状态IN_PROGRESS','已有卖家申请/退出源码，真实审核/渠道与尾单仍待。'],
          ['DOC-03','DEV-32：代码计划OPEN，实施状态CONDITIONAL','无真实证明保持OFF，不用普通本机加密填PASS。'],
          ['DOC-04','部分旧remaining重复/陈旧，原source_target仍有历史路径','本报告不据历史路径断言目录或功能不存在；恢复时逐项更新映射。'],
          ['DOC-05','AR附录文字称接入，但顶部暂停提示/源码patch尚未闭合','以暂停快照及具体源码为准；不能据标题预留编号视为正式增量。'],
          ['DOC-06','54进行中不是54已完成；222未验收不等于222完全无代码','不提供虚假完成百分比；按代码/接线/恢复/验证/授权分别关闭。'],
          ['DOC-07','137 HTTP与166规划控制不是同口径','不得相减后声称正好缺29接口；需逐operation和条件/别名核对。'],
          ['DOC-08','本报告是已知待办盘点，不是独立全仓合规/安全审计','未运行需要子代理的逐需求独立反驳流程；不把待核代码说成已确认漏洞。'],
          ['DOC-09','产品验证仍禁止提前执行','本轮文档生成/Excel回读只是成品内容检查，不是项目CF-03或任何产品PASS。']]),
      '## 9. 本次交付与维护方式', '',
      '配套Excel包含概览、50缺口、56任务、222子项、集成remaining、执行顺序、状态差异和证据来源；带筛选、冻结和人工跟踪列。跟踪列的修改不自动改变原机器计划，也不开放产品收费。', '',
      'JSON为本报告的数据快照，不替代原始计划/状态文件。后续每项关闭必须保存原编号、相关代码/调用方、验收证据、责任人和限制；不得用自动把OPEN改成完成的方式“清空待办”。', '',
      '本轮未修改生产代码、SQL、原始计划、历史证据或PAUSED标记；未启动任何产品编译/测试/核验器/数据库/内核/模型/GPU/手机/APK/浏览器/虚拟化或子代理。', '',
      '内容与结构检查通过；视觉检查未完成。这里仅说明本次文档和工作簿，不代表产品验证。', '',
      '### 来源摘要（本轮只读基线）', '',
      table(['源文件','SHA-256','字节'],[[source(x['path']),x['sha256'],x['bytes']] for x in source_records])]

out_md = P / (BASENAME + '.md')
out_json = P / (BASENAME + '.json')
out_xlsx = P / (BASENAME + '.xlsx')
for f in [out_md,out_json,out_xlsx]:
    if f.exists():
        raise RuntimeError('Refuse to overwrite existing delivery: '+str(f))
with out_md.open('x',encoding='utf-8',newline='\n') as f:
    f.write('\n'.join(md)+'\n')
with out_json.open('x',encoding='utf-8',newline='\n') as f:
    json.dump(report,f,ensure_ascii=False,indent=2)
    f.write('\n')

wb=Workbook()
wb.remove(wb.active)
NAVY='163D3B'; TEAL='E4F3EE'; ORANGE='FFF1DC'; GRAY='F1F3F5'; RED='FBE7E4'; INK='16302D'
wb.properties.title='算力共享平台未完成内容与代码缺口总表'
wb.properties.subject='56 tasks, 222 steps and 50 known gap groups; product remains PAUSED'
wb.properties.creator='Project documentation inventory'

def sheet(name, headers, records, widths=None, tracking=False):
    ws=wb.create_sheet(name)
    ws.append(headers)
    for row in records:
        ws.append([str(v) if isinstance(v,Path) else v for v in row])
    ws.freeze_panes='C2' if len(headers)>5 else 'A2'
    ws.auto_filter.ref=ws.dimensions
    ws.sheet_view.showGridLines=False
    ws.row_dimensions[1].height=32
    for c in ws[1]:
        c.fill=PatternFill('solid',fgColor=NAVY);c.font=Font(name='Microsoft YaHei',size=10,bold=True,color='FFFFFF');c.alignment=Alignment(wrap_text=True,vertical='center')
    for i in range(2,ws.max_row+1):
        max_lines=1
        for j in range(1,ws.max_column+1):
            c=ws.cell(i,j);c.font=Font(name='Microsoft YaHei',size=10,color=INK);c.alignment=Alignment(wrap_text=True,vertical='top')
            c.fill=PatternFill('solid',fgColor='FFFFFF' if i%2==0 else 'F6FAF8')
            width=widths[j-1] if widths and j<=len(widths) else 22
            txt=str(c.value or '')
            max_lines=max(max_lines,math.ceil(len(txt)/(max(8,width*.55))))
            if txt in ['NOT_EXECUTED','未执行','未收口（产品暂停）']:
                c.fill=PatternFill('solid',fgColor=ORANGE)
            if txt in ['DEFERRED','明确延后']:
                c.fill=PatternFill('solid',fgColor=GRAY)
            if txt in ['CONDITIONAL','条件关闭']:
                c.fill=PatternFill('solid',fgColor=RED)
            if j>1 and (txt.startswith('dev/') or txt.startswith('docs/') or txt.startswith('20261202')) and len(txt)<260:
                file,sep,anchor=txt.partition('#')
                target=ROOT/file
                if target.is_file():
                    c.hyperlink=target.as_uri()+(sep+anchor if sep else '')
                    c.font=Font(name='Microsoft YaHei',size=10,color='126C78',underline='single')
        ws.row_dimensions[i].height=min(210,max(40,16*min(max_lines+1,13)))
    for j in range(1,ws.max_column+1):
        ws.column_dimensions[get_column_letter(j)].width=widths[j-1] if widths and j<=len(widths) else 22
    ws.sheet_properties.pageSetUpPr.fitToPage=True
    ws.page_setup.orientation='landscape';ws.page_setup.paperSize=ws.PAPERSIZE_A3
    ws.page_setup.fitToWidth=1;ws.page_setup.fitToHeight=0
    ws.print_title_rows='1:1'
    if tracking:
        status_col=headers.index('人工跟踪状态')+1
        dv=DataValidation(type='list',formula1='"未收口（产品暂停）,待恢复,代码补齐待统一验证,验证失败待修复,具备真实关闭证据,条件关闭,明确延后"',allow_blank=False)
        ws.add_data_validation(dv);dv.add(f'{get_column_letter(status_col)}2:{get_column_letter(status_col)}{ws.max_row}')
    return ws

summary_rows=[['基线','c59641a / codex/full-scope-code-first'],['产品状态','PAUSED；仅文档整理，不恢复开发'],['原任务',56],['原子项',222],['已知归并缺口',50],['实施任务口径','54进行中 / 1条件保留 / 1延后'],['代码计划任务原值','52 IN_PROGRESS / 3 OPEN / 1 DEFERRED'],['代码计划子项原值','182 IN_PROGRESS / 38 OPEN / 2 DEFERRED'],['整体验收','222项NOT_EXECUTED'],['最新正式增量','LS001—060 / IMP220—227；AR为草稿'],['验证门槛','DENIED_UNTIL_ALL_IN_SCOPE_CODE_COMPLETE'],['重要边界','覆盖全部已登记未完成范围，不是所有潜在缺陷的穷尽审计'],['使用方法','筛选缺口类型/任务编号；人工跟踪不自动改原机器状态或开放收费'],['产品操作','本轮无产品代码修改、编译、测试、核验器、迁移、运行或浏览器验收'],['工作簿状态','内容与结构检查通过；视觉检查未完成。'],['责任与时间','仅建议角色；实际负责人和工期未分派，不虚构排期']]
for k,v in gapdata['typeLegend'].items():summary_rows.append(['类型 '+k,v])
sheet('00-说明与总览',['项目','事实/说明'],summary_rows,[26,110])
sheet('01-50组缺口',['缺口编号','未完成事项','类型','已有进度/边界','下一步具体动作','关闭条件','关联DEV','建议顺序','证据1','证据2','依据性质','人工跟踪状态','负责人','计划完成日','完成证据/备注'],[[g['id'],g['title'],'/'.join(g['types']),g['current'],g['next_action'],g['closure'],'、'.join(g['task_ids']),g['recommended_order'],*g['source_refs'],g['evidence_kind'],'条件关闭' if g['id']=='G-049' else '明确延后' if g['id']=='G-050' else '未收口（产品暂停）','','',''] for g in gaps],[14,34,12,58,72,65,24,24,45,45,28,24,18,20,55],True)
sheet('02-56项任务',['原任务编号','模块','实施状态原值','代码计划原值','已有进度','剩余待办','关联缺口','建议阶段','建议责任角色','代码关闭条件','整体验收','来源1','来源2','人工跟踪状态','负责人','计划完成日','完成证据/备注'],[[t['id'],t['title'],t['implementation_status'],t['code_plan_status'],t['current'],t['remaining'],'、'.join(t['related_gap_ids']),t['suggested_phase'],t['owner_role'],t['code_closure'],t['acceptance_status'],*t['source_refs'],'条件关闭' if t['id']=='DEV-32' else '明确延后' if t['id']=='DEV-55' else '未收口（产品暂停）','','',''] for t in tasks],[14,34,22,22,58,78,26,15,24,70,20,43,43,24,18,20,55],True)
sheet('03-222个子项',['原子编号','父任务','模块','子项名称','代码计划原值','原始代码要求','父任务最新剩余工作','下一步处理','关联缺口','验收原值','实现引用数_非完成率','来源','人工跟踪状态','负责人','计划完成日','完成证据/备注'],[[s['id'],s['task_id'],s['task_title'],s['title'],s['code_plan_status'],s['original_requirement'],s['latest_task_remaining'],s['next_action'],'、'.join(s['related_gap_ids']),s['acceptance_status'],s['registered_ref_count'],s['source_ref'],s['tracking_status'],'','',''] for s in steps],[17,14,32,22,22,75,80,65,28,20,25,43,24,18,20,55],True)
sheet('04-集成剩余与历史覆盖',['集成规格','原剩余序号','登记remaining原文','后续覆盖/不得误判','来源','附录'],[[g['requirements'],i+1,v,g['reading_note'],g['source_ref'],g['annex'] or '20261202进度说明文档.md'] for g in integrations for i,v in enumerate(g['remaining'])],[24,16,115,100,48,58])
sheet('05-恢复后待办顺序',['待办编号','阶段','动作','依赖','具体范围','退出条件','建议责任角色','当前状态'],phases,[16,24,55,45,95,80,28,42])
sheet('06-状态差异',['原任务','模块','实施状态原值','代码计划原值','解释','来源1','来源2'],[[t['id'],t['title'],t['implementation_status'],t['code_plan_status'],t['status_note'],*t['source_refs']] for t in drift],[16,34,24,24,90,50,50])
sheet('07-基线证据',['源文件','SHA-256','字节','说明'],[[x['path'],x['sha256'],x['bytes'],'只读基线；完整报告不改变原source/状态'] for x in source_records],[70,75,18,65])
wb.save(out_xlsx)
# Reopen the deliverable to check its contents/structure; never execute the product.
check=load_workbook(out_xlsx,data_only=False)
if check['02-56项任务'].max_row!=57 or check['03-222个子项'].max_row!=223 or check['01-50组缺口'].max_row!=51:
    raise RuntimeError('Workbook row coverage mismatch')
if [check['03-222个子项'].cell(i+2,1).value for i in range(222)] != [s['id'] for s in steps]:
    raise RuntimeError('Workbook changed original step ids')
if any(c.data_type=='f' for ws in check for row in ws for c in row):
    raise RuntimeError('Unexpected formula in inventory')
if check['02-56项任务'].freeze_panes!='C2' or check['01-50组缺口'].auto_filter.ref!=check['01-50组缺口'].dimensions:
    raise RuntimeError('Workbook tracking layout missing')
if len(check['03-222个子项'].data_validations.dataValidation)!=1:
    raise RuntimeError('Workbook tracking validation missing')
check.close()
print(json.dumps({'operation':'document-generation-and-deliverable-readback-only','product_goal':'PAUSED','product_validation_executed':False,'tasks':56,'steps':222,'gap_groups':50,'registered_integration_groups':len(integrations),'registered_remaining_rows':sum(len(x['remaining']) for x in integrations),'state_drift_ids':[x['id'] for x in drift],'outputs':[{'path':f.relative_to(ROOT).as_posix(),'bytes':f.stat().st_size,'sha256':hashlib.sha256(f.read_bytes()).hexdigest()} for f in [out_md,out_json,out_xlsx]],'workbook_status':'内容与结构检查通过；视觉检查未完成。'},ensure_ascii=False,indent=2))
