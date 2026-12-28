import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { decide, expect, freshSlug, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { refuseRun, startStack } from './stack'

// The overview: its tiles say what the platform's summary says, each count of the open findings by project is
// as many findings as the project's queue lists at its link, and what needs attention lists a refused run, which
// a person opens. Two projects of results, a decision in one, and a third of quorum's hostile inputs whose run
// the platform refused when it was read serve them all. The overview counts every project of the shared server,
// so none of its figures is a number of this file's alone: each is read from the platform and compared.
//
// The figures are checked in Chromium alone (Decision 23): the others read the same page, and a run refused for the last of the three would
// be listed twice. A cold load of the page is drawn too, with a project of its own.

let admin: APIRequestContext
const projects: string[] = []
let hostile: string

const refusal = { code: 'result.invalid', title: 'The result does not match its schema.' }

const shown = (page: Page) => page.locator('p[aria-live="polite"]')
const graph = (page: Page) => page.getByRole('region', { name: 'Open findings by judgement, per project', exact: true })
const attention = (page: Page) => page.getByRole('region', { name: 'Needs attention', exact: true })
const grouped = (n: number) => n.toLocaleString('en')
// A tile's label, its figure and its line are three elements: the words between them are white space.
const said = (...parts: string[]) => new RegExp(`^${parts.join('\\s+')}$`)

async function openOverview(page: Page) {
  await signIn(page, people.admin.subject)
  await page.goto('/')
  await expect(graph(page).getByRole('figure')).toBeVisible()
}

test.describe('its figures', () => {
  test.skip(({ browserName }) => browserName !== 'chromium', 'the overview\'s figures are checked in Chromium')

  test.beforeAll(async ({ playwright }) => {
    admin = await signedIn(playwright, people.admin.subject)
    for (const [prefix, file] of [['overview-a', 'all-profiles'], ['overview-b', 'minimal']] as const) {
      const slug = freshSlug(prefix)
      await newProject(admin, slug)
      const stored = await upload(admin, slug, resultFile(file))
      expect(stored.status(), await stored.text()).toBe(201)
      projects.push(slug)
    }
    const [first] = await queueOf(admin, projects[0]!)
    await decide(admin, projects[0]!, first!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })

    hostile = freshSlug('overview-hostile')
    await newProject(admin, hostile)
    const stored = await upload(admin, hostile, resultFile('hostile'))
    expect(stored.status(), await stored.text()).toBe(201)
    refuseRun(hostile, 1, refusal)
  })

  test.afterAll(async () => {
    await admin?.dispose()
  })

  test('says in its tiles the figures of the platform\'s summary, and opens the findings of every project from the first and the third', async ({ page }) => {
    const read = await (await admin.get('/v1/stats/summary')).json() as {
      projects: number
      open: { count: number }
      undecided: { count: number }
      suppressed: number
      judgedLast7Days: number
      noDecisionAfter14Days: { count: number, of: number }
      runsLast7Days: { count: number }
    }
    expect(read.runsLast7Days.count, 'the uploads of this file were received this week').toBeGreaterThanOrEqual(3)
    await openOverview(page)
    const tiles = page.locator('[data-tile]')

    await expect(tiles).toHaveCount(4)
    // A tile opens the findings only while its count is above nothing: at nothing it is text, with no link and no words of one.
    // The open count holds the suppressed findings, and says how many they are when there are any: the dashboard's words.
    const ofOpen = `of ${grouped(read.open.count)} open ${read.open.count === 1 ? 'finding' : 'findings'}${read.suppressed > 0 ? ` · ${grouped(read.suppressed)} suppressed` : ''}`
    await expect(tiles.nth(0)).toHaveText(read.undecided.count > 0
      ? said('Undecided', grouped(read.undecided.count), ofOpen, 'Open the findings')
      : said('Undecided', grouped(read.undecided.count), ofOpen))
    await expect(tiles.nth(1)).toHaveText(said('Judged, last 7 days', grouped(read.judgedLast7Days), '.+'))
    await expect(tiles.nth(2)).toHaveText(new RegExp(`^No decision after 14 days\\s+${grouped(read.noDecisionAfter14Days.count)}\\s+${read.noDecisionAfter14Days.of === 0 ? 'none' : `of ${grouped(read.noDecisionAfter14Days.of)}`} shown 14 days or more${read.noDecisionAfter14Days.count > 0 ? '\\s+Open the findings' : ''}$`))
    await expect(tiles.nth(3)).toHaveText(new RegExp(`^Runs, last 7 days\\s+${grouped(read.runsLast7Days.count)}(\\s+.+)?$`))
    await expect(page.locator('header p').first()).toHaveText(new RegExp(`^${read.projects} projects? · as of \\d{2}:\\d{2}$`))

    // The undecided and the stale tiles open the findings of every project, filtered as they count.
    if (read.undecided.count > 0) {
      await expect(tiles.nth(0)).toHaveAttribute('href', '/findings?q=status:open+judgement:undecided')
      await expect(tiles.nth(0).getByText('Open the findings')).toHaveCount(1)
    } else {
      await expect(tiles.nth(0)).not.toHaveAttribute('href')
    }
    if (read.noDecisionAfter14Days.count > 0) {
      await expect(tiles.nth(2)).toHaveAttribute('href', '/findings?q=status:open+judgement:undecided+age:14-')
    } else {
      await expect(tiles.nth(2)).not.toHaveAttribute('href')
    }
  })

  test('lists as many findings as each count of the open findings by project says, in the table of the graph', async ({ page }) => {
    await openOverview(page)
    await graph(page).locator('[data-slot="toggle-group-item"]', { hasText: 'Table' }).click()
    const table = graph(page).getByRole('table')
    await expect(table.getByRole('columnheader').first()).toHaveText('Project')

    const linked: Array<{ slug: string, column: number, href: string, number: number }> = []
    for (const slug of projects) {
      const row = table.locator('tbody tr', { has: page.getByRole('link', { name: slug, exact: true }) })
      await expect(row).toHaveCount(1)
      // The project's name opens its dashboard.
      await expect(row.getByRole('link', { name: slug, exact: true })).toHaveAttribute('href', `/projects/${slug}`)
      const cells = await row.locator('td').all()
      for (let column = 1; column < cells.length; column += 1) {
        const link = cells[column]!.getByRole('link')
        if (await link.count() > 0) {
          linked.push({ slug, column, href: (await link.getAttribute('href'))!, number: Number((await link.textContent())!.replaceAll(',', '')) })
        }
      }
    }
    // Columns: project, open, undecided, true, not exploitable, false, unreviewed.
    expect(linked.filter(cell => cell.column === 1).map(cell => cell.slug).toSorted()).toEqual(projects.toSorted())
    for (const { slug, href, number } of linked) {
      expect(href, 'a count opens its own project\'s queue').toContain(`/projects/${slug}/findings`)
      await page.goto(href)
      await expect(shown(page)).toHaveText(new RegExp(`^${number} of \\d+$`))
    }
  })

  test('lists a run refused when it was read, as text that opens the run', async ({ page }) => {
    await openOverview(page)
    const line = attention(page).locator('li', { hasText: `Run #1 of ${hostile} was refused when read: ${refusal.title}` })

    await expect(line).toHaveCount(1)
    await line.getByRole('link', { name: 'Open run #1', exact: true }).click()

    await expect(page).toHaveURL(new RegExp(`/projects/${hostile}/runs/1$`))
    await expect(page.getByRole('heading', { name: 'Run #1', exact: true })).toBeVisible()
    await expect(page.getByRole('alert').filter({ hasText: `Run #1 · refused when read: ${refusal.title}` })).toBeVisible()
  })
})

