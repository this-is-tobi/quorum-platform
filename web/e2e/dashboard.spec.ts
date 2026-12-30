import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { createHash } from 'node:crypto'
import { changedResult, decide, expect, freshSlug, githubJob, newLargeProject, newProject, newProjectInFolders, newSuppressedProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { markRunAsCI } from './stack'

// A project's dashboard: what each figure counts is the list it opens (the half circle's key, a folder, a profile and
// every cell of the profiles' table), a line of the map by file opens its finding, a bar's smallest piece stays
// readable, the graphs swap between the chart and the table, and no part widens a phone's page. One project of two
// results and three decisions (true, false and not exploitable) is seated a finding each; a second is past that.

let admin: APIRequestContext
let slug: string
let large: string

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  slug = freshSlug('dash')
  await newProject(admin, slug)
  for (const name of ['all-profiles', 'minimal']) {
    const stored = await upload(admin, slug, resultFile(name))
    expect(stored.status(), await stored.text()).toBe(201)
  }
  const [first, second, third] = await queueOf(admin, slug)
  await decide(admin, slug, first!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })
  await decide(admin, slug, second!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', elapsedMs: 4000 })
  await decide(admin, slug, third!.number, { axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path', elapsedMs: 4000 })
  large = freshSlug('dash-large')
  await newLargeProject(admin, large)
})

test.afterAll(async () => {
  await admin.dispose()
})

interface Group { label: string, open: { count: number }, undecided: { count: number } }
interface Open { total: Group, groups: Group[], folders?: number }

async function openFigures(by: 'folder' | 'profile', project: string): Promise<Open> {
  return await (await admin.get(`/v1/stats/open?by=${by}&project=${project}`)).json() as Open
}

// As the app writes a count.
const grouped = (n: number) => n.toLocaleString('en')
const part = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
const profiles = (page: Page) => part(page, 'By profile')
const keyLinks = (page: Page) => page.locator('[data-key]').getByRole('link')
const shown = (page: Page) => page.locator('p[aria-live="polite"]')

/**
 * Opens a project's dashboard and waits until every part has what it draws: the last part's heading is up, and no
 * part is left in its loading state. The parts read their data one by one, so the first drawn says nothing of the last.
 */
async function openDashboard(page: Page, project = slug) {
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}`)
  await expect(page.getByRole('heading', { name: 'Labels', exact: true })).toBeVisible()
  await expect(page.locator('[data-loading], [data-slot="skeleton"], .qp-skeleton')).toHaveCount(0)
}

interface Counted { href: string, number: number }

/** A link and the number its list must have. */
async function counted(link: Locator, number: number): Promise<Counted> {
  return { href: (await link.getAttribute('href'))!, number }
}

/** Each link of the key, and the number it says. */
async function keyed(page: Page): Promise<Counted[]> {
  const found: Counted[] = []
  for (const link of await keyLinks(page).all()) {
    found.push(await counted(link, Number((await link.locator('b').textContent())!.replaceAll(',', ''))))
  }
  return found
}

/** Follows each link: its list says it shows as many findings as the figure counted. */
async function expectListsOf(page: Page, links: Counted[]) {
  for (const { href, number } of links) {
    await page.goto(href)
    await expect(shown(page), href).toHaveText(new RegExp(`^${grouped(number)} of [\\d,]+$`))
  }
}

test('lists as many findings as each figure counts, from the half circle, its key and every profile', async ({ page }) => {
  const { total, groups } = await openFigures('profile', slug)
  await openDashboard(page)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('wait for a person')

  const caption = page.getByRole('link', { name: `wait, of ${grouped(total.open.count)} open`, exact: true })
  const links = [await counted(caption, total.open.count), ...await keyed(page)]
  expect(links.length, 'the caption and a link for each judgement').toBeGreaterThan(4)

  const rows = profiles(page).locator('[data-profile]')
  await expect(rows).toHaveCount(groups.length)
  for (const group of groups) {
    const row = rows.filter({ has: page.getByText(group.label, { exact: true }) })
    links.push(await counted(row.locator('a[data-name]'), group.open.count))
    if (group.undecided.count > 0) {
      links.push(await counted(row.locator('a[data-waiting]'), group.undecided.count))
    }
  }

  // Every cell of the table: a count of something is a link to a list of as many, a count of nothing is plain text.
  await profiles(page).getByRole('button', { name: 'Table', exact: true }).click()
  const linked = new Set<number>()
  let plain = 0
  for (const row of await profiles(page).getByRole('table').locator('tbody tr').all()) {
    const cells = await row.locator('td').all()
    for (let column = 1; column < cells.length; column += 1) {
      const link = cells[column]!.getByRole('link')
      if (await link.count() === 0) {
        await expect(cells[column]!).toHaveText('0')
        plain += 1
      } else {
        linked.add(column)
        links.push(await counted(link, Number((await link.textContent())!.replaceAll(',', ''))))
      }
    }
  }
  expect(plain, 'a count of nothing is no link').toBeGreaterThan(0)
  // Columns: profile, open, undecided, true, not exploitable, false, unreviewed.
  expect([...linked].toSorted((a, b) => a - b)).toEqual(expect.arrayContaining([1, 2, 3, 4, 5]))

  await expectListsOf(page, links)
})

test('draws a project past a seat a finding by folder, each figure opening the findings it counts', async ({ page }) => {
  const { total, groups, folders } = await openFigures('folder', large)
  expect(groups.length).toBeLessThan(folders!)
  await openDashboard(page, large)
  await expect(page.getByText(/^One seat stands for \d+ findings\./)).toBeVisible()
  await expect(page.getByText(`The ${groups.length} folders of ${folders} with the most to judge.`)).toBeVisible()
  await expect(page.locator('[data-map]')).toHaveCount(0)

  const rows = page.locator('[data-folder]')
  await expect(rows).toHaveCount(groups.length)
  // The folder with the most to judge comes first.
  await expect(rows.first().locator('[data-name]')).toHaveText('apps/checkout/')
  const links = [await counted(page.getByRole('link', { name: `wait, of ${grouped(total.open.count)} open`, exact: true }), total.open.count), ...await keyed(page)]
  for (const [at, group] of groups.entries()) {
    const row = rows.nth(at)
    links.push(await counted(row.locator('[data-name] a'), group.open.count))
    links.push(await counted(row.locator('a[data-waiting]'), group.undecided.count))
  }
  await expectListsOf(page, links)
})

test('counts the suppressed findings in the key, which have no seat and no line on the map', async ({ page }) => {
  const project = freshSlug('dash-suppressed')
  await newSuppressedProject(admin, project)
  await openDashboard(page, project)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Every open finding is suppressed')
  await expect(page.locator('[data-map]')).toHaveCount(0)

  const links = await keyed(page)
  expect(links).toHaveLength(1)
  await expectListsOf(page, links)
})

test('lists on the map each finding that has a seat, each line opening its finding', async ({ page }) => {
  const { total } = await openFigures('profile', slug)
  await openDashboard(page)
  const pills = page.locator('[data-map] a.qp-pill')
  await expect(pills).toHaveCount(total.open.count)

  const href = (await pills.first().getAttribute('href'))!
  expect(href).toMatch(new RegExp(`^/projects/${slug}/findings/\\d+$`))
  await pills.first().click()
  await expect(page).toHaveURL(href)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
})

/**
 * A result of the code-review profile, as run `n` of its project: it keeps a finding in each file of `keeps` and reviews each
 * file of `reviews` whole as well. A finding's fingerprint is its file's, so that a file's finding is the same in every run.
 */
function reviewing(n: number, keeps: string[], reviews: string[] = []) {
  return changedResult('minimal', (result) => {
    const [template] = result.kept as Array<Record<string, unknown>>
    result.kept = keeps.map((file) => {
      const sum = createHash('sha256').update(file).digest('hex')
      return { ...template, file, id: sum.slice(16, 28), fingerprint: `${sum.slice(0, 16)}:1` }
    })
    const meta = result.meta as { durationMs: number, profiles: Record<string, { coverage: unknown[] }> }
    meta.durationMs = n
    meta.profiles['code-review']!.coverage = [...keeps, ...reviews].map(file => ({ file, status: 'reviewed' }))
  })
}

test('a pull request\'s run shows its change line', async ({ page }) => {
  // A project with no run that CI submitted for a pull request draws no line.
  await openDashboard(page)
  await expect(page.locator('[data-last]')).toBeVisible()
  await expect(page.locator('[data-change]')).toHaveCount(0)

  // Run 1 found the handler's finding. Run 2, a pull request's, found two more and reviewed the handler whole without finding it
  // again. Run 3, a push's, came after it and is not the line's.
  const project = freshSlug('dash-pr')
  await newProject(admin, project)
  const runs = [reviewing(1, ['src/handler.ts']), reviewing(2, ['src/a.ts', 'src/b.ts'], ['src/handler.ts']), reviewing(3, [])]
  for (const result of runs) {
    const stored = await upload(admin, project, result)
    expect(stored.status(), await stored.text()).toBe(201)
  }
  markRunAsCI(project, 2, { ...githubJob, event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 })
  markRunAsCI(project, 3, githubJob)

  await openDashboard(page, project)
  const change = page.locator('[data-change]')
  await expect(change).toHaveText('Pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap.')

  // The line is one link to the run, which the keyboard follows.
  const link = change.locator('a')
  await expect(link).toHaveAttribute('href', `/projects/${project}/runs/2`)
  await link.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/projects/${project}/runs/2$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^Run #2 kept /)
})

test('says how far the labels are from what people judged and answered blind, and leads to the page where they do', async ({ page }) => {
  const project = freshSlug('dash-labels')
  await newProject(admin, project)
  expect((await upload(admin, project, resultFile('all-profiles'))).status()).toBe(201)
  const labels = part(page, 'Labels')
  await openDashboard(page, project)
  await expect(labels).toContainText('No finding is labelled yet.')

  const [first, second] = await queueOf(admin, project)
  await decide(admin, project, first!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })
  await decide(admin, project, second!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', elapsedMs: 4000 })
  await labels.getByRole('link', { name: 'Label findings blind', exact: true }).click()
  await expect(page).toHaveURL(`/projects/${project}/labels`)
  await page.getByRole('radio', { name: /^True: / }).click()
  await page.getByRole('button', { name: 'Answer', exact: true }).click()
  await expect(page.locator('#label-verdict')).toBeVisible()

  await page.goto(`/projects/${project}`)
  await expect(labels.getByRole('paragraph')).toHaveText([
    '2 of the 150 to 170 true labels a measurement of the panel needs.',
    '2 findings labelled true, 1 false. 1 of the 3 labels is blind.',
    'No two people answered the same finding blind with true or false yet.',
  ])
})

test('swaps the profiles between their chart and their table, which takes the room it needs or scrolls in place', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await openDashboard(page)
  // The table's own scrolling place takes the same name where it is a region: the part is the first of the two.
  const region = profiles(page).first()
  const aside = region.locator('xpath=..')
  const scroller = region.getByRole('region', { name: 'By profile', exact: true })
  const wide = () => aside.evaluate(element => Math.round(element.getBoundingClientRect().width))
  await expect(region.getByRole('table')).toHaveCount(0)
  expect(await wide()).toBe(340)

  await region.getByRole('button', { name: 'Table', exact: true }).click()
  await expect(region.getByRole('table')).toBeVisible()
  await expect(region.getByRole('figure')).toHaveCount(0)
  expect(await wide()).toBe(490)
  await expect(scroller, 'every column is in sight').toHaveCount(0)

  // With no room for it, the table scrolls inside its place, which the keyboard reaches.
  await page.setViewportSize({ width: 1024, height: 800 })
  await expect(scroller).toHaveAttribute('tabindex', '0')
  await scroller.focus()
  await page.keyboard.press('ArrowRight')
  await expect.poll(() => scroller.evaluate(element => element.scrollLeft)).toBeGreaterThan(0)

  await region.getByRole('button', { name: 'Chart', exact: true }).click()
  await expect(region.getByRole('figure')).toBeVisible()
  await expect(region.getByRole('table')).toHaveCount(0)
})

test('shows a tooltip on hovering a run\'s column, and hides it on escape', async ({ page }) => {
  await openDashboard(page)

  await part(page, 'What each run kept').locator('[aria-hidden="true"] > a').last().hover()
  const tip = page.getByRole('tooltip').filter({ hasText: /run #2/ })
  await expect(tip).toContainText(/\d+ kept · \d+ new · \d+ seen before/)

  await page.keyboard.press('Escape')
  await expect(tip).toBeHidden()
})

/** The labels an axis draws, as boxes, by plot: none of a plot's drawn labels may overlap another. */
async function expectLabelsApart(page: Page, width: number) {
  const plots = await page.locator('[role="figure"]').evaluateAll(figures => figures.map(figure => Array.from(figure.querySelectorAll('.qp-label, .qp-run-label'))
    .filter(label => getComputedStyle(label).display !== 'none' && getComputedStyle(label).visibility !== 'hidden')
    .map((label) => {
      const { left, right } = label.getBoundingClientRect()
      return { text: label.textContent ?? '', left, right }
    })))
  const drawn = plots.filter(labels => labels.length > 0)
  expect(drawn.length, `plots with labels at ${width} px`).toBeGreaterThan(0)
  for (const labels of drawn) {
    for (const [index, label] of labels.entries()) {
      const next = labels[index + 1]
      if (next) {
        expect(label.right, `${label.text} and ${next.text} at ${width} px`).toBeLessThanOrEqual(next.left)
      }
    }
  }
}

test('keeps each axis label clear of its neighbours at every width, and the first and last of the weeks', async ({ page }) => {
  for (const width of [1280, 1024, 768, 375]) {
    await page.setViewportSize({ width, height: 800 })
    await openDashboard(page)
    // A plot draws every label until its resize observer reports the width it has (as it does before the first
    // paint, so a person never sees them): the read is tried again until the plots are measured, and a label that
    // overlaps its neighbour at the measured width fails every try.
    await expect(async () => {
      await expectLabelsApart(page, width)
      const weeks = part(page, 'How soon a first judgement comes').locator('.qp-label')
      const shownWeeks = await weeks.evaluateAll(labels => labels.filter(label => getComputedStyle(label).display !== 'none').map(label => label.textContent))
      expect(shownWeeks.at(0), `the first week at ${width} px`).toBe(await weeks.first().textContent())
      expect(shownWeeks.at(-1), `the last week at ${width} px`).toBe(await weeks.last().textContent())
    }).toPass({ timeout: 10_000 })
  }
})

test('never widens the page of a phone', async ({ page }) => {
  for (const width of [375, 320]) {
    await page.setViewportSize({ width, height: 800 })
    for (const project of [slug, large]) {
      await openDashboard(page, project)
      const overflow = () => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
      expect(await overflow(), `${project} at ${width} px`).toBeLessThanOrEqual(0)
      await profiles(page).getByRole('button', { name: 'Table', exact: true }).click()
      expect(await overflow(), `${project}'s table at ${width} px`).toBeLessThanOrEqual(0)
      // One column: the half circle, then what the page says of it, then the key.
      const circle = (await page.locator('figure').first().boundingBox())!
      const title = (await page.getByRole('heading', { level: 1 }).boundingBox())!
      const sentence = (await page.locator('[data-sentence]').boundingBox())!
      const key = (await page.locator('[data-key]').boundingBox())!
      expect(title.y).toBeGreaterThanOrEqual(circle.y + circle.height)
      expect(key.y).toBeGreaterThanOrEqual(sentence.y + sentence.height)
    }
  }
})

