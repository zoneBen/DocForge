# DocForge 单据坊

> **Every document, done right.** 每一张单据，都拿得出手。

面向小企业的轻量单据与合同制作软件：维护客户与商品，灵活设计单据模板，按「客户 + 单据类型」自动套用条款，单价与行备注按「客户 + 商品」自动记忆并在下次开单时带出。

- 设计文档：[`docs/DocForge-单据与合同软件设计.md`](docs/DocForge-单据与合同软件设计.md)
- 与 StockForge 是两款独立软件：DocForge 不共享数据库与运行时，仅沿用其验证过的 `TemplateModel`、HTML→PDF 管线与模板编辑器交互设计，并按轻量定位裁剪。

## 功能一览

| 模块 | 能力 |
|---|---|
| 客户 / 商品 | 编码自动生成（C0001 / P0001）、搜索筛选、启停、软删除（被引用时只能停用）；商品不存价格 |
| 价格备注记忆 | 保存单据（草稿/确认）时自动 upsert 最近单价与行备注；按客户+商品跨单据类型共享；维护页可编辑/删除/按客户清空 |
| 单据类型 | 内置 4 类：销售合同（HT+yyyyMM）、销售订单（SO+yyyyMMdd）、出库单（CK+yyyyMMdd）、报价单（BJ+yyyyMM）；可自定义类型、单号规则（前缀/日期格式/流水位数/重置周期）与自定义字段（text/textarea/number/date/select/checkbox） |
| 单据 | 草稿→确认→作废状态机；单号在创建草稿时占用；乐观锁 `row_version`；客户/条款快照；行金额四舍五入到分、合计与人民币大写；复制为新草稿；确认时自动归档 PDF |
| 条款体系 | 条款库（支持 `{{doc.no}}`、`{{doc.date+30d}}`、`{{partner.name}}` 等白名单占位符）；默认条款组（按单据类型）与客户专属条款组（整体覆盖）；单据内条款为快照，可「保存为默认条款」回写绑定 |
| 模板 | `TemplateModel`（schema_version=1）：header/body/footer、text/image/row/column/spacer/divider/table/clauses/signature/conditional/loop/page_break/watermark/page_number/barcode/qrcode；顶层容器 + 绝对毫米坐标图层（seal/image/barcode/qrcode）；变量与过滤器（money/amount_cn/date/datetime/upper/default/qr/barcode）；版本化、回滚、预览、类型默认/客户专属绑定 |
| 可视化设计器 | 三栏工作台：区块库、纸张画布（A4/A5/A3/Letter/针式 241×140 等）、属性面板、图层表格、变量选择、高级 JSON 模式、撤销/重做（Ctrl+Z / Ctrl+Y）、缩放、样例数据 PDF 预览 |
| PDF 管线 | `TemplateModel → HTML/CSS → chromedp(Chromium) → 图层/印章叠加(pdfcpu) → 落盘缓存`；预览与打印同源；针式模板（DOT_MATRIX）纯黑、去灰底、加粗表格线、字号 ≥12pt、自动隐藏水印；作废单据自动加「作废」水印（针式除外） |
| 系统 | 三角色固定权限（ADMIN/CLERK/VIEWER，服务端逐接口校验）；JWT（Access 15 分钟 / Refresh 7 天可吊销、轮换）；公司信息与 Logo/印章/签名/资产上传；用户管理；打印记录；审计日志；备份还原（mysqldump + 上传文件 ZIP） |

## 仓库结构

