# 20 DocForge 单据坊 — 轻量单据与合同制作软件设计

> 文档日期：2027-01-01
> 目标：开发一款独立于 StockForge（D:\works\rust\StockForge） 的轻量软件，用于维护客户与商品、制作销售合同 / 出库单 / 报价单等各类单据。
> 参考：StockForge [05-单据合同与打印模板.md](05-单据合同与打印模板.md)、[08-多端工程架构.md](08-多端工程架构.md) §8、[14-运维打印与总账优化.md](14-运维打印与总账优化.md)、[15-对账单打印与资料维护优化.md](15-对账单打印与资料维护优化.md)、[17-打印模板可视化编辑器.md](17-打印模板可视化编辑器.md)。
> 关系：本文定义的是**另一款独立软件**（项目名 `docforge`），与 StockForge 不共享数据库和运行时；仅复用其验证过的打印模板模型、HTML→PDF 管线与交互设计，并按本软件的轻量定位裁剪。


使用github的action构建。默认规则当tag v* 的时候自动触发。也可以手动触发。
打包规范及要求
1. 需要构建 x86的 windows10+含以上版本适配的 exe 包 。


---

## 1. 名称与定位

### 1.1 名称

| 项 | 内容 |
|---|---|
| 中文名 | **单据坊** |
| 英文名 | **DocForge** |
| 产品全称 | **DocForge 单据坊** |
| 项目名 | **docforge** |
| 英文标语 | **Every document, done right.** |
| 中文标语 | **每一张单据，都拿得出手。** |
| 英文一句话 | A lightweight document & contract builder for small businesses. |
| 中文一句话 | 面向小企业的轻量单据与合同制作软件：维护客户与商品，灵活设计单据，按客户套用条款，价格备注自动记忆。 |

### 1.2 命名说明

- **Doc**：单据、合同、报价单、文档，覆盖本软件的全部产出物。
- **Forge**：打造、制作；与 StockForge 同属 Forge 产品家族，老用户一眼能理解两者关系。
- **单据坊**：「坊」是工坊，做单据的地方；通俗、直接，不限定行业，也不暗示库存/财务等本软件不做的能力。
- **产品分工**：StockForge 管库存、采购、生产与账目；DocForge 只做「客户 + 商品 + 单据 + 模板 + 条款」，轻量、独立部署，可单独面向只需要开合同和出库单的小商户。

### 1.3 标识符约定

| 用途 | 值 |
|---|---|
| GitHub 仓库 / 项目名 | `docforge` |
| Go module / 包前缀 | `docforge/server/...` |
| 产品名 | `DocForge` |
| 中文名 | `单据坊` |
| 应用 Bundle ID | `com.docforge.app` |
| 数据库名 | `docforge` |
| 服务端二进制 | `docforge-server` |
| 桌面端二进制 | `docforge-desktop` |
| 环境变量前缀 | `DOCFORGE_`（如 `DOCFORGE_DATABASE_URL`） |
| Docker Compose 项目 | `docforge` |
| 数据目录 | Linux `/var/lib/docforge`；Windows 安装目录下 `data/` |
| 默认管理员 | `admin` |
| 建议域名 | `docforge.app` / `docforge.cn`（正式使用前需检索可用性） |

### 1.4 备选名称

| 名称 | 优点 | 缺点 |
|---|---|---|
| **PaperForge / 纸坊** | 更强调纸张与打印排版 | 「纸」略窄，弱化了电子模板能力 |
| **DocCraft / 单据匠** | craft 强调手工打磨 | 与现有海外产品重名概率较高 |
| **Inkstone / 墨砚** | 中式文具气质，有印章/签约画面 | 语义偏文雅，小商户不易第一时间理解用途 |
| **Quire / 纸笺** | 简洁、有纸张意象 | 英文较生僻，中文「纸笺」偏文学 |

> 正式对外发布前需做商标（第 9 / 35 / 42 类）、域名、GitHub / 应用商店名称检查；如 `DocForge` 已被占用，优先改用 `PaperForge` 或 `Inkstone`。

---

## 2. 目标、范围与边界

### 2.1 已确认需求（与用户确认）

1. **单据类型可自由设计**：单据大体由标题、甲乙双方、商品列表、条款、签名、日期等组成，用户可自定义单据类型与版式；系统内置几个常用类型。
2. **运行形态**：局域网多用户桌面版（桌面客户端 + 一台服务端 + 数据库，多账号登录与简单权限）。
3. **价格 / 备注联动**：按「**客户 + 商品**」自动记住最近一次录入的单价与备注，下次选择同一客户和商品时自动带出。
4. **条款**：维护**条款库**，按「**客户 + 单据类型**」绑定默认条款；开单自动套用，单据内可增删改并保存快照。
5. **无需仓库联动**：不做库存、出入库流水、成本核算等复杂功能。

### 2.2 产品目标

- **资料简单**：客户、商品两张基础资料表即可开单；公司信息维护一次，全模板复用。
- **开单快**：选客户 → 选商品 → 单价/备注自动带出 → 金额合计与大写自动计算 → 预览打印。
- **模板灵活**：可视化拖拽设计任意版式的单据，支持变量、明细表、条款区、签章位、条码/二维码、水印、针式纸型。
- **条款好管**：条款库统一维护；不同客户、不同单据类型自动套用不同条款，且已出单据不受后续修改影响。
- **价格备注不丢**：不用单独维护客户价目表，开单时填过的价格和备注按「客户 + 商品」自动记住并下次带出。

### 2.3 明确不做（Non-goals）

- 仓库、库存、批次、盘点、调拨、出入库库存扣减
- 采购、BOM、生产、零售收银、收付款、总账、对账、发票/税控
- 复杂审批流、多级权限、字段级价格屏蔽（首期不做；仅三角色）
- 第三方电子签章、物流接口、财务软件对接
- 移动端 App（首期只做桌面端；预留 API 以便后续扩展）
- 多租户 SaaS（单公司部署；预留 `tenant_id` 可后续再加）

> 「出库单」在本软件中只是一张单据凭证：记录发出的商品、数量、金额与签收，不改变任何库存数据。用户需要它作为送货/交付凭证打印或存档。

### 2.4 与 StockForge 的沿用与裁剪

| StockForge 现有设计 | DocForge 处理 |
|---|---|
| `TemplateModel` JSON（v1）→ HTML/CSS → headless Chromium → PDF | **沿用**，作为唯一版式模型与渲染管线 |
| 区块（text/image/row/table/conditional/loop/signature/barcode/qrcode/watermark/page_number 等） | **沿用**，新增 `clauses` 区块渲染单据条款快照 |
| 图层（签章/图片/条码/二维码，毫米坐标、旋转、透明度）与 `seal` | **沿用** |
| 变量命名空间与过滤器（money / amount_cn / date / default …） | **沿用并精简**：去掉 work_order / contract / 权限脱敏相关变量 |
| 可视化模板拖拽编辑器、JSON 高级模式、版本快照、预览 | **沿用并简化**（无移动端、无权限变量过滤） |
| 模板绑定（客户 > 伙伴类型 > 默认） | **沿用并简化**：客户专属模板 > 单据类型默认模板 |
| 条款库（单条长文本 + 模板绑定 `terms_id`） | **升级**：条款库 + 按「客户 + 单据类型」绑定多条条款；单据保存条款快照；支持占位符 |
| 客户价目（`PartnerPrice` 阶梯价/有效期） | **替换**：不做价目表，改为「客户 + 商品」最近一次单价与备注记忆 |
| 打印队列、服务端静默打印、默认打印机、打印日志 | 首期：服务端生成 PDF，客户端预览 / 系统打印 / 另存；打印日志保留。服务端打印队列列为可选增强 |
| 权限 / 价格屏蔽 / 角色自定义 / 数据范围 | **大幅简化**：仅 ADMIN / CLERK / VIEWER 三个固定角色 |
| 库存、财务、生产、单据联动、对账单、移动端 | **移除** |

### 2.5 用户角色与典型场景

| 角色 | 典型用户 | 主要动作 |
|---|---|---|
| 管理员 ADMIN | 老板 / 店长 | 用户、公司信息、单据类型、条款库、模板设计、备份 |
| 制单员 CLERK | 销售内勤 / 文员 | 维护客户与商品、开单、套用条款、打印/导出 PDF |
| 只读 VIEWER | 业务员 / 财务查看 | 查看资料与单据、打印/导出 PDF，不能修改 |

---

## 3. 总体架构与技术选型

### 3.1 部署形态

```text
┌────────────────────────────┐        ┌────────────────────────────┐
│ Tauri 2 桌面客户端（多台）   │        │ Tauri 2 桌面客户端          │
│ Vue 3 + TS + Ant Design Vue │        │ ...                        │
│ · PDF.js 预览 / 系统打印     │        │                            │
└──────────────┬─────────────┘        └──────────────┬─────────────┘
               │ HTTPS / JSON（局域网）                 │
               └───────────────┬──────────────────────┘
                               ▼
               ┌──────────────────────────────────────┐
               │ Go 服务端（chi + huma）               │
               │  认证/角色 · 客户/商品 · 价格备注记忆   │
               │  单据/条款/模板 · HTML→PDF 渲染       │
               │  sqlc 仓储 · goose 迁移 · 审计/日志    │
               └───────┬──────────────────────┬───────┘
                       │ SQL                  │ 文件 / 进程
               ┌───────▼────────┐      ┌──────▼────────────────┐
               │ MySQL 8        │      │ 附件磁盘 + headless   │
               │ 业务表          │      │ Chromium + CJK 字体    │
               └────────────────┘      └───────────────────────┘
```

- 推荐部署：一台局域网服务器（或一台常开的办公电脑）运行 `docforge-server` + MySQL；各桌面客户端通过内网地址连接。
- 可选单机模式：同一台电脑以 Tauri sidecar 方式启动 `docforge-server`（仅监听 `127.0.0.1`），数据仍在本机 MySQL。
- 客户端**不直连数据库**：认证、角色校验、事务、单号、渲染、审计全部在服务端完成。

### 3.2 技术选型

