# Web 运营管理后台工程约定（`web/`）

- 技术栈锁定 React 19、TypeScript 7、Vite 8（`base: '/console/'`）、Tailwind CSS v4、TanStack Router、TanStack Query、TanStack Table、React Hook Form + Zod、Zustand、ECharts 6、`decimal.js`、Lucide 图标及 `src/components/ui` 下的 `shadcn/ui` + Base UI（`@base-ui/react`）无头组件。
- **严禁引入 `antd`、`@ant-design/*`、`@radix-ui/*` 或 `react-router*`**（由 `eslint.config.mjs` 门禁守护）。工程不启用破坏局部样式的粗暴重置，方向性边框显式携带 `border-0 border-solid`，无头触发器统一通过 Base UI 的 `render` 属性组合，语义主题变量集中在 `src/theme/ui.css`（同时验收浅色与深色主题）。
- 管理后台复用 `shadcn-admin` 侧栏骨架（`AppSidebar`、`AdminHeader`、`PageTabs`）与通用 `DataTable`（支持 URL Query 同步服务端分页、多选与 `Shift` 连选、列显隐、密度切换、详情抽屉和 CSV 导出），第三方 MIT 来源声明保留在 `web/THIRD_PARTY_NOTICES.md`。
- 左侧菜单固定为五大标准四字业务域（`数据看板`、`商业计费`、`模型管理`、`内容运营`、`系统管理`），集中在 `src/router/adminMenus.ts` 声明并绑定后端 `opregistry` 权限码。
- 所有 HTTP 请求与 RFC 9562 UUIDv7 请求号生成统一经 `src/api/client.ts`；服务端列表与详情统一由 TanStack Query 管理（查询键携带 `sessionKey`），退款、调额、价格发布等写操作关闭自动重试；金额计算与展示统一经 `decimal.js` 处理十进制字符串。
- 提交前必须通过：`npm run check:i18n`、`npm run lint`、`npm run typecheck`、`npm test`、`npm run build`。
