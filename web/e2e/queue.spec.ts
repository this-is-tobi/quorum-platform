import type { APIRequestContext, Page } from '@playwright/test'
import type { QueueRow } from './fixtures'
import { changedResult, decide, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, resultFile, runCFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The queue, in Chromium (Decision 23), as a triager works it: the filter bar writing the address, the sorts, a row's menu and
// the bulk bar with their toasts and `Undo`, and the queue across projects. The admin adds a project of its own to each test
// and reads back through the API what the page recorded. The test of the grid at 375 pixels, where the head's controls
// leave the keys' reach, is tagged `@browsers`: Firefox and WebKit run it, since their click and tab focus differ.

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

async function openQueue(page: Page, address: string) {
  await signIn(page, people.triager.subject)
  await page.goto(address)
  await expect(page.getByRole('grid')).toBeVisible()
}

const openProject = (page: Page, slug: string, query = '') => openQueue(page, `/projects/${slug}/findings${query}`)

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
// A toast's whole text: the toaster also announces it in a live region of its own, which this does not read.
const said = (page: Page, text: string) => toast(page).getByText(text, { exact: true })
const rowOf = (page: Page, summary: string) => page.locator('tbody tr', { hasText: summary })
const triageOf = (page: Page, summary: string) => rowOf(page, summary).locator('[data-label="Triage"]')
const bar = (page: Page) => page.getByRole('region', { name: 'Bulk triage' })
const tick = (page: Page, number: number) => page.getByRole('checkbox', { name: `Select finding #${number}`, exact: true }).click()
const queryOf = (page: Page) => () => new URL(page.url()).searchParams.get('q')
const focusInGrid = (page: Page) => expect.poll(() => page.evaluate(() => document.querySelector('[role="grid"]')?.contains(document.activeElement) ?? false), 'the focus is on the grid').toBe(true)

async function openMenu(page: Page, number: number) {
  await page.getByRole('button', { name: `Triage #${number}`, exact: true }).click()
}

async function apiRows(slug: string, sort: string): Promise<QueueRow[]> {
  const response = await admin.get(`/v1/projects/${slug}/findings`, { params: { sort } })
  expect(response.ok()).toBe(true)
  return ((await response.json()) as { rows: QueueRow[] }).rows
}

// Rows that move under a press lose the click: the line above them has its room before the list it counts from is read.
for (const { queue, address } of [
  { queue: 'a project\'s queue', address: (slug: string) => `/projects/${slug}/findings` },
  { queue: 'the queue across projects', address: () => '/findings' },
]) {
  test(`does not move the rows of ${queue} when the list of projects arrives after them`, async ({ page }) => {
    const slug = await projectWith('still')
    await signIn(page, people.triager.subject)
    let answer = () => {}
    const asked = new Promise<void>((resolve) => {
      answer = resolve
    })
    await page.route(/\/v1\/projects(?:\?|$)/, async (route) => {
      await asked
      await route.continue()
    })
    await page.goto(address(slug))
    const box = page.getByRole('checkbox', { name: /^Select finding/ }).first()
    await expect(box).toBeVisible()
    const line = page.getByRole('main').getByText(/ undecided of [\d,]+ open$/).first()
    await expect(line).toHaveCount(0)
    const before = await box.boundingBox()

    answer()
    await expect(line).toBeVisible()
    expect(await box.boundingBox()).toEqual(before)
  })
}

test('writes each filter into the address, one step of the history each, and goes back through them', async ({ page }) => {
  const slug = await projectWith('filters')
  await openProject(page, slug)
  await expect(page.getByText('7 of 9')).toBeVisible()

  await page.getByLabel('Judgement', { exact: true }).selectOption('all')
  await expect.poll(queryOf(page)).toBe('status:open judgement:all')
  await page.getByLabel('Level', { exact: true }).selectOption('high')
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high')
  await page.getByLabel('Path', { exact: true }).fill('src/db')
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high file:src/db')
  const shown = await page.locator('tbody tr').count()
  expect(shown).toBeGreaterThan(0)
  await expect(page.locator('tbody tr', { hasText: 'src/db' })).toHaveCount(shown)

  await page.goBack()
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high')
  await page.goBack()
  await expect.poll(queryOf(page)).toBe('status:open judgement:all')
  await page.goBack()
  await expect.poll(queryOf(page)).toBeNull()
  await expect(page.getByLabel('Judgement', { exact: true })).toHaveValue('undecided')
  await expect(page.getByRole('button', { name: 'Clear filters' })).toHaveCount(0)

  // The switch adds the discarded findings, the line the person types is applied as it is, and Clear filters takes them all away.
  await page.getByRole('switch', { name: 'Show discarded findings' }).click()
  await expect.poll(queryOf(page)).toBe('status:open judgement:undecided list:all')
  await expect(page.locator('tbody tr')).toHaveCount(9)
  await expect(page.locator('tbody tr', { hasText: 'discarded: ' })).toHaveCount(2)
  await page.getByRole('searchbox', { name: 'Filter', exact: true }).fill('status:all level:low')
  await page.keyboard.press('Enter')
  await expect.poll(queryOf(page)).toBe('status:all level:low')
  // Nothing here is low: once the list is read, its empty state offers a `Clear filters` of its own beside the bar's.
  const empty = page.locator('[data-slot="empty"]')
  await expect(empty.getByText('No finding matches these filters.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Clear filters' })).toHaveCount(2)
  await empty.getByRole('button', { name: 'Clear filters' }).click()
  await expect.poll(queryOf(page)).toBeNull()
  await expect(page.locator('tbody tr')).toHaveCount(7)
})

