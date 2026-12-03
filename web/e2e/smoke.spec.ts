import { expect, test } from '@playwright/test'

test('应用启动并显示媒体库', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))

  const response = await page.goto('/')
  expect(response?.ok()).toBeTruthy()
  await expect(page.getByRole('heading', { name: '媒体库', exact: true })).toBeVisible()
  await expect(page.getByText('在线', { exact: true })).toBeVisible()
  expect(errors).toEqual([])
})

test('导入本地文件后媒体库出现条目', async ({ page, request }) => {
  const imported = await request.post('/api/project/import')
  expect(imported.ok()).toBeTruthy()

  await page.goto('/')
  await expect(page.getByText('sample', { exact: false }).first()).toBeVisible({ timeout: 15_000 })
})

test('媒体库来源选项来自真实台账数据', async ({ page, request }) => {
  await request.post('/api/project/import')
  const stateRes = await request.get('/api/state')
  const state = await stateRes.json() as {
    rows?: Array<{ source?: string }>
    sourceCatalog?: Array<{ key: string; label: string; aliases?: string[] }>
  }
  expect(state.rows?.some(row => (row.source || '').toLowerCase() === 'local')).toBeTruthy()
  expect(state.sourceCatalog?.some(item => item.key === 'local')).toBeTruthy()

  await page.goto('/library')
  const sourceSelect = page.getByRole('combobox', { name: '来源' })
  await sourceSelect.click()
  await expect(page.getByRole('option', { name: /本地/ })).toBeVisible()
  // 没有任何台账数据的内置源不应出现在来源筛选里。
  await expect(page.getByRole('option', { name: /Hsex/ })).toHaveCount(0)
  await page.getByRole('option', { name: /本地/ }).click()
  await expect(sourceSelect).toContainText('本地')
})

test('画廊布局可在设置中心切换，表格默认完整显示', async ({ page, request }) => {
  await request.post('/api/project/import')

  const setSetting = async (label: string) => {
    await page.goto('/settings')
    await page.getByRole('button', { name: label, exact: true }).click()
  }
  const gotoGallery = async () => {
    await page.goto('/library')
    if (!(await page.locator('[data-gallery-layout]').count())) {
      await page.getByRole('button', { name: '画廊' }).click()
    }
  }
  const aspectOf = async (layout: string) => {
    const box = await page.locator(`[data-gallery-layout="${layout}"] [data-cover-aspect]`).first().boundingBox()
    expect(box).not.toBeNull()
    return box!.width / box!.height
  }

  await setSetting('等高行')
  await gotoGallery()
  await expect(page.locator('[data-gallery-layout="justified"]')).toBeVisible()
  // E2E 样本没有 res，按封面自然比例/16:9 回退。
  await expect(page.locator('[data-cover-aspect]').first()).toHaveAttribute('data-cover-aspect', '1.778')

  // 非默认布局也支持 Ctrl + 悬浮。
  await page.locator('[data-gallery-layout="justified"] [data-cover-aspect]').first().hover()
  await page.keyboard.down('Control')
  await expect(page.locator('[data-hover-overlay]')).toBeVisible({ timeout: 2000 })
  await page.keyboard.up('Control')
  await expect(page.locator('[data-hover-overlay]')).toHaveCount(0, { timeout: 2000 })

  const rowHeights = await page.locator('[data-justified-row]').first().locator('[data-cover-aspect]').evaluateAll(els =>
    els.map(el => Math.round(el.getBoundingClientRect().height)),
  )
  expect(new Set(rowHeights).size).toBe(1)

  await setSetting('瀑布流')
  await gotoGallery()
  await expect(page.locator('[data-gallery-layout="masonry"]')).toBeVisible()
  await page.reload()
  await expect(page.locator('[data-gallery-layout="masonry"]')).toBeVisible()

  await setSetting('默认')
  await gotoGallery()
  await expect(page.locator('[data-gallery-layout="grid"]')).toBeVisible()
  expect(await aspectOf('grid')).toBeCloseTo(16 / 9, 1)

  const grid = page.locator('[data-gallery-layout="grid"]')
  const beforeHover = await grid.boundingBox()
  const firstCard = page.locator('[data-gallery-layout="grid"] [data-cover-aspect]').first()
  await firstCard.hover()
  await page.waitForTimeout(300)
  // 默认不显示浮层，必须按住 Ctrl。
  await expect(page.locator('[data-hover-overlay]')).toHaveCount(0)
  await page.keyboard.down('Control')
  await expect(page.locator('[data-hover-overlay]')).toBeVisible({ timeout: 2000 })
  await expect(page.locator('[data-hover-overlay] [data-preview-state]')).toHaveCount(1)
  const afterHover = await grid.boundingBox()
  expect(afterHover?.height).toBeCloseTo(beforeHover?.height || 0, 0)
  await page.keyboard.up('Control')
  await expect(page.locator('[data-hover-overlay]')).toHaveCount(0, { timeout: 2000 })

  await page.getByRole('button', { name: '表格' }).click()
  await expect(page.locator('[data-cover-fit="contain"]').first()).toBeVisible()
})

