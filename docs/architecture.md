# HaloCanvas（哈喽画布） · 技术架构设计基线文档

> **文档状态**：V2.0 生产架构定稿（与根目录 [`AGENTS.md`](../AGENTS.md)、[`backend/AGENTS.md`](../backend/AGENTS.md)、[`web/AGENTS.md`](../web/AGENTS.md) 同步生效）  
> **品牌与全局标识**：中文名 **哈喽画布** · 英文名 **`HaloCanvas`** · Go 模块名 `halo-canvas` · 官方 CLI **`halo`** · 本地运行目录 `~/.halocanvas/`  
> **核心定位**：**「胖桌面客户端 + 按域分层域内 MVC 商业云端后端 + `shadcn-admin`（Base UI）运营管理后台 + `halo` 零依赖原生 CLI + Astro 官方网站」**

---

## 1. 项目定位与核心架构原则

### 1.1 产品定位

**HaloCanvas（哈喽画布）**面向 AI 多媒体分镜、图像、配音与短片创作场景，构建集**无限画布编排、会员权益与单钱包链式账本计费、全模态原生直通网关（`/gw/*`）以及本机 `/mcp` & `halo` CLI 自动化驱动**于一体的商业创作套件：

1. **桌面默认全屏沉浸**：Electron 客户端启动**默认全屏（`fullscreen: true`）**，配 38px 无边框自定义标题栏；非画布页提供 `60px/200px` 可收纳左侧栏，进入 `/canvas/:id` 自动隐藏全局侧栏释放 100% 创作视野。
2. **单端口本地网关（零多进程膨胀）**：桌面主进程仅监听 `127.0.0.1:19527`（端口冲突自动递增并写入 `~/.halocanvas/runtime.json`），统一暴露 Streamable HTTP `/mcp` 与 `/api/v1/*`，外部 Coding Agent（Cursor / Claude Code / Codex / Antigravity）与 `halo` CLI 毫秒级直连本机画布。
3. **全栈标准 RFC 9562 UUIDv7 主键**：全栈数据库实体主键、预冻结单号（`hold_id`）、结算队列单号与 `X-Request-Id` 统一采用**无前缀的标准 36 字符 RFC 9562 UUIDv7**（按时间单调有序，兼顾 B-Tree 局部性与全局唯一性）。
4. **融合商业计费引擎（会员套餐 & 在线收银台 + 成本/倍率定价 & 三阶段链式账本）**：
   - **会员权益与有限赠额期数解耦**：支持 `hour`（26h 试用）、`day`（30/90/365d）与 **`lifetime`（`expires_at = NULL`，终身解锁 BYOK/MCP/CLI/去品牌水印/会员模型与算力折扣）**；所有套餐周期赠额强制有限封顶（`grant_cycles_limit NOT NULL`、`CHECK (granted_cycles <= max_grant_cycles)`），跨档升级按分段公平公式折算差价；内置 ZPay / 支付宝 RSA2 / 微信支付 V3 在线收银台与幂等回调。
   - **单钱包十进制人民币链式账本**：`wallet_accounts` 统一采用 `NUMERIC(20, 6)` + `shopspring/decimal`（前端 `decimal.js`），满足不变量 `balance >= frozen >= 0`，`available = balance - frozen` 实时派生，到账余额永不过期；`wallet_ledger`（仅记录真实资金变动 `topup | grant | consume | refund | reversal`，零伪造冻结流水）与 `hold_events`（记录 `reserve | release` 冻结轨迹）均按钱包内 `seq 1..N` 严格前后额衔接（`balance_before + amount = balance_after`），支持一键全量复算对账（`Reconcile`）。
   - **三阶段网关计费与成本/倍率锁价体系**：模型目录严格分离上游采购成本（`Cost`）与平台销售单价（`Sale`），支持 **`CachedTokens`（缓存命中 Token）独立优惠计价**，以及 **全局基准倍率 -> 六模态分类倍率（留空/`0` 自动继承全局） -> 单模型独立锁价（`independent_pricing`，外部报价同步仅更新成本绝不覆盖锁定售价）**。每次 `/gw/*` 调用严格执行 **`PreCharge`（锁定价格与折扣快照、按可用余额钳制最大可承受 `MaxTokens`、预冻结资金） -> `BeginDispatch`（认领一次性上游发送权） -> `Settle`（先入队 `settlement_queue` 持久化上游真实用量凭据，再原子解冻实扣，`billing/worker` 自动重试，缺失用量挂起 `pending_usage` 待核实绝不估算乱扣）**。

