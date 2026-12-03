import * as React from 'react'
import { BarChart3, Plus, RotateCcw, SlidersHorizontal, Star, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select } from '@/components/ui/select'
import { SearchField, SegmentedControl } from '@/components/layout/toolbar'
import type { ChartFilters, ChartTab } from './chart-views'

export function ChartFilters({
  tab,
  chartsCount,
  favoriteCount,
  deletedCount,
  filters,
  hasFilters,
  advancedFilterCount,
  sourceOptions,
  onTabChange,
  onPatch,
  onReset,
  onAddChart,
}: {
  tab: ChartTab
  chartsCount: number
  favoriteCount: number
  deletedCount: number
  filters: ChartFilters
  hasFilters: boolean
  advancedFilterCount: number
  sourceOptions: Array<{ value: string; label: string }>
  onTabChange: (tab: ChartTab) => void
  onPatch: (patch: Partial<ChartFilters>) => void
  onReset: () => void
  onAddChart: () => void
}) {
  const [filterOpen, setFilterOpen] = React.useState(false)

  return (
    <div className="flex flex-wrap items-center gap-2">
      <SegmentedControl
        value={tab}
        items={[
          { value: 'favorites' as const, label: '收藏', count: favoriteCount, icon: Star, tone: 'warning' as const },
          { value: 'all' as const, label: '全部', count: chartsCount, icon: BarChart3 },
          { value: 'deleted' as const, label: '已删除', count: deletedCount, icon: Trash2, tone: 'danger' as const },
        ]}
        onChange={onTabChange}
        ariaLabel="榜单标签"
      />

      <div className="ml-auto flex min-w-0 flex-wrap items-center gap-1.5">
        <SearchField
          value={filters.q}
          onValueChange={value => onPatch({ q: value })}
          placeholder="搜索榜单名称、来源或 ID"
          ariaLabel="搜索榜单"
          className="w-[240px] flex-none"
          inputClassName="h-7 text-meta"
        />
        <Select
          aria-label="按来源筛选"
          value={filters.source}
          onValueChange={value => onPatch({ source: value })}
          options={sourceOptions}
          className="w-[170px]"
          uiSize="sm"
        />
        <Popover open={filterOpen} onOpenChange={setFilterOpen}>
          <PopoverTrigger asChild>
            <Button size="sm" variant="outline" className={advancedFilterCount > 0 ? 'border-primary-soft-border text-primary' : undefined}>
              <SlidersHorizontal className="size-3.5" />
              筛选
              {advancedFilterCount ? (
                <span className="ml-0.5 grid min-w-4 place-items-center rounded-full bg-primary px-1 text-meta font-semibold text-on-primary">
                  {advancedFilterCount}
                </span>
              ) : null}
            </Button>
          </PopoverTrigger>
          <PopoverContent align="end" className="w-[330px] p-3">
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <div className="text-caption font-medium">更多筛选</div>
                {advancedFilterCount ? (
                  <button
                    type="button"
                    className="text-meta text-primary hover:underline"
                    onClick={() => onPatch({ snapshot: 'all', pending: 'all', kind: 'all' })}
                  >
                    清空高级筛选
                  </button>
                ) : null}
              </div>
              <div className="grid grid-cols-2 gap-x-2 gap-y-3">
                <div className="space-y-1">
                  <div className="ui-field-label">快照状态</div>
                  <Select
                    aria-label="按快照状态筛选"
                    value={filters.snapshot}
                    onValueChange={value => onPatch({ snapshot: value as ChartFilters['snapshot'] })}
                    options={[
                      { value: 'all', label: '全部快照' },
                      { value: 'ok', label: '已抓取' },
                      { value: 'failed', label: '抓取失败' },
                      { value: 'never', label: '未抓取' },
                    ]}
                    className="w-full"
                    uiSize="sm"
                  />
                </div>
                <div className="space-y-1">
                  <div className="ui-field-label">采集箱</div>
                  <Select
                    aria-label="按采集箱筛选"
                    value={filters.pending}
                    onValueChange={value => onPatch({ pending: value as ChartFilters['pending'] })}
                    options={[
                      { value: 'all', label: '全部状态' },
                      { value: 'has', label: '采集箱有记录' },
                    ]}
                    className="w-full"
                    uiSize="sm"
                  />
                </div>
                <div className="space-y-1">
                  <div className="ui-field-label">榜单类型</div>
                  <Select
                    aria-label="按榜单类型筛选"
                    value={filters.kind}
                    onValueChange={value => onPatch({ kind: value as ChartFilters['kind'] })}
                    options={[
                      { value: 'all', label: '全部类型' },
                      { value: 'numeric', label: '数字排名' },
                      { value: 'latest', label: '最新列表' },
                    ]}
                    className="w-full"
                    uiSize="sm"
                  />
                </div>
              </div>
            </div>
          </PopoverContent>
        </Popover>
        {hasFilters ? (
          <Button size="sm" variant="ghost" onClick={onReset}>
            <RotateCcw className="size-3.5" /> 重置
          </Button>
        ) : null}
        <Button size="sm" onClick={onAddChart}>
          <Plus className="size-3.5" /> 添加榜单
        </Button>
      </div>
    </div>
  )
}
