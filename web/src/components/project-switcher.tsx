import { useEffect, useRef, useState } from 'react'
import { FolderOpen, HardDrive, Loader2, Plus } from 'lucide-react'
import { toast } from 'sonner'

import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { post } from '@/lib/api'

type Entry = { path: string; name: string; current: boolean }
type ProjectsData = { current?: Entry; recent?: Entry[]; desktop?: boolean; defaultRoot?: string }
type OpenResult = { ok: boolean; action?: string; url?: string; error?: string }
type Mode = 'browse' | 'create' | 'open'

const WELCOME_KEY = 'pektino.project.welcome.v1'

function samePath(a?: string, b?: string) {
  return Boolean(a && b && a.replace(/[\\/]+$/, '').toLowerCase() === b.replace(/[\\/]+$/, '').toLowerCase())
}

function parentOf(path: string) {
  const clean = path.replace(/[\\/]+$/, '')
  const at = Math.max(clean.lastIndexOf('\\'), clean.lastIndexOf('/'))
  return at > 0 ? clean.slice(0, at) : clean
}

function joinPath(parent: string, name: string) {
  const base = parent.replace(/[\\/]+$/, '')
  const separator = base.includes('\\') ? '\\' : '/'
  return `${base}${separator}${name.trim()}`
}

function markWelcomeSeen() {
  try {
    localStorage.setItem(WELCOME_KEY, '1')
  } catch {
    // 忽略隐私模式错误
  }
}

/**
 * 项目切换器：首次使用引导、新建项目、打开已有项目和最近项目。
 * 每个项目是一个独立数据目录；切换时桌面开新窗口，浏览器开新实例。
 */
