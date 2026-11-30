import { BarChart3, ExternalLink, RefreshCw, RotateCcw, Star } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { kindLabel, statusLabel, statusTone } from './chart-utils'
import type { ChartInfo } from './types'

export type ChartGroup = { id: string; name: string; items: ChartInfo[] }

export function ChartList({
  groups,
  total,
  filtered,
  loading,
  hasFilters,
  activeId,
  pendingByChart,
  sourceName,
  favoriteBusy,
  onSelect,
  onToggleFavorite,
  onToggleChart,
  onResetFilters,
  onScrape,
}: {
  groups: ChartGroup[]
  total: number
  filtered: number
  loading: boolean
  hasFilters: boolean
  activeId: string
  pendingByChart: Record<string, number>
  sourceName: (info: ChartInfo) => string
  favoriteBusy: string
  onSelect: (id: string) => void
  onToggleFavorite: (id: string, value: boolean) => void
  onToggleChart: (id: string, value: boolean) => void
  onResetFilters: () => void
  onScrape: () => void
}) {
  return (
    <Card className="flex h-[70vh] min-h-[520px] flex-col overflow-hidden xl:h-full xl:min-h-0">
      <div className="flex items-center justify-between gap-3 border-b border-[color:var(--border)] px-4 py-3">
        <div className="min-w-0">
          <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">CHARTS</div>
          <div className="mt-0.5 flex items-baseline gap-2">
            <span className="text-[15px] font-semibold">榜单</span>
            <span className="text-[10px] tabular-nums text-[color:var(--subtle)]">
              {filtered} / {total}
            </span>
          </div>
        </div>
        <Button size="sm" variant="ghost" onClick={onScrape}>
          <RefreshCw className="mr-1 size-3.5" /> 按来源抓取
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-2 py-2">
        {loading ? (
          <div className="space-y-2 p-2">
            <Skeleton className="h-14 rounded-xl" />
            <Skeleton className="h-14 rounded-xl" />
            <Skeleton className="h-14 rounded-xl" />
          </div>
        ) : filtered === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 px-4 py-16 text-center">
            <BarChart3 className="size-7 text-[color:var(--subtle)]" />
            <div className="text-[12px] text-[color:var(--muted)]">
              {total === 0 ? '还没有可用榜单' : '没有匹配的榜单'}
            </div>
            {hasFilters ? (
              <Button size="sm" variant="outline" onClick={onResetFilters}>
                <RotateCcw className="mr-1 size-3.5" /> 清除筛选
              </Button>
            ) : null}
          </div>
        ) : (
          groups.map(group => (
            <section key={group.id} className="mb-1">
              <div className="flex items-center justify-between px-2.5 py-2 text-[10px] text-[color:var(--subtle)]">
                <span className="truncate font-medium tracking-[.4px]">{group.name}</span>
                <span className="tabular-nums">{group.items.length}</span>
              </div>
              {group.items.map(info => {
                const active = info.chart.id === activeId
                const pending = pendingByChart[info.chart.id] || 0
                return (
                  <div
                    key={info.chart.id}
                    className={cn(
                      'mb-0.5 flex items-center gap-2 rounded-xl border px-2.5 py-2.5 transition-colors',
                      active
                        ? 'border-[color:color-mix(in_srgb,var(--primary)_42%,var(--border))] bg-[color:color-mix(in_srgb,var(--primary)_10%,var(--surface))]'
                        : 'border-transparent hover:bg-[color:var(--surface-2)]',
                    )}
                  >
                    <button type="button" onClick={() => onSelect(info.chart.id)} className="min-w-0 flex-1 text-left">
                      <div className="flex items-center gap-2">
                        <span className={cn('truncate text-[12.5px] font-medium', info.chart.enabled ? 'text-[color:var(--foreground)]' : 'text-[color:var(--subtle)]')}>
                          {info.chart.name}
                        </span>
                        {!info.chart.enabled ? (
                          <span className="shrink-0 rounded-full border border-[color:var(--border)] px-1.5 py-0.5 text-[9px] text-[color:var(--subtle)]">
                            停用
                          </span>
                        ) : null}
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10px] text-[color:var(--subtle)]">
                        {group.id === '__favorites__' ? (
                          <>
                            <span>{sourceName(info)}</span>
                            <span>·</span>
                          </>
                        ) : null}
                        <span>{kindLabel(info.chart.kind)}</span>
                        {info.latest ? (
                          <>
                            <span>·</span>
                            <span>{info.latest.total} 条</span>
                          </>
                        ) : null}
                        {pending > 0 ? <span className="text-[color:var(--primary-2)]">· 待入库 {pending}</span> : null}
                      </div>
                    </button>
                    <div className="flex shrink-0 items-center gap-1.5">
                      {info.pageUrl ? (
                        <a
                          href={info.pageUrl}
                          target="_blank"
                          rel="noreferrer"
                          title="打开榜单页面"
                          aria-label={`打开榜单 ${info.chart.name} 的页面`}
                          className="grid size-6 place-items-center rounded-md text-[color:var(--subtle)] transition-colors hover:bg-[color:var(--surface-3)] hover:text-[color:var(--primary-2)]"
                        >
                          <ExternalLink className="size-3.5" />
                        </a>
                      ) : null}
                      <Badge tone={statusTone(info)}>{statusLabel(info)}</Badge>
                      <button
                        type="button"
                        title={info.chart.favorite ? '取消收藏' : '收藏榜单'}
                        aria-label={info.chart.favorite ? `取消收藏 ${info.chart.name}` : `收藏 ${info.chart.name}`}
                        disabled={favoriteBusy === info.chart.id}
                        onClick={() => onToggleFavorite(info.chart.id, !info.chart.favorite)}
                        className={cn(
                          'grid size-6 place-items-center rounded-md transition-colors hover:bg-[color:var(--surface-3)] disabled:opacity-40',
                          info.chart.favorite ? 'text-[color:var(--warning)]' : 'text-[color:var(--subtle)]',
                        )}
                      >
                        <Star className={cn('size-3.5', info.chart.favorite && 'fill-current')} />
                      </button>
                      <Switch
                        checked={info.chart.enabled}
                        onCheckedChange={v => onToggleChart(info.chart.id, v === true)}
                        aria-label={`启用榜单 ${info.chart.name}`}
                      />
                    </div>
                  </div>
                )
              })}
            </section>
          ))
        )}
      </div>
    </Card>
  )
}
