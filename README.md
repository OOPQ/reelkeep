# Reelkeep

本地的视频台账与下载管理器：抓取榜单 → 生成直链 → 内置下载器 → 扫盘回填 → 表格 / 画廊浏览 → 打分 / 收藏 / 合集 / 抽卡。

**Reelkeep 是 Pektino 的 Go 重写版。** 同一套 React 前端、同一份 SQLite 数据、同一套 `/api/*` 契约；后端从 PowerShell 5.1 换成单二进制 Go，为多端（Windows / macOS / Linux，后续 Android）留出同源代码。

当前状态：**P0–P6 已完成**。可以打开任意文件夹作为项目、切换最近项目、桌面新窗口/浏览器新实例、导入媒体、浏览台账、封面/缩略图、时间轴快照、播放、榜单/链接抓取、刷新地址、下载（多连接分片 / HTTP 续传 / HLS）、扫盘自动绑定、查重（可选 Czkawka CLI）；Windows 安装器、macOS dmg、Linux deb 与五平台 CI 可用，Windows 自动更新已接入，代码签名仍为 TODO。

![源管理：导入、测试、启用/禁用外部源](docs/sources-page.png)

---

## 安装（Windows / macOS / Linux）

**Windows**：从 Release 下载 `Reelkeep-Setup-<版本>.exe` 双击安装：

- 按用户安装到 `%LOCALAPPDATA%\Programs\Reelkeep`，**不需要管理员权限**
- 创建开始菜单与桌面快捷方式，可在「应用和功能」里卸载
- 卸载不会删除你的项目目录、外部源包和登录凭据
- 需要 Microsoft Edge WebView2 Runtime（Win10/11 一般已自带；安装器会检测并提示）
- 未做代码签名，Windows 可能提示「未知发布者 / Windows 已保护你的电脑」；点「更多信息 → 仍要运行」即可

也可以直接用绿色版 `reelkeep-desktop.exe`，不需要安装。

**macOS**：下载 `.dmg`，拖入「应用程序」。当前是 ad-hoc 签名、未公证，首次打开请右键 → 打开。

**Linux**：下载 `.deb` 安装（amd64 / arm64）：

```bash
sudo dpkg -i reelkeep_<版本>_amd64.deb
# 需要 libgtk-3-0、libwebkit2gtk-4.1-0（Ubuntu 24.04 通常已具备）
```


## 快速开始

需要 Go 1.27+（构建）。运行不需要 Node.js、不需要 PowerShell、不需要数据库服务。

```powershell
# 构建（Windows）
.\scripts\build.ps1

# 运行：默认打开最近项目；首次使用会创建 <文档>\Reelkeep
.\reelkeep.exe

# 指定旧项目（数据完全兼容）
.\reelkeep.exe -project D:\project\pektino-project -no-browser
```

打开 `http://127.0.0.1:8791/`。端口被占用会自动向后找；Windows 上若整段端口被 Hyper-V/WSL/Docker 保留，会回退到系统临时端口，以窗口标题/`data/instance.port` 为准。

命令行参数：

| 参数 | 说明 |
|---|---|
| `-port` | 监听端口，默认 8791 |
| `-project` | 项目目录（数据单元）；留空用最近项目/默认目录 |
| `-no-browser` | 不自动打开浏览器 |
| `-version` | 打印版本号 |

## 项目与数据

和旧版一样，**程序与数据分离**：

```text
<程序目录>
  reelkeep.exe          单二进制（内嵌 web/dist）

<项目目录>
  project.json
  data\                 data.db · config.json · ledger.csv · deleted.json · logs\ · snapshots\
  media\                <source>\<token>.mp4
  cache\covers\         封面缓存（可删）
  cache\thumbs\         缩略图缓存（可删）
```

