# AGENTS.md — 哈喽画布（`halo-canvas`）工程宪法与可扩展性/可维护性指南

> 面向所有人类开发者与 AI 编程助手。**修改任何代码前必读本文及受影响目录的 `AGENTS.md`**。  
> `AGENTS.md` 是**工程宪法与不可逾越的质量红线**，[docs/architecture.md](./docs/architecture.md) 与 [docs/ui-design.md](./docs/ui-design.md) 是**架构、商业计费与 UI 设计基线**，两者同时生效。

---

## 1. 产品定位与核心架构边界

`HaloCanvas`（哈喽画布）是一款**胖桌面客户端 + 模块化单体商业云端后端 + `shadcn-admin`（Base UI）运营管理后台 + `halo` 官方 CLI + Astro 官方网站**的 AI 多媒体无限画布商业套件：

1. **桌面默认全屏沉浸**：Electron 客户端启动**默认全屏（`fullscreen: true`）**，配 38px 无边框自定义标题栏（含 `[⛶ F11]` 全屏/窗口切换与 `[—][□][✕]` 控制）；非画布页提供 `60px/200px` 可收纳左侧栏，进入 `/canvas/:id` 自动隐藏全局侧栏释放 100% 画布视野。
2. **单端口本地网关（零多进程膨胀）**：客户端主进程仅监听 `127.0.0.1:19527`（空闲回退并写入 `~/.halocanvas/runtime.json`），统一暴露 Streamable HTTP `/mcp` 与 `/api/v1/*`，禁止拆散多个本地子服务端口。
3. **全栈标准 RFC 9562 UUIDv7 标识**：全栈实体主键、预冻结单号（`hold_id`）、结算事件号与幂等请求标识统一采用**无前缀的标准 36 字符 RFC 9562 UUIDv7**（后端由 `internal/shared/uuidv7` 统一生成与校验）。
4. **融合计费铁律（会员套餐 & 在线收银台 + 成本/倍率定价 & 两阶段可重试账本）**：
   - **会员权益与有限赠送期数封顶**：支持 `hour`（26h 试用）、`day`（30/90/365d）与 **`lifetime`（`expires_at = NULL`，终身解锁 BYOK/MCP/CLI/去品牌水印/会员模型与算力折扣）**；所有套餐额度赠送期数强制有限（`grant_cycles_limit NOT NULL`、`CHECK (granted_cycles <= max_grant_cycles)`），季/年卡每 30 天滚动发放，跨档升级按分段公平公式折算差价；接入真实在线支付（ZPay / 支付宝 RSA2 / 微信支付 V3）回调幂等入账。
   - **单钱包十进制人民币账本（`balance / frozen -> available`）**：统一使用 `NUMERIC(20, 6)` + `shopspring/decimal`（前端 `decimal.js`），满足不变量 `balance >= frozen >= 0`，`available = balance - frozen` 实时派生，到账余额永不过期；`wallet_ledger` 与 `hold_events` 仅追加、按钱包内序号 `seq` 严格前后额衔接（`balance_before + amount = balance_after`），支持一致性对账复算。
   - **三阶段网关计费与成本/倍率定价**：模型目录分离采购成本（`Cost`）与销售价（`Sale`），支持**全局倍率 -> 六模态分类倍率继承 -> 单模型独立锁价**及外部公开/New API 报价同步预览；支持文本输入、输出与**缓存命中 Token（`CachedTokens`）**独立计价；每次上游调用严格执行 **`PreCharge`（锁定价格快照与会员折扣、钳制最大可承受输出 Token、预冻结资金） -> `BeginDispatch`（领取唯一发送权） -> `Settle`（先入队 `settlement_queue` 持久化上游真实用量凭据，再原子解冻实扣，`worker` 可重试，缺失用量保留待核实绝不估算乱扣）**。

---

## 2. 锁定技术栈基线

全仓严禁引入 `better-sqlite3`、`@xyflow/react`；`web/` 严禁引入 `antd`、`@ant-design/*`、`@radix-ui/*` 或 `react-router*`。

| 端 | 目录 | 锁定技术栈与架构基线 |
| :--- | :--- | :--- |
| **云端商业后端** | `backend/` | **Go `1.26.0`**（模块名 `halo-canvas`，内部导入 `halo-canvas/internal/...`）、Gin `v1.12.0`、GORM `v1.31.2`、Goose `v3.30.2`（`embed.FS`，**严禁 `AutoMigrate`**）、Casbin `v3`（`casbin_rule`）、PostgreSQL 16+、`shopspring/decimal v1.6.0` |
| **桌面客户端** | `desktop/` | **Electron `45.6.1`**（`fullscreen: true`）、`electron-vite 6.0.0`、四段目录 `src/{main,preload,renderer,shared}` + `vendor/infinite-canvas/`、React `19.3.1`、Vite `8.4.1`、Zustand `5.1.0`、`decimal.js`、`@modelcontextprotocol/sdk 1.32.2`、内置 **`node:sqlite`（WAL）** |
| **运营管理后台** | `web/` | **React `19.3.1`**、Vite `8.4.1`、TypeScript `7.0.2`、**Tailwind CSS `v4`**、**`shadcn-admin` + Base UI（`@base-ui/react 1.10.0`）**、**TanStack Router + TanStack Query + TanStack Table**、React Hook Form + Zod、Lucide Icons、ECharts `6.1.0`、Zustand `5.1.0`、`decimal.js`、`i18next` |
| **官方网站** | `website/` | **Astro `6`**、Tailwind CSS `v4`、黑曜石暗色工作站主题（挂载于 `/`） |
| **官方 CLI & Skill** | `cli/` | **Go `1.26.0` 纯标准库零依赖原生二进制 CLI（`halo` / `halo.exe`）** + Agent Skill（`cli/skill/SKILL.md`） |
| **共享契约** | `contracts/` | OpenAPI 3.1 + JSON Schemas + **Golden Fixtures（黄金测试样本）** |

