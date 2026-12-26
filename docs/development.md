# 开发、验证与交接指南

更新：2026-12-01  
当前版本：`1.5.0`

这份文档记录 Reelkeep 的开发约定、验证命令、踩坑和交接信息。新对话/新协作者先读 [AGENTS.md](../AGENTS.md)，再按本文执行。

## 1. 先读什么

| 文件 | 用途 |
|---|---|
| [README.md](../README.md) | 产品能力、安装、数据目录、快速开始 |
| [docs/architecture.md](architecture.md) | 架构、迁移决策、源接口、登录凭据 |
| [docs/ui-guidelines.md](ui-guidelines.md) | 前端页面模板、设计 token、公共组件、交互与检查命令 |
| [docs/api-contract.md](api-contract.md) | `/api/*` 契约、错误协议、验收测试清单 |
| [docs/token-v2.md](token-v2.md) | `provider@nativeID` 身份与 token 迁移 |
| [docs/ranking-v3.md](ranking-v3.md) | 榜单快照、平台目录、规则引擎 |
| [docs/source-roadmap.md](source-roadmap.md) | 内部源/下载引擎优化方案、契约与 fixture 约定 |
| [docs/release-signing.md](release-signing.md) | Windows/macOS/Linux 签名与更新清单 |
| [CHANGELOG.md](../CHANGELOG.md) | 已发布行为和破坏性变更 |

## 2. 当前硬边界

这些是产品/数据约束，不是临时实现细节：

- **数据是用户的**：不要读取真实项目数据库、媒体目录、Cookie、榜单数据和 `%APPDATA%` 下的真实凭据。验证一律用 `.tmp-*` 项目、`t.TempDir()` 或合成 fixture。
- **`items.uid` 是媒体身份**：token 可以迁移，UID 不变；新抓取/导入写入时先保证 UID，再写 token。
- **`data.db` 是事实来源**：`ledger.csv`、`deleted.json` 是导出/兼容快照，不能反向覆盖 DB。
- **schema 只能追加**：已发布迁移不能改写；改表必须新增 `migrations` 版本，事务失败回滚并阻止启动。当前 schema 版本 `2`（v2 追加 `download_tasks.quality`）。
- **API 错误协议**：业务错误保留 HTTP 200 + `error`，同时带 `code/message/retryable/requestId`；新端点必须复用 `internal/api/errors.go`。
- **任务只做投影**：`/api/tasks` 是任务中心唯一读模型；不要在多个地方维护第二份运行状态。
- **源不按站点分支**：下载器、API、前端不写 `if source == "qise"`；差异封装在 `Source` 能力接口/解析器定义里。
- **外部源层已移除（1.4.1）**：站点解析器只来自 `internal/builtinsources` 的 Go 定义，不再支持 JSON 导入、在线索引、`.rkx` 或 `reelkeep source` CLI。非明确要求不要重新引入。
- **边下边播关闭**：`internal/api/media.go` 的 `streamPlayEnabled = false`；下载完成后才播放。
- **媒体布局唯一规则**：成品扁平存放在 `media/<source>@<展示名>.mp4`（如 `pektino@aaaa.mp4`），下载中的 `.part`/分片状态在隐藏的 `media/.work/<uid>.mp4(.part)`。命名/落点统一走 `internal/medialayout`；存量迁移只在维护中心「文件布局」显式触发（自动备份数据库、日志可续跑/撤销），启动只续跑未完成日志，不自动搬动旧布局。
- **`api = 4` 暂时冻结**：前端与后端同包发布；删除端点属于破坏性变更，需在 CHANGELOG/API 文档标注。

## 3. 目录地图

