# Reelkeep

本地的视频台账与下载管理器：抓取榜单或链接 → 采集箱确认 → 下载到本地 → 在媒体库中预览、评分、收藏、分类和维护。

Reelkeep 是 Pektino 的 Go 重写版，使用 React 19 + Wails v3 + SQLite，主体是一个可离线运行的单二进制应用。

当前版本：**1.5.0**（2026-12-05）。

![媒体库](docs/screenshots/library-gallery.png)

## 快速开始

### Windows

从 [Releases](https://github.com/OOPQ/reelkeep/releases) 下载 `Reelkeep-Setup-<版本>.exe`：

- 默认按用户安装，不需要管理员权限。
- 卸载不会删除项目目录和登录凭据。
- 需要 Microsoft Edge WebView2 Runtime；安装器会检测并提示。
- 安装包未做代码签名，Windows 可能提示“未知发布者”，选择“更多信息 → 仍要运行”。
- 也可以直接使用绿色版 `reelkeep-desktop.exe`。

### macOS

下载 `.dmg`，拖入“应用程序”。当前为 ad-hoc 签名、未公证，首次打开请右键 → 打开。

### Linux

```bash
sudo dpkg -i reelkeep_<版本>_amd64.deb
# 需要 libgtk-3-0、libwebkit2gtk-4.1-0
```

## 核心理念

- **项目即数据目录**：每个项目包含自己的数据库、媒体、合集和下载记录。
- **获取与入库分离**：抓取结果先进采集箱，确认后才进入媒体库和下载队列。
- **数据与程序分离**：升级程序不会改动项目数据。
- **本地优先**：不需要数据库服务，不需要 Node.js 运行时；媒体、封面和数据库都在本机。

## 工作流

```text
获取榜单 / 链接 / 本地视频
        ↓
采集箱确认
        ↓
下载队列
        ↓
媒体库：预览 / 评分 / 收藏 / 分类
        ↓
维护：检查 / 清理 / 备份 / 查重
```

侧栏按这个顺序组织为：

- **内容**：获取、采集箱、下载队列、媒体库、历史
- **整理**：分类（合集 / 标签）、回收站
- **系统**：维护、设置

## 功能概览

### 获取数据

- 榜单：内置源榜单、Bilibili 排行榜、yt-dlp 列表源。
- 链接：粘贴页面或直链，预览后进入采集箱。
- 本地视频：扫描文件夹并纳入媒体库。

榜单相关能力：

- 抓取范围支持 `50`、`500`、`2,3` 等写法，单次最多 500 条。
- 抓取结果提示总数 / 新增 / 已有 / 忽略数量。
- 支持“只抓新增”和按榜单记住抓取偏好。
- 可查看历史快照并对比新上榜、掉榜、排名变化。
- 条目支持关键词、排名范围、热度范围筛选，并保留状态胶囊；状态数字只以最新快照为口径，合计与列表一致。
- 抓取、加入采集箱、忽略、入库后立即刷新条目状态与数字。
- 条目可忽略、恢复；默认列表隐藏已忽略项。
- 详情弹窗支持连续处理，入库 / 加入采集箱 / 忽略后自动跳到下一项。

### 采集箱与下载

- 采集箱支持逐条或批量入库、仅加入采集箱、忽略和删除。
- 下载队列支持按进度、添加时间、速度排序，默认进度从高到低。
- HTTP 大文件多连接分片、Range / `.part` 断点续传。
- HLS 交给 ffmpeg；支持暂停、继续、取消、失败重试和清理完成记录。
- 下载完成后自动回填媒体信息，缺失时长/分辨率会后台补全。

### 媒体库

- 表格 / 画廊双视图，支持搜索、状态、来源、标记、分辨率和时长筛选。
- 预览浮窗支持播放、倍速、时间轴、快照和右侧信息栏展开/收起。
- 右侧信息栏的展开状态会作为全局偏好保存。
- 支持收藏、评分、合集、标签、批量操作和回收站。
- 预览浮窗的合集 / 标签改为「已选胶囊 + `+` 选择面板」：可搜索、按使用次数或最近使用排序、显示使用数，并可就地新建后自动关联。
- 媒体库批量标签 / 合集选择器复用同一套搜索与新建交互；分类页的统一管理只统计有效条目，使用数不含回收站和孤儿关联。
- 分类页统一管理合集和标签，点击行进入对应媒体库筛选。

### 维护

- 存储概览：总占用、视频、缓存、数据库、备份。
- 文件检查：缺失、0 字节、扩展名异常、大小不一致、未登记文件。
- 重复文件：完全重复、相似封面、相似视频，基于可选的 Czkawka CLI。
- 压缩视频：替换前保留压缩备份，可恢复或清理。
- 补全视频信息：用 ffprobe 补齐缺失时长和分辨率。
- 数据备份：启动时每日最多自动备份一次，保留 10 份。

### 设置

- 代理模式：跟随系统 / 不用代理 / 手动填写。
- 内置解析器：启用、测试、登录凭据。
- 下载性能与重试参数默认收进高级选项。
- 更新、签名、回滚和数据备份集中在关于与数据区域。

## 内置解析器

当前内置 4 个站点解析器：

| 源 | 内容 | 下载 |
|---|---|---|
| Pektino | 日/周/月/总榜 | HTTP |
| Hsex | 最新/最热/周/月榜 | HLS |
| Qise / 91 | 视频区 + 单视频 | HTTP / HLS |
| Hanime1 | 最新/排行/分类 | HTTP |

- 解析器定义在 `internal/builtinsources`，随程序编译。
- 不再支持 JSON 源包、在线索引、`.rkx` 或 `reelkeep source` CLI。
- 登录凭据保存在本机，Windows 使用 DPAPI 加密。
- 只复用用户已有权限的内容，不绕过会员墙或 DRM。

详细说明见 [docs/source-roadmap.md](docs/source-roadmap.md)。

## 项目与数据目录

```text
<项目目录>
  project.json
  data/                 data.db · config.json · ledger.csv · deleted.json · logs/ · backups/
  media/                <source>@<展示名>.mp4（扁平成品；如 pektino@aaaa.mp4）
  media/.work/          下载中的 .part / 分片状态（隐藏工作区，不参与扫盘）
  cache/covers/         封面缓存（可删）
  cache/thumbs/         缩略图缓存（可删）
```

- `data.db` 是事实来源（SQLite WAL）。
- `ledger.csv` 是导出快照。
- 新下载、导入和压缩替换统一使用 `<source>@<展示名>.mp4`；展示名只在发布时确定，媒体身份仍是 `items.uid`，改标题或 token 不搬文件。
- 旧布局 `media/<source>/…`、`media/<engine>/<source>/…` 仍可扫描和播放；在「维护中心 → 检查与清理 → 文件布局」预演并显式迁移，迁移前自动备份数据库，可续跑、可撤销。
- 项目之间互相独立；切换项目会打开独立服务窗口/实例。
- 不建议把项目放在 OneDrive、坚果云、网络盘等会同步 SQLite WAL 的目录。
- 首次运行会读取旧版 Pektino 的最近项目。

第一次打开时会显示项目引导，可选择：

- 使用默认位置（文档/Reelkeep）
- 新建项目
- 打开已有项目

之后可从侧栏 Reelkeep 下方的项目按钮切换。

## 从源码运行

需要 Go 1.27+；构建前端需要 Node.js 和 pnpm。

```powershell
# 构建 CLI + Windows 桌面版
.\scripts\build.ps1

# 打开最近项目；首次使用进入默认项目
.\reelkeep.exe

# 指定项目
.\reelkeep.exe -project D:\Reelkeep\demo -no-browser
```

默认访问 `http://127.0.0.1:8791/`。端口占用时会自动向后寻找。

命令行参数：

| 参数 | 说明 |
|---|---|
| `-port` | 监听端口，默认 8791 |
| `-project` | 项目目录；留空使用最近项目或默认目录 |
| `-no-browser` | 不自动打开浏览器 |
| `-version` | 打印版本号 |

开发与验证：

```powershell
$env:GOMODCACHE = Join-Path $PWD '.tmp-gomod'
$env:GOCACHE = Join-Path $PWD '.tmp-gocache'
go test ./...
go vet ./...
gofmt -l cmd internal desktop

cd web
pnpm build
pnpm check:ui
pnpm test
pnpm test:e2e:types
pnpm test:e2e
```

Playwright 默认使用隔离的 `.tmp-e2e` 项目，不读取真实数据库、媒体或 Cookie。端口冲突时可设置 `REELKEEP_E2E_PORT`。

## 架构

```text
cmd/reelkeep             进程入口、迁移 CLI
desktop                  Wails v3 桌面壳（Windows）
internal/boot            启动编排：项目 → 数据库 → 源 → API → 下载器
internal/api             /api/* 契约、SSE、静态资源、任务投影
internal/store           SQLite 数据访问与迁移
internal/model           台账条目等核心数据模型
internal/task            任务中心统一读模型
internal/scan            媒体目录 → 台账回填
internal/medialayout     媒体扁平布局、下载工作区与迁移路径规则
internal/medialayout/migrate 布局迁移计划、执行、续跑与回滚
internal/rank            榜单抓取、快照、同步
internal/platform        默认榜单/平台目录
internal/rule            声明式解析与安全抓取
internal/builtinsources  内置站点解析器
internal/source          下载源能力接口（web / ytdlp / auto）
internal/download        下载器、队列、HTTP/HLS
internal/dedupe          重复文件检测与媒体体检
internal/cover           封面服务：下载、抽帧缩略图、任务队列与重试
internal/identity        token / UID 身份归一化
internal/migrate         Token v2 迁移
internal/ytdlp           yt-dlp 客户端封装
internal/secrets         登录凭据
internal/config          项目路径、设置与解析器状态
internal/netproxy        代理设置解析
internal/proc            子进程平台细节、FFmpeg 检测与安装
internal/backup          项目数据库一致性快照
internal/update          GitHub Releases 检查与安装包校验
internal/desktoplogin    WebView2 CDP 读取登录 Cookie
internal/jsonx           旧版 PowerShell JSON 兼容读取
web/                     React 19 + Vite 8 前端（构建产物嵌入二进制）
```

设计约束：

- 一个内核、多个壳：桌面和 CLI 共用同一份服务和 API。
- 前端只依赖统一 schema 与 `/api/*`，不写站点分支。
- 媒体服务只监听回环地址并校验进程内 key。
- 数据兼容优先：迁移只新增，不改写已发布迁移。

## 发布

推 `v*` tag 后，GitHub Actions 会构建：

- Windows 安装器与桌面版
- macOS `.app` / `.dmg`
- Linux `.deb`（amd64 / arm64）
- 各平台 CLI
- `SHA256SUMS`

签名密钥未配置时没有 `SHA256SUMS.sig`，这是当前已知状态。

## 文档

- [AGENTS.md](AGENTS.md)：开发交接与硬性规则
- [docs/development.md](docs/development.md)：开发约定、验证、发布与常见坑
- [docs/architecture.md](docs/architecture.md)：架构与迁移决策
- [docs/api-contract.md](docs/api-contract.md)：`/api/*` 契约
- [docs/source-roadmap.md](docs/source-roadmap.md)：内置源与解析器规划
- [docs/ranking-v3.md](docs/ranking-v3.md)：榜单数据模型
- [docs/token-v2.md](docs/token-v2.md)：媒体身份迁移
- [docs/ui-guidelines.md](docs/ui-guidelines.md)：界面与交互约定
- [docs/competitive-analysis.md](docs/competitive-analysis.md)：产品对比
- [docs/release-signing.md](docs/release-signing.md)：发布签名

## 许可

[MIT](LICENSE)
