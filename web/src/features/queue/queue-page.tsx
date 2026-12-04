import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import {
  Ban,
  Check,
  Download,
  FolderOpen,
  ListTree,
  MoreHorizontal,
  Pause,
  Play,
  RefreshCw,
  RotateCcw,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAppState } from '@/features/use-app-state'
import { useLibraryActions } from '@/features/library/use-library-actions'
import { confirmAction } from '@/store/confirm'
import { usePreview } from '@/features/preview/preview-provider'
import { post } from '@/lib/api'
import { unlockAudio } from '@/lib/sound'
import { cn, formatBytes, formatCount, rowTitle } from '@/lib/utils'
import type { Row } from '@/types'
import { Button } from '@/components/ui/button'
import { IconButton } from '@/components/ui/icon-button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { StatusBadge } from '@/components/status-badge'
import { Progress } from '@/components/ui/progress'
import { Select } from '@/components/ui/select'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SegmentedControl } from '@/components/layout/toolbar'
import { EmptyState, PageSkeleton } from '@/components/layout/state'
import { MediaTable, MediaTableCover, MediaTableGroup, MediaTableRow } from '@/components/layout/media-table'
import { TorrentJobDialog } from './torrent-job-dialog'

type Tab = 'active' | 'done' | 'failed' | 'cancelled'
type QueueSort = 'progress-desc' | 'progress-asc' | 'added-desc' | 'added-asc' | 'speed-desc'
type DItem = { token: string; title?: string; state: string; bytes: number; total?: number; speed?: number; error?: string; history?: boolean; addedAt?: string; source?: string; engine?: string; mode?: string; phase?: string; quality?: string }

const SORT_OPTIONS: Array<{ value: QueueSort; label: string }> = [
  { value: 'progress-desc', label: '进度从高到低' },
  { value: 'progress-asc', label: '进度从低到高' },
  { value: 'added-desc', label: '最新添加' },
  { value: 'added-asc', label: '最早添加' },
  { value: 'speed-desc', label: '速度最快' },
]

const ACTIVE = new Set(['downloading', 'queued', 'paused'])

// 队列里可能有台账已不存在的历史任务，给预览一个最小 Row 兜底。
function taskRow(item: DItem): Row {
  return {
    token: item.token, status: item.state, fav: '0', rank: '', page: '', duration: '', seconds: '', res: '',
    views: '', likes: '', uploaded: '', url: '', page_url: '', site: '', source: item.source || '',
    source_id: '', title: item.title || item.token, cover_url: '', download_kind: '', download_headers: '',
    extra: '', first_seen: item.addedAt || '', last_seen: '', sent_at: '', note: '', file_name: '',
    file_path: '', file_size: '', file_date: '', play_count: '0', last_play: '', rating: '0',
  }
}

const formatSpeed = (speed?: number) => {
  if (!speed || speed <= 0) return ''
  const mb = speed / 1048576
  return mb < 0.01 ? '<0.01' : mb.toFixed(2)
}

