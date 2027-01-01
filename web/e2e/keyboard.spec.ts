import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { expect, freshSlug, newProject, queueOf, resultFile, runCFile, setReaderFontSize, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { switcherOf } from './views'

// The keyboard paths of the redesign (the design's 7 and 2's exit criteria): a finding judged from the queue, a batch
// of ten judged from the bulk bar, and a finding opened from the dashboard, each by Tab, Shift+Tab, Enter, Space and the arrows
// alone, and none with a click. They run in the three browsers (Decision 23): the engines differ on which controls a Tab reaches
// and where a press leaves the focus, which is what a person at the keyboard lives by.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
})

test.afterAll(async () => {
  await admin.dispose()
})

async function projectWith(prefix: string, file = resultFile('all-profiles')) {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  expect((await upload(admin, slug, file)).status()).toBe(201)
  return slug
}

/**
 * Holds the answer of every decision the page sends until `release` is called, so that a test sees the button while it waits, and
 * counts the decisions it sent: a press on a button that waits records nothing more.
 */
async function holdDecisions(page: Page) {
  let posts = 0
  let release = () => {}
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route(/\/decisions(?:\/batch)?$/, async (route) => {
    if (route.request().method() === 'POST') {
      posts += 1
      await gate
    }
    await route.continue()
  })
  return { release, posts: () => posts }
}

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
// The findings' rows: a file's heading is a row of the grid and no finding, and no arrow stops on it.
const findingRows = (page: Page) => page.locator('tbody tr[data-key]')

/**
 * The key that moves to the next control. Playwright's WebKit on macOS follows Safari's default, which Tab does not: it
 * reaches the form controls and skips the buttons and the links, which Option+Tab reaches. Linux's WebKit and the two other
 * engines reach them all with Tab.
 */
const tabKey = (page: Page) => page.context().browser()?.browserType().name() === 'webkit' && process.platform === 'darwin' ? 'Alt+Tab' : 'Tab'

/** Presses the key until the element has the focus, which fails with how far it went when it never does. */
async function pressUntilFocused(page: Page, target: Locator, presses = 150) {
  await expect(target).toBeAttached()
  for (let press = 0; press <= presses; press += 1) {
    if (await target.evaluate(element => element === document.activeElement)) {
      return press
    }
    await page.keyboard.press(tabKey(page))
  }
  throw new Error(`${tabKey(page)} did not reach the element in ${presses} presses`)
}

/** Tabs from the top of the page until the focus is in the grid, which is one tab stop (the header's `Select all shown`, while the header is drawn). */
async function tabIntoGrid(page: Page) {
  for (let press = 1; press <= 150; press += 1) {
    await page.keyboard.press(tabKey(page))
    if (await page.evaluate(() => document.querySelector('[role="grid"]')?.contains(document.activeElement) ?? false)) {
      return
    }
  }
  throw new Error('Tab did not reach the grid in 150 presses')
}

/** Presses the arrow until the element has the focus, a few steps at most: a menu, a radio group or a grid is moved through by arrows. */
async function arrowTo(page: Page, key: 'ArrowDown' | 'ArrowUp' | 'ArrowRight' | 'ArrowLeft', target: Locator) {
  for (let press = 0; press < 8; press += 1) {
    if (await target.evaluate(element => element === document.activeElement)) {
      return
    }
    await page.keyboard.press(key)
  }
  await expect(target).toBeFocused()
}

