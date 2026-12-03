import * as React from 'react'
import { useNavigate } from 'react-router-dom'
import { Clock3, MoreHorizontal, Play, Search, Trash2 } from 'lucide-react'
import { useAppState } from '@/features/use-app-state'
import { confirmAction } from '@/store/confirm'
import { post } from '@/lib/api'
import { toast } from 'sonner'
import { usePreview } from '@/features/preview/preview-provider'
import { rowTitle } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { IconButton } from '@/components/ui/icon-button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SearchField } from '@/components/layout/toolbar'
import { EmptyState, ErrorState } from '@/components/layout/state'
import { MediaTable, MediaTableCover, MediaTableGroup, MediaTableRow } from '@/components/layout/media-table'
import type { Row } from '@/types'
import { HISTORY_RETENTION_DAYS, withinHistoryWindow } from './history-window'

type HistoryGroup = {
  date: string
  rows: Row[]
}

export function HistoryPage() {
  const { data, refetch, error, isFetching } = useAppState(15_000)
  const navigate = useNavigate()
  const preview = usePreview()
  const [query, setQuery] = React.useState('')

  const played = React.useMemo(() => {
    const needle = query.trim().toLowerCase()
    return (data?.rows || [])
      .filter(row => row.status !== 'recycled' && row.last_play)
      .filter(row => withinHistoryWindow(row.last_play))
      .filter(row => !needle || `${row.title} ${row.token} ${row.source}`.toLowerCase().includes(needle))
      .sort((a, b) => (b.last_play || '').localeCompare(a.last_play || ''))
  }, [data?.rows, query])

  const groups = React.useMemo<HistoryGroup[]>(() => {
    const map = new Map<string, Row[]>()
    for (const row of played) {
      const date = (row.last_play || '').slice(0, 10) || '未知日期'
      if (!map.has(date)) map.set(date, [])
      map.get(date)!.push(row)
    }
    return [...map.entries()].map(([date, rows]) => ({ date, rows }))
  }, [played])

  const totalPlays = played.reduce((sum, row) => sum + (Number(row.play_count) || 0), 0)

  const clearHistory = async () => {
    if (!played.length) return
    if (!(await confirmAction({
      title: '清空浏览历史',
      description: '只清空播放时间和次数，不删除台账、文件或收藏。',
      confirmText: '清空历史',
      danger: true,
    }))) return
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/history/clear', {})
      if (!result.ok) throw new Error(result.error || '清空失败')
      for (const row of played) {
        try {
          localStorage.removeItem(`pektino.resume.${row.token}`)
        } catch {}
      }
      toast.success('浏览历史已清空')
      await refetch()
    } catch (historyError) {
      toast.error((historyError as Error).message)
    }
  }

  if (error) {
    return (
      <Page>
        <PageHeader title="浏览历史" />
        <PageBody>
          <ErrorState title="浏览历史加载失败" error={error} onRetry={() => void refetch()} busy={isFetching} />
        </PageBody>
      </Page>
    )
  }

  return (
    <Page>
      <PageHeader
        title="浏览历史"
        meta={<><span>{played.length} 条记录</span><span>·</span><span>累计 {totalPlays} 次</span><span>·</span><span>最近 {HISTORY_RETENTION_DAYS} 天</span></>}
        actions={
          <>
            <Button size="sm" variant="outline" onClick={() => navigate('/')}>
              <Clock3 className="size-3.5" /> 去媒体库
            </Button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" aria-label="更多历史操作">
                  <MoreHorizontal className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem disabled={!played.length} onSelect={() => void clearHistory()} className="text-danger">
                  <Trash2 className="size-3.5" /> 清空历史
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
          placeholder="搜索标题 / token / 来源"
          ariaLabel="搜索浏览历史"
        />
      </PageToolbar>

      <PageBody>
        {groups.length ? (
          <MediaTable
            head={
              <>
                <th className="px-2 py-2 font-medium">封面</th>
                <th className="px-2 py-2 font-medium">条目</th>
                <th className="px-2 py-2 font-medium">最近播放</th>
                <th className="px-2 py-2 text-right font-medium">操作</th>
              </>
            }
          >
            {groups.map(group => (
              <MediaTableGroup key={group.date} date={group.date} count={`${group.rows.length} 条`}>
                {group.rows.map(row => (
                  <MediaTableRow
                    key={row.token}
                    onOpen={() => preview.open(played, row.token, { autoplay: true, source: 'history' })}
                    cover={<MediaTableCover token={row.token} cover={row.cover} alt={rowTitle(row)} />}
                    title={rowTitle(row)}
                    meta={
                      <>
                        <span>{row.source || row.site || '未知来源'}</span>
                        {row.duration ? <span>· {row.duration}</span> : null}
                        {row.res ? <span>· {row.res}</span> : null}
                        <span className="text-primary">· 播放 {row.play_count || 0} 次</span>
                      </>
                    }
                    aside={
                      <div className="tabular-nums">
                        <div>{row.last_play || '—'}</div>
                        <div className="mt-0.5">{row.file_name ? '本地文件' : '未下载'}</div>
                      </div>
                    }
                    actions={
                      <IconButton
                        label="继续播放"
                        size="sm"
                        onClick={() => preview.open(played, row.token, { autoplay: true, source: 'history' })}
                      >
                        <Play className="size-3.5" />
                      </IconButton>
                    }
                  />
                ))}
              </MediaTableGroup>
            ))}
          </MediaTable>
        ) : (
          <EmptyState
            icon={query ? Search : Clock3}
            title={query ? '没有匹配的历史' : '还没有浏览记录'}
            description="在媒体库打开并播放视频后，这里会自动出现。"
            action={<Button size="sm" variant="outline" onClick={() => navigate('/')}>去媒体库</Button>}
          />
        )}
      </PageBody>
    </Page>
  )
}
