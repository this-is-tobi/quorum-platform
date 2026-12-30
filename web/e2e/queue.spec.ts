import type { APIRequestContext, Page } from '@playwright/test'
import type { QueueRow } from './fixtures'
import { changedResult, decide, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, resultFile, runCFile, setReaderFontSize, settle, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The queue, in Chromium (Decision 23), as a triager works it: the filter bar writing the address, the orders, a row's menu and
// the bulk bar with their toasts and `Undo`, and the queue across projects. The admin adds a project of its own to each test
// and reads back through the API what the page recorded. The test of the keys on the grid at 375 pixels is tagged
// `@browsers`: Firefox and WebKit run it, since their click and tab focus differ.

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
// The findings' rows: a file's heading is a row of the grid and no finding.
const findingRows = (page: Page) => page.locator('tbody tr[data-key]')
const headings = (page: Page) => page.locator('tbody tr[data-group]')
const rowOf = (page: Page, summary: string) => findingRows(page).filter({ hasText: summary })
// What a row says of its triage stands after its runs, in the line under its claim: nothing while it is undecided.
const triageOf = (page: Page, summary: string) => rowOf(page, summary).locator('[data-under]')
const runs = String.raw`(?:in \d+ runs|run #\d+)`
const undecided = new RegExp(`${runs}$`)
const saying = (state: string) => new RegExp(`${runs}, ${state.replaceAll(/[()]/g, String.raw`\$&`)}$`)
const bar = (page: Page) => page.getByRole('region', { name: 'Selected findings' })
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
  await page.getByLabel('Confidence', { exact: true }).selectOption('high')
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high')
  const more = page.getByRole('button', { name: 'More filters' })
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await more.click()
  await page.getByLabel('Part of the path', { exact: true }).fill('src/db')
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high file:src/db')
  // By file, a file's name heads its findings: every heading is of the part of the path asked for.
  await expect(findingRows(page).first()).toBeVisible()
  await expect(headings(page).filter({ hasText: 'src/db' }).first()).toBeVisible()
  await expect(headings(page).filter({ hasNotText: 'src/db' })).toHaveCount(0)

  await page.goBack()
  await expect.poll(queryOf(page)).toBe('status:open judgement:all level:high')
  await page.goBack()
  await expect.poll(queryOf(page)).toBe('status:open judgement:all')
  await page.goBack()
  await expect.poll(queryOf(page)).toBeNull()
  await expect(page.getByLabel('Judgement', { exact: true })).toHaveValue('undecided')
  await expect(page.getByRole('button', { name: 'Clear filters' })).toHaveCount(0)

  // The checkbox adds the discarded findings, the line the person types is applied as it is, and Clear filters takes them all away.
  await page.getByRole('checkbox', { name: 'Show discarded findings' }).click()
  await expect.poll(queryOf(page)).toBe('status:open judgement:undecided list:all')
  await expect(findingRows(page)).toHaveCount(9)
  await expect(findingRows(page).filter({ hasText: 'discarded: ' })).toHaveCount(2)
  await page.getByRole('searchbox', { name: 'The filter, typed', exact: true }).fill('status:all level:low')
  await page.keyboard.press('Enter')
  await expect.poll(queryOf(page)).toBe('status:all level:low')
  // Nothing here is low: once the list is read, its empty state offers a `Clear filters` of its own beside the bar's.
  const empty = page.locator('[data-slot="empty"]')
  await expect(empty.getByText('No finding matches these filters.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Clear filters' })).toHaveCount(2)
  await empty.getByRole('button', { name: 'Clear filters' }).click()
  await expect.poll(queryOf(page)).toBeNull()
  await expect(findingRows(page)).toHaveCount(7)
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

test('orders the list each way from the sentence, which the address follows, and heads it by file in one of them', async ({ page }) => {
  const slug = await projectWith('sorts')
  await openProject(page, slug)
  const order = page.getByLabel('Order', { exact: true })
  const claims = () => findingRows(page).locator('th a').allInnerTexts()
  const expected = async (sort: string) => (await apiRows(slug, sort)).map(row => row.list === 'kept' ? row.summary : `${row.list}: ${row.summary}`)
  await expect(order).toHaveValue('file')
  await expect.poll(claims).toEqual(await expected('file'))

  for (const [value, label] of [['level', 'confidence'], ['first-seen', 'oldest first'], ['last-seen', 'newest first'], ['file', 'file']] as const) {
    await order.selectOption({ label })
    await expect.poll(() => new URL(page.url()).searchParams.get('sort')).toBe(value === 'file' ? null : value)
    await expect.poll(claims).toEqual(await expected(value))
    await expect.poll(async () => await headings(page).count() > 0).toBe(value === 'file')
  }

  // The headings of the columns sort nothing: the sentence does.
  await expect(page.getByRole('button', { name: /^Sort by/ })).toHaveCount(0)
  await expect(page.locator('[aria-sort]')).toHaveCount(0)

  // A sort that is in the address when the queue is opened is the one drawn.
  await page.goto(`/projects/${slug}/findings?sort=level`)
  await expect(order).toHaveValue('level')
  await expect.poll(claims).toEqual(await expected('level'))
})

