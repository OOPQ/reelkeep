import * as React from 'react'
import { useSearchParams } from 'react-router-dom'

/**
 * URL 查询参数状态：默认值不写入 URL，patch 只改传入的字段。
 * 用于媒体库/榜单/采集箱，让刷新与前进后退保持筛选。
 */
export function useQueryState<T extends Record<string, string>>(defaults: T) {
  const [params, setParams] = useSearchParams()
  const defaultsRef = React.useRef(defaults)
  defaultsRef.current = defaults

  const values = React.useMemo(() => {
    const out = { ...defaultsRef.current } as T
    for (const key of Object.keys(defaultsRef.current)) {
      const value = params.get(key)
      if (value !== null) {
        ;(out as Record<string, string>)[key] = value
      }
    }
    return out
  }, [params])

  const patch = React.useCallback(
    (next: Partial<T>) => {
      setParams(
        prev => {
          const out = new URLSearchParams(prev)
          const defaultsRecord = defaultsRef.current as Record<string, string>
          for (const [key, raw] of Object.entries(next)) {
            const value = raw == null ? '' : String(raw)
            if (value && value !== defaultsRecord[key]) out.set(key, value)
            else out.delete(key)
          }
          return out
        },
        { replace: true },
      )
    },
    [setParams],
  )

  const reset = React.useCallback(() => {
    setParams(
      prev => {
        const out = new URLSearchParams(prev)
        for (const key of Object.keys(defaultsRef.current)) out.delete(key)
        return out
      },
      { replace: true },
    )
  }, [setParams])

  return [values, patch, reset] as const
}