| 层 | 选型 | 说明 |
|---|---|---|
| 桌面端 | Tauri 2（Rust）+ Vue 3 + TypeScript + Vite + Ant Design Vue 4 + Pinia + Vue Router | 与 StockForge 一致，可复用组件与工程经验 |
| PDF 预览 | pdfjs-dist | 预览即最终 PDF，保证屏幕与打印一致 |
| 服务端 | Go 1.26+ + chi v5 + huma v2 | 与 StockForge 一致 |
| 数据访问 | sqlc（固定 SQL）+ squirrel（动态查询）+ goose（迁移） | — |
| 数据库 | MySQL 8.0（InnoDB、utf8mb4、JSON） | 局域网多用户并发 |
| PDF 渲染 | TemplateModel → HTML/CSS → chromedp + headless Chromium | 沿用 StockForge 方案；可发现本机 Edge/Chrome 或容器 sidecar |
| 中文字体 | 随安装包分发 Noto Sans CJK SC / Source Han Sans SC | 避免乱码 |
| 认证 | Argon2id + JWT（Access / Refresh） | 桌面端安全存储令牌 |
| 条码 / 二维码 | boombuler/barcode + go-qrcode | 生成 SVG 内联到 HTML |
| 金额 | shopspring/decimal；人民币大写自研模块 | 禁止 float |
| Excel/导入导出 | excelize（后续增强） | 首期可用 CSV 导入客户/商品 |
| 日志 / 审计 | log/slog（JSON）+ trace_id；审计表 | — |
| 测试 | go test + httptest + Playwright（桌面关键流程） | — |

### 3.3 工程目录（建议）

```text
docforge/
├── server/
│   ├── cmd/docforge-server/
│   ├── internal/
│   │   ├── app/            # 启动、路由、中间件
│   │   ├── core/           # authx、httpx、apperr、audit、idgen、dec
│   │   └── modules/
│   │       ├── identity/   # 用户、角色、登录
│   │       ├── company/    # 公司信息、文件资产
│   │       ├── masterdata/ # 客户、商品、价格备注记忆
│   │       ├── documents/  # 单据类型、单据、明细、条款快照、编号
│   │       ├── clauses/    # 条款库、条款绑定
│   │       └── printing/   # 模板、版本、绑定、HTML→PDF、渲染缓存
│   ├── db/migrations/
│   └── data/               # 上传文件、PDF 缓存、归档（运行时）
├── desktop/                # Tauri 2 + Vue 3
│   └── src/features/{auth,masterdata,documents,clauses,printing,settings}
├── deploy/                 # docker-compose（server + mysql + chromium）
└── docs/
```

---

## 4. 功能需求

### 4.1 客户管理

- 列表：按编码 / 名称 / 联系人 / 电话搜索，启用状态筛选，分页；显示该客户单据数量（可选）。
- 新建 / 编辑 / 启用停用 / 软删除（有单据引用时仅可停用）。
- 客户字段：

| 字段 | 必填 | 说明 |
|---|---|---|
| code | 是 | 客户编码，唯一；不填可自动生成（如 `C0001`） |
| name | 是 | 客户全称（打印在对账单/合同抬头） |
| short_name | 否 | 简称（用于文件名、列表） |
| contact / phone / email | 否 | 联系人、电话、邮箱 |
| address | 否 | 地址 |
| tax_no | 否 | 税号 |
| bank_name / bank_account | 否 | 开户行、账号 |
| remark | 否 | 内部备注，不打印 |
| enabled | — | 是否启用 |

- 客户详情内提供两个快捷入口：
  - **默认条款**：按单据类型配置该客户的专属条款（见 4.6）。
  - **专属模板**：按单据类型为该客户指定专用打印模板（见 4.8 / 5.6）。

### 4.2 商品管理

- 列表：按编码 / 名称 / 规格 / 条码搜索，分类筛选，启用状态筛选，分页。
- 新建 / 编辑 / 启用停用 / 软删除（有单据引用时仅可停用）。
- 商品字段：

| 字段 | 必填 | 说明 |
|---|---|---|
| code | 是 | 商品编码，唯一；可自动生成 |
| name | 是 | 商品名称 |
| spec | 否 | 规格型号 |
| unit | 是 | 计量单位（默认「件」） |
| barcode | 否 | 条码，可用于选品搜索 |
| category | 否 | 分类（文本或字典） |
| remark | 否 | 商品资料备注（内部说明，不参与单据联动） |
| enabled | — | 是否启用 |

> **价格不保存在商品资料上**。单价与行备注由「客户 + 商品」记忆自动带出，或开单时手工录入（见 4.7）。如后续需要「商品参考价」，作为扩展项处理（见第 13 节）。

### 4.3 公司信息与图片资产

- 「系统设置 → 公司信息」维护：公司名称、简称、地址、电话、邮箱、税号、开户行、银行账号。
- 图片资产上传 / 更换 / 清除：
  - **公司标志 logo**：用于模板页眉或 `company.logo` 图片变量。
  - **电子印章 seal**：用于模板图层或 `seal` 叠印。
  - **签名 signature**：用于签章位或 `company.signature`。
- 支持 PNG/JPG/WEBP/SVG（印章与签名建议透明 PNG），限制单文件 ≤ 5 MB；上传后按 sha256 存储于 `data/files/`。
- Logo / 印章 / 签名内容参与 PDF 缓存指纹，更换后重新渲染立即生效。
- 公司信息与图片对全部模板与单据生效；已确认单据以归档 PDF 为准（见 4.9）。

### 4.4 单据类型

单据类型定义「这类单据的业务语义」，版式由模板决定。内置类型可改名、可停用，但不可删除；用户可新增自定义类型。

| 字段 | 说明 |
|---|---|
| code | 类型编码，唯一（大写字母/下划线），创建后不可改 |
| name | 类型名称，如「销售合同」「出库单」 |
| builtin | 是否内置 |
| enabled | 是否启用（停用后不可新建，历史单据仍可查看/打印） |
| number_rule | 单号规则 JSON：前缀、日期格式、流水位数、重置周期 |
| custom_fields | 单据自定义字段定义 JSON 数组 |
| sort_no | 菜单/下拉排序 |

**单号规则示例**：

```json
{ "prefix": "HT", "date_format": "yyyyMM", "width": 4, "reset": "MONTH" }
```

生成结果如 `HT202701-0001`。`reset` 支持 `NEVER` / `YEAR` / `MONTH`；按 `(doc_type_id, period_key)` 自增，事务内 `SELECT ... FOR UPDATE` 保证并发不重号。单号在**创建草稿时**占用，删除草稿不回收。

**自定义字段**（`custom_fields`）用于扩展单据表头，无需改代码：

```json
[
  { "key": "delivery_date", "label": "交货日期", "type": "date", "required": false },
  { "key": "payment_method", "label": "付款方式", "type": "text", "default": "款到发货" },
  { "key": "valid_until", "label": "有效期至", "type": "date" }
]
```

`type` 支持 `text` / `textarea` / `number` / `date` / `select`（附 `options`）/ `checkbox`。字段值保存在单据 `custom_fields`，模板通过 `{{document.custom.<key>}}` 引用。

**内置单据类型**（首次启动种子数据）：

| code | 名称 | 内置字段示例 | 单号规则 | 内置模板 |
|---|---|---|---|---|
| `SALES_CONTRACT` | 销售合同 | 交货日期、付款方式、有效期至 | `HT` + `yyyyMM` + 4 位，按月重置 | A4 销售合同 |
| `SALES_ORDER` | 销售订单 | 交货日期、付款方式 | `SO` + `yyyyMMdd` + 4 位，按年重置 | A4 销售订单 |
| `DELIVERY_NOTE` | 出库单 | 收货地址、收货人、联系电话 | `CK` + `yyyyMMdd` + 4 位，按年重置 | A4 出库单、241×140 二等分针式出库单 |
| `QUOTATION` | 报价单 | 报价有效期 | `BJ` + `yyyyMM` + 4 位，按月重置 | A4 报价单 |

> 其他类型（送货单、采购合同、收据、对账单等）由用户自行新增单据类型并配置模板即可，无需开发介入。

### 4.5 单据制作

#### 4.5.1 单据表头字段

| 字段 | 必填 | 说明 |
|---|---|---|
| doc_no | 是 | 按类型规则自动生成，唯一，不可编辑 |
| doc_type_id | 是 | 单据类型 |
| title | 是 | 单据标题，默认取类型名称，可改（如「XX 项目销售合同」） |
| doc_date | 是 | 单据日期，默认今天；用于条款占位符、打印格式 |
| customer_id | 是 | 客户；保存时快照客户名称/联系人/电话/地址/税号/开户行/账号到单据 |
| template_id | 否 | 选定模板（默认按 5.6 规则自动匹配） |
| remark | 否 | 单据备注 |
| custom_fields | 否 | 按单据类型定义的自定义字段值 |

#### 4.5.2 明细行字段

| 字段 | 必填 | 说明 |
|---|---|---|
| line_no | — | 行号，自动从 1 递增 |
| product_id | 否 | 选商品后自动带入以下快照；允许不选商品手工填写自由行 |
| product_code / product_name / spec / unit_name | 是（名称） | 选商品自动带入，可手工修改 |
| quantity | 是 | 数量，> 0，最多 4 位小数 |
| unit_price | 是 | 单价，≥ 0，最多 4 位小数；由价格备注记忆或手工录入 |
| amount | — | 金额 = round(quantity × unit_price, 2)，自动计算不可手改 |
| remark | 否 | 行备注；由价格备注记忆自动带出或手工录入 |

- 金额舍入规则：四舍五入到分（2 位小数）；合计金额 = Σ 行金额；合计数量 = Σ 数量。
- 金额大写由合计金额实时计算（人民币大写，如 `壹仟贰佰叁拾肆元伍角`）。
- 明细行支持：添加行（末行回车自动加行）、删除行、上移/下移、复制行；商品选择器支持编码/名称/条码/规格搜索。
- 最低保留 1 行空白行（草稿可保存空白行，但**确认时**每行必须有名称、数量 > 0、单价 ≥ 0）。
- **复制单据**：复制表头 + 明细 + 条款生成新草稿，单号重新生成，单据日期取当天。

#### 4.5.3 条款区

- 新建单据选定客户后，自动按「客户 + 单据类型」解析默认条款并写入单据（见 4.6）。
- 单据编辑页提供「条款」面板：从条款库添加、删除、上下调整顺序、临时修改标题/内容。
- 单据中的条款以**快照**形式保存（`biz_document_clause`），后续修改条款库或绑定不影响已保存单据。
- 「保存为默认条款」按钮：显式点击后，把当前条款列表写回该客户 + 该单据类型的绑定（覆盖原有绑定）。
- 点击后出现二次确认；无条款管理权限时按钮隐藏。

#### 4.5.4 状态机

```text
           保存草稿                  确认
 新建 ───────────────► DRAFT ────────────────► CONFIRMED ──作废──► VOID
                        │        （校验完整）         │
                        │ 删除（软删，占号不重用）      └─复制为新草稿
                        ▼
                      (已删除)
```

- **DRAFT 草稿**：可反复修改、删除、预览、打印。
- **CONFIRMED 已确认**：内容锁定，不可修改/删除；可打印、导出、归档、复制为新草稿；只能作废。
- **VOID 已作废**：不可修改、不可重新确认；保留记录与单号，打印时带「作废」水印（模板开启时）；可复制为新草稿。
- 版本控制：`row_version` 乐观锁，多人同时编辑同一草稿时后提交者收到冲突提示并重新加载。
- 审核/确认、作废均写审计日志（操作人、时间、原因）。

