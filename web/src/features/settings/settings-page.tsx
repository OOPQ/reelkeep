import * as React from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  Database,
  Download,
  ExternalLink,
  FolderOpen,
  Gauge,
  Image,
  LayoutGrid,
  RefreshCw,
  RotateCcw,
  Save,
  ScanLine,
  ShieldCheck,
  Trash2,
  Wrench,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAppState } from '@/features/use-app-state'
import { useUiStore } from '@/store/ui'
import { confirmAction } from '@/store/confirm'
import { post } from '@/lib/api'
import { cn, formatBytes, formatCount } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Card } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { ApiError } from '@/components/api-error'
import { ContentSourcesPage } from './content-sources-page'
import { ToolSettingsCard } from '@/features/tools/tool-status'

export function SettingsPage() {
  const qc = useQueryClient()
  const [searchParams] = useSearchParams()
  const { data, isLoading, refetch, isFetching, error } = useAppState(5_000)
  const density = useUiStore(s => s.density)
  const setDensity = useUiStore(s => s.setDensity)
  const longPressRate = useUiStore(s => s.longPressRate)
  const setLongPressRate = useUiStore(s => s.setLongPressRate)
  const [proxy, setProxy] = React.useState('')
  const [sourceIndex, setSourceIndex] = React.useState('')
  const [ytCookies, setYtCookies] = React.useState('')
  const [ytJsRuntime, setYtJsRuntime] = React.useState('')
  const [ytHandoff, setYtHandoff] = React.useState(true)
  const [concurrent, setConcurrent] = React.useState('3')
  const [httpConnections, setHttpConnections] = React.useState('8')
  const [perSource, setPerSource] = React.useState('4')
  const [retryCount, setRetryCount] = React.useState('4')
  const [retryDelay, setRetryDelay] = React.useState('1')
  const [httpLimit, setHttpLimit] = React.useState('0')
  const [czkawka, setCzkawka] = React.useState('')
  const [busy, setBusy] = React.useState<string | null>(null)
  const [gifPreview, setGifPreview] = React.useState(() => {
    try { return localStorage.getItem('pektino.preview.enabled') !== '0' } catch { return true }
  })
  const [backups, setBackups] = React.useState<{ name: string; path: string; size: number; modifiedAt: string }[]>([])
  const [backupPending, setBackupPending] = React.useState<{ name: string; requestedAt: string } | null>(null)
  const [backupBusy, setBackupBusy] = React.useState(false)
  const [restoreBusy, setRestoreBusy] = React.useState('')
  const [checking, setChecking] = React.useState(false)
  const [updateInfo, setUpdateInfo] = React.useState<{ current: string; latest: string; hasUpdate: boolean; url: string } | null>(null)
  const [updateStatus, setUpdateStatus] = React.useState<{
    current: string
    canRollback: boolean
    reason: string
    signatureConfigured: boolean
    signatureRequired: boolean
    previous?: { version?: string }
    lastUpdate?: { signed?: boolean; signatureError?: string }
  } | null>(null)
  const [updateErr, setUpdateErr] = React.useState('')
  const [desktop, setDesktop] = React.useState(false)
  const [platform, setPlatform] = React.useState('')
  const [applying, setApplying] = React.useState(false)
  const [invalidOpen, setInvalidOpen] = React.useState(false)
  type InvalidFile = { token: string; title: string; path: string; reason: string }
  const invalidQuery = useQuery<{ ok: boolean; count: number; items: InvalidFile[] }>({
    queryKey: ['invalid-files'],
    queryFn: async () => {
      const res = await fetch('/api/invalid-files', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取无效文件失败')
      return res.json()
    },
    staleTime: 30_000,
  })
  const invalidItems = invalidQuery.data?.items || []
  const revealInvalid = async (token: string) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/reveal', { token })
      if (!r.ok) throw new Error(r.error || '打开失败')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const loadUpdateStatus = React.useCallback(async () => {
    try {
      const res = await fetch('/api/update/status', { cache: 'no-store' })
      if (!res.ok) return
      setUpdateStatus(await res.json())
    } catch {
      // 诊断信息不是关键路径
    }
  }, [])

  React.useEffect(() => {
    void loadUpdateStatus()
  }, [loadUpdateStatus])

  React.useEffect(() => {
    fetch('/api/desktop', { cache: 'no-store' })
      .then(r => r.json())
      .then((d: { desktop?: boolean; platform?: string }) => {
        setDesktop(!!d.desktop)
        setPlatform(d.platform || '')
      })
      .catch(() => {})
  }, [])

  React.useEffect(() => {
    if (!data?.settings) return
    setProxy(data.settings.proxy || '')
    setSourceIndex(data.settings.sourceIndexUrl || '')
    setYtCookies(data.settings.ytDlpCookies || '')
    setYtJsRuntime(data.settings.ytDlpJsRuntime || '')
    setYtHandoff(data.settings.ytDlpHandoff !== false)
    setConcurrent(String(data.settings.concurrent || 3))
    setHttpConnections(String(data.settings.httpConnections || 8))
    setPerSource(String(data.settings.perSourceConcurrent || 4))
    setRetryCount(String(data.settings.retryCount || 4))
    setRetryDelay(String(data.settings.retryDelay || 1))
    setHttpLimit(String(data.settings.httpLimitKB || 0))
    setCzkawka(data.settings.czkawkaPath || '')
  }, [data?.settings])

  const after = () => qc.invalidateQueries({ queryKey: ['state'] })

  const loadBackups = React.useCallback(async () => {
    try {
      const res = await fetch('/api/backups', { cache: 'no-store' })
      if (!res.ok) return
      const data = await res.json() as { items?: typeof backups; pending?: { name: string; requestedAt: string } }
      setBackups(data.items || [])
      setBackupPending(data.pending || null)
    } catch { }
  }, [])

  React.useEffect(() => { void loadBackups() }, [loadBackups])

  const restoreBackup = async (name: string) => {
    const ok = await confirmAction({
      title: '恢复数据库备份',
      description: `将用「${name}」替换当前数据库。当前数据库会先另存一份 pre-restore 备份；恢复后应用会退出，请重新打开。`,
      confirmText: '准备恢复',
    })
    if (!ok) return
    setRestoreBusy(name)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/backup/restore', { name })
      if (!r.ok) throw new Error(r.error || '准备恢复失败')
      setBackupPending({ name, requestedAt: new Date().toISOString() })
      toast.success('已准备恢复；应用退出后重新打开即可完成')
      if (desktop) {
        try { await post('/api/app/quit', {}) } catch { }
      }
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setRestoreBusy('')
    }
  }

  const cancelRestore = async () => {
    try {
      const res = await fetch('/api/backup/restore', { method: 'DELETE' })
      const r = await res.json() as { ok: boolean; error?: string }
      if (!r.ok) throw new Error(r.error || '取消失败')
    } catch { }
    setBackupPending(null)
    toast.success('已取消待恢复状态')
  }

  const createBackup = async () => {
    setBackupBusy(true)
    try {
      const r = await post<{ ok: boolean; items?: typeof backups; error?: string }>('/api/backup', {})
      if (!r.ok) throw new Error(r.error || '备份失败')
      setBackups(r.items || [])
      toast.success('数据库备份已创建')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBackupBusy(false)
    }
  }

  const checkUpdate = async () => {
    setChecking(true)
    setUpdateErr('')
    try {
      const res = await fetch('/api/update', { cache: 'no-store' })
      const data = await res.json()
      if (!data.ok) throw new Error(data.error || '检查更新失败')
      setUpdateInfo(data.update)
    } catch (err) {
      setUpdateInfo(null)
      setUpdateErr((err as Error).message)
    } finally {
      setChecking(false)
    }
  }

  const applyUpdate = async () => {
    setApplying(true)
    try {
      const r = await post<{ ok: boolean; error?: string; version?: string }>('/api/update/apply', {})
      if (!r.ok) throw new Error(r.error || '自动安装失败')
      toast.success(`正在安装 v${r.version}，应用即将退出…`, { duration: 10_000 })
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      setApplying(false)
    }
  }

  const rollbackUpdate = async () => {
    const ok = await confirmAction({
      title: '回滚到上一版本？',
      description: '会恢复更新前的数据库备份，然后启动上一版安装程序；应用将退出。',
      confirmText: '回滚',
      danger: true,
    })
    if (!ok) return
    try {
      const r = await post<{ ok: boolean; error?: string; version?: string }>('/api/update/rollback', {})
      if (!r.ok) throw new Error(r.error || '回滚失败')
      toast.success(`正在回滚到 v${r.version}…`, { duration: 10_000 })
    } catch (err) {
      toast.error((err as Error).message)
    }
  }

  const save = async () => {    setBusy('save')
    try {
      const payload: Record<string, unknown> = {
        proxy: proxy.trim(),
        ytDlpCookies: ytCookies.trim(),
        ytDlpJsRuntime: ytJsRuntime.trim(),
        ytDlpHandoff: ytHandoff,
        concurrent: Number(concurrent) || 3,
        httpConnections: Number(httpConnections) || 8,
        perSourceConcurrent: Number(perSource) || 4,
        retryCount: Number(retryCount) || 4,
        retryDelay: Number(retryDelay) || 1,
        httpLimitKB: Number(httpLimit) || 0,
        czkawkaPath: czkawka.trim(),
        sourceIndexUrl: sourceIndex.trim(),
      }
      const r = await post<{ ok: boolean; error?: string }>('/api/config', payload)
      if (!r.ok) throw new Error(r.error || '保存失败')
      toast.success('下载设置已保存')
      after()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const action = async (key: string, fn: () => Promise<{ ok?: boolean; error?: string } | unknown>, message: string) => {
    setBusy(key)
    try {
      const r = await fn()
      if (r && typeof r === 'object' && 'ok' in r && !(r as { ok?: boolean }).ok) {
        throw new Error((r as { error?: string }).error || '操作失败')
      }
      toast.success(message)
      after()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const openProject = () => action('open', () => post('/api/project/open', {}), '已打开项目文件夹')
  const importFiles = async () => {
    setBusy('import')
    try {
      const r = await post<{ ok: boolean; error?: string; added?: number; changed?: number }>('/api/project/import', {})
      if (!r.ok) throw new Error(r.error || '识别失败')
      toast.success(`识别完成：新增 ${r.added || 0}，绑定 ${r.changed || 0}`)
      after()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }
  const scan = () => action('scan', () => post('/api/scan', {}), '扫描完成')
  const repairCovers = async () => {
    if (!(await confirmAction({ title: '修复缺失封面', description: '会分批抓取详情页并补封面（每次最多 100 条，直到没有进展）；需要联网，可能耗时几分钟。', confirmText: '开始修复' }))) return
    action('covers', async () => {
      let fixed = 0
      // 单次后端最多 100 条，循环分批直到补完或没有进展。
      for (let i = 0; i < 50; i++) {
        const r = await post<{ ok: boolean; error?: string; fixed?: number; scanned?: number }>('/api/covers/repair', { limit: 100 })
        if (!r.ok) throw new Error(r.error || '封面修复失败')
        fixed += r.fixed || 0
        if ((r.fixed || 0) === 0 || (r.scanned || 0) < 100) break
      }
      return { ok: true, fixed }
    }, '封面修复完成')
  }
  const repairParts = async () => {
    if (!(await confirmAction({ title: '整理 .part', description: '把已完成但仍残留 .part 后缀的文件改名。', confirmText: '整理' }))) return
    action('parts', () => post('/api/download/repair', {}), '已整理 .part')
  }
  const resetDownload = async () => {
    if (!(await confirmAction({ title: '解除下载占用', description: '会结束残留的下载进程并解除「已有任务在跑」状态。', confirmText: '解除', danger: true }))) return
    action('reset', () => post('/api/download/reset', {}), '已解除下载占用')
  }
  const clearCache = async () => {
    if (!(await confirmAction({ title: '清理封面缓存', description: '只删除本地封面/缩略图缓存，不删除视频；下次打开会重新生成或回源。', confirmText: '清理', danger: true }))) return
    action('cache', () => post('/api/cache/clear', {}), '封面缓存已清理')
  }

  if (isLoading) return <SettingsSkeleton />
  if (error) {
    return (
      <div className="p-4">
        <ApiError title="设置加载失败" error={error} onRetry={() => void refetch()} busy={isFetching} />
      </div>
    )
  }

  const project = data?.project as { root?: string; data?: string; media?: string; cache?: string; database?: string; dbMB?: number; videoCount?: number; videoGB?: number; coverCount?: number } | undefined
  const videoGB = Number(project?.videoGB || data?.stats?.diskGB || 0)
  const coverCount = project?.coverCount || Math.max(0, Number(data?.stats?.total || 0) - Number(data?.stats?.coverMissing || 0))
  const metrics = data?.metrics as { total?: number; avgMs?: number; maxMs?: number; maxPath?: string; uptime?: number; slow?: Array<{ path?: string; ms?: number }>; clientErrors?: Array<{ t?: string; msg?: string }> } | undefined
  const logs = (data?.log as Array<{ time?: string; kind?: string; message?: string }> | undefined) || []

  if (searchParams.get('tab') === 'sources') {
    return <ContentSourcesPage />
  }

  return (
    <div className="grid gap-3 p-4 min-[1100px]:grid-cols-2">
      <div className="flex min-[1100px]:col-span-2 items-center justify-between rounded-[10px] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2">
        <div className="text-[10px] text-[color:var(--muted)]">平台、源包和 Extractor 已移到「内容源」。</div>
        <Link to="/settings?tab=sources" className="text-[10px] font-medium text-[color:var(--primary-2)] hover:underline">
          打开内容源 →
        </Link>
      </div>
      <ToolSettingsCard />
      <Card className="p-4">
        <SectionTitle icon={FolderOpen} title="当前项目" sub="数据与媒体都在这个文件夹里" />
        <div className="mt-3 space-y-2">
          <PathRow label="项目根目录" value={project?.root || '—'} />
          <PathRow label="数据目录" value={project?.data || '—'} />
          <PathRow label="媒体目录" value={project?.media || '—'} />
          <PathRow label="数据库" value={project?.database || '—'} />
        </div>
        <div className="mt-3 grid grid-cols-3 gap-2">
          <MiniStat label="视频" value={formatCount(project?.videoCount || 0)} />
          <MiniStat label="占用" value={`${videoGB.toFixed(1)} GB`} />
          <MiniStat label="封面" value={formatCount(coverCount)} />
        </div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          <Button size="sm" variant="outline" onClick={openProject} disabled={busy === 'open'}><ExternalLink className="size-3.5" /> 打开项目文件夹</Button>
          <Button size="sm" variant="ghost" onClick={importFiles} disabled={busy === 'import'}><ScanLine className="size-3.5" /> 识别已有文件</Button>
          <Button size="sm" variant="ghost" onClick={scan} disabled={busy === 'scan'}><RefreshCw className={cn('size-3.5', busy === 'scan' && 'animate-spin')} /> 重新扫描</Button>
        </div>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={Database} title="数据备份" sub="启动时每天自动备份，最多保留 10 份" />
        <div className="mt-3 flex items-center justify-between gap-2">
          <div className="text-[9.5px] leading-5 text-[color:var(--subtle)]">
            SQLite 一致性快照，包含台账、合集、标签、忽略记录；不含媒体文件。
          </div>
          <Button size="sm" variant="outline" onClick={() => void createBackup()} disabled={backupBusy}>
            {backupBusy ? <RefreshCw className="size-3.5 animate-spin" /> : <Database className="size-3.5" />}
            {backupBusy ? '备份中…' : '立即备份'}
          </Button>
        </div>
        {backupPending ? (
          <div className="mt-2 flex items-center justify-between gap-2 rounded-lg border border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] px-2.5 py-2 text-[9px] text-[color:var(--muted)]">
            <span>已准备恢复 <b className="text-[color:var(--warning)]">{backupPending.name}</b>；关闭并重新打开应用后生效。</span>
            <button type="button" className="shrink-0 text-[color:var(--subtle)] hover:underline" onClick={() => void cancelRestore()}>取消恢复</button>
          </div>
        ) : null}
        <div className="mt-2 max-h-[168px] overflow-auto rounded-lg border border-[color:var(--border)]">
          {backups.length === 0 ? (
            <div className="px-2.5 py-4 text-center text-[9px] text-[color:var(--subtle)]">还没有备份</div>
          ) : backups.map(item => (
            <div key={item.name} className="flex items-center gap-2 border-b border-[color:var(--border)] px-2.5 py-2 last:border-0">
              <Database className="size-3.5 shrink-0 text-[color:var(--subtle)]" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[10px] text-[color:var(--foreground)]" title={item.name}>{item.name}</div>
                <div className="mt-0.5 text-[8.5px] text-[color:var(--subtle)]">{item.modifiedAt}</div>
              </div>
              <span className="shrink-0 text-[9px] text-[color:var(--muted)]">{formatBytes(item.size)}</span>
              <Button size="sm" variant="ghost" className="h-6 shrink-0 px-1.5 text-[8.5px]" onClick={() => void restoreBackup(item.name)} disabled={restoreBusy === item.name}>
                <RotateCcw className={cn('size-3', restoreBusy === item.name && 'animate-spin')} /> 恢复
              </Button>
            </div>
          ))}
        </div>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={Gauge} title="下载设置" sub="保存后立即写入项目配置" />
        <div className="mt-3 space-y-2.5">
          <Field label="代理">
            <Input value={proxy} onChange={e => setProxy(e.target.value)} placeholder="http://127.0.0.1:7890（留空 = 系统代理）" />
          </Field>
          <Field label="源索引地址">
            <Input value={sourceIndex} onChange={e => setSourceIndex(e.target.value)} placeholder="https://…/sources/index.json（留空 = 内置默认）" />
            <div className="mt-1 text-[9px] text-[color:var(--subtle)]">「源管理 → 可用源」从这个 JSON 读取可安装/可更新的源包。</div>
          </Field>
          <Field label="热门站解析">
            <label className="flex cursor-pointer items-start gap-2 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-2">
              <Switch checked={ytHandoff} onCheckedChange={v => setYtHandoff(v)} className="mt-0.5" aria-label="热门站交给 yt-dlp" />
              <span className="min-w-0 text-[9.5px] leading-4 text-[color:var(--muted)]">
                热门站交给 yt-dlp 解析并下载（推荐）
                <span className="mt-0.5 block text-[9px] leading-4 text-[color:var(--subtle)]">
                  YouTube / Vimeo / X / Twitch / Bilibili 等整条交给 yt-dlp，失败也不再回退网页解析。工具路径与安装见「外部工具」。
                </span>
              </span>
            </label>
          </Field>
          <Field label="yt-dlp Cookie 文件（cookies.txt）">
            <Input value={ytCookies} onChange={e => setYtCookies(e.target.value)} placeholder="D:\cookies\youtube.txt（可选；留空 = 不使用 Cookie）" />
            <div className="mt-1 text-[9px] text-[color:var(--subtle)]">
              只把路径交给 yt-dlp，Reelkeep 不读取文件内容。YouTube 年龄限制、Bilibili 高清等登录内容需要它；请用浏览器扩展导出 Netscape 格式 cookies.txt。
            </div>
          </Field>
          <Field label="yt-dlp JS runtime（可选）">
            <Input value={ytJsRuntime} onChange={e => setYtJsRuntime(e.target.value)} placeholder="留空 = 自动查找 Deno/Bun/Node；也可以填 D:\deno\deno.exe" />
            <div className="mt-1 text-[9px] text-[color:var(--subtle)]">
              YouTube 现在需要 JS runtime。安装 Deno 或 Bun 后留空即可自动检测；填 off 可关闭，填 deno/bun/node 可强制指定。
            </div>
          </Field>
          <Field label="Czkawka CLI 路径">
            <Input value={czkawka} onChange={e => setCzkawka(e.target.value)} placeholder="D:\tools\czkawka_cli.exe（留空 = 自动查找 PATH）" />
            <div className="mt-1 text-[9px] text-[color:var(--subtle)]">
              查重功能使用 Czkawka CLI。可从 <a className="text-[color:var(--primary-2)] underline" href="https://github.com/qarmin/czkawka/releases" target="_blank" rel="noreferrer">GitHub Releases</a> 下载，放到 PATH 或填写完整路径。
            </div>
          </Field>
          <Field label="并发下载数">
            <Select value={concurrent} onValueChange={setConcurrent} options={Array.from({ length: 16 }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))} className="w-[100px]" aria-label="并发下载数" />
          </Field>
          <Field label="每来源并发">
            <div className="flex items-center gap-2">
              <Select value={perSource} onValueChange={setPerSource} options={Array.from({ length: 8 }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))} className="w-[100px]" aria-label="每来源并发" />
              <span className="text-[10px] text-[color:var(--subtle)]">同一来源同时下载的文件数；同一 CDN 的总连接数会自动限流</span>
            </div>
          </Field>
          <Field label="单文件连接数">
            <div className="flex items-center gap-2">
              <Select value={httpConnections} onValueChange={setHttpConnections} options={[1, 2, 4, 6, 8, 12, 16].map(n => ({ value: String(n), label: n === 1 ? '1（单连接）' : String(n) }))} className="w-[120px]" aria-label="单文件连接数" />
              <span className="text-[10px] text-[color:var(--subtle)]">最大连接数；按站点自动从 4 条开始试探，服务器不支持 Range 时自动回退单连接</span>
            </div>
          </Field>
          <Field label="HTTP 下载限速">
            <div className="flex items-center gap-2">
              <Input type="number" min={0} max={102400} value={httpLimit} onChange={e => setHttpLimit(e.target.value)} className="w-[96px]" aria-label="HTTP 限速 KB/s" />
              <span className="text-[10px] text-[color:var(--subtle)]">KB/s，0 表示不限速</span>
            </div>
          </Field>
          <Field label="最多尝试次数">
            <div className="flex items-center gap-2">
              <Input type="number" min={1} max={8} value={retryCount} onChange={e => setRetryCount(e.target.value)} className="w-[72px]" aria-label="最多尝试次数" />
              <span className="text-[10px] text-[color:var(--subtle)]">次，失败后间隔</span>
              <Input type="number" min={1} max={30} value={retryDelay} onChange={e => setRetryDelay(e.target.value)} className="w-[72px]" aria-label="重试间隔秒" />
              <span className="text-[10px] text-[color:var(--subtle)]">秒</span>
            </div>
          </Field>
        </div>
        <Button className="mt-3" size="sm" onClick={save} disabled={busy === 'save'}>
          <Save className="size-3.5" /> {busy === 'save' ? '保存中…' : '保存下载设置'}
        </Button>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={LayoutGrid} title="界面" sub="只影响本地显示偏好" />
        <div className="mt-3">
          <div className="ui-field-label mb-1.5">卡片密度</div>
          <div className="flex items-center gap-1 rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] p-0.5">
            {([
              ['compact', '紧凑'],
              ['cozy', '标准'],
              ['large', '宽松'],
            ] as const).map(([value, label]) => (
              <Button key={value} size="sm" variant={density === value ? 'outline' : 'ghost'} className="h-7 flex-1 px-2" onClick={() => setDensity(value)}>{label}</Button>
            ))}
          </div>
          <div className="mt-2 text-[9.5px] leading-5 text-[color:var(--subtle)]">宽松会放大画廊卡片和封面，适合大屏浏览；紧凑适合一次看更多。</div>
          <label className="mt-4 flex cursor-pointer items-start gap-2 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-2">
            <Switch
              checked={gifPreview}
              onCheckedChange={v => {
                setGifPreview(v)
                try { localStorage.setItem('pektino.preview.enabled', v ? '1' : '0') } catch { }
              }}
              className="mt-0.5"
              aria-label="视频动态预览"
            />
            <span className="min-w-0 text-[9.5px] leading-4 text-[color:var(--muted)]">
              视频动态预览（GIF）
              <span className="mt-0.5 block text-[9px] leading-4 text-[color:var(--subtle)]">
                悬停 3 秒生成并播放；触屏不自动播放。关闭后不会请求或生成 GIF。
              </span>
            </span>
          </label>
          <div className="mt-4">
            <div className="ui-field-label mb-1.5">长按空格倍速</div>
            <div className="flex items-center gap-1 rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] p-0.5">
              {[1.5, 2, 2.5, 3].map(rate => (
                <Button key={rate} size="sm" variant={longPressRate === rate ? 'outline' : 'ghost'} className="h-7 flex-1 px-2" onClick={() => setLongPressRate(rate)}>{rate}×</Button>
              ))}
            </div>
            <div className="mt-2 text-[9.5px] text-[color:var(--subtle)]">预览里长按空格按这个倍速播放，松开恢复 1×。</div>
          </div>
        </div>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={Wrench} title="维护" sub="扫描、封面与下载残留" />
        <div className="mt-3 divide-y divide-[color:var(--border)]">
          <ActionRow title="修复缺失封面" desc={`当前缺失 ${data?.stats?.coverMissing || 0} 条，将分批全部修复`} onClick={repairCovers} busy={busy === 'covers'} icon={Image} />
          <ActionRow title="整理 .part" desc="把已完成但仍残留 .part 后缀的文件改名" onClick={repairParts} busy={busy === 'parts'} icon={RotateCcw} />
          <ActionRow title="清理封面缓存" desc="删除本地封面/缩略图缓存，不删除视频" onClick={clearCache} busy={busy === 'cache'} icon={Trash2} />
          <ActionRow title="解除下载占用" desc="结束残留进程，解除「已有任务在跑」" onClick={resetDownload} busy={busy === 'reset'} icon={AlertTriangle} danger />
        </div>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={Database} title="数据体检" sub="找出数据库里指向丢失/空文件的条目" />
        <div className="mt-3 divide-y divide-[color:var(--border)]">
          <ActionRow
            title="无效视频文件"
            desc={invalidQuery.isLoading ? '正在统计…' : `共 ${invalidQuery.data?.count ?? 0} 个，点击查看列表`}
            onClick={() => setInvalidOpen(true)}
            icon={AlertTriangle}
            actionLabel="查看"
          />
        </div>
      </Card>

      <Card className="p-4">
        <SectionTitle icon={Database} title="运行指标" sub="后端单线程，慢请求会影响所有页面" />
        <div className="mt-3 grid grid-cols-2 gap-2">
          <MiniStat label="请求总数" value={formatCount(metrics?.total || 0)} />
          <MiniStat label="平均耗时" value={`${metrics?.avgMs ?? 0} ms`} />
          <MiniStat label="最慢请求" value={`${metrics?.maxMs ?? 0} ms`} />
          <MiniStat label="运行时长" value={`${Math.round((metrics?.uptime || 0) / 60)} 分钟`} />
        </div>
        <div className="mt-3 text-[9.5px] text-[color:var(--subtle)]">
          最慢：{metrics?.maxPath || '—'}
        </div>
        {metrics?.slow?.length ? (
          <div className="mt-2 max-h-[90px] space-y-1 overflow-auto">
            {metrics.slow.slice(0, 8).map((s, i) => (
              <div key={i} className="flex justify-between gap-2 text-[9.5px] text-[color:var(--warning)]">
                <span className="truncate">{s.path || '—'}</span><span>{s.ms || 0} ms</span>
              </div>
            ))}
          </div>
        ) : null}
      </Card>

      <Card className="p-4">
        <SectionTitle icon={RefreshCw} title="版本与更新" sub="检查 GitHub Releases；Windows 桌面版可下载并安装" />
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" onClick={() => void checkUpdate()} disabled={checking}>
            <RefreshCw className={cn('size-3.5', checking && 'animate-spin')} />
            {checking ? '检查中…' : '检查更新'}
          </Button>
          {updateInfo?.hasUpdate && desktop && platform === 'windows' ? (
            <Button size="sm" onClick={() => void applyUpdate()} disabled={applying}>
              <Download className="size-3.5" />
              {applying ? '下载中…' : '下载并安装'}
            </Button>
          ) : null}
          {updateErr ? <span className="text-[10px] text-[color:var(--danger)]">{updateErr}</span> : null}
          {updateInfo ? (
            updateInfo.hasUpdate ? (
              <span className="text-[10px] text-[color:var(--muted)]">
                发现 v{updateInfo.latest}，
                <a
                  href={updateInfo.url}
                  target="_blank"
                  rel="noreferrer"
                  className="text-[color:var(--primary-2)] underline underline-offset-2"
                >
                  前往下载
                </a>
              </span>
            ) : (
              <span className="text-[10px] text-[color:var(--success)]">已是最新（v{updateInfo.current}）</span>
            )
          ) : null}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-2 text-[9px] text-[color:var(--muted)]">
          <ShieldCheck className={cn('size-3.5', updateStatus?.lastUpdate?.signed ? 'text-[color:var(--success)]' : 'text-[color:var(--warning)]')} />
          <span>
            {updateStatus?.lastUpdate?.signed ? '上次更新清单签名已校验' : updateStatus?.lastUpdate?.signatureError ? `上次更新签名失败：${updateStatus.lastUpdate.signatureError}` : '更新清单未签名（SHA256 校验）'}
          </span>
          {updateStatus?.canRollback && updateStatus.previous?.version ? (
            <Button size="sm" variant="outline" className="ml-auto h-6 px-2 text-[8.5px]" onClick={() => void rollbackUpdate()}>
              <RotateCcw className="size-3" /> 回滚到 v{updateStatus.previous.version}
            </Button>
          ) : updateStatus?.reason ? (
            <span className="ml-auto text-[color:var(--subtle)]">{updateStatus.reason}</span>
          ) : null}
        </div>
        <p className="mt-2 text-[9px] leading-relaxed text-[color:var(--subtle)]">
          自动安装会从 GitHub 下载安装包并校验 SHA256；清单签名存在时还会校验 Ed25519。代码签名仍未配置，Windows 可能提示「未知发布者」。
        </p>
      </Card>

      <Card className="p-4 min-[1100px]:col-span-2">
        <div className="flex items-center justify-between gap-2">
          <SectionTitle icon={RefreshCw} title="日志" sub="最近 100 条；错误和慢请求会标记颜色" />
          <div className="flex items-center gap-1">
            <Link to="/diagnostics" className="text-[9px] text-[color:var(--primary-2)] hover:underline">打开诊断页 →</Link>
            <Button size="sm" variant="ghost" onClick={() => refetch()} disabled={isFetching}><RefreshCw className={cn('size-3.5', isFetching && 'animate-spin')} /> 刷新</Button>
          </div>
        </div>
        <div className="mt-2 max-h-[280px] overflow-auto rounded-lg border border-[color:var(--border)] bg-[color:var(--background-2)] p-2">
          {logs.length ? logs.slice(0, 100).map((l, i) => (
            <div key={i} className="flex gap-2 border-b border-[color:var(--border)] py-1 text-[9.5px] last:border-0">
              <span className="w-14 shrink-0 text-[color:var(--subtle)]">{l.time || '—'}</span>
              <span className={cn('w-16 shrink-0 truncate', (l.kind || '').includes('err') ? 'text-[color:var(--danger)]' : (l.kind || '').includes('warn') ? 'text-[color:var(--warning)]' : 'text-[color:var(--primary-2)]')}>{l.kind || 'log'}</span>
              <span className="min-w-0 flex-1 whitespace-pre-wrap break-all text-[color:var(--muted)]">
                {String(l.message || '').split(/(\/api\/diagnostics\/scrape\/file\?[^\s]+)/g).map((part, idx) =>
                  part.startsWith('/api/diagnostics/scrape/file?')
                    ? <a key={idx} href={part} className="text-[color:var(--primary-2)] underline underline-offset-2" download>{part}</a>
                    : <span key={idx}>{part}</span>,
                )}
              </span>
            </div>
          )) : <div className="p-4 text-center text-[10px] text-[color:var(--subtle)]">暂无日志</div>}
        </div>
        {metrics?.clientErrors?.length ? (
          <div className="mt-2">
            <div className="mb-1 text-[9.5px] text-[color:var(--danger)]">前端错误（最近 {metrics.clientErrors.length} 条）</div>
            <div className="max-h-[90px] overflow-auto rounded-lg border border-[color:color-mix(in_srgb,var(--danger)_25%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_4%,transparent)] p-2 text-[9.5px] text-[color:var(--muted)]">
              {metrics.clientErrors.slice(0, 10).map((e, i) => <div key={i} className="flex gap-2 py-0.5"><span className="w-14 shrink-0 text-[color:var(--subtle)]">{e.t}</span><span className="truncate">{e.msg}</span></div>)}
            </div>
          </div>
        ) : null}
      </Card>

      <Dialog open={invalidOpen} onOpenChange={setInvalidOpen}>
        <DialogContent
          title="无效视频文件"
          description="这些条目的本地文件已丢失、为空或路径异常；可打开所在位置排查。"
          className="w-[min(780px,calc(100vw-40px))]"
        >
          <div className="max-h-[60vh] overflow-auto p-3">
            {invalidItems.length ? invalidItems.map(it => (
              <div key={it.token} className="flex items-center gap-3 border-b border-[color:var(--border)] py-2 text-[10px] last:border-b-0">
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{it.title || it.token}</div>
                  <div className="truncate text-[9px] text-[color:var(--subtle)]" title={it.path}>{it.path}</div>
                </div>
                <Badge tone="bad">{it.reason}</Badge>
                <Button size="sm" variant="outline" onClick={() => void revealInvalid(it.token)}>打开位置</Button>
              </div>
            )) : (
              <div className="p-6 text-center text-[10px] text-[color:var(--subtle)]">没有无效文件</div>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function SectionTitle({ icon: Icon, title, sub }: { icon: React.ComponentType<{ className?: string }>; title: string; sub: string }) {
  return (
    <div className="flex items-start gap-2">
      <span className="grid size-7 shrink-0 place-items-center rounded-lg border border-[color:var(--border)] text-[color:var(--primary-2)]"><Icon className="size-3.5" /></span>
      <div>
        <div className="text-[11.5px] font-semibold">{title}</div>
        <div className="text-[9.5px] text-[color:var(--subtle)]">{sub}</div>
      </div>
    </div>
  )
}

function PathRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center gap-3 rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-1.5">
      <span className="w-16 shrink-0 text-[9px] text-[color:var(--subtle)]">{label}</span>
      <span className="min-w-0 flex-1 truncate font-mono text-[9.5px] text-[color:var(--muted)]" title={value}>{value}</span>
    </div>
  )
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[9px] border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2.5 py-1.5">
      <div className="text-[9px] text-[color:var(--subtle)]">{label}</div>
      <div className="truncate text-[11px] font-medium">{value}</div>
    </div>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="ui-field-label mb-1.5">{label}</div>
      {children}
    </div>
  )
}

function ActionRow({ title, desc, onClick, busy, icon: Icon, danger, actionLabel = '执行' }: { title: string; desc: string; onClick: () => void; busy?: boolean; icon: React.ComponentType<{ className?: string }>; danger?: boolean; actionLabel?: string }) {
  return (
    <div className="flex items-center gap-3 py-2.5">
      <Icon className={cn('size-3.5 shrink-0', danger ? 'text-[color:var(--danger)]' : 'text-[color:var(--subtle)]')} />
      <div className="min-w-0 flex-1">
        <div className="text-[11px] font-medium">{title}</div>
        <div className="text-[9.5px] text-[color:var(--subtle)]">{desc}</div>
      </div>
      <Button size="sm" variant={danger ? 'danger' : 'outline'} onClick={onClick} disabled={busy}>{busy ? '处理中…' : actionLabel}</Button>
    </div>
  )
}

function SettingsSkeleton() {
  return (
    <div className="grid gap-3 p-4 min-[1100px]:grid-cols-2">
      {Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-[220px] rounded-[14px]" />)}
    </div>
  )
}
