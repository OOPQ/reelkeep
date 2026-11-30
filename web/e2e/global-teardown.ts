import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const tmpRoot = path.join(repoRoot, '.tmp-e2e')
const statePath = path.join(tmpRoot, 'state.json')
const projectRoot = path.join(tmpRoot, 'project')

export default async function globalTeardown() {
  let pid = 0
  try {
    const state = JSON.parse(fs.readFileSync(statePath, 'utf8')) as { pid?: number }
    pid = state.pid || 0
  } catch {
    // setup failed before state.json
  }
  if (pid > 0) {
    if (process.platform === 'win32') {
      spawnSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', windowsHide: true })
    } else {
      try { process.kill(pid, 'SIGTERM') } catch { /* ignore */ }
    }
  }
  try {
    fs.rmSync(projectRoot, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
  } catch {
    // Windows 偶尔会短暂占用由服务进程打开的数据库/日志句柄；下次 setup 还会再清。
  }
  fs.rmSync(statePath, { force: true })
  // 保留 server.log / test-results / report 供失败排查
}
