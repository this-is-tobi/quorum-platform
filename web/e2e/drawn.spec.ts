import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { changedResult, expect, freshSlug, newProject, newProjectInFolders, newTeam, queueOf, resultFile, settle, signedIn, signIn, test, trustBinding, upload } from './fixtures'
import { people } from './server'

// What the drawing of the pages says of sizes, weights and room, where the kit's own defaults say otherwise: each is read
// as the browser computed it, which no class list shows once a utility lies over another.

let admin: APIRequestContext
let project: string
let team: string
let finding: number

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  project = freshSlug('drawn')
  team = freshSlug('drawn')
  await newProject(admin, project)
  expect((await upload(admin, project, resultFile('all-profiles'))).status()).toBe(201)
  // A person is a member once they have signed in, and a team takes members alone.
  await (await signedIn(playwright, people.viewer.subject)).dispose()
  await newTeam(admin, { slug: team, name: 'Payments' }, [people.viewer.subject], { [project]: 'viewer' })
  finding = (await queueOf(admin, project))[0]!.number
})

test.afterAll(async () => {
  await admin.dispose()
})

async function visit(page: Page, path: string, width = 1280) {
  await page.setViewportSize({ width, height: width === 375 ? 800 : 720 })
  await signIn(page, people.admin.subject)
  await page.goto(path)
}

const boxOf = async (part: Locator) => (await part.boundingBox())!

/** The box of the words an element draws, which its own box, padding and all, does not give. */
function wordsOf(part: Locator) {
  return part.evaluate((element) => {
    const range = document.createRange()
    range.selectNodeContents(element)
    const { left, right } = range.getBoundingClientRect()
    return { left, right }
  })
}