```text
cmd/reelkeep            进程入口、迁移 CLI
desktop                 Wails v3 桌面壳（Windows）
internal/boot           启动编排：项目 → DB → 源 → API → 下载器 → HTTP
internal/api            HTTP handler、SSE、静态资源、任务投影
internal/store          SQLite、迁移、查询、榜单/任务/封面表
internal/model          台账条目（Row）等核心数据模型
internal/task           任务中心统一读模型（只做投影，不含执行器）
internal/source         源注册表与 ListSource 兼容层
internal/source/web     通用视频页面/直链源（仅链接抓取）
internal/source/ytdlp   yt-dlp 解析结果适配为 source.Source
internal/source/auto    通用链接兜底源（先 yt-dlp 再回退网页解析）
internal/builtinsources 编译进程序的内置站点解析器
internal/builtinsources/testdata 每个内置源的离线 fixture（列表/详情/期望值）
internal/rule           声明式解析引擎、安全抓取、浏览器/TLS、字段提取
internal/rank           榜单抓取、快照、同步与平台目录
internal/platform       默认榜单/平台目录定义
internal/download       下载队列、HTTP 分片、HLS、yt-dlp 下载
internal/medialayout    媒体扁平布局命名/落点规则、下载工作区与迁移路径
internal/medialayout/migrate 布局迁移计划、执行、续跑、回滚与台账重关联
internal/scan           媒体目录 → 台账回填
internal/dedupe         重复文件检测（czkawka）与媒体体检
internal/cover          封面服务：路径、远程下载、抽帧缩略图、任务队列与重试
internal/identity       provider/nativeID/token/UID 归一化
internal/migrate        Token v2 迁移
internal/ytdlp          yt-dlp 客户端封装
internal/secrets        DPAPI/文件凭据
internal/config         项目路径、settings、最近项目、解析器状态
internal/netproxy       代理设置解析（抓取/封面/下载共用）
internal/proc           子进程平台细节、FFmpeg 检测与一键安装
internal/backup         项目数据库一致性快照
internal/update         GitHub Releases 检查与安装包校验
internal/desktoplogin   WebView2 CDP 读取登录窗口 Cookie
internal/jsonx          旧版（PowerShell 5.1）JSON 兼容读取
web/src                 React 19 + Vite 8 前端
web/dist                前端构建产物，Go 用 go:embed 打包；改前端后必须重建
configs/sources.json    web/other 通用链接解析器的启用/能力清单
docs/                   契约、架构、发布、开发指南
```

## 4. 本机验证命令

### Go

本机使用仓库内模块缓存，避免离线环境重新下载：

```powershell
$env:GOMODCACHE = Join-Path $PWD '.tmp-gomod'
$env:GOCACHE = Join-Path $PWD '.tmp-gocache'
& 'D:\software\Go\bin\go.exe' test ./...
& 'D:\software\Go\bin\go.exe' vet ./...
& 'D:\software\Go\bin\gofmt.exe' -l cmd internal desktop
```

`-race` 在本机不可用（`CGO_ENABLED=0`、没有 gcc），不要把它当作代码失败。需要并发验证时用 `go test -count=1` 和专门的压力/并发测试。

### 内置源活测

离线 fixture 保证解析器不回归；真实站点冒烟用隔离项目脚本（独立 `%APPDATA%`，不碰真实凭据）：

```powershell
.\scripts\test-sources.ps1                 # 4 个源，每个榜单抓 1 条
.\scripts\test-sources.ps1 -Only qise      # 只测合并后的 qise
.\scripts\test-sources.ps1 -Keep           # 保留 .tmp-src-test 项目/状态
```

脚本退出码：`0` 全部通过；`2` 有榜单失败（会列出 rank 和错误）；网络不可达/站点 521 也会计入失败。

### 前端

本机 DSH 自带 Node/pnpm，避免依赖系统 PATH：

```powershell
$nodeDir='C:\Users\Ryan\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\node\bin'
$node=Join-Path $nodeDir 'node.exe'
$pnpm='C:\Users\Ryan\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\pnpm\bin\pnpm.mjs'
$env:PATH="$nodeDir;$env:PATH"

& $node $pnpm --dir web run build
& $node $pnpm --dir web run check:ui
& $node $pnpm --dir web test
& $node $pnpm --dir web run test:e2e:types
& $node $pnpm --dir web run test:e2e
```

`pnpm build` 已包含 `tsc --noEmit`。Playwright 使用系统 Chrome、隔离 `.tmp-e2e` 项目和合成 `sample.mp4`，端口 `8799`。

### 构建与部署

```powershell
.\scripts\build.ps1                 # 生成 reelkeep.exe + reelkeep-desktop.exe
.\scripts\build.ps1 -All            # 跨平台 CLI/桌面产物到 dist\
.\scripts\installer.ps1             # Windows NSIS 安装器
.\scripts\deploy.ps1 -NoBuild       # 覆盖 D:\Reelkeep 并启动桌面版
```

构建脚本会把 `web/dist` embed 进二进制。**改了前端但没有重新构建二进制，运行中的旧 exe 仍会显示旧页面。**

不要直接双击工作区里的 `reelkeep-desktop.exe`：工作区可能给 exe 打低完整性标签，导致写项目目录失败。用 `deploy.ps1` 复制到普通目录再运行。

## 5. 改动流程

### 大改动