test('维护中心标签可切换', async ({ page }) => {
  await page.goto('/maintenance')
  await expect(page.getByRole('heading', { name: '维护中心' })).toBeVisible()
  await expect(page.getByText('预计可清理空间')).toBeVisible()
  await expect(page.getByRole('button', { name: '重复文件', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '压缩视频' }).click()
  await expect(page.getByRole('combobox', { name: '压缩预设' })).toBeVisible()
})

test('维护中心清理并入文件检查，旧 cleanup 链接兼容', async ({ page }) => {
  await page.goto('/maintenance?tab=cleanup')
  await expect(page.getByRole('button', { name: '检查与清理', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('修复缺失封面', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '开始检查', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '诊断', exact: true }).click()
  await expect(page).toHaveURL(/\/diagnostics/)
})

test('诊断页与诊断接口可用', async ({ page, request }) => {
  const diagnostics = await request.get('/api/diagnostics')
  expect(diagnostics.ok()).toBeTruthy()
  const overview = await request.get('/api/maintenance/overview')
  expect(overview.ok()).toBeTruthy()

  await page.goto('/diagnostics')
  await expect(page.getByRole('heading', { name: '诊断', exact: true }).first()).toBeVisible()
  await expect(page.getByText('结构化日志')).toBeVisible()
  await expect(page.getByRole('link', { name: /导出 JSON/ })).toBeVisible()
})

test('任务 SSE 首包可建立', async ({ page }) => {
  await page.goto('/diagnostics')
  const event = await page.evaluate(() => new Promise<string>((resolve, reject) => {
    const source = new EventSource('/api/tasks/events?active=1')
    const timer = window.setTimeout(() => { source.close(); reject(new Error('timeout')) }, 5000)
    source.addEventListener('tasks', () => {
      window.clearTimeout(timer)
      source.close()
      resolve('tasks')
    })
    source.onerror = () => {
      window.clearTimeout(timer)
      source.close()
      reject(new Error('sse error'))
    }
  }))
  expect(event).toBe('tasks')
})

test('榜单默认进入收藏标签并可切换全部/已删除', async ({ page }) => {
  await page.goto('/charts')
  const favoritesTab = page.getByRole('button', { name: /收藏/ }).first()
  const allTab = page.getByRole('button', { name: /全部/ }).first()
  const deletedTab = page.getByRole('button', { name: /已删除/ }).first()
  await expect(favoritesTab).toHaveAttribute('aria-pressed', 'true')
  await allTab.click()
  await expect(allTab).toHaveAttribute('aria-pressed', 'true')
  await deletedTab.click()
  await expect(deletedTab).toHaveAttribute('aria-pressed', 'true')
})

test('榜单支持右键移到已删除', async ({ page, request }) => {
  const created = await request.post('/api/charts', {
    data: {
      name: 'E2E Right Click Chart',
      provider: 'youtube',
      engine: 'ytdlp',
      kind: 'latest',
      url: 'https://example.com/right-click-list',
    },
  })
  expect(created.ok()).toBeTruthy()
  await page.goto('/charts?tab=all')
  await page.getByText('E2E Right Click Chart').first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: '移到已删除' }).click()
  await page.getByRole('button', { name: '移到已删除' }).last().click()
  await expect(page.getByText('E2E Right Click Chart').first()).toHaveCount(0)
  await page.getByRole('button', { name: /已删除/ }).first().click()
  await expect(page.getByText('E2E Right Click Chart').first()).toBeVisible()
})

test('榜单添加弹窗可用', async ({ page }) => {
  await page.goto('/charts')
  await expect(page.getByRole('heading', { name: '获取数据' })).toBeVisible()
  await page.getByRole('button', { name: /添加榜单/ }).first().click()
  await expect(page.getByRole('button', { name: '从平台添加', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '自定义榜单', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')
})

test('榜单详情显示页面跳转链接', async ({ page, request }) => {
  const created = await request.post('/api/charts', {
    data: {
      name: 'E2E Link Chart',
      provider: 'youtube',
      engine: 'ytdlp',
      kind: 'latest',
      url: 'https://example.com/list',
    },
  })
  expect(created.ok()).toBeTruthy()
  const body = await created.json() as { chart?: { id?: string } }
  const id = body.chart?.id || ''
  expect(id).not.toBe('')

  await page.goto(`/charts?tab=all&chart=${encodeURIComponent(id)}`)
  await expect(page.getByRole('heading', { name: 'E2E Link Chart' })).toBeVisible()
  await expect(page.getByRole('link', { name: '打开榜单页面' })).toHaveAttribute('href', 'https://example.com/list')
})

test('任务接口空闲时返回空数组', async ({ request }) => {
  const response = await request.get('/api/tasks?active=1')
  expect(response.ok()).toBeTruthy()
  const body = await response.json() as { ok: boolean; tasks: unknown[]; active: number }
  expect(body.ok).toBe(true)
  expect(Array.isArray(body.tasks)).toBe(true)
  expect(body.tasks).toHaveLength(0)
  expect(body.active).toBe(0)
})

test('维护页提供视频工具入口', async ({ page }) => {
  await page.goto('/maintenance?tab=tools')
  await expect(page.getByText('视频工具', { exact: false }).first()).toBeVisible()
})

test('内置解析器入口替代源管理页', async ({ page, request }) => {
  const sources = await request.get('/api/sources')
  expect(sources.ok()).toBeTruthy()
  const body = await sources.json() as { items: Array<{ id: string; origin?: string; enabled?: boolean }> }
  expect(body.items.length).toBeGreaterThanOrEqual(4)
  expect(body.items.every(item => item.origin === 'builtin')).toBe(true)

  await page.goto('/settings#parsers')
  await expect(page.getByText('内置解析器', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('导入 / 编辑', { exact: true })).toHaveCount(0)
  await expect(page.getByText('在线索引', { exact: true })).toHaveCount(0)

  await page.goto('/diagnostics')
  await expect(page.getByText('解析引擎', { exact: true })).toBeVisible()

  await page.goto('/platforms')
  await expect(page.getByRole('heading', { name: '获取数据' })).toBeVisible()
})
