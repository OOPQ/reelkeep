import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Eye, Inbox, Link2, Plus, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'
import type { LinkCandidate } from '@/types'
import { post } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { toast } from 'sonner'
import { LinkScrapeDialog } from '@/features/library/scrape-dialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { CoverImage } from '@/components/cover-image'

const STATUS_LABEL: Record<LinkCandidate['status'], string> = {
  pending: '待确认',
  queued: '已提交',
  added: '已入库',
  ignored: '已忽略',
  failed: '失败',
}

const STATUS_CLASS: Record<LinkCandidate['status'], string> = {
  pending: 'border-[color:var(--border)] text-[color:var(--muted)]',
  queued: 'border-[color:color-mix(in_srgb,var(--primary)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--primary)_8%,transparent)] text-[color:var(--primary-2)]',
  added: 'border-[color:color-mix(in_srgb,var(--success)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--success)_8%,transparent)] text-[color:var(--success)]',
  ignored: 'border-[color:var(--border)] text-[color:var(--subtle)]',
  failed: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
}

export function InboxPage() {
  const qc = useQueryClient()
  const [dialogOpen, setDialogOpen] = React.useState(false)
  const [selected, setSelected] = React.useState<Set<number>>(new Set())
  const [busy, setBusy] = React.useState('')

  const query = useQuery<{ ok: boolean; items: LinkCandidate[] }>({
    queryKey: ['linkgrabber'],
    queryFn: async () => {
      const res = await fetch('/api/linkgrabber', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取链接收件箱失败')
      return res.json()
    },
    refetchInterval: q => (q.state.data?.items || []).some(i => i.status === 'queued') ? 2500 : false,
  })
  const items = query.data?.items || []
  const filtered = items.filter(item => item.status !== 'added')

  const reload = () => qc.invalidateQueries({ queryKey: ['linkgrabber'] })

  const toggle = (id: number, checked: boolean) => {
    setSelected(prev => {
      const next = new Set(prev)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }

  const setStatus = async (ids: number[], status: LinkCandidate['status']) => {
    if (!ids.length) return
    setBusy('status')
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/linkgrabber/status', { ids, status })
      if (!r.ok) throw new Error(r.error || '更新失败')
      setSelected(new Set())
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const queue = async (candidate: LinkCandidate) => {
    setBusy(`queue-${candidate.id}`)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/scrape', { urls: [candidate.url] })
      if (!r.ok) throw new Error(r.error || '提交失败')
      await post('/api/linkgrabber/status', { ids: [candidate.id], status: 'queued' })
      toast.success('已提交到抓取队列')
      await reload()
      qc.invalidateQueries({ queryKey: ['state'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const remove = async (ids: number[]) => {
    if (!ids.length) return
    setBusy('delete')
    try {
      const r = await fetch('/api/linkgrabber/items', {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids }),
      }).then(x => x.json()) as { ok: boolean; error?: string }
      if (!r.ok) throw new Error(r.error || '删除失败')
      setSelected(new Set())
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const reprobe = async (candidate: LinkCandidate) => {
    setBusy(`probe-${candidate.id}`)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/linkgrabber/preview', { urls: [candidate.url] })
      if (!r.ok) throw new Error(r.error || '检测失败')
      toast.success('已重新检测')
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const selectedItems = filtered.filter(i => selected.has(i.id))
  const allSelected = filtered.length > 0 && selected.size === filtered.length

  return (
    <div className="space-y-3 p-4">
      <div className="flex flex-wrap items-start gap-3 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]"><Inbox className="size-4" /></span>
          <div>
            <div className="text-[12px] font-medium">链接收件箱</div>
            <div className="mt-0.5 text-[9.5px] text-[color:var(--subtle)]">
              预览过的链接会保存在这里；确认后再入库或提交抓取。关掉页面不会丢。
            </div>
          </div>
        </div>
        <div className="ml-auto flex items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => setDialogOpen(true)}><Plus className="size-3.5" /> 添加链接</Button>
          <Button size="sm" variant="ghost" onClick={() => void reload()}><RefreshCw className={`size-3.5 ${query.isFetching ? 'animate-spin' : ''}`} /> 刷新</Button>
        </div>
      </div>

      {filtered.length > 0 ? (
        <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2 text-[9.5px]">
          <Checkbox
            checked={allSelected}
            onCheckedChange={v => setSelected(v === true ? new Set(filtered.map(i => i.id)) : new Set())}
            aria-label="选择全部收件箱"
          />
          <span className="text-[color:var(--subtle)]">已选 {selectedItems.length} / {filtered.length}</span>
          {selectedItems.length ? (
            <>
              <Button size="sm" className="h-6 px-2 text-[9px]" onClick={() => void setStatus(selectedItems.map(i => i.id), 'pending')} disabled={busy === 'status'}>恢复待确认</Button>
              <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px]" onClick={() => void setStatus(selectedItems.map(i => i.id), 'ignored')} disabled={busy === 'status'}><ShieldCheck className="size-3" /> 忽略</Button>
              <Button size="sm" variant="ghost" className="h-6 px-2 text-[9px] text-[color:var(--danger)]" onClick={() => void remove(selectedItems.map(i => i.id))} disabled={busy === 'delete'}><Trash2 className="size-3" /> 删除</Button>
            </>
          ) : null}
        </div>
      ) : null}

      {query.isLoading ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--subtle)]">读取收件箱…</div>
      ) : query.isError ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--danger)]">{(query.error as Error).message}</div>
      ) : filtered.length === 0 ? (
        <Card className="p-10 text-center">
          <Inbox className="mx-auto size-7 text-[color:var(--subtle)]" />
          <div className="mt-2 text-[12px] font-medium">收件箱是空的</div>
          <div className="mt-1 text-[10px] text-[color:var(--subtle)]">添加链接后会先进入这里，不会直接写台账。</div>
        </Card>
      ) : (
        <div className="space-y-2">
          {filtered.map(item => {
            const checked = selected.has(item.id)
            return (
              <Card key={item.id} className={`p-3 ${checked ? 'border-[color:var(--border-strong)]' : ''}`}>
                <div className="flex gap-2.5">
                  <div className="flex flex-col items-center gap-2">
                    <Checkbox checked={checked} onCheckedChange={v => toggle(item.id, v === true)} aria-label={`选择 ${item.title || item.url}`} />
                    {item.token ? <CoverImage token={item.token} full alt={item.title || item.token} className="h-[54px] w-[41px] rounded-md" /> : <span className="grid h-[54px] w-[41px] place-items-center rounded-md border border-[color:var(--border)] text-[color:var(--subtle)]"><Link2 className="size-4" /></span>}
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="min-w-0 truncate text-[11px] font-medium" title={item.title || item.url}>{item.title || item.url}</span>
                      <span className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[8px] ${STATUS_CLASS[item.status]}`}>{STATUS_LABEL[item.status]}</span>
                      {item.online ? <span className="shrink-0 text-[8px] text-[color:var(--success)]">在线</span> : null}
                      {item.mode === 'hls' ? <span className="shrink-0 text-[8px] text-[color:var(--subtle)]">HLS</span> : null}
                      {item.range ? <span className="shrink-0 text-[8px] text-[color:var(--subtle)]">Range</span> : null}
                    </div>
                    <div className="mt-0.5 truncate text-[9px] text-[color:var(--subtle)]" title={item.url}>{item.url}</div>
                    <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[9px] text-[color:var(--muted)]">
                      <span>{item.source || '—'}</span>
                      {item.size ? <span>{formatBytes(item.size)}</span> : null}
                      {item.contentType ? <span>{item.contentType.split(';')[0]}</span> : null}
                      {item.probeError ? <span className="text-[color:var(--danger)]">{item.probeError}</span> : null}
                      {item.error ? <span className="text-[color:var(--danger)]">{item.error}</span> : null}
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-2">
                      {item.status !== 'added' ? (
                        <Button size="sm" className="h-6 px-2 text-[9px]" onClick={() => void queue(item)} disabled={busy === `queue-${item.id}`}>
                          <CheckCircle2 className="size-3" /> 加入台账
                        </Button>
                      ) : null}
                      {item.pageUrl ? (
                        <a href={item.pageUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[9px] text-[color:var(--subtle)] hover:text-[color:var(--foreground)]"><Eye className="size-3" /> 原页面</a>
                      ) : null}
                      <button type="button" onClick={() => void reprobe(item)} disabled={busy === `probe-${item.id}`} className="inline-flex items-center gap-1 text-[9px] text-[color:var(--primary-2)] hover:underline disabled:opacity-50"><RefreshCw className={`size-3 ${busy === `probe-${item.id}` ? 'animate-spin' : ''}`} /> 重新检测</button>
                      <button type="button" onClick={() => void setStatus([item.id], item.status === 'ignored' ? 'pending' : 'ignored')} className="text-[9px] text-[color:var(--subtle)] hover:underline">{item.status === 'ignored' ? '恢复' : '忽略'}</button>
                      <button type="button" onClick={() => void remove([item.id])} className="ml-auto inline-flex items-center gap-1 text-[9px] text-[color:var(--danger)] hover:underline"><Trash2 className="size-3" /> 删除</button>
                    </div>
                  </div>
                </div>
              </Card>
            )
          })}
        </div>
      )}

      <LinkScrapeDialog open={dialogOpen} onOpenChange={o => { setDialogOpen(o); if (!o) void reload() }} onSaved={() => void reload()} />
    </div>
  )
}
