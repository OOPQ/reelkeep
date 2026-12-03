import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { ExternalLink, KeyRound, LogIn, Plug, RefreshCw } from 'lucide-react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { OverflowTags } from '@/components/ui/overflow-tags'
import { ApiError } from '@/components/api-error'

type Rank = { key: string; label: string; group?: string }

type RankTestResult = {
  rank: string
  label: string
  ok: boolean
  count: number
  listURL?: string
  detailOK?: boolean
  coverOK?: boolean
  resolveOK?: boolean
  mode?: string
  latencyMs?: number
  code?: string
  error?: string
}

type SourceStats = { ok: number; blocked: number; challenge: number; failed: number }

type SourceItem = {
  id: string
  name: string
  version: string
  description?: string
  baseUrl: string
  hosts: string[]
  capabilities: string[]
  ranks: Rank[]
  enabled: boolean
  authType?: string
  authConfigured?: boolean
  authUpdatedAt?: string
  loginUrl?: string
  lastRunAt?: string
  lastRunOk?: boolean
  lastError?: string
  downloadModes?: string[]
  stats?: SourceStats
  lastLatencyMs?: number
  healthAt?: string
}

type PreviewRow = {
  token: string
  title: string
  duration: string
}

const CAP_LABEL: Record<string, string> = {
  scrape: '列表',
  detail: '详情',
  cover: '封面',
  download: '下载',
}

