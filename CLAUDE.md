# CLAUDE.md — DocForge 单据坊 开发注意事项

本文件记录在本仓库中开发/构建时必须知道的约定、坑点和发布流程。产品设计以
`docs/DocForge-单据与合同软件设计.md` 为准；运行说明见 `README.md`。

## 项目结构速览

- `server/`：Go 服务端（module `docforge/server`，chi v5 + huma v2 + goose，MySQL 8.0）。入口 `cmd/docforge-server`，表结构在 `db/migrations/00001_init.sql`，业务模块在 `internal/modules/*`，通用基础设施在 `internal/core/*`。
- `desktop/`：Tauri 2 + Vue 3 + TS + Vite + Ant Design Vue 4 + Pinia + Vue Router + pdfjs-dist。Rust 代码在 `src-tauri/src/`（令牌安全存储、API 代理、PDF 预览打印/另存）。
- `deploy/`：`env/` 配置样例、`windows/` Inno Setup 安装脚本与服务安装脚本、`Dockerfile.server`、`docker-compose.yml`。
- `.github/workflows/`：`ci.yml`（检查+测试）、`release.yml`（**tag `v*` 自动触发**，也支持 `workflow_dispatch` 手动触发）。
- 两份被忽略的本地脚本在 `.runtime/`：开发用 MySQL 数据目录、`smoke.py`（服务端冒烟）、`e2e/ui-smoke.cjs`（Chrome+Playwright 的界面冒烟，不提交）。

## 环境与端口（重要）

| 场景 | API | MySQL | 备注 |
|---|---|---|---|
| 本机开发（`deploy/env/config.dev.yaml`） | `127.0.0.1:8082` | `127.0.0.1:3308`（库 `docforge`，用户 `docforge/docforge_dev`） | 8080 常被 StockForge 占用 |
| 安装包 / 生产默认 | `0.0.0.0:8090` | `127.0.0.1:3310` | 与 StockForge（8080/3307）错开可同机共存 |
| Docker Compose | `8090`（内部） | `mysql:3306` | `print.browser_url=ws://chromium:9222` |
| Vite 浏览器调试 | `http://127.0.0.1:1420` | — | 默认服务器地址 `http://127.0.0.1:8090`，本地连 8082 要在登录页改 |

- 默认管理员 `admin / Admin@12345`（种子写入，`must_change_password=1`；`DOCFORGE_ADMIN_PASSWORD` 环境变量可指定初始密码并免强制改密）。
- 本机启动独立开发 MySQL：复用 `C:/Program Files/StockForge/mysql/bin/mysqld.exe`，`--defaults-file=D:/works/rust/DocForge/.runtime/mysql/my.ini`（端口 3308）。
- **Rust 工具链**：本机默认 Rust 是 `stable-x86_64-pc-windows-gnu` 且 MinGW 链接器坏掉（缺 `-lgcc_eh`），本地运行 cargo 必须显式加工具链：`cargo +stable-x86_64-pc-windows-msvc ...`。CI（windows-latest）默认即 MSVC，无需指定。
- 本地 PDF 渲染用本机 Chrome：`C:/Program Files/Google/Chrome/Application/chrome.exe`（服务端自动探测）。

## 常用命令

```bash
# 服务端
cd server && gofmt -l . && go vet ./... && go test ./...
cd server && go run ./cmd/docforge-server --config ../deploy/env/config.dev.yaml
cd server && go run ./cmd/docforge-server --dump-openapi --config ../deploy/env/config.dev.yaml   # 生成 server/api/openapi.json（已 gitignore）

# 桌面端
cd desktop && pnpm install
cd desktop && pnpm dev            # 浏览器调试模式（127.0.0.1:1420）
cd desktop && pnpm tauri dev      # Tauri 桌面窗口
cd desktop && pnpm typecheck && pnpm test && pnpm build

# Rust
cd desktop/src-tauri && cargo +stable-x86_64-pc-windows-msvc fmt && cargo +stable-x86_64-pc-windows-msvc clippy --all-targets -- -D warnings
```

CI 会强制：服务端 `gofmt`、`go vet`、`go test`；桌面端 `vue-tsc --noEmit`、vitest、`vite build`；Rust `cargo fmt --check`、`cargo clippy --all-targets -- -D warnings`。**提交前本地先跑一遍。**

## 服务端编码约定与坑

