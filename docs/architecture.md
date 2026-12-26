# 架构与迁移决策

日期：2026-12-01
状态：持续维护；1.4.1 已移除外部源导入层，当前开发约定见 [development.md](development.md)

## 为什么重写

旧版是 PowerShell 5.1 + System.Data.SQLite + 单线程 `TcpListener`。能用，但三条结构性限制越来越贵：

1. **单线程服务**：长任务只能靠「一次最多 20 条 / 40 条」的硬上限和另起进程（媒体服务）绕开。
2. **运行时脆弱**：PS 5.1 专属、.NET Framework 版 SQLite、UTF-8 BOM 与编码坑、x64 限定。
3. **难测试**：源适配器的解析逻辑只能靠真实站点冒烟。

这不是「语言偏好」，是能力边界。因此换成 Go，但**不是重写产品**。

## 什么保持不变（硬契约）

| 契约 | 内容 |
|---|---|
| HTTP | `/api/*` 路径、JSON 字段、`api = 4`、`rowsRev` 增量下发全部照旧 |
| 前端 | 同一份 React 代码，零改动（只建议后续把 `rowsRev` 用起来） |
| 数据库 | `items` 34 列、`collections`、`deleted_tokens` 结构不变，只加列 |
| 导出 | `ledger.csv` 表头、列顺序、UTF-8 BOM + CRLF |
| 身份 | 默认源裸 token；其他源 `<source>@<id>`；大小写不敏感匹配文件名 |
| 媒体 | 新布局 `media/<source>@<展示名>.mp4`（扁平）；旧布局 `<source>/…`、`<engine>/<source>/…` 仍可扫描，显式迁移；下载中文件在 `media/.work/` |
| 删除 | 回收站记 `recycled_from`，恢复回原状态；彻底删除写 `deleted.json` + `deleted_tokens` |

## 关键取舍

### 不做双 transport

Wails 只作为将来的窗口与打包壳；前端始终走 HTTP。**不生成 service 绑定**，否则测试面翻倍、收益为零。
P1 甚至没有 Wails：先证明「单 exe + 浏览器」可用，壳是低成本动作。

### 不做 Chromium 渲染

四个源全是静态 HTML/JSON（JSON-LD、正则、`data-src` m3u8），没有 JS 渲染需求。
`Renderer` 接口保留，实现推迟；不引入 150MB Chromium 和 CI 成本。

### 不重写 HLS

下载继续调用 ffmpeg（HLS）与 curl/aria2c（HTTP）。所以「单二进制」的实际承诺是「exe + 可选 ffmpeg」，不是零外部依赖。

### 源注册表：构造函数注册 + 配置控制

`Sources.json` 仍决定启用、顺序、榜单；Go 只注册构造函数。加源/关源不需要改代码，这是旧版就有的优点，保留。

### BOM 兼容

旧版 PowerShell 写出的 `sources.json`、`config.json`、`deleted.json` 带 UTF-8 BOM，`encoding/json` 会直接报错。
统一走 `internal/jsonx` 去除 BOM；这不是洁癖，是实际踩到的第一个迁移 bug。

## 源接口

```go
type Source interface {
    ID() string
    Capabilities() []string
    Scrape(ctx, req, emit func(model.Row) error) error
    HealthCheck(ctx) error
}

type Detailer interface { Detail(ctx, id) (model.Row, error) }
type Coverer interface { Cover(ctx, r) (string, error) }
type DownloadResolver interface { Resolve(ctx, r) (DownloadSpec, error) }

type DownloadSpec struct {
    URL, Mode, Engine, Quality string // Engine: native | ytdlp
    Subtitles []string; PageURL string
    Headers map[string]string; RefreshOn410, UseAuth bool
}
```

`Scrape` 用 `emit` 流式产出，而不是返回整片切片：列表→详情→入库可以重叠，也便于做增量。
`Registry.ResolveDownload` 统一了原先散落在 API/下载器的 `DownloadResolver` 断言和 manifest `authType` 兜底；`source.ScrapeOne` 统一单条/播放清单的分派。`DownloadResolver` 最终会替换旧版 `download.ps1` 里的 4 处 `if (source -eq 'qise')`。

## 内置解析器（P6）

内置站点解析器是 Go 代码：`internal/builtinsources` 直接构造 `rule.Package`，随二进制编译，不写入用户目录。规则解释器在 `internal/rule` 内部执行。两者都实现同一个 `Source` 接口，所以 API、下载器、前端不需要按站点分支。

