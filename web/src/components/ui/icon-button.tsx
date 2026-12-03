import * as React from 'react'
import { cn } from '@/lib/utils'
import { Button, type ButtonProps } from './button'
import { Tooltip } from './tooltip'

type IconButtonProps = Omit<ButtonProps, 'size' | 'variant' | 'children'> & {
  label: string
  children: React.ReactNode
  tone?: 'default' | 'danger'
  size?: 'default' | 'sm' | 'lg'
}

export function IconButton({
  label,
  children,
  tone = 'default',
  size = 'default',
  className,
  ...props
}: IconButtonProps) {
  const sizeClass = size === 'sm' ? 'size-7 rounded-lg' : size === 'lg' ? 'size-9 rounded-lg' : 'size-8'
  return (
    <Tooltip content={label}>
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={label}
        className={cn(
          'bg-surface-2 text-muted hover:text-foreground',
          tone === 'danger' && 'text-danger hover:border-danger-soft-border hover:bg-danger-soft',
          sizeClass,
          className,
        )}
        {...props}
      >
        {children}
      </Button>
    </Tooltip>
  )
}