- **错误信封**为平铺的 `{ code, message, field_errors?, trace_id }`（不是 StockForge 的 `{error:{...}}`），由 `internal/core/apperr` + `internal/core/httpx` 统一处理。成功响应直接返回对象 / `{items,total,page,page_size}` / `{ok:true}`。
- **Huma 输出必须包 `httpx.Out[T]`**（`httpx.Wrap(v)`），否则字段会被当成响应头（204 无 body）。参考任意 `api.go`。
- **Huma 请求体字段默认 required**：所有可选输入 JSON tag 必须带 `,omitempty`，由 service 层做中文校验（`apperr.ValidationField`）。新增可回传 DTO 的输入字段（如 `document_line` 的 `line_no/amount`、`document_clause` 的 `seq_no`）要加到输入 struct，否则前端回传会被 422 "unexpected property" 拒绝。
- **新增路由**记得挂 `authx.RequireAuth()` / `RequirePerm(...)`（huma）或 `authx.Protect(perm, handler)`（chi 原生，用于 PDF/文件流）。权限码集中在 `internal/core/authx/permissions.go`。
- **MySQL 语法**：不要用 `FOR UPDATE OF`（MySQL 不支持）；锁单据用 `SELECT id FROM biz_document WHERE id=? FOR UPDATE` 再读 join 视图。upsert 使用 `INSERT ... AS new ON DUPLICATE KEY UPDATE col = new.col`（8.0.19+ 别名语法）。单号在事务内对 `doc_number_sequence` 行 `FOR UPDATE` 后自增。
- **乐观锁**：`row_version` 初值 0，首次更新传 0 合法；不匹配返回 409 `VERSION_CONFLICT`。
- **价格备注记忆**写入必须在单据保存/确认的同一事务内（`masterdata.Service.UpsertMemoryTx`），失败整单回滚。
- 金额/数量一律 `shopspring/decimal`（`core/dec`：`dec.D` 可 JSON 字符串/数字，最多 4 位小数；金额 `dec.Amount = round(qty*price,2)`）；大写用 `core/rmb`。
- 图片上传（`modules/files`）：PNG/JPG/WEBP/SVG ≤5MB，sha256 内容寻址存 `data/files/`；SVG 做了脚本/事件属性拒绝校验。`sys_file.kind` 决定存储目录：`LOGO/SEAL/SIGNATURE/ASSET` → files，`RENDER` → pdf-cache，`PDF_ARCHIVE` → archive。
- 备份 `backup` 模块调用 `mysqldump`/`mysql`，密码只经 `MYSQL_PWD` 环境变量传递；开发配置指向 `C:/Program Files/StockForge/mysql/bin/`，安装包内指向 `{app}\mysql\bin\`。

## 模板与 PDF 渲染（printing 模块）

- `TemplateModel`（`schema_version` 必须为 1）：根 `blocks` 只允许 `header`/`body`/`footer` 容器；`Column` 同时用作分栏列（`width` 字符串 + `blocks`）和表格列（`field/title/width/align/format`）；`Block.Width` 是 `*SizeValue`（数字=毫米 或 CSS 字符串），序列化为 `"width": 18` 或 `"width": "16%"`。
- 校验入口 `model.Validate(vctx)`：`vctx.CustomKeys` 限定 `document.custom.<key>` 白名单（按单据类型传入）；表达式 `{{path | filter}}` 过滤器白名单只有 `money / amount_cn / date / datetime / upper / default / qr / barcode`；`default` 必须有参数（允许空字符串 `default("")`）。
- `seal` 顶层字段在 Validate 时迁移为 `layers` 的 seal 图层。渲染图层用 pdfcpu 叠加（`StampLayers`），仅接受 PNG/JPG；**未上传印章时跳过 seal 图层而不是报错**（保证开箱可打印）。
- 页脚页码：`page_number` 区块不进正文，由 `FirstPageNumberFormat` 找到格式交给 Chromium `footerTemplate`（`pageNumber`/`totalPages` class）；文字里的 `{{page.current}}` 不会被正文替换。
- 针式 `DOT_MATRIX`：强制 12pt、纯黑、无灰底、粗表格线、隐藏水印；作废单据在非针式模板自动追加「作废」水印（`RenderHTML` 尾部）。
- chromedp 每次渲染起独立临时 profile 与进程，`--host-resolver-rules=MAP * ~NOTFOUND` 禁网；A4 输出 595×842pt，241×140 输出 683×397pt（已实测）。
- 内置模板种子（`builtin.go`）只在模板 `current_version=1` 时随启动刷新；被用户编辑过的不覆盖。新增内置模板需同时保证 `Validate` 通过（否则启动日志 WARN 并跳过）。
- 模板/预览 PDF 等二进制接口是 chi 原生路由：`POST /templates/{id}/preview`、`GET /documents/{id}/pdf`、`GET /print-logs/{id}/file`。前端通过 `transport.download(path, body?)` 取 base64（Rust `api_download` 支持可选 body → POST）。

## 桌面端约定与坑

- **Vue 模板里的字面量 `{{...}}`**：Vue 会尝试插值，必须用 `<span v-pre>{{doc.no}}</span>`，或放到 script 常量里用 `:placeholder="constName"` 绑定（`placeholder="{{document.doc_no}}"` 这种写法会直接编译失败）。
- Ant Design Vue 4：两字中文按钮会自动插入空格（`登 录`、`保 存`），E2E 用正则 `/登\s*录/`；表格 `columns` 要标注 `ColumnsType`（`import type { ColumnsType } from 'ant-design-vue/es/table'`），否则 `align: string` 不兼容。
- `TemplateDesignerPage` 的编辑模型是内存中的 `TemplateModel`，每个区块带临时 `_id`（`templateDefaults.ts` 的 `assignIds`），保存前 `serializeModel` 会剥离 `_id`。撤销栈记录 JSON 快照；打字类编辑 600ms 合并为一步。
- 运输层 `src/api/transport.ts`：Tauri 环境下全部走 Rust invoke（`auth_login`、`api_request`、`api_download`、`api_upload`、`save_pdf`、`open_pdf`、`print_pdf`、`list_printers`），令牌不进入 WebView；浏览器调试模式回退为 fetch，refresh token 存在 `sessionStorage`（仅调试用）。新增接口只需在 `src/api/index.ts` 加函数，搜索/上传等复用既有 transport。
- `AppShell` 的「首次登录强制改密提醒」的“稍后再说”存在 `sessionStorage.docforge.mustChangeDismissed`，避免每次页面重挂载重复弹窗。
- 单据编辑页（`DocumentEditPage.vue`）行来源标记：`AUTO`（记忆价）/`MANUAL`（手工）/`EMPTY`；切换客户调用 `resolve-batch`，命中覆盖为 AUTO，未命中只清空 AUTO 字段保留 MANUAL；手工改动单价/备注即置 MANUAL。刷新预览会先静默保存草稿再 `POST /documents/{id}/render`。
- 单测在 `desktop/tests/`（vitest，node 环境）；`.vue` 组件未做单测，靠 `.runtime/e2e/ui-smoke.cjs` 冒烟。

## 构建、发布与 Action

- 触发规则：**推送 `v*` tag 自动触发 `release.yml`；也可在 GitHub Actions 手动触发并填写 tag**。
- 发布流程（本机已登录 `gh`，remote `origin` = `git@github.com:zoneBen/DocForge.git`；gh 的 https 凭据可直接推）：

```bash
git add -A && git commit -m "feat: ..."
git push -u origin main
git tag v0.0.1 && git push origin v0.0.1     # 或 gh workflow run release.yml -f tag=v0.0.1
gh run list --workflow=release.yml --limit 5
gh run watch <run-id> --exit-status
gh release view v0.0.1
```

- 产物（x64，Windows 10+）：
  - `DocForge-<ver>-windows-x64.exe` 一体化（客户端+server+MySQL 8.4+NSSM+SumatraPDF）
  - `DocForge-Client-<ver>-windows-x64.exe` 仅客户端
  - `docforge-server-<ver>-linux-x64.tar.gz`、`docforge-server-<ver>-windows-x64.exe`
- `release.yml` 会下载并校验第三方组件（MySQL 8.4.13.1 `b96b13...`、SumatraPDF 3.5.2 `66ccb3...` 的 SHA-256），升级版本时须同步改校验值。7-Zip 为 windows-latest 自带；Inno Setup 用 `choco install innosetup`，`ISCC.exe` 位于 `C:\Program Files (x86)\Inno Setup 6\`。
- Inno staging 布局：`dist/windows/{DocForge.exe,*.dll,docforge-server.exe,SumatraPDF.exe,nssm.exe,mysql/...}`；客户端 staging `dist/windows-client/bin/`。安装脚本模板在 `deploy/windows/DocForge.iss`、`DocForgeClient.iss`（版本号用 `/DDOCFORGE_VERSION=` 传入）。
- 若 Action 失败需要重跑同一 tag：先 `git push origin :refs/tags/v0.0.1` 删除远端 tag，`git tag -f v0.0.1` 后 `git push -f origin v0.0.1`（**重打 tag 前先把修复提交到 main**，因为工作流按 `ref: inputs.tag || github.ref` 检出 tag 对应提交）；或 `gh run rerun <run-id>`（沿用原提交，不包含新修复）；也可用 `gh workflow run release.yml -f tag=v0.0.1` 手动触发（同样检出 tag 提交）。
- Release 工作流踩过的坑（改动 `release.yml` 时注意）：
  - SumatraPDF 官方 zip 内文件名是 `SumatraPDF-<版本>-64.exe`（位于压缩包根目录，不带文件夹），staging 时用 `Get-ChildItem -Recurse -Include 'SumatraPDF.exe','SumatraPDF-*.exe'` 查找再重命名为 `SumatraPDF.exe`。
  - `server-build` 与 `windows-installer` 是两个 job，构建产物通过 `upload-artifact` 传输；`windows-installer` 在 `Publish GitHub Release` 之前必须先用 `actions/download-artifact@v4` 把 `docforge-server` 下载到 `dist/server`，否则发布步骤报 `Pattern 'dist/server/...' does not match any files`。
  - Release 各 job 都设置了 `ref: ${{ inputs.tag || github.ref }}`；手动 `workflow_dispatch` 时必须提供 `tag` 输入（且该 tag 需已存在并已推送）。
  - **Windows PowerShell 5.1 与 Inno Setup 都要求 UTF-8 带 BOM**：`deploy/windows/*.ps1` 和 `*.iss` 含中文字符，必须保存为 **UTF-8 with BOM + CRLF**。无 BOM 时 PS 5.1 会按 ANSI(GBK) 解析出语法错误（安装包静默失败：`C:\Program Files\DocForge` 里没有 `etc\config.yaml`、没有 `DocForgeMySQL/DocForgeServer` 服务、8090 端口不监听，客户端报「无法连接服务器」）。校验方法：`powershell.exe -NoProfile -Command "[System.Management.Automation.Language.Parser]::ParseFile('<路径>',[ref]$null,[ref]$errs)"` 应无错误。改完脚本后务必确认文件头 3 字节为 `EF BB BF`。
- 已发布记录：`v0.0.1`（tag 指向 `ac9434e`）已由 GitHub Actions 构建并发布到 https://github.com/zoneBen/DocForge/releases/tag/v0.0.1 ，资产：`DocForge-0.0.1-windows-x64.exe`（一体化，约 67MB）、`DocForge-Client-0.0.1-windows-x64.exe`（仅客户端，约 11.5MB）、`docforge-server-0.0.1-linux-x64.tar.gz`、`docforge-server-0.0.1-windows-x64.exe`。
- 不要提交：`.runtime/`、`server/data/`、`desktop/dist/`、`desktop/src-tauri/target/`、`desktop/src-tauri/gen/`、`node_modules/`、`deploy/env/.env`、`deploy/data/`、`dist/`（均已在 `.gitignore`）。
- 本机无法完整跑 `tauri build` 的安装包阶段时，注意 Windows 本地需用 MSVC 工具链（见上）；`src-tauri/icons/` 由 `node scripts/generate-icons.mjs` 生成，勿手改。

## 已知设计取舍（与文档对应的实现口径）

- 文档 §11.2 验收清单均已通过服务端冒烟（`.runtime/smoke.py`）与界面冒烟（`.runtime/e2e/ui-smoke.cjs`）验证；批次冒烟数据仅存在于本地 `.runtime/mysql` 与 `server/data`，不随仓库提交。
- `POST /documents/{id}/confirm` 会自动归档 PDF；若模板/渲染器暂不可用，确认仍成功但归档失败并记 `doc_print_log` FAILED，可在详情页「重新归档」。
- 单据复制不写价格记忆（新草稿后续保存时按正常规则写入）。
- 单号在创建草稿时占用，删除草稿不回收；重置周期按单据日期所在周期计算（`period_key`：ALL / 年 / 月）。
- 条款「保存为默认条款」会把当前条款写入客户专属绑定：已关联的条款回写标题/内容到条款库，无 `clause_id` 的临时条款会新建到条款库后绑定。
- Docker 镜像未内置 mysql 客户端，容器内备份/还原不可用（README 已说明）；Windows 一体化安装包内置。
