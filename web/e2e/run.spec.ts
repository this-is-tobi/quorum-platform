import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { changedResult, expect, freshSlug, githubJob, giveRole, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { reachable } from './reachable'
import { people } from './server'
import { markRunAsCI } from './stack'

// The run's page, the runs page and the dashboard, in Chromium (Decision 23; the stored-unread download and a refused run's
// page in the three): what a run says of itself in the words of Decision 34, the people who sent it, and how the frame and
// the upload page lead to them. A time is the browser's, so the zone is fixed.

test.use({ timezoneId: 'UTC' })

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
const about = (page: Page) => page.locator('header p').first()
const card = (page: Page, title: string) => page.getByRole('region', { name: title, exact: true })

test('draws a full result\'s run and a public view\'s', async ({ page }) => {
  const slug = freshSlug('runs')
  await newProject(admin, slug)
  expect((await upload(triager, slug, detailed(1.5))).status()).toBe(201)
  expect((await upload(triager, slug, detailed(undefined, 7654321))).status()).toBe(201)
  expect((await upload(admin, slug, resultFile('public-view'))).status()).toBe(201)

  // A full result with the cost its result states: the title, what it is, when it ran, the profile and its stages, then each card.
  await open(page, people.admin.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText('Run #1')
  await expect(about(page)).toHaveText(`range 1111111...3333333 · quorum 0.18.0 · a full result · uploaded by ${people.triager.name}`)
  await expect(page.getByText(/^code-review · started 10:00:00 on 2026-11-30 · took 4\.2s · read in /)).toBeVisible()
  await expect(card(page, 'Profiles')).toContainText('code-review1 part · 1 listed3 votes100')
  await expect(card(page, 'Profiles')).toContainText('stages: research 1.2s · dedup 0.0s · panel 2.9s')
  await expect(card(page, 'Coverage')).toContainText(/\d+ files?: \d+ reviewed whole · \d+ in part · \d+ left/)
  await expect(card(page, 'Adapted')).toContainText('local: thinking from high to low (a reply ran out of room while reasoning)')
  await expect(card(page, 'Lanes')).toContainText('local: from 4, between 2 and 8, 1 cut')
  await expect(card(page, 'Tokens and calls')).toContainText('1,234,567 in · 89,000 out · $1.50')
  await expect(card(page, 'Tokens and calls')).toContainText('local: 7 calls, 1 failed, 2 retried')
  for (const none of ['Gaps', 'Left out', 'Flags']) {
    await expect(card(page, none).locator('li')).toHaveText('none')
  }
  await expect(page.getByRole('link', { name: 'Download the result' })).toBeVisible()

  // The same run with no cost stated says no cost.
  await page.goto(`/projects/${slug}/runs/2`)
  await expect(card(page, 'Tokens and calls')).toContainText('7,654,321 in · 89,000 out')
  await expect(card(page, 'Tokens and calls')).not.toContainText('$')

  // A public view: the research is withheld, and so are the tokens and the calls.
  await page.goto(`/projects/${slug}/runs/3`)
  await expect(about(page)).toHaveText(`range 1111111...3333333 · quorum 0.18.0 · a public view · uploaded by ${people.admin.name}`)
  await expect(card(page, 'Profiles')).toContainText('code-review')
  await expect(card(page, 'Profiles')).toContainText('withheldwithheld140')
  await expect(card(page, 'Tokens and calls').locator('dd')).toHaveText(['withheld from a public view', 'withheld from a public view'])
  await expect(card(page, 'Lanes')).toBeHidden()
})

test('opens the findings of a run, and offers its result to download', async ({ page }) => {
  const slug = freshSlug('open')
  await newProject(admin, slug)
  expect((await upload(triager, slug, resultFile('all-profiles'))).status()).toBe(201)

  await open(page, people.admin.subject, `/projects/${slug}/runs/1`)
  const findings = page.getByRole('link', { name: 'Open its findings' })
  await expect(findings).toHaveAttribute('href', `/projects/${slug}/findings?q=status:all+judgement:all+run:1`)
  await findings.click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings\\?q=status:all\\+judgement:all\\+run:1$`))
  await expect(page.getByRole('grid')).toBeVisible()

  // A run that was read keeps its bytes, which its page offers.
  await page.goBack()
  const served = await page.request.get((await page.getByRole('link', { name: 'Download the result' }).getAttribute('href')) ?? '')
  expect(served.status()).toBe(200)
  expect(await served.body()).toEqual(resultFile('all-profiles').buffer)
})

test('draws the runs page: the time and tokens beside the coverage, then a row for each run', async ({ page }) => {
  const slug = freshSlug('list')
  await newProject(admin, slug)
  expect((await upload(triager, slug, detailed(1.5))).status()).toBe(201)
  expect((await upload(admin, slug, resultFile('public-view'))).status()).toBe(201)
  expect((await upload(triager, slug, resultFile('newer'))).status()).toBe(202)

  await open(page, people.admin.subject, `/projects/${slug}/runs`)
  await expect(head(page)).toHaveText('Runs')
  await expect(page.locator('header p').first()).toHaveText(`${slug} · 3 runs · 1 stored, not read`)
  await expect(page.getByRole('figure', { name: 'Time and tokens per run' })).toBeVisible()
  await expect(page.getByRole('figure', { name: 'Coverage of each run' })).toBeVisible()

  const rows = page.getByRole('table', { name: `Runs of ${slug}, newest first` }).locator('tbody tr')
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(0)).toContainText('stored, not read')
  await expect(rows.nth(1)).toContainText('range 1111111...3333333')
  await expect(rows.nth(1)).toContainText('withheld')
  await expect(rows.nth(2)).toContainText('1 · 1 new')
  await expect(rows.nth(2)).toContainText('4.2s')
  await expect(rows.nth(2)).toContainText('1.2M in · 89k out')

  // A row opens its run by the link of its first cell.
  await rows.nth(2).getByRole('link', { name: '#1' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/1$`))
  await page.goBack()

  // Under 640 px each row is a card, which keeps the link and names each value.
  await page.setViewportSize({ width: 375, height: 800 })
  await expect(page.getByRole('table', { name: `Runs of ${slug}, newest first` })).toHaveCSS('display', 'block')
  await expect(rows.nth(2).getByRole('link', { name: '#1' })).toBeVisible()
  await expect(rows.nth(2).locator('td').nth(4)).toHaveAttribute('data-label', 'Kept')

  // The upload is offered where it can be made.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.getByRole('link', { name: 'Upload a result' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/upload$`))
})