- `data.db` 是事实来源（SQLite WAL），`ledger.csv` 是导出快照；前 34 列与原版逐字段一致，`file_added_at`、`engine`、`origin`、`uid` 依次追加在末尾
- 「维护 → 概览」提供存储治理闭环：可释放空间、查重/体检/压缩/备份占用和入口
- 「诊断」页汇总版本、schema、请求指标、慢请求、结构化日志和前端错误，可导出诊断 JSON
- 「体检」页提供只读的数据维护审计，检查待入库、下载、标签、合集、榜单和封面之间的跨表关联
- 榜单快照自动保留每个榜单最近 100 次，并保留每日/每周锚点；旧快照在启动和抓取后自动清理
- yt-dlp / FFmpeg 保持按需安装；缺少或有更新时可在设置页或页面顶部一键处理，并显示下载进度
- 封面统一走 `cover_assets` 资产状态：待入库和媒体库使用同一份引用，支持 pending/ready/failed、版本化缓存和失败重试
- 媒体库悬停播放 8 秒多段式静音预览（取影片多个阶段），按需生成，可在设置关闭
- 播放器支持 0.5×–3× 倍速且保持音调；边下边播暂时关闭，下载完成后播放
- 升级程序不动数据；换项目 = 换一个目录
- 路径支持中文和空格；不要把项目放在 OneDrive / 坚果云 / 网络盘（SQLite WAL 可能损坏，启动时会警告）
- 运行期控制面、视频流、封面分别监听独立 loopback 端口；媒体/封面慢请求不会占满列表和窗口控制的连接
- 封面任务持久化在 `cover_tasks`：远端失败会回退到视频第一帧，按 host 熔断并指数退避重试
- Windows 自定义标题栏启用 WebView2 原生非客户区，关闭/最小化/最大化由系统窗口命中测试处理
- 首次运行会读取旧版 `%APPDATA%\pektino\projects.json`，自动打开你原来的项目

## 内置解析器与外部源

内置站点解析器（Pektino、Hsex、Qise、Qise 单视频、Hanime1）现在是 `internal/builtinsources` 里的 Go 代码，随程序编译，不写入用户目录。外部源包仍可作为高级扩展导入：

- 界面：**设置 → 内容源 → 导入** → 选择文件或粘贴 JSON → 「校验并导入」→ 启用 → 在「榜单 → 获取数据 → 按来源抓取」里选它
- 外部源能力：HTML 列表 / JSON 接口 / schema.org `ItemList`、详情 CSS + JSON-LD、封面、HTTP/HLS 下载地址
- 安装位置：`%APPDATA%\Reelkeep\sources\<id>.json`
- 设置 → 内容源里点 **JSON 图标**可以查看完整源包：`/api/sources` 只是列表摘要，后端加载的是这份完整 JSON
- 内置源 ID 不能被外部源覆盖；旧版本遗留在用户目录里的内置 JSON 会被忽略，但不会自动删除

### 原生 Extractor（.rkx）

原生 Extractor 是实验能力，内置源不依赖它，源管理页默认不提供 `.rkx` 入口；需要时可通过 API/CLI 显式导入：

- 源包：`source.json` + `extractor/<平台>/<二进制>`，打包为 `.rkx`；
- 子进程通过 stdin/stdout JSON-RPC 通信，协议见 [docs/native-extractors.md](docs/native-extractors.md)；
- 覆盖导入新版本即可热更新，主程序不重启；旧进程关闭，失败可用 `POST /api/sources/restore` 恢复上一版；
- 原生 Extractor 是本机代码，导入前请确认来源；不做静默自动更新。

```powershell
# 校验（一次列出所有问题）
.\reelkeep.exe source validate .\my-source.json

# 离线回放：用本地 HTML 代替网络，不需要联网
.\reelkeep.exe source test .\my-source.json --fixture-list list.html --fixture-detail detail.html --resolve

# 在线测试：先抓 2 条验证
.\reelkeep.exe source test .\my-source.json --rank weekly --limit 2 --resolve

# 安装 / 查看 / 删除 / 导出
.\reelkeep.exe source install .\my-source.json --overwrite
.\reelkeep.exe source list
.\reelkeep.exe source remove example
.\reelkeep.exe source export example

# Token v2 迁移（先 dry-run，确认后 --apply；apply 前自动备份）
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo --apply
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo --rollback
```

