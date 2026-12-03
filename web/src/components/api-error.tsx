import { RotateCcw } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

// 统一的接口错误提示：不要把它显示成“空数据”，否则用户会以为内容没了。
export function ApiError({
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
  const message = error instanceof Error ? error.message : String(error || '未知错误')
  return (
    <div className={cn('tone-danger rounded-card border p-6', className)}>
      <div className="text-meta tracking-[.6px]">API ERROR</div>
      <div className="mt-1 text-title-sm">{title}</div>
      <div className="mt-1.5 max-w-[560px] text-caption leading-5 text-muted">{message}</div>
      {onRetry ? (
        <Button className="mt-3" size="sm" variant="outline" onClick={onRetry} disabled={busy}>
          <RotateCcw className={cn('size-3.5', busy && 'animate-spin')} /> 重试
        </Button>
      ) : null}
    </div>
  )
}