#### 4.5.5 校验

- 保存草稿：单据类型、客户、单据日期必填；明细可存在空白行；单号自动分配。
- 确认：客户必填；至少一行有效明细（名称非空、数量 > 0、单价 ≥ 0）；必填自定义字段已填；金额按规则重算。
- 校验失败返回结构化字段错误（`field_errors[]`），前端定位到对应输入框。

### 4.6 条款库与客户/单据绑定

#### 4.6.1 条款库

| 字段 | 说明 |
|---|---|
| code | 条款编码，唯一 |
| category | 分类，如「付款」「交期」「质量」「验收」「质保」「违约」「报价说明」 |
| title | 条款标题，可空 |
| content | 条款正文，纯文本，支持换行与白名单占位符（见 4.6.4） |
| enabled | 启停 |
| sort_no | 列表排序 |

- 支持按分类、关键字筛选；启用的条款可在单据与绑定界面选择。
- 条款正文按纯文本渲染（自动转义），不允许 HTML/脚本。
- 内置种子条款示例：
  - 「销售标准条款」：交货验收、7 日异议期、结算与逾期、不可抗力。
  - 「报价说明条款」：报价有效期、含税/不含税说明、运费说明。
  - 「出库签收条款」：请核对商品与数量、签收即视为验收、单据日期与打印日期。
  - 用户可编辑内置条款内容，但内置 `code` 不变。

#### 4.6.2 绑定（按客户 + 单据类型）

`doc_clause_binding` 按行保存「某个单据类型 / 某个客户使用哪些条款，以及顺序」：

| 绑定维度 | 含义 |
|---|---|
| `doc_type_id = T, customer_id IS NULL` | 单据类型 T 的**默认条款组**（适用于未配置专属条款的客户） |
| `doc_type_id = T, customer_id = C` | 客户 C 在单据类型 T 下的**专属条款组** |

**解析规则**（打开单据时，按客户 C 与类型 T）：

```text
1. 若客户 C 在类型 T 下存在专属绑定（至少一条启用的绑定行）→ 使用 C 的专属条款组（按 seq_no 排序）
2. 否则若类型 T 存在默认绑定（customer_id IS NULL）→ 使用默认条款组
3. 否则 → 空条款
```

- 专属组是**整体覆盖**默认组，不做合并，避免顺序与重复条款难以预期。
- 界面提供「从默认条款复制到该客户」，方便在默认组基础上微调。
- 客户资料页「默认条款」按单据类型维护专属条款；单据类型配置页维护默认条款；单据编辑页可临时增删改并「保存为默认」（写入专属绑定）。

#### 4.6.3 单据快照

- 单据创建（或切换客户后重新套用条款）时，将解析出的条款逐条复制到 `biz_document_clause`（`clause_id` 可空、`seq_no`、`title`、`content`）。
- 已保存单据的条款展示/打印只读快照，不读取条款库。
- 草稿内修改条款仅改快照；点击「保存为默认条款」才回写绑定表（需二次确认）。
- 条款库/绑定后续变化不影响任何已保存单据。

#### 4.6.4 条款占位符

条款正文支持小型、安全的白名单占位符，渲染时替换（不执行表达式，未知占位符原样保留）：

| 占位符 | 替换为 |
|---|---|
| `{{doc.no}}` | 单据编号 |
| `{{doc.date}}` | 单据日期 `yyyy-MM-dd` |
| `{{doc.date+1m}}` / `{{doc.date+7d}}` / `{{doc.date+1y}}` | 以单据日期为基准加减日/月/年（月末自动截断，如 1/31 + 1m → 2/28） |
| `{{doc.title}}` | 单据标题 |
| `{{partner.name}}` | 客户名称 |
| `{{company.name}}` | 本公司名称 |
| `{{today}}` / `{{today+7d}}` | 当前日期（及其加减） |

> 占位符语法、日期加减与 StockForge 条款库保持一致（`{{name(+N[dmy])}}`），方便复用实现与测试。

### 4.7 商品价格与备注记忆（核心）

#### 4.7.1 目标行为

- 用户第一次为「客户 A + 商品 P」开单时，单价和备注由用户手工填写。
- 保存单据后，系统**自动**把该行最终的单价与备注按「客户 A + 商品 P」记住（唯一记录，只保留最近一次）。
- 以后为同一客户 A 开任何单据，选择商品 P 时，单价和备注自动带出。
- 修改并再次保存后，记忆自动更新为最新值；无需用户额外维护价目表。

#### 4.7.2 记忆数据

`md_customer_product_memory`（唯一键 `(customer_id, product_id)`）：

| 字段 | 说明 |
|---|---|
| customer_id / product_id | 客户 + 商品 |
| last_unit_price | 最近一次保存的单价（DECIMAL(18,4)） |
| last_remark | 最近一次保存的行备注（可为空字符串） |
| last_doc_id | 最近一次写入来源单据 |
| last_used_at | 最近一次保存时间 |
| updated_by | 最近操作人 |

- 记忆不限单据类型：客户 A + 商品 P 在销售合同里录入的单价，同样会在出库单/报价单里带出（用户已确认的口径）。
- 记忆只保留最新值，不保存历史版本；来源单据可在记忆维护页查看跳转。

#### 4.7.3 读取 / 联动填充规则

触发时机与规则：

| 事件 | 命中记忆 | 未命中记忆 |
|---|---|---|
| 行内选择商品（且表头已选客户） | 写入该行 `unit_price`、`remark`，字段来源标记 `AUTO` | 新行：单价/备注留空，来源 `EMPTY`；已有行：保留手工值 |
| 先选商品、后选客户 | 客户选定后对所有带商品的行批量查询；命中则覆盖单价/备注并标记 `AUTO` | 行内来源为 `AUTO` 的字段清空；来源为 `MANUAL` 的字段保留 |
| 切换客户 | 对所有带商品的行批量查询：命中则覆盖单价/备注并标记 `AUTO`；未命中则清空原 `AUTO` 字段，保留 `MANUAL` 手工值 | 同左 |
| 切换/清空商品 | 行重置为空白（保留数量可配置），按新商品重新查询记忆 | 单价/备注留空 |
| 用户手工修改单价 / 备注 | 对应字段来源改为 `MANUAL` | — |
| 数量变化 | 不重新查记忆；仅重算金额 = 数量 × 单价 | — |

- 每次读写在字段旁以淡色标签提示来源：`记忆价`（AUTO）/ `手工`（MANUAL）。
- 未命中记忆时**不自动填商品默认价**（商品资料不存价格），避免把参考价误当成交价。
- 记忆查询失败（服务端错误/断网）不阻塞开单：提示「价格记忆暂不可用」，字段保持空白或手工值。

#### 4.7.4 自动保存（写入记忆）规则

- **触发时机**：单据保存成功（草稿或确认）时，在同一个服务端事务内遍历明细行执行 upsert。
- **写入条件**：行 `product_id` 非空、`unit_price` 非空且 ≥ 0（空白不写入）；`customer_id` 必填（单据表头必选客户）。
- **写入内容**：`last_unit_price = 行的 unit_price`；`last_remark = 行的 remark`（空字符串也会写入，即用户清空备注后下次带出空备注）；`last_doc_id`、`last_used_at = 保存时间`、`updated_by`。
- **同一单据重复商品行**：按行号顺序逐行 upsert，后面的行覆盖前面的行（最后一行为准）。
- **草稿也算**：保存草稿即更新记忆（用户填完价格保存后即可在下张单据带出）。
- **并发**：`INSERT ... ON DUPLICATE KEY UPDATE`，以服务端保存时间最晚者为准，最后保存覆盖。
- **作废 / 删除草稿**：不回滚记忆。
- **复制单据**：新草稿保存时同样按上述规则更新记忆；仅复制不保存则不写。
- 失败处理：记忆写入与单据保存在同一事务；记忆写入失败则整单保存失败并回滚，保证不出现「单据保存了但价格没记住」的情况。

#### 4.7.5 有效期/范围

- 不区分单据类型、日期、数量档位；不做阶梯价、币种、含税/未税切换（见第 13 节扩展）。
- 商品或客户停用后，已有记忆保留；停用客户不可新建单据，停用商品不可被新行选择。
- 记忆维护页（权限 `price_memo.write`）：
  - 列表按客户 / 商品 / 关键字筛选，显示客户、商品、编码、规格、最近单价、最近备注、最近使用时间、来源单据。
  - 可编辑单价/备注（相当于手工纠正记忆）、删除单条、按客户/商品清空。
  - 删除后下次选该「客户 + 商品」不再自动带出，直到再次保存含该组合的单据。

#### 4.7.6 其他联动填充

- 选商品：带入商品编码、名称、规格、单位；默认数量 1；重算金额/合计/大写。
- 选客户：带入客户快照展示（名称、联系人、电话、地址等）；未手工指定模板时自动匹配该客户默认模板（5.6）；未手工修改条款时自动套用该客户 + 类型的条款；重置客户专属自定义字段默认值（可选）。
- 修改数量或单价：行金额、合计数量、合计金额、大写金额实时联动。
- 选择模板/切换单据类型（仅新建时）：重新解析默认模板与条款。
- 手工改过条款或显式选过模板后，切换客户**不覆盖**手工内容，并在界面提示「条款/模板已手动调整，未随客户切换」；提供「重新套用客户默认」按钮。

### 4.8 模板、打印与导出（概览）

- 每个单据类型可配置一个默认模板；可为特定客户绑定专属模板（详见 5.6）。
- 新建单据时自动匹配模板；用户可在打印前切换同单据类型的其他启用模板。
- 服务端渲染 PDF → 客户端预览 → 系统打印 / 另存 PDF；支持批量选择同一类型单据合并导出 PDF（可选）。
- 详见第 5、6 节。

### 4.9 用户、权限与系统设置

- 用户：用户名、显示名、密码（Argon2id）、角色、启停；首次登录可强制改密；管理员可重置密码。
- 登录：Access Token（15 分钟）+ Refresh Token（7 天，可吊销）；登录失败限流。
- 固定三角色权限矩阵：

