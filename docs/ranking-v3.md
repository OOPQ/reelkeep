# Ranking Pipeline v3

榜单是时间快照，不是媒体条目的一部分。

```text
Chart 1 ── N ChartSnapshot 1 ── N ChartEntry N ── 1 Item
```

## 表

- `rank_charts`：榜单定义（provider、engine、kind、period、URL 模板）
- `rank_snapshots`：每次抓取结果，只追加
- `rank_entries`：快照内的名次、token/uid、标题、页面地址、热度

`content_hash` 相同的连续抓取不会新增快照，只返回 `unchanged=true`。

快照默认保留：每个榜单最近 100 次，外加最近 90 天的每日锚点和最近 365 天的每周锚点；失败快照保留 30 天。启动和每次成功抓取后自动清理，避免历史无限增长。

## 抓取引擎

| engine | 用途 |
|---|---|
| `ytdlp` | `--flat-playlist` 列表，通常是频道/播放列表，`kind=latest` |
| `bilibili` | B 站公开排行榜 JSON API，`kind=numeric` |
| `rule` | 源包 ranks：内置源、导入源、声明式/原生统一走这一条路径 |

### Bilibili

```text
https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=all
https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=origin
```

请求带浏览器 UA 和 `Referer: https://www.bilibili.com/`。遇到 412 会返回明确错误，不自动读取浏览器 Cookie。

### yt-dlp 列表

`sources.json` 里有 `listUrl` 的源启动时自动生成 `ytdlp-<key>` 榜单：

```json
{
  "key": "youtube-channel",
  "provider": "youtube",
  "listUrl": "https://www.youtube.com/@YouTube/videos",
  "listLimit": 10
}
```

这类榜单没有真实数字排名，`kind=latest`，名次只是列表顺序。

### 源包 ranks

启动、导入、启用、恢复源包时，会扫描源清单里的 `ranks` 并同步为 `src-<source>-<rank>` 榜单：

- 内置源和外部源、声明式源和原生 Extractor 使用同一套逻辑；
- 新 rank 默认启用，但不会自动抓取；
- 已删除的 rank 隐藏但保留快照，重启不会自动恢复；
- 删除后的榜单可从「添加榜单 → 榜单目录」重新添加。

## API

```text
GET  /api/charts
GET  /api/chart-catalog?q=         可枚举、模糊搜索的榜单目录
POST /api/charts                  { id?, name, provider, engine, kind, period, url }
POST /api/charts/{id}/fetch       { period, limit }
POST /api/charts/{id}/toggle      { enabled }
POST /api/charts/{id}/favorite    { favorite }
POST /api/charts/{id}/rename      { name }
POST /api/charts/{id}/clear       清空历史快照
DELETE /api/charts/{id}?purge=1   软删除并清空快照
GET  /api/charts/{id}/latest?offset=&limit=
GET  /api/charts/{id}/snapshots?limit=30
GET  /api/charts/{id}/diff?from=&to=
POST /api/charts/{id}/import      { limit }
POST /api/charts/{id}/inbox       { token }
```

`import` 把最新快照的前 N 条写成 items 的最小行（`engine=ytdlp`，
`origin=provider`，`URL=PageURL`），后续下载会由 yt-dlp 重新解析。

`inbox` 把单条榜单条目写入待入库，不会直接入库。

## 支持平台目录

```text
GET  /api/platforms?q=tiktok&offset=0&limit=50
GET  /api/platforms?installed=1&limit=2000
POST /api/platforms/tiktok/install
DELETE /api/platforms/tiktok
```

平台目录是产品级目录，不依赖当前项目的 `sources.json`：

- **推荐平台**：YouTube、Bilibili、TikTok、Vimeo、Twitch、X、Instagram、Facebook、Dailymotion、SoundCloud，带默认榜单/说明，固定排在最前；
- **其余平台**：运行 `yt-dlp --list-extractors` 枚举出的全部站点（约 1300+），以 `单链接` 能力出现，支持搜索和引入；
- 首页先显示 50 个，可“加载更多”或“全部”；搜索始终覆盖全部目录。

平台有两种能力：

- `mode=chart`：有默认榜单，install 会创建 `rank_charts`；
- `mode=link`：没有榜单，install 只记录“链接支持已启用”，不会伪造榜单；前端提示到收件箱直接粘贴链接。

`GET ?installed=1` 返回已引入平台，`DELETE` 只取消平台标记，不删除已经创建的榜单。前端“平台”页展示这两种状态。

## 自定义与选择

- 榜单列表返回所有已注册定义（含已停用），前端可逐个启用/停用。
- 新增榜单通过 `/api/chart-catalog` 枚举，支持中文/英文模糊搜索：
  - Bilibili：全站榜、原创榜、动画/音乐/游戏等常用分区；
  - yt-dlp：当前 `sources.json` 中配置的频道/列表 URL；
  - 源包：所有已配置源（内置/导入）的 ranks，删除后可从这里恢复。
- 也可以手动填任意 yt-dlp 列表 URL。
- 创建目录内榜单时带 `id`，已存在的 `added=true`，前端禁用重复添加。
- 榜单支持收藏（`favorite`），前端可只看收藏；收藏状态保存在 `rank_charts`。
- `LatestPage` 支持 `offset/limit`，快照总条数在 `total`。
- 条目的 `coverUrl` 来自 Bilibili `pic` 或 yt-dlp thumbnail；前端 16:9 懒加载并允许无 referer。
- 删除为软删除：`hidden=1`，`EnsureCharts` 重启时保留该状态，避免内置榜单被自动恢复。

## 当前支持的站点

- Bilibili：全站榜、原创榜（JSON API）
- YouTube：频道/播放列表（最新列表，不是官方热门榜）
- Vimeo：Staff Picks（精选列表）
- TikTok：账号视频列表（没有稳定官方榜单 API）
- X/Twitter：暂未提供 numeric chart

## 后续

1. 定时调度和条件请求（ETag/Last-Modified）。
2. Chart diff 的 UI 涨跌颜色。
3. 详情 enrichment 队列：先落快照，再补时长/封面。
