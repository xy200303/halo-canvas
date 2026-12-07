# HaloCanvas（哈喽画布） · 技术架构设计文档

> **文档状态**：V1.0 定稿草案  
> **品牌与全局标识**：中文名 **哈喽画布** · 英文名 **`HaloCanvas`** · 仓库名 `halo-canvas` · 官方 CLI **`halo`** · 本地配置目录 `~/.halocanvas/`  
> **核心定位**：**「胖桌面客户端 + 瘦商业云端后端 + Ant Design 运营后台 + CLI」**  
> **技术路线**：Electron 桌面客户端内置单端口 `/mcp` & `/api` 网关 + Go / PostgreSQL / GORM / Goose 云端商业后端 + 双轨 AI 模型路由（官方计费模型 + 用户 BYOK 零积分模型）

---

## 1. 项目定位与核心架构原则

### 1.1 产品定位

**HaloCanvas（哈喽画布）**对标 `MuseCanvas` 的无限画布与多模态视频创作工作流，并借鉴 `LibTV` 的商业化模式，打造一款**开箱即用、可按月订阅、按算力积分计费，同时支持开发者通过 `/mcp` 与 `CLI` 自动化驱动**的 AI 创作桌面软件：

1. **无限画布与多模态编排**：保留文本/剧本、提示词、参考图、视频、音频/配音、生成配置、合成导出等节点能力，复刻经过验证的画布操作习惯与自动排版逻辑。
2. **商业化闭环（按月订阅 + 算力积分）**：
   - 使用**官方云端模型**（如 Seedance、可灵、Vidu、Flux、GPT Image、TTS/ASR 等）按后台动态配置的定价消耗平台积分；
   - 使用**用户自定义模型（BYOK）**（如个人火山方舟 Key、`muse2api`、`museAPI-video`、OpenAI 兼容中转等）**消耗 0 平台积分**，但受月卡/套餐权益控制。
3. **本地 `/mcp` 与 `CLI` 原生开放**：不在云端代几万用户转发长连接 MCP，而是由 Electron 客户端在本机回环地址单端口开放 `/mcp`（Streamable HTTP）和 `/api/v1/*`，外部 AI 客户端（Cursor、Claude Code、Codex、Antigravity）和官方 `CLI` 毫秒级直连本机画布，桌面端实时渲染同步。

### 1.2 为什么不采用 MuseCanvas 原版架构？

| 维度 | MuseCanvas 原版架构 | HaloCanvas（哈喽画布）架构（胖客户端 + 瘦商业后端） |
| :--- | :--- | :--- |
| **运行形态** | 无桌面壳，靠 PowerShell 启动 6~7 个独立 `.exe`/脚本，打开普通浏览器 `localhost:3000` | **单 Electron 桌面客户端**，生命周期统一，关窗/退出清理干净 |
| **本地进程与端口** | 占用 7~8 个本地端口（3000、17371~17373、18610~18613、19210） | **仅占 1 个动态可控本地端口**（默认 `127.0.0.1:19527`），冲突自动递增 |
| **包体积与环境** | 捆绑 4 份 Node、4 份 Python、Playwright、700 MB 语音模型，解压 **2.65 GB** | 纯 TS 主进程 + 1 个精简 `ffmpeg`，安装包约 **120~180 MB** |
| **数据安全与持久化** | 画布存浏览器 IndexedDB，清缓存易丢失 | **`better-sqlite3` 本地工程库** + 磁盘素材缓存 + 可选云备份 |
| **商业化与模型接入** | 无业务后端，用户须自备全部账号、代理、CLI，门槛极高 | **云端 Go 后端**统一承载登录、订阅、积分账本、官方正规商用模型 |
| **MCP / CLI 支持** | 依赖本地 stdio MCP + 注入配置目录 | **客户端单端口原生暴露 `/mcp` + `/api/v1/*`**，零云端转发成本 |

### 1.3 总体系统架构图

```mermaid
flowchart TB
    subgraph LocalEnv["用户本机环境 (Windows / macOS)"]
        AI["外部 AI 客户端 (Cursor / Claude Code / Codex)"]
        CLI["官方 CLI (halo)"]

        subgraph ElectronApp["HaloCanvas 桌面客户端 (Electron 单应用进程)"]
            UI["React 渲染进程 (无限画布 / 工作台 / 配置)"]
            IPC["Electron 主进程 IPC 调度"]
            GW["内置单端口本地 Gateway (127.0.0.1:19527) - /mcp & /api/v1/*"]
            CanvasCore["本地画布核心 & DAG 自动排版"]
            SQLite[("better-sqlite3 本地工程库")]
            MediaCache["本地磁盘素材缓存 & 精简 FFmpeg 合成引擎"]
            BYOKRouter["轨道 B: BYOK 客户端直连路由器"]
        end

        UserBYOK["用户自有/自建模型端点 (muse2api / museAPI-video / 自有Key / Ollama)"]
    end

    subgraph CloudEnv["云端商业化基础设施"]
        AdminWeb["Ant Design 侧边栏运营后台 (web/)"]

        subgraph GoServer["Go 云端商业后端 (backend/)"]
            Auth["鉴权与 Ed25519 权益签发"]
            Billing["订阅 / 订单 / 双桶积分账本"]
            ModelGW["轨道 A: 官方模型网关 & 内容审核"]
            SyncAPI["云备份 & 客户端热更新接口"]
            AdminAPI["/admin/api/v1/* 管理接口"]
        end

        PG[("PostgreSQL 16 (业务表 + River 异步任务队列)")]
        OSS[("对象存储 OSS / COS / R2 (预签名直传直下)")]
    end

    subgraph Upstream["正规商用上游模型厂商"]
        Seedance["火山方舟 / 即梦 (Seedance)"]
        Kling["可灵 / Vidu / Runway"]
        ImgAudio["Flux / GPT Image / Fish TTS / Whisper"]
    end

    AI -->|"Streamable HTTP /mcp"| GW
    CLI -->|"REST /api/v1/*"| GW
    GW --> IPC
    UI <-->|"IPC 双向实时同步"| IPC
    IPC --> CanvasCore
    CanvasCore --> SQLite
    IPC --> MediaCache

    IPC -->|"用户自配模型 (0积分)"| BYOKRouter
    BYOKRouter -->|"OpenAI兼容 / 视频轮询"| UserBYOK

    IPC -->|"HTTPS (登录/积分/云端生成/同步)"| Auth
    IPC -->|"HTTPS 触发官方模型生成"| ModelGW
    MediaCache <-->|"预签名 URL 直传直下"| OSS

    AdminWeb -->|"HTTPS"| AdminAPI
    Auth --> PG
    Billing --> PG
    ModelGW --> PG
    SyncAPI --> PG
    AdminAPI --> PG

    ModelGW -->|"HTTPS API"| Seedance
    ModelGW -->|"HTTPS API"| Kling
    ModelGW -->|"HTTPS API"| ImgAudio
```

---

## 2. 仓库结构与技术栈清单

参考成熟多端 Go + Electron 工程实践，采用**清晰平铺的多端分仓结构（不强行套用重型 Monorepo 工具）**，通过 `contracts/` 统一维护 OpenAPI 契约、JSON Schema 与 Golden 测试用例，保障后端、桌面端、后台与 CLI 之间零歧义协作：

```text
halo-canvas/
├── backend/                          # Go 云端商业后端
│   ├── cmd/
│   │   └── server/                   # 服务主入口 (API + River Worker)
│   ├── internal/
│   │   ├── middleware/               # auth、locale(i18n)、trace、ratelimit、audit
│   │   ├── module/                   # 按业务域划分模块
│   │   │   ├── iam/                  # 登录注册、JWT、Ed25519 权益签发
│   │   │   ├── billing/              # 套餐、积分包、订阅、订单、双桶积分账本
│   │   │   ├── modelgw/              # 官方模型目录、渠道密钥池、Provider 适配器
│   │   │   ├── generation/           # 异步生图/生视频/TTS 任务与 River 消费
│   │   │   ├── sync/                 # 画布云备份、预签名上传、版本更新与公告
│   │   │   ├── content/              # 词库模板与内容安全审核
│   │   │   └── admin/                # /admin/api/v1/* 运营后台接口
│   │   ├── pkg/
│   │   │   ├── config/               # 配置加载
│   │   │   ├── database/
│   │   │   │   ├── migrations/       # Goose SQL 迁移文件 (embed.FS 嵌入)
│   │   │   │   └── migrations_test.go
│   │   │   ├── i18n/                 # 后端多语言词条包 (locales/{zh-CN,en-US}.json) + 校验测试
│   │   │   ├── errs/                 # 机器错误码 + 多语言错误构造器
│   │   │   ├── response/             # 统一响应封装
│   │   │   └── storage/              # OSS / COS / R2 预签名封装
│   │   └── router/                   # 路由总装配 (Client API + Admin API)
│   ├── go.mod
│   └── go.sum
├── desktop/                          # Electron 桌面客户端 (electron-vite 标准结构，画布内核源自 MIT infinite-canvas)
│   ├── resources/                    # 图标、精简 ffmpeg/ffprobe、YuNet 人脸检测模型 (227KB ONNX)
│   ├── scripts/
│   │   ├── check-i18n.mjs            # CI 门禁：检查 zh-CN / en-US 词条键 100% 对齐
│   │   └── guard-and-golden.test.mjs # 协议与边界测试
│   └── src/
│       ├── main/                     # 主进程：生命周期、i18n.ts、IPC、Window Chrome
│       │   └── services/             # GatewayService(/mcp+/api)、BYOKScriptRunner、FFmpegSpeechLed、ReplicaAnchor、SqliteStore
│       ├── preload/                  # contextBridge 安全暴露 API
│       ├── renderer/                 # React 18/19 + TS + Tailwind + AntD/Radix + infinite-canvas 内核 + elkjs
│       │   └── src/
│       │       ├── api/
│       │       ├── canvas-core/      # 基于 basketikun/infinite-canvas (MIT) 改造的无限视口、悬浮工具条与动态节点插件
│       │       ├── components/
│       │       ├── i18n/             # 渲染进程 i18n 桥接与 Hook
│       │       ├── pages/
│       │       ├── stores/
│       │       └── theme/
│       └── shared/                   # 主进程与渲染进程共享定义
│           ├── locales/              # 单一词条源: zh-CN.json / en-US.json
│           ├── model-plugins/        # 内置各厂商 JS 请求/轮询脚本预设 (Seedance/可灵/Vidu/Wan/MiniMax/Muse...)
│           ├── actions.ts            # Zod Action 注册表 (同时生成 /mcp Tool 与 /api 路由)
│           ├── canvas-schema.ts      # 画布节点/分组/连线 Schema 与 elkjs 层次排版
│           └── ipc-channels.ts       # IPC 通道常量
├── web/                              # Ant Design v5 + ProComponents 侧边栏运营管理后台
│   ├── scripts/
│   │   └── check-i18n.mjs            # CI 门禁：后台中英文词条一致性校验
│   └── src/
│       ├── api/                      # 基于 contracts/openapi 生成的请求客户端
│       ├── components/
│       ├── config/                   # 侧边栏四字/英文双语菜单配置
│       ├── hooks/
│       ├── i18n/                     # 业务词条 + Ant Design ConfigProvider Locale 联动
│       ├── pages/                    # dashboard / billing / models / content / system
│       ├── router/
│       ├── stores/
│       └── theme/
├── cli/                              # 官方命令行工具 (halo，直连本地 /api/v1/*)
│   └── src/
├── contracts/                        # 跨端唯一真相源 (OpenAPI + JSON Schema + Golden)
│   ├── openapi/
│   │   └── openapi.yaml              # Go 后端导出，用于自动生成 desktop / web TS 客户端
│   ├── schemas/                      # 画布节点、Action 参数与事件 Schema
│   └── golden/                       # 跨端契约黄金测试样本
├── deploy/                           # Docker Compose、Nginx、备份/恢复脚本
├── docs/
│   ├── architecture.md               # 本技术架构文档
│   └── ui-design.md                  # UI 与后台设计文档
├── .env.example
└── README.md
```