| 功能 | ADMIN | CLERK | VIEWER |
|---|---|---|---|
| 客户 / 商品 / 公司信息 查看 | ✓ | ✓ | ✓ |
| 客户 / 商品 维护 | ✓ | ✓ | — |
| 公司信息、Logo/印章/签名维护 | ✓ | — | — |
| 价格备注记忆 查看 | ✓ | ✓ | ✓ |
| 价格备注记忆 编辑 / 删除 | ✓ | ✓ | — |
| 单据 查看 / 打印 / 导出 | ✓ | ✓ | ✓ |
| 单据 新建 / 编辑草稿 / 确认 / 作废 / 复制 | ✓ | ✓ | — |
| 条款库 / 条款绑定 查看 | ✓ | ✓ | ✓ |
| 条款库 / 条款绑定 维护、另存为默认条款 | ✓ | ✓ | — |
| 单据类型 查看 | ✓ | ✓ | ✓ |
| 单据类型 维护（含编号规则、自定义字段） | ✓ | — | — |
| 模板 查看 / 预览 | ✓ | ✓ | ✓ |
| 模板 设计 / 保存 / 发布 / 绑定 | ✓ | — | — |
| 用户管理、备份还原、审计日志 | ✓ | — | — |

- 服务端为每个接口强制校验权限；客户端仅做按钮显隐。
- 系统设置：用户管理、公司信息、数据备份（定时 ZIP：数据库导出 + 上传文件，保留 30 天，可手动备份/下载/恢复）、打印记录、审计日志。

### 4.10 页面清单

```text
登录
工作台（可选：最近单据、快捷新建）
基础资料
  ├── 客户（列表 / 详情 / 默认条款 / 专属模板）
  ├── 商品（列表 / 编辑）
  └── 价格备注记忆（查询 / 编辑 / 删除）
单据
  ├── 单据列表（按类型、状态、客户、日期筛选）
  ├── 单据编辑（新建 / 草稿）
  └── 单据详情（已确认 / 已作废：打印、导出、复制、作废）
配置
  ├── 单据类型（含编号规则、自定义字段）
  ├── 条款库
  ├── 条款绑定（默认条款 + 客户专属）
  ├── 模板管理（列表 / 版本 / 绑定）
  └── 模板设计器（全屏可视化 + JSON 高级模式）
系统
  ├── 公司信息（含 Logo / 印章 / 签名）
  ├── 用户与角色
  ├── 打印记录
  ├── 数据备份与还原
  └── 审计日志
```

---

## 5. 单据模板设计（TemplateModel）

> 本章沿用 StockForge `docs/05` 的 `TemplateModel`（schema_version=1）与 `docs/08` §8 的 HTML 方案，并按 DocForge 的变量命名简化。TemplateModel 是**唯一事实来源**：可视化编辑器、JSON 高级模式、预览、PDF 渲染都只读写这一份结构。

### 5.1 顶层结构

```json
{
  "schema_version": 1,
  "page": {
    "size": "A4",
    "orientation": "portrait",
    "margin": { "top": 18, "right": 15, "bottom": 18, "left": 15 },
    "header_height": 0,
    "footer_height": 10,
    "printer_type": "STANDARD",
    "paper_name": "",
    "print_scale": 1.0,
    "print_offset_x": 0,
    "print_offset_y": 0
  },
  "theme": {
    "font_family": "Noto Sans CJK SC",
    "font_size": 10.5,
    "line_height": 1.5,
    "color": "#1f2328",
    "accent_color": "#1a5fb4"
  },
  "blocks": [
    { "type": "header", "blocks": [] },
    { "type": "body", "blocks": [] },
    { "type": "footer", "blocks": [] }
  ],
  "seal": { "enabled": false, "page": "LAST", "x": 0, "y": 0, "width": 42, "opacity": 0.9 },
  "layers": []
}
```

### 5.2 区块类型

| 类型 | 用途 | 关键属性 |
|---|---|---|
| `header` / `body` / `footer` | 页眉 / 正文 / 页脚容器 | `blocks` |
| `text` | 文本与变量 | `content`、`style`（字号、粗体、斜体、对齐、颜色） |
| `image` | logo / 印章 / 公司图片 / Data URI | `source`、`width`、`height`、`fit` |
| `row` | 水平分栏 | `columns[].width`、`gap`、`align` |
| `column` | 列容器 | `width`、`blocks` |
| `spacer` | 间距 | `height`（mm） |
| `divider` | 分割线 | `color`、`thickness` |
| `table` | 明细表 | `source`、`columns[]`、`header_repeat`、`row_height` |
| `clauses` | **单据条款快照** | `title`、`numbered`、`font_size`、`line_height`、`bullet` |
| `signature` | 签章区 | `height`、`left` / `right`（label、image） |
| `conditional` | 条件区块 | `condition`、`then`、`else` |
| `loop` | 循环区块 | `source`、`item_name`、`blocks` |
| `page_break` | 分页 | — |
| `watermark` | 水印 | `text`、`opacity`、`angle` |
| `page_number` | 页码 | `format`（如 `第 {{page.current}} / {{page.total}} 页`） |
| `barcode` | 一维码（正文内） | `value`、`barcode_type`（CODE128/CODE39/EAN13）、`show_text` |
| `qrcode` | 二维码（正文内） | `value`、`size` |

- `table` 的列：`field`、`title`、`width`、`align`、`format`（`money` 等）。
- `clauses` 区块按顺序渲染 `biz_document_clause` 快照，自动编号（一、二、三…或 1. 2. 3.，视 `bullet`），缺省标题为「条款」；若单据无条款则区块不占位。
- 条件表达式仅支持白名单形式（字段存在/非空/等于/不等于/数值比较），不支持任意脚本。

### 5.3 图层（Layers）与印章

- 图层以绝对毫米坐标叠加在页面上，不参与正文排版（沿用 StockForge `docs/14` §6、`docs/17`）：

| 字段 | 说明 |
|---|---|
| id | 图层 ID |
| type | `seal` / `image` / `barcode` / `qrcode` |
| page | `FIRST` / `LAST` / `ALL`，默认 `LAST` |
| x, y | 距页面左上角毫米数 |
| width, height | 毫米；0 表示按原比例/默认尺寸 |
| content | 条码/二维码内容（支持变量，如 `{{document.doc_no}}`） |
| source | 图片来源：`company.logo` / `company.seal` / `company.signature` / `asset:<code>` |
| barcode_type / show_text | 条码类型、是否显示文字 |
| opacity | 0–1，默认 1 |
| rotation | -180 ～ 180，默认 0 |

- 顶层 `seal` 兼容字段在打开旧模板时自动迁移为 `seal` 图层；新模板可直接用图层编辑。
- 针式（`DOT_MATRIX`）模板渲染时自动隐藏水印，签章图层按模板设置渲染。

### 5.4 变量

| 命名空间 | 来源 | 示例 |
|---|---|---|
| `company` | 公司信息 + 图片 | `company.name`、`company.address`、`company.phone`、`company.tax_no`、`company.bank_name`、`company.bank_account`、`company.logo`、`company.seal`、`company.signature` |
| `partner` | 单据快照的客户信息 | `partner.code`、`partner.name`、`partner.short_name`、`partner.contact`、`partner.phone`、`partner.email`、`partner.address`、`partner.tax_no`、`partner.bank_name`、`partner.bank_account` |
| `document` | 单据表头 | `document.doc_no`、`document.title`、`document.doc_date`、`document.status`、`document.remark`、`document.total_qty`、`document.total_amount`、`document.total_amount_cn`、`document.doc_type_name`、`document.created_by_name`、`document.confirmed_at` |
| `document.custom.*` | 自定义字段 | `document.custom.delivery_date`、`document.custom.payment_method` |
| `document.lines[]` | 明细行 | `line_no`、`product_code`、`product_name`、`spec`、`unit_name`、`quantity`、`unit_price`、`amount`、`remark` |
| `document.clauses[]` | 条款快照（配合 `loop`） | `seq_no`、`title`、`content` |
| `page` | 渲染器 | `page.current`、`page.total` |
| `user` | 当前操作人 | `user.display_name` |
| `system` | 系统 | `system.today`、`system.app_name` |

变量过滤器（模板函数白名单）：

| 过滤器 | 作用 | 示例 |
|---|---|---|
| `money` | 千分位 + 2 位小数 | `1234.5 → 1,234.50` |
| `amount_cn` | 人民币大写 | `1234.50 → 壹仟贰佰叁拾肆元伍角` |
| `date` | `yyyy-MM-dd` | `{{document.doc_date \| date}}` |
| `datetime` | `yyyy-MM-dd HH:mm` | — |
| `upper` | 转大写 | — |
| `default` | 空值兜底 | `{{partner.contact \| default("-")}}` |
| `qr` / `barcode` | 生成二维码/条码内容 | — |

- 仅注册上述函数；不提供 `env`、文件读取、命令执行、网络请求。
- 模板变量缺失时渲染为空字符串并记录警告；模板引用未知命名空间在保存/发布时校验报错。
- 变量清单由服务端 `GET /api/v1/templates/variables?doc_type_id=` 提供，供设计器展示插入。

### 5.5 模板绑定与解析

`doc_template_binding` 支持两个层级（比 StockForge 简化，无伙伴类型分组）：

| 维度 | 说明 |
|---|---|
| `doc_type_id` + `customer_id IS NULL` | 该单据类型的默认模板（`is_default=1`，或 `priority` 最小者） |
| `doc_type_id` + `customer_id = C` | 客户 C 的专属模板（优先级高于默认模板） |

解析顺序（为类型 T、客户 C 选默认打印模板）：

```text
1. 客户 C 在类型 T 上的专属绑定（按 priority 升序、启用中的 ACTIVE 模板）
2. 类型 T 的默认模板（is_default=1 且 ACTIVE）
3. 类型 T 下最近更新的 ACTIVE 模板
4. 报错：该单据类型没有可用模板
```

- 绑定表只存模板引用；同一模板可被多个类型/客户绑定。
- 单据新建时把匹配到的 `template_id` 写入单据；可手工切换为同类型的其他 ACTIVE 模板。
- 渲染（打印）时记录实际使用的 `template_id` 与 `template_version` 到打印日志/归档，保证可复现。
- 客户专属模板典型场景：大客户带专属 Logo/条款版式、外贸客户中英文对照版式、特定客户固定收货栏样式。

### 5.6 内置模板

| 模板 | 版式要点 |
|---|---|
| 销售合同（A4） | 页眉公司 Logo + 名称/地址/税号/开户行；标题；合同编号/签订日期；甲方（客户）与乙方（本公司）；明细表（序号/商品/规格/数量/单位/单价/金额/备注）；大写+小写合计；条款区；双方盖章签名区；末页盖公司章图层；页脚页码 |
| 销售订单（A4） | 公司抬头；订单号/日期；客户信息；明细表；合计；交期/付款方式（自定义字段）；条款区；签章位；页脚页码 |
| 出库单（A4） | 公司抬头；出库单号/日期；收货单位/联系人/电话/地址；明细表（序号/商品/规格/单位/数量/单价/金额/备注）；合计；收货人签收/发货人；条款区；页脚页码 |
| 出库单（241×140 二等分针式） | 按物理纸宽 241×140 mm 渲染；纯黑、无灰底、表格线加粗、字号 ≥ 12pt、无章/无二维码；`print_offset_x` 预置避免右侧列被裁；适合针式打印机 |
| 报价单（A4） | 公司抬头；报价单号/日期；客户信息；明细表；合计（大写+小写）；报价有效期（自定义字段）；报价说明条款；报价人/签章位；页脚页码 |

