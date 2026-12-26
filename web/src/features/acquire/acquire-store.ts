import { create } from 'zustand'
import type { Row } from '@/types'
import { post } from '@/lib/api'
import { useClientTasks } from '@/features/tasks/client-tasks'

export type LinkPreviewItem = {
  url: string
  ok: boolean
  error?: string
  hint?: { kind: string; text: string; actions?: string[] }
  source: string
  sourceLabel?: string
  engine?: string
  site?: string
  row?: Row
  playlist?: boolean
  playlistCount?: number
  duplicate: boolean
  duplicateToken?: string
  probed?: boolean
  online?: boolean
  size?: number
  contentType?: string
  mode?: string
  range?: boolean
  probeError?: string
}

type LinkPreviewState = {
  url: string
  allowWeb: boolean
  previewing: boolean
  items: LinkPreviewItem[]
  selected: Set<string>
  setUrl: (value: string) => void
  setAllowWeb: (value: boolean) => void
  setSelected: (value: Set<string>) => void
  preview: (urls: string[], allowWeb: boolean) => Promise<void>
  clearPreview: () => void
  reset: () => void
}

const TASK_ID = 'client-link-preview'
let previewSequence = 0

function failedItem(url: string, error: unknown): LinkPreviewItem {
  return {
    url,
    ok: false,
    source: 'other',
    duplicate: false,
    error: error instanceof Error ? error.message : String(error),
  }
}

export const useAcquireLinkStore = create<LinkPreviewState>((set, get) => ({
  url: '',
  allowWeb: false,
  previewing: false,
  items: [],
  selected: new Set(),

  setUrl: url => set({ url }),
  setAllowWeb: allowWeb => set({ allowWeb }),
  setSelected: selected => set({ selected }),

  preview: async (urls, allowWeb) => {
    if (get().previewing) return
    const sequence = ++previewSequence
    const total = urls.length
    const results = new Array<LinkPreviewItem | undefined>(total)
    let done = 0
    let next = 0
    set({ previewing: true, items: [], selected: new Set(), allowWeb })
    useClientTasks.getState().upsert({
      id: TASK_ID,
      kind: 'scrape',
      title: '链接解析',
      subtitle: `0/${total}`,
      state: 'running',
      progress: { done: 0, total, percent: 0, indeterminate: false },
      href: '/acquire?mode=link',
    })

    const updateTask = (state: 'running' | 'succeeded' | 'failed') => {
      useClientTasks.getState().upsert({
        id: TASK_ID,
        kind: 'scrape',
        title: '链接解析',
        subtitle: `${done}/${total}`,
        state,
        progress: { done, total, percent: total ? Math.round(done / total * 100) : 0, indeterminate: false },
        href: '/acquire?mode=link',
      })
    }

    const worker = async () => {
      while (true) {
        const index = next++
        if (index >= total) return
        const url = urls[index]
        try {
          const result = await post<{ ok: boolean; items?: LinkPreviewItem[]; error?: string }>('/api/linkgrabber/preview', {
            urls: [url],
            allowWeb,
          })
          if (!result.ok) throw new Error(result.error || '预览失败')
          results[index] = result.items?.[0] || failedItem(url, '没有返回解析结果')
        } catch (error) {
          results[index] = failedItem(url, error)
        }
        done++
        set({
          items: results.filter((item): item is LinkPreviewItem => Boolean(item)),
        })
        updateTask('running')
      }
    }

    const workers = Array.from({ length: Math.min(3, total) }, () => worker())
    await Promise.all(workers)

    const items = results.filter((item): item is LinkPreviewItem => Boolean(item))
    const selected = new Set(items.filter(item => item.ok && !item.duplicate).map(item => item.url))
    const failed = items.every(item => !item.ok)
    set({ previewing: false, items, selected })
    updateTask(failed ? 'failed' : 'succeeded')
    window.setTimeout(() => {
      if (previewSequence !== sequence) return
      useClientTasks.getState().remove(TASK_ID)
    }, 15_000)
  },

  clearPreview: () => set({ items: [], selected: new Set() }),

  reset: () => {
    useClientTasks.getState().remove(TASK_ID)
    set({ url: '', allowWeb: false, previewing: false, items: [], selected: new Set() })
  },
}))
