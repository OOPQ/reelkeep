# Token v2 / Provider 身份迁移

## 目标

把台账条目的身份从“来源自定义 token”改为稳定三元组：

```text
provider + nativeID -> token = provider@nativeID
uid = hash(provider, nativeID)
```

示例：

```text
youtube@dQw4w9WgXcQ
bilibili@BV1xx411c7mD
web@3f2a9c...
pektino@12345
```

- `provider`：小写、稳定；对应 `items.source`。
- `nativeID`：站点原生 ID，保留大小写；对应 `items.source_id`。
- `token`：对外展示/API 标识。
- `uid`：媒体文件、合集、标签、下载任务的稳定关联键；token 改名时不能变。

## 数据不变量

1. `items.uid` 一旦写入，不再根据 `source/source_id/token` 重算。
2. `backfillUIDs` 只补 `uid=''` 的行。
3. `UpsertRows` 只在插入/空 uid 时写 uid。
4. token 迁移用 `UPDATE items SET token=...`，不能走 `UpsertRows`。
5. 关系表优先用 `item_uid` 关联；token 只做展示/兼容。
6. `token_aliases` 保留旧 token，所有 API 入口先 `ResolveToken`。
7. `deleted_tokens` 同时按 token 和 uid 防重加。

## 迁移命令

```powershell
# 只读副本上 dry-run，不改原库
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo

# 执行：自动备份到 data\backups\pre-token-v2-*
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo --apply
```

迁移内容：

- `ytdlp@<id>` → `<provider>@<id>`（provider 从 `Extra.extractorKey`/`extractor`/`Site` 推导）
- 裸 token → `<source>@<id>`
- `web@...` 保持
- `local@` / `torrent@` / `magnet@` 保持
- 更新 items、合集、标签、下载任务、链接候选、封面任务、删除记录、审计、种子文件
- 重命名 `cache/covers`、`cache/thumbs`、`data/snapshots` 里按旧 token 命名的文件
- 写 `token_aliases`，并重写 `ledger.csv`

## 回滚

```powershell
.\reelkeep.exe migrate token-v2 --project D:\Reelkeep\demo --rollback
```

会恢复最近一次 `data\backups\pre-token-v2-*` 里的：

- `data.db` / WAL / SHM
- `ledger.csv`
- `cache-renames.json` 记录的封面/缩略图/快照改名

回滚前请先关闭 Reelkeep。

## engine / origin

- `engine`：`ytdlp` / `rule` / `web` / `local` / `torrent`
- `origin`：`provider` / `imported` / `builtin` / `legacy`
- 新下载路径：媒体根下的扁平 `<provider>@<展示名>.mp4`（展示名默认是稳定 UID）；`engine` 只影响获取方式、不进入路径。下载中的文件在 `media/.work/<uid>.mp4(.part)`，完成后才发布
- token 仍是 `provider@nativeID`，不把 engine 写进 token；UI 可拼接显示 `ytdlp / youtube@...`

## 后续阶段

1. Provider Engine：yt-dlp 单条解析/下载/封面/刷新。
2. ListSource：只负责榜单/搜索/分类列表。
3. Legacy 分级：A/B/C/D，逐步退役旧源。
4. API/UI：Provider 状态、Token 展示、迁移提示。
