import * as React from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  CalendarClock,
  Columns3,
  Download,
  FolderCheck,
  Heart,
  LayoutGrid,
  Layers,
  Library,
  ListChecks,
  MoreHorizontal,
  RotateCcw,
  SlidersHorizontal,
  Sparkles,
  Table2,
} from 'lucide-react'
import { useAppState } from '@/features/use-app-state'
import { confirmAction } from '@/store/confirm'
import { post } from '@/lib/api'
import { useLibraryActions } from './use-library-actions'
import { isDownloadBusy } from './download-status'
import { useUiStore } from '@/store/ui'
import { usePreview } from '@/features/preview/preview-provider'
import { useStableBusy } from '@/lib/use-stable-busy'
import { scrollViewTop } from '@/lib/scroll'
import { TABLE_COL_LABELS, type TableColKey } from '@/store/ui'
import { cn, formatCount } from '@/lib/utils'
import type { DownloadItem, Row } from '@/types'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { IconButton } from '@/components/ui/icon-button'
import { Page, PageBody, PageFooter, PageHeader, PageToolbar } from '@/components/layout/page'
import {
  FilterChips,
  Pagination,
  SearchField,
  SegmentedControl,
  Toolbar,
  type FilterChipItem,
} from '@/components/layout/toolbar'
import { StatGrid, StatTile } from '@/components/layout/panel'
import { ErrorState, LoadingState, PageSkeleton } from '@/components/layout/state'
import { LibraryTable } from './library-table'
import { LibraryGallery } from './library-gallery'
import { LibraryEmptyState } from './library-empty-state'
import { filterRows, sortRows, type LibraryFilters, type SortDir, type SortKey } from './library-filters'
import { hasLibraryViewParams, loadLibraryView, saveLibraryView } from './library-view-state'
import { useLibraryRows, useRowTokens } from './use-library-rows'
import { buildSourceFacets, resolveSource, sourceFilterKeys } from '@/lib/source-catalog'
import { SelectionBar } from './selection-bar'
import { CollectionPicker } from './collection-picker'
import { TagPicker } from './tag-picker'
import type { RowMenuActions } from './row-context-menu'

const STATUS_OPTIONS = [
  { value: 'all', label: '全部状态' },
  { value: 'new', label: '待下载' },
  { value: 'done', label: '已完成' },
  { value: 'failed', label: '下载失败' },
]

const FLAG_OPTIONS = [
  { value: 'none', label: '不限标记' },
  { value: 'fav', label: '★ 收藏' },
  { value: 'towatch', label: '待看' },
  { value: 'watched', label: '已看' },
  { value: 'have', label: '在磁盘' },
  { value: 'miss', label: '未下载' },
  { value: 'rated', label: '已评分' },
  { value: 'top', label: '高分 ≥4★' },
  { value: 'today', label: '今日新增' },
]

const RES_OPTIONS = [
  { value: 'all', label: '全部' },
  { value: '1080', label: '1080p+' },
  { value: '720', label: '720p+' },
  { value: '4k', label: '4K+' },
  { value: 'portrait', label: '竖屏' },
]

const SORT_OPTIONS = [
  { value: 'rank:asc', label: '排名从高到低' },
  { value: 'views:desc', label: '观看最多' },
  { value: 'likes:desc', label: '点赞最多' },
  { value: 'rating:desc', label: '评分最高' },
  { value: 'duration:desc', label: '时长最长' },
  { value: 'first_seen:desc', label: '最新抓取' },
  { value: 'file_added_at:desc', label: '文件入库最新' },
  { value: 'file_size:desc', label: '文件最大' },
]

const STATUS_LABELS: Record<string, string> = Object.fromEntries(STATUS_OPTIONS.map(option => [option.value, option.label]))
const RES_LABELS: Record<string, string> = Object.fromEntries(RES_OPTIONS.map(option => [option.value, option.label]))

