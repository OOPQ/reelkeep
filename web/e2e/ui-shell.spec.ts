import { expect, test } from '@playwright/test'

test('Ctrl+K 可打开命令面板', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByTestId('command-trigger')).toBeVisible()
  await page.waitForTimeout(400)
  await page.evaluate(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true, cancelable: true }))
  })
  await expect(page.getByTestId('command-palette-input')).toBeVisible()
})

test('命令面板支持键盘选择页面', async ({ page }) => {
  await page.goto('/')
  await page.getByTestId('command-trigger').click()
  const input = page.getByTestId('command-palette-input')
  await expect(input).toBeVisible()
  await input.fill('下载队列')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: '下载队列' })).toBeVisible()
})

test('获取数据页支持链接模式', async ({ page }) => {
  await page.goto('/acquire?mode=link')
  await expect(page.getByRole('heading', { name: '获取数据' })).toBeVisible()
  await expect(page.getByText('通过链接抓取', { exact: true })).toBeVisible()
  await expect(page.getByPlaceholder(/每行一个链接/)).toBeVisible()
  await page.getByRole('button', { name: '本地视频' }).click()
  await expect(page.getByText('导入本地视频', { exact: true })).toBeVisible()
})

test('媒体库搜索写入 URL 并可在刷新后保留', async ({ page }) => {
  await page.goto('/')
  const search = page.getByRole('textbox', { name: '搜索条目' })
  await search.fill('sample')
  await expect(page).toHaveURL(/q=sample/)
  await page.reload()
  await expect(page.getByRole('textbox', { name: '搜索条目' })).toHaveValue('sample')
})

test('媒体库无匹配时给出清除筛选引导', async ({ page }) => {
  await page.goto('/')
  const search = page.getByRole('textbox', { name: '搜索条目' })
  await search.fill('__no_such_token__')
  await expect(page.getByRole('heading', { name: '没有匹配的条目' })).toBeVisible()
  await page.getByRole('button', { name: '清除筛选' }).click()
  await expect(search).toHaveValue('')
})

test('预览右侧信息可收起并记住偏好', async ({ page, request }) => {
  await request.post('/api/project/import')
  await page.goto('/')
  const card = page.locator('[data-gallery-layout] [data-cover-aspect]').first()
  await expect(card).toBeVisible()
  await card.click()
  await expect(page.getByRole('button', { name: '收起信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '移入回收站', exact: true })).toBeVisible()
  await expect(page.getByText(/ITEM \/ 1 OF/)).toBeVisible()
  await page.getByRole('button', { name: '收起信息' }).click()
  await expect(page.getByRole('button', { name: '展开信息' })).toBeVisible()
  await expect(page.getByText(/ITEM \/ 1 OF/)).toHaveCount(0)

  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await card.click()
  await expect(page.getByRole('button', { name: '展开信息' })).toBeVisible()
  await page.getByRole('button', { name: '展开信息' }).click()
  await expect(page.getByText(/ITEM \/ 1 OF/)).toBeVisible()
})

test('多选后出现批量操作条', async ({ page, request }) => {
  await request.post('/api/project/import')
  await page.goto('/')
  await page.getByRole('button', { name: '多选' }).click()
  const checkbox = page.getByRole('checkbox', { name: /选择/ }).first()
  await expect(checkbox).toBeVisible()
  await checkbox.click()
  await expect(page.getByText(/已选/)).toBeVisible()
})

test('设置 section 支持 hash 深链', async ({ page }) => {
  await page.goto('/settings#parsers')
  await expect(page.getByText('内置解析器', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: '外观与交互' }).click()
  await expect(page.getByRole('button', { name: '等高行' })).toBeVisible()
})

test('设置支持三种代理模式', async ({ page }) => {
  await page.goto('/settings#download')
  const mode = page.getByRole('combobox', { name: '代理模式' })
  await expect(mode).toBeVisible()
  const input = page.getByPlaceholder('http://127.0.0.1:7890 或 socks5://127.0.0.1:7891')
  await expect(input).toBeDisabled()
  await mode.click()
  await page.getByRole('option', { name: '手动填写' }).click()
  await expect(input).toBeEnabled()
  await expect(page.getByRole('combobox', { name: '并发下载数' })).toHaveCount(0)
  await page.getByText('下载性能与重试（高级）', { exact: true }).click()
  await expect(page.getByRole('combobox', { name: '并发下载数' })).toBeVisible()
})

test('合集维护页点击后跳转媒体库', async ({ page, request }) => {
  const name = `E2E 合集 ${Date.now()}`
  const created = await request.post('/api/collections', { data: { action: 'create', name, color: '#4f8cff' } })
  expect(created.ok()).toBeTruthy()
  const id = (await created.json() as { id?: number }).id
  expect(id).toBeTruthy()
  try {
    await page.goto('/collections')
    await expect(page.getByRole('heading', { name: '分类' })).toBeVisible()
    await expect(page.getByRole('button', { name: '合集', exact: true })).toBeVisible()
    await expect(page.locator('[data-gallery-layout]')).toHaveCount(0)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page).toHaveURL(new RegExp(`collection=${id}`))
    await expect(page.getByRole('heading', { name: '媒体库' })).toBeVisible()
    await expect(page.getByText(name, { exact: false }).first()).toBeVisible()
    await page.goto(`/collections/${id}`)
    await expect(page).toHaveURL(new RegExp(`collection=${id}`))
  } finally {
    await request.post('/api/collections', { data: { action: 'delete', id } })
  }
})

test('标签维护页点击后跳转媒体库', async ({ page, request }) => {
  const name = `E2E 标签 ${Date.now()}`
  const created = await request.post('/api/tags', { data: { action: 'create', name, color: '#f2a33c' } })
  expect(created.ok()).toBeTruthy()
  const id = (await created.json() as { id?: number }).id
  expect(id).toBeTruthy()
  try {
    await page.goto('/tags')
    await expect(page.getByRole('heading', { name: '分类' })).toBeVisible()
    await expect(page.getByRole('button', { name: '标签', exact: true })).toBeVisible()
    await expect(page.locator('[data-gallery-layout]')).toHaveCount(0)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page).toHaveURL(new RegExp(`tags=${id}`))
    await expect(page.getByRole('heading', { name: '媒体库' })).toBeVisible()
    await expect(page.getByText(name, { exact: false }).first()).toBeVisible()
  } finally {
    await request.post('/api/tags', { data: { action: 'delete', id } })
  }
})

test('媒体库默认画廊并保留跨页筛选', async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('[data-gallery-layout]')).toBeVisible()
  const search = page.getByRole('textbox', { name: '搜索条目' })
  await search.fill('sample')
  await page.getByRole('link', { name: '历史' }).click()
  await page.getByRole('link', { name: '媒体库' }).click()
  await expect(page.getByRole('textbox', { name: '搜索条目' })).toHaveValue('sample')
})

test('采集箱不显示添加链接和已入库数量', async ({ page }) => {
  await page.goto('/inbox')
  await expect(page.getByRole('button', { name: '添加链接' })).toHaveCount(0)
  const added = page.getByRole('button', { name: '已入库' })
  await expect(added).toBeVisible()
  await expect(added).toHaveText('已入库')
})

test('1280 宽度下主页面无横向溢出', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  for (const path of ['/', '/queue', '/inbox', '/charts', '/settings', '/maintenance']) {
    await page.goto(path)
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)
    expect(overflow, `${path} should not overflow horizontally`).toBe(false)
  }
})
