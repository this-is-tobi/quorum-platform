import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { archiveProject, decide, expect, freshSlug, giveRole, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { ageFindings, refuseRun, startStack } from './stack'

// The projects page, the first page of the app, and a project's settings. An admin adds a project from the dialog and is
// taken to its dashboard, edits its details, archives it and takes that back with the toast's Undo, restores it from its
// banner, and the platform refuses a result sent to it while it is archived. A viewer reads the same page with no control
// of an admin's. The page counts as the platform does: its headline and sentences say the platform's figures, each count
// of a row is as many findings as the project's queue lists at its link, and what else needs a person lists a run refused
// when it was read, which a person opens. It is drawn cold, and the first run leads from an empty platform to a first
// read run.
//
// The shared database keeps every project the other specs added, so each test works on a project of its own and finds it
// with the search, and no figure across projects is a number of this file's alone: each is read from the platform and
// compared. All of it is checked in Chromium (Decision 23): the others read the same page, and a run refused for the last
// of the three would be listed twice. The one test tagged `@browsers`, the way back to a place in the list, is what Firefox
// and WebKit run of this file, since each engine keeps a place and restores it its own way.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
  // The search is drawn past eight projects: the page holds more than that before a test looks for one.
  for (let n = 0; n < 9; n += 1) {
    await newProject(admin, freshSlug('listed'))
  }
})

test.afterAll(async () => {
  await admin?.dispose()
})

const rows = (page: Page) => page.getByRole('list', { name: 'Projects', exact: true }).getByRole('listitem')
const row = (page: Page, name: string) => rows(page).filter({ has: page.getByRole('link', { name, exact: true }) })
const search = (page: Page) => page.getByRole('searchbox', { name: 'Search projects' })

async function openProjects(page: Page, subject = people.admin.subject) {
  await signIn(page, subject)
  await page.goto('/')
  await expect(rows(page).first()).toBeVisible()
}

async function findRow(page: Page, name: string) {
  await search(page).fill(name)
  await expect(row(page, name)).toBeVisible()
}

// A slow runner can take longer than the page waits for its figures, and a menu follows its row as they move it: a
// row's menu is opened once the page reads nothing more.
async function openRowMenu(page: Page, name: string) {
  await expect(page.locator('[data-loading]')).toHaveCount(0)
  await page.getByRole('button', { name: `Actions for ${name}`, exact: true }).click()
}

async function archiveFromRow(page: Page, name: string) {
  await openRowMenu(page, name)
  await page.getByRole('menuitem', { name: 'Archive…', exact: true }).click()
  const asking = page.getByRole('alertdialog', { name: `Archive ${name}?`, exact: true })
  await expect(asking).toBeVisible()
  return asking
}

// Holds the figures back, as a slower machine than the usual one does, and stops the page's clock before the page opens:
// neither its 300 ms for a first draw nor the router's 400 pass while they are on their way, so that the rows are drawn
// with them however long they take.
async function lateFigures(page: Page) {
  const start = Date.now()
  await page.clock.install({ time: start })
  // A clock is paused at a time still to come, never at one it has passed.
  await page.clock.pauseAt(start + 60_000)
  await page.route(/\/v1\/stats\/(summary|open)(\?|$)/, async (route) => {
    await new Promise(resolve => setTimeout(resolve, 150))
    await route.continue()
  })
}

// A figure that comes after the rows adds its words above them and lines to them: a row moves under a pointer that is on
// it, and a menu opened on it follows its button, which may leave the window.
test('draws the rows with their figures, so that no row moves under the pointer', async ({ page }) => {
  await lateFigures(page)
  // Each box the first row has, noted as the page changes, from the moment it is there.
  await page.addInitScript(() => {
    const boxes: string[] = []
    Object.assign(window, { firstRowBoxes: boxes })
    new MutationObserver(() => {
      const first = document.querySelector('ul[aria-label="Projects"] > li')
      if (first !== null) {
        boxes.push(JSON.stringify(first.getBoundingClientRect()))
      }
    }).observe(document, { subtree: true, childList: true, attributes: true, characterData: true })
  })

  await openProjects(page)
  await expect(page.locator('[data-loading]')).toHaveCount(0)

  const last = await rows(page).first().evaluate(first => JSON.stringify(first.getBoundingClientRect()))
  const boxes = await page.evaluate(() => (window as unknown as { firstRowBoxes: string[] }).firstRowBoxes)
  expect([...new Set([...boxes, last])], 'the boxes the first row has had').toEqual([last])
})

