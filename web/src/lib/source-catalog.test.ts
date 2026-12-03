import { describe, expect, it } from 'vitest'
import type { Row, SourceCatalogItem } from '@/types'
import {
  buildSourceFacets,
  canonicalSourceKey,
  buildSourceIndex,
  resolveSource,
  sourceFilterKeys,
  sourceLabelMap,
} from './source-catalog'

const baseRow: Row = {
  token: '', status: 'new', fav: '0', rank: '', page: '', duration: '', seconds: '', res: '',
  views: '', likes: '', uploaded: '', url: '', page_url: '', site: '', source: '', source_id: '',
  title: '', cover_url: '', download_kind: '', download_headers: '', extra: '', first_seen: '',
  last_seen: '', sent_at: '', note: '', file_name: '', file_path: '', file_size: '', file_date: '',
  play_count: '0', last_play: '', rating: '0',
}

function row(token: string, source: string, status = 'new'): Row {
  return { ...baseRow, token, source, status }
}

const catalog: SourceCatalogItem[] = [
  { key: 'qise', label: 'Qise / 91', kind: 'builtin', enabled: true, aliases: ['qise-video'], ranks: [{ key: 'latest', label: '最新' }] },
  { key: 'youtube', label: 'YouTube', kind: 'provider', enabled: true },
  { key: 'local', label: '本地', kind: 'internal', enabled: true },
  { key: 'other', label: '其他', kind: 'internal', enabled: true },
]

describe('source-catalog', () => {
  it('dedupes aliases and excludes recycled rows', () => {
    const rows = [
      row('qise@1', 'qise'),
      row('qise-video@1', 'qise-video'),
      row('yt@1', 'youtube'),
      row('empty@1', ''),
      row('recycled@1', 'qise', 'recycled'),
    ]
    const facets = buildSourceFacets(rows, catalog)
    const byKey = new Map(facets.map(f => [f.key, f]))
    expect(facets[0].key).toBe('qise')
    expect([...byKey.keys()].sort()).toEqual(['qise', 'unknown', 'youtube'])
    expect(byKey.get('qise')).toMatchObject({ count: 2, label: 'Qise / 91' })
    expect(byKey.get('youtube')).toMatchObject({ count: 1, label: 'YouTube' })
    expect(byKey.get('unknown')).toMatchObject({ count: 1, label: '未标记来源' })
  })

  it('resolves aliases and builds filter keys', () => {
    const resolved = resolveSource(catalog, 'qise-video')
    expect(resolved.key).toBe('qise')
    expect(resolved.label).toBe('Qise / 91')
    expect(resolved.aliases).toEqual(['qise-video'])
    expect(sourceFilterKeys(catalog, 'qise').sort()).toEqual(['qise', 'qise-video'])
    expect(sourceFilterKeys(catalog, 'qise-video').sort()).toEqual(['qise', 'qise-video'])
    expect(sourceFilterKeys(catalog, 'unknown')).toEqual([''])
    expect(sourceFilterKeys(catalog, 'other')).toEqual(['other'])
    expect(sourceFilterKeys(catalog, 'all')).toEqual([])
  })

  it('maps labels for canonical keys and aliases', () => {
    const labels = sourceLabelMap(catalog)
    expect(labels.get('qise')).toBe('Qise / 91')
    expect(labels.get('qise-video')).toBe('Qise / 91')
    expect(labels.get('local')).toBe('本地')
  })

  it('keeps alias resolution cycle-safe', () => {
    const cyclic: SourceCatalogItem[] = [
      { key: 'a', label: 'A', kind: 'builtin', enabled: true, aliases: ['b'] },
      { key: 'b', label: 'B', kind: 'builtin', enabled: true, aliases: ['a'] },
    ]
    const index = buildSourceIndex(cyclic)
    expect(['a', 'b']).toContain(canonicalSourceKey(index, 'a'))
  })
})