条目身份统一为 `provider@nativeID`（如 `youtube@dQw4w9WgXcQ`），旧 token 通过 `token_aliases` 继续可用；详见 [docs/token-v2.md](docs/token-v2.md)。

源管理正在向 v2 过渡：`GET /api/list-sources` 返回列表源摘要；旧源通过 `LegacyList` 继续作为列表源使用，后续详情/下载由 yt-dlp Provider 接管。新源只需产出 `provider/nativeID/pageURL`，不需要再实现详情和下载。`POST /api/scrape` 传 `listSource` 即可走「列表源 → Provider 详情 → 入库」；源管理页会显示旧版/已退役/建议替代，并可点击列表源直接抓 3 条测试。`sources.json` 的清单项支持 `listUrl` + `listLimit`，启动时会自动注册成 yt-dlp 列表源，不需要写 Go 代码。

## 待入库

榜单导入、列表抓取和链接解析不再直接写台账，而是先进入「待入库」：

- 页面：`/inbox`；
- 可以逐条或批量入库、忽略、删除；
- 链接项没有完整行数据时先「解析」，解析结果仍回到待入库；
- 入库后的条目才进入台账、下载队列和合集；
- 旧 `/api/linkgrabber` 和 `/api/charts/{id}/import` 保留兼容，但语义已改为待入库。

## 榜单

榜单是独立快照，不再直接覆盖 `items.rank`：

- `rank_charts` / `rank_snapshots` / `rank_entries`
- `GET /api/charts`
- `POST /api/charts/{id}/fetch`
- `GET /api/charts/{id}/latest`
- `GET /api/charts/{id}/snapshots`
- `GET /api/charts/{id}/diff`
- `POST /api/charts/{id}/import`
- `POST /api/charts/{id}/inbox`

榜单页支持启用/停用、收藏与仅看收藏、产品级全量平台目录（yt-dlp 约 1300+ 站点，精选平台置顶；即使当前项目没有配置 TikTok 也能搜索并一键引入），并区分“榜单平台”和“仅单链接平台”；新增“平台”页管理已引入平台。、可搜索的榜单目录（Bilibili 分区 + 已配置 yt-dlp 列表）、手动自定义 URL、分页、封面预览、上一项/下一项和单条入收件箱。Bilibili 使用公开排行榜 JSON API；`sources.json` 里有 `listUrl` 的源会生成 `ytdlp-<key>` 榜单（`kind=latest`）。详见 [docs/ranking-v3.md](docs/ranking-v3.md)。

内置源随程序发布，无需导入：

| 源 | 站点 | 下载 |
|---|---|---|
| Pektino | 日/周/月/总榜 | http（twimg 不带 Referer） |
| Hsex | 最新/最热/周/月榜 | HLS（需 ffmpeg；默认跟随系统代理） |
| Qise / Qise 单视频 | 视频区 / 单视频 | http 签名 mp4（登录后高清/会员） |
| Hanime1 | 最新/排行/分类 | http |

外部源仍可用 `reelkeep source test/install` 或设置 → 内容源导入。

### 需要登录的源

qise 这类站点，高清/会员内容需要登录态。Reelkeep **不代填账号密码**，只复用你自己的登录会话：

**桌面端（推荐）**

1. 「设置 → 内容源」→ 对应源 → 「登录」→「应用内登录」
2. 在弹出的登录窗口里正常登录
3. 关闭登录窗口：首次登录会自动读取并保存 Cookie（含 HttpOnly）
4. 已保存过凭据时，重新登录后点「读取 Cookie」显式覆盖

**浏览器 / CLI**

1. 点「打开登录页」，在浏览器里正常登录
2. 开发者工具 → Network → 任意请求 → 复制 `Cookie` 请求头
3. 粘贴 → 「保存并测试」

- 凭据保存在 `%APPDATA%\Reelkeep\secrets\<source>.json`，Windows 用 **DPAPI 加密**（绑定当前 Windows 账户）
- 凭据不会写进源包，导出/分享源包时不会带出去
- 旧版的 `qiseCookie` 配置项已移除；如果之前填过，请在「设置 → 内容源 → 登录凭据」重新保存一次
- 只复用你账号本来就有权限的内容，不绕过会员墙 / DRM

