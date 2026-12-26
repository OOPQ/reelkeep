import * as React from 'react'
import { Check, Plus, Search } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import {
  exactTaxonomyName,
  rankTaxonomyChoices,
  type TaxonomyChoice,
} from './taxonomy-utils'

type Kind = 'tag' | 'collection'

const COPY: Record<Kind, { label: string; one: string }> = {
  tag: { label: '标签', one: '标签' },
  collection: { label: '合集', one: '合集' },
}

/** 可搜索、按使用频率/最近使用排序、含「新建」行的分类选择列表。 */
export function TaxonomyChoiceList<T extends TaxonomyChoice>({
  kind,
  items,
  query,
  onQuery,
  onToggle,
  onCreate,
  busyId,
  creating,
  autoFocus = false,
}: {
  kind: Kind
  items: T[]
  query: string
  onQuery: (value: string) => void
  onToggle: (item: T) => void
  onCreate: (name: string) => Promise<void> | void
  busyId?: number | null
  creating?: boolean
  autoFocus?: boolean
}) {
  const copy = COPY[kind]
  const ranked = React.useMemo(() => rankTaxonomyChoices(items, query), [items, query])
  const trimmed = query.trim()
  const exact = exactTaxonomyName(items, trimmed)
  const tracked = items.some(item => item.has !== undefined)
  const selected = items.filter(item => item.has).length

  const submit = () => {
    if (!trimmed || creating) return
    if (exact) {
      onToggle(exact)
      onQuery('')
      return
    }
    void Promise.resolve(onCreate(trimmed)).then(() => onQuery(''))
  }

  return (
    <div className="flex min-h-0 flex-col">
      <div className="relative border-b border-border p-2">
        <Search className="pointer-events-none absolute left-4 top-1/2 size-3.5 -translate-y-1/2 text-subtle" />
        <Input
          value={query}
          onChange={event => onQuery(event.target.value)}
          onKeyDown={event => {
            if (event.key === 'Enter') {
              event.preventDefault()
              submit()
            }
          }}
          autoFocus={autoFocus}
          placeholder={`搜索${copy.one}，回车新建`}
          aria-label={`搜索${copy.one}`}
          className="h-8 pl-8 text-meta"
        />
      </div>

      <div className="max-h-[min(46vh,360px)] min-h-[96px] overflow-auto p-1">
        {trimmed && !exact ? (
          <button
            type="button"
            onClick={submit}
            disabled={creating}
            className="mb-1 flex w-full items-center gap-2 rounded-md border border-dashed border-border px-2 py-2 text-left text-caption text-primary transition-colors hover:border-border-strong hover:bg-surface-2 disabled:opacity-50"
          >
            <Plus className="size-3.5 shrink-0" />
            <span className="min-w-0 truncate">新建「{trimmed}」并加入当前视频</span>
          </button>
        ) : null}

        {ranked.map(item => (
          <button
            key={item.id}
            type="button"
            disabled={busyId === item.id}
            onClick={() => onToggle(item)}
            className={cn(
              'flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-caption transition-colors hover:bg-surface-2 disabled:opacity-50',
              item.has && 'bg-primary-soft/60',
            )}
          >
            <span className="size-2 shrink-0 rounded-full" style={{ background: item.color || 'var(--primary)' }} />
            <span className="min-w-0 flex-1 truncate">{item.name}</span>
            {(Number(item.count) || 0) > 0 ? (
              <span className="shrink-0 text-meta tabular-nums text-subtle">{item.count} 条</span>
            ) : null}
            {item.has ? (
              <Check className="size-3.5 shrink-0 text-primary" />
            ) : (
              <Plus className="size-3.5 shrink-0 text-subtle" />
            )}
          </button>
        ))}

        {!ranked.length && !trimmed ? (
          <div className="px-2 py-6 text-center text-meta text-subtle">
            还没有{copy.one}，输入名称即可新建。
          </div>
        ) : null}
        {!ranked.length && trimmed && exact === undefined && !creating ? (
          <div className="px-2 pb-2 text-center text-meta text-subtle">没有匹配项，可直接新建。</div>
        ) : null}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-border px-2.5 py-2 text-meta text-subtle">
        <span>{tracked ? `已选 ${selected} 个` : `共 ${items.length} 个`}</span>
        <span>{trimmed && exact ? '回车加入已有项' : '选择后立即生效'}</span>
      </div>
    </div>
  )
}

/** 信息栏上的「+」入口；面板本身只负责展示，数据由上层统一管理。 */
export function TaxonomyPicker<T extends TaxonomyChoice>({
  kind,
  items,
  trigger,
  onToggle,
  onCreate,
  busyId,
  creating,
  resetKey,
}: {
  kind: Kind
  items: T[]
  trigger?: React.ReactNode
  onToggle: (item: T) => void
  onCreate: (name: string) => Promise<void> | void
  busyId?: number | null
  creating?: boolean
  resetKey?: string | number
}) {
  const copy = COPY[kind]
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState('')

  React.useEffect(() => {
    setOpen(false)
    setQuery('')
  }, [resetKey])

  React.useEffect(() => {
    if (!open) setQuery('')
  }, [open])

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        {trigger || (
          <Button
            size="sm"
            variant="ghost"
            className="h-6 px-1.5 text-meta"
            aria-label={`添加${copy.label}`}
            title={`添加${copy.label}`}
          >
            <Plus className="size-3" />
          </Button>
        )}
      </PopoverTrigger>
      <PopoverContent align="end" side="left" className="w-[340px] overflow-hidden p-0">
        <div className="border-b border-border px-2.5 py-2 text-caption font-medium">
          选择{copy.label}
        </div>
        <TaxonomyChoiceList
          kind={kind}
          items={items}
          query={query}
          onQuery={setQuery}
          onToggle={onToggle}
          onCreate={onCreate}
          busyId={busyId}
          creating={creating}
          autoFocus
        />
      </PopoverContent>
    </Popover>
  )
}
