export type DesktopOS = 'win32' | 'darwin' | 'linux';

export interface PlatformRelease {
  platform: DesktopOS;
  label: string;
  shortLabel: string;
  archLabel: string;
  sysReq: string;
  version: string;
  publishedAt: string;
  fileName: string;
  sizeBytes: number;
  sizeText: string;
  sha256: string;
  downloadUrl: string;
  altFileName?: string;
  altSizeText?: string;
  altSha256?: string;
  altDownloadUrl?: string;
  cliFileName: string;
  cliSizeText: string;
  cliSha256: string;
  cliDownloadUrl: string;
  note: string;
}

export const SITE_META = {
  siteName: '哈喽画布 HaloCanvas',
  shortName: '哈喽画布',
  englishName: 'HaloCanvas',
  subtitle: 'AI 多媒体无限画布工作站',
  seoTitle: '哈喽画布 HaloCanvas — AI 多媒体无限画布工作站 · 官方下载',
  seoDescription:
    '哈喽画布（HaloCanvas）把分镜编剧、图像生成、视频生成、零样本配音与本地 FFmpeg 合成放进同一张桌面无限画布，单端口 :19527 原生暴露 MCP 与零依赖 halo CLI。',
  tagline: '把剧本、分镜、配音与成片放进同一张本地无限画布，支持云端直出与自有 BYOK 双轨创作。',
  siteUrl: 'https://halo.etvec.cn',
  consoleUrl: '/console/',
  consoleLabel: '管理后台',
  githubRepoUrl: 'https://github.com/xy200303/halo-canvas',
  githubReleaseUrl: 'https://github.com/xy200303/halo-canvas/releases/tag/v0.1.0',
  sha256SumsUrl: 'https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/SHA256SUMS.txt',
  skillFileUrl: '/skill/SKILL.md',
  currentVersion: '0.1.0',
  publishedDate: '2026-12-26',
  companyName: '武汉以太向量科技有限公司',
  supportEmail: 'support@etvec.cn',
};

const GH_DL = 'https://github.com/xy200303/halo-canvas/releases/download/v0.1.0';

export const PLATFORM_RELEASES: PlatformRelease[] = [
  {
    platform: 'win32',
    label: 'Windows 桌面版',
    shortLabel: 'Windows 版',
    archLabel: 'Windows 10 / 11 (x64)',
    sysReq: '支持自定义安装目录 · 内置 halo.exe 原生 CLI',
    version: '0.1.0',
    publishedAt: '2026-12-26',
    fileName: 'HaloCanvas-Setup-0.1.0-win-x64.exe',
    sizeBytes: 133242185,
    sizeText: '127.1 MB',
    sha256: '5c99a7558489a4264091df7be96b04a7b7c01a5f1631f20ab44582dc933a713f',
    downloadUrl: `${GH_DL}/HaloCanvas-Setup-0.1.0-win-x64.exe`,
    cliFileName: 'halo-windows-amd64.exe',
    cliSizeText: '6.1 MB',
    cliSha256: 'a8fc57d40a3575d9b9a8d0c9ba474c58416222932ac354a3a9cdd291087079b3',
    cliDownloadUrl: `${GH_DL}/halo-windows-amd64.exe`,
    note: 'NSIS 向导安装包，支持选择安装盘符、自动创建桌面快捷方式与内置零依赖 halo.exe 命令行工具。',
  },
  {
    platform: 'darwin',
    label: 'macOS 桌面版',
    shortLabel: 'macOS 版',
    archLabel: 'Apple Silicon (M1 / M2 / M3 / M4)',
    sysReq: 'macOS 13 Ventura 及以上 · 提供 DMG 与免安装 ZIP',
    version: '0.1.0',
    publishedAt: '2026-12-26',
    fileName: 'HaloCanvas-0.1.0-mac-arm64.dmg',
    sizeBytes: 136115914,
    sizeText: '129.8 MB',
    sha256: '20eb95c4780607d36bdfada52f1de4e9ed277ba5376eca52a017582730eccb05',
    downloadUrl: `${GH_DL}/HaloCanvas-0.1.0-mac-arm64.dmg`,
    altFileName: 'HaloCanvas-0.1.0-mac-arm64.zip',
    altSizeText: '125.8 MB',
    altSha256: '4e88adcb4a3ea391cfc5a7a0911cdbe69cc1633b289be2f96a4e2a4898b29705',
    altDownloadUrl: `${GH_DL}/HaloCanvas-0.1.0-mac-arm64.zip`,
    cliFileName: 'halo-darwin-arm64',
    cliSizeText: '5.6 MB',
    cliSha256: 'b64789f58595b3b12b763816686232a419fb596364911b7bbd71b6f64f1949de',
    cliDownloadUrl: `${GH_DL}/halo-darwin-arm64`,
    note: '原生 Apple Silicon 构建，拖入 Applications 即可运行；首次启动如遇未公证提示可执行 xattr -cr /Applications/哈喽画布.app。',
  },
  {
    platform: 'linux',
    label: 'Linux 桌面版',
    shortLabel: 'Linux 版',
    archLabel: 'Ubuntu / Debian / Fedora (x86_64)',
    sysReq: '单文件 AppImage 免安装直跑 · 需 libfuse2',
    version: '0.1.0',
    publishedAt: '2026-12-26',
    fileName: 'HaloCanvas-0.1.0-linux-x64.AppImage',
    sizeBytes: 141605469,
    sizeText: '135.0 MB',
    sha256: '38a4375b0a90723c07217b6652d651fb1d926724c41b5b5bb4c267d4400a441b',
    downloadUrl: `${GH_DL}/HaloCanvas-0.1.0-linux-x64.AppImage`,
    cliFileName: 'halo-linux-amd64',
    cliSizeText: '5.9 MB',
    cliSha256: '2e66a2bdbd92f30de63187ef5bb7fcaa72654331451e8af26248512613101b14',
    cliDownloadUrl: `${GH_DL}/halo-linux-amd64`,
    note: '单文件便携 AppImage，赋予执行权限 chmod +x HaloCanvas-0.1.0-linux-x64.AppImage 后直接启动。',
  },
];

