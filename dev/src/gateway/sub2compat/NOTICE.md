# Sub2API protocol component notice

This component contains modified protocol code from [Wei-Shaw/sub2api, commit f53641e53c8da5efd959595c1eac696bdc0a3a57](https://github.com/Wei-Shaw/sub2api/tree/f53641e53c8da5efd959595c1eac696bdc0a3a57).

Copyright (c) 2026 Wesley Liddick and Sub2API contributors. The pinned README identifies **LGPL version 3 or later**. The original license is supplied as [COPYING.LESSER](COPYING.LESSER), together with the incorporated GNU GPL v3 text in [COPYING](COPYING). No warranty is provided.

Token Share Mesh modifications dated 2026-12-02:

- Relocate the 21 `backend/internal/pkg/apicompat` Go files into the component's private package. Add provenance notices and rewrite the two internal model-helper imports.
- Select only the referenced OpenAI/Claude model spelling functions and one reverse-name map from their original files. OAuth, default headers, client impersonation and embedded system instructions are excluded.
- Add the separately authored bounded `Pair.Request`, `Pair.Response` and `Pair.Frames` wrapper, exact text/limit checks, basic original usage projection, and explicit buffered SSE rendering. These new component files are also offered under LGPL-3.0-or-later.
- Integrate the wrapper through six distinctly named, unpublished BUFFERED profiles in `gateway/core`. Existing native profile IDs and current C2C release permissions are not replaced.

[SOURCE.json](SOURCE.json) records the repository, fixed commit, original Git blob IDs, SHA-256 values, selected paths and modifications. Original files are provided unchanged in `dev/vendor-source/sub2api/f53641e53c8da5efd959595c1eac696bdc0a3a57/` at the repository root, outside the Go module; the build uses the derivative package and the actual application source under `dev/src/`.

Only standard-library imports and the project's existing strict JSON package are used by the selected dependency closure. The upstream server, module dependency graph, Gin, Redis, database, subscription ledger, account pool, pricing, content logging, telemetry, install and container scripts are not build dependencies of this component. This is a source selection statement; compilation and dependency validation have not run.

This source delivery includes original and modified library sources, notices, license texts, the native build recipe and the application's current source/lock files. A future combined binary distribution must preserve LGPL notices, the library's modification/debugging rights, and the corresponding-source or suitable relinking mechanism required by LGPL section 4. Supplying this component does not assign an LGPL license to unrelated project files. This checkpoint distributes source and does not claim a verified binary release or completed license review of all other project components.

The source snapshot and its licenses remain byte-frozen. A future upgrade must use a new fixed snapshot, update notices and inspect semantic/default changes; it must not overwrite the original bytes or activate `latest` automatically.

本组件保留上游署名、LGPL-3.0-or-later/GPL 文本、固定原始文件及修改说明。新增封装同样采用 LGPL-3.0-or-later；全仓库其他文件的许可不据此变更。后续二进制分发应提供相应源码或满足许可的重链接机制，并保留调试修改本库所需的权利。当前仅为源码交付，尚未编译或验证二进制。
