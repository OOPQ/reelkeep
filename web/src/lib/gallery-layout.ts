import { resQuality } from '@/lib/utils'

export type GalleryLayout = 'grid' | 'justified' | 'masonry'

const MIN_ASPECT = 0.4
const MAX_ASPECT = 2.5

export function clampAspect(aspect: number): number {
  if (!Number.isFinite(aspect) || aspect <= 0) return 16 / 9
  return Math.max(MIN_ASPECT, Math.min(MAX_ASPECT, aspect))
}

/** 从 `res` 取精确宽高比；没有可用分辨率时返回 null。 */
export function resAspect(res: string): number | null {
  const q = resQuality(res)
  if (!q || q.w <= 0 || q.h <= 0) return null
  return clampAspect(q.w / q.h)
}

/**
 * 画廊卡片实际使用的宽高比：
 * 1. 封面图片加载后的自然比例（最可靠，尤其 res 为空时）；
 * 2. 已有 res 的精确比例；
 * 3. 回退 16:9。
 */
export function cardAspect(res: string, measured?: number): number {
  if (measured && Number.isFinite(measured) && measured > 0) return clampAspect(measured)
  return resAspect(res) ?? 16 / 9
}
