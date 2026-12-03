import * as React from 'react'
import { ChevronDown, Info, type LucideIcon } from 'lucide-react'
import { Switch } from '@/components/ui/switch'
import { Tooltip } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

export type SettingsNavItem = {
  id: string
  label: string
  icon?: LucideIcon
}

export function SettingsLayout({ nav, children }: { nav: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="flex min-h-0 flex-1 gap-5 px-5 pb-5">
      {nav}
      <div className="ui-scroll min-w-0 flex-1 overflow-auto pr-1">{children}</div>
    </div>
  )
}

export function SettingsNav({
  items,
  active,
  onChange,
  className,
}: {
  items: SettingsNavItem[]
  active: string
  onChange: (id: string) => void
  className?: string
}) {
  return (
    <nav className={cn('w-[184px] shrink-0 self-start pt-1', className)} aria-label="设置分区">
      {items.map(item => {
        const Icon = item.icon
        const selected = item.id === active
        return (
          <button
            key={item.id}
            type="button"
            aria-current={selected ? 'page' : undefined}
            onClick={() => onChange(item.id)}
            className={cn(
              'mb-0.5 flex w-full items-center gap-2 rounded-control px-2.5 py-2 text-left text-caption transition-colors',
              selected ? 'bg-primary-soft font-medium text-primary' : 'text-muted hover:bg-surface-2 hover:text-foreground',
            )}
          >
            {Icon ? <Icon className="size-3.5 shrink-0" /> : null}
            <span className="truncate">{item.label}</span>
          </button>
        )
      })}
    </nav>
  )
}

export function SettingsSection({
  id,
  title,
  description,
  actions,
  children,
  className,
}: {
  id?: string
  title: React.ReactNode
  description?: React.ReactNode
  actions?: React.ReactNode
  children: React.ReactNode
  className?: string
}) {
  return (
    <section id={id} className={cn('space-y-3', className)}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-title-sm">{title}</h2>
          {description ? <p className="mt-0.5 text-meta text-subtle">{description}</p> : null}
        </div>
        {actions ? <div className="flex shrink-0 items-center gap-1.5">{actions}</div> : null}
      </div>
      {children}
    </section>
  )
}

export function SettingRow({
  label,
  hint,
  children,
  className,
}: {
  label: React.ReactNode
  hint?: React.ReactNode
  children: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-wrap items-center justify-between gap-3 py-2.5', className)}>
      <div className="min-w-0 flex-1">
        <div className="text-caption font-medium">{label}</div>
        {hint ? <div className="mt-0.5 text-meta leading-5 text-subtle">{hint}</div> : null}
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}

export function FieldRow({
  label,
  hint,
  children,
  className,
}: {
  label: React.ReactNode
  hint?: React.ReactNode
  children: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn('space-y-1.5', className)}>
      <div className="text-meta font-medium text-subtle">{label}</div>
      {children}
      {hint ? <div className="text-meta leading-5 text-subtle">{hint}</div> : null}
    </div>
  )
}

export function ToggleRow({
  label,
  hint,
  checked,
  onCheckedChange,
  ariaLabel,
  disabled,
  className,
}: {
  label: React.ReactNode
  hint?: React.ReactNode
  checked: boolean
  onCheckedChange: (checked: boolean) => void
  ariaLabel?: string
  disabled?: boolean
  className?: string
}) {
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2',
        disabled && 'cursor-not-allowed opacity-60',
        className,
      )}
    >
      <Switch checked={checked} onCheckedChange={onCheckedChange} disabled={disabled} aria-label={ariaLabel} className="mt-0.5" />
      <span className="min-w-0">
        <span className="block text-caption text-foreground">{label}</span>
        {hint ? <span className="mt-0.5 block text-meta leading-5 text-subtle">{hint}</span> : null}
      </span>
    </label>
  )
}

export function InfoTip({ children, label = '更多说明' }: { children: React.ReactNode; label?: string }) {
  return (
    <Tooltip content={children}>
      <span
        tabIndex={0}
        role="button"
        aria-label={label}
        className="inline-grid size-4 shrink-0 cursor-help place-items-center rounded-full text-subtle hover:text-foreground"
      >
        <Info className="size-3.5" />
      </span>
    </Tooltip>
  )
}

export function AdvancedDisclosure({
  title = '高级',
  description,
  children,
  defaultOpen = false,
  className,
}: {
  title?: React.ReactNode
  description?: React.ReactNode
  children: React.ReactNode
  defaultOpen?: boolean
  className?: string
}) {
  return (
    <details open={defaultOpen} className={cn('group rounded-lg border border-border bg-surface-2', className)}>
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-2 text-caption text-muted [&::-webkit-details-marker]:hidden">
        <ChevronDown className="size-3.5 -rotate-90 text-subtle transition-transform group-open:rotate-0" />
        <span className="font-medium text-foreground">{title}</span>
        {description ? <span className="text-meta text-subtle">{description}</span> : null}
      </summary>
      <div className="space-y-2.5 border-t border-border px-3 py-3">{children}</div>
    </details>
  )
}