### 1.2 总体系统架构图

```mermaid
flowchart TB
    subgraph LocalEnv["用户本机环境 (Windows / macOS)"]
        AI["外部 AI 客户端 (Cursor / Claude Code / Codex / Antigravity)"]
        CLI["官方零依赖 CLI (halo)"]

        subgraph ElectronApp["HaloCanvas 桌面客户端 (Electron 45 · 默认全屏)"]
            UI["React 19 渲染进程 (无限画布 / 广场 / 工作台 / 配置)"]
            IPC["Electron 主进程 IPC 调度 & Ed25519 离线验签"]
            LocalGW["内置单端口本地网关 (127.0.0.1:19527) - /mcp & /api/v1/*"]
            SQLite[("内置 node:sqlite (WAL) 本地工程库")]
            MediaCache["本地素材缓存 + FFmpeg 自然口播对轨 + YuNet 人脸锚点"]
            BYOK["轨道 B: 会员本地 BYOK / modelPlugin 直连执行器 (0 平台扣费)"]
        end

        UserUpstream["用户自有模型端点 (自有 API Key / Ollama / 自定义网关)"]
    end

    subgraph CloudEnv["云端商业化基础设施"]
        Website["Astro 6 官方网站 (挂载于 /)"]
        AdminConsole["shadcn-admin + Base UI + TanStack 运营管理后台 (挂载于 /console/)"]

        subgraph GoServer["Go 1.26 模块化单体后端 (backend/ · 按域分层 + 域内 MVC)"]
            AccessMW["middleware.Access (会话认证 + Casbin v3 单点权限网关)"]
            IAM["module/iam (UUIDv7 账号 / 短信 / 微信扫码 / Casbin RBAC)"]
            Billing["module/billing (有限期套餐 / 在线支付 / 单钱包链式账本 / 三阶段结算 Worker)"]
            Gateway["module/gateway (/gw/* 六模态原生直通网关 / 成本倍率锁价 / 报价同步)"]
            Content["module/content (作品广场 / 提示词订阅源 / 合规审核 / 公告)"]
            FileMod["module/file & sync (本地签名/COS/OSS 统一文件树 & 轻量画布云同步)"]
            SystemMod["module/system (经营看板聚合 / 数据字典 / 版本热更新 / 操作审计)"]
        end

        PG[("PostgreSQL 16+ (Goose embed.FS 基线迁移 · NUMERIC(20,6) 行锁事务)")]
        ObjStore[("本地签名存储 / 腾讯云 COS / 阿里云 OSS")]
    end

    subgraph Upstream["上游商用多模态模型厂商"]
        LLM["OpenAI / Anthropic / Gemini / DeepSeek"]
        VideoAI["火山 Seedance / 阿里万相 Wan / 可灵 Kling / Vidu / 海螺 Hailuo / Sora / Veo"]
        ImgAudio["GPT Image / Flux / Speech TTS / Whisper & SenseVoice ASR"]
    end

    AI -->|"Streamable HTTP /mcp"| LocalGW
    CLI -->|"REST /api/v1/*"| LocalGW
    LocalGW --> IPC
    UI <-->|"IPC 双向实时同步"| IPC
    IPC --> SQLite
    IPC --> MediaCache
    IPC -->|"BYOK 直连"| BYOK --> UserUpstream

    IPC -->|"HTTPS /api/v1/* (登录/订阅/收银台/广场/云同步)"| AccessMW
    IPC -->|"HTTPS /gw/* (轨道 A 官方原生协议直通)"| AccessMW
    AdminConsole -->|"HTTPS /admin/api/v1/*"| AccessMW
    Website -->|"HTTPS /api/v1/app/check-update"| AccessMW

    AccessMW --> IAM & Billing & Gateway & Content & FileMod & SystemMod
    IAM & Billing & Gateway & Content & FileMod & SystemMod --> PG
    FileMod & Gateway --> ObjStore
    Gateway -->|"原生协议 + 多 Key 权重轮询故障转移"| LLM & VideoAI & ImgAudio
```

