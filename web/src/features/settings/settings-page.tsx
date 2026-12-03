import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import {
  Database,
  Download,
  ExternalLink,
  LayoutGrid,
  RefreshCw,
  RotateCcw,
  Save,
  ScanLine,
  ShieldCheck,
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
import { Switch } from '@/components/ui/switch'
import { ApiError } from '@/components/api-error'
import { Page, PageHeader } from '@/components/layout/page'
import { SettingsLayout, SettingsNav, SettingsSection, AdvancedDisclosure } from '@/components/layout/settings'
import { BuiltinParsersCard } from './builtin-parsers-card'

const SETTINGS_NAV = [
  { id: 'appearance', label: '外观与交互', icon: LayoutGrid },
  { id: 'download', label: '下载与解析', icon: Download },
  { id: 'parsers', label: '解析器', icon: Wrench },
  { id: 'data', label: '数据与备份', icon: Database },
  { id: 'about', label: '关于与更新', icon: RefreshCw },
] as const

function sectionFromHash(): string {
  const value = typeof window === 'undefined' ? '' : window.location.hash.replace(/^#/, '')
  const normalized = value === 'tools' ? 'parsers' : value
  return SETTINGS_NAV.some(item => item.id === normalized) ? normalized : 'appearance'
}

export function SettingsPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { data, isLoading, refetch, isFetching, error } = useAppState(5_000)
  const [section, setSection] = React.useState(sectionFromHash)
  const density = useUiStore(s => s.density)
  const setDensity = useUiStore(s => s.setDensity)
  const galleryLayout = useUiStore(s => s.galleryLayout)
  const setGalleryLayout = useUiStore(s => s.setGalleryLayout)
  const longPressRate = useUiStore(s => s.longPressRate)
  const setLongPressRate = useUiStore(s => s.setLongPressRate)
  const [proxy, setProxy] = React.useState('')
  const [proxyMode, setProxyMode] = React.useState<'system' | 'none' | 'manual'>('system')
  const [ytCookies, setYtCookies] = React.useState('')
  const [ytJsRuntime, setYtJsRuntime] = React.useState('')
  const [ytImpersonate, setYtImpersonate] = React.useState('')
  const [ytCookiesBrowser, setYtCookiesBrowser] = React.useState('')
  const [ytQuality, setYtQuality] = React.useState('best')
  const [ytSubtitles, setYtSubtitles] = React.useState(false)
  const [ytSubtitleLangs, setYtSubtitleLangs] = React.useState('zh,en')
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
    const mode = data.settings.proxyMode
    setProxyMode(mode === 'none' || mode === 'manual' ? mode : mode === 'system' ? 'system' : data.settings.proxy ? 'manual' : 'system')
    setYtCookies(data.settings.ytDlpCookies || '')
    setYtJsRuntime(data.settings.ytDlpJsRuntime || '')
    setYtImpersonate(data.settings.ytDlpImpersonate || '')
    setYtCookiesBrowser(data.settings.ytDlpCookiesFromBrowser || '')
    setYtQuality(data.settings.ytDlpQuality || 'best')
    setYtSubtitles(Boolean(data.settings.ytDlpSubtitles))
    setYtSubtitleLangs(data.settings.ytDlpSubtitleLangs || 'zh,en')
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
        proxyMode,
        ytDlpCookies: ytCookies.trim(),
        ytDlpJsRuntime: ytJsRuntime.trim(),
        ytDlpImpersonate: ytImpersonate.trim(),
        ytDlpCookiesFromBrowser: ytCookiesBrowser.trim(),
        ytDlpQuality: ytQuality,
        ytDlpSubtitles: ytSubtitles,
        ytDlpSubtitleLangs: ytSubtitleLangs.trim(),
        ytDlpHandoff: ytHandoff,
        concurrent: Number(concurrent) || 3,
        httpConnections: Number(httpConnections) || 8,
        perSourceConcurrent: Number(perSource) || 4,
        retryCount: Number(retryCount) || 4,
        retryDelay: Number(retryDelay) || 1,
        httpLimitKB: Number(httpLimit) || 0,
        czkawkaPath: czkawka.trim(),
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

  const selectSection = (id: string) => {
    setSection(id)
    try {
      window.history.replaceState(null, '', `#${id}`)
    } catch {}
  }

  React.useEffect(() => {
    const onHashChange = () => setSection(sectionFromHash())
    window.addEventListener('hashchange', onHashChange)
    return () => window.removeEventListener('hashchange', onHashChange)
  }, [])

  React.useEffect(() => {
    // 旧版本把外部工具放在设置页；保留书签兼容，转到维护页。
    if (window.location.hash === '#tools') {
      navigate('/maintenance?tab=tools', { replace: true })
    }
  }, [navigate])

  return (
    <Page width="narrow">
      <PageHeader
        title="设置"
        meta={<span>偏好保存在本机；下载设置保存后立即写入项目配置</span>}
      />
      <SettingsLayout
        nav={<SettingsNav items={SETTINGS_NAV.map(item => ({ ...item }))} active={section} onChange={selectSection} />}
      >
        {section === 'parsers' ? (
          <SettingsSection title="解析器" description="内置解析器、登录凭据与运行状态">
            <BuiltinParsersCard />
          </SettingsSection>
        ) : null}

        {section === 'data' ? (
          <div className="space-y-3">
            <SettingsSection title="当前项目" description="数据与媒体都在这个文件夹里">
              <Card className="p-4">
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
            </SettingsSection>

            <SettingsSection title="数据备份" description="启动时每天自动备份，最多保留 10 份">
              <Card className="p-4">
                <div className="flex items-center justify-between gap-2">
                  <div className="text-meta leading-5 text-subtle">
                    SQLite 一致性快照，包含台账、合集、标签、忽略记录；不含媒体文件。
                  </div>
                  <Button size="sm" variant="outline" onClick={() => void createBackup()} disabled={backupBusy}>
                    {backupBusy ? <RefreshCw className="size-3.5 animate-spin" /> : <Database className="size-3.5" />}
                    {backupBusy ? '备份中…' : '立即备份'}
                  </Button>
                </div>
                {backupPending ? (
                  <div className="mt-2 flex items-center justify-between gap-2 rounded-lg border border-warning-soft-border bg-warning-soft px-2.5 py-2 text-meta text-muted">
                    <span>已准备恢复 <b className="text-warning">{backupPending.name}</b>；关闭并重新打开应用后生效。</span>
                    <button type="button" className="shrink-0 text-subtle hover:underline" onClick={() => void cancelRestore()}>取消恢复</button>
                  </div>
                ) : null}
                <div className="mt-2 max-h-[168px] overflow-auto rounded-lg border border-border">
                  {backups.length === 0 ? (
                    <div className="px-2.5 py-4 text-center text-meta text-subtle">还没有备份</div>
                  ) : backups.map(item => (
                    <div key={item.name} className="flex items-center gap-2 border-b border-border px-2.5 py-2 last:border-0">
                      <Database className="size-3.5 shrink-0 text-subtle" />
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-caption text-foreground" title={item.name}>{item.name}</div>
                        <div className="mt-0.5 text-meta text-subtle">{item.modifiedAt}</div>
                      </div>
                      <span className="shrink-0 text-meta text-muted">{formatBytes(item.size)}</span>
                      <Button size="sm" variant="ghost" onClick={() => void restoreBackup(item.name)} disabled={restoreBusy === item.name}>
                        <RotateCcw className={cn('size-3', restoreBusy === item.name && 'animate-spin')} /> 恢复
                      </Button>
                    </div>
                  ))}
                </div>
              </Card>
            </SettingsSection>
          </div>
        ) : null}

        {section === 'download' ? (
          <SettingsSection title="下载与解析" description="保存后立即写入项目配置">
            <Card className="p-4">
        <div className="mt-3 space-y-2.5">
          <Field label="代理">
            <div className="space-y-1.5">
              <Select
                value={proxyMode}
                onValueChange={value => setProxyMode(value as 'system' | 'none' | 'manual')}
                options={[
                  { value: 'system', label: '跟随系统' },
                  { value: 'none', label: '不用代理' },
                  { value: 'manual', label: '手动填写' },
                ]}
                className="w-full"
                aria-label="代理模式"
              />
              <Input
                value={proxy}
                onChange={e => setProxy(e.target.value)}
                disabled={proxyMode !== 'manual'}
                placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:7891"
              />
              <div className="text-meta leading-4 text-subtle">
                {proxyMode === 'system'
                  ? '读取系统代理，并遵循 Windows 的代理绕过列表（ProxyOverride / NO_PROXY）。'
                  : proxyMode === 'none'
                    ? '所有解析、抓取和下载都直连，不读取系统代理。'
                    : '只使用上面填写的代理；不会读取系统代理绕过列表。'}
              </div>
            </div>
          </Field>
          <Field label="热门站解析">
            <label className="flex cursor-pointer items-start gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2">
              <Switch checked={ytHandoff} onCheckedChange={v => setYtHandoff(v)} className="mt-0.5" aria-label="热门站交给 yt-dlp" />
              <span className="min-w-0 text-meta leading-4 text-muted">
                热门站交给 yt-dlp 解析并下载（推荐）
                <span className="mt-0.5 block text-meta leading-4 text-subtle">
                  YouTube / Vimeo / X / Twitch / Bilibili 等整条交给 yt-dlp，失败也不再回退网页解析。工具路径与安装见「外部工具」。
                </span>
              </span>
            </label>
          </Field>
          <AdvancedDisclosure title="yt-dlp 与查重高级选项" description="Cookie、runtime、画质、字幕、Czkawka">
          <Field label="yt-dlp Cookie 文件（cookies.txt）">
            <Input value={ytCookies} onChange={e => setYtCookies(e.target.value)} placeholder="D:\cookies\youtube.txt（可选；留空 = 不使用 Cookie）" />
            <div className="mt-1 text-meta text-subtle">
              只把路径交给 yt-dlp，Reelkeep 不读取文件内容。YouTube 年龄限制、Bilibili 高清等登录内容需要它；请用浏览器扩展导出 Netscape 格式 cookies.txt。
            </div>
          </Field>
          <Field label="yt-dlp JS runtime（可选）">
            <Input value={ytJsRuntime} onChange={e => setYtJsRuntime(e.target.value)} placeholder="留空 = 自动查找 Deno/Bun/Node；也可以填 D:\deno\deno.exe" />
            <div className="mt-1 text-meta text-subtle">
              YouTube 现在需要 JS runtime。安装 Deno 或 Bun 后留空即可自动检测；填 off 可关闭，填 deno/bun/node 可强制指定。
            </div>
          </Field>
          <Field label="yt-dlp 浏览器伪装（可选）">
            <Input value={ytImpersonate} onChange={e => setYtImpersonate(e.target.value)} placeholder="chrome / chrome-110；留空 = 不启用" />
            <div className="mt-1 text-meta text-subtle">
              对应 yt-dlp 的 --impersonate。站点风控或格式提取失败时可尝试 chrome；不会修改系统浏览器。
            </div>
          </Field>
          <Field label="yt-dlp 浏览器 Cookie（可选）">
            <Input value={ytCookiesBrowser} onChange={e => setYtCookiesBrowser(e.target.value)} placeholder="chrome / firefox / edge；留空 = 不使用" />
            <div className="mt-1 text-meta text-subtle">
              对应 --cookies-from-browser。Reelkeep 不读取 Cookie 内容，由 yt-dlp 直接读取本机浏览器配置；需要浏览器已登录且关闭占用。
            </div>
          </Field>
          <Field label="yt-dlp 画质上限">
            <div className="flex items-center gap-2">
              <Select value={ytQuality} onValueChange={setYtQuality} options={[
                { value: 'best', label: '最佳可用' },
                { value: '2160', label: '2160p' },
                { value: '1440', label: '1440p' },
                { value: '1080', label: '1080p' },
                { value: '720', label: '720p' },
                { value: '480', label: '480p' },
              ]} className="w-[130px]" aria-label="yt-dlp 画质上限" />
              <span className="text-meta text-subtle">只约束 yt-dlp 下载；单条任务可覆盖</span>
            </div>
          </Field>
          <Field label="yt-dlp 字幕">
            <label className="flex cursor-pointer items-start gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2">
              <Switch checked={ytSubtitles} onCheckedChange={setYtSubtitles} className="mt-0.5" aria-label="下载 yt-dlp 字幕" />
              <span className="min-w-0 text-meta leading-4 text-muted">
                下载字幕后转成 srt，放在视频旁边（需要 ffmpeg）
                <span className="mt-0.5 block text-meta leading-4 text-subtle">
                  只对 yt-dlp 下载生效；播放器字幕渲染不在本期。
                </span>
              </span>
            </label>
            <Input
              value={ytSubtitleLangs}
              onChange={e => setYtSubtitleLangs(e.target.value)}
              disabled={!ytSubtitles}
              className="mt-1.5"
              placeholder="zh,en"
              aria-label="字幕语言"
            />
          </Field>
          <Field label="Czkawka CLI 路径">
            <Input value={czkawka} onChange={e => setCzkawka(e.target.value)} placeholder="D:\tools\czkawka_cli.exe（留空 = 自动查找 PATH）" />
            <div className="mt-1 text-meta text-subtle">
              查重功能使用 Czkawka CLI。可从 <a className="text-primary underline" href="https://github.com/qarmin/czkawka/releases" target="_blank" rel="noreferrer">GitHub Releases</a> 下载，放到 PATH 或填写完整路径。
            </div>
          </Field>
          </AdvancedDisclosure>
          <AdvancedDisclosure title="下载性能与重试（高级）" description="并发、连接数、限速和重试策略">
          <Field label="并发下载数">
            <Select value={concurrent} onValueChange={setConcurrent} options={Array.from({ length: 16 }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))} className="w-[100px]" aria-label="并发下载数" />
          </Field>
          <Field label="每来源并发">
            <div className="flex items-center gap-2">
              <Select value={perSource} onValueChange={setPerSource} options={Array.from({ length: 8 }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))} className="w-[100px]" aria-label="每来源并发" />
              <span className="text-meta text-subtle">同一来源同时下载的文件数；同一 CDN 的总连接数会自动限流</span>
            </div>
          </Field>
          <Field label="单文件连接数">
            <div className="flex items-center gap-2">
              <Select value={httpConnections} onValueChange={setHttpConnections} options={[1, 2, 4, 6, 8, 12, 16].map(n => ({ value: String(n), label: n === 1 ? '1（单连接）' : String(n) }))} className="w-[120px]" aria-label="单文件连接数" />
              <span className="text-meta text-subtle">最大连接数；按站点自动从 4 条开始试探，服务器不支持 Range 时自动回退单连接</span>
            </div>
          </Field>
          <Field label="HTTP 下载限速">
            <div className="flex items-center gap-2">
              <Input type="number" min={0} max={102400} value={httpLimit} onChange={e => setHttpLimit(e.target.value)} className="w-[96px]" aria-label="HTTP 限速 KB/s" />
              <span className="text-meta text-subtle">KB/s，0 表示不限速</span>
            </div>
          </Field>
          <Field label="最多尝试次数">
            <div className="flex items-center gap-2">
              <Input type="number" min={1} max={8} value={retryCount} onChange={e => setRetryCount(e.target.value)} className="w-[72px]" aria-label="最多尝试次数" />
              <span className="text-meta text-subtle">次，失败后间隔</span>
              <Input type="number" min={1} max={30} value={retryDelay} onChange={e => setRetryDelay(e.target.value)} className="w-[72px]" aria-label="重试间隔秒" />
              <span className="text-meta text-subtle">秒</span>
            </div>
          </Field>
          </AdvancedDisclosure>
        </div>
        <Button className="mt-3" size="sm" onClick={save} disabled={busy === 'save'}>
          <Save className="size-3.5" /> {busy === 'save' ? '保存中…' : '保存下载设置'}
        </Button>
            </Card>
          </SettingsSection>
        ) : null}

        {section === 'appearance' ? (
          <SettingsSection title="外观与交互" description="只影响本地显示偏好">
            <Card className="p-4">
        <div className="mt-3">
          <div className="ui-field-label mb-1.5">画廊布局</div>
          <div className="flex max-w-[420px] items-center gap-1 rounded-control border border-border bg-surface-2 p-0.5">
            {([
              ['grid', '默认'],
              ['justified', '等高行'],
              ['masonry', '瀑布流'],
            ] as const).map(([value, label]) => (
              <Button key={value} size="sm" variant={galleryLayout === value ? 'outline' : 'ghost'} className="h-7 flex-1 px-2" onClick={() => setGalleryLayout(value)}>{label}</Button>
            ))}
          </div>
          <div className="mt-2 text-meta leading-5 text-subtle">默认：固定列宽，所有卡片按宽视频展示；等高行：每行等高，卡片有最小宽度、剩余宽度均分，竖屏会裁切以填满卡片；瀑布流：按列堆叠，顺序按列。表格视图不受影响。</div>
          <div className="mt-4">
            <div className="ui-field-label mb-1.5">卡片密度</div>
            <div className="flex max-w-[420px] items-center gap-1 rounded-control border border-border bg-surface-2 p-0.5">
              {([
                ['compact', '紧凑'],
                ['cozy', '标准'],
                ['large', '宽松'],
              ] as const).map(([value, label]) => (
                <Button key={value} size="sm" variant={density === value ? 'outline' : 'ghost'} className="h-7 flex-1 px-2" onClick={() => setDensity(value)}>{label}</Button>
              ))}
            </div>
            <div className="mt-2 text-meta leading-5 text-subtle">默认布局固定列数：宽松 5 条/行、标准 6 条/行、紧凑 7 条/行；等高行和瀑布流下，宽松仍会放大卡片。Ctrl + 悬浮默认卡片可展开视频预览。</div>
          </div>
          <label className="mt-4 flex cursor-pointer items-start gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2">
            <Switch
              checked={gifPreview}
              onCheckedChange={v => {
                setGifPreview(v)
                try { localStorage.setItem('pektino.preview.enabled', v ? '1' : '0') } catch { }
              }}
              className="mt-0.5"
              aria-label="视频动态预览"
            />
            <span className="min-w-0 text-meta leading-4 text-muted">
              视频动态预览（GIF）
              <span className="mt-0.5 block text-meta leading-4 text-subtle">
                悬停 3 秒生成并播放；触屏不自动播放。关闭后不会请求或生成 GIF。
              </span>
            </span>
          </label>
          <div className="mt-4">
            <div className="ui-field-label mb-1.5">长按空格倍速</div>
            <div className="flex max-w-[420px] items-center gap-1 rounded-control border border-border bg-surface-2 p-0.5">
              {[1.5, 2, 2.5, 3].map(rate => (
                <Button key={rate} size="sm" variant={longPressRate === rate ? 'outline' : 'ghost'} className="h-7 flex-1 px-2" onClick={() => setLongPressRate(rate)}>{rate}×</Button>
              ))}
            </div>
            <div className="mt-2 text-meta text-subtle">预览里长按空格按这个倍速播放，松开恢复 1×。</div>
          </div>
        </div>
            </Card>
          </SettingsSection>
        ) : null}

        {section === 'about' ? (
          <SettingsSection title="关于与更新" description="检查 GitHub Releases；Windows 桌面版可下载并安装">
      <Card className="p-4">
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
          {updateErr ? <span className="text-meta text-danger">{updateErr}</span> : null}
          {updateInfo ? (
            updateInfo.hasUpdate ? (
              <span className="text-meta text-muted">
                发现 v{updateInfo.latest}，
                <a
                  href={updateInfo.url}
                  target="_blank"
                  rel="noreferrer"
                  className="text-primary underline underline-offset-2"
                >
                  前往下载
                </a>
              </span>
            ) : (
              <span className="text-meta text-success">已是最新（v{updateInfo.current}）</span>
            )
          ) : null}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2 text-meta text-muted">
          <ShieldCheck className={cn('size-3.5', updateStatus?.lastUpdate?.signed ? 'text-success' : 'text-warning')} />
          <span>
            {updateStatus?.lastUpdate?.signed ? '上次更新清单签名已校验' : updateStatus?.lastUpdate?.signatureError ? `上次更新签名失败：${updateStatus.lastUpdate.signatureError}` : '更新清单未签名（SHA256 校验）'}
          </span>
          {updateStatus?.canRollback && updateStatus.previous?.version ? (
            <Button size="sm" variant="outline" className="ml-auto h-6 px-2 text-meta" onClick={() => void rollbackUpdate()}>
              <RotateCcw className="size-3" /> 回滚到 v{updateStatus.previous.version}
            </Button>
          ) : updateStatus?.reason ? (
            <span className="ml-auto text-subtle">{updateStatus.reason}</span>
          ) : null}
        </div>
        <p className="mt-2 text-meta leading-relaxed text-subtle">
          自动安装会从 GitHub 下载安装包并校验 SHA256；清单签名存在时还会校验 Ed25519。代码签名仍未配置，Windows 可能提示「未知发布者」。
        </p>
      </Card>
          </SettingsSection>
        ) : null}
      </SettingsLayout>
    </Page>
  )
}

function PathRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center gap-3 rounded-lg border border-border bg-surface-2 px-2.5 py-1.5">
      <span className="w-16 shrink-0 text-meta text-subtle">{label}</span>
      <span className="min-w-0 flex-1 truncate font-mono text-meta text-muted" title={value}>{value}</span>
    </div>
  )
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-control border border-border bg-surface-2 px-2.5 py-1.5">
      <div className="text-meta text-subtle">{label}</div>
      <div className="truncate text-caption font-medium">{value}</div>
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

function SettingsSkeleton() {
  return (
    <div className="grid gap-3 p-4 min-[1100px]:grid-cols-2">
      {Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-[220px] rounded-card" />)}
    </div>
  )
}