// The shell's list of projects is read again when a person moves on, so a result uploaded in the app is in the overview the
// next time it is opened, with no reload of the page. It needs a platform of its own, whose projects have no run: the
// shared server's other projects hold runs, and the overview would then never say none.
test.describe('after an upload made in the app', () => {
  test.skip(({ browserName }) => browserName !== 'chromium', 'the overview\'s figures are checked in Chromium')
  let stack: Stack
  let slug: string

  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
    const own = await signedIn(playwright, people.admin.subject, stack.appURL)
    slug = freshSlug('overview-uploaded')
    await newProject(own, slug)
    await own.dispose()
  })

  test.afterAll(async () => {
    await stack?.stop()
  })

  test('holds figures in its tiles, not dashes, once a result was uploaded', async ({ page }) => {
    await signIn(page, people.admin.subject, stack.appURL)
    await page.goto(`${stack.appURL}/`)
    await expect(page.getByText('No run yet in any project.').first()).toBeVisible()

    // The app is moved through its own links, so that the page is never loaded again.
    await page.getByRole('link', { name: slug, exact: true }).first().click()
    const nav = page.getByRole('navigation', { name: 'Main' })
    await nav.getByRole('link', { name: 'Upload' }).click()
    await expect(page.getByRole('heading', { name: 'Upload a result' })).toBeVisible()
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(resultFile('minimal'))
    await expect(page.getByRole('main').getByRole('status')).toContainText(`Stored run #1 of ${slug}`)

    await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()
    const tiles = page.locator('[data-tile]')

    await expect(tiles).toHaveCount(4)
    await expect(page.getByText('No run yet in any project.')).toHaveCount(0)
    await expect(tiles.nth(3)).toHaveText(/^Runs, last 7 days\s+1(\s+(?:\S.*|[\t\v\f \xA0\u1680\u2000-\u200A\u202F\u205F\u3000\uFEFF]))?$/)
    await expect(tiles.filter({ hasText: '—' })).toHaveCount(0)
  })
})

