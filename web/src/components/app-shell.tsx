import * as React from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  ChevronDown,
  CircleHelp,
  FolderOpen,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Search,
  Settings,
  Sun,
} from 'lucide-react'
import { useQueryClient } from '@tanstack/react-query'
import { useAppState } from '@/features/use-app-state'
import { useUiStore } from '@/store/ui'
import type { DownloadItem, MediaConfig, Row } from '@/types'
import { useLibraryActions } from '@/features/library/use-library-actions'
import { PreviewProvider, usePreview } from '@/features/preview/preview-provider'
import { playDownloadChime } from '@/lib/sound'
import { cn, formatCount, projectNameFromRoot, setCoverBase } from '@/lib/utils'
import { toast } from 'sonner'
import { IconButton } from '@/components/ui/icon-button'
import { ShortcutHelp } from '@/components/shortcut-help'
import { CommandPalette } from '@/components/command-palette'
import { TitleBar } from '@/components/title-bar'
import { ProjectSwitcher } from '@/components/project-switcher'
import { TaskCenter } from '@/components/task-center'
import { PageSkeleton } from '@/components/layout/state'
import { NAV_GROUPS, type NavItem } from '@/lib/nav'
import { useHotkeys } from '@/lib/hotkeys'
import { ToolSetupBanner } from '@/features/tools/tool-status'

const PreviewDialog = React.lazy(() => import('@/features/library/preview-dialog').then(m => ({ default: m.PreviewDialog })))

function RouteFallback() {
  return <PageSkeleton rows={3} stats />
}

function Brand({
  collapsed,
  projectName,
  onSwitch,
}: {
  collapsed: boolean
  projectName: string
  onSwitch: () => void
}) {
  return (
    <div className={cn('flex items-center gap-3 px-1 py-1', collapsed && 'justify-center px-0')}>
      <button
        type="button"
        onClick={onSwitch}
        title={`切换项目：${projectName}`}
        aria-label="切换项目"
        className="shrink-0 rounded-[12px] transition-transform hover:scale-[1.03] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--ring)]"
      >
        <img
          src="/api/logo"
          alt="Reelkeep"
          className="size-11 rounded-[12px] object-cover shadow-card"
        />
      </button>
      {!collapsed ? (
        <div className="min-w-0 flex-1">
          <b className="block text-body leading-tight tracking-[.2px]">Reelkeep</b>
          <button
            type="button"
            onClick={onSwitch}
            title={`切换项目：${projectName}`}
            className="mt-1 flex h-7 w-full items-center gap-1.5 rounded-control border border-border bg-surface-2 px-2 text-left text-meta text-subtle transition-colors hover:border-border-strong hover:text-foreground"
          >
            <FolderOpen className="size-3 shrink-0" />
            <span className="min-w-0 flex-1 truncate">{projectName || '选择项目'}</span>
            <ChevronDown className="size-3 shrink-0" />
          </button>
        </div>
      ) : null}
    </div>
  )
}

function Sidebar() {
  const collapsed = useUiStore(state => state.sidebarCollapsed)
  const { data } = useAppState()
  const stats = data?.stats
  const [projectOpen, setProjectOpen] = React.useState(false)
  const projectName = projectNameFromRoot((data?.project as { root?: string } | undefined)?.root)

  const counts: Partial<Record<NonNullable<NavItem['countKey']>, number>> = {
    queue: (data?.download?.items || []).filter(
      item => item.state === 'downloading' || item.state === 'queued' || item.state === 'paused',
    ).length,
    bin: stats?.recycled || 0,
  }

  return (
    <aside
      className={cn(
        'flex h-full shrink-0 flex-col border-r border-border bg-background-2 px-2.5 py-3 transition-[width] duration-200',
        collapsed ? 'w-16' : 'w-[216px]',
      )}
    >
      <Brand collapsed={collapsed} projectName={projectName} onSwitch={() => setProjectOpen(true)} />

      <div className="mt-3 flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto ui-scroll">
        {NAV_GROUPS.map(group => (
          <div key={group.id} className="flex flex-col gap-0.5">
            <div className={cn('px-2 pb-1 pt-3 text-meta tracking-[.8px] text-subtle', collapsed && 'hidden')}>
              {group.label}
            </div>
            <nav aria-label={`${group.label}菜单`} className="flex flex-col gap-0.5">
              {group.items.map(item => (
                <SideLink
                  key={item.key}
                  item={item}
                  collapsed={collapsed}
                  count={item.countKey ? counts[item.countKey] : undefined}
                />
              ))}
            </nav>
          </div>
        ))}
      </div>

      <div className="mt-2 border-t border-border pt-2">
        <div className={cn('flex items-center gap-2 px-2 py-1', collapsed && 'justify-center px-0')}>
          <span
            className={cn('size-1.5 shrink-0 rounded-full', data?.ok ? 'bg-success' : 'bg-danger')}
            aria-hidden="true"
          />
          {!collapsed ? (
            <span className="min-w-0 truncate text-meta text-subtle">
              {formatCount(stats?.total || 0)} 条 · {formatCount(stats?.done || 0)} 已下载
            </span>
          ) : null}
        </div>
      </div>

      <ProjectSwitcher open={projectOpen} onOpenChange={setProjectOpen} />
    </aside>
  )
}