export const HERO_DATA = {
  badge: 'v0.1.0 正式版已发布 · Windows / macOS / Linux 三端同步开放下载',
  title: '把剧本分镜与成片，放进同一张无限画布',
  subtitle:
    '告别在十几个网页标签与剪辑软件之间来回导素材。哈喽画布将六类多模态模型、3D 分镜导演台与本地 FFmpeg 口播主导合成装进桌面工作站，既能用官方云端免配置直出，也能挂载自有 API Key 零抽成创作。',
  highlights: [
    '官方云端直出 + 本地 0 抽成 BYOK 双轨',
    '单端口 :19527 原生暴露 MCP 与 halo CLI',
    '永久软件授权可选 · 单钱包余额不过期',
  ],
  stats: [
    { value: '6 类', label: '多模态原生协议直通' },
    { value: '24 款', label: '分模态一键渠道预设' },
    { value: '7 款', label: '内置画布扩展插件' },
    { value: '19527', label: '单端口本地 MCP 网关' },
  ],
};

export interface PipelineScene {
  tab: string;
  actor: string;
  canvasTitle: string;
  canvasSub: string;
  gatewayTitle: string;
  gatewaySub: string;
  leftNodes: {
    id: string;
    badge: string;
    title: string;
    detail: string;
    metric: string;
    tone: 'sky' | 'emerald' | 'violet' | 'amber';
  }[];
  rightEvents: {
    time: string;
    route: string;
    summary: string;
    status: string;
  }[];
}