export function LibraryPage() {
  const { data, isLoading, error, refetch, isFetching } = useAppState()
  const showSyncing = useStableBusy(isFetching)
  const downloadMap = React.useMemo(
    () => new Map<string, DownloadItem>((data?.download?.items || []).map(item => [item.token, item])),
    [data?.download?.items],
  )
  const actions = useLibraryActions()
  const [searchParams, setSearchParams] = useSearchParams()
  const batchMode = searchParams.get('batch') === '1'
  const qc = useQueryClient()
  const [batchTokens, setBatchTokens] = React.useState<string[]>(() => {
    try {
      return (JSON.parse(sessionStorage.getItem('pektino.batchTokens') || '[]') as string[]).filter(Boolean)
    } catch {
      return []
    }
  })
  const batchSyncRef = React.useRef('')

  // 本批视图要跟着「新的一批」一起更新：任务一结束就换成本次的 token 并立刻拉一次最新状态。
  React.useEffect(() => {
    if (!batchMode) return
    const progress = data?.job?.progress
    const fromJob = (progress?.addedTokens || []).filter(Boolean)
    let stored: string[] = []
    try {
      stored = (JSON.parse(sessionStorage.getItem('pektino.batchTokens') || '[]') as string[]).filter(Boolean)
    } catch {}
    const next = fromJob.length ? fromJob : stored
    if (!next.length) return
    const key = `${progress?.finishedAt || 0}:${next.join(',')}`
    if (key === batchSyncRef.current) return
    batchSyncRef.current = key
    setBatchTokens(next)
    try {
      sessionStorage.setItem('pektino.batchTokens', JSON.stringify(next))
    } catch {}
    void qc.invalidateQueries({ queryKey: ['state'] })
  }, [batchMode, data?.job?.progress?.finishedAt, data?.job?.progress?.addedTokens, qc])

  const view = useUiStore(state => state.view)
  const setView = useUiStore(state => state.setView)
  const multi = useUiStore(state => state.multi)
  const setMulti = useUiStore(state => state.setMulti)
  const selected = useUiStore(state => state.selected)
  const setSelected = useUiStore(state => state.setSelected)
  const clearSelected = useUiStore(state => state.clearSelected)
  const toggleSelected = useUiStore(state => state.toggleSelected)
  const preview = usePreview()
  const previewToken = preview.session?.token ?? null

  const collectionId = Number(searchParams.get('collection')) || null
  const tagIds = React.useMemo(
    () => (searchParams.get('tags') || '').split(',').map(Number).filter(number => Number.isFinite(number) && number > 0),
    [searchParams],
  )
  const [query, setQuery] = React.useState(searchParams.get('q') || '')
  const deferredQuery = React.useDeferredValue(query)
  const [status, setStatus] = React.useState(searchParams.get('status') || 'all')
  const [source, setSource] = React.useState(searchParams.get('source') || 'all')
  const [flag, setFlag] = React.useState(searchParams.get('flag') || 'none')
  const [res, setRes] = React.useState(searchParams.get('res') || 'all')
  const [minDur, setMinDur] = React.useState(searchParams.get('minDur') || '')
  const [sortKey, setSortKey] = React.useState<SortKey>((searchParams.get('sort')?.split(':')[0] as SortKey) || 'first_seen')
  const [sortDir, setSortDir] = React.useState<SortDir>((searchParams.get('sort')?.split(':')[1] as SortDir) || 'desc')
  const [per, setPer] = React.useState(Number(searchParams.get('per')) || 50)
  const [page, setPage] = React.useState(1)
  const [filterOpen, setFilterOpen] = React.useState(false)
  const [viewOpen, setViewOpen] = React.useState(false)
  const tableCols = useUiStore(state => state.tableCols)
  const setTableCol = useUiStore(state => state.setTableCol)
  const resetTableCols = useUiStore(state => state.resetTableCols)
  const [pickerTokens, setPickerTokens] = React.useState<string[] | null>(null)
  const [tagPickerTokens, setTagPickerTokens] = React.useState<string[] | null>(null)

  const restoredView = React.useRef(false)
  React.useEffect(() => {
    if (restoredView.current) return
    restoredView.current = true
    if (hasLibraryViewParams(searchParams)) return
    const snapshot = loadLibraryView()
    if (!snapshot) return
    setQuery(snapshot.q)
    setStatus(snapshot.status)
    setSource(snapshot.source)
    setFlag(snapshot.flag)
    setRes(snapshot.res)
    setMinDur(snapshot.minDur)
    setSortKey(snapshot.sortKey)
    setSortDir(snapshot.sortDir)
    setPer(snapshot.per)
    setSearchParams(previous => {
      const next = new URLSearchParams(previous)
      if (snapshot.tagIds.length) next.set('tags', snapshot.tagIds.join(','))
      else next.delete('tags')
      if (snapshot.collectionId) next.set('collection', String(snapshot.collectionId))
      else next.delete('collection')
      return next
    }, { replace: true })
  }, [])

  React.useEffect(() => {
    saveLibraryView({ q: query, status, source, flag, res, minDur, sortKey, sortDir, tagIds, collectionId, per })
  }, [query, status, source, flag, res, minDur, sortKey, sortDir, tagIds, collectionId, per])

  React.useEffect(() => {
    const refresh = () => {
      void qc.invalidateQueries({ queryKey: ['library-rows'] })
      void qc.invalidateQueries({ queryKey: ['library-row-tokens'] })
    }
    // 从其他页面返回时保持筛选，但重新请求，避免展示旧的搜索结果。
    refresh()
    const onVisibility = () => {
      if (document.visibilityState === 'visible') refresh()
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [qc])

  const tagsQuery = useQuery<{ items: Array<{ id: number; name: string; color: string }> }>({
    queryKey: ['tags'],
    queryFn: async () => {
      const response = await fetch('/api/tags', { cache: 'no-store' })
      if (!response.ok) throw new Error('读取标签失败')
      return response.json()
    },
    staleTime: 5_000,
  })
  const collectionsQuery = useQuery<{ items: Array<{ id: number; name: string }> }>({
    queryKey: ['collections'],
    queryFn: async () => {
      const response = await fetch('/api/collections', { cache: 'no-store' })
      if (!response.ok) throw new Error('读取合集失败')
      return response.json()
    },
    staleTime: 5_000,
  })
  const collectionItems = useQuery<{ tokens: string[] }>({
    queryKey: ['collection-items', collectionId],
    queryFn: async () => {
      const response = await fetch(`/api/collections/items?id=${collectionId}`, { cache: 'no-store' })
      if (!response.ok) throw new Error('读取合集失败')
      return response.json()
    },
    enabled: Boolean(collectionId),
    staleTime: 3_000,
  })
  const collectionTokens = React.useMemo(() => new Set(collectionItems.data?.tokens || []), [collectionItems.data?.tokens])
  const collectionName = collectionsQuery.data?.items.find(collection => collection.id === collectionId)?.name
  const allTags = tagsQuery.data?.items || []
  const selectedTags = allTags.filter(tag => tagIds.includes(tag.id))
  const serverMode = !collectionId && !batchMode && per > 0
  const sourceCatalog = data?.sourceCatalog
  const sourceFacets = React.useMemo(
    () => buildSourceFacets(data?.rows || [], sourceCatalog || []),
    [data?.rows, sourceCatalog],
  )
  const sourceFacetKey = React.useMemo(
    () => sourceFacets.map(facet => `${facet.key}\u0000${facet.label}\u0000${facet.count}`).join('\u0001'),
    [sourceFacets],
  )
  const stableSourceFacets = React.useMemo(() => sourceFacets, [sourceFacetKey])
  const sourceKeys = React.useMemo(
    () => sourceFilterKeys(sourceCatalog || [], source),
    [sourceCatalog, source],
  )
  const sourceOptions = React.useMemo(() => {
    const options = [
      { value: 'all', label: '全部来源' },
      ...stableSourceFacets.map(facet => ({ value: facet.key, label: `${facet.label} · ${facet.count}` })),
    ]
    if (source !== 'all' && !options.some(option => option.value === source)) {
      const resolved = resolveSource(sourceCatalog || [], source)
      options.push({ value: source, label: `${resolved.label} · 0` })
    }
    return options
  }, [stableSourceFacets, source, sourceCatalog])

  React.useEffect(() => {
    if (source === 'all' || !sourceCatalog?.length) return
    const resolved = resolveSource(sourceCatalog, source)
    if (resolved.key !== source) setSource(resolved.key)
  }, [sourceCatalog, source])

  const baseRows = React.useMemo(
    () => collectionId ? (data?.rows || []).filter(row => collectionTokens.has(row.token)) : (data?.rows || []),
    [data?.rows, collectionId, collectionTokens],
  )
  const filters: LibraryFilters = { q: deferredQuery, status, source, sourceKeys, flag, res, minDur }
  const filtered = React.useMemo(() => {
    if (serverMode) return []
    return filterRows(baseRows, filters).filter(row => tagIds.every(id => (row.tags || []).some(tag => tag.id === id)))
  }, [baseRows, deferredQuery, status, source, sourceKeys, flag, res, minDur, serverMode, tagIds])
  const batchSet = React.useMemo(() => batchMode ? new Set(batchTokens) : null, [batchMode, batchTokens])
  const batchRows = React.useMemo(
    () => serverMode ? [] : (batchSet ? filtered.filter(row => batchSet.has(row.token)) : filtered),
    [filtered, batchSet, serverMode],
  )
  const sorted = React.useMemo(
    () => serverMode ? [] : sortRows(batchRows, sortKey, sortDir),
    [batchRows, sortKey, sortDir, serverMode],
  )
  const pages = per > 0 ? Math.max(1, Math.ceil(sorted.length / per)) : 1
  const safePage = Math.min(page, pages)
  const visible = per > 0 ? sorted.slice((safePage - 1) * per, safePage * per) : sorted

  const serverQuery = useLibraryRows({
    q: deferredQuery,
    status,
    source,
    flag,
    res,
    minDur,
    sort: sortKey,
    dir: sortDir,
    offset: Math.max(0, (page - 1) * per),
    limit: per,
    tags: tagIds.join(','),
  }, serverMode)
  const displayRows = serverMode ? (serverQuery.data?.rows || []) : visible
  const displayTotal = serverMode ? (serverQuery.data?.total || 0) : sorted.length
  const displayPages = serverMode ? Math.max(1, Math.ceil(displayTotal / per)) : pages
  const displayPage = Math.min(page, displayPages)

  React.useEffect(() => {
    scrollViewTop()
  }, [displayPage])

  const rowTokensQuery = useRowTokens({
    q: deferredQuery,
    status,
    source,
    flag,
    res,
    minDur,
    sort: sortKey,
    dir: sortDir,
    tags: tagIds.join(','),
  }, serverMode)
  const viewOrder = React.useMemo(() => {
    if (!serverMode) return sorted.map(row => row.token)
    const tokens = rowTokensQuery.data?.tokens
    return tokens && tokens.length ? tokens : displayRows.map(row => row.token)
  }, [serverMode, sorted, rowTokensQuery.data, displayRows])
  const viewRows = React.useMemo(() => {
    const map = new Map((data?.rows || []).map(row => [row.token, row]))
    return viewOrder.map(token => map.get(token)).filter((row): row is Row => Boolean(row))
  }, [data?.rows, viewOrder])
  const openPreviewList = React.useCallback((token: string, autoplay = false) => {
    const rows = [...viewRows]
    if (!rows.some(row => row.token === token)) {
      const current = (data?.rows || []).find(row => row.token === token)
      if (current) rows.unshift(current)
    }
    if (rows.length) preview.open(rows, token, { autoplay, source: 'library' })
  }, [preview, viewRows, data?.rows])

  React.useEffect(() => {
    if (preview.session?.source !== 'library' || !viewRows.length) return
    preview.refreshRows(viewRows)
  }, [preview.session?.source, viewRows, preview.refreshRows])

  const filtersMounted = React.useRef(false)
  React.useEffect(() => {
    if (!filtersMounted.current) {
      filtersMounted.current = true
      return
    }
    setPage(1)
  }, [deferredQuery, status, source, flag, res, minDur, per, sortKey, sortDir, tagIds, collectionId, batchMode])
  React.useEffect(() => {
    if (page > displayPages) setPage(displayPages)
  }, [page, displayPages])

  React.useEffect(() => {
    const next = new URLSearchParams(window.location.search)
    const put = (key: string, value: string, fallback: string) => {
      if (value && value !== fallback) next.set(key, value)
      else next.delete(key)
    }
    put('q', query, '')
    put('status', status, 'all')
    put('source', source, 'all')
    put('flag', flag, 'none')
    put('res', res, 'all')
    put('minDur', minDur, '')
    put('tags', tagIds.join(','), '')
    put('collection', collectionId ? String(collectionId) : '', '')
    put('per', String(per), '50')
    put('sort', `${sortKey}:${sortDir}`, 'first_seen:desc')
    if (next.toString() !== window.location.search.replace(/^\?/, '')) setSearchParams(next, { replace: true })
  }, [query, status, source, flag, res, minDur, per, sortKey, sortDir, setSearchParams, tagIds, collectionId])

  const filterCount = [flag !== 'none', res !== 'all', minDur !== '', tagIds.length > 0, Boolean(collectionId)].filter(Boolean).length

  const toggleTag = (id: number) => {
    setSearchParams(previous => {
      const next = new URLSearchParams(previous)
      const current = (next.get('tags') || '').split(',').filter(Boolean).map(Number)
      const out = current.includes(id) ? current.filter(value => value !== id) : [...current, id]
      if (out.length) next.set('tags', out.join(','))
      else next.delete('tags')
      next.delete('collection')
      return next
    })
  }

  const reset = () => {
    setQuery('')
    setStatus('all')
    setSource('all')
    setFlag('none')
    setRes('all')
    setMinDur('')
    setSortKey('first_seen')
    setSortDir('desc')
    setPage(1)
    setSearchParams(previous => {
      const next = new URLSearchParams(previous)
      next.delete('tags')
      next.delete('collection')
      return next
    })
  }

  const sort = (key: SortKey) => {
    if (key === sortKey) setSortDir(direction => (direction === 'asc' ? 'desc' : 'asc'))
    else {
      setSortKey(key)
      setSortDir(key === 'rank' || key === 'title' ? 'asc' : 'desc')
    }
  }

  const togglePage = (checked: boolean) => {
    const pageTokens = displayRows.map(row => row.token)
    const pageSet = new Set(pageTokens)
    if (checked) setSelected([...new Set([...selected, ...pageTokens])])
    else setSelected(selected.filter(token => !pageSet.has(token)))
  }

  const onFav = (row: Row) => {
    actions.fav([row.token], row.fav !== '1')
  }

  const scopeLabel = collectionId
    ? '移出合集'
    : tagIds.length > 1
      ? '移出所选标签'
      : tagIds.length === 1
        ? '移出标签'
        : ''

  const removeFromScope = async (tokens: string[]) => {
    if (!tokens.length || (!collectionId && !tagIds.length)) return
    const scopeName = collectionId
      ? `合集「${collectionName || '当前合集'}」`
      : tagIds.length > 1
        ? `所选 ${tagIds.length} 个标签`
        : `标签「${allTags.find(tag => tag.id === tagIds[0])?.name || '当前标签'}」`
    if (!(await confirmAction({
      title: `移出${collectionId ? '合集' : '标签'}`,
      description: `把已选 ${tokens.length} 条移出${scopeName}？条目本身不会被删除。`,
      confirmText: '移出',
    }))) return
    try {
      if (collectionId) {
        const result = await post<{ ok: boolean; error?: string }>('/api/collections', { action: 'remove', id: collectionId, tokens })
        if (!result.ok) throw new Error(result.error || '移出失败')
      } else {
        for (const id of tagIds) {
          const result = await post<{ ok: boolean; error?: string }>('/api/tags', { action: 'remove', id, tokens })
          if (!result.ok) throw new Error(result.error || '移出失败')
        }
      }
      toast.success(`已移出 ${tokens.length} 条`)
      clearSelected()
      void qc.invalidateQueries({ queryKey: ['state'] })
      void qc.invalidateQueries({ queryKey: ['collection-items'] })
      void qc.invalidateQueries({ queryKey: ['library-rows'] })
    } catch (error) {
      toast.error((error as Error).message)
    }
  }

  const menu: RowMenuActions = {
    open: openPreviewList,
    download: async row => {
      if (row.file_name || row.status === 'done') {
        toast.info('该条目已有本地文件')
        return
      }
      if (row.download_kind === 'torrent' || row.url?.toLowerCase().startsWith('magnet:')) {
        toast.error('暂不支持磁力链接')
        return
      }
      await actions.download([row.token])
    },
    fav: row => actions.fav([row.token], row.fav !== '1'),
    collection: row => setPickerTokens([row.token]),
    tag: row => setTagPickerTokens([row.token]),
    watched: row => actions.watched([row.token], !row.last_play),
    rate: (row, value) => actions.rate([row.token], value),
    recycle: async row => {
      if (await confirmAction({
        title: '移入回收站',
        description: `删除「${row.title?.trim() || row.token}」？可在回收站恢复。`,
        confirmText: '移入回收站',
        danger: true,
      })) {
        actions.recycle([row.token])
      }
    },
    copy: (row, kind) => actions.copy([row.token], data?.rows || [], kind),
    reveal: row => actions.reveal(row.token),
    markDone: row => actions.mark([row.token], 'done'),
    removeFromScope: scopeLabel ? row => void removeFromScope([row.token]) : undefined,
    removeFromScopeLabel: scopeLabel || undefined,
  }

  const bulkDownload = async () => {
    const rows = (data?.rows || []).filter(row => selected.includes(row.token))
    const eligible = rows.filter(row => {
      if (row.file_name || row.status === 'done') return false
      const download = downloadMap.get(row.token)
      if (download && isDownloadBusy(row, download)) return false
      return Boolean(row.url)
    })
    const noUrl = rows.filter(row => !row.file_name && row.status !== 'done' && !row.url).length
    if (!eligible.length) {
      toast.info(`没有可下载的条目（已有文件或已在队列中${noUrl ? `，${noUrl} 条无播放地址` : ''}）`)
      return
    }
    const skipped = rows.length - eligible.length
    await actions.download(eligible.map(row => row.token))
    if (skipped > 0) toast.info(`已跳过 ${skipped} 条（已有文件 / 已在队列 / 无播放地址）`)
  }
  const bulkRecycle = async () => {
    if (await confirmAction({
      title: '移入回收站',
      description: `把已选 ${selected.length} 条移入回收站？可在回收站恢复。`,
      confirmText: '移入回收站',
      danger: true,
    })) {
      actions.recycle(selected)
    }
  }

  const fetchPlayablePool = React.useCallback(async (): Promise<Row[]> => {
    const out: Row[] = []
    const limit = 200
    let offset = 0
    let total = Infinity
    while (offset < total) {
      const params = new URLSearchParams({
        q: deferredQuery,
        status,
        source,
        flag,
        res,
        minDur: String(minDur || 0),
        sort: sortKey,
        dir: sortDir,
        offset: String(offset),
        limit: String(limit),
        tags: tagIds.join(','),
      })
      const response = await fetch(`/api/rows?${params.toString()}`, { cache: 'no-store' })
      if (!response.ok) throw new Error('读取媒体库失败')
      const payload = await response.json() as { rows?: Row[]; total?: number }
      const rows = payload.rows || []
      total = Number(payload.total) || 0
      for (const row of rows) {
        if (row.file_name) out.push(row)
      }
      if (!rows.length) break
      offset += rows.length
    }
    return out
  }, [deferredQuery, status, source, flag, res, minDur, sortKey, sortDir, tagIds])

  const gachaBusy = React.useRef(false)
  const gacha = async () => {
    if (gachaBusy.current) return
    let all: Row[]
    if (serverMode) {
      gachaBusy.current = true
      try {
        all = await fetchPlayablePool()
      } catch (gachaError) {
        toast.error((gachaError as Error).message)
        return
      } finally {
        gachaBusy.current = false
      }
    } else {
      const poolSource = sorted.length ? sorted : displayRows
      all = poolSource.filter(row => row.file_name)
    }
    if (!all.length) {
      toast.error('当前筛选结果里没有可播放的本地条目')
      return
    }
    const pool = previewToken ? all.filter(row => row.token !== previewToken) : all
    const list = pool.length ? pool : all
    const picked = list[Math.floor(Math.random() * list.length)]
    preview.open(list, picked.token, { autoplay: true, source: 'gacha' })
  }

  React.useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || !multi) return
      if (document.querySelectorAll('[role="dialog"]').length > 0) return
      event.preventDefault()
      setMulti(false)
      clearSelected()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [multi, setMulti, clearSelected])

  React.useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.ctrlKey || event.metaKey || event.altKey || event.key.toLowerCase() !== 'r') return
      const target = event.target as HTMLElement | null
      if (target instanceof Element && target.closest('input,textarea,select,[contenteditable]')) return
      const dialogs = document.querySelectorAll('[role="dialog"]').length
      if (previewToken ? dialogs > 1 : dialogs > 0) return
      event.preventDefault()
      void gacha()
      const active = document.activeElement as HTMLElement | null
      if (active && active !== document.body) active.blur()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [previewToken, data?.rows])

  const addedTokens = React.useMemo(() => {
    const fromJob = (data?.job?.progress?.addedTokens || []).filter(Boolean)
    if (fromJob.length) return fromJob
    try {
      return (JSON.parse(sessionStorage.getItem('pektino.batchTokens') || '[]') as string[]).filter(Boolean)
    } catch {
      return []
    }
  }, [data?.job?.progress?.addedTokens])

  const enterBatch = () => {
    if (!addedTokens.length) return
    setQuery('')
    setStatus('all')
    setSource('all')
    setFlag('none')
    setRes('all')
    setMinDur('')
    try {
      sessionStorage.setItem('pektino.batchTokens', JSON.stringify(addedTokens))
    } catch {}
    const next = new URLSearchParams(searchParams)
    next.set('batch', '1')
    setSearchParams(next)
  }
  const exitBatch = () => {
    const next = new URLSearchParams(searchParams)
    next.delete('batch')
    setSearchParams(next)
  }

  if (isLoading) return <PageSkeleton rows={6} stats />
  if (error) {
    return (
      <Page>
        <PageHeader title="媒体库" />
        <PageBody>
          <ErrorState title="读取台账失败" error={error} onRetry={() => void refetch()} busy={isFetching} />
        </PageBody>
      </Page>
    )
  }

  const stats = data?.stats
  const sourceLabel = source === 'all'
    ? '全部来源'
    : (stableSourceFacets.find(facet => facet.key === source)?.label || resolveSource(sourceCatalog || [], source).label)
  const flagLabel = FLAG_OPTIONS.find(option => option.value === flag)?.label || '不限标记'

  const filterChips: FilterChipItem[] = []
  if (query) filterChips.push({ key: 'q', label: `搜索「${query}」`, onClear: () => setQuery('') })
  if (status !== 'all') filterChips.push({ key: 'status', label: STATUS_LABELS[status] || status, onClear: () => setStatus('all') })
  if (source !== 'all') filterChips.push({ key: 'source', label: sourceLabel, onClear: () => setSource('all') })
  if (flag !== 'none') filterChips.push({ key: 'flag', label: flagLabel, onClear: () => setFlag('none') })
  if (res !== 'all') filterChips.push({ key: 'res', label: RES_LABELS[res] || res, onClear: () => setRes('all') })
  if (minDur !== '') filterChips.push({ key: 'minDur', label: `≥${minDur} 分钟`, onClear: () => setMinDur('') })
  if (collectionId && collectionName) {
    filterChips.push({
      key: 'collection',
      label: `合集「${collectionName}」`,
      onClear: () => setSearchParams(previous => {
        const next = new URLSearchParams(previous)
        next.delete('collection')
        return next
      }),
    })
  }
  for (const tag of selectedTags) {
    filterChips.push({
      key: `tag-${tag.id}`,
      label: `标签「${tag.name}」`,
      onClear: () => setSearchParams(previous => {
        const next = new URLSearchParams(previous)
        const current = (next.get('tags') || '').split(',').filter(Boolean).map(Number).filter(id => id !== tag.id)
        if (current.length) next.set('tags', current.join(','))
        else next.delete('tags')
        return next
      }),
    })
  }

  return (
    <Page>
      <PageHeader
        title="媒体库"
        meta={showSyncing ? <span className="text-primary" title="后台自动刷新，不影响当前操作">同步中…</span> : undefined}
        actions={
          <>
            <Popover open={filterOpen} onOpenChange={setFilterOpen}>
              <PopoverTrigger asChild>
                <Button
                  size="sm"
                  variant="outline"
                  className={cn(filterCount > 0 && 'border-primary-soft-border text-primary')}
                >
                  <SlidersHorizontal className="size-3.5" /> 筛选
                  {filterCount > 0 ? ` ${filterCount}` : ''}
                </Button>
              </PopoverTrigger>
              <PopoverContent className="max-h-[70vh] w-[340px] overflow-auto p-3">
                <div className="space-y-3">
                  <div>
                    <div className="ui-field-label mb-1.5">标记</div>
                    <Select value={flag} onValueChange={setFlag} options={FLAG_OPTIONS} className="w-full" aria-label="标记" />
                  </div>
                  <div>
                    <div className="ui-field-label mb-1.5">分辨率</div>
                    <Select value={res} onValueChange={setRes} options={RES_OPTIONS} className="w-full" aria-label="分辨率" />
                  </div>
                  <div>
                    <div className="ui-field-label mb-1.5">最短时长</div>
                    <div className="flex items-center gap-2">
                      <Input type="number" min={0} value={minDur} onChange={event => setMinDur(event.target.value)} placeholder="不限" />
                      <span className="text-meta text-subtle">分钟</span>
                    </div>
                  </div>
                  <div>
                    <div className="ui-field-label mb-1.5">排序</div>
                    <Select
                      value={`${sortKey}:${sortDir}`}
                      onValueChange={value => {
                        const [nextKey, nextDir] = value.split(':') as [SortKey, SortDir]
                        setSortKey(nextKey)
                        setSortDir(nextDir)
                      }}
                      options={SORT_OPTIONS}
                      className="w-full"
                      aria-label="排序"
                    />
                  </div>
                  <div>
                    <div className="ui-field-label mb-1.5">合集</div>
                    <div className="max-h-[150px] space-y-0.5 overflow-auto">
                      <button
                        type="button"
                        className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-caption hover:bg-surface-2"
                        onClick={() => setSearchParams(previous => {
                          const next = new URLSearchParams(previous)
                          next.delete('collection')
                          return next
                        })}
                      >
                        全部合集
                      </button>
                      {(collectionsQuery.data?.items || []).map(collection => (
                        <button
                          key={collection.id}
                          type="button"
                          className={cn(
                            'flex w-full items-center rounded-md px-2 py-1.5 text-left text-caption hover:bg-surface-2',
                            collectionId === collection.id && 'bg-surface-2 text-primary',
                          )}
                          onClick={() => setSearchParams(previous => {
                            const next = new URLSearchParams(previous)
                            next.set('collection', String(collection.id))
                            return next
                          })}
                        >
                          {collection.name}
                        </button>
                      ))}
                    </div>
                  </div>
                  <div>
                    <div className="mb-1 flex items-center justify-between">
                      <span className="ui-field-label">标签（多选为交集）</span>
                      {tagIds.length ? (
                        <button
                          type="button"
                          className="text-meta text-primary"
                          onClick={() => setSearchParams(previous => {
                            const next = new URLSearchParams(previous)
                            next.delete('tags')
                            return next
                          })}
                        >
                          清空
                        </button>
                      ) : null}
                    </div>
                    <div className="max-h-[170px] space-y-1 overflow-auto">
                      {allTags.map(tag => (
                        <label key={tag.id} className="flex cursor-pointer items-center gap-2 rounded-lg px-1.5 py-1 text-caption hover:bg-surface-2">
                          <Checkbox checked={tagIds.includes(tag.id)} onCheckedChange={() => toggleTag(tag.id)} />
                          <span className="size-2 rounded-full" style={{ background: tag.color || 'var(--primary)' }} />
                          <span className="truncate">{tag.name}</span>
                        </label>
                      ))}
                      {!allTags.length ? <div className="py-3 text-center text-meta text-subtle">还没有标签</div> : null}
                    </div>
                  </div>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="w-full"
                    onClick={() => {
                      setFlag('none')
                      setRes('all')
                      setMinDur('')
                      setSearchParams(previous => {
                        const next = new URLSearchParams(previous)
                        next.delete('tags')
                        next.delete('collection')
                        return next
                      })
                    }}
                  >
                    <RotateCcw className="size-3.5" /> 重置筛选
                  </Button>
                </div>
              </PopoverContent>
            </Popover>

            <SegmentedControl
              value={view}
              items={[
                { value: 'table', label: '表格', icon: Table2 },
                { value: 'gallery', label: '画廊', icon: LayoutGrid },
              ]}
              onChange={setView}
              ariaLabel="视图"
            />
            <IconButton
              label={multi ? '退出多选' : '多选'}
              size="sm"
              className={cn(multi && 'border-primary-soft-border text-primary')}
              onClick={() => setMulti(!multi)}
            >
              <ListChecks className="size-3.5" />
            </IconButton>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" aria-label="更多操作">
                  <MoreHorizontal className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => void gacha()}>
                  <Sparkles className="size-3.5" /> 抽一卡
                  <span className="ml-auto text-meta text-subtle">R</span>
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => { setStatus('all'); setFlag('towatch') }}>
                  <CalendarClock className="size-3.5" /> 待看
                </DropdownMenuItem>
                {addedTokens.length && !batchMode ? (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem onSelect={enterBatch}>
                      <Layers className="size-3.5" /> 本批新增 {addedTokens.length}
                    </DropdownMenuItem>
                  </>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <PageToolbar>
        <StatGrid>
          <StatTile
            icon={Library}
            label="总数"
            value={formatCount(stats?.total || 0)}
            sub={`今日 +${stats?.todayAdded || 0}`}
            active={status === 'all' && flag === 'none'}
            onClick={() => { setStatus('all'); setFlag('none') }}
          />
          <StatTile
            icon={Download}
            label="待下载"
            value={formatCount(stats?.new || 0)}
            active={status === 'new'}
            onClick={() => { setStatus('new'); setFlag('none') }}
          />
          <StatTile
            icon={FolderCheck}
            label="在磁盘"
            value={formatCount(stats?.downloaded || 0)}
            sub={`磁盘 ${Number(stats?.diskGB || 0).toFixed(1)} GB`}
            active={flag === 'have'}
            onClick={() => { setStatus('all'); setFlag('have') }}
          />
          <StatTile
            icon={Heart}
            label="收藏"
            value={formatCount(stats?.favorites || 0)}
            tone="danger"
            active={flag === 'fav'}
            onClick={() => { setStatus('all'); setFlag('fav') }}
          />
        </StatGrid>

        <Toolbar className="mt-2">
          <SearchField
            value={query}
            onValueChange={setQuery}
            placeholder="查询 token / 标题 / 来源 / 分辨率"
            ariaLabel="搜索条目"
          />
          <Select value={status} onValueChange={setStatus} options={STATUS_OPTIONS} className="w-[116px]" aria-label="状态" />
          <Select value={source} onValueChange={setSource} options={sourceOptions} className="w-[180px]" aria-label="来源" />
          {view === 'table' ? (
            <Popover open={viewOpen} onOpenChange={setViewOpen}>
              <PopoverTrigger asChild>
                <Button size="sm" variant="outline">
                  <Columns3 className="size-3.5" /> 视图
                </Button>
              </PopoverTrigger>
              <PopoverContent className="w-[240px] p-3">
                <div className="space-y-1.5">
                  <div className="ui-field-label">表格列</div>
                  {(Object.keys(TABLE_COL_LABELS) as TableColKey[]).map(key => (
                    <label key={key} className="flex cursor-pointer items-center justify-between gap-2 text-caption">
                      <span>{TABLE_COL_LABELS[key]}</span>
                      <Checkbox
                        checked={tableCols[key]?.visible !== false}
                        onCheckedChange={checked => setTableCol(key, { visible: checked === true })}
                      />
                    </label>
                  ))}
                  <Button size="sm" variant="ghost" className="w-full" onClick={resetTableCols}>
                    <RotateCcw className="size-3.5" /> 恢复默认列
                  </Button>
                </div>
              </PopoverContent>
            </Popover>
          ) : null}
        </Toolbar>

        <FilterChips items={filterChips} onReset={reset} className="mt-2" />
      </PageToolbar>

      <PageBody scroll={view === 'gallery'} className={view === 'table' ? 'px-5 pb-4' : undefined}>
        {batchMode ? (
          <div className="tone-primary mb-2 flex items-center gap-2 rounded-control border px-3 py-2 text-caption">
            临时视图：本批新增 {batchSet?.size || 0} 条
            <Button size="sm" variant="ghost" className="ml-auto" onClick={exitBatch}>退出本批</Button>
          </div>
        ) : null}
        {serverMode && serverQuery.isError ? (
          <ErrorState
            title="列表加载失败"
            error={serverQuery.error}
            onRetry={() => void serverQuery.refetch()}
            busy={serverQuery.isFetching}
            className="mb-2"
          />
        ) : null}
        {serverMode && serverQuery.isLoading ? (
          <LoadingState label="读取媒体库…" />
        ) : !displayRows.length ? (
          <LibraryEmptyState
            hasData={Number(stats?.total || 0) > 0}
            hasFilters={filterChips.length > 0}
            scope={collectionId ? '合集' : tagIds.length ? '标签' : null}
            onClear={reset}
          />
        ) : view === 'table' ? (
          <LibraryTable
            rows={displayRows}
            selected={selected}
            onToggle={toggleSelected}
            onTogglePage={togglePage}
            onOpen={openPreviewList}
            onFav={onFav}
            onRate={menu.rate}
            multi={multi}
            downloads={downloadMap}
            media={data?.media}
            menu={menu}
            sortKey={sortKey}
            sortDir={sortDir}
            onSort={sort}
          />
        ) : (
          <LibraryGallery
            rows={displayRows}
            downloads={downloadMap}
            media={data?.media}
            selected={selected}
            onToggle={toggleSelected}
            onOpen={openPreviewList}
            onFav={onFav}
            onRate={menu.rate}
            onDownload={menu.download}
            menu={menu}
          />
        )}
      </PageBody>

      <PageFooter>
        <Pagination
          page={displayPage}
          pages={displayPages}
          total={displayTotal}
          pageSize={per}
          pageSizeOptions={[25, 50, 100, 200, 0]}
          onPage={setPage}
          onPageSize={size => setPer(size)}
        />
      </PageFooter>

      <SelectionBar
        count={multi ? selected.length : 0}
        onDownload={bulkDownload}
        onCollection={() => setPickerTokens(selected)}
        onTag={() => setTagPickerTokens(selected)}
        onRecycle={bulkRecycle}
        onFav={() => actions.fav(selected, true)}
        onWatched={() => actions.watched(selected, true)}
        onMarkDone={() => actions.mark(selected, 'done')}
        onCopy={kind => actions.copy(selected, data?.rows || [], kind)}
        onClear={clearSelected}
        scopeAction={scopeLabel ? { label: scopeLabel, onAction: () => void removeFromScope(selected) } : undefined}
      />

      <CollectionPicker
        open={pickerTokens !== null}
        tokens={pickerTokens || []}
        onOpenChange={open => { if (!open) setPickerTokens(null) }}
      />
      <TagPicker
        open={tagPickerTokens !== null}
        tokens={tagPickerTokens || []}
        onOpenChange={open => { if (!open) setTagPickerTokens(null) }}
      />
    </Page>
  )
}
