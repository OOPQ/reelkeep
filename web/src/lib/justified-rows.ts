// 等高行布局：固定媒体高度，卡片有最小宽度，剩余宽度用 flex 均分。
// 纯函数只负责分行与基准宽度；实际 flex 拉伸由组件完成。
export type JustifiedItem<T> = {
  key: string
  aspect: number
  data: T
}

export type JustifiedEntry<T> = JustifiedItem<T> & {
  /** flex 基准宽度（含卡片边框）。 */
  baseWidth: number
}

export type JustifiedRow<T> = {
  items: JustifiedEntry<T>[]
  /** 非最后一行用 flex-grow 填满容器；最后一行左对齐。 */
  grow: boolean
}

export const JUSTIFIED_GAP = 12

const BORDER = 2
const MIN_ASPECT = 0.4
const MAX_ASPECT = 2.5

function clampAspect(aspect: number): number {
  if (!Number.isFinite(aspect) || aspect <= 0) return 16 / 9
  return Math.max(MIN_ASPECT, Math.min(MAX_ASPECT, aspect))
}

export function buildJustifiedRows<T>(
  items: JustifiedItem<T>[],
  containerWidth: number,
  targetHeight: number,
  minWidth: number,
  gap = JUSTIFIED_GAP,
  border = BORDER,
): JustifiedRow<T>[] {
  if (!items.length || containerWidth <= 0 || targetHeight <= 0) return []

  const rows: JustifiedRow<T>[] = []
  let current: JustifiedEntry<T>[] = []
  let total = 0

  const flush = (last: boolean) => {
    if (!current.length) return
    rows.push({ items: current, grow: !last && current.length > 1 })
    current = []
    total = 0
  }

  for (const raw of items) {
    const aspect = clampAspect(raw.aspect)
    let baseWidth = Math.max(aspect * targetHeight, minWidth) + border
    // 容器比单卡最小宽度还窄时，单卡收缩到容器内。
    baseWidth = Math.min(baseWidth, containerWidth)
    const nextTotal = total + (current.length ? gap : 0) + baseWidth
    if (current.length && nextTotal > containerWidth) flush(false)
    current.push({ ...raw, aspect, baseWidth })
    total += (current.length > 1 ? gap : 0) + baseWidth
  }
  flush(true)
  return rows
}