export const PIPELINE_SCENES: PipelineScene[] = [
  {
    tab: '短剧分镜成片',
    actor: '导演台模式 · 官方云端通道',
    canvasTitle: '画布节点拓扑 · 赛博雨夜第一集',
    canvasSub: '4 个节点并发就绪 · 自动连线继承角色参考图',
    gatewayTitle: '本地 :19527 网关 & 云端多通道负载',
    gatewaySub: '原生协议直通 · 单钱包十进制精确结算',
    leftNodes: [
      {
        id: 'N-01',
        badge: '文本编剧',
        title: 'DeepSeek V3 拆解 6 镜景别与台词',
        detail: '输出特写 / 中景 / 全景机位提示词与逐句口播文本',
        metric: '1,420 tokens',
        tone: 'sky',
      },
      {
        id: 'N-02',
        badge: '角色定妆',
        title: 'Flux Kontext Pro 锁定主角三视图锚点',
        detail: '生成 2K 角色特征卡，后续所有视频镜头自动引用防变脸',
        metric: '2048×1152',
        tone: 'violet',
      },
      {
        id: 'N-03',
        badge: '配音 + 视频',
        title: 'MiniMax Speech 2.8 口播 + Seedance 2.0 Pro 画面',
        detail: '口播时长 6.2s 自动对齐视频镜头与 0.4s 自然呼吸气口',
        metric: '1080p · 6.6s',
        tone: 'emerald',
      },
      {
        id: 'N-04',
        badge: '本地合成',
        title: '本机 FFmpeg speech-led 无损成片',
        detail: '配乐自动 20% 闪避人声，输出无水印 MP4 直接落入本地硬盘',
        metric: '0 云存储费',
        tone: 'amber',
      },
    ],
    rightEvents: [
      {
        time: '00.12s',
        route: 'POST /gw/v1/chat/completions',
        summary: '按权重路由至主通道，流式返回结构化分镜 JSON',
        status: '200 OK',
      },
      {
        time: '02.40s',
        route: 'POST /gw/v1/images/generations',
        summary: '原片落盘本地 SQLite 资产库，云端仅保留 30 天临时缓存',
        status: '已落盘',
      },
      {
        time: '14.85s',
        route: 'POST /gw/seedance + /gw/v1/audio/speech',
        summary: '异步视频任务完成后按实扣费，失败或超时自动解冻全额退回',
        status: '¥ 精确结算',
      },
      {
        time: '16.10s',
        route: 'LOCAL /api/halo/media/compose-video',
        summary: '本机 CPU/GPU 合成音画与字幕，不占云端带宽与存储配额',
        status: '导出完成',
      },
    ],
  },
  {
    tab: '爆款链接复刻',
    actor: '复刻工坊 · 防变脸续拍',
    canvasTitle: '短视频拆镜与角色替换工作流',
    canvasSub: '链接解析 -> 帧级拆镜 -> 尾帧无缝续拍',
    gatewayTitle: '本地视觉分析 & 异步任务编排',
    gatewaySub: '127.0.0.1:19527 本地执行',
    leftNodes: [
      {
        id: 'R-01',
        badge: '链接导入',
        title: '导入公开短视频链接并提取音轨',
        detail: '支持抖音、小红书、B站、快手、视频号、YouTube、X 公开作品',
        metric: '原始音画分离',
        tone: 'sky',
      },
      {
        id: 'R-02',
        badge: '智能拆镜',
        title: '镜头切分 + SenseVoice 毫秒级台词转写',
        detail: '自动标注每镜景别（特写 / 近景 / 中景 / 全景）与时间戳',
        metric: '8 镜分镜卡',
        tone: 'violet',
      },
      {
        id: 'R-03',
        badge: '尾帧续拍',
        title: '提取上一镜精确尾帧 + 最多 4 张参考图续拍',
        detail: '锁定人物服装、场景与道具标签，消除跨镜头人物漂移',
        metric: '帧间连续',
        tone: 'emerald',
      },
    ],
    rightEvents: [
      {
        time: '00.35s',
        route: 'halo replica import <url>',
        summary: '拉取媒体流至本地工作区并生成缩略波形图',
        status: '本地缓存',
      },
      {
        time: '01.90s',
        route: 'halo replica split --video <key> --shots 8',
        summary: '生成带景别锚点与台词脚本的无限画布节点组',
        status: '8 节点入图',
      },
      {
        time: '09.20s',
        route: 'BYOK / 自有火山方舟 & 可灵密钥',
        summary: '会员使用本地沙盒脚本直连上游厂商，平台零抽成零中转',
        status: '0 积分消耗',
      },
    ],
  },
  {
    tab: 'Agent MCP 驱动',
    actor: 'Claude Code / Cursor / halo CLI',
    canvasTitle: '外部 AI 编程助手直控无限画布',
    canvasSub: '单端口 Streamable HTTP /mcp 实时双向同步',
    gatewayTitle: '127.0.0.1:19527 统一工具协议',
    gatewaySub: '无需安装 Node.js · runtime.json 自动服务发现',
    leftNodes: [
      {
        id: 'M-01',
        badge: '自动发现',
        title: '读取 ~/.halocanvas/runtime.json 握手',
        detail: '桌面端启动即挂载单端口网关，零多进程端口膨胀',
        metric: ':19527/mcp',
        tone: 'sky',
      },
      {
        id: 'M-02',
        badge: '批量建图',
        title: 'Agent 调用 MCP 工具创建节点、连线与自动排版',
        detail: '一句自然语言让外部 Agent 铺好整套分镜树并触发批量生成',
        metric: 'halo layout tidy',
        tone: 'emerald',
      },
      {
        id: 'M-03',
        badge: '多端分发',
        title: '生成完毕自动汇总至 7 平台创作者发布草稿箱',
        detail: '默认草稿确认保护，严格适配 X 280 字限制与各平台封面规范',
        metric: '安全草稿保护',
        tone: 'amber',
      },
    ],
    rightEvents: [
      {
        time: '00.01s',
        route: 'halo skill install',
        summary: '一键将 SKILL.md 写入本机 Claude / Cursor / Codex 技能目录',
        status: '已注册',
      },
      {
        time: '00.08s',
        route: 'POST http://127.0.0.1:19527/mcp',
        summary: 'Streamable HTTP 标准协议暴露画布读写、拆镜、配音与合成工具',
        status: 'MCP 活跃',
      },
      {
        time: '00.42s',
        route: 'Ed25519 硬件指纹离线验签',
        summary: '断网环境下仍可离线校验永久会员权益与本地 BYOK 解锁状态',
        status: '离线可用',
      },
    ],
  },
];

