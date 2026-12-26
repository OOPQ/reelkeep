import type { ChartInfo } from './types'

export const ENTRY_STATUS_LABEL: Record<string, string> = {
  added: '已入库',
  downloading: '下载中',
  downloaded: '已下载',
  download_failed: '下载失败',
  pending: '待确认',
  queued: '解析中',
  ignored: '已忽略',
  failed: '上次失败',
  recycled: '回收站',
  deleted: '已删除',
}

export function statusLabel(info: ChartInfo): string {
  if (!info.latest) return '未抓取'
  return info.latest.status === 'ok' ? '已抓取' : '抓取失败'
}

export function statusTone(info: ChartInfo): 'ok' | 'bad' | 'muted' {
  if (!info.latest) return 'muted'
  return info.latest.status === 'ok' ? 'ok' : 'bad'
}

export function kindLabel(kind?: string): string {
  if (kind === 'numeric') return '数字榜'
  if (kind === 'latest') return '最新列表'
  if (kind === 'curated') return '精选榜'
  return kind || '榜单'
}

export function entryTone(status: string): 'ok' | 'new' | 'bad' | 'muted' {
  if (status === 'downloaded' || status === 'added') return 'ok'
  if (status === 'deleted' || status === 'failed' || status === 'download_failed') return 'bad'
  if (status === 'pending' || status === 'queued' || status === 'downloading') return 'new'
  return 'muted'
}

export function chartCoverFallback(token?: string, pageUrl?: string): string {
  const [provider, native = ''] = (token || '').split('@')
  const isYouTube = provider === 'youtube' || (provider === 'ytdlp' && (pageUrl || '').toLowerCase().includes('youtube.com'))
  return isYouTube && native ? `https://i.ytimg.com/vi/${encodeURIComponent(native)}/hqdefault.jpg` : ''
}

export type InferredChartSource = {
  provider: 'bilibili' | 'ytdlp'
  engine: 'bilibili' | 'ytdlp'
  kind: 'numeric' | 'latest'
  period: string
}

// 用户只输入 URL，解析方式由 URL 决定，避免在界面上要求选择引擎。
export function inferChartSource(rawURL: string): InferredChartSource {
  const raw = rawURL.trim()
  let host = ''
  let path = ''
  let query = ''
  try {
    const u = new URL(raw)
    host = u.hostname.toLowerCase()
    path = u.pathname.toLowerCase()
    query = u.search.toLowerCase()
  } catch {
    // 非 URL 交给 yt-dlp 测试，错误由测试结果展示。
  }
  const bilibili = host === 'bilibili.com' || host.endsWith('.bilibili.com') || host === 'b23.tv'
  const bilibiliRank = bilibili && (path.includes('/ranking') || path.includes('/v/popular/rank') || host === 'api.bilibili.com')
  if (bilibiliRank) {
    const period = query.includes('type=origin') || path.includes('/origin') || query.includes('period=origin') ? 'origin' : 'all'
    return { provider: 'bilibili', engine: 'bilibili', kind: 'numeric', period }
  }
  return { provider: 'ytdlp', engine: 'ytdlp', kind: 'latest', period: '' }
}