### 反爬与浏览器

- 源包可选 `defaults.tlsProfile`（`chrome` / `firefox` / `safari`）：按浏览器指纹发 TLS 请求；
- 源包可选 `defaults.render: browser`：用本机 Chrome/Edge 无头渲染后再解析（持久会话，Cookie 会写回该源凭据）；
- 源包可选 `resolve` 段：把链接交给第三方解析接口（支持 POST），从返回 JSON 里取直链；X/Twitter 源就是这么接 pektino 的；
- 遇到挑战页（`Just a moment`、`cf-challenge`、人机验证等）会自动切浏览器兜底，仍失败则在抓取任务里明确报“被反爬挑战页拦截”；
- 同域请求遇 429/503 会自动放慢（间隔翻倍，上限 2s），成功后再逐步恢复；
- 环境变量：
  - `REELKEEP_BROWSER`：指定浏览器可执行文件；
  - `REELKEEP_BROWSER_DIR`：浏览器 profile 根目录（默认 `%LOCALAPPDATA%\Reelkeep\browser`）；
  - `REELKEEP_BROWSER_CDP`：连接外部 CDP 浏览器（Chromium 系反检测浏览器），不自己启动；Firefox 系的 Camoufox 不支持 CDP，需要单独的 sidecar 服务。
- 设置 → 内容源页会显示每个源的请求统计：`2xx / 拦截 / 挑战 / 失败`（进程内累计）。

### 格式与安全

- 机器可读格式：[docs/schema/source.schema.json](docs/schema/source.schema.json)
- 人类可读参考：[skills/reelkeep-source/references/schema.md](skills/reelkeep-source/references/schema.md)
- 安全边界：域名白名单、拒绝 `file:` 与内网地址、响应大小/超时上限、重定向校验；本地代理地址单独放行
- 让 LLM 生成源包时，加载 `reelkeep-source` skill（已随仓库提供）

## 下载

「下载队列」页可以直接消耗台账里的 `url`：

- HTTP 大文件自动多连接分片（默认 8 上限、按站点从 4 条开始自适应；可在设置改成 1–16）；Range / `.part` / `.part.json` 断点续传、原子改名，进程重启后未完成任务回到队列；服务器不支持分片时自动回退单连接
- HLS 交给 ffmpeg；留空会自动查找 PATH、程序目录、常见安装目录和旧版项目配置（也可在设置里手填）；签名过期且源声明了 `410` 时先刷新详情再重试一次
- 暂停/继续（全局或单条）、取消（清 `.part`）、清理完成、失败重试
- 全局并发 + 每来源并发（默认 4，可调 1–8）；同一 CDN host 有总连接上限，429 后自动降连接并冷却
- 分片连接数按站点自适应：从 4 条开始试探，实测更快才升到 6/8，变慢则回退（上限在设置里调）
- 下载强制 HTTP/1.1，每个分片走独立 TCP 连接；同一 host 有多个任务时按任务数平分连接，避免出现「显示 4 个在下载、实际只有 2 个在跑」
- 下载请求带浏览器 UA，IPv4 优先，302 跨域仍保留 Referer
- 完成后自动回填台账（状态 `done`、文件路径/大小），媒体库与预览立即可用
- 旧版 `.queue.json` 首次启动自动迁移

> 下载内容来自第三方站点，是否可下载/保存请自行确认合规性；本程序只复用你账号已有权限，不绕过会员墙或 DRM。

## yt-dlp 链接解析（可选）

