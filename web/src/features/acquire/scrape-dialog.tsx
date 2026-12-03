import * as React from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { Check, Download, FileVideo, Link2, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import type { Row, SourceCatalogItem } from '@/types'
import { post } from '@/lib/api'
import { cn, formatBytes, formatTime } from '@/lib/utils'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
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
  catalog,
  initialMode = 'online',
  inline = false,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  catalog: SourceCatalogItem[]
  initialMode?: 'online' | 'local'
  inline?: boolean
}) {
  const qc = useQueryClient()
  // 只列「已启用 + 有榜单 + 支持抓取」的内置源；不再按 web/other key 写死排除。
  const scrapeSources = React.useMemo(() => catalog
    .filter(s => s.kind === 'builtin' && s.enabled !== false &&
      (s.ranks?.length || 0) > 0 && (s.capabilities || []).includes('scrape'))
    .sort((a, b) => (a.label || a.key).localeCompare(b.label || b.key, 'zh-CN')), [catalog])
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
        toast.success('已开始获取数据，完成后到「采集箱」确认')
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

  const footer = (
    <div className="ml-auto flex gap-2">
      {inline ? null : <Button size="sm" variant="outline" onClick={() => onOpenChange(false)}>取消</Button>}
      <Button size="sm" onClick={start} disabled={busy || (mode === 'online' && !src)}>
        {busy ? <RefreshCw className="size-3.5 animate-spin" /> : <Link2 className="size-3.5" />}
        {mode === 'local' ? '识别本地视频' : '开始获取'}
      </Button>
    </div>
  )

  const body = (
    <div className="space-y-3 p-4">
      {inline ? null : (
        <Tabs value={mode} onValueChange={setMode}>
          <TabsList>
            <TabsTrigger value="online">在线榜单</TabsTrigger>
            <TabsTrigger value="local">本地视频</TabsTrigger>
          </TabsList>
        </Tabs>
      )}

      {mode === 'online' ? (
        <>
          <div>
            <div className="ui-field-label mb-1.5">来源</div>
            <Select
              value={source}
              onValueChange={setSource}
              options={scrapeSources.map(s => ({ value: s.key, label: s.label || s.key }))}
              className="w-full"
              aria-label="抓取来源"
            />
            {!scrapeSources.length ? (
              <div className="mt-1 text-meta text-danger">
                没有可用的内置解析器：请到「设置 → 内置解析器」启用并确认它至少有一个榜单。
              </div>
            ) : null}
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
              className={!parseScrapeRange(limit) ? 'border-danger' : undefined}
            />
            <div className="mt-1 text-meta text-subtle">
              填 500 = 前 500 条；填 300,400 = 第 300 到 400 条。单次最多取 500 条，起点/终点不限。
            </div>
          </div>
          <div className="space-y-1.5 pt-1">
            <label className="flex items-center gap-2 text-caption text-muted">
              <Checkbox checked={incremental} onCheckedChange={v => setIncremental(v === true)} /> 增量（跳过最近 3 天抓过的）
            </label>
            <label className="flex items-center gap-2 text-caption text-muted">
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
          <div className="text-meta leading-5 text-subtle">
            只移动 mp4；同名同大小文件会跳过，不覆盖目标。导入后会进入台账，可继续补封面/时长。
          </div>
        </>
      )}
    </div>
  )

  if (inline) {
    return (
      <Card className="overflow-hidden">
        <div className="border-b border-border px-4 py-3 text-body font-semibold">
          {mode === 'local' ? '导入本地视频' : '快速抓取榜单'}
        </div>
        {body}
        <div className="border-t border-border px-4 py-2.5">{footer}</div>
      </Card>
    )
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title="获取数据" size="sm" footer={footer}>
        {body}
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
  sourceLabel?: string
  engine?: string
  site?: string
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


export function LinkScrapeDialog({
  open,
  onOpenChange,
  onSaved,
  inline = false,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved?: () => void
  inline?: boolean
}) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [url, setUrl] = React.useState('')
  const [allowWeb, setAllowWeb] = React.useState(false)
  const links = React.useMemo(() => parseScrapeLinks(url), [url])
  const [busy, setBusy] = React.useState(false)
  const [step, setStep] = React.useState<'input' | 'files'>('input')
  const [files, setFiles] = React.useState<{ index: number; path: string; length: number }[]>([])
  const [selected, setSelected] = React.useState<number[]>([])
  const [previewing, setPreviewing] = React.useState(false)
  const [previewItems, setPreviewItems] = React.useState<LinkPreviewItem[]>([])
  const [previewSelected, setPreviewSelected] = React.useState<Set<string>>(new Set())
  const [ytdlpVersion, setYtdlpVersion] = React.useState('')
  const [updatingYtdlp, setUpdatingYtdlp] = React.useState(false)

  // 只有遇到 yt-dlp 相关失败时才去查版本，避免每次打开都起子进程。
  React.useEffect(() => {
    if (!previewItems.some(item => item.hint?.kind === 'ytdlp_legacy' || item.hint?.kind === 'ytdlp_outdated')) return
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

  const reset = () => {
    setUrl('')
    setAllowWeb(false)
    setBusy(false)
    setStep('input')
    setFiles([])
    setSelected([])
    setPreviewing(false)
    setPreviewItems([])
    setPreviewSelected(new Set())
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
        allowWeb,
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
        allowWeb,
      })
      if (!r.ok) throw new Error(r.error || '抓取失败')
      toast.success(urls.length > 1 ? `已提交 ${urls.length} 个链接，完成后到采集箱确认` : '已开始抓取，完成后到采集箱确认')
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

  const title = step === 'files' ? '选择磁力下载内容' : '通过链接抓取'
  const footer = (
    <div className="ml-auto flex gap-2">
      {inline ? null : <Button size="sm" variant="outline" onClick={close}>取消</Button>}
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
  )

  const body = (
    <div className="space-y-3 p-4">
      {step === 'files' ? (
        <>
          <div className="text-meta leading-5 text-subtle">
            已读取磁力元数据，勾选要下载的文件。取消会放弃本次磁力任务。
          </div>
          <div className="max-h-[42vh] overflow-auto rounded-lg border border-border">
            {files.map(file => {
              const checked = selected.includes(file.index)
              return (
                <label key={file.index} className="flex cursor-pointer items-center gap-2 border-b border-border px-2.5 py-2 last:border-0 hover:bg-surface-2">
                  <Checkbox checked={checked} onCheckedChange={v => toggle(file.index, v === true)} />
                  <FileVideo className="size-3.5 shrink-0 text-subtle" />
                  <span className="min-w-0 flex-1 truncate text-meta" title={file.path}>{file.path}</span>
                  <span className="shrink-0 text-meta text-subtle">{formatBytes(file.length)}</span>
                  {checked ? <Check className="size-3 shrink-0 text-success" /> : null}
                </label>
              )
            })}
          </div>
        </>
      ) : previewItems.length > 0 ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 text-meta text-subtle">
            <span>预览不会写台账；勾选后再入库。已存在的链接默认不勾选，勾选会按新抓取更新。</span>
            <div className="flex gap-1.5">
              <button type="button" className="text-meta text-primary hover:underline" onClick={() => setPreviewSelected(new Set(previewItems.filter(i => i.ok).map(i => i.url)))}>全选可用</button>
              <button type="button" className="text-meta text-subtle hover:underline" onClick={() => setPreviewSelected(new Set())}>清空</button>
            </div>
          </div>
          <div className="max-h-[45vh] overflow-auto rounded-lg border border-border">
            {previewItems.map(item => {
              const checked = previewSelected.has(item.url)
              const itemTitle = item.row?.title || item.row?.token || item.url
              return (
                <label key={item.url} className={cn('flex gap-2 border-b border-border px-2.5 py-2 last:border-0', item.ok ? 'cursor-pointer hover:bg-surface-2' : 'opacity-70')}>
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
                      <span className="min-w-0 truncate text-meta font-medium" title={itemTitle}>{itemTitle}</span>
                      {item.duplicate ? <span className="shrink-0 rounded bg-warning-soft px-1.5 py-0.5 text-meta text-warning">已存在</span> : null}
                      {item.probed ? (
                        <span className={`shrink-0 rounded px-1.5 py-0.5 text-meta ${item.online ? 'bg-success-soft text-success' : item.probeError ? 'bg-warning-soft text-warning' : 'bg-danger-soft text-danger'}`}>
                          {item.online ? '在线' : item.probeError ? '探测失败' : '不可用'}
                        </span>
                      ) : null}
                      {item.mode === 'hls' ? <span className="shrink-0 rounded border border-border px-1.5 py-0.5 text-meta text-subtle">HLS</span> : null}
                      {item.mode === 'ytdlp' ? <span className="shrink-0 rounded border border-border px-1.5 py-0.5 text-meta text-subtle">yt-dlp 合并</span> : null}
                      {item.playlist ? <span className="shrink-0 rounded border border-border px-1.5 py-0.5 text-meta text-subtle">清单 {item.playlistCount || 0} 条</span> : null}
                    </div>
                    <div className="mt-0.5 truncate text-meta text-subtle" title={item.url}>{item.url}</div>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5 text-meta text-subtle">
                      <span>自动解析</span>
                      <span>·</span>
                      <span>{item.sourceLabel || item.row?.source || item.source || '自动识别'}</span>
                      {item.engine ? <span className="rounded border border-border px-1 py-0.5">{item.engine}</span> : null}
                      {item.site ? <span>{item.site}</span> : null}
                    </div>
                    {item.row?.url ? (
                      <div className="mt-0.5 truncate text-meta text-subtle" title={item.row.url}>
                        播放地址：{item.row.url}
                      </div>
                    ) : null}
                    <div className="mt-0.5 flex flex-wrap gap-x-2 text-meta text-subtle">
                      <span>{item.sourceLabel || item.row?.source || item.source || '—'}</span>
                      {item.row?.res ? <span>{item.row.res}</span> : null}
                      {item.row?.seconds ? <span>{formatTime(Number(item.row.seconds))}</span> : null}
                      {item.size && item.size > 0 ? <span>{formatBytes(item.size)}</span> : (item.row?.file_size && Number(item.row.file_size) > 0 ? <span>{formatBytes(Number(item.row.file_size))}</span> : null)}
                      {item.contentType ? <span>{item.contentType.split(';')[0]}</span> : null}
                      {item.range ? <span>支持 Range</span> : null}
                      {item.duplicateToken ? <span>现有 {item.duplicateToken}</span> : null}
                      {item.probeError ? <span className="text-danger">{item.probeError}</span> : null}
                      {item.error ? <span className="text-danger">{item.error}</span> : null}
                    </div>
                    {item.hint ? (
                      <div className="mt-1 rounded border border-border bg-surface-2 px-2 py-1.5">
                        <div className="text-meta leading-4 text-muted">{item.hint.text}</div>
                        {item.hint.kind === 'ytdlp_legacy' && ytdlpVersion ? (
                          <div className="mt-0.5 text-meta text-subtle">当前 yt-dlp：{ytdlpVersion}</div>
                        ) : null}
                        <div className="mt-1 flex flex-wrap gap-1.5">
                          {item.hint.actions?.includes('update_ytdlp') ? (
                            <Button
                              size="sm"
                              variant="outline"
                              className="h-6 px-2 text-meta"
                              disabled={updatingYtdlp}
                              onClick={e => { e.preventDefault(); e.stopPropagation(); void updateYtdlp() }}
                            >
                              {updatingYtdlp ? <RefreshCw className="size-3 animate-spin" /> : <Download className="size-3" />}
                              更新 yt-dlp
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
          <div className="text-meta leading-5 text-subtle">
            系统会自动选择解析方式：已安装源优先，失败时自动尝试 yt-dlp；网页解析默认关闭，只有勾选后才会作为最后兜底。
            支持一次粘贴多条链接，每行一条（也支持空格/逗号分隔）；已识别 {links.length} 条，最多 {MAX_SCRAPE_LINKS} 条。磁力链接暂不支持。
          </div>
          <label className="flex items-start gap-2 rounded border border-border px-2 py-1.5 text-meta text-muted">
            <Checkbox
              checked={allowWeb}
              onCheckedChange={v => {
                setAllowWeb(v === true)
                setPreviewItems([])
                setPreviewSelected(new Set())
              }}
            />
            <span>允许网页解析兜底（可能误识别广告，默认关闭）</span>
          </label>
        </>
      )}
    </div>
  )

  if (inline) {
    return (
      <Card className="overflow-hidden">
        <div className="border-b border-border px-4 py-3 text-body font-semibold">{title}</div>
        {body}
        <div className="border-t border-border px-4 py-2.5">{footer}</div>
      </Card>
    )
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) reset(); onOpenChange(o) }}>
      <DialogContent title={title} size="xs" footer={footer}>
        {body}
      </DialogContent>
    </Dialog>
  )
}
