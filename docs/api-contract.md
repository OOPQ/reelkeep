# Reelkeep HTTP 契约（P0 冻结）

本文件是 `internal/api` 的验收基线。改接口时先改这里，再改实现与 `internal/api/*_test.go`。

## 约定

- 只监听 `127.0.0.1`，不对外网开放
- 请求/响应均为 JSON（`/media/*`、`/api/cover`、`/api/logo`、`/api/snapshot/image`、`/api/export` 除外）
- **业务错误**：HTTP 200 + `{"ok":false,"error":"...","code":"...","message":"...","retryable":false,"requestId":"..."}`；`error` 为兼容字段，前端应优先看 `code`
- **请求体不是合法 JSON**：HTTP 400 + `{"ok":false,"error":"invalid json","code":"invalid_json",...}`
- 已有 409/502/500 的接口保持原状态码，只追加错误字段
- 未找到的路由/文件：404；不返回 500
- 所有响应带 `X-Request-Id`；错误响应同时把它写进 `requestId`
- `/api/state` 的 `api` 固定为 `4`，前端靠它识别旧进程

## 状态与增量

`GET /api/state` 顶层字段：

```
ok, api, rowsRev, rows?, stats, log, job, download, project, settings, sources, sourceCatalog, media, resume, metrics
```

- 首次请求（不带 `rowsRev`）返回 `rows`
- 带 `rowsRev=<当前值>` 且台账没变时不返回 `rows`
- 台账变化后 `rowsRev` 前进并重新返回 `rows`
- `rows[]` 的 34 个字段见 `internal/api/testdata/row_keys.golden`
- `settings` 增加 `ytDlpQuality/ytDlpSubtitles/ytDlpSubtitleLangs`；`download.items[]` 增加 `engine/mode/phase/quality`（只读）
- `sourceCatalog` 是来源选择器的统一目录：`[{key,label,kind,enabled,capabilities?,ranks?,aliases?}]`。`kind` 为 `builtin | provider | internal`；`aliases` 指向合并后的 canonical key。它是只读元数据，不含各来源的台账数量；前端用 `rows` 计算去重后的数量。

`GET /api/events`：SSE，`Content-Type: text/event-stream`，首包 `event: hello`。

`GET /api/tasks/events?active=1&kind=`：任务中心 SSE，`event: tasks` 的 data 与 `/api/tasks` 响应同构；快照变化才推送，15 秒心跳。

`GET /api/tasks?active=1&kind=scrape,chart&limit=50`：任务中心唯一读模型。

- `active=1`：只返回 `queued/running`
- 默认：活跃任务 + 最近 10 分钟内结束的任务
- `kind`：逗号分隔，未知值忽略
- `limit`：默认 50，最大 200
- 任务字段：`id/kind/title/subtitle/phase/state/progress/error/startedAt/finishedAt/elapsedSeconds/actions/href/meta`
- `state`：`queued | running | paused | succeeded | failed | cancelled`
- `kind`：`scrape | chart | dedupe | transcode | download | tools`
- 无任务时 `tasks` 为 `[]`，不是 `null`

`GET /api/maintenance/overview`：只读存储治理快照。

- `disk`：媒体/数据库/cache/快照/转码备份/数据库备份占用
- `disk.totalBytes`：上述项目总和；客户端不要再自行拼接部分字段当总占用
- `POST /api/maintenance/probe-media`：按 `{limit}` 分批用 ffprobe 补全本地视频缺失的 `seconds/res/duration`；只更新缺失字段
- `library`：条目、完成、缺失、回收站、失败
- `dedupe`：分组/条目/可释放/上次扫描
- `health`：问题、孤儿文件、缺失、上次体检
- `transcode`：任务、已节省、备份占用、7 天前旧备份
- `backups`：数据库备份数量/大小/最近时间
- `audit`：跨表一致性审计
- `reclaimableBytes`：重复 + 孤儿 + 旧转码备份

结果缓存 10 秒；清理缓存、转码完成、创建备份会主动失效。

### Schema 版本

启动时按 `schema_migrations` 表顺序执行迁移；每个版本在独立事务内完成。版本 1 是全量 schema 的幂等基线，版本 2 追加 `download_tasks.quality`，版本 3 追加 `rank_charts.auto_mode`；后续只追加新版本，不再改写旧版本。迁移失败会回滚并阻止启动，不进入半迁移状态。