function SideLink({
  item,
  collapsed,
  count,
}: {
  item: NavItem
  collapsed: boolean
  count?: number
}) {
  const Icon = item.icon
  const { pathname } = useLocation()
  const matchesExtra = item.matchPaths?.some(path => pathname === path || pathname.startsWith(path + '/')) ?? false
  return (
    <NavLink
      to={item.to}
      end={item.to === '/'}
      title={collapsed ? item.label : undefined}
      className={({ isActive }) =>
        cn(
          'group relative flex h-8 items-center gap-2.5 rounded-control border px-2.5 text-caption transition-colors',
          collapsed && 'justify-center px-0',
          isActive || matchesExtra
            ? 'border-primary-soft-border bg-primary-soft text-foreground'
            : 'border-transparent text-muted hover:bg-surface-2 hover:text-foreground',
        )
      }
    >
      <Icon className="size-4 shrink-0 opacity-80" />
      {!collapsed ? <span className="truncate">{item.label}</span> : null}
      {!collapsed && count ? (
        <span className="ml-auto rounded-full border border-border bg-surface-2 px-1.5 text-meta leading-4 text-subtle">
          {formatCount(count)}
        </span>
      ) : null}
      {collapsed && count ? (
        <span className="absolute right-1 top-1 size-1.5 rounded-full bg-primary" />
      ) : null}
    </NavLink>
  )
}

function Topbar({ onHelp, onCommand }: { onHelp: () => void; onCommand: () => void }) {
  const collapsed = useUiStore(state => state.sidebarCollapsed)
  const toggleSidebar = useUiStore(state => state.toggleSidebar)
  const theme = useUiStore(state => state.theme)
  const setTheme = useUiStore(state => state.setTheme)
  const { data, isFetching } = useAppState()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const coverBase = data?.coverBase

  React.useEffect(() => {
    if (!coverBase) return
    setCoverBase(coverBase)
    useUiStore.getState().bumpCoverRev()
  }, [coverBase])

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 border-b border-border px-3">
      <IconButton
        label={collapsed ? '展开主菜单' : '收起主菜单'}
        size="sm"
        onClick={toggleSidebar}
        className="border-transparent bg-transparent"
      >
        {collapsed ? <PanelLeftOpen className="size-4" /> : <PanelLeftClose className="size-4" />}
      </IconButton>

      <button
        type="button"
        onClick={onCommand}
        data-testid="command-trigger"
        className="hidden h-8 w-[280px] items-center gap-2 rounded-control border border-border bg-surface-2 px-2.5 text-left text-meta text-subtle transition-colors hover:border-border-strong hover:text-foreground sm:flex"
        aria-label="打开命令面板"
      >
        <Search className="size-3.5 shrink-0" />
        <span className="min-w-0 flex-1 truncate">搜索或执行命令</span>
        <kbd className="shrink-0 rounded border border-border px-1 py-0.5 font-mono text-meta text-subtle">Ctrl K</kbd>
      </button>
      <IconButton label="命令面板" size="sm" onClick={onCommand} className="sm:hidden">
        <Search className="size-4" />
      </IconButton>

      <div className="min-w-0 flex-1" />

      <span
        data-testid="app-status"
        className="hidden items-center gap-1.5 rounded-full border border-border bg-surface-2 px-2.5 py-1 text-meta text-subtle md:flex"
      >
        <span className={cn('size-1.5 rounded-full', data?.ok ? 'bg-success' : 'bg-danger')} />
        {data?.ok ? '在线' : '离线'}
      </span>
      <TaskCenter />
      <IconButton
        label={isFetching ? '刷新中' : '刷新'}
        size="sm"
        onClick={() => qc.invalidateQueries({ queryKey: ['state'] })}
        disabled={isFetching}
      >
        <RefreshCw className={cn('size-4', isFetching && 'animate-spin')} />
      </IconButton>
      <IconButton label="主题" size="sm" onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}>
        {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
      </IconButton>
      <IconButton label="快捷键" size="sm" onClick={onHelp}>
        <CircleHelp className="size-4" />
      </IconButton>
      <IconButton label="设置" size="sm" onClick={() => navigate('/settings')}>
        <Settings className="size-4" />
      </IconButton>
    </header>
  )
}

