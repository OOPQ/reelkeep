# UI 规范（Reelkeep Web）

更新：2026-12-03

这份文档约束 `web/src` 的页面结构、样式 token 和交互。新增页面前先读一遍；`pnpm --dir web run check:ui` 会拦截最常见的回退。

## 1. 页面模板

所有页面统一使用 `components/layout/page.tsx`：

```tsx
<Page width="wide">
  <PageHeader title="媒体库" meta={<>共 120 条</>} actions={<Button>筛选</Button>} />
  <PageToolbar>
    <SearchField value={q} onValueChange={setQ} placeholder="搜索" />
  </PageToolbar>
  <PageBody>{/* 内容 */}</PageBody>
  <PageFooter>{/* 分页或批量操作，可选 */}</PageFooter>
</Page>
```

规则：

- 一个页面只有一个 `h1`，放在 `PageHeader`；不要在页面内容里再写标题、英文 kicker（`LIBRARY`、`SNAPSHOT` 等）。
- 页头右侧放 1 个主操作；低频操作进「更多」下拉。
- `PageBody` 默认滚动；内部有表格/分栏的页面传 `scroll={false}`，让内容自己滚动。
- 页面内边距由 `PageHeader/PageToolbar/PageBody/PageFooter` 统一提供，不再写 `p-4` / `space-y-3` 外层。

## 2. 设计 token

定义在 `web/src/index.css`。组件只用语义类，不写具体颜色/字号。

| 类别 | 用法 | 说明 |
|---|---|---|
| 排版 | `text-meta` 11 / `text-caption` 12 / `text-body` 13 / `text-title-sm` 14 / `text-title` 16 / `text-display` 22 | 正文不低于 11px |
| 背景 | `bg-background`、`bg-surface`、`bg-surface-2`、`bg-surface-3` | 页面/卡片/控件 |
| 文本 | `text-foreground`、`text-muted`、`text-subtle`、`text-primary`、`text-danger`、`text-warning`、`text-success` | 弱化文字对比度 ≥ 4.5 |
| 边框 | `border-border`、`border-border-strong`、`border-primary-soft-border` 等 | 不再写 `border-[color:var(--border)]` |
| 色调 | `tone-primary`、`tone-success`、`tone-warning`、`tone-danger`、`tone-neutral` | 同时设置背景/边框/文字 |
| 圆角 | `rounded-control`、`rounded-card`、`rounded-dialog` | 不再写任意圆角变量 |
| 阴影 | `shadow-card`、`shadow-popover`、`shadow-dialog` | 不再写 rgba 阴影 |
| 焦点 | `.focus-ring` 或全局 `:focus-visible` | 不要每个组件各写一套 |

动态颜色（例如标签色）用 `--tag-color` + `.tag-chip`，不要在 TSX 里拼 `color-mix`。

## 3. 公共组件

| 组件 | 位置 | 用途 |
|---|---|---|
| `Page` / `PageHeader` / `PageToolbar` / `PageBody` / `PageFooter` | `components/layout/page.tsx` | 页面骨架 |
| `Toolbar` / `SearchField` / `FilterButton` / `FilterChips` / `SegmentedControl` / `Pagination` | `components/layout/toolbar.tsx` | 搜索、筛选、分段、分页 |
| `Panel` / `PanelHeader` / `StatGrid` / `StatTile` / `InfoTile` / `ActionRow` | `components/layout/panel.tsx` | 卡片与统计 |
| `EmptyState` / `LoadingState` / `ErrorState` / `PageSkeleton` | `components/layout/state.tsx` | 空/加载/错误 |
| `MediaTable` / `MediaTableRow` / `MediaTableCover` | `components/layout/media-table.tsx` | 队列/历史/回收站统一封面表格 |

封面默认规格：16:9、`object-contain` + 模糊底；媒体库表格和榜单条目保持一致。

合集/标签使用维护表而不是内嵌影片画廊：行点击带 `collection` / `tags` 参数跳媒体库，管理动作放在行尾菜单。

侧栏只保留高频入口：合集/标签统一为「分类」，诊断作为维护页的二级入口，不单独占侧栏。

预览浮窗的右侧信息栏可收起，展开状态存 `useUiStore.previewInfoOpen`，所有预览来源共用。

空状态必须区分「没有数据」和「筛选无结果」：没有数据给首次使用三步引导和导入/链接/榜单入口；筛选无结果给清除条件。删除动作统一用「移入回收站」，只有回收站里的操作才叫「彻底删除」。

侧栏「内容」组按真实流程排序：获取 → 采集箱 → 下载队列 → 媒体库 → 历史。维护页优先使用用户语言（重复文件、检查与清理、压缩视频、视频工具），技术术语放在说明文字里。
| `SettingsLayout` / `SettingsNav` / `SettingsSection` / `SettingRow` / `FieldRow` / `ToggleRow` / `AdvancedDisclosure` | `components/layout/settings.tsx` | 设置分区 |
| `DialogContent size="xs|sm|md|lg|xl|full"` | `components/ui/dialog.tsx` | 所有弹窗；不再各自覆盖宽度 |
| `Button` / `Badge` / `Input` / `Select` / `Tabs` | `components/ui/*` | 统一尺寸/色调 |

## 4. 交互约定

- 全局：`Ctrl/Cmd+K` 命令面板；`Ctrl/Cmd+N` 跳转获取页；`/` 聚焦当前页搜索；`R` 抽卡；`?` 快捷键；`Esc` 关闭/清空。
- 获取数据只有 `/acquire` 一套入口（榜单 / 链接 / 本地视频）；页面不要再各自造抓取弹窗或「获取数据」按钮。
- 筛选/排序/分页优先写 URL（`useQueryState`），刷新和浏览器前进后退要能恢复。
- 图标按钮必须有 `IconButton label` / `aria-label` / Tooltip。
- 选择：勾选即进入多选；有选择时才显示批量操作条；`Esc` 清空。
- 空状态给一个明确动作；错误用 `ErrorState`/`ApiError`，不要显示成空数据。

## 5. 禁止项（`check:ui` 会检查）

- `text-[8.5px]`…`text-[11.5px]` 等硬编码字号。
- TSX 里直接写 `color-mix(...)`。
- `rounded-[var(--radius-card)]` 等旧圆角写法。
- `text-[color:var(--...)]` 等旧颜色变量写法。
- 页面自己写 `p-4` + 标题 + kicker 的旧页头。

## 6. 新增页面

1. 在 `web/src/App.tsx` 用 `React.lazy` 注册路由。
2. 在 `web/src/lib/nav.ts` 增加导航项（或明确说明是隐藏页）。
3. 用 `Page/PageHeader/PageToolbar/PageBody` 搭骨架。
4. 数据请求用 React Query，写操作用 `post` + `toast`/`useAction`。
5. 补 `web/e2e` 关键路径；纯函数补 Vitest。
6. 跑：

```powershell
pnpm --dir web run build
pnpm --dir web run check:ui
pnpm --dir web test
pnpm --dir web run test:e2e
```
