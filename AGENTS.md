# AGENTS.md — 哈喽画布（`halo-canvas`）工程宪法与可扩展性/可维护性指南

> 面向所有人类开发者与 AI 编程助手。**修改任何代码前必读本文**。  
> `AGENTS.md` 是**工程宪法与不可逾越的质量红线**，[docs/architecture.md](./docs/architecture.md) 与 [docs/ui-design.md](./docs/ui-design.md) 是**架构、商业计费与 UI 设计基线**，两者同时生效。

---

## 1. 产品定位与核心架构边界

`HaloCanvas`（哈喽画布）是一款**胖桌面客户端 + 瘦商业云端后端 + Ant Design 运营后台 + `halo` 官方 CLI** 的 AI 多媒体无限画布商业套件：

1. **桌面默认全屏沉浸**：Electron 客户端启动**默认全屏（`fullscreen: true`）**，配 38px 无边框自定义标题栏（含 `[⛶ F11]` 全屏/窗口切换与 `[—][□][✕]` 控制）；非画布页提供 `60px/200px` 可收纳左侧栏，进入 `/canvas/:id` 自动隐藏全局侧栏释放 100% 画布视野。
2. **单端口本地网关（零多进程膨胀）**：客户端主进程仅监听 `127.0.0.1:19527`（空闲回退并写入 `~/.halocanvas/runtime.json`），统一暴露 Streamable HTTP `/mcp` 与 `/api/v1/*`，禁止拆散多个本地子服务端口。
3. **商业模型铁律（永久软件权益 + 单钱包十进制人民币核算 + 有限赠送期数封顶）**：
   - 软件会员权益支持 `hour`（26h 试用）、`day`（30/90/365d）与 **`lifetime`（`expires_at = NULL`，终身解锁 BYOK/MCP/CLI/去品牌水印/会员模型与算力折扣，零边际成本）**；
   - **全栈单钱包十进制人民币（`¥`）核算 + 客户端动态展示单位**：云端账本、套餐、充值包、多模态模型定价（按次/矩阵/百万 Token/千字符）、上游成本与运营后台统一以人民币元（`NUMERIC(20, 6)` + `shopspring/decimal`）单桶钱包（`available_yuan` / `frozen_yuan` / `debt_yuan`，无双桶拆分、到账额度不过期）精确核算；客户端按后台可配置的 `billing_display_mode`（`credits` 默认 | `cny`）与 `credits_per_yuan`（默认 `100`）经 `decimal.js` 动态换算展示；
   - **所有套餐的额度赠送期数强制有限（`grant_cycles_limit NOT NULL`、`CHECK (granted_cycles <= max_grant_cycles)`，绝不永续无限送额度）**；季/年卡每 30 天滚动发放；有效期内禁同档提前叠加，跨档升级按分段公平公式补差价并立即重置周期；
   - 云备份仅存轻量画布拓扑 JSON 与缩略图，云端生成原片 OSS 缓存 30 天供客户端自动落盘，永久版零长期存储负担。

---

## 2. 锁定技术栈基线

全仓严禁引入 `better-sqlite3`（C++ 编译脆弱）、`@xyflow/react`、`@ant-design/v5-patch-for-react-19`。

| 端 | 目录 | 锁定最新技术栈与版本基线 |
| :--- | :--- | :--- |
| **云端商业后端** | `backend/` | **Go `1.26.0`**、Gin `v1.12.0`、GORM `v1.31.2`、Goose `v3.30.2`（`embed.FS`，**严禁 `AutoMigrate`**）、PostgreSQL 16+、`shopspring/decimal v1.6.0`、`golang.org/x/crypto v0.60.0` |
| **桌面客户端** | `desktop/` | **Electron `45.6.1`**（默认全屏 `fullscreen: true`）、`electron-vite 6.0.0`、`electron-builder 26.18.0`、标准四段目录 `src/{main,preload,renderer,shared}` + `vendor/infinite-canvas/`（ESM `import` 接入）、React `19.3.1`、Vite `8.4.1`、Zustand `5.1.0`、`decimal.js`、`@modelcontextprotocol/sdk 1.32.2`、内置 **`node:sqlite`（WAL）** |
| **运营管理后台** | `web/` | **React `19.3.1`**、Vite `8.4.1`、TypeScript `7.0.2`、**Ant Design `6.7.2`**、`@ant-design/pro-components 2.8.10`、`@ant-design/icons 6.3.4`、ECharts `6.1.0`、Zustand `5.1.0`、`decimal.js`、`i18next 27.2.11` |
| **官方 CLI & Skill** | `cli/` | **Go `1.26.0` 纯标准库零依赖原生二进制 CLI（`halo` / `halo.exe`，无需用户安装 Node.js，随客户端 `extraResources` 分发）** + Agent Skill（`cli/skill/SKILL.md`） |
| **共享契约** | `contracts/` | OpenAPI 3.1 + JSON Schemas + **Golden Fixtures（黄金测试样本）** |

