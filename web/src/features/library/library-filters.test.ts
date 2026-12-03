import { describe, expect, it } from 'vitest'
import type { Row } from '@/types'
import { filterRows, type LibraryFilters } from './library-filters'

const baseRow: Row = {
  token: '', status: 'new', fav: '0', rank: '', page: '', duration: '', seconds: '', res: '',
  views: '', likes: '', uploaded: '', url: '', page_url: '', site: '', source: '', source_id: '',
  title: '', cover_url: '', download_kind: '', download_headers: '', extra: '', first_seen: '',
  last_seen: '', sent_at: '', note: '', file_name: '', file_path: '', file_size: '', file_date: '',
  play_count: '0', last_play: '', rating: '0',
}

function row(token: string, source: string): Row {
  return { ...baseRow, token, source }
}

const filters: LibraryFilters = { q: '', status: 'all', source: 'all', flag: 'none', res: 'all', minDur: '' }

describe('filterRows source filter', () => {
  const rows = [
    row('qise@1', 'qise'),
    row('qise-video@1', 'qise-video'),
    row('local@1', 'local'),
    row('web@1', 'web'),
    row('other@1', 'other'),
    row('empty@1', ''),
  ]

  it('matches canonical source plus aliases', () => {
    const got = filterRows(rows, { ...filters, source: 'qise', sourceKeys: ['qise', 'qise-video'] })
    expect(got.map(r => r.token)).toEqual(['qise@1', 'qise-video@1'])
  })

  it('no longer folds local/web into other', () => {
    const got = filterRows(rows, { ...filters, source: 'other', sourceKeys: ['other'] })
    expect(got.map(r => r.token)).toEqual(['other@1'])
  })

  it('maps unknown to empty source', () => {
    const got = filterRows(rows, { ...filters, source: 'unknown', sourceKeys: [''] })
    expect(got.map(r => r.token)).toEqual(['empty@1'])
  })
})