test('draws the filters a link carries as chips, each taken away by its button', async ({ page }) => {
  const slug = await projectWith('chips')
  await openProject(page, slug, '?q=status:open+judgement:all+run:1+age:0-')

  await expect(page.getByText('Run #1', { exact: true })).toBeVisible()
  await expect(page.getByText('0 days old or more', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Remove the filter Run #1' }).click()
  await expect.poll(queryOf(page)).toBe('status:open judgement:all age:0-')
  await expect(page.getByText('Run #1', { exact: true })).toHaveCount(0)
  // The button left under the focus: it is on the next chip's.
  await expect(page.getByRole('button', { name: 'Remove the filter 0 days old or more' })).toBeFocused()
})

// The queue's table and the charts' grid lines share the class `qp-grid`, and SVG's stroke is inherited: a chart's rule that
// reached the table would outline every mark in it.
test('draws the marks of a row as their shapes alone, with no stroke of the charts\' grid', async ({ page }) => {
  const slug = await projectWith('marks')
  await openProject(page, slug)

  const disc = page.locator('tbody svg.qp-glyph circle[fill="currentColor"]').first()
  await expect(disc).toHaveCSS('stroke', 'none')
  await expect(disc).toHaveCSS('shape-rendering', 'auto')
})

test('sorts by each sort, from the select and from the headers, which follow one another and the address', async ({ page }) => {
  const slug = await projectWith('sorts')
  await openProject(page, slug)
  const sort = page.getByLabel('Sort', { exact: true })
  const claims = () => page.locator('tbody tr th a').allInnerTexts()
  const expected = async (order: string) => (await apiRows(slug, order)).map(row => row.list === 'kept' ? row.summary : `${row.list}: ${row.summary}`)

  for (const [value, label] of [['file', 'Path'], ['first-seen', 'Oldest first'], ['last-seen', 'Newest first'], ['level', 'Level, then latest seen']] as const) {
    await sort.selectOption({ label })
    await expect.poll(() => new URL(page.url()).searchParams.get('sort')).toBe(value === 'level' ? null : value)
    await expect.poll(claims).toEqual(await expected(value))
  }

  // The header buttons: Level, and Seen newest first and, pressed again, oldest first.
  await page.getByRole('button', { name: 'Sort by Seen' }).click()
  await expect(sort).toHaveValue('last-seen')
  await expect(page.getByRole('columnheader', { name: /Seen/ })).toHaveAttribute('aria-sort', 'descending')
  await page.getByRole('button', { name: 'Sort by Seen' }).click()
  await expect(sort).toHaveValue('first-seen')
  await expect(page.getByRole('columnheader', { name: /Seen/ })).toHaveAttribute('aria-sort', 'ascending')
  await page.getByRole('button', { name: 'Sort by Level' }).click()
  await expect(sort).toHaveValue('level')
  await expect(page.getByRole('columnheader', { name: /Level/ })).toHaveAttribute('aria-sort', 'ascending')
  await expect(page.getByRole('columnheader', { name: /Seen/ })).not.toHaveAttribute('aria-sort', /./)

  // A sort that is in the address when the queue is opened is the one drawn.
  await page.goto(`/projects/${slug}/findings?sort=file`)
  await expect(sort).toHaveValue('file')
  await expect.poll(claims).toEqual(await expected('file'))
})

test('judges one finding from its row\'s menu, and takes it back with Undo', async ({ page }) => {
  const slug = await projectWith('menu')
  const [first] = await queueOf(admin, slug)
  await openProject(page, slug)

  await openMenu(page, first!.number)
  await expect(page.getByRole('menuitem')).toHaveText(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve', `Open finding #${first!.number}`])
  await page.getByRole('menuitem', { name: 'Mark true', exact: true }).click()

  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('true')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  await expect(page.getByRole('button', { name: `Triage #${first!.number}`, exact: true })).toBeFocused()

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(said(page, 'Recorded: undecided.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided')
  expect((await decisionsOf(admin, slug, first!.number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  await focusInGrid(page)

  // Resolve and Reopen are the lifecycle's own decisions.
  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Resolve', exact: true }).click()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided, resolved')
  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Reopen', exact: true }).click()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'lifecycle', value: 'open' })
})

test('records a reason from a row\'s menu, in the dialog of its judgement, and gives the focus back to the menu button', async ({ page }) => {
  const slug = await projectWith('dialogs')
  const [first, second] = await queueOf(admin, slug)
  await openProject(page, slug)

  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
  const why = page.getByRole('dialog', { name: 'Why false?', exact: true })
  await expect(why).toBeVisible()
  await expect(why.getByRole('button', { name: 'Record false' })).toBeEnabled()
  await why.getByRole('radio', { name: /^Checked elsewhere/ }).click()
  await why.getByRole('textbox', { name: 'Where is that code?' }).fill('src/guard.ts:3-9')
  await why.getByRole('textbox', { name: 'Note (optional)' }).fill('The guard stops it.')
  await why.getByRole('button', { name: 'Record false' }).click()
  await expect(why).toBeHidden()
  await expect(said(page, 'Recorded: false: checked elsewhere (1 location).')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('false: checked elsewhere (1 location)')
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ value: 'false', reason: 'checked-elsewhere', locations: ['src/guard.ts:3-9'], note: 'The guard stops it.' })
  await expect(page.getByRole('button', { name: `Triage #${first!.number}`, exact: true })).toBeFocused()

  await openMenu(page, second!.number)
  await page.getByRole('menuitem', { name: 'Mark not exploitable…', exact: true }).click()
  const not = page.getByRole('dialog', { name: 'Why not exploitable?', exact: true })
  await expect(not).toContainText('It expires after 180 days, then reads undecided again.')
  await not.getByRole('radio', { name: /^Not in the execute path/ }).click()
  await not.getByRole('button', { name: 'Record not exploitable' }).click()
  await expect(said(page, 'Recorded: not exploitable: not in the execute path.')).toBeVisible()
  expect((await decisionsOf(admin, slug, second!.number))[0]).toMatchObject({ value: 'not-exploitable', reason: 'not-in-execute-path' })

  // Escape closes a dialog and records nothing.
  const [, , third] = await queueOf(admin, slug)
  await openMenu(page, third!.number)
  await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Why false?', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(page.getByRole('button', { name: `Triage #${third!.number}`, exact: true })).toBeFocused()
  expect(await decisionsOf(admin, slug, third!.number)).toEqual([])
})

test('says the dialog did not load when its code does not arrive, gives the focus back to the menu button, and opens it when Reload loads it', async ({ page }) => {
  const slug = await projectWith('dialogs-lost')
  const [first] = await queueOf(admin, slug)
  let arrives = false
  // The dialogs are code of their own, read when the first is asked for: a deploy or a network that drops it fails that read.
  await page.route(/\/assets\/WhyFalseDialog-[^/]*\.js$/, route => arrives ? route.continue() : route.abort())
  await openProject(page, slug)
  const trigger = page.getByRole('button', { name: `Triage #${first!.number}`, exact: true })

  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
  await expect(toast(page).getByText(/^The dialog did not load: .* Reload to try again\.$/)).toBeVisible()
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(trigger).toBeFocused()

  arrives = true
  await toast(page).getByRole('button', { name: 'Reload', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Why false?', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(trigger).toBeFocused()
  expect(await decisionsOf(admin, slug, first!.number)).toEqual([])
})

test('judges ten findings from the bulk bar in one batch, and takes the batch back with one Undo', async ({ page }) => {
  const slug = await projectWith('bulk', runCFile())
  const ten = (await queueOf(admin, slug)).slice(0, 10)
  await openProject(page, slug)
  await expect(bar(page)).toHaveCount(0)

  for (const row of ten) {
    await tick(page, row.number)
  }
  await expect(bar(page)).toContainText('10 selected')
  await bar(page).getByRole('button', { name: 'Mark true', exact: true }).click()

  await expect(said(page, 'Recorded true on 10 findings.')).toBeVisible()
  await expect(bar(page)).toHaveCount(0)
  for (const row of ten) {
    await expect(triageOf(page, row.summary).first()).toHaveText('true')
    expect((await decisionsOf(admin, slug, row.number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  }
  // The bar that held the focus has gone: the grid takes it.
  await focusInGrid(page)

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(said(page, 'Recorded: undecided.')).toBeVisible()
  for (const row of ten) {
    await expect(triageOf(page, row.summary).first()).toHaveText('undecided')
    expect((await decisionsOf(admin, slug, row.number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  }
})

test('records a reason for a batch from the dialog titled with how many findings it decides', async ({ page }) => {
  const slug = await projectWith('bulk-false')
  const three = (await queueOf(admin, slug)).slice(0, 3)
  await openProject(page, slug)
  for (const row of three) {
    await tick(page, row.number)
  }

  await bar(page).getByRole('button', { name: 'Mark false…', exact: true }).click()
  const why = page.getByRole('dialog', { name: 'Why false? (3 findings)', exact: true })
  await expect(why).toBeVisible()
  await why.getByRole('radio', { name: /^Wrong claim/ }).click()
  await why.getByRole('textbox', { name: 'Note (optional)' }).fill('Not what the claim says.')
  await why.getByRole('button', { name: 'Record false' }).click()

  await expect(said(page, 'Recorded false: wrong claim on 3 findings.')).toBeVisible()
  for (const row of three) {
    await expect(triageOf(page, row.summary)).toHaveText('false: wrong claim')
    expect((await decisionsOf(admin, slug, row.number))[0]).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: 'Not what the claim says.' })
  }
  await focusInGrid(page)
})

test('selects a range with Shift and a click, all shown with the header, and clears the selection with the focus on the grid', async ({ page }) => {
  const slug = await projectWith('range')
  const rows = await queueOf(admin, slug)
  await openProject(page, slug)

  await tick(page, rows[0]!.number)
  await page.getByRole('checkbox', { name: `Select finding #${rows[3]!.number}`, exact: true }).click({ modifiers: ['Shift'] })
  await expect(bar(page)).toContainText('4 selected')

  await bar(page).getByRole('button', { name: 'Clear selection' }).click()
  await expect(bar(page)).toHaveCount(0)
  await focusInGrid(page)

  await page.getByRole('checkbox', { name: 'Select all shown' }).click()
  await expect(bar(page)).toContainText('7 selected')
  // Every row is selected and nothing more matches: the bar offers no more to select.
  await expect(bar(page).getByRole('button', { name: /matching this filter/ })).toHaveCount(0)
})

test('selects every finding the filter matches, up to a hundred, reading the rest first', async ({ page }) => {
  const slug = await projectWith('select-all', runCFile())
  await openProject(page, slug)
  await expect(page.locator('tbody tr')).toHaveCount(50)

  await page.getByRole('checkbox', { name: 'Select all shown' }).click()
  await expect(bar(page)).toContainText('50 selected')
  await bar(page).getByRole('button', { name: 'Select all 67 matching this filter' }).click()

  await expect(page.locator('tbody tr')).toHaveCount(67)
  await expect(bar(page)).toContainText('67 selected')
  await expect(bar(page).getByRole('button', { name: /matching this filter/ })).toHaveCount(0)
  // The button left under the focus: it is on the bar's first action.
  await expect(bar(page).getByRole('button', { name: 'Mark true' })).toBeFocused()
})

test('shows a conflict from a row\'s menu and then the other person\'s decision in the row', async ({ page }) => {
  const slug = await projectWith('conflict')
  const [first] = await queueOf(admin, slug)
  await openProject(page, slug)
  await expect(rowOf(page, first!.summary)).toBeVisible()

  // Another person decides the same finding while the queue is open: the row was not told.
  await decide(admin, slug, first!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })
  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Mark true', exact: true }).click()

  await expect(said(page, 'Someone else decided this finding since you opened it: the page now shows their decision.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('false: wrong claim')
  // Nothing of the loser's was recorded.
  expect(await decisionsOf(admin, slug, first!.number)).toMatchObject([{ value: 'false', decider: { name: people.admin.name } }])
})

test('says which findings of a batch another person decided first, and shows their decisions', async ({ page }) => {
  const slug = await projectWith('conflict-batch')
  const [first, second, third] = await queueOf(admin, slug)
  await openProject(page, slug)
  for (const row of [first!, second!, third!]) {
    await tick(page, row.number)
  }

  await decide(admin, slug, second!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })
  await bar(page).getByRole('button', { name: 'Mark true', exact: true }).click()

  await expect(said(page, 'Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText('true')
  await expect(triageOf(page, second!.summary)).toHaveText('false: wrong claim')
  await expect(triageOf(page, third!.summary)).toHaveText('true')
  expect(await decisionsOf(admin, slug, second!.number)).toHaveLength(1)

  // Undo takes back what was recorded and leaves the other person's decision alone.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(triageOf(page, first!.summary)).toHaveText('undecided')
  await expect(triageOf(page, second!.summary)).toHaveText('false: wrong claim')
  expect(await decisionsOf(admin, slug, second!.number)).toHaveLength(1)
})

test('lists the findings of every project, with the Project column, and judges across them in one batch', async ({ page }) => {
  const tag = freshSlug('across')
  const own = (name: string) => changedResult('all-profiles', (result) => {
    for (const list of ['kept', 'unreviewed'] as const) {
      for (const finding of result[list] as Array<{ file: string }>) {
        finding.file = `${tag}/${name}/${finding.file}`
      }
    }
  })
  const [one, two] = [await projectWith('across-one', own('one')), await projectWith('across-two', own('two'))]
  await openQueue(page, `/findings?q=${encodeURIComponent(`status:open judgement:undecided file:${tag}`)}`)

  await expect(page.getByRole('grid', { name: 'Findings across projects' })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: 'Project', exact: true })).toBeVisible()
  await expect(page.getByLabel('Project', { exact: true })).toBeVisible()
  await expect(page.locator('tbody tr')).toHaveCount(14)
  await expect(page.locator('tbody tr [data-label="Project"]', { hasText: one })).toHaveCount(7)
  await expect(page.locator('tbody tr [data-label="Project"]', { hasText: two })).toHaveCount(7)

  // The same number in two projects: each row is its own finding.
  const boxes = page.getByRole('checkbox', { name: /^Select finding/ })
  await boxes.nth(0).click()
  await boxes.nth(13).click()
  await expect(bar(page)).toContainText('2 selected')
  await bar(page).getByRole('button', { name: 'Mark true', exact: true }).click()
  await expect(said(page, 'Recorded true on 2 findings.')).toBeVisible()
  const decided = []
  for (const slug of [one, two]) {
    for (const row of await queueOf(admin, slug, 'status:open judgement:true')) {
      decided.push(slug)
      expect((await decisionsOf(admin, slug, row.number))[0]).toMatchObject({ value: 'true' })
    }
  }
  expect(decided.toSorted()).toEqual([one, two].toSorted())

  // The Project select writes the project word, and a finding's link goes to its own project.
  await page.getByLabel('Project', { exact: true }).selectOption(two)
  await expect.poll(queryOf(page)).toContain(`project:${two}`)
  await expect(page.locator('tbody tr')).toHaveCount(6)
  await page.locator('tbody tr th a').first().click()
  // The link carries the filter less its project word, so that the finding page walks that project's list.
  await expect(page).toHaveURL(new RegExp(`/projects/${two}/findings/\\d+\\?q=status:open\\+judgement:undecided\\+file:`))
})

test('keeps the focused row in sight, clear of the bulk bar, while the arrows move through a long queue', async ({ page }) => {
  const slug = await projectWith('sticky', runCFile())
  await page.setViewportSize({ width: 1280, height: 520 })
  await openProject(page, slug)
  const header = page.getByRole('banner')
  await page.getByRole('checkbox', { name: /^Select finding/ }).first().click()
  await expect(bar(page)).toBeVisible()

  const clear = async () => {
    // The bar at the top scrolls away with the page: what it leaves is the window's own top.
    const top = Math.max(0, (await header.boundingBox())!.y + (await header.boundingBox())!.height)
    const bottom = (await bar(page).boundingBox())!.y
    const focused = (await page.locator(':focus').boundingBox())!
    expect(focused.y).toBeGreaterThanOrEqual(top)
    expect(focused.y + focused.height).toBeLessThanOrEqual(bottom)
  }
  for (let step = 0; step < 20; step += 1) {
    await page.keyboard.press('ArrowDown')
    await clear()
  }
  for (let step = 0; step < 20; step += 1) {
    await page.keyboard.press('ArrowUp')
    await clear()
  }
})

test('moves through the grid with the keys, and goes on to the next page when a key passes the last row', async ({ page }) => {
  const slug = await projectWith('paged', runCFile())
  await openProject(page, slug)
  await expect(page.locator('tbody tr')).toHaveCount(50)

  await page.getByRole('checkbox', { name: /^Select finding/ }).first().focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.locator('tbody tr').first().getByRole('link')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.locator('tbody tr').nth(1).getByRole('link')).toBeFocused()
  await page.keyboard.press('Home')
  await expect(page.locator('tbody tr').nth(1).getByRole('checkbox')).toBeFocused()
  await page.keyboard.press('Control+End')
  await expect(page.locator('tbody tr').nth(49).getByRole('checkbox')).toBeFocused()

  await page.keyboard.press('ArrowDown')
  await expect(page.locator('tbody tr')).toHaveCount(67)
  await expect(page.locator('tbody tr').nth(50).getByRole('checkbox')).toBeFocused()

  // Shift and Space selects the row from any of its controls, and Space the checkbox in focus.
  await page.keyboard.press('Space')
  await expect(bar(page)).toContainText('1 selected')
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Shift+Space')
  await expect(bar(page)).toHaveCount(0)
})

test('lands the first Tab into the stacked grid on the first row\'s first control, the head drawing none', { tag: '@browsers' }, async ({ page }) => {
  const slug = await projectWith('stacked')
  await page.setViewportSize({ width: 375, height: 800 })
  await openProject(page, slug)

  // Tab from the top of the page until the focus meets the grid: it enters at the grid's one tab stop.
  const first = page.locator('tbody tr').first().getByRole('checkbox')
  for (let step = 0; step < 80; step++) {
    await page.keyboard.press('Tab')
    if (await page.evaluate(() => document.querySelector('[role="grid"]')?.contains(document.activeElement) ?? false)) {
      break
    }
  }
  await expect(first).toBeFocused()

  // Up from the first row stays there: the head's controls are not in the set.
  await page.keyboard.press('ArrowUp')
  await expect(first).toBeFocused()
})

test('reads the next page on Show more findings', async ({ page }) => {
  const slug = await projectWith('more', runCFile())
  await openProject(page, slug)
  await expect(page.locator('tbody tr')).toHaveCount(50)

  await page.getByRole('button', { name: 'Show more findings' }).click()

  await expect(page.locator('tbody tr')).toHaveCount(67)
  await expect(page.getByRole('button', { name: 'Show more findings' })).toHaveCount(0)
  // The button left under the focus: it is on the first row the page added (the 51st), not on the body.
  await expect.poll(() => page.evaluate(() => document.activeElement?.closest('tr')?.getAttribute('aria-rowindex'))).toBe('52')
})

test('says why the queue is empty, for no run, no kept finding and no match, and what a refused filter was', async ({ page }) => {
  const none = await projectWith('none', null)
  const empty = await projectWith('empty', changedResult('minimal', (result) => {
    result.kept = []
  }))
  const full = await projectWith('full')
  await signIn(page, people.triager.subject)

  await page.goto(`/projects/${none}/findings`)
  await expect(page.getByText('No result yet. Upload one: run quorum with -f json, then drop the file on Upload.')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Upload a result' })).toHaveCount(2)

  await page.goto(`/projects/${empty}/findings`)
  await expect(page.getByText('No kept finding in 1 read run; 0 discarded.')).toBeVisible()

  await page.goto(`/projects/${full}/findings?q=file:nothing-matches-this`)
  await expect(page.getByText('No finding matches these filters.')).toBeVisible()
  await page.getByRole('button', { name: 'Clear filters' }).last().click()
  await expect(page.getByRole('grid')).toBeVisible()

  await page.goto(`/projects/${full}/findings?q=colour:red`)
  await expect(page.getByRole('alert')).toHaveText('Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression.')
  await page.goto(`/projects/${full}/findings?q=status:closed`)
  await expect(page.getByRole('alert')).toHaveText('Filter status takes open, resolved or all.')
})

test('shows a viewer the findings with no checkbox, no bulk bar and no row menu', async ({ page, playwright }) => {
  const slug = await projectWith('viewer')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
  await signIn(page, people.viewer.subject)
  await page.goto(`/projects/${slug}/findings`)

  await expect(page.getByRole('grid')).toBeVisible()
  await expect(page.locator('tbody tr')).toHaveCount(7)
  await expect(page.getByRole('checkbox')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Triage #/ })).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
})

test('is one page for the project and for every project: the selection of the queue left is gone', async ({ page }) => {
  const slug = await projectWith('reuse')
  const [first] = await queueOf(admin, slug)
  await openProject(page, slug)
  // No link of a project's queue leads straight to the queue across projects. The browser's history does, and keeps the
  // page: both queues are one.
  await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Findings', exact: true }).click()
  await expect(page.getByRole('grid', { name: 'Findings across projects' })).toBeVisible()
  await page.evaluate(() => history.go(-2))
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings$`))
  await tick(page, first!.number)
  await expect(bar(page)).toBeVisible()

  await page.evaluate(() => history.go(2))

  await expect(page.getByRole('grid', { name: 'Findings across projects' })).toBeVisible()
  await expect(bar(page)).toHaveCount(0)
  await expect(page.getByRole('checkbox', { checked: true })).toHaveCount(0)
})

// What fits and what is laid out, measured in the browser: the queue's columns at 1,280 and 1,024 px, the room the bulk bar
// leaves, and the stacked rows and filter bar at 375 px.
function fits(page: Page) {
  return page.evaluate(() => {
    const wrapper = document.querySelector('[data-slot="table-container"]')!
    return { scroll: wrapper.scrollWidth, client: wrapper.clientWidth }
  })
}
function shownColumns(page: Page) {
  return page.evaluate(() => [...document.querySelectorAll<HTMLElement>('thead th')]
    .filter(head => head.getClientRects().length > 0)
    .map(head => head.querySelector('.sr-only') ? '' : head.textContent!.trim())
    .filter(Boolean))
}
const rowHeights = (page: Page) => page.evaluate(() => [...document.querySelectorAll('tbody tr')].map(row => Math.round(row.getBoundingClientRect().height)))

for (const width of [1280, 1024]) {
  test(`fits the grid in its card at ${width} px, on a project's queue and across projects, every row one height`, async ({ page }) => {
    const slug = await projectWith(`fit-${width}`)
    await page.setViewportSize({ width, height: 900 })
    await openProject(page, slug)
    await expect(page.locator('tbody tr')).toHaveCount(7)

    const project = await fits(page)
    expect(await shownColumns(page)).toEqual(['Level', 'Finding', 'Profile', 'Votes', 'Triage', ...width === 1280 ? ['Seen'] : []])
    expect(project.scroll).toBeLessThanOrEqual(project.client)
    expect(new Set(await rowHeights(page)).size).toBe(1)

    await page.goto(`/findings?q=${encodeURIComponent(`status:open judgement:undecided project:${slug}`)}`)
    await expect(page.getByRole('grid', { name: 'Findings across projects' })).toBeVisible()
    await expect(page.locator('tbody tr')).toHaveCount(7)
    const across = await fits(page)
    // Across projects the grid is 791 px wide at 1,024 with the claim at its minimum, in a card of 702: `Profile` waits for 1,280.
    expect(await shownColumns(page)).toEqual(['Project', 'Level', 'Finding', ...width === 1280 ? ['Profile'] : [], 'Votes', 'Triage'])
    expect(across.scroll).toBeLessThanOrEqual(across.client)
    expect(new Set(await rowHeights(page)).size).toBe(1)
    // The text cut by the stylesheet is whole in the page, and the votes of a kept finding are never cut.
    await expect(page.locator('tbody tr', { hasText: '0 of 3, 3 failed' }).first()).toHaveCount(1)
    const cut = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('[data-column="votes"] [data-shown-text]')]
      .filter(votes => votes.scrollWidth > votes.clientWidth && !votes.textContent!.includes('failed'))
      .map(votes => votes.textContent))
    expect(cut).toEqual([])
  })
}

test('leaves the end of the list above the bulk bar, and the toast above it too', async ({ page }) => {
  const slug = await projectWith('bar-room', runCFile())
  await page.setViewportSize({ width: 1280, height: 900 })
  await openProject(page, slug)
  await page.getByRole('checkbox', { name: 'Select all shown' }).click()
  await expect(bar(page)).toContainText('50 selected')

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const above = await page.evaluate(() => {
    const footer = document.querySelector('section[aria-label="The queue"] > div:last-child')!.getBoundingClientRect()
    const barTop = document.querySelector('[data-slot="bulk-bar"]')!.getBoundingClientRect().top
    return { footerBottom: footer.bottom, barTop }
  })
  expect(above.footerBottom).toBeLessThanOrEqual(above.barTop)
})

test('stands a toast above the bulk bar, which it does not cover', async ({ page }) => {
  const slug = await projectWith('bar-toast')
  const [first, second, third] = await queueOf(admin, slug)
  await page.setViewportSize({ width: 1280, height: 900 })
  await openProject(page, slug)
  await tick(page, first!.number)
  await bar(page).getByRole('button', { name: 'Mark true', exact: true }).click()
  await expect(toast(page).getByText(/^Recorded true on 1 finding/)).toBeVisible()

  await tick(page, second!.number)
  await tick(page, third!.number)
  await expect(bar(page)).toContainText('2 selected')
  // The lift follows the bar's measured height, which the page reads a frame after the bar is drawn.
  await expect.poll(() => page.evaluate(() => {
    const toastBottom = document.querySelector('[data-sonner-toast]')!.getBoundingClientRect().bottom
    return toastBottom <= document.querySelector('[data-slot="bulk-bar"]')!.getBoundingClientRect().top
  })).toBe(true)
})

test('lays a stacked row out as its mockup does: the menu on the level\'s line, the values after their labels', async ({ page }) => {
  const slug = await projectWith('stack-rows')
  await page.setViewportSize({ width: 375, height: 800 })
  await openProject(page, slug)
  await expect(page.locator('tbody tr')).toHaveCount(7)

  const lines = await page.evaluate(() => [...document.querySelectorAll('tbody tr')].map((row) => {
    const box = (element: Element | null) => element?.getBoundingClientRect()
    const level = box(row.querySelector('[data-column="level"]'))!
    const menu = box(row.querySelector('[data-slot="dropdown-menu-trigger"]'))!
    const seen = row.querySelector('[data-column="seen"]')!
    return {
      levelMiddle: level.top + level.height / 2,
      menuMiddle: menu.top + menu.height / 2,
      seen: getComputedStyle(seen).display,
      values: Object.fromEntries(['profile', 'votes', 'triage'].map(column => [column, Math.round(box(row.querySelector(`[data-column="${column}"] > *`))!.left)])),
    }
  }))
  for (const line of lines) {
    expect(Math.abs(line.levelMiddle - line.menuMiddle)).toBeLessThanOrEqual(4)
    expect(line.seen).toBe('none')
  }
  for (const column of ['profile', 'votes', 'triage'] as const) {
    expect(new Set(lines.map(line => line.values[column])).size, `${column} values start at one x`).toBe(1)
  }
  // Each label is 5.5rem (88 px) wide: the three values start at the same x.
  expect(new Set(lines.flatMap(line => Object.values(line.values))).size).toBe(1)
})

test('stretches the filter bar\'s controls to the card\'s right edge at 375 px, the upload link keeping its own width', async ({ page }) => {
  const slug = await projectWith('stack-filters')
  await page.setViewportSize({ width: 375, height: 800 })
  await openProject(page, slug)

  const rights = []
  for (const name of ['Status', 'Judgement', 'Profile', 'Level', 'Sort']) {
    rights.push((await page.getByLabel(name, { exact: true }).boundingBox())!)
  }
  rights.push((await page.getByLabel('Path', { exact: true }).boundingBox())!)
  const edges = rights.map(box => box.x + box.width)
  expect(Math.max(...edges) - Math.min(...edges)).toBeLessThanOrEqual(1)
  const upload = (await page.getByRole('link', { name: 'Upload a result' }).first().boundingBox())!
  expect(upload.width).toBeLessThan(200)
})
