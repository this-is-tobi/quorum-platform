import type { BrowserContext, Cookie, Locator, Page, PlaywrightWorkerArgs } from '@playwright/test'
import type { Stack } from './stack'
import type { View, Where } from './views'
import type { Density } from '~/composables/usePreferences'
import type { components } from '~/types/api'
import AxeBuilder from '@axe-core/playwright'
import { archiveProject, test as base, confirmProposal, decide, editedFinding, expect, freshSlug, githubJob, giveProjectRole, giveRole, newLargeProject, newProject, newSuppressedProject, newTeam, placeholders, queueOf, resultFile, runCFile, setReaderFontSize, settle, signedIn, signIn, trustBinding, upload } from './fixtures'
import { expectPalette, paletteNamed } from './palettes'
import { main, people } from './server'
import { markResolvedByRule, markRunAsCI, startStack } from './stack'
import { mainViews, membersAlone, projectsNoRun, signInLocal, switcherOf, viewNamed, welcome, welcomeViewer } from './views'

// WCAG 2.2 AA, checked by axe on every view of `views.ts` (every route, each page's empty and error states, every
// dialog and menu open once, every chart in its table view as well), in the light and the dark theme, each at
// standard and at more contrast, at 1,280 and at 375 pixels: eight tests a view (four for the bar's menu, which a
// narrow screen alone has), each titled with its view and its combination, so that a failure says where. In Chromium
// they all run. Firefox and WebKit run one a view, in the light theme at standard contrast at 1,280 pixels, the menu
// at 375 (tagged `@browsers`, Decision 23), as the engines draw a view alike but for what the three do differently.
// Beside the matrix, in Chromium: no focused element outside the window or hidden under the header or the bulk bar
// (2.4.11), no control under 24 by 24 pixels unless the criterion's spacing exception holds (2.5.8), every view at
// 320px (1.4.10), the sheets' edges and the judgements under forced colours, and nothing moving under reduced motion.
// The walks of the targets, of large letters and of 320 px read a view in both densities of the tables' rows, where
// the density lays it out otherwise.
//
// The views of the shared server are seeded once in each worker; the tests of a person share one sign-in, taken as a cookie,
// and each takes the display choices as the two the app keeps (Decision 32), so that none clicks a control it is not about,
// set before the app starts. A view that needs a platform of its own (the first run, one person's members, the local
// sign-in, a project no run reached) has one, started once for its eight tests.

const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']
const themes = ['light', 'dark'] as const
const contrasts = ['standard', 'more'] as const
const widths = [1280, 375] as const
type Theme = typeof themes[number]
type Contrast = typeof contrasts[number]
type Playwright = PlaywrightWorkerArgs['playwright']

interface Seed extends Where {
  appURL: string
  /** The people's sessions, by subject: the cookies, and when they signed in. The first view of a person fills theirs. */
  sessions: Record<string, { cookies: Cookie[], at: number }>
}

// A change of who can do what needs a sign-in from the last 10 minutes, and the views that ask for one draw another dialog without it:
// a session is shared for less than that, and a run of the whole suite takes longer.
const sharedFor = 8 * 60_000

/** Gives the page the person's session, which is begun when there is none or it is old. */
async function holdSession(page: Page, subject: string, seed: Seed) {
  const held = seed.sessions[subject]
  if (held !== undefined && Date.now() - held.at < sharedFor) {
    await page.context().addCookies(held.cookies)
    return
  }
  const at = Date.now()
  await signIn(page, subject, seed.appURL)
  seed.sessions[subject] = { at, cookies: await page.context().cookies(seed.appURL) }
}

/** What a viewport of the width is: the phone's is taller than it is wide. */
const viewportOf = (width: number) => ({ width, height: width <= 375 ? 800 : 720 })

/** The views there are at a width: all of them, but that a view drawn on a phone alone is left out of a wider window. */
const thereAt = (views: View[], width: number) => views.filter(view => view.onlyAt === undefined || width <= view.onlyAt)

/** Opens a view signed in as its person, and waits until it draws what it has. */
async function visit(page: Page, view: View, seed: Seed) {
  // A page that has opened another view still holds the routes and the scripts that one asked for.
  await page.unrouteAll({ behavior: 'ignoreErrors' })
  if (view.as !== null) {
    await holdSession(page, view.as, seed)
  }
  await view.before?.(page)
  await page.goto(`${seed.appURL}${view.path(seed)}`)
  await view.steps?.(page, seed)
  await expect(view.ready(page).first()).toBeVisible()
  // Each part and graph loads on its own, and the one `ready` names can be done before another: none is read while one still loads.
  await expect(page.locator(placeholders)).toHaveCount(0)
  // A dialog fades in over the page: the colours are read once it has.
  await settle(page, view.name)
}

/** Opens a view in the theme and contrast, kept as chosen, signed in as its person, and waits until it draws what it has. */
async function open(page: Page, view: View, seed: Seed, theme: Theme = 'light', contrast: Contrast = 'standard') {
  // What the controls keep (Decision 32), set before the app starts: the test is not about the controls.
  await page.addInitScript(([chosenTheme, chosenContrast]) => {
    localStorage.setItem('qp-theme', chosenTheme!)
    localStorage.setItem('qp-contrast', chosenContrast!)
  }, [theme, contrast])
  await visit(page, view, seed)
  await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
  await expect(page.locator('html')).toHaveAttribute('data-contrast', contrast)
}

/**
 * Opens each view in a page of its own, in a browser that keeps nothing of the views before it, and hands it to `check`.
 * A page keeps the routes and the scripts its view asked for (a refused clipboard), and its context the cookies and the
 * storage (the compact density, the project last visited): what a view shows would else depend on its place in the walk,
 * and on its quarter. `before` sets what a page takes before it opens its view.
 */
async function eachView(context: BrowserContext, views: View[], seed: Seed, check: (page: Page, view: View) => Promise<void>, width = 1280, before?: (page: Page) => Promise<void>) {
  for (const view of thereAt(views, width)) {
    const page = await context.newPage()
    try {
      await page.setViewportSize(viewportOf(width))
      await before?.(page)
      // A view signs in as its person or as none: the cookies of an earlier view would turn the sign-in page away.
      await context.clearCookies()
      await open(page, view, seed)
      await check(page, view)
      // The storage outlives the page: it is emptied, and what the app has still on its way writes nothing more.
      await page.evaluate(() => {
        Storage.prototype.setItem = () => {}
        localStorage.clear()
      })
    } finally {
      await page.close()
    }
  }
}

/** The views one test walks, and what its title says of them. */
interface Walk {
  named: string
  views: View[]
}

/** Every view in one walk. */
const inOne = (views: View[]): Walk[] => [{ named: '', views }]

/**
 * The views in four walks, dealt in turn: a walk of all the shared server's takes a minute, which one part of the suite
 * would pay in one piece (web/e2e/part.sh).
 */
const inQuarters = (views: View[]): Walk[] => [0, 1, 2, 3].map(quarter => ({ named: `, views ${quarter + 1} of 4`, views: views.filter((_, at) => at % 4 === quarter) }))

/**
 * Each button and link a person could use whose size or place fails 2.5.8: a control under 24 by 24 CSS pixels
 * passes only by the spacing exception, that a circle of 24 pixels centred on its box meets no other control and no
 * other undersized control's circle. One kind is left out, in every browser alike: a chart's mark (the criterion's
 * "equivalent" exception). A mark is as wide as the figure it draws (a piece of a bar of 1 finding among 400 is a few
 * pixels), and the link it holds is also a link of the card's Table view on the same page, which `showTables` opens
 * and which takes the 24 pixels. So the exception holds only for a mark inside a chart figure whose card offers that view.
 */
