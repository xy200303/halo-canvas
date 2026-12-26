<div align="center">

<img src="docs/assets/banner.svg" alt="HaloCanvas — AI Multimedia Infinite Canvas Workstation" width="100%" />

<br />

[Download](https://halo.etvec.cn/download) · [Quick Start](#quick-start) · [Architecture](docs/architecture.md) · [UI Design](docs/ui-design.md) · [Website](https://halo.etvec.cn) · [Releases](https://github.com/xy200303/halo-canvas/releases) · [简体中文](README.md)

<p>
  <a href="https://github.com/xy200303/halo-canvas/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xy200303/halo-canvas/ci.yml?branch=main&style=for-the-badge&logo=githubactions&logoColor=white&label=CI" alt="CI Quality Gates" /></a>
  <a href="https://github.com/xy200303/halo-canvas/releases/tag/v0.1.0"><img src="https://img.shields.io/github/v/release/xy200303/halo-canvas?style=for-the-badge&color=3b82f6&label=release" alt="Latest Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26" />
  <img src="https://img.shields.io/badge/Electron-45.6-47848F?style=for-the-badge&logo=electron&logoColor=white" alt="Electron 45.6" />
  <img src="https://img.shields.io/badge/platform-Win%20%7C%20macOS%20%7C%20Linux-0f172a?style=for-the-badge" alt="Platform" />
</p>

<sub>Frameless Infinite Canvas · Six-Modality Native Gateway · Single-Wallet Decimal Billing · Single-Port `:19527` MCP & Zero-Dependency `halo` CLI</sub>

</div>

Producing an AI short drama or narrated video usually forces creators across a dozen browser tabs and desktop editors: drafting scripts in a chat window, rolling character sheets in an image tool, generating clips in a video portal, recording voiceovers elsewhere, and manually stretching tracks in an NLE. Assets scatter, characters drift between shots, and voices get sped up unnaturally just to fit fixed video durations.

**HaloCanvas** puts the entire pipeline on one local-first desktop infinite canvas. Text, image, video, speech recognition (ASR), voice synthesis (TTS), and music models connect as spatial nodes in a single viewport. Sign in to run immediately through official cloud channels, or unlock a membership / lifetime license to mount your own API keys (BYOK) locally with zero platform markup. Final videos are rendered straight to your local drive via speech-led FFmpeg composition, while a single loopback gateway on `127.0.0.1:19527` exposes Streamable HTTP `/mcp` and a zero-dependency native Go `halo` CLI for Claude Code, Cursor, and Codex.

---

## Downloads

Get the latest `v0.1.0` desktop installers and standalone native CLI binaries from **[halo.etvec.cn/download](https://halo.etvec.cn/download)** or [GitHub Releases](https://github.com/xy200303/halo-canvas/releases/tag/v0.1.0):

| OS | Desktop Installer | Standalone Native CLI | Notes |
| :--- | :--- | :--- | :--- |
| **Windows** | [`HaloCanvas-Setup-0.1.0-win-x64.exe`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-Setup-0.1.0-win-x64.exe) (127.1 MB) | [`halo-windows-amd64.exe`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-windows-amd64.exe) (6.1 MB) | Windows 10 / 11 (x64), NSIS installer with bundled `halo.exe` |
| **macOS** | [`HaloCanvas-0.1.0-mac-arm64.dmg`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-mac-arm64.dmg) (129.8 MB) · [`ZIP`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-mac-arm64.zip) | [`halo-darwin-arm64`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-darwin-arm64) (5.6 MB) | Apple Silicon (M1–M4), macOS 13 Ventura or newer |
| **Linux** | [`HaloCanvas-0.1.0-linux-x86_64.AppImage`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-0.1.0-linux-x86_64.AppImage) (135.0 MB) | [`halo-linux-amd64`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/halo-linux-amd64) (5.9 MB) | Portable x86_64 AppImage (`chmod +x` and run) |

> Checksums: [`SHA256SUMS.txt`](https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/SHA256SUMS.txt) · Agent Skill: [`cli/skill/SKILL.md`](cli/skill/SKILL.md)

---

## Quick Start

### 1. Drive the Canvas via `halo` CLI & MCP

While HaloCanvas Desktop is running, it listens on `127.0.0.1:19527` and writes service discovery metadata to `~/.halocanvas/runtime.json` (no Node.js or Python runtime required):

```bash
# Check local :19527 gateway, active project, and entitlement status
halo status

# Register the HaloCanvas skill for Claude Code / Cursor / Codex
halo skill install

# Create a project, split a reference short video into shots, and auto-layout nodes
halo project create --name "Cyberpunk Rain EP01"
halo replica import "https://v.douyin.com/xxxxxx/"
halo layout tidy --project proj_01
```

Or connect any Streamable HTTP MCP client directly:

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

### 2. Self-Host Cloud Backend, Official Website & Admin Console with Docker

The multi-stage production image serves the Astro official website at `/`, the `shadcn-admin` (Base UI) operations console at `/console/`, and the Go 1.26 commercial & model gateway API on `:8080`:

```bash
cp .env.example .env.prod
# Configure JWT_SECRET, CRYPTO_MASTER_KEY, ENTITLEMENT_ED25519_SEED, and DATABASE_DSN in .env.prod

docker compose --env-file .env.prod -f deploy/docker-compose.prod.yml up -d --build
curl -fsS http://127.0.0.1:8080/readyz
```

---

## Project Layout

| Directory | Stack | Purpose |
| :--- | :--- | :--- |
| [`desktop/`](desktop/) | Electron 45.6 · React 19 · Vite 8 · `node:sqlite` | Frameless fullscreen desktop workstation (`src/{main,preload,renderer,shared}` + `vendor/infinite-canvas/` with 7 built-in plugins) |
| [`backend/`](backend/) | Go 1.26 · Gin · GORM · Goose · PostgreSQL 16 | Cloud commercial backend: phone auth, Casbin RBAC, single-wallet decimal ledger, six-modality native passthrough gateway |
| [`web/`](web/) | React 19 · TypeScript 7 · `shadcn-admin` (Base UI) · ECharts 6 | Operations admin console mounted at `/console/` across five domains: Dashboard, Billing, Models, Content, System |
| [`website/`](website/) | Astro 6 · Tailwind CSS 4 | Official marketing website and OS-aware download center mounted at `/` |
| [`cli/`](cli/) | Go 1.26 stdlib only | Zero-dependency native `halo` / `halo.exe` binary and Agent Skill ([`cli/skill/SKILL.md`](cli/skill/SKILL.md)) |
| [`contracts/`](contracts/) | OpenAPI 3.1 · JSON Schema | Shared API contracts and Golden Fixtures verified across backend, desktop, and web |
| [`deploy/`](deploy/) | Docker Compose · Alpine 3.23 | Local dev stack and multi-stage single-port production container |
| [`docs/`](docs/) | Markdown · SVG | System architecture ([`architecture.md`](docs/architecture.md)) and UI specifications ([`ui-design.md`](docs/ui-design.md)) |

---

## Quality Gates

Every pull request and release runs the full-stack quality gates defined in [`AGENTS.md`](AGENTS.md) and [`.github/workflows/ci.yml`](.github/workflows/ci.yml):

```bash
cd backend && go vet ./... && go test ./... && go build ./cmd/server
cd ../cli && go vet ./... && go test ./... && go build ./cmd/halo
cd ../desktop && pnpm run plugins:build && pnpm run check:i18n && pnpm run lint && pnpm run typecheck && pnpm test && pnpm run cli:build && pnpm run build
cd ../web && npm run check:i18n && npm run lint && npm run typecheck && npm test && npm run build
cd ../website && npm run check && npm run build
```

---

## Credits & License

The desktop infinite canvas viewport and plugin kernel build upon [`basketikun/infinite-canvas`](https://github.com/basketikun/infinite-canvas) (MIT License). See [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md) for full third-party attributions.

Copyright © 2026 Wuhan EtherVector Tech Co., Ltd. All rights reserved.