test.describe('the keyboard paths', { tag: '@browsers' }, () => {
  test('a finding is judged from the queue', async ({ page }) => {
    const slug = await projectWith('key-judge')
    // In the order the list draws them, by file: the second stands under another file's heading than the first.
    const [first, second] = await queueOf(admin, slug, '', 'file')
    expect(second!.file).not.toBe(first!.file)
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/findings`)
    await expect(page.getByRole('grid')).toBeVisible()

    // Tab from the top of the page to the grid, down to the second row, right to its claim and then its menu.
    await tabIntoGrid(page)
    await expect(page.getByRole('checkbox', { name: 'Select all shown' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(findingRows(page).first().getByRole('checkbox')).toBeFocused()
    await page.keyboard.press('ArrowDown')
    const row = findingRows(page).nth(1)
    await expect(row.getByRole('checkbox')).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(row.getByRole('link')).toBeFocused()
    await page.keyboard.press('ArrowRight')
    const menu = row.getByRole('button', { name: `Triage #${second!.number}`, exact: true })
    await expect(menu).toBeFocused()

    // Enter opens the menu on its first item; the arrows go down and back up to `Mark true`, which Enter picks.
    await page.keyboard.press('Enter')
    const markTrue = page.getByRole('menuitem', { name: 'Mark true', exact: true })
    await expect(markTrue).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Mark false…', exact: true })).toBeFocused()
    await arrowTo(page, 'ArrowUp', markTrue)
    await page.keyboard.press('Enter')

    await expect(toast(page).getByText('Recorded: true.', { exact: true })).toBeVisible()
    await expect(row.locator('[data-under]')).toHaveText(/, true$/)
    await expect(row.locator('.qp-pill')).toHaveClass(/qp-pill-true/)
    // The focus is back on the row's menu button, the control that did it.
    await expect(menu).toBeFocused()
  })

  test('a batch of ten is judged', async ({ page }) => {
    const slug = await projectWith('key-batch', runCFile())
    // The first ten as the list draws them, by file, are in three files or more.
    const ten = (await queueOf(admin, slug, '', 'file')).slice(0, 10)
    expect(new Set(ten.map(row => row.file)).size).toBeGreaterThanOrEqual(3)
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/findings`)
    await expect(page.getByRole('grid')).toBeVisible()

    // Space on the checkbox of ten rows, the arrow between them.
    await tabIntoGrid(page)
    for (let row = 0; row < 10; row += 1) {
      await page.keyboard.press('ArrowDown')
      await expect(findingRows(page).nth(row).getByRole('checkbox')).toBeFocused()
      await page.keyboard.press('Space')
    }
    const bar = page.getByRole('region', { name: 'Selected findings' })
    await expect(bar).toContainText('10 selected')

    // Tab on to the bar's `Mark false…`, which asks why in a dialog.
    await pressUntilFocused(page, bar.getByRole('button', { name: 'False', exact: true }))
    await page.keyboard.press('Enter')
    const why = page.getByRole('dialog', { name: 'Why false? (10 findings)', exact: true })
    await expect(why).toBeVisible()

    // The reasons are a radio group, moved through by the arrows: the second asks where the code is, the first does not.
    const wrongClaim = why.getByRole('radio', { name: /^Wrong claim/ })
    const checkedElsewhere = why.getByRole('radio', { name: /^Checked elsewhere/ })
    await pressUntilFocused(page, wrongClaim)
    // The ring stands 2px off the circle that is drawn, which the radio's button holds 3px inside itself.
    await expect(wrongClaim).toHaveCSS('outline-offset', '-1px')
    await page.keyboard.press('ArrowDown')
    await expect(checkedElsewhere).toBeFocused()
    await expect(checkedElsewhere).toBeChecked()
    await page.keyboard.press('ArrowUp')
    await expect(wrongClaim).toBeFocused()
    await expect(wrongClaim).toBeChecked()

    await pressUntilFocused(page, why.getByRole('button', { name: 'Record false', exact: true }))
    await page.keyboard.press('Enter')

    await expect(toast(page).getByText('Recorded false: wrong claim on 10 findings.', { exact: true })).toBeVisible()
    await expect(why).toBeHidden()
    await expect(bar).toHaveCount(0)
    expect((await queueOf(admin, slug, 'status:open judgement:false')).length).toBe(10)
  })

  test('a project is chosen in the switcher', async ({ page }) => {
    const slug = await projectWith('key-switch')
    const from = await projectWith('key-switch-from')
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${from}`)
    const trigger = switcherOf(page)
    const search = page.getByRole('combobox', { name: 'Search projects' })
    // The button is disabled, with skeletons in it, until the list of projects has come: a page that is slow to load it
    // takes an Enter pressed before as no press.
    await expect(trigger).toBeEnabled()

    // Enter on the button opens the popup with the focus in the search, which Escape closes, and the focus is back on the button.
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeVisible()
    await expect(search).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(trigger).toBeFocused()

    // The next Tab goes from the search to the two links under the list, and Escape from a link closes it too.
    await page.keyboard.press('Enter')
    await expect(search).toBeFocused()
    await page.keyboard.press(tabKey(page))
    await expect(page.getByRole('link', { name: 'All projects' })).toBeFocused()
    await page.keyboard.press(tabKey(page))
    await expect(page.getByRole('link', { name: 'Add a project' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(trigger).toBeFocused()

    // Typing keeps the projects the words match, the arrow moves through them, and Enter opens the chosen one.
    await page.keyboard.press('Enter')
    await expect(search).toBeFocused()
    await page.keyboard.type(slug)
    await expect(page.getByRole('listbox').getByRole('option')).toHaveCount(1)
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('listbox').getByRole('option').first()).toHaveAttribute('data-highlighted', '')
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/projects/${slug}$`))
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(trigger).toBeFocused()

    // Enter at once on the project the page is of, the one the list highlights when it opens, closes the popup and keeps the
    // project chosen: the focus lands where the choice of another project put it.
    await page.keyboard.press('Enter')
    await expect(search).toBeFocused()
    await expect(page.getByRole('listbox').getByRole('option', { selected: true })).toHaveAttribute('data-highlighted', '')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(page).toHaveURL(new RegExp(`/projects/${slug}$`))
    await expect(trigger).toBeFocused()
  })

  test('a Tab in the switcher is not undone by a page that is slow to run its timers', async ({ page }) => {
    // A busy page runs a one-millisecond timer late: here 150 ms late, in the page alone.
    await page.addInitScript(() => {
      const real = window.setTimeout.bind(window)
      window.setTimeout = ((handler: TimerHandler, delay?: number, ...rest: unknown[]) => real(handler, delay === 1 ? 150 : delay, ...rest)) as typeof window.setTimeout
    })
    const slug = await projectWith('key-switch-tab')
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/runs`)
    const trigger = switcherOf(page)
    await expect(trigger).toBeEnabled()
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('combobox', { name: 'Search projects' })).toBeFocused()
    await page.keyboard.press(tabKey(page))
    const link = page.getByRole('link', { name: 'All projects' })
    await expect(link).toBeFocused()
    // A timer of the same delay, set now, runs after every one set before it: the late timers of the popup have run, and
    // the focus stays where the person put it.
    await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 1)))
    await expect(link).toBeFocused()
  })

  // A button that waits for its own request is `aria-disabled`, not `disabled`: every engine drops the focus of a disabled
  // button to `body`, and a person at the keyboard loses their place until the answer comes.
  test('a finding is judged by Tab, the arrows and Enter, and the focus stays on the button while it records', async ({ page }) => {
    const slug = await projectWith('key-busy-finding')
    const [first] = await queueOf(admin, slug)
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/findings/${first!.number}`)
    const choice = (name: string) => page.getByRole('radio', { name, exact: true })
    // The pressed button says `Recording…` while it waits, so it is found by what it does.
    const record = page.locator('button[data-action="record"]')
    await expect(record).toHaveText('Record the judgement')
    const { release, posts } = await holdDecisions(page)

    // The choices are one stop of the Tab, and the arrows move and choose among them.
    await pressUntilFocused(page, choice('True'))
    await page.keyboard.press('ArrowRight')
    await expect(choice('Not exploitable')).toBeFocused()
    await expect(choice('Not exploitable')).toBeChecked()
    await arrowTo(page, 'ArrowLeft', choice('True'))
    await expect(choice('True')).toBeChecked()
    await expect(record).toHaveText('Record it as true')
    await pressUntilFocused(page, record)
    await page.keyboard.press('Enter')
    await expect(record).toHaveAttribute('aria-disabled', 'true')
    await expect(record).toHaveAttribute('aria-busy', 'true')
    await expect(record).toBeFocused()
    await expect(record).toHaveText('Recording…')
    // A second press while it waits records nothing more.
    await page.keyboard.press('Enter')
    await expect(record).toBeFocused()

    release()
    await expect(toast(page).getByText('Recorded: true.', { exact: true })).toBeVisible()
    expect(posts(), 'the decisions sent').toBe(1)
    expect((await queueOf(admin, slug, 'status:open judgement:true')).length).toBe(1)

    // The focus goes to what took the form's place; Enter opens the form again on its first choice, and Cancel gives it back.
    const again = page.getByRole('button', { name: 'Judge it again', exact: true })
    await expect(again).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(choice('True')).toBeFocused()
    await pressUntilFocused(page, page.getByRole('button', { name: 'Cancel', exact: true }))
    await page.keyboard.press('Enter')
    await expect(again).toBeFocused()
  })

  test('a decision on the bulk bar keeps the focus on its button while it is recorded', async ({ page }) => {
    const slug = await projectWith('key-busy-bulk')
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/findings`)
    await expect(page.getByRole('grid')).toBeVisible()
    await tabIntoGrid(page)
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Space')
    const bar = page.getByRole('region', { name: 'Selected findings' })
    await expect(bar).toContainText('1 selected')
    const markTrue = bar.getByRole('button', { name: 'True', exact: true })
    const { release, posts } = await holdDecisions(page)

    await pressUntilFocused(page, markTrue)
    await page.keyboard.press('Enter')
    await expect(markTrue).toHaveAttribute('aria-disabled', 'true')
    await expect(markTrue).toBeFocused()
    // A second press while it waits records nothing more.
    await page.keyboard.press('Enter')
    await expect(markTrue).toBeFocused()
    release()
    await expect(toast(page).getByText('Recorded true on 1 finding.', { exact: true })).toBeVisible()
    expect(posts(), 'the batches sent').toBe(1)
  })

  test('a card of the dashboard that did not load is loaded again, and keeps the place', async ({ page }) => {
    const slug = await projectWith('key-reload')
    let down = true
    await page.route(new RegExp(`/v1/projects/${slug}/labels$`), route => down
      ? route.fulfill({
          status: 500,
          contentType: 'application/problem+json',
          body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong.' }),
        })
      : route.continue())
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}`)
    const card = page.getByRole('region', { name: 'Labels', exact: true })
    const title = card.getByRole('heading', { name: 'Labels', exact: true })
    const reload = card.getByRole('button', { name: 'Reload', exact: true })
    const ringed = () => title.evaluate(element => element.matches(':focus-visible'))

    // It fails again: the notice drawn anew has a Reload of its own, which takes the focus back.
    await pressUntilFocused(page, reload)
    await reload.evaluate(element => element.setAttribute('data-pressed', ''))
    await page.keyboard.press('Enter')
    await expect(card.locator('button[data-reload]:not([data-pressed])')).toBeFocused()

    // It loads: its title takes the focus, drawn, and the next key goes on from there into the card.
    down = false
    await page.keyboard.press('Enter')
    await expect(card.getByText('No finding is labelled yet.')).toBeVisible()
    await expect(title).toBeFocused()
    await expect(title).toHaveAttribute('tabindex', '-1')
    expect(await ringed(), 'a ring after a key').toBe(true)
    await page.keyboard.press(tabKey(page))
    await expect(card.getByRole('link', { name: 'Label findings blind', exact: true })).toBeFocused()

    // A pointer's press keeps the place too, and no ring is drawn for it: Safari gives a clicked button no focus to go by.
    down = true
    await page.reload()
    await expect(reload).toBeVisible()
    down = false
    await reload.click()
    await expect(title).toBeFocused()
    expect(await ringed(), 'a ring after a click').toBe(false)
  })

  test('a finding is opened from the dashboard', async ({ page }) => {
    const slug = await projectWith('key-open')
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}`)
    const graph = page.getByRole('region', { name: 'By profile', exact: true })
    await expect(graph.getByRole('figure')).toBeVisible()

    // Tab to the profiles' switch, whose one stop is `Chart`; the arrow goes to `Table`, Space swaps the chart for it, and
    // Tab goes in to a count, which Enter follows.
    const table = graph.locator('[data-slot="toggle-group-item"]', { hasText: 'Table' })
    await pressUntilFocused(page, graph.locator('[data-slot="toggle-group-item"]', { hasText: 'Chart' }))
    await page.keyboard.press('ArrowRight')
    await expect(table).toBeFocused()
    await page.keyboard.press('Space')
    await expect(graph.getByRole('table')).toBeVisible()
    await expect(table).toBeFocused()
    const count = graph.getByRole('table').getByRole('link').first()
    await pressUntilFocused(page, count)
    await page.keyboard.press('Enter')

    // The list the count stands for: Tab to the grid, down to a row, right to its claim, Enter opens the finding.
    await expect(page.getByRole('grid')).toBeVisible()
    await tabIntoGrid(page)
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('ArrowRight')
    const claim = findingRows(page).first().getByRole('link')
    await expect(claim).toBeFocused()
    const claimed = ((await claim.textContent()) ?? '').trim().replace(/^(?:discarded|unreviewed): /, '')
    await page.keyboard.press('Enter')

    await expect(page.getByRole('heading', { level: 1 })).toHaveText(claimed)
    await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings/\\d+`))
  })
})

// With the text twice the size the popup's three parts do not fit in the window: the list is what gives way.
// Outside the paths every browser runs: the reader's own text size is set over a protocol of Chromium's alone.
test('the switcher keeps its search and its links in the window with the reader\'s text twice the size', async ({ page }) => {
  const slug = await projectWith('key-switch-large')
  for (let at = 0; at < 6; at += 1) {
    await newProject(admin, freshSlug('key-switch-more'))
  }
  await setReaderFontSize(page, 32)
  await page.setViewportSize({ width: 1280, height: 720 })
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/runs`)
  const trigger = switcherOf(page)
  await expect(trigger).toBeEnabled()
  await trigger.click()

  await expect(page.getByRole('option').nth(5)).toBeAttached()
  for (const part of [page.getByRole('combobox', { name: 'Search projects' }), page.getByRole('link', { name: 'All projects' }), page.getByRole('link', { name: 'Add a project' })]) {
    await expect(part).toBeInViewport({ ratio: 1 })
  }
})
