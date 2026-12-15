# HaloCanvas（哈喽画布）

> **AI 多媒体无限画布商业套件**：Electron 默认全屏沉浸桌面客户端（完整覆盖 MuseCanvas 全量多媒体工坊能力）+ 单端口本地 `:19527` `/mcp` 网关 + Go 1.26 云端商业计费/认证/存储中台 + Ant Design 6 运营管理后台 + 零依赖原生 Go `halo` CLI。

## 核心工程架构与目录结构

```text
halo-canvas/
├── AGENTS.md               # 工程宪法（架构红线、插件体系扩展规范、跨层自动化门禁）
├── THIRD-PARTY-NOTICES.md  # 开源组件许可声明（含 basketikun/infinite-canvas MIT 声明）
├── .env.example            # 无前缀环境变量配置模板（对齐手机号主键、COS/OSS、腾讯云短信、微信登录、初始化账号）
├── docs/
│   ├── architecture.md     # 完整商业架构、订阅/FIFO积分/分段补差价公式与 PostgreSQL 表设计
│   └── ui-design.md        # 默认全屏桌面客户端 UI 规范与五大四字业务域运营后台规范
├── contracts/              # 多端共享契约事实源（OpenAPI 3.1 + JSON Schemas + Golden Fixtures）
├── deploy/                 # 本地开发容器编排（PostgreSQL 16 + Redis + MinIO）
├── backend/                # Go 1.26 云端商业后端（手机号主键 + 短信/微信登录 + COS/OSS + 金融级积分引擎）
├── desktop/                # 标准 Electron 45.6.1 四段式工程（对齐 agent-anchor）
│   ├── electron.vite.config.ts
│   ├── scripts/            # build-cli.mjs + build-plugins.mjs + check-i18n.mjs + guard-and-golden.test.mjs
│   ├── src/
│   │   ├── main/           # 默认全屏宿主 (fullscreen:true + F11) + node:sqlite WAL + Ed25519 验签
│   │   │                   # + FFmpeg 口播合成/无损剪辑 + 链接复刻分镜 + 7平台发布 + 声音克隆 + 号池备份 + :19527 单端口网关
│   │   ├── preload/        # contextBridge 安全桥 window.halo
│   │   ├── renderer/       # ESM import 挂载无限画布工作台 + 工坊侧栏页 + 16款 BYOK 脚本预设 + Agent 工具链 + 收银台
│   │   └── shared/         # IPC 常量、商业契约、vendor 类型契约与 zh-CN / en-US 双语词条
│   └── vendor/
│       └── infinite-canvas/# 上游开源画布内核与 7 款官方内置插件隔离舱（ESM import 接入，零侵入原包结构）
├── web/                    # Ant Design 6 运营管理后台（数据看板 / 商业计费 / 模型管理 / 内容运营 / 系统管理 18 个子路由）
└── cli/                    # Go 1.26 纯标准库零依赖原生 halo CLI + Agent Skill（无需用户安装 Node 环境）
```

## 核心功能矩阵（100% 覆盖 MuseCanvas 全特性 + 商业化闭环）

1. **手机号唯一主键 + 多通道认证 + 初始化账号体系**：
   - 全库统一单账号表 `users(phone PRIMARY KEY, role_code)` + `sys_roles(code PRIMARY KEY, permissions JSONB)`，所有业务外键统一关联 `user_phone`；
   - 支持 **手机号+密码**、**腾讯云短信验证码登录（`TC3-HMAC-SHA256` 6元组 Fail-Closed + 60s 冷却 + 5次防爆破）**、**微信开放平台扫码/App OAuth2 登录与手机号绑定**；
   - 服务启动自动读取 `ADMIN_PHONE` / `INIT_USER_PHONE` 幂等初始化默认超管与种子体验账号，同时提供 `POST /api/v1/auth/bootstrap` 一键初始化接口。
2. **腾讯云 COS + 阿里云 OSS + 本地磁盘三模存储驱动**：
   - 通过 `UPLOAD_MODE=local|cos|oss` 无缝切换腾讯云 COS（`q-sign-algorithm=sha1`）、阿里云 OSS（`HMAC-SHA1`）与本地存储，承载画布拓扑轻量 JSON 云同步与媒体缓存。
