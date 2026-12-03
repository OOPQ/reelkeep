import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

const badgeVariants = cva(
  'inline-flex items-center gap-1 whitespace-nowrap rounded-full border px-2 py-0.5 text-meta leading-[1.45]',
  {
    variants: {
      tone: {
        default: 'border-border bg-surface-2 text-muted',
        neutral: 'border-border bg-surface-2 text-muted',
        primary: 'tone-primary',
        success: 'tone-success',
        warning: 'tone-warning',
        danger: 'tone-danger',
        // 兼容旧调用
        ok: 'tone-success',
        new: 'tone-primary',
        live: 'tone-warning',
        bad: 'tone-danger',
        muted: 'border-border bg-surface-2 text-subtle',
      },
    },
    defaultVariants: { tone: 'default' },
  },
)

export function Badge({
  className,
  tone,
  ...props
}: React.HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ tone }), className)} {...props} />
}
