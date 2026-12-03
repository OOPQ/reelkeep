import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Drawer = DialogPrimitive.Root
export const DrawerClose = DialogPrimitive.Close
export const DrawerTrigger = DialogPrimitive.Trigger

export type DrawerSize = 'sm' | 'md' | 'lg' | 'full'

const drawerSizeClass: Record<DrawerSize, string> = {
  sm: 'w-[min(400px,calc(100vw-28px))]',
  md: 'w-[min(520px,calc(100vw-28px))]',
  lg: 'w-[min(720px,calc(100vw-28px))]',
  full: 'w-[min(960px,calc(100vw-28px))]',
}

type DrawerContentProps = {
  title: React.ReactNode
  description?: React.ReactNode
  footer?: React.ReactNode
  children: React.ReactNode
  className?: string
  bodyClassName?: string
  size?: DrawerSize
} & Omit<React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content>, 'children'>

export const DrawerContent = React.forwardRef<
  React.ElementRef<typeof DialogPrimitive.Content>,
  DrawerContentProps
>(({ title, description, footer, children, className, bodyClassName, size = 'md', ...props }, ref) => (
  <DialogPrimitive.Portal>
    <DialogPrimitive.Overlay className="ui-overlay" />
    <DialogPrimitive.Content ref={ref} className={cn('ui-drawer', drawerSizeClass[size], className)} {...props}>
      <div className="flex shrink-0 items-center justify-between gap-4 border-b border-border px-4 py-3">
        <div className="min-w-0">
          <DialogPrimitive.Title className="truncate text-body font-semibold tracking-[.1px]">
            {title}
          </DialogPrimitive.Title>
          {description ? (
            <DialogPrimitive.Description className="mt-0.5 truncate text-meta text-subtle">
              {description}
            </DialogPrimitive.Description>
          ) : null}
        </div>
        <DialogPrimitive.Close
          aria-label="关闭"
          className="grid size-8 shrink-0 place-items-center rounded-lg text-muted transition-colors hover:bg-surface-3 hover:text-foreground"
        >
          <X className="size-4" />
        </DialogPrimitive.Close>
      </div>
      <div className={cn('min-h-0 flex-1 overflow-auto', bodyClassName)}>{children}</div>
      {footer ? <div className="shrink-0 border-t border-border px-4 py-2.5">{footer}</div> : null}
    </DialogPrimitive.Content>
  </DialogPrimitive.Portal>
))
DrawerContent.displayName = 'DrawerContent'
