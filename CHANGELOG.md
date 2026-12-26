# 更新日志

## 未发布

### 修复
- 榜单条目状态数字改为以最新快照为唯一口径：服务端新增 `facets`，只统计当前快照 token，状态合计与列表一致；移除前端「快照总数 - 已知状态」的减法推算
- 抓取、加入采集箱、忽略、入库后立即刷新条目状态与数字；采集箱/下载进行中 3 秒轮询，窗口聚焦时刷新
- 分类页与浮窗的合集/标签使用数只统计有效条目，排除回收站和孤儿关联
- 修复下载完成后短暂窗口内预览/打开视频读不到文件的问题：先发布成品到正式路径并回填台账，再对外标记完成；流式读取会跟随发布后的路径重新定位

### 改进
- 媒体文件改为扁平布局 `media/<source>@<展示名>.mp4`（如 `pektino@aaaa.mp4`）：下载完成后才按展示名发布，下载中的 `.part` 与分片状态放在隐藏的 `media/.work/<uid>.mp4(.part)`；引擎/来源不再决定目录，也不再产生 `source@source@…` 重复前缀
- 导入、扫描、播放定位、压缩替换/还原、删除、查重、预览、存储体检与 `media_jobs` 路径统一按同一套布局规则工作；旧布局仍可读，未登记文件不会被自动搬动
- 维护中心新增「文件布局」卡片与 `/api/maintenance/layout`（预演/执行/撤销）：迁移前自动备份数据库，逐项写日志、可中断续跑、可撤销；有下载/压缩任务时会阻止迁移；数据库备份恢复时按 UID 对照表重新关联当前文件
- 榜单条目筛选补全关键词、排名范围、热度范围，并保留状态胶囊；数字与列表共用同一套服务端筛选
- 视频浮窗的合集/标签改为「已选胶囊 + `+` 选择面板」：支持搜索、按使用次数/最近使用排序、显示使用数、就地新建并自动关联；同名分类复用而不是报重名
- 媒体库的批量标签/合集选择器复用同一套搜索和新建交互

## 1.5.0 — 2026-12-05

- 重新整理根 README 与 web/README：按安装、工作流、功能、数据结构、开发与发布重组，移除过时的单独前端部署说明
- 获取链接改为可离开页面的后台预览：输入、解析结果和进度保存在全局状态，进度同步到任务中心；预览结果支持直接入库并下载
- 获取页三个模式保持挂载，切换榜单/链接/本地视频不会丢失当前表单和预览状态

### 界面
- 重构应用壳层：侧栏改为「浏览 / 整理 / 系统」三组，页面标题下放到内容区，顶栏只保留全局动作；`Ctrl/Cmd+N` 跳转获取页
- 命令面板支持 ↑/↓ 选择、Enter 执行，并可直接搜索媒体库
- 榜单页升级为「获取数据」页（`/acquire`），支持榜单、链接、本地视频三种方式；顶栏和采集箱的独立「获取数据/添加链接」入口移除
- 移除平台管理页与入口；`/platforms` 重定向到获取页，后端平台目录/安装接口保留
- 引入语义设计 token 与公共 `Page/PageHeader/PageToolbar/PageBody`、`Toolbar/SegmentedControl/Pagination`、`Panel/StatTile`、`SettingsLayout`、`MediaTable` 等组件
- 所有页面字号统一到 11–22px 六级，移除 8.5–11.5px 硬编码与 TSX 内 `color-mix`；暗色弱化文字对比度提升
- 媒体库、榜单、采集箱、队列、历史、回收站、维护、设置、诊断统一页头/工具条/空状态；常用动作前置，低频动作收进「更多」
- 队列、历史、回收站改成与榜单条目一致的封面表格：默认 216px、16:9、contain + 模糊底，行高/状态/操作统一
- 设置页拆为 5 个 section（外观、下载、解析器、数据与备份、关于）；维护页集中为概览、查重、体检/审计、压缩/转码、清理、外部工具
- 媒体库默认画廊，跨页保留搜索/排序并重新请求；移除保存视图与页头计数；画廊卡片去掉日期/点赞/浏览数，保留封面时长，评分星星放大
- 媒体库表格封面统一为 16:9 contain + 模糊底，默认列宽 216，和「获取」榜单条目保持一致
- 设置页代理改为「跟随系统 / 不用代理 / 手动填写」三种模式；跟随系统会遵循 Windows `ProxyOverride` / `NO_PROXY`，yt-dlp 不再强行传 `--proxy`
- 采集箱隐藏「已入库」数量并移除添加链接按钮
- 内置解析器的榜单标签改为单行 + `+N` 悬浮查看
- 删除未引用的 `overview-page.tsx`；新增 `/library` 路由别名，修复榜单跳转丢失 query
- 新增 `web/scripts/check-ui-tokens.mjs` 与 `pnpm --dir web run check:ui` 样式守卫，补 `nav/hotkeys` 单测和壳层 E2E
- 合集、标签页改为维护中心：搜索/排序/空项筛选、批量选择、合并、删除、清理空项和合集封面维护；点击条目带 `collection` / `tags` 参数跳转媒体库，不再在页内展示影片卡片
- `/collections/:id` 兼容重定向到媒体库合集筛选；媒体库在当前合集/标签范围下支持批量「移出合集/标签」
- 标签接口补充 `createdAt` / `updatedAt`；加入、移出、合并标签和合并合集会刷新更新时间，便于按最近更新排序
- 合集/标签合并为「分类」入口，页内用合集/标签 tab 切换；侧栏从 11 项收敛到 9 项
- 诊断退出侧栏，改从维护中心进入；诊断页去掉与设置重复的更新/版本信息
- 维护中心把「清理」并入「体检与清理」，从 6 个 tab 收敛到 5 个；页头重复统计移除
- 媒体库分页只保留底部分页器；画廊视图不再显示无意义的「视图」列设置按钮
- 队列、采集箱页头移除与 tab 重复的数量；设置页并发、连接数、限速、重试默认收进「下载性能与重试（高级）」
- 媒体库默认排序从排名升序改为发现时间降序；旧会话里仍为排名升序的默认快照会一次性迁移
- 预览浮窗支持收起/展开右侧信息栏；收起后播放区自动铺满，偏好作为全局 UI 设置跨预览来源记住
- 维护概览增加总占用，扫描/删除/封面/预览/下载完成后会失效缓存；修复冻结列与行高亮叠加时的显示层叠
- 维护中心新增「补全视频信息」，用 ffprobe 分批补齐本地视频缺失的时长、分辨率和时长显示
- 浏览历史只展示最近 7 天；旧记录保留在台账但不再出现在历史页
- 媒体库增加首次使用三步引导和零数据/无匹配两种空状态；预览和回收站统一「移入回收站」与「彻底删除」的边界文案
- 媒体库/采集箱的「同步中」改为延迟显示并保持最短展示时间，避免后台轮询造成标题栏闪烁
- 评分星星改用独立高对比 token，亮色模式下的已评分和未评分星星都更清晰
- 侧栏「内容」组按获取 → 采集箱 → 下载队列 → 媒体库 → 历史排序，贴合实际工作流
- 维护页标签与常见文案改为「重复文件 / 检查与清理 / 压缩视频 / 视频工具」，减少“查重、体检、审计、孤儿、台账”等术语
- 榜单条目支持忽略/恢复；详情弹窗内处理后会连续跳到下一项
- 榜单抓取数量支持 `500`（前 500 条）和 `2,3`（第 2–3 条）等形式，单次最多 500 条
- 榜单详情弹窗的数量跟随当前状态筛选，并支持跨页查看筛选后的完整结果
- 榜单自动处理会跳过已忽略、已入库、下载中和回收站条目，减少重复处理
- 榜单抓取结果提示改为「总数 / 新增 / 已有 / 忽略」摘要
- 榜单支持「只抓新增」增量模式，并在遇到连续已处理条目后停止保存后续旧数据
- 榜单抓取范围增加前 50 / 100 / 500 快捷项，并按榜单记住抓取范围、筛选、每页数量和增量开关
- 榜单新增历史快照弹窗，可选择两次快照查看新上榜、掉榜、上升、下降变化
- 下载队列支持按进度/添加时间/速度排序，默认进度从高到低；排队中改用蓝色，下载中保持琥珀色
- 项目切换从桌面标题栏移到侧栏 Reelkeep 品牌区，Logo 从 32px 放大到 44px，标题栏只保留窗口控制
- 首次使用增加欢迎引导；项目弹窗拆分为「新建项目 / 打开已有项目」，新建默认使用系统 Documents 父目录

### 榜单
- 榜单页默认进入「收藏」标签，新增「全部」「已删除」切换；删除改为软删除，先移到「已删除」，可恢复或彻底删除
- 榜单列表支持右键菜单：收藏、打开原网页、移到已删除；已删除项可右键恢复或彻底删除
- `/api/charts?includeDeleted=1` 返回已删除榜单及 `chart.deleted`；`DELETE /api/charts/{id}` 软删除、`?purge=1` 彻底删除；新增 `POST /api/charts/{id}/restore`
- 删除时保留历史快照并清除收藏；恢复后榜单保持停用，避免自动抓取
- 拉取 yt-dlp 榜单命中 OpenLoad/PhantomJS 分支时，List 先强制 Generic 枚举；仍失败再按单条 Extract 解析，避免直接返回 PhantomJS 错误
- 移除榜单「启用/停用」开关、停用徽标和启用状态筛选；`/api/charts/{id}/toggle` 路由删除，抓取不再受内部 `enabled` 标记限制
- 新增 `/api/charts/test`：自定义榜单添加前测试抓取，返回样例条目不写榜单/快照；测试成功后才能提交
- 自定义榜单只输入链接，自动识别 Bilibili / yt-dlp；移除解析方式下拉，创建和测试共用后端识别
- 榜单条目增加全部/未入库/待入库/解析中/已入库/已删除/回收站快捷筛选与数量；已入库条目可跳转媒体库
- 平台目录按 ID 和显示名去重，修复「从平台添加」出现多个同名 YouTube 等重复项
- 「待入库」页面调整为「采集箱」：标签改为待确认/解析中/失败/已入库/已忽略，去掉重叠的「未入库」
- 新增 `/api/charts/{id}/ingest`：榜单条目一键入库并下载；已有条目但缺文件时可补下载，重复调用幂等
- `/api/inbox/apply` 支持 `download=true`，采集箱可「入库并下载」或「仅入库」
- 榜单条目状态增加 `downloading/downloaded/download_failed`，区分仅入库、下载中和已下载
- schema v3：`rank_charts.auto_mode`，支持关闭/仅采集箱/自动入库并下载；自动模式只处理新快照
- 新增跨表审计：采集箱待确认但媒体库已有条目、已入库但无文件且无下载任务