## 源 / 下载引擎错误码

除通用 `invalid_request/invalid_json` 外，源相关端点会返回以下稳定 `code`：

| code | 含义 |
|---|---|
| `source_challenge` | 被反爬挑战页拦截 |
| `source_blocked` | 403/429/503 风控 |
| `source_auth_required` | 需要登录；yt-dlp 引擎不会注入源 Cookie |
| `source_network` / `source_failed` | 网络异常 / 其他抓取失败 |
| `invalid_quality` / `invalid_engine` | 画质或引擎枚举不合法 |
| `invalid_detail_workers` / `invalid_incremental_days` | 抓取参数越界 |
| `ytdlp_drm` / `ytdlp_auth` / `ytdlp_blocked` / `ytdlp_unsupported` / `ytdlp_missing` | yt-dlp 解析失败分类 |

`/api/download` 的队列项新增只读字段：`engine`（native/ytdlp）、`mode`、`phase`（extracting/downloading/merging）、`quality`。

## 路由表

### 基础

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/` | SPA 入口（含 Reelkeep 标题） |
| GET | `/assets/*` | 前端静态资源；拒绝 `..` |
| GET | `/api/state` | 台账 + 统计 + 设置 + 来源目录 |
| GET | `/api/rows` | 服务端分页/筛选；`source` 接受 canonical key/别名（大小写不敏感），`unknown` 表示空来源 |
| GET | `/api/rows/tokens` | 当前筛选下的全部 token（预览翻页） |
| GET | `/api/tasks` | 统一任务读模型（任务中心） |
| GET | `/api/tasks/events` | 任务 SSE（`event: tasks`） |
| GET | `/api/events` | SSE |
| GET | `/api/logs?level=&kind=&limit=&since=` | 结构化日志过滤 |
| GET | `/api/diagnostics` | 系统/数据库/指标/日志诊断快照 |
| GET | `/api/diagnostics/export` | 下载诊断 JSON |
| GET | `/api/maintenance/overview` | 存储治理概览 |
| GET | `/api/maintenance/layout` | 文件布局现状、迁移计划与迁移日志摘要（只读） |
| POST | `/api/maintenance/layout/preview` | 同 GET，重新计算布局计划 |
| POST | `/api/maintenance/layout/apply` | 执行/继续显式布局迁移：先备份数据库，再逐项移动并写回台账 |
| POST | `/api/maintenance/layout/rollback` | 撤销最近一次仍保持迁移时状态的文件（被修改/占用/已有冲突的跳过并给出原因） |
| GET | `/api/update/status` | 更新签名/回滚状态 |
| POST | `/api/update/rollback` | Windows 桌面版回滚上一版 |
| GET | `/api/logo` | SVG 图标 |
| GET | `/api/cover?token=` | 封面/缩略图；缺失 404 |
| GET | `/media/<token>.mp4?k=` | 本机播放，支持 Range；key 错 404 |
| GET | `/api/export` | 台账 CSV 导出 |
| POST | `/api/log` | 前端日志上报 |

### 台账写操作

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/project` | 当前项目快照 |
| POST | `/api/scan` | 扫盘回填 |
| POST | `/api/fav` | 收藏 |
| POST | `/api/rate` | 评分 0–5 |
| POST | `/api/mark` | 标记 |
| POST | `/api/watched` | 已看/待看 |
| POST | `/api/delete` | 移入回收站/删除 |
| POST | `/api/restore` | 从回收站恢复 |
| GET/POST | `/api/collections` | 合集；`GET` 返回 `count/coverToken/createdAt/updatedAt/lastUsedAt`（`count` 只统计有效条目，排除回收站/孤儿关联；带 `token` 时同时返回 `has/count`），`POST` 支持 create/rename/color/merge/delete/cover/add/remove；create 带 `tokens` 时事务内创建并关联，同名（大小写不敏感）复用并返回 `existing` |
| GET/POST | `/api/tags` | 标签；`GET` 返回 `count/createdAt/updatedAt/lastUsedAt`（`count` 口径同上，带 `token` 时同时返回 `has`），`POST` 支持 create/rename/color/merge/delete/add/remove；create 带 `tokens` 时同名复用并返回 `existing` |
| POST | `/api/config` | 代理（`proxyMode=system/none/manual` + `proxy`）/并发（1–16）/ffmpeg/yt-dlp/cookies.txt 路径/JS runtime/画质/字幕 |
| POST | `/api/project/import` | 扫描 `media/` 补条目 |
| POST | `/api/project/open` | 打开项目目录（拉起资源管理器） |
| POST | `/api/import/local` | 外部文件夹导入 |

### 下载

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/download` | 队列快照；`download.paused` 必存在；items 含 `engine/mode/phase/quality` |
| POST | `/api/download` | 入队；可选 `quality`（best/2160/1440/1080/720/480）与 `engine`（auto/native/ytdlp）；全部失败时 `ok:false` |
| POST | `/api/download/pause` | 全局/单条暂停；空闲时 `ok:true,count:0` |
| POST | `/api/download/cancel` | 取消 |
| POST | `/api/download/clear-done` | 清理完成 |
| POST | `/api/download/reset` | 解除占用（幂等） |
| POST | `/api/download/repair` | 校验/整理 `.part`，返回 `renamed/deleted/skipped/validator` |

### 快照 / 封面

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/snapshot` | 异步 ffmpeg 抽帧 |
| GET | `/api/snapshot/jobs?token=` | 任务列表 |
| GET | `/api/snapshots?token=` | 已生成快照 |
| GET | `/api/snapshot/image?token=&name=` | 快照图片 |
| POST | `/api/snapshot/delete` | 删除快照 |
| POST | `/api/snapshot/cover` | 设为封面 |
| POST | `/api/covers/repair` | 修复封面/缩略图 |

### 源 / 抓取

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/inbox?status=&kind=&source=&q=&offset=&limit=` | 采集箱列表；条目含 `downloadState/fileState` |
| GET | `/api/inbox/summary` | 采集箱状态统计 |
| POST | `/api/inbox/apply` | 将采集箱项写入台账；`download=true` 时同时入下载队列 |
| POST | `/api/inbox/status` | 恢复/忽略/标记失败 |
| DELETE | `/api/inbox/items` | 删除采集箱项 |
| GET | `/api/sources` | 内置解析器列表摘要；每项含 `downloadModes/lastLatencyMs/healthAt/stats` |
| GET | `/api/list-sources` | v2 列表源摘要（旧源以 legacy 形态出现） |
| GET | `/api/providers` | Provider 引擎状态 + 列表源摘要 |
| POST | `/api/sources/health` | 健康检查（GET baseUrl）；body `{id?}`，返回每源 `ok/latencyMs/checkedAt/code/error` |
| GET | `/api/charts` | 榜单定义 + 最近快照摘要；`pageUrl` 是给人看的榜单页面（yt-dlp/内置解析器推导，B站回退到排行榜总页）；`includeDeleted=1` 时额外返回 `chart.deleted=true` 的已删除榜单 |
| GET | `/api/charts?includeDeleted=1` | 正常榜单 + 用户删除的榜单；`chart.deleted` 标记是否在“已删除”中 |
| GET | `/api/platforms?q=&offset=&limit=&installed=1` | 产品级全量平台目录；`installed=1` 只看已引入 |
| POST | `/api/platforms/{id}/install` | 引入平台；chart 模式创建默认榜单，link 模式只启用链接 |
| DELETE | `/api/platforms/{id}` | 取消平台引入标记，不删除已有榜单 |
| GET | `/api/chart-catalog?q=` | 可枚举榜单目录，支持模糊搜索 |
| POST | `/api/charts` | 新增自定义 Bilibili/yt-dlp/源 rank 榜单 |
| POST | `/api/charts/test` | 添加前测试抓取：body 同创建，返回前 5 条样例；不写榜单/快照 |
| POST | `/api/charts/{id}/fetch` | 抓取一次榜单，写入不可变快照；支持 `{limit,skip,incremental}`，单次最多 500 条，返回 `summary {total,new,existing,ignored}` |
| POST | `/api/charts/{id}/ingest` | 将快照前 N 条或单条 token 入库；跳过已忽略/已入库条目；`download=true` 时同时入下载队列 |
| POST | `/api/charts/{id}/auto` | 设置抓取后自动策略：`off/inbox/download` |
| POST | `/api/charts/{id}/favorite` | 收藏/取消收藏榜单 |
| POST | `/api/charts/{id}/rename` | 榜单改名 |
| POST | `/api/charts/{id}/clear` | 清空榜单历史快照 |
| POST | `/api/charts/{id}/restore` | 从“已删除”恢复榜单；恢复后保持停用 |
| DELETE | `/api/charts/{id}` | 软删除：移到“已删除”，保留历史快照 |
| DELETE | `/api/charts/{id}?purge=1` | 彻底删除榜单定义、快照和条目，不可恢复 |
| GET | `/api/charts/{id}/latest?offset=&limit=&status=&q=&rankFrom=&rankTo=&minScore=&maxScore=` | 最近一次快照的分页条目；`status` 可筛选 `new/pending/queued/added/downloading/downloaded/download_failed/failed/ignored/recycled/deleted`，默认隐藏已忽略；`q` 匹配标题/token/页面链接；排名和热度含端点。响应新增 `statuses`（当前页 token 的状态）和 `facets {total,matched,visible,counts}`：`counts` 只统计最新快照且合计等于 `matched`，`visible = matched - ignored`；单次最多 500 条 |
| GET | `/api/charts/{id}/inbox-status` | 最新快照的状态 map、`counts` 和 `facets`；状态只覆盖当前快照 token，历史采集箱 token 不计入 |
| GET | `/api/charts/{id}/snapshots` | 历史快照摘要 |
| GET | `/api/charts/{id}/diff` | 两次快照的涨跌/新上榜/掉榜 |
| POST | `/api/charts/{id}/stage` | 把最新快照中尚未处理的新条目加入待入库 |
| POST | `/api/charts/{id}/import` | `/stage` 的兼容别名（不再直接写 items） |
| POST | `/api/charts/{id}/inbox` | 把单条榜单条目加入待入库 |
| POST | `/api/charts/{id}/ignore` | 忽略/恢复单条未入库条目：`{token, undo}`；忽略后重新抓取会自动跳过 |
| POST | `/api/sources/enable` | 启用/禁用内置解析器 |
| POST | `/api/sources/test` | 抓取预览；失败时 `code` 为 `source_*` |
| POST | `/api/sources/test-all` | 测试全部榜单；每条结果含 `latencyMs/code`、`resolveURL`、`contentType`、`mediaOK`、`mediaError` |
| GET/POST | `/api/sources/auth*` | 手动 Cookie / 状态 / 测试 |
| GET | `/api/ytdlp` | 本机 yt-dlp 是否可用、路径、版本、检测到的 JS runtime、`qualities`、字幕能力 |
| POST | `/api/ytdlp/install` | 下载并校验 yt-dlp 到工具目录 |
| POST | `/api/scrape` | 榜单抓取；`{url}` / `{urls}` 为链接抓取（批量，自动选择内置源/yt-dlp；`allowWeb=true` 才允许网页兜底；`download=true` 时抓取后直接入库并加入下载队列）；`source` 仅兼容显式指定；`listSource` 走 v2 列表源 + Provider 详情；可选 `detailWorkers`（1–16）、`incrementalDays`（0–30） |
| POST | `/api/linkgrabber/preview` | 链接预览；自动解析并返回 `source/sourceLabel/engine/site` 与自动选中的播放地址，不写台账；默认不使用网页兜底 |
| POST | `/api/refresh-url` | 重新解析播放地址（≤20 条） |
| GET | `/api/diagnostics/scrape` | 抓取诊断列表 |
| GET | `/api/diagnostics/scrape/file?run=&name=` | 诊断文件 |

`/api/sources` 只返回随程序编译的内置解析器（`origin: "builtin"`），支持测试、启用/禁用和登录凭据；不再提供导入、导出、删除、版本回滚或在线索引端点。`qise-video` 已合并进 `qise`，旧源 id 由注册表别名解析，不会再出现在列表里。

来源筛选：`/api/rows?source=<key>` 会按 `sourceCatalog.aliases` 展开（`qise` 同时匹配旧 `qise-video`），大小写不敏感；`source=other` 只匹配真正的 `other`，不再隐式包含 `local`/`web`；空来源用 `unknown` 表示。

### 查重

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/dedupe` | 引擎状态、任务进度、最近结果分组 |
| GET | `/api/dedupe/status` | 只读查重任务状态，供全局任务中心轮询 |
| POST | `/api/dedupe/scan` | 启动 Czkawka 查重（完全重复/封面/视频） |
| POST | `/api/dedupe/cancel` | 取消当前查重 |
| POST | `/api/dedupe/ignore` | 标记一组「不是重复」 |

### 项目 / 桌面

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/projects` | 当前 + 最近项目 |
| POST | `/api/projects/open` | 切换项目（桌面新窗口 / 浏览器新实例） |
| GET | `/api/desktop` | 是否桌面壳 / 最大化 |
| POST | `/api/desktop/window` | 最小化/最大化/关闭 |
| POST | `/api/desktop/pick-folder` | 系统文件夹选择器 |
| POST | `/api/desktop/login` | 打开应用内登录窗口 |
| POST | `/api/desktop/login/capture` | CDP 读取登录 Cookie |
| POST | `/api/play` / `/api/reveal` | 播放 / 资源管理器定位 |
| GET | `/api/update` | 检查 GitHub Releases（会联网） |
| POST | `/api/maintenance/audit` | 只读维护审计：跨表关联、陈旧任务和孤立记录 |
| POST | `/api/maintenance/probe-media` | 分批补全本地视频缺失时长/分辨率 |
| GET | `/api/preview?token=&v=` | 已生成的 3 秒 GIF 动图预览 |
| POST | `/api/preview/ensure` | 按需生成动图预览 |
| GET | `/api/preview/status?token=` | 动图预览状态/版本 |
| GET | `/api/tools/status` | yt-dlp / ffmpeg / ffprobe 状态、版本、安装进度 |
| POST | `/api/tools/install` | 一键安装/更新工具（后台任务） |
| POST | `/api/tools/cancel` | 取消当前工具安装 |

## P0 验收对应

| 测试 | 内容 |
|---|---|
| `TestP0Acceptance`（25 项） | 首页/静态资源/路径穿越/state/cover/export/project/scan/收藏/评分/配置校验/scrape/下载/SSE/rowsRev/导入 |
| `TestHTTPContractSmoke` | 所有主要路由存在 + 关键状态码（含 `/api/tasks`） |
| `TestGoldenStateShape` | `row/stats/project/download` 字段基线（`testdata/*.golden`） |
| `TestScrapeDiagnosticsBaseline` | 诊断目录 `meta.json/progress.json/result.csv/scrape.log` 字段基线 |
| `TestDownloadRepair` | `.part` 校验/改名/删除 |
| `TestAPIErrorEnvelopeHasCodeAndRequestID` | 错误响应含 `code/message/retryable/requestId`，且保留 `error` |
| `TestFreshDatabaseRecordsSchemaVersion` / `TestFailedMigrationRollsBack` | schema 版本记录与迁移事务回滚 |
| `TestTaskProjectionAndActiveFilter` | 抓取/榜单/查重/转码/工具任务统一投影 |
| `TestBuiltinFixtures` / `TestPektinoResolvePost` | 4 个内置源的列表/详情/resolve 离线回放（qise 覆盖视频区/单视频两套版式） |
| `TestApplyYtDlpProgressAggregatesSplitFormats` | yt-dlp 分轨进度聚合不倒退 |
| `TestFreshDatabaseRecordsSchemaVersion` / `TestLegacyDatabaseAddsColumnsWithoutLosingRows` | schema v2 画质列与旧库升级 |
| `TestMaintenanceOverviewEndpoint` | 存储治理概览字段与媒体/库统计 |
| `TestStructuredLogsAndDiagnostics` | 结构化日志过滤、诊断快照、诊断导出 |
| `TestTaskEventsStream` | 任务 SSE 首包与 JSON 载荷 |
| `TestInspectChecksumsSignature` | 更新清单签名通过/篡改失败/未签名回退 |

运行：

```powershell
go test ./internal/api/ -run 'TestP0Acceptance|TestHTTPContractSmoke|TestGoldenStateShape|TestScrapeDiagnosticsBaseline|TestDownloadRepair'
```