// The rows are drawn a moment after Back comes to the page, with their figures: the router waits for them before it puts
// the window where it was.
test('comes back to where the person was in the list, by Back and by Forward', { tag: '@browsers' }, async ({ page }) => {
  await lateFigures(page)
  // Short enough for the list to scroll.
  await page.setViewportSize({ width: 1280, height: 500 })
  await signIn(page, people.admin.subject)
  await page.goto('/settings/members')
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Projects', exact: true }).click()
  await expect(rows(page).first()).toBeVisible()
  await expect(page.locator('[data-loading]')).toHaveCount(0)

  const opened = rows(page).nth(5)
  await opened.evaluate(element => element.scrollIntoView({ block: 'center' }))
  // Where the person was is where the window is as the link is followed: a click that is refused at first scrolls the
  // list before each new try.
  await page.evaluate(() => {
    document.addEventListener('click', () => Object.assign(window, { leftAt: window.scrollY }), { capture: true, once: true })
  })
  await opened.getByRole('heading').getByRole('link').click()
  await expect(page).toHaveURL(/\/projects\/[^/]+$/)
  const place = await page.evaluate(() => (window as unknown as { leftAt: number }).leftAt)
  expect(place, 'the window has scrolled down the list').toBeGreaterThan(200)
  const back = async () => {
    await expect(rows(page).first()).toBeVisible()
    await expect(page.locator('[data-loading]')).toHaveCount(0)
    await expect.poll(async () => Math.abs(await page.evaluate(() => window.scrollY) - place), { message: `the window is where it was, ${place} px down` }).toBeLessThanOrEqual(1)
  }

  await page.goBack()
  await back()

  // Forward comes to the page as Back does: left by Back for the page before it, then asked for again.
  await page.goBack()
  await expect(page).toHaveURL(/\/settings\/members$/)
  await expect(page.getByRole('heading', { name: 'Members', level: 1 })).toBeVisible()
  await page.goForward()
  await back()
})

