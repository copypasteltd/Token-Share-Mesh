# Native corresponding source recipe

This is a recipe for the later unified verification phase. **Do not execute it during the current CODE_FIRST phase.** All 56 tasks/222 steps and the test-admission gate remain authoritative.

1. Use the repository's single `dev/src/go.mod` and its existing `go.sum`, with the pinned native Go toolchain. No second Go module is needed for this component.
2. Build from the checked-out derivative source, not `main`, a downloaded binary, the upstream server or its install scripts. `SOURCE.json`, notices, original bytes, derivative Go files and the application source form the corresponding-source material.
3. Keep the native toolchain's automatic version switching disabled. The direct package depends only on standard-library packages and existing `shared/strictjson`; whole-application dependencies continue to use the existing lock files.
4. After the full-code gate opens, the native package build target is `./gateway/sub2compat` from `dev/src`; the combined relay target is `./gateway/core`. The unified test command from the repository root is:

```powershell
python -B -X utf8 dev/tools/原生开发.py test -count=1 ./gateway/core ./gateway/sub2compat
```

The command above is not a current test result or permission to bypass the gate. It uses the project's native wrapper and contains no Docker, WSL, VM, emulator or testcontainers step. Real OpenAI/Anthropic SDK, original seller funding, GPU/LM Studio and E2E qualification require their separate whole-flow cases.

If original sources are upgraded later, the source-only authoring order is: read a new fixed commit/tree/license, write a new immutable snapshot and explicit derivative changes, then format only derivative Go files. The current materializer is `dev/tools/固定Sub2API协议源码.py`; it reads the already acquired fixed reference files under this project's `runtime/references/` and never downloads, builds or runs the upstream server. Do not use the formatter on `dev/vendor-source/`.

For a future combined binary release, include all applicable license texts and notices and fulfill the LGPL section 4 source/relinking requirements. No verified binary artifact or standalone native build is claimed at this checkpoint.
