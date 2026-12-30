import type { Page } from '@playwright/test'
import type { Stack } from './stack'
import { mkdirSync } from 'node:fs'
import { changedResult, decide, expect, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people, root } from './server'
import { startStack } from './stack'

// The README's two screenshots: a project's dashboard, light and dark, at 1,280 by 1,210, written to docs/images/,
// tall enough to hold the map by file whole. They are taken from this spec's data alone, made over the suite's own
// results, on a platform of their own over an empty database, so no real host, repository or name is in them: the
// repository is `code.example.com`, the person Ada of `example.com`. The spec is tagged `@screenshots`, which the
// configuration leaves out of every project unless QP_SCREENSHOTS is 1, and `make docs-screenshots` is the one command
// that sets it: CI never writes an image, so the history grows only when the look changes.

const slug = 'acme-payments'
const images = `${root}docs/images/`

let stack: Stack

/**
 * What the pictured dashboard counts: thirty-one open findings over eighteen files, of four profiles, judged in all
 * four ways, twelve of them by nobody. Each names its profile, its file and line, what a person said of it, and the
 * first and the last of the four runs that found it.
 */
type Judged = 'true' | 'false' | 'not-exploitable' | undefined
const pictured: ReadonlyArray<readonly [profile: string, file: string, line: number, judged: Judged, first: number, last: number]> = [
  ['security', 'src/capture/log.ts', 15, 'not-exploitable', 1, 4],
  // A line that was edited: the fourth run finds it anew, and the platform proposes it as the one it saw before.
  ['security', 'src/capture/retry.ts', 77, undefined, 1, 3],
  ['security', 'src/capture/retry.ts', 102, undefined, 4, 4],
  ['code-review', 'src/ledger/export.ts', 88, undefined, 2, 4],
  ['code-review', 'src/ledger/period.ts', 12, undefined, 3, 4],
  ['code-review', 'src/ledger/period.ts', 47, 'false', 1, 4],
  ['security', 'src/ledger/search.ts', 112, 'true', 1, 4],
  ['security', 'src/ledger/search.ts', 140, 'true', 2, 4],
  // The second edited line.
  ['access-control', 'src/refunds/handler.ts', 48, undefined, 2, 3],
  ['access-control', 'src/refunds/handler.ts', 91, undefined, 4, 4],
  ['access-control', 'src/refunds/limits.ts', 17, 'true', 1, 4],
  ['code-review', 'src/webhooks/queue.ts', 54, undefined, 3, 4],
  ['security', 'src/webhooks/verify.ts', 31, undefined, 1, 4],
  ['security', 'src/webhooks/verify.ts', 72, 'not-exploitable', 2, 4],
  ['ci-workflows', '.github/workflows/label.yml', 22, 'true', 1, 4],
  ['ci-workflows', '.github/workflows/release.yml', 9, undefined, 4, 4],
  ['ci-workflows', '.github/workflows/release.yml', 38, 'false', 1, 4],
  ['ci-workflows', '.github/workflows/test.yml', 14, 'not-exploitable', 2, 4],
  ['code-review', 'src/checkout/return.ts', 26, undefined, 2, 4],
  ['security', 'src/checkout/return.ts', 58, 'true', 1, 4],
  ['access-control', 'src/exports/route.ts', 19, undefined, 3, 4],
  ['code-review', 'src/exports/route.ts', 41, 'true', 1, 4],
  ['security', 'src/gateway/client.ts', 33, 'false', 1, 4],
  ['security', 'src/gateway/client.ts', 140, undefined, 4, 4],
  ['security', 'src/gateway/client.ts', 205, 'false', 2, 4],
  ['access-control', 'src/accounts/invite.ts', 33, 'true', 1, 4],
  ['access-control', 'src/accounts/invite.ts', 60, 'not-exploitable', 3, 4],
  ['access-control', 'src/accounts/roles.ts', 12, 'false', 1, 4],
  ['code-review', 'src/orders/total.ts', 64, 'false', 1, 4],
  ['code-review', 'src/orders/total.ts', 90, 'false', 2, 4],
  ['code-review', 'src/orders/total.ts', 121, 'false', 3, 4],
]

// The files whose line was edited: the two findings of each are of one function, which is what the platform matches by.
const edited: Partial<Record<string, string>> = { 'src/capture/retry.ts': 'sendAgain', 'src/refunds/handler.ts': 'refund' }

// What the last run could not read, which `What else needs a person` says.
const cutOff = ['src/capture/batch.ts', 'src/gateway/pool.ts', 'src/ledger/close.ts']

