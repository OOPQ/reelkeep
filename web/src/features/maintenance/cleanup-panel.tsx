import * as React from 'react'
import { AlertTriangle, Clock3, Image, RotateCcw, Trash2 } from 'lucide-react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { confirmAction } from '@/store/confirm'
import { useAppState } from '@/features/use-app-state'
import { Card } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { ActionRow } from '@/components/layout/panel'

type InvalidFile = { token: string; title: string; path: string; reason: string }

export function CleanupPanel() {
  const [busy, setBusy] = React.useState<string | null>(null)
  const [invalidOpen, setInvalidOpen] = React.useState(false)
  const qc = useQueryClient()
  const { data, refetch } = useAppState(30_000)
  const invalidQuery = useQuery<{ ok: boolean; count: number; items: InvalidFile[] }>({
    queryKey: ['invalid-files'],
    queryFn: async () => {
      const response = await fetch('/api/invalid-files', { cache: 'no-store' })
      if (!response.ok) throw new Error('读取无效文件失败')
      return response.json()
    },
    staleTime: 30_000,
  })
  const invalidItems = invalidQuery.data?.items || []

  const run = async (key: string, fn: () => Promise<unknown>, message: string) => {
    setBusy(key)
    try {
      await fn()
      await qc.invalidateQueries({ queryKey: ['maintenance-overview'] })
      toast.success(message)
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const repairCovers = async () => {
    if (!(await confirmAction({
      title: '修复缺失封面',
      description: '会分批抓取详情页并补封面（每次最多 100 条，直到没有进展）；需要联网，可能耗时几分钟。',
      confirmText: '开始修复',
    }))) return
    void run('covers', async () => {
      // 单次后端最多 100 条，循环分批直到补完或没有进展。
      for (let i = 0; i < 50; i++) {
        const result = await post<{ ok: boolean; error?: string; fixed?: number; scanned?: number }>('/api/covers/repair', { limit: 100 })
        if (!result.ok) throw new Error(result.error || '封面修复失败')
        if ((result.fixed || 0) === 0 || (result.scanned || 0) < 100) break
      }
    }, '封面修复完成')
  }

  const missingMediaInfo = (data?.rows || []).filter(row =>
    row.status === 'done' && row.file_name && (!row.seconds || !row.res),
  ).length

  const fillMediaInfo = async () => {
    if (!(await confirmAction({
      title: '补全视频信息',
      description: '用 ffprobe 分批读取本地视频的时长和分辨率；只更新缺失字段，不修改文件。视频较多时可能需要几分钟。',
      confirmText: '开始补全',
    }))) return
    void run('probe', async () => {
      for (let i = 0; i < 50; i++) {
        const result = await post<{
          ok: boolean
          error?: string
          available?: boolean
          updated?: number
          failed?: number
          remaining?: number
        }>('/api/maintenance/probe-media', { limit: 20 })
        if (!result.ok) throw new Error(result.error || '补全失败')
        if (!result.available) throw new Error('未找到视频工具 ffprobe，请先在「视频工具」检查 FFmpeg')
        if (!result.updated) break
        if (!result.remaining) break
      }
      await refetch()
    }, '媒体信息补全完成')
  }

  const repairParts = async () => {
    if (!(await confirmAction({ title: '整理 .part', description: '把已完成但仍残留 .part 后缀的文件改名。', confirmText: '整理' }))) return
    void run('parts', () => post('/api/download/repair', {}), '已整理 .part')
  }

  const resetDownload = async () => {
    if (!(await confirmAction({
      title: '解除下载占用',
      description: '会结束残留的下载进程并解除「已有任务在跑」状态。',
      confirmText: '解除',
      danger: true,
    }))) return
    void run('reset', () => post('/api/download/reset', {}), '已解除下载占用')
  }

  const clearCache = async () => {
    if (!(await confirmAction({
      title: '清理封面缓存',
      description: '只删除本地封面/缩略图缓存，不删除视频；下次打开会重新生成或回源。',
      confirmText: '清理',
      danger: true,
    }))) return
    void run('cache', () => post('/api/cache/clear', {}), '封面缓存已清理')
  }

  const revealInvalid = async (token: string) => {
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/reveal', { token })
      if (!result.ok) throw new Error(result.error || '打开失败')
    } catch (error) {
      toast.error((error as Error).message)
    }
  }

  return (
    <Card className="p-4">
      <div className="divide-y divide-border">
        <ActionRow
          title="修复缺失封面"
          description={`当前缺失 ${data?.stats?.coverMissing || 0} 条，将分批全部修复`}
          onAction={() => void repairCovers()}
          busy={busy === 'covers'}
          icon={Image}
          actionLabel="开始修复"
        />
        <ActionRow
          title="补全视频信息"
          description={missingMediaInfo ? `当前 ${missingMediaInfo} 条缺少时长或分辨率，用视频工具读取补全` : '当前没有缺少时长或分辨率的本地视频'}
          onAction={() => void fillMediaInfo()}
          busy={busy === 'probe'}
          icon={Clock3}
          actionLabel="开始补全"
        />
        <ActionRow
          title="整理 .part"
          description="把已完成但仍残留 .part 后缀的文件改名"
          onAction={() => void repairParts()}
          busy={busy === 'parts'}
          icon={RotateCcw}
          actionLabel="整理"
        />
        <ActionRow
          title="清理封面缓存"
          description="删除本地封面/缩略图缓存，不删除视频"
          onAction={() => void clearCache()}
          busy={busy === 'cache'}
          icon={Trash2}
          actionLabel="清理"
        />
        <ActionRow
          title="解除下载占用"
          description="结束残留进程，解除「已有任务在跑」"
          onAction={() => void resetDownload()}
          busy={busy === 'reset'}
          icon={AlertTriangle}
          danger
          actionLabel="解除"
        />
        <ActionRow
          title="无效视频文件"
          description={invalidQuery.isLoading ? '正在统计…' : `共 ${invalidQuery.data?.count ?? 0} 个，点击查看列表`}
          onAction={() => setInvalidOpen(true)}
          icon={AlertTriangle}
          actionLabel="查看"
        />
      </div>

      <Dialog open={invalidOpen} onOpenChange={setInvalidOpen}>
        <DialogContent
          title="无效视频文件"
          description="这些条目的本地文件已丢失、为空或路径异常；可打开所在位置排查。"
          size="lg"
        >
          <div className="max-h-[60vh] overflow-auto p-3">
            {invalidItems.length ? invalidItems.map(item => (
              <div key={item.token} className="flex items-center gap-3 border-b border-border py-2 text-meta last:border-b-0">
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{item.title || item.token}</div>
                  <div className="truncate text-meta text-subtle" title={item.path}>{item.path}</div>
                </div>
                <Badge tone="danger">{item.reason}</Badge>
                <Button size="sm" variant="outline" onClick={() => void revealInvalid(item.token)}>打开位置</Button>
              </div>
            )) : (
              <div className="p-6 text-center text-meta text-subtle">没有无效文件</div>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