test('says a project has no run yet, and offers the upload', async ({ page }) => {
  const slug = freshSlug('norun')
  await newProject(admin, slug)

  await open(page, people.admin.subject, `/projects/${slug}/runs`)
  await expect(page.getByText('No run yet.', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Upload a result' }).first()).toBeVisible()
})

test('says there is no such run, and leads back to the runs', async ({ page }) => {
  const slug = freshSlug('nosuch')
  await newProject(admin, slug)

  await open(page, people.admin.subject, `/projects/${slug}/runs/999`)
  await expect(page.getByText('No such run.', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Back to the runs' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs$`))
})

test('says a run was refused when it was read, with the title of its problem', { tag: '@browsers' }, async ({ page }) => {
  const slug = freshSlug('refused')
  await newProject(admin, slug)
  expect((await upload(triager, slug, resultFile('minimal'))).status()).toBe(201)
  // No upload leaves a run refused when it was read on a platform that holds every release it was sent: the answer is the platform's, as the API gives it.
  await page.route(`**/v1/projects/${slug}/runs/1`, route => route.fulfill({
    contentType: 'application/json',
    body: JSON.stringify({ number: 1, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'refused', profiles: [], receivedAt: '2026-11-30T10:12:00Z', refusal: { code: 'upload.not-valid', title: 'The result is not one quorum 9.0.0 writes, at meta.profiles.' } }),
  }))

  await open(page, people.admin.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText('Run #1')
  await expect(page.getByRole('alert')).toHaveText('Run #1 · refused when read: The result is not one quorum 9.0.0 writes, at meta.profiles.')
  await expect(page.getByRole('link', { name: 'Download the result' })).toBeHidden()
})

test('offers a stored-unread run\'s download', { tag: '@browsers' }, async ({ page, browserName }) => {
  const slug = freshSlug('stored')
  await newProject(admin, slug)
  const file = resultFile('newer')
  expect((await upload(triager, slug, file)).status()).toBe(202)

  await open(page, people.triager.subject, `/projects/${slug}/runs/1`)
  await expect(head(page)).toHaveText('Run #1')
  await expect(page.getByRole('alert')).toContainText('Run #1 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.')

  // What the link names is the result, byte for byte, as an attachment.
  const link = page.getByRole('link', { name: 'Download the result' })
  const served = await page.request.get((await link.getAttribute('href')) ?? '')
  expect(served.status()).toBe(200)
  expect(served.headers()['content-disposition']).toMatch(/^attachment; filename="run-1\.json"$/)
  expect(await served.body()).toEqual(file.buffer)

  // Clicking it saves that file: the bytes saved are the stored result's. Playwright's WebKit on macOS raised no `download` event
  // for a click on this link within 5 s, while a navigation to the same address downloads it. The cause is not known (the
  // self-signed certificate of the harness's server is a suspect), so WebKit on macOS is asked for the address, and the click is
  // left to the other engines, Linux's WebKit included: CI's first run decides whether it takes the click, and if it does not,
  // the navigation is kept for it too, with the measurement written here.
  const download = page.waitForEvent('download')
  if (browserName === 'webkit' && process.platform === 'darwin') {
    await page.evaluate(href => location.assign(href), (await link.getAttribute('href'))!)
  } else {
    await link.click()
  }
  const saved = await download
  expect(saved.suggestedFilename()).toBe('run-1.json')
  expect(readFileSync(await saved.path())).toEqual(file.buffer)

  // The list says so too.
  await page.goto(`/projects/${slug}/runs`)
  await expect(page.getByRole('row').filter({ hasText: 'stored, not read' }).getByRole('link', { name: '#1' })).toBeVisible()
})

test('names the provenance and the uploader of every run', async ({ page }) => {
  const slug = freshSlug('who')
  await newProject(admin, slug)
  expect((await upload(triager, slug, detailed(1.5, 1))).status()).toBe(201)
  expect((await upload(admin, slug, detailed(1.5, 2))).status()).toBe(201)

  await open(page, people.viewer.subject, `/projects/${slug}/runs/1`)
  await expect(about(page)).toHaveText(new RegExp(`· a full result · uploaded by ${people.triager.name}$`))
  await page.goto(`/projects/${slug}/runs/2`)
  await expect(about(page)).toHaveText(new RegExp(`· a full result · uploaded by ${people.admin.name}$`))

  // The API says the same: an upload is a claim, whose provenance is `upload` and whose uploader is the person.
  const first = await (await admin.get(`/v1/projects/${slug}/runs/1`)).json() as { provenance: string, uploadedBy: string }
  expect(first).toMatchObject({ provenance: 'upload', uploadedBy: people.triager.name })
})

// What an anchor of the page says of where it goes and what it hands over, read from the DOM.
function anchorsOf(anchors: Locator) {
  return anchors.evaluateAll(links => links.map(link => ({
    text: link.textContent,
    href: link.getAttribute('href'),
    rel: link.getAttribute('rel'),
    referrerpolicy: link.getAttribute('referrerpolicy'),
  })))
}

test('links a CI run\'s repository, pull request, commit and run, and its findings\' files, to its forge and nowhere else', async ({ page }) => {
  const slug = freshSlug('forge')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('all-profiles'))).status()).toBe(201)
  markRunAsCI(slug, 1, { ...githubJob, repository: `example/${slug}`, event: 'pull_request', ref: 'refs/pull/7/merge', pullRequest: 7 })
  const repository = `https://github.com/example/${slug}`
  const noReferrer = { rel: 'noopener noreferrer', referrerpolicy: 'no-referrer' }

  await open(page, people.admin.subject, `/projects/${slug}/runs/1`)
  const provenance = page.locator('[data-slot="run-provenance"]')
  await expect(provenance).toContainText('What CI says it ran')
  expect(await anchorsOf(provenance.locator('a'))).toEqual([
    { text: `example/${slug}`, href: repository, ...noReferrer },
    { text: 'pull request 7', href: `${repository}/pull/7`, ...noReferrer },
    { text: 'commit 1f3a9c2', href: `${repository}/commit/${githubJob.commit}`, ...noReferrer },
    { text: 'run 1234 attempt 1', href: `${repository}/actions/runs/1234/attempts/1`, ...noReferrer },
  ])
  // Nothing else of the page reaches off the platform: the four links are the page's only addresses, and it fetches and runs nothing.
  expect(await page.evaluate(reachable)).toMatchObject({
    fetching: [],
    handlers: [],
    links: [repository, `${repository}/pull/7`, `${repository}/commit/${githubJob.commit}`, `${repository}/actions/runs/1234/attempts/1`],
  })

  // A finding's file is at the head of the run's range, the line after a fragment, each segment of the path written as a component.
  const [found] = await queueOf(admin, slug)
  const head = (JSON.parse(resultFile('all-profiles').buffer.toString()) as { meta: { source: { head: string } } }).meta.source.head
  await page.goto(`/projects/${slug}/findings/${found!.number}`)
  const onForge = page.locator('a[referrerpolicy="no-referrer"]')
  await expect(onForge).toBeVisible()
  const file = found!.file.split('/').map(encodeURIComponent).join('/')
  const href = `${repository}/blob/${head}/${file}#L${found!.line}`
  expect(await anchorsOf(onForge)).toEqual([{ text: 'View on github.com', href, ...noReferrer }])
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], handlers: [], links: [href] })
})

