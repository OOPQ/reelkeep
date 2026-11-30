import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Download, Loader2, Square } from 'lucide-react'
import { post } from '@/lib/api'
import { cn, formatBytes } from '@/lib/utils'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { CoverImage } from '@/components/cover-image'
import { Select } from '@/components/ui/select'

type Preset = { id: string; label: string; desc: string }
type Job = {
  running?: boolean
  total?: number
  done?: number
  current?: string
  preset?: string
  progress?: number
  speed?: string
  state?: string
  error?: string
}
type JobRow = {
  id: string
  token: string
  state: string
  preset?: string
  oldSize?: number
  newSize?: number
  backupPath?: string
  error?: string
}
type Candidate = {
  token: string
  title: string
  fileName: string
  fileSize: string
  duration: string
  res: string
  canStart: boolean
  reason?: string
  lastJob?: JobRow
  activeJob?: JobRow
  probe?: {
    videoCodec?: string
    width?: number
    height?: number
    bitrate?: number
    audioCodec?: string
    audioChannels?: number
    fps?: number
  }
  estimates?: Record<string, {
    presetCodec?: string
    width?: number
    height?: number
    videoBitrate?: number
    estimatedSize?: number
    savedBytes?: number
    savedPercent?: number
    quality?: string
    available?: boolean
  }>
}

