import * as React from 'react'
import { FolderTree, RefreshCw, RotateCcw } from 'lucide-react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { getJSON, post } from '@/lib/api'
import { confirmAction } from '@/store/confirm'
import { Card } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { relMediaPath } from './layout-utils'

type LayoutChange = {
  token: string
  title?: string
  source?: string
  oldPath: string
  newPath?: string
  action: string
  reason?: string
}

type LayoutJournal = {
  id: string
  state: string
  startedAt: string
  finishedAt?: string
  backup?: string
  items: Array<{ token: string; newPath: string; state: string; error?: string }>
  parts?: Array<{ oldPath: string; newPath: string; state: string; error?: string }>
}

export type LayoutReport = {
  plan: {
    generatedAt: string
    total: number
    alreadyFlat: number
    toMove: number
    renamed: number
    missing: number
    partFiles: number
    items: LayoutChange[]
    partItems: LayoutChange[]
  }
  blocked: boolean
  blockReason?: string
  migration?: LayoutJournal
  migrationActive: boolean
}

const stateLabel: Record<string, string> = {
  running: '迁移中',
  completed: '已完成',
  failed: '未完成 / 有阻断项',
  rolled_back: '已撤销',
}

const actionLabel: Record<string, string> = {
  move: '待迁移',
  already: '已是新布局',
  renamed: '重名改后缀',
  missing: '缺少文件',
  conflict: '冲突',
  task: '下载临时文件',
}

