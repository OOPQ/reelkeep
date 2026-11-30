import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { BarChart3, Database, Download, ScanSearch, ShieldCheck, Sparkles, Wrench } from 'lucide-react'
import { getJSON } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { useAppState } from '@/features/use-app-state'
import { DedupePage } from '@/features/dedupe/dedupe-page'
import { HealthPage } from '@/features/health/health-page'
import { ToolSettingsCard } from '@/features/tools/tool-status'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { TranscodePanel } from './transcode-panel'

type StorageOverview = {
  generatedAt: string
  disk: { mediaBytes: number; mediaFiles: number; dbBytes: number; totalBytes: number; coverBytes: number; previewBytes: number; snapshotBytes: number; transcodeBackupBytes: number; dbBackupBytes: number }
  library: { total: number; done: number; missing: number; recycled: number; failed: number }
  dedupe: { available: boolean; groups: number; items: number; reclaimableBytes: number; lastScan: string }
  health: { issues: number; orphans: number; orphanBytes: number; missing: number; scannedAt: string }
  transcode: { jobs: number; savedBytes: number; backupJobs: number; backupBytes: number; staleBytes: number }
  backups: { count: number; bytes: number; latest: string }
  audit: { issues: Array<{ key: string; severity: string; count: number; detail: string }>; warnings?: string[] }
  reclaimableBytes: number
}

const TABS = [
  { id: 'overview', label: '概览', icon: Sparkles },
  { id: 'dedupe', label: '查重', icon: ScanSearch },
  { id: 'health', label: '体检 / 审计', icon: ShieldCheck },
  { id: 'transcode', label: '压缩 / 转码', icon: Download },
  { id: 'cleanup', label: '资产清理', icon: BarChart3 },
  { id: 'tools', label: '工具', icon: Wrench },
] as const