/** How many seats of the half circle the number in its middle lies over. */
function seatsUnderTheNumber(page: Page) {
  return page.locator('figure').first().evaluate((figure) => {
    const strong = figure.querySelector('strong')!
    const digits = document.createRange()
    digits.selectNodeContents(strong)
    const { left, right } = digits.getBoundingClientRect()
    // The line is set tighter than the font's box: it is where the digits are.
    const { top, bottom } = strong.getBoundingClientRect()
    return Array.from(figure.querySelectorAll('svg > g'), seat => seat.getBoundingClientRect())
      .filter(seat => seat.right > left && seat.left < right && seat.bottom > top && seat.top < bottom)
      .length
  })
}

test('keeps the number in the half circle clear of its seats, however long', async ({ page }) => {
  for (const width of [1280, 940, 375, 320]) {
    await page.setViewportSize({ width, height: 800 })
    for (const project of [slug, large]) {
      await openDashboard(page, project)
      expect(await seatsUnderTheNumber(page), `${project} at ${width} px`).toBe(0)
    }
  }
})

test('keeps each judging graph\'s switch on the line its title starts on, on a wide screen', async ({ page }) => {
  await openDashboard(page)
  const judging = page.getByRole('heading', { name: 'How the judging goes', exact: true }).locator('..')
  const headers = await judging.locator('section > header').evaluateAll(found => found.map(header => ({
    title: header.querySelector('h3')!.getBoundingClientRect().top,
    switch: header.querySelector('[data-slot="toggle-group"]')!.getBoundingClientRect().top,
  })))
  expect(headers).toHaveLength(3)
  for (const { title, switch: at } of headers) {
    expect(Math.abs(title - at)).toBeLessThan(12)
  }
})

