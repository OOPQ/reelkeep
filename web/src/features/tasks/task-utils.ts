import type { Task } from './types'

export function phaseLabel(phase?: string): string {
  switch (phase) {
    case 'details': return '抓取详情'
    case 'list': return '抓取列表'
    case 'pages': return '翻页抓取'
    case 'probe': return '解析链接'
    case 'saving': return '保存结果'
    case 'fetching': return '抓取列表'
    case 'covers': return '补封面'
    case 'done': return '完成'
    case 'failed': return '失败'
    case 'queued': return '排队中'
    case 'running': return '进行中'
    case 'cancelling': return '取消中'
    case 'downloading': return '下载中'
    case 'paused': return '已暂停'
    case 'cancelled': return '已取消'
    case 'swapping': return '替换文件'
    case 'validating': return '校验文件'
    default: return phase || '进行中'
  }
}

export function taskPercent(task: Task): number {
  if (task.progress.indeterminate) return 0
  return Math.max(0, Math.min(100, task.progress.percent || 0))
}

export function taskProgress(task: Task): { value: number; indeterminate: boolean } {
  return {
    value: taskPercent(task),
    indeterminate: task.progress.indeterminate || (task.progress.total <= 0 && task.progress.percent <= 0 && task.state === 'running'),
  }
}

export function formatElapsed(seconds?: number): string {
  if (!seconds || seconds <= 0) return ''
  if (seconds < 60) return `${Math.round(seconds)} 秒`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds % 60)
  return rest ? `${minutes} 分 ${rest} 秒` : `${minutes} 分`
}

export function stateLabel(task: Task): string {
  switch (task.state) {
    case 'queued': return '排队中'
    case 'running': return '进行中'
    case 'paused': return '已暂停'
    case 'succeeded': return '完成'
    case 'failed': return '失败'
    case 'cancelled': return '已取消'
    default: return task.state
  }
}

export function kindLabel(kind: string): string {
  switch (kind) {
    case 'scrape': return '抓取'
    case 'chart': return '榜单'
    case 'dedupe': return '查重'
    case 'transcode': return '压缩'
    case 'download': return '下载'
    case 'tools': return '工具'
    default: return kind
  }
}