export function LayoutPanel() {
  const [busy, setBusy] = React.useState<string | null>(null)
  const qc = useQueryClient()
  const layout = useQuery<{ ok: boolean; layout: LayoutReport }>({
    queryKey: ['media-layout'],
    queryFn: () => getJSON('/api/maintenance/layout'),
    refetchInterval: 30_000,
  })
  const report = layout.data?.layout
  const plan = report?.plan
  const journal = report?.migration

  const refresh = async () => {
    await qc.invalidateQueries({ queryKey: ['media-layout'] })
    await qc.invalidateQueries({ queryKey: ['maintenance-overview'] })
  }

  const run = async (key: string, fn: () => Promise<{ ok: boolean; error?: string }>, message: string) => {
    setBusy(key)
    try {
      const res = await fn()
      if (!res.ok) throw new Error(res.error || '操作失败')
      toast.success(message)
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setBusy(null)
      await refresh()
    }
  }

  const apply = async () => {
    if (!(await confirmAction({
      title: '迁移到扁平文件布局',
      description: '会把台账里的视频移动为 media/<来源>@<名称>.mp4，并更新数据库与压缩任务里的路径。开始前会自动备份数据库；未登记的媒体文件和导出、缓存不动。有运行中的下载或压缩任务时会阻止迁移。',
      confirmText: '开始迁移',
    }))) return
    void run('apply', () => post<{ ok: boolean; error?: string }>('/api/maintenance/layout/apply', {}), '文件布局迁移完成')
  }

  const rollback = async () => {
    if (!(await confirmAction({
      title: '撤销本次布局迁移',
      description: '只移回迁移后未被修改、且条目仍指向该文件的项；原位置已有文件或被压缩替换过的项会跳过并列出原因。',
      confirmText: '撤销迁移',
      danger: true,
    }))) return
    void run('rollback', () => post<{ ok: boolean; error?: string }>('/api/maintenance/layout/rollback', {}), '文件布局已撤销')
  }

  const preview = plan?.items || []
  const show = preview.slice(0, 12)
  const hasPending = (plan?.toMove || 0) + (plan?.partFiles || 0) > 0
  const active = report?.migrationActive

  return (
    <Card className="p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex items-center gap-2 text-title-sm">
          <FolderTree className="size-3.5 text-primary" /> 文件布局
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button size="sm" variant="ghost" onClick={() => void refresh()} disabled={layout.isFetching}>
            <RefreshCw className="size-3.5" /> 重新检查
          </Button>
          {hasPending || active ? (
            <Button size="sm" onClick={() => void apply()} disabled={busy !== null || report?.blocked}>
              {active ? '继续迁移' : '迁移到新布局'}
            </Button>
          ) : null}
          {journal && journal.state !== 'rolled_back' ? (
            <Button size="sm" variant="outline" onClick={() => void rollback()} disabled={busy !== null || report?.blocked}>
              <RotateCcw className="size-3.5" /> 撤销本次迁移
            </Button>
          ) : null}
        </div>
      </div>

      <div className="mt-2 text-meta leading-5 text-subtle">
        新布局把受管理的视频放在媒体根目录，文件名为 <code>来源@名称.mp4</code>（例如 <code>pektino@aaaa.mp4</code>）。
        下载中的文件留在隐藏工作区，完成后才发布；媒体身份仍由台账 UID 决定。
      </div>

      {layout.isError ? <div className="mt-2 text-meta text-danger">布局状态读取失败，可稍后重试。</div> : null}
      {report?.blocked && report.blockReason ? (
        <div className="mt-2 rounded-md border border-border bg-surface-2 px-2.5 py-2 text-meta text-warning">
          当前不能迁移：{report.blockReason}
        </div>
      ) : null}

      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-meta">
        <span>条目 {plan?.total ?? 0}</span>
        <span>已是新布局 {plan?.alreadyFlat ?? 0}</span>
        <span>待迁移 {plan?.toMove ?? 0}</span>
        <span>重名改后缀 {plan?.renamed ?? 0}</span>
        <span>缺少文件 {plan?.missing ?? 0}</span>
        <span>下载临时文件 {plan?.partFiles ?? 0}</span>
      </div>

      {journal ? (
        <div className="mt-2 flex flex-wrap items-center gap-2 text-meta text-subtle">
          <span>最近迁移</span>
          <Badge tone={journal.state === 'completed' ? 'success' : journal.state === 'rolled_back' ? 'default' : 'warning'}>
            {stateLabel[journal.state] || journal.state}
          </Badge>
          <span>开始 {journal.startedAt}</span>
          {journal.finishedAt ? <span>结束 {journal.finishedAt}</span> : null}
          {journal.backup ? <span>迁移前备份 {journal.backup}</span> : null}
        </div>
      ) : null}

      {journal?.items?.some(item => item.state === 'failed' || item.state === 'conflict') ? (
        <div className="mt-2 space-y-1 text-meta text-danger">
          {journal.items.filter(item => item.state === 'failed' || item.state === 'conflict').slice(0, 5).map(item => (
            <div key={item.token}>{item.token}：{item.error || '未完成，可处理阻断后继续'}</div>
          ))}
        </div>
      ) : null}

      {show.some(item => item.action === 'move' || item.action === 'renamed') ? (
        <div className="mt-3 overflow-hidden rounded-md border border-border">
          <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] gap-2 border-b border-border bg-surface-2 px-3 py-1.5 text-meta text-subtle">
            <span>当前文件</span><span>迁移后</span>
          </div>
          <div className="max-h-44 overflow-auto">
            {show.filter(item => item.action === 'move' || item.action === 'renamed').map(item => (
              <div key={item.token} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] items-center gap-2 border-b border-border px-3 py-1.5 text-meta last:border-b-0">
                <div className="min-w-0">
                  <div className="truncate" title={item.oldPath}>{relMediaPath(item.oldPath)}</div>
                  <div className="truncate text-subtle">{item.title || item.token}</div>
                </div>
                <div className="flex min-w-0 items-center gap-2">
                  <span className="truncate" title={item.newPath}>{relMediaPath(item.newPath || '')}</span>
                  {item.action === 'renamed' ? <Badge tone="warning">{actionLabel.renamed}</Badge> : null}
                </div>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </Card>
  )
}