function undersized(page: Page) {
  return page.evaluate(() => {
    const offersTable = (control: HTMLElement) => control.matches('a.qp-mark')
      && control.closest('[role="figure"]') !== null
      && Array.from(control.closest('section')?.querySelectorAll('[data-slot="toggle-group-item"]') ?? []).some(item => item.textContent?.trim() === 'Table')
    // A modal dialog or menu takes the body's pointer events away while it is open.
    const modal = getComputedStyle(document.body).pointerEvents === 'none'
    const targets = Array.from(document.querySelectorAll<HTMLElement>('button, a[href], [role="button"], [role="link"], [role="combobox"], summary'))
      .filter(control => !control.matches(':disabled, [aria-disabled="true"]') && !offersTable(control))
      // What it covers takes no pointer either: it is no target until it closes, and it is measured on the view without it.
      .filter(control => !(modal && getComputedStyle(control).pointerEvents === 'none'))
      .map((control) => {
        const { left, top, width, height } = control.getBoundingClientRect()
        const name = (control.getAttribute('aria-label') ?? control.textContent ?? '').trim().replaceAll(/\s+/g, ' ')
        return { name: `${control.localName} ${JSON.stringify(name)}`, left, top, width, height, small: width < 24 || height < 24 }
      })
      // A control that takes no room is not on the page, and a clipped one of 1 pixel is for screen readers alone.
      .filter(({ width, height }) => width > 1 && height > 1)
    const centre = (box: { left: number, top: number, width: number, height: number }) => ({ x: box.left + box.width / 2, y: box.top + box.height / 2 })
    const circleMeets = (target: typeof targets[number], other: typeof targets[number]) => {
      const { x, y } = centre(target)
      if (other.small) {
        const { x: otherX, y: otherY } = centre(other)
        return Math.hypot(x - otherX, y - otherY) < 24
      }
      const nearestX = Math.min(Math.max(x, other.left), other.left + other.width)
      const nearestY = Math.min(Math.max(y, other.top), other.top + other.height)
      return Math.hypot(x - nearestX, y - nearestY) < 12
    }
    return targets
      .filter(target => target.small && targets.some(other => other !== target && circleMeets(target, other)))
      .map(({ name, width, height }) => `${name}: ${Math.round(width)} by ${Math.round(height)}`)
  })
}

/** Opens the Table view of every chart card of the page, the view that holds the links a chart's marks stand for. */
async function showTables(page: Page) {
  const switches = page.locator('[data-slot="toggle-group-item"]', { hasText: 'Table' })
  for (const toggle of await switches.all()) {
    await toggle.click()
  }
  await expect(page.getByRole('table').first()).toBeVisible()
}

/**
 * What a read finds on a view in its chart view and then in its table view, one result for each. A view with no chart
 * has one, and so has a view with a modal dialog over its charts: no switch under the dialog takes a click, and the page
 * it covers is read in both its views as a view of its own. It leaves the page in the Table view: the tables hold the
 * links a chart's marks stand for.
 */
async function inBothViews<T>(page: Page, read: () => Promise<T>): Promise<T[]> {
  const found = [await readFromTheTop(page, read)]
  const charts = await page.locator('[role="figure"]').count()
  // A modal dialog hides what it covers from a screen reader, which is how a chart under one is told.
  const covered = await page.locator('[data-aria-hidden] [role="figure"]').count()
  if (charts > 0 && covered === 0) {
    await showTables(page)
    found.push(await readFromTheTop(page, read))
  }
  return found
}

/**
 * Reads the page from its top. A click on a switch scrolls the page to the switch, and what axe's target-size rule then
 * finds "partially obscured" depends on where the page happens to be scrolled: it failed a row of the first page once, in
 * a run that no later run reproduced.
 */
async function readFromTheTop<T>(page: Page, read: () => Promise<T>): Promise<T> {
  await page.evaluate(() => window.scrollTo(0, 0))
  return read()
}

/** The density the page's rows are drawn in, told by the root element's attribute (usePreferences). */
const densityOf = (page: Page) => page.evaluate((): Density => document.documentElement.dataset.density === 'compact' ? 'compact' : 'comfortable')

/**
 * Draws the rows of an open page in a density, as a person's choice does (the comfortable one is no attribute), and says
 * whether that moves or resizes anything: where it does not, the page is laid out the same in both and reads the same.
 * The page itself is asked, not a list of the views with rows, which would go stale.
 */
async function drawRows(page: Page, density: Density) {
  const moved = await page.evaluate((chosen) => {
    const boxes = () => Array.from(document.querySelectorAll('*'), (element) => {
      const { x, y, width, height } = element.getBoundingClientRect()
      return `${x} ${y} ${width} ${height}`
    }).join()
    const before = boxes()
    if (chosen === 'compact') {
      document.documentElement.dataset.density = chosen
    } else {
      delete document.documentElement.dataset.density
    }
    // A box that eases to its new size has not moved yet: its transition says that it will.
    return boxes() !== before || document.getAnimations().some(animation => animation instanceof CSSTransition)
  }, density)
  if (moved) {
    await settle(page, `the ${density} rows`)
  }
  return moved
}

/**
 * What a read finds in the density the page is drawn in, and then in the other where that lays it out otherwise, each
 * finding named with its density: a row is 44 px high or 32, and a control can meet its neighbour, or a row cover its
 * words, in one of the two alone. The view is not opened a second time, and the page is left in the second density.
 */
async function inBothDensities(page: Page, read: () => Promise<string[]>) {
  const drawn = await densityOf(page)
  const other: Density = drawn === 'compact' ? 'comfortable' : 'compact'
  const found = (await read()).map(finding => `${drawn} rows: ${finding}`)
  if (!await drawRows(page, other)) {
    return found
  }
  return [...found, ...(await read()).map(finding => `${other} rows: ${finding}`)]
}

/** What a view's buttons and links measure under 24 by 24 and have no room around them, in its chart view and then in its table view, in both densities. */
async function undersizedInBothViews(page: Page) {
  return (await inBothViews(page, () => inBothDensities(page, () => undersized(page)))).flat()
}

/** What axe finds wrong on the view as it is drawn now, after it has read something: a page it could not read passes nothing. */
async function axeProblems(page: Page, name: string) {
  const { violations, passes } = await new AxeBuilder({ page }).withTags(tags).analyze()
  expect(passes.length, name).toBeGreaterThan(0)
  return violations.map(({ id, help, nodes }) => `${id}: ${help}\n${nodes.map(node => `  ${node.target.join(' ')}: ${node.failureSummary}`).join('\n')}`)
}

// Playwright's Firefox crashes its content process inside axe's `analyze()` ("Page crashed") on the views that draw a
// finding, on the three that draw a run that was read (`run`, `run-public` and `run-ci`), and on the project's settings page,
// the platform page and the audit log, at every theme and contrast. Scanned alone 30 times, `run` crashed 14 times and
// `run-public` 7, `run-ci` crashed on the first run of CI's matrix, while `run-stored`, `run-refused` and `runs` never
// did. Scanned alone 10 times each, `platform-triage` and `project-settings-viewer` crashed 10 times, `settings-ci-off`
// 6, `settings-ci` and `settings-rules` 4, `platform-triage-failed` 2, `project-settings` and `settings-ci-viewer` once,
// and `settings-ci-add`, `settings-ci-add-refused`, `settings-ci-remove`, `project-settings-archived`, the members'
// views and, then, `platform-failed` never did; the same two views `settings-rules` and `platform-triage` crashed 18 times in 20
// the first time and 23 in 40 the next. It is the scan and not the page: the two views opened and
// settled with no axe 40 times never crashed. And it is no rule that was found: with all 70 rules of the tags
// disabled neither crashed in 40, but with each half of them disabled (35) or each quarter (17 or 18) 15 to 19 of 40 still did.
// The cause is not known. `platform` waits on the same card of the days as `platform-triage` and crashed 0 times in 10 here where
// `platform-triage` crashed 10 in 10, and the two differ by a refused, focused field alone, but `platform` crashed on the
// first CI run of pull request #21, as `run-ci` did on CI's first run, so the rule holds the platform page's every view;
// `platform-failed` never crashed in 10 until the page drew the same card under the failure of its choices, and then
// crashed 7 times in 10; `audit-log` never crashed in 10, then crashed 19 times in the next 30, `audit-log-empty` 5 in 10 and
// `audit-log-no-match` 4, while `audit-log-broken` never did in 30, so the rule holds that page's every view
// too; `blind-label` crashed 2 times in 10 and `blind-label-revealed` once, which draw the cited code as a finding does, and `blind-label-empty`
// and `blind-label-viewer`, which draw none, never did (`blind-label-changing` draws the code of the second and is held with it); `export-dialog-nothing` crashed 10 times in 10, and never in 20 with no axe, while
// `export-dialog` never did in 10; and the databases of the bisection were not emptied between its invocations, so that its counts do not say that the amount of work the scan does is what crashes Firefox. Chromium scans every view in every combination
// and WebKit once. `project-upload`, scanned alone on emptied databases, crashed 3 times in 40 with the pages' new look
// finished and 2 times in 90 just before; its viewer's and its archived project's views are not held, which have not crashed.
// Lift this once a Playwright release passes 50 repeats in a row of each, on a database emptied before
// each. The rule is the view's name, so a view that a later task adds to the same pages is covered; the list of
// findings is no such view, and the page that finds no finding draws none.
function crashesFirefox(view: View) {
  return (/^finding(?:-|$)/.test(view.name) && view.name !== 'finding-not-found')
    || ['project-upload', 'run', 'run-public', 'run-ci', 'blind-label', 'blind-label-revealed', 'blind-label-changing', 'export-dialog-nothing'].includes(view.name)
    || /^(?:project-settings|settings-)/.test(view.name)
    || /^(?:platform|audit-log)(?:-|$)/.test(view.name)
}