### 内部源契约
- 新增 `source.Registry.ResolveDownload` / `source.ScrapeOne`，统一下载地址解析与链接抓取分派，去掉 API/下载器里重复的 `DownloadResolver` 断言
- `DownloadSpec` 增加 `Engine/Quality/Subtitles/PageURL/Candidates`；`rule.Package.Download` 增加 `Engine/Quality/SubtitleLangs`，`rule.List` 增加 `IncrementalDays`
- 清理从未执行的 `Download.Candidates`、`List.PageStart` 字段；`source.Manifest`/`/api/sources` 增加 `downloadModes/incrementalDays/stats/lastLatencyMs/healthAt`

### 下载引擎
- yt-dlp 支持画质上限（best/2160/1440/1080/720/480）与字幕（srt，语言可配）；设置页可调，单条任务可覆盖
- 分轨进度按 `ProgressUpdate.ID` 聚合，新增 `extracting/downloading/merging` 阶段；取消改用独立进程组 + WaitDelay，避免残留 ffmpeg
- `POST /api/download` 支持 `quality`/`engine`；失败任务可一键交给 yt-dlp 重试（需要登录的内部源会拒绝，避免凭据交给外部程序）
- 新增稳定错误码：`invalid_quality/invalid_engine`、`source_*`、`ytdlp_*`
- 处理 yt-dlp 已移除的 OpenLoad/PhantomJS 分支：解析时强制 Generic extractor 重试；热门站（auto/other）失败后也允许改用 web 源的静态解析/浏览器兜底；下载时同样用 Generic 重试，不再让用户安装已停更的 PhantomJS

### 内置源稳定性
- 4 个内置源新增离线 fixture（列表/详情/期望值）与 `TestBuiltinFixtures`；`FixtureFetcher` 支持 POST，覆盖 pektino 的 X/Twitter 解析接口
- 链接入库改为全自动：内置源 → yt-dlp；网页解析默认关闭，只在用户勾选「允许网页解析兜底」时作为最后手段
- 链接预览自动选择可用播放地址；移除人工「选择播放地址」下拉和 `picks` 交互
- 链接预览新增 `sourceLabel/engine/site`，显示可读来源而不是原始 key
- 已知内置源失败时只尝试 yt-dlp，不再用通用网页解析猜广告；web 候选增加可信度校验，广告/无元数据候选直接拒绝
- 内置源被停用时明确提示启用，不再自动落到网页解析；yt-dlp 版本/格式提取失败可一键更新
- 新增 yt-dlp 浏览器伪装（`--impersonate`）和浏览器 Cookie（`--cookies-from-browser`）设置；下载命令同步生效
- 外部工具默认安装/更新到 yt-dlp nightly（`yt-dlp-nightly-builds`），仍可手动切换到 stable
- 修正 nightly 更新检测：按当前版本识别 stable/nightly，比较对应频道最新版；更新 nightly 不再被误判为可更新或回退稳定版
- 抓取诊断新增 `missing-fields.json`；`/api/sources/test-all` 增加 `latencyMs/code`
- 新增 `POST /api/sources/health`，设置页显示健康延迟、下载模式与请求计数
- 修复 `qise`/`qise-video` 详情封面相对地址覆盖列表封面
- 修复 pektino 的 `contentUrl` 是 X/Twitter 播放页或图片时被当直链下载：优先取页面内 `video.twimg.com` mp4，不再对 Pektino 详情页调用 `/api/media`
- 规则源解析出的候选地址先做媒体探测；页面/图片/JSON 地址不会进入原生下载队列。解析接口只对配置的 X/Twitter 宿主生效
- 下载器遇到网页/图片响应会刷新一次源地址再试，仍失败则明确报错，不把坏内容存成 mp4
- `/api/sources/test-all` 增加 `resolveURL/contentType/mediaOK/mediaError`，源诊断能区分“解析失败”和“解析到但返回网页/图片”
- 四源实测：Pektino 4/4（媒体探测通过）、Qise 37/39（`pixelated`/`gangbang` 列表为空）、Hanime1 16/17（`genre-cosplay` 列表为空）、Hsex 站点持续 HTTP 525
- `/api/scrape` 的 `detailWorkers` 与 `incrementalDays` 现在真正生效；增量窗口可由解析器声明

### 内置源合并
- `qise` 与 `qise-video`（同站 `rfdjzz.qise100.com`）合并为单一 `qise`：39 个榜单，保留「视频区 / 单视频 / 分类 / 榜单」分组
- `rule.Field.Alternatives`、`Detail.URLs`、`Download.Kind=auto` 让一套定义同时兼容 `/videos/view/...`（mp4）与 `/video/view/...`（m3u8 → HLS）
- 旧 `qise-video` 源 id 通过 `source.Registry.RegisterAlias` 指向 `qise`：旧台账/下载任务/刷新继续可用；旧 `qise-video` 榜单会被自动停用（快照保留），需在榜单目录重新添加 `video-*` 榜单
- qise 的 `hosts` 补 `int.qiniuyun57.xyz`（当前封面 CDN）

### 数据与 API
- schema v2：`download_tasks` 增加 `quality` 列，旧任务空值表示跟随设置；`api = 4` 不变，`items` 结构不变
- `/api/state.settings` 增加 `ytDlpQuality/ytDlpSubtitles/ytDlpSubtitleLangs`；`/api/ytdlp` 增加 `qualities/subtitles`
- 新增 [docs/source-roadmap.md](docs/source-roadmap.md)，同步更新 API 契约、架构与开发指南

### 来源选择
- `/api/state` 新增 `sourceCatalog`：合并内置解析器（不读凭据）、配置源、Provider 标签和旧源别名，作为所有来源选择器的统一目录
- 媒体库来源筛选改为基于台账真实来源去重并显示数量；`qise-video` 等旧别名自动归入 `qise`
- `/api/rows?source=` 支持 canonical key、别名、大小写不敏感和 `unknown`（空来源）；`source=other` 不再隐式包含 `local/web`，旧保存视图需要重新选择来源
- 榜单页来源筛选只列出当前有榜单的来源，标签与媒体库统一；获取数据弹窗只显示「已启用 + 有榜单 + 支持抓取」的内置源，不再写死 `web/other`
- 移除榜单页「按来源抓取」按钮；单榜单抓取继续用榜单自身的刷新/抓取入口，本地视频入口保留在「添加」菜单
- 媒体库来源下拉按内容签名复用选项，后台封面/下载任务推进 `rowsRev` 时不再反复重建选项导致闪烁

### 封面与卡片
- 移除设置中心的「卡片封面」比例选项；默认布局固定宽视频，等高行/瀑布流固定使用封面实际比例（测量值优先，`res` 回退）
- 自适应模式按 `res` 选择 16:9、3:4 或 1:1；`res` 为空或非法时回退 16:9
- 媒体库画廊、标签、合集影片、概览最近卡片跟随该偏好；合集本体封面保持不变
- 媒体库画廊新增「默认 / 等高行 / 瀑布流」三种布局，统一在设置中心切换并持久化
- 默认布局固定 16:9 宽卡片，所有条目按宽视频展示；按密度一行 5 / 6 / 7 条（宽松/标准/紧凑）
- 默认布局只在 **Ctrl + 悬浮** 时展开实际比例浮层，不挤压其他卡片，展开/收起带 180ms 过渡
- Ctrl + 悬浮支持在默认/等高行/瀑布流画廊中连续浏览：按住 Ctrl 在卡片间移动时浮层保持并立即切换卡片，离开画廊或松开 Ctrl 才收起
- 悬浮浮层优先播放视频（本地媒体或 preview），视频未就绪/不存在时保留封面占位；浮层强制激活 preview，不依赖二次鼠标进入
- 等高行改为固定媒体高度 + 最小卡片宽度（紧凑 180 / 标准 210 / 宽松 240），剩余宽度用 flex 均分；竖屏封面用 cover 填满卡片以保证信息区和存在感
- 瀑布流按 CSS 多列堆叠，保持 `column-fill: balance` 与不跨列拆分
- 等高行/瀑布流优先使用图片加载后的自然宽高比；`res` 为空时也能识别横竖封面，加载完成后自动重排
- 表格默认自适应：媒体库表格改为方形封面槽位 + `object-contain` + 模糊背景，行高与虚拟滚动保持稳定
- 待入库、榜单条目、队列、回收站、历史、体检、查重、转码等封面统一为完整显示（contain），不再强制 `object-cover` 裁切

### 文档
- 新增 [AGENTS.md](AGENTS.md) 和 [docs/development.md](docs/development.md)：开发约定、验证矩阵、发布流程、常见坑与 1.4.1 交接记录
- README 增加开发/交接入口，更新 CI 与前端构建说明

## 1.4.1 — 2026-12-01

### 移除外部源层
- 内置解析器继续随程序编译；删除外部 JSON 源包、在线索引、`.rkx` 原生 Extractor、版本回滚和 `reelkeep source` CLI
- 删除 `/api/sources/index|install|package|import|import-zip|import-rkx|remove|restore|versions|rollback|export`，保留列表、启停、测试、统计和登录凭据端点
- 设置页移除「内容源」入口，改为「内置解析器」卡片；平台页独立为 `/platforms`，yt-dlp 引擎状态移到诊断页
- 删除 `sources/`、源包构建/发布 ZIP、相关文档、Schema 和 skill

