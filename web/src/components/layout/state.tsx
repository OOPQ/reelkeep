import * as React from 'react'
import { LoaderCircle, type LucideIcon } from 'lucide-react'
import { ApiError } from '@/components/api-error'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
  className,
}: {
  icon?: LucideIcon
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn('grid min-h-[240px] place-items-center rounded-card border border-border bg-surface p-8', className)}>
      <div className="text-center">
        {Icon ? (
          <div className="mx-auto grid size-10 place-items-center rounded-full border border-border text-subtle">
            <Icon className="size-4" />
          </div>
        ) : null}
        <div className="mt-2 text-body font-medium">{title}</div>
        {description ? <div className="mt-1 max-w-[360px] text-meta leading-5 text-subtle">{description}</div> : null}
        {action ? <div className="mt-3 flex justify-center gap-1.5">{action}</div> : null}
      </div>
    </div>
  )
}

export function LoadingState({ label = '读取中…', className }: { label?: string; className?: string }) {
  return (
    <div className={cn('flex items-center justify-center gap-2 py-12 text-caption text-subtle', className)}>
      <LoaderCircle className="size-4 animate-spin" />
      {label}
    </div>
  )
}

export function ErrorState({
  title = '加载失败',
  error,
  onRetry,
  busy,
  className,
}: {
  title?: string
  error: unknown
  onRetry?: () => void
  busy?: boolean
  className?: string
}) {
  return <ApiError title={title} error={error} onRetry={onRetry} busy={busy} className={className} />
}

export function PageSkeleton({ rows = 4, stats = false }: { rows?: number; stats?: boolean }) {
  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-5">
      <Skeleton className="h-8 w-52" />
      {stats ? (
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {Array.from({ length: 4 }, (_, index) => <Skeleton key={index} className="h-[64px] rounded-card" />)}
        </div>
      ) : null}
      <Skeleton className="h-8 w-full max-w-[520px]" />
      <div className="space-y-2">
        {Array.from({ length: rows }, (_, index) => <Skeleton key={index} className="h-[72px] rounded-card" />)}
      </div>
    </div>
  )
}

export function TableSkeleton({ rows = 6 }: { rows?: number }) {
  return (
    <div className="space-y-2">
      {Array.from({ length: rows }, (_, index) => <Skeleton key={index} className="h-[52px] rounded-card" />)}
    </div>
  )
}
