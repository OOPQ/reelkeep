import type { ChartInfo } from './types'

export const ENTRY_STATUS_LABEL: Record<string, string> = {
  added: '已入库',
  pending: '待入库',
  queued: '解析中',
  ignored: '已忽略',
  failed: '失败',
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
  if (status === 'added') return 'ok'
  if (status === 'deleted') return 'bad'
  if (status === 'failed') return 'bad'
  if (status === 'pending' || status === 'queued') return 'new'
  return 'muted'
}

export function chartCoverFallback(token?: string, pageUrl?: string): string {
  const [provider, native = ''] = (token || '').split('@')
  const isYouTube = provider === 'youtube' || (provider === 'ytdlp' && (pageUrl || '').toLowerCase().includes('youtube.com'))
  return isYouTube && native ? `https://i.ytimg.com/vi/${encodeURIComponent(native)}/hqdefault.jpg` : ''
}