/** What the views of the shared server open. */
interface SharedServer {
  shared: Seed
  /** A project of a long queue, for the focus's checks. */
  longQueue: string
}

/** Seeds the shared server with a project of each state the views open. */
async function seedSharedServer(playwright: Playwright): Promise<SharedServer> {
  const admin = await signedIn(playwright, people.admin.subject)
  // The viewer reads the projects and a project's settings without the admin's controls.
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
  // The triager is told which role opens the members page.
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  const project = freshSlug('a11y')
  await newProject(admin, project)
  for (const name of ['all-profiles', 'public-view']) {
    const stored = await upload(admin, project, resultFile(name))
    expect(stored.status(), await stored.text()).toBe(201)
  }
  // A run of a release the platform does not hold, which it stores and does not read: run 3, for the views of a run stored and not read.
  const unread = await upload(admin, project, resultFile('newer'))
  expect(unread.status(), await unread.text()).toBe(202)
  const rows = await queueOf(admin, project)
  const finding = rows[0]!.number
  // The last finding of the queue, judged false and resolved: the card that offers Reopen, and a decisions list with two.
  const decided = rows.at(-1)!.number
  await decide(admin, project, decided, { axis: 'judgement', value: 'false', reason: 'wrong-claim', elapsedMs: 4000 })
  await decide(admin, project, decided, { axis: 'lifecycle', value: 'resolved', elapsedMs: 4000 })
  // The second finding of the queue, suppressed with a re-check on its row: the page that says so, which leaves the list, and the lines that count it.
  const suppressed = rows[1]!.number
  await decide(admin, project, suppressed, { axis: 'suppression', value: 'suppressed', recheck: 'row', elapsedMs: 4000 })
  // The second to last finding of the queue, resolved by the rule after three complete runs on main: the decisions' line that says so.
  const resolvedByRule = rows.at(-2)!.number
  markResolvedByRule(project, resolvedByRule, { after: 3, branch: 'main', absences: [{ run: 4, file: 'src/handler.ts' }, { run: 5, file: 'src/handler.ts' }, { run: 6, file: 'src/handler.ts' }] })
  // A project of its own for the public view, whose finding says once that the reasoning was withheld.
  const publicProject = freshSlug('a11y-public')
  await newProject(admin, publicProject)
  const publicUpload = await upload(admin, publicProject, resultFile('public-view'))
  expect(publicUpload.status(), await publicUpload.text()).toBe(201)
  const publicFinding = (await queueOf(admin, publicProject))[0]!.number
  const empty = freshSlug('a11y-empty')
  await newProject(admin, empty)
  const archived = freshSlug('a11y-archived')
  await newProject(admin, archived)
  // A team of two whose role changes nothing of what they do: its page lists a project whose role is a select, and an archived one's in words.
  const team = freshSlug('a11y-team')
  await newTeam(admin, { slug: team, name: 'Payments and refunds' }, [people.viewer.subject, people.triager.subject], { [project]: 'viewer', [archived]: 'viewer' })
  await archiveProject(admin, archived)
  // A project that trusts a CI job: the settings card with a binding, the job to copy and the dialogs.
  const ci = freshSlug('a11y-ci')
  await newProject(admin, ci)
  await trustBinding(admin, ci)
  // A project whose rule is on: the Rules card with its count in the field.
  const ruled = freshSlug('a11y-ruled')
  await newProject(admin, ruled)
  const turnedOn = await admin.put(`/v1/projects/${ruled}/rules`, { data: { resolveAfterRuns: 3 }, headers: { 'X-Quorum-Platform': '1' } })
  expect(turnedOn.status(), await turnedOn.text()).toBe(200)
  // A project whose first run a CI job of GitHub submitted: the run's line with its links, and the finding's link to its file.
  const ciRun = freshSlug('a11y-ci-run')
  await newProject(admin, ciRun)
  const submitted = await upload(admin, ciRun, resultFile('all-profiles'))
  expect(submitted.status(), await submitted.text()).toBe(201)
  markRunAsCI(ciRun, 1, githubJob)
  // A person with no role in the organization decides on one project and reads another: the queue across the two.
  await giveProjectRole(playwright, admin, project, people.outsider.subject, 'triager')
  await giveProjectRole(playwright, admin, ciRun, people.outsider.subject, 'viewer')
  const ciRunFinding = (await queueOf(admin, ciRun))[0]!.number
  const large = freshSlug('a11y-large')
  await newLargeProject(admin, large)
  const allSuppressed = freshSlug('a11y-suppressed')
  await newSuppressedProject(admin, allSuppressed)
  // A second run of it, a pull request's, which the dashboard's change line is of.
  const pullRequest = await upload(admin, ciRun, resultFile('minimal'))
  expect(pullRequest.status(), await pullRequest.text()).toBe(201)
  markRunAsCI(ciRun, 2, { ...githubJob, event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 })
  // A project whose newest finding an edit moved, proposed as the older one: the card of the two, with its two answers.
  const proposed = freshSlug('a11y-proposed')
  await newProject(admin, proposed)
  const proposedFinding = (await editedFinding(admin, proposed)).fresh
  // Another of them, whose proposal was confirmed: the newest finding is an alias, and its page says where it went.
  const merged = freshSlug('a11y-merged')
  await newProject(admin, merged)
  const mergedFinding = (await editedFinding(admin, merged)).fresh
  await confirmProposal(admin, merged, mergedFinding)
  // The long queue of the focus check: more rows than a screen holds, ten of which it selects.
  const longQueue = freshSlug('a11y-long')
  await newProject(admin, longQueue)
  const long = await upload(admin, longQueue, runCFile())
  expect(long.status(), await long.text()).toBe(201)
  await admin.dispose()
  const shared = { appURL: main.appURL, sessions: {}, project, finding, decided, suppressed, resolvedByRule, ruled, publicProject, publicFinding, empty, archived, large, allSuppressed, ci, ciRun, ciRunFinding, proposed, proposedFinding, merged, mergedFinding, team }
  return { shared, longQueue }
}

// Seeded once in each worker, by the first of its tests that asks for it: a part of the suite (web/e2e/part.sh) holds
// some of the shared server's tests, and only a part that holds one seeds.
const test = base.extend<object, { sharedServer: SharedServer }>({
  sharedServer: [async ({ playwright }, use) => {
    await use(await seedSharedServer(playwright))
  }, { scope: 'worker', timeout: 60_000 }],
})