const pieces = (page: Page) => page.locator('.qp-state-bar > .qp-sw')

test('draws each piece of a bar wide enough to read, however small its share', async ({ page }) => {
  for (const width of [1280, 375]) {
    await page.setViewportSize({ width, height: 800 })
    await openDashboard(page, large)
    const widths = await pieces(page).evaluateAll(found => found.map(piece => piece.getBoundingClientRect().width))
    expect(widths.length).toBeGreaterThan(0)
    expect(Math.min(...widths), `the narrowest piece at ${width} px`).toBeGreaterThanOrEqual(6)
  }
})

test('keeps a run\'s smallest piece high enough to tell what was seen before from what is new', async ({ page }) => {
  // One finding seen before among a hundred new: its share of the bar is under 2 px.
  const project = freshSlug('dash-runs')
  await newProject(admin, project)
  const files = Array.from({ length: 100 }, (_, at) => `src/${at}.ts`)
  for (const result of [reviewing(1, ['src/old.ts']), reviewing(2, ['src/old.ts', ...files])]) {
    const stored = await upload(admin, project, result)
    expect(stored.status(), await stored.text()).toBe(201)
  }
  await openDashboard(page, project)
  const columns = part(page, 'What each run kept').locator('[aria-hidden="true"] > a')
  const read = (piece: Locator) => piece.evaluate((element) => {
    const { borderTopWidth, borderBottomWidth, backgroundColor } = getComputedStyle(element)
    const { height } = element.getBoundingClientRect()
    return { height, hollow: height - Number.parseFloat(borderTopWidth) - Number.parseFloat(borderBottomWidth), background: backgroundColor }
  })

  for (const forcedColors of ['none', 'active'] as const) {
    await page.emulateMedia({ forcedColors })
    const seen = await read(columns.last().locator('.qp-run-seen'))
    const made = await read(columns.last().locator('.qp-run-new'))
    expect((await read(columns.first().locator('.qp-run-new'))).height, `the new piece, forced colours ${forcedColors}`).toBeGreaterThanOrEqual(6)
    expect(seen.height, `the piece seen before, forced colours ${forcedColors}`).toBeGreaterThanOrEqual(6)
    expect(seen.hollow, `its hollow middle, forced colours ${forcedColors}`).toBeGreaterThanOrEqual(2)
    expect(seen.background, `its middle's paint, forced colours ${forcedColors}`).not.toBe(made.background)
  }
})