### 技术栈选型汇总

| 模块 | 核心技术选型 | 选型理由 |
| :--- | :--- | :--- |
| **桌面客户端 (`desktop/`)** | `electron-vite 6` + Electron 45 + React 19 + TypeScript + Ant Design 6（CSS Variables）+ **MIT `basketikun/infinite-canvas` 无限画布内核** + `elkjs` / 有向分层排版 + Zustand | 启动**默认全屏沉浸（`fullscreen: true`）**；基于 `NodePluginRegistry` 插件化注册节点类型，避免 `@xyflow/react` 流程图框体束缚 |
| **客户端本地存储** | 内置 **`node:sqlite`（WAL 模式）** + 本地磁盘目录（媒体缓存 + 智能文件夹索引） | 零 C++ `node-gyp` 原生编译兼容隐患（严禁引入 `better-sqlite3`），替代原版 IndexedDB，大视频落盘不占渲染内存 |
| **本地网关 & MCP** | Node HTTP / `Hono` + `@modelcontextprotocol/sdk`（Streamable HTTP）+ `Zod` + **`ActionRegistry`** | 单端口复用，一份声明式 `ActionRegistry` 同时自动派生 `/api/v1/*`、`/mcp` 与 `halo` CLI |
| **本地媒体与视觉合成** | 精简版 `ffmpeg` / `ffprobe` + `speech-led` 自然口播对轨合成 + `OpenCV YuNet` 人脸锚点（`227 KB` ONNX） | 按配音真实时长 +0.4s 自动裁切对齐画面与混音；拆段复刻精准锁定人物构图，省去 90%+ 云端算力与带宽 |
| **运营管理后台 (`web/`)** | React 19 + TypeScript + Vite 8 + **`antd` 6** + `@ant-design/pro-components` + `ECharts 6` | 企业级固定侧边栏中后台，路由静态配置 + URL 查询同步 + 服务端分页 + `<ConfigProvider locale>` 双语切换 |
| **云端商业后端 (`backend/`)** | **Go 1.26** + **Gin** + **GORM** + **Goose（`embed.FS`）** + `shopspring/decimal` | 严格按 `internal/module/*` 领域契约解耦，配合 AST 静态架构门禁（`arch_gate_test.go`）防越界 |
| **数据库与事务队列** | **PostgreSQL 16+** + **PG 事务任务队列（`FOR UPDATE SKIP LOCKED` / River 语义）** | PG 行锁事务实现「预冻结积分 + 任务入队」同事务原子提交，零幽灵账 |
| **对象存储与缓存边界** | S3 兼容（阿里云 OSS / 腾讯云 COS / Cloudflare R2） | 预签名直传直下；**云备份仅存轻量画布拓扑 JSON/缩略图，云端生成原片 OSS 缓存 30 天供客户端自动落盘**，确保永久版零持续存储负担 |

---

## 3. 商业化计费与多维权益引擎（借鉴 LibTV + Stigg 架构）

> **选型决策**：不引入 Lago / Flexprice 等重型 AGPLv3 外部计费服务，借鉴 **Stigg / Flexprice 的三类权益模型（Boolean / Quota / Rate）** 在 Go + PostgreSQL 中内聚实现；将**「软件会员权益有效期」**与**「云端算力积分赠送期数」**彻底解耦——**支持高客单价的永久会员权益授权（软件功能/BYOK/MCP 零边际成本），但所有套餐的积分赠送严格执行有限期数/有限总额（绝不永久无限赠送积分）**，兼顾买断高现金流与长期算力包复购毛利。

### 3.1 多周期与永久权益授权（权益可永久 · 赠分必有限）

`plans` 表采用**权益时长与赠分期数解耦定义**，每条记录代表一个可独立售卖或发放的订阅规格（如：`试用 26小时`、`月付 30天`、`季付 90天`、`年付 365天`、`永久授权版`）：
1. **权益时长与有限赠分解耦（核心财务护城河）**：
   - **会员权益时长（`duration_unit`）**：支持 `hour`（如 26 小时新客试用）| `day`（30 / 90 / 365 天）| **`lifetime`（软件会员权益永久有效，`subscriptions.expires_at = NULL`，享受永久 BYOK / MCP / 去品牌水印 / 会员模型资格与积分折扣，平台零算力边际成本）**；
   - **积分赠送硬上限（`grant_cycles_limit`）**：无论套餐时长是否为 `lifetime`，**积分赠送期数必须是有限正整数（`NOT NULL`，禁止无限永续送积分）**——例如：月付送 `1` 期、季付分月送 `3` 期、年付分月送 `12` 期、**永久授权版仅开卡一次性送 `initial_grant_credits`（或仅限前 N 期封顶，送完即止，后续使用官方云端 API 需购买积分加油包）**；
   - `is_purchasable`：设为 `false` 时仅通过注册自动发放、兑换码或后台客服开通（如「试用套餐不对外售卖」）。
2. **限量早鸟阶梯价（防超卖 + 防恶意拍下不付占坑）**：
   - 支持配置 `price_fen`（日常原价，如永久授权版 `¥1288`）+ `promo_price_fen`（早鸟特价，如 `¥888`）+ `promo_limit`（限量张数，如前 `10` 张）+ `promo_reserved`（未支付锁单预占数）+ `promo_sold`（已支付成交数）；
   - **防恶客脚本拍单不付锁死名额**：同一用户同时至多允许存在 **1 笔 `pending` 待支付订单**，且订单有效锁定期严格限制为 **15 分钟**；下单时原子校验 `promo_sold + promo_reserved < promo_limit` 并递增 `promo_reserved`，支付成功转入 `promo_sold`，15 分钟超时未付由 River 延迟任务自动关单并释放 `promo_reserved`。

### 3.2 三类标准化权益字典与单客覆盖（Entitlements）

套餐差异化权益统一收敛为强类型 JSONB（`plans.entitlements`），并在 `subscriptions.override_entitlements` 支持客服为单个 VIP 客户做增量覆盖（读取时 `Effective = Merge(plan.entitlements, sub.override_entitlements)`）：

| 权益分类 | JSONB 字段名 | 类型与示例值 | 业务含义与拦截位置 |
| :--- | :--- | :---: | :--- |
| **1. 布尔开关型** | `byok_enabled` | `bool` (`true`) | 是否允许启用自定义模型（Muse / 自有 Key，0 积分） |
| | `mcp_enabled` / `cli_enabled` | `bool` (`true`) | 是否开放客户端本地 `/mcp` 与 `halo` CLI |
| | `watermark_free` | `bool` (`true`) | 免除「哈喽画布品牌展示水印」（**注：法定 AIGC 隐式元数据溯源指纹始终强制保留，详见 §9.1**） |
| **2. 配额上限型** | `max_byok_muse_slots` | `int` (`2/3/8/20/100`) | 客户端可添加的 Muse 渠道/账号池名额上限 |
| | `max_byok_doubao_slots` | `int` (`1/3/8/20/100`) | 客户端可添加的豆包/扩展自定义账号名额上限 |
| | `max_publish_per_platform` | `int` (`1/3/10/50`) | 单平台绑定发布/分发账号数量上限 |
| | `max_devices` | `int` (`1/2/3`) | 同一账号允许同时绑定激活的电脑设备台数 |
| | `max_device_rebinds` | `int` (`0/1/2/3`) | 允许自助换绑旧设备的次数（时长卡按单周期计，永久授权版按每 365 天刷新） |
| | `max_concurrency` | `int` (`1/4/8`) | 官方云端模型同时运行任务的最大并发槽位 |
| | `cloud_sync_mb` | `int` (`512/2048/10240`) | 云端画布工程备份存储空间上限（MB） |
| **3. 费率折扣型** | `model_discount_rate` | `float` (`1.0 ~ 0.85`) | 调用官方云端模型（如 Seedance）的积分结算折扣系数 |

### 3.3 多批次积分 FIFO 消费引擎与跨周期「每 30 天滚动发放」

1. **为什么不能只用一个 `grant_expires_at` 字段？（FIFO 积分批次表 `credit_grants`）**：
   - 真实商业运营中用户会同时持有多种不同有效期的积分：**订阅月度赠分（30 天有效）**、**兑换码/拉新活动赠分（7 天有效）**、**客服故障补偿分（15 天有效）**、**付费加油包积分（永久有效）**。若只存单一过期时间会导致新发短效积分覆盖长效积分。
   - **解决方案**：建立 **`credit_grants`（积分批次明细表）** 作为过期与扣减的权威账本，`credit_wallets` 作为高频读取汇总投影：
     - 每次扣费/预冻结时，在同一事务内按 **`expires_at ASC NULLS LAST`（FIFO 最快过期优先，永久加油包最后扣）** 依次扣减各有效批次的 `remaining_amount`，并将涉及的批次扣减明细写入 `credit_holds.batch_allocations` JSONB；
     - 夜间巡检或惰性结算将 `expires_at <= NOW()` 且 `remaining_amount > 0` 的批次自动清零并写 `expire` 流水，同时每日离线对账校验 `SUM(credit_grants.remaining_amount) == credit_wallets.available`。
2. **季付 / 年付 / 永久授权版如何控制积分发放？（Lazy Grant + River Cron + 有限期数封顶）**：
   - 套餐配置区分 `initial_grant_credits`（开卡首笔一次性赠送，适配 26 小时试用卡或永久授权版一次性开卡礼）与 `cycle_grant_credits` + `grant_cycles_limit`（每 30 天周期发放额度与**最大发放期数封顶**，如月付 `1` 期×1,000、季付 `3` 期×1,500、年付 `12` 期×2,500；永久授权版可配首赠一次性积分且 `grant_cycles_limit = 1` 或有限封顶期数，**达到 `max_grant_cycles` 后将 `next_grant_at` 置为 `NULL` 停止后续赠分，但会员权益永久保留**）。
   - `subscriptions` 维护 `expires_at`（时长卡为确定到期日，永久授权版为 `NULL`）和 **`next_grant_at`（下一期发积分时间指针，发满封顶期数后自动归 `NULL`）**。
   - **触发时机**：① 每日 River 定时巡检扫描 `next_grant_at <= NOW()` 的有效订阅；② **惰性兜底**：用户每次请求 `/api/v1/me/entitlement` 或发起生成时，若发现 `next_grant_at <= NOW()`，立即在同一 PG 行锁事务内先触发结算：
     1. 将该订阅上一期尚未耗尽的 `credit_grants` 批次置为过期清零（写 `expire` 流水）；
     2. 计算最新所处的当前活跃 30 天周期窗口（若用户离线数月回归，直接推进 `next_grant_at` 至当前最新周期，**只发当期 1 份积分，不叠加囤积历史过期月份积分**）；
     3. 新建一条 30 天有效期的 `credit_grants` 批次充入 `cycle_grant_credits`（写 `grant` 流水）。

### 3.4 订阅生命周期：到期续费（禁提前叠加）与补差价重置升级状态机

