import { beforeEach, describe, expect, it, vi } from 'vitest'
import { hasLibraryViewParams, loadLibraryView, saveLibraryView } from './library-view-state'

const memory = new Map<string, string>()

beforeEach(() => {
  memory.clear()
  vi.stubGlobal('sessionStorage', {
    getItem: (key: string) => memory.get(key) ?? null,
    setItem: (key: string, value: string) => { memory.set(key, value) },
    removeItem: (key: string) => { memory.delete(key) },
  })
})

describe('library view state', () => {
  it('detects filter params in URL', () => {
    expect(hasLibraryViewParams(new URLSearchParams('q=abc'))).toBe(true)
    expect(hasLibraryViewParams(new URLSearchParams('batch=1'))).toBe(false)
  })

  it('round-trips the snapshot', () => {
    saveLibraryView({
      q: 'sample', status: 'done', source: 'local', flag: 'fav', res: '1080', minDur: '5',
      sortKey: 'views', sortDir: 'desc', tagIds: [1, 2], collectionId: 3, per: 100,
    })
    expect(loadLibraryView()).toMatchObject({
      q: 'sample', status: 'done', source: 'local', flag: 'fav', res: '1080', minDur: '5',
      sortKey: 'views', sortDir: 'desc', tagIds: [1, 2], collectionId: 3, per: 100,
    })
  })

  it('migrates the old rank ascending default to first_seen descending', () => {
    memory.set('pektino.library.view.v1', JSON.stringify({
      q: '', sortKey: 'rank', sortDir: 'asc', per: 50,
    }))
    expect(loadLibraryView()).toMatchObject({ sortKey: 'first_seen', sortDir: 'desc' })
  })
})
