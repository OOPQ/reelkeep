import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  CircleAlert,
  Eye,
  Link2,
  RefreshCw,
  ScanSearch,
  Settings2,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import type { DedupeGroup, DedupeResponse } from '@/types'
import { post } from '@/lib/api'
import { cn, formatBytes, formatTime } from '@/lib/utils'
import { confirmAction } from '@/store/confirm'
import { usePreview } from '@/features/preview/preview-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { CoverImage } from '@/components/cover-image'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Select } from '@/components/ui/select'

const confidenceLabel = {
  exact: '完全相同',
  high: '高置信重复',
  review: '疑似重复',
} as const

const confidenceClass = {
  exact: 'border-[color:color-mix(in_srgb,var(--success)_40%,var(--border))] bg-[color:color-mix(in_srgb,var(--success)_10%,transparent)] text-[color:var(--success)]',
  high: 'border-[color:color-mix(in_srgb,var(--primary)_40%,var(--border))] bg-[color:color-mix(in_srgb,var(--primary)_10%,transparent)] text-[color:var(--primary-2)]',
  review: 'border-[color:color-mix(in_srgb,var(--warning)_40%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_10%,transparent)] text-[color:var(--warning)]',
} as const

function groupCountText(count: number) {
  return `${count} 项`
}

export function DedupePage() {
  const qc = useQueryClient()
  const preview = usePreview()
  const [selected, setSelected] = React.useState<Set<string>>(new Set())
  const [busy, setBusy] = React.useState('')
  const [keepPolicy, setKeepPolicy] = React.useState('resolution')
  const [referenceOnly, setReferenceOnly] = React.useState(false)
  const [protectOpen, setProtectOpen] = React.useState(false)
  const [ignoredOpen, setIgnoredOpen] = React.useState(false)
  const [ignoredItems, setIgnoredItems] = React.useState<{ signature: string; tokens: string; createdAt: string }[]>([])
  const [protectedText, setProtectedText] = React.useState('')

  const query = useQuery<DedupeResponse>({
    queryKey: ['dedupe'],
    queryFn: async () => {
      const res = await fetch('/api/dedupe', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取查重结果失败')
      return res.json()
    },
    refetchInterval: q => q.state.data?.job?.running ? 1000 : false,
  })

  const data = query.data
  const groups = data?.groups || []
  const job = data?.job
  const running = Boolean(job?.running)
  const scanWarnings = (job?.warnings?.length ? job.warnings : data?.warnings) || []
  const protectedKey = (data?.protectedDirs || []).join('\n')

  React.useEffect(() => {
    if (data?.keepPolicy) setKeepPolicy(data.keepPolicy)
    setReferenceOnly(Boolean(data?.referenceOnly))
    setProtectedText(protectedKey)
  }, [data?.keepPolicy, data?.referenceOnly, protectedKey])

  React.useEffect(() => {
    if (!groups.length) {
      setSelected(new Set())
      return
    }
    const valid = new Set(groups.flatMap(g => g.items.filter(i => !i.protected).map(i => i.row.token)))
    setSelected(prev => new Set([...prev].filter(token => valid.has(token))))
  }, [groups])

  const toggle = (token: string, checked: boolean) => {
    setSelected(prev => {
      const next = new Set(prev)
      if (checked) next.add(token)
      else next.delete(token)
      return next
    })
  }

  const toggleGroup = (group: DedupeGroup, checked: boolean) => {
    setSelected(prev => {
      const next = new Set(prev)
      for (const item of group.items) {
        if (item.protected) continue
        if (checked) next.add(item.row.token)
        else next.delete(item.row.token)
      }
      return next
    })
  }

  const selectOthers = (group: DedupeGroup) => {
    setSelected(prev => {
      const next = new Set(prev)
      for (const item of group.items) {
        if (item.protected) {
          next.delete(item.row.token)
          continue
        }
        if (!item.suggested && item.row.token !== group.suggestedToken) next.add(item.row.token)
        else next.delete(item.row.token)
      }
      return next
    })
  }

  const changeKeepPolicy = async (value: string) => {
    setKeepPolicy(value)
    try {
      await post('/api/config', { dedupeKeepPolicy: value })
      toast.success('保留策略已更新')
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    }
  }

  const changeReferenceOnly = async (value: boolean) => {
    setReferenceOnly(value)
    try {
      await post('/api/config', { dedupeReferenceOnly: value })
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    }
  }

  const openIgnored = async () => {
    try {
      const res = await fetch('/api/dedupe/ignored', { cache: 'no-store' })
      const data = await res.json() as { items?: typeof ignoredItems }
      setIgnoredItems(data.items || [])
      setIgnoredOpen(true)
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const unignore = async (signature: string) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/dedupe/unignore', { signature })
      if (!r.ok) throw new Error(r.error || '恢复失败')
      setIgnoredItems(prev => prev.filter(i => i.signature !== signature))
      toast.success('已恢复，下次扫描会重新出现')
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const saveProtectedDirs = async () => {
    const dirs = protectedText.split(/\r?\n/).map(s => s.trim()).filter(Boolean)
    try {
      await post('/api/config', { dedupeProtectedDirs: dirs })
      setProtectOpen(false)
      toast.success(dirs.length ? `已保护 ${dirs.length} 个目录` : '已清空保护目录')
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const startScan = async () => {
    setBusy('scan')
    try {
      await post('/api/dedupe/scan', {})
      toast.success('查重任务已开始')
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } finally {
      setBusy('')
    }
  }

  const cancelScan = async () => {
    const ok = await confirmAction({
      title: '取消查重',
      description: '视频指纹扫描取消后，本次已计算的进度不会写入 Czkawka 缓存；下次会从头开始。确定取消？',
      confirmText: '取消扫描',
    })
    if (!ok) return
    setBusy('cancel')
    try {
      await post('/api/dedupe/cancel', {})
      toast.info('正在取消查重')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const removeSelected = async () => {
    if (!selected.size) return
    for (const group of groups) {
      const picked = group.items.filter(item => selected.has(item.row.token))
      if (picked.some(item => item.protected)) {
        toast.error('选中的项目包含受保护目录中的文件，已阻止删除')
        return
      }
      if (picked.length > 0 && picked.length === group.items.length) {
        toast.error(`「${group.items[0].row.title || group.items[0].row.token}」不能全部删除，至少保留一项`)
        return
      }
    }
    if (!(await confirmAction({
      title: '删除所选查重项',
      description: `将 ${selected.size} 项移入回收站？文件不会被永久删除，可在回收站恢复。`,
      confirmText: '移入回收站',
      danger: true,
    }))) return
    setBusy('delete')
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/mark', {
        tokens: [...selected],
        status: 'recycled',
      })
      if (!r.ok) throw new Error(r.error || '删除失败')
      toast.success(`已移入回收站 ${selected.size} 项`)
      setSelected(new Set())
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['state'] }),
        qc.invalidateQueries({ queryKey: ['dedupe'] }),
      ])
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const ignoreGroup = async (group: DedupeGroup) => {
    const tokens = group.items.map(item => item.row.token)
    if (!(await confirmAction({
      title: '标记为不是重复',
      description: '这组条目以后不再出现在查重结果里，可以重新扫描恢复判断。',
      confirmText: '不是重复',
    }))) return
    setBusy(`ignore-${group.id}`)
    try {
      await post('/api/dedupe/ignore', { tokens })
      toast.success('已忽略这组')
      setSelected(prev => {
        const next = new Set(prev)
        for (const token of tokens) next.delete(token)
        return next
      })
      await qc.invalidateQueries({ queryKey: ['dedupe'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const openGroupItem = (group: DedupeGroup, token: string) => {
    preview.open(group.items.map(item => item.row), token, { source: 'dedupe' })
  }

  const stats = data?.stats
  const engine = data?.engine

  return (
    <div className="space-y-3 p-4">
      <div className="flex flex-wrap items-start gap-3 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]">
            <ScanSearch className="size-4" />
          </span>
          <div className="min-w-0">
            <div className="text-[12px] font-medium">媒体查重</div>
            <div className="mt-0.5 text-[9.5px] text-[color:var(--subtle)]">
              完全重复、相似封面、相似视频；片段包含始终检测；结果只供选择，删除统一进入回收站。
            </div>
            <div className="mt-1 flex flex-wrap items-center gap-2 text-[9px] text-[color:var(--subtle)]">
              <span className={cn('inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5', engine?.available ? confidenceClass.exact : 'border-[color:var(--border)]')}>
                {engine?.available ? <CheckCircle2 className="size-2.5" /> : <CircleAlert className="size-2.5" />}
                {engine?.available ? 'Czkawka 可用' : 'Czkawka 未检测'}
              </span>
              {engine?.path ? <span className="max-w-[360px] truncate" title={engine.path}>{engine.path}</span> : null}
              {engine?.version ? <span>{engine.version}</span> : null}
              {data?.lastScan ? <span>上次扫描 {new Date(data.lastScan).toLocaleString()}</span> : null}
            </div>
          </div>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          {running ? (
            <Button size="sm" variant="outline" onClick={() => void cancelScan()} disabled={busy === 'cancel'}>
              <RefreshCw className="size-3.5 animate-spin" /> 取消扫描
            </Button>
          ) : (
            <Button size="sm" onClick={() => void startScan()} disabled={busy === 'scan'}>
              <ScanSearch className="size-3.5" /> {busy === 'scan' ? '启动中…' : '开始查重'}
            </Button>
          )}
          <Button size="sm" variant="ghost" asChild>
            <Link to="/settings"><Settings2 className="size-3.5" /> 设置</Link>
          </Button>
          <Button size="sm" variant="ghost" onClick={() => void openIgnored()}><ShieldCheck className="size-3.5" /> 已忽略</Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2 text-[9.5px] text-[color:var(--subtle)]">
        <span>保留策略</span>
        <Select
          value={keepPolicy}
          onValueChange={value => void changeKeepPolicy(value)}
          options={[
            { value: 'resolution', label: '最高清' },
            { value: 'largest', label: '最大文件' },
            { value: 'smallest', label: '最小文件' },
            { value: 'newest', label: '最新入库' },
            { value: 'oldest', label: '最早入库' },
            { value: 'rating', label: '评分最高' },
            { value: 'shortest', label: '路径最短' },
          ]}
          className="h-7 w-[98px] px-2 text-[10px]"
          aria-label="查重保留策略"
          disabled={running}
        />
        <Button size="sm" variant="outline" className="h-7 text-[10px]" onClick={() => setProtectOpen(true)} disabled={running}>
          <ShieldCheck className="size-3" /> 参考/保护目录 {data?.protectedDirs?.length || 0}
        </Button>
        <label className="flex items-center gap-1.5 text-[9px] text-[color:var(--muted)]">
          <Checkbox checked={referenceOnly} disabled={running} onCheckedChange={v => void changeReferenceOnly(v === true)} />
          只看与参考目录重复的组
        </label>
        <span className="text-[9px] text-[color:var(--subtle)]">保护目录中的文件不会被勾选删除；策略立即影响建议保留项。</span>
      </div>

      {data && !engine?.available ? (
        <div className="rounded-[var(--radius-card)] border border-[color:color-mix(in_srgb,var(--warning)_40%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] px-3.5 py-3 text-[10px] leading-5 text-[color:var(--muted)]">
          <div className="font-medium text-[color:var(--warning)]">未找到 Czkawka CLI</div>
          <div>{engine?.error || '点击「开始查重」会自动检测 PATH 和设置里的路径；也可以先安装 Czkawka CLI。'}</div>
          <div className="mt-1">
            从 <a className="text-[color:var(--primary-2)] underline" href="https://github.com/qarmin/czkawka/releases" target="_blank" rel="noreferrer">Czkawka Releases</a> 下载 <code>czkawka_cli</code>，放进 PATH 或到设置里填写路径，然后重新开始查重。
          </div>
        </div>
      ) : null}

      {job?.error ? (
        <div className="flex items-start gap-2 rounded-[var(--radius-card)] border border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] px-3.5 py-2.5 text-[10px] text-[color:var(--muted)]">
          <CircleAlert className="mt-0.5 size-3.5 shrink-0 text-[color:var(--danger)]" />
          <span>{job.error}</span>
        </div>
      ) : null}

      {!running && scanWarnings.some(w => w.includes('ffprobe')) ? (
        <div className="flex items-start gap-2 rounded-[var(--radius-card)] border border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] px-3.5 py-2.5 text-[10px] leading-5 text-[color:var(--muted)]">
          <CircleAlert className="mt-0.5 size-3.5 shrink-0 text-[color:var(--warning)]" />
          <span>
            本次只比较了完全重复和封面，<b className="text-[color:var(--warning)]">相似视频没有扫描</b>：当前 FFmpeg 缺少 ffprobe。
            到「设置 → FFmpeg 路径」使用自动下载（会同时安装 ffmpeg + ffprobe），或安装完整 FFmpeg 后重新查重。
          </span>
        </div>
      ) : null}

      {running ? (
        <div className="rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
          <div className="flex items-center justify-between gap-2 text-[10px]">
            <span className="flex items-center gap-2"><RefreshCw className="size-3.5 animate-spin text-[color:var(--primary-2)]" /> {job?.phase || '扫描中'}</span>
            <span className="text-[color:var(--subtle)]">首次视频扫描建议一次跑完；取消不会保存本次指纹进度</span>
          </div>
          <div className="mt-2 h-[5px] overflow-hidden rounded-full bg-[color:color-mix(in_srgb,var(--foreground)_7%,transparent)]">
            <div className="h-full w-1/3 animate-pulse rounded-full bg-[color:var(--primary)]" />
          </div>
        </div>
      ) : null}

      {scanWarnings.length ? (
        <details className="rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-2.5 text-[9.5px] text-[color:var(--subtle)]">
          <summary className="cursor-pointer text-[color:var(--muted)]">扫描提示 {scanWarnings.length} 条</summary>
          <ul className="mt-2 list-disc space-y-1 pl-4">
            {scanWarnings.map((w, i) => <li key={i}>{w}</li>)}
          </ul>
        </details>
      ) : null}

      {stats && stats.groups > 0 ? (
        <div className="grid grid-cols-2 gap-2 min-[700px]:grid-cols-4">
          <StatCard label="重复组" value={stats.groups} />
          <StatCard label="涉及条目" value={stats.items} />
          <StatCard label="完全相同" value={stats.exact} tone="success" />
          <StatCard label="需人工确认" value={stats.review} tone="warning" />
        </div>
      ) : null}

      <div className="flex flex-wrap items-center gap-2 text-[10px] text-[color:var(--subtle)]">
        <span>已选 {selected.size} 项</span>
        {selected.size ? (
          <>
            <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px]" onClick={() => setSelected(new Set())}>清空选择</Button>
            <Button size="sm" variant="outline" className="h-6 px-2 text-[9px]" onClick={() => void removeSelected()} disabled={busy === 'delete'}>
              <Trash2 className="size-3" /> 移入回收站
            </Button>
          </>
        ) : null}
      </div>

      {query.isLoading ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--subtle)]">读取查重结果…</div>
      ) : query.isError ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--danger)]">{(query.error as Error).message}</div>
      ) : groups.length === 0 ? (
        <Card className="p-10 text-center">
          <ScanSearch className="mx-auto size-7 text-[color:var(--subtle)]" />
          <div className="mt-2 text-[12px] font-medium">还没有查重结果</div>
          <div className="mt-1 text-[10px] leading-5 text-[color:var(--subtle)]">
            {data?.lastScan ? '上次扫描没有发现重复组。' : '点击「开始查重」，先用封面和文件快速筛，再对候选做视频指纹。'}
          </div>
        </Card>
      ) : (
        <div className="space-y-3">
          {groups.map(group => {
            const picked = group.items.filter(item => selected.has(item.row.token))
            const selectable = group.items.filter(item => !item.protected)
            const allPicked = selectable.length > 0 && picked.length === selectable.length
            return (
              <Card key={group.id} className="overflow-hidden">
                <div className="flex flex-wrap items-center gap-2 border-b border-[color:var(--border)] px-3 py-2.5">
                  <Checkbox
                    checked={allPicked}
                    disabled={selectable.length === 0}
                    onCheckedChange={v => toggleGroup(group, v === true)}
                    aria-label="选择整组"
                  />
                  <span className={cn('rounded-full border px-2 py-0.5 text-[9px] font-medium', confidenceClass[group.confidence])}>
                    {confidenceLabel[group.confidence]}
                  </span>
                  <span className="text-[10px] text-[color:var(--muted)]">{groupCountText(group.items.length)}</span>
                  {group.reasons.map(reason => (
                    <span key={reason} className="rounded-full border border-[color:var(--border)] px-2 py-0.5 text-[9px] text-[color:var(--subtle)]">{reason}</span>
                  ))}
                  <div className="ml-auto flex items-center gap-1.5">
                    <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px]" onClick={() => selectOthers(group)}>选择其余</Button>
                    <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px]" onClick={() => void ignoreGroup(group)} disabled={busy === `ignore-${group.id}`}>
                      <ShieldCheck className="size-3" /> 不是重复
                    </Button>
                  </div>
                </div>
                <div className="grid grid-cols-1 divide-y divide-[color:var(--border)] min-[760px]:grid-cols-2 min-[760px]:divide-x min-[760px]:divide-y-0">
                  {group.items.map(item => {
                    const row = item.row
                    const checked = selected.has(row.token)
                    return (
                      <div key={row.token} className={cn('flex min-w-0 gap-2.5 px-3 py-2.5 transition-colors', checked && 'bg-[color:color-mix(in_srgb,var(--primary)_6%,transparent)]')}>
                        <div className="pt-0.5">
                          <Checkbox checked={checked} disabled={item.protected} onCheckedChange={v => toggle(row.token, v === true)} aria-label={`选择 ${row.title || row.token}`} />
                        </div>
                        <button type="button" onClick={() => openGroupItem(group, row.token)} className="shrink-0" aria-label="预览">
                          <CoverImage token={row.token} cover={row.cover} full alt={row.title || row.token} className="h-[74px] w-[55px] rounded-md" />
                        </button>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 items-start gap-1.5">
                            <button type="button" onClick={() => openGroupItem(group, row.token)} className="min-w-0 flex-1 truncate text-left text-[11px] font-medium hover:text-[color:var(--primary-2)]">
                              {row.title || row.token}
                            </button>
                            {item.suggested ? <span className="shrink-0 rounded bg-[color:color-mix(in_srgb,var(--success)_12%,transparent)] px-1.5 py-0.5 text-[8px] text-[color:var(--success)]">建议保留</span> : null}
                            {item.protected ? <span className="shrink-0 rounded bg-[color:color-mix(in_srgb,var(--warning)_12%,transparent)] px-1.5 py-0.5 text-[8px] text-[color:var(--warning)]">受保护</span> : null}
                          </div>
                          <div className="mt-1 truncate text-[9px] text-[color:var(--subtle)]">{row.source || row.site || '—'} · {row.token}</div>
                          <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[9px] text-[color:var(--muted)]">
                            <span>{item.width && item.height ? `${item.width}×${item.height}` : (row.res || '分辨率未知')}</span>
                            <span>{formatBytes(item.size)}</span>
                            <span>{formatTime(item.duration || Number(row.seconds) || 0)}</span>
                            {item.bitrate ? <span>{(item.bitrate / 1_000_000).toFixed(1)} Mbps</span> : null}
                            {row.rating && row.rating !== '0' ? <span>{row.rating} 星</span> : null}
                          </div>
                          <div className="mt-1 flex items-center gap-2">
                            <button type="button" className="inline-flex items-center gap-1 text-[9px] text-[color:var(--primary-2)] hover:underline" onClick={() => openGroupItem(group, row.token)}>
                              <Eye className="size-3" /> 预览
                            </button>
                            {row.page_url && row.source !== 'local' ? (
                              <a className="inline-flex items-center gap-1 text-[9px] text-[color:var(--subtle)] hover:text-[color:var(--foreground)]" href={row.page_url} target="_blank" rel="noreferrer">
                                <Link2 className="size-3" /> 原页面
                              </a>
                            ) : null}
                          </div>
                        </div>
                      </div>
                    )
                  })}
                </div>
              </Card>
            )
          })}
        </div>
      )}

      <Dialog open={protectOpen} onOpenChange={setProtectOpen}>
        <DialogContent
          title="参考/保护目录"
          description="参考目录中的文件不会被勾选删除"
          className="max-w-[520px]"
          footer={(
            <>
              <span />
              <div className="flex gap-2">
                <Button size="sm" variant="ghost" onClick={() => setProtectOpen(false)}>取消</Button>
                <Button size="sm" onClick={() => void saveProtectedDirs()}>保存</Button>
              </div>
            </>
          )}
        >
          <div className="p-4">
            <p className="text-[10px] leading-5 text-[color:var(--subtle)]">
              每行一个绝对路径。适合标记主库、收藏区或唯一副本目录。
            </p>
            <textarea
              value={protectedText}
              onChange={e => setProtectedText(e.target.value)}
              rows={7}
              spellCheck={false}
              placeholder={'D:\\project\\pektino-project\\media\\keep\nD:\\backup\\favorites'}
              className="mt-2 w-full resize-y rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-2 font-mono text-[10px] leading-5 text-[color:var(--foreground)] outline-none focus:border-[color:var(--border-strong)]"
            />
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={ignoredOpen} onOpenChange={setIgnoredOpen}>
        <DialogContent
          title="已忽略的重复组"
          description="恢复后下次扫描会重新显示"
          className="max-w-[620px]"
        >
          <div className="max-h-[55vh] space-y-2 overflow-auto p-4">
            {ignoredItems.length === 0 ? (
              <div className="py-8 text-center text-[10px] text-[color:var(--subtle)]">没有已忽略的重复组</div>
            ) : ignoredItems.map(item => {
              let tokens = item.tokens
              try { tokens = (JSON.parse(item.tokens) as string[]).join(' · ') } catch { }
              return (
                <div key={item.signature} className="flex items-start gap-2 rounded-lg border border-[color:var(--border)] px-2.5 py-2">
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-mono text-[9px] text-[color:var(--subtle)]" title={item.signature}>{item.signature}</div>
                    <div className="mt-1 text-[10px] text-[color:var(--muted)]">{tokens || '—'}</div>
                    <div className="mt-0.5 text-[8.5px] text-[color:var(--subtle)]">{item.createdAt}</div>
                  </div>
                  <Button size="sm" variant="outline" className="h-7 shrink-0 text-[9px]" onClick={() => void unignore(item.signature)}>恢复</Button>
                </div>
              )
            })}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function StatCard({ label, value, tone }: { label: string; value: number; tone?: 'success' | 'warning' }) {
  return (
    <div className="rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2">
      <div className="text-[9px] text-[color:var(--subtle)]">{label}</div>
      <div className={cn('mt-0.5 text-[18px] font-semibold tabular-nums', tone === 'success' && 'text-[color:var(--success)]', tone === 'warning' && 'text-[color:var(--warning)]')}>{value}</div>
    </div>
  )
}