---

## 2. 仓库目录结构与锁定技术栈

全仓严禁引入 `better-sqlite3`、`@xyflow/react`；`web/` 严禁引入 `antd`、`@ant-design/*`、`@radix-ui/*` 或 `react-router*`（由 ESLint 与 Go AST 架构门禁双重硬拦截）。

```text
halo-canvas/
├── AGENTS.md                         # 全仓工程宪法与提交门禁红线
├── backend/                          # Go 1.26 云端商业后端 (模块名 halo-canvas)
│   ├── AGENTS.md                     # 后端按域分层与域内 MVC 架构细则
│   ├── cmd/server/                   # 进程唯一入口与优雅退出信号
│   ├── migrations/                   # Goose embed.FS SQL 迁移 (00001_baseline.sql + migrations_test.go)
│   └── internal/
│       ├── bootstrap/                # 显式依赖注入装配 model -> service -> controller -> router & worker 生命周期
│       ├── config/                   # 环境变量配置加载与校验
│       ├── infrastructure/           # 外部基础设施客户端 (database, redisstore, sms, storage, payment, mailer)
│       ├── shared/                   # 无业务依赖公共包 (uuidv7, async, bind, crypto, errs, filelink, i18n, opregistry, ratelimit, response)
│       ├── middleware/               # Access 会话认证与 Casbin v3 单点权限拦截 + Actor 注入
│       ├── router/                   # 路由总挂载 (/ 官网 + /console/ 后台 + /api/v1 + /admin/api/v1 + /gw) 及 AST 架构门禁测试
│       └── module/                   # 七大业务域，每域严格按职责拆分为域内 MVC 子包
│           ├── iam/                  #   {contract, controller, dto, service, model, client}
│           ├── billing/              #   {contract, controller, dto, service, model, worker}
│           ├── gateway/              #   {contract, controller, dto, service, model, provider, client}
│           ├── content/              #   {contract, controller, dto, service, model, client}
│           ├── file/                 #   {contract, controller, dto, service, model}
│           ├── sync/                 #   {controller, dto, service, model}
│           └── system/               #   {contract, controller, dto, service, model, client}
├── web/                              # shadcn-admin + Base UI + TanStack 运营管理后台 (base: '/console/')
│   ├── AGENTS.md                     # Web 管理后台组件、状态与表格门禁细则
│   ├── scripts/check-i18n.mjs        # 中英文词条键集合 + 中文菜单四字规范门禁
│   └── src/
│       ├── api/                      # 统一管理台 HTTP 客户端 (自动注入 Bearer Token、X-Locale、UUIDv7 X-Request-Id)
│       ├── components/
│       │   ├── ui/                   # 基于 @base-ui/react 1.10.0 封装的无头语义基础组件
│       │   ├── layout/               # AppSidebar (可折叠 220px/64px) + AdminHeader + PageTabs 多页签工作台
│       │   ├── admin/                # 通用 DataTable (TanStack Table + URL Query 同步 + Shift 连选 + CSV 导出) & RecordDetails
│       │   └── charts/               # ECharts 6 自适应亮暗主题图表封装
│       ├── i18n/locales/             # zh-CN.json / en-US.json 100% 对等词条
│       ├── pages/                    # 五大四字业务域共 20 个管理页面 (dashboard / billing / models / content / system)
│       ├── router/                   # TanStack Router 路由树与 adminMenus.ts 权限菜单定义
│       ├── shared/                   # decimal.js 金额运算、北京时间格式化、模型预设与数据字典 Hook
│       ├── stores/                   # Zustand 轻量会话/主题/语言/多页签状态
│       └── theme/                    # Tailwind CSS v4 + ui.css 语义色彩变量 (浅色/深色双模)
├── desktop/                          # Electron 45.6.1 桌面客户端 (electron-vite 6 + 内置 node:sqlite WAL)
│   └── src/{main,preload,renderer,shared} + vendor/infinite-canvas/
├── website/                          # Astro 6 + Tailwind CSS v4 官方网站 (黑曜石暗色工作站主题，挂载于 /)
├── cli/                              # Go 1.26 纯标准库零第三方依赖原生 CLI (cmd/halo) + Agent Skill (skill/SKILL.md)
├── contracts/                        # 跨端 OpenAPI 3.1 + JSON Schemas + Golden Fixtures (升级折算等黄金测试样本)
└── deploy/                           # 生产部署编排与运维脚本
```