export const WORKFLOW_STEPS = [
  {
    title: '剧本拆镜',
    desc: '输入故事梗概或参考视频链接，自动拆出分镜卡、景别与口播台词。',
  },
  {
    title: '角色定锚',
    desc: '生成角色与场景参考图并在画布连线，后续镜头自动继承特征防变脸。',
  },
  {
    title: '多模态并发',
    desc: '图像、视频、配音、配乐六类模型在同一视口并发出片，失败自动容灾切换。',
  },
  {
    title: '口播主导合成',
    desc: '本地 FFmpeg 按配音真实时长对齐画面与 0.4s 气口，BGM 自动闪避人声。',
  },
  {
    title: '备份与分发',
    desc: '原片落盘本地硬盘，轻量画布拓扑同步云端，一键推送 7 大创作者平台草稿。',
  },
];

export const CAPABILITY_CARDS = [
  {
    title: '无限画布与 3D 分镜导演台',
    desc: '38px 无边框默认全屏视口，进入画布自动收起全局侧栏释放 100% 创作视野。内置 3D 导演台（director-desk）推演多机位角度、360° 全景视口（panorama）与 Markdown/Mermaid 多格式富文本卡片。',
    tags: ['100% 沉浸视口', '3D 机位推演', '360° 全景', '7 款内置扩展插件'],
    featured: true,
  },
  {
    title: '六类多模态原生协议直通',
    desc: '细分文本对话、图像生成、视频生成、语音转写（ASR）、语音合成（TTS）与音乐生成（Music）六大模态。原生直通 OpenAI、Anthropic、Gemini、Seedance、可灵、Vidu、Suno、MiniMax 等上游协议，支持权重负载均衡与故障秒级切换。',
    tags: ['文本 / 图像 / 视频', 'ASR / TTS / 配乐', '多渠道智能容灾'],
    featured: false,
  },
  {
    title: 'FFmpeg 口播主导成片（speech-led）',
    desc: '拒绝机械倍速挤压人声。合成引擎以每镜配音真实时长为基准并预留 0.4 秒呼吸气口，画面自动裁切或平滑慢放补齐，背景音乐在人声出现时自动降至 20% 音量。',
    tags: [],
    featured: false,
  },
  {
    title: '链接复刻与尾帧防变脸续拍',
    desc: '导入主流短视频平台链接即可拆解镜头景别与台词脚本；续拍时自动提取上一镜精确尾帧，叠加最多 4 张人物、场景、道具参考图，解决长短剧跨镜头人物跳变痛点。',
    tags: [],
    featured: false,
  },
  {
    title: '零样本音色克隆与毫秒级字幕',
    desc: '支持本地 Qwen3-TTS 零样本声音复刻与云端高拟真配音双通道，上传数秒干声即可固定专属旁白音色，配合 SenseVoice 毫秒级语音转写自动生成时间轴字幕。',
    tags: [],
    featured: false,
  },
  {
    title: '自有 BYOK 零抽成 + 单钱包公平计费',
    desc: '云端采用单钱包十进制人民币精确核算，余额永不过期；开通会员或永久授权版后，可直接填入自有厂商 API Key（内置 16 款一键脚本预设），本地直连上游零差价。',
    tags: ['16 款 BYOK 预设', '永久软件授权可选', '到账余额不过期'],
    featured: false,
  },
];

