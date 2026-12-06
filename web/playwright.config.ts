import { defineConfig, devices } from '@playwright/test'
import { binaries, breaking, main, mainPorts, providerArguments, providerURL, tls } from './e2e/server'

// The database comes up and is migrated before each server serves, by the same
// make targets whoever runs the suite: the test database is started if it is not
// up, and migrated as its owner, as a deployment's init container does. Both are
// safe to run again, which the second server does: Playwright starts the servers one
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

// The test OIDC provider, first, since the platform asks it for its discovery document
// as it starts. The command builds the two helpers the suite needs, which no release
// holds, writes a throwaway certificate authority and the TLS pair it signs for
// localhost (R4) with the client's secret and the session key into a directory git
// ignores, and serves the provider over that pair. Only Go and the shell are needed, as
// `make build` needs them.
const provider = {
  command: [
    'cd ..',
    `mkdir -p .tools/e2e`,
    `go build -o ${binaries.testCA} ./internal/oidctest/cmd/test-ca`,
    `go build -o ${binaries.provider} ./internal/oidctest/cmd/oidc-test-provider`,
    `${binaries.testCA} --dir ${tls.dir}`,
    `head -c 24 /dev/urandom | base64 > ${tls.clientSecret}`,
    `head -c 32 /dev/urandom | base64 > ${tls.sessionKey}`,
    `exec ${binaries.provider} ${providerArguments(mainPorts).map(word => `'${word}'`).join(' ')}`,
  ].join(' && '),
  url: `${providerURL(mainPorts.provider)}/.well-known/openid-configuration`,
  ignoreHTTPSErrors: true,
  reuseExistingServer: false,
  timeout: 240_000,
  gracefulShutdown: { signal: 'SIGTERM' as const, timeout: 10_000 },
}

// The spec that reads the count of policy reports runs last in each browser, as that browser's
// teardown: CI selects one browser a job, and a project that depended on all three would never run.
const zero = 'zz-zero-reports.spec.ts'
const browsers = [
  { name: 'chromium', device: 'Desktop Chrome' },
  { name: 'firefox', device: 'Desktop Firefox' },
  { name: 'webkit', device: 'Desktop Safari' },
] as const

// One worker, against the binary `make build` wrote, which this starts on loopback.
// Chromium, Firefox and WebKit all run every spec, and all three enforce Trusted Types: they
// differ on cookies, on what a policy report holds, and on whether a report is delivered at all
// (headless Chromium delivers none here).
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
    // The pair is signed by the suite's own authority, which a browser does not know.
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
  },
  projects: browsers.flatMap(({ name, device }) => [
    { name, use: { ...devices[device] }, testIgnore: zero, teardown: `${name}-zero` },
    // Each browser's last spec, run once its project has: a project selected alone runs it too (PF36).
    { name: `${name}-zero`, use: { ...devices[device] }, testMatch: zero },
  ]),
  // The OIDC platform serves https, and Playwright asks its readiness at the internal
  // port, which is http.
  webServer: [provider, platform(main), platform(breaking)],
})
