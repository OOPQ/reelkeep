import * as React from 'react'
import { ChevronDown, FileVideo, Link2, Plus, RotateCcw, Search, SlidersHorizontal, Star, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import type { ChartFilters } from './chart-views'

export function ChartFilters({
  filters,
  chartsCount,
  favoriteCount,
  hasFilters,
  advancedFilterCount,
  sourceOptions,
  onPatch,
  onReset,
  onLinkScrape,
  onLocalScrape,
  onAddChart,
}: {
  filters: ChartFilters
  chartsCount: number
  favoriteCount: number
  hasFilters: boolean
  advancedFilterCount: number
  sourceOptions: Array<{ value: string; label: string }>
  onPatch: (patch: Partial<ChartFilters>) => void
  onReset: () => void
  onLinkScrape: () => void
  onLocalScrape: () => void
  onAddChart: () => void
}) {
  const [filterOpen, setFilterOpen] = React.useState(false)
  const [acquireOpen, setAcquireOpen] = React.useState(false)

  return (
    <>
      <div className="flex shrink-0 flex-wrap items-center gap-2">
        <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto pb-0.5">
          <button
            type="button"
            onClick={onReset}
            className={cn(
              'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-[11px] transition-colors',
              !hasFilters
                ? 'border-[color:var(--primary)] bg-[color:var(--primary)] font-medium text-[color:var(--background)]'
                : 'border-[color:var(--border)] text-[color:var(--muted)] hover:bg-[color:var(--surface-2)]',
            )}
          >
            全部榜单
            <span className={cn('tabular-nums', !hasFilters ? 'opacity-70' : 'text-[color:var(--subtle)]')}>
              {chartsCount}
            </span>
          </button>
          <button
            type="button"
            onClick={() => onPatch({ favorites: filters.favorites === 'only' ? 'all' : 'only' })}
            className={cn(
              'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-[11px] transition-colors',
              filters.favorites === 'only'
                ? 'border-[color:var(--warning)] bg-[color:color-mix(in_srgb,var(--warning)_18%,transparent)] font-medium text-[color:var(--warning)]'
                : 'border-[color:var(--border)] text-[color:var(--muted)] hover:bg-[color:var(--surface-2)]',
            )}
          >
            <Star className={cn('size-3.5', filters.favorites === 'only' && 'fill-current')} />
            收藏
            <span className={cn('tabular-nums', filters.favorites === 'only' ? 'opacity-70' : 'text-[color:var(--subtle)]')}>
              {favoriteCount}
            </span>
          </button>
          {hasFilters && filters.favorites !== 'only' ? (
            <span className="shrink-0 rounded-full border border-dashed border-[color:var(--border-strong)] px-2.5 py-1 text-[10px] text-[color:var(--subtle)]">
              筛选已启用
            </span>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Popover open={acquireOpen} onOpenChange={setAcquireOpen}>
            <PopoverTrigger asChild>
              <Button size="sm">
                <Plus className="mr-1.5 size-3.5" /> 获取数据 <ChevronDown className="ml-1 size-3" />
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-[190px] p-1.5">
              <button
                type="button"
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[11px] hover:bg-[color:var(--surface-2)]"
                onClick={() => {
                  setAcquireOpen(false)
                  onLinkScrape()
                }}
              >
                <Link2 className="size-3.5" /> 链接抓取
              </button>
              <button
                type="button"
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[11px] hover:bg-[color:var(--surface-2)]"
                onClick={() => {
                  setAcquireOpen(false)
                  onLocalScrape()
                }}
              >
                <FileVideo className="size-3.5" /> 本地视频
              </button>
            </PopoverContent>
          </Popover>
          <Button size="sm" variant="outline" onClick={onAddChart}>
            <Plus className="mr-1 size-3.5" /> 添加榜单
          </Button>
        </div>
      </div>

      <Card className="shrink-0 p-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-[220px] flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-[color:var(--subtle)]" />
            <Input
              value={filters.q}
              onChange={e => onPatch({ q: e.target.value })}
              placeholder="搜索榜单名称、来源或 ID"
              className="h-9 pl-9 pr-8"
              aria-label="搜索榜单"
            />
            {filters.q ? (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => onPatch({ q: '' })}
                className="absolute right-2 top-1/2 grid size-5 -translate-y-1/2 place-items-center rounded text-[color:var(--subtle)] hover:bg-[color:var(--surface-3)] hover:text-[color:var(--foreground)]"
              >
                <X className="size-3" />
              </button>
            ) : null}
          </div>
          <Select
            aria-label="按来源筛选"
            value={filters.source}
            onValueChange={v => onPatch({ source: v })}
            options={sourceOptions}
            className="h-9 w-[190px]"
          />
          <Popover open={filterOpen} onOpenChange={setFilterOpen}>
            <PopoverTrigger asChild>
              <Button size="sm" variant="outline" className="h-9">
                <SlidersHorizontal className="mr-1.5 size-3.5" />
                筛选
                {advancedFilterCount ? (
                  <span className="ml-1.5 grid min-w-4 place-items-center rounded-full bg-[color:var(--primary)] px-1 text-[9px] font-semibold text-[color:var(--background)]">
                    {advancedFilterCount}
                  </span>
                ) : null}
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-[330px] p-3">
              <div className="space-y-3">
                <div className="flex items-center justify-between">
                  <div className="text-[11px] font-medium">更多筛选</div>
                  {advancedFilterCount ? (
                    <button
                      type="button"
                      className="text-[10px] text-[color:var(--primary-2)] hover:underline"
                      onClick={() => onPatch({ enabled: 'all', snapshot: 'all', pending: 'all', kind: 'all' })}
                    >
                      清空高级筛选
                    </button>
                  ) : null}
                </div>
                <div className="grid grid-cols-2 gap-x-2 gap-y-3">
                  <div className="space-y-1">
                    <div className="text-[10px] text-[color:var(--subtle)]">启用状态</div>
                    <Select
                      aria-label="按启用状态筛选"
                      value={filters.enabled}
                      onValueChange={v => onPatch({ enabled: v as ChartFilters['enabled'] })}
                      options={[
                        { value: 'all', label: '全部状态' },
                        { value: 'enabled', label: '已启用' },
                        { value: 'disabled', label: '已停用' },
                      ]}
                      className="w-full"
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="text-[10px] text-[color:var(--subtle)]">快照状态</div>
                    <Select
                      aria-label="按快照状态筛选"
                      value={filters.snapshot}
                      onValueChange={v => onPatch({ snapshot: v as ChartFilters['snapshot'] })}
                      options={[
                        { value: 'all', label: '全部快照' },
                        { value: 'ok', label: '已抓取' },
                        { value: 'failed', label: '抓取失败' },
                        { value: 'never', label: '未抓取' },
                      ]}
                      className="w-full"
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="text-[10px] text-[color:var(--subtle)]">待入库</div>
                    <Select
                      aria-label="按待入库筛选"
                      value={filters.pending}
                      onValueChange={v => onPatch({ pending: v as ChartFilters['pending'] })}
                      options={[
                        { value: 'all', label: '全部待入库' },
                        { value: 'has', label: '有待入库' },
                      ]}
                      className="w-full"
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="text-[10px] text-[color:var(--subtle)]">榜单类型</div>
                    <Select
                      aria-label="按榜单类型筛选"
                      value={filters.kind}
                      onValueChange={v => onPatch({ kind: v as ChartFilters['kind'] })}
                      options={[
                        { value: 'all', label: '全部类型' },
                        { value: 'numeric', label: '数字排名' },
                        { value: 'latest', label: '最新列表' },
                      ]}
                      className="w-full"
                    />
                  </div>
                </div>
              </div>
            </PopoverContent>
          </Popover>
          {hasFilters ? (
            <Button size="sm" variant="ghost" className="h-9" onClick={onReset}>
              <RotateCcw className="mr-1 size-3.5" /> 重置
            </Button>
          ) : null}
        </div>
      </Card>
    </>
  )
}
