import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

export const buttonVariants = cva(
  'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-control border font-medium transition-colors select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--ring)] disabled:pointer-events-none disabled:opacity-45',
  {
    variants: {
      variant: {
        default: 'border-primary bg-primary text-on-primary hover:brightness-110',
        outline: 'border-border bg-surface-2 text-foreground hover:border-border-strong hover:bg-surface-3',
        ghost: 'border-transparent bg-transparent text-muted hover:bg-surface-3 hover:text-foreground',
        danger: 'border-danger-soft-border bg-danger-soft text-danger hover:brightness-110',
      },
      size: {
        sm: 'h-7 px-2.5 text-meta',
        md: 'h-8 px-3 text-caption',
        lg: 'h-9 px-4 text-caption',
        icon: 'size-8 p-0',
        'icon-sm': 'size-7 rounded-lg p-0',
      },
    },
    defaultVariants: { variant: 'default', size: 'md' },
  },
)

export type ButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> &
  VariantProps<typeof buttonVariants> & { asChild?: boolean }

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : 'button'
    return <Comp ref={ref} className={cn(buttonVariants({ variant, size }), className)} {...props} />
  },
)
Button.displayName = 'Button'