```text
DocForge/
├── server/                    Go 服务端（chi v5 + huma v2 + goose，MySQL 8.0）
│   ├── cmd/docforge-server/   入口（--config / --dump-openapi / --migrate-only）
│   ├── db/migrations/         00001_init.sql（全部表结构）
│   └── internal/
│       ├── core/              config / database / authx / httpx / apperr / audit / dec / filestore / idgen / rmb
│       ├── app/               路由装配（huma + chi）、中间件、错误信封
│       └── modules/
│           ├── identity/      登录 / 刷新 / 用户管理 / 三角色权限
│           ├── company/       公司信息
│           ├── files/         图片资产上传与下载（sha256 存储）、渲染/归档文件
│           ├── masterdata/    客户、商品、价格备注记忆
│           ├── clauses/       条款库、条款绑定、占位符展开
│           ├── documents/     单据类型、编号、单据 CRUD/确认/作废/复制
│           ├── printing/      TemplateModel、渲染、chromedp PDF、图层、内置模板、模板/绑定/版本、打印日志
│           ├── backup/        备份 ZIP / 还原
│           └── auditapi/      审计日志查询
├── desktop/                   Tauri 2 + Vue 3 + TypeScript + Vite + Ant Design Vue 4 + Pinia + Vue Router + pdfjs-dist
│   ├── src/                   features/{auth,dashboard,masterdata,documents,clauses,doctypes,templates,system}
│   └── src-tauri/             Rust：令牌安全存储（系统凭据库）、API 代理、PDF 打开/打印/另存、图标
├── deploy/
│   ├── env/                   config.example.yaml / config.dev.yaml / .env.example
│   ├── windows/               DocForge.iss（一体化）、DocForgeClient.iss（客户端）、服务安装/卸载脚本
│   ├── Dockerfile.server      Linux 服务端镜像（含 fonts-noto-cjk）
│   └── docker-compose.yml     server + MySQL + headless Chromium
├── .github/workflows/         ci.yml、release.yml（tag v* 自动 / 手动触发，x64）
├── Makefile
└── docs/
```

## 本地开发

### 1. 准备 MySQL 8

任选其一：

- Docker：`docker run -d --name docforge-mysql -p 3308:3306 -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=docforge -e MYSQL_USER=docforge -e MYSQL_PASSWORD=docforge_dev mysql:8.0 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci`
- 或使用本机 MySQL 8，并在 `deploy/env/config.dev.yaml` 修改 `database.dsn`。

开发用连接串（`config.dev.yaml` 默认）：

```text
docforge:docforge_dev@tcp(127.0.0.1:3308)/docforge?parseTime=true&loc=UTC&charset=utf8mb4&multiStatements=true
```

> `config.dev.yaml` 默认监听 `127.0.0.1:8082`（8080 常被 StockForge 占用），安装包/生产默认端口为 `8090`。

### 2. 启动服务端

```bash
cd server
go run ./cmd/docforge-server --config ../deploy/env/config.dev.yaml
```

首次启动会自动执行迁移与种子数据：默认管理员 `admin` / `Admin@12345`（首次登录后提示修改密码；也可通过环境变量 `DOCFORGE_ADMIN_PASSWORD` 指定初始密码并免除强制改密）、内置单据类型 4 类、内置条款 3 条、内置模板 5 套（含 241×140 针式出库单）。

PDF 渲染需要本机有 Chrome 或 Edge（自动探测；也可用 `DOCFORGE_PDF_BROWSER` 或 `print.browser_path` 指定，Docker 用 `print.browser_url` 连接 sidecar）。

### 3. 启动桌面端

```bash
cd desktop
pnpm install
pnpm tauri dev     # Tauri 桌面窗口
# 或
pnpm dev           # 浏览器调试模式：http://127.0.0.1:1420（请求直连服务端）
```

浏览器调试模式下请在登录页填写服务端地址 `http://127.0.0.1:8082`。

### 4. 测试与检查

```bash
cd server && gofmt -l . && go vet ./... && go test ./...
cd desktop && pnpm typecheck && pnpm test && pnpm build
cd desktop/src-tauri && cargo fmt --check && cargo clippy --all-targets -- -D warnings
```

服务端单元测试覆盖：人民币大写边界、条款占位符与日期月末截断、单号规则、模板校验/渲染/条件/循环/针式 CSS/转义、条码与二维码、权限矩阵、JWT/密码、金额格式化。桌面端 vitest 覆盖金额/大写/标签格式化与模板模型编辑工具。

## 配置项（YAML 或 `DOCFORGE_` 环境变量）

优先级：`DOCFORGE_*` 环境变量 > YAML > 内置默认值。环境变量名为 YAML 路径转大写（如 `server.bind` → `DOCFORGE_SERVER_BIND`，`database.dsn` → `DOCFORGE_DATABASE_DSN`）。完整样例见 `deploy/env/config.example.yaml`。

