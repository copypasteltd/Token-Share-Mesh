"""Materialize reviewed, pinned source bytes only; never build or execute them."""
from pathlib import Path
import hashlib
import json
import re

ROOT = Path(__file__).resolve().parents[2]
COMMIT = 'f53641e53c8da5efd959595c1eac696bdc0a3a57'
REFERENCE = ROOT / 'runtime/references' / ('sub2api-' + COMMIT)
ORIGINAL = ROOT / 'dev/vendor-source/sub2api' / COMMIT
TARGET = ROOT / 'dev/src/gateway/sub2compat/internal'
PREFIX = 'backend/internal/pkg/'
HEADER = ('// SPDX-License-Identifier: LGPL-3.0-or-later\n'
          '// Copyright (c) 2026 Wesley Liddick and Sub2API contributors.\n'
          '// Token Share Mesh modifications, 2026-12-02: local package imports\n'
          '// and isolated protocol-only source selection. See SOURCE.json.\n')

def freeze(path, raw):
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists() and path.read_bytes() != raw:
        raise ValueError('Pinned upstream source bytes are immutable: ' + str(path.relative_to(ROOT)))
    if not path.exists():
        path.write_bytes(raw)

def functions(raw, names):
    body = raw.decode('utf-8')
    return '\n\n'.join(re.search(r'(?ms)^func ' + re.escape(name) + r'\(.*?^\}', body).group() for name in names)

def main():
    tree = json.loads((REFERENCE / 'tree.json').read_text(encoding='utf-8'))['tree']
    chosen = [v for v in tree if v['type'] == 'blob' and (
        v['path'] in ['LICENSE', 'README.md', 'backend/go.mod', PREFIX+'openai/constants.go', PREFIX+'claude/constants.go', PREFIX+'claude/effort_catalog.go'] or
        (v['path'].startswith(PREFIX+'apicompat/') and v['path'].endswith('.go') and not v['path'].endswith('_test.go')))]
    records = []
    for value in chosen:
        raw = (REFERENCE / value['path']).read_bytes()
        blob = hashlib.sha1(b'blob ' + str(len(raw)).encode() + b'\x00' + raw).hexdigest()
        if blob != value['sha']:
            raise ValueError('Downloaded source does not match the pinned Git tree')
        destination = ORIGINAL / value['path']
        freeze(destination, raw)
        record = {'upstream_path': value['path'], 'git_blob': blob, 'sha256': hashlib.sha256(raw).hexdigest(), 'original': destination.relative_to(ROOT).as_posix()}
        if value['path'].startswith(PREFIX+'apicompat/'):
            body = raw.decode('utf-8').replace('"github.com/Wei-Shaw/sub2api/internal/pkg/openai"', '"p11.local/compute/gateway/sub2compat/internal/openai"').replace('"github.com/Wei-Shaw/sub2api/internal/pkg/claude"', '"p11.local/compute/gateway/sub2compat/internal/claude"')
            target = TARGET / 'apicompat' / Path(value['path']).name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(HEADER + body, encoding='utf-8', newline='\n')
            record['derivative'] = target.relative_to(ROOT).as_posix()
            record['modifications'] = 'Notice header and local imports only. Runtime entry is the separately bounded wrapper; upstream defaults are not policy.'
        records.append(record)
    openai = (REFERENCE / (PREFIX+'openai/constants.go')).read_bytes()
    names = ['CanonicalizeOpenAIModelAliasSpelling', 'IsGPT6SolOrLunaModelSpelling', 'GPT62ModelID', 'IsGPT61SolModelSpelling', 'IsGPT61TerraModelSpelling', 'ValidateGPT61SolReasoningEffort', 'ValidateGPT61TerraReasoningEffort', 'ValidateGPT61ReasoningEffort', 'ValidateGPT62ReasoningEffort']
    target = TARGET / 'openai/model_spelling.go'
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(HEADER + 'package openai\n\nimport ("fmt"; "strings")\n\n' + functions(openai, names) + '\n', encoding='utf-8', newline='\n')
    claude = (REFERENCE / (PREFIX+'claude/effort_catalog.go')).read_bytes()
    constants = (REFERENCE / (PREFIX+'claude/constants.go')).read_text(encoding='utf-8')
    overrides = re.search(r'(?ms)^var ModelIDReverseOverrides = .*?^\}', constants).group()
    target = TARGET / 'claude/model_spelling.go'
    target.parent.mkdir(parents=True, exist_ok=True)
    names = ['IsOpus55', 'IsSonnet55', 'IsHaiku55', 'IsFable52', 'IsMythos52', 'normalizeEffortModelID']
    target.write_text(HEADER + 'package claude\n\nimport ("strings"; "unicode")\n\n' + overrides + '\n\n' + functions(claude, names) + '\n', encoding='utf-8', newline='\n')
    package = ROOT / 'dev/src/gateway/sub2compat'
    freeze(package/'COPYING.LESSER', (ORIGINAL/'LICENSE').read_bytes())
    freeze(package/'COPYING', (ROOT/'dev/licenses/ComfyUI-2c75dc1b379a59e0880619d029607af5169a62ef-GPL-3.0.txt').read_bytes())
    manifest = {'profile_id':'P11_SUB2API_PROTOCOL_SOURCE_1','repository':'https://github.com/Wei-Shaw/sub2api','commit':COMMIT,'license':'LGPL-3.0-or-later',
        'copyright':'Copyright (c) 2026 Wesley Liddick and Sub2API contributors','source_only':True,'compiled_or_executed':False,
        'original_bytes_policy':'Immutable. Source changes require a new pinned snapshot and explicit derivative notice.',
        'selected_package':'backend/internal/pkg/apicompat','transitive_selection':'Only referenced pure model spelling functions; no HTTP/OAuth/default headers/embedded system prompts.',
        'dependencies':{'added_external_go_modules':[],'runtime_imports':'Go standard library plus existing p11 strict JSON. No upstream go.mod dependency is inherited.'},
        'excluded':['account_pool','scheduler','wallet','pricing','usage_debit','oauth','provider_impersonation','content_logs','telemetry','database','redis','gin','deploy','docker','install_scripts'],
        'model_helpers':{'openai':{'source':PREFIX+'openai/constants.go','functions':['CanonicalizeOpenAIModelAliasSpelling','IsGPT6SolOrLunaModelSpelling','GPT62ModelID','IsGPT61SolModelSpelling','IsGPT61TerraModelSpelling','ValidateGPT61SolReasoningEffort','ValidateGPT61TerraReasoningEffort','ValidateGPT61ReasoningEffort','ValidateGPT62ReasoningEffort']},'claude':{'sources':[PREFIX+'claude/effort_catalog.go',PREFIX+'claude/constants.go'],'functions':names,'data':['ModelIDReverseOverrides']}},
        'files':records}
    (package/'SOURCE.json').write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+'\n',encoding='utf-8',newline='\n')
    print(json.dumps({'pinned_commit':COMMIT,'upstream_source_files':len(records),'protocol_go_files':sum('derivative' in v for v in records),'build_test_runtime':'NOT_RUN'},ensure_ascii=False))

if __name__ == '__main__':
    main()