test('judges one finding from its row\'s menu, and takes it back with Undo', async ({ page }) => {
  const slug = await projectWith('menu')
  const [first] = await queueOf(admin, slug)
  await openProject(page, slug)

  await openMenu(page, first!.number)
  await expect(page.getByRole('menuitem')).toHaveText(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve', `Open finding #${first!.number}`])
  await page.getByRole('menuitem', { name: 'Mark true', exact: true }).click()

  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText(saying('true'))
  // The line's pill wears the judgement too.
  await expect(rowOf(page, first!.summary).locator('.qp-pill')).toHaveClass(/qp-pill-true/)
  expect((await decisionsOf(admin, slug, first!.number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  await expect(page.getByRole('button', { name: `Triage #${first!.number}`, exact: true })).toBeFocused()

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(said(page, 'Recorded: undecided.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText(undecided)
  expect((await decisionsOf(admin, slug, first!.number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  await focusInGrid(page)

  // Resolve and Reopen are the lifecycle's own decisions.
  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Resolve', exact: true }).click()
  await expect(triageOf(page, first!.summary)).toHaveText(saying('undecided, resolved'))
  await openMenu(page, first!.number)
  await page.getByRole('menuitem', { name: 'Reopen', exact: true }).click()
  await expect(triageOf(page, first!.summary)).toHaveText(undecided)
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
  await expect(triageOf(page, first!.summary)).toHaveText(saying('false: checked elsewhere (1 location)'))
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

test('keeps a selected row\'s colour under the pointer, which tints the others', async ({ page }) => {
  const slug = await projectWith('hover')
  await openProject(page, slug)
  const colourOf = (name: string) => page.evaluate((token) => {
    const probe = document.createElement('div')
    probe.style.backgroundColor = `var(${token})`
    document.body.append(probe)
    const colour = getComputedStyle(probe).backgroundColor
    probe.remove()
    return colour
  }, name)
  const [selected, other] = [findingRows(page).first(), findingRows(page).nth(1)]

  await selected.getByRole('checkbox').click()
  await selected.hover()
  await expect(selected).toHaveCSS('background-color', await colourOf('--qp-selected'))

  await other.hover()
  await expect(other).toHaveCSS('background-color', await colourOf('--muted'))
})

test('judges ten findings from the bulk bar in one batch, and takes the batch back with one Undo', async ({ page }) => {
  const slug = await projectWith('bulk', runCFile())
  // The first ten in the order the list draws them, by file, which its first page holds.
  const ten = (await apiRows(slug, 'file')).slice(0, 10)
  await openProject(page, slug)
  await expect(bar(page)).toHaveCount(0)

  for (const row of ten) {
    await tick(page, row.number)
  }
  await expect(bar(page)).toContainText('10 selected')
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()

  await expect(said(page, 'Recorded true on 10 findings.')).toBeVisible()
  await expect(bar(page)).toHaveCount(0)
  for (const row of ten) {
    await expect(triageOf(page, row.summary).first()).toHaveText(saying('true'))
    expect((await decisionsOf(admin, slug, row.number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  }
  // The bar that held the focus has gone: the grid takes it.
  await focusInGrid(page)

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(said(page, 'Recorded: undecided.')).toBeVisible()
  for (const row of ten) {
    await expect(triageOf(page, row.summary).first()).toHaveText(undecided)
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

  await bar(page).getByRole('button', { name: 'False', exact: true }).click()
  const why = page.getByRole('dialog', { name: 'Why false? (3 findings)', exact: true })
  await expect(why).toBeVisible()
  await why.getByRole('radio', { name: /^Wrong claim/ }).click()
  await why.getByRole('textbox', { name: 'Note (optional)' }).fill('Not what the claim says.')
  await why.getByRole('button', { name: 'Record false' }).click()

  await expect(said(page, 'Recorded false: wrong claim on 3 findings.')).toBeVisible()
  for (const row of three) {
    await expect(triageOf(page, row.summary)).toHaveText(saying('false: wrong claim'))
    expect((await decisionsOf(admin, slug, row.number))[0]).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: 'Not what the claim says.' })
  }
  await focusInGrid(page)
})

test('selects a range with Shift and a click, all shown with the header, and clears the selection with the focus on the grid', async ({ page }) => {
  const slug = await projectWith('range')
  // In the order the list draws them, by file.
  const rows = await apiRows(slug, 'file')
  await openProject(page, slug)

  await tick(page, rows[0]!.number)
  await page.getByRole('checkbox', { name: `Select finding #${rows[3]!.number}`, exact: true }).click({ modifiers: ['Shift'] })
  await expect(bar(page)).toContainText('4 selected')

  await bar(page).getByRole('button', { name: 'Clear', exact: true }).click()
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
  await expect(findingRows(page)).toHaveCount(50)

  await page.getByRole('checkbox', { name: 'Select all shown' }).click()
  await expect(bar(page)).toContainText('50 selected')
  await bar(page).getByRole('button', { name: 'Select all 67 matching this filter' }).click()

  await expect(findingRows(page)).toHaveCount(67)
  await expect(bar(page)).toContainText('67 selected')
  await expect(bar(page).getByRole('button', { name: /matching this filter/ })).toHaveCount(0)
  // The button left under the focus: it is on the bar's first action.
  await expect(bar(page).getByRole('button', { name: 'True', exact: true })).toBeFocused()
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
  await expect(triageOf(page, first!.summary)).toHaveText(saying('false: wrong claim'))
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
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()

  await expect(said(page, 'Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.')).toBeVisible()
  await expect(triageOf(page, first!.summary)).toHaveText(saying('true'))
  await expect(triageOf(page, second!.summary)).toHaveText(saying('false: wrong claim'))
  await expect(triageOf(page, third!.summary)).toHaveText(saying('true'))
  expect(await decisionsOf(admin, slug, second!.number)).toHaveLength(1)

  // Undo takes back what was recorded and leaves the other person's decision alone.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(triageOf(page, first!.summary)).toHaveText(undecided)
  await expect(triageOf(page, second!.summary)).toHaveText(saying('false: wrong claim'))
  expect(await decisionsOf(admin, slug, second!.number)).toHaveLength(1)
})

test('lists the findings of every project, each file headed with its project, and judges across them in one batch', async ({ page }) => {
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
  await expect(page.getByLabel('Project', { exact: true })).toBeVisible()
  await expect(findingRows(page)).toHaveCount(14)
  // A heading names its file's project, and a finding's pill says it too.
  for (const slug of [one, two]) {
    await expect(headings(page).filter({ hasText: slug }).first()).toBeVisible()
    await expect(findingRows(page).filter({ hasText: slug })).toHaveCount(7)
  }

  // The same number in two projects: each row is its own finding.
  const boxes = page.getByRole('checkbox', { name: /^Select finding/ })
  await boxes.nth(0).click()
  await boxes.nth(13).click()
  await expect(bar(page)).toContainText('2 selected')
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()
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
  await expect(findingRows(page)).toHaveCount(6)
  await findingRows(page).locator('th a').first().click()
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
  await expect(findingRows(page)).toHaveCount(50)

  await page.getByRole('checkbox', { name: /^Select finding/ }).first().focus()
  await page.keyboard.press('ArrowRight')
  await expect(findingRows(page).first().getByRole('link')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(findingRows(page).nth(1).getByRole('link')).toBeFocused()
  await page.keyboard.press('Home')
  await expect(findingRows(page).nth(1).getByRole('checkbox')).toBeFocused()
  await page.keyboard.press('Control+End')
  await expect(findingRows(page).nth(49).getByRole('checkbox')).toBeFocused()

  await page.keyboard.press('ArrowDown')
  await expect(findingRows(page)).toHaveCount(67)
  await expect(findingRows(page).nth(50).getByRole('checkbox')).toBeFocused()

  // Shift and Space selects the row from any of its controls, and Space the checkbox in focus.
  await page.keyboard.press('Space')
  await expect(bar(page)).toContainText('1 selected')
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Shift+Space')
  await expect(bar(page)).toHaveCount(0)
})

test('lands the first Tab into the grid at 375 pixels on Select all shown, and the arrows go down the findings, not the headings', { tag: '@browsers' }, async ({ page }) => {
  const slug = await projectWith('narrow-keys')
  await page.setViewportSize({ width: 375, height: 800 })
  await openProject(page, slug)

  // Tab from the top of the page until the focus meets the grid: it enters at the grid's one tab stop.
  const all = page.getByRole('checkbox', { name: 'Select all shown' })
  for (let step = 0; step < 80; step++) {
    await page.keyboard.press('Tab')
    if (await page.evaluate(() => document.querySelector('[role="grid"]')?.contains(document.activeElement) ?? false)) {
      break
    }
  }
  await expect(all).toBeFocused()

  for (const at of [0, 1, 2]) {
    await page.keyboard.press('ArrowDown')
    await expect(findingRows(page).nth(at).getByRole('checkbox')).toBeFocused()
  }
  for (let step = 0; step < 3; step++) {
    await page.keyboard.press('ArrowUp')
  }
  await expect(all).toBeFocused()
})

test('reads the next page on Show more findings', async ({ page }) => {
  const slug = await projectWith('more', runCFile())
  await openProject(page, slug)
  await expect(findingRows(page)).toHaveCount(50)

  await page.getByRole('button', { name: 'Show more findings' }).click()

  await expect(findingRows(page)).toHaveCount(67)
  await expect(page.getByRole('button', { name: 'Show more findings' })).toHaveCount(0)
  // The button left under the focus: it is on the first row the page added (the 51st), not on the body.
  const added = await findingRows(page).nth(50).getAttribute('data-key')
  await expect.poll(() => page.evaluate(() => document.activeElement?.closest('tr')?.getAttribute('data-key'))).toBe(added)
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
  await expect(page.getByRole('button', { name: 'More filters' })).toHaveAccessibleDescription('It stays open while one of its filters is set.')
  await page.goto(`/projects/${full}/findings?q=status:closed`)
  await expect(page.getByRole('alert')).toHaveText('Filter status takes open, resolved or all.')
})

test('shows a viewer the findings with no checkbox, no bulk bar and no row menu', async ({ page, playwright }) => {
  const slug = await projectWith('viewer')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
  await signIn(page, people.viewer.subject)
  await page.goto(`/projects/${slug}/findings`)

  await expect(page.getByRole('grid')).toBeVisible()
  await expect(findingRows(page)).toHaveCount(7)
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

// What fits and what is laid out, measured in the browser: the list at 1,280 and 1,024 px, the room the bulk bar leaves, and
// the rows and the filter at 375 px.

/** The parts of the page and of the list that are wider than their own room. */
function spills(page: Page) {
  return page.evaluate(() => [document.documentElement, ...document.querySelectorAll<HTMLElement>('.qp-sheet, .qp-grid tr, .qp-grid th, .qp-grid td')]
    .filter(part => part.getClientRects().length > 0 && !part.closest('.sr-only') && part.scrollWidth > part.clientWidth)
    .map(part => `${part.tagName} ${part.textContent!.trim().slice(0, 40)}`))
}

for (const width of [1280, 1024]) {
  test(`fits the list in its sheet at ${width} px, on a project's queue and across projects, with no text cut`, async ({ page }) => {
    const slug = await projectWith(`fit-${width}`)
    await page.setViewportSize({ width, height: 900 })
    await openProject(page, slug)
    await expect(findingRows(page)).toHaveCount(7)
    expect(await spills(page)).toEqual([])

    await page.goto(`/findings?q=${encodeURIComponent(`status:open judgement:undecided project:${slug}`)}`)
    await expect(page.getByRole('grid', { name: 'Findings across projects' })).toBeVisible()
    await expect(findingRows(page)).toHaveCount(7)
    expect(await spills(page)).toEqual([])
    // The words of the votes are whole, those of a finding whose lenses all failed too.
    await expect(findingRows(page).locator('[data-column="details"]').filter({ hasText: '3 failed' }).first()).toBeVisible()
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
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()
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

test('keeps a toast inside a window of 640 with the reader\'s text twice the size', async ({ page }) => {
  const slug = await projectWith('toast-large')
  const [first] = await queueOf(admin, slug)
  await setReaderFontSize(page, 32)
  await page.setViewportSize({ width: 640, height: 900 })
  await openProject(page, slug)
  await tick(page, first!.number)
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()
  const raised = page.locator('[data-sonner-toast]')
  await expect(raised).toContainText('Recorded true on 1 finding')
  await settle(page)
  const box = (await raised.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(640)
})

test('keeps a toast\'s mark beside the first line of its words on a phone with the reader\'s text twice the size, its button under them', async ({ page }) => {
  const slug = await projectWith('toast-mark')
  const [first] = await queueOf(admin, slug)
  await setReaderFontSize(page, 32)
  await page.setViewportSize({ width: 375, height: 812 })
  await openProject(page, slug)
  await tick(page, first!.number)
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()
  const raised = page.locator('[data-sonner-toast]')
  await expect(raised).toContainText('Recorded true on 1 finding')
  await settle(page)

  const drawn = await raised.evaluate((toast) => {
    const icon = toast.querySelector('[data-icon]')!.getBoundingClientRect()
    const words = toast.querySelector('[data-title]')!
    const range = document.createRange()
    range.selectNodeContents(words)
    const [line] = range.getClientRects()
    return { icon: { left: icon.left, right: icon.right, middle: icon.top + icon.height / 2 }, line: { left: line!.left, top: line!.top, bottom: line!.bottom }, words: words.getBoundingClientRect().bottom, button: toast.querySelector('[data-button]')!.getBoundingClientRect().top }
  })
  expect(drawn.icon.right, 'the mark beside the words').toBeLessThanOrEqual(drawn.line.left)
  expect(drawn.icon.middle, 'the mark level with their first line').toBeGreaterThan(drawn.line.top)
  expect(drawn.icon.middle).toBeLessThan(drawn.line.bottom)
  expect(drawn.button, 'the button under the words').toBeGreaterThanOrEqual(drawn.words - 1)
})

test('stands the bulk bar at the end of the list on a phone with the reader\'s text twice the size, and keeps no room for it', async ({ page }) => {
  const slug = await projectWith('bar-large')
  const [first, second] = await queueOf(admin, slug)
  await setReaderFontSize(page, 32)
  await page.setViewportSize({ width: 375, height: 812 })
  await openProject(page, slug)
  await tick(page, first!.number)
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()
  await expect(toast(page).getByText(/^Recorded true on 1 finding/)).toBeVisible()
  await tick(page, second!.number)
  await expect(bar(page)).toContainText('1 selected')
  await settle(page)

  const drawn = await page.evaluate(() => {
    const toaster = getComputedStyle(document.querySelector('[data-sonner-toaster]')!)
    return {
      bar: getComputedStyle(document.querySelector('[data-slot="bulk-bar"]')!).position,
      room: getComputedStyle(document.documentElement).scrollPaddingBottom,
      toaster: toaster.bottom,
      usual: toaster.getPropertyValue('--mobile-offset-bottom').trim(),
    }
  })
  expect(drawn).toEqual({ bar: 'static', room: 'auto', toaster: drawn.usual, usual: drawn.usual })
  expect(drawn.usual).toMatch(/px$/)
})

test('lays a row out at 375 px as its drawing does: the menu on the claim\'s first line, the votes and their words under it', async ({ page }) => {
  const slug = await projectWith('narrow-rows')
  await page.setViewportSize({ width: 375, height: 800 })
  await openProject(page, slug)
  await expect(findingRows(page)).toHaveCount(7)

  const rows = await findingRows(page).evaluateAll(found => found.map((row) => {
    const box = (part: string) => row.querySelector(part)!.getBoundingClientRect()
    const claim = box('[data-column="finding"]')
    const menu = box('[data-slot="dropdown-menu-trigger"]')
    const votes = box('[data-column="votes"]')
    const words = box('[data-column="details"]')
    return {
      menuMiddle: menu.top + menu.height / 2 - claim.top,
      menuLeft: menu.left - claim.right,
      votes: [votes.left - claim.left, votes.top - claim.bottom],
      words: [words.left - claim.left, words.top - votes.bottom],
    }
  }))
  for (const row of rows) {
    expect(Math.abs(row.menuMiddle - 12)).toBeLessThanOrEqual(8)
    expect(row.menuLeft).toBeGreaterThanOrEqual(0)
    expect(row.votes[0]).toBe(0)
    expect(row.votes[1]).toBeGreaterThanOrEqual(0)
    expect(row.words[0]).toBe(0)
    expect(row.words[1]).toBeGreaterThanOrEqual(0)
  }
})

for (const width of [375, 320]) {
  test(`scrolls nothing sideways at ${width} px, the filter's panel open`, async ({ page }) => {
    const slug = await projectWith(`narrow-${width}`)
    await page.setViewportSize({ width, height: 800 })
    await openProject(page, slug)
    await page.getByRole('button', { name: 'More filters' }).click()
    await expect(page.getByLabel('Part of the path', { exact: true })).toBeVisible()

    expect(await spills(page)).toEqual([])
    const right = await page.evaluate(() => Math.max(...[...document.querySelectorAll('main select, main input, main button')].map(control => control.getBoundingClientRect().right)))
    expect(right).toBeLessThanOrEqual(width)
  })
}
