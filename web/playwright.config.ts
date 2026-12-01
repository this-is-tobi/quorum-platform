import { defineConfig, devices } from '@playwright/test'
import { breaking, main } from './e2e/server'

// The database comes up and is migrated before each server serves, by the same
// make targets whoever runs the suite: the test database is started if it is not
// up, and migrated as its owner, as a deployment's init container does. Both are
// safe to run again, which the second server does: Playwright starts the two one
// after the other, and CI has already run them once.
const prepare = 'make -C .. --no-print-directory test-db-up test-db-migrate'

function platform(server: typeof main) {
  return {
    command: `${prepare} && exec ../bin/quorum-platform serve`,
    url: `${server.internalURL}/readyz`,
    env: server.env,
    reuseExistingServer: false,
    // Room for a first run that pulls the database's image.
    timeout: 120_000,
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