export function QueuePage() {
  const { data, isLoading, isFetching, refetch } = useAppState(3_000)
  const qc = useQueryClient()
  const actions = useLibraryActions()
  const [searchParams] = useSearchParams()
  const tabParam = searchParams.get('tab')
  const [tab, setTab] = React.useState<Tab>((tabParam as Tab) || 'active')
  const [sortMode, setSortMode] = React.useState<QueueSort>('progress-desc')
  const [jobId, setJobId] = React.useState<string | null>(null)
  const preview = usePreview()
  const userPicked = React.useRef(Boolean(tabParam))

  React.useEffect(() => {
    if (!tabParam) return
    userPicked.current = true
    setTab(tabParam as Tab)
  }, [tabParam])

  const download = data?.download
  const items: DItem[] = React.useMemo(() => download?.items || [], [download?.items])
  const rowMap = React.useMemo(() => new Map((data?.rows || []).map(row => [row.token, row])), [data?.rows])

  const groups = React.useMemo(() => ({
    active: items.filter(item => ACTIVE.has(item.state)),
    done: items.filter(item => item.state === 'done'),
    failed: items.filter(item => item.state === 'failed' || item.state === 'dead'),
    cancelled: items.filter(item => item.state === 'cancelled'),
  }), [items])

  React.useEffect(() => {
    if (isLoading || userPicked.current) return
    if (groups.active.length) setTab('active')
    else if (groups.done.length) setTab('done')
  }, [isLoading, groups.active.length, groups.done.length])

  const list = groups[tab]
  const queueGroups = React.useMemo(() => {
    const map = new Map<string, DItem[]>()
    const progressOf = (item: DItem) => {
      if (item.state === 'done') return 100
      const row = rowMap.get(item.token)
      const expected = Number(row?.file_size) || Number(item.total) || 0
      return expected > 0 ? Math.min(99, Math.max(0, Math.round((Number(item.bytes) || 0) / expected * 100))) : 0
    }
    const at = (item: DItem) => item.addedAt || rowMap.get(item.token)?.first_seen || ''
    const ordered = [...list].sort((a, b) => {
      if (sortMode === 'progress-desc' || sortMode === 'progress-asc') {
        const delta = progressOf(b) - progressOf(a)
        if (delta !== 0) return sortMode === 'progress-desc' ? delta : -delta
      } else if (sortMode === 'speed-desc') {
        const delta = (b.speed || 0) - (a.speed || 0)
        if (delta !== 0) return delta
      } else {
        const byTime = at(b).localeCompare(at(a))
        if (byTime !== 0) return sortMode === 'added-desc' ? byTime : -byTime
      }
      return at(b).localeCompare(at(a)) || a.token.localeCompare(b.token)
    })
    // 进度/速度排序需要跨日期真正有序，不能再按日期拆组；只有按时间排序时保留日期分组。
    if (sortMode === 'progress-desc' || sortMode === 'progress-asc') {
      return [['按进度', ordered] as [string, DItem[]]]
    }
    if (sortMode === 'speed-desc') {
      return [['按速度', ordered] as [string, DItem[]]]
    }
    for (const item of ordered) {
      const row = rowMap.get(item.token)
      const raw = item.addedAt || row?.first_seen || row?.last_seen || ''
      const date = raw.slice(0, 10) || '未知日期'
      if (!map.has(date)) map.set(date, [])
      map.get(date)!.push(item)
    }
    return [...map.entries()].sort((a, b) => b[0].localeCompare(a[0]))
  }, [list, rowMap, sortMode])

  const previewRows = React.useMemo(() => {
    const rows: Row[] = []
    for (const [, group] of queueGroups) {
      for (const item of group) rows.push(rowMap.get(item.token) || taskRow(item))
    }
    return rows
  }, [queueGroups, rowMap])

  const failedTokens = groups.failed.map(item => item.token)
  const after = () => {
    void qc.invalidateQueries({ queryKey: ['state'] })
  }

  const run = async (fn: () => Promise<unknown>, message: string) => {
    try {
      await fn()
      toast.success(message)
      after()
    } catch (error) {
      toast.error((error as Error).message)
    }
  }

  const pauseAll = () => run(() => post('/api/download/pause', { on: true }), '已暂停全部下载')
  const resumeAll = () => run(() => post('/api/download/pause', { on: false }), '已继续全部下载')
  const cancelAll = async () => {
    if (await confirmAction({
      title: '取消全部下载',
      description: '正在下载和排队的条目都会被取消，已下载的 .part 会立即清理。',
      confirmText: '全部取消',
      danger: true,
    })) {
      void run(() => post('/api/download/cancel', {}), '已取消全部下载')
    }
  }
  const clearDone = async () => {
    if (await confirmAction({
      title: '清理已完成记录',
      description: '只清理队列历史，不删除文件，也不改台账。',
      confirmText: '清理',
    })) {
      void run(() => post('/api/download/clear-done', {}), '已清理完成记录')
    }
  }
  const retryFailed = () => {
    unlockAudio()
    void run(() => post('/api/download', { tokens: failedTokens, status: 'failed' }), '已重新加入失败条目')
  }
  const clearFailed = async () => {
    if (await confirmAction({
      title: '清空失败记录',
      description: '只删除失败队列记录，不删除任何文件。',
      confirmText: '清空',
    })) {
      void run(() => post('/api/download/clear-failed', {}), '已清空失败记录')
    }
  }
  const retryItem = (token: string) => {
    unlockAudio()
    void run(async () => {
      const result = await post<{ ok: boolean; error?: string }>('/api/download', { tokens: [token], status: 'failed' })
      if (!result.ok) throw new Error(result.error || '重试失败')
      userPicked.current = true
      setTab('active')
    }, '已重新加入下载')
  }
  const retryWithYtDlp = (token: string) => {
    unlockAudio()
    void run(async () => {
      const result = await post<{ ok: boolean; error?: string }>('/api/download', { tokens: [token], engine: 'ytdlp' })
      if (!result.ok) throw new Error(result.error || 'yt-dlp 重试失败')
      userPicked.current = true
      setTab('active')
    }, '已交给 yt-dlp 重新下载')
  }

  const pauseItem = (token: string) => run(() => post('/api/download/pause', { on: true, tokens: [token] }), '已暂停')
  const resumeItem = (token: string) => run(() => post('/api/download/pause', { on: false, tokens: [token] }), '已继续')
  const cancelItem = async (token: string) => {
    if (await confirmAction({
      title: '取消这一条',
      description: '取消后已下载的 .part 会立即清理。',
      confirmText: '取消下载',
      danger: true,
    })) {
      void run(() => post('/api/download/cancel', { tokens: [token] }), '已取消')
    }
  }

  const open = (row: Row | undefined, token: string) => {
    const rows = [...previewRows]
    if (!rows.some(item => item.token === token)) {
      if (!row) return
      rows.unshift(row)
    }
    preview.open(rows, token, { autoplay: Boolean(row?.file_name), source: 'queue' })
  }

  if (isLoading) return <PageSkeleton rows={5} />

  const activeCount = groups.active.length
  const paused = download?.paused || false
  const runnableCount = items.filter(item => item.state === 'downloading' || item.state === 'queued').length
  const pausedCount = items.filter(item => item.state === 'paused').length
  const canPauseAll = runnableCount > 0 && !paused
  const canResumeAll = paused || pausedCount > 0

  return (
    <Page>
      <PageHeader
        title="下载队列"
        meta={
          <>
            <span>{download?.running ? (paused ? '已暂停' : `下载中${download.phase ? ` · ${download.phase}` : ''}`) : '队列空闲'}</span>
            {download?.speed ? <span>· {formatSpeed(download.speed)} MB/s</span> : null}
            <span>· 并发 {data?.settings?.concurrent || 3}</span>
          </>
        }
        actions={
          <>
            <Button
              size="sm"
              variant={canResumeAll ? 'default' : 'outline'}
              disabled={!canResumeAll}
              onClick={() => void resumeAll()}
            >
              <Play className="size-3.5" /> 全部继续
            </Button>
            <Button
              size="sm"
              variant={canPauseAll ? 'default' : 'outline'}
              disabled={!canPauseAll}
              onClick={() => void pauseAll()}
            >
              <Pause className="size-3.5" /> 全部暂停
            </Button>
            <IconButton label="刷新" size="sm" onClick={() => void refetch()} disabled={isFetching}>
              <RefreshCw className={cn('size-4', isFetching && 'animate-spin')} />
            </IconButton>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" aria-label="更多队列操作">
                  <MoreHorizontal className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem disabled={!failedTokens.length} onSelect={() => void retryFailed()}>
                  <RotateCcw className="size-3.5" /> 重试失败
                </DropdownMenuItem>
                <DropdownMenuItem disabled={!groups.done.length} onSelect={() => void clearDone()}>
                  <Trash2 className="size-3.5" /> 清理已完成
                </DropdownMenuItem>
                <DropdownMenuItem disabled={!groups.failed.length} onSelect={() => void clearFailed()}>
                  <Trash2 className="size-3.5" /> 清空失败
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem disabled={!activeCount} onSelect={() => void cancelAll()} className="text-danger">
                  <Ban className="size-3.5" /> 全部取消
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <PageToolbar>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <SegmentedControl
            value={tab}
            items={[
              { value: 'active' as const, label: '进行中', count: groups.active.length },
              { value: 'done' as const, label: '已完成', count: groups.done.length },
              { value: 'failed' as const, label: '失败', count: groups.failed.length, tone: 'danger' as const },
              { value: 'cancelled' as const, label: '已取消', count: groups.cancelled.length },
            ]}
            onChange={value => { userPicked.current = true; setTab(value) }}
            ariaLabel="队列状态"
          />
          <div className="flex flex-wrap items-center gap-2">
            <Select
              value={sortMode}
              onValueChange={value => setSortMode(value as QueueSort)}
              options={SORT_OPTIONS}
              className="w-[136px]"
              aria-label="队列排序"
            />
            <span className="text-meta text-subtle">
              共 {formatCount(download?.total || 0)} 条 · 累计 {formatBytes(download?.bytes || 0)}
            </span>
          </div>
        </div>
      </PageToolbar>

      <PageBody>
        {!list.length ? (
          <EmptyState
            icon={tab === 'failed' ? Ban : tab === 'active' ? Download : Check}
            title={
              tab === 'active' ? '没有进行中的下载'
                : tab === 'failed' ? '没有失败条目'
                  : tab === 'done' ? '还没有完成记录'
                    : '没有已取消条目'
            }
            description="从媒体库选择条目下载后，进度会出现在这里。"
          />
        ) : (
          <MediaTable
            head={
              <>
                <th className="px-2 py-2 font-medium">封面</th>
                <th className="px-2 py-2 font-medium">条目</th>
                <th className="px-2 py-2 font-medium">进度</th>
                <th className="px-2 py-2 text-right font-medium">操作</th>
              </>
            }
          >
            {queueGroups.map(([date, groupItems]) => (
              <MediaTableGroup
                key={date}
                date={date}
                count={`${groupItems.length} 条`}
                meta={formatBytes(groupItems.reduce((sum, item) => sum + (Number(item.bytes) || 0), 0))}
              >
                {groupItems.map(item => {
                  const row = rowMap.get(item.token)
                  const expected = Number(row?.file_size) || Number(item.total) || 0
                  const percent = item.state === 'done' ? 100 : expected ? Math.min(99, Math.round((item.bytes / expected) * 100)) : 0
                  const canPause = item.state === 'downloading' || item.state === 'queued'
                  const canResume = item.state === 'paused'
                  const canCancel = ACTIVE.has(item.state)
                  const failed = item.state === 'failed' || item.state === 'dead'
                  return (
                    <MediaTableRow
                      key={item.token}
                      onOpen={() => open(row, item.token)}
                      cover={<MediaTableCover token={item.token} cover={row?.cover} alt={row ? rowTitle(row) : item.token} />}
                      title={row ? rowTitle(row) : (item.title || item.token)}
                      badges={
                        <>
                          <StatusBadge status={item.state} />
                          {item.engine === 'ytdlp' ? (
                            <span className="rounded border border-border px-1.5 py-0.5 text-meta text-subtle">
                              yt-dlp{item.quality && item.quality !== 'best' ? ` · ${item.quality}p` : ''}
                            </span>
                          ) : null}
                          {item.phase === 'merging' ? <span className="text-meta text-primary">合并中</span> : null}
                          {item.phase === 'extracting' ? <span className="text-meta text-subtle">解析中</span> : null}
                        </>
                      }
                      meta={
                        <>
                          <span className="ui-mono">{item.token}</span>
                          {row?.res ? <span>· {row.res}</span> : null}
                          {item.state === 'downloading' && formatSpeed(item.speed ?? download?.speed) ? (
                            <span>· {formatSpeed(item.speed ?? download?.speed)} MB/s</span>
                          ) : null}
                        </>
                      }
                      description={item.error ? <span className="text-danger">{item.error}</span> : null}
                      aside={
                        <div className="space-y-1.5">
                          <Progress
                            value={percent}
                            tone={failed ? 'danger' : item.state === 'done' ? 'success' : item.state === 'paused' ? 'warning' : 'primary'}
                          />
                          <div className="tabular-nums">
                            {formatBytes(item.bytes)}{expected ? ` / ${formatBytes(expected)}` : ''}
                          </div>
                        </div>
                      }
                      actions={
                        <>
                          {canPause ? <IconButton label="暂停" size="sm" onClick={() => void pauseItem(item.token)}><Pause className="size-3.5" /></IconButton> : null}
                          {canResume ? <IconButton label="继续" size="sm" onClick={() => void resumeItem(item.token)}><Play className="size-3.5" /></IconButton> : null}
                          {failed ? <IconButton label="重试" size="sm" onClick={() => retryItem(item.token)}><RotateCcw className="size-3.5" /></IconButton> : null}
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <IconButton label="更多操作" size="sm"><MoreHorizontal className="size-3.5" /></IconButton>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                              {failed && item.engine !== 'ytdlp' ? (
                                <DropdownMenuItem onSelect={() => retryWithYtDlp(item.token)}>
                                  <Download className="size-3.5" /> 用 yt-dlp 重试
                                </DropdownMenuItem>
                              ) : null}
                              {canCancel ? (
                                <DropdownMenuItem onSelect={() => void cancelItem(item.token)} className="text-danger">
                                  <Ban className="size-3.5" /> 取消
                                </DropdownMenuItem>
                              ) : null}
                              <DropdownMenuItem disabled={!row?.file_name} onSelect={() => row && actions.reveal(row.token)}>
                                <FolderOpen className="size-3.5" /> 定位文件
                              </DropdownMenuItem>
                              {item.token.startsWith('torrent@') ? (
                                <DropdownMenuItem onSelect={() => setJobId(item.token.slice('torrent@'.length))}>
                                  <ListTree className="size-3.5" /> 任务文件
                                </DropdownMenuItem>
                              ) : null}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </>
                      }
                    />
                  )
                })}
              </MediaTableGroup>
            ))}
          </MediaTable>
        )}
      </PageBody>

      <TorrentJobDialog jobId={jobId} onClose={() => setJobId(null)} />
    </Page>
  )
}
