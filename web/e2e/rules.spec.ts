import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { changedResult, decisionsOf, expect, forgeJob, freshSlug, giveRole, newProject, queueOf, resultFile, signedIn, signIn, test, trustBinding, upload } from './fixtures'
import { people } from './server'
import { startStack } from './stack'

// What the platform does by itself to what a person decided, in Chromium (Decision 23): a suppression that a person asks for with a
// re-check, which takes the finding out of the queue's list and says how many it leaves out, and the re-check that lifts it when a
// later run changes the row it was made on; and the rule of a project that resolves a finding once complete runs on its default branch
// no longer see it, which an admin sets on the project's settings and which three pushes of a CI job of a forge of the suite then
// act on. The admin adds a project of its own to each test and reads back through the API what the page recorded.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
})

test.afterAll(async () => {
  await admin.dispose()
})

const summary = 'The handler returns before the response is written.'

async function projectWith(prefix: string, file = resultFile('minimal')) {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  expect((await upload(admin, slug, file)).status()).toBe(201)
  const row = (await queueOf(admin, slug)).find(candidate => candidate.summary === summary)
  expect(row, `a finding that says ${summary}`).toBeDefined()
  return { slug, number: row!.number }
}

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
// A toast's whole text: the toaster also announces it in a live region of its own, which this does not read.
const said = (page: Page, text: string) => toast(page).getByText(text, { exact: true })
// The acts under a finding's facts, and the button of a suppression's banner over its code.
const act = (page: Page, name: string) => page.locator('[data-acts]').getByRole('button', { name, exact: true })
const lift = (page: Page) => page.locator('[data-slot="suppressed-banner"]').getByRole('button', { name: 'Lift the suppression', exact: true })
const decisions = (page: Page) => page.locator('dt', { hasText: /^\s*Decisions\s*$/ }).locator('xpath=following-sibling::dd[1]')
const rowOf = (page: Page) => page.locator('tbody tr', { hasText: summary })

async function openFinding(page: Page, slug: string, number: number) {
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${number}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
}

