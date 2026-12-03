import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { GalleryLayout } from '@/lib/gallery-layout'

export type ViewMode = 'table' | 'gallery'
export type Theme = 'dark' | 'light'
export type Density = 'compact' | 'cozy' | 'large'
export type TableColKey = 'cover' | 'title' | 'tags' | 'rank' | 'duration' | 'res' | 'size' | 'views' | 'likes' | 'rating' | 'first_seen' | 'file_added_at' | 'status'

export const TABLE_COL_LABELS: Record<TableColKey, string> = {
  cover: '封面',
  title: '标题',
  tags: '标签',
  rank: '排名',
  duration: '时长',
  res: '分辨率',
  size: '文件大小',
  views: '观看',
  likes: '点赞',
  rating: '评分',
  first_seen: '发现',
  file_added_at: '文件入库',
  status: '状态',
}

export type TableColSetting = { visible: boolean; width: number }

const DEFAULT_TABLE_COLS: Record<TableColKey, TableColSetting> = {
  cover: { visible: true, width: 216 },
  title: { visible: true, width: 320 },
  tags: { visible: true, width: 170 },
  rank: { visible: true, width: 64 },
  duration: { visible: true, width: 78 },
  res: { visible: true, width: 94 },
  size: { visible: true, width: 86 },
  views: { visible: true, width: 76 },
  likes: { visible: true, width: 76 },
  rating: { visible: true, width: 92 },
  first_seen: { visible: true, width: 108 },
  file_added_at: { visible: true, width: 118 },
  status: { visible: true, width: 74 },
}

type UiState = {
  sidebarCollapsed: boolean
  view: ViewMode
  theme: Theme
  density: Density
  galleryLayout: GalleryLayout
  multi: boolean
  tableCols: Record<TableColKey, TableColSetting>
  longPressRate: number
  coverRev: number
  previewInfoOpen: boolean
  selected: string[]
  toggleSidebar: () => void
  setView: (view: ViewMode) => void
  setTheme: (theme: Theme) => void
  setDensity: (density: Density) => void
  setGalleryLayout: (layout: GalleryLayout) => void
  setLongPressRate: (rate: number) => void
  bumpCoverRev: () => void
  setPreviewInfoOpen: (open: boolean) => void
  setMulti: (multi: boolean) => void
  setTableCol: (key: TableColKey, patch: Partial<TableColSetting>) => void
  resetTableCols: () => void
  toggleSelected: (token: string) => void
  setSelected: (tokens: string[]) => void
  clearSelected: () => void
}

function applyTheme(theme: Theme) {
  if (typeof document === 'undefined') return
  document.documentElement.classList.toggle('dark', theme === 'dark')
  document.documentElement.classList.toggle('light', theme === 'light')
  try { localStorage.setItem('pektino.theme', theme) } catch (e) {}
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      sidebarCollapsed: false,
      view: 'gallery',
      theme: 'dark',
      density: 'large',
      galleryLayout: 'grid',
      multi: false,
      tableCols: DEFAULT_TABLE_COLS,
      longPressRate: 2,
      coverRev: 0,
      previewInfoOpen: true,
      selected: [],
      toggleSidebar: () => set(s => ({ sidebarCollapsed: !s.sidebarCollapsed })),
      setView: view => set({ view }),
      setTheme: theme => {
        applyTheme(theme)
        set({ theme })
      },
      setDensity: density => set({ density }),
      setGalleryLayout: galleryLayout => set({ galleryLayout }),
      setLongPressRate: longPressRate => set({ longPressRate }),
      bumpCoverRev: () => set(s => ({ coverRev: s.coverRev + 1 })),
      setPreviewInfoOpen: previewInfoOpen => set({ previewInfoOpen }),
      setMulti: multi => set(multi ? { multi } : { multi, selected: [] }),
      setTableCol: (key, patch) => set(s => ({
        tableCols: { ...s.tableCols, [key]: { ...s.tableCols[key], ...patch } },
      })),
      resetTableCols: () => set({ tableCols: DEFAULT_TABLE_COLS }),
      toggleSelected: token => set(s => ({
        selected: s.selected.includes(token) ? s.selected.filter(t => t !== token) : [...s.selected, token],
      })),
      setSelected: tokens => set({ selected: tokens }),
      clearSelected: () => set({ selected: [] }),
    }),
    {
      name: 'pektino.ui',
      version: 3,
      migrate: (persisted, version) => {
        const state = { ...(persisted as object) } as UiState
        if (version < 2) {
          state.view = 'gallery'
        }
        if (version < 3) {
          state.tableCols = {
            ...state.tableCols,
            cover: { ...(state.tableCols?.cover || {}), width: 216 },
          }
        }
        return state
      },
      partialize: s => ({ sidebarCollapsed: s.sidebarCollapsed, view: s.view, theme: s.theme, density: s.density, galleryLayout: s.galleryLayout, longPressRate: s.longPressRate, coverRev: s.coverRev, previewInfoOpen: s.previewInfoOpen, tableCols: s.tableCols }),
      onRehydrateStorage: () => state => {
        if (state) applyTheme(state.theme)
      },
    },
  ),
)
