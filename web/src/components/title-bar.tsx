import { useEffect, useState, type CSSProperties } from 'react'
import { ChevronDown, Copy, FolderOpen, Minus, Square, X } from 'lucide-react'

import { ProjectSwitcher } from '@/components/project-switcher'
import { useAppState } from '@/features/use-app-state'
import { projectNameFromRoot } from '@/lib/utils'

/**
 * 桌面壳的自绘标题栏：拖动、项目切换、最小化/最大化/关闭。
 * 浏览器里直接不渲染，不影响 Web 形态。
 */
export function TitleBar() {
  const [desktop, setDesktop] = useState(false)
  const [maximized, setMaximized] = useState(false)
  const [open, setOpen] = useState(false)
  const { data } = useAppState()

  useEffect(() => {
    let alive = true
    fetch('/api/desktop', { cache: 'no-store' })
      .then(response => response.json())
      .then((result: { desktop?: boolean; maximized?: boolean }) => {
        if (!alive) return
        setDesktop(Boolean(result.desktop))
        setMaximized(Boolean(result.maximized))
        document.documentElement.classList.toggle('desktop-shell', Boolean(result.desktop))
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])

  if (!desktop) return null

  const project = projectNameFromRoot((data?.project as { root?: string } | undefined)?.root)

  const windowAction = async (action: 'minimize' | 'maximize' | 'close') => {
    // 桌面端直接走 Wails 原生窗口调用，不再经过业务 HTTP；
    // 这样即使封面/媒体请求把同源连接占满，关闭按钮仍然可用。
    const native = (window as unknown as {
      wails?: { Window?: { Minimise?: () => void; ToggleMaximise?: () => void; Close?: () => void } }
    }).wails?.Window
    if (native) {
      if (action === 'close') {
        native.Close?.()
        return
      }
      if (action === 'minimize') {
        native.Minimise?.()
        return
      }
      native.ToggleMaximise?.()
      setMaximized(value => !value)
      return
    }
    try {
      const response = await fetch('/api/desktop/window', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action }),
      })
      const body = await response.json()
      if (typeof body.maximized === 'boolean') setMaximized(body.maximized)
    } catch {
      // 窗口关闭时请求中断是正常的
    }
  }

  return (
    <>
      <div
        className="app-drag flex h-[38px] shrink-0 select-none items-center gap-2 border-b border-border bg-surface pl-3"
        onDoubleClick={() => windowAction('maximize')}
      >
        <button
          type="button"
          onClick={() => setOpen(true)}
          onDoubleClick={event => event.stopPropagation()}
          title="切换项目"
          className="app-no-drag ml-1 flex max-w-[320px] items-center gap-1.5 rounded-md border border-border bg-surface-2 px-2 py-1 text-meta text-muted transition-colors hover:border-border-strong hover:text-foreground"
        >
          <FolderOpen className="size-3 shrink-0" />
          <span className="truncate">{project}</span>
          <ChevronDown className="size-3 shrink-0" />
        </button>

        <div className="min-w-0 flex-1" />

        <div className="app-no-drag flex h-full items-stretch" onDoubleClick={event => event.stopPropagation()}>
          <button
            type="button"
            title="最小化"
            aria-label="最小化"
            onClick={() => windowAction('minimize')}
            style={{ '--wails-non-client-region': 'minimize' } as CSSProperties}
            className="grid w-11 place-items-center text-muted transition-colors hover:bg-surface-3 hover:text-foreground"
          >
            <Minus className="size-4" />
          </button>
          <button
            type="button"
            title={maximized ? '还原' : '最大化'}
            aria-label={maximized ? '还原' : '最大化'}
            onClick={() => windowAction('maximize')}
            style={{ '--wails-non-client-region': 'maximize' } as CSSProperties}
            className="grid w-11 place-items-center text-muted transition-colors hover:bg-surface-3 hover:text-foreground"
          >
            {maximized ? <Copy className="size-3.5" /> : <Square className="size-3.5" />}
          </button>
          <button
            type="button"
            title="关闭"
            aria-label="关闭"
            onClick={() => windowAction('close')}
            style={{ '--wails-non-client-region': 'close' } as CSSProperties}
            className="grid w-11 place-items-center text-muted transition-colors hover:bg-danger hover:text-white"
          >
            <X className="size-4" />
          </button>
        </div>
      </div>

      <ProjectSwitcher open={open} onOpenChange={setOpen} />
    </>
  )
}
