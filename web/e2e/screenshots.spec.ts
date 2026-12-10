import type { Page } from '@playwright/test'
import type { Stack } from './stack'
import { mkdirSync } from 'node:fs'
import { decide, expect, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people, root } from './server'
import { startStack } from './stack'

// The README's two screenshots: a project's dashboard, light and dark, at 1,280 by 800, written to docs/images/.
// They are taken from this suite's fixture alone, on a platform of their own over an empty database, so no real host,
// repository or name is in them: the repository is `code.example.com`, the person Ada of `example.com`. The spec is
// tagged `@screenshots`, which the configuration leaves out of every project unless QP_SCREENSHOTS is 1, and
// `make docs-screenshots` is the one command that sets it: CI never writes an image, so the history grows only
// when the look changes.

const slug = 'acme-payments'
const images = `${root}docs/images/`

let stack: Stack

test.beforeAll(async ({ playwright }) => {
  stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  const admin = await signedIn(playwright, people.admin.subject, stack.appURL)
  const added = await admin.post('/v1/projects', {
    data: { repository: 'https://code.example.com/acme/payments', name: 'payments', slug, defaultBranch: 'main' },
    headers: { 'X-Quorum-Platform': '1' },
  })
  expect(added.ok(), await added.text()).toBe(true)
  for (const name of ['all-profiles', 'minimal']) {
    const stored = await upload(admin, slug, resultFile(name))
    expect(stored.status(), await stored.text()).toBe(201)
  }
  // What the charts draw each of: a finding judged true, one judged false and one not exploitable, and the rest undecided.
  const rows = await queueOf(admin, slug)
  const decisions = [
    { value: 'true', elapsedMs: 4000 },
    { value: 'true', elapsedMs: 9000 },
    { value: 'false', reason: 'wrong-claim', elapsedMs: 6000 },
    { value: 'not-exploitable', reason: 'not-in-execute-path', elapsedMs: 12000 },
  ]
  for (const [index, decision] of decisions.entries()) {
    const row = rows[index]
    expect(row, `the fixture's queue holds a finding ${index + 1}`).toBeDefined()
    await decide(admin, slug, row!.number, { axis: 'judgement', ...decision })
  }
  await admin.dispose()
})

test.afterAll(async () => {
  await stack?.stop()
})

/** Every card has left its loading state: no chart's status line or skeleton is left. */
function expectSettled(page: Page) {
  return expect(page.locator('section > p[role="status"], [data-slot="skeleton"], .qp-skeleton')).toHaveCount(0)
}

for (const theme of ['light', 'dark'] as const) {
  test(`writes the dashboard in ${theme} @screenshots`, async ({ page }) => {
    mkdirSync(images, { recursive: true })
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.emulateMedia({ colorScheme: theme, contrast: 'no-preference', reducedMotion: 'reduce' })
    await page.addInitScript((chosen) => {
      localStorage.setItem('qp-theme', chosen)
      localStorage.setItem('qp-contrast', 'standard')
    }, theme)
    await signIn(page, people.admin.subject, stack.appURL)
    await page.goto(`${stack.appURL}/projects/${slug}`)
    await expect(page.getByRole('heading', { name: 'payments', level: 1 })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Open findings by judgement, per profile', exact: true }).getByRole('figure')).toBeVisible()
    await expectSettled(page)
    await expect(page.locator('html')).toHaveCSS('color-scheme', theme)
    await page.screenshot({ path: `${images}dashboard-${theme}.png`, animations: 'disabled', caret: 'initial' })
  })
}