---

## 3. 按域分层与域内 MVC 红线（自动化 AST 门禁守护）

### 3.1 Go 后端域间契约协作与域内 MVC 分层（详见 [`backend/AGENTS.md`](./backend/AGENTS.md)）
- **顶层职责划分**：
  - `cmd/server`：进程入口与退出信号；
  - `internal/bootstrap`：显式构造与装配所有领域 `model -> service -> controller -> router` 并管理 `worker` 生命周期（禁止 `init()` 隐式注册，构造函数禁止启动后台协程）；
  - `internal/config`：环境配置加载与校验；
  - `internal/infrastructure`：外部设施连接（`database`、`redisstore`、`sms`、`storage`、`payment`、`mailer`）；
  - `internal/shared`：无业务依赖的公共能力（`uuidv7`、`async`、`bind`、`crypto`、`errs`、`filelink`、`i18n`、`opregistry`、`ratelimit`、`response`）；
  - `internal/middleware`：统一会话认证与单点权限网关（`Access.AuthSession()`、`Access.Require(...)`、`middleware.Actor(c)`）；
  - `internal/router`：挂载各域 `controller/routes.go` 与双站点静态资源（`/` 官网 + `/console/` 管理后台），承载 `domain_layout_test.go` 与 `arch_gate_test.go`。
- **业务域与域内 MVC 唯一落点**（`internal/module/{iam,billing,gateway,content,file,sync,system}`）：
  - 每个业务域按职责划分为 **`contract/`、`controller/`（含 `routes.go`）、`dto/`、`service/`、`model/`**（按需含 `client/`、`worker/`、`provider/`）；领域根目录禁止堆放实现文件，无对应职责不建空目录：
  1. **`contract/`**：仅声明跨域所需的稳定接口与值类型，**禁止导入任何实现包、ORM 或 HTTP 上下文**；其他业务域**只能导入本域 `contract`**。
  2. **`controller/` & `dto/`**：仅 `controller` 允许导入 `gin` 与 `middleware`，通过 `middleware.Actor(c)` 提取可信操作人、绑定 `dto` 并调用 `service`；`service` 严禁导入 `gin` 或 `dto`。
  3. **`service/`**：承载业务规则、权限复核（`actor.Require`）、状态机与用例编排；在本包定义所需的数据访问小接口，由本域 `model` 实现并经 `bootstrap` 注入，**`service` 严禁导入 `model`、`gorm` 或 `database/sql`**。
  4. **`model/`**：**本域一切数据库访问（只读查询、计数、分页、ORM、原生 SQL、事务与 `FOR UPDATE` 行锁）的唯一合法位置**；跨表原子写入由 `model` 提供具名原子方法，禁止通过 `WithTx(*gorm.DB)` 将数据库连接泄漏回 `service` 或 `controller`。
  5. **`provider/` / `client/` / `worker/`**：上游大模型官方 SDK 仅限在 `gateway/provider` 内导入；定时任务与结算重试放在 `worker/`，使用 `shared/async` 受控运行。

### 3.2 Web 管理后台架构红线（详见 [`web/AGENTS.md`](./web/AGENTS.md)）
- 挂载于 `/console/`，采用 `shadcn-admin` 侧栏骨架（`AppSidebar` + `AdminHeader` + `PageTabs`）+ `@base-ui/react` 无头组件 + `src/theme/ui.css` 语义主题变量（浅色/深色双模）。
- 路由采用 TanStack Router，服务端数据缓存与分页查询统一由 TanStack Query 管理，充值/退款/调额等写操作禁止自动重试；Zustand 仅维护登录身份、主题语言与多页签状态，不重复复制服务端列表缓存。
- 左侧导航固定五大标准四字业务域（`数据看板`、`商业计费`、`模型管理`、`内容运营`、`系统管理`），声明于 `src/router/adminMenus.ts`，每个叶子菜单绑定 `opregistry` 权限码；所有管理表格统一复用通用 `DataTable`（TanStack Table + URL Query 同步分页 + Shift 连选 + 列显隐 + 密度切换 + CSV 导出）。

---

## 4. 国际化（`i18n`）与提交前必过门禁

1. **全栈 `zh-CN` / `en-US` 100% 对等**：
   - `backend/internal/shared/i18n/locales/`、`desktop/src/shared/locales/`、`web/src/i18n/locales/` 中英文 JSON 键集合完全一致。
2. **必过自动化门禁**：
   - `backend/`：`go vet ./...`、`go test ./...`（含 `domain_layout_test.go`、`arch_gate_test.go`、`i18n_test.go`、`uuid_test.go`、`billing` 与 `gateway` 计费单测）、`go build ./cmd/server`
   - `web/`：`npm run check:i18n`、`npm run lint`、`npm run typecheck`、`npm test`、`npm run build`
   - `desktop/`：`pnpm run check:i18n`、`pnpm run lint`、`pnpm run typecheck`、`pnpm test`、`pnpm run cli:build`、`pnpm run build`
   - `website/`：`npm run check`、`npm run build`
   - `cli/`：`go vet ./...`、`go test ./...`、`go build ./cmd/halo`