export const FEATURE_MODULES = [
  {
    id: 'canvas-engine',
    eyebrow: '空间化创作视口',
    title: '一张无限画布，装下从灵感到成片的全部节点',
    desc: '传统线性时间轴很难管理多分支抽卡与角色设定。哈喽画布把提示词、参考图、候选视频、配音干声和剪辑合成器变成自由排布的空间节点，哪一镜不满意就原地拉出新分支对比，保留完整创作上下文。',
    points: [
      '启动默认全屏沉浸，进入画布自动隐藏全局导航，把每一像素留给作品画面。',
      '内置 director-desk（3D 导演台多机位推演）、panorama（360° 全景环境预览）、multi-format-renderer（剧本大纲与分镜表渲染）等 7 款官方扩展插件。',
      '作品广场支持分享画布拓扑、一键复刻同款节点流、点赞与评论互动。',
    ],
    codeTitle: '内置 7 款画布扩展插件',
    codeLines: [
      'director-desk          # 3D 摄影机位与景别推演导演台',
      'panorama               # 360° 全景球面场景预览视口',
      'multi-format-renderer  # Markdown / Mermaid / HTML / 代码卡片',
      'template               # 一键套用短剧、漫剧、口播工作流模板',
      'themes                 # 暗夜影棚 / 纯净浅色主题即时切换',
      'api-stats              # 本地与云端模型耗时及 Token 实时统计',
      'webdav-sync            # 自建 WebDAV 私有网盘双向备份',
    ],
  },
  {
    id: 'dual-track-models',
    eyebrow: '双轨模型架构',
    title: '开箱即用官方云端，或挂载自有密钥零抽成直连',
    desc: '新手无需申请任何海外卡或 API 账号，登录即可调用官方云端多模态通道；重度工作室解锁会员或永久授权版后，可在客户端挂载自有 API Key，在本地 JS 沙盒中直连上游接口，平台不经手密钥也不收取任何算力差价。',
    points: [
      '六类模态清晰解耦：文本对话、图像生成、视频生成、语音转写（ASR）、语音合成（TTS）、音乐生成（Music）。',
      '内置 DeepSeek、通义万相、Kimi、智谱 CogVideoX、豆包 Seedream/Seedance、硅基流动、OpenAI Sora、Gemini Veo、可灵、Vidu、ElevenLabs 等 16 款一键脚本预设。',
      '云端网关支持同模型多渠道按优先级与权重智能负载，单渠道异常自动无缝故障转移。',
    ],
    codeTitle: '六类多模态原生协议直通',
    codeLines: [
      'Text   -> OpenAI Chat / Responses · Anthropic Messages · Gemini',
      'Image  -> OpenAI Images / Edits · Flux Kontext · Seedream',
      'Video  -> Seedance · Kling (可灵) · Vidu · Sora · Gemini Veo',
      'TTS    -> MiniMax Speech 2.8 · ElevenLabs · 本地 Qwen3-TTS',
      'Music  -> Suno v4 影视配乐与歌曲生成',
      'ASR    -> SenseVoice / Whisper 毫秒级语音转写字幕',
    ],
  },
  {
    id: 'ffmpeg-replica',
    eyebrow: '剪辑与复刻工坊',
    title: '口播主导无损合成，链接导入一键拆镜续拍',
    desc: '不再为了对齐配音而把人声加速成“花栗鼠”。本地 FFmpeg 合成引擎坚持以自然口播节奏主导画面时长，配合短视频链接拆镜与尾帧锚点续拍，把短剧与知识口播成片效率提升数倍。',
    points: [
      'speech-led 口播对齐：自动按每句配音时长 + 0.4s 气口裁切或平滑慢放画面，背景音乐自动 20% 闪避淡出。',
      '支持抖音、小红书、B站、快手、视频号、YouTube、X 链接导入，自动拆解镜头景别与台词。',
      '防变脸续拍：自动截取上一镜精确尾帧 + 最多 4 张角色/场景/道具标签参考图无缝衔接下一镜。',
    ],
    codeTitle: '命令行一键拆镜与合成示例',
    codeLines: [
      '$ halo replica import "https://v.douyin.com/xxxxxx/"',
      '$ halo replica split --video import_vid_01 --shots 6',
      '$ halo voice synth --text "雨夜霓虹映在车窗上" --voice narrator_01',
      '$ halo tool call canvas_compose_video --input \'{"segments":[{"videoNodeId":"v1","voiceNodeId":"a1"}],"fit":"audio","musicVolume":0.2}\'',
    ],
  },
  {
    id: 'mcp-cli',
    eyebrow: 'Agent 原生可编程',
    title: '单端口 :19527，同时驱动桌面端、MCP 与原生 halo CLI',
    desc: '哈喽画布拒绝在用户电脑上启动一堆散乱的本地子服务。客户端主进程仅监听单一端口 127.0.0.1:19527（自动写入 ~/.halocanvas/runtime.json），同时暴露 Streamable HTTP /mcp 与 REST 工具链，随包附带 Go 纯标准库编译的零依赖 halo 原生二进制。',
    points: [
      '无需用户安装 Node.js 或 Python 环境，装好桌面客户端即自带原生 halo / halo.exe 命令行工具。',
      '一行 halo skill install 即可让 Claude Code、Cursor、Codex 或 Antigravity 直接读懂并操控你的画布。',
      '内置 7 平台创作者发布中心（抖音、小红书、B站、视频号、快手、YouTube、X），默认草稿保护防误发。',
    ],
    codeTitle: '接入 Claude Code / Cursor MCP 配置',
    codeLines: [
      '{',
      '  "mcpServers": {',
      '    "halocanvas": {',
      '      "type": "streamable-http",',
      '      "url": "http://127.0.0.1:19527/mcp"',
      '    }',
      '  }',
      '}',
    ],
  },
  {
    id: 'local-first-billing',
    eyebrow: '本地优先与透明商业模型',
    title: '原片落盘本地硬盘，单钱包余额永不过期',
    desc: '高清视频与工程数据库（内置 node:sqlite WAL）全部保存在你自己的电脑上，支持 14 天滚动自动本地备份与轻量画布拓扑云同步。商业计费公开透明，无暗坑过期清零套路。',
    points: [
      '全栈采用十进制精确核算的单桶钱包，充值与套餐赠送的到账算力额度永不过期。',
      '生成任务实行“预冻结 -> 成功实扣 -> 失败/超时自动全额解冻退回”，每一笔流水在客户端内实时可查。',
      '提供月卡、季卡、年卡与终身有效的「永久权益授权版」（Ed25519 硬件指纹离线验签，终身解锁 BYOK / MCP / CLI / 去水印与会员算力折扣）。',
    ],
    codeTitle: '本地数据目录结构（100% 自主可控）',
    codeLines: [
      '~/.halocanvas/',
      '├── runtime.json          # 本地单端口网关自动发现描述文件',
      '├── halocanvas.sqlite     # node:sqlite WAL 本地商业与偏好存储',
      '├── projects/             # 无限画布工程拓扑与 14 天自动备份',
      '└── assets/               # 本地高清生成原片、配音干声与成片',
    ],
  },
];

