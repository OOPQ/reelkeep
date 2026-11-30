import { Copy, ExternalLink, FileDown, Pencil, Star } from 'lucide-react'
import type { Row } from '@/types'
import { cn, formatCount, formatDate, rowTitle } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { RatingInput } from '@/components/rating-input'
import { StatusBadge } from '@/components/status-badge'

type Membership = { id: number; name: string; color: string; has: boolean }

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-1.5">
      <div className="text-[9px] text-[color:var(--subtle)]">{label}</div>
      <div className="truncate text-[11px] font-medium">{value}</div>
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
    <aside className="w-full shrink-0 overflow-auto border-t border-[color:var(--border)] p-4 md:w-[320px] md:border-l md:border-t-0">
      <div className="text-[9px] tracking-[.9px] text-[color:var(--subtle)]">ITEM / {index + 1} OF {total}</div>
      <h2 className="mt-1 break-all text-[15px] font-semibold leading-snug">{rowTitle(row)}</h2>
      <div className="mt-3 flex items-baseline gap-2">
        <b className="text-[24px] leading-none tracking-[-.5px]">{row.duration || '—'}</b>
        <span className="text-[10px] text-[color:var(--subtle)]">{row.res || '—'}</span>
      </div>
      <div className="mt-1 flex items-center gap-2">
        <StatusBadge status={row.status} />
        <RatingInput value={row.rating} onChange={onRating} />
      </div>

      <div className="mt-2">
        <div className="flex items-center gap-2">
          <span className="ui-field-label">合集</span>
          <span className="text-[9px] text-[color:var(--subtle)]">{collectionMemberships.filter(c => c.has).length} 个</span>
          <Button size="sm" variant="ghost" className="ml-auto h-6 px-1.5" onClick={() => onCollectionEditing(!collectionEditing)}>
            <Pencil className="size-3" /> {collectionEditing ? '完成' : '编辑'}
          </Button>
        </div>
        <div className="mt-1 flex flex-wrap gap-1">
          {(collectionEditing ? collectionMemberships : collectionMemberships.filter(c => c.has)).map(col => (
            <button
              key={col.id}
              type="button"
              disabled={!collectionEditing}
              onClick={() => collectionEditing && onToggleCollection(col)}
              className={cn(
                'inline-flex items-center gap-1 rounded-md border px-1.5 py-1 text-[9px] transition-colors',
                collectionEditing ? 'cursor-pointer' : 'cursor-default',
                col.has
                  ? 'border-[color:color-mix(in_srgb,var(--primary)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--primary)_8%,transparent)] text-[color:var(--primary-2)]'
                  : 'border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--muted)]',
                collectionEditing && !col.has && 'hover:border-[color:var(--border-strong)]',
              )}
            >
              <span className="size-1.5 rounded-full" style={{ background: col.color }} />
              {col.name}
            </button>
          ))}
          {!collectionMemberships.length ? <span className="text-[9px] text-[color:var(--subtle)]">还没有合集</span> : null}
          {!collectionEditing && collectionMemberships.length && !collectionMemberships.some(c => c.has) ? <span className="text-[9px] text-[color:var(--subtle)]">未加入合集</span> : null}
        </div>
      </div>

      <div className="mt-2">
        <div className="flex items-center gap-2">
          <span className="ui-field-label">标签</span>
          <span className="text-[9px] text-[color:var(--subtle)]">{memberships.filter(c => c.has).length} 个</span>
          <Button size="sm" variant="ghost" className="ml-auto h-6 px-1.5" onClick={() => onTagsEditing(!tagsEditing)}>
            <Pencil className="size-3" /> {tagsEditing ? '完成' : '编辑'}
          </Button>
        </div>
        <div className="mt-1 flex flex-wrap gap-1">
          {(tagsEditing ? memberships : memberships.filter(c => c.has)).map(col => (
            <button
              key={col.id}
              type="button"
              disabled={!tagsEditing}
              onClick={() => tagsEditing && onToggleTag(col)}
              className={cn(
                'inline-flex items-center gap-1 rounded-md border px-1.5 py-1 text-[9px] transition-colors',
                tagsEditing ? 'cursor-pointer' : 'cursor-default',
                col.has
                  ? 'border-[color:color-mix(in_srgb,var(--primary)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--primary)_8%,transparent)] text-[color:var(--primary-2)]'
                  : 'border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--muted)]',
                tagsEditing && !col.has && 'hover:border-[color:var(--border-strong)]',
              )}
            >
              <span className="size-1.5 rounded-full" style={{ background: col.color }} />
              {col.name}
            </button>
          ))}
          {!memberships.length ? <span className="text-[9px] text-[color:var(--subtle)]">还没有标签</span> : null}
          {!tagsEditing && memberships.length && !memberships.some(c => c.has) ? <span className="text-[9px] text-[color:var(--subtle)]">未添加标签</span> : null}
        </div>
      </div>

      <div className="mt-4 grid grid-cols-2 gap-2">
        <Stat label="站点观看" value={formatCount(row.views)} />
        <Stat label="点赞" value={formatCount(row.likes)} />
        <Stat label="来源" value={row.source || '—'} />
        <Stat label="文件大小" value={row.file_size ? `${(Number(row.file_size) / 1024 / 1024).toFixed(1)} MB` : '—'} />
      </div>

      <div className="mt-4 space-y-2 border-t border-[color:var(--border)] pt-3 text-[10px]">
        {row.file_path ? (
          <div className="flex items-start justify-between gap-3">
            <span className="shrink-0 text-[color:var(--subtle)]">文件路径</span>
            <button
              type="button"
              onClick={onReveal}
              title="打开所在文件夹"
              className="min-w-0 truncate text-right text-[color:var(--primary-2)] hover:underline"
            >
              {row.file_path}
            </button>
          </div>
        ) : null}
        <div className="flex justify-between gap-3">
          <span className="text-[color:var(--subtle)]">发现</span>
          <span className="text-right text-[color:var(--muted)]">{formatDate(row.first_seen)}</span>
        </div>
        <div className="flex justify-between gap-3">
          <span className="text-[color:var(--subtle)]">文件入库</span>
          <span className="text-right text-[color:var(--muted)]">{row.file_added_at ? formatDate(row.file_added_at) : '—'}</span>
        </div>
        <div className="flex justify-between gap-3">
          <span className="text-[color:var(--subtle)]">播放</span>
          <span className="text-right text-[color:var(--muted)]">{row.play_count || 0} 次</span>
        </div>
        <div className="flex justify-between gap-3">
          <span className="text-[color:var(--subtle)]">状态</span>
          <span className="text-right text-[color:var(--muted)]">{sourceLabel}</span>
        </div>
      </div>

      <div className="mt-4 flex flex-wrap gap-1.5">
        <Button
          size="sm"
          variant="outline"
          className={cn(row.fav === '1' && 'border-[color:color-mix(in_srgb,var(--danger)_40%,var(--border))] text-[color:var(--danger)]')}
          onClick={onFav}
        >
          <Star className={cn('size-3.5', row.fav === '1' && 'fill-current')} />
          {row.fav === '1' ? '已收藏' : '收藏'}
        </Button>
        <Button size="sm" variant="outline" onClick={() => onCopy('page')}>
          <Copy className="size-3.5" /> {copied === 'page' ? '已复制' : '复制页面链接'}
        </Button>
        <Button size="sm" variant="outline" onClick={() => onCopy('download')} disabled={!row.url}>
          <FileDown className="size-3.5" /> {copied === 'download' ? '已复制' : '复制下载链接'}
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
