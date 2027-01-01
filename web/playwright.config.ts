import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  workers: 1,
  timeout: 90000,
  expect: { timeout: 8000 },
  reporter: 'list',
  use: {
    actionTimeout: 10000,
    browserName: 'chromium',
    launchOptions: { executablePath: process.env.CHROMIUM_PATH || undefined },
    reducedMotion: 'reduce',
    locale: 'en-US',
    colorScheme: 'light',
    viewport: { width: 1440, height: 950 },
    // Tests create disposable credentials, so do not record traces or screenshots.
    trace: 'off',
    screenshot: 'off',
    video: 'off',
  },
})
