import type { APIRequestContext, Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { changedResult, expect, freshSlug, giveRole, newProject, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The run view, the runs list and the dashboard, in the three browsers: what a run says of itself in the words of
// Decision 34, the people who sent it, and how the frame and the upload page lead to them.

let admin: APIRequestContext
let triager: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  // The viewer a spec below opens a run as: on a database no other spec has used, they hold no role yet.
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
  triager = await signedIn(playwright, people.triager.subject)
})

test.afterAll(async () => {
  await admin.dispose()
  await triager.dispose()
})

const usage = { inputTokens: 1234567, outputTokens: 89000 }
function callsOf(model: string) {
  return {
    model,
    served: [{ model, calls: 7 }],
    research: { calls: 3, failed: { timeout: 1 }, stopped: 0, retried: 2, reused: 0, usage, callMs: { total: 900, longest: 500 } },
    vote: { calls: 4, failed: {}, stopped: 0, retried: 0, reused: 0, usage, callMs: { total: 800, longest: 300 } },
  }
}

/** A full result as a run that kept its tokens, lanes, calls and an adaptation would have written it. */
function detailed(costUsd: number | undefined, tokens = 1234567) {
  return changedResult('minimal', (result) => {
    const meta = result.meta as Record<string, unknown>
    meta.usage = { inputTokens: tokens, outputTokens: 89000, ...costUsd === undefined ? {} : { costUsd } }
    meta.calls = { local: callsOf('example-model') }
    meta.concurrency = { local: { limit: 'auto', start: 4, lowest: 2, highest: 8, cuts: 1, headers: true } }
    meta.adaptations = [{ provider: 'local', setting: 'thinking', from: 'high', to: 'low', cause: 'cut-off-thinking' }]
  })
}

async function open(page: Page, subject: string, path: string) {
  await signIn(page, subject)
  await page.goto(path)
}

const head = (page: Page) => page.getByRole('heading', { level: 1 })
const detail = (page: Page, label: string) => page.locator('dt', { hasText: new RegExp(`^${label}$`) }).locator('xpath=following-sibling::dd[1]')