3. **永久软件权益 vs 有限积分赠送彻底解耦**：
   - 支持 `26h 试用 / 月 / 季 / 年 / 永久授权版`；永久版终身解锁零边际成本能力（BYOK、本地 `/mcp`、`halo` CLI、去品牌水印、会员模型与算力折扣），但所有套餐积分赠送均受 `grant_cycles_limit` 与数据库 `CHECK (granted_cycles <= max_grant_cycles)` 硬上限约束；季/年卡 30 天滚动发分、FIFO 批次消费、分段公平补差价升级。
4. **MuseCanvas 全量多媒体工坊能力（单端口 `:19527` 统一收敛，告别多进程端口膨胀）**：
   - **FFmpeg 自然口播成片与无损剪辑（`FfmpegStudioService`）**：`speech-led` 口播主导合成（`fit: "audio"` 自动按配音时长 `+0.4s` 气口裁切或平滑慢放补齐，绝不挤压语速；BGM 20% 自动闪避淡出）、视频无损掐头去尾、音量调节、首帧/尾帧提取；
   - **链接导入复刻与防变脸续拍（`ReplicaService`）**：支持抖音/小红书/B站/快手/视频号/YouTube/X 链接导入、YuNet 人脸景别构图锚点分镜拆解（特写/近景/中景/全景）、上一镜精确尾帧 + 最多 4 张角色标签参考图（人物/场景/道具）无缝续拍；
   - **「我的声音」零样本音色克隆与 ASR 转写（`VoiceCloneService`）**：支持本地 Qwen3-TTS（`:18613`）零样本音色克隆与 24kHz 可播放 WAV 语音合成兜底，配合本地/云端 ASR 语音转写；
   - **7 平台创作者一键发布中心（`PublisherService`）**：覆盖抖音、小红书、B站、微信视频号、快手、YouTube、X（Twitter，严格遵守 `supportsCover: false` 与 280 字上限），默认草稿确认保护，可显式开启直发；
   - **Spiral 多账号流量号池 + 16 款一键 BYOK 模型脚本预设 + 每日自动双备份（`PoolAndBackupService`）**：支持 Muse（直连 API / 浏览器会话双模式）与豆包多账号健康巡检轮询；内置 DeepSeek、通义千问/万相、Kimi、智谱 GLM/CogVideoX、豆包 Seedream/Seedance、硅基流动、OpenAI Sora、Gemini Veo、ElevenLabs 等 16 款一键导入脚本；每日自动本地备份（保留 14 天）+ COS/OSS 云端画布拓扑同步；
   - **7 款内置画布扩展插件开箱即用**：`director-desk`（3D 导演台多机位推演）、`multi-format-renderer`（Markdown/Mermaid/HTML/代码卡片渲染）、`panorama`（360° 全景视口）、`themes`、`api-stats`、`webdav-sync`、`template`。
5. **原生 Go `halo` CLI 与 Agent Skill**：
   - 无需 Node.js 环境，支持 `halo status`、`project list`、`layout tidy`、`replica import|split`、`voice status|synth`、`pool status|check`、`publish status|submit`、`backup list|run|cloud-sync`、`tool list|schema|call`、`mcp` 与 `skill install`。

## 快速开始与质量门禁

```bash
# 1. 云端后端 (Go 1.26)
cd backend
go vet ./...
go test ./...
go build ./cmd/server

# 2. 官方原生 CLI (Go 1.26 · 零 Node 运行时依赖)
cd ../cli
go vet ./...
go test ./...
go build ./cmd/halo

# 3. Electron 桌面客户端 (标准四段式 src/ + vendor/infinite-canvas)
cd ../desktop
pnpm install
pnpm run plugins:build
pnpm run check:i18n
pnpm run lint
pnpm run typecheck
pnpm test
pnpm run cli:build
pnpm run build

# 4. 运营管理后台 (Ant Design 6)
cd ../web
npm install
npm run check:i18n
npm run lint
npm run typecheck
npm test
npm run build
```
