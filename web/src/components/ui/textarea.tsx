import * as React from 'react'
import { cn } from '@/lib/utils'

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <textarea
      ref={ref}
      className={cn(
        'w-full resize-y rounded-control border border-border bg-surface-2 px-2.5 py-2 text-caption leading-5 text-foreground placeholder:text-subtle focus-visible:border-border-strong focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[color:var(--ring)]',
        className,
      )}
      {...props}
    />
  ),
)
Textarea.displayName = 'Textarea'
