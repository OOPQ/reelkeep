import { describe, expect, it } from 'vitest'
import { NAV_GROUPS, NAV_ITEMS, PAGE_LABELS, pageLabel } from './nav'

describe('nav', () => {
  it('keeps the three navigation groups', () => {
    expect(NAV_GROUPS.map(group => group.id)).toEqual(['browse', 'organize', 'system'])
  })

  it('has unique keys and routes for every item', () => {
    const keys = NAV_ITEMS.map(item => item.key)
    const routes = NAV_ITEMS.map(item => item.to)
    expect(new Set(keys).size).toBe(keys.length)
    expect(new Set(routes).size).toBe(routes.length)
    expect(NAV_ITEMS).toHaveLength(9)
    expect(NAV_ITEMS.slice(0, 5).map(item => item.to)).toEqual(['/acquire', '/inbox', '/queue', '/', '/history'])
    const taxonomy = NAV_ITEMS.find(item => item.key === 'taxonomy')
    expect(taxonomy?.matchPaths).toEqual(['/collections', '/tags'])
  })

  it('labels known and nested routes', () => {
    expect(PAGE_LABELS['/queue']).toBe('下载队列')
    expect(pageLabel('/')).toBe('媒体库')
    expect(pageLabel('/collections/12')).toBe('分类')
    expect(pageLabel('/tags')).toBe('分类')
    expect(pageLabel('/unknown')).toBe('媒体库')
  })
})
