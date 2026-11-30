import * as React from 'react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'
import type { PlatformInfo } from './types'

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
  onCreate: () => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="添加榜单"
        description="从支持榜单的平台直接引入，或添加自定义榜单 URL。"
        className="w-[min(680px,calc(100vw-32px))]"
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
              <div className="max-h-[340px] overflow-auto rounded-lg border border-[color:var(--border)]">
                {platforms.isLoading ? (
                  <div className="p-4 text-[10px] text-[color:var(--subtle)]">加载平台…</div>
                ) : (platforms.data?.platforms || []).length === 0 ? (
                  <div className="p-6 text-center text-[10px] text-[color:var(--subtle)]">没有匹配的榜单平台</div>
                ) : (
                  <>
                    {(platforms.data?.platforms || []).map(p => (
                      <div key={p.id} className="flex items-center gap-2 border-b border-[color:var(--border)] px-3 py-2 last:border-b-0">
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1">
                            {p.featured ? <Badge tone="new">推荐</Badge> : null}
                            <span className="truncate text-[11.5px]">{p.name}</span>
                            {p.installed ? <Badge tone="ok">已添加</Badge> : null}
                            {p.auth === 'required' ? <Badge tone="bad">需登录</Badge> : null}
                          </div>
                          <div className="truncate text-[9px] text-[color:var(--subtle)]">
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
              <Select
                value={custom.provider}
                onValueChange={value => onCustom(c => ({ ...c, provider: value }))}
                options={[
                  { value: 'auto', label: '自动识别平台（推荐）' },
                  { value: 'bilibili', label: 'Bilibili 排行榜' },
                  { value: 'ytdlp', label: 'yt-dlp 列表 URL' },
                ]}
                className="h-8 w-full"
              />
              {custom.provider === 'bilibili' ? (
                <Select
                  value={custom.period}
                  onValueChange={value => onCustom(c => ({ ...c, period: value }))}
                  options={[
                    { value: 'all', label: '全站榜' },
                    { value: 'origin', label: '原创榜' },
                  ]}
                  className="h-8 w-full"
                />
              ) : (
                <Input
                  value={custom.url}
                  onChange={e => onCustom(c => ({ ...c, url: e.target.value }))}
                  placeholder="https://... 列表/频道 URL"
                  className="h-8"
                />
              )}
              <Button size="sm" className="w-full" onClick={onCreate} disabled={!custom.name.trim() || (custom.provider !== 'bilibili' && !/^https?:\/\//i.test(custom.url.trim()))}>
                添加自定义榜单
              </Button>
              <div className="text-[9px] text-[color:var(--subtle)]">
                yt-dlp 会自动识别 YouTube、Bilibili 等真实平台；名称留空时不会提交。
              </div>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
