import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { createHash } from 'node:crypto'
import { changedResult, decide, expect, freshSlug, githubJob, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { markRunAsCI } from './stack'

// A project's dashboard: what each figure counts is the list it opens, the graphs swap between the chart and the
// table, a tooltip shows on hover and goes on escape, the tiles stack on a phone, and the charts' own chunk is
// drawn on a cold load. One project of two results and three decisions (true, false and not exploitable) serves them all.

let admin: APIRequestContext
let slug: string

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
})

test.afterAll(async () => {
  await admin.dispose()
})

const openGraph = (page: Page) => page.getByRole('region', { name: 'Open findings by judgement, per profile', exact: true })
const shown = (page: Page) => page.locator('p[aria-live="polite"]')

async function openDashboard(page: Page, project = slug) {
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}`)
  await expect(openGraph(page).getByRole('figure')).toBeVisible()
  // The tiles read the project's own answer, which can come after a graph's: until 300 ms have passed they say nothing of it.
  await expect(page.locator('[data-tile] .text-2xl')).toHaveCount(5)
  await expectSettled(page)
}

/**
 * Every card has left its loading state: no chart's status line or skeleton is left (a card draws its skeleton
 * only after 300 ms, and its status line, empty until then, from its first frame). The cards read their data one
 * by one, so the first chart on the page being drawn says nothing of the last.
 */
function expectSettled(page: Page) {
  return expect(page.locator('section > p[role="status"], [data-slot="skeleton"], .qp-skeleton')).toHaveCount(0)
}

/** The number a tile or a table cell says, as the list it opens says how many it shows. */
async function expectListOf(page: Page, link: Locator, number: number) {
  await link.click()
  await expect(page.getByRole('searchbox', { name: 'Filter' })).toBeVisible()
  await expect(shown(page)).toHaveText(new RegExp(`^${number} of \\d+$`))
}

test('lists as many findings as each figure counts, from the tiles and from every cell of the table', async ({ page }) => {
  const read = await (await admin.get(`/v1/projects/${slug}`)).json() as { summary: { open: { total: number }, noDecisionAfter14Days: { count: number, of: number } } }
  const { open, noDecisionAfter14Days: stale } = read.summary
  expect(open.total).toBeGreaterThan(0)
  expect(stale.count).toBe(0)
  await openDashboard(page)

  // The Open tile says the summary's number, and opens a list of as many findings.
  const openTile = page.getByRole('link', { name: new RegExp(`^Open: ${open.total}, `) })
  await expect(openTile).toBeVisible()
  await expectListOf(page, openTile, open.total)

  // Nothing of the suite's data can be 14 days old: the tile reads `0 of <m>`, and a count of nothing is text that opens no list.
  // The server's own test holds a count above 0.
  await page.goto(`/projects/${slug}`)
  const staleTile = page.locator('[data-tile]', { hasText: 'No decision after 14 days' })
  await expect(staleTile).toHaveText(new RegExp(`^No decision after 14 days\\s+0\\s+${stale.of === 0 ? 'none' : `of ${stale.of}`} shown 14 days or more$`))
  await expect(staleTile).not.toHaveAttribute('href')
  await expect(page.getByRole('link', { name: /^No decision after 14 days/ })).toHaveCount(0)

  // Every cell of the table: a count of something is a link to a list of as many, a count of nothing is plain text.
  await page.goto(`/projects/${slug}`)
  await openGraph(page).locator('[data-slot="toggle-group-item"]', { hasText: 'Table' }).click()
  const rows = await openGraph(page).getByRole('table').locator('tbody tr').all()
  const linked: Array<{ column: number, href: string, number: number }> = []
  let plain = 0
  for (const row of rows) {
    const cells = await row.locator('td').all()
    for (let column = 1; column < cells.length; column += 1) {
      const cell = cells[column]!
      const link = cell.getByRole('link')
      if (await link.count() === 0) {
        await expect(cell).toHaveText('0')
        plain += 1
      } else {
        linked.push({ column, href: (await link.getAttribute('href'))!, number: Number((await link.textContent())!.replaceAll(',', '')) })
      }
    }
  }
  expect(plain, 'a count of nothing is no link').toBeGreaterThan(0)
  // Columns: profile, open, undecided, true, not exploitable, false, unreviewed.
  for (const column of [1, 2, 3, 4, 5]) {
    expect(linked.some(cell => cell.column === column), `a linked cell in column ${column}`).toBe(true)
  }
  for (const { href, number } of linked) {
    await page.goto(href)
    await expect(shown(page)).toHaveText(new RegExp(`^${number} of \\d+$`))
  }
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
  await expect(change).toHaveText('Change pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap')

  // The line is one link to the run, which the keyboard follows.
  const link = change.locator('a')
  await expect(link).toHaveAttribute('href', `/projects/${project}/runs/2`)
  await link.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/projects/${project}/runs/2$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Run #2')
})

test('says how far the labels are from what people judged and answered blind, and leads to the page where they do', async ({ page }) => {
  const project = freshSlug('dash-labels')
  await newProject(admin, project)
  expect((await upload(admin, project, resultFile('all-profiles'))).status()).toBe(201)
  const labels = page.getByRole('region', { name: 'Labels', exact: true })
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
    '2 findings labelled true, 1 false. 1 of the 3 labels is blind.',
    '2 of the 150 to 170 true labels a measurement of the panel needs.',
    'No two people answered the same finding blind with true or false yet.',
  ])
})

test('swaps a graph between its chart and its table, and back', async ({ page }) => {
  await openDashboard(page)
  const graph = openGraph(page)

  await expect(graph.getByRole('table')).toHaveCount(0)
  await graph.locator('[data-slot="toggle-group-item"]', { hasText: 'Table' }).click()
  await expect(graph.getByRole('table')).toBeVisible()
  await expect(graph.getByRole('figure')).toHaveCount(0)

  await graph.locator('[data-slot="toggle-group-item"]', { hasText: 'Chart' }).click()
  await expect(graph.getByRole('figure')).toBeVisible()
  await expect(graph.getByRole('table')).toHaveCount(0)
})

test('shows a tooltip on hovering a segment, and hides it on escape', async ({ page }) => {
  await openDashboard(page)

  await openGraph(page).locator('.qp-mark').first().hover()
  const tip = page.getByRole('tooltip').filter({ hasText: / of \d+ open$/ })
  await expect(tip).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(tip).toBeHidden()
})

/** The labels an axis draws, as boxes, by plot: none of a plot's drawn labels may overlap another. */
async function expectLabelsApart(page: Page, width: number) {
  const plots = await page.locator('[role="figure"]').evaluateAll(figures => figures.map(figure => Array.from(figure.querySelectorAll('.qp-label'))
    .filter(label => getComputedStyle(label).display !== 'none')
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
      const weeks = page.getByRole('region', { name: 'Time to a first judgement, by week', exact: true }).locator('.qp-label')
      const shownWeeks = await weeks.evaluateAll(labels => labels.filter(label => getComputedStyle(label).display !== 'none').map(label => label.textContent))
      expect(shownWeeks.at(0), `the first week at ${width} px`).toBe(await weeks.first().textContent())
      expect(shownWeeks.at(-1), `the last week at ${width} px`).toBe(await weeks.last().textContent())
    }).toPass({ timeout: 10_000 })
  }
})

test('sets the figures of one row of tiles on one baseline, whether a label wraps or not', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await openDashboard(page)

  const tops = await page.locator('[data-tile]').evaluateAll(tiles => tiles.map(tile => ({
    tile: tile.getBoundingClientRect().top,
    figure: tile.querySelector('.text-2xl')!.getBoundingClientRect().top,
    height: tile.getBoundingClientRect().height,
  })))
  expect(tops).toHaveLength(5)
  expect(new Set(tops.map(({ tile }) => Math.round(tile))).size, 'one row of tiles').toBe(1)
  expect(new Set(tops.map(({ figure }) => Math.round(figure))).size, 'one baseline for the figures').toBe(1)
  expect(new Set(tops.map(({ height }) => Math.round(height))).size, 'tiles of one height').toBe(1)
})

test.describe('at 375 pixels', () => {
  test.use({ viewport: { width: 375, height: 800 } })

  test('keeps the parent crumb, folds the ones before it behind an ellipsis a finger can hit, and lists them there', async ({ page }) => {
    await openDashboard(page)
    const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' })

    await expect(crumbs.getByRole('link', { name: 'Overview', exact: true })).toBeHidden()
    await expect(crumbs.getByRole('link', { name: slug, exact: true })).toBeVisible()
    await expect(crumbs.locator('[data-slot="breadcrumb-page"]')).toHaveText('Dashboard')
    const ellipsis = crumbs.getByRole('button', { name: 'Earlier pages', exact: true })
    const box = (await ellipsis.boundingBox())!
    expect(box.width).toBeGreaterThanOrEqual(24)
    expect(box.height).toBeGreaterThanOrEqual(24)

    await ellipsis.click()
    await expect(page.getByRole('menuitem')).toHaveText(['Overview'])
    await page.getByRole('menuitem', { name: 'Overview', exact: true }).click()
    await expect(page).toHaveURL(/\/$/)
  })

  test('stacks the tiles and does not scroll sideways', async ({ page }) => {
    await openDashboard(page)

    const boxes = await page.locator('[data-tile]').evaluateAll(tiles => tiles.map((tile) => {
      const { x, y, width } = tile.getBoundingClientRect()
      return { x: Math.round(x), y: Math.round(y), width: Math.round(width) }
    }))
    expect(boxes).toHaveLength(5)
    expect(new Set(boxes.map(({ x }) => x)).size).toBe(1)
    expect(boxes.map(({ y }) => y)).toEqual([...boxes.map(({ y }) => y)].sort((a, b) => a - b))
    expect(new Set(boxes.map(({ y }) => y)).size).toBe(5)

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow).toBeLessThanOrEqual(0)
  })
})

test('draws the first graph on a cold load, with no error from the page, in every browser', async ({ page }) => {
  const failures: string[] = []
  page.on('pageerror', error => failures.push(`pageerror: ${error.message}`))
  page.on('console', (message) => {
    if (message.type() === 'error') {
      failures.push(`console: ${message.text()}`)
    }
  })

  await openDashboard(page)
  await expect(openGraph(page).locator('.qp-bar').first()).toBeVisible()

  expect(failures).toEqual([])
})
