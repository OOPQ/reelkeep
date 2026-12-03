import * as React from 'react'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'

export function Panel({ className, children }: { className?: string; children: React.ReactNode }) {
  return <div className={cn('panel', className)}>{children}</div>
}

export function PanelHeader({
  title,
  description,
  actions,
  className,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  actions?: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-wrap items-start justify-between gap-2 border-b border-border px-4 py-3', className)}>
      <div className="min-w-0">
        <div className="text-title-sm">{title}</div>
        {description ? <div className="mt-0.5 text-meta text-subtle">{description}</div> : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-1.5">{actions}</div> : null}
    </div>
  )
}

export function PanelBody({ className, children }: { className?: string; children: React.ReactNode }) {
  return <div className={cn('p-4', className)}>{children}</div>
}

export function PanelFooter({ className, children }: { className?: string; children: React.ReactNode }) {
  return <div className={cn('border-t border-border px-4 py-2.5', className)}>{children}</div>
}

export function SectionTitle({
  icon: Icon,
  title,
  description,
  actions,
  className,
}: {
  icon?: LucideIcon
  title: React.ReactNode
  description?: React.ReactNode
  actions?: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex items-start justify-between gap-3', className)}>
      <div className="flex min-w-0 items-start gap-2">
        {Icon ? (
          <span className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-lg border border-border text-primary">
            <Icon className="size-3.5" />
          </span>
        ) : null}
        <div className="min-w-0">
          <div className="text-title-sm">{title}</div>
          {description ? <div className="mt-0.5 text-meta leading-5 text-subtle">{description}</div> : null}
        </div>
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-1.5">{actions}</div> : null}
    </div>
  )
}

const toneClass = {
  default: '',
  primary: 'text-primary',
  danger: 'text-danger',
  warning: 'text-warning',
  success: 'text-success',
} as const

export function StatGrid({
  children,
  columns = 4,
  className,
}: {
  children: React.ReactNode
  columns?: 2 | 3 | 4
  className?: string
}) {
  const columnsClass = columns === 2 ? 'sm:grid-cols-2' : columns === 3 ? 'sm:grid-cols-3' : 'sm:grid-cols-4'
  return <div className={cn('grid grid-cols-2 gap-2', columnsClass, className)}>{children}</div>
}

export function StatTile({
  icon: Icon,
  label,
  value,
  sub,
  active,
  onClick,
  tone = 'default',
  className,
}: {
  icon?: LucideIcon
  label: React.ReactNode
  value: React.ReactNode
  sub?: React.ReactNode
  active?: boolean
  onClick?: () => void
  tone?: 'default' | 'primary' | 'danger' | 'warning' | 'success'
  className?: string
}) {
  const content = (
    <>
      <span className="flex items-center gap-1 text-meta text-subtle">
        {Icon ? <Icon className="size-3 opacity-70" /> : null}
        {label}
      </span>
      <span className={cn('mt-0.5 truncate text-display tabular-nums', toneClass[tone])}>{value}</span>
      {sub ? <span className="truncate text-meta text-subtle">{sub}</span> : null}
    </>
  )
  const classes = cn(
    'flex min-w-0 flex-col justify-center rounded-control border px-3 py-2 text-left transition-colors',
    active ? 'border-primary bg-primary-soft' : 'border-border bg-surface hover:border-border-strong',
    className,
  )
  if (onClick) {
    return (
      <button type="button" onClick={onClick} aria-pressed={active} className={classes}>
        {content}
      </button>
    )
  }
  return <div className={classes}>{content}</div>
}

export function InfoTile({ label, value, className }: { label: React.ReactNode; value: React.ReactNode; className?: string }) {
  return (
    <div className={cn('rounded-lg border border-border bg-surface-2 px-2.5 py-1.5', className)}>
      <div className="text-meta text-subtle">{label}</div>
      <div className="mt-0.5 truncate text-caption font-medium tabular-nums">{value}</div>
    </div>
  )
}

export function ActionRow({
  icon: Icon,
  title,
  description,
  actionLabel = '执行',
  onAction,
  busy,
  danger,
  className,
}: {
  icon?: LucideIcon
  title: React.ReactNode
  description?: React.ReactNode
  actionLabel?: string
  onAction: () => void
  busy?: boolean
  danger?: boolean
  className?: string
}) {
  return (
    <div className={cn('flex items-center gap-3 py-2.5', className)}>
      {Icon ? <Icon className={cn('size-3.5 shrink-0', danger ? 'text-danger' : 'text-subtle')} /> : null}
      <div className="min-w-0 flex-1">
        <div className="text-caption font-medium">{title}</div>
        {description ? <div className="text-meta text-subtle">{description}</div> : null}
      </div>
      <Button size="sm" variant={danger ? 'danger' : 'outline'} onClick={onAction} disabled={busy}>
        {busy ? '处理中…' : actionLabel}
      </Button>
    </div>
  )
}