export function BuiltinParsersCard() {
  const [busy, setBusy] = React.useState<string | null>(null)
  const [authFor, setAuthFor] = React.useState<string | null>(null)
  const [cookieDraft, setCookieDraft] = React.useState('')
  const [authMsg, setAuthMsg] = React.useState('')
  const [authBusy, setAuthBusy] = React.useState(false)
  const [preview, setPreview] = React.useState<{ id: string; rows: PreviewRow[] } | null>(null)
  const [rankReport, setRankReport] = React.useState<{ id: string; name: string; results: RankTestResult[] } | null>(null)
  const [desktop, setDesktop] = React.useState(false)

  React.useEffect(() => {
    fetch('/api/desktop', { cache: 'no-store' })
      .then(r => r.json())
      .then((d: { desktop?: boolean }) => setDesktop(!!d.desktop))
      .catch(() => {})
  }, [])

  const query = useQuery<{ ok: boolean; items: SourceItem[] }>({
    queryKey: ['builtin-sources'],
    queryFn: async () => {
      const res = await fetch('/api/sources', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取内置解析器失败')
      return res.json()
    },
    refetchInterval: 30_000,
  })
  const items = query.data?.items || []
  const refresh = () => query.refetch()

  const toggle = async (item: SourceItem) => {
    setBusy('enable:' + item.id)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/sources/enable', {
        id: item.id,
        enabled: !item.enabled,
      })
      if (!r.ok) throw new Error(r.error || '切换失败')
      toast.success(item.enabled ? `已禁用 ${item.name}` : `已启用 ${item.name}`)
      await refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const test = async (item: SourceItem) => {
    setBusy('test:' + item.id)
    setPreview(null)
    try {
      const r = await post<{
        ok: boolean
        error?: string
        count?: number
        rows?: PreviewRow[]
      }>('/api/sources/test', {
        id: item.id,
        rank: item.ranks[0]?.key || '',
        limit: 2,
        resolve: true,
      })
      if (!r.ok) {
        toast.error(r.error || '测试失败')
        return
      }
      setPreview({ id: item.id, rows: r.rows || [] })
      toast.success(`测试通过：抓到 ${r.count ?? r.rows?.length ?? 0} 条`)
      await refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const health = async (item: SourceItem) => {
    setBusy('health:' + item.id)
    try {
      const r = await post<{
        ok: boolean
        items?: { id: string; ok: boolean; latencyMs?: number; code?: string; error?: string }[]
      }>('/api/sources/health', { id: item.id })
      const it = r.items?.find(x => x.id === item.id)
      if (it?.ok) toast.success(`健康检查通过：${it.latencyMs ?? 0} ms`)
      else toast.error(it?.error || '健康检查失败')
      await refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const testAll = async (item: SourceItem) => {    setBusy('testall:' + item.id)
    try {
      const r = await post<{
        ok: boolean
        error?: string
        passed?: number
        total?: number
        results?: RankTestResult[]
      }>('/api/sources/test-all', { id: item.id, limit: 1 })
      if (!r.ok) {
        toast.error(r.error || '测试失败')
        return
      }
      setRankReport({ id: item.id, name: item.name, results: r.results || [] })
      toast.success(`榜单测试完成：${r.passed ?? 0}/${r.total ?? r.results?.length ?? 0} 通过`)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const openAuth = (item: SourceItem) => {
    setAuthFor(authFor === item.id ? null : item.id)
    setCookieDraft('')
    setAuthMsg('')
  }

  const desktopLogin = async (item: SourceItem) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/desktop/login', { id: item.id })
      if (!r.ok) throw new Error(r.error || '打开登录窗口失败')
      toast.success('已打开登录窗口：首次登录后关闭窗口会自动保存 Cookie')
    } catch (err) {
      toast.error((err as Error).message)
    }
  }

  const captureCookie = async (item: SourceItem) => {
    try {
      const r = await post<{ ok: boolean; error?: string; length?: number }>('/api/desktop/login/capture', { id: item.id })
      if (!r.ok) throw new Error(r.error || '读取 Cookie 失败')
      toast.success(`已读取并保存 Cookie（${r.length || 0} 字符）`)
      setAuthMsg('登录凭据已保存')
      void refresh()
    } catch (err) {
      toast.error((err as Error).message)
    }
  }

  const saveAuth = async (item: SourceItem) => {
    if (!cookieDraft.trim()) {
      setAuthMsg('先粘贴 Cookie')
      return
    }
    setAuthBusy(true)
    setAuthMsg('')
    try {
      const r = await post<{
        ok: boolean
        error?: string
        loggedIn?: boolean
        message?: string
        testError?: string
      }>('/api/sources/auth', { id: item.id, cookie: cookieDraft })
      if (!r.ok) {
        setAuthMsg(r.error || '保存失败')
        return
      }
      setAuthMsg(r.message || (r.loggedIn ? '登录有效' : '已保存，但未确认登录状态'))
      setCookieDraft('')
      toast.success('登录凭据已加密保存')
      await refresh()
    } catch (e) {
      setAuthMsg((e as Error).message)
    } finally {
      setAuthBusy(false)
    }
  }

  const testAuth = async (item: SourceItem) => {
    setAuthBusy(true)
    setAuthMsg('')
    try {
      const r = await post<{ ok: boolean; error?: string; loggedIn?: boolean; message?: string }>(
        '/api/sources/auth/test',
        { id: item.id },
      )
      if (!r.ok) {
        setAuthMsg(r.error || '测试失败')
        return
      }
      setAuthMsg(r.message || (r.loggedIn ? '登录有效' : '登录可能已失效'))
    } catch (e) {
      setAuthMsg((e as Error).message)
    } finally {
      setAuthBusy(false)
    }
  }

  const clearAuth = async (item: SourceItem) => {
    setAuthBusy(true)
    setAuthMsg('')
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/sources/auth/clear', { id: item.id })
      if (!r.ok) throw new Error(r.error || '清除失败')
      setAuthMsg('已清除')
      toast.success('已清除登录凭据')
      await refresh()
    } catch (e) {
      setAuthMsg((e as Error).message)
    } finally {
      setAuthBusy(false)
    }
  }

  return (
    <Card className="p-4 min-[1100px]:col-span-2">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2">
          <span className="grid size-7 shrink-0 place-items-center rounded-lg border border-border text-primary">
            <Plug className="size-3.5" />
          </span>
          <div>
            <div className="text-caption font-semibold">内置解析器</div>
            <div className="text-meta text-subtle">
              随程序编译，无需安装；这里只管理启停、测试和登录凭据。
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Link to="/diagnostics" className="text-meta text-primary hover:underline">
            解析引擎 →
          </Link>
          <Button size="sm" variant="outline" onClick={() => void refresh()} disabled={query.isFetching}>
            <RefreshCw className={cn('size-3.5', query.isFetching && 'animate-spin')} />
            刷新
          </Button>
        </div>
      </div>

      {query.isLoading ? (
        <div className="mt-3 space-y-2">
          <Skeleton className="h-16" />
          <Skeleton className="h-16" />
        </div>
      ) : query.error ? (
        <div className="mt-3">
          <ApiError title="内置解析器加载失败" error={query.error} onRetry={() => void query.refetch()} busy={query.isFetching} />
        </div>
      ) : (
        <div className="mt-3 grid gap-2">
          {items.map(item => (
            <div key={item.id} className="rounded-control border border-border bg-surface-2 p-3">
              <div className="flex flex-wrap items-start gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-body font-semibold">{item.name}</span>
                    <Badge tone="muted">{item.id}</Badge>
                    <Badge tone="muted">v{item.version}</Badge>
                    {item.enabled ? <Badge tone="ok">启用</Badge> : <Badge tone="bad">已禁用</Badge>}
                    {item.lastRunAt ? (
                      item.lastRunOk ? <Badge tone="ok">最近正常</Badge> : <Badge tone="bad">最近失败</Badge>
                    ) : (
                      <Badge tone="muted">未运行</Badge>
                    )}
                    {item.authType ? (
                      item.authConfigured ? <Badge tone="ok">已登录</Badge> : <Badge tone="muted">未登录</Badge>
                    ) : null}
                  </div>
                  {item.description ? (
                    <div className="mt-1 text-meta leading-relaxed text-muted">{item.description}</div>
                  ) : null}
                  <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                    {item.capabilities.map(c => (
                      <Badge key={c} tone="muted">{CAP_LABEL[c] || c}</Badge>
                    ))}
                    {item.downloadModes?.map(m => (
                      <Badge key={'dm-' + m} tone="muted">下载 {m}</Badge>
                    ))}
                  </div>
                  {item.ranks.length ? (
                    <div className="mt-1 flex min-w-0 items-center gap-1.5">
                      <span className="shrink-0 text-meta text-subtle">榜单</span>
                      <OverflowTags
                        className="flex-1"
                        items={item.ranks.map(r => ({ key: r.key, label: r.label }))}
                      />
                    </div>
                  ) : null}
                  {item.lastError ? (
                    <div className="mt-1 line-clamp-2 text-meta text-danger">{item.lastError}</div>
                  ) : null}
                  {item.healthAt ? (
                    <div className="mt-1 text-meta text-subtle">
                      健康：{item.lastLatencyMs ?? 0} ms · {item.healthAt}
                      {item.stats ? ` · 请求成功 ${item.stats.ok} / 失败 ${item.stats.failed} / 拦截 ${item.stats.blocked}` : ''}
                    </div>
                  ) : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Switch
                    checked={item.enabled}
                    onCheckedChange={() => void toggle(item)}
                    disabled={busy !== null}
                    aria-label={item.enabled ? '禁用解析器' : '启用解析器'}
                  />
                  <Button size="sm" variant="outline" onClick={() => void test(item)} disabled={busy !== null || !item.enabled}>
                    {busy === 'test:' + item.id ? '测试中…' : '测试'}
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => void health(item)} disabled={busy !== null || !item.enabled}>
                    {busy === 'health:' + item.id ? '检查中…' : '健康检查'}
                  </Button>
                  {item.ranks.length > 1 ? (
                    <Button size="sm" variant="outline" onClick={() => void testAll(item)} disabled={busy !== null || !item.enabled}>
                      {busy === 'testall:' + item.id ? '测试中…' : '全部榜单'}
                    </Button>
                  ) : null}
                  {item.authType ? (
                    <Button size="sm" variant="outline" onClick={() => openAuth(item)} disabled={busy !== null}>
                      <KeyRound className="size-3.5" />
                      {item.authConfigured ? '重新登录' : '登录'}
                    </Button>
                  ) : null}
                </div>
              </div>

              {authFor === item.id ? (
                <div className="mt-3 rounded-control border border-border bg-background-2 p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 text-meta font-medium">
                      <LogIn className="size-3.5 text-primary" />
                      登录 {item.name}
                    </div>
                    {item.loginUrl ? (
                      <div className="flex items-center gap-2">
                        <a
                          href={item.loginUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 text-meta text-primary underline underline-offset-2"
                        >
                          打开登录页 <ExternalLink className="size-3" />
                        </a>
                        {desktop ? (
                          <Button size="sm" variant="outline" onClick={() => void desktopLogin(item)}>
                            应用内登录
                          </Button>
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                  <div className="mt-1 text-meta leading-relaxed text-subtle">
                    桌面端点「应用内登录」后关闭窗口会自动读取并保存 Cookie；已保存凭据时，重新登录后点「读取 Cookie」覆盖。凭据只保存在本机，不会写进日志。
                  </div>
                  <textarea
                    value={cookieDraft}
                    onChange={e => {
                      setCookieDraft(e.target.value)
                      setAuthMsg('')
                    }}
                    spellCheck={false}
                    autoComplete="off"
                    placeholder="PHPSESSID=...; token=..."
                    className="mt-2 h-[72px] w-full resize-y rounded-control border border-border bg-surface-2 p-2.5 font-mono text-meta leading-relaxed outline-none placeholder:text-subtle focus:border-border-strong"
                  />
                  {authMsg ? <div className="mt-1.5 text-meta text-muted">{authMsg}</div> : null}
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    <Button size="sm" onClick={() => void saveAuth(item)} disabled={authBusy}>
                      {authBusy ? '处理中…' : '保存并测试'}
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => void testAuth(item)} disabled={authBusy || !item.authConfigured}>
                      测试登录
                    </Button>
                    {desktop ? (
                      <Button size="sm" variant="outline" onClick={() => void captureCookie(item)}>
                        读取 Cookie
                      </Button>
                    ) : null}
                    <Button size="sm" variant="danger" onClick={() => void clearAuth(item)} disabled={authBusy || !item.authConfigured}>
                      清除
                    </Button>
                    <Button size="sm" variant="ghost" className="ml-auto" onClick={() => setAuthFor(null)}>
                      关闭
                    </Button>
                  </div>
                  {item.authConfigured && item.authUpdatedAt ? (
                    <div className="mt-1.5 text-meta text-subtle">已保存：{item.authUpdatedAt}</div>
                  ) : null}
                </div>
              ) : null}

              {preview?.id === item.id ? (
                <div className="mt-3 overflow-hidden rounded-control border border-border">
                  <div className="border-b border-border bg-surface-2 px-2.5 py-1.5 text-meta text-subtle">
                    预览（不写库）· {preview.rows.length} 条
                  </div>
                  {preview.rows.map(row => (
                    <div key={row.token} className="grid grid-cols-[minmax(0,1.2fr)_minmax(0,2fr)_70px] items-center gap-2 border-b border-border px-2.5 py-1.5 last:border-b-0">
                      <span className="truncate font-mono text-meta" title={row.token}>{row.token}</span>
                      <span className="truncate text-meta" title={row.title}>{row.title || '—'}</span>
                      <span className="text-right font-mono text-meta text-subtle">{row.duration || '—'}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ))}
        </div>
      )}

      <Dialog open={!!rankReport} onOpenChange={open => { if (!open) setRankReport(null) }}>
        <DialogContent
          title={`全部榜单测试 · ${rankReport?.name || ''}`}
          description="每个榜单抓 1 条验证列表页和详情页；不写台账。"
          size="md"
        >
          <div className="max-h-[60vh] overflow-auto p-3">
            <div className="mb-2 text-meta text-muted">
              通过 {rankReport?.results.filter(r => r.ok).length || 0} / {rankReport?.results.length || 0}
            </div>
            {rankReport?.results.map(r => (
              <div key={r.rank} className="border-b border-border py-2 text-meta last:border-b-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="w-48 shrink-0 truncate font-medium" title={`${r.rank} · ${r.label}`}>{r.label || r.rank}</span>
                  <Badge tone={r.ok ? 'ok' : 'bad'}>{r.ok ? '通过' : '失败'}</Badge>
                  <span className="text-meta text-subtle">列表 {r.count} 条</span>
                  <span className={cn('text-meta', r.detailOK ? 'text-success' : 'text-danger')}>详情 {r.detailOK ? '✓' : '✗'}</span>
                  <span className={cn('text-meta', r.coverOK ? 'text-success' : 'text-warning')}>封面 {r.coverOK ? '✓' : '✗'}</span>
                  <span className={cn('text-meta', r.resolveOK ? 'text-success' : 'text-danger')}>解析 {r.resolveOK ? '✓' : '✗'}</span>
                  {r.mode ? <span className="text-meta text-subtle">{r.mode}</span> : null}
                  {typeof r.latencyMs === 'number' ? <span className="text-meta text-subtle">{r.latencyMs} ms</span> : null}
                </div>
                {r.error ? <div className="mt-1 line-clamp-2 text-meta text-danger" title={r.error}>{r.error}</div> : null}
                {r.listURL ? <div className="mt-0.5 truncate font-mono text-meta text-subtle" title={r.listURL}>{r.listURL}</div> : null}
              </div>
            ))}
          </div>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