test('keeps the folders\' bars to one scale and their figures in one column, whatever a figure says', async ({ page }) => {
  const project = freshSlug('dash-folders')
  await newProjectInFolders(admin, project, [['apps/checkout', 200], ['apps/ledger', 20], ['services/old', 1]])
  // The longest figure on one row, and a row with nothing to draw a bar of.
  for (const folder of ['apps/checkout', 'services/old']) {
    const [finding] = await queueOf(admin, project, `folder:${folder}`)
    await decide(admin, project, finding!.number, { axis: 'suppression', value: 'suppressed', recheck: 'row', elapsedMs: 4000 })
  }
  for (const width of [1280, 768, 375]) {
    await page.setViewportSize({ width, height: 800 })
    await openDashboard(page, project)
    await expect(page.locator('[data-folder] [data-waiting]')).toHaveText(['199 of 200 wait, 1 suppressed', '20 of 20 wait', '0 of 1 wait, 1 suppressed'])
    const rows = await page.locator('[data-folder]').evaluateAll(found => found.map((row) => {
      const cell = row.querySelector('[data-bar]')!.getBoundingClientRect()
      const figure = row.querySelector('[data-waiting]')!.getBoundingClientRect()
      const name = row.querySelector('[data-name]')!.getBoundingClientRect().height
      return { name, from: Math.round(cell.left), wide: Math.round(cell.width), bar: row.querySelector('.qp-state-bar')?.getBoundingClientRect().width, figureFrom: figure.left, figureTo: Math.round(figure.right), cellTo: cell.right }
    }))
    expect(new Set(rows.map(row => `${row.from} ${row.wide}`)).size, `the bars\' cell at ${width} px`).toBe(1)
    expect(new Set(rows.map(row => row.figureTo)).size, `the figures\' right edge at ${width} px`).toBe(1)
    // 20 findings draw a tenth of what 199 draw.
    expect(rows[1]!.bar! / rows[0]!.bar!, `the scale at ${width} px`).toBeCloseTo(20 / 199, 2)
    expect(rows[2]!.bar, 'a folder of suppressed findings alone').toBeUndefined()
    // A figure wraps before it takes a phone's room from a short folder's name.
    expect(Math.max(...rows.map(row => row.name)), `each name on one line at ${width} px`).toBeLessThan(36)
    if (width > 375) {
      expect(rows[2]!.figureFrom, `its figure stays clear of the bars\' cell at ${width} px`).toBeGreaterThanOrEqual(rows[2]!.cellTo)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `the page at ${width} px`).toBeLessThanOrEqual(0)
  }
})