| 配置 | 说明 |
|---|---|
| `server.bind` | 监听地址，开发默认 `127.0.0.1:8082`，安装包/生产 `0.0.0.0:8090` |
| `database.dsn` | MySQL DSN，必须包含 `parseTime=true` |
| `auth.jwt_secret` | 至少 32 字符；`access_ttl_minutes=15`、`refresh_ttl_days=7` |
| `storage.dir` / `max_upload_mb` | 上传图片目录（sha256 存储）与单文件上限（默认 6MB，业务限制 5MB） |
| `print.browser_path` / `print.browser_url` | 本机 Chrome/Edge 路径，或远程 headless Chromium 地址（如 `ws://chromium:9222`） |
| `print.cache_dir` / `archive_dir` / `max_cache_mb` | 渲染缓存、归档 PDF 与缓存上限（后台自动清理） |
| `backup.dir` / `interval_hours` / `retention_days` / `mysqldump_path` / `mysql_path` | 定时备份与备份/还原使用的 MySQL 客户端 |

## API 约定

- 统一前缀 `/api/v1`；成功响应直接返回对象 / 列表 `{items,total,page,page_size}` / `{ok:true}`。
- 错误信封：`{ "code", "message", "field_errors"?: [{"field","message"}], "trace_id" }`。
- 认证：`Authorization: Bearer <access_token>`；`POST /auth/login`、`/auth/refresh`、`/auth/logout`、`GET /me`；刷新令牌哈希存库并轮换，重复使用旧令牌被拒绝；登录失败限流（用户名+IP，5 分钟 10 次）。
- 关键接口（完整列表见 `server/api/openapi.json`，可用 `go run ./cmd/docforge-server --dump-openapi` 重新生成）：
  - 客户 / 商品 / 价格记忆：`/customers`、`/products`、`/price-memory`、`/price-memory/resolve`、`/price-memory/resolve-batch`
  - 单据类型与默认值：`/doc-types`、`/doc-types/{id}/next-number-preview`、`/doc-types/{id}/customers/{customer_id}/defaults`
  - 条款：`/clauses`、`/clause-bindings`、`/clause-bindings/copy-default`
  - 单据：`/documents`（CRUD）、`/documents/{id}/confirm|void|duplicate|render|archive`、`GET /documents/{id}/pdf`
  - 模板：`/templates`、`/templates/{id}/versions|activate`、`/templates/{id}/versions/{no}/restore`、`/templates/variables`、`POST /templates/{id}/preview`、`/template-bindings`
  - 系统：`/company`、`/files`、`/users`、`/print-logs`、`/audit-logs`、`/backups`

## 权限矩阵（固定三角色）

| 功能 | ADMIN | CLERK | VIEWER |
|---|---|---|---|
| 客户 / 商品 查看 / 维护 | ✓ / ✓ | ✓ / ✓ | ✓ / — |
| 价格备注记忆 查看 / 编辑删除 | ✓ / ✓ | ✓ / ✓ | ✓ / — |
| 公司信息 查看 / 维护（含图片资产） | ✓ / ✓ | ✓ / — | ✓ / — |
| 单据 查看 / 打印导出 | ✓ | ✓ | ✓ |
| 单据 新建 / 编辑 / 确认 / 作废 / 复制 | ✓ | ✓ | — |
| 条款库与绑定 查看 / 维护（含另存默认条款） | ✓ / ✓ | ✓ / ✓ | ✓ / — |
| 单据类型 查看 / 维护 | ✓ / ✓ | ✓ / — | ✓ / — |
| 模板 查看预览 / 设计发布绑定 | ✓ / ✓ | ✓ / — | ✓ / — |
| 用户管理、备份还原、审计日志、打印记录 | ✓ | — | — |

## Docker 部署（服务端）

```bash
cp deploy/env/.env.example deploy/env/.env   # 修改 JWT 密钥与数据库密码
docker compose --env-file deploy/env/.env -f deploy/docker-compose.yml up -d --build
```

- 服务端容器（含中文字体）监听 `8090`，通过 `ws://chromium:9222` 连接 `chromedp/headless-shell` sidecar 渲染 PDF。
- 宿主机目录 `DOCFORGE_DATA_DIR`（默认 `deploy/data`）挂载为 `/app/data`，包含 `files / pdf-cache / archive / backups / mysql`。
- 镜像未内置 MySQL 客户端：如需在 Docker 中执行备份/还原，请在 `Dockerfile.server` 额外安装 `default-mysql-client` 并配置 `backup.mysqldump_path/mysql_path`，或直接备份宿主机数据目录。

