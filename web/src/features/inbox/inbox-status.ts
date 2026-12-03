import type { LinkCandidate } from '@/types'

export const INBOX_STATUS_LABEL: Record<LinkCandidate['status'], string> = {
  pending: '待确认',
  queued: '解析中',
  added: '已入库',
  ignored: '已忽略',
  failed: '失败',
}

export function inboxStatusTone(status: LinkCandidate['status']): 'ok' | 'bad' | 'muted' | 'new' {
  if (status === 'added') return 'ok'
  if (status === 'failed') return 'bad'
  if (status === 'pending' || status === 'queued') return 'new'
  return 'muted'
}