- 内置模板首次启动种子写入，用户可复制、修改生成新版本，不覆盖用户改动过的内置模板（参考 StockForge `RefreshBuiltinTemplate` 只在 `current_version=1` 时刷新）。
- 模板版本化：每次保存生成 `doc_template_version` 快照（version_no、model_json、change_note、created_by）；支持查看历史版本与回滚（回滚=复制旧版本为新版本）。

### 5.7 示例：销售合同模板（简化）

```json
{
  "schema_version": 1,
  "page": {
    "size": "A4",
    "orientation": "portrait",
    "margin": { "top": 18, "right": 15, "bottom": 18, "left": 15 },
    "footer_height": 10
  },
  "theme": {
    "font_family": "Noto Sans CJK SC",
    "font_size": 10.5,
    "line_height": 1.5,
    "color": "#1f2328",
    "accent_color": "#1a5fb4"
  },
  "blocks": [
    {
      "type": "header",
      "blocks": [
        {
          "type": "row",
          "columns": [
            {
              "width": "16%",
              "blocks": [
                { "type": "image", "source": "company.logo", "width": 18, "height": 18, "fit": "contain" }
              ]
            },
            {
              "width": "84%",
              "blocks": [
                { "type": "text", "content": "{{company.name}}", "style": { "font_size": 15, "bold": true } },
                { "type": "text", "content": "地址：{{company.address}}　电话：{{company.phone}}" },
                { "type": "text", "content": "税号：{{company.tax_no}}　开户行：{{company.bank_name}} {{company.bank_account}}" }
              ]
            }
          ]
        },
        { "type": "divider", "thickness": 1, "color": "#1f2328" }
      ]
    },
    {
      "type": "body",
      "blocks": [
        { "type": "text", "content": "{{document.title}}", "style": { "font_size": 18, "bold": true, "align": "center" } },
        { "type": "text", "content": "合同编号：{{document.doc_no}}　　签订日期：{{document.doc_date | date}}" },
        { "type": "spacer", "height": 6 },
        { "type": "text", "content": "甲方（买方）：{{partner.name}}" },
        { "type": "text", "content": "联系人：{{partner.contact}}　电话：{{partner.phone}}" },
        { "type": "text", "content": "地址：{{partner.address}}" },
        { "type": "spacer", "height": 6 },
        { "type": "text", "content": "乙方（卖方）：{{company.name}}" },
        { "type": "spacer", "height": 6 },
        {
          "type": "table",
          "source": "document.lines",
          "header_repeat": true,
          "columns": [
            { "field": "line_no", "title": "序号", "width": "6%", "align": "center" },
            { "field": "product_name", "title": "商品名称", "width": "24%" },
            { "field": "spec", "title": "规格", "width": "14%" },
            { "field": "quantity", "title": "数量", "width": "9%", "align": "right" },
            { "field": "unit_name", "title": "单位", "width": "7%", "align": "center" },
            { "field": "unit_price", "title": "单价", "width": "11%", "align": "right", "format": "money" },
            { "field": "amount", "title": "金额", "width": "13%", "align": "right", "format": "money" },
            { "field": "remark", "title": "备注", "width": "16%" }
          ]
        },
        {
          "type": "row",
          "columns": [
            {
              "width": "70%",
              "blocks": [
                { "type": "text", "content": "合计金额（大写）：{{document.total_amount | amount_cn}}" }
              ]
            },
            {
              "width": "30%",
              "blocks": [
                { "type": "text", "content": "￥{{document.total_amount | money}}", "style": { "bold": true, "align": "right" } }
              ]
            }
          ]
        },
        { "type": "spacer", "height": 8 },
        { "type": "clauses", "title": "合同条款", "numbered": true, "font_size": 9.5 },
        { "type": "spacer", "height": 16 },
        {
          "type": "signature",
          "height": 80,
          "left": { "label": "甲方（盖章）：" },
          "right": { "label": "乙方（盖章）：{{company.name}}" }
        }
      ]
    },
    {
      "type": "footer",
      "blocks": [
        { "type": "text", "content": "第 {{page.current}} / {{page.total}} 页", "style": { "align": "center", "font_size": 8 } }
      ]
    }
  ],
  "seal": { "enabled": true, "page": "LAST", "x": 145, "y": 228, "width": 42, "opacity": 0.9 },
  "layers": []
}
```

---

## 6. 渲染、打印与 PDF 管线

### 6.1 管线

```text
请求（document_id + template_id? 或自动匹配）
  ↓
1. 加载单据（含明细、条款快照、客户快照、自定义字段）
2. 解析模板（模板 id + 版本）
3. 构建渲染上下文（company / partner / document / lines / clauses / page / user / system）
4. TemplateModel → HTML + CSS（Go html/template，自动转义）
   · 变量过滤器、金额大写、条码/二维码 → 内联 SVG
   · 条款快照 → clauses 区块
   · 图层/印章 → 绝对定位叠加
5. headless Chromium PrintToPDF
6. 计算指纹与缓存（template_id + template_version + context_hash + assets_hash + print_options）
7. 写打印日志（成功/失败）
8. 返回 PDF 字节 / 文件 id、文件名、页数、sha256
```

- **预览与打印同源**：预览就是服务端生成的最终 PDF（客户端用 PDF.js 展示），避免「屏幕一套、打印一套」。
- 草稿打印使用当前内容与所选模板；已确认单据首次确认后自动归档一份 PDF（见 6.4），之后下载优先返回归档文件。

### 6.2 HTML/CSS 约定

```css
@page {
  size: A4 portrait;
  margin: 18mm 15mm;
}

body {
  font-family: "Noto Sans CJK SC", "Source Han Sans SC", sans-serif;
  font-size: 10.5pt;
  line-height: 1.5;
  color: #1f2328;
}

table { width: 100%; border-collapse: collapse; }
thead { display: table-header-group; }   /* 多页重复表头 */
tr, .avoid-break { break-inside: avoid; }
.page-break { break-after: page; }
```

- 页码/页眉/页脚：优先使用 Chromium `PrintToPDF` 的 `displayHeaderFooter` + 模板；正文中的 `page_number` 区块映射到页脚模板占位。
- 打印 CSS 由 TemplateModel 的 `page` / `theme` 生成；不直接暴露用户自定义 CSS（高级模式仅管理员，且仅允许白名单属性）。
- HTML 生成时所有文本、条款、客户输入自动转义；图片仅允许本地文件/data URI，并限制在 `data/` 目录内。
- 渲染浏览器禁用 JS 与网络：`--blink-settings=scriptEnabled=false`、`--disable-background-networking`；只加载本地模板、字体与图片。

### 6.3 Chromium 运行方式

| 环境 | 方式 |
|---|---|
| 开发（Windows/macOS/Linux） | 自动发现本机 Chrome/Edge，或 `DOCFORGE_PDF_BROWSER` 指定路径 |
| Docker 部署 | 独立 sidecar `chromedp/headless-shell`，服务端通过 `print.browser_url` 连接 |
| Windows 单机/局域网服务器 | 调用本机 Edge/Chrome；缺失时启动时报错并提示安装 |
| 字体 | 随安装包分发 Noto Sans CJK SC，通过 `@font-face` 或系统字体加载 |

- 浏览器上下文池 2–4 个，信号量限制并发，单份渲染超时 15s；失败返回 `PRINT_RENDERER_UNAVAILABLE` 或 `PRINT_RENDER_FAILED`，不生成半成品。
- 渲染进程以非 root 运行；仅隔离容器内允许 `--no-sandbox`。

### 6.4 缓存、命名、归档与日志

- **缓存键**：`sha256(template_id + template_version + context_hash + assets_hash + print_options)`；`assets_hash` 包含 logo/印章/签名内容与所选条款快照。单据修改、模板版本变更、Logo 更换、条款改动都会使缓存失效。
- **缓存路径**：`data/pdf-cache/{template_id}/{version}/{hash}.pdf`；启动与每日按 LRU/容量上限清理。
- **文件名**：`{单据类型}_{单号}_{客户简称}_{yyyyMMdd}.pdf`，例：`销售合同_HT202701-0001_某某科技_20270101.pdf`。
- **归档**：单据确认成功时（或用户手动点击「归档」）渲染并保存 `data/archive/{doc_no}/{template_version}-{sha256}.pdf` 与 sha256；已归档 PDF 不可覆盖。确认后修改公司信息不会改变已归档文件。
- **打印日志**（`doc_print_log`）：记录用户、单据、模板与版本、份数、页数、结果、错误信息、sha256、时间；用于追查打印问题与重新下载。
- **批量**：同类型多单据可多选后逐份渲染，`pdfcpu` 合并为一个 PDF 下载（可选，放二期）；100 份目标 < 30s。

### 6.5 纸张与针式打印

- 纸张：A4 / A5 / A3 / Letter；针式预置 241×279、241×140、241×93；381 型同三种分切。
- 模板 `page.printer_type`：`STANDARD`（激光/喷墨，保留配色与灰底）或 `DOT_MATRIX`（纯黑、无灰底、表格线加粗、正文 ≥ 12pt、自动隐藏水印）。
- 打印校正：`print_scale`（0.5–2，默认 1）、`print_offset_x` / `print_offset_y`（毫米，可正负）；作用范围同 StockForge `docs/05` §6.3（内容、表格、图层、电子签章）。
- 模板 `page.paper_name` 可保存 Windows 打印机纸张规格名（如 `241*140`）；客户端打印时作为默认纸张参考。
- 针式打印务必使用打印机厂商原生驱动，并在「打印服务器属性 → 纸张规格」中创建对应 140/93 mm 规格；详细驱动注意事项沿用 StockForge `docs/05` §6.3「针式打印机驱动要求」。
- 首期客户端打印流程：服务端返回 PDF → 客户端写临时文件 → PDF.js 预览 → 调用系统默认查看器/打印对话框或另存 PDF。服务端静默打印队列（枚举打印机、模板默认打印机、任务状态）列为可选增强（见第 13 节）。

### 6.6 金额大写与条码/二维码

- 人民币大写规则沿用 StockForge：零、壹、贰、叁、肆、伍、陆、柒、捌、玖；拾、佰、仟、万、亿；元、角、分、整；连续零合并；万/亿节点处理；负数加「负」。
- 单测覆盖边界：0、0.01、10、100.5、10001、100000001、负数。
- 二维码内容示例：`{{document.doc_no}}` + 可选校验链接/哈希；条码支持 Code128 / Code39 / EAN13。
- 条码/二维码生成 SVG 内联到 HTML；图层中的条码/二维码同样支持变量。

