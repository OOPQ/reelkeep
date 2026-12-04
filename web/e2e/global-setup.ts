import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import net from 'node:net'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const tmpRoot = path.join(repoRoot, '.tmp-e2e')
const projectRoot = path.join(tmpRoot, 'project')
const exePath = path.join(tmpRoot, 'reelkeep-e2e.exe')
const statePath = path.join(tmpRoot, 'state.json')
const logPath = path.join(tmpRoot, 'server.log')
const port = Number(process.env.REELKEEP_E2E_PORT) || 8799
const baseURL = `http://127.0.0.1:${port}`

function findGo(): string {
  const candidates = [
    process.env.GO,
    process.platform === 'win32' ? 'D:\\software\\Go\\bin\\go.exe' : undefined,
    'go',
  ].filter(Boolean) as string[]
  for (const candidate of candidates) {
    const probe = spawnSync(candidate, ['version'], { stdio: 'ignore', windowsHide: true })
    if (probe.status === 0) return candidate
  }
  throw new Error('找不到 go，可用 GO 环境变量指定')
}

function portFree(): Promise<boolean> {
  return new Promise(resolve => {
    const server = net.createServer()
    server.once('error', () => resolve(false))
    server.once('listening', () => server.close(() => resolve(true)))
    server.listen(port, '127.0.0.1')
  })
}

async function waitHealth(timeoutMs = 30_000): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${baseURL}/api/health`, { signal: AbortSignal.timeout(1000) })
      if (res.ok) return
    } catch {
      // server still starting
    }
    await new Promise(resolve => setTimeout(resolve, 150))
  }
  throw new Error(`Reelkeep E2E 服务未在 ${timeoutMs}ms 内就绪，日志：${logPath}`)
}

export default async function globalSetup() {
  if (!(await portFree())) {
    throw new Error(`E2E 端口 ${port} 被占用；请先关闭占用进程`)
  }

  fs.rmSync(path.join(tmpRoot, 'project'), { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
  fs.rmSync(path.join(tmpRoot, 'state.json'), { force: true })
  fs.mkdirSync(projectRoot, { recursive: true })
  fs.writeFileSync(path.join(projectRoot, 'project.json'), '{"version":1,"kind":"reelkeep-project"}\n')
  fs.mkdirSync(path.join(projectRoot, 'media'), { recursive: true })
  // 只用于「导入/列表」冒烟；不验证真实播放，所以不需要可解码视频。
  fs.writeFileSync(path.join(projectRoot, 'media', 'sample.mp4'), 'reelkeep e2e placeholder\n')

  const go = findGo()
  const env: NodeJS.ProcessEnv = { ...process.env, CGO_ENABLED: '0' }
  const modCache = path.join(repoRoot, '.tmp-gomod')
  const buildCache = path.join(repoRoot, '.tmp-gocache')
  if (!env.GOMODCACHE && fs.existsSync(modCache)) env.GOMODCACHE = modCache
  if (!env.GOCACHE && fs.existsSync(buildCache)) env.GOCACHE = buildCache

  const build = spawnSync(go, ['build', '-o', exePath, './cmd/reelkeep'], {
    cwd: repoRoot,
    env,
    encoding: 'utf8',
    windowsHide: true,
  })
  if (build.status !== 0) {
    throw new Error(`构建 E2E 服务失败:\n${build.stdout || ''}\n${build.stderr || ''}`)
  }

  const previousLog = path.join(tmpRoot, 'server-last.log')
  if (fs.existsSync(logPath)) {
    fs.rmSync(previousLog, { force: true })
    fs.renameSync(logPath, previousLog)
  }
  const log = fs.openSync(logPath, 'a')
  const child = spawn(exePath, ['-project', projectRoot, '-port', String(port), '-no-browser'], {
    cwd: tmpRoot,
    stdio: ['ignore', log, log],
    windowsHide: true,
    env: { ...process.env },
  })
  fs.closeSync(log)
  if (!child.pid) throw new Error('无法启动 Reelkeep E2E 服务')
  fs.writeFileSync(statePath, JSON.stringify({ pid: child.pid, baseURL, projectRoot, logPath }, null, 2))
  try {
    await waitHealth()
  } catch (error) {
    try { process.kill(child.pid) } catch { /* ignore */ }
    throw error
  }
}