---

## 3. Go 后端按域分层与域内 MVC 架构规范（AST 门禁守护）

后端彻底摒弃“大杂烩 `admin` 包跨表直查”或“业务域根目录堆放平铺文件”的做法，采用**先按业务域垂直切分（`internal/module/<domain>`），域内严格执行 MVC 职责隔离**的架构，并由 `internal/router/domain_layout_test.go` 与 `internal/router/arch_gate_test.go` 在每次 `go test ./...` 时进行 AST 静态扫描强制守护：

1. **`contract/`（跨域唯一协作契约）**：
   - 仅声明跨域调用所需的稳定 Go 接口与纯值类型，**严禁导入任何实现包、GORM、SQL 或 Gin**；
   - 任一业务域若需协同其他业务域（例如 `gateway` 调用 `billing` 执行三阶段扣费，或 `system` 聚合各域经营看板指标），**只允许导入目标域的 `module/<other>/contract`**，严禁导入他域 `model`、`service`、`controller` 或 `dto`。
2. **`controller/` & `dto/`（HTTP 传输与参数绑定层）**：
   - 域内唯一允许导入 `github.com/gin-gonic/gin` 与 `internal/middleware` 的子包，包含 `routes.go` 将客户端路由、管理台路由或 `/gw/*` 网关路由显式挂载至统一路由器；
   - 通过 `middleware.Actor(c)` 提取经认证与 Casbin 鉴权后的可信操作人，使用 `shared/bind` 绑定 `dto` 请求结构，调用本域 `service` 并通过 `shared/response` 输出统一信封响应。
3. **`service/`（纯粹领域逻辑与用例编排层）**：
   - 承载核心状态机、计费精度计算、分段折算公式、倍率推导与跨域 `contract` 编排；
   - 在本包内按需定义最小持久化接口（`Store`），由本域 `model` 实现并经 `internal/bootstrap` 显式构造注入；**`service` 严禁导入 `model`、`gorm`、`database/sql`、`gin` 或 `dto`**，且构造函数严禁暗自启动后台 goroutine。
4. **`model/`（唯一数据访问与行锁事务层）**：
   - **本域一切数据库读写（GORM 实体映射、计数、分页、原生 SQL、事务与 `SELECT ... FOR UPDATE` 悲观行锁）的唯一合法位置**；
   - 多表原子操作（如“锁定钱包行 -> 校验可用余额 -> 追加链式流水/冻结事件 -> 更新汇总序号”）必须封装为 `model` 的具名原子方法，严禁将 `*gorm.DB` 向上层泄漏。
5. **`provider/`、`client/`、`worker/`（按需扩展层）**：
   - 上游大模型官方 SDK 与协议流式解析器仅限置于 `module/gateway/provider`；外部 HTTP 抓取器置于 `client/`；受控后台定时任务（过期冻结清扫、周期赠额滚动发放、`settlement_queue` 异步重试）置于 `worker/` 并统一通过 `shared/async` 托管生命周期。