### 6.7 安全约束

- 模板不允许网络请求、脚本、任意文件读取；图片源仅限公司资产与白名单目录。
- 条款与用户输入一律转义；高级 JSON 模式保存前做结构校验（schema_version、page、theme、blocks、区块/字段白名单、数值范围）。
- 模板发布需管理员权限；所有模板变更记录版本与操作人。
- 上传的 Logo/印章/签名校验 MIME、大小与图片解码；文件路径使用 ID 存储，不使用原始文件名定位。

---

## 7. 可视化模板编辑器

> 交互与布局沿用 StockForge `docs/17`，按 DocForge 的资产与变量简化（无移动端、无权限变量过滤、无单据类型绑定面板的伙伴类型维度）。

### 7.1 界面布局

全屏三栏工作台：

- **左侧**：模板信息（代码、名称、单据类型、状态、默认模板、变更说明）、区块库、图层（精确坐标表格）。
- **中间**：纸张画布，按纸张尺寸与 96 DPI 绘制；显示边距 / 页眉页脚参考线；支持 50%、100%、150% 与适应宽度缩放。画布高度随内容增长，超出第一页的元素继续显示、可拖拽；第一页边界以虚线参考，不裁剪编辑区。
- **右侧**：所选区块/图层属性面板；未选择时显示页面与主题设置。
- **顶部**：模板名称/状态、可视化 ↔ 高级 JSON 切换、撤销/重做、缩放、已保存版本预览、保存、关闭。
- **底部**：选中路径、区块/图层数量、未保存状态、快捷键提示。

### 7.2 编辑能力

- 从区块库拖入或点击添加：文本、图片、分栏行、分栏、明细表、条款、分割线、间距、签章、页码、水印、分页、条形码、二维码，以及页眉/正文/页脚容器。
- 区块拖拽排序与跨容器移动（根、页眉、正文、页脚、行各列、嵌套列）；显示插入线；拒绝拖入自身子树、非法容器与超深度/数量上限。
- 每个区块提供上移/下移/删除按钮，`Alt+↑/↓` 可移动；拖拽不是唯一操作路径。
- 图层可在画布上直接拖动、四角缩放、旋转、调整透明度，坐标按毫米计算并与缩放解耦；可直接在图层表格中精确输入。
- 明细表：数据源固定 `document.lines`；表头重复、行高、列增删/排序/字段/标题/宽度/对齐/格式。
- 条款区块：标题、是否编号、编号样式、字号、行高；设计器画布显示示例条款，实际预览/打印读取单据条款快照。
- 文本中插入变量：变量选择器按 `company` / `partner` / `document` / `document.lines` / `custom` / `page` / `user` / `system` 分组；变量在画布中以 chip 展示，不执行表达式。
- 图片：公司 Logo、公司印章、公司签名、公司资产图片或 Data URI，宽高与填充方式。
- 页面/主题：纸张（含 241/381 针式纸整张、二等分、三等分）、方向、打印机类型（普通/针式）、四边距、页眉页脚预留高度、字体、字号、行高、颜色、强调色。

### 7.3 高级 JSON 模式

- 与可视化模式互相切换；JSON 语法错误或结构不合法时明确提示，且不可保存。
- 保存前做完整服务端校验（区块/字段白名单、数值范围、变量注册表、图片源白名单）；错误按中文提示定位到区块/字段。
- 支持从现有模板复制一份起草（复制模型、重置单号/名称/编码）。

### 7.4 历史、快捷键与关闭保护

- 撤销/重做覆盖模型与图层，最多 60 步；文本/滑杆 600ms 合并，拖拽图层结束时记一步。
- `Ctrl/⌘+Z` 撤销，`Ctrl/⌘+Shift+Z` / `Ctrl+Y` 重做，`Ctrl/⌘+S` 保存，`Delete/Backspace` 删除选中，`Alt+↑/↓` 移动区块，`Esc` 取消拖动/清除选择/请求关闭。
- 有未保存修改时关闭弹出确认；输入框内不触发编辑器快捷键。
- 保存生成新版本并记录变更说明；发布（`ACTIVE`）后旧模板版本保留，可回滚（复制旧版本为新版本）。

### 7.5 预览与样例数据

- 每个单据类型提供一份样例上下文（公司、客户、明细、条款、自定义字段），设计器无需真实单据即可预览。
- 打开已保存模板可「用已保存版本预览 PDF」；编辑中的画布是近似预览（不执行变量与分页），最终效果以服务端渲染 PDF 为准。
- 可选择一张真实单据渲染预览（需有查看单据权限）。

---

## 8. 数据模型

> 单公司部署，不设 `tenant_id`；所有金额/数量使用 `DECIMAL`；枚举字段用 `VARCHAR` + 应用层校验（避免 ENUM 迁移成本）。主键 `BIGINT`，API 序列化为字符串。

### 8.1 表清单

| 表 | 用途 |
|---|---|
| `sys_user` | 用户与角色 |
| `sys_file` | 上传文件（Logo/印章/签名/归档 PDF） |
| `sys_company` | 公司信息（单行） |
| `sys_audit_log` | 审计日志 |
| `md_customer` | 客户 |
| `md_product` | 商品 |
| `md_customer_product_memory` | **客户 + 商品 价格备注记忆** |
| `doc_type` | 单据类型、编号规则、自定义字段定义 |
| `doc_number_sequence` | 单号流水 |
| `doc_template` | 打印模板（当前版本模型） |
| `doc_template_version` | 模板版本快照 |
| `doc_template_binding` | 模板绑定（类型默认 / 客户专属） |
| `doc_clause` | 条款库 |
| `doc_clause_binding` | 条款绑定（类型默认 / 客户专属） |
| `biz_document` | 单据表头 + 客户快照 |
| `biz_document_line` | 单据明细 |
| `biz_document_clause` | 单据条款快照 |
| `doc_print_log` | 打印/渲染日志与归档引用 |

### 8.2 核心 DDL