为每个套餐赋予严格递增的等级权重 `plans.tier_level`（例如：`free = 0`、`trial_26h = 10`、`monthly = 20`、`quarterly = 30`、`yearly = 40`、`lifetime = 99`）。系统严格遵循**「同一时刻至多只有 1 条 `active` 订阅，有效期内禁止同档提前叠加购买，到期后再续新单；有效期内仅开放向更高档（最高至永久权益版）补差价升级并立即重置周期」**的极简防白嫖原则：

```mermaid
stateDiagram-v2
    [*] --> Free : "注册默认基础态 (tier=0)"
    Free --> Trial : "激活 26h 试用卡 (实付=0)"
    Free --> Active : "购买月/季/年或永久授权版"
    Trial --> Active : "试用升正式卡 (抵扣=0，全价重置新周期)"
    Trial --> Expired : "26h 到期未购卡"
    Active --> Upgraded : "有效期内跨档补差价升级 (旧单归档 & 旧残余赠分折现清零)"
    Upgraded --> Active : "新权益与首期赠分立即生效 (永久版权益永不过期，赠分按有限期数封顶)"
    Active --> Expired : "expires_at 到期 (永久授权版 expires_at=NULL 永不触发)"
    Expired --> Free : "清零残余赠送桶，保留永久桶与画布工程"
    Free --> Active : "到期后用户重新购买续费 (全新独立订单与周期)"
```

1. **同档续费：有效期内不开放提前叠加，到期后按新单续费（零排队复杂度、零囤卡与退单混账漏洞）**：
   - 当用户已持有某档有效 `active` 订阅时，**有效期内禁止重复购买同档套餐**（下单接口返回 `SUBSCRIPTION_ALREADY_ACTIVE`），无需维护任何 `scheduled` 排队状态；时长卡用户待到期后直接重购开启新周期，永久授权版或算力中途不够用的用户直接购买永久有效的「积分加油包」（或向更高档升级）。
   - **数据库级有限期数硬上限锁（彻底杜绝无限送积分与超发）**：**所有套餐（包括 `lifetime` 永久授权版）的 `max_grant_cycles` 均为 `NOT NULL` 有限整数**，配合 PostgreSQL `CHECK (granted_cycles <= max_grant_cycles)` 硬约束——物理保证任何订阅最多只发设定期数的积分，绝无永续倒贴算力的风险。
2. **跨档升级：分段公平防白嫖补差价公式 + 在途冻结隔离 + 立即重置到期时间**：
   - **分段公平防白嫖抵扣公式（兼顾月卡防刷与季/年卡未发期数公平保护）**：
     - 仅付费周期卡（`paid_amount_fen > 0 AND max_grant_cycles > 0`）参与残值折抵（免费/试用单折抵为 `0`，最高档 `lifetime` 无需向上折抵）。设旧订阅总期数为 $N = \text{max\_grant\_cycles}$（月卡 $N=1$，季卡 $N=3$，年卡 $N=12$），单期实付均价为 $P_{\text{cycle}} = \text{paid\_amount\_fen} / N$，尚未发放的完整期数为 $N_{\text{unissued}} = N - \text{granted\_cycles}$：
     - **未发放完整期数全额保留**，**当前当期按「当期剩余时间比」与「当期可用未冻结赠分比」取 `MIN`**：
       $$\text{可抵扣残值} = P_{\text{cycle}} \times \left[ N_{\text{unissued}} + \min\left(\frac{\text{当期剩余秒数}}{\text{当期总秒数}},\ \frac{\text{当期可用未冻结赠分}}{\text{当期发放赠分}}\right) \right]$$
     - *效果验算*：① 月卡（$N=1$）首日刷光积分升级，抵扣为 `¥0`，杜绝白嫖；② 季卡 `¥129`（$N=3$，单期 `¥43`）首周刷光第 1 个月积分升级年卡，第 1 期残值为 `¥0`，但尚未发放的第 2、3 期（`¥86`）一分不少全额抵扣，既防刷又零客诉！
   - **在途冻结任务（`frozen`）回流隔离（防并发锁分套利漏洞）**：
     - 折算分子严格只取当期可用未冻结余额（**在途 `frozen` 一律视为已占用不予折现**）；
     - `credit_holds` 记录关联的 `source_subscription_id`：若旧订阅已因升级归档（`upgraded`）或到期（`expired`），此后旧任务上游报错触发 `Release` 时，**仅原路退回 `topup` 永久桶部分，旧订阅名下的 `grant` 赠分直接核销为 `expired_release` 不再回流新周期可用池**，彻底堵死“先发 10 个任务锁住旧积分 → 点升级 → 任务失败退回白赚双倍积分”的漏洞。
   - **立即重置新周期与有限赠分**：支付补差价成功后，旧 `active` 单归档为 `upgraded`，旧订阅未过期 `credit_grants` 批次写 `upgrade_reset` 清零；**时长卡自升级成功时刻起重新计算完整新周期（`expires_at = NOW() + new_plan.duration`），升级至永久授权版（`lifetime`）则置 `expires_at = NULL`（软件会员权益终身有效）**；高阶权益、全新换绑次数与新套餐首笔赠分（`initial_grant_credits` 及 `grant_cycles_limit > 0` 时的首期 `cycle_grant_credits`）立即生效，若 `granted_cycles < max_grant_cycles` 则置 `next_grant_at = NOW() + 30d`，否则置 `NULL` 封顶止发。
   - **收银台实时询价公示**：提供 `POST /api/v1/billing/upgrade-quote` 接口，扫码前明确公示原价、旧卡折抵明细、实付补差价、升级后新到期时间及立得积分。
3. **防反向误购拦截（`new.tier_level < current.tier_level`）**：
   - 高档套餐有效期内禁止反向购买低档套餐（返回 `SUBSCRIPTION_ALREADY_HIGHER_TIER`），待当前高档到期后再按需购买。
4. **到期自然回退（`NOW() >= expires_at`）**：
   - 状态转为 `expired`，残余赠送桶清零并回退 `free` 档，**充值永久桶（`topup_available`）及所有画布工程 100% 保留**，此时所有套餐重新开放原价购买。

### 3.5 积分冻结 - 实扣 - 退还状态机（Hold -> Capture / Release）

视频生成任务耗时 30 秒～5 分钟且存在上游失败率，必须通过 **预冻结（Hold）+ 事务队列（River）** 保证绝对账实一致：

```mermaid
sequenceDiagram
    autonumber
    actor User as 客户端 / MCP / CLI
    participant API as Go API 服务
    participant PG as PostgreSQL (GORM 事务 + River)
    participant Worker as Go River Worker
    participant AI as 上游模型厂商 (如 Seedance)

    User->>API: POST /api/v1/generations (含 Idempotency-Key & 模型参数)
    API->>API: 按 model_catalog.pricing_rule 计算预估积分 cost
    API->>PG: BEGIN TRANSACTION
    PG->>PG: SELECT * FROM credit_wallets WHERE user_id=? FOR UPDATE
    alt 余额不足 (grant + topup < cost)
        PG-->>API: ROLLBACK
        API-->>User: HTTP 402 积分不足
    else 余额充足
        PG->>PG: 优先冻结 grant，不足部分冻结 topup
        PG->>PG: 插入 credit_holds (PENDING) & generation_tasks (QUEUED)
        PG->>PG: River 同事务 Insert 异步任务 Job
        PG-->>API: COMMIT
        API-->>User: 202 Accepted (返回 task_id & hold_id)
    end

    Worker->>PG: 拉取 River Job，更新任务状态为 RUNNING
    Worker->>AI: 提交生图/生视频任务并轮询/接收回调

    alt 生成成功
        AI-->>Worker: 返回媒体文件并转存至 OSS / 提取元信息
        Worker->>PG: BEGIN TRANSACTION
        PG->>PG: credit_holds 状态 -> CAPTURED，扣减 frozen_credits
        PG->>PG: 写入 credit_ledger 不可变流水 (CAPTURE)
        PG->>PG: 更新 generation_tasks -> SUCCEEDED (含真实结果 URL)
        PG-->>Worker: COMMIT
    else 上游失败 / 内容违规拦截 / 超时
        AI-->>Worker: 返回错误或超时
        Worker->>PG: BEGIN TRANSACTION
        PG->>PG: credit_holds 状态 -> RELEASED，按原比例退回 grant / topup 余额
        PG->>PG: 写入 credit_ledger 不可变流水 (RELEASE)
        PG->>PG: 更新 generation_tasks -> FAILED (附错误码与原因)
        PG-->>Worker: COMMIT
    end
```

### 3.6 设备机器码绑定、自助换绑与 Ed25519 权益票据（防共享拼车）

由于高阶会员拥有 BYOK 零积分直连与本地 `/mcp` 权益，为防止闲鱼/工作室买 1 张年卡共享给数十台电脑，结合 Ed25519 离线验签实现硬核且体验友好的设备管控：

1. **设备指纹上报**：Electron 客户端基于系统硬件 UUID 与安装特征单向哈希生成不可逆的 `device_fingerprint`，登录与请求 `/api/v1/me/entitlement` 时携带 `{ device_fingerprint, device_name, platform }`。
2. **绑定与超限拦截**：
   - 若该设备已在 `user_devices`（`is_active = true`）列表中：更新 `last_seen_at` 并签发**绑定该 `device_fingerprint`** 的 Ed25519 短期权益票据（`entitlement_jwt`，默认 48 小时有效，每 6 小时静默续期）；
   - 若为新设备且当前在绑设备数 `< effective.max_devices`：自动插入绑定并签发票据；
   - 若已达 `max_devices` 上限：拒绝签发票据，返回错误码 `DEVICE_LIMIT_REACHED` 以及当前已绑设备清单和剩余换绑次数（`effective.max_device_rebinds - sub.rebind_used_count`）。
3. **自助换绑事务**：用户在客户端弹窗勾选要踢掉的旧电脑并调用 `POST /api/v1/me/devices/rebind`，Go 后端在 PG 事务内校验剩余换绑次数 `> 0` -> 原子递增 `rebind_used_count` -> 停用旧设备并写入 `device_rebind_logs` -> 激活新设备并立即签发新票据。
4. **客户端主进程验签**：Electron 主进程内置 Ed25519 公钥，校验票据签名、过期时间、**本机 `device_fingerprint` 一致性**以及各项配额（如添加 Muse/豆包 BYOK 账号时严格校验不超过票据内的 `max_byok_muse_slots` / `max_byok_doubao_slots`）。

### 3.7 商业风控与增长必备模块（防接码薅试用、兑换码卡密、退款倒扣与开票合规）

1. **新客免费试用防接码黑产铁三角（`trial_device_claims`）**：
   - 若仅凭注册就送 26 小时试用与体验积分，极易被接码平台批量刷爆上游视频 API 额度。
   - **三重防线**：① 注册/领试用强制**实名手机号短信验证 + 行为验证码**；② 建立 **`trial_device_claims`（硬件指纹唯一试用锁表）**——**同一台物理电脑 `device_fingerprint` 终身仅限领取 1 次免费试用与新客体验分**，同机换号登录不再重复发放；③ 同 IP /24 网段 24 小时试用激活频控，且试用态 `tier_level = 10` 禁止调用高成本旗舰规格（如 1080p Pro）。
2. **兑换码 / 卡密系统（`redeem_codes`，覆盖淘宝/小红书发卡、B 端团购与推广补偿）**：
   - 支持生成**单次唯一卡密**（电商自动发货、大客户采购）与**限量通用活动码**（KOL 推广，单账号限兑 1 次）；可绑定「开通指定套餐」或「发放指定有效期积分批次」。
   - 核销接口按用户与 IP 严格限流（防暴力穷举），PG 行锁幂等核销；若用户已有更高档有效套餐则禁止覆盖兑换并友好提示。
