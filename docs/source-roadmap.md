# 内部源优化方案（已实施）

更新：2026-12-01
状态：A–D 已落地；A/B/C 的验收测试在 `go test ./...` 内，D 的 UI 见设置页与队列页。
范围：`internal/builtinsources` 的 4 个内置解析器（`hanime1`、`hsex`、`pektino`、`qise`；`qise` 已合并原 `qise-video`）与内置下载引擎。

## 1. 一句话方向

不恢复外部源导入、不新增站点：把内部源从“能跑”收敛为**契约明确、引擎一致、可离线回归、可观测**的一层。站点差异继续放在 `rule.Package` 定义里，下载统一走“引擎”抽象，yt-dlp 作为可选一等引擎（质量/字幕/进度/取消），4 个源全部纳入 fixture 回放。

## 2. 核心决策

| 决策 | 做法 | 理由 |
|---|---|---|
| 源仍是数据 | 内置源只改 `internal/builtinsources` 的声明式定义 | 加站点不改引擎；但不恢复用户导入，避免安全/兼容边界 |
| yt-dlp 是引擎不是源 | 通过 `DownloadSpec.Engine` / 任务 `engine` 参数选择 | 站点识别、榜单、详情仍由内部源负责，UI 不出现站点分支 |
| 默认路径不劣化 | 内部源默认 `Engine=native`（HTTP/HLS） | 原生下载器有多连接、续传、限速；yt-dlp 慢且依赖外部程序 |
| 失败可解释 | `rule.CodeFor` / `ytdlp.CodeFor` + 稳定错误码 | 前端不依赖中文文案，能给出可操作提示 |
| 回归先于功能 | 每源 `testdata/<id>/{list,detail}.html + expect.json` | 站点改版在 CI 就能发现，而不是等线上 |
| 兼容优先 | `api=4` 不变；schema 只追加 v2；只加字段 | 旧前端、旧任务、旧数据库都能继续用 |

## 3. 已落地的契约

```go
// internal/source/engine.go
const (
    EngineNative = "native"
    EngineYTDLP  = "ytdlp"
    ModeHTTP = "http"; ModeHLS = "hls"; ModeYTDLP = "ytdlp"
    QualityBest = "best" // 2160 | 1440 | 1080 | 720 | 480
)

type DownloadSpec struct {
    URL, Mode, Engine, Quality string
    Subtitles []string
    PageURL   string
    Headers   map[string]string
    RefreshOn410, UseAuth bool
    Candidates []string // 预留给原生 HTTP/HLS 的有序回退
}

func (r *Registry) ResolveDownload(ctx context.Context, row model.Row) (DownloadSpec, error)
func ScrapeOne(ctx context.Context, src Source, rawURL string) (rows []model.Row, playlist string, err error)
```

- `DownloadSpec.Engine` 为空时由 `Mode` 推导；`ytdlp` 引擎用 `PageURL` 重新解析，不保存会过期的直链。
- 原先散落在 `api/download.go`、`download/downloader.go`、`api/link_preview.go`、`api/sources.go` 的 `DownloadResolver` 断言统一走 `Registry.ResolveDownload`，同时保留 manifest `authType → UseAuth` 兜底。
- `rule.Package.Download` 新增 `Engine`、`Quality`、`SubtitleLangs`；`rule.List` 新增 `IncrementalDays`（0 = 默认 3 天）；删除从未执行的 `Download.Candidates` 与 `List.PageStart`。
- `source.Manifest` / `rule.ItemView` 新增 `downloadModes`、`incrementalDays`、`stats`、`lastLatencyMs`、`healthAt`。
- 声明式引擎新增三个通用能力：
  - `rule.Field.Alternatives`：同一字段按顺序尝试多个取值器（列表版式兼容）；
  - `rule.Detail.URLs`：按顺序尝试详情页，直到解析到播放地址（view 页 → embed 页）；
  - `Download.Kind=auto`：按播放地址后缀选择 http/hls。
- `source.Registry.RegisterAlias`：旧源 id 指向合并后的源，只影响查找，不新增 UI 条目。

## 4. 下载引擎（yt-dlp）

- 质量：`best/2160/1440/1080/720/480`；`ytdlp.FormatSelector` 用 `height<=` 过滤，默认值来自设置，任务可覆盖。
- 字幕：设置开关 + 语言列表（默认 `zh,en`），`--write-subs --convert-subs srt`；字幕移动为 `<uid>.<lang>.srt`，失败只记日志，不影响任务终态。
- 进度：按 `ProgressUpdate.ID` 聚合每个分轨的字节数，分轨总长相加；`post_processing` 映射为“合并中”；未知总长允许 indeterminate，进度不倒退。
- 取消：`SetSeparateProcessGroup(true)` + `SetCancelMaxWait(3s)`，Windows 上先 CTRL_BREAK 让 yt-dlp 收掉 ffmpeg。
- 手动兜底：失败任务可用 `POST /api/download {engine:"ytdlp"}` 重新交给 yt-dlp；需要登录的内部源会被拒绝（`source_auth_required`），避免把源凭据静默丢给外部程序。
- 不做：跨引擎 Cookie 桥接、自动把内部源切到 yt-dlp、播放器字幕渲染（均为后续独立设计）。

