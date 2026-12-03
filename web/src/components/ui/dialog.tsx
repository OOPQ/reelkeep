import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger
export const DialogClose = DialogPrimitive.Close

export type DialogSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | 'full'

const sizeClass: Record<DialogSize, string> = {
  xs: 'w-[min(520px,calc(100vw-40px))]',
  sm: 'w-[min(440px,calc(100vw-40px))]',
  md: 'w-[min(680px,calc(100vw-48px))]',
  lg: 'w-[min(920px,calc(100vw-48px))]',
  xl: 'w-[min(1120px,calc(100vw-48px))]',
  full: 'w-[min(1440px,calc(100vw-32px))]',
}

type DialogContentProps = {
  title: React.ReactNode
  description?: React.ReactNode
  footer?: React.ReactNode
  children: React.ReactNode
  className?: string
  bodyClassName?: string
  hideClose?: boolean
  size?: DialogSize
} & Omit<React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content>, 'children'>

export const DialogContent = React.forwardRef<
  React.ElementRef<typeof DialogPrimitive.Content>,
  DialogContentProps
>(({ title, description, footer, children, className, bodyClassName, hideClose, size = 'md', onPointerDownOutside, onInteractOutside, onFocusOutside, ...props }, ref) => {
  // 点击 Sonner toast（关闭按钮/操作）不应被当成「点击弹窗外部」而关掉弹窗
  const fromToast = (e: { target: EventTarget | null }) =>
    e.target instanceof Element && !!e.target.closest('[data-sonner-toaster]')
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="ui-overlay" />
      <DialogPrimitive.Content
        ref={ref}
        className={cn('ui-dialog', sizeClass[size], className)}
        onPointerDownOutside={e => {
          if (fromToast(e)) {
            e.preventDefault()
            return
          }
          onPointerDownOutside?.(e)
        }}
        onInteractOutside={e => {
          if (fromToast(e)) {
            e.preventDefault()
            return
          }
          onInteractOutside?.(e)
        }}
        onFocusOutside={e => {
          if (fromToast(e)) {
            e.preventDefault()
            return
          }
          onFocusOutside?.(e)
        }}
        {...props}
      >
        <div className="flex shrink-0 items-center justify-between gap-4 border-b border-border px-4 py-3">
          <div className="min-w-0">
            <DialogPrimitive.Title className="truncate text-body font-semibold tracking-[.1px] text-foreground">
              {title}
            </DialogPrimitive.Title>
            {description ? (
              <DialogPrimitive.Description className="mt-0.5 truncate text-meta text-subtle">
                {description}
              </DialogPrimitive.Description>
            ) : null}
          </div>
          {!hideClose ? (
            <DialogPrimitive.Close
              aria-label="关闭"
              className="grid size-8 shrink-0 place-items-center rounded-lg text-muted transition-colors hover:bg-surface-3 hover:text-foreground"
            >
              <X className="size-4" />
            </DialogPrimitive.Close>
          ) : null}
        </div>
        <div className={cn('min-h-0 flex-1 overflow-auto', bodyClassName)}>{children}</div>
        {footer ? (
          <div className="flex shrink-0 items-center justify-between gap-3 border-t border-border px-4 py-2.5">
            {footer}
          </div>
        ) : null}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
})
DialogContent.displayName = 'DialogContent'