### 迁移
- 内置解析器启停/最近运行状态迁移到 `%APPDATA%\Reelkeep\source-state.json`；首次启动读取旧 `sources.index.json`
- 旧外部源文件不自动删除、不再加载；登录凭据目录不变
- 引用已移除外部源的 `engine=rule` 榜单自动停用，快照和已入库数据保留

## 1.4.0 — 2026-12-01

### 榜单维护
- `/api/charts` 增加派生字段 `pageUrl`：yt-dlp 用配置 URL，规则源用 `siteUrl + rank.path`，B 站回退到排行榜总页
- 榜单列表、详情头部增加「打开榜单页面」链接
- 榜单条目表格增加「打开原页面」外链按钮

### P1：中期体验与安全
- 新增存储治理概览：媒体/数据库/cache/快照/转码备份/数据库备份占用、可释放空间、查重/体检/压缩/备份闭环
- 新增结构化日志：`level/at/requestId/fields`、内存 500 条、`data/logs/app.jsonl` JSONL、慢请求 warn
- 新增 `/api/logs`、`/api/diagnostics`、`/api/diagnostics/export` 与独立「诊断」页
- 新增任务 SSE `/api/tasks/events`；任务中心优先 SSE，失败自动降级轮询
- 前端路由全部懒加载，PreviewDialog 懒加载；charts/preview 大页面拆分
- 自动更新增加 Ed25519 清单签名校验、更新状态、更新前数据库备份与 Windows 回滚上一版
- NSIS 安装包缓存到 `updates`；卸载时清理
- 新增 `/api/update/status`、`/api/update/rollback`
- 构建/CI 支持注入 `REELKEEP_UPDATE_PUBLIC_KEY`；发布支持可选 `SHA256SUMS.sig`

### P0：可维护性 / 可观测性
- 新增 `GET /api/tasks` 统一任务读模型；任务中心只读这一个接口，不再分别轮询 `/api/state` 与 `/api/dedupe/status`
- 任务中心新增转码、工具安装进度；下载暂停/继续/中断、抓取/查重/转码取消统一走 `actions`
- 新增 `internal/task`，任务状态在执行器与 UI 之间只做投影，不复制状态
- 新增 `schema_migrations` 版本表；迁移在事务内执行，失败回滚并阻止启动；版本 1 兼容现有老库
- 统一 API 错误协议：错误响应新增 `code/message/retryable/requestId`，保留旧 `error` 字段；所有响应带 `X-Request-Id`
- 前端新增 `ApiError`，HTTP 错误自动解析稳定错误码
- 拆分 `internal/api/handlers.go` 与 `scrape.go`：按状态、封面、合集、快照、媒体写操作、配置、资源、抓取任务、链接抓取、诊断等职责拆文件
- 新增 Playwright 关键路径 smoke：启动、导入、维护中心、榜单弹窗、任务接口、设置页；使用隔离 `.tmp-e2e-*` 项目与系统 Chrome
- `/api/state`、`api=4`、现有业务字段保持兼容

### 列表源 / 旧源兼容
- 新增 `source.ListSource`：列表源只返回 `ItemRef`（provider/nativeID/pageURL），不再负责详情/下载
- 新增 `source.LegacyList`：旧 `source.Source` 自动包装成列表源，旧源包无需改动
- 新增 `source/ytdlp.ListAdapter`：用 `--flat-playlist` 枚举播放列表/频道，支持 `{page}` 模板
- 新增 `source.ListSourceAdapter`：列表源产出 ItemRef 后逐条交给 Provider 详情器，单条失败不拖垮整轮
- `POST /api/scrape` 支持 `listSource`：v2 列表源 -> Provider 详情 -> 现有入库
- 源管理页显示 `旧版/已退役/建议替代` 标记
- 源管理页新增 Provider 引擎状态卡：yt-dlp 版本、JS runtime、Cookie、列表源数量
- `deprecated=true` 的源不再进入自动链接归类/抓取，但仍在源管理中可见并可手动处理
- 新增隔离项目集成测试：`listSource -> Provider 详情 -> applyScrape` 全链路
- 新增 `listUrl`/`listLimit` 清单字段：配置即可注册 yt-dlp 列表源，无需写 Go 代码
- 新增完整闭环测试：`listSource -> Provider -> 下载 -> 扫盘回填`
- 新增 `GET /api/list-sources` 与 `/api/state.listSources`；旧源以 `tier=legacy` 出现
- `sources.json` / 源包支持可选 `provider`、`tier`、`replacement`、`deprecated`
- 所有带 `ranks` 的源（内置/导入、声明式/原生）统一生成 `rule` 榜单，不再只同步原生 Extractor
- 源榜单默认启用；源删除/恢复、rank 增删与用户删除状态分离，重启不会误恢复已删榜单
- 榜单目录加入所有源 ranks，删除后可手动恢复；`/api/charts` 支持创建 `engine=rule` 榜单
- 榜单来源筛选正确识别内置源（`origin=builtin`），内置源不再显示为外部源

### 数据身份 / 迁移
- 新增 Provider 身份：`provider@nativeID`（如 `youtube@dQw4w9WgXcQ`），`source/source_id` 分别存 provider/nativeID
- 新增 `internal/identity`：provider 归一化、token 解析、稳定 UID
- `items.uid` 改为不可变：`backfillUIDs`/`UpsertRows` 只补空值，不再随 token/source 变化重算
- 新增 `token_aliases` 与 `deleted_tokens.uid`；旧 token 可继续打开，合集/标签/下载任务按 uid 保持关联
- 新增 `reelkeep migrate token-v2 --project <dir> [--apply]`：dry-run 在数据库副本上执行，apply 前自动备份
- 新增 `--rollback`：恢复最近一次 pre-token-v2 数据库/ledger，并按记录反向改名缓存文件
- token alias 支持多跳解析；写新别名时自动折叠已有链
- 迁移完成后重写 `ledger.csv`（含 uid），回滚时一并恢复
- 下载任务、链接候选、封面任务、删除记录、审计、种子文件同步迁移
- `ledger.csv` 末尾追加 `uid` 列；`/api/rows` 行对象也带 `uid`
- token 迁移同步重命名封面/缩略图/快照缓存文件，避免换 token 后旧封面丢失
- 新增 `GET /api/providers`：yt-dlp 状态（版本/JS runtime/Cookie）与列表源摘要
- 新增 Ranking Pipeline v3：`rank_charts` / `rank_snapshots` / `rank_entries`
- 新增 `/api/charts` 抓取、最新快照、历史、diff、导入条目
- 新增 Bilibili 排行榜 JSON 适配（全站榜/原创榜）和 yt-dlp 列表榜单
- 新增前端「榜单」页：抓取、查看、导入前 20 条
- 榜单支持启用/停用、自定义 Bilibili/yt-dlp 榜单、封面、分页、单条入收件箱
- 榜单支持改名、清空历史快照、删除（软删除，内置榜单重启不恢复）
- 新增可枚举榜单目录与模糊搜索：Bilibili 全站/原创/分区榜、已配置的 yt-dlp 列表源
- 新增在线发现：输入关键词搜索 YouTube，提取未添加的频道并直接建榜
- 新增产品级支持平台目录：TikTok/YouTube/Bilibili/Vimeo 等未配置时也能搜索并一键引入
- 平台目录扩展为 yt-dlp 全量 extractor（约 1300+），精选平台置顶并标记“推荐”
- 平台区分 `chart` / `link`：单链接平台不再创建空榜单，明确引导到收件箱粘贴 URL
- 新增“平台”管理页：查看已引入平台、去榜单/粘贴链接、取消引入
- 取消引入只移除平台标记，不删除已有榜单
- 平台搜索支持分页/加载更多/全部；引入平台自动创建默认榜单
- Twitch/X/Instagram 等仅单链接平台会明确标注
- 榜单封面改为 16:9 缩略图，不再使用方形裁切
- 新增 `engine` / `origin` 元数据：ytdlp / rule / web / local，provider / imported / builtin
- 新下载按 `media/<engine>/<provider>/<uid>.mp4` 分层；旧任务 engine 为空时保持旧路径
- 封面/缩略图新文件按 uid 命名，旧 token 缓存仍可读取；快照继续按 token 命名并随迁移改名
- 修复无格式列表项导致的 `ExtractedFormat` 空指针崩溃
- 修复 yt-dlp Cookie/JS runtime/handoff 与 qBittorrent 设置未写入 config.json 的问题
- 自动首帧封面改为按 uid 命名；远端封面与缩略图也走 uid