/**
 * Eight tests a view, one for each combination of theme, contrast and width (four for a view of one width alone), each
 * titled with the view and the combination: the page is opened in the theme and the contrast, whose palette the page is
 * first held to wear (the colours axe judges are the ones asked for), and axe reads it, in its chart view and then in
 * its table view. The one at the light theme, standard contrast and 1,280 pixels, or the view's one width, is tagged
 * `@browsers`, so that Firefox and WebKit run it (Decision 23).
 */
function matrix(views: View[], seed: () => Seed) {
  for (const width of widths) {
    test.describe(`at ${width} px`, () => {
      test.use({ viewport: viewportOf(width), reducedMotion: 'reduce' })
      for (const view of thereAt(views, width)) {
        for (const theme of themes) {
          for (const contrast of contrasts) {
            const everywhere = width === (view.onlyAt ?? 1280) && theme === 'light' && contrast === 'standard'
            const which = `${view.name}, ${theme} theme, ${contrast} contrast, ${width} px`
            test(`finds no WCAG 2.2 AA violation on ${which}`, everywhere ? { tag: '@browsers' } : {}, async ({ page, browserName }) => {
              test.fixme(everywhere && browserName === 'firefox' && crashesFirefox(view), 'Playwright\'s Firefox crashes inside axe on a view that draws a finding, a claim to label, an empty export, a run, a project\'s upload form or settings, the platform page or the audit log')
              await open(page, view, seed(), theme, contrast)
              await expectPalette(page, paletteNamed(theme === 'dark', contrast === 'more'), which)
              await settle(page, which)

              expect((await inBothViews(page, () => axeProblems(page, which))).flat(), which).toEqual([])
            })
          }
        }
      }
    })
  }
}

test('the check of large letters sees a cut button, a popup past the window and a number broken in two', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 })
  // A page of its own, with each fault on it once, beside the one cut that is by design.
  await page.setContent(`
    <style>.truncate { display: block; width: 4em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap }</style>
    <button class="truncate">Approve every finding</button>
    <button data-project-switcher class="truncate">a-project-with-a-long-name</button>
    <div data-reka-popper-content-wrapper><div style="position: fixed; top: 700px; height: 200px">All projects</div></div>
    <p style="width: 2ch; overflow-wrap: anywhere">1,152</p>
  `)

  expect(await pushedOut(page)).toEqual(['cuts its words: button "Approve every finding"', 'past the window: div "All projects"', 'a number broken over two lines: 1,152, in p "1,152"'])
})

