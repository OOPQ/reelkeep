import { describe, expect, it } from 'vitest'
import { coverShape } from './cover-shape'

describe('coverShape', () => {
  it('maps actual resolution orientation', () => {
    expect(coverShape('1920x1080').className).toBe('aspect-[16/9]')
    expect(coverShape('1280x720').className).toBe('aspect-[16/9]')
    expect(coverShape('1080x1920').className).toBe('aspect-[3/4]')
    expect(coverShape('720x1280').className).toBe('aspect-[3/4]')
    expect(coverShape('1080x1440').className).toBe('aspect-[3/4]')
    expect(coverShape('1440x1080').className).toBe('aspect-[16/9]')
    expect(coverShape('1080x1080').className).toBe('aspect-square')
  })

  it('falls back to wide for missing or malformed resolution', () => {
    for (const res of ['', '   ', '1080p', '0x0', '1920*1080']) {
      expect(coverShape(res)).toEqual({ className: 'aspect-[16/9]', fit: 'cover' })
    }
  })
})
