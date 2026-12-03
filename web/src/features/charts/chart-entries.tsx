import { ChevronLeft, ChevronRight, ExternalLink, Eye, Inbox, Library, RotateCcw, Download, ShieldCheck } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Select } from '@/components/ui/select'
import { ColumnResizeHandle, type useResizableColumns } from '@/lib/resizable-columns'
import { cn } from '@/lib/utils'
import { CoverThumb } from './chart-cover'
import { ENTRY_STATUS_LABEL, entryTone } from './chart-utils'
import type { ChartEntry } from './types'

type Columns = ReturnType<typeof useResizableColumns>

const STATUS_OPTIONS = [
  { value: 'all', label: '全部' },
  { value: 'new', label: '未入库' },
  { value: 'pending', label: '待确认' },
  { value: 'queued', label: '解析中' },
  { value: 'added', label: '已入库' },
  { value: 'downloading', label: '下载中' },
  { value: 'downloaded', label: '已下载' },
  { value: 'download_failed', label: '下载失败' },
  { value: 'ignored', label: '已忽略' },
  { value: 'deleted', label: '已删除' },
  { value: 'recycled', label: '回收站' },
] as const

export function ChartEntries({
  entries,
  total,
  snapshotTotal,
  pages,
  page,
  pageSize,
  entryFilter,
  entryStatus,
  statusCounts,
  columns,
  onPage,
  onPageSize,
  onEntryFilter,
  onDetail,
  onAddInbox,
  onIngest,
  onIgnore,
  onOpenLibrary,
}: {
  entries: ChartEntry[]
  total: number
  snapshotTotal: number
  pages: number
  page: number
  pageSize: number
  entryFilter: string
  entryStatus: Record<string, string>
  statusCounts: Record<string, number>
  columns: Columns
  onPage: (page: number) => void
  onPageSize: (size: number) => void
  onEntryFilter: (filter: string) => void
  onDetail: (entry: ChartEntry) => void
  onAddInbox: (entry: ChartEntry) => void
  onIngest: (entry: ChartEntry) => void
  onIgnore: (entry: ChartEntry) => void
  onOpenLibrary: (entry: ChartEntry) => void
}) {
  const known = Object.values(statusCounts).reduce((sum, n) => sum + n, 0)
  const newCount = Math.max(0, snapshotTotal - known)
  const ignoredCount = statusCounts.ignored || 0
  const allCount = Math.max(0, snapshotTotal - ignoredCount)
  const countFor = (value: string) => {
    if (value === 'all') return allCount
    if (value === 'new') return newCount
    return statusCounts[value] || 0
  }
  return (
    <>
      <div className="flex flex-wrap items-center gap-1.5 border-b border-border px-4 py-2">
        {STATUS_OPTIONS.map(option => (
          <button
            key={option.value}
            type="button"
            onClick={() => onEntryFilter(option.value)}
            className={cn(
              'inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-meta transition-colors',
              entryFilter === option.value
                ? 'border-primary bg-primary-soft font-medium text-primary'
                : 'border-border text-muted hover:bg-surface-2',
            )}
          >
            {option.label}
            <span className="tabular-nums opacity-65">{countFor(option.value)}</span>
          </button>
        ))}
        {entryFilter !== 'ignored' && ignoredCount > 0 ? (
          <span className="ml-auto text-meta text-subtle">
            已隐藏 {ignoredCount} 条已忽略
            <button type="button" className="ml-1 text-primary hover:underline" onClick={() => onEntryFilter('ignored')}>
              查看
            </button>
          </span>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        <table
          className="w-full table-fixed text-left text-caption"
          style={{ minWidth: Object.values(columns.widths).reduce((sum, width) => sum + width, 0) + 160 }}
        >
          <colgroup>
            <col style={{ width: columns.widths.rank }} />
            <col style={{ width: columns.widths.cover }} />
            <col />
            <col style={{ width: columns.widths.token }} />
            <col style={{ width: columns.widths.score }} />
            <col style={{ width: columns.widths.status }} />
            <col style={{ width: columns.widths.actions }} />
          </colgroup>
          <thead className="sticky top-0 z-10 bg-surface text-meta uppercase tracking-[.8px] text-subtle">
            <tr>
              <th className="relative border-r border-border px-3 py-2.5">
                #
                <ColumnResizeHandle
                  label="排名"
                  active={columns.resizing === 'rank'}
                  onResize={event => columns.startResize('rank', event)}
                  onReset={() => columns.resetColumn('rank')}
                />
              </th>
              <th className="relative border-r border-border px-2 py-2.5">
                封面
                <ColumnResizeHandle
                  label="封面"
                  active={columns.resizing === 'cover'}
                  onResize={event => columns.startResize('cover', event)}
                  onReset={() => columns.resetColumn('cover')}
                />
              </th>
              <th className="border-r border-border px-2 py-2.5">标题</th>
              <th className="relative border-r border-border px-2 py-2.5">
                token
                <ColumnResizeHandle
                  label="token"
                  active={columns.resizing === 'token'}
                  onResize={event => columns.startResize('token', event)}
                  onReset={() => columns.resetColumn('token')}
                />
              </th>
              <th className="relative border-r border-border px-2 py-2.5 text-right">
                热度
                <ColumnResizeHandle
                  label="热度"
                  active={columns.resizing === 'score'}
                  onResize={event => columns.startResize('score', event)}
                  onReset={() => columns.resetColumn('score')}
                />
              </th>
              <th className="relative border-r border-border px-2 py-2.5">
                入库状态
                <ColumnResizeHandle
                  label="入库状态"
                  active={columns.resizing === 'status'}
                  onResize={event => columns.startResize('status', event)}
                  onReset={() => columns.resetColumn('status')}
                />
              </th>
              <th className="relative px-3 py-2.5">
                <ColumnResizeHandle
                  label="操作"
                  active={columns.resizing === 'actions'}
                  onResize={event => columns.startResize('actions', event)}
                  onReset={() => columns.resetColumn('actions')}
                />
              </th>
            </tr>
          </thead>
          <tbody>
            {entries.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-3 py-10 text-center text-caption text-subtle">
                  没有符合筛选的条目
                </td>
              </tr>
            ) : entries.map(e => (
              <tr key={`${e.rank}-${e.token}`} className="border-t border-border transition-colors hover:bg-surface-2">
                <td className="px-3 py-2.5 tabular-nums text-subtle">{e.rank}</td>
                <td className="px-2 py-2">
                  <button
                    type="button"
                    onClick={() => onDetail(e)}
                    className="block w-full cursor-zoom-in"
                    title="预览条目"
                    aria-label={`预览 ${e.title || e.token}`}
                  >
                    <CoverThumb url={e.coverUrl} title={e.title} token={e.token} pageUrl={e.pageUrl} />
                  </button>
                </td>
                <td className="max-w-0 truncate px-2 py-2.5">
                  <button type="button" className="max-w-full truncate text-left hover:underline" onClick={() => onDetail(e)}>
                    {e.title || e.token}
                  </button>
                </td>
                <td className="truncate px-2 py-2.5 font-mono text-meta text-muted">
                  {e.token}
                </td>
                <td className="px-2 py-2.5 text-right tabular-nums text-muted">
                  {e.score ? Math.round(e.score).toLocaleString() : '—'}
                </td>
                <td className="px-2 py-2.5">
                  {entryStatus[e.token] ? (
                    <Badge tone={entryTone(entryStatus[e.token])}>
                      {ENTRY_STATUS_LABEL[entryStatus[e.token]] || entryStatus[e.token]}
                    </Badge>
                  ) : (
                    <Badge tone="muted">未入库</Badge>
                  )}
                </td>
                <td className="px-3 py-2.5 text-right">
                  {e.pageUrl ? (
                    <Button size="icon-sm" variant="ghost" asChild title="打开原页面">
                      <a href={e.pageUrl} target="_blank" rel="noreferrer" aria-label={`打开 ${e.title || e.token} 的原页面`}>
                        <ExternalLink className="size-3.5" />
                      </a>
                    </Button>
                  ) : null}
                  <Button size="icon-sm" variant="ghost" title="查看详情" onClick={() => onDetail(e)}>
                    <Eye className="size-3.5" />
                  </Button>
                  {['downloaded', 'added', 'download_failed', 'downloading'].includes(entryStatus[e.token] || '') ? (
                    <Button size="icon-sm" variant="ghost" title="在媒体库打开" onClick={() => onOpenLibrary(e)}>
                      <Library className="size-3.5" />
                    </Button>
                  ) : null}
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    title={
                      entryStatus[e.token] === 'downloaded'
                        ? '已下载'
                        : entryStatus[e.token] === 'pending' || entryStatus[e.token] === 'queued'
                          ? '已在采集箱'
                          : '入库并下载'
                    }
                    disabled={['downloaded', 'downloading', 'pending', 'queued', 'recycled', 'deleted', 'ignored'].includes(entryStatus[e.token] || '')}
                    onClick={() => onIngest(e)}
                  >
                    <Download className="size-3.5" />
                  </Button>
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    title={entryStatus[e.token] === 'pending' || entryStatus[e.token] === 'queued' ? '已在采集箱' : '仅加入采集箱'}
                    disabled={['added', 'downloaded', 'downloading', 'download_failed', 'pending', 'queued', 'recycled', 'deleted', 'ignored'].includes(entryStatus[e.token] || '')}
                    onClick={() => onAddInbox(e)}
                  >
                    <Inbox className="size-3.5" />
                  </Button>
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    title={entryStatus[e.token] === 'ignored' ? '取消忽略' : '忽略'}
                    aria-label={entryStatus[e.token] === 'ignored' ? '取消忽略' : '忽略'}
                    disabled={['added', 'downloaded', 'downloading', 'recycled', 'deleted'].includes(entryStatus[e.token] || '')}
                    onClick={() => onIgnore(e)}
                  >
                    <ShieldCheck className="size-3.5" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border px-4 py-2.5 text-meta text-muted">
        <span>共 {total} 条 · 第 {page + 1}/{pages} 页</span>
        <div className="flex flex-wrap items-center gap-1">
          <Button
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-meta text-subtle"
            onClick={columns.reset}
            title="重置列宽"
          >
            <RotateCcw className="mr-1 size-3" /> 列宽
          </Button>
          <span className="mr-1 text-meta text-subtle">每页</span>
          <Select
            aria-label="每页条数"
            value={String(pageSize)}
            onValueChange={value => onPageSize(Number(value))}
            options={[20, 50, 100].map(value => ({ value: String(value), label: `${value} 条` }))}
            className="h-7 w-[74px]"
          />
          <Button size="sm" variant="ghost" disabled={page <= 0} onClick={() => onPage(page - 1)}>
            <ChevronLeft className="size-3.5" />
          </Button>
          <Button size="sm" variant="ghost" disabled={page + 1 >= pages} onClick={() => onPage(page + 1)}>
            <ChevronRight className="size-3.5" />
          </Button>
        </div>
      </div>
    </>
  )
}