---

## 4. 融合商业计费引擎：会员权益 + 单钱包链式账本 + 三阶段计量

### 4.1 会员权益与有限赠送期数封顶（权益可终身 · 赠额必有限）

1. **多周期与永久权益解耦（`plans` & `subscriptions`）**：
   - `duration_unit` 支持 `hour`（26 小时新客试用）、`day`（30/90/365 天）与 `lifetime`（`subscriptions.expires_at = NULL`，终身解锁本地 BYOK 0 扣费直连、本机 `/mcp` & `halo` CLI、去品牌水印、会员专属模型与云端算力折扣）；
   - 所有套餐的赠送期数上限 `grant_cycles_limit` 强制为非负有限整数，配合 PostgreSQL `CHECK (granted_cycles <= max_grant_cycles)` 硬约束——季卡分 3 期、年卡分 12 期每 30 天滚动发放 `cycle_grant_yuan`，永久版按设定首赠 `initial_grant_yuan` 与有限封顶期数发放，发满即置 `next_grant_at = NULL` 停止后续赠额，彻底杜绝无限倒贴算力风险。
2. **分段公平跨档补差价公式（`contracts/golden/upgrade-proration.golden.json` 黄金样本守护）**：
   - 有效期内禁止同档重复囤卡或反向降级，仅开放向更高 `tier_level` 补差价升级并重置新周期；
   - 设旧付费订阅总期数为 $N = \text{max\_grant\_cycles}$，单期实付均价为 $P_{\text{cycle}} = \text{paid\_amount\_yuan} / N$，尚未发放完整期数为 $N_{\text{unissued}} = N - \text{granted\_cycles}$，则未发放期数 100% 全额保留折抵，当期按剩余时间比与当期未消耗赠额比取 `MIN`：
     $$\text{可抵扣残值} = P_{\text{cycle}} \times \left[ N_{\text{unissued}} + \min\left(\frac{\text{当期剩余秒数}}{\text{当期总秒数}},\ \frac{\text{当期未消耗赠额}}{\text{当期发放赠额}}\right) \right]$$
3. **Ed25519 设备指纹离线权益票据与真实在线收银台**：
   - 签发绑定硬件 `device_fingerprint` 的 Ed25519 `entitlement_jwt`，支持 `max_devices` 台数限制与周期内 `max_device_rebinds` 自助换绑，`trial_device_claims` 锁定单台物理设备终身限领一次试用；
   - 真实对接 **ZPay 聚合支付、支付宝当面付/网页 RSA2、微信支付 Native V3**，15 分钟锁单早鸟席位（`promo_reserved -> promo_sold`），支持原路/账本冲正退款、SHA-256 哈希兑换卡密与电子发票 PDF 签发。

### 4.2 单钱包十进制链式账本（`wallet_accounts` / `wallet_ledger` / `hold_events`）

底层财务账本统一以 **6 位小数人民币（`NUMERIC(20, 6)`，`currency = 'CNY'`）** 记账，后台可在系统设置中一键切换客户端外显形态为 **「算力积分模式（`credits`，默认 `¥1 = 100 积分`）」** 或 **「人民币直显模式（`cny`）」**：