3. **支付幂等、恶意拒付（Chargeback）倒扣追回与协议留痕**：
   - `credit_ledger` 建立 `(ref_type, ref_id, tx_type, bucket)` 唯一幂等约束，防止支付渠道重复 Webhook 双倍入账；
   - 订单表记录下单勾选的《会员及虚拟算力服务协议》版本号 `tos_version`（明确声明虚拟算力消耗后不退）；若发生渠道争议拒付或客服后台特殊退款，执行 `clawback` 倒扣该单剩余积分与订阅，已消耗导致负差额时自动冻结账号生成权限并保留完整 IP/设备/任务审计证据链。
4. **单次周期购买 vs 连续包月签约解耦 & 电子发票闭环**：
   - 首期默认采用合规风险最低的**单次周期扫码购买（到期不自动扣款）**；同时表结构预留 `billing_agreements` 委托代扣协议概念，后续接入支付宝/微信连续包月时严格落实“扣款前 5 日提醒 + 端内一键解约 + 扣款失败重试降级”；
   - 内置 `invoice_requests`（电子发票申请表），支持企业/个人用户对已支付且未退款订单自助提交普票/专票抬头，财务后台上传电子发票 PDF 回传用户下载。

---

## 4. 双轨模型路由架构（官方云端 + 用户自定义 BYOK）

### 4.1 轨道 A：官方云端模型网关（Go 后端托管，消耗积分）

Go 后端通过统一抽象接口屏蔽各大正规商用厂商协议差异：

```go
type ModelProvider interface {
    Code() string // e.g. "volc_seedance", "kling", "openai_compat", "flux", "fish_tts"
    Submit(ctx context.Context, req *UnifiedGenRequest) (*ProviderSubmitResult, error)
    Poll(ctx context.Context, upstreamTaskID string) (*ProviderPollResult, error)
}
```

- **首批对接计划**：
  - **视频生成**：火山方舟 / 即梦（**Seedance 1.0 / 1.5 Pro / Lite**，支持文生视频、图生视频、首尾帧）、可灵（Kling）、Vidu / MiniMax Hailuo。
  - **图像生成**：Seedream、Flux Pro / Kontext、GPT Image / Nano-Banana 兼容通道。
  - **音频与文本**：Fish Audio / MiniMax TTS（配音与声音复刻）、云端 Whisper / SenseVoice（ASR 语音转写）、DeepSeek / 豆包 / Claude / GPT（文本与分镜脚本生成）。
- **动态定价规则（`pricing_rule` JSONB）**：支持按固定单次、按分辨率×时长、按 Token/字符数计费。例如 Seedance 视频模型规则示例：
  ```json
  {
    "mode": "matrix",
    "base_credits": 10,
    "rules": [
      { "resolution": "720p", "duration_sec": 5, "credits": 20, "upstream_cost_fen": 120 },
      { "resolution": "720p", "duration_sec": 10, "credits": 40, "upstream_cost_fen": 240 },
      { "resolution": "1080p", "duration_sec": 5, "credits": 35, "upstream_cost_fen": 200 },
      { "resolution": "1080p", "duration_sec": 10, "credits": 70, "upstream_cost_fen": 400 }
    ]
  }
  ```
- **按订阅等级开放模型与规格（「会员专属模型」门禁）**：
  - `model_catalog` 支持两级订阅门禁：
    1. **模型级门禁**：通过 `min_tier_level`（最低套餐等级，如 `20` 代表仅正式付费月/季/年会员可用，免费与试用不可用）与 `allowed_plan_codes`（白名单数组，空数组 `[]` 表示不限具体编码）；
    2. **规格级门禁**：在 `capabilities` JSONB 中可对特定高成本规格设门槛（例如 `720p` 全员可用，而 `1080p` / `10s` / `首尾帧 Pro` 要求 `min_tier_level >= 20`）。
  - 客户端拉取 `/api/v1/models` 时，对未达标模型仍返回条目并标记 `locked_by_tier: true` 与 `required_tier_level`（方便前端展示 `👑 会员专属` 引导转化）；Go 网关在 `POST /api/v1/generations` 提交时强校验用户当前有效 `tier_level`，越权直接返回 `403 MODEL_TIER_REQUIRED`。
- **安全与合规**：所有上游 Master API Key 仅存在 Go 后端（数据库加密存储或 KMS 托管）；生成提交前与结果回传后均经过统一内容安全审核钩子（`ModerationHook`），违规直接拦截并释放冻结积分。

### 4.2 轨道 B：用户自定义渠道 BYOK 与 `modelPlugin` 脚本化插件体系（0 积分）

当用户拥有对应套餐权益（`entitlements.byok_enabled == true`）时，可在配置中心添加自己的模型渠道，由 **Electron 主进程直连**（不经过我方云服务器，不消耗平台积分）：

- **核心杀手锏：JS 脚本化模型插件（`modelPlugin`）**：
  - 吸收 `infinite-canvas` 最受好评的设计：除标准 OpenAI 兼容协议外，每个自定义/预设模型均支持绑定一段轻量 **JS 请求与轮询适配脚本**（客户端设置页内置 **CodeMirror 脚本编辑器**，主进程在受控 VM 沙盒中执行）。
  - 沙盒注入标准上下文变量：`{ prompt, images, videos, audios, messages, params, model, baseUrl, apiKey, systemPrompt, http }`（其中多图参考自动注入 `Image 1 / Image 2` 编号提示词前缀；参考视频超过限制时自动经本地 `ffmpeg` 轻量压缩）。
  - **价值**：上游任何新模型（如新一代 Seedance、可灵、万相、海螺）发布当天，无需等待客户端发版，30 行脚本即可完成首尾帧、多图参考和异步任务轮询适配。
