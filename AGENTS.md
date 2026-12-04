# Reelkeep 开发交接（给下一位 Agent）

先读：

1. [docs/development.md](docs/development.md) — 开发约定、验证命令、发布流程、常见坑
2. [docs/architecture.md](docs/architecture.md) — 架构与迁移决策
3. [docs/api-contract.md](docs/api-contract.md) — 冻结的 `/api/*` 契约
4. [CHANGELOG.md](CHANGELOG.md) — 最近行为和破坏性变更
5. 当前 `git status` / `git log -1` / `VERSION`

## 当前状态

- 版本：`1.5.0`
- Go `1.27`，Wails v3，React 19 + Vite 8，SQLite WAL
- 4 个内置解析器：`hanime1`、`hsex`、`pektino`、`qise`（`qise` 已合并原 `qise-video`，旧 id 通过别名解析）
- **外部源层已移除**：不支持 JSON 源包导入、在线索引、`.rkx`、`reelkeep source` CLI；不要再加回来，除非用户明确要求
- `api = 4`，schema 版本 `2`（v2 追加 `download_tasks.quality`）
- 内部源已按 [docs/source-roadmap.md](docs/source-roadmap.md) 收敛：下载统一走 `source.Registry.ResolveDownload`，链接抓取走 `source.ScrapeOne`；内部源默认原生 HTTP/HLS，`engine=ytdlp` 为显式选择
- 每个内置源都有 `internal/builtinsources/testdata/<id>/` 离线 fixture；改选择器必须同步更新并跑 `go test ./internal/builtinsources/`
- 边下边播关闭（`streamPlayEnabled = false`），下载完成后播放

## 硬性规则

- **不要碰真实用户数据**：真实项目 DB、媒体、Cookie、榜单、`%APPDATA%` 凭据都不能作为测试输入。用 `.tmp-*` 项目、`t.TempDir()`、合成 fixture。
- **不要提交/发布**，除非用户明确要求。
- 不要用 PowerShell `Get-Content`/`Set-Content` 读写 UTF-8 的 Go/TS 源文件；用 read/edit/write。
- 不要在 `D:\project\reelkeep` 直接运行桌面 exe 做长期验证；用 `scripts/deploy.ps1` 复制到 `D:\Reelkeep`。
- 改前端后必须重新 `pnpm build`；Go 二进制 embed 的是 `web/dist`。
- 数据/API 兼容优先：不要改已发布迁移；改表新增迁移版本。
- 保持单一事实来源：`items.uid` 是媒体身份，`data.db` 是事实来源，`/api/tasks` 是任务唯一读模型。
- 不要在下载器/API/前端写站点名分支；站点差异放 `Source` 能力或 `internal/builtinsources` 定义。

## 常用验证

```powershell
$env:GOMODCACHE = Join-Path $PWD '.tmp-gomod'
$env:GOCACHE = Join-Path $PWD '.tmp-gocache'
& 'D:\software\Go\bin\go.exe' test ./...
& 'D:\software\Go\bin\go.exe' vet ./...
& 'D:\software\Go\bin\gofmt.exe' -l cmd internal desktop

$nodeDir='C:\Users\Ryan\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\node\bin'
$node=Join-Path $nodeDir 'node.exe'
$pnpm='C:\Users\Ryan\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\pnpm\bin\pnpm.mjs'
$env:PATH="$nodeDir;$env:PATH"
& $node $pnpm --dir web run build
& $node $pnpm --dir web test
& $node $pnpm --dir web run test:e2e:types
& $node $pnpm --dir web run test:e2e
```

本机 `-race` 不可用（无 cgo/gcc）；不要把 `-race` 失败当成代码失败。

## 发布

```powershell
# VERSION + CHANGELOG 更新，验证通过后
git add -A
git commit -m "feat: 发布 x.y.z"
git push origin main
git tag -a vx.y.z -m "Release x.y.z"
git push origin vx.y.z
```

推 `v*` tag 后 CI 创建 GitHub Release；必须检查 tag run 和 Release 资产，不要只凭本地构建成功宣布发布完成。签名密钥未配置时没有 `SHA256SUMS.sig` 是已知状态。

## 先看哪里

- 后端入口：[internal/boot/boot.go](internal/boot/boot.go)
- API：[internal/api](internal/api)
- 数据库/迁移：[internal/store/migrations.go](internal/store/migrations.go)
- 内置解析器：[internal/builtinsources](internal/builtinsources)
- 内置源优化方案：[docs/source-roadmap.md](docs/source-roadmap.md)
- 规则引擎：[internal/rule](internal/rule)
- 下载：[internal/download](internal/download)
- 前端入口：[web/src/App.tsx](web/src/App.tsx)
- 前端页面：[web/src/features](web/src/features)
- 完整约定：[docs/development.md](docs/development.md)
