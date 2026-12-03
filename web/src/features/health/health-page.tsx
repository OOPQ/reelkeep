import * as React from 'react'
import { CircleAlert, Eye, FolderOpen, HeartPulse, RefreshCw, ScanSearch, ShieldCheck, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import type { HealthIssue, HealthReport } from '@/types'
import { post } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { confirmAction } from '@/store/confirm'
import { useAppState } from '@/features/use-app-state'
import { usePreview } from '@/features/preview/preview-provider'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { CoverImage } from '@/components/cover-image'

type AuditIssue = {
  key: string
  severity: 'info' | 'warning' | 'error'
  count: number
  detail: string
  samples?: string[]
}

type AuditReport = {
  generatedAt: string
  issues: AuditIssue[]
  warnings?: string[]
}

const AUDIT_LABEL: Record<string, string> = {
  done_item_without_file: '已完成但缺少文件',
  added_inbox_missing_item: '采集箱已入库但条目缺失',
  pending_inbox_has_item: '采集箱待确认但媒体库已有条目',
  added_item_without_download: '媒体库条目没有文件也没有下载任务',
  stale_pending_inbox: '采集箱停留过久',
  done_download_missing_item: '下载完成但条目缺失',
  stale_downloading_task: '下载任务卡住',
  orphan_item_tag: '标签关联失效',
  orphan_collection_item: '合集关联失效',
  orphan_rank_entry: '榜单条目无对应记录',
  orphan_cover_task: '封面任务无对应记录',
}

const ISSUE_LABEL: Record<HealthIssue['issue'], string> = {
  missing: '文件不存在',
  unreadable: '无法读取',
  zero: '0 字节',
  extension: '扩展名异常',
  size_mismatch: '大小不一致',
  unplayable: '无法播放',
  broken: '文件损坏',
  bad_extension: '扩展名错误',
}

const ISSUE_CLASS: Record<HealthIssue['issue'], string> = {
  missing: 'tone-danger',
  unreadable: 'tone-danger',
  zero: 'tone-danger',
  extension: 'tone-warning',
  size_mismatch: 'tone-warning',
  unplayable: 'tone-danger',
  broken: 'tone-danger',
  bad_extension: 'tone-warning',
}

export function HealthPage() {
  const preview = usePreview()
  const state = useAppState(60_000)
  const [report, setReport] = React.useState<HealthReport | null>(null)
  const [busy, setBusy] = React.useState('')
  const [deep, setDeep] = React.useState(false)
  const [czkawka, setCzkawka] = React.useState(false)
  const [audit, setAudit] = React.useState<AuditReport | null>(null)
  const [auditBusy, setAuditBusy] = React.useState(false)

  const runAudit = async () => {
    setAuditBusy(true)
    try {
      const res = await fetch('/api/maintenance/audit', { cache: 'no-store' })
      const data = await res.json() as { ok?: boolean; report?: AuditReport; error?: string }
      if (!res.ok || !data.ok || !data.report) throw new Error(data.error || '数据检查失败')
      setAudit(data.report)
      const count = data.report.issues.filter(issue => issue.count > 0).length
      if (!count) toast.success('数据检查完成，没有发现关联问题')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setAuditBusy(false)
    }
  }

  const scan = async () => {
    setBusy('scan')
    try {
      const r = await post<{ ok: boolean; report?: HealthReport; error?: string }>('/api/health/scan', { deep, czkawka })
      if (!r.ok || !r.report) throw new Error(r.error || '文件检查失败')
      setReport(r.report)
      if (!r.report.issues.length) toast.success('文件检查完成，没有发现问题')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const removeIssue = (token: string) => {
    setReport(prev => prev ? { ...prev, issues: prev.issues.filter(i => i.token !== token) } : prev)
  }

  const recycle = async (issue: HealthIssue) => {
    const ok = await confirmAction({
      title: '移入回收站',
      description: `将「${issue.title || issue.token}」移入回收站？文件会进入回收站，可再恢复。`,
      confirmText: '移入回收站',
    })
    if (!ok) return
    setBusy(`delete-${issue.token}`)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/delete', { tokens: [issue.token] })
      if (!r.ok) throw new Error(r.error || '删除失败')
      removeIssue(issue.token)
      toast.success('已移入回收站')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const refresh = async (issue: HealthIssue) => {
    setBusy(`refresh-${issue.token}`)
    try {
      const r = await post<{ ok: boolean; refreshed?: number; errors?: string[]; error?: string }>('/api/health/refresh', { tokens: [issue.token] })
      if (!r.ok) throw new Error(r.error || '刷新失败')
      if (r.errors?.length) throw new Error(r.errors[0])
      removeIssue(issue.token)
      toast.success('已按实际文件刷新大小/修改时间')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const reveal = async (issue: HealthIssue) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/reveal', { token: issue.token })
      if (!r.ok) throw new Error(r.error || '定位失败')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const openPreview = (issue: HealthIssue) => {
    const row = state.data?.rows?.find(r => r.token === issue.token)
    if (!row) {
      toast.error('媒体库里找不到这一条')
      return
    }
    preview.open(state.data?.rows || [row], issue.token, { source: 'other' })
  }

  const issues = report?.issues || []
  const orphans = report?.orphans || []
  const counts = issues.reduce<Record<string, number>>((acc, i) => {
    acc[i.issue] = (acc[i.issue] || 0) + 1
    return acc
  }, {})

  const importOrphans = async () => {
    setBusy('orphans')
    try {
      const r = await post<{ ok: boolean; added?: number; skipped?: number; error?: string }>('/api/project/import', {})
      if (!r.ok) throw new Error(r.error || '导入失败')
      toast.success(`已导入 ${r.added || 0} 个未登记文件到媒体库`)
      await scan()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-start gap-3 rounded-card border border-border bg-surface px-3.5 py-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-border bg-surface-2 text-primary">
            <HeartPulse className="size-4" />
          </span>
          <div>
            <div className="text-body font-medium">文件检查</div>
            <div className="mt-0.5 text-meta text-subtle">
              检查缺失、0 字节、扩展名异常和大小不一致；深度检查会用 ffprobe 验证视频能否读取。
            </div>
          </div>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <label className="flex items-center gap-1.5 text-meta text-muted">
            <Checkbox checked={deep} onCheckedChange={v => setDeep(v === true)} /> 深度检查（慢）
          </label>
          <label className="flex items-center gap-1.5 text-meta text-muted">
            <Checkbox checked={czkawka} onCheckedChange={v => setCzkawka(v === true)} /> Czkawka 损坏/扩展名
          </label>
          <Button size="sm" onClick={() => void scan()} disabled={busy === 'scan'}>
            {busy === 'scan' ? <RefreshCw className="size-3.5 animate-spin" /> : <ScanSearch className="size-3.5" />}
            {busy === 'scan' ? '检查中…' : '开始检查'}
          </Button>
        </div>
      </div>

      <Card className="p-3">
        <div className="flex flex-wrap items-start gap-3">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-border bg-surface-2 text-primary">
            <ShieldCheck className="size-4" />
          </span>
          <div className="min-w-0 flex-1">
            <div className="text-body font-medium">数据关联检查</div>
            <div className="mt-0.5 text-meta text-subtle">
              检查采集箱、媒体库、下载任务、标签、合集、榜单和封面之间是否能对应上；不会修改数据。
            </div>
          </div>
          <Button size="sm" variant="outline" onClick={() => void runAudit()} disabled={auditBusy}>
            {auditBusy ? <RefreshCw className="size-3.5 animate-spin" /> : <ShieldCheck className="size-3.5" />}
            {auditBusy ? '检查中…' : audit ? '重新检查' : '检查数据关联'}
          </Button>
        </div>
        {audit ? (
          <div className="mt-3 space-y-1.5">
            {audit.issues.filter(issue => issue.count > 0).length === 0 ? (
              <div className="flex items-center gap-2 rounded-lg border border-success-soft-border bg-success-soft px-2.5 py-2 text-meta text-success">
                <ShieldCheck className="size-3.5" /> 未发现数据关联问题 · {audit.generatedAt}
              </div>
            ) : (
              audit.issues.filter(issue => issue.count > 0).map(issue => (
                <div key={issue.key} className="rounded-lg border border-border bg-surface-2/60 px-2.5 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-meta font-medium">{AUDIT_LABEL[issue.key] || issue.key}</span>
                    <span className={`rounded-full border px-1.5 py-0.5 text-meta ${
                      issue.severity === 'error'
                        ? 'border-danger-soft-border text-danger'
                        : 'border-warning-soft-border text-warning'
                    }`}>
                      {issue.count} 条
                    </span>
                  </div>
                  <div className="mt-1 text-meta text-muted">{issue.detail}</div>
                  {issue.samples?.length ? (
                    <div className="mt-1 truncate font-mono text-meta text-subtle" title={issue.samples.join(', ')}>
                      {issue.samples.join(' · ')}
                    </div>
                  ) : null}
                </div>
              ))
            )}
            {audit.warnings?.length ? (
              <div className="text-meta leading-4 text-warning">{audit.warnings.join('；')}</div>
            ) : null}
          </div>
        ) : null}
      </Card>

      {report?.warnings?.length ? (
        <div className="rounded-card border border-warning-soft-border bg-warning-soft px-3.5 py-2.5 text-meta leading-5 text-muted">
          {report.warnings.map((w, i) => <div key={i} className="flex items-start gap-1.5"><CircleAlert className="mt-1 size-3 shrink-0 text-warning" />{w}</div>)}
        </div>
      ) : null}

      {report ? (
        <div className="grid grid-cols-2 gap-2 min-[760px]:grid-cols-5">
          <Stat label="已检查" value={report.checked} />
          <Stat label="发现问题" value={issues.length} tone={issues.length ? 'warning' : 'success'} />
          <Stat label="缺失" value={counts.missing || 0} tone={counts.missing ? 'danger' : undefined} />
          <Stat label="无法播放" value={counts.unplayable || 0} tone={counts.unplayable ? 'danger' : undefined} />
          <Stat label="未登记文件" value={orphans.length} tone={orphans.length ? 'warning' : undefined} />
        </div>
      ) : null}

      {!report ? (
        <Card className="p-10 text-center">
          <HeartPulse className="mx-auto size-7 text-subtle" />
          <div className="mt-2 text-body font-medium">还没有检查结果</div>
          <div className="mt-1 text-meta leading-5 text-subtle">点击「开始检查」，核对媒体库记录和实际文件是否一致。</div>
        </Card>
      ) : issues.length === 0 ? (
        <Card className="p-10 text-center">
          <HeartPulse className="mx-auto size-7 text-success" />
          <div className="mt-2 text-body font-medium">{orphans.length ? '库内文件正常' : '没有发现问题'}</div>
          <div className="mt-1 text-meta text-subtle">
            检查了 {report.checked} 个文件{orphans.length ? `，另有 ${orphans.length} 个未登记文件` : ''}。
          </div>
        </Card>
      ) : (
        <div className="space-y-2">
          {issues.map(issue => (
            <Card key={`${issue.token}-${issue.issue}`} className="p-3">
              <div className="flex gap-2.5">
                <CoverImage token={issue.token} full alt={issue.title || issue.token} fit="contain" className="h-[58px] w-[44px] shrink-0 rounded-md bg-surface-2" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <button type="button" onClick={() => openPreview(issue)} className="min-w-0 truncate text-left text-caption font-medium hover:text-primary">
                      {issue.title || issue.token}
                    </button>
                    <span className={`shrink-0 rounded-full border px-1.5 py-0.5 text-meta ${ISSUE_CLASS[issue.issue]}`}>{ISSUE_LABEL[issue.issue]}</span>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-meta text-subtle" title={issue.filePath}>{issue.filePath || issue.fileName}</div>
                  <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-meta text-muted">
                    <span>{issue.detail}</span>
                    {issue.actualSize > 0 ? <span>实际 {formatBytes(issue.actualSize)}</span> : null}
                    {issue.dbSize > 0 ? <span>记录 {formatBytes(issue.dbSize)}</span> : null}
                  </div>
                  <div className="mt-1.5 flex flex-wrap items-center gap-2">
                    {issue.issue !== 'missing' && issue.issue !== 'unplayable' ? (
                      <button type="button" onClick={() => openPreview(issue)} className="inline-flex items-center gap-1 text-meta text-primary hover:underline"><Eye className="size-3" /> 预览</button>
                    ) : null}
                    <button type="button" onClick={() => void reveal(issue)} className="inline-flex items-center gap-1 text-meta text-subtle hover:text-foreground"><FolderOpen className="size-3" /> 定位</button>
                    {issue.issue === 'size_mismatch' ? (
                      <button type="button" onClick={() => void refresh(issue)} disabled={busy === `refresh-${issue.token}`} className="inline-flex items-center gap-1 text-meta text-primary hover:underline disabled:opacity-50"><RefreshCw className={`size-3 ${busy === `refresh-${issue.token}` ? 'animate-spin' : ''}`} /> 刷新文件信息</button>
                    ) : null}
                    <button type="button" onClick={() => void recycle(issue)} disabled={busy === `delete-${issue.token}`} className="ml-auto inline-flex items-center gap-1 text-meta text-danger hover:underline disabled:opacity-50"><Trash2 className="size-3" /> 移入回收站</button>
                  </div>
                </div>
              </div>
            </Card>
          ))}
        </div>
      )}

      {report && orphans.length > 0 ? (
        <Card className="p-3">
          <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-0 flex-1">
              <div className="text-caption font-medium">未登记文件 {orphans.length} 个</div>
              <div className="mt-0.5 text-meta leading-5 text-subtle">
                这些文件在媒体目录里，但媒体库还没有对应记录；导入后可正常预览、打标签和移入回收站。
              </div>
            </div>
            <Button size="sm" variant="outline" onClick={() => void importOrphans()} disabled={busy === 'orphans'}>
              {busy === 'orphans' ? <RefreshCw className="size-3.5 animate-spin" /> : <FolderOpen className="size-3.5" />}
              全部导入媒体库
            </Button>
          </div>
          <div className="mt-2 max-h-[240px] overflow-auto rounded-lg border border-border">
            {orphans.map(item => (
              <div key={item.path} className="flex items-center gap-2 border-b border-border px-2.5 py-2 text-meta last:border-0">
                <div className="min-w-0 flex-1">
                  <div className="truncate text-meta text-foreground" title={item.name}>{item.name}</div>
                  <div className="mt-0.5 truncate font-mono text-meta text-subtle" title={item.path}>{item.path}</div>
                </div>
                <span className="shrink-0 text-muted">{formatBytes(item.size)}</span>
              </div>
            ))}
          </div>
        </Card>
      ) : null}
    </div>
  )
}

function Stat({ label, value, tone }: { label: string; value: number; tone?: 'success' | 'warning' | 'danger' }) {
  return (
    <div className="rounded-card border border-border bg-surface px-3 py-2">
      <div className="text-meta text-subtle">{label}</div>
      <div className={`mt-0.5 text-title font-semibold tabular-nums ${tone === 'success' ? 'text-success' : tone === 'warning' ? 'text-warning' : tone === 'danger' ? 'text-danger' : ''}`}>{value}</div>
    </div>
  )
}
