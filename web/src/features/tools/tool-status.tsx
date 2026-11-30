import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, FolderOpen, RefreshCw, ShieldCheck, X } from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'

export type ToolProgress = {
  done: number
  total: number
  stage: string
}

export type ToolInfo = {
  id: string
  label: string
  installed: boolean
  path: string
  version: string
  source: string
  latest?: string
  updateAvailable: boolean
  busy: boolean
  progress: ToolProgress
  error?: string
}

export type ToolJob = {
  running: boolean
  tools: string[]
  done: number
  total: number
  stage: string
  error?: string
  startedAt?: string
  finishedAt?: string
}

export type ToolStatusResponse = {
  ok: boolean
  tools: Record<string, ToolInfo>
  job: ToolJob
}

const TOOL_QUERY_KEY = ['tools-status'] as const

async function fetchToolStatus(): Promise<ToolStatusResponse> {
  const res = await fetch('/api/tools/status', { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<ToolStatusResponse>
}

export function useToolStatus() {
  return useQuery<ToolStatusResponse>({
    queryKey: TOOL_QUERY_KEY,
    queryFn: fetchToolStatus,
    staleTime: 1000,
    retry: false,
    refetchInterval: query => (query.state.data?.job.running ? 1000 : 30_000),
  })
}

async function installTools(tools: string[], force: boolean) {
  return post<{ ok: boolean; error?: string; started?: boolean; already?: boolean }>('/api/tools/install', { tools, force })
}

async function cancelTools() {
  return post<{ ok: boolean; error?: string }>('/api/tools/cancel', {})
}

function sourceLabel(source: string): string {
  if (source === 'user') return '工具目录'
  if (source === 'path') return 'PATH/程序目录'
  return source || '未知来源'
}

function missingTools(data?: ToolStatusResponse): string[] {
  if (!data) return []
  const out: string[] = []
  if (!data.tools['yt-dlp']?.installed) out.push('yt-dlp')
  if (!data.tools.ffmpeg?.installed || !data.tools.ffprobe?.installed) out.push('ffmpeg')
  return out
}

function needsAttention(data?: ToolStatusResponse): boolean {
  if (!data) return false
  if (data.job.running) return true
  return missingTools(data).length > 0 || Boolean(data.tools['yt-dlp']?.updateAvailable)
}

function ToolProgressBar({ job }: { job: ToolJob }) {
  const pct = job.total > 0 ? Math.min(100, Math.round((job.done / job.total) * 100)) : 0
  return (
    <div className="mt-2">
      <div className="h-1.5 overflow-hidden rounded-full bg-[color:color-mix(in_srgb,var(--foreground)_8%,transparent)]">
        <div className={job.total > 0 ? 'h-full rounded-full bg-[color:var(--primary)] transition-[width]' : 'h-full w-1/3 animate-pulse rounded-full bg-[color:var(--primary)]'} style={job.total > 0 ? { width: `${pct}%` } : undefined} />
      </div>
      <div className="mt-1 flex justify-between text-[9px] text-[color:var(--subtle)]">
        <span>{job.stage || '安装中…'}</span>
        <span>{job.total > 0 ? `${pct}%` : ''}</span>
      </div>
    </div>
  )
}

export function ToolSetupBanner() {
  const qc = useQueryClient()
  const { data } = useToolStatus()
  const [dismissed, setDismissed] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const lastDone = React.useRef('')

  React.useEffect(() => {
    const job = data?.job
    if (!job || job.running) return
    if (!job.finishedAt || job.finishedAt === lastDone.current) return
    lastDone.current = job.finishedAt
    if (job.error) {
      toast.error('工具安装失败', { description: job.error, duration: 8000 })
      return
    }
    if (job.finishedAt) {
      toast.success('工具已就绪', { description: '链接解析和视频处理现在可用' })
      void qc.invalidateQueries({ queryKey: ['state'] })
      void qc.invalidateQueries({ queryKey: ['providers'] })
      void qc.invalidateQueries({ queryKey: TOOL_QUERY_KEY })
      setDismissed(false)
    }
  }, [data?.job, qc])

  if (dismissed || !needsAttention(data)) return null

  const running = Boolean(data?.job.running)
  const missing = missingTools(data)
  const update = Boolean(data?.tools['yt-dlp']?.updateAvailable)
  const label = running
    ? data?.job.stage || '正在准备工具…'
    : missing.length
      ? `缺少 ${missing.map(id => id === 'yt-dlp' ? 'yt-dlp' : 'FFmpeg').join(' / ')}，相关功能暂不可用`
      : 'yt-dlp 有新版本'

  const run = async () => {
    setBusy(true)
    try {
      const r = await installTools(missing.length ? missing : ['yt-dlp'], update)
      if (!r.ok) throw new Error(r.error || '安装启动失败')
      if (r.already) toast.success('工具已经是最新状态')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mx-4 mt-2 flex flex-wrap items-center gap-2 rounded-[var(--radius-card)] border border-[color:color-mix(in_srgb,var(--warning)_32%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_6%,transparent)] px-3 py-2 text-[10px]">
      <ShieldCheck className="size-3.5 shrink-0 text-[color:var(--warning)]" />
      <span className="min-w-0 flex-1 text-[color:var(--muted)]">{label}</span>
      {running ? (
        <>
          <span className="w-28"><ToolProgressBar job={data!.job} /></span>
          <button type="button" className="text-[9px] text-[color:var(--subtle)] hover:text-[color:var(--danger)]" onClick={() => void cancelTools()}>取消</button>
        </>
      ) : (
        <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" onClick={() => void run()} disabled={busy}>
          {busy ? <RefreshCw className="size-3 animate-spin" /> : <Download className="size-3" />}
          {update ? '一键更新' : '一键安装'}
        </Button>
      )}
      <button type="button" aria-label="关闭工具提示" className="rounded p-1 text-[color:var(--subtle)] hover:text-[color:var(--foreground)]" onClick={() => setDismissed(true)}>
        <X className="size-3.5" />
      </button>
    </div>
  )
}

export function ToolSettingsCard() {
  const qc = useQueryClient()
  const { data, isFetching, refetch } = useToolStatus()
  const [busy, setBusy] = React.useState(false)
  const tools = data?.tools || {}
  const order = ['yt-dlp', 'ffmpeg', 'ffprobe']
  const running = Boolean(data?.job.running)

  const install = async (ids: string[], force: boolean) => {
    setBusy(true)
    try {
      const r = await installTools(ids, force)
      if (!r.ok) throw new Error(r.error || '安装启动失败')
      await refetch()
      void qc.invalidateQueries({ queryKey: ['state'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const pick = async (tool: string) => {
    try {
      const r = await post<{ ok: boolean; path?: string; error?: string }>('/api/tools/select', { tool })
      if (!r.ok) throw new Error(r.error || '选择失败')
      toast.success(`已选择 ${r.path || tool}`)
      await refetch()
      void qc.invalidateQueries({ queryKey: ['state'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <Card className="p-4">
      <div className="flex flex-wrap items-center gap-2">
        <span className="grid size-8 place-items-center rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]">
          <ShieldCheck className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="text-[12px] font-medium">外部工具</div>
          <div className="text-[9px] text-[color:var(--subtle)]">按需下载，不会打进安装包；缺失时解析或下载会提示一键安装。</div>
        </div>
        <Button size="sm" variant="outline" onClick={() => void refetch()} disabled={isFetching || running}>
          <RefreshCw className={isFetching ? 'size-3 animate-spin' : 'size-3'} /> 检查
        </Button>
      </div>
      {running ? <ToolProgressBar job={data!.job} /> : null}
      <div className="mt-3 space-y-1.5">
        {order.map(id => {
          const tool = tools[id]
          if (!tool) return null
          return (
            <div key={id} className="flex flex-wrap items-center gap-2 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)]/60 px-2.5 py-2">
              <span className="w-16 text-[10.5px] font-medium">{tool.label}</span>
              <Badge tone={tool.installed ? 'ok' : 'bad'}>
                {tool.installed ? (tool.version ? `v${tool.version}` : '已安装') : '未安装'}
              </Badge>
              <span className="min-w-0 flex-1 truncate font-mono text-[8.5px] text-[color:var(--subtle)]" title={tool.path}>
                {tool.path || tool.error || '—'}
              </span>
              <span className="text-[8.5px] text-[color:var(--subtle)]">{sourceLabel(tool.source)}</span>
              {id !== 'ffprobe' ? (
                <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" onClick={() => void pick(id)}>
                  <FolderOpen className="size-3" /> 选择文件
                </Button>
              ) : null}
              {tool.updateAvailable ? <Badge tone="live">可更新</Badge> : null}
            </div>
          )
        })}
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button size="sm" onClick={() => void install(['yt-dlp', 'ffmpeg'], false)} disabled={busy || running}>
          {running ? <RefreshCw className="size-3 animate-spin" /> : <Download className="size-3" />} 一键安装缺失工具
        </Button>
        <Button size="sm" variant="outline" onClick={() => void install(['yt-dlp'], true)} disabled={busy || running}>
          <Download className="size-3" /> 更新 yt-dlp
        </Button>
        <Button size="sm" variant="outline" onClick={() => void install(['ffmpeg'], true)} disabled={busy || running}>
          <Download className="size-3" /> 修复 FFmpeg
        </Button>
      </div>
      {data?.job.error ? <div className="mt-2 text-[9px] text-[color:var(--danger)]">{data.job.error}</div> : null}
    </Card>
  )
}
