import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import {
  Activity,
  Ban,
  BarChart3,
  ChevronDown,
  Download,
  Loader2,
  Pause,
  Play,
  ScanSearch,
  Search,
  Wrench,
} from 'lucide-react'
import { toast } from 'sonner'
import { assertApiOk, post } from '@/lib/api'
import { confirmAction } from '@/store/confirm'
import { cn, formatBytes } from '@/lib/utils'
import type { Task, TaskAction } from '@/features/tasks/types'
import { useTasks } from '@/features/tasks/use-tasks'
import { formatElapsed, phaseLabel, stateLabel, taskPercent, taskProgress } from '@/features/tasks/task-utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

function speedLabel(speed?: number): string {
  if (!speed || speed <= 0) return ''
  const mb = speed / 1048576
  return `${mb < 0.01 ? '<0.01' : mb.toFixed(1)} MB/s`
}

function TaskProgress({ value, indeterminate }: { value?: number; indeterminate?: boolean }) {
  return (
    <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[color:color-mix(in_srgb,var(--foreground)_8%,transparent)]">
      {indeterminate ? (
        <div className="h-full w-1/3 animate-pulse rounded-full bg-[color:var(--primary)]" />
      ) : (
        <div
          className="h-full rounded-full bg-[color:var(--primary)] transition-[width] duration-300"
          style={{ width: `${Math.max(0, Math.min(100, value || 0))}%` }}
        />
      )}
    </div>
  )
}

function kindIcon(kind: string): React.ReactNode {
  switch (kind) {
    case 'scrape': return <Search className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
    case 'chart': return <BarChart3 className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
    case 'dedupe': return <ScanSearch className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
    case 'download': return <Download className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
    case 'tools': return <Wrench className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
    default: return <Activity className="size-3.5 shrink-0 text-[color:var(--primary-2)]" />
  }
}

function actionIcon(id: string): React.ReactNode {
  switch (id) {
    case 'cancel': return <Ban className="size-3" />
    case 'pause': return <Pause className="size-3" />
    case 'resume': return <Play className="size-3" />
    default: return <Activity className="size-3" />
  }
}

function TaskCard({
  task,
  pending,
  onAction,
  onOpen,
}: {
  task: Task
  pending: string
  onAction: (task: Task, action: TaskAction) => void
  onOpen: (task: Task) => void
}) {
  const progress = taskProgress(task)
  const download = task.kind === 'download'
  const detail = task.subtitle || phaseLabel(task.phase)
  const elapsed = formatElapsed(task.elapsedSeconds)
  const title = (
    <>
      <div className="truncate text-[11px] font-medium">{task.title}</div>
      <div className="truncate text-[9px] text-[color:var(--subtle)]">
        {[detail, elapsed].filter(Boolean).join(' · ')}
      </div>
    </>
  )

  return (
    <div className="rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)]/70 p-2.5">
      <div className="flex min-w-0 items-center gap-2">
        {kindIcon(task.kind)}
        {task.href ? (
          <button type="button" className="min-w-0 flex-1 text-left" onClick={() => onOpen(task)}>
            {title}
          </button>
        ) : (
          <div className="min-w-0 flex-1">{title}</div>
        )}
        <span className="shrink-0 text-[9px] text-[color:var(--subtle)]">{stateLabel(task)}</span>
        {(task.actions || []).map(action => {
          const key = `${task.id}:${action.id}`
          return (
            <Button
              key={action.id}
              size="icon-sm"
              variant="ghost"
              className={cn('size-6', action.danger && 'text-[color:var(--subtle)] hover:text-[color:var(--danger)]')}
              title={action.label}
              aria-label={action.label}
              disabled={pending === key}
              onClick={() => onAction(task, action)}
            >
              {actionIcon(action.id)}
            </Button>
          )
        })}
      </div>
      <TaskProgress value={progress.value} indeterminate={progress.indeterminate} />
      <div className="mt-1 flex items-center gap-2 text-[9px] text-[color:var(--subtle)]">
        {download ? (
          <span>
            {formatBytes(task.progress.bytes || 0)}
            {task.progress.totalBytes ? ` / ${formatBytes(task.progress.totalBytes)}` : ''}
            {speedLabel(task.progress.speed) ? ` · ${speedLabel(task.progress.speed)}` : ''}
          </span>
        ) : task.progress.total > 0 ? (
          <span>{task.progress.done}/{task.progress.total}</span>
        ) : null}
        {task.state === 'failed' && task.error ? <span className="truncate text-[color:var(--danger)]">{task.error}</span> : null}
      </div>
    </div>
  )
}