test('a person suppresses a finding with a re-check and it leaves the queue', async ({ page }) => {
  const { slug, number } = await projectWith('suppress')
  await openFinding(page, slug, number)

  await act(page, 'Suppress').click()
  const dialog = page.getByRole('dialog', { name: `Suppress #${number}`, exact: true })
  await expect(dialog.getByText('A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.')).toBeVisible()
  await expect(dialog.getByText(/^Until \d{4}-\d{2}-\d{2} \(180 days, the organization's setting\)$/)).toBeVisible()
  await expect(dialog.getByRole('radio', { name: 'When its row changes: the line of code it cites', exact: true })).toBeChecked()
  await dialog.getByRole('textbox', { name: 'Note', exact: true }).fill('A fixture the tests read.')
  await dialog.getByRole('button', { name: 'Suppress', exact: true }).click()

  await expect(said(page, 'Recorded: suppressed.')).toBeVisible()
  await expect(dialog).toBeHidden()
  await expect(lift(page)).toBeFocused()
  await expect(decisions(page)).toContainText(/Suppressed by .+ · until \d{4}-\d{2}-\d{2} · re-check when its row changes/)
  const [suppression] = await decisionsOf(admin, slug, number)
  expect(suppression).toMatchObject({ axis: 'suppression', value: 'suppressed', recheck: 'row', deciderType: 'person', note: 'A fixture the tests read.' })
  expect(suppression!.expiresAt).toBeDefined()

  // The queue leaves it out, and says how many it leaves out, with a button that lists them.
  await page.goto(`/projects/${slug}/findings`)
  await expect(page.getByText(/^1 suppressed finding is not listed\./)).toBeVisible()
  await expect(rowOf(page)).toHaveCount(0)
  await page.getByRole('button', { name: 'List them', exact: true }).click()
  await expect(rowOf(page)).toHaveCount(1)
  await expect.poll(() => new URL(page.url()).searchParams.get('q')).toBe('status:open judgement:undecided suppression:suppressed')
  await expect(page.locator('[data-chip]')).toHaveText(['suppressed'])

  // Lifting it brings the finding back to the default list.
  await rowOf(page).getByRole('link', { name: summary }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
  await lift(page).click()
  await expect(said(page, 'Recorded: suppression lifted.')).toBeVisible()
  await expect(act(page, 'Suppress')).toBeFocused()
  await page.goto(`/projects/${slug}/findings`)
  await expect(rowOf(page)).toHaveCount(1)
  await expect(page.getByText('suppressed finding', { exact: false })).toHaveCount(0)
})

test('a re-check that fires when a later run changes the row lifts the suppression, and the finding is listed again', async ({ page }) => {
  const { slug, number } = await projectWith('recheck')
  await openFinding(page, slug, number)
  await act(page, 'Suppress').click()
  await page.getByRole('dialog', { name: `Suppress #${number}`, exact: true }).getByRole('button', { name: 'Suppress', exact: true }).click()
  await expect(said(page, 'Recorded: suppressed.')).toBeVisible()
  expect(await queueOf(admin, slug)).toEqual([])

  // The same row in the next run, which is another result: the suppression holds.
  const again = changedResult('minimal', (result) => {
    (result.meta as { durationMs: number }).durationMs += 1
  })
  expect((await upload(admin, slug, again)).status()).toBe(201)
  expect(await queueOf(admin, slug)).toEqual([])

  // The row the finding cites changes in the one after: the rule lifts the suppression in the transaction that reads the run.
  const changed = changedResult('minimal', (result) => {
    const [first] = result.kept as Array<Record<string, unknown>>
    first!.evidence = ' function handle(request) {\n+  return 1;\n   respond(request);\n }'
  })
  expect((await upload(admin, slug, changed)).status()).toBe(201)
  expect((await queueOf(admin, slug)).map(row => row.number)).toEqual([number])
  const [lifted] = await decisionsOf(admin, slug, number)
  expect(lifted).toMatchObject({ axis: 'suppression', value: 'none', deciderType: 'rule', recheck: 'row', run: 3 })

  await page.reload()
  await expect(decisions(page)).toContainText('Suppression lifted by the rule: its row changed in run #3')
  await expect(act(page, 'Suppress')).toBeVisible()
})

// A CI job's push to main, as a forge of the suite's makes it: the platform of this describe trusts the forge, and the results
// arrive through the exchange, by the command a CI runs. The three runs that do not see the finding are minimal's result with no
// verdict, whose coverage still lists the file as reviewed whole, each of its own duration so that none is another's duplicate.
test.describe('against a platform of its own that trusts a CI forge', () => {
  const project = freshSlug('rules-ci')
  let stack: Stack
  let local: APIRequestContext
  let dir: string

  test.beforeAll(async ({ playwright }) => {
    dir = mkdtempSync(join(tmpdir(), 'quorum-platform-rules-'))
    stack = await startStack({ mode: 'local', ci: { claims: forgeJob(`example/${project}`) } })
    local = await playwright.request.newContext({ baseURL: stack.appURL })
    const signedInLocally = await local.post('/auth/local', { data: { code: await stack.code() }, headers: { 'X-Quorum-Platform': '1' } })
    expect(signedInLocally.status(), await signedInLocally.text()).toBe(204)
    await newProject(local, project)
    await trustBinding(local, project, 'ci', `example/${project}`, stack.forge!.issuer)
  })

  test.afterAll(async () => {
    await local?.dispose()
    rmSync(dir, { recursive: true, force: true })
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  /** Submits a push whose result holds the finding or none, of the duration that names it, and returns the number of the run it made. */
  async function push(found: boolean, duration: number): Promise<number> {
    const file = join(dir, `result-${duration}.json`)
    const { buffer } = changedResult('minimal', (result) => {
      (result.meta as { durationMs: number }).durationMs = duration
      if (!found) {
        result.kept = []
      }
    })
    writeFileSync(file, buffer)
    const submitted = await stack.forge!.submit(project, file)
    expect(submitted, 'quorum-runner submit').toMatchObject({ code: 0, stderr: '' })
    const run = /submitted run #(\d+) of /.exec(submitted.stdout)
    expect(run, submitted.stdout).not.toBeNull()
    return Number(run![1])
  }

  const rule = (page: Page) => page.locator('section[aria-labelledby="rules-title"]')

  test('an admin sets the rule and a finding resolves after three complete runs', async ({ page }) => {
    expect(await push(true, 4001)).toBe(1)
    const [row] = await queueOf(local, project)
    expect(row?.summary, 'the finding run 1 found').toBe(summary)
    const number = row!.number

    // The admin turns the rule on, with the count it offers, and the card says it saved it.
    await page.context().addCookies((await local.storageState()).cookies)
    await page.goto(`${stack.appURL}/projects/${project}/settings`)
    await expect(rule(page).locator('#rules-on')).toHaveAttribute('aria-checked', 'false')
    await expect(rule(page).locator('#rules-runs')).toBeDisabled()
    await expect(rule(page).locator('#rules-runs')).toHaveValue('3')
    await rule(page).locator('#rules-on').click()
    await expect(rule(page).locator('#rules-runs')).toBeEnabled()
    await rule(page).getByRole('button', { name: 'Save', exact: true }).click()
    await expect(said(page, 'Saved.')).toBeVisible()
    await expect(rule(page).locator('#rules-on')).toHaveAttribute('aria-checked', 'true')
    // The picture of the sentence: a ring for each of the three runs, then the mark of what becomes of the finding.
    await expect(rule(page).locator('[data-ring]')).toHaveCount(3)
    await expect(rule(page).locator('[data-resolved]')).toHaveText('resolved')
    expect(await (await local.get(`/v1/projects/${project}/rules`)).json()).toEqual({ resolveAfterRuns: 3, defaultBranch: 'main' })

    // Two complete runs that do not see it leave it open: it is not resolved before the third.
    expect(await push(false, 4002)).toBe(2)
    expect(await push(false, 4003)).toBe(3)
    expect((await queueOf(local, project)).map(found => found.number)).toEqual([number])

    // The third resolves it, in the transaction that reads the run, and says which runs did not see it and what they reviewed.
    expect(await push(false, 4004)).toBe(4)
    expect(await queueOf(local, project)).toEqual([])
    expect((await queueOf(local, project, 'status:resolved judgement:all')).map(found => found.number)).toEqual([number])
    const [resolved] = await decisionsOf(local, project, number)
    expect(resolved).toMatchObject({
      axis: 'lifecycle',
      value: 'resolved',
      deciderType: 'rule',
      after: 3,
      branch: 'main',
      absences: [{ run: 2, file: 'src/handler.ts' }, { run: 3, file: 'src/handler.ts' }, { run: 4, file: 'src/handler.ts' }],
    })

    await page.goto(`${stack.appURL}/projects/${project}/findings/${number}`)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
    await expect(decisions(page)).toContainText('Resolved by the rule after 3 complete runs on main: not seen in runs #2, #3 and #4 (src/handler.ts reviewed whole)')
    await expect(act(page, 'Reopen')).toBeVisible()

    // A run that finds it again reopens it, by the rule, and the line says which run.
    expect(await push(true, 4005)).toBe(5)
    expect((await queueOf(local, project)).map(found => found.number)).toEqual([number])
    const [reopened] = await decisionsOf(local, project, number)
    expect(reopened).toMatchObject({ axis: 'lifecycle', value: 'open', deciderType: 'rule', foundIn: 5 })
    await page.reload()
    await expect(decisions(page)).toContainText('Reopened by the rule: found again in run #5')
  })
})

test('an admin who asks for a count out of its bounds is told under the field, which takes the focus, and nothing is saved', async ({ page }) => {
  const slug = freshSlug('rules-bounds')
  await newProject(admin, slug)
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/settings`)
  const card = page.locator('section[aria-labelledby="rules-title"]')
  await expect(card.locator('#rules-on')).toHaveAttribute('aria-checked', 'false')

  await card.locator('#rules-on').click()
  await card.locator('#rules-runs').fill('21')
  await card.getByRole('button', { name: 'Save', exact: true }).click()

  await expect(card.locator('#rules-runs-error')).toHaveText('A rule resolves after 2 to 20 complete runs.')
  await expect(card.locator('#rules-runs')).toBeFocused()
  await expect(card.locator('#rules-runs')).toHaveAttribute('aria-invalid', 'true')
  await expect(said(page, 'Saved.')).toHaveCount(0)
  expect(await (await admin.get(`/v1/projects/${slug}/rules`)).json()).toEqual({ resolveAfterRuns: null, defaultBranch: 'main' })

  // A count in its bounds is saved, and turning the rule off again removes it.
  await card.locator('#rules-runs').fill('20')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(said(page, 'Saved.')).toBeVisible()
  await expect(card.locator('#rules-runs-error')).toHaveCount(0)
  expect((await (await admin.get(`/v1/projects/${slug}/rules`)).json()).resolveAfterRuns).toBe(20)
  await card.locator('#rules-on').click()
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(card.locator('#rules-on')).toHaveAttribute('aria-checked', 'false')
  await expect.poll(async () => (await (await admin.get(`/v1/projects/${slug}/rules`)).json()).resolveAfterRuns).toBeNull()
})

test('a triager reads the rule and which role sets it, with no field', async ({ page }) => {
  const slug = freshSlug('rules-role')
  await newProject(admin, slug)
  const set = await admin.put(`/v1/projects/${slug}/rules`, { data: { resolveAfterRuns: 5 }, headers: { 'X-Quorum-Platform': '1' } })
  expect(set.ok(), await set.text()).toBe(true)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/settings`)

  const card = page.locator('section[aria-labelledby="rules-title"]')
  await expect(card.getByText('Findings resolve after 5 complete runs on main that do not see them.', { exact: true })).toBeVisible()
  await expect(card.getByText('Your role, triager, cannot set a rule: an admin can.', { exact: true })).toBeVisible()
  await expect(card.locator('#rules-runs')).toHaveCount(0)
  await expect(card.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0)
})
