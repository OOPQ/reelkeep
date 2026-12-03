import * as React from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Eraser,
  Eye,
  Image,
  Layers,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  Tags,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { confirmAction } from '@/store/confirm'
import { useAppState } from '@/features/use-app-state'
import { cn, formatCount, formatDate } from '@/lib/utils'
import type { Row } from '@/types'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { CoverImage } from '@/components/cover-image'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { IconButton } from '@/components/ui/icon-button'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { PageBody, PageToolbar } from '@/components/layout/page'
import { EmptyState, ErrorState, TableSkeleton } from '@/components/layout/state'
import { SearchField } from '@/components/layout/toolbar'
import { StatGrid, StatTile } from '@/components/layout/panel'
import {
  filterTaxonomy,
  mergeSourceIDs,
  taxonomyLibraryPath,
  taxonomyStats,
  type TaxonomyFilter,
  type TaxonomyItem,
  type TaxonomyKind,
  type TaxonomySort,
} from './taxonomy-utils'

const COLORS = ['#4f8cff', '#f2a33c', '#f06292', '#54c08a', '#9b7bff', '#ef5350', '#5bc0de', '#d4b106']

type TaxonomyResponse = { items: TaxonomyItem[] }
type EditorState = { mode: 'create' | 'edit'; item?: TaxonomyItem } | null

const SORT_OPTIONS = [
  { value: 'updated', label: '最近更新' },
  { value: 'name', label: '按名称' },
  { value: 'count', label: '条目最多' },
]

function readSort(value: string | null): TaxonomySort {
  return value === 'name' || value === 'count' ? value : 'updated'
}

function readFilter(value: string | null): TaxonomyFilter {
  return value === 'used' || value === 'empty' ? value : 'all'
}