function PreviewHost({
  rows,
  downloadItems,
  media,
  playerVolume,
  playerMuted,
  playerPlayMode,
  onFav,
}: {
  rows: Row[]
  downloadItems: DownloadItem[]
  media?: MediaConfig
  playerVolume?: number
  playerMuted?: boolean
  playerPlayMode?: string
  onFav: (row: Row) => void
}) {
  const { session, navigate, close, removeRow } = usePreview()
  const resolvedRows = React.useMemo(() => {
    if (!session) return []
    const latest = new Map(rows.map(row => [row.token, row]))
    return session.rows.map(row => latest.get(row.token) || row)
  }, [rows, session])
  const token = session?.token || null
  const downloadItem = token ? downloadItems.find(item => item.token === token) : undefined
  if (!session || !token) return null
  return (
    <React.Suspense fallback={null}>
      <PreviewDialog
        rows={resolvedRows}
        token={token}
        autoplay={session.autoplay}
        media={media}
        downloadItem={downloadItem}
        playerVolume={playerVolume}
        playerMuted={playerMuted}
        playerPlayMode={playerPlayMode}
        onClose={close}
        onNavigate={navigate}
        onFav={onFav}
        onRemoveRow={removeRow}
      />
    </React.Suspense>
  )
}

export function AppShell() {
  const theme = useUiStore(state => state.theme)
  const setTheme = useUiStore(state => state.setTheme)
  const { data } = useAppState()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const actions = useLibraryActions()
  const bumpCoverRev = useUiStore(state => state.bumpCoverRev)
  const lastCoverRev = React.useRef<number | null>(null)
  const wasRunning = React.useRef(false)
  const lastResult = React.useRef('')
  const downloadWasRunning = React.useRef(false)
  const lastDownloadResult = React.useRef('')
  const lastDownloadCounts = React.useRef({ done: 0, failed: 0 })
  const [helpOpen, setHelpOpen] = React.useState(false)
  const [commandOpen, setCommandOpen] = React.useState(false)

  React.useEffect(() => {
    const next = data?.coverRev
    if (typeof next !== 'number') return
    if (lastCoverRev.current == null) {
      lastCoverRev.current = next
      return
    }
    if (next !== lastCoverRev.current) {
      lastCoverRev.current = next
      bumpCoverRev()
    }
  }, [data?.coverRev, bumpCoverRev])

  React.useEffect(() => {
    const download = data?.download
    if (!download) return
    if (download.running) {
      downloadWasRunning.current = true
      lastDownloadCounts.current = { done: download.done || 0, failed: download.failed || 0 }
      return
    }
    if (!downloadWasRunning.current) return
    downloadWasRunning.current = false
    // 单条暂停/取消也会让 running 变 false；只有完成或失败数量真的增加才提示
    const prev = lastDownloadCounts.current
    if ((download.done || 0) <= prev.done && (download.failed || 0) <= prev.failed) return
    const key = `${download.phase || ''}|${download.done || 0}|${download.failed || 0}|${download.bytes || 0}`
    if (key === lastDownloadResult.current) return
    lastDownloadResult.current = key
    const items = download.items || []
    const current = items.filter(item => !item.history)
    const done = current.filter(item => item.state === 'done').length
    const failed = current.filter(item => item.state === 'failed' || item.state === 'dead').length
    if (download.phase === 'error') {
      toast.error('下载失败', {
        description: download.errors?.[0]?.error || '下载进程异常结束',
        duration: 8000,
        action: { label: '查看队列', onClick: () => navigate('/queue?tab=failed') },
      })
      return
    }
    playDownloadChime()
    toast.success(failed > 0 ? '下载结束' : '下载完成', {
      description: `${done || download.done || 0} 完成${failed ? ` · ${failed} 失败` : ''}`,
      duration: 7000,
      action: { label: '查看已完成', onClick: () => navigate('/queue?tab=done') },
    })
  }, [data?.download, data?.download?.running, data?.download?.done, data?.download?.failed, data?.download?.phase, data?.download?.items, navigate])

  useHotkeys([
    {
      combo: 'mod+k',
      handler: event => {
        event.preventDefault()
        setCommandOpen(true)
      },
    },
    {
      combo: 'mod+n',
      handler: event => {
        event.preventDefault()
        navigate('/acquire')
      },
    },
    {
      combo: '?',
      handler: event => {
        event.preventDefault()
        setHelpOpen(true)
      },
    },
  ])

  React.useEffect(() => {
    setTheme(theme)
  }, [theme, setTheme])

  React.useEffect(() => {
    const job = data?.job
    if (!job) return
    if (job.running) {
      wasRunning.current = true
      return
    }
    let pending = false
    try {
      pending = sessionStorage.getItem('pektino.scrapePending') === '1'
    } catch {}
    let pendingAt = 0
    try {
      pendingAt = Number(sessionStorage.getItem('pektino.scrapePendingAt') || 0)
    } catch {}
    if (!wasRunning.current && !pending) return
    const progress = job.progress
    if (!progress || (progress.phase !== 'done' && progress.phase !== 'failed')) return
    const key = `${progress.at || ''}|${progress.phase}|${progress.staged || 0}|${progress.added || 0}|${progress.updated || 0}|${progress.count || 0}`
    if (key === lastResult.current) return
    if (pending && progress.finishedAt && pendingAt && progress.finishedAt < pendingAt - 3000) return
    lastResult.current = key
    wasRunning.current = false
    try {
      sessionStorage.removeItem('pektino.scrapePending')
      sessionStorage.removeItem('pektino.scrapePendingAt')
    } catch {}
    if (progress.phase === 'failed') {
      toast.error('抓取失败', { description: progress.error || '任务没有正常完成', duration: 7000 })
      return
    }
    const title = progress.kind === 'import' ? '导入完成' : '抓取完成'
    const staged = Number(progress.staged) || 0
    const failedLinks = Number(progress.failed) || 0
    const desc = [staged ? `采集箱 ${staged} 条` : '', failedLinks ? `${failedLinks} 条链接失败` : ''].filter(Boolean).join(' · ')
    if (progress.kind !== 'import') {
      void qc.invalidateQueries({ queryKey: ['inbox'] })
      toast.success(title, {
        description: desc || '没有新的采集项',
        duration: 7000,
        action: staged ? { label: '去采集箱', onClick: () => navigate('/inbox') } : undefined,
      })
      return
    }
    void qc.invalidateQueries({ queryKey: ['library-rows'] })
    void qc.invalidateQueries({ queryKey: ['library-row-tokens'] })
    toast.success(`${title}：新增 ${progress.added || 0}，更新 ${progress.updated || 0}`, {
      description: desc || undefined,
      duration: 7000,
    })
  }, [data?.job, data?.job?.running, data?.job?.progress?.phase, data?.job?.progress?.at, qc, navigate])

  return (
    <PreviewProvider>
      <div className="flex h-screen flex-col overflow-hidden">
        <TitleBar />
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <Sidebar />
          <ShortcutHelp open={helpOpen} onOpenChange={setHelpOpen} />
          <CommandPalette open={commandOpen} onOpenChange={setCommandOpen} />
          <div className="flex min-w-0 flex-1 flex-col">
            <Topbar onHelp={() => setHelpOpen(true)} onCommand={() => setCommandOpen(true)} />
            <ToolSetupBanner />
            <main data-scroll-root className="min-h-0 flex-1 overflow-auto">
              <React.Suspense fallback={<RouteFallback />}>
                <Outlet />
              </React.Suspense>
            </main>
          </div>
        </div>
      </div>
      <PreviewHost
        rows={data?.rows || []}
        downloadItems={data?.download?.items || []}
        media={data?.media}
        playerVolume={data?.settings?.playerVolume}
        playerMuted={data?.settings?.playerMuted}
        playerPlayMode={data?.settings?.playerPlayMode}
        onFav={row => actions.fav([row.token], row.fav !== '1')}
      />
    </PreviewProvider>
  )
}