1. 先读相关契约和现有实现，不凭印象改。
2. 明确「唯一事实来源」和迁移路径，避免补丁叠补丁。
3. 能删的旧层就删，不要同时保留两套入口；删除用户可见能力时先确认。
4. 代码、测试、API 文档、README/CHANGELOG 同步更新。
5. 用隔离环境验证，再部署到 `D:\Reelkeep` 看真实 UI。

### 后端改动

- 新 API：handler 放 `internal/api/<feature>.go`，复用 `writeJSON/bad/badJSON/conflict/upstream/internalError`，补 smoke/契约测试。
- 新表/列：在 `internal/store/migrations.go` 追加版本；写 fresh DB、reopen、失败回滚、旧库升级测试。
- 新任务：执行器有独立状态，`internal/api/tasks.go` 只做投影；前端通过 `actions` 驱动，不在前端写死取消/轮询逻辑。
- 新解析器：在 `internal/builtinsources` 新建 `<site>.go`，在 `Packages()`/`IDs()` 注册，补 `builtins_test.go` 的验证和 `testdata/<id>/{list,detail}.html + expect.json` 离线回放；不要重新引入外部源目录。`configs/sources.json` 只用于 `web`/`other` 通用链接解析，不是站点解析器清单。
- 源相关能力：优先扩 `Source` 能力接口或 `rule.Package` 字段，下载器不出现站点名分支。下载地址解析统一走 `source.Registry.ResolveDownload`，链接抓取统一走 `source.ScrapeOne`。
- 下载引擎：内部源默认 `Engine=native`；`engine=ytdlp` 是显式选择（质量/字幕只在 yt-dlp 路径生效）。新增引擎能力先扩 `DownloadSpec`，再改 API/前端。

### 前端改动

- 页面/大组件用 `React.lazy`，路由在 `web/src/App.tsx` 注册；不要把所有页面打进主 chunk。
- 页面骨架统一用 `components/layout/page.tsx` 的 `Page/PageHeader/PageToolbar/PageBody`；一个页面只保留一个 h1。
- 样式只用语义 token（`text-meta`、`bg-surface-2`、`border-border`、`tone-danger` 等）；禁止新增硬编码小字号、TSX `color-mix`、`rounded-[var(--radius-card)]`、`DialogContent` 宽度覆盖。
- 常用动作放页头右侧，低频动作进「更多」；获取数据统一走 `AcquireMenu`/`store/acquire.ts`。
- 数据请求用 React Query；错误展示用 `ApiError`/`ErrorState`；写操作统一 `post` + `toast` 或 `useAction`。
- 组件不直接读全局可变状态，优先 props/query；跨页状态放 `store/ui`。
- 新页面补 Playwright smoke；纯函数逻辑补 Vitest。
- 新页面：在 `web/src/App.tsx` 懒加载注册；在 `web/src/lib/nav.ts` 增加导航项；设置类入口放 `web/src/features/settings`，不要恢复已删除的源管理页。
- 删除页面时同时清理路由、导航、query key、类型和 E2E 断言。
- 完整规范见 [ui-guidelines.md](ui-guidelines.md)。

### API 兼容

- 冻结的 `items` 前 34 列、CSV 表头/列顺序、`deleted.json` 语义不能变。
- token 语义：默认源裸 token，其他源 `<source>@<id>`；大小写不敏感匹配。
- 改动 `/api/state` 字段或删除端点，必须更新 [docs/api-contract.md](api-contract.md) 和 CHANGELOG；`api` 版本是否升级要单独决策。

## 6. 完成定义（Definition of Done）

至少满足：

- [ ] 改动有明确单一事实来源，没有新增第二套状态/入口
- [ ] 用户数据兼容；需要迁移时有升级/回滚路径
- [ ] Go 测试 + vet 通过
- [ ] `tsc --noEmit` / `pnpm build` 通过
- [ ] `pnpm --dir web run check:ui` 通过
- [ ] 前端逻辑改动补了 Vitest；关键路径补/更新 Playwright
- [ ] API/架构/README/CHANGELOG 同步
- [ ] 没有把 `.tmp-*`、真实项目数据、Cookie、密钥提交
- [ ] 需要看 UI 时已重新构建并部署，不拿旧 exe 当结果

## 7. 发布流程

```powershell
# 1. 版本与变更日志
#    VERSION: 1.4.2（示例）
#    CHANGELOG.md: 新版本标题 + 变更/迁移

# 2. 全量验证
go test ./...
go vet ./...
pnpm --dir web run build
pnpm --dir web test
pnpm --dir web run test:e2e

# 3. 本地构建并确认版本
.\scripts\build.ps1
.\reelkeep.exe -version

# 4. 提交、推 main、打 annotated tag
git add -A
git commit -m "feat: 发布 1.4.2"
git push origin main
git tag -a v1.4.2 -m "Release 1.4.2"
git push origin v1.4.2
```

