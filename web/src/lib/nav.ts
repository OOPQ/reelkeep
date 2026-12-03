import {
  Download,
  FolderInput,
  History,
  Inbox,
  Layers,
  Library,
  Settings,
  Trash2,
  Wrench,
  type LucideIcon,
} from 'lucide-react'

export type NavCountKey = 'queue' | 'inbox' | 'bin'

export type NavItem = {
  to: string
  label: string
  icon: LucideIcon
  key: string
  countKey?: NavCountKey
  /** 同一个入口覆盖的额外路径（例如分类同时覆盖 /tags）。 */
  matchPaths?: string[]
  /** 命令面板搜索关键词，不显示在侧栏。 */
  keywords?: string[]
}

export type NavGroup = {
  id: string
  label: string
  items: NavItem[]
}

export const NAV_GROUPS: NavGroup[] = [
  {
    id: 'browse',
    label: '浏览',
    items: [
      { to: '/', label: '媒体库', icon: Library, key: 'library' },
      { to: '/history', label: '历史', icon: History, key: 'history' },
      { to: '/queue', label: '下载队列', icon: Download, key: 'queue', countKey: 'queue' },
      { to: '/acquire', label: '获取', icon: FolderInput, key: 'acquire' },
      { to: '/inbox', label: '采集箱', icon: Inbox, key: 'inbox', countKey: 'inbox' },
    ],
  },
  {
    id: 'organize',
    label: '整理',
    items: [
      {
        to: '/collections',
        label: '分类',
        icon: Layers,
        key: 'taxonomy',
        matchPaths: ['/collections', '/tags'],
        keywords: ['合集', '标签'],
      },
      { to: '/bin', label: '回收站', icon: Trash2, key: 'bin', countKey: 'bin' },
    ],
  },
  {
    id: 'system',
    label: '系统',
    items: [
      { to: '/maintenance', label: '维护', icon: Wrench, key: 'maintenance' },
      { to: '/settings', label: '设置', icon: Settings, key: 'settings' },
    ],
  },
]

export const NAV_ITEMS = NAV_GROUPS.flatMap(group => group.items)

export const PAGE_LABELS: Record<string, string> = {
  '/': '媒体库',
  '/library': '媒体库',
  '/history': '浏览历史',
  '/queue': '下载队列',
  '/acquire': '获取数据',
  '/charts': '获取数据',
  '/inbox': '采集箱',
  '/collections': '分类',
  '/tags': '分类',
  '/maintenance': '维护中心',
  '/diagnostics': '诊断',
  '/bin': '回收站',
  '/settings': '设置',
}

export function pageLabel(pathname: string): string {
  if (PAGE_LABELS[pathname]) return PAGE_LABELS[pathname]
  if (pathname.startsWith('/collections/')) return '分类'
  if (pathname.startsWith('/settings')) return '设置'
  return '媒体库'
}
