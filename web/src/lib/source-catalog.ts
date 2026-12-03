import type { Row, SourceCatalogItem } from '@/types'

export type SourceFacet = {
  key: string
  label: string
  count: number
  kind?: string
  aliases: string[]
}

export const UNKNOWN_SOURCE_KEY = 'unknown'
export const UNKNOWN_SOURCE_LABEL = '未标记来源'

type SourceIndex = {
  byKey: Map<string, SourceCatalogItem>
  aliasTo: Map<string, string>
}

/** 把来源 key 归一成小写；空来源用 unknown 表示。 */
export function normalizeSourceKey(raw?: string): string {
  const key = (raw || '').trim().toLowerCase()
  return key || UNKNOWN_SOURCE_KEY
}

export function buildSourceIndex(catalog: SourceCatalogItem[]): SourceIndex {
  const byKey = new Map<string, SourceCatalogItem>()
  const aliasTo = new Map<string, string>()
  for (const item of catalog) {
    const key = normalizeSourceKey(item.key)
    if (!item.key) continue
    byKey.set(key, item)
    for (const alias of item.aliases || []) {
      const a = alias.trim().toLowerCase()
      if (a && a !== key) aliasTo.set(a, key)
    }
  }
  return { byKey, aliasTo }
}

/** 沿别名链归一；最多 8 层，防环。 */
export function canonicalSourceKey(index: SourceIndex, raw?: string): string {
  let key = normalizeSourceKey(raw)
  const seen = new Set<string>([key])
  for (let i = 0; i < 8; i++) {
    const next = index.aliasTo.get(key)
    if (!next || seen.has(next)) break
    key = next
    seen.add(key)
  }
  return key
}

export function resolveSource(catalog: SourceCatalogItem[], raw?: string): {
  key: string
  label: string
  kind?: string
  aliases: string[]
} {
  const index = buildSourceIndex(catalog)
  const key = canonicalSourceKey(index, raw)
  const item = index.byKey.get(key)
  const rawLabel = (raw || '').trim()
  return {
    key,
    label: item?.label || (key === UNKNOWN_SOURCE_KEY ? UNKNOWN_SOURCE_LABEL : rawLabel || key),
    kind: item?.kind,
    aliases: item?.aliases ? [...item.aliases] : [],
  }
}

/**
 * 从台账行生成来源 facets：排除回收站、按 canonical key 去重、别名合并、按数量降序。
 * 计数口径是“当前全部台账”，不随其他筛选变化，避免选项忽隐忽现。
 */
export function buildSourceFacets(rows: Row[], catalog: SourceCatalogItem[]): SourceFacet[] {
  const index = buildSourceIndex(catalog)
  const facets = new Map<string, SourceFacet>()
  for (const row of rows) {
    if (row.status === 'recycled') continue
    const key = canonicalSourceKey(index, row.source)
    const existing = facets.get(key)
    if (existing) {
      existing.count++
      continue
    }
    const item = index.byKey.get(key)
    facets.set(key, {
      key,
      label: item?.label || (key === UNKNOWN_SOURCE_KEY ? UNKNOWN_SOURCE_LABEL : (row.source || '').trim() || key),
      count: 1,
      kind: item?.kind,
      aliases: item?.aliases ? [...item.aliases] : [],
    })
  }
  return [...facets.values()].sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, 'zh-CN'))
}

/** 服务端/客户端筛选用的来源 key 集合（canonical + 别名）；unknown 映射到空 source。 */
export function sourceFilterKeys(catalog: SourceCatalogItem[], source: string): string[] {
  if (!source || source === 'all') return []
  const index = buildSourceIndex(catalog)
  const key = canonicalSourceKey(index, source)
  if (key === UNKNOWN_SOURCE_KEY) return ['']
  const keys = new Set<string>([key])
  for (const alias of index.byKey.get(key)?.aliases || []) {
    const a = alias.trim().toLowerCase()
    if (a) keys.add(a)
  }
  const raw = source.trim().toLowerCase()
  if (raw && raw !== 'all') keys.add(raw)
  return [...keys]
}

/** 来源 key/别名 → 展示名称。 */
export function sourceLabelMap(catalog: SourceCatalogItem[]): Map<string, string> {
  const index = buildSourceIndex(catalog)
  const out = new Map<string, string>()
  for (const [key, item] of index.byKey) out.set(key, item.label || key)
  for (const [alias, key] of index.aliasTo) {
    const item = index.byKey.get(key)
    out.set(alias, item?.label || key)
  }
  return out
}
