import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Trash2 } from 'lucide-react'

export function ChartMaintainDialog({
  open,
  onOpenChange,
  chartName,
  renameValue,
  onRenameValue,
  onRename,
  onClear,
  onDelete,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  chartName?: string
  renameValue: string
  onRenameValue: (value: string) => void
  onRename: () => void
  onClear: () => void
  onDelete: () => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={`维护榜单 · ${chartName || ''}`}
        description="改名、清空历史或删除榜单；删除内置榜单会同时停止自动恢复。"
        className="w-[min(520px,calc(100vw-32px))]"
      >
        <div className="space-y-4 p-4">
          <div className="space-y-1.5">
            <div className="text-[10px] text-[color:var(--subtle)]">名称</div>
            <div className="flex items-center gap-2">
              <Input value={renameValue} onChange={e => onRenameValue(e.target.value)} className="h-9 flex-1" />
              <Button size="sm" onClick={onRename} disabled={!renameValue.trim()}>
                保存
              </Button>
            </div>
          </div>
          <div className="rounded-md border border-[color:var(--border)] p-3">
            <div className="text-[11px] font-medium">清空历史快照</div>
            <div className="mt-1 text-[10px] text-[color:var(--muted)]">
              保留榜单定义，删除全部已抓取快照和条目。
            </div>
            <Button className="mt-2" size="sm" variant="outline" onClick={onClear}>
              清空历史
            </Button>
          </div>
          <div className="rounded-md border border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] p-3">
            <div className="text-[11px] font-medium text-[color:var(--danger)]">删除榜单</div>
            <div className="mt-1 text-[10px] text-[color:var(--muted)]">
              从榜单页移除，并删除全部快照；内置榜单下次启动不会恢复。
            </div>
            <Button className="mt-2" size="sm" variant="danger" onClick={onDelete}>
              <Trash2 className="mr-1 size-3.5" /> 删除榜单
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
