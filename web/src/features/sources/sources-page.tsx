import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  Download,
  FileJson,
  History,
  KeyRound,
  LogIn,
  Plug,
  RefreshCw,
  Trash2,
  Upload,
} from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { cn } from '@/lib/utils'
import { confirmAction } from '@/store/confirm'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/components/api-error'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { PlatformsPage } from '@/features/platforms/platforms-page'

type Rank = { key: string; label: string; group?: string }

type RankTestResult = {
  rank: string
  label: string
  ok: boolean
  count: number
  listURL?: string
  listOK?: boolean
  detailOK?: boolean
  coverOK?: boolean
  resolveOK?: boolean
  mode?: string
  error?: string
}

type SourceItem = {
  id: string
  name: string
  version: string
  author?: string
  description?: string
  baseUrl: string
  hosts: string[]
  capabilities: string[]
  ranks: Rank[]
  enabled: boolean
  origin: string
  runtime?: string
  processStatus?: string
  path: string
  installedAt?: string
  lastRunAt?: string
  lastRunOk?: boolean
  lastError?: string
  authType?: string
  authConfigured?: boolean
  authUpdatedAt?: string
  loginUrl?: string
  checkUrl?: string
  tier?: string
  replacement?: string
  deprecated?: boolean
}

type ProviderStatus = {
  ok: boolean
  ytdlp: {
    available: boolean
    version?: string
    path?: string
    jsRuntime?: string
    cookiesSet?: boolean
    error?: string
  }
  listSources?: Array<{
    key: string
    name: string
    provider: string
    tier?: string
    replacement?: string
    deprecated?: boolean
  }>
}

type PreviewRow = {
  token: string
  title: string
  playable: string
  cover: string
  duration: string
  res: string
}

const CAP_LABEL: Record<string, string> = {
  scrape: '列表',
  detail: '详情',
  cover: '封面',
  download: '下载',
}