- 内置解析器：`internal/builtinsources`，随版本发布；没有运行时导入入口
- 局部标准：CSS Selectors、RFC 9535 JSONPath、schema.org `VideoObject`、RFC 3986 占位符、RFC 8216 HLS
- 安全边界：`baseUrl` + `hosts` 白名单、拒绝 `file:` 与内网地址、8MB/15s 上限、重定向逐跳校验
- 管理：`/api/sources`（列表/启用/测试/登录凭据），界面在「设置 → 内置解析器」
- 来源选择：`/api/state.sourceCatalog` 合并内置解析器元数据（`Manager.Catalog`，不读凭据）、注册表清单、Provider 标签和旧源别名；`/api/rows?source=` 先展开别名再按 `LOWER(source)` 过滤。前端 `buildSourceFacets` 用台账行生成去重、带数量的来源选项；`local`/`web`/`other` 是独立来源，不再有隐式分组
- 状态：启停与最近运行结果写在 `%APPDATA%\Reelkeep\source-state.json`；登录凭据在 `secrets`
- 抓取：`/api/scrape` 起后台任务，结果按 token 合并进台账，每轮落 `data\diagnostics\scrape\<run>\`；新增 `missing-fields.json` 记录列表/详情空字段
- 稳定性：每源维护 `internal/builtinsources/testdata/<id>/{list,detail}.html + expect.json`，`TestBuiltinFixtures` 离线回放；`POST /api/sources/health` 记录延迟，`/api/sources` 返回 `downloadModes/stats/lastLatencyMs`
- 旧外部源导入、在线索引和 `.rkx` 已移除；旧文件不自动删除，也不再加载
- 日常开发、验证和发布流程见 [development.md](development.md)，优化方案见 [source-roadmap.md](source-roadmap.md)

## 登录与凭据

分三层，当前实现第一层：

1. **手动 Cookie（已实现）**：用户在自己的浏览器登录，复制 `Cookie` 请求头，粘贴到「设置 → 内置解析器 → 登录」。应用只负责安全保存与注入，不接触账号密码。
2. **应用内登录 + CDP 读取（已实现，桌面端）**：Wails 打开登录窗口；关闭窗口时通过 WebView2 的 `--remote-debugging-port`（随机本机端口）读取 `Network.getAllCookies`，可拿到 HttpOnly Cookie。首次登录自动保存；已有凭据时用「读取 Cookie」显式覆盖，避免访客 Cookie 覆盖有效登录。
3. **`ICoreWebView2CookieManager` 直连（可选优化）**：Wails 尚未暴露该接口；当前用 CDP，效果等价，后续可换成原生接口减少调试端口暴露。

设计约束：

- 解析器定义只声明 `auth`（类型、登录页、域名、可选检测页），**永远不含凭据**
- 凭据存 `%APPDATA%\Reelkeep\secrets\<source>.json`；Windows 用 DPAPI，非 Windows 暂用 0600 文件（发布前应换系统钥匙串）
- 注入范围：`auth.domains`，缺省为 `baseUrl` 及其子域；下载地址解析标记 `UseAuth`，下载器（P4）带同一份凭据
- 诊断文件、日志都不包含 Cookie
- 合规：只复用用户自己账号已有的权限，不代填密码、不绕过会员墙/DRM

## 数据流

```text
启动 → 打开 data.db（WAL，单写者）
     → 加载 items / deleted_tokens / deleted.json
     → 扫盘：media → file_* / status（目录不可达时什么都不改）
     → HTTP 服务 + 嵌入前端

