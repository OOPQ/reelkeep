// 桌面端 WebView 的 localStorage 是按进程隔离的；把少量关键界面偏好同步到项目配置，
// 这样重启后主题、列宽和保存视图不会恢复默认。
const KEYS = [
  'pektino.ui',
  'pektino.theme',
  'pektino.views.v1',
  'pektino.chart.columns.v1',
  'pektino.inbox.columns.v1',
] as const
const MAX_VALUE = 64 * 1024

let timer: number | undefined
let last = ''
let installed = false

function snapshot(): Record<string, string> {
  const out: Record<string, string> = {}
  for (const key of KEYS) {
    try {
      const value = localStorage.getItem(key)
      if (value && value.length <= MAX_VALUE) out[key] = value
    } catch { }
  }
  return out
}

function scheduleSave() {
  if (timer) window.clearTimeout(timer)
  timer = window.setTimeout(() => {
    const prefs = snapshot()
    const json = JSON.stringify(prefs)
    if (json === last) return
    last = json
    void fetch('/api/ui-prefs', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: json ? JSON.stringify({ prefs }) : '{"prefs":{}}',
    }).catch(() => { })
  }, 600)
}

export async function hydrateUiPrefs(): Promise<boolean> {
  try {
    const ctrl = new AbortController()
    const timeout = window.setTimeout(() => ctrl.abort(), 1500)
    const res = await fetch('/api/ui-prefs', { cache: 'no-store', signal: ctrl.signal })
    window.clearTimeout(timeout)
    if (!res.ok) return false
    const data = await res.json() as { prefs?: Record<string, string> }
    const prefs = data.prefs || {}
    for (const key of KEYS) {
      const value = prefs[key]
      if (typeof value !== 'string' || value.length > MAX_VALUE) continue
      try {
        if (!localStorage.getItem(key)) localStorage.setItem(key, value)
      } catch { }
    }
    return true
  } catch {
    return false
  }
}

export function installUiPrefsSync(hydrated: boolean) {
  if (installed) return
  installed = true
  const setItem = Storage.prototype.setItem
  const removeItem = Storage.prototype.removeItem
  Storage.prototype.setItem = function (key: string, value: string) {
    setItem.call(this, key, value)
    if ((KEYS as readonly string[]).includes(key)) scheduleSave()
  }
  Storage.prototype.removeItem = function (key: string) {
    removeItem.call(this, key)
    if ((KEYS as readonly string[]).includes(key)) scheduleSave()
  }
  // 只有成功读过服务端偏好才做首次回写，避免 API 暂时不可用时把默认值覆盖到服务端。
  if (hydrated && Object.keys(snapshot()).length > 0) scheduleSave()
}