---

## 3. 可扩展性与可维护性设计准则（Open-Closed & Clean Modularity）

### 3.1 三大插件注册表（新增能力零侵入主干）
1. **声明式插件与贡献点体系（`@infinite-canvas/plugin-sdk` + `desktop/vendor/infinite-canvas/plugins/*`）**：
   - 继承并遵守上游 `definePlugin` + `contribute(扩展点, { id, value })` 架构，所有新增画布动作、顶栏状态胶囊（如 `HaloTopbarStatusCapsule`）、分镜导演台（`director-desk`）与主题均通过标准扩展点注入，零侵入画布主干视口。
2. **双轨模型与商业权益桥接（`backend/internal/module/modelgw/` & `desktop/src/main/commercial/`）**：
   - 后端所有官方云端模型通道统一实现 `ModelProvider` 接口注册；本地服务端在单端口 `:19527` 挂载 `SqliteCommercialStore`（`node:sqlite` WAL）与 `EntitlementGuard`（Ed25519 硬件指纹离线验签），管控 BYOK 名额上限与 `modelPlugin` JS 沙盒渠道。
3. **单端口 MCP 与 `halo` CLI 统一工具链（`desktop/vendor/infinite-canvas/packages/server/src/server/mcp.ts` & `cli/`）**：
   - 本地服务统一在 `127.0.0.1:19527` 暴露 Streamable HTTP `/mcp` 与 `/api/tools/*`，同时驱动桌面端 AI 面板、外部 Cursor/Claude MCP 与官方 `halo` CLI。

### 3.2 跨层隔离红线（自动化门禁守护）
- **Go 后端 (`backend/internal/`)**：
  - 按领域拆分 `module/{iam,billing,modelgw,generation,sync,content,admin}`；模块间仅通过显式 `Service / Contract` 接口协作，**禁止跨模块直接读写其他模块的数据库表**。
  - **禁止业务层出现裸 `go func()`**（统一走带 `recover` 与命名的 `pkg/async.Go`）；路由装配集中于 `internal/router/`，禁止在 Gin Handler 闭包内堆砌事务逻辑。
  - 金额、算力余额、多模态单价与折扣率计算后端强制使用 `shopspring/decimal`（PostgreSQL `NUMERIC(20, 6)`，JSON 十进制字符串传输），前端强制使用 `decimal.js`，**严禁使用 `int64` 缩放分/积分或 `float32`/`float64`/JS `number` 算钱**。
- **Desktop 端 (`desktop/src/`)**：
  - 严格四段隔离：`main/`（主进程服务、SQLite、本地网关、BYOK 沙盒、FFmpeg）、`preload/`（最小安全桥 `window.halo`）、`renderer/src/`（UI 与无限画布）、`shared/`（双语词条、Zod 契约、节点/动作/BYOK 注册表）。
  - `@/` 仅指向 `src/renderer/src/`，**`main / preload / shared` 严禁引用 `@/`**；渲染进程开启 `sandbox: true`、`contextIsolation: true`、`nodeIntegration: false`，仅允许 `src/renderer/src/api/client.ts` 调用 `fetch`。
- **Web 运营后台 (`web/src/`)**：
  - `src/api/client.ts` 为唯一 HTTP 出口；左侧菜单固定为五大标准四字业务域（`数据看板`、`商业计费`、`模型管理`、`内容运营`、`系统管理`），静态声明于 `src/router/adminMenus.ts`。
  - 所有列表页强制服务端分页（`page` / `page_size <= 200`）与 URL Query 状态同步；Zustand 强制使用细粒度 selector 订阅。
- **单一职责与文件规模控制**：
  - 保持函数与组件职责单一，公共逻辑下沉至 `pkg/`、`shared/` 或 `components/`，禁止堆砌大杂烩 `utils.ts` 或数千行上帝组件。

---

## 4. 国际化（`i18n`）与提交前必过门禁

1. **全栈 `zh-CN` / `en-US` 100% 对等**：
   - `backend/internal/pkg/i18n/locales/`、`desktop/src/shared/locales/`、`web/src/i18n/locales/` 中英文 JSON 键集合与占位符必须完全一致；后端返回稳定错误码 `code` + 本地化 `message`。
2. **必过自动化门禁**：
   - `backend/`：`go vet ./...`、`go test ./...`（含 `arch_gate_test.go`、`i18n_test.go`、`migrations_test.go`、`billing_test.go`）、`go build ./cmd/server`
   - `desktop/`：`pnpm run check:i18n`、`pnpm run lint`、`pnpm run typecheck`、`pnpm test`、`pnpm run cli:build`、`pnpm run build`
   - `web/`：`npm run check:i18n`、`npm run lint`、`npm run typecheck`、`npm test`、`npm run build`
   - `cli/`：`go vet ./...`、`go test ./...`、`go build ./cmd/halo`