## Windows 安装包（GitHub Actions 自动构建）

工作流 `.github/workflows/release.yml`：

- **触发**：推送 `v*` 标签自动触发；或在 Actions 页面手动触发并填写 tag（如 `v0.1.0`）。
- **产物（x64，适配 Windows 10 及以上）**：
  - `DocForge-<版本>-windows-x64.exe`：**一体化安装包** —— 桌面客户端 + `docforge-server.exe` + 内嵌 MySQL 8.4 + NSSM 服务脚本 + SumatraPDF 打印引擎。安装后自动创建 `DocForgeMySQL`（127.0.0.1:3310）与 `DocForgeServer`（0.0.0.0:8090）两个 Windows 服务并配置防火墙；默认管理员 `admin / Admin@12345`。
  - `DocForge-Client-<版本>-windows-x64.exe`：**仅桌面客户端安装包** —— 只装 `DocForge.exe` 与运行库，登录页填写局域网服务端地址（`http://<服务器IP>:8090`）。
  - `docforge-server-<版本>-linux-x64.tar.gz`、`docforge-server-<版本>-windows-x64.exe`：独立服务端二进制。
- 一体化安装涉及第三方组件（内嵌 MySQL 8.4、NSSM 2.24、SumatraPDF 3.5.2），工作流会校验固定版本的 SHA-256；与 StockForge 错开端口（DocForge：MySQL 3310 / API 8090），可在同一台机器共存。

`.github/workflows/ci.yml`：服务端 gofmt / go vet / go test（带 MySQL 8 服务）、桌面端 typecheck / vitest / vite build、Rust fmt / clippy（-D warnings）。

## 设计与实现要点

- **价格备注记忆**：`POST/PUT /documents` 保存草稿与 `POST /documents/{id}/confirm` 确认时，在同一事务内遍历明细行对 `md_customer_product_memory` 执行 `INSERT ... ON DUPLICATE KEY UPDATE`；失败则整单回滚。客户端在选商品、选客户、切换客户时调用 resolve / resolve-batch 并按 `AUTO`（记忆价）/ `MANUAL`（手工）/ `EMPTY` 来源标记联动覆盖或清空。
- **条款快照**：新建单据按「客户专属组 > 类型默认组 > 空」解析并复制到 `biz_document_clause`；渲染时再展开 `{{doc.date+30d}}` 等白名单占位符；后续修改条款库或绑定不影响已保存单据。
- **单据模板**：内置 5 套（销售合同 A4、销售订单 A4、出库单 A4、出库单 241×140 针式、报价单 A4）；内置模板仅在 `current_version=1`（未被编辑过）时随启动刷新。
- **PDF 渲染**：`chromedp` 启动本机 Chrome/Edge（无网络解析、禁用后台网络、每页独立临时 profile），`PrintToPDF` 按物理尺寸出图（A4 = 595×842pt，241×140 = 683×397pt 已由冒烟测试验证）；页脚页码通过 `footerTemplate` 的 `pageNumber`/`totalPages` 实现；印章/二维码/条码/图片图层通过 `pdfcpu` 精确叠加（LAST/FIRST/ALL 页、透明度、旋转）。未上传印章时自动跳过印章图层，保证开箱即用。
- **桌面端安全**：Access Token 仅存于 Rust 进程内存，Refresh Token 存系统凭据库（Windows Credential Manager / macOS Keychain / Linux Secret Service）；WebView 不直接持有令牌，所有 API 经 Rust 代理并在 401 时自动刷新重试。

## 已知限制与后续扩展

- 服务端打印队列、批量合并 PDF、Excel 导入导出、商品参考价/客户价目表、单据关联（报价→合同→出库）、税率/多币种、移动端等为文档第 13 节列出的可选增强，未在首期实现。
- 设计器画布为近似预览（不执行变量与分页），最终效果以服务端渲染的「预览 PDF」为准。
- 浏览器调试模式下「打印」按钮不可用（需在 Tauri 桌面客户端中使用系统打印/SumatraPDF）；另存为 PDF 在浏览器模式下为下载文件。
