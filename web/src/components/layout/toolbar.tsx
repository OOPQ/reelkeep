import * as React from 'react'
import { ChevronLeft, ChevronRight, RotateCcw, Search, SlidersHorizontal, X, type LucideIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { cn } from '@/lib/utils'

export function Toolbar({ children, className }: { children: React.ReactNode; className?: string }) {
  return <div className={cn('flex flex-wrap items-center gap-2', className)}>{children}</div>
}

type SearchFieldProps = {
  value: string
  onValueChange: (value: string) => void
  placeholder?: string
  ariaLabel?: string
  className?: string
  inputClassName?: string
  autoFocus?: boolean
}

export const SearchField = React.forwardRef<HTMLInputElement, SearchFieldProps>(function SearchField(
  { value, onValueChange, placeholder = '搜索', ariaLabel = '搜索', className, inputClassName, autoFocus },
  ref,
) {
  return (
    <div className={cn('relative min-w-[200px] flex-1', className)}>
      <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-subtle" />
      <Input
        ref={ref}
        value={value}
        onChange={event => onValueChange(event.target.value)}
        placeholder={placeholder}
        aria-label={ariaLabel}
        autoFocus={autoFocus}
        className={cn('pl-8', value && 'pr-8', inputClassName)}
      />
      {value ? (
        <button
          type="button"
          aria-label="清空搜索"
          onClick={() => onValueChange('')}
          className="absolute right-1.5 top-1/2 grid size-5 -translate-y-1/2 place-items-center rounded text-subtle hover:bg-surface-3 hover:text-foreground"
        >
          <X className="size-3" />
        </button>
      ) : null}
    </div>
  )
})

export function FilterButton({
  count = 0,
  onClick,
  children = '筛选',
  className,
}: {
  count?: number
  onClick?: () => void
  children?: React.ReactNode
  className?: string
}) {
  return (
    <Button
      type="button"
      size="sm"
      variant="outline"
      onClick={onClick}
      className={cn(count > 0 && 'border-primary-soft-border text-primary', className)}
    >
      <SlidersHorizontal className="size-3.5" />
      {children}
      {count > 0 ? (
        <span className="ml-0.5 grid min-w-4 place-items-center rounded-full bg-primary px-1 text-meta font-semibold text-on-primary">
          {count}
        </span>
      ) : null}
    </Button>
  )
}

export type FilterChipItem = { key: string; label: string; onClear: () => void }

export function FilterChips({
  items,
  onReset,
  className,
}: {
  items: FilterChipItem[]
  onReset?: () => void
  className?: string
}) {
  if (!items.length) return null
  return (
    <div className={cn('ui-scroll flex items-center gap-1.5 overflow-x-auto pb-0.5', className)}>
      {items.map(item => (
        <button
          key={item.key}
          type="button"
          onClick={item.onClear}
          title={`清除筛选：${item.label}`}
          className="inline-flex max-w-[240px] shrink-0 items-center gap-1 rounded-full border border-border bg-surface-2 px-2 py-0.5 text-meta text-muted transition-colors hover:border-border-strong hover:text-foreground"
        >
          <span className="truncate">{item.label}</span>
          <X className="size-2.5 shrink-0" />
        </button>
      ))}
      {onReset ? (
        <button
          type="button"
          onClick={onReset}
          className="ml-1 inline-flex shrink-0 items-center gap-1 text-meta text-primary hover:underline"
        >
          <RotateCcw className="size-3" /> 重置
        </button>
      ) : null}
    </div>
  )
}

export type SegmentItem<T extends string> = {
  value: T
  label: React.ReactNode
  count?: number
  icon?: LucideIcon
  tone?: 'default' | 'primary' | 'warning' | 'danger'
}

const activeToneClass = {
  default: 'bg-surface text-foreground',
  primary: 'bg-primary-soft text-primary',
  warning: 'bg-warning-soft text-warning',
  danger: 'bg-danger-soft text-danger',
} as const

export function SegmentedControl<T extends string>({
  value,
  items,
  onChange,
  ariaLabel,
  className,
  size = 'sm',
}: {
  value: T
  items: SegmentItem<T>[]
  onChange: (value: T) => void
  ariaLabel: string
  className?: string
  size?: 'sm' | 'md'
}) {
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className={cn('inline-flex shrink-0 items-center gap-0.5 rounded-control border border-border bg-surface-2 p-0.5', className)}
    >
      {items.map(item => {
        const Icon = item.icon
        const active = value === item.value
        return (
          <button
            key={item.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(item.value)}
            className={cn(
              'inline-flex shrink-0 items-center gap-1.5 rounded-md font-medium transition-colors',
              size === 'sm' ? 'h-7 px-2.5 text-meta' : 'h-8 px-3 text-caption',
              active ? activeToneClass[item.tone || 'default'] : 'text-muted hover:bg-surface hover:text-foreground',
            )}
          >
            {Icon ? <Icon className={cn('size-3.5', item.tone === 'warning' && active && 'fill-current')} /> : null}
            {item.label}
            {typeof item.count === 'number' ? (
              <span className={cn('tabular-nums', active ? 'opacity-70' : 'text-subtle')}>{item.count}</span>
            ) : null}
          </button>
        )
      })}
    </div>
  )
}

