import { RotateCcw } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { FilterButton, SearchField } from '@/components/layout/toolbar'
import type { ChartEntryFacets } from './types'
import {
  entryFacetCount,
  entryFilterCount,
  visibleEntryStatuses,
  type ChartEntryFilters,
} from './chart-entry-filters'

export function ChartEntryFilterBar({
  filters,
  facets,
  total,
  snapshotTotal,
  onChange,
  onReset,
}: {
  filters: ChartEntryFilters
  facets?: ChartEntryFacets
  total: number
  snapshotTotal: number
  onChange: (patch: Partial<ChartEntryFilters>) => void
  onReset: () => void
}) {
  const statuses = visibleEntryStatuses(facets, filters.status)
  const advancedCount = entryFilterCount({ ...filters, status: 'all', q: '' })
  const activeCount = entryFilterCount(filters)
  const ignored = facets?.counts?.ignored || 0

  return (
    <div className="space-y-2 border-b border-border px-4 py-2.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          onClick={() => onChange({ status: 'all' })}
          className={cn(
            'inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-meta transition-colors',
            filters.status === 'all'
              ? 'border-primary bg-primary-soft font-medium text-primary'
              : 'border-border text-muted hover:bg-surface-2',
          )}
        >
          全部
          <span className="tabular-nums opacity-65">{entryFacetCount(facets, 'all')}</span>
        </button>
        {statuses.map(option => (
          <button
            key={option.value}
            type="button"
            onClick={() => onChange({ status: option.value })}
            className={cn(
              'inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-meta transition-colors',
              filters.status === option.value
                ? 'border-primary bg-primary-soft font-medium text-primary'
                : 'border-border text-muted hover:bg-surface-2',
            )}
          >
            {option.label}
            <span className="tabular-nums opacity-65">{entryFacetCount(facets, option.value)}</span>
          </button>
        ))}

        <div className="ml-auto flex min-w-0 flex-wrap items-center gap-1.5">
          <SearchField
            value={filters.q}
            onValueChange={value => onChange({ q: value })}
            placeholder="搜索标题、token 或页面链接"
            ariaLabel="搜索榜单条目"
            className="min-w-[200px] flex-none"
            inputClassName="h-7 text-meta"
          />
          <Popover>
            <PopoverTrigger asChild>
              <FilterButton count={advancedCount}>筛选</FilterButton>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-[320px] p-3">
              <div className="space-y-3">
                <div className="flex items-center justify-between">
                  <div className="text-caption font-medium">更多筛选</div>
                  {advancedCount ? (
                    <button
                      type="button"
                      className="text-meta text-primary hover:underline"
                      onClick={() => onChange({ rankFrom: '', rankTo: '', minScore: '', maxScore: '' })}
                    >
                      清空高级筛选
                    </button>
                  ) : null}
                </div>
                <div className="grid grid-cols-2 gap-x-2 gap-y-3">
                  <div className="space-y-1">
                    <div className="ui-field-label">排名从</div>
                    <Input
                      value={filters.rankFrom}
                      inputMode="numeric"
                      placeholder="不限"
                      aria-label="排名从"
                      className="h-7 text-meta"
                      onChange={event => onChange({ rankFrom: event.target.value })}
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="ui-field-label">排名到</div>
                    <Input
                      value={filters.rankTo}
                      inputMode="numeric"
                      placeholder="不限"
                      aria-label="排名到"
                      className="h-7 text-meta"
                      onChange={event => onChange({ rankTo: event.target.value })}
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="ui-field-label">热度 ≥</div>
                    <Input
                      value={filters.minScore}
                      inputMode="decimal"
                      placeholder="不限"
                      aria-label="最低热度"
                      className="h-7 text-meta"
                      onChange={event => onChange({ minScore: event.target.value })}
                    />
                  </div>
                  <div className="space-y-1">
                    <div className="ui-field-label">热度 ≤</div>
                    <Input
                      value={filters.maxScore}
                      inputMode="decimal"
                      placeholder="不限"
                      aria-label="最高热度"
                      className="h-7 text-meta"
                      onChange={event => onChange({ maxScore: event.target.value })}
                    />
                  </div>
                </div>
              </div>
            </PopoverContent>
          </Popover>
          {activeCount ? (
            <Button size="sm" variant="ghost" onClick={onReset}>
              <RotateCcw className="size-3.5" /> 重置
            </Button>
          ) : null}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-meta text-subtle">
        <span>当前 {total} 条</span>
        <span>·</span>
        <span>快照 {snapshotTotal} 条</span>
        {filters.status === 'all' && ignored > 0 ? (
          <span className="ml-auto">
            已隐藏 {ignored} 条已忽略
            <button type="button" className="ml-1 text-primary hover:underline" onClick={() => onChange({ status: 'ignored' })}>
              查看
            </button>
          </span>
        ) : null}
      </div>
    </div>
  )
}
