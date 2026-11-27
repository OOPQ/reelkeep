import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import { hydrateUiPrefs, installUiPrefsSync } from './lib/ui-prefs'

async function start() {
  // 先取项目里的界面偏好，再加载会读取 localStorage 的 store。
  const hydrated = await hydrateUiPrefs()
  const { default: App } = await import('./App')
  installUiPrefsSync(hydrated)
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}

void start()
