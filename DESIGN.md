# DESIGN.md — 哈喽画布（HaloCanvas）可直接检查的 UI 工程规范

> 依据 [UI Notes](https://ui.im0o.top/llms.txt) 目录按需整理，结合当前仓库技术栈（`web/`：React 19.3.1 + Ant Design 6.7.2 + ECharts 6.1.0；`desktop/`：Electron 45.6.1 + React 19.3.1 + 无限画布）制定。  
> 本文档与 [AGENTS.md](./AGENTS.md)、[docs/ui-design.md](./docs/ui-design.md) 同步生效，所有条款均给出**数值阈值**与**代码 / 浏览器可直接判定的通过标准**。

---

## 1. 设计简报与技术栈范围

**一句话定位**：面向创作者与商业运营人员的高信息密度桌面无限画布（`desktop/`，暗色沉浸优先）与工作台运营后台（`web/`，明暗双主题 + 224px 石墨固定侧栏），动效克制利落、控件克制无冗余说明小字，核心数字与金额全程等宽对齐。

- **运营后台 (`web/`)**：唯一组件库为 `antd@6.7.2`，主题令牌集中于 `web/src/theme/antdTheme.ts`，全局语义变量与布局类集中于 `web/src/index.css`，禁止混入第二套 UI 组件库或行内硬编码 HEX 颜色。
- **桌面客户端 (`desktop/`)**：标准无边框 38px 顶栏 + 暗色画布主视口，所有画布扩展通过 `@infinite-canvas/plugin-sdk` 声明式注入，不侵入视口主干。

---

## 2. 语义令牌与尺度基线（Minimal Semantic Tokens & Scales）

### 2.1 表面与带色调中性灰（Surface & Color · `tinted-neutrals` / `contrast-ratio-wcag`）
禁用无色相纯灰（`#000000`、`#181818`、`#f5f5f5`），所有中性背景与边框混入微冷蓝石墨色相（60% 底色 / 30% 容器面 / 10% 强调色）：

| 语义令牌 | Light (`:root`) | Dark (`[data-theme='dark']`) | 用途与对比度要求 |
| :--- | :--- | :--- | :--- |
| `--halo-bg-layout` / `colorBgLayout` | `#F5F6F8` | `#0D0F14` | 页面根画布底色（同步涂在 `html, body`） |
| `--halo-bg-surface` / `colorBgContainer` | `#FFFFFF` | `#141720` | 一级卡片、表格与设置主容器 |
| `--halo-bg-subtle` | `#F8F9FB` | `#191D28` | 表头、代码底块、列表项悬停浅底色 |
| `colorBgElevated` | `#FFFFFF` | `#1B1F2B` | 弹窗、抽屉、下拉菜单等浮层（暗色下比底层更亮） |
| `--halo-ink` / `colorText` | `#13161F` | `#EDF0F7` | 主正文与核心数值（对比度 `>= 12:1`） |
| `--halo-ink-secondary` / `colorTextSecondary` | `#525866` | `#99A1B3` | 字段说明、表头、常规状态文字（对比度 `>= 4.8:1`） |
| `--halo-ink-tertiary` / `colorTextTertiary` | `#7D8494` | `#6E778A` | 占位符、辅助时间戳（禁用于必填说明，对比度 `>= 3.2:1`） |
| `--halo-border` / `colorBorder` | `#E2E5EC` | `#252A38` | 卡片与输入框外框（`1px solid`，控件边界对比度 `>= 3:1`） |
| `--halo-border-subtle` / `colorBorderSecondary` | `#ECEEF3` | `#1D222E` | 区块级弱分割线、表格行分隔 |
| `--halo-accent` / `colorPrimary` | `#1D5BD6` | `#4B83F2` | 唯一主强调色（仅用于主 CTA、激活态与焦点环） |
| 语义状态色 (`Success / Warning / Error`) | `#0E8A5F` / `#B97309` / `#C92A2A` | `#2AC38B` / `#F5A524` / `#F46666` | 仅用于需关注的业务异常、涨跌与校验报错 |

### 2.2 字体与排版尺度（Typography · `hierarchy-weight-tracking` / `tabular-numbers`）
全仓仅限两套字体族，字阶收敛为 4 档，行高全部采用无单位倍数（支持浏览器 200% 字号放大不重叠）：

- **UI 无衬线 (`--halo-font-sans`)**：`-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei UI', 'Microsoft YaHei', sans-serif`
- **代码与金额等宽 (`--halo-font-mono`)**：`'JetBrains Mono', 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace`
- **字阶与行高**：
  1. 页面主标题 / 看板大数：`24px–28px`，`font-weight: 600`，`line-height: 1.2–1.35`，`letter-spacing: -0.02em`
  2. 区块 / 弹窗标题（`.pm-block-title`）：`16px`，`font-weight: 600`，`line-height: 1.4`，`letter-spacing: -0.01em`
  3. 正文 / 表格 / 表单控件：`14px`，`font-weight: 400/500`，`line-height: 1.5715`
  4. 徽标 / 代码片段 / 辅助元信息下限：`12px–13px`（**严禁出现 `< 12px` 字号**）
- **数字对齐**：全局 `body` 与所有金额、倍率、配额、计数器、表格数值列强制开启 `font-variant-numeric: tabular-nums`。

### 2.3 间距、栅格与同心圆角（Spacing & Geometry · `padding-gap-proximity` / `concentric-radius`）
- **4/8px 步进**：内联图标间距 `6px`，同组控件间距 `8px–12px`，卡片内边距 `20px 24px`（窄筛选栏 `16px 20px`），主工作区内边距 `24px`（`<= 768px` 收为 `16px`）。
- **3 倍分组留白律**：同一字段内标签与控件间距 `4px–6px`；同组相邻设置行间距 `4px–8px`；跨语义分组间距 `20px–24px`（约为组内间距的 `3x`）。
- **同心圆角（`r_in = max(4px, r_out - padding)`）**：登录外框 `14px` → 弹窗 `12px` → 一级卡片 `.pm-table-card` / `.pm-block-card` `10px` → 标准按钮/输入框/行悬停块 `8px` → 小号标签/胶囊 `6px` → 行内 `<code>` `4px`。
- **控件高度**：紧凑 `28px`、标准 `36px`、大号登录主按钮 `42px`；图标库在 `web/` 统一使用 `@ant-design/icons`（`16px` 导航图标 / `14px` 按钮图标）。

### 2.4 层级、阴影与 Z-Index（Elevation & Layering · `border-shadow-surface` / `dark-mode-elevation`）
- **静态卡片零阴影**：页面内平铺的 `.pm-filter-card`、`.pm-table-card`、`.pm-block-card` 与全部按钮统一 `box-shadow: none`，仅靠底色面差与 `1px` 细边框区分边界。
- **浮层才用阴影**：阴影仅限 `Dropdown`、`Popover`、`Modal`、`Drawer` 与画布悬浮工具栏使用；暗色模式下浮层必须切换至更浅的 `colorBgElevated`（`#1B1F2B`）并配 `1px` 边框。
- **固定 Z-Index 阶梯**：基础内容 `0` → 表格冻结列 / 粘性表头 `10` → 角落切换器 `15` → 固定顶栏/侧栏 `100` → 下拉菜单/Popover `1000` → Modal/Drawer `1000–1050` → Toast/Message `1100`。

### 2.5 动效与无障碍基线（Motion & A11y · `easing-asymmetric-exit` / `focus-ring-visible` / `reduced-motion-fallback`）
- **时长与曲线**：悬停色变 `140ms ease`；浮层/面板展开 `200ms–240ms cubic-bezier(0.22, 1, 0.36, 1)`（快启慢停）；收起退场 `150ms cubic-bezier(0.4, 0, 1, 1)`。禁止使用匀速 `linear` 做位移或缩放。
- **焦点与减动效**：全局仅用 `:focus-visible` 绘制 `2px solid var(--ant-color-primary)` 焦点环（鼠标点击不残留外框）；命中 `@media (prefers-reduced-motion: reduce)` 时关闭位移与缩放过渡，仅保留透明度变化与加载指示器。

---

## 3. 必守底线规则（`foundation` + `anti-slop`）

每条规则均对应 [UI Notes](https://ui.im0o.top/llms.txt) 原始案例 ID，作为代码评审与 `ui-review` 的硬门槛：

### 3.1 去 AI 味三条铁律（`anti-slop`，零容忍）

1. **按钮按对齐边排序（`button-weight-order`）**
   - **规则**：主按钮必须贴紧容器对齐锚点边，向内按 `Primary → Secondary → Tertiary/取消` 递减。
   - **检查标准**：右对齐的弹窗页脚（`Modal` footer）与表格卡片右上角工具栏，最右侧必须是唯一主按钮，左侧放「取消」或次级动作；左对齐的设置页底部保存栏，主按钮「保存设置」贴左对齐在标签/控件起始轴上。
2. **禁止左侧彩色高亮竖条（`left-accent-bar-slop`）**
   - **规则**：严禁在提示条、设置分组标题、卡片或导航选中项左侧加 `3px–4px` 彩色 `border-left`。
   - **检查标准**：全仓 CSS / JSX 搜索 `border-left` / `borderInlineStart` 不得出现 `> 1px` 的彩色装饰竖条；侧栏激活态使用内缩圆角胶囊底色（`border-radius: 8px` + `activeBarBorderWidth: 0`）。
3. **去模型腔与冗余小字文案（`writing-ui-copy`）**
   - **规则**：删掉解释显而易见字段的灰色副标题、套话提示横幅（`<Alert>`）和装饰性 emoji；所有标题、按钮、表单标签、单句气泡提示与单句 Toast **末尾严禁带中文句号（`。`）**（仅两句及以上的完整段落才用句号）。
   - **检查标准**：配置项标签已能说明含义（如「允许新用户注册」「客服支持邮箱」）时，下方不得再堆砌一行重复解释的小字；Modal 确认按钮禁止泛写「确定」，必须写明具体动宾后果（如「保存渠道」「覆盖所选价格 (3)」）（联动 `action-led-button-copy`）。

### 3.2 布局、表单与视觉焦点底线（`foundation`）

4. **单行键值对齐设置布局（`key-value-alignment` + `divider-whitespace`）**
   - **规则**：系统设置与偏好页采用「一行一个配置」的水平双轴布局（最大阅读宽度 `760px`，左侧名称轴，右侧控件轴），同组相邻配置项用 `4px–6px` 间距与悬停浅底色区分，**禁止每行都画实色分割线**；仅在不同语义分组之间保留 `1px` 弱分割线与 `20px–24px` 留白。
   - **检查标准**：设置页内不得把开关、数字框、长 URL 混排成参差不齐的 3 列网格；组内单行无 `border-bottom`。
5. **输入框按预期内容配宽（`proportional-inputs` + `label-vs-placeholder`）**
   - **规则**：字段名称必须独立展示在 `label` 上，禁止塞进 `placeholder` 充当标签；输入框宽度必须与数据长度匹配，禁止在宽容器内把短数字框拉满 `100%`。
   - **检查标准**：端口 / 天数 / 小时 / 体积上限 / 倍率框宽控制在 `130px–190px`；下拉枚举与邮箱控制在 `220px–280px`；完整 URL / Endpoint 控制在 `360px–440px`。
6. **减少卡片嵌套与重边框（`nested-cards-hairline`）**
   - **规则**：同一视口卡片嵌套不超过 2 层；卡片内部子分区（如弹窗内对比区、折叠高级区）改用 `--halo-bg-subtle` 底色差或 `1px` 弱描边，禁止重边框套重边框。
7. **单一主按钮与状态标签克制（`button-hierarchy` + `selective-status-signal` + `colorblind-redundant-signal`）**
   - **规则**：同一卡片、工具栏或弹窗同时只能有 **1 个**蓝色主按钮（筛选栏「查询」按钮使用石墨深灰 `.pm-ink-btn` 避让表格区「新建」主按钮）；列表中「已启用 / 正常 / 已同步」等常态项优先用克制中性灰或低饱和标签，高饱和黄/红徽标仅留给「冲突 / 熔断 / 失败 / 欠费」等需人工介入的异常项，且状态必须附带明确文字，不单靠红绿圆点区分。
8. **Flex 最小宽度与宽表冻结（`line-clamp-flex` + `sticky-column`）**
   - **规则**：所有包含单行省略或长串 ID 的 Flex 子项必须声明 `min-width: 0`；横向宽表（`scroll.x`）首列身份标识与末列操作栏固定（`fixed: 'left' | 'right'`）。
9. **筛选与二级视图同步 URL（`url-state-back-behaviour`）**
   - **规则**：所有列表页的搜索词、`page`、`page_size`、模态分类与数据字典二级下钻参数（如 `?dict=code`、`?tab=billing`）必须写入 `URLSearchParams`，刷新页面与浏览器后退不丢失当前上下文。
10. **防抖动滚动槽、滚动链隔离与暗色原生控件（`scrollbar-gutter-stable` + `overscroll-contain` + `dark-color-scheme-scrollbar` + `root-canvas-background`）**
    - **规则**：主滚动区（`.pm-app-main`）声明 `scrollbar-gutter: stable` 防止内容增减引发整页左右横跳；弹窗与抽屉滚区声明 `overscroll-behavior: contain` 切断背景滚动链；`html` 根节点同步承载背景色并在暗色主题下声明 `color-scheme: dark`。
11. **悬停零位移与静态容器禁手型（`hover-layout-shift` + `static-hover-trap` + `interactive-user-select`）**
    - **规则**：悬停或激活切换不得临时修改 `padding` / `border-width` 挤动相邻元素；未绑定点击事件的卡片绝不加 `cursor: pointer` 或悬停上浮；按钮、Tab、Segmented、分页器开启 `user-select: none`，而 ID、流水号、错误日志必须保持可自由框选复制。
12. **表单失焦校验、报错保留输入与两层披露上限（`inline-validation` + `recoverable-error-state` + `max-two-level-disclosure`）**
    - **规则**：提交报错时保留用户已填全部内容并直白提示原因；交互层级严格封顶 **2 层**（主页面 → 1 层 `Modal` 或 `DetailDrawer`），严禁「弹窗里再套表单弹窗」或「抽屉里再弹抽屉」。

> **明确排除的 `foundation` 条目及原因**：
> - `mobile-web-polish`、`stable-mobile-viewport-units`：本产品为 Electron 桌面端 + 桌面优先 Web 运营后台，非移动端 H5 营销站（后台保留响应式断点但不设底部常驻 Tab Bar）。
> - `matched-font-fallback`：全栈直接使用操作系统原生中日韩与西文系统字体栈 + 本机等宽字体栈，不阻塞加载远程大体积 WebFont，天然零字体替换重排。

---

## 4. 常见控件选用矩阵（`usage`）

遇到相似控件时按以下职责边界唯一选用，禁止混用：

| 对比维度 | 选用控件 A | 选用控件 B | 仓库落地约定 |
| :--- | :--- | :--- | :--- |
| **新建 / 编辑 / 确认 vs 只读详情** (`modal-vs-drawer`) | **居中 `Modal`**：新建实体、编辑配置、价格冲突对比确认、高风险删除确认 | **右侧 `DetailDrawer`**：查看单条完整记录详情、JSON 载荷与关联明细 | `web/src/` 全仓唯一 `<Drawer>` 封装在 `components/DetailDrawer.tsx`，严禁用 Drawer 做新建或编辑表单 |
| **分段控制器 vs 底线标签页** (`tabs-vs-segmented`) | **`Segmented`**：`2–5` 个短词互斥视图或模态筛选（如「全部 / 文本 / 生图 / 生视频 / 音频」、登录「密码 / 短信」） | **底线 `Tabs`**：承载独立表单区块或多面板切换（如系统配置的 4 个分类选项卡） | `Segmented` 选项不超过 5 项且每项 `<= 5` 个汉字；多分组长内容一律用 `Tabs` |
| **即时开关 vs 勾选框** (`switch-vs-checkbox`) | **`Switch`**：表格行内即时生效的启停开关，或系统设置中语义明确的二元功能开关 | **`Checkbox`**：表格/对比弹窗的多行批量勾选、权限树三态勾选（`tree-tri-state-check`） | 价格同步对比弹窗逐行选择是否覆盖必须使用 `Checkbox`（`Table rowSelection`） |
| **纯文本提示 vs 交互浮层** (`popover-vs-tooltip`) | **`Tooltip`**：悬停/聚焦触发的纯文本只读短补充（无链接、无按钮） | **`Popover` / `Popconfirm`**：内含确认按钮、复制动作或链接的点击触发浮层 | 严禁往 `Tooltip` 内塞按钮或外链 |
| **轻量回执 vs 驻留通知** (`toast-vs-notification`) | **`message` (Toast)**：保存成功、已复制、无差异提示等用户主动点击后的单句短回执（2–3s 自动消失） | **`notification` / 行内持久状态**：异步长任务失败、上游渠道连续熔断等错过会漏事的提醒 | Toast 文案控制在 18 字以内且末尾不带句号 |
| **列表下钻 vs 抽屉 vs 分栏** (`master-detail-drawer-page`) | **二级推进列表（Drill-Down）**：如「数据字典」先看一级字典分类列表，点击「管理字典项」进入二级明细表（同步 `?dict=code`） | **右侧抽屉（Drawer）**：宽表格单行「查看」只读属性 | 取消窄屏拥挤的左右双表硬分栏，保持主表横向呼吸感 |
| **列表翻页方式** (`pagination-loadmore-infinite`) | **服务端 `Pagination`**：运营后台所有数据表（`page` + `page_size <= 200`，支持跳页与总条数核查） | **按需虚拟加载**：仅限桌面端画布历史流或超长日志流 | 运营后台表格严禁使用无限滚动 |

---

## 5. 适用细节打磨与灵感标本（`craft` + `inspiration`）

结合桌面画布与商业运营后台场景，启用以下 8 条 `craft` 规则与 2 个 `inspiration` 交互标本：

1. **输入框固定前后缀（`input-affix`）**：货币金额（`¥`）、倍率（`×`）、时长（`小时` / `天`）、体积（`MB`）与积分汇率（`1 元 = ... 积分`）统一放进输入框固定前后缀，不在标签里重复堆括号说明。
2. **折叠低频高级选项（`progressive-disclosure`）**：渠道新建/编辑弹窗首屏聚焦厂商预设、协议、Base URL 与 API Key；模型映射 JSON、自定义请求头、成本系数等低频参数收入底部可展开折叠区。
3. **刷新保留旧列表防塌陷（`keep-previous-data-refetch`）**：表格翻页、切模态筛选拉取新数据时保留当前行高度并叠加 `Table loading` 轻遮罩，禁止先清空数组把页面塌陷成空白区。
4. **密钥掩码展示（`secret-field`）**：API Key、Webhook 密钥与兑换卡密以等宽字体掩码或 `Input.Password` 展示，禁止在表格主视图裸露完整长密钥。
5. **标签单行防撑爆（`tag-overflow`）**：表格单行模型列表或能力标签超出 `3` 枚时收敛为 `+N` 计数胶囊，保持表格行高恒定整齐。
6. **批量多选条（`floating-bar`）**：表格勾选 `>= 1` 行时展示紧凑批量操作条（已选计数 + 批量动作 + 取消选择），不改变表头列宽。
7. **指针锚点画布缩放（`canvas-pan-zoom-viewport`）**：`desktop/` 无限画布滚轮/触控板缩放始终以光标所在世界坐标为不动点反推平移补偿。
8. **改动对比审批确认（`generative-merge-gate` · 灵感集）**：手动触发公开模型价格同步时，绝不静默覆盖线上数据，必须弹出**左右对比确认弹窗**（左侧「当前线上成本与售价」 vs 右侧「同步后新成本与售价」），自动识别并标黄曾手动改价的冲突模型（默认不勾选以保护人工改价，同时允许运营按需勾选覆盖历史错误价格）。
9. **可搜索选择器（`combobox` · 灵感集）**：协议下拉（21 种协议）、模型绑定等超过 `8` 个候选项的 `Select` 一律开启 `showSearch` + `optionFilterProp`。

---

## 6. 提交前 10 秒快速自检清单（Pass / Fail Checklist）

每次新建或修改前端界面后，逐条核对：

- [ ] **无冗余小字与句号**：标题、按钮、表单标签、单句提示与单句 Toast 末尾无 `。`；无重复解释字段名的灰色小字副标题；无多余的顶部说明 `<Alert>`。
- [ ] **无左侧彩条与静态阴影**：无 `3–4px` 彩色 `border-left`；静态卡片与按钮无 `box-shadow`。
- [ ] **按钮顺序与动宾文案**：弹窗右下角「取消」在左、主动作按钮在最右；确认按钮写清具体动作（无裸「确定」）；同区仅 1 个蓝色 Primary 按钮。
- [ ] **控件边界准确**：新建/编辑/对比确认走 `Modal`，只读查看走 `DetailDrawer`；`2–5` 短选项用 `Segmented`，多区块面板用 `Tabs`。
- [ ] **比例框宽与单行设置**：设置页一行一个配置、组内无逐行分割线；数字框未拉满 `100%` 整行；所有金额与统计数字满足 `tabular-nums` 且由 `decimal.js` 精确计算。
- [ ] **明暗双主题与 URL 同步**：深浅色切换无刺眼白边或低对比灰字；筛选、分页与二级视图参数已同步至 URL Query。