test('leads to the runs, a run and the dashboard from the frame and from the upload page', async ({ page }) => {
  const slug = freshSlug('frame')
  await newProject(admin, slug)
  expect((await upload(triager, slug, resultFile('minimal'))).status()).toBe(201)
  expect((await upload(triager, slug, resultFile('newer'))).status()).toBe(202)

  await open(page, people.admin.subject, `/projects/${slug}/findings`)
  const views = page.getByRole('navigation', { name: 'Main' })
  await expect(views.getByRole('link')).toHaveText(['Overview', 'Projects', 'Findings', 'Dashboard', /^Findings/, 'Runs', 'Blind labels', 'Upload', 'Settings', 'Members', 'Teams', 'Platform', 'Audit log'])
  // What was moved off the summary: the queue says that no proof was validated.
  await expect(page.getByText('Proof: none validated, no validator runs on this platform yet.')).toBeVisible()

  await views.getByRole('link', { name: 'Runs', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs$`))
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText(`${slug}`)
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).locator('[aria-current="page"]')).toHaveText('Runs')
  await expect(page.getByRole('table', { name: /^Runs of .+, newest first$/ }).locator('tbody tr')).toHaveCount(2)
  await expect(page.getByRole('link', { name: '#2', exact: true })).toBeVisible()
  await page.getByRole('link', { name: '#1', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/1$`))
  await expect(head(page)).toHaveText('Run #1')
  await expect(about(page)).toContainText('range 1111111...3333333')

  await views.getByRole('link', { name: 'Dashboard', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}$`))
  await expect(head(page)).toHaveText(slug)
  await expect(page.getByText(new RegExp(`^code\\.example\\.com/example/${slug} · default branch main · last run #1 of 3333333 \\(.*, a full result\\)$`))).toBeVisible()
  await expect(page.getByRole('link', { name: 'Open: 1, 1 undecided', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Last run: #1, .* · 1 kept · no gap$/ })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Oldest undecided: 0 days, code-review, high · no due dates set', exact: true })).toBeVisible()

  // The upload page's last line leads to the run it stored.
  await views.getByRole('link', { name: 'Upload', exact: true }).click()
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Choose a file' }).click()
  await (await chooser).setFiles(changedResult('minimal', (result) => {
    (result.meta as Record<string, unknown>).durationMs = 4300
  }))
  await page.getByRole('link', { name: 'Open run #3' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/3$`))
  await expect(head(page)).toHaveText('Run #3')
})