test.describe('under forced colours', () => {
  test.use({ forcedColors: 'active' })

  test('writes every word of a chart, and draws the labels\' meter, in the system\'s colours, in both schemes', async ({ page }) => {
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme, forcedColors: 'active' })
      const written = new Set<string>()
      for (const project of [slug, large]) {
        await openDashboard(page, project)
        const { words, odd, meter } = await page.evaluate(() => {
          const probe = document.body.appendChild(document.createElement('span'))
          probe.style.forcedColorAdjust = 'none'
          const system = ['CanvasText', 'LinkText'].map((name) => {
            probe.style.color = name
            return getComputedStyle(probe).color
          })
          probe.remove()
          const written = Array.from(document.querySelectorAll<HTMLElement>('.qp-chart *')).filter(element => element instanceof HTMLElement
            && element.closest('[role="tooltip"], .sr-only') === null
            && Array.from(element.childNodes).some(node => node.nodeType === Node.TEXT_NODE && node.textContent!.trim() !== '')
            && getComputedStyle(element).visibility !== 'hidden')
          const meter = document.querySelector('section [role="img"].rounded-full')
          return {
            words: written.map(element => element.closest('.qp-run-total, .qp-dirow-val, .qp-dirow-axis')?.classList[0] ?? 'other'),
            odd: written.filter(element => !system.includes(getComputedStyle(element).color)).map(element => `${element.textContent!.trim()}: ${getComputedStyle(element).color}`),
            meter: meter === null ? 'none' : getComputedStyle(meter).borderTopColor === system[0] ? 'system' : getComputedStyle(meter).borderTopColor,
          }
        })
        expect(odd, `${project} in ${colorScheme}`).toEqual([])
        expect(meter, `the meter of ${project} in ${colorScheme}`).toBe('system')
        words.forEach(word => written.add(word))
      }
      expect([...written]).toEqual(expect.arrayContaining(['qp-run-total', 'qp-dirow-val', 'qp-dirow-axis']))
    }
  })

  test('paints the four judgements of a bar each its own way', async ({ page }) => {
    await openDashboard(page, large)
    const paints = await page.locator('[data-folder]').first().locator('.qp-state-bar > .qp-sw').evaluateAll(found => found.map((piece) => {
      const { backgroundImage, backgroundColor } = getComputedStyle(piece)
      return `${backgroundImage} ${backgroundColor}`
    }))
    expect(paints).toHaveLength(4)
    expect(new Set(paints).size).toBe(4)
  })

  test('tells the four judgements of the map apart by their edges', async ({ page }) => {
    await openDashboard(page)
    const edges = await page.locator('[data-map] .qp-pill').evaluateAll(found => found.map((pill) => {
      const { borderTopStyle, borderTopWidth, borderTopColor, textDecorationLine } = getComputedStyle(pill)
      const judgement = [...pill.classList].find(name => name.startsWith('qp-pill-'))!
      return [judgement, `${borderTopStyle} ${borderTopWidth} ${borderTopColor} ${textDecorationLine}`] as const
    }))
    const byJudgement = new Map(edges)
    expect(byJudgement.size).toBe(4)
    expect(new Set(byJudgement.values()).size).toBe(4)
  })
})

test('draws its parts on a cold load, with no error from the page', async ({ page }) => {
  const failures: string[] = []
  page.on('pageerror', error => failures.push(`pageerror: ${error.message}`))
  page.on('console', (message) => {
    if (message.type() === 'error') {
      failures.push(`console: ${message.text()}`)
    }
  })

  await openDashboard(page)
  await expect(page.locator('[data-map] .qp-pill').first()).toBeVisible()
  await expect(page.locator('.qp-run-new').first()).toBeVisible()

  expect(failures).toEqual([])
})
