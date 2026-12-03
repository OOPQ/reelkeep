import * as React from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { Activity, Download, Layers, Moon, RefreshCw, Search, Settings, Sun, type LucideIcon } from 'lucide-react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useUiStore } from '@/store/ui'
import { NAV_ITEMS } from '@/lib/nav'
import { cn } from '@/lib/utils'

type Item = {
  key: string
  label: string
  hint?: string
  keywords?: string[]
  group: '页面' | '操作' | '搜索'
  icon: LucideIcon
  run: () => void
}

export function CommandPalette({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const theme = useUiStore(state => state.theme)
  const setTheme = useUiStore(state => state.setTheme)
  const [query, setQuery] = React.useState('')
  const [activeIndex, setActiveIndex] = React.useState(0)

  React.useEffect(() => {
    if (!open) {
      setQuery('')
      setActiveIndex(0)
    }
  }, [open])

  const go = (to: string) => {
    onOpenChange(false)
    navigate(to)
  }

  const items: Item[] = [
    ...NAV_ITEMS.map(item => ({
      key: `page:${item.key}`,
      label: item.label,
      hint: item.to,
      keywords: item.keywords,
      group: '页面' as const,
      icon: item.icon,
      run: () => go(item.to),
    })),
    {
      key: 'action:acquire',
      label: '获取数据',
      hint: '榜单 / 链接 / 本地视频',
      group: '操作',
      icon: Download,
      run: () => go('/acquire'),
    },
    {
      key: 'action:diagnostics',
      label: '打开诊断信息',
      hint: '版本、日志、接口与导出',
      group: '操作',
      icon: Activity,
      run: () => go('/diagnostics'),
    },
    {
      key: 'action:refresh',
      label: '刷新当前数据',
      hint: '重新拉取台账',
      group: '操作',
      icon: RefreshCw,
      run: () => {
        void qc.invalidateQueries({ queryKey: ['state'] })
        onOpenChange(false)
      },
    },
    {
      key: 'action:theme',
      label: theme === 'dark' ? '切换到亮色主题' : '切换到暗色主题',
      hint: '外观',
      group: '操作',
      icon: theme === 'dark' ? Sun : Moon,
      run: () => {
        setTheme(theme === 'dark' ? 'light' : 'dark')
        onOpenChange(false)
      },
    },
    {
      key: 'action:settings',
      label: '打开设置',
      hint: '路径 / 下载 / 外观',
      group: '操作',
      icon: Settings,
      run: () => go('/settings'),
    },
    {
      key: 'action:collections',
      label: '打开合集',
      hint: '整理',
      group: '操作',
      icon: Layers,
      run: () => go('/collections'),
    },
  ]

  const needle = query.trim().toLowerCase()
  const filtered = needle
    ? items.filter(item => `${item.label} ${item.hint || ''} ${(item.keywords || []).join(' ')}`.toLowerCase().includes(needle))
    : items

  const searchItem: Item | null = needle
    ? {
        key: 'search:library',
        label: `在媒体库搜索「${query.trim()}」`,
        hint: 'Enter',
        group: '搜索',
        icon: Search,
        run: () => go(`/?q=${encodeURIComponent(query.trim())}`),
      }
    : null

  const visible = searchItem ? [searchItem, ...filtered] : filtered

  React.useEffect(() => {
    setActiveIndex(0)
  }, [needle])

  const runAt = (index: number) => {
    const item = visible[index]
    if (item) item.run()
  }

  const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setActiveIndex(index => Math.min(visible.length - 1, index + 1))
      return
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActiveIndex(index => Math.max(0, index - 1))
      return
    }
    if (event.key === 'Enter') {
      event.preventDefault()
      runAt(activeIndex)
    }
  }

  let lastGroup = ''

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title="命令面板" description="输入页面或操作；↑↓ 选择，Enter 执行" size="md">
        <div className="p-2">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-subtle" />
            <Input
              autoFocus
              value={query}
              onChange={event => setQuery(event.target.value)}
              onKeyDown={onKeyDown}
              placeholder="搜索页面、操作或直接搜索媒体库…"
              className="pl-8"
              aria-label="命令面板搜索"
              data-testid="command-palette-input"
            />
          </div>
          <div className="mt-2 max-h-[360px] overflow-auto" role="listbox" aria-label="命令列表">
            {visible.length ? (
              visible.map((item, index) => {
                const Icon = item.icon
                const showGroup = item.group !== lastGroup
                lastGroup = item.group
                return (
                  <React.Fragment key={item.key}>
                    {showGroup ? <div className="px-2 pb-1 pt-2 text-meta text-subtle">{item.group}</div> : null}
                    <button
                      type="button"
                      role="option"
                      aria-selected={index === activeIndex}
                      onMouseEnter={() => setActiveIndex(index)}
                      onClick={() => item.run()}
                      className={cn(
                        'flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-caption transition-colors',
                        index === activeIndex
                          ? 'bg-surface-3 text-foreground'
                          : 'text-muted hover:bg-surface-3 hover:text-foreground',
                      )}
                    >
                      <Icon className="size-3.5 shrink-0 opacity-70" />
                      <span className="min-w-0 flex-1 truncate">{item.label}</span>
                      {item.hint ? <span className="shrink-0 text-meta text-subtle">{item.hint}</span> : null}
                    </button>
                  </React.Fragment>
                )
              })
            ) : (
              <div className="px-2 py-8 text-center text-meta text-subtle">没有匹配项</div>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