test('adds a project from the dialog, prefilled from its repository, and opens its dashboard', async ({ page }) => {
  const tag = freshSlug('added').toLowerCase()
  const slug = `e2e-${tag}`
  await openProjects(page)

  await page.getByRole('button', { name: 'Add a project', exact: true }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Add a project', exact: true })
  await expect(dialog).toBeVisible()
  await expect(page).toHaveURL(/:\d+\/#add-project$/)
  await dialog.getByLabel('Repository').fill(`https://code.example.com/e2e/${tag}`)
  await expect(dialog.getByLabel('Name')).toHaveValue(tag)
  await expect(dialog.getByLabel('Slug')).toHaveValue(slug)
  await expect(dialog.getByLabel('Default branch')).toHaveValue('main')
  await dialog.getByRole('button', { name: 'Add the project', exact: true }).click()

  await expect(page).toHaveURL(new RegExp(`/projects/${slug}$`))
  await expect(page.getByText(`Added ${tag}.`)).toBeVisible()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Waiting for a first run')
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Settings', exact: true })).toBeVisible()
})

test('says under the slug that another project has it, and keeps the dialog open', async ({ page }) => {
  const slug = freshSlug('taken')
  await newProject(admin, slug)
  await openProjects(page)

  await page.getByRole('button', { name: 'Add a project', exact: true }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Add a project', exact: true })
  await dialog.getByLabel('Repository').fill(`https://code.example.com/e2e/${slug}`)
  await dialog.getByLabel('Slug').fill(slug)
  await dialog.getByRole('button', { name: 'Add the project', exact: true }).click()

  await expect(dialog.getByText(`Another project of the organization is called ${slug}.`)).toBeVisible()
  await expect(dialog.getByLabel('Slug')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(page).toHaveURL(/:\d+\/$/)
})

test('opens the add dialog at the address #add-project, which /projects leads to too, for an admin only', async ({ page }) => {
  await newProject(admin, freshSlug('hashed'))
  await signIn(page, people.admin.subject)
  await page.goto('/projects#add-project')
  await expect(page.getByRole('dialog', { name: 'Add a project', exact: true })).toBeVisible()
  await expect(page).toHaveURL(/:\d+\/#add-project$/)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(page).toHaveURL(/:\d+\/$/)
  await expect(page.getByRole('button', { name: 'Add a project', exact: true })).toBeFocused()

  await page.context().clearCookies()
  await openProjects(page, people.viewer.subject)
  await page.goto('/#add-project')
  await expect(rows(page).first()).toBeVisible()
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Add a project' })).toBeHidden()
})

test('edits a project\'s name and default branch, and keeps its slug', async ({ page }) => {
  const slug = freshSlug('edited')
  await newProject(admin, slug)
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/settings`)

  const name = page.getByLabel('Name', { exact: true })
  await expect(name).toHaveValue(slug)
  // The slug is read, not edited: the lead of Details names it, and there is no field.
  await expect(page.getByLabel('Slug', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Details', exact: true }).getByText(`The slug names the project in addresses and in CI's trust, and never changes: ${slug}.`)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  await name.fill(`${slug} renamed`)
  await page.getByLabel('Default branch', { exact: true }).fill('trunk')
  await page.getByRole('button', { name: 'Save changes' }).click()

  await expect(page.getByText('Saved.', { exact: true })).toBeVisible()
  const read = await (await admin.get(`/v1/projects/${slug}`)).json() as { slug: string, name: string, defaultBranch: string }
  expect(read).toMatchObject({ slug, name: `${slug} renamed`, defaultBranch: 'trunk' })
})

test('archives a project after a question, takes it back with Undo, and finds it again on the Archived tab', async ({ page }) => {
  const slug = freshSlug('archived')
  await newProject(admin, slug)
  await openProjects(page)
  await findRow(page, slug)

  // Cancel archives nothing.
  const asking = await archiveFromRow(page, slug)
  await expect(asking).toContainText('Its findings, runs and decisions stay readable.')
  await asking.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(asking).toBeHidden()
  await expect(row(page, slug)).toBeVisible()
  await expect(page.getByRole('button', { name: `Actions for ${slug}`, exact: true })).toBeFocused()

  // Archive does, and the toast takes it back.
  await (await archiveFromRow(page, slug)).getByRole('button', { name: 'Archive', exact: true }).click()
  await expect(page.getByText(`Archived ${slug}.`)).toBeVisible()
  await expect(row(page, slug)).toBeHidden()
  await expect(search(page)).toBeFocused()
  await page.getByRole('button', { name: 'Undo', exact: true }).click()
  await expect(page.getByText(`Restored ${slug}.`)).toBeVisible()
  await expect(row(page, slug)).toBeVisible()
  expect(((await (await admin.get(`/v1/projects/${slug}`)).json()) as { archivedAt?: string }).archivedAt).toBeUndefined()

  // Archived again, it is on its own tab.
  await (await archiveFromRow(page, slug)).getByRole('button', { name: 'Archive', exact: true }).click()
  await expect(page.getByText(`Archived ${slug}.`)).toBeVisible()
  await page.getByRole('tab', { name: /^Archived \(/ }).click()
  await expect(row(page, slug)).toBeVisible()
  await expect(row(page, slug).getByText('archived', { exact: true })).toBeVisible()
})

test('restores an archived project from the banner on its pages', async ({ page }) => {
  const slug = freshSlug('restored')
  await newProject(admin, slug)
  await archiveProject(admin, slug)
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/runs`)

  const banner = page.locator('[data-slot="archive-banner"]')
  await expect(banner).toContainText('This project is archived: it reads as it was and takes no new result.')
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Dashboard', exact: true }).click()
  await expect(banner).toBeVisible()
  await banner.getByRole('button', { name: 'Restore', exact: true }).click()

  await expect(page.getByText(`Restored ${slug}.`)).toBeVisible()
  await expect(banner).toBeHidden()
})

test('restores an archived project from its row menu', async ({ page }) => {
  const slug = freshSlug('menu')
  await newProject(admin, slug)
  await archiveProject(admin, slug)
  await openProjects(page)
  await page.getByRole('tab', { name: /^Archived \(/ }).click()
  await findRow(page, slug)

  await openRowMenu(page, slug)
  await page.getByRole('menuitem', { name: 'Restore', exact: true }).click()

  await expect(page.getByText(`Restored ${slug}.`)).toBeVisible()
  await expect(row(page, slug)).toBeHidden()
})

test('searches by name, slug or repository, and says when none matches', async ({ page }) => {
  const slug = freshSlug('searched')
  await newProject(admin, slug)
  await openProjects(page)

  await search(page).fill(slug.toUpperCase())
  await expect(rows(page)).toHaveCount(1)
  await expect(row(page, slug)).toBeVisible()
  await expect(row(page, slug).getByRole('link', { name: `code.example.com/example/${slug}` })).toHaveAttribute('href', `https://code.example.com/example/${slug}`)

  await search(page).fill(`code.example.com/example/${slug}`)
  await expect(row(page, slug)).toBeVisible()

  await search(page).fill(`${slug}-nothing`)
  await expect(page.getByText(`No project matches “${slug}-nothing”.`)).toBeVisible()
  await page.getByRole('button', { name: 'Clear the search', exact: true }).click()
  await expect(search(page)).toHaveValue('')
  await expect(rows(page).first()).toBeVisible()
})

test('shows a viewer the projects and their settings with no control of an admin\'s', async ({ page }) => {
  const slug = freshSlug('viewed')
  await newProject(admin, slug)
  await openProjects(page, people.viewer.subject)
  await findRow(page, slug)

  await expect(page.getByRole('button', { name: 'Add a project' })).toBeHidden()
  await openRowMenu(page, slug)
  await expect(page.getByRole('menuitem', { name: 'Settings', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: /^(Archive|Restore)/ })).toHaveCount(0)
  await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()

  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/settings$`))
  await expect(page.getByRole('region', { name: 'Details', exact: true })).toContainText(slug)
  await expect(page.getByRole('button', { name: 'Save changes' })).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Archive', exact: true })).toHaveCount(0)
})

test('refuses a result sent to an archived project, in the platform\'s words, and takes it again once restored', async () => {
  const slug = freshSlug('refused')
  await newProject(admin, slug)
  await archiveProject(admin, slug)

  const refused = await upload(admin, slug, resultFile('minimal'))
  expect(refused.status()).toBe(409)
  expect(await refused.json()).toMatchObject({ code: 'project.archived', title: `${slug} is archived: it takes no new result.` })

  const restored = await admin.post(`/v1/projects/${slug}/restore`, { headers: { 'X-Quorum-Platform': '1' } })
  expect(restored.ok()).toBe(true)
  const stored = await upload(admin, slug, resultFile('minimal'))
  expect(stored.status(), await stored.text()).toBe(201)
})

test('breaks a repository link after a slash or a hyphen at 375 px and 320 px, never inside a word, and names it by its whole address', async ({ page }) => {
  const slug = freshSlug('checkoutservicenamed')
  await newProject(admin, slug)
  await openProjects(page)
  await findRow(page, slug)

  const address = `code.example.com/example/${slug}`
  const link = page.getByRole('link', { name: address, exact: true })
  for (const width of [375, 320]) {
    await page.setViewportSize({ width, height: 800 })
    await expect(link).toBeVisible()
    // Each word between a slash or a hyphen is one box on one line, or the link broke inside it.
    const broken = await link.evaluate((anchor) => {
      const walker = document.createTreeWalker(anchor, NodeFilter.SHOW_TEXT)
      const words: string[] = []
      for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
        for (const word of (node.textContent ?? '').matchAll(/[^/-]+/g)) {
          const range = document.createRange()
          range.setStart(node, word.index)
          range.setEnd(node, word.index + word[0].length)
          if (range.getClientRects().length > 1) {
            words.push(word[0])
          }
        }
      }
      return words
    })
    expect(broken, `at ${width} px`).toEqual([])
    expect((await link.boundingBox())!.height, `at ${width} px`).toBeGreaterThan(30)
  }
})

const attention = (page: Page) => page.getByRole('region', { name: 'What else needs a person', exact: true })
const grouped = (n: number) => n.toLocaleString('en')
// The sentence under the headline writes the first twelve numbers in letters.
const written = (n: number) => ['Zero', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve'][n] ?? grouped(n)
const sentences = (page: Page) => page.getByRole('main').locator('header p').first()

test.describe('its figures', () => {
  const projects: string[] = []
  let hostile: string
  const refusal = { code: 'result.invalid', title: 'The result does not match its schema.' }

  test.beforeAll(async () => {
    for (const [prefix, file] of [['figures-a', 'all-profiles'], ['figures-b', 'minimal']] as const) {
      const slug = freshSlug(prefix)
      await newProject(admin, slug)
      const stored = await upload(admin, slug, resultFile(file))
      expect(stored.status(), await stored.text()).toBe(201)
      projects.push(slug)
    }
    const [first] = await queueOf(admin, projects[0]!)
    await decide(admin, projects[0]!, first!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })
    // A suppressed finding beside the unreviewed one of the first project, and findings shown 20 days in the second, so
    // that each figure compared below is of something.
    const [kept] = await queueOf(admin, projects[0]!, 'list:kept')
    await decide(admin, projects[0]!, kept!.number, { axis: 'suppression', value: 'suppressed', recheck: 'row', elapsedMs: 4000 })
    ageFindings(projects[1]!, 20)

    hostile = freshSlug('figures-hostile')
    await newProject(admin, hostile)
    const stored = await upload(admin, hostile, resultFile('hostile'))
    expect(stored.status(), await stored.text()).toBe(201)
    refuseRun(hostile, 1, refusal)
  })

  async function groupsByProject() {
    const read = await (await admin.get('/v1/stats/open?by=project')).json() as { groups: Array<{ key: string, suppressed: { count: number }, unreviewed: { count: number } }> }
    return new Map(read.groups.map(group => [group.key, group]))
  }

  test('says in its headline and sentences what the platform counts', async ({ page }) => {
    const listed = await (await admin.get('/v1/projects')).json() as Array<{ archivedAt?: string, counts?: { undecided: { count: number } } }>
    const waiting = listed.filter(project => project.archivedAt === undefined && (project.counts?.undecided.count ?? 0) > 0)
    const findings = waiting.reduce((sum, project) => sum + project.counts!.undecided.count, 0)
    const read = await (await admin.get('/v1/stats/summary')).json() as { judgedLast7Days: number, noDecisionAfter14Days: { count: number, of: number }, runsLast7Days: { count: number } }
    expect(read.runsLast7Days.count, 'the uploads of this file were received this week').toBeGreaterThanOrEqual(3)
    expect(waiting.length, 'the uploads of this file wait in their projects').toBeGreaterThanOrEqual(2)
    await openProjects(page)
    await expect(page.locator('[data-loading]')).toHaveCount(0)

    await expect(page.getByRole('heading', { level: 1 })).toHaveText(`${grouped(findings)} findings wait in ${grouped(waiting.length)} projects`)
    await expect(sentences(page)).toContainText(`${written(read.runsLast7Days.count)} runs came in the last 7 days.`)
    await expect(page.locator('[data-week]')).toHaveText(new RegExp(`^${grouped(read.judgedLast7Days)} judged in the last 7 days, .+\\.$`))

    // The findings nobody decided for 14 days are the first line of what needs a person, which opens them across every project.
    const { count, of } = read.noDecisionAfter14Days
    expect(count, 'the findings of this file\'s second project were shown 20 days').toBeGreaterThan(0)
    const stale = attention(page).getByRole('listitem').first()
    await expect(stale).toContainText(`${grouped(count)} ${count === 1 ? 'has' : 'have'} had no decision for 14 days, of ${grouped(of)} shown that long`)
    await expect(stale.getByRole('link')).toHaveAttribute('href', '/findings?q=status:open+judgement:undecided+age:14-')
  })

  test('says under each row\'s counts what the platform counts as suppressed and unreviewed', async ({ page }) => {
    const groups = await groupsByProject()
    const { suppressed } = await (await admin.get('/v1/stats/summary')).json() as { suppressed: number }
    await openProjects(page)
    await expect(page.locator('[data-loading]')).toHaveCount(0)

    // Every active project has its row while nothing is searched for, so the rows add up to the platform's count.
    const said = await rows(page).locator('[data-others]').allTextContents()
    const inRows = said.map(line => /([\d,]+) suppressed/.exec(line)?.[1] ?? '0').reduce((sum, figure) => sum + Number(figure.replaceAll(',', '')), 0)
    expect(inRows).toBe(suppressed)

    expect([groups.get(projects[0]!)!.suppressed.count, groups.get(projects[0]!)!.unreviewed.count], 'the first project holds one of each').toEqual([1, 1])
    for (const slug of [...projects, hostile]) {
      await findRow(page, slug)
      const { suppressed: held, unreviewed } = groups.get(slug)!
      const words = [held.count > 0 ? `${grouped(held.count)} suppressed` : '', unreviewed.count > 0 ? `${grouped(unreviewed.count)} unreviewed` : ''].filter(part => part !== '').join(', ')
      if (words === '') {
        await expect(row(page, slug).locator('[data-others]')).toHaveCount(0)
      } else {
        await expect(row(page, slug).locator('[data-others]')).toHaveText(words)
      }
    }
  })

  test('lists as many findings as each count of a row says', async ({ page }) => {
    const groups = await groupsByProject()
    await openProjects(page)
    const linked: Array<{ slug: string, href: string, number: number }> = []
    for (const slug of projects) {
      await findRow(page, slug)
      // The project's name opens its dashboard.
      await expect(row(page, slug).getByRole('link', { name: slug, exact: true })).toHaveAttribute('href', `/projects/${slug}`)
      // What waits and what is open, then the suppressed and the unreviewed where there are some.
      const { suppressed, unreviewed } = groups.get(slug)!
      const counts = row(page, slug).locator('[data-waits] a')
      await expect(counts).toHaveCount(2 + [suppressed, unreviewed].filter(each => each.count > 0).length)
      for (const link of await counts.all()) {
        const figure = /\d[\d,]*/.exec((await link.textContent())!)![0]
        linked.push({ slug, href: (await link.getAttribute('href'))!, number: Number(figure.replaceAll(',', '')) })
      }
    }

    for (const { slug, href, number } of linked) {
      expect(href, 'a count opens its own project\'s queue').toContain(`/projects/${slug}/findings`)
      await page.goto(href)
      await expect(page.locator('p[aria-live="polite"]')).toHaveText(new RegExp(`^${number} of \\d+$`))
    }
  })

  test('lists a run refused when it was read, as text that opens the run', async ({ page }) => {
    await openProjects(page)
    const line = attention(page).locator('li', { hasText: `Run #1 of ${hostile} was refused when read: ${refusal.title}` })

    await expect(line).toHaveCount(1)
    await line.getByRole('link', { name: 'Open run #1', exact: true }).click()

    await expect(page).toHaveURL(new RegExp(`/projects/${hostile}/runs/1$`))
    await expect(page.getByRole('heading', { name: 'Run #1 was refused when read', exact: true })).toBeVisible()
    await expect(page.getByRole('main').getByText(refusal.title, { exact: true })).toBeVisible()
  })
})

// The shell's list of projects is read again when a person moves on, so a result uploaded in the app is on the projects
// page the next time it is opened, with no reload of the page. It needs a platform of its own, whose projects have no
// run: the shared server's other projects hold runs.
test.describe('after an upload made in the app', () => {
  let stack: Stack
  let slug: string

  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
    const own = await signedIn(playwright, people.admin.subject, stack.appURL)
    slug = freshSlug('uploaded')
    await newProject(own, slug)
    await own.dispose()
  })

  test.afterAll(async () => {
    await stack?.stop()
  })

  test('counts the run in its row and its sentence, once a result was uploaded', async ({ page }) => {
    await signIn(page, people.admin.subject, stack.appURL)
    await page.goto(`${stack.appURL}/`)
    await expect(row(page, slug)).toContainText('No run yet')
    await expect(page.getByText('No run yet in any project.').first()).toBeVisible()

    // The app is moved through its own links, so that the page is never loaded again.
    await row(page, slug).getByRole('link', { name: slug, exact: true }).click()
    const nav = page.getByRole('navigation', { name: 'Main' })
    await nav.getByRole('link', { name: 'Upload' }).click()
    await expect(page.getByRole('heading', { name: 'Upload a result' })).toBeVisible()
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(resultFile('minimal'))
    await expect(page.getByRole('main').getByRole('status')).toContainText(`Stored run #1 of ${slug}`)

    await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()

    await expect(row(page, slug)).toContainText('Run #1')
    await expect(sentences(page)).toContainText('One run came in the last 7 days.')
    await expect(page.getByText('No run yet in any project.')).toHaveCount(0)
  })
})

// The first run, in the local mode, on a platform no one has used: the admin signs in with the console's code, adds the
// first repository from the page, lands on its dashboard with the three steps (the first one done), and uploads a first
// result, which takes them away. The projects page counts the one project at once.
test.describe('the first run, on a platform of its own, in the local mode', () => {
  let stack: Stack

  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
  })

  test.afterAll(async () => {
    await stack?.stop()
  })

  test('guides the first project from an empty platform to its first read run', async ({ page }) => {
    const steps = page.getByRole('region', { name: 'Three steps to a first judgement', exact: true })
    const titles = ['Add a repository', 'Send a first result', 'Read and judge']

    await page.goto(stack.appURL)
    await page.getByLabel('One-time code').fill(await stack.code())
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()

    // The three steps, the repository form in the first, and the foot's line.
    await expect(page.getByRole('heading', { name: 'No project yet', level: 1 })).toBeVisible()
    await expect(steps.getByRole('heading', { level: 2 })).toHaveText(titles)
    await expect(page.locator('p[data-first-run-foot]')).toHaveText('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: a one-time code on this machine')
    await expect(steps.getByText('done', { exact: true })).toHaveCount(0)

    await steps.getByLabel('Repository').fill('https://code.example.com/acme/payments')
    await expect(steps.getByLabel('Name')).toHaveValue('payments')
    await expect(steps.getByLabel('Slug')).toHaveValue('acme-payments')
    await steps.getByRole('button', { name: 'Add the project', exact: true }).click()

    // The new project's dashboard, waiting for its first run, with the steps under its head and their first one done.
    await expect(page).toHaveURL(`${stack.appURL}/projects/acme-payments`)
    await expect(page.getByRole('heading', { name: 'Waiting for a first run', level: 1 })).toBeVisible()
    await expect(steps.getByRole('heading', { level: 3 })).toHaveText(titles)
    await expect(page.getByRole('main').getByRole('link', { name: 'Upload a result' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'What else needs a person', exact: true })).toHaveCount(0)
    await expect(steps.locator('li').first()).toContainText('done')
    await expect(steps.locator('li').first()).toContainText('code.example.com/acme/payments, on main.')
    await expect(steps.locator('li').nth(1)).not.toContainText('done')
    await expect(page.getByRole('button', { name: 'payments' })).toBeVisible()

    // The projects page, reached from the app's own link, counts the one project: never no project at all.
    await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Nothing waits in your project')
    await expect(row(page, 'payments')).toContainText('No run yet')

    // A first result, uploaded from the project's own page, takes the steps away once the dashboard reads the run.
    await row(page, 'payments').getByRole('link', { name: 'payments', exact: true }).click()
    const nav = page.getByRole('navigation', { name: 'Main' })
    await nav.getByRole('link', { name: 'Upload' }).click()
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(resultFile('all-profiles'))
    await expect(page.getByRole('main').getByRole('status')).toContainText('Stored run #1 of payments')

    await nav.getByRole('link', { name: 'Dashboard' }).click()
    await expect(page.locator('[data-last]')).toContainText('Run #1')
    await expect(steps).toHaveCount(0)
  })
})

// A page loaded cold draws its first graph with no error from the page: the charts' chunk and what the pages share are
// fetched and run for the first time. The project it draws is this describe's own, so that no other spec's data is needed.
test.describe('on a cold load', () => {
  test.beforeAll(async () => {
    const slug = freshSlug('cold')
    await newProject(admin, slug)
    const stored = await upload(admin, slug, resultFile('minimal'))
    expect(stored.status(), await stored.text()).toBe(201)
  })

  test('draws its graphs, with no error from the page', async ({ page }) => {
    const failures: string[] = []
    page.on('pageerror', error => failures.push(`pageerror: ${error.message}`))
    page.on('console', (message) => {
      if (message.type() === 'error') {
        failures.push(`console: ${message.text()}`)
      }
    })

    await openProjects(page)
    await expect(page.getByRole('figure', { name: 'How long they have waited' })).toBeVisible()

    expect(failures).toEqual([])
  })
})
