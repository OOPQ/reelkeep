import * as React from 'react'
import { CheckCircle2, Loader2, TestTube2, XCircle } from 'lucide-react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import type { ChartProbeResult, PlatformInfo } from './types'

type CustomDraft = { name: string; provider: string; period: string; url: string }

export function ChartAddDialog({
  open,
  onOpenChange,
  addMode,
  onAddMode,
  catalogQuery,
  onCatalogQuery,
  platforms,
  platformBusy,
  onLoadMore,
  onInstall,
  custom,
  onCustom,
  probe,
  probing,
  onProbe,
  onCreate,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  addMode: 'platform' | 'custom'
  onAddMode: (mode: 'platform' | 'custom') => void
  catalogQuery: string
  onCatalogQuery: (value: string) => void
  platforms: { isLoading?: boolean; data?: { platforms: PlatformInfo[]; total: number } }
  platformBusy: string
  onLoadMore: () => void
  onInstall: (platform: PlatformInfo) => void
  custom: CustomDraft
  onCustom: React.Dispatch<React.SetStateAction<CustomDraft>>
  probe: ChartProbeResult | null
  probing: boolean
  onProbe: () => void
  onCreate: () => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="添加榜单"
        description="从支持榜单的平台直接引入，或添加自定义榜单 URL。"
        size="md"
      >
        <div className="space-y-3 p-4">
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant={addMode === 'platform' ? 'outline' : 'ghost'} onClick={() => onAddMode('platform')}>从平台添加</Button>
            <Button size="sm" variant={addMode === 'custom' ? 'outline' : 'ghost'} onClick={() => onAddMode('custom')}>自定义榜单</Button>
          </div>

          {addMode === 'platform' ? (
            <>
              <Input
                value={catalogQuery}
                onChange={e => onCatalogQuery(e.target.value)}
                placeholder="搜索支持榜单的平台，如 YouTube、Bilibili、动画"
                autoFocus
                className="h-8"
              />
              <div className="max-h-[340px] overflow-auto rounded-lg border border-border">
                {platforms.isLoading ? (
                  <div className="p-4 text-meta text-subtle">加载平台…</div>
                ) : (platforms.data?.platforms || []).length === 0 ? (
                  <div className="p-6 text-center text-meta text-subtle">没有匹配的榜单平台</div>
                ) : (
                  <>
                    {(platforms.data?.platforms || []).map(p => (
                      <div key={p.id} className="flex items-center gap-2 border-b border-border px-3 py-2 last:border-b-0">
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1">
                            {p.featured ? <Badge tone="new">推荐</Badge> : null}
                            <span className="truncate text-caption">{p.name}</span>
                            {p.installed ? <Badge tone="ok">已添加</Badge> : null}
                            {p.auth === 'required' ? <Badge tone="bad">需登录</Badge> : null}
                          </div>
                          <div className="truncate text-meta text-subtle">
                            默认 {p.defaultCharts?.length || 0} 个榜单
                            {p.chartCount ? ` · 当前 ${p.chartCount} 个` : ''}
                          </div>
                        </div>
                        <Button
                          size="sm"
                          variant={p.installed ? 'ghost' : 'outline'}
                          disabled={p.installed || platformBusy === p.id}
                          onClick={() => onInstall(p)}
                        >
                          {p.installed ? '已添加' : platformBusy === p.id ? '引入中…' : '引入榜单'}
                        </Button>
                      </div>
                    ))}
                    {(platforms.data?.platforms.length || 0) < (platforms.data?.total || 0) ? (
                      <Button size="sm" variant="ghost" className="w-full" onClick={onLoadMore}>
                        加载更多
                      </Button>
                    ) : null}
                  </>
                )}
              </div>
            </>
          ) : (
            <div className="space-y-2">
              <Input
                value={custom.name}
                onChange={e => onCustom(c => ({ ...c, name: e.target.value }))}
                placeholder="榜单名称"
                className="h-8"
                autoFocus
              />
              <Input
                value={custom.url}
                onChange={e => onCustom(c => ({ ...c, url: e.target.value }))}
                placeholder="粘贴榜单、频道或视频列表链接"
                className="h-8"
              />
              <div className="text-meta leading-4 text-subtle">
                根据链接自动选择解析方式，不需要手动指定；Bilibili 链接按榜单解析，其他链接按 yt-dlp 列表处理。
              </div>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  className="flex-1"
                  onClick={onProbe}
                  disabled={probing || !custom.name.trim() || !/^https?:\/\//i.test(custom.url.trim())}
                >
                  {probing ? <Loader2 className="mr-1 size-3.5 animate-spin" /> : <TestTube2 className="mr-1 size-3.5" />}
                  {probing ? '测试中…' : '测试抓取'}
                </Button>
              </div>
              {probe ? (
                <div className={probe.ok ? 'rounded-md border border-success-soft-border p-2' : 'rounded-md border border-danger-soft-border p-2'}>
                  <div className="flex items-center gap-1.5 text-meta">
                    {probe.ok ? <CheckCircle2 className="size-3.5 text-success" /> : <XCircle className="size-3.5 text-danger" />}
                    {probe.ok ? `测试成功，返回 ${probe.total || 0} 条样例` : '测试失败'}
                  </div>
                  {probe.ok ? (
                    <div className="mt-1.5 space-y-1">
                      {(probe.entries || []).slice(0, 3).map(entry => (
                        <div key={entry.token} className="truncate text-meta text-muted">
                          #{entry.rank} {entry.title || entry.token}
                        </div>
                      ))}
                    </div>
                  ) : (
                    <div className="mt-1.5 break-words text-meta leading-4 text-danger">{probe.error || '没有返回数据'}</div>
                  )}
                </div>
              ) : null}
              <Button
                size="sm"
                className="w-full"
                onClick={onCreate}
                disabled={probing || !probe?.ok || !custom.name.trim() || !/^https?:\/\//i.test(custom.url.trim())}
              >
                添加自定义榜单
              </Button>
              <div className="text-meta text-subtle">
                先测试抓取，确认能返回条目后再添加；测试不会写入榜单或快照。
              </div>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
