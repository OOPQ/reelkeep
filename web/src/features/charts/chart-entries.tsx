import { ChevronLeft, ChevronRight, ExternalLink, Eye, Inbox, RotateCcw } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Select } from '@/components/ui/select'
import { ColumnResizeHandle, type useResizableColumns } from '@/lib/resizable-columns'
import { CoverThumb } from './chart-cover'
import { ENTRY_STATUS_LABEL, entryTone } from './chart-utils'
import type { ChartEntry } from './types'

type Columns = ReturnType<typeof useResizableColumns>

const STATUS_OPTIONS = [
  { value: 'all', label: '全部状态' },
  { value: 'new', label: '未入库' },
  { value: 'pending', label: '待入库' },
  { value: 'queued', label: '解析中' },
  { value: 'added', label: '已入库' },
  { value: 'recycled', label: '回收站' },
  { value: 'deleted', label: '已删除' },
  { value: 'ignored', label: '已忽略' },
  { value: 'failed', label: '失败' },
]

export function ChartEntries({
  entries,
  total,
  page,
  pages,
  pageSize,
  entryFilter,
  entryStatus,
  columns,
  onPage,
  onPageSize,
  onEntryFilter,
  onDetail,
  onAddInbox,
}: {
  entries: ChartEntry[]
  total: number
  page: number
  pages: number
  pageSize: number
  entryFilter: string
  entryStatus: Record<string, string>
  columns: Columns
  onPage: (page: number) => void
  onPageSize: (size: number) => void
  onEntryFilter: (filter: string) => void
  onDetail: (entry: ChartEntry) => void
  onAddInbox: (entry: ChartEntry) => void
}) {
  return (
    <>
      <div className="min-h-0 flex-1 overflow-auto">
        <table
          className="w-full table-fixed text-left text-[11px]"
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
          <thead className="sticky top-0 z-10 bg-[color:var(--surface)] text-[9px] uppercase tracking-[.8px] text-[color:var(--subtle)]">
            <tr>
              <th className="relative border-r border-[color:var(--border)] px-3 py-2.5">
                #
                <ColumnResizeHandle
                  label="排名"
                  active={columns.resizing === 'rank'}
                  onResize={event => columns.startResize('rank', event)}
                  onReset={() => columns.resetColumn('rank')}
                />
              </th>
              <th className="relative border-r border-[color:var(--border)] px-2 py-2.5">
                封面
                <ColumnResizeHandle
                  label="封面"
                  active={columns.resizing === 'cover'}
                  onResize={event => columns.startResize('cover', event)}
                  onReset={() => columns.resetColumn('cover')}
                />
              </th>
              <th className="border-r border-[color:var(--border)] px-2 py-2.5">标题</th>
              <th className="relative border-r border-[color:var(--border)] px-2 py-2.5">
                token
                <ColumnResizeHandle
                  label="token"
                  active={columns.resizing === 'token'}
                  onResize={event => columns.startResize('token', event)}
                  onReset={() => columns.resetColumn('token')}
                />
              </th>
              <th className="relative border-r border-[color:var(--border)] px-2 py-2.5 text-right">
                热度
                <ColumnResizeHandle
                  label="热度"
                  active={columns.resizing === 'score'}
                  onResize={event => columns.startResize('score', event)}
                  onReset={() => columns.resetColumn('score')}
                />
              </th>
              <th className="relative border-r border-[color:var(--border)] px-2 py-2.5">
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
                <td colSpan={7} className="px-3 py-10 text-center text-[11px] text-[color:var(--subtle)]">
                  没有符合筛选的条目
                </td>
              </tr>
            ) : entries.map(e => (
              <tr key={`${e.rank}-${e.token}`} className="border-t border-[color:var(--border)] transition-colors hover:bg-[color:var(--surface-2)]">
                <td className="px-3 py-2.5 tabular-nums text-[color:var(--subtle)]">{e.rank}</td>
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
                <td className="truncate px-2 py-2.5 font-mono text-[10px] text-[color:var(--muted)]">
                  {e.token}
                </td>
                <td className="px-2 py-2.5 text-right tabular-nums text-[color:var(--muted)]">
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
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    title={
                      entryStatus[e.token] === 'added'
                        ? '已入库'
                        : entryStatus[e.token] === 'pending' || entryStatus[e.token] === 'queued'
                          ? '已在待入库'
                          : '加入待入库'
                    }
                    disabled={['added', 'pending', 'queued', 'recycled', 'deleted'].includes(entryStatus[e.token] || '')}
                    onClick={() => onAddInbox(e)}
                  >
                    <Inbox className="size-3.5" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[color:var(--border)] px-4 py-2.5 text-[10px] text-[color:var(--muted)]">
        <span>共 {total} 条 · 第 {page + 1}/{pages} 页</span>
        <div className="flex flex-wrap items-center gap-1">
          <span className="mr-1 text-[9px] text-[color:var(--subtle)]">状态</span>
          <Select
            aria-label="按入库状态筛选"
            value={entryFilter}
            onValueChange={onEntryFilter}
            options={STATUS_OPTIONS}
            className="h-7 w-[92px]"
          />
          <Button
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-[9px] text-[color:var(--subtle)]"
            onClick={columns.reset}
            title="重置列宽"
          >
            <RotateCcw className="mr-1 size-3" /> 列宽
          </Button>
          <span className="mr-1 text-[9px] text-[color:var(--subtle)]">每页</span>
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