export const FAQ_ITEMS = [
  {
    q: '官方云端算力与本地自有 BYOK 模式有什么区别？',
    a: '官方云端模式开箱即用，无需自己注册各家大模型账号或配置境外支付，登录即可按实际用量调用全部六类多模态模型；本地 BYOK（Bring Your Own Key）模式面向会员与永久授权用户开放，你可以把自己在 DeepSeek、火山方舟、阿里云、OpenAI、Anthropic、可灵等平台申请的 API Key 填入客户端本地沙盒直连上游，哈喽画布不经手请求也不收取任何算力抽成。',
  },
  {
    q: '永久权益授权版包含哪些内容？算力额度会过期吗？',
    a: '永久权益授权版一次买断即可终身解锁全部软件会员能力（包括本地 BYOK 自有渠道、127.0.0.1:19527 本地 MCP 服务、原生 halo CLI、导出视频与图片去除品牌水印、会员专属模型与官方算力折扣），支持最多 3 台设备授权与离线 Ed25519 验签。开卡一次性赠送 ¥50.00 算力额度（按默认汇率折合 5,000 积分），所有进入钱包的余额均永不过期；后续如需继续使用官方云端算力，按需购买算力充值包即可，当然也可以全程使用自有 BYOK 零成本出片。',
  },
  {
    q: '我的画布工程和生成的图片、视频保存在哪里？断网能打开吗？',
    a: '所有生成的原片素材、配音音频、FFmpeg 导出成片与画布工程默认保存在你本机硬盘（并带有保留 14 天的每日自动本地备份），断网状态下依然可以正常打开历史画布、查看本地素材或调用局域网/本地模型（如本地 Qwen3-TTS 与 Ollama）。云端同步仅上传轻量的画布节点拓扑 JSON 与缩略图，云端生成的媒体原片在对象存储中临时缓存 30 天供客户端自动拉取落盘。',
  },
  {
    q: '如何在 Cursor、Claude Code 或终端里用命令行操控哈喽画布？',
    a: '桌面客户端安装目录的 resources/bin 下已内置零依赖原生 halo（Windows 为 halo.exe）命令行工具，下载页也提供了独立二进制包。先启动哈喽画布桌面客户端，在终端执行 halo status 即可确认连接状态；执行 halo skill install 可自动安装 Agent Skill，或将 http://127.0.0.1:19527/mcp 填入任意支持 Streamable HTTP 的 MCP 客户端。',
  },
  {
    q: 'macOS 或 Windows 首次安装时提示“未知发布者 / 无法验证开发者”怎么办？',
    a: '当前公开安装包在 Windows 上点击“更多信息 -> 仍要运行”即可正常启动 NSIS 安装向导；在 macOS Apple Silicon 上将应用拖入“应用程序”文件夹后，如遇系统拦截，打开终端执行 xattr -cr "/Applications/哈喽画布.app" 后即可正常打开。你可以在下载页核对每个安装包的 SHA-256 校验值确保文件未经篡改。',
  },
];

