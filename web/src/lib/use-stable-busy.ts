import * as React from 'react'

/**
 * 后台轮询会频繁短暂进入 fetching，直接绑定状态会让标题栏闪烁。
 * 只有在请求持续超过 showAfter 时才显示，并至少保持 minVisible，避免闪一下。
 */
export function useStableBusy(active: boolean, showAfter = 600, minVisible = 800): boolean {
  const [visible, setVisible] = React.useState(false)
  const shownAt = React.useRef(0)

  React.useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined
    if (active) {
      if (visible) return
      timer = setTimeout(() => {
        shownAt.current = Date.now()
        setVisible(true)
      }, showAfter)
    } else if (visible) {
      const remaining = Math.max(0, minVisible - (Date.now() - shownAt.current))
      timer = setTimeout(() => setVisible(false), remaining)
    }
    return () => {
      if (timer) clearTimeout(timer)
    }
  }, [active, visible, showAfter, minVisible])

  return visible
}