推送 `v*` tag 后 `.github/workflows/ci.yml` 会构建并创建 GitHub Release。发布后检查：

- Actions 的 tag run 是否成功
- Release 是否非 draft/prerelease
- 资产是否包含 CLI/desktop、Windows Setup、macOS dmg、Linux deb、`SHA256SUMS`
- 如果配置了 `REELKEEP_UPDATE_SIGNING_KEY`/`REELKEEP_UPDATE_PUBLIC_KEY`，是否有 `SHA256SUMS.sig`

没有签名密钥时 Release 只有 `SHA256SUMS`，自动更新回退到 SHA256 校验并显示“未签名”，这是已知状态，不要误报为发布失败。

本地部署与验证：

```powershell
.\scripts\deploy.ps1 -NoBuild
Get-FileHash .\reelkeep.exe, D:\Reelkeep\reelkeep.exe
Get-Process reelkeep-desktop | Format-List Id,Path,StartTime
.\reelkeep.exe -version
```

`v1.5.0` 已发布，资产可在 <https://github.com/OOPQ/reelkeep/releases/tag/v1.5.0> 查看。

## 8. 常见坑

1. **不要用 PowerShell `Get-Content`/`Set-Content` 读写 UTF-8 的 Go/TS 源文件**：Windows PowerShell 可能按 ANSI 解码，出现乱码或写回 BOM/CRLF。用编辑工具的 read/edit/write。
2. **`web/dist` 是构建产物但被 Go embed**：改前端后必须 `pnpm build`，再重新构建 Go 二进制。
3. **开发目录 exe 完整性**：不要在 `D:\project\reelkeep` 直接长期运行桌面 exe；用 `deploy.ps1`。
4. **E2E 端口**：Playwright 默认 `8799`，可用 `REELKEEP_E2E_PORT` 指定其他端口；端口被占用先关闭旧进程。
5. **真实 `%APPDATA%` 状态**：E2E/单元测试应避免依赖真实解析器状态；需要状态时显式传临时路径。
6. **时间测试**：跨天/跨周测试容易波动；测试数据要按抓取时间从旧到新写入，断言“最新快照”时明确时间顺序。
7. **发布状态**：不要只看本机构建成功就宣布 release 完成；必须看 tag run 和 GitHub Release 资产。
8. **API 版**：`api=4` 是前端识别同包后端的字段，不等于“可以随意删端点”；删端点要写文档。

## 9. 1.4.1 交接记录

- 外部源层已删除：使用 `internal/builtinsources` 的 4 个内置解析器（`hanime1`、`hsex`、`pektino`、`qise`）；`qise-video` 已合并进 `qise`，旧 id 由注册表别名兼容旧台账/任务。
- 1.5 起内部源优化的契约、下载引擎、fixture 与诊断见 [source-roadmap.md](source-roadmap.md)；schema 升到 v2，`api` 仍为 4。
- 设置页只保留「解析器」卡片：启停、测试、登录凭据；外部工具与清理操作在维护页；平台管理页已移除，`/platforms` 重定向到获取页。
- 代理统一走 `internal/netproxy`：`system` 跟随系统并遵循 ProxyOverride/NO_PROXY，`none` 直连，`manual` 用手动地址；yt-dlp 的系统模式通过环境变量而非强制 `--proxy`。
- 旧 `%APPDATA%\Reelkeep\sources` 文件不再加载、不自动删除；启停/最近运行状态迁移到 `source-state.json`；凭据仍在 `secrets`。
- 引用已移除外部源的 `engine=rule` 榜单会自动停用，快照和台账保留。
- 删除的 API 包括 `sources/index|install|package|import|import-zip|import-rkx|remove|restore|versions|rollback|export`；保留列表、启停、测试、统计和 `auth*`。
- 若用户再问「为什么源管理还在」：先确认运行的是不是旧 exe，再检查 `D:\Reelkeep` 版本和进程路径。

## 10. 下一步建议

- 新需求先判断是「产品功能」还是「开发/诊断工具」；后者优先放诊断页，不要重新造一个源管理页。
- 如果要恢复外部源生态，必须作为独立设计：安全边界、签名、版本/回滚、用户数据清理、UI 和文档一起做，不能只加一个导入接口。
- 继续维护 API 契约与迁移测试；新增站点优先改 `builtinsources`，不要在下载器里加站点分支。