test.describe('the views of the shared server', () => {
  let shared: Seed
  let longQueue: string
  test.beforeEach(({ sharedServer }) => {
    ({ shared, longQueue } = sharedServer)
  })

  matrix(mainViews, () => shared)

  for (const width of widths) {
    for (const { named, views } of inQuarters(mainViews)) {
      test(`every control is at least 24 by 24 pixels, at ${width} px${named}`, async ({ page }) => {
        // It reads its views, in both their views, at one width: on a slower runner that can be more than the default time.
        test.slow()
        const small: Record<string, string[]> = {}
        await eachView(page.context(), views, shared, async (own, view) => {
          const found = await undersizedInBothViews(own)
          if (found.length > 0) {
            small[`${view.name}, ${width} px`] = found
          }
        }, width)

        expect(small).toEqual({})
      })
    }
  }

  holdsAtTwiceTheSize(inQuarters(mainViews), () => shared)
  holdsNarrow(inQuarters(mainViews), () => shared, { sheets: true })

  // What a phone with text twice the size lays out otherwise, where the usual grid left a name or a graph a letter's width.
  test.describe('on a phone with the reader\'s text twice the size', () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewportOf(375))
      await setReaderFontSize(page, 32)
    })

    test('gives the seats of an age the whole width, under its words and its figure on one line', async ({ page }) => {
      await open(page, viewNamed('dashboard-large'), shared)
      const row = page.getByRole('region', { name: 'How long they have waited' }).getByRole('listitem').first()
      const drawn = await row.evaluate((item) => {
        const [words, seats, figure] = Array.from(item.children, child => child.getBoundingClientRect())
        return { width: item.getBoundingClientRect().width, words: words!.toJSON() as DOMRect, seats: seats!.toJSON() as DOMRect, figure: figure!.toJSON() as DOMRect }
      })
      expect(Math.abs(drawn.words.y + drawn.words.height / 2 - (drawn.figure.y + drawn.figure.height / 2)), 'the words and the figure on one line').toBeLessThanOrEqual(2)
      expect(drawn.seats.y, 'the seats under them').toBeGreaterThanOrEqual(drawn.words.bottom - 1)
      expect(drawn.seats.width, 'the seats across the row').toBeGreaterThanOrEqual(drawn.width - 1)
    })

    test('gives a folder\'s name the whole width, its figure and its bar under it', async ({ page }) => {
      await open(page, viewNamed('dashboard-large'), shared)
      const drawn = await page.locator('li[data-folder]').first().evaluate((item) => {
        const style = getComputedStyle(item)
        const box = (part: string) => item.querySelector(part)!.getBoundingClientRect().toJSON() as DOMRect
        return { width: item.clientWidth - Number.parseFloat(style.paddingLeft) - Number.parseFloat(style.paddingRight), name: box('[data-name]'), figure: box('[data-waiting]'), bar: box('[data-bar]') }
      })
      expect(drawn.name.width, 'the name across the row').toBeGreaterThanOrEqual(drawn.width - 1)
      expect(drawn.figure.y, 'the figure under the name').toBeGreaterThanOrEqual(drawn.name.bottom - 1)
      expect(drawn.bar.y, 'the bar under the figure').toBeGreaterThanOrEqual(drawn.figure.bottom - 1)
    })

    test('stands an entry\'s number last, after its time, with its word', async ({ page }) => {
      await open(page, viewNamed('audit-log'), shared)
      const entry = page.locator('li[data-entry]').first()
      const number = entry.locator('[data-number]')
      const at = (await entry.locator('time').boundingBox())!
      expect((await number.boundingBox())!.y, 'the number under the time').toBeGreaterThanOrEqual(at.y + at.height - 1)
      expect((await number.locator('span').boundingBox())!.width, 'its word, seen').toBeGreaterThan(20)
      await expect(number).toHaveText(/^Entry [\d,]+$/)
    })
  })

  test('no focused element is out of sight: outside the window, under the header or under the bulk bar', async ({ page }) => {
    // Each page is walked with Tab forwards and with Shift+Tab back, which takes a press and a look for each stop.
    test.slow()
    await open(page, viewNamed('queue'), { ...shared, project: longQueue })
    await expect(page.locator('tbody tr').first()).toBeVisible()
    const boxes = page.getByRole('checkbox', { name: /^Select finding/ })
    for (let row = 0; row < 10; row += 1) {
      await boxes.nth(row).click()
    }
    await expect(page.getByRole('region', { name: 'Selected findings' })).toContainText('10 selected')
    await expectNoneHidden(page, 'Tab', 'the queue with ten rows selected', 25)
    await expectNoneHidden(page, 'Shift+Tab', 'the queue with ten rows selected, backwards', 25)

    await open(page, viewNamed('dashboard'), shared)
    await expectNoneHidden(page, 'Tab', 'the dashboard', 30)
    await expectNoneHidden(page, 'Shift+Tab', 'the dashboard, backwards', 30)
  })

  for (const width of [1360, 375]) {
    test(`the switcher's search field wears its whole focus ring inside the popup, at ${width} px`, { tag: '@browsers' }, async ({ page }) => {
      await page.setViewportSize(viewportOf(width))
      await open(page, viewNamed('project-switcher'), shared)
      const field = page.getByRole('combobox', { name: 'Search projects', exact: true })
      await expect(field).toBeFocused()
      const popup = page.locator('[data-slot="popover-content"]')
      await popup.evaluate(element => Promise.all(element.getAnimations({ subtree: true }).map(animation => animation.finished)))

      // What the ring leaves on each side inside what the popup clips to, which is its box within its border.
      const ring = await field.evaluate((element) => {
        const style = getComputedStyle(element)
        const reach = Number.parseFloat(style.outlineWidth) + Number.parseFloat(style.outlineOffset)
        const box = element.getBoundingClientRect()
        const around = element.closest('[data-slot="popover-content"]')!
        const clip = around.getBoundingClientRect()
        const inside = { top: clip.top + around.clientTop, left: clip.left + around.clientLeft }
        return {
          style: style.outlineStyle,
          reach,
          room: {
            top: box.top - reach - inside.top,
            left: box.left - reach - inside.left,
            right: inside.left + around.clientWidth - (box.right + reach),
            bottom: inside.top + around.clientHeight - (box.bottom + reach),
          },
        }
      })

      expect({ style: ring.style, reach: ring.reach }).toEqual({ style: 'solid', reach: 5 })
      for (const [side, room] of Object.entries(ring.room)) {
        expect(room, `the ring's room at the popup's ${side}`).toBeGreaterThanOrEqual(0)
      }
    })
  }

  test.describe('under forced colours', () => {
    test.use({ forcedColors: 'active' })

    test('a bar\'s judgements and a graph\'s files are told apart by their patterns under forced colours', async ({ page }) => {
      // The large project's largest folder holds a finding judged each way, and its bar all four judgements.
      await open(page, viewNamed('dashboard-large'), shared)
      const bar = page.locator('[data-folder]').first().locator('.qp-state-bar')
      const drawn = (judgement: string) => bar.locator(`.qp-sw-${judgement}`).evaluate(piece => getComputedStyle(piece).backgroundImage)

      expect(await drawn('undecided'), 'an undecided piece has no pattern').toBe('none')
      expect(await drawn('true')).toMatch(/^repeating-linear-gradient\(45deg/)
      expect(await drawn('false')).toMatch(/^repeating-linear-gradient\(-45deg/)
      expect(await drawn('not-exploitable')).toMatch(/^repeating-linear-gradient\(45deg.+repeating-linear-gradient\(-45deg/)

      // The files of the coverage graph, reviewed whole, in part and left: SVG marks, told apart by the system's two
      // colours and the shell's one pattern, as their legend's swatches are. No result the suite holds has a file of the
      // last two, so the runs' figures are the platform's with one of each added to each run.
      const withEveryKind = async (opened: Page) => {
        await opened.route('**/v1/stats/runs?*', async (route) => {
          const response = await route.fetch()
          const figures = await response.json() as { runs: Array<{ files: { part: number, unreviewed: number } }> }
          await route.fulfill({ response, json: { ...figures, runs: figures.runs.map(run => ({ ...run, files: { ...run.files, part: run.files.part + 1, unreviewed: run.files.unreviewed + 1 } })) } })
        })
      }
      await open(page, { ...viewNamed('runs'), before: withEveryKind }, shared)
      const system = await page.evaluate(() => {
        const probe = document.createElement('div')
        document.body.append(probe)
        const [canvas, text] = ['Canvas', 'CanvasText'].map((name) => {
          probe.style.backgroundColor = name
          return getComputedStyle(probe).backgroundColor
        }) as [string, string]
        probe.remove()
        return { canvas, text }
      })
      // Every fill of the elements found, and at least one of them.
      const fillsOf = (selector: string) => page.locator(selector).evaluateAll(marks => [...new Set(marks.map(mark => getComputedStyle(mark).fill))])
      expect(await fillsOf('rect.qp-m-whole'), 'a file reviewed whole').toEqual([system.text])
      expect(await fillsOf('rect.qp-m-left'), 'a file not reviewed').toEqual([system.canvas])
      expect(await fillsOf('rect.qp-m-part'), 'a file reviewed in part').toEqual([expect.stringMatching(/^url\("[^"]*#qp-tx-part"\)$/)])
      expect(await fillsOf('#qp-tx-part .qp-tx-line'), 'the stripes of the pattern').toEqual([system.text])
      expect(await fillsOf('#qp-tx-part .qp-tx-ground'), 'the ground of the pattern').toEqual([system.canvas])
      const swatch = page.getByRole('region', { name: 'Coverage of each run' }).locator('.qp-sw-part')
      expect(await swatch.evaluate(piece => getComputedStyle(piece).backgroundImage)).toMatch(/^repeating-linear-gradient\(135deg/)
    })

    // Forced colours take the judgements' colours away: their marks keep their shapes, and their pills an edge or a strike of their own.
    test('the four judgements differ from one another under forced colours: their marks and their pills', async ({ page }) => {
      await open(page, viewNamed('dashboard-large'), shared)
      const judgements = ['undecided', 'true', 'not-exploitable', 'false']
      await expect(page.locator('[data-key] svg.qp-glyph')).toHaveCount(judgements.length)
      // Each mark is drawn alone, at one place of one ground, so that two pictures differ only where the marks do.
      const pictures: string[] = []
      for (let at = 0; at < judgements.length; at += 1) {
        await page.evaluate((index) => {
          document.querySelector('#stage')?.remove()
          const stage = document.createElement('div')
          stage.id = 'stage'
          Object.assign(stage.style, { position: 'fixed', top: '0', left: '0', zIndex: '100', padding: '4px', backgroundColor: 'Canvas' })
          stage.append(document.querySelectorAll('[data-key] svg.qp-glyph')[index]!.cloneNode(true))
          document.body.append(stage)
        }, at)
        pictures.push((await page.locator('#stage').screenshot()).toString('base64'))
      }
      expect(new Set(pictures).size, 'the marks drawn differently').toBe(judgements.length)

      const pills = await page.evaluate(kinds => kinds.map((kind) => {
        const pill = document.createElement('span')
        pill.className = `qp-pill qp-pill-${kind}`
        pill.textContent = '12'
        document.body.append(pill)
        const style = getComputedStyle(pill)
        const drawn = [style.borderTopStyle, style.borderTopWidth, style.borderTopColor, style.textDecorationLine].join(' ')
        pill.remove()
        return drawn
      }), judgements)
      expect(new Set(pills).size, `the pills drawn differently: ${pills.join('; ')}`).toBe(judgements.length)
    })

    // Forced colours paint every background the canvas and every edge the text's colour, the transparent ones too: a state
    // told by a fill or by which pill has an edge is lost unless it names a system colour.
    test('a checkbox shows whether it is checked, and a pill whether it is chosen, under forced colours', async ({ page }) => {
      await open(page, viewNamed('queue'), shared)
      const system = await page.evaluate(() => {
        const probe = document.createElement('div')
        document.body.append(probe)
        const colours = ['Canvas', 'CanvasText', 'Highlight'].map((name) => {
          probe.style.backgroundColor = name
          return getComputedStyle(probe).backgroundColor
        })
        probe.remove()
        const [canvas, text, highlight] = colours as [string, string, string]
        return { canvas, text, highlight }
      })

      // A box that is checked says it with its mark, which forced colours draw in the text's colour as they do its edge.
      await page.getByRole('button', { name: 'More filters' }).click()
      const discarded = page.getByRole('checkbox', { name: 'Show discarded findings' })
      const mark = discarded.locator('svg')
      await expect(discarded, 'the edge of a box that is off').toHaveCSS('border-top-color', system.text)
      await expect(mark, 'the mark of a box that is off').toHaveCount(0)
      await discarded.click()
      await expect(discarded).toBeChecked()
      await expect(mark, 'the mark of a box that is on').toBeVisible()
      await expect(mark, 'the colour of the mark').toHaveCSS('color', system.text)

      // The outline of the focus, reached by the keyboard, stays one that shows.
      await discarded.focus()
      await page.keyboard.press('Shift+Tab')
      await page.keyboard.press('Tab')
      await expect(discarded).toBeFocused()
      await expect(discarded).toHaveCSS('outline-style', 'solid')
      await expect(discarded).toHaveCSS('outline-width', '3px')
      await expect(discarded).not.toHaveCSS('outline-color', system.canvas)
      // A box that cannot be pressed is dimmed, which forced colours leave.
      await discarded.evaluate(element => element.setAttribute('disabled', ''))
      await expect(discarded).toHaveCSS('opacity', '0.5')

      const toldApart = async (chosen: Locator, other: Locator, where: string) => {
        await expect(chosen, `${where}, the chosen pill's edge`).toHaveCSS('border-top-color', system.highlight)
        await expect(other, `${where}, another pill's edge`).toHaveCSS('border-top-color', system.canvas)
      }
      await open(page, viewNamed('dashboard'), shared)
      await toldApart(page.getByRole('button', { name: 'Chart', exact: true, pressed: true }).first(), page.getByRole('button', { name: 'Table', exact: true, pressed: false }).first(), 'a graph\'s switch')
      await open(page, viewNamed('projects'), shared)
      await toldApart(page.getByRole('tab', { selected: true }), page.getByRole('tab', { selected: false }), 'the projects\' tabs')
      await open(page, viewNamed('project-settings'), shared)
      const settings = page.getByRole('navigation', { name: 'Settings', exact: true })
      await toldApart(settings.getByRole('link', { name: 'Project', exact: true }), settings.getByRole('link', { name: 'Members', exact: true }), 'the settings\' links')
      const bar = page.getByRole('navigation', { name: 'Main', exact: true })
      await toldApart(bar.getByRole('link', { name: 'Settings', exact: true }), bar.getByRole('link', { name: 'Runs', exact: true }), 'the bar\'s pages')

      // A judgement's pills keep their edges, so the chosen one's is Highlight, and the outline stays the focus's alone.
      // The history's dots are told by their fill, so the finding is given a run that did not see it besides the one that did.
      const withTwoRuns = async (opened: Page) => {
        await opened.route(/\/v1\/projects\/[^/]+\/findings\/\d+(\?.*)?$/, async (route) => {
          const answer = await route.fetch()
          const finding = await answer.json() as components['schemas']['FindingPage']
          await route.fulfill({ response: answer, json: { ...finding, history: [{ run: 1, file: finding.file, state: 'found' }, { run: 2, file: finding.file, state: 'not-seen' }] } })
        })
      }
      await open(page, { ...viewNamed('finding'), before: withTwoRuns }, shared)
      const pill = (name: string) => page.locator('label', { has: page.getByRole('radio', { name, exact: true }) })
      await pill('False').click()
      await expect(pill('False'), 'the chosen judgement\'s edge').toHaveCSS('border-top-color', system.highlight)
      await expect(pill('True'), 'another judgement\'s edge').toHaveCSS('border-top-color', system.text)
      await expect(pill('False'), 'an outline that is not the focus\'s').toHaveCSS('outline-style', 'none')
      await expect(pill('False'), 'the chosen judgement\'s ground').toHaveCSS('background-color', system.canvas)
      await expect(pill('False').locator('svg'), 'the chosen judgement\'s mark').toHaveCSS('color', system.text)

      const dot = (words: RegExp) => page.locator('li', { hasText: words }).evaluate(line => getComputedStyle(line, '::before').backgroundColor)
      expect(await dot(/^\s*#1 found/), 'the dot of a run that found it').toBe(system.text)
      expect(await dot(/^\s*#2 not seen/), 'the dot of a run that did not').toBe(system.canvas)
    })
  })

  test.describe('under reduced motion', () => {
    test.use({ reducedMotion: 'reduce' })

    for (const { named, views } of inQuarters(mainViews)) {
      test(`nothing moves under reduced motion${named}`, async ({ page }) => {
        test.slow()
        await eachView(page.context(), views, shared, async (page, view) => {
          expect(await moving(page), view.name).toEqual({ animations: [], easing: [] })
        })
      })
    }
  })

  test('moves the focus into a dialog and back, and closes it on escape', async ({ page }) => {
    await open(page, viewNamed('queue'), shared)
    const trigger = page.getByRole('button', { name: /^Triage #/ }).first()

    // A dialog is named by its heading, takes the focus in, and gives it back to the button of the menu that opened it.
    for (const [item, title] of [['Mark false…', 'Why false?'], ['Mark not exploitable…', 'Why not exploitable?']] as const) {
      await trigger.click()
      await page.getByRole('menuitem', { name: item, exact: true }).click()
      const chooser = page.getByRole('dialog', { name: title, exact: true })
      await expect(chooser).toBeVisible()
      await expect(chooser).toHaveAccessibleName(title)
      await expectFocusIn(chooser)
      if (item === 'Mark false…') {
        // Its content is drawn again once a reason that asks for more is picked, and the name stays its heading's.
        await chooser.getByRole('radio', { name: /^Checked elsewhere/ }).click()
        await expect(chooser.getByText('Where is that code?')).toBeVisible()
        await expect(chooser).toHaveAccessibleName(title)
      }
      await page.keyboard.press('Escape')
      await expect(chooser).toBeHidden()
      await expect(trigger).toBeFocused()
    }
  })

  test('closes a dialog on a click outside it, and gives the focus back to the button of its menu', async ({ page }) => {
    await open(page, viewNamed('queue'), shared)
    const trigger = page.getByRole('button', { name: /^Triage #/ }).first()

    await trigger.click()
    await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
    await expect(page.getByRole('dialog', { name: 'Why false?', exact: true })).toBeVisible()
    await page.mouse.click(4, 4)

    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(trigger).toBeFocused()
  })

  test('puts the focus on the field of the days a decision holds that a refusal is about, which names the refusal as its description', async ({ page }) => {
    await open(page, viewNamed('platform-triage'), shared)
    const field = page.locator('#triage-suppression')

    await expect(field).toBeFocused()
    await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(field).toHaveAttribute('aria-describedby', /(^| )triage-suppression-error( |$)/)
    await expect(page.locator('#triage-suppression-error')).toHaveText('Each expiry is 1 to 3,650 days.')
    await expect(page.locator('#triage-not-exploitable')).not.toHaveAttribute('aria-invalid', /.*/)
  })

  test.describe('at 375 pixels', () => {
    test.use({ viewport: viewportOf(375) })

    test('the menu of the bar, at 375 px, which axe finds sound with every target 24 pixels, closes on Escape and on a choice', async ({ page }) => {
      await open(page, viewNamed('queue'), shared)
      // The brand shows its mark alone and keeps its name, and the switcher keeps the project's.
      await expect(page.getByRole('link', { name: 'quorum-platform', exact: true })).toBeVisible()
      await expect(switcherOf(page)).toHaveText(shared.project)
      await expect(page.getByRole('navigation', { name: 'Main' })).toBeHidden()

      const button = page.getByRole('button', { name: 'Menu', exact: true })
      await button.click()
      const menu = page.getByRole('dialog', { name: 'Menu', exact: true })
      await expect(menu.getByRole('link', { name: 'Runs', exact: true })).toBeVisible()
      await settle(page, 'the menu of the bar')

      expect(await undersized(page)).toEqual([])
      expect(await axeProblems(page, 'the menu of the bar')).toEqual([])

      await page.keyboard.press('Escape')
      await expect(menu).toBeHidden()
      await expect(button).toBeFocused()

      await button.click()
      await menu.getByRole('link', { name: 'Runs', exact: true }).click()
      await expect(page).toHaveURL(new RegExp(`/projects/${shared.project}/runs$`))
      await expect(menu).toBeHidden()
    })
  })
})

/**
 * Each view with the reader's own size at twice the usual, which the breakpoints follow: a window of 1,280 pixels then has
 * the room of one of 640 (WCAG 1.4.4), and a phone of 375 that of one of 188.
 */
function holdsAtTwiceTheSize(walks: Walk[], seed: () => Seed) {
  for (const width of [1280, 375]) {
    for (const { named, views } of walks) {
      test(`holds every view at ${width}px with the reader's text twice the size: nothing but code scrolls sideways, and nothing is cut or covered${named}`, async ({ page }) => {
        test.slow()
        const out: Record<string, string[]> = {}
        await eachView(page.context(), views, seed(), async (own, view) => {
          const found = await inBothDensities(own, () => pushedOut(own))
          if (found.length > 0) {
            out[view.name] = found
          }
        }, width, own => setReaderFontSize(own, 32))

        expect(out).toEqual({})
      })
    }
  }
}

/**
 * The sheets the page draws, and those that have no edge, which forced colours alone can tell: their fill is the page's.
 * A sheet inside a sheet, as an empty state in its card, has the edge of the one around it.
 */
function sheetEdges(page: Page) {
  return page.evaluate(() => {
    const probe = document.createElement('div')
    document.body.append(probe)
    probe.style.color = 'CanvasText'
    const text = getComputedStyle(probe).color
    probe.remove()
    const sheets = Array.from(document.querySelectorAll<HTMLElement>('.qp-sheet'))
      .filter(sheet => sheet.checkVisibility() && sheet.parentElement!.closest('.qp-sheet') === null)
    const without = sheets.flatMap((sheet) => {
      const style = getComputedStyle(sheet)
      const sides = ['top', 'right', 'bottom', 'left'].filter(side => style.getPropertyValue(`border-${side}-style`) === 'none'
        || Number.parseFloat(style.getPropertyValue(`border-${side}-width`)) === 0 || style.getPropertyValue(`border-${side}-color`) !== text)
      return sides.length === 0 ? [] : [`a sheet with no edge at its ${sides.join(', ')}: ${JSON.stringify(sheet.textContent!.trim().replaceAll(/\s+/g, ' ').slice(0, 40))}`]
    })
    return { sheets: sheets.length, without }
  })
}

/**
 * Each view at 320 px, the narrowest width the reflow criterion names (WCAG 1.4.10), in its chart view and then in its
 * table view; and, under forced colours, each sheet's edge. `sheets` holds that the views drew some.
 */
function holdsNarrow(walks: Walk[], seed: () => Seed, { sheets }: { sheets: boolean }) {
  for (const { named, views } of walks) {
    test(`holds every view at 320px: nothing but code scrolls sideways, and under forced colours every sheet has an edge${named}`, async ({ page }) => {
      test.slow()
      const out: Record<string, string[]> = {}
      let read = 0
      await eachView(page.context(), views, seed(), async (own, view) => {
        // A menu or a dialog open over the graphs is read in the chart view alone: a switch pressed beside it closes it, or
        // scrolls its trigger and it with it, and the page it covers is read in both its views as a view of its own.
        const open = await own.locator('[data-reka-popper-content-wrapper], [role="dialog"], [role="alertdialog"]').count()
        // The criterion excepts a data table: a chart's may scroll in its own box, which takes the focus so that the keyboard can.
        const read320 = () => inBothDensities(own, () => pushedOut(own, { butDataTables: true }))
        const found = open > 0 ? await read320() : [...new Set((await inBothViews(own, read320)).flat())]
        await own.emulateMedia({ forcedColors: 'active' })
        const edges = await sheetEdges(own)
        read += edges.sheets
        if (found.length + edges.without.length > 0) {
          out[view.name] = [...found, ...edges.without]
        }
      }, 320)

      expect(out).toEqual({})
      if (sheets) {
        expect(read, 'the sheets read').toBeGreaterThan(0)
      }
    })
  }
}

/** What moves after a view has loaded: an animation running or waiting, or an element that eases a transform for longer than a blink. */
function moving(page: Page) {
  return page.evaluate(async () => {
    // Under reduced motion a change of style is a transition of 0.01 ms, listed until the next frame: two frames end it.
    await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))
    const blink = 0.00002
    const seconds = (time: string) => time.endsWith('ms') ? Number.parseFloat(time) / 1000 : Number.parseFloat(time)
    const easing = Array.from(document.querySelectorAll('*')).flatMap((element) => {
      const style = getComputedStyle(element)
      const properties = style.transitionProperty.split(', ')
      const durations = style.transitionDuration.split(', ')
      return properties.filter((property, index) => ['all', 'transform', 'translate', 'scale', 'rotate'].includes(property) && seconds(durations[index % durations.length]!) > blink).map(property => `${element.localName} eases ${property}`)
    })
    return { animations: document.getAnimations().map(animation => animation instanceof CSSAnimation ? animation.animationName : animation instanceof CSSTransition ? animation.transitionProperty : animation.id), easing }
  })
}

/**
 * What scrolls sideways and is no block of code, the buttons whose words do not fit in them, the menus, popovers and dialogs
 * that reach past the window on any side, the numbers broken over two lines, and the captions of a half circle that lie
 * over its seats. A name cut short with an ellipsis is words cut, but the bar's project's: it is cut so by design at any
 * size of text, and says itself whole in its tooltip. `butDataTables` lets a chart's table that takes the focus scroll too.
 */
function pushedOut(page: Page, { butDataTables = false } = {}) {
  const scrolls = `pre, article[data-sheet] > ol${butDataTables ? ', [data-slot="table-container"][role="region"]' : ''}`
  return page.evaluate((mayScroll) => {
    const named = (element: Element) => `${element.localName} ${JSON.stringify((element.getAttribute('aria-label') ?? element.textContent ?? '').trim().replaceAll(/\s+/g, ' ').slice(0, 40))}`
    const found: string[] = []
    const past = document.documentElement.scrollWidth - document.documentElement.clientWidth
    if (past > 0) {
      found.push(`the page scrolls sideways by ${past}px`)
    }
    for (const element of Array.from(document.querySelectorAll('*'))) {
      const overflow = getComputedStyle(element).overflowX
      if ((overflow === 'auto' || overflow === 'scroll') && element.scrollWidth > element.clientWidth + 1 && element.closest(mayScroll) === null) {
        found.push(`scrolls sideways: ${named(element)}`)
      }
    }
    for (const button of Array.from(document.querySelectorAll('button, [role="button"], a[data-slot="button"]'))) {
      const box = button.getBoundingClientRect()
      const words = document.createTreeWalker(button, NodeFilter.SHOW_TEXT)
      for (let node = words.nextNode(); node !== null; node = words.nextNode()) {
        const holder = node.parentElement!
        // Words for a screen reader alone, and a box that is not drawn, hold nothing a person sees.
        const cutByDesign = button.matches('[data-project-switcher]') && getComputedStyle(holder.closest('.truncate') ?? holder).textOverflow === 'ellipsis'
        if (node.textContent!.trim() === '' || holder.closest('.sr-only') !== null || !holder.checkVisibility() || cutByDesign) {
          continue
        }
        const range = document.createRange()
        range.selectNodeContents(node)
        const spills = Array.from(range.getClientRects()).some(line => line.left < box.left - 1 || line.right > box.right + 1 || line.top < box.top - 1 || line.bottom > box.bottom + 1)
        if (spills || (holder.scrollWidth > holder.clientWidth + 1 && getComputedStyle(holder).overflowX !== 'visible')) {
          found.push(`cuts its words: ${named(button)}`)
          break
        }
      }
    }
    // Drawn over the page, a menu or a dialog widens no scroll: its own box is asked.
    for (const popup of Array.from(document.querySelectorAll('[data-reka-popper-content-wrapper] > *, [role="dialog"], [role="alertdialog"]'))) {
      const box = popup.getBoundingClientRect()
      if (box.left < -1 || box.top < -1 || box.right > document.documentElement.clientWidth + 1 || box.bottom > document.documentElement.clientHeight + 1) {
        found.push(`past the window: ${named(popup)}`)
      }
    }
    // A figure reads as one: a count, a size or a version that the line's end parts in two does not. A port or a part of a
    // path is no figure: it is of an identity or an address, which wrap where they must.
    const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let node = texts.nextNode(); node !== null; node = texts.nextNode()) {
      const holder = node.parentElement!
      if (holder.closest('.sr-only, svg') !== null || !holder.checkVisibility()) {
        continue
      }
      for (const figure of node.textContent!.matchAll(/(?<![\w.,:/-])\d+(?:[.,]\d+)*(?![\w-])/g)) {
        const range = document.createRange()
        range.setStart(node, figure.index)
        range.setEnd(node, figure.index + figure[0].length)
        if (new Set(Array.from(range.getClientRects(), part => Math.round(part.top))).size > 1) {
          found.push(`a number broken over two lines: ${figure[0]}, in ${named(holder)}`)
        }
      }
    }
    for (const caption of Array.from(document.querySelectorAll('figure > figcaption'))) {
      const seats = Array.from(caption.parentElement!.querySelectorAll('svg circle, svg path, svg rect'), seat => seat.getBoundingClientRect())
      // The words' own boxes, not the lines they stand on, which are as wide as the circle.
      const words = document.createTreeWalker(caption, NodeFilter.SHOW_TEXT)
      for (let node = words.nextNode(); node !== null; node = words.nextNode()) {
        const range = document.createRange()
        range.selectNodeContents(node)
        const covers = Array.from(range.getClientRects()).some(line => seats.some((seat) => {
          const [x, y] = [seat.x + seat.width / 2, seat.y + seat.height / 2]
          return x > line.left && x < line.right && y > line.top && y < line.bottom
        }))
        if (node.textContent!.trim() !== '' && covers) {
          found.push(`over a seat: ${named(caption)}`)
          break
        }
      }
    }
    return found
  }, scrolls)
}

/**
 * Tabs through the page, a stop at a time, from the top (or from the bottom, backwards), and fails with the stops that are
 * not wholly seen (2.4.11): above the window or under the header, below the window or under the bulk bar. The header's own
 * controls and the bulk bar's are not hidden by what they are part of, and a stop is read once the browser has scrolled it
 * into view.
 */
async function expectNoneHidden(page: Page, key: 'Tab' | 'Shift+Tab', where: string, atLeast: number) {
  await page.evaluate((direction) => {
    Reflect.set(window, 'qpSeen', new WeakSet<Element>())
    const active = document.activeElement
    if (active instanceof HTMLElement) {
      active.blur()
    }
    window.scrollTo(0, direction === 'Tab' ? 0 : document.documentElement.scrollHeight)
    // A click leaves the browser's starting point for the next Tab at the control that was clicked, and a blur does not move it:
    // an element that holds the focus at the top of the page, or at its bottom, and is taken away, leaves it there.
    const start = document.createElement('div')
    start.tabIndex = 0
    if (direction === 'Tab') {
      document.body.prepend(start)
    } else {
      document.body.append(start)
    }
    start.focus()
    start.remove()
  }, key)
  const hidden: string[] = []
  let stops = 0
  for (let stop = 0; stop < 200; stop += 1) {
    await page.keyboard.press(key)
    const read = await page.evaluate(() => {
      const element = document.activeElement
      const seen: WeakSet<Element> = Reflect.get(window, 'qpSeen')
      if (element === null || element === document.body || seen.has(element)) {
        return null
      }
      seen.add(element)
      // The site's header is the one `header` that is no part of a page's own content.
      const header = Array.from(document.querySelectorAll('header')).find(candidate => candidate.closest('main, article, section, aside') === null)
      const bar = document.querySelector('[data-slot="bulk-bar"]')
      const box = element.getBoundingClientRect()
      const name = `${element.localName} ${JSON.stringify((element.getAttribute('aria-label') ?? element.textContent ?? '').trim().slice(0, 40))}`
      return {
        name,
        top: box.top,
        bottom: box.bottom,
        // The room a focused control has: from the foot of the site's header, or from the window's top once the page has
        // scrolled the header away (the bar at the top is not sticky), to the top of the bulk bar, or the window's end.
        roomTop: Math.max(0, header?.getBoundingClientRect().bottom ?? 0),
        roomBottom: Math.min(window.innerHeight, bar?.getBoundingClientRect().top ?? Infinity),
        // Only the site's own header and the bulk bar are no part of what they hide: a page's head and a chart card's are
        // `header` elements too, and are the page's. The skip link is drawn over the header when it has the focus, which is
        // what it is for.
        ofTheChrome: (header?.contains(element) ?? false) || element.closest('[data-slot="bulk-bar"]') !== null || element.matches('a[href="#main"]'),
      }
    })
    if (read === null) {
      break
    }
    stops += 1
    if (!read.ofTheChrome && (read.top < read.roomTop - 0.5 || read.bottom > read.roomBottom + 0.5)) {
      hidden.push(`${read.name}: from ${Math.round(read.top)} to ${Math.round(read.bottom)}, with room from ${Math.round(read.roomTop)} to ${Math.round(read.roomBottom)}`)
    }
  }
  expect(hidden, `a focused element is not wholly seen on ${where}: above the window or under the header, below the window or under the bulk bar`).toEqual([])
  // A first press that lands on the body, or a walk that ends at once, measures nothing: the page must have this many stops.
  expect(stops, `${key} on ${where} reached ${stops} stops, a walk of at least ${atLeast}`).toBeGreaterThanOrEqual(atLeast)
}

/** The focus is somewhere inside the element: a dialog takes it in when it opens. */
function expectFocusIn(dialog: Locator) {
  return expect.poll(() => dialog.evaluate(element => element.contains(document.activeElement)), 'the focus is inside the dialog').toBe(true)
}

/**
 * Views that need a platform no one has used, which a spec starts for them: the eight tests of each, and the check of its
 * targets. `seed` puts there what the views draw.
 */
function onAPlatformOfItsOwn(title: string, views: View[], options: { mode: 'oidc' | 'local', bootstrapAdmin?: string }, seed?: (stack: Stack, playwright: Playwright) => Promise<void>) {
  test.describe(`${title}, on a platform of its own`, () => {
    let stack: Stack | undefined
    let own: Seed
    test.beforeAll(async ({ playwright }) => {
      stack = await startStack(options)
      await seed?.(stack, playwright)
      own = { appURL: stack.appURL, sessions: {}, project: '', finding: 0 }
    })
    test.afterAll(async () => {
      // A stack whose start failed is unset, and its start cleaned up after itself.
      await stack?.stop()
    })

    matrix(views, () => own)
    holdsAtTwiceTheSize(inOne(views), () => own)
    holdsNarrow(inOne(views), () => own, { sheets: false })

    test(`nothing of ${title} moves under reduced motion`, async ({ page }) => {
      await eachView(page.context(), views, own, async (page, view) => {
        expect(await moving(page), view.name).toEqual({ animations: [], easing: [] })
      }, 1280, own => own.emulateMedia({ reducedMotion: 'reduce' }))
    })

    test(`every control of ${title} is at least 24 by 24 pixels`, async ({ page }) => {
      await eachView(page.context(), views, own, async (page, view) => {
        expect(await inBothDensities(page, () => undersized(page)), view.name).toEqual([])
      })
    })
  })
}

onAPlatformOfItsOwn('the first run page', [welcome, welcomeViewer], { mode: 'oidc', bootstrapAdmin: people.admin.subject }, async (stack, playwright) => {
  const admin = await signedIn(playwright, people.admin.subject, stack.appURL)
  await giveRole(playwright, admin, people.viewer.subject, 'viewer', stack.appURL)
  await admin.dispose()
})

onAPlatformOfItsOwn('the members of one person', [membersAlone], { mode: 'oidc', bootstrapAdmin: people.admin.subject })

onAPlatformOfItsOwn('the sign-in page of the local mode', [signInLocal], { mode: 'local' })

onAPlatformOfItsOwn('the projects page while no run has reached any project', [projectsNoRun], { mode: 'oidc', bootstrapAdmin: people.admin.subject }, async (stack, playwright) => {
  const person = await signedIn(playwright, people.admin.subject, stack.appURL)
  for (const slug of [freshSlug('a11y-awaiting'), freshSlug('a11y-waiting')]) {
    await newProject(person, slug)
  }
  await person.dispose()
})
