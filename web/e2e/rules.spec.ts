import type { APIRequestContext, Page } from '@playwright/test'
import { changedResult, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// What the platform does by itself to what a person decided, in Chromium (Decision 23): a suppression that a person asks for with a
// re-check, which takes the finding out of the queue's list and says how many it leaves out, and the re-check that lifts it when a
// later run changes the row it was made on. The admin adds a project of its own to each test and reads back through the API what
// the page recorded.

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
const triage = (page: Page) => page.locator('#triage')
const rowOf = (page: Page) => page.locator('tbody tr', { hasText: summary })

async function openFinding(page: Page, slug: string, number: number) {
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${number}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
}

test('a person suppresses a finding with a re-check and it leaves the queue', async ({ page }) => {
  const { slug, number } = await projectWith('suppress')
  await openFinding(page, slug, number)

  await triage(page).getByRole('button', { name: 'Suppress', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: `Suppress #${number}`, exact: true })
  await expect(dialog.getByText('A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.')).toBeVisible()
  await expect(dialog.getByText(/^Until \d{4}-\d{2}-\d{2} \(180 days, the organization's setting\)$/)).toBeVisible()
  await expect(dialog.getByRole('radio', { name: 'When its row changes', exact: true })).toBeChecked()
  await dialog.getByRole('textbox', { name: 'Note', exact: true }).fill('A fixture the tests read.')
  await dialog.getByRole('button', { name: 'Suppress', exact: true }).click()

  await expect(said(page, 'Recorded: suppressed.')).toBeVisible()
  await expect(dialog).toBeHidden()
  await expect(triage(page).getByRole('button', { name: 'Lift the suppression', exact: true })).toBeFocused()
  await expect(page.getByRole('region', { name: 'Decisions', exact: true })).toContainText(/Suppressed by .+ · until \d{4}-\d{2}-\d{2} · re-check when its row changes/)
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
  await triage(page).getByRole('button', { name: 'Lift the suppression', exact: true }).click()
  await expect(said(page, 'Recorded: suppression lifted.')).toBeVisible()
  await expect(triage(page).getByRole('button', { name: 'Suppress', exact: true })).toBeFocused()
  await page.goto(`/projects/${slug}/findings`)
  await expect(rowOf(page)).toHaveCount(1)
  await expect(page.getByText('suppressed finding', { exact: false })).toHaveCount(0)
})

test('a re-check that fires when a later run changes the row lifts the suppression, and the finding is listed again', async ({ page }) => {
  const { slug, number } = await projectWith('recheck')
  await openFinding(page, slug, number)
  await triage(page).getByRole('button', { name: 'Suppress', exact: true }).click()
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
  await expect(page.getByRole('region', { name: 'Decisions', exact: true })).toContainText('Suppression lifted by the rule: its row changed in run #3')
  await expect(triage(page).getByRole('button', { name: 'Suppress', exact: true })).toBeVisible()
})