export const CHANGELOG_RELEASES = [
  {
    version: 'v0.1.0',
    publishedAt: '2026-12-26',
    isLatest: true,
    platforms: ['Windows x64', 'macOS Apple Silicon', 'Linux x64'],
    summary: '哈喽画布（HaloCanvas）首个正式版本发布，打通桌面无限画布工作站、分模态渠道预设与连通性探测、视频尾帧连续续接、六模态原生协议网关、单钱包十进制商业计费与单端口 MCP / halo CLI 工具链。',
    highlights: [
      '桌面无限画布工作站：38px 无边框全屏沉浸视口，内置 3D 导演台（director-desk）、360° 全景视口（panorama）、多格式文档渲染卡片等 7 款画布扩展插件，支持视频节点一键提取尾帧多段连续续接，以及作品广场分享、点赞、评论与同款复刻。',
      '分模态渠道管理与双轨 BYOK：对齐后台采用「官方云端 / 文本模型 / 生图模型 / 生视频模型 / 语音音频」分模态配置架构，内置 24 款主流厂商预设并支持一键零扣费测试连通。',
      '多媒体工坊能力：内置 FFmpeg speech-led 口播主导无损成片（+0.4s 气口对齐与 BGM 20% 自动闪避）、7 平台短视频链接导入拆镜、零样本音色克隆及 7 平台创作者发布草稿箱。',
      '单端口 :19527 MCP 与零依赖 Go 原生 halo CLI：无需安装 Node.js 环境，一键接入 Claude Code、Cursor 与外部自动化工作流。',
      '透明单钱包计费与离线权益验签：十进制人民币精确结算、预冻结与失败自动退回、到账额度不过期，支持 Ed25519 硬件指纹离线会员验签与客户端平滑在线更新（后续遵循 0.1.x 小版本节奏迭代）。',
    ],
  },
];
