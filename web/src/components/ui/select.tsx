import * as SelectPrimitive from '@radix-ui/react-select'
import { Check, ChevronDown } from 'lucide-react'
import { cn } from '@/lib/utils'

export type SelectOption = { value: string; label: string }
export type SelectSize = 'sm' | 'md'

type SelectProps = {
  value: string
  onValueChange: (value: string) => void
  options: SelectOption[]
  placeholder?: string
  className?: string
  disabled?: boolean
  uiSize?: SelectSize
  'aria-label'?: string
}

export function Select({
  value,
  onValueChange,
  options,
  placeholder = '请选择',
  className,
  disabled,
  uiSize = 'md',
  ...rest
}: SelectProps) {
  return (
    <SelectPrimitive.Root value={value || undefined} onValueChange={onValueChange} disabled={disabled}>
      <SelectPrimitive.Trigger
        aria-label={rest['aria-label']}
        className={cn(
          'flex min-w-0 items-center justify-between gap-2 rounded-control border border-border bg-surface-2 text-foreground transition-colors hover:border-border-strong focus-visible:border-border-strong focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[color:var(--ring)] disabled:opacity-50',
          uiSize === 'sm' ? 'h-7 px-2 text-meta' : 'h-8 px-2.5 text-caption',
          className,
        )}
      >
        <SelectPrimitive.Value placeholder={<span className="text-subtle">{placeholder}</span>} />
        <SelectPrimitive.Icon asChild>
          <ChevronDown className="size-3.5 shrink-0 text-subtle" />
        </SelectPrimitive.Icon>
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content
          position="popper"
          sideOffset={5}
          className="ui-popover z-[80] max-h-[280px] min-w-[var(--radix-select-trigger-width)] overflow-hidden"
        >
          <SelectPrimitive.Viewport className="p-1">
            {options.map(option => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                className="relative flex h-7 cursor-pointer select-none items-center rounded-md pl-2.5 pr-8 text-caption text-foreground outline-none data-[highlighted]:bg-primary-soft data-[highlighted]:text-foreground"
              >
                <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                <SelectPrimitive.ItemIndicator className="absolute right-2">
                  <Check className="size-3.5 text-primary" />
                </SelectPrimitive.ItemIndicator>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}
