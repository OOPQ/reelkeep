import { describe, expect, it } from 'vitest'
import { relMediaPath } from './layout-utils'

describe('relMediaPath', () => {
  it('keeps the media/ prefix and hides the project root', () => {
    expect(relMediaPath('D:\\Reelkeep\\media\\pektino\\aaaa.mp4')).toBe('media/pektino/aaaa.mp4')
    expect(relMediaPath('/home/user/reelkeep/media/pektino@aaaa.mp4')).toBe('media/pektino@aaaa.mp4')
  })

  it('returns paths outside media unchanged', () => {
    expect(relMediaPath('D:\\Reelkeep\\data\\exports\\a.mp4')).toBe('D:\\Reelkeep\\data\\exports\\a.mp4')
  })
})
