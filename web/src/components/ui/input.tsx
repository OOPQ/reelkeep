import * as React from 'react'
import { cn } from '@/lib/utils'

export type FieldSize = 'sm' | 'md'

const sizeClass: Record<FieldSize, string> = {
  sm: 'h-7 px-2 text-meta',
  md: 'h-8 px-2.5 text-caption',
}

export const Input = React.forwardRef<
  HTMLInputElement,
  React.InputHTMLAttributes<HTMLInputElement> & { uiSize?: FieldSize }
>(({ className, uiSize = 'md', ...props }, ref) => (
  <input
    ref={ref}
    className={cn(
      'w-full rounded-control border border-border bg-surface-2 text-foreground transition-colors placeholder:text-subtle hover:border-border-strong focus-visible:border-border-strong focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[color:var(--ring)]',
      sizeClass[uiSize],
      className,
    )}
    {...props}
  />
))
Input.displayName = 'Input'
