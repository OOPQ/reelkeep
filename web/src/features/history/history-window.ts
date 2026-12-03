export const HISTORY_RETENTION_DAYS = 7

/** 历史页只展示最近 N 天；时间格式沿用台账的本地时间 YYYY-MM-DD HH:mm:ss。 */
export function withinHistoryWindow(value: string, now = Date.now(), days = HISTORY_RETENTION_DAYS): boolean {
  if (!value) return false
  const at = new Date(value.replace(' ', 'T')).getTime()
  if (!Number.isFinite(at)) return false
  return at >= now - days * 24 * 60 * 60 * 1000
}