- **账户状态不变量**：`wallet_accounts` 维护 `balance_yuan`（总账面余额）、`frozen_yuan`（在途预冻结总额）、`ledger_seq` 与 `hold_seq`，数据库级 `CHECK (balance_yuan >= 0 AND frozen_yuan >= 0 AND balance_yuan >= frozen_yuan)`，实时可用余额 `available_yuan = balance_yuan - frozen_yuan`，所有到账余额永不过期。
- **纯净链式资金流水（`wallet_ledger`）**：仅追加、不可删改；**只记录真实改变 `balance_yuan` 的五类资金事件（`topup` 充值、`grant` 套餐/活动/人工赠款、`consume` 算力实扣、`refund` 退款退回、`reversal` 冲正扣减）**，绝不向资金流水掺入伪造的冻结/解冻行；同一钱包内 `seq` 从 `1` 严格连续递增，每行严格满足 `balance_before_yuan + delta_yuan = balance_after_yuan` 且 `(wallet_id, operation_key)` 全局幂等。
- **独立链式冻结轨迹（`hold_events`）**：所有预冻结（`reserve`）与解冻释放（`release`）独立写入 `hold_events`，按 `hold_seq` 严格满足 `frozen_before + delta = frozen_after`。
- **在线一致性对账（`GET /admin/api/v1/billing/reconcile`）**：逐户遍历全量钱包，校验 `seq` 连续性、每步前后余额衔接、末行 `balance_after == wallet.balance_yuan` 以及活跃 `billing_holds` 未解冻总额 `SUM(outstanding_hold) == wallet.frozen_yuan`。

### 4.3 三阶段网关计费状态机（`PreCharge -> BeginDispatch -> Settle`）

```mermaid
sequenceDiagram
    autonumber
    actor Client as 桌面客户端 / MCP / CLI
    participant GW as module/gateway (/gw/*)
    participant Bill as module/billing (PG 行锁 + 结算队列)
    participant Up as 上游多模态模型厂商
    participant Worker as billing/worker (后台补偿)

    Client->>GW: 原生协议请求 /gw/v1/... (携带 Bearer Token & X-Request-Id)
    GW->>GW: 内容安全前置审核 + 解析会员等级/折扣 + 选出健康上游渠道
    GW->>Bill: Phase 1: PreCharge(user_id, request_id, price_snapshot, est_usage)
    Note over Bill: (user_id, request_key) + SHA-256 request_digest 幂等校验<br/>锁定 PriceSnapshot & 按可用余额动态钳制 ClampedMaxTokens<br/>SELECT wallet FOR UPDATE -> 增加 frozen & 写 hold_events(reserve)
    Bill-->>GW: HoldReceipt (hold_id, reserved_yuan, clamped_max_tokens)

    GW->>Bill: Phase 2: BeginDispatch(hold_id)
    Note over Bill: 原子认领唯一上游发送权 (held -> dispatched)，防并发重复发往上游
    Bill-->>GW: OK

    GW->>Up: 转发原生协议请求 (流式 SSE / 同步 JSON / 异步视频任务创建与轮询)
    Up-->>GW: 返回响应流 & 真实 Usage (含 Prompt / Completion / CachedTokens)

    GW->>Bill: Phase 3: Settle(hold_id, raw_usage_evidence)
    Note over Bill: Step 3a: 先持久化真实用量凭据至 settlement_queue (防进程崩溃丢账)<br/>Step 3b: 按锁定快照精算实扣 SettledYuan 与采购成本 CostYuan：<br/>• 成功且有用量 -> 解冻 hold_events(release) + 实扣 wallet_ledger(consume)<br/>• 上游明确失败 -> 全额解冻释放，实扣 ¥0<br/>• 成功但上游缺失用量 -> 挂起 pending_usage 保留冻结待核实，绝不估算乱扣
    Bill-->>GW: SettleReceipt
    GW-->>Client: 原样透传上游响应

    Worker->>Bill: 定时扫描 settlement_queue 待重试项 & 超时未发出的孤儿 Hold 自动修复
```

---

## 5. 六模态原生直通网关（`/gw/*`）与三层倍率锁价体系

### 5.1 成本与售价分离 + 三层倍率继承与单模型锁价