export function TranscodePanel() {
  const qc = useQueryClient()
  const [selected, setSelected] = React.useState<Set<string>>(new Set())
  const [preset, setPreset] = React.useState('compact720')
  const [busy, setBusy] = React.useState(false)
  const [cpage, setCpage] = React.useState(0)
  const [jpage, setJpage] = React.useState(0)
  const [cq, setCq] = React.useState('')
  const [includeCompressed, setIncludeCompressed] = React.useState(false)
  const [jstate, setJstate] = React.useState('')
  const [view, setView] = React.useState<'candidates' | 'history'>('candidates')

  const presets = useQuery<{ presets: Preset[] }>({
    queryKey: ['transcode-presets'],
    queryFn: async () => (await fetch('/api/maintenance/transcode/presets', { cache: 'no-store' })).json(),
  })
  const rows = useQuery<{ rows: Candidate[]; total: number }>({
    queryKey: ['transcode-rows', cpage, cq, includeCompressed],
    queryFn: async () => (await fetch(`/api/maintenance/transcode/candidates?offset=${cpage * 50}&limit=50&q=${encodeURIComponent(cq)}&includeCompressed=${includeCompressed ? '1' : '0'}`, { cache: 'no-store' })).json(),
    refetchInterval: q => (q.state.data?.rows?.some(r => !r.probe) ? 3000 : false),
  })
  const status = useQuery<{ job: Job }>({
    queryKey: ['transcode-status'],
    queryFn: async () => (await fetch('/api/maintenance/transcode/status', { cache: 'no-store' })).json(),
    refetchInterval: q => (q.state.data?.job?.running ? 1000 : 3000),
  })
  const jobs = useQuery<{ jobs: JobRow[]; total: number }>({
    queryKey: ['transcode-jobs', jpage, jstate],
    queryFn: async () => (await fetch(`/api/maintenance/transcode/jobs?offset=${jpage * 20}&limit=20&state=${encodeURIComponent(jstate)}`, { cache: 'no-store' })).json(),
    refetchInterval: 5000,
  })
  const totalEstimate = useQuery<{ count: number; unknown: number; currentSize: number; estimatedSize: number; savedBytes: number }>({
    queryKey: ['transcode-estimate', [...selected].sort().join(','), preset],
    queryFn: async () => {
      const res = await fetch('/api/maintenance/transcode/estimate', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tokens: [...selected], preset }),
      })
      return res.json()
    },
    enabled: selected.size > 0,
  })

  const job = status.data?.job || {}
  const list = rows.data?.rows || []
  const toggle = (token: string) => setSelected(prev => {
    const next = new Set(prev)
    if (next.has(token)) next.delete(token)
    else next.add(token)
    return next
  })
  const all = list.length > 0 && list.every(r => selected.has(r.token))

  const start = async () => {
    if (!selected.size || busy) return
    setBusy(true)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/maintenance/transcode', {
        tokens: [...selected], preset,
      })
      if (!r.ok) throw new Error(r.error || '启动失败')
      await status.refetch()
    } catch (e) {
      console.error(e)
    } finally {
      setBusy(false)
    }
  }
  const cancel = async () => {
    await post('/api/maintenance/transcode/cancel', {})
    await status.refetch()
  }
  const restore = async (id: string) => {
    if (!window.confirm('恢复原文件？当前压缩后的文件会被替换。')) return
    await post(`/api/maintenance/transcode/jobs/${id}/restore`, {})
    await jobs.refetch()
    await qc.invalidateQueries({ queryKey: ['library-rows'] })
  }
  const purge = async (id: string) => {
    if (!window.confirm('删除该任务的备份文件？删除后无法再恢复。')) return
    await post(`/api/maintenance/transcode/jobs/${id}/purge`, {})
    await jobs.refetch()
  }
  const cleanup = async () => {
    if (!window.confirm('清理 7 天前的转码备份？')) return
    await post('/api/maintenance/transcode/cleanup', {})
    await jobs.refetch()
  }

  React.useEffect(() => {
    if (job.running) return
    if (job.state === 'done' || job.state === 'cancelled' || job.state === 'failed') {
      void qc.invalidateQueries({ queryKey: ['library-rows'] })
      void qc.invalidateQueries({ queryKey: ['state'] })
      void qc.invalidateQueries({ queryKey: ['transcode-jobs'] })
    }
  }, [job.running, job.state, qc])

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 p-4">
      <Card className="shrink-0 p-4">
        <div className="flex flex-wrap items-start gap-3">
          <div className="min-w-0 flex-1">
            <div className="text-[12px] font-medium">压缩 / 转码</div>
            <div className="mt-1 text-[9.5px] text-[color:var(--subtle)]">
              默认压缩后替换原条目，原文件保留在 cache/transcode-backups，确认无误后可再清理。
            </div>
            <div className="mt-1 text-[9px] text-[color:var(--muted)]">
              {(presets.data?.presets || []).find(p => p.id === preset)?.desc || '选择预设后显示目标编码和预估体积'}
            </div>
            {selected.size > 0 ? (
              <div className="mt-1.5 text-[9.5px] text-[color:var(--primary-2)]">
                {totalEstimate.data
                  ? `已选 ${selected.size} 条 · 当前 ${formatBytes(totalEstimate.data.currentSize)} → 预计 ${formatBytes(totalEstimate.data.estimatedSize)} · 预计节省 ${formatBytes(totalEstimate.data.savedBytes)}`
                  : `已选 ${selected.size} 条 · 正在估算…`}
                {totalEstimate.data?.unknown ? ` · ${totalEstimate.data.unknown} 条无法估算` : ''}
              </div>
            ) : null}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Select value={preset} onValueChange={setPreset} options={(presets.data?.presets || []).map(p => ({ value: p.id, label: p.label }))} className="w-[190px]" aria-label="压缩预设" />
            <Button size="sm" onClick={() => void start()} disabled={!selected.size || busy || job.running}>
              {busy || job.running ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
              {job.running ? '处理中…' : `开始压缩${selected.size ? ` (${selected.size})` : ''}`}
            </Button>
            {job.running ? <Button size="sm" variant="outline" onClick={() => void cancel()}><Square className="size-3.5" /> 取消</Button> : null}
          </div>
        </div>

        <div className="mt-3 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] p-3">
          <div className="flex flex-wrap items-center gap-2 text-[9.5px] text-[color:var(--muted)]">
            <span className="font-medium">{job.running ? '正在压缩' : job.state === 'done' ? '压缩完成' : job.state === 'cancelled' ? '已取消' : job.state === 'failed' ? '压缩失败' : '等待任务'}</span>
            <span>{job.total ? `${job.done || 0}/${job.total}` : ''}</span>
            {job.speed ? <span>{job.speed}</span> : null}
            {job.current ? <span className="truncate font-mono">{job.current}</span> : null}
          </div>
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[color:var(--surface-3)]">
            <div className="h-full bg-[color:var(--primary)] transition-all" style={{ width: `${Math.max(0, Math.min(100, job.progress || 0))}%` }} />
          </div>
          {job.error ? <div className="mt-2 text-[9.5px] text-[color:var(--warning)]">{job.error}</div> : null}
        </div>
      </Card>

      <div className="flex shrink-0 items-center gap-1.5">
        <Button size="sm" variant={view === 'candidates' ? 'outline' : 'ghost'} onClick={() => setView('candidates')}>选择视频 ({rows.data?.total || 0})</Button>
        <Button size="sm" variant={view === 'history' ? 'outline' : 'ghost'} onClick={() => setView('history')}>任务历史 ({jobs.data?.total || 0})</Button>
      </div>

      <Card className={cn('flex min-h-0 flex-1 flex-col overflow-hidden', view !== 'candidates' && 'hidden')}>
        <div className="flex items-center gap-2 border-b border-[color:var(--border)] px-3 py-2">
          <Checkbox checked={all} onCheckedChange={v => setSelected(v === true ? new Set(list.map(r => r.token)) : new Set())} aria-label="全选" />
          <span className="text-[10px] text-[color:var(--muted)]">最近完成的视频</span>
          <span className="ml-auto text-[9px] text-[color:var(--subtle)]">选择后开始压缩</span>
        </div>
        <div className="flex flex-wrap items-center gap-2 border-b border-[color:var(--border)] px-3 py-2">
          <input value={cq} onChange={e => { setCq(e.target.value); setCpage(0) }} placeholder="搜索标题 / token" className="h-7 min-w-[180px] flex-1 rounded-md border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2 text-[9.5px] outline-none" />
          <label className="flex items-center gap-1 text-[9px] text-[color:var(--muted)]"><Checkbox checked={includeCompressed} onCheckedChange={v => { setIncludeCompressed(v === true); setCpage(0) }} /> 显示已压缩</label>
          <span className="text-[9px] text-[color:var(--subtle)]">{rows.data?.total || 0} 条</span>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {list.map(row => {
            const checked = selected.has(row.token)
            const est = row.estimates?.[preset]
            return (
              <label key={row.token} className={cn('flex min-w-0 cursor-pointer items-center gap-2.5 border-b border-[color:var(--border)] px-3 py-2 text-[10px] last:border-b-0', checked && 'bg-[color:color-mix(in_srgb,var(--primary)_6%,transparent)]', !row.canStart && 'opacity-55')}>
                <Checkbox checked={checked} disabled={!row.canStart} onCheckedChange={() => { if (row.canStart) toggle(row.token) }} />
                <span className="h-10 w-14 shrink-0 overflow-hidden rounded-md bg-[color:var(--surface-2)]">
                  <CoverImage token={row.token} alt={row.title || row.token} className="h-full w-full" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{row.title || row.token}</span>
                  <span className="mt-0.5 flex flex-wrap gap-x-2 gap-y-0.5 text-[9px] text-[color:var(--subtle)]">
                    <span>{row.duration || '—'}</span><span>{row.res || '—'}</span><span>{formatBytes(row.fileSize)}</span>
                    <span>{row.probe?.videoCodec ? `${row.probe.videoCodec.toUpperCase()} · ${Math.round((row.probe.bitrate || 0) / 1000)} kbps` : '编码检测中'}</span>
                    {row.probe?.audioCodec ? <span>{row.probe.audioCodec.toUpperCase()} {row.probe.audioChannels || ''}</span> : null}
                  </span>
                  {est?.estimatedSize ? (
                    <span className={cn('mt-0.5 block text-[9px]', (est.savedBytes || 0) > 0 ? 'text-[color:var(--primary-2)]' : 'text-[color:var(--warning)]')}>
                      {(est.savedBytes || 0) > 0
                        ? `预计 ${formatBytes(est.estimatedSize)} · 省 ${Math.round(est.savedPercent || 0)}% · ${est.quality || ''}`
                        : '源文件码率较低，压缩收益很小'}
                    </span>
                  ) : null}
                </span>
                {row.activeJob ? <span className="text-[9px] text-[color:var(--warning)]">压缩中</span> : row.lastJob ? <span className="text-[9px] text-[color:var(--success)]">已压缩</span> : null}
                {checked ? <Check className="size-3.5 text-[color:var(--primary-2)]" /> : null}
              </label>
            )
          })}
          {!list.length ? <div className="p-6 text-center text-[10px] text-[color:var(--subtle)]">没有可压缩的本地视频</div> : null}
        </div>
        <div className="flex shrink-0 items-center justify-end gap-2 border-t border-[color:var(--border)] px-3 py-2">
          <span className="text-[9px] text-[color:var(--subtle)]">第 {cpage + 1} 页 · {rows.data?.total || 0} 条</span>
          <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" disabled={cpage === 0} onClick={() => setCpage(p => Math.max(0, p - 1))}>上一页</Button>
          <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" disabled={(cpage + 1) * 50 >= (rows.data?.total || 0)} onClick={() => setCpage(p => p + 1)}>下一页</Button>
        </div>
      </Card>

      <Card className={cn('flex min-h-0 flex-1 flex-col overflow-hidden', view !== 'history' && 'hidden')}>
        <div className="flex items-center gap-2 border-b border-[color:var(--border)] px-3 py-2">
          <span className="text-[10px] text-[color:var(--muted)]">压缩历史 / 备份</span>
          <select value={jstate} onChange={e => { setJstate(e.target.value); setJpage(0) }} className="h-6 rounded border border-[color:var(--border)] bg-[color:var(--surface-2)] px-1 text-[9px]">
            <option value="">全部</option><option value="active">进行中</option><option value="done">完成</option><option value="failed">失败</option><option value="rolled_back">已恢复</option>
          </select>
          <span className="text-[9px] text-[color:var(--subtle)]">{jobs.data?.total || 0} 条</span>
          <Button size="sm" variant="ghost" className="ml-auto h-6 px-2 text-[9px]" onClick={() => void cleanup()}>清理 7 天前备份</Button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {(jobs.data?.jobs || []).map(j => (
            <div key={j.id} className="flex flex-wrap items-center gap-2 border-b border-[color:var(--border)] px-3 py-2 text-[9.5px] last:border-b-0">
              <span className="min-w-0 flex-1 truncate font-mono">{j.token}</span>
              <span className="text-[color:var(--subtle)]">{j.state}</span>
              {j.oldSize && j.newSize ? <span>{formatBytes(j.oldSize)} → {formatBytes(j.newSize)}</span> : null}
              {j.backupPath ? <span className="text-[color:var(--success)]">有备份</span> : null}
              {j.state === 'done' && j.backupPath ? <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" onClick={() => void restore(j.id)}>恢复原文件</Button> : null}
              {j.backupPath ? <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px] text-[color:var(--danger)]" onClick={() => void purge(j.id)}>删除备份</Button> : null}
            </div>
          ))}
          {!jobs.data?.jobs?.length ? <div className="p-6 text-center text-[10px] text-[color:var(--subtle)]">还没有压缩任务</div> : null}
        </div>
        <div className="flex shrink-0 items-center justify-end gap-2 border-t border-[color:var(--border)] px-3 py-2">
          <span className="text-[9px] text-[color:var(--subtle)]">第 {jpage + 1} 页 · {jobs.data?.total || 0} 条</span>
          <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" disabled={jpage === 0} onClick={() => setJpage(p => Math.max(0, p - 1))}>上一页</Button>
          <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" disabled={(jpage + 1) * 20 >= (jobs.data?.total || 0)} onClick={() => setJpage(p => p + 1)}>下一页</Button>
        </div>
      </Card>
    </div>
  )
}