export function TaskCenter() {
  const { data } = useTasks()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [open, setOpen] = React.useState(false)
  const [pending, setPending] = React.useState('')
  const rootRef = React.useRef<HTMLDivElement>(null)

  React.useEffect(() => {
    if (!open) return
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  const tasks = data?.tasks || []
  const downloads = tasks.filter(task => task.kind === 'download')
  const visibleDownloads = downloads.slice(0, 4)
  const primary = tasks.filter(task => task.kind !== 'download')
  const display = [...primary, ...visibleDownloads]
  const taskCount = tasks.length

  if (!taskCount) return null

  const parts: string[] = []
  if (primary.some(t => t.kind === 'scrape')) parts.push('抓取')
  if (primary.some(t => t.kind === 'chart')) parts.push('榜单')
  if (primary.some(t => t.kind === 'dedupe')) parts.push('查重')
  if (primary.some(t => t.kind === 'transcode')) parts.push('压缩')
  if (primary.some(t => t.kind === 'tools')) parts.push('工具')
  if (downloads.length) parts.push(`下载 ${downloads.length}`)
  const summary = parts.join(' · ')
  const pillProgress = tasks.reduce((max, task) => Math.max(max, taskPercent(task)), 0)

  const refresh = () => qc.invalidateQueries({ queryKey: ['tasks'] })

  const runAction = async (task: Task, action: TaskAction) => {
    if (action.danger) {
      const ok = await confirmAction({
        title: `${action.label}？`,
        description: task.title,
        confirmText: action.label,
        danger: true,
      })
      if (!ok) return
    }
    const key = `${task.id}:${action.id}`
    setPending(key)
    try {
      const result = await post<{ ok?: boolean; error?: string; code?: string; message?: string; retryable?: boolean; requestId?: string }>(
        action.endpoint,
        action.body || {},
      )
      assertApiOk(result)
      toast.success(`已提交：${action.label}`)
      await refresh()
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setPending('')
    }
  }

  const openTask = (task: Task) => {
    if (!task.href) return
    setOpen(false)
    navigate(task.href)
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen(value => !value)}
        className="relative flex h-8 max-w-[210px] items-center gap-1.5 overflow-hidden rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2 text-[10px] text-[color:var(--muted)] transition-colors hover:border-[color:var(--border-strong)] hover:text-[color:var(--foreground)]"
        title={summary || `${taskCount} 个任务`}
        aria-label={open ? '收起任务中心' : '展开任务中心'}
        aria-expanded={open}
      >
        <Loader2 className="size-3.5 shrink-0 animate-spin text-[color:var(--primary-2)]" />
        <span className="shrink-0 tabular-nums">任务 {taskCount}</span>
        <span className="hidden min-w-0 truncate text-[9px] text-[color:var(--subtle)] xl:inline">{summary}</span>
        <ChevronDown className={cn('ml-auto size-3 shrink-0 transition-transform', open && 'rotate-180')} />
        {pillProgress > 0 ? (
          <span className="absolute inset-x-0 bottom-0 h-0.5 bg-[color:color-mix(in_srgb,var(--primary)_18%,transparent)]">
            <span className="block h-full bg-[color:var(--primary)]" style={{ width: `${pillProgress}%` }} />
          </span>
        ) : null}
      </button>

      {open ? (
        <div className="absolute right-0 top-[calc(100%+8px)] z-50 w-[min(380px,calc(100vw-32px))]">
          <div className="overflow-hidden rounded-2xl border border-[color:var(--border)] bg-[color:var(--surface)]/95 shadow-[0_18px_50px_rgba(0,0,0,.35)] backdrop-blur-xl">
            <div className="flex items-center gap-2 border-b border-[color:var(--border)] px-3 py-2.5">
              <span className="relative flex size-2.5 shrink-0">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-[color:var(--primary)] opacity-50" />
                <span className="relative inline-flex size-2.5 rounded-full bg-[color:var(--primary)]" />
              </span>
              <span className="text-[11px] font-medium">进行中的任务</span>
              <Badge tone="new">{taskCount}</Badge>
              <span className="ml-auto text-[9px] text-[color:var(--subtle)]">后台运行</span>
              <button
                type="button"
                onClick={() => setOpen(false)}
                className="grid size-6 place-items-center rounded-md text-[color:var(--subtle)] hover:bg-[color:var(--surface-2)] hover:text-[color:var(--foreground)]"
                title="收起任务中心"
                aria-label="收起任务中心"
              >
                <ChevronDown className="size-3.5" />
              </button>
            </div>

            <div className="max-h-[min(430px,calc(100vh-150px))] space-y-2 overflow-auto p-2.5">
              {display.map(task => (
                <TaskCard key={task.id} task={task} pending={pending} onAction={(t, a) => void runAction(t, a)} onOpen={openTask} />
              ))}
              {downloads.length > visibleDownloads.length ? (
                <button
                  type="button"
                  onClick={() => { setOpen(false); navigate('/queue?tab=active') }}
                  className="w-full rounded-md py-1 text-[9.5px] text-[color:var(--primary-2)] hover:bg-[color:var(--surface-3)]"
                >
                  还有 {downloads.length - visibleDownloads.length} 项 · 查看下载队列
                </button>
              ) : null}
            </div>

            <div className="flex items-center gap-2 border-t border-[color:var(--border)] px-3 py-2 text-[9px] text-[color:var(--subtle)]">
              <Activity className="size-3" />
              <span>收起后任务继续在后台运行</span>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
