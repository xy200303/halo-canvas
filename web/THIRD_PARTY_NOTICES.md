# Web 第三方代码许可

路由启动、文件路由和后台布局设计参考并改编自 [shadcn-admin](https://github.com/satnaing/shadcn-admin/tree/de00d9aecf83d50a2aba9770fdf25c4811b39281)。使用的上游版本为 `de00d9aecf83d50a2aba9770fdf25c4811b39281`。路由组织对应上游 `vite.config.ts`、`src/main.tsx` 及 `src/routes/_authenticated/route.tsx`。侧栏、折叠菜单树和响应式布局改编自 `src/components/layout/app-sidebar.tsx`、`src/components/layout/nav-group.tsx`、`src/components/ui/sidebar.tsx`、`src/components/ui/collapsible.tsx`、`src/components/ui/dropdown-menu.tsx`、`src/components/ui/sheet.tsx` 和 `src/hooks/use-mobile.tsx`，无头原语底座已统一替换为 `@base-ui/react`。列表的表格结构、渲染和分页改编自同一版本的 `src/components/ui/table.tsx`、`src/features/tasks/components/tasks-table.tsx` 与 `src/components/data-table/pagination.tsx`。保留原生语义表格，按本项目的服务端分页、权限、金额和双语要求调整。

MIT License

Copyright (c) 2024 Sat Naing

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