```sql
CREATE TABLE sys_user (
  id            BIGINT       NOT NULL AUTO_INCREMENT,
  username      VARCHAR(64)  NOT NULL,
  display_name  VARCHAR(128) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  role          VARCHAR(16)  NOT NULL DEFAULT 'CLERK', -- ADMIN / CLERK / VIEWER
  enabled       TINYINT(1)   NOT NULL DEFAULT 1,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_user_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sys_company (
  id                TINYINT      NOT NULL DEFAULT 1,
  name              VARCHAR(128) NOT NULL,
  short_name        VARCHAR(64)  NULL,
  address           VARCHAR(255) NULL,
  phone             VARCHAR(64)  NULL,
  email             VARCHAR(128) NULL,
  tax_no            VARCHAR(64)  NULL,
  bank_name         VARCHAR(128) NULL,
  bank_account      VARCHAR(64)  NULL,
  logo_file_id      BIGINT       NULL,
  seal_file_id      BIGINT       NULL,
  signature_file_id BIGINT       NULL,
  updated_at        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE md_customer (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  code         VARCHAR(64)  NOT NULL,
  name         VARCHAR(128) NOT NULL,
  short_name   VARCHAR(64)  NULL,
  contact      VARCHAR(64)  NULL,
  phone        VARCHAR(64)  NULL,
  email        VARCHAR(128) NULL,
  address      VARCHAR(255) NULL,
  tax_no       VARCHAR(64)  NULL,
  bank_name    VARCHAR(128) NULL,
  bank_account VARCHAR(64)  NULL,
  remark       VARCHAR(500) NULL,
  enabled      TINYINT(1)   NOT NULL DEFAULT 1,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at   DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_customer_code (code),
  KEY idx_customer_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE md_product (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  code       VARCHAR(64)  NOT NULL,
  name       VARCHAR(128) NOT NULL,
  spec       VARCHAR(128) NULL,
  unit       VARCHAR(32)  NOT NULL DEFAULT '件',
  barcode    VARCHAR(64)  NULL,
  category   VARCHAR(64)  NULL,
  remark     VARCHAR(500) NULL,
  enabled    TINYINT(1)   NOT NULL DEFAULT 1,
  created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_product_code (code),
  KEY idx_product_name (name),
  KEY idx_product_barcode (barcode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 客户 + 商品 价格备注记忆：每种组合仅一行，保存最近一次值
CREATE TABLE md_customer_product_memory (
  id              BIGINT        NOT NULL AUTO_INCREMENT,
  customer_id     BIGINT        NOT NULL,
  product_id      BIGINT        NOT NULL,
  last_unit_price DECIMAL(18,4) NOT NULL,
  last_remark     VARCHAR(500)  NOT NULL DEFAULT '',
  last_doc_id     BIGINT        NULL,
  last_used_at    DATETIME(3)   NOT NULL,
  updated_by      BIGINT        NULL,
  created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_cpm (customer_id, product_id),
  KEY idx_cpm_product (product_id),
  CONSTRAINT fk_cpm_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id),
  CONSTRAINT fk_cpm_product  FOREIGN KEY (product_id)  REFERENCES md_product(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_type (
  id                BIGINT       NOT NULL AUTO_INCREMENT,
  code              VARCHAR(32)  NOT NULL,
  name              VARCHAR(64)  NOT NULL,
  builtin           TINYINT(1)   NOT NULL DEFAULT 0,
  enabled           TINYINT(1)   NOT NULL DEFAULT 1,
  number_rule_json  JSON         NOT NULL,
  custom_fields_json JSON        NULL,
  sort_no           INT          NOT NULL DEFAULT 0,
  created_at        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at        DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_doc_type_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_number_sequence (
  doc_type_id   BIGINT      NOT NULL,
  period_key    VARCHAR(32) NOT NULL, -- 如 2027 / 2027-01 / ALL
  current_value INT         NOT NULL DEFAULT 0,
  PRIMARY KEY (doc_type_id, period_key),
  CONSTRAINT fk_seq_type FOREIGN KEY (doc_type_id) REFERENCES doc_type(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_template (
  id              BIGINT       NOT NULL AUTO_INCREMENT,
  code            VARCHAR(64)  NOT NULL,
  name            VARCHAR(128) NOT NULL,
  doc_type_id     BIGINT       NOT NULL,
  status          VARCHAR(16)  NOT NULL DEFAULT 'DRAFT', -- DRAFT / ACTIVE / INACTIVE
  current_version INT          NOT NULL DEFAULT 1,
  is_default      TINYINT(1)   NOT NULL DEFAULT 0,
  page_size       VARCHAR(16)  NOT NULL DEFAULT 'A4',
  orientation     VARCHAR(16)  NOT NULL DEFAULT 'PORTRAIT',
  default_printer VARCHAR(128) NULL,
  model_json      JSON         NOT NULL,
  created_by      BIGINT       NULL,
  created_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at      DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_template_code (code),
  KEY idx_template_type (doc_type_id, status),
  CONSTRAINT fk_tpl_type FOREIGN KEY (doc_type_id) REFERENCES doc_type(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_template_version (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  template_id  BIGINT       NOT NULL,
  version_no   INT          NOT NULL,
  model_json   JSON         NOT NULL,
  change_note  VARCHAR(500) NULL,
  created_by   BIGINT       NULL,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_tpl_version (template_id, version_no),
  CONSTRAINT fk_tplv_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_template_binding (
  id          BIGINT     NOT NULL AUTO_INCREMENT,
  template_id BIGINT     NOT NULL,
  doc_type_id BIGINT     NOT NULL,
  customer_id BIGINT     NULL,              -- NULL = 该类型默认模板
  priority    INT        NOT NULL DEFAULT 100,
  is_default  TINYINT(1) NOT NULL DEFAULT 0,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_tpl_binding (doc_type_id, customer_id, priority),
  CONSTRAINT fk_tplb_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE,
  CONSTRAINT fk_tplb_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_tplb_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_clause (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  code       VARCHAR(64)  NOT NULL,
  category   VARCHAR(32)  NULL,
  title      VARCHAR(128) NOT NULL,
  content    TEXT         NOT NULL,
  enabled    TINYINT(1)   NOT NULL DEFAULT 1,
  sort_no    INT          NOT NULL DEFAULT 0,
  created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_clause_code (code),
  KEY idx_clause_cat (category, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_clause_binding (
  id          BIGINT     NOT NULL AUTO_INCREMENT,
  doc_type_id BIGINT     NOT NULL,
  customer_id BIGINT     NULL,              -- NULL = 该类型默认条款组
  clause_id   BIGINT     NOT NULL,
  seq_no      INT        NOT NULL DEFAULT 0,
  enabled     TINYINT(1) NOT NULL DEFAULT 1,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_clause_binding (doc_type_id, customer_id, seq_no),
  CONSTRAINT fk_clb_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_clb_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id),
  CONSTRAINT fk_clb_clause   FOREIGN KEY (clause_id) REFERENCES doc_clause(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE biz_document (
  id                    BIGINT        NOT NULL AUTO_INCREMENT,
  doc_no                VARCHAR(64)   NOT NULL,
  doc_type_id           BIGINT        NOT NULL,
  customer_id           BIGINT        NOT NULL,
  template_id           BIGINT        NULL,
  template_version      INT           NULL,
  status                VARCHAR(16)   NOT NULL DEFAULT 'DRAFT', -- DRAFT / CONFIRMED / VOID
  title                 VARCHAR(128)  NOT NULL,
  doc_date              DATE          NOT NULL,
  customer_name         VARCHAR(128)  NOT NULL,
  customer_contact      VARCHAR(64)   NULL,
  customer_phone        VARCHAR(64)   NULL,
  customer_address      VARCHAR(255)  NULL,
  customer_tax_no       VARCHAR(64)   NULL,
  customer_bank_name    VARCHAR(128)  NULL,
  customer_bank_account VARCHAR(64)   NULL,
  total_qty             DECIMAL(18,4) NOT NULL DEFAULT 0,
  total_amount          DECIMAL(18,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(1000) NULL,
  custom_fields_json    JSON          NULL,
  confirmed_at          DATETIME(3)   NULL,
  confirmed_by          BIGINT        NULL,
  voided_at             DATETIME(3)   NULL,
  voided_by             BIGINT        NULL,
  void_reason           VARCHAR(255)  NULL,
  created_by            BIGINT        NULL,
  created_at            DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at            DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  row_version           INT           NOT NULL DEFAULT 0,
  deleted_at            DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_doc_no (doc_type_id, doc_no),
  KEY idx_doc_customer (customer_id, doc_date),
  KEY idx_doc_status (doc_type_id, status, doc_date),
  CONSTRAINT fk_doc_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_doc_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE biz_document_line (
  id           BIGINT        NOT NULL AUTO_INCREMENT,
  document_id  BIGINT        NOT NULL,
  line_no      INT           NOT NULL,
  product_id   BIGINT        NULL,
  product_code VARCHAR(64)   NULL,
  product_name VARCHAR(128)  NOT NULL,
  spec         VARCHAR(128)  NULL,
  unit_name    VARCHAR(32)   NULL,
  quantity     DECIMAL(18,4) NOT NULL DEFAULT 0,
  unit_price   DECIMAL(18,4) NOT NULL DEFAULT 0,
  amount       DECIMAL(18,2) NOT NULL DEFAULT 0,
  remark       VARCHAR(500)  NULL,
  sort_no      INT           NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_line_doc (document_id, line_no),
  CONSTRAINT fk_line_document FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE biz_document_clause (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  document_id BIGINT       NOT NULL,
  clause_id   BIGINT       NULL,
  seq_no      INT          NOT NULL,
  title       VARCHAR(128) NULL,
  content     TEXT         NOT NULL,
  PRIMARY KEY (id),
  KEY idx_doc_clause (document_id, seq_no),
  CONSTRAINT fk_dclause_document FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE doc_print_log (
  id               BIGINT       NOT NULL AUTO_INCREMENT,
  document_id      BIGINT       NOT NULL,
  template_id      BIGINT       NULL,
  template_version INT          NULL,
  user_id          BIGINT       NULL,
  copies           INT          NOT NULL DEFAULT 1,
  page_count       INT          NULL,
  result           VARCHAR(16)  NOT NULL, -- SUCCESS / FAILED
  error_message    VARCHAR(500) NULL,
  file_id          BIGINT       NULL,
  pdf_sha256       CHAR(64)     NULL,
  created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_print_doc (document_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sys_file (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  kind         VARCHAR(16)  NOT NULL, -- LOGO / SEAL / SIGNATURE / ASSET / PDF_ARCHIVE
  file_name    VARCHAR(255) NOT NULL,
  mime         VARCHAR(128) NOT NULL,
  size_bytes   BIGINT       NOT NULL,
  sha256       CHAR(64)     NOT NULL,
  storage_path VARCHAR(500) NOT NULL,
  created_by   BIGINT       NULL,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_file_kind (kind)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

> `sys_audit_log`（id、user_id、action、resource、resource_id、detail_json、ip、created_at）用于记录客户/商品/条款/模板/单据/用户等写操作与确认、作废、打印、备份事件。

---

## 9. API 设计

统一前缀 `/api/v1`；JSON 请求/响应；错误信封沿用 StockForge：`{ code, message, field_errors?, trace_id }`。

```text
认证
POST   /auth/login                          → { access_token, refresh_token, user }
POST   /auth/refresh
POST   /auth/logout
GET    /me                                  → 当前用户 + 角色 + 权限集

客户 / 商品
GET    /customers?q=&enabled=&page=&page_size=
POST   /customers
GET    /customers/{id}
PUT    /customers/{id}
DELETE /customers/{id}                      （有单据引用时拒绝，提示停用）
GET    /products?q=&category=&enabled=&page=&page_size=
POST   /products
GET    /products/{id}
PUT    /products/{id}
DELETE /products/{id}

价格备注记忆
GET    /price-memory?customer_id=&product_id=&q=&page=&page_size=
GET    /price-memory/resolve?customer_id=&product_id=
         → { found: true, price, remark, last_used_at, last_doc_id } | { found: false }
POST   /price-memory/resolve-batch
         body: { customer_id, product_ids: [] }
         → { items: [ { product_id, found, price, remark, last_used_at } ] }
PUT    /price-memory/{id}                   { price, remark }
DELETE /price-memory/{id}
DELETE /price-memory?customer_id=&clear=all （按客户清空，可选）

单据类型 / 单号
GET    /doc-types?enabled=
POST   /doc-types
PUT    /doc-types/{id}
GET    /doc-types/{id}/next-number-preview  （可选：预览下一个单号）
GET    /doc-types/{id}/customers/{customer_id}/defaults
         → { template_id, clauses: [...], customer_snapshot }

条款库 / 条款绑定
GET    /clauses?q=&category=&enabled=&page=&page_size=
POST   /clauses
PUT    /clauses/{id}
DELETE /clauses/{id}
GET    /clause-bindings?doc_type_id=&customer_id=       （customer_id 省略=默认条款组）
PUT    /clause-bindings
         body: { doc_type_id, customer_id?, clause_ids: [] }   （整体替换并重排）
POST   /clause-bindings/copy-default
         body: { doc_type_id, customer_id }                （复制默认到客户专属）

模板 / 绑定
GET    /templates?doc_type_id=&status=
POST   /templates                           { code, name, doc_type_id, model, change_note }
GET    /templates/{id}
PUT    /templates/{id}                      { name, status?, is_default?, model?, change_note }
POST   /templates/{id}/versions
POST   /templates/{id}/activate
POST   /templates/{id}/preview              { sample?: "SAMPLE"|"DOCUMENT", document_id? } → PDF
GET    /templates/{id}/versions
POST   /templates/{id}/versions/{no}/restore
GET    /templates/variables?doc_type_id=
GET    /template-bindings?doc_type_id=
PUT    /template-bindings
         body: { doc_type_id, customer_id?, template_id }   （customer_id 省略=类型默认）

单据
GET    /documents?doc_type_id=&customer_id=&status=&date_from=&date_to=&q=&page=&page_size=
POST   /documents                           { doc_type_id, customer_id, title?, doc_date?, custom_fields?, ... }
         → 新建草稿，自动分配单号、快照客户、套用默认条款/模板
GET    /documents/{id}                      → 表头 + 明细 + 条款快照 + 可编辑性
PUT    /documents/{id}                      { header, lines, clauses, row_version } （仅草稿）
DELETE /documents/{id}                      （仅草稿软删）
POST   /documents/{id}/confirm              （校验并锁定，写审计，触发归档渲染）
POST   /documents/{id}/void                 { reason }
POST   /documents/{id}/duplicate            → 新草稿（新单号）
POST   /documents/{id}/render               { template_id?, copies? } → { file_id, file_name, page_count, sha256 }
GET    /documents/{id}/pdf?template_id=     （返回 application/pdf；优先归档）
POST   /documents/batch-render              { ids: [], merge: true } （可选）
GET    /print-logs?document_id=&page=