## 5. 内置源稳定性

- 4 个源各有 `internal/builtinsources/testdata/<id>/`：列表页、详情页、期望值。`TestBuiltinFixtures` 用真实 `Package` + `FixtureFetcher` 回放，断言 token、标题、封面、播放地址、模式、Referer、`RefreshOn410`、`UseAuth`；`expect.json` 支持 `cases`，一个源可以覆盖多套版式。
- `FixtureFetcher` 支持 POST，覆盖 pektino 的 X/Twitter 解析接口。
- 抓取诊断新增 `missing-fields.json`：按列表/详情统计空字段（`list.url`、`detail.cover` 等），`/api/sources/test-all` 增加 `latencyMs`、`code`、`resolveURL`、`contentType`、`mediaOK`、`mediaError`。
- Pektino 详情优先从 HTML/JSON-LD 中取 `video.twimg.com/...mp4`；`/api/media` 仅用于 X/Twitter 链接，不再用于 Pektino 详情页。
- 规则源解析出的地址先做 `Range: bytes=0-0` 媒体探测；网页/图片/JSON 不进入原生下载。探测因 DNS/代理失败时只提示，不直接判定地址无效。
- 下载器遇到网页/图片响应时刷新一次详情并重试，避免继续下载坏内容。
- 健康检查：`POST /api/sources/health` 并发 GET `baseUrl`，记录延迟到 `source-state.json`；设置页显示下载模式、延迟和请求计数。

### 5.1 同站源合并：qise + qise-video

- 两个源原本共用 `https://rfdjzz.qise100.com`：`/videos` 视频区（mp4）与 `/video` 单视频（m3u8）。合并后只保留 `qise`（39 个榜单，`video-*` 为单视频分组）。
- 列表用 `div.video-elem` + `Field.Alternatives` 兼容两套 id/封面；详情 `Detail.URLs=["{pageUrl}","/video/embed/{id}"]`；`Download.Kind=auto` 决定 http/hls。
- 旧 `qise-video` 源 id 通过 `Registry.RegisterAlias` 指到 `qise`：旧 token、下载任务、刷新仍可用；旧 `qise-video` 榜单由启动时的 `DisableMissingSourceCharts` 自动停用（快照保留），需要时从榜单目录重新添加 `video-*`。
- 实测（2026-12-01，隔离项目、limit=1）：`pektino` 4/4（含媒体探测）、`qise` 37/39、`hanime1` 16/17、`hsex` 0/6（站点返回 HTTP 525）。`qise` 的 `pixelated`、`gangbang` 与 `hanime1` 的 `genre-cosplay` 列表页为空，属于站点侧空榜，不是下载地址错误。

## 6. 数据与兼容

- schema **v2**：`ALTER TABLE download_tasks ADD COLUMN quality TEXT DEFAULT ''`；旧任务空值 = 跟随设置；新库仍先执行 v1 再执行 v2。
- 无 `items` 列变更；`api=4` 不变；CSV/token/UID 语义不变。
- `source-state.json` 只追加字段，缺字段按零值兼容。
- 合并兼容：旧 `qise-video` 行的 `source` 保持原值（媒体目录、token 不变），仅查找时经别名命中 `qise`；旧 `qise-video` 榜单会停用而非删除，快照仍可查看。

## 7. 验证

```powershell
$env:GOMODCACHE = Join-Path $PWD '.tmp-gomod'
$env:GOCACHE = Join-Path $PWD '.tmp-gocache'
& 'D:\software\Go\bin\go.exe' test ./...
& 'D:\software\Go\bin\go.exe' vet ./...
& 'D:\software\Go\bin\gofmt.exe' -l cmd internal desktop

& $node $pnpm --dir web run build
& $node $pnpm --dir web test
& $node $pnpm --dir web run test:e2e:types

# 真实站点冒烟（隔离项目/独立 APPDATA；退出码 2 = 有榜单失败）
.\scripts\test-sources.ps1 -Only qise
```

手工（隔离 `.tmp-*` 项目）：设置页逐源“测试/健康检查”；任一失败项点“用 yt-dlp 重试”；`POST /api/download {quality:"720"}` 后重启确认画质保留。`scripts/test-sources.ps1` 会自动建隔离项目、启服务、跑健康检查和全部榜单。

## 8. 后续可选项（本期未做）

- `POST /api/download/formats`：解析并缓存 yt-dlp 格式，用于逐条质量选择。
- 源定义 `Download.Engine=auto` 的自动降级（需源级显式声明，避免把广告/预告当正片）。
- 内部源 Cookie 与 yt-dlp 的安全桥接（需独立的安全与清理设计）。
- 播放器字幕轨道加载。
