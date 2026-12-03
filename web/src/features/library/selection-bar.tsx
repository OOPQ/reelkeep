import { ChevronDown, Copy, Download, Eye, FileDown, Heart, Hash, Layers, Link2, Trash2, Type, X, Check } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { CopyKind } from '@/lib/utils'

export function SelectionBar({
  count,
  onDownload,
  onCollection,
  onTag,
  onRecycle,
  onFav,
  onWatched,
  onMarkDone,
  onCopy,
  onClear,
  scopeAction,
}: {
  count: number
  onDownload: () => void
  onCollection: () => void
  onTag: () => void
  onRecycle: () => void
  onFav: () => void
  onWatched: () => void
  onMarkDone: () => void
  onCopy: (kind: CopyKind) => void
  onClear: () => void
  scopeAction?: { label: string; onAction: () => void }
}) {
  if (!count) return null
  return (
    <div className="fixed bottom-4 left-1/2 z-40 flex max-w-[calc(100vw-24px)] -translate-x-1/2 items-center gap-1 overflow-x-auto rounded-card border border-border-strong bg-surface px-2 py-1.5 shadow-dialog">
      <span className="whitespace-nowrap px-1.5 text-meta text-muted">
        已选 <b className="text-foreground">{count}</b>
      </span>
      <Button size="sm" onClick={onDownload}>
        <Download className="size-3.5" /> 下载
      </Button>
      <Button size="sm" variant="ghost" onClick={onCollection}>
        <Layers className="size-3.5" /> 合集
      </Button>
      <Button size="sm" variant="ghost" onClick={onTag}>
        <Layers className="size-3.5" /> 标签
      </Button>
      <Button size="sm" variant="ghost" onClick={onFav}>
        <Heart className="size-3.5" /> 收藏
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button size="sm" variant="ghost" aria-label="更多批量操作">
            更多 <ChevronDown className="size-3" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent side="top" align="center" sideOffset={10}>
          <DropdownMenuItem onSelect={onWatched}>
            <Eye className="size-3.5" /> 标记已看
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={onMarkDone}>
            <Check className="size-3.5" /> 标记完成
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => onCopy('download')}>
            <FileDown className="size-3.5" /> 复制文件下载链接
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => onCopy('page')}>
            <Link2 className="size-3.5" /> 复制页面链接
          </DropdownMenuItem>
          <DropdownMenuSub>
            <DropdownMenuSubTrigger>
              <Copy className="size-3.5" /> 复制其他
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent>
              <DropdownMenuItem onSelect={() => onCopy('title')}>
                <Type className="size-3.5" /> 复制标题
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => onCopy('token')}>
                <Hash className="size-3.5" /> 复制 Token
              </DropdownMenuItem>
            </DropdownMenuSubContent>
          </DropdownMenuSub>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={onRecycle} className="text-danger">
            <Trash2 className="size-3.5" /> 移入回收站
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {scopeAction ? (
        <Button size="sm" variant="ghost" onClick={scopeAction.onAction}>
          {scopeAction.label}
        </Button>
      ) : null}
      <Button size="sm" variant="ghost" onClick={onClear}>
        <X className="size-3.5" /> 清空
      </Button>
    </div>
  )
}