function pageNumbers(page: number, pages: number) {
  const out: number[] = []
  const start = Math.max(1, Math.min(page - 2, pages - 4))
  const end = Math.min(pages, start + 4)
  for (let index = start; index <= end; index++) out.push(index)
  return out
}

export function Pagination({
  page,
  pages,
  total,
  pageSize,
  pageSizeOptions = [25, 50, 100, 200],
  onPage,
  onPageSize,
  className,
  showPageSize = true,
}: {
  page: number
  pages: number
  total?: number
  pageSize?: number
  pageSizeOptions?: number[]
  onPage: (page: number) => void
  onPageSize?: (size: number) => void
  className?: string
  showPageSize?: boolean
}) {
  const safePages = Math.max(1, pages)
  const safePage = Math.min(Math.max(1, page), safePages)
  return (
    <div className={cn('flex flex-wrap items-center justify-between gap-3', className)}>
      <div className="text-meta text-subtle">
        {typeof total === 'number' ? `共 ${total} 条 · 第 ${safePage} / ${safePages} 页` : `第 ${safePage} / ${safePages} 页`}
      </div>
      <div className="flex items-center gap-1.5">
        {showPageSize && typeof pageSize === 'number' && onPageSize ? (
          <>
            <span className="text-meta text-subtle">每页</span>
            <Select
              uiSize="sm"
              value={String(pageSize)}
              onValueChange={value => onPageSize(Number(value))}
              options={pageSizeOptions.map(size => ({ value: String(size), label: size === 0 ? '全部' : String(size) }))}
              className="w-[72px]"
              aria-label="每页条数"
            />
          </>
        ) : null}
        <Button
          size="icon-sm"
          variant="ghost"
          disabled={safePage <= 1}
          onClick={() => onPage(Math.max(1, safePage - 1))}
          aria-label="上一页"
        >
          <ChevronLeft className="size-3.5" />
        </Button>
        {pageNumbers(safePage, safePages).map(number => (
          <Button
            key={number}
            size="icon-sm"
            variant={number === safePage ? 'default' : 'ghost'}
            onClick={() => onPage(number)}
            aria-label={`第 ${number} 页`}
          >
            {number}
          </Button>
        ))}
        <Button
          size="icon-sm"
          variant="ghost"
          disabled={safePage >= safePages}
          onClick={() => onPage(Math.min(safePages, safePage + 1))}
          aria-label="下一页"
        >
          <ChevronRight className="size-3.5" />
        </Button>
      </div>
    </div>
  )
}