// The first run, in the local mode, on a platform no one has used: the admin signs in with the console's code, adds the
// first repository from the page, lands on its dashboard with the card of steps (the first one Done), and uploads a first
// result, which takes the card away. The overview names the one project at once.
test.describe('the first run, on a platform of its own, in the local mode', () => {
  test.skip(({ browserName }) => browserName !== 'chromium', 'the first run\'s steps are checked in Chromium')
  let stack: Stack

  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
  })

  test.afterAll(async () => {
    await stack?.stop()
  })

  test('guides the first project from an empty platform to its first read run', async ({ page }) => {
    const steps = page.getByRole('region', { name: 'Three steps to a first triage', exact: true })

    await page.goto(stack.appURL)
    await page.getByLabel('One-time code').fill(await stack.code())
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()

    // The three steps, the repository form in the first, and the foot's line.
    await expect(page.getByRole('heading', { name: 'Welcome to quorum-platform', level: 1 })).toBeVisible()
    await expect(steps.getByRole('heading', { level: 2 })).toHaveText(['Add a repository', 'Send a first result', 'Read and triage'])
    await expect(page.locator('p[data-first-run-foot]')).toHaveText('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: a one-time code on this machine')
    await expect(steps.getByText('Done')).toHaveCount(0)

    await steps.getByLabel('Repository').fill('https://code.example.com/acme/payments')
    await expect(steps.getByLabel('Name')).toHaveValue('payments')
    await expect(steps.getByLabel('Slug')).toHaveValue('acme-payments')
    await steps.getByRole('button', { name: 'Add the project', exact: true }).click()

    // The new project's dashboard, awaiting its first run, with the card on top and its first step Done.
    await expect(page).toHaveURL(`${stack.appURL}/projects/acme-payments`)
    await expect(page.getByRole('heading', { name: 'payments', level: 1 })).toBeVisible()
    await expect(steps).toBeVisible()
    await expect(page.getByText('Awaiting first run', { exact: true })).toHaveCount(0)
    await expect(steps.getByRole('link', { name: 'Upload a result' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Needs attention', exact: true })).toHaveCount(0)
    await expect(steps.locator('li').first()).toContainText('Done')
    await expect(steps.locator('li').nth(1)).not.toContainText('Done')
    await expect(page.getByRole('button', { name: 'payments' })).toBeVisible()

    // The overview, reached from the app's own link, names the one project: never `0 projects`.
    const nav = page.getByRole('navigation', { name: 'Main' })
    await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()
    await expect(page.locator('header p').first()).toHaveText(/^1 project · as of \d{2}:\d{2}$/)

    // A first result, uploaded from the project's own page, takes the card away once the dashboard reads the run.
    await page.getByRole('link', { name: 'payments', exact: true }).first().click()
    await nav.getByRole('link', { name: 'Upload' }).click()
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(resultFile('all-profiles'))
    await expect(page.getByRole('main').getByRole('status')).toContainText('Stored run #1 of payments')

    await nav.getByRole('link', { name: 'Dashboard' }).click()
    await expect(page.locator('[data-tile]').filter({ hasText: 'Last run' })).toContainText('#1')
    await expect(steps).toHaveCount(0)
  })
})

// A page loaded cold draws its first chart with no error from the page, in Chromium (Decision 23): the charts' chunk and what the pages
// share are fetched and run for the first time. The project it draws is this describe's own, so that no other spec's data is needed.
test.describe('on a cold load', () => {
  let own: APIRequestContext

  test.beforeAll(async ({ playwright }) => {
    own = await signedIn(playwright, people.admin.subject)
    const slug = freshSlug('overview-cold')
    await newProject(own, slug)
    const stored = await upload(own, slug, resultFile('minimal'))
    expect(stored.status(), await stored.text()).toBe(201)
  })

  test.afterAll(async () => {
    await own?.dispose()
  })

  test('draws the first graph, with no error from the page', async ({ page }) => {
    const failures: string[] = []
    page.on('pageerror', error => failures.push(`pageerror: ${error.message}`))
    page.on('console', (message) => {
      if (message.type() === 'error') {
        failures.push(`console: ${message.text()}`)
      }
    })

    await openOverview(page)
    await expect(graph(page).locator('.qp-bar').first()).toBeVisible()

    expect(failures).toEqual([])
  })
})