export function TaxonomyManager({ kind }: { kind: TaxonomyKind }) {
  const isCollection = kind === 'collection'
  const endpoint = isCollection ? '/api/collections' : '/api/tags'
  const queryKey = isCollection ? 'collections' : 'tags'
  const copy = isCollection
    ? { title: '合集', one: '合集', icon: Layers, create: '新建合集' }
    : { title: '标签', one: '标签', icon: Tags, create: '新建标签' }
  const Icon = copy.icon

  const navigate = useNavigate()
  const qc = useQueryClient()
  const [params, setParams] = useSearchParams()
  const search = params.get('q') || ''
  const filter = readFilter(params.get('filter'))
  const sort = readSort(params.get('sort'))

  const updateView = (patch: { q?: string; filter?: TaxonomyFilter; sort?: TaxonomySort }) => {
    setParams(previous => {
      const next = new URLSearchParams(previous)
      if (patch.q !== undefined) {
        if (patch.q.trim()) next.set('q', patch.q)
        else next.delete('q')
      }
      if (patch.filter !== undefined) {
        if (patch.filter === 'all') next.delete('filter')
        else next.set('filter', patch.filter)
      }
      if (patch.sort !== undefined) {
        if (patch.sort === 'updated') next.delete('sort')
        else next.set('sort', patch.sort)
      }
      return next
    }, { replace: true })
  }

  const query = useQuery<TaxonomyResponse>({
    queryKey: [queryKey],
    queryFn: async () => {
      const response = await fetch(endpoint, { cache: 'no-store' })
      if (!response.ok) throw new Error(`读取${copy.title}失败`)
      return response.json() as Promise<TaxonomyResponse>
    },
    staleTime: 5_000,
  })
  const items = query.data?.items || []
  const visible = React.useMemo(
    () => filterTaxonomy(items, { query: search, filter, sort }),
    [items, search, filter, sort],
  )
  const stats = React.useMemo(() => taxonomyStats(items), [items])
  const [selected, setSelected] = React.useState<Set<number>>(new Set())

  React.useEffect(() => {
    setSelected(new Set())
  }, [search, filter, sort])

  React.useEffect(() => {
    setSelected(previous => {
      const next = new Set([...previous].filter(id => items.some(item => item.id === id)))
      return next.size === previous.size ? previous : next
    })
  }, [items])

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: [queryKey] })
    void qc.invalidateQueries({ queryKey: ['state'] })
  }

  const openItem = (item: TaxonomyItem) => {
    navigate(taxonomyLibraryPath(kind, item.id))
  }

  const write = async (body: Record<string, unknown>) => {
    const result = await post<{ ok: boolean; id?: number; error?: string }>(endpoint, body)
    if (!result.ok) throw new Error(result.error || '操作失败')
    return result
  }

  const deleteIDs = async (ids: number[], cleanup = false) => {
    if (!ids.length) return
    const meaning = cleanup ? `清理 ${ids.length} 个空${copy.one}` : `删除 ${ids.length} 个${copy.one}`
    if (!(await confirmAction({
      title: meaning,
      description: `只会删除${copy.one}本身，条目不会被删除。`,
      confirmText: '删除',
      danger: true,
    }))) return
    let done = 0
    try {
      for (const id of ids) {
        await write({ action: 'delete', id })
        done++
      }
      toast.success(cleanup ? `已清理 ${done} 个空${copy.one}` : `已删除 ${done} 个${copy.one}`)
      setSelected(new Set())
      invalidate()
    } catch (error) {
      toast.error(`${(error as Error).message}（已完成 ${done}/${ids.length}）`)
      invalidate()
    }
  }

  const cleanEmpty = async () => {
    const ids = items.filter(item => (Number(item.count) || 0) === 0).map(item => item.id)
    if (!ids.length) {
      toast.info(`没有空${copy.one}`)
      return
    }
    await deleteIDs(ids, true)
  }

  const [editor, setEditor] = React.useState<EditorState>(null)
  const [editName, setEditName] = React.useState('')
  const [editColor, setEditColor] = React.useState(COLORS[0])
  const [busy, setBusy] = React.useState(false)

  const openCreate = () => {
    setEditName('')
    setEditColor(COLORS[items.length % COLORS.length])
    setEditor({ mode: 'create' })
  }

  const openEdit = (item: TaxonomyItem) => {
    setEditName(item.name)
    setEditColor(item.color || COLORS[0])
    setEditor({ mode: 'edit', item })
  }

  const saveEditor = async () => {
    if (!editor) return
    const name = editName.trim()
    if (!name) {
      toast.error(`${copy.one}名称不能为空`)
      return
    }
    setBusy(true)
    try {
      if (editor.mode === 'create') {
        await write({ action: 'create', name, color: editColor })
        toast.success(`${copy.one}已创建`)
      } else if (editor.item) {
        if (name !== editor.item.name) {
          await write({ action: 'rename', id: editor.item.id, name })
        }
        if (editColor !== editor.item.color) {
          await write({ action: 'color', id: editor.item.id, color: editColor })
        }
        toast.success(`${copy.one}已更新`)
      }
      setEditor(null)
      invalidate()
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const [mergeIDs, setMergeIDs] = React.useState<number[] | null>(null)
  const [mergeTarget, setMergeTarget] = React.useState('')
  const mergeOptions = React.useMemo(() => {
    if (!mergeIDs?.length) return []
    if (mergeIDs.length > 1) {
      return items.filter(item => mergeIDs.includes(item.id))
    }
    return items.filter(item => item.id !== mergeIDs[0])
  }, [items, mergeIDs])

  const openMerge = (ids: number[]) => {
    if (!ids.length) return
    const firstTarget = ids.length > 1 ? ids[0] : items.find(item => item.id !== ids[0])?.id
    if (!firstTarget) {
      toast.info(`至少需要两个${copy.one}才能合并`)
      return
    }
    setMergeIDs(ids)
    setMergeTarget(String(firstTarget))
  }

  const merge = async () => {
    if (!mergeIDs?.length) return
    const target = Number(mergeTarget)
    const sources = mergeSourceIDs(mergeIDs, target)
    if (!target || !sources.length) return
    setBusy(true)
    let done = 0
    try {
      for (const source of sources) {
        await write({ action: 'merge', id: source, targetId: target })
        done++
      }
      toast.success(`已合并 ${done} 个${copy.one}`)
      setMergeIDs(null)
      setSelected(new Set())
      invalidate()
    } catch (error) {
      toast.error(`${(error as Error).message}（已完成 ${done}/${sources.length}）`)
      invalidate()
    } finally {
      setBusy(false)
    }
  }

  const [coverFor, setCoverFor] = React.useState<TaxonomyItem | null>(null)
  const [coverBusy, setCoverBusy] = React.useState(false)
  const { data: state } = useAppState(15_000, Boolean(coverFor))
  const coverQuery = useQuery<{ tokens: string[] }>({
    queryKey: ['collection-items', coverFor?.id],
    queryFn: async () => {
      const response = await fetch(`/api/collections/items?id=${coverFor!.id}`, { cache: 'no-store' })
      if (!response.ok) throw new Error('读取合集条目失败')
      return response.json() as Promise<{ tokens: string[] }>
    },
    enabled: isCollection && Boolean(coverFor?.id),
    staleTime: 3_000,
  })
  const rowMap = React.useMemo(() => new Map((state?.rows || []).map(row => [row.token, row])), [state?.rows])
  const coverRows = React.useMemo(
    () => (coverQuery.data?.tokens || []).map(token => rowMap.get(token)).filter(Boolean) as Row[],
    [coverQuery.data?.tokens, rowMap],
  )

  const setCover = async (token: string) => {
    if (!coverFor) return
    setCoverBusy(true)
    try {
      await write({ action: 'cover', id: coverFor.id, coverToken: token })
      toast.success(token ? '合集封面已更新' : '已恢复默认封面')
      setCoverFor(null)
      invalidate()
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setCoverBusy(false)
    }
  }

  const someSelected = visible.some(item => selected.has(item.id))
  const allSelected = visible.length > 0 && visible.every(item => selected.has(item.id))
  const toggleSelected = (id: number) => {
    setSelected(previous => {
      const next = new Set(previous)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }
  const toggleAll = () => {
    setSelected(allSelected ? new Set() : new Set(visible.map(item => item.id)))
  }

  const emptyCount = stats.empty

  return (
    <>
      <PageToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <SearchField
            value={search}
            onValueChange={value => updateView({ q: value })}
            placeholder={`搜索${copy.one}名称`}
            ariaLabel={`搜索${copy.one}`}
          />
          <Select value={sort} onValueChange={value => updateView({ sort: readSort(value) })} options={SORT_OPTIONS} className="w-[126px]" aria-label={`${copy.one}排序`} />
          <Button size="sm" onClick={openCreate}><Plus className="size-3.5" /> {copy.create}</Button>
          <IconButton label="刷新" size="sm" onClick={() => void query.refetch()} disabled={query.isFetching}>
            <RefreshCw className={cn('size-4', query.isFetching && 'animate-spin')} />
          </IconButton>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <IconButton label="更多维护操作" size="sm"><MoreHorizontal className="size-4" /></IconButton>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => void cleanEmpty()} disabled={emptyCount === 0}>
                <Eraser className="size-3.5" /> 清理空项{emptyCount ? `（${emptyCount}）` : ''}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <span className="ml-auto text-meta text-subtle">{visible.length} / {items.length}</span>
        </div>
      </PageToolbar>

      <PageBody>
        <div className="space-y-3">
          <StatGrid columns={4}>
            <StatTile icon={Icon} label="全部" value={formatCount(stats.total)} active={filter === 'all'} onClick={() => updateView({ filter: 'all' })} />
            <StatTile label="有内容" value={formatCount(stats.used)} active={filter === 'used'} onClick={() => updateView({ filter: 'used' })} />
            <StatTile label="空项" value={formatCount(stats.empty)} tone={stats.empty ? 'warning' : 'default'} active={filter === 'empty'} onClick={() => updateView({ filter: 'empty' })} />
            <StatTile label={isCollection ? '条目累计' : '标记次数'} value={formatCount(stats.entries)} />
          </StatGrid>

          {selected.size ? (
            <div className="tone-primary flex flex-wrap items-center gap-2 rounded-control border px-3 py-2 text-caption">
              <span>已选 {selected.size} 项</span>
              <Button size="sm" variant="outline" disabled={selected.size < 2} onClick={() => openMerge([...selected])}>合并</Button>
              <Button size="sm" variant="ghost" onClick={() => void deleteIDs([...selected])}>删除</Button>
              <Button size="sm" variant="ghost" onClick={() => setSelected(new Set())}>清空</Button>
            </div>
          ) : null}

          {query.isLoading ? (
            <TableSkeleton rows={6} />
          ) : query.isError ? (
            <ErrorState title={`读取${copy.title}失败`} error={query.error} onRetry={() => void query.refetch()} busy={query.isFetching} />
          ) : !items.length ? (
            <EmptyState
              icon={Icon}
              title={`还没有${copy.one}`}
              description={isCollection ? '把条目分组，方便按主题浏览和维护。' : '给条目打标签，方便组合筛选。'}
              action={<Button size="sm" onClick={openCreate}><Plus className="size-3.5" /> {copy.create}</Button>}
            />
          ) : !visible.length ? (
            <EmptyState
              icon={Icon}
              title={`没有匹配的${copy.one}`}
              description="换个关键词，或清除筛选条件后再试。"
              action={<Button size="sm" variant="outline" onClick={() => updateView({ q: '', filter: 'all' })}>清除筛选</Button>}
            />
          ) : (
            <div className="overflow-hidden rounded-card border border-border bg-surface">
              <div className="overflow-x-auto">
                <table className="w-full table-fixed border-collapse text-left">
                  <colgroup>
                    <col style={{ width: 40 }} />
                    {isCollection ? <col style={{ width: 88 }} /> : null}
                    <col />
                    <col style={{ width: 84 }} />
                    <col style={{ width: 132 }} />
                    <col style={{ width: 132 }} />
                  </colgroup>
                  <thead className="border-b border-border bg-surface-2 text-meta uppercase tracking-[.6px] text-subtle">
                    <tr>
                      <th className="px-2 py-2 text-center font-medium">
                        <Checkbox
                          aria-label={`全选${copy.one}`}
                          checked={allSelected ? true : someSelected ? 'indeterminate' : false}
                          onCheckedChange={toggleAll}
                        />
                      </th>
                      {isCollection ? <th className="px-2 py-2 font-medium">封面</th> : null}
                      <th className="px-2 py-2 font-medium">{isCollection ? '合集' : '标签'}</th>
                      <th className="px-2 py-2 text-right font-medium">条目</th>
                      <th className="px-2 py-2 font-medium">最近更新</th>
                      <th className="px-2 py-2 text-right font-medium">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visible.map(item => {
                      const checked = selected.has(item.id)
                      return (
                        <tr
                          key={item.id}
                          tabIndex={0}
                          onClick={() => openItem(item)}
                          onKeyDown={event => {
                            if (event.target !== event.currentTarget) return
                            if (event.key === 'Enter' || event.key === ' ') {
                              event.preventDefault()
                              openItem(item)
                            }
                          }}
                          className={cn(
                            'cursor-pointer border-b border-border align-middle transition-colors last:border-0 hover:bg-surface-2/60 focus-visible:bg-surface-2 focus-visible:outline-none',
                            checked && 'bg-primary-soft/40',
                          )}
                        >
                          <td className="px-2 py-2 text-center" onClick={event => event.stopPropagation()}>
                            <Checkbox
                              aria-label={`选择${copy.one} ${item.name}`}
                              checked={checked}
                              onCheckedChange={() => toggleSelected(item.id)}
                            />
                          </td>
                          {isCollection ? (
                            <td className="px-2 py-2">
                              <button type="button" onClick={event => { event.stopPropagation(); openItem(item) }} className="block w-full overflow-hidden rounded-md" aria-label={`打开${item.name}`}>
                                {item.coverToken ? (
                                  <CoverImage token={item.coverToken} full alt={item.name} fit="contain" backdrop className="aspect-video w-full" />
                                ) : (
                                  <div className="grid aspect-video w-full place-items-center rounded-md bg-surface-2 text-subtle">
                                    <Layers className="size-4" />
                                  </div>
                                )}
                              </button>
                            </td>
                          ) : null}
                          <td className="min-w-0 px-2 py-2">
                            <div className="flex min-w-0 items-center gap-2">
                              <span className="size-2 shrink-0 rounded-full" style={{ background: item.color || COLORS[0] }} />
                              <button
                                type="button"
                                className="min-w-0 truncate text-left text-caption font-medium text-foreground hover:text-primary"
                                onClick={event => { event.stopPropagation(); openItem(item) }}
                              >
                                {item.name}
                              </button>
                            </div>
                          </td>
                          <td className="px-2 py-2 text-right tabular-nums text-caption text-muted">{formatCount(item.count)}</td>
                          <td className="px-2 py-2 text-meta text-subtle">{item.updatedAt ? formatDate(item.updatedAt) : '—'}</td>
                          <td className="px-2 py-2">
                            <div className="flex items-center justify-end gap-0.5" onClick={event => event.stopPropagation()}>
                              <IconButton label="在媒体库打开" size="sm" onClick={() => openItem(item)}><Eye className="size-3.5" /></IconButton>
                              <IconButton label="编辑" size="sm" onClick={() => openEdit(item)}><Pencil className="size-3.5" /></IconButton>
                              <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                  <IconButton label="更多操作" size="sm"><MoreHorizontal className="size-3.5" /></IconButton>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end">
                                  <DropdownMenuItem onSelect={() => openMerge([item.id])}>
                                    <Layers className="size-3.5" /> 合并到…
                                  </DropdownMenuItem>
                                  {isCollection ? (
                                    <DropdownMenuItem onSelect={() => setCoverFor(item)} disabled={(Number(item.count) || 0) === 0}>
                                      <Image className="size-3.5" /> 更换封面
                                    </DropdownMenuItem>
                                  ) : null}
                                  <DropdownMenuSeparator />
                                  <DropdownMenuItem onSelect={() => void deleteIDs([item.id])} className="text-danger">
                                    <Trash2 className="size-3.5" /> 删除
                                  </DropdownMenuItem>
                                </DropdownMenuContent>
                              </DropdownMenu>
                            </div>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      </PageBody>

      <Dialog open={Boolean(editor)} onOpenChange={open => { if (!open) setEditor(null) }}>
        <DialogContent
          title={editor?.mode === 'edit' ? `编辑${copy.one}` : copy.create}
          description={editor?.mode === 'edit' ? '修改名称或颜色；条目不会被删除。' : `创建一个新的${copy.one}，之后可以在媒体库中批量加入条目。`}
          size="sm"
          footer={
            <div className="flex w-full items-center gap-2">
              {editor?.mode === 'edit' && editor.item ? (
                <Button size="sm" variant="danger" disabled={busy} onClick={() => { setEditor(null); void deleteIDs([editor.item!.id]) }}>删除</Button>
              ) : null}
              <span className="flex-1" />
              <Button size="sm" variant="outline" onClick={() => setEditor(null)}>取消</Button>
              <Button size="sm" onClick={() => void saveEditor()} disabled={busy || !editName.trim()}>保存</Button>
            </div>
          }
        >
          <div className="space-y-3 p-4">
            <div>
              <div className="ui-field-label mb-1.5">名称</div>
              <Input
                value={editName}
                onChange={event => setEditName(event.target.value)}
                placeholder={`例如：${isCollection ? '某系列、待看清单' : '题材、来源、状态'}`}
                maxLength={60}
                autoFocus
                onKeyDown={event => { if (event.key === 'Enter') void saveEditor() }}
              />
            </div>
            <div>
              <div className="ui-field-label mb-1.5">颜色</div>
              <ColorPicker value={editColor} onChange={setEditColor} />
            </div>
            <div className="flex items-center gap-2 rounded-lg border border-border bg-surface-2 px-2.5 py-2">
              <span className="size-2.5 rounded-full" style={{ background: editColor }} />
              <span className="truncate text-caption text-muted">{editName || `${copy.one}名称`}</span>
              <span className="ml-auto text-meta text-subtle">{editor?.item?.count || 0} 条</span>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(mergeIDs)} onOpenChange={open => { if (!open) setMergeIDs(null) }}>
        <DialogContent
          title={`合并${copy.one}`}
          description={`合并后条目会保留，源${copy.one}会被删除。`}
          size="sm"
          footer={
            <div className="ml-auto flex gap-2">
              <Button size="sm" variant="outline" onClick={() => setMergeIDs(null)}>取消</Button>
              <Button size="sm" onClick={() => void merge()} disabled={busy || !mergeTarget}>合并</Button>
            </div>
          }
        >
          <div className="space-y-3 p-4">
            <div className="text-caption text-muted">将 {mergeIDs?.length || 0} 个{copy.one}合并到：</div>
            <Select
              value={mergeTarget}
              onValueChange={setMergeTarget}
              options={mergeOptions.map(item => ({ value: String(item.id), label: item.name }))}
              className="w-full"
              aria-label={`合并目标${copy.one}`}
            />
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(coverFor)} onOpenChange={open => { if (!open) setCoverFor(null) }}>
        <DialogContent
          title="更换合集封面"
          description="从当前合集的影片中选择封面；也可以恢复默认。"
          size="lg"
          footer={
            <div className="flex w-full items-center gap-2">
              <Button size="sm" variant="outline" onClick={() => void setCover('')} disabled={coverBusy}>恢复默认</Button>
              <span className="flex-1" />
              <Button size="sm" variant="ghost" onClick={() => setCoverFor(null)}>取消</Button>
            </div>
          }
        >
          {coverQuery.isLoading ? (
            <div className="p-4"><TableSkeleton rows={3} /></div>
          ) : coverQuery.isError ? (
            <div className="p-4"><ErrorState title="读取合集条目失败" error={coverQuery.error} onRetry={() => void coverQuery.refetch()} busy={coverQuery.isFetching} /></div>
          ) : (
            <div className="grid max-h-[60vh] grid-cols-3 gap-2 overflow-auto p-4 sm:grid-cols-4 md:grid-cols-5">
              {coverRows.slice(0, 150).map(row => (
                <button
                  key={row.token}
                  type="button"
                  disabled={coverBusy}
                  onClick={() => void setCover(row.token)}
                  className={cn(
                    'group relative overflow-hidden rounded-[8px] border text-left transition-colors',
                    coverFor?.coverToken === row.token ? 'border-primary' : 'border-border hover:border-border-strong',
                  )}
                  title={row.title || row.token}
                >
                  <CoverImage token={row.token} cover={row.cover} full alt={row.title || row.token} fit="contain" backdrop className="aspect-video w-full" />
                  <span className="line-clamp-2 block bg-surface-2 px-1.5 py-1 text-meta leading-tight text-muted">{row.title || row.token}</span>
                </button>
              ))}
              {!coverRows.length ? <div className="col-span-full py-8 text-center text-caption text-subtle">这个合集还没有影片</div> : null}
            </div>
          )}
          {coverQuery.data && coverQuery.data.tokens.length > 150 ? (
            <div className="px-4 pb-3 text-meta text-subtle">仅列出前 150 条，可先在媒体库中用合集筛选定位。</div>
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  )
}

function ColorPicker({ value, onChange }: { value: string; onChange: (color: string) => void }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {COLORS.map(color => (
        <button
          key={color}
          type="button"
          aria-label={`颜色 ${color}`}
          onClick={() => onChange(color)}
          className={cn('size-6 rounded-full border-2', value === color ? 'border-white' : 'border-transparent')}
          style={{ background: color }}
        />
      ))}
    </div>
  )
}