### 链接解析
- 解析/下载改用 [go-ytdlp](https://github.com/lrstanley/go-ytdlp)：参数、`--dump-json` 输出和进度回调由库维护，格式选择交给 yt-dlp（`bv*+ba/b` + `requested_formats`），不再自己给格式打分
- 热门站修复：自动检测 Deno/Bun/Node 并传 `--js-runtimes`；旧版 yt-dlp 不认新参数时先去掉 JS runtime，再退到最小参数集重试
- Provider 行提前暴露 `availability` / `has_drm` / `live_status`；DRM 视频直接拒绝
- 列表源支持有界并发详情、已知 token 跳过详情；列表源失败单条不拖垮整轮
- Provider 媒体文件按 `media/ytdlp/<provider>/<uid>.mp4` 分层，不随 source 改名而丢文件
- 源管理页可点击列表源直接抓 3 条测试
- deprecated 源在显式抓取时也会被拒绝，不再只是隐藏
- 新增「yt-dlp Cookie 文件」设置：只保存 cookies.txt 路径，Reelkeep 不读取内容、不使用浏览器 Cookie；YouTube 年龄限制/Bilibili 高清等登录内容可用
- 新增可选 yt-dlp 解析：设置里填写路径或自动下载（GitHub Release + SHA256 校验）
- 链接抓取全自动路由：已安装源优先，失败自动重试 yt-dlp / 网页解析；界面不再让用户选择解析引擎
- Provider 行统一走 yt-dlp 下载，不再把会过期的签名直链写进台账
- 有音视频合一直链时交给现有下载器（Legacy 行）；Provider 行由 yt-dlp + ffmpeg 合并/下载
- 下载队列显示 yt-dlp 任务进度；刷新地址会保留本地文件绑定/评分/状态
- 自动下载/解析跟随 Windows 系统代理，修复 GitHub Release 直连超时
- 网页解析静态 HTML 里找不到 `m3u8/mp4`（地址由 JS 生成、被 Cloudflare 挑战、播放器是 iframe）时，自动用本机 Chrome/Edge 渲染页面并截获网络请求，取出真正的播放地址；`REELKEEP_NO_BROWSER=1` 可关闭
- `og:video` 指向播放器/嵌入页时不再当成视频直链，改用浏览器抓到的真实地址
- 页面里只剩播放器地址（如 `youtube.com/embed/...`、`player.xxx.com/...`）时直接报错，不再把播放器页当视频下载
- 主页面只有播放器 iframe 时自动跟进解析（最多 3 层），带父页 Referer，下载时用播放器页做 Referer
- 播放地址判定只看 URL 的 path：广告/统计把 `/video.mp4` 塞进查询参数时不再被当成视频
- 浏览器抓包跳过图片/字体/样式请求，广告 GIF/PNG 不再进入候选
- 同一页多个 `<video>`（广告位排在正片前）时按信号打分：poster 与封面一致、JSON-LD 声明、m3u8 主清单加分，广告容器/广告路径重罚
- 预览里可以「换一个播放地址」：显示所有候选和来源，选定后入库用你选的那个（`picks` 随抓取请求提交）
- 热门站（YouTube / Vimeo / Dailymotion / Twitch / X / Reddit / TikTok / Instagram / Bilibili / Niconico 等）整条交给 yt-dlp：解析失败不再回退网页解析，避免把页面广告/预告当正片；设置里可关闭该直通（逃生开关）
- 安装包可直接内置 yt-dlp（`scripts/fetch-ytdlp.ps1` 下载并校验 SHA256，NSIS 安装到程序目录），开箱即用，用户仍可在设置里换路径/更新
- 修复「一直卡在解析」：链接抓取每条 3 分钟硬超时；浏览器嗅探总预算 60s/单次 30s，启动、CDP 连接、页面加载全部带超时；启动失败自动换一次性配置目录重试；预览接口到点后最多再等 2s 就返回，未完成的条目标「预览超时」，不再无限等（迟到结果丢弃）
- 链接预览失败时给出可点动作：「更新 yt-dlp」（强制重装最新版并显示版本变化）、「用浏览器重试」（跳过 yt-dlp 重新解析）
- yt-dlp 报错翻译成中文提示：PhantomJS/OpenLoad 遗留分支、需要登录、站点风控（412/403/429）、不支持的站点等

### 下载
- HTTP 下载校验响应 `Content-Type`：返回 `text/html`/JSON/XML（播放器页、错误页、接口）或 `image/*`、字体/CSS/JS 时直接失败，不再存成「能打开但没画面」的 mp4；已写入的 `.part` 会清掉
- 再按文件头兜底：GIF/PNG/JPEG/WebP 图片或网页/JSON 内容即使伪装成 `application/octet-stream` 也会被识别并拒绝（广告位常 302 到一张 GIF），提示是页面上的广告/占位图而不是正片
- 封面任务：新抓到的条目优先出封面（`next_at` 置空排到队首），队列一次唤醒连续消费多批，不再排在几百条历史任务后面等几十分钟

### 桌面
- 桌面壳启动失败时弹出错误框（含日志路径），不再双击后静默退出
- 新增 `scripts/deploy.ps1`：构建后覆盖普通目录并重启桌面版，避免从低完整性工作区直接运行

## 1.2.1 — 2026-11-20

### 抓取
- 抓取数量支持范围写法：`500` = 前 500 条，`300,400` = 第 300–400 条（兼容中文逗号）
- 范围起点/终点不限，只限制单次最多 500 条；跳过段不请求详情
- 修复增量模式下范围抓取拿不到目标条目（如 `101,101`）：已知条目也占位置，skip 正常消耗
- 自动翻页改为按列表位置推进：前几页全是最近抓过的条目时继续翻到目标条目

### 预览浮窗
- 预取前后各两项封面，切换上一项/下一项直接命中缓存，不再先闪加载骨架
- 封面响应允许浏览器缓存（`private, max-age=600`，地址带封面版本号），换封面自动失效
- 修复浮窗第一次点击打不开
- 修复本批新增/合集的上一项、下一项与总数只覆盖当前页或整库的问题
- 抓取/导入结束后立即刷新列表与翻页 token，浮窗总数和翻页马上正确

### 下载
- 表格下载按钮接入队列状态：排队/下载中/暂停时禁用并显示百分比
- 批量下载自动跳过已有文件、已在队列、无播放地址的条目，并提示跳过数量
- 「全部暂停」包含排队任务；单条继续只恢复目标条目

### 界面
- 媒体库工具栏精简：高级筛选收进「筛选」，列设置/保存视图收进「显示」，操作收进「更多」
- 新增已应用筛选 chips，可单个清除或一键重置
- 桌面窗口标题栏去掉重复图标与应用名，项目切换统一在标题栏
- 「缺失封面修复」分批处理全部缺失封面，不再限制 40 条

## 1.2.0 — 2026-11-19

### 抓取稳定性
- 网络异常（连接失败/超时/读包失败）统一识别为 `ErrNetwork`
- 列表页网络异常立即中断本轮抓取；详情页全部网络异常或全部被反爬拦截时中断
- 错误信息明确写「抓取中断：…」，源状态同步记录

### 预览体验
- 上一项/下一项：左右滑入 + 淡入 240ms
- 删除：缩小淡出 180ms 后自动跳转
- 下载中在画廊卡片和浮窗显示进度条 + 百分比（排队/暂停也有状态）
- 修复下载百分比一直为 0（`expected` 缺失时回退 `total`）
- 全屏播放 2.6s 无操作自动隐藏控件，鼠标移动恢复
- 全屏时 Esc 只退出全屏，不关闭浮窗
- 下载失败显示可读原因（连接失败/超时/404/403/证书/磁盘不足），点击可重试
- 画面与控制条重叠区域：控件优先，其余区域仍可点击播放/暂停

### 统计
- 总时长保持全部条目；「今日 +N」改为今日新增时长（如 `+5.2h`）
- 「总数」卡片增加今日新增条数
- 回收站条目不再计入总时长、今日新增、未下载、分辨率、收藏等统计

### 外观
- 暗色改为近黑石墨配色（背景 `#07080a`、冷蓝主色 `#99c8ff`）
- 亮色对齐 DSH 中性白灰（背景 `#f7f8fa`、主色 `#2f6bff`）
- 字体栈对齐 DSH（Inter + 系统字体），补齐字重平滑与 text-autospace
- 清理组件里残留的蓝黑硬编码色，统一走主题变量
- 侧栏字号调大（导航 12.5px、分组 10px、图标 17px）

## 1.1.0 — 2026-11-18

### 新源与解析
- 源包新增 `resolve` 段：把链接交给第三方解析接口（支持 POST），用 `jsonPath` 取直链
- 新增 `linkHosts` / `resolve.onlyHosts`：X/Twitter 链接并入 pektino 源配置解析
- 新增 `source.PlaylistSupporter`：没有 playlist 段的源不再误走清单解析，链接抓取恢复正常

### 预览浮窗
- 浮窗支持「删除」（移入回收站，提示里可撤销），删除后自动跳下一条/上一条
- 支持 Delete 快捷键删除；点击画面任意位置播放/暂停；进度条与控制条不误触发
- 悬浮封面：轻蒙版 + 大号播放/下载图标 + 文案，点击画面即可播放/下载
- 显示文件路径，点击打开所在文件夹
- 修复暂停后声音继续、空格与按钮状态不一致、重复播放按钮、透明度过渡闪屏

### 抓取与数据
- 详情页拿不到播放地址时自动用浏览器再渲染（年龄确认/纯前端页面）
- 下载 403 时先尝试刷新地址，提示改为「可能已过期或下架」
- 设置新增「数据体检 · 无效视频文件」：数量、列表、路径、打开位置
- 本批视图跟随新一批任务自动更新

### 其它
- 通知提示统一到右上角
- 浮窗支持下载/删除等交互细节打磨

## 1.0.8 — 2026-11-18

### 抓取速度
- 详情页改为并发抓取（`defaults.detailWorkers`，默认 4，上限 16），输出顺序不变
- 修复「增量」勾选不生效：最近 3 天抓过的条目跳过详情页
- 源包可调 `defaults.rateLimitMs`（同域最小间隔，默认 200ms）

### 反爬
- 浏览器层换成 go-rod：持久 profile（保留登录/挑战 Cookie）、拦截图片/字体/媒体、等待渲染稳定
- 识别挑战页（Just a moment / cf-challenge / 人机验证等），自动切浏览器兜底，仍失败则明确报错
- 同域限速自适应：429/503 间隔翻倍（上限 2s），成功后逐步恢复
- 浏览器拿到的 Cookie 自动合并回该源凭据，后续 HTTP 请求直接复用
- 支持 `REELKEEP_BROWSER` / `REELKEEP_BROWSER_DIR` / `REELKEEP_BROWSER_CDP`（外部 CDP 浏览器）
- 源管理页显示每个源的请求统计：2xx / 拦截 / 挑战 / 失败

### 其它
- macOS dmg 打包在 CI 上失败时自动重试

## 1.0.7 — 2026-11-18

### 源与抓取
- 新增源包在线索引：`sources/index.json` + 生成脚本，可在「源管理 → 可用源」一键安装/更新，安装时校验 sha256
- 源包新增 `defaults.render: browser`：用本机 Chrome/Edge 无头渲染后再解析，适合纯 JS 站点
- 源包新增 `defaults.tlsProfile`（chrome / firefox / safari）：按浏览器 TLS 指纹发请求
- 设置页新增「源索引地址」，默认指向仓库里的公共索引

### 安全
- 新增 Origin / Host 校验：跨站请求与 DNS 重绑定一律拒绝；未注册的 `/api/*` 返回 JSON 404
- 新增 `GET /api/health` 轻量探活接口

### 修复
- 分辨率筛选改为语义匹配：1080p+ / 720p+ / 4K+ / 竖屏不再返回 0 条
- 单实例文件锁 + 端口记录，避免同时启动两个进程；探活改用 `/api/health`
- 彻底删除改为先删台账再删文件；导入本地视频不再重复登记已下载文件；孤立文件统计按稳定 uid 匹配
- 下载回填、播放计数改为定向更新，避免整行覆盖；设置保存串行化

### 体验
- 队列补「已取消」Tab；合集/标签详情分页；封面选择限制 150 条
- 列表、历史、回收站、设置、源管理补错误态与重试
- 预览弹窗小屏上下排布；视频加载失败提示；快照删除加确认；抓取上限提示与后端一致

## 1.0.6 — 2026-11-18

### 源与抓取
- 核心与具体站点解耦：删除 pektino 专用数据修复、标题后缀清洗、token 归一和默认源写死
- 源包新增可选字段 `linkMatch`：链接抓取按 URL 路径正则归类，同站多源不再靠代码判断
- 未声明 `linkMatch` 的旧源包按榜单路径静态前缀归类（`/video` 不会误吞 `/videos/…`）
- qise / qise-video 源包补上 `linkMatch`
- 移除设置里的 `qise Cookie`；登录凭据统一在「源管理 → 登录凭据」填写（旧配置不再读取）

### 媒体库
- 来源筛选补上「其他」；选中后包含 `other` 与 `local`
- 服务端分页 `source=other` 同步按兜底分类过滤
- 获取数据的来源列表不再出现「其他」

### 其他
- 测试夹具与注释去掉站点名；随仓库源包的校验改为遍历 `sources/` 目录
- 源包 schema 与技能文档补充 `linkMatch`

## 1.0.5 — 2026-11-18

### 安装与源包

- 安装包内置源包，首次启动自动释放
- Windows 安装器自带 WebView2 引导程序，缺失时自动安装
- 设置页新增「自动下载 FFmpeg」
- 源管理支持导入 `.zip`，可一次导入多个源
- 构建/发布自动生成 `reelkeep-sources-<版本>.zip`

### 源

- 新增 hanime1 源
- hanime1 支持播放清单导入并自动创建合集
- hanime1 扩充为 17 个榜单/分类
- hsex 签名 HLS 地址 403/410 时自动刷新详情后重试
- pektino 旧 token 规范化为 `pektino@source_id`
- pektino 旧媒体文件自动重命名并恢复播放关联
- pektino 旧数据一次性全量刷新元数据

### 合集

- 合集列表改为卡片网格
- 新增 `/collections/:id` 详情路由
- 合集支持搜索、排序、仅看有内容
- 默认封面取第一条影片，支持自定义封面
- 新建合集改为独立弹窗
- 合集更新时间随成员变化刷新

### 媒体库

- 浮窗上一项/下一项按当前筛选和列表顺序
- 抽卡只从当前筛选结果抽取
- 「今日新增」使用本地日期，服务端分页同样生效
- 来源筛选改为读取源管理实际列表
- 修复 token 重命名后媒体文件关联丢失

## 1.0.4 — 2026-11-17

### 播放器

- 播放中切换上一项/下一项会继续自动播放
- 点击封面直接开始播放
- 上一项/下一项移入底部工具栏，不再全高覆盖画面
- 切换上一项/下一项不再关闭浮窗
- 短按空格切换播放/暂停，长按 300ms 后才进入倍速
- 暂停不再卸载 video，修复黑屏和进度异常
- 修复跨视频续播：切换/关闭前保存，进入新视频时正确恢复
- 可编辑状态下才允许修改合集/标签，去掉对勾符号

### 媒体库

- 表格封面改为高清原图
- 修复评分列与入库时间列交叠
- 评分后立即刷新，不再需要手动刷新
- 标签编辑后表格实时更新
- 表格标签支持多行，限制在行高内
- 表格标签样式与卡片统一：边框、底色、圆点
- 卡片标签移到浏览/点赞行右侧
- 卡片标签改为单行彩色 chips，超出显示 +N
- 画廊标签样式整体优化

### 队列

- 修复下载队列每次刷新重新排序
- 同一秒加入的任务按 token 稳定排序

## 1.0.3 — 2026-11-17

### 合集与标签

- 恢复并保留「合集」：合集页、合集筛选、批量加入/移出
- 新增独立「标签」体系：`tags` / `item_tags`，与合集互不影响
- 标签支持新建、改名、改颜色、删除、合并
- 打标签时可直接临时新建标签
- 表格与画廊展示标签 chips，详情弹窗可同时编辑合集和标签
- 标签支持多选交集筛选，合集筛选可叠加

### 来源

- 链接抓取按 host 自动归类到具体源
- 移除「网页」分类，新增「其他」兜底分类
- 旧 `web` 数据自动迁移到「其他」
- 来源顺序调整为：本地 → 外部源 → 其他

### 审计修复

- `/api/state` 不再返回 qBittorrent 密码和明文 Cookie
- 状态接口支持 `rowsRev` 增量，避免重复传输整库
- 取消下载立即清理 `.part` 并删除队列记录
- 新增清空失败队列
- 启动时不再恢复旧磁力任务
- 历史页支持清空历史
- 设置页支持 HTTP 下载限速
- 新增清理封面缓存
- 表头虚拟滚动偏移动态计算
- FTS5 改为按需重建

### 说明

- 磁力入口暂时关闭，已有磁力任务启动时会被取消
- 已有合集数据保留，标签使用独立数据表

## 1.0.2 — 2026-11-17

### 媒体库与历史

- 新增「历史」页：按播放日期分组、可展开收起、默认展开最近一天，封面/按钮均可播放
- 播放器第一次播放时写回 `play_count / last_play`，关闭后再次打开会重新计数
- 预览弹窗提升为全局 PreviewHost，历史页点击立即生效，不再切菜单后才弹

### 表格

- 表格改为固定布局，排序时列宽不再跳动
- 封面缩略图放大到 64×86；标题列限制宽度并截断
- 表头、横向滚动条在竖向滚动时保持可见
- 表头/行勾选框与操作列居中对齐
- 新增列显隐和拖动列宽，偏好持久化
- 超过 80 行启用表格虚拟滚动；画廊启用离屏渲染优化

### 队列与下载

- 队列卡片恢复原尺寸；修复悬浮时全部卡片一起高亮（命名 group）
- 失败条目支持单条重试
- 下载完成跳转到「已完成」，隐藏已取消标签
- 下载重试次数/间隔可在设置中调整（1–8 次、1–30 秒）
- 修复暂停/继续时的双 goroutine 竞态，续传从 `.part` 实际大小继续；全部暂停后单条继续可生效

### 源与抓取

- pektino：新增日榜（根路径），列表改用 HTML 卡片 50 条/页
- hsex：补齐最新/最热/周榜/月榜/5分钟+/10分钟+
- qise：补齐 24 个 `/videos` 分类；新增 `qise-video` 源覆盖 `/video` 单视频 15 个分类
- 「全部榜单」测试升级：列表/详情/封面/下载解析/mode 全链路，并展示每阶段结果
- 抓取器新增按 host 限流（200ms）和 429/503 退避，避免 hsex 1015 限流

### 其他

- FFmpeg 自动查找：设置、PATH、程序目录、常见安装目录、旧项目配置
- 设置页视频数/占用/封面数修复，不再显示 0
- 删除时间轴快照不再二次确认
- SQLite 增加 source/first_seen/last_play/rating 索引
- 抓取任务进度补齐 Total，不再显示 44/0

## 1.0.1 — 2026-11-16

### 修复桌面端项目切换

- 第二个桌面进程与第一个共用 WebView2 user data 目录，创建 Controller 报 `8007139f` 后崩溃，窗口不出现
  - 每个进程改用独立 WebView2 数据目录（登录凭据仍在 secrets，不依赖 WebView2 会话）
- 切到**已经打开**的项目时，不再创建第二个 Wails 窗口（`Existing` 实例没有 Server，会空指针）
  - 改为按窗口标题聚焦已有窗口；找不到（例如 CLI 起的服务）才开浏览器
- `boot.Start` 扫描 `base..base+19` 端口，复用同项目已运行实例，避免重复起服务/双写数据库
- 新增 boot 测试：同项目在相邻端口复用
- 实测：A→B 打开新窗口；重复切 B 只聚焦；同项目再次启动只聚焦，进程/端口不增加

## 1.0.0 — 2026-11-16

### P4 边界收尾

- token / 来源名路径安全：拒绝 `/`、`\`、`..`、Windows 非法字符，阻止下载路径穿越；启动时发现历史坏任务直接标记 failed
- HTTP 206 校验 `Content-Range`：起始位置不符时删除 `.part` 从头重下，避免拼出坏文件
- 410 刷新只执行一次：刷新后仍 410 直接失败，不再重复请求
- 断流续传：读取中断/不完整时自动重试（最多 2 次），从 `.part` 实际大小继续 Range
- HLS 失败清理 `.part`（不能断点续传，避免留下坏文件）
- 新增边界测试：非法路径、206 范围不匹配、410 只刷新一次

### 1.0 发布

- 功能范围完成：项目工作区、源包/登录/抓取、下载、媒体库、快照、桌面壳、安装器、CI、自动更新（未签名）
- 代码签名保留为 TODO（见 `docs/release-signing.md`）

## 0.10.0 — 2026-11-16

### Windows 自动更新（未签名）

- 设置 →「版本与更新」新增「下载并安装」（仅 Windows 桌面版）：
  - 读取 GitHub Releases 最新版，自动挑选 `Reelkeep-Setup-*.exe`
  - 优先用 GitHub asset 的 `digest` 校验 SHA256；没有则下载 `SHA256SUMS` 兜底
  - 校验通过后以 `/S` 静默启动 NSIS 安装器；安装器结束当前进程、覆盖安装，并自动启动新版本
  - 校验失败/缺 SHA256 时拒绝安装
- 其他平台仍显示「前往下载」；macOS/Linux 不做自动覆盖安装
- 未做代码签名，Windows 可能提示「未知发布者」；SignPath/GPG 方案保留为 TODO（见 `docs/release-signing.md`）
- 测试：安装包选择、下载 SHA256、SHA256SUMS 解析、Web 模式拒绝自动安装
- NSIS 静默安装成功后自动启动新版本

## 0.9.9 — 2026-11-16

### 免费/开源签名

- Windows：接入 **SignPath Foundation**（开源项目免费）
  - CI 上传未签名 artifact → SignPath 代签 → 替换 exe/installer
  - secrets：`SIGNPATH_API_TOKEN / ORGANIZATION_ID / PROJECT_SLUG / SIGNING_POLICY_SLUG / ARTIFACT_CONFIGURATION_SLUG`
  - 未配置时自动跳过，仍产出未签名包
- Linux：Release 生成 `SHA256SUMS`；配置 `GPG_PRIVATE_KEY` 后追加 `SHA256SUMS.asc`
- macOS：保持 ad-hoc 签名（免费，未公证）；Developer ID/notarization 需要付费 Apple 账号
- 新增 [docs/release-signing.md](docs/release-signing.md)，说明免费路线、SignPath 配置、GPG 校验与自动更新前提

## 0.9.8 — 2026-11-16

### macOS / Linux 桌面包

- macOS：`scripts/package-macos.sh` 生成 `Reelkeep.app` + `.dmg`（Intel / Apple Silicon）
  - Info.plist、`.icns`（从 512 PNG 生成）、ad-hoc `codesign`
  - 未公证：首次打开需右键 → 打开
- Linux：`scripts/package-deb.sh` 生成 `.deb`（amd64 / arm64）
  - 安装到 `/usr/bin`，带 `.desktop` 与图标
  - 依赖系统 `libgtk-3-0`、`libwebkit2gtk-4.1-0`、`libjavascriptcoregtk-4.1-0`
- CI 的 unix 矩阵扩展为 macOS Intel/ARM、Linux amd64/arm64，产出 `.dmg` / `.deb` / `.tar.gz`
- 不做 AppImage：会把整套 WebKitGTK 再打一遍，体积/兼容性都差；`.deb` + 系统依赖更合适

## 0.9.7 — 2026-11-16

### P0 验收基线

- 新增 `docs/api-contract.md`：冻结 `/api/*` 路由、状态码与业务错误约定
- 移植旧版 25 项 HTTP 验收为 Go 测试 `TestP0Acceptance`：
  首页/静态资源/路径穿越、state、cover、export、project、scan、收藏、评分、配置校验、scrape、下载、SSE、rowsRev、项目导入
- 新增金标字段基线 `TestGoldenStateShape` + `internal/api/testdata/*.golden`：
  固定 `rows[].34 字段`、`stats`、`project`、`download` 的字段集合
- 新增诊断基线 `TestScrapeDiagnosticsBaseline`：
  固定 `meta.json / progress.json / result.csv / scrape.log` 的目录与关键字段
- `POST /api/download` 在一条都没入队时返回 `ok:false + error`（不再假装成功）
- 现有 41 项路由冒烟、`.part` 修复测试继续保留

## 0.9.6 — 2026-11-16

- 图标改为「R.」：自绘 R 路径 + 右下圆点，替换上一版胶片盘/书签标记；同步 logo/ico/syso/安装器
- 浏览器标题改为「Reelkeep · 媒体库」
- P4：`POST /api/download/repair` 真正可用
  - 扫描 `media/**/*.mp4.part`：已有正片且更大时删除残留
  - 用 ffprobe 校验时长；没有 ffprobe 时用 ffmpeg 解一帧兜底
  - 校验通过才把 `.part` 改名为正片，无效文件保留
- P0：新增 HTTP 契约冒烟测试，覆盖 41 个 `/api` 路由（含状态码断言）
- 修复测试里 media 路由路径；测试/构建全绿
- 安装器重新打包为 0.9.6

## 0.9.5 — 2026-11-16

### 新品牌图标

- 不再沿用 pektino 的「P」图标，改为 Reelkeep 自己的标记：胶片盘 + 播放三角 + 书签（Reel + Keep）
- 同步更新：`web/logo.svg`（界面）、`build/appicon.png`、Windows `icon.ico`、`desktop/icon.png`、Windows `.syso`、安装器图标

### CI / 签名 / 更新检查

- macOS（amd64/arm64）与 Linux（amd64）桌面版加入 CI，产出 tar.gz 裸二进制（暂无 .app/.deb）
- Windows CI 支持可选代码签名：配置 `WINDOWS_PFX_BASE64` / `WINDOWS_PFX_PASSWORD` secrets 后，用 signtool 签 exe 与安装器；未配置则跳过
- 设置页新增「版本与更新」：调用 GitHub Releases 检查新版本，只提示并给下载链接，不静默安装
  - `REELKEEP_UPDATE_REPO` 可覆盖仓库（默认 `OOPQ/reelkeep`）
- 尚未做：真正的自动下载/安装更新（需要先有签名证书与发布仓库）

## 0.9.4 — 2026-11-16

### P5：Windows 安装器 + CI

- NSIS 安装器 `Reelkeep-Setup-<version>.exe`：
  - 按用户安装到 `%LOCALAPPDATA%\Programs\Reelkeep`，不需要管理员权限
  - 开始菜单 / 桌面快捷方式、卸载程序、控制面板「应用和功能」条目
  - 升级时先结束正在运行的桌面端；检测 WebView2 Runtime 并提示
  - 卸载不删除项目目录、外部源包、登录凭据
- 应用图标：从 `web/logo.svg` 生成 `build/appicon.png`、`icon.ico` 与 `desktop/rsrc_windows_amd64.syso`，exe 与快捷方式带图标
- `scripts/installer.ps1`：构建安装器；`scripts/build.ps1` 仍负责 CLI + 桌面版
- GitHub Actions（`.github/workflows/ci.yml`）：
  - Linux：前端构建 + `go test` + `go vet`
  - 五个平台 CLI 产物（windows/linux/darwin × amd64/arm64）
  - Windows：桌面版 + NSIS 安装器
  - 推 `v*` tag 自动创建 Release
- 尚未做：代码签名、自动更新、macOS/Linux 桌面包

## 0.9.3 — 2026-11-16

### 交互与源管理

- 修复：点 toast 的关闭按钮会把底下打开的弹窗一起关掉（Radix 把 toast 点击当成「点击弹窗外部」）
  - `DialogContent` 现在忽略来自 `[data-sonner-toaster]` 的 pointer/focus outside
- 源管理新增「查看完整 JSON」（`GET /api/sources/package?id=`）：
  - `/api/sources` 返回的是列表摘要；后端实际加载的是安装目录里的完整源包
  - 弹窗里可直接核对 list/detail/download/auth 等字段，确认不存在按源硬编码
- 说明：规则源由通用引擎执行；只有 `web` 是原生适配器，其余（pektino/hsex/qise 等）都是纯 JSON

### 桌面登录（读 Cookie）

- 桌面端「应用内登录」打开 Wails 登录窗口，关闭时通过 WebView2 CDP 读取 Cookie（含 HttpOnly）
- 首次登录（本地还没有凭据）关窗自动保存；已有凭据时需点「读取 Cookie」显式覆盖，避免访客 Cookie 覆盖有效登录
- CDP 仅监听本机随机端口；Web / 非桌面环境仍然手动粘贴 Cookie

## 0.9.2 — 2026-11-16

### 桌面与交互修复

- 恢复无边框自绘标题栏：项目切换 + 最小化/最大化/关闭，颜色跟界面一致；移除调试用红色块
- 快照/本地封面调用 ffmpeg 时隐藏控制台窗口（`CREATE_NO_WINDOW`），不再闪终端框
- 快照提示框：
  - 修复 Sonner toast 的 `pointer-events:none`：关闭按钮点不到、点击穿透到底下按钮 → 强制 toast 可点击
  - 同一次快照只用一条 toast（`id` 复用），生成中 → 已生成/失败原地更新，不再叠两条
  - 快照时间贴近片尾时自动前移 0.3s，避免 ffmpeg 抽不到帧
- 验证：点击 toast X 后 toast 数归零；窗口最大化/还原/关闭正常；快照在 1.7s 处生成成功

## 0.9.1 — 2026-11-16

- 项目切换器新增「浏览…」：桌面端调用系统文件夹选择器（Wails Dialog），可打开或新建项目目录
- 浏览器端保持路径输入（浏览器无法访问本机目录选择）
- 桌面端 `/api/desktop/pick-folder`：取消时返回 `ok:false / 已取消`，不弹错误

## 0.9.0 — 2026-11-16

### 项目工作区（IDEA 式）

- 「打开文件夹即项目」：空目录自动创建 `project.json + data/ + media/`；非空且不是项目的目录会被拒绝，避免误把杂物目录当项目
- 最近项目 + 项目切换器：侧边栏项目名、当前项目标记、路径输入、打开/新建、在资源管理器中定位
- 切换项目 = 新窗口/新实例：
  - 桌面壳：启动一个新的桌面进程，新窗口指向新项目
  - 浏览器：启动一个新的本机实例（随机空闲端口），前端跳转到新 URL
  - 每个项目独立端口、数据库、媒体目录，互不影响
- 单实例判断改为「按项目」：同一项目复用已有服务；不同项目并行，不再误连到别的项目
- 桌面窗口标题显示项目名；原生标题栏使用深色主题，与界面风格一致
- 说明：尝试过无边框自绘标题栏（拖动/窗口按钮），但在 2x DPI 的 WebView2 下右侧绘制异常，本版回退到原生深色标题栏

### 验证

- `config.EnsureProject`：新建、重复打开、拒绝非空非项目目录
- `boot`：同一端口启动两个不同项目 → 自动分配不同端口
- 桌面实测：打开第二个项目 → 新进程 + 8792 端口，原项目 8791 不受影响
- Web 实测：`POST /api/projects/open` → 新实例随机端口，返回 URL 指向新项目

## 0.8.0 — 2026-11-16

### P2 收尾：web 通用源 / 链接抓取 / 刷新地址

- 原生 `web` 源：任意视频页面或直链
  - 直链（mp4/m3u8）直接建条目；页面解析 `og:title/og:image/og:video`、`<video>/<source>`、JSON-LD `contentUrl`，兜底正则
  - token 为 `web@<url md5 前 12 位>`，与旧版一致；封面/时长/Referer 一并入库
  - 代理跟随应用设置（`websource.Configure`），并保留环境变量兜底
- 规则源也支持链接抓取：用列表 `id` 字段的正则从 URL 提取原生 id，再走详情解析（qise / pektino 均可用）
- `POST /api/scrape {url}`：链接抓取任务，`source` 省略时默认 `web`；可与榜单抓取共用任务/诊断
- `POST /api/refresh-url {tokens}`：最多 20 条，优先 `URLScraper` 重抓页面，其次 `Refresher`，再 `Resolve`，写回地址/headers
- CLI：`reelkeep source test <pkg> --url <page> --resolve`；`--json` 增加 `pageUrl/kind`
- 测试：web 页面解析/直链、规则源 URL 抓取、API 链接抓取任务、刷新地址
- 实测：qise 详情页链接抓取（CLI + 应用内）成功；web 直链抓取 + 刷新成功

## 0.7.0 — 2026-11-16

### 桌面壳（Wails v3）

- 新增 `desktop/`：Wails v3.1 + WebView2，窗口加载本机 loopback 服务（`http://127.0.0.1:<port>/`）
- 不生成 Wails 绑定，前端仍然只走 HTTP；业务/API/前端与 CLI 完全同一套
- `CGO_ENABLED=0` 即可构建（Windows），产物 `reelkeep-desktop.exe`（约 19MB，含内嵌前端）
- 单实例：已有服务在跑时，窗口直接指向它，不重复启动、不在退出时关掉别人的服务
- `internal/boot`：把「项目 → 数据库 → 源 → API → 下载器 → HTTP」抽成 CLI/桌面共用启动器
- `scripts/build.ps1` 同时产出 `reelkeep.exe` 与 `reelkeep-desktop.exe`；`-All` 额外产出桌面版

### 验证

- `internal/boot` 测试：启动 → `/api/state` → 单实例识别 → 关闭后可重新启动
- 桌面进程实测：窗口真实渲染前端（WebView2 进程拉起）、API 正常
- 全量 `go test ./...` / `go vet` 通过

### 未完成

- NSIS 安装器（本机未安装 NSIS）、代码签名、自动更新
- macOS / Linux 桌面包（需要各自平台工具链与 WebKitGTK）
- CI 矩阵

## 0.6.0 — 2026-11-16

### P3 收尾

- **项目 / 本地导入**：`POST /api/project/open` 打开项目目录；`POST /api/project/import` 扫描 `media/` 补条目；`POST /api/import/local` 把外部文件夹的 mp4 移动到 `media/local` 并入库（同名同大小去重）
- **封面修复**：`POST /api/covers/repair` 先给本地视频抽帧（最多 3 个），再按源解析封面并下载；404/空图写 `.missing`，避免反复重试
- **缩略图**：用纯 Go `golang.org/x/image` 生成 120px 缩略图（不再依赖 Windows Shell）
- **时间轴快照**：`POST /api/snapshot`（异步 ffmpeg，最多 2 个并发）、`GET /api/snapshot/jobs`、`POST /api/snapshot/delete`、`POST /api/snapshot/cover`
- **快照当封面**：`data/cover-map.json`，`/api/cover` 会优先返回指定快照
- **播放 / 定位**：`POST /api/play`（系统播放器、仅计数、定位）、`POST /api/reveal`（资源管理器 `/select`）；播放次数与 `last_play` 写回台账
- 封面下载有域名解析与内网拦截（IPv4 优先）

### 测试

- 项目导入幂等（第二次全部跳过）
- 本地文件夹导入：移动、入库、源文件消失
- 封面修复 + 缩略图生成（注入图片下载）
- 快照：创建 → 任务完成 → 设为封面 → `/api/cover` 返回快照 → 删除清 cover-map
- 播放计数（countOnly）写回 `play_count/last_play`

## 0.5.0 — 2026-11-16

### 下载器（P4 基础版）

- 队列落库 `download_tasks`：重启后 `downloading` 自动回到 `queued`，不会出现幽灵任务
- HTTP 断点续传：`Range` 续传、206 追加、`416` 后从头重来、`.part` 完成后原子改名
- HLS 走 ffmpeg；失败且声明了 `410` 刷新时，先重解详情再重试一次
- 暂停/继续（全局 + 单条）、取消（删除 `.part`）、清理完成记录、解除占用
- 并发：全局 `concurrent` + 每源上限 2；下载请求带浏览器 UA
- 网络：**IPv4 优先**拨号（本机 IPv6 常无路由）；302 跨域重定向保留 Referer（CDN 热链校验）
- 完成后回填台账：`file_name/file_path/file_size/file_date`、`status=done`，队列页与媒体库即时可见
- 旧版 `.queue.json` 首次启动自动迁移（改名为 `.queue.json.migrated`）
- `POST /api/download` 支持失败重试；`/api/state.download` 返回队列快照
- 说明：`/api/download/repair` 目前是空操作（旧版用 ffprobe 判断 `.part` 是否完整，后续补）

### 测试

- HTTP 续传（预置半个文件，校验 Range 与最终 SHA256）
- 410 刷新（假源 + 假 CDN，验证刷新后重试成功）
- 取消（阻塞服务，验证状态与 `.part` 清理）
- 旧 `.queue.json` 迁移

## 0.4.0 — 2026-11-16

### 登录源（手动 Cookie）

- 源包新增 `auth` 段（`type: cookie`、`loginUrl`、`domains`、可选 `check`）
- 「源管理」每个需要登录的源多出「登录」面板：打开登录页、粘贴 Cookie、保存并测试、清除
- 凭据保存在 `%APPDATA%\Reelkeep\secrets\<source>.json`，Windows 用 **DPAPI** 加密（绑定当前账户）；导出源包不会带出 Cookie
- 抓取器按 `auth.domains` 自动注入 Cookie；下载地址解析标记 `UseAuth`，P4 下载器会带上同一份凭据
- 旧版项目 `config.json` 里的 `qiseCookie` 首次启动自动迁移到加密凭据（只迁一次）
- 新增 `sources/qise.json`：列表 + 详情 + 签名 mp4 + 410 刷新详情；无登录也能抓免费视频，登录后用于高清/会员内容

### 抓取器健壮性

- 读到 `</html>` 就结束：qise 这类「发完正文不关连接」的站点不再卡死
- 每个请求独立超时（`defaults.timeoutSec`），响应头 20s；慢响应重试一次
- 启用 Cookie Jar（保留 JSESSIONID）；响应过短（如 204）自动重试一次
- 失败原因带上下文（列表页/详情页 URL）

### 修复

- 导入源与内置清单同 id 时，`Manifest()` 之前返回内置清单，导致导入源的榜单被判为未知；改为导入优先
- 抓取诊断目录补回 `data\diagnostics\scrape\<run>\` 层级（之前少了 `scrape`）
- 中文源名/榜单名在诊断 run 目录里安全化

### 测试

- secrets：加密落盘、明文不出现、非法 id/空 Cookie/超长 Cookie、换行清理
- rule：`auth` 校验、`raw` 正则 + HTML 反转义、`{pageUrl}` 详情模板、随附三个源包始终可加载
- manager：登录凭据保存/清除/状态展示

## 0.3.0 — 2026-11-16

### 抓取任务

- `POST /api/scrape` 真正可用：单任务、后台执行、进度、`POST /api/job/cancel` 取消
- 抓取结果按 token 合并：新条目入库；旧条目只覆盖抓取字段，状态/收藏/评分/备注/文件字段一律保留
- 默认跳过已彻底删除与回收站条目（可传 `skipDeleted: false`）
- 每轮落诊断：`data\diagnostics\scrape\<run>\` 下 `result.csv` / `meta.json` / `progress.json` / `scrape.log`
- `last_seen`、`rank`、`page` 随抓取更新；`rowsRev` 前进，前端会自动刷新

### 源管理

- 新页面「源管理」：导入（文件/粘贴）、校验错误逐条展示、启用/禁用、测试预览、导出、删除
- `GET /api/sources`、`POST /api/sources/import|enable|remove|test`、`GET /api/sources/export`
- 导入时校验、同 id 需显式覆盖、与原生实现冲突时拒绝、安装状态与最近运行结果持久化
- 禁用的源不出现在「获取数据」下拉里；同 id 的导入源覆盖内置清单，不会出现两条
- CLI：`source install|list|remove|export`

### 源包能力

- `list.jsonld`：从 HTML 的 schema.org `ItemList` 取列表（pektino 用这个，比 CSS 稳）
- 列表/详情/下载地址统一解析为绝对 URL（模板可以写 `/list/{page}`）
- 同一轮抓取按 token 去重（列表页导航/推荐位重复链接不会重复入库）
- `defaults.proxy`：`system` 跟随 `HTTP(S)_PROXY`；显式代理优先；本地代理地址不再被 SSRF 规则误拦
- 随仓库提供两个已验证的外部源包：`sources\pektino.json`（周/月/总榜，http）、`sources\hsex.json`（最新，hls）

## 0.2.0 — 2026-11-16

### 外部源包（声明式）

- 源不再只能是内置 Go 适配器：`%APPDATA%\Reelkeep\sources\*.json` 里的源包会被加载并出现在 `/api/state.sources`（`origin: imported`）
- 格式：JSON Schema 2020-12，局部复用 CSS Selectors、RFC 9535 JSONPath、schema.org `VideoObject`、RFC 3986 占位符
- 支持 HTML 列表 / JSON 接口列表、详情页 CSS + JSON-LD、封面、HTTP/HLS 下载地址解析
- 内置安全边界：域名白名单、拒绝 `file:`/内网地址、响应大小与超时上限、重定向校验
- `410` 可声明 `refreshDetail`：下载器遇到签名过期先重解详情再重试一次
- 未知字段、坏选择器、坏 JSONPath、坏占位符在加载时一次性报全

### CLI

- `reelkeep source validate <file>`：校验源包
- `reelkeep source test <file>`：在线抓取（`--rank/--pages/--limit/--resolve/--json`）
- `reelkeep source test <file> --fixture-list/--fixture-detail`：离线回放，不需要网络

### Skill

- 新增 `skills/reelkeep-source`：指导 LLM 从样本页生成源包、校验、离线/在线测试、安装
- 已安装到本机 skills 目录，可直接在会话里调用

## 0.1.0 — 2026-11-16

首个 Go 版本，目标是「同一份数据、同一套前端、新的内核」。

### 可用

- 单二进制：Go 后端 + `go:embed` 的 React 前端，不再需要 PowerShell / Node.js
- 读取旧项目：SQLite 结构、`ledger.csv`、`deleted.json`、`config.json` 完全兼容
- 台账浏览：`/api/state`（含 `rowsRev` 增量下发）、`/api/project`、`/api/export`
- 扫盘回填：文件索引、`done`/`new` 状态迁移、孤立文件统计
- 整理：收藏、评分、已看、移入回收站、恢复（回到原状态）
- 合集：列表、新建、改名、改色、删除、加入/移出、按条目查所属合集
- 封面与缩略图接口、时间轴快照列表、诊断文件下载
- 浏览器内播放：`/media/<token>.mp4?k=`，Range / HEAD，视频流不再单起进程
- 设置：代理 / 并发 / FFmpeg 路径校验并持久化
- 兼容 PowerShell 写出的带 BOM JSON（`sources.json`、`config.json`、`deleted.json`）

### 尚未迁移（调用会明确报错）

- 抓取（`/api/scrape`、`/api/import`、`/api/refresh-url`）→ P2
- 下载（`/api/download*`）→ P4
- 时间轴快照生成、封面修复、本地导入、系统播放器/资源管理器调用 → P3
- 项目切换器（`POST /api/project/open`）

### 已知差异

- 源清单里的 `enabled` 现在真正生效；旧版清单全部启用
- 媒体目录在 Go 里用 `filepath.WalkDir`，遇到不可读文件跳过而不是整次失败
- `stats.lastScan` 目前是请求时刻（后续改为真实扫描时间）

### 原生 Extractor（.rkx）
- 新增 native extractor 子进程 JSON-RPC 协议（stdin/stdout；handshake/list/detail/resolve/url/playlist/health）
- 新增 `.rkx` 包导入（source.json + extractor 二进制），支持版本目录与热替换
- 新增 `POST /api/sources/import-rkx`、`POST /api/sources/restore`；覆盖导入备份 `.bak`
- 原生源的 ranks 自动生成项目榜单（engine=native，默认停用），可抓取快照并导入 items
- 源管理与 `/manage` 总览展示原生源、进程状态和自有源榜单
- 新增 `docs/native-extractors.md`、Host/Bundle 测试

### 模块重构 / 原生源维护
- 抽出 `internal/sourcepkg`：版本目录、`.rkx` 安全解压、manifest 存储
- 榜单同步集中到 `rank.SyncSourceCharts`，boot 与 API 不再各写一份
- 新增 `source.ItemRef.RankEntry` / `rank.EntryRow` 统一字段映射，封面不再漏传
- 原生源新增版本列表与 `POST /api/sources/rollback`，版本目录保留 `source.json`
- 源管理页改为“我的源 / 导入编辑 / 在线索引 / 引擎状态”分栏，并加入版本回滚

### 待入库收件箱
- 新增统一 `inbox_items`，迁移旧 `link_candidates`
- 榜单导入、列表抓取、链接抓取全部先进入待入库，不再直接 applyScrape
- 新增 `/api/inbox`、`/api/inbox/apply`、`/api/inbox/summary`；旧 `/api/linkgrabber` 保留兼容
- 榜单 `/stage` 替代直接 `/import`，旧路径保留但只做 staging
- 收件箱改名「待入库」，支持封面、来源/榜单标记、逐条/批量入库

### 媒体库与获取解耦
- 媒体库移除「获取数据」「链接抓取」入口、弹窗和状态，只保留浏览/整理/播放
- 抓取组件迁移到 `features/acquire`，榜单页统一提供按来源抓取、链接抓取、本地视频
- 待入库继续复用链接抓取；媒体库空状态提供去榜单获取入口
- 榜单页增加「获取数据」菜单和「添加榜单」主操作

### 信息架构整理
- 侧栏收口：移除「源与榜单」「平台」「源管理」并列入口，保留「榜单」「待入库」「设置」
- 新增「设置 → 内容源」：解析器源 / 平台，旧 `/sources`、`/platforms`、`/manage` 自动重定向
- 更新文档与导航，媒体库不再承载获取入口

### 榜单获取体验
- 「添加榜单」改为弹窗，平台目录、榜单目录和自定义 URL 在同一弹窗内完成
- 「按来源抓取」移到榜单列表目录，和榜单上下文放在一起
- 榜单列表支持筛选、每榜待入库数量和 URL 深链（?chart=）
- 榜单条目支持详情弹窗、加入待入库、打开原页面
- 新增当前榜单待入库预览弹窗：批量入库、单条入库/解析、忽略、删除
- 新增 `/api/inbox/chart-counts` 和 `/api/inbox?chartId=` 支持榜单维度待入库统计

### 榜单 / 待入库联动
- 榜单页重构为「搜索 + 来源 + 收藏 + 高级筛选」布局，左右栏分组展示榜单与快照
- 新增榜单收藏：每条榜单可星标，顶部「收藏」可只看收藏；收藏状态持久化到 `rank_charts.favorite`
- 榜单列表按来源分组并修复滚动/点击切换闪烁，筛选条件写入 URL
- 榜单条目支持点击封面打开预览，预览内支持上一项/下一项、方向键切换
- 榜单/待入库预览弹窗封面放大，保持 16:9；移除在线搜索 YouTube 频道入口
- 榜单抓取支持选择数量（默认 50 条，支持自定义 1–200），快照表格支持每页 20/50/100 和分页
- 榜单条目入库状态合并媒体库 `items`：已在媒体库的条目显示「已入库」
- 收藏榜单优先置顶；待入库榜单筛选改为主题下拉，修复暗色模式原生选项黑底
- 榜单快照和待入库表格支持拖拽调整列宽，封面随列宽自动缩放，列宽保存到项目偏好
- 新增工具智能安装/更新：检测 yt-dlp、ffmpeg、ffprobe，一键安装并显示进度
- 边下边播暂时关闭：相关流接口和读取实现保留，默认不展示入口；HLS 恢复 faststart 输出
- 播放器倍速扩展到 0.5×–3×，保持音调，播放速度会被记住
- 新增维护中心：查重、体检、审计、资产清理和工具统一入口
- 压缩任务持久化：media_jobs 记录状态、备份、恢复和清理，启动时修复未完成交换
- 压缩后同步刷新台账、时长/分辨率、预览，并使查重报告失效
- 动态预览改为 8 秒多段式内容预览：按影片 12/34/56/78% 取样，静音 MP4，GIF 回退
- 封面改为 `cover_assets` 资产状态机：按 uid 统一管理 pending/ready/failed/version，待入库和媒体库共用同一封面引用
- 修复待入库有封面、进入媒体库后显示黑色：封面缓存完成后刷新版本；下载封面带 Referer，WebP 统一转 JPEG，失败会重试
- 榜单条目增加「回收站」「已删除」状态，并支持按入库状态过滤
- 新增维护审计：检查待入库、下载、标签、合集、榜单和封面之间的跨表关联
- 待入库批量入库改为数据库事务，条目写入和状态更新原子提交
- 榜单快照增加保留策略：最近 100 次 + 每日/每周锚点，自动清理旧条目
- 任务中心从右下角浮层移到顶栏任务按钮，默认收起，点击展开，不再遮挡页面操作
- 拆分内置解析器为按站点文件，并增加 Go 定义 helper，行为与 JSON 样本逐字段一致
- 内置站点解析器改为编译进 Go 代码，不再向 `%APPDATA%\Reelkeep\sources` 写入 JSON；外部源保留为高级导入
- 新增全局任务中心：统一显示抓取、下载、查重进度，可收起/展开，支持暂停、继续和中断
- 媒体库表格封面改为随封面列宽自动缩放，行高同步增加；列宽继续沿用 `pektino.ui` 持久化
- 榜单侧栏显示已配置源（内置/外部/平台来源）并可按源过滤
- 榜单条目新增入库状态（已入库/待入库/未入库/失败），数据来自 `/api/charts/{id}/inbox-status`
- 待入库改为表格，支持按榜单、状态、关键词筛选，并同步 `?chart=`
- 待入库新增详情弹窗，支持上一项/下一项、键盘方向键、入库、解析、忽略、删除
- 待入库操作统一失效榜单状态、榜单计数、待入库列表和角标