/** The file of one of the four runs, in the shape of the suite's results: the verdicts it holds, and what each profile reviewed. */
function pictureRun(run: number): { name: string, mimeType: string, buffer: Buffer } {
  interface Profile { providers: { lenses: Record<string, unknown> }, coverage: Array<{ file: string, status: string, reason?: string }> }
  const profiles: Record<string, Profile> = JSON.parse(resultFile('all-profiles').buffer.toString()).meta.profiles
  const shapes: Record<string, [shape: string, category: string]> = {
    security: ['security', 'injection'],
    'code-review': ['code-review', 'logic-error'],
    'access-control': ['security', 'missing-authorization'],
    'ci-workflows': ['code-review', 'broad-permissions'],
  }
  return changedResult('minimal', (result) => {
    const [template] = result.kept as Array<Record<string, unknown>>
    const meta = result.meta as { startedAt: string, source: { head: string }, profiles: Record<string, Profile>, incomplete: unknown[] }
    meta.startedAt = `2026-11-2${run}T10:00:00.000Z`
    meta.source.head = `${run + 3}`.repeat(40)
    meta.profiles = Object.fromEntries(Object.entries(shapes).map(([profile, [shape]]) => [profile, { ...profiles[shape]!, coverage: [] }]))
    result.kept = pictured.flatMap(([profile, file, line, , first, last], at) => {
      if (run < first || run > last) {
        return []
      }
      const sum = (at + 1).toString(16).padStart(16, '0')
      const coverage = meta.profiles[profile]!.coverage
      if (!coverage.some(entry => entry.file === file)) {
        coverage.push({ file, status: 'reviewed' })
      }
      const lenses = Object.keys(meta.profiles[profile]!.providers.lenses)
      return [{
        ...template,
        id: sum.slice(4),
        function: edited[file] ?? `handle${line}`,
        fingerprint: `${sum}:1`,
        profile,
        file,
        line,
        category: shapes[profile]![1],
        votes: lenses.map(angle => ({ angle, vote: { keep: true, reasoning: 'The line does what the claim says.' }, error: null, failure: null })),
      }]
    })
    if (run === 4) {
      meta.profiles.security!.coverage.push(...cutOff.map(file => ({ file, status: 'unreviewed', reason: 'reply-cut-off' })))
      meta.incomplete = cutOff.map(file => ({ profile: 'security', reason: 'reply-cut-off', file, detail: 'the reply was cut off' }))
    }
  })
}

test.beforeAll(async ({ playwright }) => {
  stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  const admin = await signedIn(playwright, people.admin.subject, stack.appURL)
  const added = await admin.post('/v1/projects', {
    data: { repository: 'https://code.example.com/acme/payments', name: 'payments', slug, defaultBranch: 'main' },
    headers: { 'X-Quorum-Platform': '1' },
  })
  expect(added.ok(), await added.text()).toBe(true)
  for (const run of [1, 2, 3, 4]) {
    const stored = await upload(admin, slug, pictureRun(run))
    expect(stored.status(), await stored.text()).toBe(201)
  }
  const rows = await queueOf(admin, slug)
  expect(rows, 'each pictured finding is one row of the queue').toHaveLength(pictured.length)
  for (const [, file, line, judged] of pictured) {
    if (judged === undefined) {
      continue
    }
    const row = rows.find(row => row.file === file && row.line === line)
    expect(row, `the queue holds ${file}:${line}`).toBeDefined()
    const reason = { true: undefined, false: 'wrong-claim', 'not-exploitable': 'not-in-execute-path' }[judged]
    await decide(admin, slug, row!.number, { axis: 'judgement', value: judged, reason, elapsedMs: 6000 })
  }
  await admin.dispose()
})

test.afterAll(async () => {
  await stack?.stop()
})

/** Every part has what it draws: the last part's heading is up, and none is left in its loading state. */
async function expectSettled(page: Page) {
  await expect(page.getByRole('heading', { name: 'Labels', exact: true })).toBeVisible()
  await expect(page.locator('[data-loading], [data-slot="skeleton"], .qp-skeleton')).toHaveCount(0)
}

for (const theme of ['light', 'dark'] as const) {
  test(`writes the dashboard in ${theme} @screenshots`, async ({ page }) => {
    mkdirSync(images, { recursive: true })
    await page.setViewportSize({ width: 1280, height: 1210 })
    await page.emulateMedia({ colorScheme: theme, contrast: 'no-preference', reducedMotion: 'reduce' })
    await page.addInitScript((chosen) => {
      localStorage.setItem('qp-theme', chosen)
      localStorage.setItem('qp-contrast', 'standard')
    }, theme)
    await signIn(page, people.admin.subject, stack.appURL)
    await page.goto(`${stack.appURL}/projects/${slug}`)
    await expect(page.getByRole('heading', { name: 'Twelve findings wait for a person', level: 1 })).toBeVisible()
    await expect(page.getByText('2 possible matches to confirm')).toBeVisible()
    await expectSettled(page)
    await expect(page.locator('html')).toHaveCSS('color-scheme', theme)
    await page.screenshot({ path: `${images}dashboard-${theme}.png`, animations: 'disabled', caret: 'initial' })
  })
}
