import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { MoreHorizontal, RefreshCw, Search, Trash2, Undo2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAppState } from '@/features/use-app-state'
import { confirmAction } from '@/store/confirm'
import { post } from '@/lib/api'
import { formatBytes, formatDate, rowTitle } from '@/lib/utils'
import type { Row } from '@/types'
import { Button } from '@/components/ui/button'
import { IconButton } from '@/components/ui/icon-button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { StatusBadge } from '@/components/status-badge'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SearchField } from '@/components/layout/toolbar'
import { EmptyState, ErrorState, PageSkeleton } from '@/components/layout/state'
import { MediaTable, MediaTableCover, MediaTableGroup, MediaTableRow } from '@/components/layout/media-table'

export function BinPage() {
  const qc = useQueryClient()
  const { data, isLoading, refetch, isFetching, error } = useAppState(8_000)
  const [query, setQuery] = React.useState('')
  const [busy, setBusy] = React.useState<string | null>(null)

  const rows = (data?.rows || []).filter(row => row.status === 'recycled')
  const visible = rows.filter(row => {
    const needle = query.trim().toLowerCase()
    return !needle || [row.token, row.title, row.source].join(' ').toLowerCase().includes(needle)
  }).sort((a, b) => (b.recycled_at || '').localeCompare(a.recycled_at || ''))
  const totalBytes = rows.reduce((sum, row) => sum + (Number(row.file_size) || 0), 0)
  const groups = React.useMemo(() => {
    const map = new Map<string, Row[]>()
    for (const row of visible) {
      const raw = row.recycled_at || ''
      const date = raw.slice(0, 10) || '历史记录'
      if (!map.has(date)) map.set(date, [])
      map.get(date)!.push(row)
    }
    return [...map.entries()].sort((a, b) => b[0].localeCompare(a[0]))
  }, [visible])

  const after = () => qc.invalidateQueries({ queryKey: ['state'] })

  const restore = async (tokens: string[]) => {
    setBusy(tokens[0] || 'restore')
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/restore', { tokens })
      if (!result.ok) throw new Error(result.error || '恢复失败')
      toast.success(`已恢复 ${tokens.length} 条`)
      after()
    } catch (restoreError) {
      toast.error((restoreError as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const purge = async (tokens: string[], one?: Row) => {
    const label = one ? `「${rowTitle(one)}」` : `${tokens.length} 条`
    if (!(await confirmAction({
      title: '彻底删除',
      description: `彻底删除 ${label}？会同时删除本地文件，无法撤销。`,
      confirmText: '彻底删除',
      danger: true,
    }))) return
    setBusy(tokens[0] || 'purge')
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/delete', { tokens, purge: true, permanent: true })
      if (!result.ok) throw new Error(result.error || '删除失败')
      toast.success(`已彻底删除 ${tokens.length} 条`)
      after()
    } catch (purgeError) {
      toast.error((purgeError as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const clearAll = async () => {
    if (!rows.length) return
    if (!(await confirmAction({
      title: '清空回收站',
      description: `彻底删除回收站里的 ${rows.length} 条？会同时删除本地文件，无法撤销。`,
      confirmText: '清空回收站',
      danger: true,
    }))) return
    setBusy('all')
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/delete', {
        tokens: rows.map(row => row.token),
        purge: true,
        permanent: true,
      })
      if (!result.ok) throw new Error(result.error || '清空失败')
      toast.success('回收站已清空')
      after()
    } catch (clearError) {
      toast.error((clearError as Error).message)
    } finally {
      setBusy(null)
    }
  }

  if (isLoading) return <PageSkeleton rows={5} />
  if (error) {
    return (
      <Page>
        <PageHeader title="回收站" />
        <PageBody>
          <ErrorState title="回收站加载失败" error={error} onRetry={() => void refetch()} busy={isFetching} />
        </PageBody>
      </Page>
    )
  }

  return (
    <Page>
      <PageHeader
        title="回收站"
        meta={<><span>{rows.length} 条</span><span>·</span><span>占用 {formatBytes(totalBytes)}</span></>}
        actions={
          <>
            <IconButton label="刷新" size="sm" onClick={() => void refetch()} disabled={isFetching}>
              <RefreshCw className={isFetching ? 'size-4 animate-spin' : 'size-4'} />
            </IconButton>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" aria-label="更多回收站操作">
                  <MoreHorizontal className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  disabled={!rows.length || busy === 'all'}
                  onSelect={() => void clearAll()}
                  className="text-danger"
                >
                  <Trash2 className="size-3.5" /> 清空回收站
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <PageToolbar>
        <SearchField
          value={query}
          onValueChange={setQuery}
          placeholder="过滤 token / 标题 / 来源"
          ariaLabel="搜索回收站"
        />
      </PageToolbar>

      <PageBody>
        {!visible.length ? (
          <EmptyState
            icon={Search}
            title={rows.length ? '没有匹配的条目' : '回收站是空的'}
            description={rows.length ? '换个关键词试试。' : '删除的条目会先进入这里，可以恢复。'}
            action={<Button size="sm" variant="outline" onClick={() => void refetch()}>刷新</Button>}
          />
        ) : (
          <MediaTable
            head={
              <>
                <th className="px-2 py-2 font-medium">封面</th>
                <th className="px-2 py-2 font-medium">条目</th>
                <th className="px-2 py-2 font-medium">移入回收站</th>
                <th className="px-2 py-2 text-right font-medium">操作</th>
              </>
            }
          >
            {groups.map(([date, items]) => (
              <MediaTableGroup
                key={date}
                date={date}
                count={`${items.length} 条`}
                meta={formatBytes(items.reduce((sum, row) => sum + (Number(row.file_size) || 0), 0))}
              >
                {items.map(row => (
                  <MediaTableRow
                    key={row.token}
                    cover={<MediaTableCover token={row.token} cover={row.cover} alt={rowTitle(row)} />}
                    title={rowTitle(row)}
                    badges={<StatusBadge status={row.status} />}
                    meta={
                      <>
                        <span className="ui-mono">{row.token}</span>
                        {row.source ? <span>· {row.source}</span> : null}
                        {row.file_size ? <span>· {formatBytes(row.file_size)}</span> : null}
                      </>
                    }
                    aside={row.recycled_at ? formatDate(row.recycled_at) : '历史记录'}
                    actions={
                      <>
                        <Button size="sm" variant="outline" disabled={busy === row.token} onClick={() => void restore([row.token])}>
                          <Undo2 className="size-3.5" /> 恢复
                        </Button>
                        <IconButton label="彻底删除" size="sm" tone="danger" disabled={busy === row.token} onClick={() => void purge([row.token], row)}>
                          <Trash2 className="size-3.5" />
                        </IconButton>
                      </>
                    }
                  />
                ))}
              </MediaTableGroup>
            ))}
          </MediaTable>
        )}
      </PageBody>
    </Page>
  )
}
