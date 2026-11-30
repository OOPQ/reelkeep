import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Globe2, Inbox, ListTree, Trash2 } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { confirmAction } from '@/store/confirm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/components/api-error'

type Platform = {
  id: string
  name: string
  aliases?: string[]
  engine: string
  mode: 'chart' | 'link'
  auth?: string
  installed: boolean
  configured: boolean
  chartCount: number
  defaultCharts?: unknown[]
}

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function PlatformsPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [busy, setBusy] = React.useState('')
  const query = useQuery<{ ok: boolean; platforms: Platform[]; total: number }>({
    queryKey: ['installed-platforms'],
    queryFn: () => fetchJSON('/api/platforms?installed=1&limit=2000'),
  })
  const platforms = query.data?.platforms || []

  const remove = async (p: Platform) => {
    const ok = await confirmAction({
      title: `取消引入「${p.name}」？`,
      description:
        p.mode === 'chart'
          ? '只移除平台标记；已创建的榜单不会被删除，可在榜单页单独维护。'
          : '只移除平台偏好；单条链接仍然可以直接粘贴使用。',
      confirmText: '取消引入',
      danger: true,
    })
    if (!ok) return
    setBusy(p.id)
    try {
      const res = await fetch(`/api/platforms/${encodeURIComponent(p.id)}`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      toast.success('已取消引入')
      await qc.invalidateQueries({ queryKey: ['installed-platforms'] })
      await qc.invalidateQueries({ queryKey: ['platforms'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="p-4">
    <Card className="overflow-hidden">
      <div className="border-b border-[color:var(--border)] px-4 py-3">
        <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">PLATFORMS</div>
        <div className="mt-0.5 text-[13px] font-semibold">已引入平台</div>
        <div className="mt-1 text-[10px] text-[color:var(--muted)]">
          榜单平台会创建默认榜单；单链接平台没有榜单，直接到收件箱粘贴 URL。
        </div>
      </div>
      {query.isLoading ? (
        <div className="space-y-2 p-4">
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
        </div>
      ) : query.error ? (
        <div className="p-4">
          <ApiError error={query.error} />
        </div>
      ) : platforms.length === 0 ? (
        <div className="flex flex-col items-center gap-2 px-4 py-16 text-center text-[11px] text-[color:var(--muted)]">
          <Globe2 className="size-8 text-[color:var(--subtle)]" />
          还没有引入平台。到榜单页搜索平台并引入。
        </div>
      ) : (
        <div className="divide-y divide-[color:var(--border)]">
          {platforms.map(p => (
            <div key={p.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-[12px] font-medium">{p.name}</span>
                  <Badge tone={p.mode === 'chart' ? 'ok' : 'muted'}>
                    {p.mode === 'chart' ? '榜单平台' : '单链接'}
                  </Badge>
                  {p.auth === 'required' ? <Badge tone="bad">需登录</Badge> : null}
                  <span className="text-[9px] text-[color:var(--subtle)]">{p.engine}</span>
                </div>
                <div className="mt-0.5 text-[10px] text-[color:var(--muted)]">
                  {p.mode === 'chart'
                    ? `默认 ${p.defaultCharts?.length || 0} 个榜单 · 当前 ${p.chartCount} 个`
                    : '无榜单，仅支持单条链接'}
                </div>
              </div>
              <div className="flex items-center gap-2">
                {p.mode === 'chart' ? (
                  <Button size="sm" variant="outline" onClick={() => navigate('/charts')}>
                    <ListTree className="mr-1 size-3.5" />
                    去榜单
                  </Button>
                ) : (
                  <Button size="sm" variant="outline" onClick={() => navigate('/inbox')}>
                    <Inbox className="mr-1 size-3.5" />
                    粘贴链接
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy === p.id}
                  onClick={() => void remove(p)}
                >
                  <Trash2 className="mr-1 size-3.5" />
                  取消引入
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
    </div>
  )
}