公司 / 文件 / 系统
GET    /company
PUT    /company
POST   /files                               multipart（kind=LOGO|SEAL|SIGNATURE|ASSET）
GET    /files/{id}
GET    /users | POST /users | PUT /users/{id} | POST /users/{id}/reset-password
GET    /backups | POST /backups | GET /backups/{id}/download
GET    /audit-logs?resource=&from=&to=&page=
```

**说明**：

- `POST /documents` 创建草稿时，服务端完成：单号分配 → 客户快照 → 按客户 + 类型解析默认模板与默认条款 → 写入快照。
- `PUT /documents/{id}` 保存草稿时，服务端在事务内：校验 → 重算行金额/合计/大写 → 保存明细与条款快照 → **按 4.7.4 更新价格备注记忆**。
- `POST /documents/{id}/confirm` 时同样按 4.7.4 更新记忆（防止草稿保存后、确认前记忆被其他单据改写后又被本单覆盖，仍以最近保存/确认为准）。
- 所有列表排除 `deleted_at IS NOT NULL`；单据搜索 `q` 匹配单号、标题、客户名称。

---

## 10. 关键流程

### 10.1 新建单据（价格备注联动）

```text
用户点击「新建单据」选择单据类型 T
  ↓
选择客户 C
  · 服务端返回 C 的快照字段、默认模板、默认条款
  · 前端回填客户信息、模板、条款、自定义字段默认值
  ↓
逐行选择商品 P
  · 行带入 P 的编码/名称/规格/单位，数量默认 1
  · 若 C 已选：调用 GET /price-memory/resolve?customer_id=C&product_id=P
     命中 → 回填 unit_price、remark，标记 AUTO
     未命中 → 留空，标记 EMPTY
  · 用户手工改价/改备注 → 标记 MANUAL
  ↓
输入/调整数量 → 行金额、合计、人民币大写实时重算
  ↓
保存草稿 或 确认
  · 服务端事务：
      1) 校验（确认时严格；草稿宽松）
      2) 重算金额/合计
      3) 写入/更新 biz_document、biz_document_line、biz_document_clause
      4) 对每个 product_id 非空且 unit_price 非空的行：
           INSERT INTO md_customer_product_memory (customer_id, product_id, last_unit_price, last_remark, last_doc_id, last_used_at, updated_by, ...)
           VALUES (...)
           ON DUPLICATE KEY UPDATE
             last_unit_price = VALUES(last_unit_price),
             last_remark = VALUES(last_remark),
             last_doc_id = VALUES(last_doc_id),
             last_used_at = VALUES(last_used_at),
             updated_by = VALUES(updated_by),
             updated_at = CURRENT_TIMESTAMP(3)
      5) 写审计日志
      6) 确认时触发归档渲染（异步或同步，失败可重试）
  ↓
预览 / 打印 / 导出 PDF
```

### 10.2 切换客户时的联动

```text
表头客户 C1 → C2
  · 客户快照字段更新为 C2
  · 若未手工改过条款：按 (C2, T) 重新解析条款并替换快照
  · 若用户显式选择过模板：保留；否则按 (C2, T) 重新匹配模板
  · 对每个带商品的行：
      批量查询 md_customer_product_memory(C2, product_id)
      命中 → 覆盖 unit_price/remark，来源 AUTO
      未命中 → 清空来源为 AUTO 的字段；MANUAL 字段保留
  · 未保存前的所有改动仅在草稿内；保存时按新客户重写记忆
```

### 10.3 条款配置流程

```text
管理员维护条款库（新增/编辑/分类/启停）
  ↓
单据类型配置页：为类型 T 选择默认条款组（doc_clause_binding, customer_id=NULL）
  ↓
客户详情页「默认条款」：为类型 T 配置客户 C 的专属条款
  （可从默认组一键复制后调整；专属组整体覆盖默认组）
  ↓
开单时（客户 C + 类型 T）：专属组优先，其次默认组，否则空
  ↓
单据内临时调整只改快照；点「保存为默认条款」才回写绑定
```

### 10.4 模板设计发布流程

```text
管理员新建或复制模板 → 选择单据类型
  ↓
可视化编辑器 / JSON 高级模式排版
  ↓
预览（样例数据或真实单据）→ 保存（生成新版本，DRAFT/ACTIVE）
  ↓
发布 ACTIVE → 在模板绑定中设为类型默认或客户专属
  ↓
开单自动匹配模板 → 渲染 PDF → 客户端预览打印 / 另存
```

---

## 11. 非功能需求与验收

### 11.1 非功能需求

| 项 | 要求 |
|---|---|
| 规模 | 单公司，3–20 个并发用户；客户/商品各 1 万条以内；单据 10 万条以内 |
| 性能 | 列表分页查询 p95 < 300ms；单据保存 p95 < 500ms；单页 PDF 渲染 < 2s（预热后），超时 15s |
| 可用性 | 局域网服务；数据库与文件定时备份；渲染失败可重试不产生半成品 |
| 数据一致性 | 金额/数量全程 DECIMAL；单据保存与记忆 upsert 同事务；单号事务内分配；草稿乐观锁 |
| 可追溯 | 模板版本化、条款快照、客户快照、确认/作废/打印审计日志 |
| 安全 | Argon2id、JWT、服务端 RBAC、参数化 SQL、HTML 自动转义、上传校验、渲染沙箱禁用网络/JS |
| 兼容 | Windows 10/11 桌面客户端为主；服务端可 Windows/Linux/Docker 部署 |
| 可维护 | 模块化单体；sqlc + goose；结构化 JSON 日志 + trace_id |
| 中文优先 | 界面与错误提示中文；文案集中便于后续英文 |

### 11.2 验收清单

| # | 场景 | 预期 |
|---|---|---|
| 1 | 新建客户 C、商品 P；新建销售合同，手填单价 100 与备注「含运费」并保存 | 保存成功；记忆表生成 (C, P) 一行：100 / 含运费 |
| 2 | 再新建同客户合同，选 P | 自动带出单价 100、备注「含运费」，标记 AUTO |
| 3 | 第 2 张单据改为 95 / 「不含票」并保存；再新建出库单选 P | 自动带出 95 / 不含票（记忆按客户+商品、跨单据类型） |
| 4 | 选择从未录过价的客户 C2 + P | 单价/备注留空，不自动填任何默认价 |
| 5 | 单据已有手工单价，切换到 C2（无记忆） | AUTO 字段清空，MANUAL 字段保留 |
| 6 | 在价格备注记忆页删除 (C, P) 后新建单据选 P | 不再自动带出 |
| 7 | 为客户 C 的销售合同配置专属条款，为出库单配置默认条款 | 建单自动带出对应条款；修改条款库内容后已确认单据打印内容不变 |
| 8 | 单据内临时增删条款但不点「保存为默认条款」 | 仅当前单据快照变化；新单据仍使用原绑定 |
| 9 | 自定义单据类型「送货单」，配置编号规则 `SHyyyyMM-000` 与一个自定义字段 | 新建单据编号正确、自定义字段可在模板中通过 `document.custom.*` 输出 |
| 10 | 模板设计器拖入文本/表格/条款/签章并发布，绑定为类型默认；再为 C 绑定专属模板 | C 开单默认使用专属模板，其他客户使用默认模板；PDF 中变量、条款、印章位置正确 |
| 11 | 出库单选 241×140 针式模板生成 PDF | 页面尺寸为 241×140 mm，无灰底、无印章、右侧列完整 |
| 12 | 金额与大写 | 行金额 = 四舍五入(数量×单价, 2)；合计与人民币大写正确（含 0、0.01、超大金额边界） |
| 13 | 权限 | VIEWER 不能新建/编辑单据；CLERK 不能维护单据类型/模板/用户；接口越权返回 403 |
| 14 | 单据确认后修改 | 内容锁定不可编辑；可作废（填写原因）、复制为新草稿、下载归档 PDF |
| 15 | 备份还原 | 备份 ZIP 含数据库与上传文件；还原后客户、商品、记忆、单据、模板均完整 |

---

## 12. 开发阶段建议

| 阶段 | 内容 | 产出 / 验收 |
|---|---|---|
| Phase 0 基础骨架 | 服务端骨架（chi/huma/sqlc/goose）；登录与三角色；公司信息与文件上传；`md_customer`、`md_product` CRUD | 可登录；可维护客户、商品、公司 Logo/印章 |
| Phase 1 单据与记忆核心 | 单据类型（内置 4 类 + 编号规则 + 自定义字段）；单据 CRUD、草稿/确认/作废/复制；明细计算；**价格备注记忆表、解析/批量解析、保存时 upsert、维护页** | 场景 1–6、12、14 通过 |
| Phase 2 条款体系 | 条款库、默认/客户专属绑定、单据条款快照、占位符展开、「保存为默认条款」 | 场景 7、8 通过 |
| Phase 3 模板与 PDF | TemplateModel 校验、HTML→PDF 管线、内置模板、模板 CRUD/版本/绑定、渲染/预览/归档/打印日志 | 场景 10、11、14 通过 |
| Phase 4 可视化编辑器 | 三栏工作台、拖拽区块/图层、属性面板、变量选择器、JSON 模式、撤销/重做、样例预览 | 可完成一份从零设计的合同模板并正确渲染 |
| Phase 5 加固与交付 | 审计日志、备份还原、权限全量校验、批量导出（可选）、服务端打印队列（可选）、安装包与部署文档、测试补齐 | 全量验收清单通过 |

> 建议 Phase 1 先做通「客户 → 商品 → 价格备注记忆 → 单据保存/打印（先用单一固定模板或最简 HTML）」的闭环，再进入模板系统，避免在版式细节上过早耗时。

---

## 13. 待确认与扩展方向

以下不在首期范围，按需排期：

| 项 | 说明 |
|---|---|
| 商品多规格 / 多单位 / 多 SKU | 价格记忆扩展到 `(customer, sku)`；单位换算 |
| 商品参考价 / 客户价目表 | 在商品上维护建议售价作为无记忆时的回退；或按客户维护阶梯价、有效期（可参考 StockForge `PartnerPrice`） |
| 记忆历史 | 保留价格变更历史，支持查看某客户某商品的价格变化 |
| 单据关联 | 报价单 → 销售合同 / 销售订单 → 出库单引用与剩余数量提示 |
| 单据审批 | 多级审核、驳回 |
| 服务端打印队列 | 枚举服务器打印机、模板默认打印机、静默打印、批量打印（参考 StockForge `docs/14` §3/§4） |
| 批量导入导出 | 客户/商品 Excel 导入导出；单据批量合并 PDF |
| 税率 / 含税价 / 多币种 | 行级税率、价税合计、币种符号 |
| 附件与归档增强 | 单据附件（扫描件/图纸），归档文件目录下载 |
| 移动端 | 复用 API；查看、分享 PDF |
| 多公司 / 多租户 | 增加 `tenant_id` 与公司切换 |
| 多语言 | 模板/界面英文化，中英文对照模板 |
| 电子签章 | 第三方电子签平台对接 |

> 实现前需再次向需求方确认的点：是否需要「商品参考价」作为无记忆时的回退；是否需要单据间引用；服务端直接打印是否为首期必需。
