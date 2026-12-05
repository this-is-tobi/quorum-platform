import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from '@playwright/test'
import { changedResult, decide, decisionsOf, freshSlug, giveRole, newProject, queueOf, resultFile, runCFile, signedIn, signIn, upload } from './fixtures'
import { people } from './server'

// The queue, in the three browsers, as a triager works it: by keyboard alone, the admin adding a project of
// its own to each test and reading back through the API what the page recorded.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
})

test.afterAll(async () => {
  await admin.dispose()
})

async function projectWith(prefix: string, file: { name: string, mimeType: string, buffer: Buffer } | null = resultFile('all-profiles')) {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  if (file) {
    expect((await upload(admin, slug, file)).status()).toBe(201)
  }
  return slug
}

async function openQueue(page: Page, slug: string) {
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings`)
  await expect(page.getByRole('textbox', { name: 'Filter' })).toBeVisible()
}

const selectedRow = (page: Page) => page.locator('tr[aria-selected="true"]')
// Reka names the dialog after the key that opened it, so the chooser is found by its heading.
const chooserOf = (page: Page, title: string) => page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: title }) })
const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })

const queueKeys = 'j k move · enter opens · / filters · d shows or hides the discarded · t f n u r decide · ? shows every key'
const findingKeys = 'j k next and previous finding · escape goes back to the queue · t f n u r decide · ? shows every key'
const rowOf = (page: Page, summary: string) => page.locator('tbody tr', { hasText: summary })
const triageOf = (page: Page, summary: string) => rowOf(page, summary).locator('td').nth(3)
// A toast's whole text: Reka also announces it in a live region of its own, which this does not read.
const said = (page: Page, text: string) => toast(page).getByText(text, { exact: true })

test('triages a queue by keyboard alone: j, k, enter, t, f then w, n then p, u and r', async ({ page }) => {
  const slug = await projectWith('keys')
  const queue = await queueOf(admin, slug)
  expect(queue).toHaveLength(7)
  const [first, second, third, fourth, fifth] = queue
  await openQueue(page, slug)
  await expect(selectedRow(page)).toContainText(first!.summary)
  await expect(page.getByRole('contentinfo')).toHaveText(queueKeys)

  // j and k move the selection, enter opens the finding and escape comes back to the queue.
  await page.keyboard.press('j')
  await expect(selectedRow(page)).toContainText(second!.summary)
  await page.keyboard.press('k')
  await expect(selectedRow(page)).toContainText(first!.summary)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(`/projects/${slug}/findings/${first!.number}`)
  await expect(page.getByRole('heading', { level: 1 })).toContainText(first!.profile)
  await expect(page.getByRole('contentinfo')).toHaveText(findingKeys)
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(`/projects/${slug}/findings`)
  await expect(selectedRow(page)).toContainText(first!.summary)

  // t judges the selected finding true: its row stays, selected, and says what holds now.
  await page.keyboard.press('t')
  await expect(said(page, 'Recorded: true. u sets it back to undecided.')).toBeVisible()
  await expect(selectedRow(page)).toContainText(first!.summary)
  await expect(triageOf(page, first!.summary)).toHaveText('true')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })

  // u, on the finding that is still there, sets it back: it follows the decision the row read.
  await page.keyboard.press('u')
  await expect(said(page, 'Recorded: undecided.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided')
  expect((await decisionsOf(admin, slug, first!.number)).map(decision => decision.value)).toEqual(['undecided', 'true'])

  // j moves on; f, then w: false, the claim is wrong.
  await page.keyboard.press('j')
  await expect(selectedRow(page)).toContainText(second!.summary)
  await page.keyboard.press('f')
  const why = chooserOf(page, 'Why false?')
  await expect(why).toBeVisible()
  await page.keyboard.press('w')
  await page.keyboard.press('Enter')
  await expect(why).toBeHidden()
  await expect(said(page, 'Recorded: false: wrong claim. u sets it back to undecided.')).toBeVisible()
  await expect(selectedRow(page)).toContainText(second!.summary)
  await expect(triageOf(page, second!.summary)).toHaveText('false: wrong claim')
  expect((await decisionsOf(admin, slug, second!.number))[0]).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim' })

  // n, then p: not exploitable, not in the execute path.
  await page.keyboard.press('j')
  await expect(selectedRow(page)).toContainText(third!.summary)
  await page.keyboard.press('n')
  await expect(chooserOf(page, 'Why not exploitable?')).toBeVisible()
  await page.keyboard.press('p')
  await page.keyboard.press('Enter')
  await expect(said(page, 'Recorded: not exploitable: not in the execute path. u sets it back to undecided.')).toBeVisible()
  await expect(triageOf(page, third!.summary)).toHaveText('not exploitable: not in the execute path')
  expect((await decisionsOf(admin, slug, third!.number))[0]).toMatchObject({ axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path' })

  // f, then c, the place of the code, tab to the note and enter: false, checked elsewhere.
  await page.keyboard.press('j')
  await expect(selectedRow(page)).toContainText(fourth!.summary)
  await page.keyboard.press('f')
  await page.keyboard.press('c')
  await page.keyboard.type('src/guard.ts:3-9')
  await page.keyboard.press('Tab')
  await page.keyboard.type('The guard stops it.')
  await page.keyboard.press('Enter')
  await expect(said(page, 'Recorded: false: checked elsewhere (1 location). u sets it back to undecided.')).toBeVisible()
  await expect(triageOf(page, fourth!.summary)).toHaveText('false: checked elsewhere (1 location)')
  expect((await decisionsOf(admin, slug, fourth!.number))[0]).toMatchObject({ value: 'false', reason: 'checked-elsewhere', locations: ['src/guard.ts:3-9'], note: 'The guard stops it.' })

  // The decided rows stayed. The same filter line applied again reads the queue, and they are gone.
  await expect(page.locator('tbody tr')).toHaveCount(7)
  await page.keyboard.press('/')
  await page.keyboard.press('Enter')
  await expect(page.locator('tbody tr')).toHaveCount(4)
  for (const gone of [second!, third!, fourth!]) {
    await expect(rowOf(page, gone.summary)).toHaveCount(0)
  }
  await expect(rowOf(page, first!.summary)).toHaveCount(1)
  await expect(rowOf(page, fifth!.summary)).toHaveCount(1)

  // r resolves a finding and reopens it: from a queue that shows the decided too.
  await page.keyboard.press('/')
  await page.keyboard.type('judgement:all status:all')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/q=judgement:all\+status:all|q=judgement%3Aall\+status%3Aall/)
  await expect(selectedRow(page)).toContainText(first!.summary)
  await page.keyboard.press('r')
  await expect(said(page, 'Recorded: resolved. r reopens it.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided, resolved')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'lifecycle', value: 'resolved' })
  await page.keyboard.press('r')
  await expect(said(page, 'Recorded: reopened. r resolves it.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'lifecycle', value: 'open' })
})

test('shows a conflict in the queue and then the other person\'s decision in the row', async ({ page }) => {
  const slug = await projectWith('queue-conflict')
  const [first] = await queueOf(admin, slug)
  await openQueue(page, slug)
  await expect(selectedRow(page)).toContainText(first!.summary)

  // Another person decides the same finding while the queue is open: the row was not told.
  await decide(admin, slug, first!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })

  await page.keyboard.press('t')
  await expect(said(page, 'Someone else decided this finding since you opened it: the page now shows their decision.')).toBeVisible()
  await expect(selectedRow(page)).toContainText(first!.summary)
  await expect(triageOf(page, first!.summary)).toHaveText('false: wrong claim')
  // Nothing of the loser's was recorded.
  expect(await decisionsOf(admin, slug, first!.number)).toMatchObject([{ value: 'false', decider: { name: people.admin.name } }])
})

test('waits while a chooser is open, and records its decision on the finding it was opened for', async ({ page }) => {
  const slug = await projectWith('chooser-open')
  const [first, second] = await queueOf(admin, slug)
  await openQueue(page, slug)
  await expect(selectedRow(page)).toContainText(first!.summary)

  await page.keyboard.press('f')
  const why = chooserOf(page, 'Why false?')
  await expect(why).toBeVisible()
  for (const key of ['j', 'k', 'd', 'u', 't']) {
    await page.keyboard.press(key)
  }
  await expect(selectedRow(page)).toContainText(first!.summary)
  await expect(page).toHaveURL(`/projects/${slug}/findings`)
  await page.keyboard.press('w')
  await page.keyboard.press('Enter')
  await expect(why).toBeHidden()

  expect((await decisionsOf(admin, slug, first!.number))).toMatchObject([{ value: 'false', reason: 'wrong-claim' }])
  expect(await decisionsOf(admin, slug, second!.number)).toEqual([])
})

test('goes back to the selected row when a chooser closes, where enter opens the finding', async ({ page }) => {
  const slug = await projectWith('focus-back')
  const [first] = await queueOf(admin, slug)
  await openQueue(page, slug)
  await expect(selectedRow(page)).toContainText(first!.summary)

  await page.keyboard.press('f')
  const why = chooserOf(page, 'Why false?')
  await expect(why).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(why).toBeHidden()
  await expect(selectedRow(page)).toBeFocused()

  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(`/projects/${slug}/findings/${first!.number}`)
})

test('typing t, f, n, u and r in the filter and in a note decides nothing', async ({ page }) => {
  const slug = await projectWith('typing')
  const [first] = await queueOf(admin, slug)
  await openQueue(page, slug)

  // In the filter: the letters are the line's, and the queue says nothing matches them.
  await page.keyboard.press('/')
  const filter = page.getByRole('textbox', { name: 'Filter' })
  await expect(filter).toBeFocused()
  await filter.fill('')
  await page.keyboard.type('tfnurjkd')
  await expect(filter).toHaveValue('tfnurjkd')
  await page.keyboard.press('Enter')
  await expect(page.getByText('No finding matches tfnurjkd. Change the filter with /.')).toBeVisible()
  await expect(toast(page)).not.toContainText('Recorded')

  // In a note: the chooser stays open, holds the letters, and Escape cancels it.
  await filter.fill('')
  await page.keyboard.press('Escape')
  await page.goto(`/projects/${slug}/findings`)
  await expect(selectedRow(page)).toContainText(first!.summary)
  await page.keyboard.press('f')
  await page.keyboard.press('w')
  await page.getByRole('textbox', { name: 'Note (optional)' }).click()
  await page.keyboard.type('tfnurwcpm')
  await expect(page.getByRole('textbox', { name: 'Note (optional)' })).toHaveValue('tfnurwcpm')
  await expect(chooserOf(page, 'Why false?')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(chooserOf(page, 'Why false?')).toBeHidden()

  for (const row of await queueOf(admin, slug, 'status:all judgement:all')) {
    expect(await decisionsOf(admin, slug, row.number)).toEqual([])
  }
})

test('shows and hides the discarded findings with d, and says how many are hidden', async ({ page }) => {
  const slug = await projectWith('discarded')
  await openQueue(page, slug)
  await expect(page.getByText('unreviewed findings are always shown · 2 discarded hidden (d shows them) · run #1 of 3333333 is a full result')).toBeVisible()
  await expect(page.getByText('7 of 9')).toBeVisible()
  await expect(page.locator('tbody tr')).toHaveCount(7)

  await page.keyboard.press('d')
  await expect(page.getByText('discarded findings shown (d hides them)')).toBeVisible()
  await expect(page.locator('tbody tr')).toHaveCount(9)
  await expect(page.locator('tbody tr', { hasText: 'discarded: ' })).toHaveCount(2)
  await expect(page.getByText('9 of 9')).toBeVisible()

  await page.keyboard.press('d')
  await expect(page.getByText('2 discarded hidden (d shows them)')).toBeVisible()
  await expect(page.locator('tbody tr')).toHaveCount(7)
})

test('never leaves the selected row under the sticky header', async ({ page }) => {
  const slug = await projectWith('sticky', runCFile())
  await page.setViewportSize({ width: 1280, height: 420 })
  await openQueue(page, slug)
  const header = page.getByRole('banner')

  const clear = async () => {
    const bottom = (await header.boundingBox())!.y + (await header.boundingBox())!.height
    const top = (await selectedRow(page).boundingBox())!.y
    expect(top).toBeGreaterThanOrEqual(bottom)
  }
  for (let step = 0; step < 20; step += 1) {
    await page.keyboard.press('j')
    await clear()
  }
  for (let step = 0; step < 20; step += 1) {
    await page.keyboard.press('k')
    await clear()
  }
})

test('goes on to the next page of a long queue when j reaches the last row', async ({ page }) => {
  const slug = await projectWith('paged', runCFile())
  await openQueue(page, slug)
  await expect(page.locator('tbody tr')).toHaveCount(50)

  for (let step = 0; step < 50; step += 1) {
    await page.keyboard.press('j')
  }

  await expect(page.locator('tbody tr')).toHaveCount(67)
  await expect(selectedRow(page)).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator('tbody tr').nth(50)).toHaveAttribute('aria-selected', 'true')
})

test('says why the queue is empty, for no run, no kept finding and no match', async ({ page }) => {
  const none = await projectWith('none', null)
  const empty = await projectWith('empty', changedResult('minimal', (result) => {
    result.kept = []
  }))
  const full = await projectWith('full')
  await signIn(page, people.triager.subject)

  await page.goto(`/projects/${none}/findings`)
  await expect(page.getByText('No result yet. Upload one: run quorum with -f json, then drop the file on Upload.')).toBeVisible()

  await page.goto(`/projects/${empty}/findings`)
  await expect(page.getByText('No kept finding in 1 run; 0 discarded, shown with d.')).toBeVisible()

  await page.goto(`/projects/${full}/findings?q=nothing-matches-this`)
  await expect(page.getByText('No finding matches nothing-matches-this. Change the filter with /.')).toBeVisible()

  await page.goto(`/projects/${full}/findings?q=colour:red`)
  await expect(page.getByRole('alert')).toHaveText('Unknown filter colour: use status, judgement, profile, list or file.')
  await page.goto(`/projects/${full}/findings?q=status:closed`)
  await expect(page.getByRole('alert')).toHaveText('Filter status takes open, resolved or all.')
})
