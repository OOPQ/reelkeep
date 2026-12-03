import * as React from 'react'
import type { CoverRef } from '@/types'
import { cn } from '@/lib/utils'
import { CoverImage } from '@/components/cover-image'

/** 榜单条目表的封面默认列宽；队列/历史/回收站共用。 */
export const MEDIA_TABLE_COVER_WIDTH = 216

export function MediaTableCover({ token, cover, alt }: { token: string; cover?: CoverRef; alt?: string }) {
  return (
    <CoverImage
      token={token}
      cover={cover}
      full
      fit="contain"
      backdrop
      alt={alt}
      className="aspect-video w-full rounded-md"
    />
  )
}

export function MediaTable({
  head,
  children,
  className,
  minWidth = 760,
}: {
  head: React.ReactNode
  children: React.ReactNode
  className?: string
  minWidth?: number
}) {
  return (
    <div className={cn('overflow-hidden rounded-card border border-border bg-surface', className)}>
      <div className="ui-scroll overflow-auto">
        <table className="w-full table-fixed border-collapse text-left text-caption" style={{ minWidth }}>
          <colgroup>
            <col style={{ width: MEDIA_TABLE_COVER_WIDTH }} />
            <col />
            <col style={{ width: 168 }} />
            <col style={{ width: 120 }} />
          </colgroup>
          <thead className="sticky top-0 z-10 border-b border-border bg-surface-2 text-meta uppercase tracking-[.6px] text-subtle">
            <tr>{head}</tr>
          </thead>
          {children}
        </table>
      </div>
    </div>
  )
}

export function MediaTableGroup({
  date,
  count,
  meta,
  colSpan = 4,
  children,
}: {
  date: React.ReactNode
  count?: React.ReactNode
  meta?: React.ReactNode
  colSpan?: number
  children: React.ReactNode
}) {
  return (
    <tbody>
      <tr className="border-b border-border bg-surface-2/60">
        <td colSpan={colSpan} className="px-3 py-2 text-meta text-subtle">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium text-foreground">{date}</span>
            {count ? <span>{count}</span> : null}
            {meta ? <span className="ml-auto">{meta}</span> : null}
          </div>
        </td>
      </tr>
      {children}
    </tbody>
  )
}

export function MediaTableRow({
  cover,
  title,
  badges,
  meta,
  description,
  progress,
  aside,
  actions,
  onOpen,
  className,
}: {
  cover: React.ReactNode
  title: React.ReactNode
  badges?: React.ReactNode
  meta?: React.ReactNode
  description?: React.ReactNode
  progress?: React.ReactNode
  aside?: React.ReactNode
  actions?: React.ReactNode
  onOpen?: () => void
  className?: string
}) {
  return (
    <tr className={cn('border-b border-border align-middle last:border-0 hover:bg-surface-2/60', className)}>
      <td className="px-2 py-2.5">
        {onOpen ? (
          <button type="button" onClick={onOpen} className="block w-full overflow-hidden rounded-md text-left" aria-label="打开">
            {cover}
          </button>
        ) : (
          <div className="overflow-hidden rounded-md">{cover}</div>
        )}
      </td>
      <td className="min-w-0 px-2 py-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          <span className="truncate text-caption font-medium text-foreground">{title}</span>
          {badges}
        </div>
        {meta ? <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-meta text-subtle">{meta}</div> : null}
        {description ? <div className="mt-0.5 truncate text-meta text-subtle">{description}</div> : null}
        {progress ? <div className="mt-2">{progress}</div> : null}
      </td>
      <td className="px-2 py-2.5 align-middle text-meta text-subtle">{aside}</td>
      <td className="px-2 py-2.5 align-middle">
        <div className="flex items-center justify-end gap-1">{actions}</div>
      </td>
    </tr>
  )
}