export function ProjectSwitcher({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [data, setData] = useState<ProjectsData | null>(null)
  const [path, setPath] = useState('')
  const [parent, setParent] = useState('')
  const [name, setName] = useState('我的项目')
  const [mode, setMode] = useState<Mode>('browse')
  const [welcome, setWelcome] = useState(false)
  const [busy, setBusy] = useState('')
  const [loading, setLoading] = useState(false)
  const firstRunChecked = useRef(false)

  const load = async () => {
    setLoading(true)
    try {
      const response = await fetch('/api/projects', { cache: 'no-store' })
      const result = await response.json() as ProjectsData
      setData(result)
      setPath(current => current || result.current?.path || '')
      setParent(current => current || parentOf(result.defaultRoot || ''))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (firstRunChecked.current) return
    firstRunChecked.current = true
    let alive = true
    fetch('/api/projects', { cache: 'no-store' })
      .then(response => response.json())
      .then((result: ProjectsData) => {
        if (!alive) return
        setData(result)
        setParent(parentOf(result.defaultRoot || ''))
        let seen = false
        try {
          seen = localStorage.getItem(WELCOME_KEY) === '1'
        } catch {
          // 隐私模式按已看过处理，避免每次启动都弹
          seen = true
        }
        if (!seen && samePath(result.current?.path, result.defaultRoot) && (result.recent?.length || 0) <= 1) {
          setWelcome(true)
          onOpenChange(true)
        }
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [onOpenChange])

  useEffect(() => {
    if (!open) return
    void load()
  }, [open])

  const close = (next: boolean) => {
    if (!next) {
      markWelcomeSeen()
      setWelcome(false)
      setMode('browse')
    }
    onOpenChange(next)
  }

  const openProject = async (target: string) => {
    const value = target.trim()
    if (!value) {
      toast.error('请填写项目文件夹路径')
      return
    }
    setBusy(value)
    try {
      const result = await post<OpenResult>('/api/projects/open', { path: value })
      markWelcomeSeen()
      if (result.action === 'new-instance' && result.url) {
        toast.success('正在打开新项目…')
        window.location.assign(result.url)
        return
      }
      toast.success('已在新窗口打开项目')
      close(false)
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setBusy('')
    }
  }

  const useDefault = async () => {
    const target = data?.defaultRoot || data?.current?.path || ''
    if (!target) {
      toast.error('默认项目位置不可用')
      return
    }
    if (samePath(target, data?.current?.path)) {
      markWelcomeSeen()
      close(false)
      return
    }
    await openProject(target)
  }

  const createProject = () => {
    if (!name.trim() || !parent.trim()) {
      toast.error('请填写项目名称和父目录')
      return
    }
    void openProject(joinPath(parent, name))
  }

  const revealCurrent = async () => {
    try {
      await post('/api/project/open', {})
      toast.success('已打开当前项目文件夹')
    } catch (error) {
      toast.error((error as Error).message)
    }
  }

  const pickFolder = async (target: 'path' | 'parent') => {
    try {
      const result = await post<{ ok: boolean; path?: string; error?: string }>('/api/desktop/pick-folder', {})
      if (result.path) {
        if (target === 'parent') setParent(result.path)
        else setPath(result.path)
      }
    } catch (error) {
      toast.error((error as Error).message)
    }
  }

  const recent = data?.recent || []
  const title = welcome ? '欢迎使用 Reelkeep' : '项目'

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent
        title={title}
        description={
          welcome
            ? '先选择一个项目位置；项目之间互相独立，包含自己的媒体库、合集和下载记录。'
            : '打开已有项目，或新建一个独立项目文件夹'
        }
        size="lg"
      >
        <div className="space-y-3 p-3">
          {welcome ? (
            <div className="space-y-3">
              <div className="rounded-lg border border-primary-soft-border bg-primary-soft px-3 py-2.5">
                <div className="text-caption font-medium">建议先使用默认位置</div>
                <div className="mt-1 break-all font-mono text-meta text-muted">{data?.defaultRoot || '文档/Reelkeep'}</div>
              </div>
              <div className="grid gap-2 sm:grid-cols-3">
                <Button onClick={() => void useDefault()}>
                  <FolderOpen className="size-3.5" /> 使用默认位置
                </Button>
                <Button variant="outline" onClick={() => { setWelcome(false); setMode('create') }}>
                  <Plus className="size-3.5" /> 新建项目
                </Button>
                <Button variant="outline" onClick={() => { setWelcome(false); setMode('open') }}>
                  <FolderOpen className="size-3.5" /> 打开已有项目
                </Button>
              </div>
              <p className="text-meta leading-5 text-subtle">
                之后可以随时从侧栏 Reelkeep 下方的项目按钮切换。新建项目会创建自己的 media/ 和 data/ 目录。
              </p>
            </div>
          ) : null}

          {!welcome && mode === 'browse' ? (
            <>
              <div className="grid gap-2 sm:grid-cols-2">
                <Button variant="outline" onClick={() => setMode('create')}>
                  <Plus className="size-3.5" /> 新建项目
                </Button>
                <Button variant="outline" onClick={() => setMode('open')}>
                  <FolderOpen className="size-3.5" /> 打开已有项目
                </Button>
              </div>

              <div className="flex items-center justify-between pt-1">
                <div className="text-meta tracking-[.6px] text-subtle">最近项目</div>
                <Button variant="ghost" size="sm" onClick={() => void revealCurrent()}>
                  <HardDrive className="size-3.5" />
                  打开当前项目目录
                </Button>
              </div>

              <div className="ui-scroll max-h-[320px] space-y-1 overflow-auto">
                {loading && recent.length === 0 ? (
                  <div className="px-3 py-6 text-center text-meta text-subtle">读取项目列表…</div>
                ) : null}
                {!loading && recent.length === 0 ? (
                  <div className="rounded-lg border border-dashed border-border px-4 py-8 text-center text-meta leading-6 text-subtle">
                    还没有最近项目。可以新建项目，或打开已有项目文件夹。
                  </div>
                ) : null}
                {recent.map(item => (
                  <button
                    key={item.path}
                    type="button"
                    disabled={Boolean(busy)}
                    onClick={() => void openProject(item.path)}
                    className={cn(
                      'flex w-full items-center gap-3 rounded-lg border px-3 py-2 text-left transition-colors disabled:opacity-60',
                      item.current
                        ? 'border-border-strong bg-surface-2'
                        : 'border-transparent hover:bg-surface-2',
                    )}
                  >
                    <FolderOpen className="size-4 shrink-0 text-primary" />
                    <div className="min-w-0 flex-1">
                      <b className="block truncate text-caption font-medium">{item.name}</b>
                      <small className="block truncate font-mono text-meta text-subtle">{item.path}</small>
                    </div>
                    {item.current ? (
                      <span className="shrink-0 rounded-full border border-border px-2 py-0.5 text-meta text-subtle">
                        当前
                      </span>
                    ) : null}
                    {busy === item.path ? <Loader2 className="size-3.5 shrink-0 animate-spin" /> : null}
                  </button>
                ))}
              </div>
            </>
          ) : null}

          {!welcome && mode === 'create' ? (
            <div className="space-y-3">
              <div className="space-y-1.5">
                <div className="ui-field-label">项目名称</div>
                <Input value={name} onChange={event => setName(event.target.value)} placeholder="例如：我的收藏" autoFocus />
              </div>
              <div className="space-y-1.5">
                <div className="ui-field-label">放在哪个文件夹下</div>
                <div className="flex gap-2">
                  <Input value={parent} onChange={event => setParent(event.target.value)} placeholder={parentOf(data?.defaultRoot || '') || '选择父目录'} className="font-mono" />
                  {data?.desktop ? (
                    <Button variant="outline" onClick={() => void pickFolder('parent')} className="shrink-0">
                      <FolderOpen className="size-4" /> 浏览…
                    </Button>
                  ) : null}
                </div>
              </div>
              <div className="rounded-lg border border-border bg-surface-2 px-3 py-2">
                <div className="text-meta text-subtle">将创建</div>
                <div className="mt-1 break-all font-mono text-caption text-muted">
                  {parent.trim() && name.trim() ? joinPath(parent, name) : '选择父目录并填写名称'}
                </div>
              </div>
              <div className="flex gap-2">
                <Button variant="ghost" onClick={() => setMode('browse')}>返回</Button>
                <Button className="ml-auto" disabled={Boolean(busy) || !name.trim() || !parent.trim()} onClick={createProject}>
                  {busy ? <Loader2 className="size-4 animate-spin" /> : <Plus className="size-4" />}
                  创建并打开
                </Button>
              </div>
            </div>
          ) : null}

          {!welcome && mode === 'open' ? (
            <div className="space-y-3">
              <div className="space-y-1.5">
                <div className="ui-field-label">项目文件夹</div>
                <Input
                  value={path}
                  onChange={event => setPath(event.target.value)}
                  placeholder="选择已有的 Reelkeep 项目文件夹"
                  className="font-mono"
                />
                <div className="text-meta text-subtle">需要目录里已有 project.json 或 data/；非空普通文件夹会被拒绝。</div>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button variant="ghost" onClick={() => setMode('browse')}>返回</Button>
                {data?.desktop ? (
                  <Button variant="outline" onClick={() => void pickFolder('path')}>
                    <FolderOpen className="size-4" /> 浏览…
                  </Button>
                ) : null}
                <Button className="ml-auto" disabled={Boolean(busy) || !path.trim()} onClick={() => void openProject(path)}>
                  {busy ? <Loader2 className="size-4 animate-spin" /> : <FolderOpen className="size-4" />}
                  打开项目
                </Button>
              </div>
            </div>
          ) : null}

          {!welcome && mode === 'browse' ? (
            <p className="text-meta leading-5 text-subtle">
              项目互相独立：媒体库、合集、标签和下载任务不会串到其他项目。
            </p>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  )
}
