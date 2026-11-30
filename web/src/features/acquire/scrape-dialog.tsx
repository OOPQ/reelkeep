import * as React from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { Check, Download, FileVideo, Link2, RefreshCw, RotateCcw } from 'lucide-react'
import { toast } from 'sonner'
import type { Row, Source } from '@/types'
import { post } from '@/lib/api'
import { cn, formatBytes, formatTime } from '@/lib/utils'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Select } from '@/components/ui/select'
import { Checkbox } from '@/components/ui/checkbox'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { parseScrapeRange } from './scrape-range'
import { MAX_SCRAPE_LINKS, parseScrapeLinks } from './link-input'

export function ScrapeDialog({
  open,
  onOpenChange,
  sources,
  initialMode = 'online',
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  sources: Source[]
  initialMode?: 'online' | 'local'
}) {
  const qc = useQueryClient()
  const scrapeSources = React.useMemo(() => sources
    .filter(s => s.key !== 'web' && s.key !== 'other' && (s.capabilities || []).includes('scrape')), [sources])
  const [mode, setMode] = React.useState<string>(initialMode)
  React.useEffect(() => {
    if (open) setMode(initialMode)
  }, [open, initialMode])
  const [source, setSource] = React.useState('')
  const [rank, setRank] = React.useState('')
  const [limit, setLimit] = React.useState('50')
  const [incremental, setIncremental] = React.useState(true)
  const [skipDeleted, setSkipDeleted] = React.useState(true)
  const [path, setPath] = React.useState('')
  const [busy, setBusy] = React.useState(false)

  React.useEffect(() => {
    if (!open) return
    const first = scrapeSources[0]
    if (first && !scrapeSources.some(s => s.key === source)) setSource(first.key)
  }, [open, scrapeSources, source])

  const src = scrapeSources.find(s => s.key === source) || scrapeSources[0]
  const ranks = src?.ranks || []

  React.useEffect(() => {
    if (!src) return
    if (!ranks.some(r => r.key === rank)) setRank(ranks[0]?.key || 'default')
  }, [src, ranks, rank])

  const start = async () => {
    setBusy(true)
    try {
      if (mode === 'local') {
        if (!path.trim()) throw new Error('请填写本地视频文件夹')
        const r = await post<{ ok: boolean; error?: string }>('/api/import/local', { path: path.trim() })
        if (!r.ok) throw new Error(r.error || '导入失败')
        toast.success('已开始识别本地视频')
      } else {
        if (!source) throw new Error('请选择来源')
        const range = parseScrapeRange(limit)
        if (!range) throw new Error('抓取数量格式不对，例如 500 或 300,400')
        const r = await post<{ ok: boolean; error?: string }>('/api/scrape', {
          source,
          rank,
          skip: range.skip,
          limit: range.limit,
          incremental,
          skipDeleted,
        })
        if (!r.ok) throw new Error(r.error || '启动抓取失败')
        toast.success('已开始获取数据，完成后到「待入库」确认')
      }
      qc.invalidateQueries({ queryKey: ['state'] })
      qc.invalidateQueries({ queryKey: ['inbox'] })
      qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      qc.invalidateQueries({ queryKey: ['chart-inbox'] })
      try { sessionStorage.setItem('pektino.scrapePending', '1'); sessionStorage.setItem('pektino.scrapePendingAt', String(Date.now())) } catch { }
      onOpenChange(false)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="获取数据"
        className="w-[min(440px,calc(100vw-40px))]"
        footer={
          <div className="ml-auto flex gap-2">
            <Button size="sm" variant="outline" onClick={() => onOpenChange(false)}>取消</Button>
            <Button size="sm" onClick={start} disabled={busy}>
              {busy ? <RefreshCw className="size-3.5 animate-spin" /> : <Link2 className="size-3.5" />}
              {mode === 'local' ? '识别本地视频' : '开始获取'}
            </Button>
          </div>
        }
      >
        <div className="space-y-3 p-4">
          <Tabs value={mode} onValueChange={setMode}>
            <TabsList>
              <TabsTrigger value="online">在线榜单</TabsTrigger>
              <TabsTrigger value="local">本地视频</TabsTrigger>
            </TabsList>
          </Tabs>

          {mode === 'online' ? (
            <>
              <div>
                <div className="ui-field-label mb-1.5">来源</div>
                <Select
                  value={source}
                  onValueChange={setSource}
                  options={scrapeSources.map(s => ({ value: s.key, label: s.name || s.key }))}
                  className="w-full"
                  aria-label="抓取来源"
                />
              </div>
              <div>
                <div className="ui-field-label mb-1.5">榜单</div>
                <Select
                  value={rank}
                  onValueChange={setRank}
                  options={ranks.map(r => ({ value: r.key, label: r.group ? `${r.group} · ${r.label}` : r.label }))}
                  className="w-full"
                  aria-label="抓取榜单"
                />
              </div>
              <div>
                <div className="ui-field-label mb-1.5">抓取数量（条）</div>
                <Input
                  value={limit}
                  onChange={e => setLimit(e.target.value)}
                  inputMode="numeric"
                  placeholder="500 或 300,400"
                  aria-invalid={!parseScrapeRange(limit)}
                  className={!parseScrapeRange(limit) ? 'border-[color:var(--danger)]' : undefined}
                />
                <div className="mt-1 text-[9.5px] text-[color:var(--subtle)]">
                  填 500 = 前 500 条；填 300,400 = 第 300 到 400 条。单次最多取 500 条，起点/终点不限。
                </div>
              </div>
              <div className="space-y-1.5 pt-1">
                <label className="flex items-center gap-2 text-[11px] text-[color:var(--muted)]">
                  <Checkbox checked={incremental} onCheckedChange={v => setIncremental(v === true)} /> 增量（跳过最近 3 天抓过的）
                </label>
                <label className="flex items-center gap-2 text-[11px] text-[color:var(--muted)]">
                  <Checkbox checked={skipDeleted} onCheckedChange={v => setSkipDeleted(v === true)} /> 跳过此前手动删除的条目
                </label>
              </div>
            </>
          ) : (
            <>
              <div>
                <div className="ui-field-label mb-1.5">本地视频文件夹</div>
                <Input value={path} onChange={e => setPath(e.target.value)} placeholder="D:\project\testVideo" />
              </div>
              <div className="text-[10px] leading-5 text-[color:var(--subtle)]">
                只移动 mp4；同名同大小文件会跳过，不覆盖目标。导入后会进入台账，可继续补封面/时长。
              </div>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}

type LinkPreviewItem = {
  url: string
  ok: boolean
  error?: string
  hint?: { kind: string; text: string; actions?: string[] }
  source: string
  row?: Row
  playlist?: boolean
  playlistCount?: number
  duplicate: boolean
  duplicateToken?: string
  probed?: boolean
  online?: boolean
  size?: number
  contentType?: string
  mode?: string
  range?: boolean
  probeError?: string
}

type MediaCandidate = { url: string; from?: string }

// 解析 Web 源写进 row.extra 的候选列表（可能没有）。
function parseCandidates(extra?: string): MediaCandidate[] {
  if (!extra) return []
  try {
    const data = JSON.parse(extra) as { mediaCandidates?: MediaCandidate[] }
    return Array.isArray(data?.mediaCandidates) ? data.mediaCandidates.filter(c => c?.url) : []
  } catch {
    return []
  }
}

function shortHost(raw: string): string {
  try {
    return new URL(raw).hostname
  } catch {
    return ''
  }
}

export function LinkScrapeDialog({
  open,
  onOpenChange,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved?: () => void
}) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [url, setUrl] = React.useState('')
  const links = React.useMemo(() => parseScrapeLinks(url), [url])
  const [busy, setBusy] = React.useState(false)
  const [step, setStep] = React.useState<'input' | 'files'>('input')
  const [files, setFiles] = React.useState<{ index: number; path: string; length: number }[]>([])
  const [selected, setSelected] = React.useState<number[]>([])
  const [previewing, setPreviewing] = React.useState(false)
  const [previewItems, setPreviewItems] = React.useState<LinkPreviewItem[]>([])
  const [previewSelected, setPreviewSelected] = React.useState<Set<string>>(new Set())
  // 用户在预览里手动换过的播放地址：pageURL -> mediaURL
  const [picks, setPicks] = React.useState<Record<string, string>>({})
  const [ytdlpVersion, setYtdlpVersion] = React.useState('')
  const [updatingYtdlp, setUpdatingYtdlp] = React.useState(false)
  const [retryingURL, setRetryingURL] = React.useState('')

  // 只有遇到 yt-dlp 相关失败时才去查版本，避免每次打开都起子进程。
  React.useEffect(() => {
    if (!previewItems.some(item => item.hint?.kind === 'ytdlp_legacy')) return
    let alive = true
    fetch('/api/ytdlp', { cache: 'no-store' })
      .then(res => res.json())
      .then(data => { if (alive) setYtdlpVersion(String(data?.version || '')) })
      .catch(() => {})
    return () => { alive = false }
  }, [previewItems])

  const updateYtdlp = async () => {
    setUpdatingYtdlp(true)
    try {
      const r = await post<{ ok: boolean; error?: string; started?: boolean; already?: boolean }>('/api/tools/install', { tools: ['yt-dlp'], force: true })
      if (!r.ok) throw new Error(r.error || '更新失败')
      toast.success(r.already ? 'yt-dlp 已是最新' : '已开始更新 yt-dlp，可在右上角查看进度')
      window.setTimeout(() => {
        void fetch('/api/ytdlp', { cache: 'no-store' })
          .then(res => res.json())
          .then(data => setYtdlpVersion(String(data?.version || '')))
          .catch(() => {})
      }, 2500)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setUpdatingYtdlp(false)
    }
  }

  // 跳过 yt-dlp，强制用「网页解析 + 浏览器渲染/iframe 跟进」重试这一条。
  const retryWithBrowser = async (target: string) => {
    setRetryingURL(target)
    try {
      const r = await post<{ ok: boolean; items?: LinkPreviewItem[]; error?: string }>('/api/linkgrabber/preview', {
        urls: [target],
        source: 'web',
      })
      if (!r.ok || !r.items?.length) throw new Error(r.error || '重试失败')
      const next = { ...r.items[0], url: target }
      setPreviewItems(prev => prev.map(item => (item.url === target ? next : item)))
      setPreviewSelected(prev => {
        const set = new Set(prev)
        if (next.ok && !next.duplicate) set.add(target)
        else set.delete(target)
        return set
      })
      if (next.ok) toast.success('浏览器解析成功')
      else toast.error(next.error || '还是没拿到直链')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setRetryingURL('')
    }
  }

  const reset = () => {
    setUrl('')
    setBusy(false)
    setStep('input')
    setFiles([])
    setSelected([])
    setPreviewing(false)
    setPreviewItems([])
    setPreviewSelected(new Set())
    setPicks({})
  }
  const close = () => { reset(); onOpenChange(false) }

  const validateLinks = (items: string[]) => {
    if (!items.length) return '请先粘贴链接'
    if (items.length > MAX_SCRAPE_LINKS) return `一次最多抓取 ${MAX_SCRAPE_LINKS} 个链接`
    if (items.some(link => link.toLowerCase().startsWith('magnet:'))) return '暂不支持磁力链接'
    return ''
  }

  const previewLinks = async () => {
    const err = validateLinks(links)
    if (err) {
      toast.error(err)
      return
    }
    setPreviewing(true)
    try {
      const r = await post<{ ok: boolean; items?: LinkPreviewItem[]; error?: string }>('/api/linkgrabber/preview', {
        urls: links,
      })
      if (!r.ok || !r.items) throw new Error(r.error || '预览失败')
      setPreviewItems(r.items)
      setPreviewSelected(new Set(r.items.filter(item => item.ok && !item.duplicate).map(item => item.url)))
      onSaved?.()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setPreviewing(false)
    }
  }

  const start = async (urls: string[]) => {
    const err = validateLinks(urls)
    if (err) {
      toast.error(err)
      return
    }
    setBusy(true)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/scrape', {
        urls,
        ...(Object.keys(picks).length ? { picks } : {}),
      })
      if (!r.ok) throw new Error(r.error || '抓取失败')
      toast.success(urls.length > 1 ? `已提交 ${urls.length} 个链接，完成后到待入库确认` : '已开始抓取，完成后到待入库确认')
      try { sessionStorage.setItem('pektino.scrapePending', '1'); sessionStorage.setItem('pektino.scrapePendingAt', String(Date.now())) } catch { }
      qc.invalidateQueries({ queryKey: ['state'] })
      qc.invalidateQueries({ queryKey: ['inbox'] })
      qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      qc.invalidateQueries({ queryKey: ['chart-inbox'] })
      close()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const confirm = async () => {
    if (!selected.length) return
    setBusy(true)
    try {
      const r = await post<{ ok: boolean; error?: string; tokens?: string[] }>('/api/torrent/add', {
        url: url.trim(),
        files: files.filter(f => selected.includes(f.index)),
      })
      if (!r.ok) throw new Error(r.error || '加入下载失败')
      toast.success('已开始磁力下载', { action: { label: '查看队列', onClick: () => navigate('/queue') } })
      qc.invalidateQueries({ queryKey: ['state'] })
      close()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const toggle = (index: number, checked: boolean) => {
    setSelected(prev => checked ? [...new Set([...prev, index])] : prev.filter(i => i !== index))
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) reset(); onOpenChange(o) }}>
      <DialogContent
        title={step === 'files' ? '选择磁力下载内容' : '通过链接抓取'}
        className="w-[min(520px,calc(100vw-40px))]"
        footer={
          <div className="ml-auto flex gap-2">
            <Button size="sm" variant="outline" onClick={close}>取消</Button>
            {step === 'files' ? (
              <Button size="sm" onClick={() => void confirm()} disabled={busy || !selected.length}>
                <Download className="size-3.5" /> {busy ? '加入中…' : `下载 ${selected.length} 个文件`}
              </Button>
            ) : previewItems.length > 0 ? (
              <>
                <Button size="sm" variant="ghost" onClick={() => { setPreviewItems([]); setPreviewSelected(new Set()) }} disabled={busy}>
                  返回修改
                </Button>
                <Button size="sm" onClick={() => void start([...previewSelected])} disabled={busy || !previewSelected.size}>
                  {busy ? <RefreshCw className="size-3.5 animate-spin" /> : <Check className="size-3.5" />}
                  入库选中 {previewSelected.size} 条
                </Button>
              </>
            ) : (
              <Button size="sm" onClick={() => void previewLinks()} disabled={busy || previewing || !links.length}>
                {previewing ? <RefreshCw className="size-3.5 animate-spin" /> : <Link2 className="size-3.5" />}
                {previewing ? '预览中…' : links.length > 1 ? `预览 ${links.length} 条` : '预览链接'}
              </Button>
            )}
          </div>
        }
      >
        <div className="space-y-3 p-4">
          {step === 'files' ? (
            <>
              <div className="text-[10px] leading-5 text-[color:var(--subtle)]">
                已读取磁力元数据，勾选要下载的文件。取消会放弃本次磁力任务。
              </div>
              <div className="max-h-[42vh] overflow-auto rounded-lg border border-[color:var(--border)]">
                {files.map(file => {
                  const checked = selected.includes(file.index)
                  return (
                    <label key={file.index} className="flex cursor-pointer items-center gap-2 border-b border-[color:var(--border)] px-2.5 py-2 last:border-0 hover:bg-[color:var(--surface-2)]">
                      <Checkbox checked={checked} onCheckedChange={v => toggle(file.index, v === true)} />
                      <FileVideo className="size-3.5 shrink-0 text-[color:var(--subtle)]" />
                      <span className="min-w-0 flex-1 truncate text-[10.5px]" title={file.path}>{file.path}</span>
                      <span className="shrink-0 text-[9px] text-[color:var(--subtle)]">{formatBytes(file.length)}</span>
                      {checked ? <Check className="size-3 shrink-0 text-[color:var(--success)]" /> : null}
                    </label>
                  )
                })}
              </div>
            </>
          ) : previewItems.length > 0 ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] text-[color:var(--subtle)]">
                <span>预览不会写台账；勾选后再入库。已存在的链接默认不勾选，勾选会按新抓取更新。</span>
                <div className="flex gap-1.5">
                  <button type="button" className="text-[9px] text-[color:var(--primary-2)] hover:underline" onClick={() => setPreviewSelected(new Set(previewItems.filter(i => i.ok).map(i => i.url)))}>全选可用</button>
                  <button type="button" className="text-[9px] text-[color:var(--subtle)] hover:underline" onClick={() => setPreviewSelected(new Set())}>清空</button>
                </div>
              </div>
              <div className="max-h-[45vh] overflow-auto rounded-lg border border-[color:var(--border)]">
                {previewItems.map(item => {
                  const checked = previewSelected.has(item.url)
                  const title = item.row?.title || item.row?.token || item.url
                  return (
                    <label key={item.url} className={cn('flex gap-2 border-b border-[color:var(--border)] px-2.5 py-2 last:border-0', item.ok ? 'cursor-pointer hover:bg-[color:var(--surface-2)]' : 'opacity-70')}>
                      <Checkbox
                        className="mt-0.5"
                        checked={checked}
                        disabled={!item.ok}
                        onCheckedChange={v => {
                          setPreviewSelected(prev => {
                            const next = new Set(prev)
                            if (v === true) next.add(item.url)
                            else next.delete(item.url)
                            return next
                          })
                        }}
                      />
                      <div className="min-w-0 flex-1">
                        <div className="flex min-w-0 items-center gap-1.5">
                          <span className="min-w-0 truncate text-[10.5px] font-medium" title={title}>{title}</span>
                          {item.duplicate ? <span className="shrink-0 rounded bg-[color:color-mix(in_srgb,var(--warning)_12%,transparent)] px-1.5 py-0.5 text-[8px] text-[color:var(--warning)]">已存在</span> : null}
                          {item.probed ? (
                            <span className={`shrink-0 rounded px-1.5 py-0.5 text-[8px] ${item.online ? 'bg-[color:color-mix(in_srgb,var(--success)_12%,transparent)] text-[color:var(--success)]' : item.probeError ? 'bg-[color:color-mix(in_srgb,var(--warning)_12%,transparent)] text-[color:var(--warning)]' : 'bg-[color:color-mix(in_srgb,var(--danger)_12%,transparent)] text-[color:var(--danger)]'}`}>
                              {item.online ? '在线' : item.probeError ? '探测失败' : '不可用'}
                            </span>
                          ) : null}
                          {item.mode === 'hls' ? <span className="shrink-0 rounded border border-[color:var(--border)] px-1.5 py-0.5 text-[8px] text-[color:var(--subtle)]">HLS</span> : null}
                          {item.mode === 'ytdlp' ? <span className="shrink-0 rounded border border-[color:var(--border)] px-1.5 py-0.5 text-[8px] text-[color:var(--subtle)]">yt-dlp 合并</span> : null}
                          {item.playlist ? <span className="shrink-0 rounded border border-[color:var(--border)] px-1.5 py-0.5 text-[8px] text-[color:var(--subtle)]">清单 {item.playlistCount || 0} 条</span> : null}
                        </div>
                        <div className="mt-0.5 truncate text-[9px] text-[color:var(--subtle)]" title={item.url}>{item.url}</div>
                        {(() => {
                          const cands = parseCandidates(item.row?.extra)
                          if (cands.length < 2) return null
                          const chosen = picks[item.url] || item.row?.url || ''
                          return (
                            <div className="mt-1 flex items-center gap-1.5">
                              <span className="shrink-0 text-[9px] text-[color:var(--subtle)]">播放地址</span>
                              <select
                                aria-label="选择播放地址"
                                className="h-6 min-w-0 flex-1 truncate rounded border border-[color:var(--border)] bg-[color:var(--surface)] px-1 text-[9px]"
                                value={chosen}
                                onClick={e => e.stopPropagation()}
                                onMouseDown={e => e.stopPropagation()}
                                onChange={e => {
                                  e.stopPropagation()
                                  const value = e.target.value
                                  setPicks(prev => ({ ...prev, [item.url]: value }))
                                }}
                              >
                                {cands.map((c, i) => (
                                  <option key={c.url} value={c.url}>{`#${i + 1} ${c.from || '候选'} · ${shortHost(c.url)}`}</option>
                                ))}
                              </select>
                            </div>
                          )
                        })()}
                        <div className="mt-0.5 flex flex-wrap gap-x-2 text-[9px] text-[color:var(--subtle)]">
                          <span>{item.row?.source || item.source || '—'}</span>
                          {item.row?.res ? <span>{item.row.res}</span> : null}
                          {item.row?.seconds ? <span>{formatTime(Number(item.row.seconds))}</span> : null}
                          {item.size && item.size > 0 ? <span>{formatBytes(item.size)}</span> : (item.row?.file_size && Number(item.row.file_size) > 0 ? <span>{formatBytes(Number(item.row.file_size))}</span> : null)}
                          {item.contentType ? <span>{item.contentType.split(';')[0]}</span> : null}
                          {item.range ? <span>支持 Range</span> : null}
                          {item.duplicateToken ? <span>现有 {item.duplicateToken}</span> : null}
                          {item.probeError ? <span className="text-[color:var(--danger)]">{item.probeError}</span> : null}
                          {item.error ? <span className="text-[color:var(--danger)]">{item.error}</span> : null}
                        </div>
                        {item.hint ? (
                          <div className="mt-1 rounded border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2 py-1.5">
                            <div className="text-[9.5px] leading-4 text-[color:var(--muted)]">{item.hint.text}</div>
                            {item.hint.kind === 'ytdlp_legacy' && ytdlpVersion ? (
                              <div className="mt-0.5 text-[9px] text-[color:var(--subtle)]">当前 yt-dlp：{ytdlpVersion}</div>
                            ) : null}
                            <div className="mt-1 flex flex-wrap gap-1.5">
                              {item.hint.actions?.includes('update_ytdlp') ? (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  className="h-6 px-2 text-[9px]"
                                  disabled={updatingYtdlp}
                                  onClick={e => { e.preventDefault(); e.stopPropagation(); void updateYtdlp() }}
                                >
                                  {updatingYtdlp ? <RefreshCw className="size-3 animate-spin" /> : <Download className="size-3" />}
                                  更新 yt-dlp
                                </Button>
                              ) : null}
                              {item.hint.actions?.includes('retry_browser') ? (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  className="h-6 px-2 text-[9px]"
                                  disabled={retryingURL === item.url}
                                  onClick={e => { e.preventDefault(); e.stopPropagation(); void retryWithBrowser(item.url) }}
                                >
                                  {retryingURL === item.url ? <RefreshCw className="size-3 animate-spin" /> : <RotateCcw className="size-3" />}
                                  用浏览器重试
                                </Button>
                              ) : null}
                            </div>
                          </div>
                        ) : null}
                      </div>
                    </label>
                  )
                })}
              </div>
            </>
          ) : (
            <>
              <Textarea
                value={url}
                onChange={e => { setUrl(e.target.value); setPreviewItems([]); setPreviewSelected(new Set()) }}
                rows={5}
                placeholder={'每行一个链接，可一次粘贴多条\nhttps://example.com/v/1\nhttps://example.com/v/2'}
                autoFocus
              />
              <div className="text-[10px] leading-5 text-[color:var(--subtle)]">
                系统会自动选择解析方式：已安装源优先，失败时自动尝试 yt-dlp / 网页解析，不需要手动指定。
                支持一次粘贴多条链接，每行一条（也支持空格/逗号分隔）；已识别 {links.length} 条，最多 {MAX_SCRAPE_LINKS} 条。磁力链接暂不支持。
              </div>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
