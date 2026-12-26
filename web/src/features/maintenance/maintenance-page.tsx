import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Activity, Download, FolderOpen, ScanSearch, ShieldCheck, Sparkles, Wrench } from 'lucide-react'
import { getJSON } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { useAppState } from '@/features/use-app-state'
import { DedupePage } from '@/features/dedupe/dedupe-page'
import { HealthPage } from '@/features/health/health-page'
import { ToolSettingsCard } from '@/features/tools/tool-status'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SegmentedControl } from '@/components/layout/toolbar'
import { InfoTile, StatGrid, StatTile } from '@/components/layout/panel'
import { TranscodePanel } from './transcode-panel'
import { CleanupPanel } from './cleanup-panel'
import { LayoutPanel } from './layout-panel'

type StorageOverview = {
  generatedAt: string
  disk: { mediaBytes: number; mediaFiles: number; dbBytes: number; walBytes: number; totalBytes: number; coverBytes: number; thumbBytes: number; previewBytes: number; snapshotBytes: number; transcodeBackupBytes: number; transcodeStagingBytes: number; dbBackupBytes: number }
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
  { id: 'dedupe', label: '重复文件', icon: ScanSearch },
  { id: 'health', label: '检查与清理', icon: ShieldCheck },
  { id: 'transcode', label: '压缩视频', icon: Download },
  { id: 'tools', label: '视频工具', icon: Wrench },
] as const

type TabId = (typeof TABS)[number]['id']

export function MaintenancePage() {
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const rawTab = params.get('tab') === 'cleanup' ? 'health' : params.get('tab') || 'overview'
  const tab: TabId = TABS.some(item => item.id === rawTab) ? (rawTab as TabId) : 'overview'
  const { data } = useAppState(15_000)
  const stats = data?.stats
  const overview = useQuery<{ ok: boolean; overview: StorageOverview }>({
    queryKey: ['maintenance-overview'],
    queryFn: () => getJSON('/api/maintenance/overview'),
    enabled: tab === 'overview',
    refetchInterval: tab === 'overview' ? 30_000 : false,
  })
  const storage = overview.data?.overview
  const bytesText = (value?: number) => (value && value > 0 ? formatBytes(value) : '0 B')

  const select = (id: string) => {
    const next = new URLSearchParams(params)
    next.set('tab', id)
    setParams(next, { replace: true })
  }

  return (
    <Page>
      <PageHeader
        title="维护中心"
        actions={
          <Button size="sm" variant="ghost" onClick={() => navigate('/diagnostics')}>
            <Activity className="size-3.5" /> 诊断
          </Button>
        }
      />

      <PageToolbar>
        <SegmentedControl
          value={tab}
          items={TABS.map(item => ({ value: item.id, label: item.label, icon: item.icon }))}
          onChange={value => select(value)}
          ariaLabel="维护分区"
        />
      </PageToolbar>

      <PageBody scroll={tab !== 'transcode'} className={tab === 'transcode' ? 'flex min-h-0 flex-col overflow-hidden px-0 pb-0' : undefined}>
        {tab === 'overview' ? (
          <div className="space-y-3">
            <Card className="overflow-hidden p-0">
              <div className="grid gap-4 bg-[linear-gradient(120deg,var(--primary-soft),transparent)] p-4 min-[900px]:grid-cols-[1.2fr_1fr]">
                <div>
                  <div className="flex items-baseline gap-2">
                    <span className="text-display tracking-[-1px] tabular-nums">{bytesText(storage?.reclaimableBytes)}</span>
                    <span className="text-meta text-muted">预计可清理空间</span>
                  </div>
                  <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-meta text-subtle">
                    <span>重复文件 {bytesText(storage?.dedupe.reclaimableBytes)}</span>
                    <span>未登记文件 {bytesText(storage?.health.orphanBytes)}</span>
                    <span>旧压缩备份 {bytesText(storage?.transcode.staleBytes)}</span>
                  </div>
                  <div className="mt-3 flex flex-wrap gap-1.5">
                    <Button size="sm" onClick={() => select('dedupe')}><ScanSearch className="size-3.5" /> 查看重复文件</Button>
                    <Button size="sm" variant="outline" onClick={() => select('health')}><ShieldCheck className="size-3.5" /> 检查文件</Button>
                    <Button size="sm" variant="outline" onClick={() => select('transcode')}><Download className="size-3.5" /> 清理旧压缩备份</Button>
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-2 self-center">
                  <InfoTile label="总占用" value={bytesText(storage?.disk.totalBytes)} />
                  <InfoTile label="视频文件" value={bytesText(storage?.disk.mediaBytes)} />
                  <InfoTile label="缓存与预览" value={bytesText((storage?.disk.coverBytes || 0) + (storage?.disk.thumbBytes || 0) + (storage?.disk.previewBytes || 0) + (storage?.disk.snapshotBytes || 0) + (storage?.disk.transcodeStagingBytes || 0))} />
                  <InfoTile label="数据库" value={bytesText((storage?.disk.dbBytes || 0) + (storage?.disk.walBytes || 0))} />
                  <InfoTile label="备份" value={bytesText((storage?.disk.dbBackupBytes || 0) + (storage?.disk.transcodeBackupBytes || 0))} />
                </div>
              </div>
            </Card>

            <StatGrid>
              <StatTile label="媒体文件" value={String(storage?.library.done ?? stats?.done ?? 0)} />
              <StatTile label="库内条目" value={String(storage?.library.total ?? stats?.total ?? 0)} />
              <StatTile label="缺失文件" value={String(storage?.library.missing ?? stats?.missing ?? 0)} tone={storage?.library.missing ? 'danger' : 'default'} />
              <StatTile label="回收站" value={String(storage?.library.recycled ?? stats?.recycled ?? 0)} tone={storage?.library.recycled ? 'warning' : 'default'} />
            </StatGrid>

            <div className="grid gap-3 min-[900px]:grid-cols-2">
              <Card className="p-4">
                <div className="flex items-center gap-2 text-title-sm"><FolderOpen className="size-3.5 text-primary" /> 视频与缓存</div>
                <div className="mt-2 text-meta leading-5 text-subtle">
                  封面、预览和缩略图会自动缓存；旧压缩备份会保留 7 天，可在「压缩视频」里清理。
                </div>
                <div className="mt-2 truncate text-meta text-muted" title={data?.media?.base || ''}>
                  视频地址：{data?.media?.base || '—'}
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  <Button size="sm" variant="outline" onClick={() => select('health')}>检查缺失或损坏</Button>
                  <Button size="sm" variant="outline" onClick={() => select('tools')}>检查视频工具</Button>
                </div>
              </Card>
              <Card className="p-4">
                <div className="text-title-sm">最近任务</div>
                <div className="mt-2 text-meta text-subtle">
                  下载 {data?.download?.running ? '进行中' : '空闲'} · 获取 {data?.job?.running ? '进行中' : '空闲'} · 压缩任务在「压缩视频」中查看
                </div>
                {overview.isError ? <div className="mt-2 text-meta text-danger">存储概览读取失败，可稍后重试。</div> : null}
              </Card>
            </div>
          </div>
        ) : null}
        {tab === 'dedupe' ? <DedupePage /> : null}
        {tab === 'health' ? (
          <div className="space-y-3">
            <LayoutPanel />
            <CleanupPanel />
            <HealthPage />
          </div>
        ) : null}
        {tab === 'transcode' ? <TranscodePanel /> : null}
        {tab === 'tools' ? <ToolSettingsCard /> : null}
      </PageBody>
    </Page>
  )
}
