import { describe, expect, it } from 'vitest'
import { cardAspect, clampAspect, resAspect } from './gallery-layout'

describe('resAspect', () => {
  it('keeps exact ratios from res', () => {
    expect(resAspect('1920x1080')).toBeCloseTo(16 / 9)
    expect(resAspect('1080x1920')).toBeCloseTo(9 / 16)
    expect(resAspect('1440x1080')).toBeCloseTo(4 / 3)
  })

  it('returns null for missing or malformed res', () => {
    for (const res of ['', '1080p', '0x0', '1920*1080']) expect(resAspect(res)).toBeNull()
  })
})

describe('cardAspect', () => {
  it('prefers measured cover aspect', () => {
    expect(cardAspect('', 0.6)).toBeCloseTo(0.6)
    expect(cardAspect('1920x1080', 0.6)).toBeCloseTo(0.6)
  })

  it('falls back to res then wide', () => {
    expect(cardAspect('1080x1920')).toBeCloseTo(9 / 16)
    expect(cardAspect('')).toBeCloseTo(16 / 9)
  })

  it('clamps extreme values', () => {
    expect(clampAspect(0.01)).toBeCloseTo(0.4)
    expect(clampAspect(99)).toBeCloseTo(2.5)
  })
})
