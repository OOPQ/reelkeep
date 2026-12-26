# Reelkeep Web

Reelkeep 的 React 前端。生产环境由 Go 二进制通过 `go:embed` 提供，不支持单独部署为一个独立应用。

当前版本：**1.5.0**。

## 技术栈

- React 19 + TypeScript
- Vite 8
- Tailwind CSS 4 + Radix UI primitives
- TanStack Query：服务端状态、轮询、缓存失效
- Zustand：主题、侧栏、表格列宽、预览偏好等本地 UI 状态
- Lucide React：图标
- Playwright：E2E

## 开发

先启动后端（默认 `http://127.0.0.1:8791`），再启动前端：

```powershell
cd web
pnpm install
pnpm dev
```

- 开发地址：`http://127.0.0.1:5173/`
- `/api` 由 Vite 代理到 `http://127.0.0.1:8791`
- 媒体和封面地址来自后端 `/api/state`，不要写死端口

前端不是独立后端应用，不能只开 Vite 就获得完整功能。

## 常用命令

```powershell
pnpm build          # TypeScript 检查 + 生产构建，产物在 web/dist
pnpm check:ui       # 检查硬编码颜色、字号和 UI token 使用
pnpm test           # Vitest 单元测试
pnpm test:e2e:types # 检查 E2E TypeScript
pnpm test:e2e       # Playwright E2E
```

E2E 默认使用隔离项目 `.tmp-e2e`，不会读取真实媒体库。端口冲突时可设置：

```powershell
$env:REELKEEP_E2E_PORT = '18899'
pnpm test:e2e
```

## 目录

```text
src/
  App.tsx                 路由与懒加载页面
  components/
    app-shell.tsx         侧栏 + 顶栏 + 命令面板 + 预览宿主
    project-switcher.tsx  项目引导、新建、打开和最近项目
    title-bar.tsx         桌面自绘标题栏
    layout/               Page / Toolbar / MediaTable / 状态组件
    ui/                   Button / Dialog / Select / Popover 等基础组件
  features/
    acquire/              获取数据：榜单 / 链接 / 本地视频
    charts/               榜单列表、条目、历史快照和抓取
    inbox/                采集箱
    queue/                下载队列
    library/              媒体库、预览、合集/标签选择
    history/              浏览历史
    taxonomy/             分类：合集 / 标签
    bin/                  回收站
    maintenance/          维护中心
    diagnostics/          诊断
    settings/             设置
    preview/              预览会话 Provider
  lib/                    API、格式化、导航、view state、UI 检查脚本
  store/                  Zustand UI 状态
  types.ts                API 类型
```

## 开发约定

- 页面只使用语义 token：`surface`、`border`、`foreground`、`muted`、`primary` 等，不在组件里写任意颜色。
- 字号统一使用 `text-meta`、`text-caption`、`text-body`、`text-title-sm`、`text-title`、`text-display`。
- 所有弹层使用 Radix Dialog；默认支持 light-dismiss。
- 图片/视频必须明确 `object-fit`，不能同时固定宽高造成拉伸。
- 图标只用 Lucide，不使用 emoji 当图标。
- 变更后用 `pnpm check:ui` 检查 token 和样式规则。
- 详情见 [docs/ui-guidelines.md](../docs/ui-guidelines.md)。

## 与后端的关系

- 前端所有业务接口都在 `/api/*`。
- 后端通过 `web/dist` 的构建产物嵌入二进制。
- 修改前端后必须重新 `pnpm build`，再重新构建 Go 二进制；不能只刷新浏览器。
- 页面路由由前端 React Router 管理，后端只负责回退到 `index.html`。

## 相关文档

- [根 README](../README.md)
- [开发约定](../docs/development.md)
- [API 契约](../docs/api-contract.md)
- [架构说明](../docs/architecture.md)
- [UI 约定](../docs/ui-guidelines.md)
