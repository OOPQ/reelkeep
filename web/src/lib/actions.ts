import * as React from 'react'
import { useQueryClient, type QueryKey } from '@tanstack/react-query'
import { toast } from 'sonner'

export function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message
  return String(error || '未知错误')
}

type ActionOptions = {
  success?: string
  error?: string
  invalidate?: QueryKey[]
}

/**
 * 统一写操作：成功 toast、失败 toast、可选失效 query。
 * 业务错误请先在 fn 里用 assertApiOk/响应判断抛出。
 */
export function useAction() {
  const qc = useQueryClient()
  return React.useCallback(
    async <T,>(fn: () => Promise<T>, options: ActionOptions = {}): Promise<T | undefined> => {
      try {
        const result = await fn()
        if (options.success) toast.success(options.success)
        if (options.invalidate?.length) {
          await Promise.all(options.invalidate.map(queryKey => qc.invalidateQueries({ queryKey })))
        }
        return result
      } catch (error) {
        const message = errorMessage(error)
        toast.error(options.error ? `${options.error}：${message}` : message)
        return undefined
      }
    },
    [qc],
  )
}
