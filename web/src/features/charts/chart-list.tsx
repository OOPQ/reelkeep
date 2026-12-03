import * as ContextMenuPrimitive from '@radix-ui/react-context-menu'
import { BarChart3, ExternalLink, RotateCcw, Star, Trash2 } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import { kindLabel, statusLabel, statusTone } from './chart-utils'
import type { ChartInfo } from './types'

export type ChartGroup = { id: string; name: string; items: ChartInfo[] }

const menuItemClass =
  'relative flex h-8 cursor-pointer select-none items-center gap-2 rounded-md px-2.5 text-caption text-muted outline-none data-[highlighted]:bg-surface-3 data-[highlighted]:text-foreground'

export function ChartList({
  groups,
  total,
  filtered,
  loading,
  activeId,
  pendingByChart,
  sourceName,
  favoriteBusy,
  onSelect,
  onToggleFavorite,
  onRestore,
  onPurge,
  onDelete,
}: {
  groups: ChartGroup[]
  total: number
  filtered: number
  loading: boolean
  activeId: string
  pendingByChart: Record<string, number>
  sourceName: (info: ChartInfo) => string
  favoriteBusy: string
  onSelect: (id: string) => void
  onToggleFavorite: (id: string, value: boolean) => void
  onRestore: (id: string) => void
  onPurge: (id: string) => void
  onDelete: (id: string) => void
}) {
  return (
    <Card className="flex h-[70vh] min-h-[520px] flex-col overflow-hidden xl:h-full xl:min-h-0">
      <div className="flex items-center justify-between gap-3 border-b border-border px-4 py-3">
        <div className="min-w-0">
          <div className="flex items-baseline gap-2">
            <span className="text-title-sm font-semibold">榜单</span>
            <span className="text-meta tabular-nums text-subtle">
              {filtered} / {total}
            </span>
          </div>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-2 py-2">
        {loading ? (
          <div className="space-y-2 p-2">
            <Skeleton className="h-14 rounded-xl" />
            <Skeleton className="h-14 rounded-xl" />
            <Skeleton className="h-14 rounded-xl" />
          </div>
        ) : filtered === 0 ? (
          <div className="px-4 py-10 text-center text-meta text-subtle">
            没有可显示的榜单
          </div>
        ) : (
          groups.map(group => (
            <section key={group.id} className="mb-1">
              <div className="flex items-center justify-between px-2.5 py-2 text-meta text-subtle">
                <span className="truncate font-medium tracking-[.4px]">{group.name}</span>
                <span className="tabular-nums">{group.items.length}</span>
              </div>
              {group.items.map(info => {
                const active = info.chart.id === activeId
                const pending = pendingByChart[info.chart.id] || 0
                const deleted = !!info.chart.deleted
                return (
                  <ContextMenuPrimitive.Root key={info.chart.id}>
                    <ContextMenuPrimitive.Trigger asChild>
                      <div
                        className={cn(
                          'mb-0.5 flex items-center gap-2 rounded-xl border px-2.5 py-2.5 transition-colors',
                          active
                            ? 'border-primary-soft-border bg-primary-soft'
                            : 'border-transparent hover:bg-surface-2',
                        )}
                      >
                    <button type="button" onClick={() => onSelect(info.chart.id)} className="min-w-0 flex-1 text-left">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-body font-medium text-foreground">
                          {info.chart.name}
                        </span>
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-meta text-subtle">
                        <span>{sourceName(info)}</span>
                        <span>·</span>
                        <span>{kindLabel(info.chart.kind)}</span>
                        {info.latest ? (
                          <>
                            <span>·</span>
                            <span>{info.latest.total} 条</span>
                          </>
                        ) : null}
                        {pending > 0 && !deleted ? <span className="text-primary">· 采集箱 {pending}</span> : null}
                      </div>
                    </button>
                    <div className="flex shrink-0 items-center gap-1.5">
                      {info.pageUrl && !deleted ? (
                        <a
                          href={info.pageUrl}
                          target="_blank"
                          rel="noreferrer"
                          title="打开榜单页面"
                          aria-label={`打开榜单 ${info.chart.name} 的页面`}
                          className="grid size-6 place-items-center rounded-md text-subtle transition-colors hover:bg-surface-3 hover:text-primary"
                        >
                          <ExternalLink className="size-3.5" />
                        </a>
                      ) : null}
                      {deleted ? (
                        <>
                          <Badge tone="bad">已删除</Badge>
                          <button
                            type="button"
                            title="恢复榜单"
                            aria-label={`恢复 ${info.chart.name}`}
                            onClick={() => onRestore(info.chart.id)}
                            className="grid size-6 place-items-center rounded-md text-subtle transition-colors hover:bg-surface-3 hover:text-success"
                          >
                            <RotateCcw className="size-3.5" />
                          </button>
                          <button
                            type="button"
                            title="彻底删除"
                            aria-label={`彻底删除 ${info.chart.name}`}
                            onClick={() => onPurge(info.chart.id)}
                            className="grid size-6 place-items-center rounded-md text-danger transition-colors hover:bg-surface-3"
                          >
                            <Trash2 className="size-3.5" />
                          </button>
                        </>
                      ) : (
                        <>
                          <Badge tone={statusTone(info)}>{statusLabel(info)}</Badge>
                          <button
                            type="button"
                            title={info.chart.favorite ? '取消收藏' : '收藏榜单'}
                            aria-label={info.chart.favorite ? `取消收藏 ${info.chart.name}` : `收藏 ${info.chart.name}`}
                            disabled={favoriteBusy === info.chart.id}
                            onClick={() => onToggleFavorite(info.chart.id, !info.chart.favorite)}
                            className={cn(
                              'grid size-6 place-items-center rounded-md transition-colors hover:bg-surface-3 disabled:opacity-40',
                              info.chart.favorite ? 'text-warning' : 'text-subtle',
                            )}
                          >
                            <Star className={cn('size-3.5', info.chart.favorite && 'fill-current')} />
                          </button>
                        </>
                      )}
                    </div>
                      </div>
                    </ContextMenuPrimitive.Trigger>
                    <ContextMenuPrimitive.Portal>
                      <ContextMenuPrimitive.Content className="ui-popover min-w-[180px] p-1" style={{ zIndex: 45 }}>
                        <ContextMenuPrimitive.Item className={menuItemClass} onSelect={() => onSelect(info.chart.id)}>
                          <BarChart3 className="size-3.5" /> 查看榜单
                        </ContextMenuPrimitive.Item>
                        {deleted ? (
                          <>
                            <ContextMenuPrimitive.Item className={menuItemClass} onSelect={() => onRestore(info.chart.id)}>
                              <RotateCcw className="size-3.5" /> 恢复
                            </ContextMenuPrimitive.Item>
                            <ContextMenuPrimitive.Item className={cn(menuItemClass, 'text-danger')} onSelect={() => onPurge(info.chart.id)}>
                              <Trash2 className="size-3.5" /> 彻底删除
                            </ContextMenuPrimitive.Item>
                          </>
                        ) : (
                          <>
                            <ContextMenuPrimitive.Item className={menuItemClass} onSelect={() => onToggleFavorite(info.chart.id, !info.chart.favorite)}>
                              <Star className={cn('size-3.5', info.chart.favorite && 'fill-current text-warning')} />
                              {info.chart.favorite ? '取消收藏' : '收藏'}
                            </ContextMenuPrimitive.Item>
                            {info.pageUrl ? (
                              <ContextMenuPrimitive.Item className={menuItemClass} onSelect={() => window.open(info.pageUrl, '_blank', 'noopener')}>
                                <ExternalLink className="size-3.5" /> 打开原网页
                              </ContextMenuPrimitive.Item>
                            ) : null}
                            <ContextMenuPrimitive.Separator className="my-1 h-px bg-[color:var(--border)]" />
                            <ContextMenuPrimitive.Item className={cn(menuItemClass, 'text-danger')} onSelect={() => onDelete(info.chart.id)}>
                              <Trash2 className="size-3.5" /> 移到已删除
                            </ContextMenuPrimitive.Item>
                          </>
                        )}
                      </ContextMenuPrimitive.Content>
                    </ContextMenuPrimitive.Portal>
                  </ContextMenuPrimitive.Root>
                )
              })}
            </section>
          ))
        )}
      </div>
    </Card>
  )
}
