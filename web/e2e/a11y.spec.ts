import type { Cookie, Locator, Page } from '@playwright/test'
import type { Stack } from './stack'
import type { View, Where } from './views'
import AxeBuilder from '@axe-core/playwright'
import { archiveProject, decide, expect, freshSlug, giveRole, newProject, queueOf, resultFile, signedIn, test, upload } from './fixtures'
import { expectPalette, paletteNamed } from './palettes'
import { main, people } from './server'
import { startStack } from './stack'
import { mainViews, membersAlone, overviewNoRun, signInLocal, viewNamed, welcome, welcomeViewer } from './views'

// Decision 36: WCAG 2.2 AA, checked by axe on every view, in both themes and both contrasts, and targets of
// 24 by 24 CSS pixels at least, with no exemption: every button and link of every view takes the room. The
// shared server serves every view but the first run's, which needs a platform with no project and so has one
// of its own. A view is seeded once for the file, and each test takes its sign-in as a cookie, so that none
// signs in or clicks a control it is not about. Axe checks a view in a page opened with no choice kept, a step
// for each combination of theme and contrast: the light theme at standard contrast in a test Firefox and WebKit run
// too (tagged `@browsers`), the other three in a test of Chromium's alone. Each is set as the system's preference
// the app follows (PF89), but in Firefox, where they are set as the two choices the app keeps, with a reload (`switchTo` says why);
// the other tests take the theme and the contrast as the two choices the app keeps.

const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']
type Theme = 'light' | 'dark'
type Contrast = 'standard' | 'more'

interface Seed extends Where {
  appURL: string
  /** The people's session cookies, by subject. */
  cookies: Record<string, Cookie[]>
}

/** Opens a view signed in as its person, and waits until it draws what it has. */
async function visit(page: Page, view: View, seed: Seed) {
  if (view.as !== null) {
    await page.context().addCookies(seed.cookies[view.as]!)
  }
  await view.before?.(page)
  await page.goto(`${seed.appURL}${view.path(seed)}`)
  await view.steps?.(page, seed)
  await expect(view.ready(page).first()).toBeVisible()
  // A dialog fades in over the page: the colours are read once it has.
  await settle(page, view.name)
}

/**
 * Waits until the page has stopped moving, which a read of its colours or its sizes needs (an animation's first
 * frame is a dialog at 95% of its size and at an opacity near 0). Polling `getAnimations()` for none running is not
 * enough, as a browser can start the animation a new state asks for a frame after the state is in the page, or
 * only when something reads the layout: the poll reads zero before it starts, and the check's own layout read then
 * starts it and measures its first frame. So the layout is read first, so that the browser starts what it is going
 * to; then the finite animations are waited for, and then two frames are let to pass, one to start an animation a
 * finishing one chains, one to see it running. An infinite animation (a skeleton's pulse) never finishes and is
 * left out. A page still moving after many rounds fails, with the animations' names.
 */
async function settle(page: Page, name = 'the page') {
  const moving = await page.evaluate(async () => {
    const finite = () => document.getAnimations().filter(animation => animation.effect?.getComputedTiming().iterations !== Infinity)
    const frame = () => new Promise<void>(resolve => requestAnimationFrame(() => resolve()))
    for (let round = 0; round < 20; round++) {
      // A layout read: the browser starts the animations a new state asks for when it computes the styles.
      document.documentElement.getBoundingClientRect()
      await Promise.all(finite().map(animation => animation.finished.catch(() => undefined)))
      await frame()
      await frame()
      if (finite().every(animation => animation.playState !== 'running' && !animation.pending)) {
        return []
      }
    }
    return finite().map(animation => animation instanceof CSSAnimation ? animation.animationName : animation instanceof CSSTransition ? animation.transitionProperty : animation.id)
  })
  expect(moving, `${name} is still moving`).toEqual([])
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
 * Each button and link a person could use, with the size it takes, when it takes less than 24 by 24. One kind is
 * left out, in every browser alike: a chart's mark (WCAG 2.5.8's "equivalent" exception). A mark is as wide as
 * the figure it draws (a piece of a bar of 1 finding among 400 is a few pixels), and the link it holds is also a
 * link of the card's Table view on the same page, which `showTables` opens and which takes the 24 pixels. So the
 * exception holds only for a mark inside a chart figure whose card offers that view.
 */
