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
  added_inbox_missing_item: '待入库已入库但条目缺失',
  stale_pending_inbox: '待入库停留过久',
  done_download_missing_item: '下载完成但条目缺失',
  stale_downloading_task: '下载任务卡住',
  orphan_item_tag: '标签关联失效',
  orphan_collection_item: '合集关联失效',
  orphan_rank_entry: '榜单条目孤立',
  orphan_cover_task: '封面任务孤立',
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
  missing: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
  unreadable: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
  zero: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
  extension: 'border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] text-[color:var(--warning)]',
  size_mismatch: 'border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] text-[color:var(--warning)]',
  unplayable: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
  broken: 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--danger)_8%,transparent)] text-[color:var(--danger)]',
  bad_extension: 'border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] text-[color:var(--warning)]',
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
      if (!res.ok || !data.ok || !data.report) throw new Error(data.error || '维护审计失败')
      setAudit(data.report)
      const count = data.report.issues.filter(issue => issue.count > 0).length
      if (!count) toast.success('维护审计完成，没有发现跨表问题')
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
      if (!r.ok || !r.report) throw new Error(r.error || '体检失败')
      setReport(r.report)
      if (!r.report.issues.length) toast.success('体检完成，没有发现问题')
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
      toast.error('台账里找不到这一条')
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
      toast.success(`已导入 ${r.added || 0} 个孤立文件到台账`)
      await scan()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="space-y-3 p-4">
      <div className="flex flex-wrap items-start gap-3 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]">
            <HeartPulse className="size-4" />
          </span>
          <div>
            <div className="text-[12px] font-medium">媒体体检</div>
            <div className="mt-0.5 text-[9.5px] text-[color:var(--subtle)]">
              检查缺失文件、0 字节、异常扩展名、大小不一致；深度检测会调用 ffprobe 验证视频流。
            </div>
          </div>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <label className="flex items-center gap-1.5 text-[9.5px] text-[color:var(--muted)]">
            <Checkbox checked={deep} onCheckedChange={v => setDeep(v === true)} /> 深度检测（慢）
          </label>
          <label className="flex items-center gap-1.5 text-[9.5px] text-[color:var(--muted)]">
            <Checkbox checked={czkawka} onCheckedChange={v => setCzkawka(v === true)} /> Czkawka 损坏/扩展名
          </label>
          <Button size="sm" onClick={() => void scan()} disabled={busy === 'scan'}>
            {busy === 'scan' ? <RefreshCw className="size-3.5 animate-spin" /> : <ScanSearch className="size-3.5" />}
            {busy === 'scan' ? '体检中…' : '开始体检'}
          </Button>
        </div>
      </div>

      <Card className="p-3">
        <div className="flex flex-wrap items-start gap-3">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]">
            <ShieldCheck className="size-4" />
          </span>
          <div className="min-w-0 flex-1">
            <div className="text-[12px] font-medium">数据维护审计</div>
            <div className="mt-0.5 text-[9.5px] text-[color:var(--subtle)]">
              检查待入库、下载、标签、合集、榜单和封面之间的跨表关联；不会修改数据。
            </div>
          </div>
          <Button size="sm" variant="outline" onClick={() => void runAudit()} disabled={auditBusy}>
            {auditBusy ? <RefreshCw className="size-3.5 animate-spin" /> : <ShieldCheck className="size-3.5" />}
            {auditBusy ? '审计中…' : audit ? '重新审计' : '运行审计'}
          </Button>
        </div>
        {audit ? (
          <div className="mt-3 space-y-1.5">
            {audit.issues.filter(issue => issue.count > 0).length === 0 ? (
              <div className="flex items-center gap-2 rounded-lg border border-[color:color-mix(in_srgb,var(--success)_28%,var(--border))] bg-[color:color-mix(in_srgb,var(--success)_6%,transparent)] px-2.5 py-2 text-[10px] text-[color:var(--success)]">
                <ShieldCheck className="size-3.5" /> 未发现跨表关联问题 · {audit.generatedAt}
              </div>
            ) : (
              audit.issues.filter(issue => issue.count > 0).map(issue => (
                <div key={issue.key} className="rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)]/60 px-2.5 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[10.5px] font-medium">{AUDIT_LABEL[issue.key] || issue.key}</span>
                    <span className={`rounded-full border px-1.5 py-0.5 text-[8px] ${
                      issue.severity === 'error'
                        ? 'border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] text-[color:var(--danger)]'
                        : 'border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] text-[color:var(--warning)]'
                    }`}>
                      {issue.count} 条
                    </span>
                  </div>
                  <div className="mt-1 text-[9px] text-[color:var(--muted)]">{issue.detail}</div>
                  {issue.samples?.length ? (
                    <div className="mt-1 truncate font-mono text-[8.5px] text-[color:var(--subtle)]" title={issue.samples.join(', ')}>
                      {issue.samples.join(' · ')}
                    </div>
                  ) : null}
                </div>
              ))
            )}
            {audit.warnings?.length ? (
              <div className="text-[9px] leading-4 text-[color:var(--warning)]">{audit.warnings.join('；')}</div>
            ) : null}
          </div>
        ) : null}
      </Card>

      {report?.warnings?.length ? (
        <div className="rounded-[var(--radius-card)] border border-[color:color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color:color-mix(in_srgb,var(--warning)_8%,transparent)] px-3.5 py-2.5 text-[10px] leading-5 text-[color:var(--muted)]">
          {report.warnings.map((w, i) => <div key={i} className="flex items-start gap-1.5"><CircleAlert className="mt-1 size-3 shrink-0 text-[color:var(--warning)]" />{w}</div>)}
        </div>
      ) : null}

      {report ? (
        <div className="grid grid-cols-2 gap-2 min-[760px]:grid-cols-5">
          <Stat label="已检查" value={report.checked} />
          <Stat label="发现问题" value={issues.length} tone={issues.length ? 'warning' : 'success'} />
          <Stat label="缺失" value={counts.missing || 0} tone={counts.missing ? 'danger' : undefined} />
          <Stat label="无法播放" value={counts.unplayable || 0} tone={counts.unplayable ? 'danger' : undefined} />
          <Stat label="孤立文件" value={orphans.length} tone={orphans.length ? 'warning' : undefined} />
        </div>
      ) : null}

      {!report ? (
        <Card className="p-10 text-center">
          <HeartPulse className="mx-auto size-7 text-[color:var(--subtle)]" />
          <div className="mt-2 text-[12px] font-medium">还没有体检结果</div>
          <div className="mt-1 text-[10px] leading-5 text-[color:var(--subtle)]">点击「开始体检」检查台账和实际文件是否一致。</div>
        </Card>
      ) : issues.length === 0 ? (
        <Card className="p-10 text-center">
          <HeartPulse className="mx-auto size-7 text-[color:var(--success)]" />
          <div className="mt-2 text-[12px] font-medium">{orphans.length ? '台账内文件正常' : '没有发现问题'}</div>
          <div className="mt-1 text-[10px] text-[color:var(--subtle)]">
            检查了 {report.checked} 个文件{orphans.length ? `，另有 ${orphans.length} 个未入台账文件` : ''}。
          </div>
        </Card>
      ) : (
        <div className="space-y-2">
          {issues.map(issue => (
            <Card key={`${issue.token}-${issue.issue}`} className="p-3">
              <div className="flex gap-2.5">
                <CoverImage token={issue.token} full alt={issue.title || issue.token} className="h-[58px] w-[44px] shrink-0 rounded-md" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <button type="button" onClick={() => openPreview(issue)} className="min-w-0 truncate text-left text-[11px] font-medium hover:text-[color:var(--primary-2)]">
                      {issue.title || issue.token}
                    </button>
                    <span className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[8px] ${ISSUE_CLASS[issue.issue]}`}>{ISSUE_LABEL[issue.issue]}</span>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[9px] text-[color:var(--subtle)]" title={issue.filePath}>{issue.filePath || issue.fileName}</div>
                  <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[9px] text-[color:var(--muted)]">
                    <span>{issue.detail}</span>
                    {issue.actualSize > 0 ? <span>实际 {formatBytes(issue.actualSize)}</span> : null}
                    {issue.dbSize > 0 ? <span>台账 {formatBytes(issue.dbSize)}</span> : null}
                  </div>
                  <div className="mt-1.5 flex flex-wrap items-center gap-2">
                    {issue.issue !== 'missing' && issue.issue !== 'unplayable' ? (
                      <button type="button" onClick={() => openPreview(issue)} className="inline-flex items-center gap-1 text-[9px] text-[color:var(--primary-2)] hover:underline"><Eye className="size-3" /> 预览</button>
                    ) : null}
                    <button type="button" onClick={() => void reveal(issue)} className="inline-flex items-center gap-1 text-[9px] text-[color:var(--subtle)] hover:text-[color:var(--foreground)]"><FolderOpen className="size-3" /> 定位</button>
                    {issue.issue === 'size_mismatch' ? (
                      <button type="button" onClick={() => void refresh(issue)} disabled={busy === `refresh-${issue.token}`} className="inline-flex items-center gap-1 text-[9px] text-[color:var(--primary-2)] hover:underline disabled:opacity-50"><RefreshCw className={`size-3 ${busy === `refresh-${issue.token}` ? 'animate-spin' : ''}`} /> 刷新文件信息</button>
                    ) : null}
                    <button type="button" onClick={() => void recycle(issue)} disabled={busy === `delete-${issue.token}`} className="ml-auto inline-flex items-center gap-1 text-[9px] text-[color:var(--danger)] hover:underline disabled:opacity-50"><Trash2 className="size-3" /> 移入回收站</button>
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
              <div className="text-[11px] font-medium">未入台账文件 {orphans.length} 个</div>
              <div className="mt-0.5 text-[9px] leading-5 text-[color:var(--subtle)]">
                这些文件在媒体目录里，但台账没有对应行；导入后可正常预览、打标签和移入回收站。
              </div>
            </div>
            <Button size="sm" variant="outline" onClick={() => void importOrphans()} disabled={busy === 'orphans'}>
              {busy === 'orphans' ? <RefreshCw className="size-3.5 animate-spin" /> : <FolderOpen className="size-3.5" />}
              导入全部到台账
            </Button>
          </div>
          <div className="mt-2 max-h-[240px] overflow-auto rounded-lg border border-[color:var(--border)]">
            {orphans.map(item => (
              <div key={item.path} className="flex items-center gap-2 border-b border-[color:var(--border)] px-2.5 py-2 text-[9px] last:border-0">
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[10px] text-[color:var(--foreground)]" title={item.name}>{item.name}</div>
                  <div className="mt-0.5 truncate font-mono text-[8.5px] text-[color:var(--subtle)]" title={item.path}>{item.path}</div>
                </div>
                <span className="shrink-0 text-[color:var(--muted)]">{formatBytes(item.size)}</span>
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
    <div className="rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2">
      <div className="text-[9px] text-[color:var(--subtle)]">{label}</div>
      <div className={`mt-0.5 text-[18px] font-semibold tabular-nums ${tone === 'success' ? 'text-[color:var(--success)]' : tone === 'warning' ? 'text-[color:var(--warning)]' : tone === 'danger' ? 'text-[color:var(--danger)]' : ''}`}>{value}</div>
    </div>
  )
}
