import { Dialog, DialogContent } from '@/components/ui/dialog'

const GROUPS = [
  {
    title: '全局',
    items: [
      ['Ctrl / Cmd + K', '打开命令面板'],
      ['Ctrl / Cmd + N', '获取数据'],
      ['?', '显示快捷键说明'],
    ],
  },
  {
    title: '媒体库',
    items: [
      ['R', '连续随机抽卡'],
      ['/', '聚焦当前页搜索'],
      ['Esc', '关闭弹窗 / 清空选择'],
    ],
  },
  {
    title: '播放器',
    items: [
      ['空格', '播放 / 暂停'],
      ['长按空格', '临时加速（倍速可在设置里改）'],
      ['← / →', '后退 / 前进 5 秒'],
      ['↑ / ↓', '音量 ±5%'],
      ['F', '进入 / 退出全屏'],
      ['M', '静音 / 取消静音'],
      ['1–5', '评分'],
      ['0', '清除评分'],
    ],
  },
]

export function ShortcutHelp({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="快捷键"
        description="输入框内不会触发全局快捷键"
        size="md"
        onOpenAutoFocus={event => event.preventDefault()}
      >
        <div className="grid gap-4 p-4 sm:grid-cols-2">
          {GROUPS.map(group => (
            <div key={group.title}>
              <div className="ui-field-label mb-2">{group.title}</div>
              <div className="space-y-1.5">
                {group.items.map(([key, label]) => (
                  <div key={`${group.title}-${key}`} className="flex items-center justify-between gap-3 text-caption">
                    <span className="text-muted">{label}</span>
                    <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 font-mono text-meta text-foreground">
                      {key}
                    </kbd>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
