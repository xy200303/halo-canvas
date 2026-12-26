<div align="center">

<img src="docs/assets/banner.svg" alt="HaloCanvas — 哈喽画布 AI 多媒体无限画布工作站" width="100%" />

<br />

[客户端下载](https://halo.etvec.cn/download) · [快速开始](#快速开始) · [架构设计](docs/architecture.md) · [UI 规范](docs/ui-design.md) · [官方网站](https://halo.etvec.cn) · [Releases](https://github.com/xy200303/halo-canvas/releases) · [English](README.en.md)

<p>
  <a href="https://github.com/xy200303/halo-canvas/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xy200303/halo-canvas/ci.yml?branch=main&style=for-the-badge&logo=githubactions&logoColor=white&label=CI" alt="CI Quality Gates" /></a>
  <a href="https://github.com/xy200303/halo-canvas/releases/tag/v0.1.0"><img src="https://img.shields.io/github/v/release/xy200303/halo-canvas?style=for-the-badge&color=3b82f6&label=release" alt="Latest Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26" />
  <img src="https://img.shields.io/badge/Electron-45.6-47848F?style=for-the-badge&logo=electron&logoColor=white" alt="Electron 45.6" />
  <img src="https://img.shields.io/badge/platform-Win%20%7C%20macOS%20%7C%20Linux-0f172a?style=for-the-badge" alt="Platform" />
</p>

<sub>全屏桌面无限画布 · 六模态原生协议直通 · 单钱包十进制计费 · 单端口 `:19527` MCP 与零依赖 `halo` CLI</sub>

</div>

做一条 AI 短剧或知识口播视频，通常要在聊天网页改剧本、去生图网站抽角色卡、去视频平台跑镜头、去配音工具录干声，最后再导进剪辑软件手动对齐音画。素材散落在十几个浏览器标签页里，上下镜人物容易跳变，为了卡准时间轴还会把人声压成失真的倍速。

**哈喽画布（HaloCanvas）** 把这整条创作工序收进一张本地优先的桌面无限画布。文本、图像、视频、语音转写（ASR）、语音合成（TTS）和配乐（Music）六类模型在同一视口连线协作：登录即可调用官方云端通道按量出片，会员或永久授权用户也可以在本地沙盒挂载自有 API Key（BYOK）零抽成直连上游。成片由本机 FFmpeg 按口播真实时长无损合成并直接落盘本地硬盘，同时在 `127.0.0.1:19527` 单端口暴露标准 MCP 与零依赖 Go 原生 `halo` CLI，方便 Claude Code、Cursor 等外部 Agent 直接读写和编排画布。

---

## 客户端下载

前往官网下载中心 **[halo.etvec.cn/download](https://halo.etvec.cn/download)** 或 [GitHub Releases (`v0.1.0`)](https://github.com/xy200303/halo-canvas/releases/tag/v0.1.0) 获取对应系统的安装包与独立命令行工具：

| 平台 | 桌面客户端安装包 | 独立原生 CLI（零依赖） | 架构与运行要求 |
| :--- | :--- | :--- | :--- |
| **Windows** | [`HaloCanvas-Setup-0.1.0-win-x64.exe`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-Setup-0.1.0-win-x64.exe) (127.1 MB) | [`halo-windows-amd64.exe`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-windows-amd64.exe) (6.1 MB) | Windows 10 / 11 (x64)，NSIS 向导安装，内置 `halo.exe` |
| **macOS** | [`HaloCanvas-0.1.0-mac-arm64.dmg`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-mac-arm64.dmg) (129.8 MB) · [`ZIP`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-mac-arm64.zip) | [`halo-darwin-arm64`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-darwin-arm64) (5.6 MB) | Apple Silicon (M1–M4)，macOS 13+ |
| **Linux** | [`HaloCanvas-0.1.0-linux-x86_64.AppImage`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-linux-x86_64.AppImage) (135.0 MB) | [`halo-linux-amd64`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-linux-amd64) (5.9 MB) | x86_64 单文件便携包，`chmod +x` 即可运行 |

> 完整 SHA-256 校验文件：[`SHA256SUMS.txt`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/SHA256SUMS.txt) · Agent 技能定义：[`cli/skill/SKILL.md`](cli/skill/SKILL.md)

---

## 快速开始

### 1. 桌面端与 Agent MCP / `halo` CLI 协同

启动哈喽画布桌面客户端后，主进程会自动在本机监听 `127.0.0.1:19527` 并将运行信息写入 `~/.halocanvas/runtime.json`（无需安装 Node.js 或 Python 环境）：

```bash
# 查看本地 :19527 网关、当前画布项目与会员权益状态
halo status

# 将官方画布技能一键安装到本机 Claude Code / Cursor / Codex 目录
halo skill install

# 创建画布工程、导入短视频拆镜并自动排版节点
halo project create --name "赛博雨夜第一集"
halo replica import "https://v.douyin.com/xxxxxx/"
halo layout tidy --project proj_01
```

也可以在任意支持 Streamable HTTP 的 MCP 客户端中直接填入本地端点：

```json
{
  "mcpServers": {
    "halocanvas": {
      "type": "streamable-http",
      "url": "http://127.0.0.1:19527/mcp"
    }
  }
}
```

### 2. Docker 一键启动云端服务（官网 + 商业后端 + 运营后台）

生产镜像采用多阶段构建，单容器同时承载 Astro 官方网站（`/`）、`shadcn-admin`（Base UI）运营管理后台（`/console/`）以及 Go 1.26 商业与多模态网关 API（`:8080`）：

```bash
cp .env.example .env.prod
# 按需修改 .env.prod 中的 JWT_SECRET、CRYPTO_MASTER_KEY、ENTITLEMENT_ED25519_SEED 与数据库密码

docker compose --env-file .env.prod -f deploy/docker-compose.prod.yml up -d --build
curl -fsS http://127.0.0.1:8080/readyz
```

启动后访问：
- `http://127.0.0.1:8080/` — 官方网站与多平台下载中心
- `http://127.0.0.1:8080/console/` — 运营管理后台（默认超管账号由 `ADMIN_PHONE` / `ADMIN_PASSWORD` 初始化）

---

## 仓库结构

| 目录 | 技术栈 | 职责说明 |
| :--- | :--- | :--- |
| [`desktop/`](desktop/) | Electron 45.6 · React 19 · Vite 8 · `node:sqlite` | 默认全屏桌面客户端，四段式隔离 `src/{main,preload,renderer,shared}` + `vendor/infinite-canvas/`（7 款内置扩展插件） |
| [`backend/`](backend/) | Go 1.26 · Gin · GORM · Goose · PostgreSQL 16 | 云端商业后端，覆盖手机号认证、Casbin 权限、单钱包十进制计费、六模态原生协议直通网关与画布拓扑同步 |
| [`web/`](web/) | React 19 · TypeScript 7 · `shadcn-admin` (Base UI) · ECharts 6 | 运营管理后台（挂载于 `/console/`），固定五大业务域：数据看板、商业计费、模型管理、内容运营、系统管理 |
| [`website/`](website/) | Astro 6 · Tailwind CSS 4 | 官方网站与跨平台智能下载中心（挂载于 `/`），自动匹配访客系统并同步线上最新版本 |
| [`cli/`](cli/) | Go 1.26 纯标准库 | 零运行时依赖原生二进制 `halo` / `halo.exe` 与配套 Agent Skill（[`cli/skill/SKILL.md`](cli/skill/SKILL.md)） |
| [`contracts/`](contracts/) | OpenAPI 3.1 · JSON Schema | 多端共享接口契约与黄金测试样本（Golden Fixtures） |
| [`deploy/`](deploy/) | Docker Compose · Alpine 3.23 | 本地开发依赖编排与生产多阶段单端口镜像构建脚本 |
| [`docs/`](docs/) | Markdown · SVG | 架构与商业计费基线（[`architecture.md`](docs/architecture.md)）、UI 设计规范（[`ui-design.md`](docs/ui-design.md)） |

---

## 为什么采用「胖桌面 + 瘦商业云端」架构

| 对比维度 | 多个网页工具手工拼接 | 纯云端 SaaS 视频生成平台 | HaloCanvas（胖桌面 + 瘦云端） |
| :--- | :--- | :--- | :--- |
| **创作视口** | 十几个浏览器标签来回导文件 | 线性表单或单次抽卡列表 | **默认全屏无限画布**，节点自由分叉对比，内置 3D 机位导演台 |
| **跨镜头一致性** | 每次重新写提示词，人物频繁变脸 | 依赖单一厂商封闭角色库 | **画布连线继承角色锚点**，续拍自动截取上一镜尾帧 + 最多 4 张参考图 |
| **配音与画面对齐** | 手动进剪辑软件裁切或倍速压人声 | 固定秒数硬切，缺少气口过渡 | **本地 FFmpeg `speech-led` 合成**，按配音真实时长 + 0.4s 气口对齐，BGM 20% 自动闪避 |
| **模型成本与密钥** | 需分别充值多家月费订阅 | 全部算力走平台加价消耗 | **云端直出 + 本地 BYOK 双轨**，会员挂载自有 Key 本地直连零抽成 |
| **高清原片存储** | 散落下载文件夹，极易丢失 | 云盘容量受限，停费后难以导出 | **原片直接落盘本机硬盘 + 14 天滚动备份**，云端仅存轻量画布拓扑 JSON |
| **Agent 自动化** | 需靠浏览器脆弱 DOM 抓取点击 | 极少开放完整编排 API | **单端口 `127.0.0.1:19527`** 原生暴露 Streamable HTTP `/mcp` 与 `halo` CLI |

---

## 核心特性

### 1. 空间化无限画布与 7 款内置扩展插件
客户端启动默认全屏沉浸（配 38px 自定义无边框标题栏，`F11` 一键切换窗口化），进入画布自动收起全局侧栏。通过声明式插件体系内置 `director-desk`（3D 摄影机位推演）、`panorama`（360° 全景视口）、`multi-format-renderer`（Markdown / Mermaid / HTML 剧本卡片）、`template`、`themes`、`api-stats` 与 `webdav-sync` 七款插件，并内置作品广场支持分享画布、点赞、评论与同款一键复刻。

### 2. 六类多模态原生直通与 24 款分模态预设
将多模态能力细分为**文本对话、图像生成、视频生成、语音转写（ASR）、语音合成（TTS）、音乐生成（Music）**六类：
- **官方云端通道**：后端基于官方 SDK 与原生协议直通 OpenAI（Chat / Responses / Images / Sora）、Anthropic、Gemini（含 Veo）、Seedance、可灵、Vidu、Suno、MiniMax 等上游接口，支持同模型多渠道按优先级与权重容灾切换。
- **本地 BYOK 沙盒**：客户端对齐后台采用分模态独立页签配置，内置 DeepSeek、通义万相、可灵、生数 Vidu、海螺 MiniMax、火山方舟 Seedream/Seedance、硅基流动、千问 CosyVoice 等 24 款一键厂商预设与零扣费连通探测，密钥保存在本机 `node:sqlite`，请求不经平台服务器中转。

### 3. 短视频拆镜复刻、音色克隆与 7 平台发布保护
- **链接导入拆镜**：支持导入抖音、小红书、B站、快手、视频号、YouTube、X 公开链接，自动切分镜头景别、转写台词并生成画布分镜节点。
- **零样本声音复刻**：支持本地 Qwen3-TTS 与云端配音双通道，几秒干声即可固定专属旁白音色。
- **多端发布草稿箱**：覆盖上述 7 大创作者平台（自动校验 X 280 字限制与封面规范），默认采用草稿确认保护，防止自动化脚本误发线上。

### 4. 单钱包十进制计费与永久软件授权
- **精确核算，余额不过期**：全栈统一使用十进制人民币（PostgreSQL `NUMERIC(20, 6)` + Go `shopspring/decimal` + 前端 `decimal.js`）单桶钱包，严禁浮点数算钱；客户端可按后台配置切换积分或人民币展示，所有到账余额永不过期。
- **预冻结与失败退回**：生成任务执行“预冻结 -> 成功按实结算 -> 失败或超时自动解冻全额退回”。
- **软件权益与算力赠送解耦**：提供 26 小时试用、月/季/年卡以及终身有效的**永久权益授权版**（Ed25519 硬件指纹离线验签，终身解锁 BYOK、MCP、CLI、去品牌水印与会员算力折扣）；所有套餐的额度赠送期数均受数据库硬上限约束，季/年卡按 30 天滚动发放，跨档升级按剩余天数公平折算补差价。

---

## 配置与开发门禁

<details>
<summary><b>服务端核心环境变量（.env / .env.prod）</b></summary>

<br />

完整配置模板见 [`.env.example`](.env.example)。生产环境启动前需重点确认以下变量：

| 变量名 | 示例 / 默认值 | 说明 |
| :--- | :--- | :--- |
| `APP_ENV` | `prod` | 生产模式强制校验密钥强度，禁止回退开发默认密钥 |
| `HTTP_ADDR` | `:8080` | 单端口监听地址（同时暴露官网 `/`、后台 `/console/` 与 API） |
| `DATABASE_DSN` | `postgres://...` | PostgreSQL 16+ 连接串，启动时由内嵌 Goose 自动执行 SQL 迁移 |
| `REDIS_ADDR` | `127.0.0.1:6379` | 用于短信防刷限流、分布式锁与热点缓存 |
| `JWT_SECRET` | 至少 32 字节随机串 | 用户与管理端会话令牌签名密钥 |
| `CRYPTO_MASTER_KEY` | 64 位十六进制（32 字节） | 云端上游通道 API Key 的 AES-256-GCM 主加密密钥 |
| `ENTITLEMENT_ED25519_SEED` | 64 位十六进制（32 字节） | 签发客户端离线会员凭证的 Ed25519 私钥种子 |
| `UPLOAD_MODE` | `local` \| `cos` \| `oss` | 存储驱动，配置腾讯云 COS 或阿里云 OSS 密钥后可自动识别切换 |
| `ZPAY_PID` / `ZPAY_KEY` | 商户号与密钥 | 真实在线收银台支付配置（亦支持原生支付宝与微信支付 V3） |
| `TENCENT_SMS_*` | 腾讯云短信五元组 | 配置后自动启用手机号短信验证码注册与登录 |

</details>

<details>
<summary><b>本地开发与提交前必过质量门禁</b></summary>

<br />

详细架构边界与跨层红线见 [`AGENTS.md`](AGENTS.md)。每次提交均需通过以下五端门禁（与 GitHub Actions [`ci.yml`](.github/workflows/ci.yml) 完全一致）：

```bash
# 1. 云端后端（含架构边界 AST 门禁、Goose 迁移、中英文 i18n 对等与计费单测）
cd backend && go vet ./... && go test ./... && go build ./cmd/server

# 2. 原生零依赖 halo CLI
cd ../cli && go vet ./... && go test ./... && go build ./cmd/halo

# 3. Electron 桌面客户端
cd ../desktop && pnpm install
pnpm run plugins:build && pnpm run check:i18n && pnpm run lint && pnpm run typecheck && pnpm test && pnpm run cli:build && pnpm run build

# 4. shadcn-admin (Base UI) 运营管理后台
cd ../web && npm install
npm run check:i18n && npm run lint && npm run typecheck && npm test && npm run build

# 5. Astro 官方网站
cd ../website && npm install
npm run check && npm run build
```

</details>

---

## 开源致谢与许可说明

桌面端无限画布视口与插件内核基于 [`basketikun/infinite-canvas`](https://github.com/basketikun/infinite-canvas)（MIT License）隔离接入与扩展，第三方开源组件完整声明见 [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md)。

Copyright © 2026 武汉以太向量科技有限公司（Wuhan EtherVector Tech Co., Ltd.）. All rights reserved.
