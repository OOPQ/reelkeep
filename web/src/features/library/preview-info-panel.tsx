import { Copy, ExternalLink, FileDown, Pencil, Star } from 'lucide-react'
import type { Row } from '@/types'
import { cn, formatCount, formatDate, rowTitle } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { RatingInput } from '@/components/rating-input'
import { StatusBadge } from '@/components/status-badge'

type Membership = { id: number; name: string; color: string; has: boolean }

function MembershipChip({
  item,
  editing,
  onToggle,
}: {
  item: Membership
  editing: boolean
  onToggle: () => void
}) {
  return (
    <button
      type="button"
      disabled={!editing}
      onClick={onToggle}
      className={cn(
        'inline-flex max-w-[140px] items-center gap-1 rounded-md border px-1.5 py-1 text-meta transition-colors',
        editing ? 'cursor-pointer' : 'cursor-default',
        item.has
          ? 'border-primary-soft-border bg-primary-soft text-primary'
          : 'border-border bg-surface-2 text-muted',
        editing && !item.has && 'hover:border-border-strong',
      )}
    >
      <span className="size-1.5 shrink-0 rounded-full" style={{ background: item.color }} />
      <span className="truncate">{item.name}</span>
    </button>
  )
}

function MembershipGroup({
  label,
  items,
  editing,
  onEditing,
  onToggle,
}: {
  label: string
  items: Membership[]
  editing: boolean
  onEditing: (value: boolean) => void
  onToggle: (item: Membership) => void
}) {
  const active = items.filter(item => item.has)
  return (
    <div className="mt-2">
      <div className="flex items-center gap-2">
        <span className="ui-field-label">{label}</span>
        <span className="text-meta text-subtle">{active.length} 个</span>
        <Button size="sm" variant="ghost" className="ml-auto h-6 px-1.5" onClick={() => onEditing(!editing)}>
          <Pencil className="size-3" /> {editing ? '完成' : '编辑'}
        </Button>
      </div>
      <div className="mt-1 flex flex-wrap gap-1">
        {(editing ? items : active).map(item => (
          <MembershipChip key={item.id} item={item} editing={editing} onToggle={() => onToggle(item)} />
        ))}
        {!items.length ? <span className="text-meta text-subtle">还没有{label}</span> : null}
        {!editing && items.length && !active.length ? <span className="text-meta text-subtle">未添加{label}</span> : null}
      </div>
    </div>
  )
}

function MetaTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-control border border-border bg-surface-2 px-2.5 py-1.5">
      <div className="text-meta text-subtle">{label}</div>
      <div className="truncate text-caption font-medium">{value}</div>
    </div>
  )
}

export function PreviewInfoPanel({
  row,
  index,
  total,
  sourceLabel,
  collectionMemberships,
  memberships,
  collectionEditing,
  tagsEditing,
  copied,
  onCollectionEditing,
  onTagsEditing,
  onToggleCollection,
  onToggleTag,
  onRating,
  onFav,
  onCopy,
  onReveal,
}: {
  row: Row
  index: number
  total: number
  sourceLabel: string
  collectionMemberships: Membership[]
  memberships: Membership[]
  collectionEditing: boolean
  tagsEditing: boolean
  copied: 'page' | 'download' | null
  onCollectionEditing: (value: boolean) => void
  onTagsEditing: (value: boolean) => void
  onToggleCollection: (col: Membership) => void
  onToggleTag: (col: Membership) => void
  onRating: (value: number) => void
  onFav: () => void
  onCopy: (kind: 'page' | 'download') => void
  onReveal: () => void
}) {
  return (
    <aside id="preview-info-panel" className="w-full shrink-0 overflow-auto border-t border-border p-4 md:w-[320px] md:border-l md:border-t-0">
      <div className="text-meta tracking-[.6px] text-subtle">ITEM / {index + 1} OF {total}</div>
      <h2 className="mt-1 break-all text-title-sm leading-snug">{rowTitle(row)}</h2>
      <div className="mt-3 flex items-baseline gap-2">
        <b className="text-display leading-none tracking-[-.5px]">{row.duration || '—'}</b>
        <span className="text-meta text-subtle">{row.res || '—'}</span>
      </div>
      <div className="mt-1 flex items-center gap-2">
        <StatusBadge status={row.status} />
        <RatingInput value={row.rating} onChange={onRating} />
      </div>

      <MembershipGroup
        label="合集"
        items={collectionMemberships}
        editing={collectionEditing}
        onEditing={onCollectionEditing}
        onToggle={onToggleCollection}
      />
      <MembershipGroup
        label="标签"
        items={memberships}
        editing={tagsEditing}
        onEditing={onTagsEditing}
        onToggle={onToggleTag}
      />

      <div className="mt-4 grid grid-cols-2 gap-2">
        <MetaTile label="站点观看" value={formatCount(row.views)} />
        <MetaTile label="点赞" value={formatCount(row.likes)} />
        <MetaTile label="来源" value={sourceLabel} />
        <MetaTile label="文件大小" value={row.file_size ? `${(Number(row.file_size) / 1024 / 1024).toFixed(1)} MB` : '—'} />
      </div>

      <details className="group mt-3 rounded-lg border border-border bg-surface-2">
        <summary className="flex cursor-pointer list-none items-center justify-between px-2.5 py-2 text-caption text-muted [&::-webkit-details-marker]:hidden">
          详情
          <span className="text-meta text-subtle group-open:hidden">展开</span>
        </summary>
        <div className="space-y-1.5 border-t border-border px-2.5 py-2 text-meta">
          {row.file_path ? (
            <div className="flex items-start justify-between gap-3">
              <span className="shrink-0 text-subtle">文件路径</span>
              <button type="button" onClick={onReveal} title="打开所在文件夹" className="min-w-0 truncate text-right text-primary hover:underline">
                {row.file_path}
              </button>
            </div>
          ) : null}
          <div className="flex justify-between gap-3">
            <span className="text-subtle">发现</span>
            <span className="text-right text-muted">{formatDate(row.first_seen)}</span>
          </div>
          <div className="flex justify-between gap-3">
            <span className="text-subtle">文件入库</span>
            <span className="text-right text-muted">{row.file_added_at ? formatDate(row.file_added_at) : '—'}</span>
          </div>
          <div className="flex justify-between gap-3">
            <span className="text-subtle">播放</span>
            <span className="text-right text-muted">{row.play_count || 0} 次</span>
          </div>
        </div>
      </details>

      <div className="mt-3 flex flex-wrap gap-1.5">
        <Button size="sm" variant="outline" className={cn(row.fav === '1' && 'border-danger-soft-border text-danger')} onClick={onFav}>
          <Star className={cn('size-3.5', row.fav === '1' && 'fill-current')} />
          {row.fav === '1' ? '已收藏' : '收藏'}
        </Button>
        <Button size="sm" variant="outline" onClick={() => onCopy('page')}>
          <Copy className="size-3.5" /> {copied === 'page' ? '已复制' : '页面链接'}
        </Button>
        <Button size="sm" variant="outline" onClick={() => onCopy('download')} disabled={!row.url}>
          <FileDown className="size-3.5" /> {copied === 'download' ? '已复制' : '下载链接'}
        </Button>
        {row.source !== 'local' && row.page_url ? (
          <Button size="sm" variant="outline" asChild>
            <a href={row.page_url} target="_blank" rel="noreferrer">
              <ExternalLink className="size-3.5" /> 原页面
            </a>
          </Button>
        ) : null}
      </div>
    </aside>
  )
}