`model_catalog.pricing_rule` 对四种计价模式（`token`、`fixed`、`char`、`matrix`）统一分离记录**上游采购成本（`Cost`）**与**平台销售价（`Sale`）**：
- **缓存命中 Token（`CachedTokens`）独立计价**：网关从 OpenAI Chat（`prompt_tokens_details.cached_tokens`）、OpenAI Responses（`input_tokens_details.cached_tokens`）、Anthropic Messages（`cache_read_input_tokens`）与 Gemini `v1beta`（`cachedContentTokenCount`）的同步 JSON 及 SSE 流中精准提取 `CachedTokens`，未命中部分按输入单价计费，命中部分按独立的 `cached_price_per_m_yuan` / `upstream_cached_cost_per_m_yuan` 计费。
- **三层倍率继承与独立锁价（`PricingSyncConfig`）**：
  1. **全局基准倍率（`global_multiplier`，如 `2.00x`）**：全站默认成本加成基准；
  2. **六模态分类倍率（`text / image / video / tts / music / asr_multiplier`）**：单独设置时覆盖全局倍率；**留空或置 `0` 时自动继承全局倍率**；
  3. **单模型独立锁价（`independent_pricing = true`）**：人工锁定该模型的终端销售单价；在后台执行外部公开基准库（`models.dev`、`LiteLLM` 或自定义 `New API` 报价源）差异预览与同步时，**独立锁价模型默认仅同步更新上游采购成本（`Cost`）以准确核算毛利，绝不覆盖人工锁定的销售价（`Sale`）**（除非管理员显式勾选强制覆盖冲突）。

### 5.2 原生协议直通路由（零私有包装损耗）

客户端官方渠道直接复用 `infinite-canvas` 原生多模态插件协议直连后端 `/gw/*`，支持多渠道优先级（`Priority`）、同级权重轮询（`Weight`）、单通道多 Key 轮转与连续失败自动熔断冷却：
- **文本与多模态推理**：`POST /gw/v1/chat/completions`、`POST /gw/v1/responses`、`POST /gw/v1/messages`、`POST /gw/v1beta/models/*modelAction`；
- **图像与语音音频**：`POST /gw/v1/images/generations`、`POST /gw/v1/images/edits`、`POST /gw/v1/audio/speech`、`POST /gw/v1/audio/transcriptions`；
- **异步视频生成与透明轮询（成功后自动拉取原片转存云端 30 天缓存签名链接）**：火山方舟 `Seedance`（`/gw/api/v3/contents/generations/tasks`）、阿里百炼万相 `Wan`（`/gw/api/v1/services/aigc/:service/video-synthesis`）、可灵 `Kling`（`/gw/v1/videos/text2video|image2video`）、生数 `Vidu`（`/gw/ent/v2/:operation`）、MiniMax 海螺 `Hailuo`（`/gw/v1/video_generation`）、OpenAI `Sora` / Grok Video（`/gw/v1/videos`）及 Google `Veo`（`/gw/v1beta/*opPath`）。

---

## 6.PostgreSQL Goose 基线表结构概览（`backend/migrations/00001_baseline.sql`）

> **数据库铁律**：所有表结构通过 `backend/migrations/*.sql`（`embed.FS` 嵌入）由 Goose 统一管理，**严禁 GORM `AutoMigrate`**；所有实体主键统一采用 `UUID`（应用层由 `internal/shared/uuidv7` 生成标准 36 字符 RFC 9562 UUIDv7）；所有金额列统一采用 `NUMERIC(20, 6)`。

```mermaid
erDiagram
    users ||--|| wallet_accounts : "1:1 单钱包 (CNY)"
    wallet_accounts ||--o{ wallet_ledger : "seq 1..N 链式资金流水"
    wallet_accounts ||--o{ billing_holds : "三阶段预冻结单"
    billing_holds ||--o{ hold_events : "hold_seq 链式冻结轨迹"
    billing_holds ||--o{ settlement_queue : "持久化用量结算队列"
    users ||--o{ subscriptions : "会员订阅周期"
    plans ||--o{ subscriptions : "有限期数套餐定义"
    users ||--o{ orders : "在线支付订单"
    orders ||--o{ invoice_requests : "电子发票申请"
    users ||--o{ user_devices : "Ed25519 设备指纹绑定"
    provider_accounts ||--o{ model_calls : "多通道权重路由"
    model_catalog ||--o{ model_calls : "成本/售价与倍率规则"
    billing_holds ||--o| model_calls : "关联三阶段计费单"
```