function undersized(page: Page) {
  return page.evaluate(() => {
    const offersTable = (control: HTMLElement) => control.matches('a.qp-mark')
      && control.closest('[role="figure"]') !== null
      && Array.from(control.closest('section')?.querySelectorAll('[data-slot="toggle-group-item"]') ?? []).some(item => item.textContent?.trim() === 'Table')
    const controls = document.querySelectorAll<HTMLElement>('button, a[href], [role="button"], [role="link"], [role="combobox"], summary')
    return Array.from(controls)
      .filter(control => !control.matches(':disabled, [aria-disabled="true"]') && !offersTable(control))
      .map((control) => {
        const { width, height } = control.getBoundingClientRect()
        const name = (control.getAttribute('aria-label') ?? control.textContent ?? '').trim().replaceAll(/\s+/g, ' ')
        return { name: `${control.localName} ${JSON.stringify(name)}`, width: Math.round(width), height: Math.round(height) }
      })
      // A control that takes no room is not on the page, and a clipped one of 1 pixel is for screen readers alone.
      .filter(({ width, height }) => width > 1 && height > 1 && (width < 24 || height < 24))
      .map(({ name, width, height }) => `${name}: ${width} by ${height}`)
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
 * has one. It leaves the page in the Table view: the tables hold the links a chart's marks stand for.
 */
async function inBothViews<T>(page: Page, read: () => Promise<T>): Promise<T[]> {
  const found = [await read()]
  if (await page.locator('[role="figure"]').count() > 0) {
    await showTables(page)
    found.push(await read())
  }
  return found
}

/** What a view's buttons and links measure under 24 by 24, in its chart view and then in its table view. */
async function undersizedInBothViews(page: Page) {
  return (await inBothViews(page, () => undersized(page))).flat()
}

/** What axe finds wrong on the view as it is drawn now, after it has read something: a page it could not read passes nothing. */
async function axeProblems(page: Page, name: string) {
  const { violations, passes } = await new AxeBuilder({ page }).withTags(tags).analyze()
  expect(passes.length, name).toBeGreaterThan(0)
  return violations.map(({ id, help, nodes }) => `${id}: ${help}\n${nodes.map(node => `  ${node.target.join(' ')}: ${node.failureSummary}`).join('\n')}`)
}

/**
 * Switches an open view to a theme and a contrast: as the system's preference, which the app follows while no
 * choice is kept, or, where the emulation of `prefers-contrast` does not reach the app, as the two choices the
 * app keeps, with the page loaded again. Firefox is that browser: a fresh `matchMedia` sees the contrast at
 * once, but a query's `change` event, which the app follows, comes one switch late, with the value before.
 */
async function switchTo(page: Page, view: View, seed: Seed, theme: Theme, contrast: Contrast, emulates: boolean) {
  if (emulates) {
    await page.emulateMedia({ colorScheme: theme, contrast: contrast === 'more' ? 'more' : 'no-preference', reducedMotion: 'reduce' })
    return
  }
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.evaluate(([chosenTheme, chosenContrast]) => {
    localStorage.setItem('qp-theme', chosenTheme!)
    localStorage.setItem('qp-contrast', chosenContrast!)
  }, [theme, contrast])
  await page.reload()
  await view.steps?.(page, seed)
  await expect(view.ready(page).first()).toBeVisible()
}

type Combination = readonly [Theme, Contrast]

// Playwright's Firefox crashes its content process inside axe's `analyze()` on the views that draw a finding,
// at every theme and contrast. Chromium scans them in every combination and WebKit once. Lift this once a
// Playwright release passes 50 repeats in a row. The rule is the view's name, so a view of the finding page
// that a later task adds is covered; the list of findings is no such view, and the page that finds no finding draws none.
const drawsAFinding = (view: View) => /^finding(?:-|$)/.test(view.name) && view.name !== 'finding-not-found'

/** Axe checks the view in each combination, a step each, in one page. */
async function scanIn(page: Page, view: View, seed: Seed, browserName: string, combinations: Combination[]) {
  test.fixme(browserName === 'firefox' && drawsAFinding(view), 'Playwright\'s Firefox crashes inside axe on a view that draws a finding')
  await visit(page, view, seed)
  const emulates = browserName !== 'firefox'

  for (const [theme, contrast] of combinations) {
    const which = `${view.name}, ${theme}, ${contrast} contrast`
    await test.step(`${theme}, ${contrast} contrast`, async () => {
      await switchTo(page, view, seed, theme, contrast, emulates)
      await expectPalette(page, paletteNamed(theme === 'dark', contrast === 'more'), which)
      // The colours are read once the switch has settled.
      await settle(page, which)

      const { violations, passes } = await new AxeBuilder({ page }).withTags(tags).analyze()

      // Axe looked: a page it could not read passes nothing.
      expect(passes.length, which).toBeGreaterThan(0)
      expect(violations.map(({ id, help, nodes }) => `${id}: ${help}\n${nodes.map(node => `  ${node.target.join(' ')}: ${node.failureSummary}`).join('\n')}`), which).toEqual([])
    })
  }
}

/**
 * Two tests a view. The first is one pass at the light theme and standard contrast, and is tagged `@browsers`, so that
 * Firefox and WebKit run it (Decision 23); the second takes the other three combinations, and runs in Chromium alone.
 */
function rowsOf(views: View[], seed: () => Seed) {
  for (const view of views) {
    test(`finds no WCAG 2.2 AA violation on ${view.name}, in the light theme at standard contrast`, { tag: '@browsers' }, async ({ page, browserName }) => {
      await scanIn(page, view, seed(), browserName, [['light', 'standard']])
    })

    test(`finds no WCAG 2.2 AA violation on ${view.name}, in the light theme at more contrast and in the dark theme at both`, async ({ page, browserName }) => {
      await scanIn(page, view, seed(), browserName, [['light', 'more'], ['dark', 'standard'], ['dark', 'more']])
    })
  }
}

let shared: Seed

test.describe('the views of the shared server', () => {
  test.beforeAll(async ({ playwright }) => {
    const cookies: Seed['cookies'] = {}
    let project = ''
    let empty = ''
    let archived = ''
    let finding = 0
    let decided = 0
    let publicProject = ''
    let publicFinding = 0
    const admin = await signedIn(playwright, people.admin.subject)
    // The viewer reads the projects and a project's settings without the admin's controls.
    await giveRole(playwright, admin, people.viewer.subject, 'viewer')
    // The triager is told which role opens the members page.
    await giveRole(playwright, admin, people.triager.subject, 'triager')
    for (const { subject } of [people.admin, people.viewer, people.triager, people.newcomer]) {
      const person = subject === people.admin.subject ? admin : await signedIn(playwright, subject)
      cookies[subject] = (await person.storageState()).cookies
      if (subject === people.admin.subject) {
        project = freshSlug('a11y')
        await newProject(person, project)
        for (const name of ['all-profiles', 'public-view']) {
          const stored = await upload(person, project, resultFile(name))
          expect(stored.status(), await stored.text()).toBe(201)
        }
        // A run of a release the platform does not hold, which it stores and does not read: run 3, for the views of a run stored and not read.
        const unread = await upload(person, project, resultFile('newer'))
        expect(unread.status(), await unread.text()).toBe(202)
        const rows = await queueOf(person, project)
        finding = rows[0]!.number
        // The last finding of the queue, judged false and resolved: the card that offers Reopen, and a decisions list with two.
        decided = rows.at(-1)!.number
        await decide(person, project, decided, { axis: 'judgement', value: 'false', reason: 'wrong-claim', elapsedMs: 4000 })
        await decide(person, project, decided, { axis: 'lifecycle', value: 'resolved', elapsedMs: 4000 })
        // A project of its own for the public view, whose finding says once that the reasoning was withheld.
        publicProject = freshSlug('a11y-public')
        await newProject(person, publicProject)
        const publicUpload = await upload(person, publicProject, resultFile('public-view'))
        expect(publicUpload.status(), await publicUpload.text()).toBe(201)
        publicFinding = (await queueOf(person, publicProject))[0]!.number
        empty = freshSlug('a11y-empty')
        await newProject(person, empty)
        archived = freshSlug('a11y-archived')
        await newProject(person, archived)
        await archiveProject(person, archived)
      }
      await person.dispose()
    }
    shared = { appURL: main.appURL, cookies, project, finding, decided, publicProject, publicFinding, empty, archived }
  })

  rowsOf(mainViews, () => shared)

  test('gives every button and link 24 by 24 pixels at least', async ({ page }) => {
    // It reads every view, in both its views: on a slower runner that is more than the default time.
    test.slow()
    const small: Record<string, string[]> = {}
    for (const view of mainViews) {
      await open(page, view, shared)
      const found = await undersizedInBothViews(page)
      if (found.length > 0) {
        small[view.name] = found
      }
    }

    expect(small).toEqual({})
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

  test('names the brand link and the project switcher while the sidebar is collapsed, which axe finds sound with every target 24 pixels', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('qp-sidebar', 'collapsed'))
    await open(page, viewNamed('queue'), shared)
    const sidebar = page.locator('[data-slot="sidebar"][data-collapsible="icon"]')
    await expect(sidebar).toBeVisible()

    // The words are hidden from sight alone: the links and the switcher keep their names.
    await expect(sidebar.getByRole('link', { name: 'quorum-platform', exact: true })).toBeVisible()
    await expect(sidebar.getByRole('button', { name: shared.project })).toBeVisible()
    expect(await undersized(page)).toEqual([])
    const { violations, passes } = await new AxeBuilder({ page }).withTags(tags).analyze()
    expect(passes.length).toBeGreaterThan(0)
    expect(violations.map(({ id, help, nodes }) => `${id}: ${help}\n${nodes.map(node => `  ${node.target.join(' ')}: ${node.failureSummary}`).join('\n')}`)).toEqual([])
  })

  test.describe('at 375 pixels', () => {
    test.use({ viewport: { width: 375, height: 800 } })

    test('finds no WCAG 2.2 AA violation on any view, and gives every button and link 24 by 24 pixels at least', async ({ page }) => {
      // It reads every view, in both its views, with axe each time: on a slower runner that is more than the default time.
      test.slow()
      const small: Record<string, string[]> = {}
      for (const view of mainViews) {
        await open(page, view, shared)
        // The chart view is read first, and then the table view, so that axe reads the charts as well as the tables.
        const read = await inBothViews(page, async () => ({ small: await undersized(page), violations: await axeProblems(page, view.name) }))
        const found = read.flatMap(one => one.small)
        if (found.length > 0) {
          small[view.name] = found
        }
        expect(read.flatMap(one => one.violations), view.name).toEqual([])
      }

      expect(small).toEqual({})
    })

    test('opens the sidebar as a sheet that axe finds sound, whose links take the room, and which a choice closes', async ({ page }) => {
      await open(page, viewNamed('queue'), shared)
      await expect(page.getByRole('navigation', { name: 'Main' })).toBeHidden()

      await page.getByRole('button', { name: 'Open the menu' }).click()
      const sheet = page.getByRole('dialog', { name: 'Sidebar', exact: true })
      await expect(sheet).toBeVisible()
      await expect(sheet.getByRole('link', { name: 'Runs', exact: true })).toBeVisible()
      // The sheet slides in: the checks wait for it to settle.
      await settle(page, 'the sidebar sheet')

      expect(await undersized(page)).toEqual([])
      const { violations } = await new AxeBuilder({ page }).withTags(tags).analyze()
      expect(violations.map(({ id, help }) => `${id}: ${help}`)).toEqual([])

      await sheet.getByRole('link', { name: 'Runs', exact: true }).click()
      await expect(page).toHaveURL(new RegExp(`/projects/${shared.project}/runs$`))
      await expect(sheet).toBeHidden()
    })
  })
})

/** The focus is somewhere inside the element: a dialog takes it in when it opens. */
function expectFocusIn(dialog: Locator) {
  return expect.poll(() => dialog.evaluate(element => element.contains(document.activeElement)), 'the focus is inside the dialog').toBe(true)
}

test.describe('the first run page, on a platform of its own', () => {
  let stack: Stack
  let own: Seed
  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
    const admin = await signedIn(playwright, people.admin.subject, stack.appURL)
    await giveRole(playwright, admin, people.viewer.subject, 'viewer', stack.appURL)
    const cookies: Seed['cookies'] = { [people.admin.subject]: (await admin.storageState()).cookies }
    const viewer = await signedIn(playwright, people.viewer.subject, stack.appURL)
    cookies[people.viewer.subject] = (await viewer.storageState()).cookies
    own = { appURL: stack.appURL, cookies, project: '', finding: 0 }
    await viewer.dispose()
    await admin.dispose()
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  rowsOf([welcome, welcomeViewer], () => own)

  test('gives every button and link 24 by 24 pixels at least, on the first run page', async ({ page }) => {
    for (const view of [welcome, welcomeViewer]) {
      await open(page, view, own)
      expect(await undersized(page), view.name).toEqual([])
    }
  })

  test.describe('at 375 pixels', () => {
    test.use({ viewport: { width: 375, height: 800 } })

    test('finds no violation on the first run page, and gives every button and link 24 by 24 pixels at least', async ({ page }) => {
      await open(page, welcome, own)

      expect(await undersized(page)).toEqual([])
      expect(await axeProblems(page, welcome.name)).toEqual([])
    })
  })
})

test.describe('the members of one person, on a platform of its own', () => {
  let stack: Stack
  let own: Seed
  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
    const person = await signedIn(playwright, people.admin.subject, stack.appURL)
    own = { appURL: stack.appURL, cookies: { [people.admin.subject]: (await person.storageState()).cookies }, project: '', finding: 0 }
    await person.dispose()
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  rowsOf([membersAlone], () => own)

  test('gives every button and link 24 by 24 pixels at least, on the members of one person', async ({ page }) => {
    await open(page, membersAlone, own)
    expect(await undersized(page)).toEqual([])
  })
})

test.describe('the sign-in page of the local mode, on a platform of its own', () => {
  let stack: Stack
  let own: Seed
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
    own = { appURL: stack.appURL, cookies: {}, project: '', finding: 0 }
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  rowsOf([signInLocal], () => own)

  test('gives every button and link 24 by 24 pixels at least, on the sign-in page of the local mode', async ({ page }) => {
    await open(page, signInLocal, own)
    expect(await undersized(page)).toEqual([])
  })
})

test.describe('the overview of projects no run has reached, on a platform of its own', () => {
  let stack: Stack
  let own: Seed
  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
    const person = await signedIn(playwright, people.admin.subject, stack.appURL)
    for (const slug of [freshSlug('a11y-awaiting'), freshSlug('a11y-waiting')]) {
      await newProject(person, slug)
    }
    own = { appURL: stack.appURL, cookies: { [people.admin.subject]: (await person.storageState()).cookies }, project: '', finding: 0 }
    await person.dispose()
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  rowsOf([overviewNoRun], () => own)

  test('gives every button and link 24 by 24 pixels at least, on the overview of projects no run reached', async ({ page }) => {
    await open(page, overviewNoRun, own)
    expect(await undersized(page)).toEqual([])
  })
})
