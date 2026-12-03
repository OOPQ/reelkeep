import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Trash2 } from 'lucide-react'

export function ChartMaintainDialog({
  open,
  onOpenChange,
  chartName,
  renameValue,
  onRenameValue,
  onRename,
  autoMode,
  onAutoMode,
  onSaveAutoMode,
  onClear,
  onDelete,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  chartName?: string
  renameValue: string
  onRenameValue: (value: string) => void
  onRename: () => void
  autoMode: 'off' | 'inbox' | 'download'
  onAutoMode: (mode: 'off' | 'inbox' | 'download') => void
  onSaveAutoMode: () => void
  onClear: () => void
  onDelete: () => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={`维护榜单 · ${chartName || ''}`}
        description="改名、清空历史或删除榜单；删除后会先移到「已删除」，可恢复。"
        size="xs"
      >
        <div className="space-y-4 p-4">
          <div className="space-y-1.5">
            <div className="text-meta text-subtle">名称</div>
            <div className="flex items-center gap-2">
              <Input value={renameValue} onChange={e => onRenameValue(e.target.value)} className="h-9 flex-1" />
              <Button size="sm" onClick={onRename} disabled={!renameValue.trim()}>
                保存
              </Button>
            </div>
          </div>
          <div className="space-y-1.5">
            <div className="text-meta text-subtle">抓取后自动处理</div>
            <div className="flex items-center gap-2">
              <Select
                value={autoMode}
                onValueChange={value => onAutoMode(value as 'off' | 'inbox' | 'download')}
                options={[
                  { value: 'off', label: '关闭：只抓取' },
                  { value: 'inbox', label: '仅加入采集箱' },
                  { value: 'download', label: '自动入库并下载' },
                ]}
                className="h-9 flex-1"
              />
              <Button size="sm" onClick={onSaveAutoMode}>
                保存
              </Button>
            </div>
            <div className="text-meta text-subtle">
              自动模式只处理新快照；已入库但缺文件的条目仍可手动补下载。
            </div>
          </div>
          <div className="rounded-md border border-border p-3">
            <div className="text-caption font-medium">清空历史快照</div>
            <div className="mt-1 text-meta text-muted">
              保留榜单定义，删除全部已抓取快照和条目。
            </div>
            <Button className="mt-2" size="sm" variant="outline" onClick={onClear}>
              清空历史
            </Button>
          </div>
          <div className="rounded-md border border-danger-soft-border p-3">
            <div className="text-caption font-medium text-danger">删除榜单</div>
            <div className="mt-1 text-meta text-muted">
              移到「已删除」，保留历史快照；之后可恢复或彻底删除。
            </div>
            <Button className="mt-2" size="sm" variant="danger" onClick={onDelete}>
              <Trash2 className="mr-1 size-3.5" /> 移到已删除
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