- **开箱内置的一键预设模板库**：
  - **Muse 生态兼容**：`Muse (muse2api)`（参考 [`czg86389-hub/muse2api`](https://github.com/czg86389-hub/muse2api)）与 `Muse Video (museAPI-video)`（参考 [`LIUFelix2004/museAPI-video`](https://github.com/LIUFelix2004/museAPI-video)）。
  - **主流视频/图像/语音厂商直连预设**：火山方舟（`Seedance 1.0/2.0/2.5`、`Seedream`）、可灵（`Kling v2.5 Turbo`）、`Vidu Q1/Q2`、阿里百炼（`万相 Wan 2.6~3.0`）、海螺 MiniMax（`MiniMax-H3`、`Hailuo-2.3`、`Speech-2.8`）、`Flux Kontext/Pro`、`GPT Image 2`、Google `Nano-Banana`、硅基流动 `SiliconFlow`、`DeepSeek / Qwen / GLM / Kimi`、本地 `Ollama`。
- **合规隔离边界**：我方云端后端**绝不托管**任何第三方网页逆向账号池；用户自建或接入 `muse2api` / `museAPI-video` 仅从用户本地网络直连，API Key 仅加密保存在用户本机 Electron `safeStorage` 中。

### 4.3 语音（ASR / TTS）与视觉辅助模型双轨策略

针对原版包体积膨胀（捆绑 689 MB 双语音模型 + 数 GB 本地声音复刻分卷）与创作者真实高频需求，采用**「云端零门槛默认 + 本地零积分按需扩展」**策略：

| 能力模块 | 默认方案（官方云端通道 · 零显卡门槛） | 可选本地扩展（Pro 会员 · 0 积分消耗） | 核心服务的画布场景 |
| :--- | :--- | :--- | :--- |
| **语音转文字 (ASR)** | Go 后端对接云端 SenseVoice / Whisper API（按秒扣极少积分或会员限免） | 客户端设置页支持一键按需下载 **`SenseVoiceSmall`**（`sherpa-onnx` INT8 ONNX，仅 `228 MB`，CPU 毫秒级识别） | 麦克风实时语音输入提示词；导入参考视频后提取口播台词与时间轴 |
| **配音与声音复刻 (TTS)** | Go 后端对接 **MiniMax Speech 2.8 / Fish Audio / 火山声音复刻**（支持保存「我的声音」参考样本） | 支持通过 BYOK 接入用户本机或局域网部署的 **`Qwen3-TTS`** 服务 | 分镜旁白配音；录 5~10 秒个人声音样本实现全片个人音色口播 |
| **人脸构图锚点检测** | **直接随客户端内置** `OpenCV YuNet`（`face_detection_yunet_2023mar.onnx`，仅 **`227 KB`**） | 本机 CPU 直接推理（毫秒级，不占安装包体积） | 「一键拆段复刻」时检测原片人物面部坐标与景别，防止抽帧裁脸或复刻跑偏 |

---

## 5. PostgreSQL 数据库设计（Goose 迁移规范）

> **工程铁律**：  
> 1. 所有表结构变更严格通过 `backend/internal/pkg/database/migrations/*.sql` 中的 **Goose 迁移脚本**管理（`embed.FS` 嵌入二进制并附带 `migrations_test.go` 校验），**严禁启用 GORM `AutoMigrate`**。  
> 2. 涉及钱包与订单的写操作必须在 `gorm.DB.Transaction(...)` 中使用 `clause.Locking{Strength: "UPDATE"}` 加行锁。

### 5.1 核心实体关系图（ER Diagram）

```mermaid
erDiagram
    users ||--o{ subscriptions : "拥有"
    plans ||--o{ subscriptions : "定义权益"
    users ||--o{ user_devices : "绑定设备"
    users ||--|| credit_wallets : "拥有双桶钱包"
    users ||--o{ orders : "下单支付"
    users ||--o{ credit_holds : "预冻结"
    users ||--o{ credit_ledger : "账本流水"
    users ||--o{ generation_tasks : "发起云端任务"
    model_catalog ||--o{ generation_tasks : "使用模型"
    provider_accounts ||--o{ model_catalog : "关联上游渠道"
    users ||--o{ cloud_projects : "云备份画布"

    users {
        uuid id PK
        string phone_or_email UK
        string nickname
        string status
    }
    plans {
        uuid id PK
        string code UK
        string duration_unit
        int duration_value
        int price_fen
        int promo_price_fen
        bigint cycle_grant_credits
        jsonb entitlements
    }
    user_devices {
        uuid id PK
        uuid user_id FK
        string device_fingerprint
        string device_name
        boolean is_active
    }
    credit_wallets {
        uuid user_id PK
        bigint grant_available
        bigint grant_frozen
        bigint topup_available
        bigint topup_frozen
        timestamp grant_expires_at
    }
    credit_holds {
        uuid id PK
        uuid user_id FK
        uuid task_id UK
        bigint grant_amount
        bigint topup_amount
        string status
    }
    credit_ledger {
        bigserial id PK
        uuid user_id FK
        string tx_type
        string bucket
        bigint delta
        string ref_id
    }
    model_catalog {
        uuid id PK
        string model_key UK
        string media_type
        uuid provider_account_id FK
        jsonb pricing_rule
        boolean is_active
    }
    generation_tasks {
        uuid id PK
        uuid user_id FK
        string model_key
        string status
        bigint frozen_credits
        string upstream_task_id
        jsonb result_payload
    }
```

### 5.2 核心表结构 SQL 草案（Goose Migration `001_init.sql`）

```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. 用户表
CREATE TABLE users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email            VARCHAR(255) UNIQUE,
    phone            VARCHAR(32) UNIQUE,
    password_hash    VARCHAR(255),
    nickname         VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url       TEXT NOT NULL DEFAULT '',
    preferred_locale VARCHAR(16) NOT NULL DEFAULT 'zh-CN', -- zh-CN | en-US ...
    status           VARCHAR(16) NOT NULL DEFAULT 'active', -- active | banned
    last_login_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. 订阅套餐配置表（解耦权益有效期与有限积分发放期数：权益可设 lifetime 永久授权，但赠分期数强制有限封顶）
CREATE TABLE plans (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                   VARCHAR(32) UNIQUE NOT NULL, -- free | trial_26h | monthly | quarterly | yearly | lifetime
    tier_level             INTEGER NOT NULL DEFAULT 0,  -- 等级权重: 0(免费) < 10(试用) < 20(月) < 30(季) < 40(年) < 99(永久授权)
    name                   VARCHAR(64) NOT NULL,        -- 默认中文名（如：月付 / 季付 / 年付 / 永久授权）
    name_i18n              JSONB NOT NULL DEFAULT '{}'::jsonb,
    description            TEXT NOT NULL DEFAULT '',
    description_i18n       JSONB NOT NULL DEFAULT '{}'::jsonb,
    duration_unit          VARCHAR(16) NOT NULL DEFAULT 'day' CHECK (duration_unit IN ('hour', 'day', 'lifetime')),
    duration_value         INTEGER NOT NULL DEFAULT 30 CHECK (duration_unit = 'lifetime' OR duration_value > 0), -- 26(h) | 30/90/365(d) | 0(永久权益)
    is_purchasable         BOOLEAN NOT NULL DEFAULT TRUE,      -- 试用卡设为 FALSE（不对外售卖）
    price_fen              INTEGER NOT NULL DEFAULT 0,         -- 日常原价（分），如永久授权 128800
    promo_price_fen        INTEGER,                            -- 早鸟特惠价（分），如 88800
    promo_limit            INTEGER NOT NULL DEFAULT 0,         -- 早鸟限量张数（如前 10 张，0 表示不启用）
    promo_reserved         INTEGER NOT NULL DEFAULT 0,         -- 待支付订单预占张数（15 分钟超时自动释放）
    promo_sold             INTEGER NOT NULL DEFAULT 0,         -- 已支付早鸟张数（行锁原子递增）
    initial_grant_credits     BIGINT NOT NULL DEFAULT 0,          -- 开卡一次性赠送积分（适用试用卡 / 永久授权版一次性开卡赠分）
    initial_grant_valid_days  INTEGER NOT NULL DEFAULT 30 CHECK (initial_grant_valid_days > 0), -- 首赠积分有效天数（如试用 2 天 / 永久版开卡礼 90~365 天）
    cycle_grant_credits       BIGINT NOT NULL DEFAULT 0,          -- 每 30 天滚动发放的周期赠送积分（仅在 grant_cycles_limit 期数内发放）
    grant_cycles_limit        INTEGER NOT NULL DEFAULT 1 CHECK (grant_cycles_limit >= 0), -- 强制有限的周期赠分上限（月=1,季=3,年=12,永久仅首赠则=0或有限N期，绝不无限）
    entitlements           JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- 示例: {"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_byok_muse_slots":20,"max_byok_doubao_slots":20,"max_publish_per_platform":10,"max_devices":2,"max_device_rebinds":3,"max_concurrency":4,"cloud_sync_mb":2048,"model_discount_rate":0.85}
    sort_order             INTEGER NOT NULL DEFAULT 0,
    is_recommended         BOOLEAN NOT NULL DEFAULT FALSE,
    is_active              BOOLEAN NOT NULL DEFAULT TRUE,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. 积分加油包配置表（后台动态可配，支持购买等级门禁与多语言）
CREATE TABLE credit_packs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            VARCHAR(32) UNIQUE NOT NULL,
    name            VARCHAR(64) NOT NULL,
    name_i18n       JSONB NOT NULL DEFAULT '{}'::jsonb,
    credits         BIGINT NOT NULL,
    bonus_credits   BIGINT NOT NULL DEFAULT 0,
    price_fen       INTEGER NOT NULL,
    min_tier_level  INTEGER NOT NULL DEFAULT 0, -- 最低可购等级（0=全员可购破冰，>=20=仅限正式/永久会员增购）
    sort_order      INTEGER NOT NULL DEFAULT 0,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. 用户订阅记录表（同一用户至多 1 条 active 订阅；expires_at=NULL 代表软件权益永久，但 max_grant_cycles 强制有限封顶）
CREATE TABLE subscriptions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id               UUID NOT NULL REFERENCES users(id),
    plan_id               UUID NOT NULL REFERENCES plans(id),
    order_id              UUID,                 -- 关联支付订单 ID
    paid_amount_fen       INTEGER NOT NULL DEFAULT 0, -- 该单实际支付金额（用于跨档升级计算可抵扣残值）
    source                VARCHAR(24) NOT NULL DEFAULT 'order', -- order | trial | redeem | admin
    status                VARCHAR(16) NOT NULL DEFAULT 'active', -- active | upgraded | expired | cancelled
    upgraded_to_id        UUID REFERENCES subscriptions(id),     -- 跨档升级时指向新激活的高阶订阅记录
    started_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at            TIMESTAMPTZ,          -- NULL 代表软件会员权益永久有效（lifetime）
    next_grant_at         TIMESTAMPTZ,          -- 下一期滚动发分指针（发满 max_grant_cycles 后置为 NULL，绝不无限发分）
    max_grant_cycles      INTEGER NOT NULL DEFAULT 1 CHECK (max_grant_cycles >= 0), -- 强制有限的周期赠分上限（绝不允许 NULL 无限期）
    granted_cycles        INTEGER NOT NULL DEFAULT 0 CHECK (granted_cycles >= 0),   -- 已发周期积分计数器
    total_granted_credits BIGINT NOT NULL DEFAULT 0,  -- 当前当期已发放赠送积分基数（用于算剩余积分比）
    rebind_used_count     INTEGER NOT NULL DEFAULT 0, -- 当前周期已使用的设备换绑次数
    rebind_reset_at       TIMESTAMPTZ,                -- 永久授权版每 365 天自动重置 rebind_used_count 的时间点
    override_entitlements JSONB NOT NULL DEFAULT '{}'::jsonb, -- 客服为 VIP 单独覆盖的配额/开关
    auto_renew            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_subscriptions_grant_cycles CHECK (granted_cycles <= max_grant_cycles)
);
CREATE UNIQUE INDEX idx_subscriptions_single_active ON subscriptions(user_id) WHERE status = 'active';
CREATE INDEX idx_subscriptions_user_status ON subscriptions(user_id, status);
CREATE INDEX idx_subscriptions_next_grant ON subscriptions(status, next_grant_at) WHERE status = 'active';

-- 4.1 用户绑定设备与换绑审计表（防多设备违规共享）
CREATE TABLE user_devices (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id),
    device_fingerprint VARCHAR(128) NOT NULL,
    device_name        VARCHAR(128) NOT NULL DEFAULT '',
    platform           VARCHAR(32) NOT NULL DEFAULT '', -- win32 | darwin
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    bound_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    unbound_at         TIMESTAMPTZ,
    UNIQUE(user_id, device_fingerprint)
);
CREATE INDEX idx_user_devices_active ON user_devices(user_id, is_active);

CREATE TABLE device_rebind_logs (
    id                     BIGSERIAL PRIMARY KEY,
    user_id                UUID NOT NULL REFERENCES users(id),
    subscription_id        UUID REFERENCES subscriptions(id),
    old_device_fingerprint VARCHAR(128) NOT NULL,
    new_device_fingerprint VARCHAR(128) NOT NULL,
    operator_type          VARCHAR(16) NOT NULL DEFAULT 'user', -- user | admin
    remark                 TEXT NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. 支付订单表（含 15 分钟早鸟锁单过期、协议版本留痕与单待付单限制）
CREATE TABLE orders (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_no        VARCHAR(64) UNIQUE NOT NULL,
    user_id         UUID NOT NULL REFERENCES users(id),
    order_type      VARCHAR(24) NOT NULL, -- subscription | subscription_upgrade | credit_pack
    target_id       UUID NOT NULL,        -- plan_id 或 credit_pack_id
    original_fen    INTEGER NOT NULL DEFAULT 0, -- 原价（分）
    discount_fen    INTEGER NOT NULL DEFAULT 0, -- 早鸟或升级残值折抵金额（分）
    amount_fen      INTEGER NOT NULL,           -- 实际应付金额（分）
    is_promo_locked BOOLEAN NOT NULL DEFAULT FALSE, -- 是否预占了早鸟名额
    tos_version     VARCHAR(32) NOT NULL DEFAULT 'v1.0', -- 用户下单确认的服务协议版本号
    pay_channel     VARCHAR(24) NOT NULL, -- wechat | alipay | stripe | manual
    trade_no        VARCHAR(128) NOT NULL DEFAULT '',
    status          VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending | paid | closed | refunded | disputed
    expires_at      TIMESTAMPTZ NOT NULL, -- 默认 NOW() + 15min，超时自动关单释放早鸟预占
    paid_at         TIMESTAMPTZ,
    refunded_at     TIMESTAMPTZ,
    raw_callback    JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_orders_user_created ON orders(user_id, created_at DESC);
CREATE UNIQUE INDEX idx_orders_single_pending ON orders(user_id) WHERE status = 'pending';

-- 6. 用户双桶积分钱包汇总表（高频读投影，与 credit_grants 强一致同步）
CREATE TABLE credit_wallets (
    user_id             UUID PRIMARY KEY REFERENCES users(id),
    grant_available     BIGINT NOT NULL DEFAULT 0 CHECK (grant_available >= 0),
    grant_frozen        BIGINT NOT NULL DEFAULT 0 CHECK (grant_frozen >= 0),
    nearest_expires_at  TIMESTAMPTZ,
    topup_available     BIGINT NOT NULL DEFAULT 0 CHECK (topup_available >= 0),
    topup_frozen        BIGINT NOT NULL DEFAULT 0 CHECK (topup_frozen >= 0),
    debt_credits        BIGINT NOT NULL DEFAULT 0 CHECK (debt_credits >= 0), -- 恶意退款/拒付倒扣欠账额（>0 时冻结生成）
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6.1 积分批次明细表（支撑订阅月赠/活动码/客服补偿/永久充值多有效期 FIFO 先进先出消费）
CREATE TABLE credit_grants (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id),
    bucket              VARCHAR(16) NOT NULL, -- grant | topup
    source_type         VARCHAR(24) NOT NULL, -- subscription | order | redeem | admin
    source_id           VARCHAR(64) NOT NULL, -- 关联 subscription_id / order_id / redeem_id
    initial_amount      BIGINT NOT NULL CHECK (initial_amount > 0),
    remaining_amount    BIGINT NOT NULL CHECK (remaining_amount >= 0),
    frozen_amount       BIGINT NOT NULL DEFAULT 0 CHECK (frozen_amount >= 0),
    expires_at          TIMESTAMPTZ,          -- NULL 代表永久有效（FIFO 按 expires_at ASC NULLS LAST 扣减）
    status              VARCHAR(16) NOT NULL DEFAULT 'active', -- active | exhausted | expired | reset
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_credit_grants_fifo ON credit_grants(user_id, status, expires_at ASC NULLS LAST) WHERE status = 'active';

-- 7. 积分预冻结记录表（绑定来源订阅与批次分配，防升级/过期后在途失败任务非法回流旧赠分）
CREATE TABLE credit_holds (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                UUID NOT NULL REFERENCES users(id),
    task_id                UUID UNIQUE NOT NULL,
    source_subscription_id UUID REFERENCES subscriptions(id),
    grant_amount           BIGINT NOT NULL DEFAULT 0,
    topup_amount           BIGINT NOT NULL DEFAULT 0,
    batch_allocations      JSONB NOT NULL DEFAULT '[]'::jsonb, -- [{"grant_id":"...","bucket":"grant","amount":40}]
    status                 VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending | captured | released
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at            TIMESTAMPTZ
);
CREATE INDEX idx_credit_holds_user_status ON credit_holds(user_id, status);

-- 8. 不可变积分账本流水表（带业务幂等唯一索引防重复入账）
CREATE TABLE credit_ledger (
    id              BIGSERIAL PRIMARY KEY,
    idempotency_key VARCHAR(128) UNIQUE NOT NULL, -- 如 "order:<id>:topup" 或 "task:<id>:capture:grant"
    user_id         UUID NOT NULL REFERENCES users(id),
    tx_type         VARCHAR(24) NOT NULL, -- grant | expire | upgrade_reset | topup | hold | capture | release | expired_release | clawback | admin_adjust
    bucket          VARCHAR(16) NOT NULL, -- grant | topup
    delta           BIGINT NOT NULL,      -- 正数入账，负数出账
    balance_after   BIGINT NOT NULL,
    ref_type        VARCHAR(32) NOT NULL DEFAULT '', -- order | task | subscription | redeem | admin
    ref_id          VARCHAR(64) NOT NULL DEFAULT '',
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_credit_ledger_user_created ON credit_ledger(user_id, created_at DESC);

-- 8.1 硬件指纹唯一试用锁表（防接码平台批量注册刷免费试用积分）
CREATE TABLE trial_device_claims (
    device_fingerprint VARCHAR(128) PRIMARY KEY,
    first_user_id      UUID NOT NULL REFERENCES users(id),
    claimed_ip         VARCHAR(64) NOT NULL DEFAULT '',
    claimed_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 8.2 兑换码 / 卡密与核销记录表（支撑电商发卡、企业团购与活动推广）
CREATE TABLE redeem_codes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_no          VARCHAR(64) NOT NULL,
    code_hash         VARCHAR(128) UNIQUE NOT NULL, -- SHA-256 哈希存储防拖库泄露明文卡密
    code_masked       VARCHAR(32) NOT NULL,         -- 脱敏展示如 HALO-****-8F2A
    reward_type       VARCHAR(24) NOT NULL,         -- plan | credits
    plan_id           UUID REFERENCES plans(id),
    credits_amount    BIGINT NOT NULL DEFAULT 0,
    credits_valid_days INTEGER,                     -- NULL 为永久，非空如 7/15/30 天
    max_uses          INTEGER NOT NULL DEFAULT 1,   -- 1 为单次卡密，>1 为限量通用活动码
    used_count        INTEGER NOT NULL DEFAULT 0,
    expires_at        TIMESTAMPTZ,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_redeem_codes_batch ON redeem_codes(batch_no);

CREATE TABLE redeem_records (
    id             BIGSERIAL PRIMARY KEY,
    redeem_code_id UUID NOT NULL REFERENCES redeem_codes(id),
    user_id        UUID NOT NULL REFERENCES users(id),
    redeemed_ip    VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(redeem_code_id, user_id) -- 通用活动码同一用户限兑 1 次
);

-- 8.3 电子发票申请表
CREATE TABLE invoice_requests (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id),
    order_id       UUID UNIQUE NOT NULL REFERENCES orders(id),
    invoice_type   VARCHAR(16) NOT NULL DEFAULT 'normal', -- normal(普票) | special(专票)
    title_type     VARCHAR(16) NOT NULL DEFAULT 'company', -- person | company
    buyer_title    VARCHAR(128) NOT NULL,
    buyer_tax_no   VARCHAR(64) NOT NULL DEFAULT '',
    buyer_email    VARCHAR(255) NOT NULL,
    amount_fen     INTEGER NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending | issued | rejected
    invoice_pdf_url TEXT NOT NULL DEFAULT '',
    remark         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    issued_at      TIMESTAMPTZ
);

-- 9. 上游模型供应商密钥池
CREATE TABLE provider_accounts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(64) NOT NULL,
    provider_type       VARCHAR(32) NOT NULL, -- volc_seedance | kling | vidu | openai_compat | fish_tts
    base_url            TEXT NOT NULL,
    encrypted_api_key   TEXT NOT NULL,        -- AES-GCM 服务端加密存储
    extra_config        JSONB NOT NULL DEFAULT '{}'::jsonb,
    weight              INTEGER NOT NULL DEFAULT 100,
    qps_limit           INTEGER NOT NULL DEFAULT 10,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. 官方云端模型与动态定价目录
CREATE TABLE model_catalog (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    model_key           VARCHAR(64) UNIQUE NOT NULL, -- 对客户端暴露的逻辑模型 ID，如 seedance-1.5-pro
    display_name        VARCHAR(128) NOT NULL,
    display_name_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    media_type          VARCHAR(16) NOT NULL,        -- text | image | video | audio | asr
    provider_account_id UUID NOT NULL REFERENCES provider_accounts(id),
    upstream_model_id   VARCHAR(128) NOT NULL,       -- 上游实际参数名
    min_tier_level      INTEGER NOT NULL DEFAULT 0,  -- 最低订阅等级门禁 (如 >=20 为正式付费会员专属模型)
    allowed_plan_codes  JSONB NOT NULL DEFAULT '[]'::jsonb, -- 指定可用套餐编码白名单 ([] 代表按 min_tier_level 放行)
    capabilities        JSONB NOT NULL DEFAULT '{}'::jsonb, -- 支持分辨率、时长、首尾帧及规格级 min_tier_level
    pricing_rule        JSONB NOT NULL DEFAULT '{}'::jsonb, -- 积分定价矩阵与参考成本
    sort_order          INTEGER NOT NULL DEFAULT 0,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11. 云端异步生成任务表
CREATE TABLE generation_tasks (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key     VARCHAR(128) NOT NULL,
    user_id             UUID NOT NULL REFERENCES users(id),
    media_type          VARCHAR(16) NOT NULL,
    model_key           VARCHAR(64) NOT NULL,
    status              VARCHAR(16) NOT NULL DEFAULT 'queued', -- queued | running | succeeded | failed | cancelled
    request_payload     JSONB NOT NULL,
    result_payload      JSONB,
    upstream_task_id    VARCHAR(128) NOT NULL DEFAULT '',
    upstream_raw        JSONB,
    error_code          VARCHAR(64) NOT NULL DEFAULT '',
    error_message       TEXT NOT NULL DEFAULT '',
    estimated_credits   BIGINT NOT NULL DEFAULT 0,
    charged_credits     BIGINT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at         TIMESTAMPTZ,
    UNIQUE(user_id, idempotency_key)
);
CREATE INDEX idx_generation_tasks_user_created ON generation_tasks(user_id, created_at DESC);
CREATE INDEX idx_generation_tasks_status ON generation_tasks(status, created_at);

-- 12. 画布云备份表
CREATE TABLE cloud_projects (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id),
    title           VARCHAR(128) NOT NULL,
    snapshot_oss_key TEXT NOT NULL,
    node_count      INTEGER NOT NULL DEFAULT 0,
    version         INTEGER NOT NULL DEFAULT 1,
    size_bytes      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX idx_cloud_projects_user ON cloud_projects(user_id, updated_at DESC);

-- 13. 后台管理员、审计日志、版本发布与公告
CREATE TABLE admin_users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username        VARCHAR(64) UNIQUE NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    role            VARCHAR(32) NOT NULL DEFAULT 'operator', -- super_admin | operator | finance
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE admin_audit_logs (
    id              BIGSERIAL PRIMARY KEY,
    admin_id        UUID NOT NULL REFERENCES admin_users(id),
    action          VARCHAR(64) NOT NULL,
    target_type     VARCHAR(32) NOT NULL,
    target_id       VARCHAR(64) NOT NULL,
    detail          JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip              VARCHAR(64) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE app_releases (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform        VARCHAR(24) NOT NULL, -- win32-x64 | darwin-arm64 | darwin-x64
    version         VARCHAR(32) NOT NULL,
    download_url    TEXT NOT NULL,
    sha256          VARCHAR(64) NOT NULL,
    release_notes   TEXT NOT NULL DEFAULT '',
    force_update    BOOLEAN NOT NULL DEFAULT FALSE,
    is_published    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE announcements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           VARCHAR(128) NOT NULL,
    title_i18n      JSONB NOT NULL DEFAULT '{}'::jsonb,
    content         TEXT NOT NULL,
    content_i18n    JSONB NOT NULL DEFAULT '{}'::jsonb,
    level           VARCHAR(16) NOT NULL DEFAULT 'info', -- info | warning
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    starts_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ends_at         TIMESTAMPTZ
);

-- +goose Down
DROP TABLE IF EXISTS announcements, app_releases, admin_audit_logs, admin_users,
    cloud_projects, generation_tasks, model_catalog, provider_accounts,
    invoice_requests, redeem_records, redeem_codes, trial_device_claims,
    credit_ledger, credit_holds, credit_grants, credit_wallets, orders,
    device_rebind_logs, user_devices, subscriptions,
    credit_packs, plans, users;
```

---

## 6. Electron 客户端内置单端口 Gateway（`/mcp` + `/api`）与 CLI

### 6.1 单一 Action 注册表架构

在 `desktop/src/shared/actions.ts` 中使用 `Zod` 编写一套 **Canvas Action Registry**（并同步 schema 至 `contracts/schemas/`），由 Electron 主进程的单个 `Hono` HTTP 服务同时暴露两个入口，避免任何重复代码：
- **`POST/GET /mcp`**：基于 `@modelcontextprotocol/sdk` 的 **Streamable HTTP** 协议，把每个 Action 注册为 MCP Tool，供 Cursor / Claude Code / Codex / Antigravity 直接调用。
- **`/api/v1/*`**：标准 RESTful JSON 接口（附 SSE 事件流 `/api/v1/events`），供官方 `CLI` 和本地脚本调用。
- **实时联动**：任何通过 `/mcp` 或 `/api` 修改画布的操作，主进程写入 `better-sqlite3` 后立即通过 `webContents.send('canvas:ops-applied', ...)` 推送到 React 渲染进程，桌面画布**零延迟实时响应**。

### 6.2 对标 MuseCanvas 的核心 Tool / Action 清单

以下工具集严格对齐 MuseCanvas 已验证的生产工作流，并强化“绝不让 AI 手算坐标”与“音画并行 + 自动对轨”原则：

| 分类 | Tool / Action 名称 | 核心职责与设计要点 |
| :--- | :--- | :--- |
| **工程与多模态感知** | `canvas_list_projects` / `canvas_get_state` / `canvas_get_selection` / `canvas_set_viewport` / **`canvas_read_media`** | 读取当前激活画布（节点多时返回精简摘要，传 `nodeIds` 取完整内容）；**`canvas_read_media` 支持 Agent 直接读取画布图片或自动抽取视频关键帧理解画面**，配合对话框 `@节点` 引用 |
| **节点、分组与连线** | `canvas_create_text_node` / `canvas_create_node` / `canvas_update_node` / `canvas_delete_nodes` / `canvas_connect_nodes` / `canvas_apply_ops` | 创建节点**不强制传 `x/y`**，由画布引擎按参考节点自动避让放置；支持 `group` 分组与 `sticky` 便签；连线显式区分 `kind: "prompt" \| "reference" \| "audio"` |
| **分组层次排版** | `canvas_tidy_layout` | 基于 **`elkjs`** 按分镜行与分组层次排版（每条分镜占一行：剧本 -> 提示词 -> 参考图 -> 视频从左到右整齐排开） |
| **生成与轮询** | `canvas_generate_text` / `canvas_generate_image` / `canvas_generate_video` / `canvas_generate_audio` / `canvas_run_generation` / `canvas_get_outputs` / `generation_get_status` | 统一支持 `channel: "official" \| "byok"` 与 `modelKey`；音画支持全并发提交并按 `nodeIds` 批量查进度、读真实 `durationMs` |
| **爆款复刻与续接** | **`canvas_import_from_link`** / **`canvas_split_replica`** / **`canvas_tail_continue`** / `canvas_save_video_frame` | **链接导入 + 一键拆段复刻**（解析分享链接 -> ASR 台词时间轴 + YuNet 人脸锚点 -> 批量生成复刻分镜）；**尾帧续接**（自动抽尾帧 + 最多 **4 张带 `人物/场景/道具` 角色标签**的参考图防变脸） |
| **自然口播成片合成** | **`canvas_compose_video`** (`speech-led-replica`) / `canvas_trim_video` / `canvas_set_video_volume` | 本地 `ffmpeg` **自然口播合成**：默认 `fit: "audio"` 按每段配音真实毫秒数 `+0.4s` 自动裁切多余视频画面，无缝拼接并垫入 `20%` 音量 BGM |
| **工作台、词库与智能资产** | `workbench_image_generate` / `workbench_video_generate` / `prompts_search` / `assets_list` / `assets_add` / `canvas_create_attachment_nodes` | 独立工作台生成、内置精选社区提示词库检索、资产库**智能文件夹（Smart Folder）**管理与附件直接落画布 |

### 6.3 端口自动发现与安全防线

因为本地端口可以直接触发云端扣积分，客户端 Gateway 强制执行以下 5 道防线：
1. **严格监听回环地址**：只绑定 `127.0.0.1`（默认 `19527`，被占用时递增至 `19547`），禁止 `0.0.0.0`。
2. **防 DNS Rebinding 与网页跨站盗刷**：严格校验 `Host` 仅允许 `127.0.0.1:<port>` 或 `localhost:<port>`；**禁止通配符 CORS**，拒绝任意外部网页发起本地请求。
3. **本地 Bearer Token + 自动发现文件**：每次安装/启动生成高熵随机 Token，并将 `{ "port": 19527, "token": "...", "pid": 12345, "version": "1.0.0" }` 写入 `~/.halocanvas/runtime.json`（仅当前用户可读权限）。
4. **消费护栏（防 Agent 发疯烧钱）**：在客户端配置页提供「单次 MCP/CLI 调用消耗超过 N 积分时弹窗确认」及「单日自动扣费上限」，超限时 Gateway 挂起等待用户在桌面弹窗点击确认。
5. **权益拦截**：未开通对应套餐 `mcp_enabled` / `cli_enabled` 权益时，写入/生成类工具返回明确 `403 EntitlementRequired`。

### 6.4 官方 `CLI`（`halo`）与 Agent Skill 双模调用设计

`halo` CLI 与本地 `/mcp` 共享**完全相同的 `Action Registry`**，不仅支持人类终端快捷子命令，还专门支持 **AI Agent 直接通过 Shell 调用任意 MCP 工具**（相比一次性挂载 40 个 MCP Tool Schema 每轮固定消耗上万 Token，Agent 通过 `halo` CLI + `SKILL.md` 按需查 Schema 并执行，**省 Token、跨 Agent 通用性更强**）：

- **零配置自动发现与自动拉起**：优先读环境变量 `HALO_PORT` / `HALO_TOKEN`，否则自动读取 `~/.halocanvas/runtime.json`；若桌面端未运行，自动拉起 `HaloCanvas` Electron 应用并等待端口就绪。
- **三种外部 Agent 接入姿态全覆盖**：
  1. **原生 HTTP MCP**：直连 `http://127.0.0.1:19527/mcp`（Streamable HTTP）；
  2. **`stdio` MCP 桥接兼容**：`halo mcp stdio`（把标准输入输出透明桥接到本地 Gateway，兼容仅支持 `stdio` 的旧版 MCP 客户端）；
  3. **Shell CLI + Agent Skill 模式（极力推荐）**：提供配套 `halocanvas/SKILL.md`（一键写入 `~/.agents/skills/` 或 `~/.claude/skills/`），Agent 按需通过 `halo tool` 子命令发现并调用全部 40+ 个 MCP 工具。
- **核心命令规范**：
  ```bash
  # 1. 通用 MCP 工具直调模式（与 /mcp 100% 同名同参数，专为 Coding Agent 设计）
  halo tool list [--json]                                         # 列出所有可用 MCP Tool 名称与简介
  halo tool schema canvas_tail_continue                           # 按需查看单个 Tool 的精确 JSON Schema
  halo tool call canvas_get_state --input '{"nodeIds":["n1"]}'    # 直接按 JSON 参数调用任意 MCP Tool
  echo '{"ops":[...]}' | halo tool call canvas_apply_ops --stdin  # 支持复杂批量 JSON 从标准输入传入

  # 2. stdio MCP 兼容桥接模式
  halo mcp stdio                                                  # 供仅支持 command/stdio 的客户端挂载

  # 3. 人类友好的高频快捷子命令（底层同样转发至对应 Action）
  halo status [--json]                                            # 查看客户端状态、当前套餐与双桶积分
  halo project list [--json]                                      # 列出本地画布工程
  halo node add <projectId> --type text --text "镜头1旁白..."
  halo gen video <projectId> --model seedance-1.5-pro --prompt "..." --ref <nodeId> --wait
  halo layout tidy <projectId>                                    # elkjs 整理画布布局
  halo export <projectId> --fit audio --out ./output.mp4          # 触发本地 FFmpeg 自然口播合成导出
  ```

---

## 7. 全栈国际化（i18n）架构设计

本项目首批完整支持 **`zh-CN`（简体中文，默认）** 与 **`en-US`（English）**，并在协议与存储层预留 `zh-TW` / `ja-JP` / `ko-KR` 扩展位，覆盖 Go 后端、Electron 客户端、Ant Design 运营后台与 CLI 全链路。

### 7.1 语言传递与回退约定

1. **统一标准标识**：全端统一使用 BCP-47 规范值（`zh-CN`、`en-US`），支持将 `zh` / `zh_CN` 归一化为 `zh-CN`，`en` / `en_US` 归一化为 `en-US`；未知语言回退到 `zh-CN`。
2. **HTTP 请求头传递**：`desktop/`、`web/`、`cli/` 每次请求云端 Go 后端或本地 Gateway 时，统一携带 `Accept-Language`（如 `en-US`）或显式覆盖头 `X-Locale`。
3. **稳定错误码契约**：所有接口错误响应必须同时返回 **机器可读错误码 `code`**（如 `CREDITS_INSUFFICIENT`、`ENTITLEMENT_BYOK_REQUIRED`）和 **按请求语言翻译后的 `message`**，确保程序判断逻辑永不依赖中文字符串。

### 7.2 Go 云端后端国际化（`backend/`）

- **请求上下文解析（`internal/middleware/locale.go`）**：按 `X-Locale` -> `Accept-Language` -> 登录用户 `users.preferred_locale` -> 默认 `zh-CN` 优先级提取语言写入 `context.Context`。
- **静态词条嵌入（`internal/pkg/i18n/`）**：
  - 使用 Go `embed.FS` 将 `locales/zh-CN.json`、`locales/en-US.json` 打包进单二进制；
  - 编写 `i18n_test.go` 单元测试：校验所有语言包 Key 集合完全对齐、占位符（如 `{credits}`、`{model}`）一致，CI 阶段强制通过。
- **统一错误翻译（`internal/pkg/errs` + `internal/pkg/response`）**：
  - 业务层只需返回 `errs.New(errs.CodeCreditsInsufficient, params)`，响应中间件自动按当前 `ctx` 语言渲染对应提示文本。
- **动态配置数据多语言（`*_i18n JSONB`）**：
  - 数据库 `plans`、`credit_packs`、`model_catalog`、`announcements` 均带 `*_i18n` JSONB 字段；
  - **客户端接口（`/api/v1/*`）**：后端按当前请求语言自动抽取对应字段（缺省时回退到 `zh-CN` 再回退基础字段），客户端无需关心多语言拆包；
  - **后台管理接口（`/admin/api/v1/*`）**：返回并接收完整 `*_i18n` 对象，供运营人员在同一表单内同时维护中英文内容。

### 7.3 Electron 桌面客户端国际化（`desktop/`）

- **单一词条源（Single Source of Truth）**：参照 `物业智能体` 实践，将 `zh-CN.json` 与 `en-US.json` 放在 `desktop/src/shared/locales/`，同时服务**主进程**与**渲染进程**，避免维护两套翻译：
  - **主进程（`src/main/i18n.ts`）**：负责托盘菜单、应用原生菜单、本地 Gateway（`/mcp` & `/api`）错误返回以及 MCP 大额扣费确认弹窗文案；
  - **渲染进程（`src/renderer/src/i18n/`）**：封装 React `useTranslation()` 与轻量格式化工具（数字、时长、日期），切换语言通过 IPC 广播即时生效，**无需重启客户端**。
- **AI/MCP 提示词与系统指令语言适配**：当客户端为 `en-US` 时，自动将内置节点默认标题（如 `Text Node` / `Storyboard 1`）与本地提示词检索默认语种切换为英文。
- **CI 门禁脚本（`desktop/scripts/check-i18n.mjs`）**：自动扁平化扫描 `src/shared/locales/*.json`，存在缺失键、多余键或空值时立即阻断构建。

### 7.4 Ant Design 运营后台与 CLI 国际化（`web/` & `cli/`）

- **Ant Design 运营后台（`web/`）**：
  - 全局状态保存当前语言，联动切换三处：**自定义业务词条（含侧边栏菜单/表格列）** + **`antd` `<ConfigProvider locale={zhCN | enUS}>`** + **`dayjs.locale(...)`** + **后端请求头 `X-Locale`**；
  - 同样配备 `web/scripts/check-i18n.mjs` 门禁脚本校验词条对齐。
- **官方 CLI（`cli/`）**：
  - 自动读取系统环境变量 `LANG` / `LC_ALL` 或本地配置文件，并支持显式参数 `--lang en-US | zh-CN`；
  - `--json` 模式下稳定输出 `{ "ok": false, "code": "...", "message": "..." }`，兼顾脚本解析与多语言可读性。

---

## 8. 云端后端 API 与 Admin 管理 API 契约

采用 **Go Huma / Gin + OpenAPI 3.1**，每次接口变更将规范导出至 `contracts/openapi/openapi.yaml`，再执行一键生成脚本更新 `desktop/` 与 `web/` 的 TypeScript 请求客户端及类型定义。

### 8.1 客户端侧核心 API（`/api/v1/*`）

| 分组 | 方法与路径 | 说明 |
| :--- | :--- | :--- |
| **认证、设备与权益** | `POST /api/v1/auth/login` / `POST /api/v1/auth/refresh`<br>`POST /api/v1/me/entitlement` (上报设备指纹 + 惰性结算当期积分 + 签发 Ed25519 票据)<br>`GET /api/v1/me/devices` / `POST /api/v1/me/devices/rebind` | 登录续期、校验设备绑定名额（超限返回 `DEVICE_LIMIT_REACHED`）、用户自助换绑替换旧设备 |
| **商业计费、卡密与开票** | `GET /api/v1/billing/catalog`<br>`POST /api/v1/billing/upgrade-quote`<br>`POST /api/v1/billing/orders` / `POST /api/v1/billing/orders/:orderNo/cancel`<br>`GET /api/v1/billing/orders/:orderNo`<br>`POST /api/v1/billing/redeem` (兑换码/卡密核销，严格频控)<br>`POST /api/v1/billing/invoices` / `GET /api/v1/billing/invoices`<br>`GET /api/v1/billing/ledger` | 拉取套餐与加油包；分段公平补差价询价；15min 锁单支付与主动关单；卡密兑换；自助申请电子发票；查个人积分批次与流水 |
| **模型与任务** | `GET /api/v1/models`<br>`POST /api/v1/generations/estimate`<br>`POST /api/v1/generations`<br>`GET /api/v1/generations/:id`<br>`GET /api/v1/generations/stream` (SSE) | 拉取可用官方模型及定价规则；预估积分；提交异步生成任务（带 `Idempotency-Key`）；查询或 SSE 订阅任务进度 |
| **存储与云同步** | `POST /api/v1/storage/presign`<br>`GET/PUT /api/v1/projects/sync` | 申请对象存储预签名上传/下载 URL；上传/拉取画布 JSON 快照与版本对比 |
| **客户端版本** | `GET /api/v1/app/check-update` | 检查客户端强制/可选更新及全局运营公告 |

### 8.2 Ant Design 运营后台管理 API（`/admin/api/v1/*`）

| 模块 | 核心接口 | 说明 |
| :--- | :--- | :--- |
| **数据看板** | `GET /admin/api/v1/dashboard/summary` | MRR、日收入、积分消耗量、估算毛利、任务成功率、渠道健康度 |
| **商业计费** | `CRUD /admin/api/v1/plans`<br>`CRUD /admin/api/v1/credit-packs`<br>`GET /admin/api/v1/subscriptions`<br>`GET /admin/api/v1/orders` / `POST /admin/api/v1/orders/:id/refund`<br>`CRUD /admin/api/v1/redeem-batches`<br>`GET/POST /admin/api/v1/invoices`<br>`GET /admin/api/v1/ledger` | 套餐配置、积分套餐、订阅记录、订单退款与 `clawback` 倒扣、兑换码/卡密批量生成与作废、电子发票开具回传、全站积分账本审计 |
| **模型管理** | `CRUD /admin/api/v1/providers`<br>`CRUD /admin/api/v1/models`<br>`GET /admin/api/v1/tasks`<br>`POST /admin/api/v1/tasks/:id/retry`<br>`POST /admin/api/v1/tasks/:id/refund` | 渠道密钥池管理（密钥脱敏返前端）、模型目录与定价矩阵、异步任务监控与强退/重推 |
| **内容运营** | `CRUD /admin/api/v1/prompts`<br>`GET /admin/api/v1/moderation`<br>`CRUD /admin/api/v1/announcements`<br>`CRUD /admin/api/v1/releases` | 词库模板维护、内容审核记录复核、客户端公告管理、客户端版本发布 |
| **系统管理** | `GET /admin/api/v1/users` / `GET /admin/api/v1/users/:id`<br>`POST /admin/api/v1/users/:id/adjust-credits`<br>`POST /admin/api/v1/users/:id/adjust-subscription` (含 `override_entitlements`)<br>`GET /admin/api/v1/users/:id/devices` / `POST /admin/api/v1/users/:id/reset-devices`<br>`CRUD /admin/api/v1/admins` / `GET /admin/api/v1/audit-logs` | 用户管理与手动调账/改期/单客权益覆盖、绑定设备查看与重置换绑次数、角色权限（RBAC）与操作审计 |

---

## 9. 成本控制、安全与分阶段落地计划

### 9.1 成本与稳定性关键策略

1. **媒体流量零中转**：上游生成出来的视频/图片由 Go Worker 异步转存至 R2/OSS 后，客户端仅下载一次并写入本地磁盘缓存目录；后续画布内回放、抽帧、本地 FFmpeg 合成全部读取本地文件，**避免每次打开工程重复消耗 CDN 流量**。
2. **轻量云同步与媒体 30 天临时缓存边界（永久授权版零存储负担）**：`cloud_projects` 云备份**仅同步轻量的画布节点拓扑 JSON 与缩略图（单画布几百 KB，边际存储成本趋近于 0）**；云端生成的原始高清视频/大图在 OSS 仅保留 **30 天临时缓存**供客户端自动下载落入本地磁盘，长期原始媒体资产保存在用户本地。
3. **上游熔断与多维限流**：按用户等级在 Go 网关做并发槽位限制（`max_concurrency`），按 `provider_accounts` 权重调度与连续失败自动熔断切换备用 Key；对登录、领试用、兑换码核销、预签名申请接口实施 `IP + 用户 ID + 设备指纹` 三层令牌桶限流。
4. **对象存储预签名防盗刷**：`POST /api/v1/storage/presign` 强制签名绑定 `Content-Type` 白名单与 `Content-Length` 字节上限（单图 `<= 20 MB`、参考视频 `<= 100 MB`），预签名有效期严格限制在 `300 秒` 内，防止被恶客当作免费图床/网盘刷爆存储流量。
5. **客户端防篡改加固（Anti-Crack）**：`desktop/` 主进程与预加载脚本（含 Ed25519 权益验签与硬件指纹生成）启用 `electron-vite` **V8 Bytecode 编译插件（`bytecodePlugin()`）**，避免明文解包 `app.asar` 一行代码篡改 `return true` 绕过本地 BYOK / MCP 会员门禁，同时保持零额外运行时体积膨胀。
6. **国内 AIGC 法定合规与内容标识（GB 45438-2025）**：
   - 官方云端模型仅对接已完成国内算法/大模型备案的正规厂商接口（火山方舟、阿里百炼、可灵等），输入端（Prompt + 上传参考图）与输出端均执行合规内容审核；
   - 严格区分**「商业品牌水印」**与**「法定 AIGC 合成标识」**：会员 `watermark_free` 仅去除哈喽画布宣传角标，所有官方云端生成的图/视频必须按《人工智能生成合成内容标识办法》（GB 45438-2025）写入**不可去除的隐式元数据数字指纹（记录服务商标识、任务 ID、账号哈希与时间戳）**及法规要求的合成标识，确保违规内容可精准溯源至实名手机号。
7. **开源许可合规声明**：客户端画布底座基于 MIT 协议开源项目 [`basketikun/infinite-canvas`](https://github.com/basketikun/infinite-canvas) 二次开发，必须在客户端「设置 -> 关于与开源许可」及安装包 `THIRD-PARTY-NOTICES.md` 中完整保留其版权声明（`Copyright (c) 2026 basketikun`）与 MIT 许可证原文；随包分发的精简 `ffmpeg` 按 LGPL/GPL 对应编译选项提供许可说明与源码构建指引。

### 9.2 分阶段研发里程碑

- **Phase 1（MVP 商业闭环，3~4 周）**：
  - Go 后端跑通用户登录、套餐/模型配置、双桶积分账本 + PG 事务队列、Seedance + 生图 + MiniMax/Fish TTS + 云端 ASR 接入；
  - Electron 客户端（启动默认全屏沉浸）基于 `basketikun/infinite-canvas` 内核完成内置 `node:sqlite`（WAL）存储替换、可折叠左侧栏改造、尾帧续接（角色参考图）、`speech-led` 自然口播本地 FFmpeg 合成导出；
  - Ant Design 6 侧边栏后台（`web/`）上线 5 大业务域核心功能（套餐配置、模型目录与定价矩阵、用户调账、任务监控）。
- **Phase 2（核心差异化：MCP / CLI / BYOK 脚本插件 / 拆段复刻，2~3 周）**：
  - 客户端落地单端口 `/mcp` + `/api/v1/*`（含 `canvas_read_media`、`@mention` 引用、自动分层排版）与官方 `halo` CLI；
  - 开放 BYOK `modelPlugin` 脚本化渠道系统（含脚本编辑器及 `muse2api`、`museAPI-video`、火山方舟、可灵、Vidu、万相预设）与本地 Ed25519 权益验签；
  - 上线「链接导入 + 一键拆段复刻」（内置 `227 KB` YuNet 人脸锚点）及可选本地 `SenseVoiceSmall` 离线语音包按需下载。
- **Phase 3（商业增长与留存）**：
  - 支付通道正式接入（微信/支付宝/Stripe）、提示词与工作流模板市场、画布云端同步与跨设备恢复。

---

## 10. 可扩展性与可维护性工程架构规范（Clean Architecture & Plugin Registries）

为保证商业化产品长期迭代不腐化，全仓严格遵循**「领域契约隔离 + 声明式插件注册表（开闭原则 OCP）+ 自动化静态门禁」**三大工程准则（详见仓库根目录 `AGENTS.md`）：

1. **三大声明式插件注册表（新增能力只增文件、不改主框架）**：
   - **画布节点插件注册表（`NodePluginRegistry`）**：每类画布节点（`text`、`prompt`、`image`、`video`、`audio`、`generator`、`compose`、`group`、`sticky`）独立封装节点元数据、默认宽高、输入/输出端口契约、顶部悬浮胶囊动作与渲染器；未来扩展 3D 模型节点、数字人节点或字幕轨节点时无需改动无限画布视口引擎。
   - **双轨模型供应商注册表（后端 `ProviderRegistry` + 客户端 `ByokPresetRegistry`）**：Go 后端所有上游厂商统一实现 `ModelProvider` 接口注册，业务调度层与具体厂商 SDK 零耦合；客户端 BYOK 预设与 `modelPlugin` 脚本独立声明，零发版适配新模型。
   - **统一动作与工具注册表（`ActionRegistry`）**：每项画布/工作台动作（40+ `canvas_*` / `workbench_*` / `prompts_*` / `assets_*`）以单一 `ActionSpec`（名称 + Zod Schema + 扣费/权限策略 + 执行器）注册，自动派生本地 HTTP `/api/v1/*`、MCP `/mcp` 工具集与 `halo` CLI 命令。
2. **严格分层与自动化静态架构门禁（不靠人工自觉）**：
   - **Go 后端**：按 `internal/module/{iam,billing,modelgw,generation,sync,content,admin}` 划分边界，跨域仅允许依赖 `contract` 接口，严禁跨模块直查他域表；AST 单元测试 `arch_gate_test.go` 自动拦截裸 `go func()`（强制走 `pkg/async.Go`）、跨模块违规 import 与未登记权限点；金融与费率运算强制使用 `shopspring/decimal` 与整型分/积分，严禁 `float64` 算账。
   - **Electron 桌面端**：严格四段隔离 `src/{main,preload,renderer,shared}`，主进程严禁引用 `@/`，禁引 `better-sqlite3`（统一内置 `node:sqlite` WAL），渲染进程强制 `sandbox: true` + `contextIsolation: true` 且仅允许 `src/renderer/src/api/client.ts` 发起网络请求（ESLint 规则硬拦截）。
   - **共享契约与双语门禁**：`contracts/` 作为跨端唯一协议与黄金样本（Golden Fixtures）事实源；Go、`desktop/`、`web/` 三端自动化校验中英双语词条 Key 100% 全等。
