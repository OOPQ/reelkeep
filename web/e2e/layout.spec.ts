import { expect, test } from '@playwright/test'

type LayoutReport = {
  ok?: boolean
  layout: {
    plan: { toMove: number; alreadyFlat: number; partFiles: number; total: number }
    blocked: boolean
    blockReason?: string
    migration?: { state: string; error?: string }
  }
}

test('维护中心可以显式迁移扁平布局并撤销', async ({ page, request }) => {
  expect((await request.post('/api/project/import')).ok()).toBeTruthy()

  const beforeRes = await request.get('/api/maintenance/layout')
  const before = (await beforeRes.json()) as LayoutReport
  expect(before.ok).toBeTruthy()
  expect(before.layout.plan.toMove).toBeGreaterThan(0)

  const appliedRes = await request.post('/api/maintenance/layout/apply', { data: {} })
  const applied = (await appliedRes.json()) as LayoutReport
  expect(applied.ok).toBeTruthy()
  expect(applied.layout.migration?.state).toBe('completed')
  expect(applied.layout.plan.toMove).toBe(0)
  expect(applied.layout.plan.alreadyFlat).toBeGreaterThan(0)

  await page.goto('/maintenance?tab=health')
  await expect(page.getByText('文件布局', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '撤销本次迁移' })).toBeVisible()
  await expect(page.getByText(/already|已是新布局/).first()).toBeVisible()

  const rolledRes = await request.post('/api/maintenance/layout/rollback', { data: {} })
  const rolled = (await rolledRes.json()) as LayoutReport & { restored?: number; skipped?: number }
  expect(rolled.ok).toBeTruthy()
  expect(rolled.restored).toBeGreaterThan(0)
  expect(rolled.layout.migration?.state).toBe('rolled_back')
  expect(rolled.layout.plan.toMove).toBeGreaterThan(0)
})
