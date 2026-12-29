import { defineConfig, devices } from '@playwright/test'
import { binaries, breaking, main, mainPorts, part, providerArguments, providerURL, sharedDatabase, shellWord, tls } from './e2e/server'

// The database comes up and is migrated before each server serves, by the same
// make targets whoever runs the suite: the test database is started if it is not
// up, and migrated as its owner, as a deployment's init container does. Both are
// safe to run again, which the second server does: Playwright starts the servers one
// after the other, and CI has already run them once.
const prepare = `make -C .. --no-print-directory test-db-up test-db-migrate E2E_DB=${sharedDatabase}`

// A test server holds no request in flight when it is stopped, and the platform's own 5 s drain (its `DrainDelay`,
// for a load balancer that has not yet noticed) is for a deployment's: one second of grace is enough here.
const gracefulShutdown = { signal: 'SIGTERM' as const, timeout: 1_000 }

function platform(server: typeof main) {
  return {
    command: `${prepare} && exec ../bin/quorum-platform serve`,
    url: `${server.internalURL}/readyz`,
    env: server.env,
    reuseExistingServer: false,
    // Room for a first run that pulls the database's image.
    timeout: 120_000,
    gracefulShutdown,
  }
}

// The test OIDC provider, first, since the platform asks it for its discovery document
// as it starts. The command builds the two helpers the suite needs, which no release
// holds, writes a throwaway certificate authority and the TLS pair it signs for
// localhost (R4) with the client's secret and the session key into a directory git
// ignores, and serves the provider over that pair. Only Go and the shell are needed, as
// `make build` needs them. The secrets are written for their owner alone (the umask, on files made new
// each run), `e2e/secrets.ts` fails the run where it starts if one is open to anyone else, and every
// path is one word to the shell, whatever the checkout's path holds.
const provider = {
  command: [
    'umask 077',
    'cd ..',
    `mkdir -p ${shellWord(binaries.dir)}`,
    `go build -o ${shellWord(binaries.testCA)} ./internal/oidctest/cmd/test-ca`,
    `go build -o ${shellWord(binaries.provider)} ./internal/oidctest/cmd/oidc-test-provider`,
    `${shellWord(binaries.testCA)} --dir ${shellWord(tls.dir)}`,
    // The old file goes first: `>` keeps the mode of one that is there, and the umask is for a file that is new.
    `rm -f ${shellWord(tls.clientSecret)} ${shellWord(tls.sessionKey)}`,
    `head -c 24 /dev/urandom | base64 > ${shellWord(tls.clientSecret)}`,
    `head -c 32 /dev/urandom | base64 > ${shellWord(tls.sessionKey)}`,
    `exec ${shellWord(binaries.provider)} ${providerArguments(mainPorts).map(shellWord).join(' ')}`,
  ].join(' && '),
  url: `${providerURL(mainPorts.provider)}/.well-known/openid-configuration`,
  ignoreHTTPSErrors: true,
  reuseExistingServer: false,
  timeout: 240_000,
  gracefulShutdown,
}

// The spec that reads the count of policy reports runs last in each browser, as that browser's
// teardown: CI selects one browser a job, and a project that depended on all three would never run.
const zero = 'zz-zero-reports.spec.ts'
// The README's two screenshots are written by one spec, tagged `@screenshots`, which no project runs but under
// `make docs-screenshots` (QP_SCREENSHOTS=1): a run of the suite never rewrites an image.
const screenshots = process.env.QP_SCREENSHOTS === '1'
const leftOut = screenshots ? {} : { grepInvert: /@screenshots/ }
const browsers = [
  { name: 'chromium', device: 'Desktop Chrome', onlyTagged: false },
  { name: 'firefox', device: 'Desktop Firefox', onlyTagged: true },
  { name: 'webkit', device: 'Desktop Safari', onlyTagged: true },
] as const

// One worker, against the binary `make build` wrote, which this starts on loopback: the tests share its one
// organization, and the projects page's figures count every project of it, so a test that uploads beside them changes
// them. The suite runs in parts instead (`--shard`), each with a server and a database of its own: a job each in CI,
// and side by side on one machine with `make e2e-web-parts`.
// `fullyParallel` is what lets a part hold some of a file's tests: with it off a file is never divided, and the
// accessibility file alone is four fifths of Chromium's time. A test therefore needs nothing of the one before
// it in its file, but in a `serial` describe, which stays whole.
// Chromium runs every spec. Firefox and WebKit run the tests tagged `@browsers` (Decision 23):
// the ones the three engines can differ on, since all three enforce Trusted Types but differ on
// cookies, on what a policy report holds, and on whether a report is delivered at all (headless
// Chromium delivers none here), and one axe pass a view. The pages' own specs, which hold what
// no engine changes, run in Chromium alone, as a page's Firefox and WebKit runs would only
// repeat them and meet an engine's own quirks (a click that gives WebKit's buttons no focus).
// Each browser's zero-reports teardown carries no tag and so takes no `grep`: it runs in all three.
export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/secrets.ts',
  workers: 1,
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  // After a crash, each next browser launch can wait its 180 s, and the reusable workflow sets no job
  // timeout, so a hung run would hold the runner for GitHub's 6 hours. By the times of pull request 29's run,
  // before the suite was split, the longest of Chromium's five parts takes 4.3 minutes, Firefox 3.3 and the longer
  // of WebKit's two 2.5. 15 minutes leaves a slow runner room and stops a hung one.
  globalTimeout: process.env.CI ? 15 * 60_000 : undefined,
  reporter: [['list']],
  outputDir: `./test-results/${part}`,
  use: {
    baseURL: main.appURL,
    // The pair is signed by the suite's own authority, which a browser does not know.
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
  },
  projects: browsers.flatMap(({ name, device, onlyTagged }) => [
    { name, use: { ...devices[device] }, testIgnore: zero, teardown: `${name}-zero`, ...leftOut, ...(onlyTagged && { grep: /@browsers/ }) },
    // Each browser's last spec, run once its project has: a project selected alone runs it too (PF36).
    { name: `${name}-zero`, use: { ...devices[device] }, testMatch: zero, ...leftOut },
  ]),
  // The OIDC platform serves https, and Playwright asks its readiness at the internal
  // port, which is http.
  webServer: [provider, platform(main), platform(breaking)],
})
