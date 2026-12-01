import { defineConfig, devices } from '@playwright/test'
import { breaking, main } from './e2e/server'

function platform(server: typeof main) {
  return {
    command: '../bin/quorum-platform serve',
    url: `${server.internalURL}/readyz`,
    env: server.env,
    reuseExistingServer: false,
    timeout: 30_000,
    gracefulShutdown: { signal: 'SIGTERM' as const, timeout: 10_000 },
  }
}

// One worker, against the binary `make build` wrote, which this starts on
// loopback. Chromium, Firefox and WebKit all run the policy's spec: they differ
// on Trusted Types, on cookies and on what a policy report holds.
export default defineConfig({
  testDir: './e2e',
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: [['list']],
  outputDir: './test-results',
  use: {
    baseURL: main.appURL,
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
    { name: 'webkit', use: { ...devices['Desktop Safari'] } },
  ],
  webServer: [platform(main), platform(breaking)],
})