test('draws a full result\'s run and a public view\'s', async ({ page }) => {
  const slug = freshSlug('runs')
  await newProject(admin, slug)
  expect((await upload(triager, slug, detailed(1.5))).status()).toBe(201)
  expect((await upload(triager, slug, detailed(undefined, 7654321))).status()).toBe(201)
  expect((await upload(admin, slug, resultFile('public-view'))).status()).toBe(201)

  // A full result with the cost its result states: the head, when it ran, the profile and its stages, then each line.
  await open(page, people.admin.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText(`Run #1 · ${slug} · range 1111111...3333333 · quorum 0.18.0 · a full result · uploaded by ${people.triager.name}`)
  await expect(page.getByText(/^code-review · started 10:00:00 UTC on 2026-11-30 · took 4\.2s · read in /)).toBeVisible()
  await expect(page.getByLabel('Profiles')).toContainText('code-review research 1 part · 1 finding listed · panel 3 votes · 1 kept, 0 discarded, 0 unreviewed')
  await expect(page.getByLabel('Profiles')).toContainText('stages: research 1.2s · dedup 0.0s · panel 2.9s')
  await expect(detail(page, 'adapted')).toHaveText('local: thinking from high to low (a reply ran out of room while reasoning)')
  await expect(detail(page, 'lanes')).toHaveText('local: from 4, between 2 and 8, 1 cut')
  await expect(detail(page, 'tokens')).toHaveText('1,234,567 in · 89,000 out · $1.50')
  await expect(detail(page, 'calls')).toHaveText('local: 7 calls, 1 failed, 2 retried')
  for (const none of ['gaps', 'left out', 'flags']) {
    await expect(detail(page, none)).toHaveText('none')
  }
  await expect(page.getByRole('link', { name: 'Download the result' })).toBeHidden()

  // The same run with no cost stated says no cost.
  await page.goto(`/projects/${slug}/runs/2`)
  await expect(detail(page, 'tokens')).toHaveText('7,654,321 in · 89,000 out')

  // A public view: the research is withheld, and so are the tokens and the calls.
  await page.goto(`/projects/${slug}/runs/3`)
  await expect(head(page)).toHaveText(`Run #3 · ${slug} · range 1111111...3333333 · quorum 0.18.0 · a public view · uploaded by ${people.admin.name}`)
  await expect(page.getByLabel('Profiles')).toContainText('code-review research withheld from a public view · 1 kept, 4 discarded, 0 unreviewed')
  await expect(detail(page, 'tokens')).toHaveText('withheld from a public view')
  await expect(detail(page, 'calls')).toHaveText('withheld from a public view')
  await expect(page.locator('dt', { hasText: /^lanes$/ })).toBeHidden()
})

test('offers a stored-unread run\'s download', async ({ page, browserName }) => {
  const slug = freshSlug('stored')
  await newProject(admin, slug)
  const file = resultFile('newer')
  expect((await upload(triager, slug, file)).status()).toBe(202)

  await open(page, people.triager.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText('Run #1 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.')

  // What the link names is the result, byte for byte, as an attachment.
  const link = page.getByRole('link', { name: 'Download the result' })
  const served = await page.request.get((await link.getAttribute('href')) ?? '')
  expect(served.status()).toBe(200)
  expect(served.headers()['content-disposition']).toMatch(/^attachment; filename="run-1\.json"$/)
  expect(await served.body()).toEqual(file.buffer)

  // Clicking it saves that file. Playwright's WebKit starts no download from this page, so the two browsers that do are asked.
  if (browserName !== 'webkit') {
    const download = page.waitForEvent('download')
    await link.click()
    const saved = await download
    expect(saved.suggestedFilename()).toBe('run-1.json')
    expect(readFileSync(await saved.path())).toEqual(file.buffer)
  }

  // The list says so too.
  await page.goto(`/projects/${slug}/runs`)
  await expect(page.getByRole('link', { name: /^Run #1 · quorum 9\.0\.0 · .* · 0 kept · stored, not read$/ })).toBeVisible()
})

test('names the provenance and the uploader of every run', async ({ page }) => {
  const slug = freshSlug('who')
  await newProject(admin, slug)
  expect((await upload(triager, slug, detailed(1.5, 1))).status()).toBe(201)
  expect((await upload(admin, slug, detailed(1.5, 2))).status()).toBe(201)

  await open(page, people.viewer.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText(new RegExp(`· a full result · uploaded by ${people.triager.name}$`))
  await page.goto(`/projects/${slug}/runs/2`)
  await expect(head(page)).toHaveText(new RegExp(`· a full result · uploaded by ${people.admin.name}$`))

  // The API says the same: an upload is a claim, whose provenance is `upload` and whose uploader is the person.
  const first = await (await admin.get(`/v1/projects/${slug}/runs/1`)).json() as { provenance: string, uploadedBy: string }
  expect(first).toMatchObject({ provenance: 'upload', uploadedBy: people.triager.name })
})

test('leads to the runs, a run and the dashboard from the frame and from the upload page', async ({ page }) => {
  const slug = freshSlug('frame')
  await newProject(admin, slug)
  expect((await upload(triager, slug, resultFile('minimal'))).status()).toBe(201)
  expect((await upload(triager, slug, resultFile('newer'))).status()).toBe(202)

  await open(page, people.admin.subject, `/projects/${slug}/findings`)
  const views = page.getByRole('navigation', { name: 'Main' })
  await expect(views.getByRole('link')).toHaveText(['Overview', 'Projects', 'Dashboard', /^Findings/, 'Runs', 'Upload', 'Settings', 'Members', 'Platform'])
  // What was moved off the summary: the queue says that no proof was validated.
  await expect(page.getByText('Proof: none validated, no validator runs on this platform yet.')).toBeVisible()

  await views.getByRole('link', { name: 'Runs', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs$`))
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText(`${slug}`)
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).locator('[aria-current="page"]')).toHaveText('Runs')
  await expect(page.getByRole('listitem').filter({ hasText: 'Run #' })).toHaveCount(2)
  await expect(page.getByRole('link', { name: /^Run #2 · / })).toBeVisible()
  await page.getByRole('link', { name: /^Run #1 · range 1111111\.\.\.3333333/ }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/1$`))
  await expect(head(page)).toContainText(`Run #1 · ${slug}`)

  await views.getByRole('link', { name: 'Dashboard', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}$`))
  await expect(head(page)).toHaveText(slug)
  await expect(page.getByText(new RegExp(`^github\\.com/example/${slug} · default branch main · last run #1 of 3333333 \\(.*, a full result\\)$`))).toBeVisible()
  await expect(page.getByRole('link', { name: 'Open: 1, 1 undecided', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Last run: #1, .* · 1 kept · no gap$/ })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Oldest undecided: 0 days, code-review, high · no due dates set', exact: true })).toBeVisible()

  // The upload page's last line leads to the run it stored.
  await views.getByRole('link', { name: 'Upload', exact: true }).click()
  await page.getByRole('combobox', { name: /^Project/ }).click()
  await page.keyboard.type(slug)
  await page.keyboard.press('Enter')
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Choose a file' }).click()
  await (await chooser).setFiles(changedResult('minimal', (result) => {
    (result.meta as Record<string, unknown>).durationMs = 4300
  }))
  await page.getByRole('link', { name: 'Open run #3' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/3$`))
  await expect(head(page)).toContainText(`Run #3 · ${slug}`)
})
