import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  globalSetup: './e2e/global-setup.ts',
  globalTeardown: './e2e/global-teardown.ts',
  outputDir: '../.tmp-e2e/test-results',
  reporter: [
    ['list'],
    ['html', { outputFolder: '../.tmp-e2e/report', open: 'never' }],
  ],
  use: {
    baseURL: process.env.REELKEEP_E2E_URL || `http://127.0.0.1:${process.env.REELKEEP_E2E_PORT || 8799}`,
    channel: 'chrome',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
  },
})