export function MaintenancePage() {
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const tab = params.get('tab') || 'overview'
  const { data } = useAppState(15_000)
  const stats = data?.stats
  const overview = useQuery<{ ok: boolean; overview: StorageOverview }>({
    queryKey: ['maintenance-overview'],
    queryFn: () => getJSON('/api/maintenance/overview'),
    enabled: tab === 'overview',
    refetchInterval: tab === 'overview' ? 30_000 : false,
  })
  const storage = overview.data?.overview
  const select = (id: string) => {
    const next = new URLSearchParams(params)
    next.set('tab', id)
    setParams(next, { replace: true })
  }

  return (
    <div className={tab === 'transcode' ? 'flex h-full min-h-0 flex-col overflow-hidden' : 'min-h-full'}>
      <div className="sticky top-0 z-20 shrink-0 border-b border-[color:var(--border)] bg-[color:var(--background)]/92 px-4 py-2 backdrop-blur">
        <div className="flex flex-wrap items-center gap-1.5">
          {TABS.map(item => {
            const Icon = item.icon
            return (
              <Button key={item.id} size="sm" variant={tab === item.id ? 'outline' : 'ghost'} className="h-7 px-2.5 text-[9.5px]" onClick={() => select(item.id)}>
                <Icon className="size-3.5" /> {item.label}
              </Button>
            )
          })}
        </div>
      </div>

      {tab === 'overview' ? (
        <div className="space-y-3 p-4">
          <Card className="overflow-hidden p-0">
            <div className="grid gap-4 bg-[linear-gradient(120deg,color-mix(in_srgb,var(--primary)_12%,transparent),transparent)] p-4 min-[900px]:grid-cols-[1.2fr_1fr]">
              <div>
                <div className="text-[9px] tracking-[.9px] text-[color:var(--subtle)]">STORAGE GOVERNANCE</div>
                <div className="mt-1 flex items-baseline gap-2">
                  <span className="text-[30px] font-semibold tracking-[-1px] tabular-nums">{formatBytes(storage?.reclaimableBytes || 0)}</span>
                  <span className="text-[10px] text-[color:var(--muted)]">可释放空间</span>
                </div>
                <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[9.5px] text-[color:var(--subtle)]">
                  <span>重复 {formatBytes(storage?.dedupe.reclaimableBytes || 0)}</span>
                  <span>孤儿 {formatBytes(storage?.health.orphanBytes || 0)}</span>
                  <span>旧转码备份 {formatBytes(storage?.transcode.staleBytes || 0)}</span>
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  <Button size="sm" onClick={() => select('dedupe')}><ScanSearch className="size-3.5" /> 去查重</Button>
                  <Button size="sm" variant="outline" onClick={() => select('health')}><ShieldCheck className="size-3.5" /> 去体检</Button>
                  <Button size="sm" variant="outline" onClick={() => select('transcode')}><Download className="size-3.5" /> 清理旧备份</Button>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2 self-center">
                <MiniStat label="媒体占用" value={formatBytes(storage?.disk.mediaBytes || 0)} />
                <MiniStat label="缓存 / 快照" value={formatBytes((storage?.disk.coverBytes || 0) + (storage?.disk.previewBytes || 0) + (storage?.disk.snapshotBytes || 0))} />
                <MiniStat label="数据库" value={formatBytes(storage?.disk.dbBytes || 0)} />
                <MiniStat label="备份占用" value={formatBytes((storage?.disk.dbBackupBytes || 0) + (storage?.disk.transcodeBackupBytes || 0))} />
              </div>
            </div>
          </Card>

          <div className="grid grid-cols-2 gap-2 min-[900px]:grid-cols-4">
            <Stat label="媒体文件" value={String(storage?.library.done ?? stats?.done ?? 0)} />
            <Stat label="库内条目" value={String(storage?.library.total ?? stats?.total ?? 0)} />
            <Stat label="缺失文件" value={String(storage?.library.missing ?? stats?.missing ?? 0)} tone={storage?.library.missing ? 'bad' : 'ok'} />
            <Stat label="回收站" value={String(storage?.library.recycled ?? stats?.recycled ?? 0)} tone={storage?.library.recycled ? 'warn' : 'ok'} />
          </div>

          <div className="grid gap-3 min-[900px]:grid-cols-2">
            <GovernanceCard
              icon={ScanSearch}
              title="查重"
              value={storage?.dedupe.groups ? `${storage.dedupe.groups} 组` : '暂无重复'}
              detail={storage?.dedupe.reclaimableBytes ? `可释放 ${formatBytes(storage.dedupe.reclaimableBytes)}` : storage?.dedupe.lastScan ? `上次 ${storage.dedupe.lastScan}` : '尚未扫描'}
              action="查看查重"
              onAction={() => select('dedupe')}
            />
            <GovernanceCard
              icon={ShieldCheck}
              title="体检 / 审计"
              value={storage?.health.issues ? `${storage.health.issues} 个问题` : '未发现问题'}
              detail={`${storage?.health.orphans || 0} 个未入台账文件${storage?.health.scannedAt ? ` · ${storage.health.scannedAt}` : ' · 尚未体检'}`}
              action="查看体检"
              onAction={() => select('health')}
            />
            <GovernanceCard
              icon={Download}
              title="压缩 / 转码"
              value={storage?.transcode.savedBytes ? `已节省 ${formatBytes(storage.transcode.savedBytes)}` : '暂无节省'}
              detail={`${storage?.transcode.jobs || 0} 个任务 · 备份 ${formatBytes(storage?.transcode.backupBytes || 0)}`}
              action="查看压缩"
              onAction={() => select('transcode')}
            />
            <GovernanceCard
              icon={Database}
              title="数据库备份"
              value={`${storage?.backups.count || 0} 份`}
              detail={storage?.backups.latest ? `最近 ${storage.backups.latest} · ${formatBytes(storage.backups.bytes)}` : '还没有备份'}
              action="管理备份"
              onAction={() => navigate('/settings')}
            />
          </div>

          <Card className="p-4">
            <div className="text-[11.5px] font-medium">最近任务</div>
            <div className="mt-2 text-[9.5px] text-[color:var(--subtle)]">
              下载 {data?.download?.running ? '进行中' : '空闲'} · 抓取 {data?.job?.running ? '进行中' : '空闲'} · 转码任务在「压缩 / 转码」中查看
            </div>
            {overview.isError ? <div className="mt-2 text-[9px] text-[color:var(--danger)]">存储概览读取失败，可稍后重试。</div> : null}
          </Card>
        </div>
      ) : null}
      {tab === 'dedupe' ? <DedupePage /> : null}
      {tab === 'health' ? <HealthPage /> : null}
      {tab === 'transcode' ? <TranscodePanel /> : null}
      {tab === 'cleanup' ? (
        <div className="space-y-3 p-4">
          <Card className="p-4">
            <div className="text-[12px] font-medium">资产清理</div>
            <div className="mt-1 text-[9.5px] leading-5 text-[color:var(--subtle)]">
              封面和动态预览都有自动失效/清理策略；旧转码备份位于项目 cache/transcode-backups，建议确认后手动删除。
            </div>
            <div className="mt-3 text-[9.5px] text-[color:var(--muted)]">
              媒体服务：{data?.media?.base || '—'}
            </div>
          </Card>
          <Card className="p-4">
            <div className="text-[11.5px] font-medium">媒体健康</div>
            <div className="mt-2 flex gap-2">
              <Button size="sm" variant="outline" onClick={() => select('health')}>查看缺失/损坏</Button>
              <Button size="sm" variant="outline" onClick={() => select('tools')}>检查 FFmpeg</Button>
            </div>
          </Card>
        </div>
      ) : null}
      {tab === 'tools' ? <div className="p-4"><ToolSettingsCard /></div> : null}
    </div>
  )
}

function Stat({ label, value, tone }: { label: string; value: string; tone?: 'ok' | 'warn' | 'bad' }) {
  return (
    <Card className="p-3">
      <div className="text-[9px] text-[color:var(--subtle)]">{label}</div>
      <div className={`mt-1 text-[17px] font-semibold tabular-nums ${tone === 'bad' ? 'text-[color:var(--danger)]' : tone === 'warn' ? 'text-[color:var(--warning)]' : tone === 'ok' ? 'text-[color:var(--success)]' : ''}`}>{value}</div>
    </Card>
  )
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)]/70 px-2.5 py-2">
      <div className="text-[8.5px] text-[color:var(--subtle)]">{label}</div>
      <div className="mt-0.5 truncate text-[11px] font-medium tabular-nums">{value}</div>
    </div>
  )
}

function GovernanceCard({
  icon: Icon,
  title,
  value,
  detail,
  action,
  onAction,
}: {
  icon: typeof ScanSearch
  title: string
  value: string
  detail: string
  action: string
  onAction: () => void
}) {
  return (
    <Card className="p-4">
      <div className="flex items-center gap-2">
        <Icon className="size-3.5 text-[color:var(--primary-2)]" />
        <span className="text-[11.5px] font-medium">{title}</span>
        <Button size="sm" variant="ghost" className="ml-auto h-6 px-1.5 text-[9px]" onClick={onAction}>{action} →</Button>
      </div>
      <div className="mt-2 text-[15px] font-semibold tabular-nums">{value}</div>
      <div className="mt-1 truncate text-[9px] text-[color:var(--subtle)]" title={detail}>{detail}</div>
    </Card>
  )
}