「链接抓取」除了内置源和网页解析，还可以调用本机 [yt-dlp](https://github.com/yt-dlp/yt-dlp) 解析站点：

- 设置 →「yt-dlp 路径」留空会自动查找 PATH、程序目录和 Reelkeep 工具目录；也可以点「自动下载 yt-dlp」从 GitHub Releases 安装并校验 SHA256
- 解析参数、JSON 输出和下载进度交给 [go-ytdlp](https://github.com/lrstanley/go-ytdlp)（MIT），不再手写 `--dump-json` / 进度行解析；格式选择使用 yt-dlp 自己的 `bv*+ba/b`，以它返回的 `requested_formats` 为准
- 链接抓取全自动路由：已安装源优先，失败自动重试 yt-dlp / 网页解析；界面不再让用户选择解析引擎
- 热门站（YouTube / Vimeo / Dailymotion / Twitch / X / Reddit / TikTok / Instagram / Bilibili / Niconico 等）整条交给 yt-dlp 解析并下载；失败直接报错，不回退网页解析，避免通用解析挑到页面上的广告/预告。设置里可以关掉这个直通
- Windows 安装包会内置 yt-dlp（`scripts/fetch-ytdlp.ps1` 下载并校验 SHA256），开箱可用；也可以在设置里换路径或更新
- 网页解析只看静态 HTML，很多站点的播放地址是 JS 现算的：拿不到 `m3u8/mp4` 时会自动用本机 Chrome/Edge 渲染页面并截获网络请求，取出真正的播放地址；`REELKEEP_NO_BROWSER=1` 可关闭这一步（不装浏览器也能用，只是这类站点会失败）
- `og:video` 指向播放器/嵌入页（如 `player.xxx.com/embed/...`）时不会被当成视频直链，改为用浏览器抓真实地址
- 主页面只有播放器 iframe 时会自动跟进解析（最多 3 层），并带上父页 Referer；很多站点的 embed 接口只认这个
- 登录内容（YouTube 年龄限制/会员、Bilibili 高清等）可在设置里指定 Netscape 格式的 `cookies.txt`；**Reelkeep 只保存路径，不读取文件内容**，由 yt-dlp 自己解析，也不使用「从浏览器读取 Cookie」
- YouTube 需要 JavaScript runtime：设置里留空会自动查找 Deno / Bun / Node，也可以直接填 `deno.exe` / `bun.exe` 的完整路径，或填 `off` 关闭
- 链接预览失败时可以直接点「更新 yt-dlp」或「用浏览器重试」，不用去设置里来回切换
- yt-dlp 的英文报错会翻译成中文提示：需要登录、缺少 JS runtime、站点风控（412/403/429）、地区限制、不支持的站点、以及已废弃的 PhantomJS/OpenLoad 分支
- Provider 行统一交给 yt-dlp 下载（台账里不保存签名直链）；Legacy 行继续走现有 HTTP/HLS 下载器
- 代理沿用设置里的代理；留空跟随 Windows 系统代理（环境变量），自动安装暂不支持 socks5 代理
- yt-dlp 是 Unlicense，本体不内嵌，按需下载；站点解析器更新频繁，失败时可在设置里重新安装/更新
- 仍然只复用你有权限的内容，不绕过 DRM/付费墙

![链接解析：yt-dlp 合并](docs/screenshots/ytdlp-link-preview.png)

## 查重（可选 Czkawka CLI）

「查重」页用 [Czkawka](https://github.com/qarmin/czkawka) CLI 查找重复/相似媒体，Reelkeep 只负责路径映射、分组和删除选择：

- **完全重复**：Czkawka `dup`（BLAKE3，按大小分桶）
- **相似封面**：Czkawka `image`（感知哈希）
- **相似视频**：Czkawka `video`（视觉指纹；需要完整 FFmpeg，即 `ffmpeg` + `ffprobe`；设置里的「自动下载 FFmpeg」会同时安装两者）
- 固定使用标准灵敏度（封面差异 5、视频容差 10、时长容忍 20%、窗口 60%、片段阈值 0.5）；片段包含检测始终开启，音频内容比对不启用
- 保留策略可选：最高清 / 最大 / 最小 / 最新入库 / 最早入库 / 评分最高 / 路径最短
- 参考/保护目录：每行一个绝对路径；参考目录中的文件不会被勾选，查重删除和通用删除入口都会再次拦截
- 「只看与参考目录重复的组」可把清理范围限制在工作目录与主库/归档之间
- 扫描结果只作建议，删除统一走回收站；支持「不是重复」忽略，忽略记录存 SQLite，可在查重页「已忽略」里恢复
- 查重线程数按 CPU 自动选择（最多 8）；首次视频指纹扫描需要遍历整个媒体库，后续使用 Czkawka 缓存
- 首次视频扫描建议一次跑完：Czkawka 只在扫描完成时写缓存，中途取消会丢失本次指纹进度
- 首次扫描会计算文件指纹，302 GB 级媒体库可能较慢；Czkawka 自带缓存，后续扫描会快很多

安装 Czkawka CLI：从 [Releases](https://github.com/qarmin/czkawka/releases) 下载 `czkawka_cli`，放到 PATH，或到「设置 → Czkawka CLI 路径」填写完整路径。项目不内置该二进制；Czkawka 为 MIT 协议。

结果保存在 `data/dedupe.json`，忽略记录在 `data.db` 的 `dedupe_ignores` 表。

## 数据备份

- 启动时每天最多自动创建一次 SQLite 一致性快照，保存在 `data/backups/`
- 最多保留 10 份；设置页可「立即备份」
- 备份包含台账、合集、标签、查重忽略记录，不含媒体文件
- 设置页可选择备份「恢复」：应用退出并在下次启动、打开数据库前替换；替换前自动保留一份 `pre-restore` 备份
- 桌面端主题、表格列宽、保存视图同步到项目配置 `uiPrefs`，WebView 重建后仍保留

## 媒体体检

「体检」页检查台账与实际文件是否一致：

- 文件不存在 / 不可读 / 0 字节
- 扩展名不是常见视频格式
- 台账文件大小与实际不一致；可「刷新文件信息」按实际大小/修改时间回写
- 可选深度检测：调用 `ffprobe` 验证视频流；缺少 `ffprobe` 时明确提示并跳过
- 可选 Czkawka 检查：损坏文件（ffprobe）与扩展名/内容不符
- 问题条目可定位、预览，或移入回收站（仍走回收站，不是永久删除）
- 同时列出媒体目录里未入台账的 mp4；可「导入全部到台账」，之后正常管理
- 状态栏和体检使用同一套「按完整 FilePath 判断」的孤立文件口径

## 链接抓取与刷新地址

- 粘贴任意视频页面或直链：在「榜单 → 获取数据 → 链接抓取」或「待入库 → 添加链接」中操作，默认用 `web` 源；支持一次粘贴多条（每行一条，最多 50 条），会自动按站点匹配对应源
  - 先「预览」再入库：预览只抓取详情，不写台账；显示标题、来源、时长、大小、清单条数，并标记已存在条目
  - 预览会探测媒体地址：在线状态、Content-Type、文件大小、是否支持 Range；需要登录的源会带已保存 Cookie
  - 预览过的链接会进入「待入库」并持久化；关掉页面不丢，可稍后确认、忽略或提交解析
  - 启动时会把中断残留的「已提交」候选恢复为待确认；30 天前的已入库候选自动清理
  - 预览中已存在的链接默认不勾选；勾选后入库会按新抓取更新
  - 直链（mp4/m3u8）直接建条目；页面解析 `og:title/og:image/og:video`、`<video>/<source>`、JSON-LD
  - token 为 `web@<URL md5 前 12 位>`，同一链接重复抓取会合并
- 规则源（qise / pektino）也支持贴详情页 URL：用列表 id 正则提取原生 id，再走详情解析
- 地址过期用「刷新地址」：优先重抓页面，其次 `Refresher`，再 `Resolve`；一次最多 20 条
- 代理设置对 web 源与内置下载器都生效

## 项目管理（IDEA 式）

项目就是一个文件夹（`project.json + data/ + media/`），不是程序里的「库」：

- 启动 `reelkeep.exe -project D:\Reelkeep\某项目`，或用桌面版的「打开文件夹」入口
- 空文件夹会自动初始化为项目；非空且不是项目的目录会被拒绝
- 侧边栏显示当前项目名，点开切换器可以：看最近项目、输入路径打开/新建、**浏览… 调起系统文件夹选择器**（桌面端）、在资源管理器中定位
- 切换项目会打开**新窗口/新实例**：每个项目独立端口、数据库、媒体目录；同一项目重复打开则复用已有服务
- 最近项目记录在 `%APPDATA%\Reelkeep\projects.json`，换项目不用重装外部源
- 媒体按 `media\<engine>\<provider>\<uid>.mp4` 分层（如 `media\ytdlp\youtube\...`）；旧版本文件路径继续按原 `file_path` 读取，扫盘不受目录变化影响

## 桌面壳

`reelkeep-desktop` 是 Wails v3 的原生窗口，内部仍然启动同一个 loopback HTTP 服务：

- 窗口直接加载 `http://127.0.0.1:<port>/`；**没有第二套绑定/transport**，前端与 CLI 完全同一份
- 无边框自绘标题栏：左侧项目名（点击切换），右侧最小化/最大化/关闭；深色风格与界面一致
- 源登录：登录窗口用 WebView2 打开站点，关闭时通过 CDP 读取 Cookie（含 HttpOnly），不需要手动开开发者工具（Windows）
- 设置 →「版本与更新」：Windows 桌面版可检查并**自动下载安装**（GitHub → SHA256 校验 → 静默安装 → 自动重启）；其他平台给下载链接
- Windows 用 WebView2，`CGO_ENABLED=0`；macOS/Linux 用系统 WebKit，CI 用 `CGO_ENABLED=1` 构建裸二进制
- 已有服务在跑时，双击桌面版只开窗口，不会重复启动服务
- 构建：`.\scripts\build.ps1`（CLI + Windows 桌面版）；`.\scripts\installer.ps1`（NSIS 安装器）

> Windows 安装器、macOS `.dmg`、Linux `.deb` 均已提供。Windows 可用 [SignPath Foundation](docs/release-signing.md) 免费代签；Linux 提供 `SHA256SUMS`/可选 GPG；macOS 为免费 ad-hoc 签名（未公证）。Windows 自动下载安装更新已接入；代码签名仍是 TODO。

## 架构

```text
cmd/reelkeep            进程入口：单实例、端口回退、打开浏览器、优雅退出；source 子命令
desktop                  Wails v3 桌面壳（WebView2 + 本机 loopback 服务）
internal/boot            共用启动器：项目 → 数据库 → 源 → API → 下载器 → HTTP
internal/api            HTTP 契约（/api/* 与旧版一致）+ SSE + 静态资源
internal/store          SQLite：items / collections / deleted_tokens / audit_log / download_tasks
internal/scan           媒体目录 → 台账回填（与旧版判定逐条对齐）
internal/dedupe         Czkawka CLI 封装：完全重复 / 相似封面 / 相似视频
internal/source         源注册表（sources.json 控制启用/顺序/榜单）
internal/builtinsources 内置站点解析器（Go 代码，随版本编译）
internal/rule           外部源包：加载/校验、安全抓取、HTML/JSON 提取、RuleSource
internal/identity       Provider 身份：provider/nativeID/token/UID 归一化
internal/migrate        Token v2 迁移：dry-run/apply、别名、关系表闭环
internal/ytdlp          可选 yt-dlp 客户端：go-ytdlp 封装、查找/安装/解析/直链选择
internal/download       下载器：多连接分片、队列、HTTP 续传、HLS、暂停/取消
internal/cover          封面缩略图
internal/secrets        登录凭据（Windows DPAPI）
internal/config         项目路径模型、settings、最近项目、导入源目录
internal/jsonx          兼容 PowerShell 写出的 UTF-8 BOM JSON
web/                    React 19 + Vite 8 前端（构建产物 go:embed 进二进制）
configs/sources.json    web/other 等非内置站点的启用/能力清单
docs/schema/            源包 JSON Schema（2020-12）
skills/reelkeep-source  指导 LLM 生成/校验/安装外部源包的 skill
```

设计约束：

- 内核不依赖 HTTP 框架，`Source` 用能力接口协商（`Detailer` / `Coverer` / `DownloadResolver`），下载器不出现源名分支
- 一个内核、多个壳：桌面/服务器只是启动方式不同，业务逻辑零复制
- 前端只认统一 schema 与 `/api/*`，不写 `if (source === 'qise')`
- 媒体流走同进程 `http.ServeContent`，支持 Range / HEAD，只监听回环并校验进程内 key

## 与旧版的数据契约

迁移的第一原则是**逐字段兼容**：

- `items` 表前 34 列名称/类型/默认值不变，只允许新增列；`file_added_at` 是「文件入库时间」，`engine`/`origin` 是解析引擎和来源类别，`uid` 是稳定媒体身份（token 迁移时不变）；CSV 在末尾追加这些列
- `ledger.csv` 原有表头、列顺序、导出编码（UTF-8 BOM + CRLF）不变，新列追加在末尾
- `deleted.json` / `deleted_tokens` 双向保留；彻底删除在扫盘路径上必须过滤
- token 语义不变：默认源裸 token，其他源 `<source>@<id>`
- 媒体索引规则不变：递归 4 层、去掉 ` (1)` 重名后缀、大小写不敏感
- 扫盘按 token / MediaUID / source_id / 直链文件名匹配；迅雷等工具存成 `ABC.mp4` 也能绑定，旧的 local 重复行会在扫描时自动合并
- HTTP 契约冻结在 [docs/api-contract.md](docs/api-contract.md)（25 项验收 + 金标字段 + 诊断基线）

## 开发

```powershell
go test ./...                              # 单元测试（纯 Go，CGO_ENABLED=0）
go vet ./...
gofmt -l .

cd web; pnpm install; pnpm build           # 重新构建前端（产物在 web/dist）
cd web; pnpm test                          # 前端单元测试
cd web; pnpm test:e2e                      # Playwright 关键路径 smoke（系统 Chrome）
cd ..

.\scripts\build.ps1                        # CLI + 桌面版
.\scripts\installer.ps1                    # Windows 安装器（需 NSIS）

# 一键部署：构建后覆盖到普通目录并重启桌面版（推荐日常使用）
.\scripts\deploy.ps1 -Project D:\project\pektino-project
```

`deploy.ps1` 默认输出到 `D:\Reelkeep`（可用 `-Target` 改），会先关闭该目录下正在运行的桌面版，再覆盖 exe 和 `configs`，最后重新启动。**不要直接双击工作区里的 `reelkeep-desktop.exe`**：受控工作区可能给 exe 打上低完整性标签，Windows 会以低权限启动，导致写项目目录被拒绝、窗口无响应。

构建脚本会把 `web/dist` 一起 embed；改了前端必须重新构建二进制。

Playwright E2E 使用仓库内 `.tmp-e2e*` 隔离项目，只写入合成的 `sample.mp4`，不读取真实项目数据库、媒体或 Cookie；默认使用系统 Chrome，不额外下载浏览器。

CI（`.github/workflows/ci.yml`）：Linux 跑测试；五个平台出 CLI；Windows 出桌面版 + NSIS 安装器；macOS 出 `.app/.dmg`；Linux 出 `.deb`（amd64/arm64）；配置 `WINDOWS_PFX_BASE64` 后自动签名；推 `v*` tag 自动发布 Release。

## 路线图

| 阶段 | 内容 | 状态 |
|---|---|---|
| P0 | 契约冻结、诊断基线、25 项 HTTP 验收测试 | **完成**（见 [docs/api-contract.md](docs/api-contract.md)） |
| P1 | Go 内核骨架：store / scan / API / 静态资源 / 媒体流 | **完成** |
| P2 | 四个源适配器迁移（pektino / hsex / qise / web）+ 链接抓取/刷新地址 | **完成** |
| P3 | 写路径补齐：封面/缩略图/快照/导入/播放器调用 | **完成** |
| P4 | 下载器 + 队列持久化 + 410 刷新 + 续传 + 边界修复 | **完成** |
| P5 | 打包（Windows 单文件）+ CI + Wails 壳 + macOS/Linux | 安装器/dmg/deb/CI/自动更新完成；代码签名 TODO |
| P6 | 外部源包：格式/校验/安全抓取/CLI/skill/源管理/抓取任务 | **完成** |

## 许可

[MIT](LICENSE)