写操作 → 先写 DB，再更新内存行，rev/rowsRev 前进
扫盘   → 只落真正变化的行（每 5 分钟或手动触发）
```

## 任务读模型（P0）

抓取、榜单、查重、转码、下载、工具安装各自有独立的执行器和内存状态。P0 没有把这些执行器合并，而是新增 `internal/task` 统一读模型：

- `Task` 是请求时投影出来的快照，不是第二份状态
- `/api/tasks` 是任务中心唯一数据源；`/api/state` 继续服务媒体库、侧边栏和完成通知
- `active=1` 只返回 `queued/running`；默认额外返回最近 10 分钟结束的任务
- `actions` 由后端描述（端点 + body），前端只负责渲染和执行，不再按 job 类型写死轮询与取消逻辑

这样任务中心不会与真实 job 状态分叉，后续新增任务类型只需在 `internal/api/tasks.go` 增加一个投影函数。

## Schema 迁移（P0）

`internal/store/migrations.go` 是 schema 的唯一演进入口：

- `schema_migrations(version, name, applied_at)` 记录已执行版本
- 每个版本在独立事务中执行，失败回滚并阻止启动
- 版本 1 是当前全量 schema 的幂等基线：新建库直接建全量，老库补齐历史缺列
- 版本 2 追加 `download_tasks.quality`（yt-dlp 画质），新库依次执行 v1 → v2
- 版本 3 追加 `rank_charts.auto_mode`（抓取后自动处理：off/inbox/download），旧榜单默认 off
- 已发布版本只追加，不改写；新增字段/表必须新增版本
- 数据修复（token 去重、UID 回填、旧收件箱迁移）保持幂等，在 schema 迁移之后执行，不绑定版本事务

## 存储治理（P1）

`/api/maintenance/overview` 把存储状态收敛成一个只读快照：

- 媒体占用取现有扫盘索引，不重复 walk 媒体目录
- 数据库、cache、snapshots、转码备份、数据库备份才按目录统计
- 可释放空间 = 查重建议删除项 + 孤儿文件 + 7 天前转码备份
- 封面/预览缓存可再生成，不算“可释放”，避免误导用户
- 体检报告在进程内缓存最近一次，未体检时显示“尚未体检”
- 概览缓存 10 秒，清理缓存/转码/备份后主动失效

维护中心概览只做展示和跳转，真正的删除/恢复仍由查重、体检、转码面板执行。

## 结构化日志与诊断（P1）

- `LogEntry` 保留旧的 `time/kind/message`，追加 `at/level/requestId/fields`
- 内存环形 500 条，同时追加 `data/logs/app.jsonl`（2MB 轮转）
- 慢请求（≥800ms）写 warn 日志并记 requestId
- 前端 `/api/log` 的错误进入指标和诊断
- `GET /api/diagnostics` 汇总版本、schema、项目路径、数据库大小、活跃任务、指标和最近日志
- `GET /api/diagnostics/export` 导出可分享的诊断 JSON（不含 Cookie/凭据）
- `/diagnostics` 页只读，不提供远程上传

## 更新签名与回滚（P1）

- `SHA256SUMS.sig` 是 Ed25519 对 SHA256SUMS 原始字节的签名；公钥在构建时注入
- 签名存在但校验失败：拒绝自动安装
- 签名缺失：允许 SHA256-only，但 UI 标记未签名；`REELKEEP_REQUIRE_SIGNED_UPDATE=1` 时强制拒绝
- 更新前创建 `pre-update-<版本>` 数据库备份，并写 `data/update-state.json`
- NSIS 安装包缓存在 `$INSTDIR\updates`；回滚选低于当前版本的最高安装包
- 回滚先 `backup.PrepareRestore`，重启时恢复更新前数据库，再启动旧安装包
- 这是更新清单签名，不是 Windows 代码签名；SmartScreen 仍由 PFX/SignPath 负责

## 前端拆包（P1）

- App 路由全部 `React.lazy`；AppShell 的 Outlet 用 Suspense 包住
- PreviewDialog 懒加载，避免媒体库首屏加载播放器
- 任务中心优先用 `/api/tasks/events` SSE；EventSource 失败自动降级 5 秒轮询
- charts 页拆为 list/filters/dialogs/entries/cover；preview 拆出 info panel/timeline，播放器状态仍集中在容器
- 构建目标：主入口不再出现 500KB warning，页面各自成 chunk

## 下载器（P4）

- 队列表 `download_tasks`：状态、字节数、错误、时间戳、`quality`；启动时 `downloading → queued`
- 调度：全局 `concurrent` + 每源上限 2；队列按加入时间
- HTTP：`Range` 续传、206 追加、`416` 从头、`.part` 完成后原子改名
- HLS：ffmpeg `-headers` 带 Referer/Cookie；失败且 `RefreshOn410` 时先 `Refresher` 再试一次
- yt-dlp：`engine=ytdlp` 的任务用页面地址重新解析；画质上限（best/2160/1440/1080/720/480）、字幕（srt）、分轨进度按 `ProgressUpdate.ID` 聚合；取消用独立进程组 + WaitDelay，避免残留 ffmpeg
- 认证：任务只存 `UseAuth` 标记，Cookie 由 secrets 在发请求时注入，不进任务表；yt-dlp 引擎不接收内部源 Cookie，需要登录的任务会被拒绝并提示用原生下载器
- 完成：写回 `items` 的文件字段和 `status=done`，并通过 `onRow` 刷新 API 内存行
- 旧版 `.queue.json` 首次启动迁移并改名

## 媒体、封面与快照（P3）

- 布局规则集中在 `internal/medialayout`：成品扁平化为 `<source>@<展示名>.mp4`，隐藏工作区 `media/.work/<uid>.mp4(.part)` 只放下载中的文件；展示名不参与身份判断。
- 导入：`media/` 扫描补条目；外部文件夹移动到 `media/` 根下的扁平名称（`local@<名称>.mp4`）；同名同大小去重
- 存量迁移：维护中心「文件布局」预演→备份数据库→逐项写日志（先移动文件再写台账）→可续跑/撤销；启动只续跑未完成的日志，不擅自搬动旧文件
- 备份恢复：恢复旧数据库前保存 UID→当前实际位置对照表，恢复后按 UID 重新关联文件，不按备份里的旧路径删文件
- 压缩/删除/播放/体检/查重都按台账 `file_path` 找文件；迁移同步改写 `media_jobs` 里的输入/输出路径
- 封面：本地视频抽帧（ffmpeg，最多 3 个/请求）+ 远程按源解析并下载；`.missing` 标记失败
- 缩略图：`internal/cover` 用 `golang.org/x/image` 生成 120px 图，不依赖 Windows Shell
- 快照：ffmpeg 单帧异步任务，最多 2 个并发；`data/snapshots/<token>_<time>_<stamp>.jpg`
- 封面覆盖：`data/cover-map.json` 把某张快照指定为该条目的封面，`/api/cover` 优先返回
- 播放/定位：`rundll32`/`explorer /select`（mac/linux 用 `open`/`xdg-open`），只做用户本机操作

## 项目工作区与多实例（P5）

- 项目 = 文件夹：`config.EnsureProject` 负责新建/校验（非空非项目拒绝）
- 最近项目在 `%APPDATA%\Reelkeep\projects.json`；`GET /api/projects` 返回当前 + 最近列表
- `POST /api/projects/open`：
  - 桌面壳：`spawnSelf` 启动新的桌面进程，开新窗口
  - 浏览器：选空闲端口启动新实例，返回 URL，前端跳转
- `boot.Start` 的单实例判断按项目路径比较：同项目复用，不同项目自动换端口并行
- 每个实例独立 store / 下载器 / 端口；关闭窗口只停自己的实例
- 桌面窗口：无边框自绘标题栏（`app-region: drag` + `NonClientRegionSupport`），左侧项目名/切换，右侧窗口按钮；深色主题
- 子进程（ffmpeg）用 `CREATE_NO_WINDOW` 启动，GUI 壳里不闪控制台

## 链接抓取（P2）

- 可选接口 `source.URLScraper`：从一个页面/直链生成单条记录
- `web` 原生源：直链直接入库；页面解析 OG / `<video>` / JSON-LD，token 为 `web@md5(url)[:12]`
- `RuleSource.ScrapeURL`：用列表 `id` 字段的正则从 URL 提取原生 id，再 `detailFor`（qise、pektino 通用）
- `POST /api/scrape {url}` 复用抓取任务与诊断；`POST /api/refresh-url` 优先重抓页面，其次 `Refresher` + `Resolve`
- web 源跟随应用代理设置

## 桌面壳（P5）

- `desktop/` 用 Wails v3.1 + WebView2；先 `boot.Start` 起 loopback HTTP，再让窗口加载该 URL
- **不做 Wails service 绑定**，前端仍然只认 HTTP；CLI 与桌面共用 `internal/boot`
- 服务端与桌面壳都 `CGO_ENABLED=0`（Windows）；桌面版用 `-H windowsgui` 去掉控制台
- 单实例：已有服务时窗口直接指向它，不重复启动，也不在退出时关掉别人的服务
- 当前是绿色版；NSIS 安装器、签名、自动更新、macOS/Linux 桌面包待补

## 后续阶段

- **P2** 源适配器：pektino → hsex → qise → web；离线 fixture 回放 + 在线冒烟；诊断目录落原始响应
- **P3** 封面/缩略图（ffmpeg 取帧替代 Windows Shell）、快照、导入、播放器调用
- **P4** 下载器：队列落库、Range 续传、410 刷新签名、per-source 并发
- **P5** 打包与 CI：Windows 单文件、macOS 公证、Linux AppImage；三平台各自验收

## 明确不做

- Android 与 LAN 客户端（各端独立本地库；Hub 模式以后再评估）
- 规则 DSL / parser 插件系统（4 个源不值得）
- 指标看板 / 队列中间件（单用户单机）