test('writes every choice of the filter in the text\'s colour at 16px, and a row\'s menu at 15px', async ({ page }) => {
  await visit(page, '/findings')
  const colour = await page.getByRole('heading', { level: 1 }).evaluate(heading => getComputedStyle(heading).color)
  const choices = page.locator('[data-sentence] select')
  // Across projects the sentence has a choice of project too, so that every choice there is stands in it.
  await expect(choices).toHaveCount(5)
  for (const choice of await choices.all()) {
    await expect(choice).toHaveCSS('font-size', '16px')
    await expect(choice).toHaveCSS('color', colour)
  }
  // The profiles and the projects are read after the page: their choices keep one width, whatever the names.
  for (const label of ['Profile', 'Project']) {
    await expect(page.getByRole('combobox', { name: label, exact: true })).toHaveCSS('width', '176px')
  }

  await page.goto(`/projects/${project}/findings`)
  await page.getByRole('button', { name: /^Triage #/ }).first().click()
  await expect(page.getByRole('menuitem', { name: 'Mark true', exact: true })).toHaveCSS('font-size', '15px')
})

test('gives a table of a page 15px rows that start and end with their words, and room between a number and the words after it', async ({ page }) => {
  await visit(page, `/projects/${project}/runs`)
  const table = page.getByRole('table', { name: /^Runs of /, exact: false })
  const row = table.locator('tbody tr').first()
  await expect(row.locator('td').first()).toHaveCSS('font-size', '15px')
  await expect(table.getByRole('columnheader').first()).toHaveCSS('font-size', '14px')
  expect((await wordsOf(row.locator('th'))).left - (await boxOf(table)).x, 'the first words at the table\'s edge').toBeLessThanOrEqual(1)

  // Took and New are set to the right of their columns, and Tokens and State to the left of the next ones.
  for (const [number, words] of [['Took', 'Tokens'], ['New', 'State']] as const) {
    const room = (await wordsOf(row.locator(`td[data-label="${words}"]`))).left - (await wordsOf(row.locator(`td[data-label="${number}"]`))).right
    expect(room, `the room between ${number} and ${words}`).toBeGreaterThanOrEqual(32)
  }

  // The last column of the teams is set to the right: its words end where the table does.
  await page.goto('/settings/teams')
  const teams = page.getByRole('main').getByRole('table')
  const last = teams.locator('tbody tr').first().locator('td').last()
  await expect(last).toBeVisible()
  const edge = await boxOf(teams)
  expect(edge.x + edge.width - (await wordsOf(last)).right, 'the last words at the table\'s edge').toBeLessThanOrEqual(1)
})

/**
 * The focus ring of the element in focus, and each box around it that clips and cuts it: an outline is drawn outside its
 * element, and a box that scrolls shows nothing past its own edge.
 */
function ringOf(page: Page) {
  return page.evaluate(() => {
    const focused = document.activeElement as HTMLElement
    const style = getComputedStyle(focused)
    const reach = Number.parseFloat(style.outlineOffset) + Number.parseFloat(style.outlineWidth)
    const box = focused.getBoundingClientRect()
    const cut: string[] = []
    for (let around = focused.parentElement; around !== null && around !== document.body; around = around.parentElement) {
      const its = getComputedStyle(around)
      if (its.overflowX === 'visible' && its.overflowY === 'visible') {
        continue
      }
      const edge = around.getBoundingClientRect()
      const past = Math.max(
        edge.left + Number.parseFloat(its.borderLeftWidth) - (box.left - reach),
        edge.top + Number.parseFloat(its.borderTopWidth) - (box.top - reach),
        box.right + reach - (edge.right - Number.parseFloat(its.borderRightWidth)),
        box.bottom + reach - (edge.bottom - Number.parseFloat(its.borderBottomWidth)),
      )
      if (past > 0.5) {
        cut.push(`${around.dataset.slot ?? around.localName} by ${past.toFixed(1)}px`)
      }
    }
    return { drawn: style.outlineStyle, reach, cut }
  })
}

test('draws the focus ring of a table\'s first and last links whole, inside every box that clips', async ({ page }) => {
  const whole = async (link: Locator, which: string) => {
    await expect(link, which).toBeVisible()
    // A key pressed first: the browser draws the ring of a focus that a key moved, and a click before would hide it.
    await page.keyboard.press('Tab')
    await link.focus()
    expect(await ringOf(page), which).toEqual({ drawn: 'solid', reach: 5, cut: [] })
  }
  const graph = async (title: string) => {
    const card = page.getByRole('region', { name: title })
    await card.getByRole('button', { name: 'Table', exact: true }).click()
    return card.getByRole('table').locator('tbody tr')
  }

  await visit(page, `/projects/${project}/runs`)
  await whole(page.getByRole('table', { name: /^Runs of /, exact: false }).locator('tbody th a').first(), 'the first column of the runs')

  await page.goto('/settings/teams')
  await whole(page.getByRole('main').locator('tbody th a').first(), 'the first column of the teams')

  await page.goto(`/projects/${project}`)
  await whole((await graph('What each run kept')).first().getByRole('cell').first().getByRole('link'), 'the first column of a graph\'s table')
  // Its last column is a figure, set to the right.
  await whole((await graph('How long they have waited')).locator('td:last-child a').first(), 'the last column of a graph\'s table')

  // On a phone the table of the runs' counts is wider than its place, which takes the focus to scroll it.
  await page.setViewportSize({ width: 375, height: 800 })
  const scrolls = page.getByRole('region', { name: 'What each run kept' }).locator('[data-slot="table-container"][role="region"]')
  await whole(scrolls, 'a table that scrolls')
})

test('leaves the words of a stacked table where its sheet puts them on a phone', async ({ page }) => {
  await visit(page, `/projects/${project}/runs`, 375)
  const link = page.locator('tbody th a').first()
  await expect(link).toBeVisible()
  const sheet = page.locator('section.qp-sheet').filter({ has: page.locator('tbody th a') })
  // The sheet's edge and the room a stacked row keeps: 1px and 16px.
  expect((await boxOf(link)).x - (await boxOf(sheet)).x).toBe(17)
})

test('keeps a team\'s number of people apart from the role beside it, among a project\'s members', async ({ page }) => {
  await visit(page, `/projects/${project}/settings/members`)
  const table = page.getByRole('table', { name: 'Teams', exact: true })
  const row = table.locator('tbody tr').first()
  const role = row.getByRole('combobox')
  await expect(role).toBeVisible()
  // People is set to the right of its column, and the role to the left of the next one.
  expect((await boxOf(role)).x - (await wordsOf(row.locator('td').first())).right, 'the room in a row').toBeGreaterThanOrEqual(32)
  const heads = table.getByRole('columnheader')
  expect((await wordsOf(heads.nth(2))).left - (await wordsOf(heads.nth(1))).right, 'the room in the head').toBeGreaterThanOrEqual(32)
})

test('writes the name of a field that is read as that of a field that is typed: 15px in 600', async ({ page }) => {
  const trusting = freshSlug('drawn')
  await newProject(admin, trusting)
  await trustBinding(admin, trusting)
  const asALabel = async (terms: Locator) => {
    await expect(terms.first()).toBeVisible()
    for (const term of await terms.all()) {
      await expect(term).toHaveCSS('font-size', '15px')
      await expect(term).toHaveCSS('font-weight', '600')
    }
  }

  // A binding's name is read and not typed once it is made, and so is its forge where the platform trusts one.
  await visit(page, `/projects/${trusting}/settings`)
  await page.locator('#ci-edit-ci').click()
  await asALabel(page.getByRole('dialog').locator('dt'))

  // A viewer reads a project's details where an admin types them.
  await page.context().clearCookies()
  await signIn(page, people.viewer.subject)
  await page.goto(`/projects/${project}/settings`)
  await asALabel(page.getByRole('region', { name: 'Details', exact: true }).locator('dt'))
})

test('writes the dashboard\'s sentence at 16px, and a graph\'s table as drawn', async ({ page }) => {
  await visit(page, `/projects/${project}`)
  await expect(page.locator('[data-sentence]')).toHaveCSS('font-size', '16px')

  const card = page.getByRole('region', { name: 'What each run kept' })
  await card.getByRole('button', { name: 'Table', exact: true }).click()
  const table = card.getByRole('table')
  await expect(table.getByRole('cell').first()).toHaveCSS('font-size', '14px')
  await expect(table.getByRole('cell').first()).toHaveCSS('font-weight', '600')
  await expect(table.getByRole('columnheader').last()).toHaveCSS('white-space', 'normal')
  await expect(table.getByRole('columnheader').last()).toHaveCSS('vertical-align', 'bottom')
})

test('gives a dialog\'s labels 15px, its close button the level of its title, and its buttons one line on a phone', async ({ page }) => {
  await visit(page, `/projects/${project}/findings/${finding}`, 375)
  await page.locator('[data-action="suppress"]').click()
  const dialog = page.getByRole('dialog')
  const note = dialog.getByText('Note', { exact: true })
  await expect(note).toHaveCSS('font-size', '15px')
  await expect(note).toHaveCSS('font-weight', '600')
  const never = dialog.locator('label', { hasText: 'Never expire' })
  await expect(never).toHaveCSS('font-size', '15px')
  await expect(never).toHaveCSS('font-weight', '500')

  for (const width of [375, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    // A dialog opens from 95% of its size and eases its padding over 200ms: a box read on the way is off by a fraction.
    await settle(page, 'the dialog')
    const title = await boxOf(dialog.getByRole('heading', { level: 2 }))
    const close = await boxOf(dialog.getByRole('button', { name: 'Close', exact: true }))
    const line = Number.parseFloat(await dialog.getByRole('heading', { level: 2 }).evaluate(heading => getComputedStyle(heading).lineHeight))
    expect(Math.abs((close.y + close.height / 2) - (title.y + line / 2)), `the close button level with the title at ${width}`).toBeLessThanOrEqual(2)
  }

  await page.setViewportSize({ width: 375, height: 800 })
  await settle(page, 'the dialog')
  const footer = dialog.locator('[data-slot="dialog-footer"] button')
  expect((await boxOf(footer.first())).y, 'the buttons side by side').toBe((await boxOf(footer.last())).y)
})

test('sets the two ids of a trust binding side by side on a phone', async ({ page }) => {
  await visit(page, `/projects/${project}/settings`, 375)
  await page.locator('#ci-add').click()
  const repository = page.locator('#ci-repository-id')
  await expect(repository).toBeVisible()
  await settle(page, 'the dialog')
  expect((await boxOf(repository)).y).toBe((await boxOf(page.locator('#ci-owner-id'))).y)
})

test('gives the card of the chain 26px on either side on a phone', async ({ page }) => {
  await visit(page, '/settings/audit', 375)
  const card = page.getByRole('region', { name: /^The chain|^Not checked/ })
  await expect(card).toHaveCSS('padding-left', '26px')
  await expect(card).toHaveCSS('padding-right', '26px')
})

test('stands a title under its back line as drawn, and what can be done with the page level with the title\'s top', async ({ page }) => {
  await visit(page, `/projects/${project}/runs/1`)
  const title = page.getByRole('heading', { level: 1 })
  await expect(title).toBeVisible()
  const back = page.getByRole('main').getByRole('link', { name: 'Runs', exact: true })
  const gap = async () => (await boxOf(title)).y - ((await boxOf(back)).y + (await boxOf(back)).height)
  expect(await gap(), 'the gap of a run').toBeLessThanOrEqual(24)
  const download = page.getByRole('main').getByRole('link', { name: /^Download/ })
  expect(Math.abs((await boxOf(download)).y - (await boxOf(title)).y), 'the actions at the top').toBeLessThanOrEqual(2)

  await page.goto(`/settings/teams/${team}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Payments' })).toBeVisible()
  const teams = page.getByRole('main').getByRole('link', { name: 'Teams', exact: true })
  expect((await boxOf(page.getByRole('heading', { level: 1 }))).y - ((await boxOf(teams)).y + (await boxOf(teams)).height), 'the gap of a team').toBeLessThanOrEqual(19)
})

test('writes a small button in 600', async ({ page }) => {
  await visit(page, `/settings/teams/${team}`)
  await expect(page.getByRole('button', { name: /^Remove / }).first()).toHaveCSS('font-weight', '600')
})

test('breaks no path of the queue but after a slash on a phone', async ({ page }) => {
  // A path too long for a line of the narrowest phone, each of its parts short enough for one, with no hyphen or other
  // mark that a browser may break at.
  const long = 'services/ledger/settlement/nightly/windows.ts'
  const deep = freshSlug('drawn')
  await newProject(admin, deep)
  const stored = await upload(admin, deep, changedResult('minimal', (result) => {
    (result.kept as Array<Record<string, unknown>>)[0]!.file = long
  }))
  expect(stored.status(), await stored.text()).toBe(201)
  // Signed in and not yet on a page: WebKit refuses a page asked for while another is still loading.
  await page.setViewportSize({ width: 320, height: 720 })
  await signIn(page, people.admin.subject)

  // Under the claim where the list is ordered by level, and in the file's heading where it is ordered by file.
  for (const [order, part] of [['?sort=level', page.locator('[data-place]')], ['', page.locator('tr[data-group] th')]] as const) {
    await page.goto(`/projects/${deep}/findings${order}`)
    await expect(part).toHaveText(long)
    // The lines each part between two slashes stands on: one, and not the same one for all of them.
    const lines = await part.evaluate(element => Array.from(element.querySelectorAll(':scope > [data-shown-text]'), piece => Array.from(piece.getClientRects(), box => Math.round(box.top))))
    expect(lines.filter(one => one.length !== 1), 'a name cut in two').toEqual([])
    expect(new Set(lines.flat()).size, 'the lines the path takes').toBeGreaterThan(1)
  }
})

// Every browser lays columns out in its own way, so this one is read in all three.
// At 375 px the map is one column, so that only the 1,280 px half says which column is the longest.
test('keeps the room the map by file has above its columns under the longest one, whichever column that is', { tag: '@browsers' }, async ({ page }) => {
  // A folder of eight files or fewer stands whole in its column, and a longer one is cut across them.
  const layouts: ReadonlyArray<readonly [longest: string, folders: ReadonlyArray<readonly [string, number]>]> = [
    ['the first column', [['src/a', 4], ['src/b', 2], ['src/c', 2]]],
    ['the last column', [['src/a', 2], ['src/b', 2], ['src/c', 4]]],
    ['a column a folder is cut by', [['src/a', 31]]],
  ]
  await signIn(page, people.admin.subject)
  for (const [longest, folders] of layouts) {
    const mapped = freshSlug('drawn')
    await newProjectInFolders(admin, mapped, folders)
    for (const width of [1280, 375]) {
      await page.setViewportSize({ width, height: 800 })
      await page.goto(`/projects/${mapped}`)
      await expect(page.locator('[data-map] li')).toHaveCount(folders.reduce((sum, [, files]) => sum + files, 0))
      await settle(page)
      const room = await page.locator('[data-map]').evaluate((sheet) => {
        // The room inside the sheet's edge.
        const box = sheet.getBoundingClientRect()
        const edge = Number.parseFloat(getComputedStyle(sheet).borderTopWidth)
        const tops = Array.from(sheet.querySelectorAll('h3'), heading => heading.getClientRects()[0]!.top)
        const ends = Array.from(sheet.querySelectorAll('li'), row => row.getBoundingClientRect().bottom)
        return { above: Math.min(...tops) - box.top - edge, under: box.bottom - edge - Math.max(...ends) }
      })
      // Rows have heights in fractions of a pixel, and an engine may round a column's: under one pixel either way.
      const which = `${longest} the longest, at ${width} px`
      expect(Math.abs(room.above - 24), `above, ${which}`).toBeLessThan(1)
      expect(Math.abs(room.under - 24), `under, ${which}`).toBeLessThan(1)
    }
  }
})
