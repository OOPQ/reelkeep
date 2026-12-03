import { cardAspect } from '@/lib/gallery-layout'

export type CoverShape = {
  /** Tailwind aspect class，例如 aspect-[16/9]。 */
  className: string
  fit: 'cover' | 'contain'
}

/**
 * 概览等仍用 aspect class 的卡片：按实际比例分横/竖/方三桶。
 * 画廊的等高行/瀑布流直接使用数值比例，不走这里。
 */
export function coverShape(res: string): CoverShape {
  const aspect = cardAspect(res)
  if (aspect === 1) return { className: 'aspect-square', fit: 'cover' }
  if (aspect < 1) return { className: 'aspect-[3/4]', fit: 'cover' }
  return { className: 'aspect-[16/9]', fit: 'cover' }
}