核心基线表清单：
- **身份与 Casbin RBAC（`iam`）**：`users`、`sys_roles`、`casbin_rule`（Casbin v3 策略唯一事实源）；
- **商业计费与链式账本（`billing`）**：`plans`、`credit_packs`、`subscriptions`、`user_devices`、`trial_device_claims`、`wallet_accounts`、`wallet_ledger`、`billing_holds`、`hold_events`、`settlement_queue`、`orders`、`redeem_codes`、`redeem_usages`、`invoice_requests`；
- **多模态网关（`gateway`）**：`provider_accounts`（AES-256-GCM 加密密钥池）、`model_catalog`、`model_calls`；
- **内容、存储、同步与系统（`content` / `file` / `sync` / `system`）**：`prompt_templates`、`prompt_sources`、`moderation_records`、`announcements`、`community_canvases`、`community_likes`、`community_comments`、`unified_files`、`cloud_projects`、`sys_configs`、`sys_dict_types`、`sys_dict_items`、`app_releases`、`admin_audit_logs`。

---

## 7. Electron 客户端内置单端口本地网关（`/mcp` + `/api`）与 `halo` CLI

1. **单一 `ActionRegistry` 双协议暴露**：在 `desktop/src/shared/actions.ts` 中以声明式 Schema 定义 40+ 画布与创作动作，由 Electron 主进程在 `127.0.0.1:19527` 单端口同时暴露 **Streamable HTTP `/mcp`** 与 **REST `/api/v1/*`**；任何变更写入内置 **`node:sqlite`（WAL 模式）** 后立即通过 IPC 推送至渲染进程实时重绘。
2. **五道本机安全防线**：仅绑定 `127.0.0.1` 回环地址、强校验 `Host` 防 DNS Rebinding、禁止通配符 CORS、`~/.halocanvas/runtime.json` 随机高熵 Bearer Token 鉴权、大额云端扣费桌面弹窗二次确认与 Ed25519 会员权益校验。
3. **零依赖原生 `halo` CLI 与 Agent Skill（`cli/`）**：采用 Go 1.26 纯标准库编译为单文件原生二进制，自动发现 `runtime.json` 并支持 `halo tool list / schema / call`、`halo mcp stdio` 及高频快捷子命令，配合 `cli/skill/SKILL.md` 让任意 Coding Agent 零 Schema 膨胀操控无限画布。

---

## 8. 全栈国际化（i18n）、合规与自动化质量门禁

1. **全栈中英双语 100% 键对齐**：`backend/internal/shared/i18n/locales/`、`desktop/src/shared/locales/`、`web/src/i18n/locales/` 统一维护 `zh-CN.json` 与 `en-US.json`；HTTP 请求通过 `X-Locale` / `Accept-Language` 协商语言，错误响应统一返回稳定机器码 `code` + 本地化 `message` + `request_id`。
2. **AIGC 合规与开源声明**：官方网关前置接入内容安全审核（拦截违规输入零扣费自动解冻），并区分商业品牌角标水印（会员 `watermark_free` 可去）与法定 AIGC 隐式溯源元数据标识；完整保留 `basketikun/infinite-canvas` MIT 许可证声明。
3. **五端提交前必过自动化门禁**：
   - `backend/`：`go vet ./...`、`go test ./...`（含 `domain_layout_test.go`、`arch_gate_test.go`、`migrations_test.go`、`i18n_test.go`、`uuid_test.go`、账本对账与网关计费单测）、`go build ./cmd/server`
   - `web/`：`npm run check:i18n`、`npm run lint`、`npm run typecheck`、`npm test`、`npm run build`
   - `desktop/`：`pnpm run check:i18n`、`pnpm run lint`、`pnpm run typecheck`、`pnpm test`、`pnpm run build`
   - `cli/`：`go vet ./...`、`go test ./...`、`go build ./cmd/halo`
   - `website/`：`npm run check`、`npm run build`
