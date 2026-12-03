import * as React from 'react'
import { cn } from '@/lib/utils'

export type PageWidth = 'full' | 'wide' | 'narrow'

const widthClass: Record<PageWidth, string> = {
  full: 'w-full',
  wide: 'mx-auto w-full max-w-[1600px]',
  narrow: 'mx-auto w-full max-w-[1120px]',
}

export function Page({
  width = 'wide',
  className,
  children,
}: {
  width?: PageWidth
  className?: string
  children: React.ReactNode
}) {
  return <div className={cn('flex h-full min-h-0 flex-col', widthClass[width], className)}>{children}</div>
}

export function PageHeader({
  title,
  description,
  meta,
  actions,
  className,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  meta?: React.ReactNode
  actions?: React.ReactNode
  className?: string
}) {
  return (
    <header className={cn('flex shrink-0 flex-wrap items-start justify-between gap-3 px-5 pb-3 pt-4', className)}>
      <div className="min-w-0">
        <h1 className="truncate text-title">{title}</h1>
        {description ? <p className="mt-0.5 max-w-[720px] text-caption text-muted">{description}</p> : null}
        {meta ? <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-meta text-subtle">{meta}</div> : null}
      </div>
      {actions ? <div className="flex shrink-0 flex-wrap items-center gap-1.5">{actions}</div> : null}
    </header>
  )
}

export function PageToolbar({
  children,
  className,
  sticky = false,
}: {
  children: React.ReactNode
  className?: string
  sticky?: boolean
}) {
  return (
    <div
      className={cn(
        'shrink-0 px-5 pb-3',
        sticky && 'sticky top-0 z-20 border-b border-border bg-background pb-2.5 pt-2',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function PageBody({
  children,
  className,
  scroll = true,
}: {
  children: React.ReactNode
  className?: string
  scroll?: boolean
}) {
  return (
    <div className={cn('min-h-0 flex-1', scroll ? 'ui-scroll overflow-auto px-5 pb-4' : 'overflow-hidden', className)}>
      {children}
    </div>
  )
}

export function PageFooter({ children, className }: { children: React.ReactNode; className?: string }) {
  return <div className={cn('shrink-0 border-t border-border px-5 py-2.5', className)}>{children}</div>
}