export function SourcesPage({ initialView = 'sources', embedded = false }: { initialView?: 'sources' | 'platforms'; embedded?: boolean } = {}) {
  const [draft, setDraft] = React.useState('')
  const [overwrite, setOverwrite] = React.useState(false)
  const [error, setError] = React.useState('')
  const [busy, setBusy] = React.useState<string | null>(null)
  const [rankReport, setRankReport] = React.useState<{ id: string; name: string; results: RankTestResult[] } | null>(null)
  const [preview, setPreview] = React.useState<{ id: string; rows: PreviewRow[] } | null>(null)
  const [authFor, setAuthFor] = React.useState<string | null>(null)
  const [cookieDraft, setCookieDraft] = React.useState('')
  const [authMsg, setAuthMsg] = React.useState('')
  const [authBusy, setAuthBusy] = React.useState(false)
  const [jsonFor, setJsonFor] = React.useState<string | null>(null)
  const [jsonText, setJsonText] = React.useState('')
  const [jsonBusy, setJsonBusy] = React.useState(false)
  const [versionsFor, setVersionsFor] = React.useState<string | null>(null)
  const [versions, setVersions] = React.useState<string[]>([])
  const [versionsBusy, setVersionsBusy] = React.useState(false)
  const [desktop, setDesktop] = React.useState(false)
  const [listBusy, setListBusy] = React.useState('')
  const [view, setView] = React.useState<'sources' | 'platforms' | 'import' | 'index' | 'engine'>(initialView)
  React.useEffect(() => {
    setView(initialView)
  }, [initialView])

  React.useEffect(() => {
    fetch('/api/desktop', { cache: 'no-store' })
      .then(r => r.json())
      .then((d: { desktop?: boolean }) => setDesktop(!!d.desktop))
      .catch(() => {})
  }, [])

  const query = useQuery<{ ok: boolean; items: SourceItem[] }>({
    queryKey: ['sources'],
    queryFn: async () => {
      const res = await fetch('/api/sources', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取源列表失败')
      return res.json()
    },
    refetchInterval: 15_000,
  })

  const items = query.data?.items || []
  const refresh = () => query.refetch()

  const providerQuery = useQuery<ProviderStatus>({
    queryKey: ['providers'],
    queryFn: async () => {
      const res = await fetch('/api/providers', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取 Provider 状态失败')
      return res.json()
    },
    refetchInterval: 30_000,
  })
  const provider = providerQuery.data
  const listSources = provider?.listSources || []
  const runListSource = async (key: string) => {
    setListBusy(key)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/scrape', { listSource: key, limit: 3 })
      if (!r.ok) throw new Error(r.error || '启动列表抓取失败')
      toast.success(`已开始抓取列表源 ${key}（最多 3 条）`)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setListBusy('')
    }
  }

  type Stat = { ok: number; blocked: number; challenge: number; failed: number }
  const statsQuery = useQuery<{ ok: boolean; items: Record<string, Stat> }>({
    queryKey: ['source-stats'],
    queryFn: async () => {
      const res = await fetch('/api/sources/stats', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取统计失败')
      return res.json()
    },
    refetchInterval: 15_000,
  })
  const stats = statsQuery.data?.items || {}

  // 在线索引：列出可安装/可更新的源包
  type IndexItem = {
    id: string
    name: string
    version: string
    description?: string
    installedVersion?: string
    updatable: boolean
    compatible: boolean
  }
  const [indexItems, setIndexItems] = React.useState<IndexItem[] | null>(null)
  const [indexUrl, setIndexUrl] = React.useState('')
  const [indexBusy, setIndexBusy] = React.useState(false)
  const [indexErr, setIndexErr] = React.useState('')

  const loadIndex = React.useCallback(async () => {
    setIndexBusy(true)
    setIndexErr('')
    try {
      const res = await fetch('/api/sources/index', { cache: 'no-store' })
      const data = await res.json()
      if (!data.ok) throw new Error(data.error || '读取索引失败')
      setIndexItems(data.items || [])
      setIndexUrl(data.indexUrl || '')
    } catch (e) {
      setIndexErr((e as Error).message)
      setIndexItems(null)
    } finally {
      setIndexBusy(false)
    }
  }, [])

  React.useEffect(() => { void loadIndex() }, [loadIndex])

  const installFromIndex = async (it: IndexItem) => {
    setBusy(`idx:${it.id}`)
    try {
      const r = await post<{ ok: boolean; error?: string; version?: string }>('/api/sources/install', { id: it.id })
      if (!r.ok) throw new Error(r.error || '安装失败')
      toast.success(`${it.name || it.id} 已${it.updatable ? '更新' : '安装'}到 v${r.version || it.version}`)
      refresh()
      void loadIndex()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const importFromFile = async (file: File | undefined) => {
    if (!file) return
    setError('')
    if (file.name.toLowerCase().endsWith('.rkx')) {
      const trust = await confirmAction({
        title: '导入原生 Extractor？',
        description: 'RKX 包含在本机运行的 Go 可执行文件。它拥有当前用户权限，请只导入你信任的来源。',
        confirmText: '信任并导入',
      })
      if (!trust) return
      setBusy('import-rkx')
      try {
        const res = await fetch(`/api/sources/import-rkx?overwrite=${overwrite ? '1' : '0'}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/octet-stream' },
          body: await file.arrayBuffer(),
        })
        const r = await res.json() as { ok: boolean; error?: string; source?: { id: string; name: string; version: string } }
        if (!r.ok) throw new Error(r.error || '原生源导入失败')
        toast.success(`已导入原生源 ${r.source?.name || r.source?.id} v${r.source?.version}`)
        setOverwrite(false)
        await refresh()
      } catch (e) {
        setError((e as Error).message)
      } finally {
        setBusy(null)
      }
      return
    }
    if (file.name.toLowerCase().endsWith('.zip') || file.type === 'application/zip') {
      setBusy('import-zip')
      try {
        const res = await fetch(`/api/sources/import-zip?overwrite=${overwrite ? '1' : '0'}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/zip' },
          body: await file.arrayBuffer(),
        })
        const r = await res.json() as { ok: boolean; error?: string; imported?: Array<{ name?: string; id?: string }>; errors?: string[] }
        if (!r.ok) throw new Error(r.error || 'ZIP 导入失败')
        toast.success(`已导入 ${r.imported?.length || 0} 个源`)
        if (r.errors?.length) toast.warning(`${r.errors.length} 个源导入失败`, { duration: 8000 })
        setOverwrite(false)
        await refresh()
      } catch (e) {
        setError((e as Error).message)
        toast.error((e as Error).message)
      } finally {
        setBusy(null)
      }
      return
    }
    const text = await file.text()
    setDraft(text)
  }

  const doImport = async () => {
    if (!draft.trim()) {
      setError('先粘贴源包 JSON，或选择一个 .json 文件')
      return
    }
    setBusy('import')
    setError('')
    try {
      const r = await post<{ ok: boolean; error?: string; source?: { id: string; name: string } }>(
        '/api/sources/import',
        { data: draft, overwrite },
      )
      if (!r.ok) {
        setError(r.error || '导入失败')
        toast.error('导入失败')
        return
      }
      toast.success(`已导入 ${r.source?.name || r.source?.id || '源'}`)
      setDraft('')
      setOverwrite(false)
      await refresh()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const toggle = async (item: SourceItem) => {
    setBusy('toggle:' + item.id)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/sources/enable', {
        id: item.id,
        enabled: !item.enabled,
      })
      if (!r.ok) throw new Error(r.error || '操作失败')
      await refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const remove = async (item: SourceItem) => {
    const ok = await confirmAction({
      title: `删除源「${item.name}」？`,
      description: '只删除导入的源包文件，不影响已经入库的台账。',
      confirmText: '删除',
      danger: true,
    })
    if (!ok) return
    setBusy('remove:' + item.id)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/sources/remove', { id: item.id })
      if (!r.ok) throw new Error(r.error || '删除失败')
      toast.success('已删除')
      if (preview?.id === item.id) setPreview(null)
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

  const testAll = async (item: SourceItem) => {
    setBusy('testall:' + item.id)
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

  const exportItem = (item: SourceItem) => {
    const a = document.createElement('a')
    a.href = `/api/sources/export?id=${encodeURIComponent(item.id)}`
    a.download = `${item.id}.json`
    a.click()
  }

  const showJson = async (item: SourceItem) => {
    setJsonBusy(true)
    try {
      const res = await fetch(`/api/sources/package?id=${encodeURIComponent(item.id)}`, { cache: 'no-store' })
      const data = await res.json()
      if (!res.ok || !data.ok) throw new Error(data.error || '读取源包失败')
      setJsonText(JSON.stringify(data.package, null, 2))
      setJsonFor(item.id)
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      setJsonBusy(false)
    }
  }

  const openVersions = async (item: SourceItem) => {
    setVersionsFor(item.id)
    setVersionsBusy(true)
    try {
      const res = await fetch(`/api/sources/versions?id=${encodeURIComponent(item.id)}`, { cache: 'no-store' })
      const data = await res.json() as { ok: boolean; versions?: string[]; error?: string }
      if (!res.ok || !data.ok) throw new Error(data.error || '读取版本失败')
      setVersions(data.versions || [])
    } catch (e) {
      toast.error((e as Error).message)
      setVersionsFor(null)
    } finally {
      setVersionsBusy(false)
    }
  }

  const rollbackVersion = async (version: string) => {
    if (!versionsFor) return
    const ok = await confirmAction({
      title: `回滚到 ${version}？`,
      description: '会重新加载该版本的 Extractor；现有榜单和快照不受影响。',
      confirmText: '回滚',
    })
    if (!ok) return
    setVersionsBusy(true)
    try {
      const r = await post<{ ok: boolean; version?: string; error?: string }>('/api/sources/rollback', {
        id: versionsFor,
        version,
      })
      if (!r.ok) throw new Error(r.error || '回滚失败')
      toast.success(`已回滚到 v${r.version || version}`)
      setVersionsFor(null)
      await refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setVersionsBusy(false)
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
    const ok = await confirmAction({
      title: '清除登录凭据？',
      description: '只删除本机保存的 Cookie，不会注销浏览器里的登录。',
      confirmText: '清除',
      danger: true,
    })
    if (!ok) return
    setAuthBusy(true)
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

  if (query.isLoading) {
    return (
      <div className="grid gap-3 p-4">
        <Skeleton className="h-[220px] rounded-[14px]" />
        <Skeleton className="h-[160px] rounded-[14px]" />
      </div>
    )
  }

  if (query.error) {
    return (
      <div className={embedded ? '' : 'p-4'}>
        <ApiError title="源列表加载失败" error={query.error} onRetry={() => void query.refetch()} busy={query.isFetching} />
      </div>
    )
  }

  return (
    <div className={cn('grid gap-3', !embedded && 'p-4')}>
      <div className="flex flex-wrap items-center gap-1.5 rounded-[12px] border border-[color:var(--border)] bg-[color:var(--surface-2)] p-1.5">
        {([
          ['sources', `我的源 ${items.length}`],
          ['platforms', '平台'],
          ['import', '导入 / 编辑'],
          ['index', '在线索引'],
          ['engine', '引擎状态'],
        ] as const).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setView(key)}
            className={cn(
              'h-8 rounded-[9px] px-3 text-[11px] transition-colors',
              view === key
                ? 'bg-[color:var(--surface)] font-medium text-[color:var(--text)] shadow-sm'
                : 'text-[color:var(--muted)] hover:text-[color:var(--text)]',
            )}
          >
            {label}
          </button>
        ))}
      </div>

      <div hidden={view !== 'platforms'}>
        <PlatformsPage />
      </div>

      <div hidden={view !== 'engine'}>
      <Card className="p-4">
        <SectionTitle
          icon={Plug}
          title="Provider 引擎"
          sub="单条解析、封面、下载由 yt-dlp 接管；下面的列表源只负责榜单/分类"
        />
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Badge tone={provider?.ytdlp?.available ? 'ok' : 'bad'}>
            {provider?.ytdlp?.available ? 'yt-dlp 已就绪' : 'yt-dlp 未安装'}
          </Badge>
          {provider?.ytdlp?.version ? <Badge tone="muted">v{provider.ytdlp.version}</Badge> : null}
          {provider?.ytdlp?.jsRuntime ? (
            <Badge tone="ok">JS: {provider.ytdlp.jsRuntime.split(':')[0]}</Badge>
          ) : provider?.ytdlp?.available ? (
            <Badge tone="bad">未检测到 JS runtime</Badge>
          ) : null}
          {provider?.ytdlp?.cookiesSet ? <Badge tone="ok">Cookie 已配置</Badge> : null}
          <Badge tone="muted">{listSources.length} 个列表源</Badge>
          <Button size="sm" variant="outline" className="ml-auto" onClick={() => void providerQuery.refetch()} disabled={providerQuery.isFetching}>
            <RefreshCw className={cn('size-3.5', providerQuery.isFetching && 'animate-spin')} />
            刷新状态
          </Button>
        </div>
        {provider?.ytdlp?.error ? (
          <div className="mt-2 text-[9.5px] text-[color:var(--danger)]">{provider.ytdlp.error}</div>
        ) : null}
        {listSources.length ? (
          <div className="mt-2 flex flex-wrap items-center gap-1.5">
            <span className="text-[9px] text-[color:var(--subtle)]">点列表源抓 3 条测试：</span>
            {listSources.slice(0, 12).map(s => (
              <button
                key={s.key}
                type="button"
                disabled={!!listBusy || s.deprecated}
                onClick={() => void runListSource(s.key)}
                title={s.replacement ? `建议替代：${s.replacement}` : s.provider}
                className="disabled:cursor-not-allowed disabled:opacity-50"
              >
                <Badge tone={s.deprecated ? 'bad' : s.tier === 'legacy' ? 'muted' : 'ok'}>
                  {listBusy === s.key ? '抓取中…' : s.name || s.key}
                  {s.replacement ? ` → ${s.replacement}` : ''}
                </Badge>
              </button>
            ))}
          </div>
        ) : null}
      </Card>
      </div>

      <div hidden={view !== 'import'}>
      <Card className="p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <SectionTitle
            icon={Plug}
            title="外部源"
            sub="声明式 JSON 源包：导入即用，不需要重新编译。安装目录 %APPDATA%\Reelkeep\sources"
          />
          <div className="flex items-center gap-2">
            <Badge tone="muted">{items.length} 个源</Badge>
            <Button size="sm" variant="outline" onClick={() => refresh()} disabled={query.isFetching}>
              <RefreshCw className={cn('size-3.5', query.isFetching && 'animate-spin')} />
              刷新
            </Button>
          </div>
        </div>

        <div className="mt-4 grid gap-3">
          <label className="flex cursor-pointer items-center gap-2 text-[10px] text-[color:var(--muted)]">
            <input
              type="file"
              accept=".json,.zip,application/json,application/zip"
              className="hidden"
              onChange={e => {
                void importFromFile(e.target.files?.[0])
                e.target.value = ''
              }}
            />
            <span className="inline-flex h-8 items-center gap-1.5 rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 text-[11px] hover:bg-[color:var(--surface-3)]">
              <FileJson className="size-3.5" /> 选择源包文件（JSON/ZIP）
            </span>
            <span className="text-[color:var(--subtle)]">或直接把 JSON 粘贴到下面；ZIP 会导入其中所有 .json</span>
          </label>

          <textarea
            value={draft}
            onChange={e => {
              setDraft(e.target.value)
              setError('')
            }}
            spellCheck={false}
            placeholder={'{\n  "schema": 1,\n  "id": "example",\n  "name": "Example",\n  ...\n}'}
            className="h-[150px] w-full resize-y rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] p-2.5 font-mono text-[10px] leading-relaxed text-[color:var(--foreground)] outline-none placeholder:text-[color:var(--subtle)] focus:border-[color:var(--border-strong)]"
          />

          {error ? (
            <pre className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded-[9px] border border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_6%,transparent)] p-2.5 font-mono text-[9.5px] leading-relaxed text-[color:var(--danger)]">
              {error}
            </pre>
          ) : null}

          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-1.5 text-[10px] text-[color:var(--muted)]">
              <input
                type="checkbox"
                checked={overwrite}
                onChange={e => setOverwrite(e.target.checked)}
                className="size-3.5 accent-[color:var(--primary)]"
              />
              覆盖同 id 的已安装源
            </label>
            <div className="ml-auto flex items-center gap-2">
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setDraft('')
                  setError('')
                }}
                disabled={!draft && !error}
              >
                清空
              </Button>
              <Button size="sm" onClick={() => void doImport()} disabled={busy !== null}>
                <Upload className="size-3.5" />
                {busy === 'import' ? '校验中…' : '校验并导入'}
              </Button>
            </div>
          </div>
        </div>
      </Card>
      </div>

      <div hidden={view !== 'index'}>
      <Card className="p-4">
        <div className="flex flex-wrap items-center gap-2">
          <div className="text-[12px] font-semibold">可用源（在线索引）</div>
          <Badge tone="muted">{indexItems ? `${indexItems.length} 个` : '未加载'}</Badge>
          <span className="truncate text-[9.5px] text-[color:var(--subtle)]">{indexUrl || '索引地址见设置 → 下载设置'}</span>
          <Button size="sm" variant="outline" className="ml-auto" onClick={() => void loadIndex()} disabled={indexBusy}>
            <RefreshCw className={cn('size-3.5', indexBusy && 'animate-spin')} />
            刷新索引
          </Button>
        </div>
        {indexErr ? (
          <div className="mt-2 rounded-[8px] border border-[color:color-mix(in_srgb,var(--danger)_30%,var(--border))] px-2.5 py-2 text-[10px] text-[color:var(--danger)]">
            读取索引失败：{indexErr}
          </div>
        ) : null}
        {indexItems?.length ? (
          <div className="mt-3 divide-y divide-[color:var(--border)]">
            {indexItems.map(it => (
              <div key={it.id} className="flex flex-wrap items-center gap-2 py-2">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-[11px] font-medium">{it.name || it.id}</span>
                    <span className="text-[9px] text-[color:var(--subtle)]">v{it.version}</span>
                    {!it.compatible ? <Badge tone="bad">需要更新版本</Badge> : null}
                    {it.installedVersion && !it.updatable ? <Badge tone="ok">已安装</Badge> : null}
                    {it.updatable ? <Badge tone="new">可更新</Badge> : null}
                  </div>
                  {it.description ? (
                    <div className="mt-0.5 line-clamp-1 text-[9.5px] text-[color:var(--subtle)]">{it.description}</div>
                  ) : null}
                </div>
                <Button
                  size="sm"
                  variant={it.updatable ? 'default' : 'outline'}
                  disabled={!it.compatible || busy === `idx:${it.id}`}
                  onClick={() => void installFromIndex(it)}
                >
                  {busy === `idx:${it.id}` ? '安装中…' : it.updatable ? '更新' : it.installedVersion ? '重装' : '安装'}
                </Button>
              </div>
            ))}
          </div>
        ) : null}
      </Card>
      </div>

      <div hidden={view !== 'sources'} className="grid gap-3">
      {items.length === 0 ? (
        <Card className="p-8 text-center">
          <div className="text-[12px] font-medium">还没有安装外部源</div>
          <div className="mt-1 text-[10px] text-[color:var(--subtle)]">
            可以从仓库的 sources\ 目录导入现成的源包（每个站点一个 JSON）
          </div>
        </Card>
      ) : (
        items.map(item => (
          <Card key={item.id} className="p-4">
            <div className="flex flex-wrap items-start gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[12.5px] font-semibold">{item.name}</span>
                  <Badge tone="muted">{item.id}</Badge>
                  <Badge tone="muted">v{item.version}</Badge>
                  {item.origin === 'builtin' ? <Badge tone="default">内置</Badge> : null}
                  {item.runtime === 'native' ? <Badge tone="ok">原生 Extractor</Badge> : null}
                  {item.runtime === 'native' && item.processStatus ? (
                    <Badge tone={item.processStatus === 'running' ? 'ok' : 'muted'}>{item.processStatus === 'running' ? '进程运行中' : '进程未启动'}</Badge>
                  ) : null}
                  {item.enabled ? <Badge tone="ok">启用</Badge> : <Badge tone="bad">已禁用</Badge>}
                  {item.deprecated ? <Badge tone="bad">已退役</Badge> : null}
                  {!item.deprecated && item.tier === 'legacy' ? <Badge tone="muted">旧版</Badge> : null}
                  {item.replacement ? <Badge tone="muted">建议：{item.replacement}</Badge> : null}
                  {item.lastRunAt ? (
                    item.lastRunOk ? (
                      <Badge tone="ok">最近正常</Badge>
                    ) : (
                      <Badge tone="bad">最近失败</Badge>
                    )
                  ) : (
                    <Badge tone="muted">未运行</Badge>
                  )}
                  {item.authType ? (
                    item.authConfigured ? <Badge tone="ok">已登录</Badge> : <Badge tone="muted">未登录</Badge>
                  ) : null}
                </div>
                {item.description ? (
                  <div className="mt-1.5 text-[10px] leading-relaxed text-[color:var(--muted)]">{item.description}</div>
                ) : null}
                <div className="mt-2 flex flex-wrap items-center gap-1.5">
                  {item.capabilities.map(c => (
                    <Badge key={c} tone="muted">
                      {CAP_LABEL[c] || c}
                    </Badge>
                  ))}
                  {item.ranks.map(r => (
                    <Badge key={r.key} tone="muted">
                      {r.label}
                    </Badge>
                  ))}
                </div>
                <div className="mt-2 truncate font-mono text-[9.5px] text-[color:var(--subtle)]" title={item.baseUrl}>
                  {item.baseUrl}
                  {item.hosts.length ? ` · ${item.hosts.join(', ')}` : ''}
                </div>
                {item.lastError ? (
                  <div className="mt-1.5 line-clamp-2 text-[9.5px] text-[color:var(--danger)]">{item.lastError}</div>
                ) : null}
                {stats[item.id] ? (
                  <div className="mt-1 text-[9px] tabular-nums text-[color:var(--subtle)]">
                    请求 {stats[item.id].ok + stats[item.id].blocked + stats[item.id].challenge + stats[item.id].failed}
                    {' · '}2xx {stats[item.id].ok}
                    {' · '}拦截 {stats[item.id].blocked}
                    {' · '}挑战 {stats[item.id].challenge}
                    {stats[item.id].failed ? ` · 失败 ${stats[item.id].failed}` : ''}
                  </div>
                ) : null}
              </div>

              <div className="flex items-center gap-2">
                <Switch
                  checked={item.enabled}
                  onCheckedChange={() => void toggle(item)}
                  disabled={busy !== null}
                  aria-label={item.enabled ? '禁用源' : '启用源'}
                />
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => void test(item)}
                  disabled={busy !== null || !item.enabled}
                >
                  {busy === 'test:' + item.id ? '测试中…' : '测试'}
                </Button>
                {item.ranks.length > 1 ? (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void testAll(item)}
                    disabled={busy !== null || !item.enabled}
                  >
                    {busy === 'testall:' + item.id ? '测试中…' : '全部榜单'}
                  </Button>
                ) : null}
                {item.authType ? (
                  <Button size="sm" variant="outline" onClick={() => openAuth(item)} disabled={busy !== null}>
                    <KeyRound className="size-3.5" />
                    {item.authConfigured ? '重新登录' : '登录'}
                  </Button>
                ) : null}
                {item.runtime === 'native' ? (
                  <Button size="icon-sm" variant="ghost" title="版本与回滚" onClick={() => void openVersions(item)} disabled={versionsBusy}>
                    <History className="size-3.5" />
                  </Button>
                ) : null}
                <Button size="icon-sm" variant="ghost" title="查看完整 JSON" onClick={() => void showJson(item)} disabled={jsonBusy}>
                  <FileJson className="size-3.5" />
                </Button>
                {item.origin === 'builtin' ? null : (
                  <>
                    <Button size="icon-sm" variant="ghost" title="导出" onClick={() => exportItem(item)}>
                      <Download className="size-3.5" />
                    </Button>
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      title="删除"
                      onClick={() => void remove(item)}
                      disabled={busy !== null}
                    >
                      <Trash2 className="size-3.5 text-[color:var(--danger)]" />
                    </Button>
                  </>
                )}
              </div>
            </div>

            {authFor === item.id ? (
              <div className="mt-3 rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] p-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 text-[10.5px] font-medium">
                    <LogIn className="size-3.5 text-[color:var(--primary-2)]" />
                    登录 {item.name}
                  </div>
                  {item.loginUrl ? (
                    <div className="flex items-center gap-2">
                      <a
                        href={item.loginUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="text-[10px] text-[color:var(--primary-2)] underline underline-offset-2"
                      >
                        打开登录页 ↗
                      </a>
                      {desktop ? (
                        <Button size="sm" variant="outline" onClick={() => void desktopLogin(item)}>
                          应用内登录
                        </Button>
                      ) : null}
                    </div>
                  ) : null}
                </div>
                <div className="mt-1 text-[9.5px] leading-relaxed text-[color:var(--subtle)]">
                  桌面端点「应用内登录」：首次登录后关闭登录窗口会自动读取并保存 Cookie（含 HttpOnly）；
                  已保存过凭据时，重新登录后请点「读取 Cookie」覆盖。若读取失败，仍可手动粘贴。
                  凭据只保存在本机（Windows 用 DPAPI 加密），<b>不会</b>写进源包，也不会出现在导出文件里。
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
                  className="mt-2 h-[72px] w-full resize-y rounded-[9px] border border-[color:var(--border)] bg-[color:var(--background-2)] p-2.5 font-mono text-[10px] leading-relaxed outline-none placeholder:text-[color:var(--subtle)] focus:border-[color:var(--border-strong)]"
                />
                {authMsg ? (
                  <div className="mt-1.5 text-[9.5px] text-[color:var(--muted)]">{authMsg}</div>
                ) : null}
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  <Button size="sm" onClick={() => void saveAuth(item)} disabled={authBusy}>
                    {authBusy ? '处理中…' : '保存并测试'}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void testAuth(item)}
                    disabled={authBusy || !item.authConfigured}
                  >
                    测试登录
                  </Button>
                  {desktop ? (
                    <Button size="sm" variant="outline" onClick={() => void captureCookie(item)}>
                      读取 Cookie
                    </Button>
                  ) : null}
                  <Button
                    size="sm"
                    variant="danger"
                    onClick={() => void clearAuth(item)}
                    disabled={authBusy || !item.authConfigured}
                  >
                    清除
                  </Button>
                  <Button size="sm" variant="ghost" className="ml-auto" onClick={() => setAuthFor(null)}>
                    关闭
                  </Button>
                </div>
                {item.authConfigured && item.authUpdatedAt ? (
                  <div className="mt-1.5 text-[9px] text-[color:var(--subtle)]">已保存：{item.authUpdatedAt}</div>
                ) : null}
              </div>
            ) : null}

            {preview?.id === item.id ? (
              <div className="mt-3 overflow-hidden rounded-[9px] border border-[color:var(--border)]">
                <div className="flex items-center gap-2 border-b border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-1.5 text-[9.5px] text-[color:var(--subtle)]">
                  预览（不写库）· {preview.rows.length} 条
                </div>
                {preview.rows.map(row => (
                  <div
                    key={row.token}
                    className="grid grid-cols-[minmax(0,1.2fr)_minmax(0,2fr)_70px] items-center gap-2 border-b border-[color:var(--border)] px-2.5 py-1.5 last:border-b-0"
                  >
                    <span className="truncate font-mono text-[9.5px]" title={row.token}>
                      {row.token}
                    </span>
                    <span className="truncate text-[10px]" title={row.title}>
                      {row.title || '—'}
                    </span>
                    <span className="text-right font-mono text-[9.5px] text-[color:var(--subtle)]">{row.duration || '—'}</span>
                  </div>
                ))}
              </div>
            ) : null}
          </Card>
        ))
      )}
      </div>

      <Dialog open={!!rankReport} onOpenChange={open => { if (!open) setRankReport(null) }}>
        <DialogContent
          title={`全部榜单测试 · ${rankReport?.name || ''}`}
          description="每个榜单抓 1 条验证列表页和详情页；不写台账。"
          className="w-[min(680px,calc(100vw-40px))]"
        >
          <div className="max-h-[60vh] overflow-auto p-3">
            <div className="mb-2 text-[10px] text-[color:var(--muted)]">
              通过 {rankReport?.results.filter(r => r.ok).length || 0} / {rankReport?.results.length || 0}
            </div>
            {rankReport?.results.map(r => (
              <div key={r.rank} className="border-b border-[color:var(--border)] py-2 text-[10px] last:border-b-0">
                <div className="flex items-center gap-2">
                  <span className="w-48 shrink-0 truncate font-medium" title={`${r.rank} · ${r.label}`}>{r.label || r.rank}</span>
                  <Badge tone={r.ok ? 'ok' : 'bad'}>{r.ok ? '通过' : '失败'}</Badge>
                  <span className="text-[9px] text-[color:var(--subtle)]">列表 {r.count} 条</span>
                  <span className={cn('text-[9px]', r.detailOK ? 'text-[color:var(--success)]' : 'text-[color:var(--danger)]')}>详情 {r.detailOK ? '✓' : '✗'}</span>
                  <span className={cn('text-[9px]', r.coverOK ? 'text-[color:var(--success)]' : 'text-[color:var(--warning)]')}>封面 {r.coverOK ? '✓' : '✗'}</span>
                  <span className={cn('text-[9px]', r.resolveOK ? 'text-[color:var(--success)]' : 'text-[color:var(--danger)]')}>解析 {r.resolveOK ? '✓' : '✗'}</span>
                  {r.mode ? <span className="text-[9px] text-[color:var(--subtle)]">{r.mode}</span> : null}
                </div>
                {r.error ? <div className="mt-1 line-clamp-2 text-[9px] text-[color:var(--danger)]" title={r.error}>{r.error}</div> : null}
                {r.listURL ? <div className="mt-0.5 truncate font-mono text-[8.5px] text-[color:var(--subtle)]" title={r.listURL}>{r.listURL}</div> : null}
              </div>
            ))}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={!!versionsFor} onOpenChange={open => { if (!open) setVersionsFor(null) }}>
        <DialogContent
          title={`版本历史 · ${versionsFor ?? ''}`}
          description="回滚只切换 Extractor 版本，不修改榜单、快照或已入库条目。"
          className="w-[min(560px,calc(100vw-40px))]"
        >
          <div className="max-h-[55vh] overflow-auto p-3">
            {versionsBusy ? (
              <div className="py-6 text-center text-[10px] text-[color:var(--subtle)]">读取中…</div>
            ) : versions.length === 0 ? (
              <div className="py-6 text-center text-[10px] text-[color:var(--subtle)]">还没有可回滚的版本</div>
            ) : (
              versions.map((v, i) => (
                <div key={v} className="flex items-center gap-2 border-b border-[color:var(--border)] py-2 last:border-b-0">
                  <span className="font-mono text-[11px]">{v}</span>
                  {i === 0 ? <Badge tone="ok">最新安装</Badge> : null}
                  <Button
                    size="sm"
                    variant="outline"
                    className="ml-auto"
                    disabled={versionsBusy}
                    onClick={() => void rollbackVersion(v)}
                  >
                    回滚
                  </Button>
                </div>
              ))
            )}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={!!jsonFor} onOpenChange={open => { if (!open) setJsonFor(null) }}>
        <DialogContent
          title={`源包 JSON · ${jsonFor ?? ''}`}
          description="后端加载并校验的就是这份完整数据；列表里的字段只是摘要"
          className="w-[min(900px,calc(100vw-48px))]"
        >
          <pre className="max-h-[65vh] overflow-auto whitespace-pre-wrap break-all p-3 font-mono text-[10px] leading-5 text-[color:var(--muted)]">
            {jsonText}
          </pre>
          <div className="mt-2 flex justify-end">
            <Button
              size="sm"
              onClick={() => {
                setDraft(jsonText)
                setOverwrite(true)
                setJsonFor(null)
                toast.info('已载入编辑区；修改后点「校验并导入」保存')
              }}
            >
              载入编辑
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function SectionTitle({ icon: Icon, title, sub }: { icon: React.ComponentType<{ className?: string }>; title: string; sub: string }) {
  return (
    <div className="flex items-start gap-2">
      <span className="grid size-7 shrink-0 place-items-center rounded-lg border border-[color:var(--border)] text-[color:var(--primary-2)]">
        <Icon className="size-3.5" />
      </span>
      <div>
        <div className="text-[11.5px] font-semibold">{title}</div>
        <div className="text-[9.5px] text-[color:var(--subtle)]">{sub}</div>
      </div>
    </div>
  )
}
