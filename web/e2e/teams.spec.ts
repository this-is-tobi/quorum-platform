import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { changedResult, decisionsOf, expect, freshSlug, giveProjectRole, newProject, newTeam, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { main, people } from './server'
import { switcherOf } from './views'

// A person whose roles are on projects alone, in Chromium: each page shows what they may do of the project it shows, and says
// nothing of a project they hold no role on. The admin adds projects of its own to each test and gives the roles through the API.
// The last test gives and takes a role through a team, on the pages, in the three engines.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
})

test.afterAll(async () => {
  await admin.dispose()
})

async function projectWith(prefix: string): Promise<string> {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  const stored = await upload(admin, slug, resultFile('all-profiles'))
  expect(stored.status(), await stored.text()).toBe(201)
  return slug
}

const bar = (page: Page) => page.getByRole('region', { name: 'Selected findings' })

test('shows a person what they may do on each project they hold a role on, and nothing of any other', async ({ page, playwright }) => {
  const [decided, readAlone, hidden] = [await projectWith('outsider-triager'), await projectWith('outsider-viewer'), await projectWith('outsider-none')]
  await giveProjectRole(playwright, admin, decided, people.outsider.subject, 'triager')
  await giveProjectRole(playwright, admin, readAlone, people.outsider.subject, 'viewer')
  await signIn(page, people.outsider.subject)

  // The projects page and the switcher hold the two projects, and offer no project to add: that is the organization's.
  await page.goto('/')
  await expect(page.getByRole('main').getByRole('link', { name: decided, exact: true }).first()).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: readAlone, exact: true }).first()).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link')).toHaveText(['Projects', 'Findings'])
  await expect(page.getByText('Add a project', { exact: true })).toHaveCount(0)
  await page.goto(`/projects/${decided}/runs`)
  await switcherOf(page).click()
  await expect(page.getByRole('option', { name: decided })).toBeVisible()
  await expect(page.getByRole('option', { name: readAlone })).toBeVisible()
  await expect(page.getByText('Add a project', { exact: true })).toHaveCount(0)
  await expect(page.getByText(hidden)).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: people.outsider.name }).click()
  await expect(page.getByRole('menu')).toContainText(/a role on \d+ projects/)

  // A dashboard offers the upload where they may upload.
  await page.goto(`/projects/${decided}`)
  await expect(page.getByRole('link', { name: 'Upload a result', exact: true })).toBeVisible()
  await page.goto(`/projects/${readAlone}`)
  await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Upload a result', exact: true })).toHaveCount(0)

  // A finding is decided on one, and on the other says who can.
  const finding = (await queueOf(admin, decided))[0]!.number
  await page.goto(`/projects/${decided}/findings/${finding}`)
  await page.getByRole('radio', { name: 'True', exact: true }).click()
  await page.getByRole('button', { name: 'Record it as true', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Set undecided', exact: true })).toBeVisible()
  expect((await decisionsOf(admin, decided, finding))[0]).toMatchObject({ value: 'true', decider: { name: people.outsider.name } })
  await page.goto(`/projects/${readAlone}/findings/${(await queueOf(admin, readAlone))[0]!.number}`)
  await expect(page.getByText('Your role, viewer, cannot triage: a triager or an admin can.', { exact: true })).toBeVisible()

  // A project they hold no role on is one that does not exist.
  const noSuch = async (slug: string) => {
    await page.goto(`/projects/${slug}`)
    await expect(page.getByRole('main').getByText(/^No such project: /)).toBeVisible()
    return (await page.getByRole('main').textContent())!.replaceAll(slug, '<slug>')
  }
  expect(await noSuch(hidden)).toBe(await noSuch(freshSlug('outsider-absent')))
})

/** A project whose findings, as many as asked, are all in the file: what a filter across projects tells them by. */
async function projectOf(prefix: string, file: string, findings: number): Promise<string> {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  const stored = await upload(admin, slug, changedResult('minimal', (result) => {
    const [base] = result.kept as Array<Record<string, unknown>>
    result.kept = Array.from({ length: findings }, (_, index) => ({ ...base, file, fingerprint: `${(index + 1).toString(16).padStart(16, '0')}:1` }))
  }))
  expect(stored.status(), await stored.text()).toBe(201)
  return slug
}

test('decides across projects the findings a person may, and leaves the others as they are', async ({ page, playwright }) => {
  const file = `src/${freshSlug('bulk')}.ts`
  const [decided, readAlone] = [await projectOf('outsider-bulk', file, 3), await projectOf('outsider-bulk-read', file, 2)]
  await giveProjectRole(playwright, admin, decided, people.outsider.subject, 'triager')
  await giveProjectRole(playwright, admin, readAlone, people.outsider.subject, 'viewer')
  await signIn(page, people.outsider.subject)

  await page.goto(`/findings?q=status:open+file:${file}`)
  await expect(page.locator('tbody tr[data-key]')).toHaveCount(5)
  await expect(page.getByRole('button', { name: /^Triage #/ })).toHaveCount(3)
  await page.getByRole('checkbox', { name: 'Select all shown', exact: true }).click()
  await expect(bar(page)).toContainText('3 of 5 selected: you cannot decide 2 of them.')
  await bar(page).getByRole('button', { name: 'True', exact: true }).click()

  await expect(page.getByRole('region', { name: /Notifications/ }).getByText('Recorded true on 3 findings.', { exact: true })).toBeVisible()
  expect(await queueOf(admin, decided, 'judgement:true')).toHaveLength(3)
  expect(await queueOf(admin, readAlone, 'judgement:undecided')).toHaveLength(2)
})

test('keeps a team\'s long slug inside the window at 375 px, in the line that leads back to the teams', async ({ page }) => {
  // As long as a slug gets, with few places where a line could break.
  const slug = freshSlug('team').padEnd(64, 'w')
  await newTeam(admin, { slug, name: 'Payments' }, [], {})
  await page.setViewportSize({ width: 375, height: 800 })
  await signIn(page, people.admin.subject)
  await page.goto(`/settings/teams/${slug}`)

  await expect(page.locator('[data-here]')).toHaveText(slug)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  await page.getByRole('main').getByRole('link', { name: 'Teams', exact: true }).click()
  await expect(page).toHaveURL('/settings/teams')
})

// The wires are measured from what the engine laid out.
test('joins a team\'s people to its projects by wires from 940 px, and draws none where one sheet is under the other', async ({ page, playwright }) => {
  const projects = [freshSlug('wired'), freshSlug('wired')]
  for (const project of projects) {
    await newProject(admin, project)
  }
  await (await signedIn(playwright, people.outsider.subject)).dispose()
  const slug = freshSlug('team-wired')
  await newTeam(admin, { slug, name: 'Wired' }, [people.admin.subject, people.outsider.subject], { [projects[0]!]: 'viewer', [projects[1]!]: 'viewer' })

  await signIn(page, people.admin.subject)
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto(`/settings/teams/${slug}`)
  const wires = page.getByRole('main').locator('svg[data-wires]')
  // The line beside the people, and a wire to each project.
  await expect(wires.locator('path')).toHaveCount(3)
  await expect(wires).toHaveAttribute('aria-hidden', 'true')

  // Each ring is on the edge of its sheet, at the middle of its row.
  const sheets = await page.getByRole('main').locator('[data-sheet]').all()
  const rows = [...await page.getByRole('main').locator('li[data-person]').all(), ...await page.getByRole('main').locator('li[data-project]').all()]
  const [ofPeople, ofProjects] = [(await sheets[0]!.boundingBox())!, (await sheets[1]!.boundingBox())!]
  const rings = await wires.locator('circle').all()
  expect(rings).toHaveLength(4)
  for (const [at, ring] of rings.entries()) {
    const [drawn, row] = [(await ring.boundingBox())!, (await rows[at]!.boundingBox())!]
    const edge = at < 2 ? ofPeople.x + ofPeople.width : ofProjects.x
    expect(Math.abs(drawn.x + drawn.width / 2 - edge), `the ring of row ${at} across`).toBeLessThanOrEqual(1)
    expect(Math.abs(drawn.y + drawn.height / 2 - (row.y + row.height / 2)), `the ring of row ${at} down`).toBeLessThanOrEqual(1)
  }

  await page.setViewportSize({ width: 939, height: 800 })
  await expect(wires).toHaveCount(0)
  await page.setViewportSize({ width: 940, height: 800 })
  await expect(wires.locator('path')).toHaveCount(3)

  // At the foot of each sheet the selects and the button stand on one line, from 640px and where the two sheets are narrowest.
  const forms = page.getByRole('main').locator('[data-sheet] form')
  await expect(forms).toHaveCount(2)
  for (const width of [640, 940]) {
    await page.setViewportSize({ width, height: 800 })
    for (const [at, form] of (await forms.all()).entries()) {
      const middles = await form.locator('select, button').evaluateAll(controls => controls.map(control => control.getBoundingClientRect()).map(box => box.top + box.height / 2))
      expect(Math.max(...middles) - Math.min(...middles), `the foot of sheet ${at} at ${width} px`).toBeLessThanOrEqual(2)
    }
  }
})

/** How far the words a select shows pass the room the engine gives them: they are all that says its name to the eye. */
function cutBy(select: Locator) {
  return select.evaluate((element) => {
    const { fontWeight, fontSize, fontFamily, paddingLeft, paddingRight } = getComputedStyle(element)
    const pen = document.createElement('canvas').getContext('2d')!
    pen.font = `${fontWeight} ${fontSize} ${fontFamily}`
    const room = element.clientWidth - Number.parseFloat(paddingLeft) - Number.parseFloat(paddingRight)
    return pen.measureText((element as HTMLSelectElement).selectedOptions[0]!.text.trim()).width - room
  })
}

test('keeps the words of the selects at its foot whole, and a refused role where it was', { tag: '@browsers' }, async ({ page, playwright }) => {
  const project = freshSlug('team-room')
  await newProject(admin, project)
  // A project the team has no role on, and a person it does not hold, so that both forms are there.
  await newProject(admin, freshSlug('team-free'))
  await (await signedIn(playwright, people.outsider.subject)).dispose()
  const slug = freshSlug('team-room')
  await newTeam(admin, { slug, name: 'Room' }, [people.admin.subject], { [project]: 'viewer' })
  await signIn(page, people.admin.subject)
  await page.goto(`/settings/teams/${slug}`)

  const selects = { 'Choose a person': 'Add a person', 'Choose a project': 'Give it a role on' }
  for (const width of [320, 640, 940, 1360]) {
    await page.setViewportSize({ width, height: 800 })
    for (const [words, name] of Object.entries(selects)) {
      const select = page.getByRole('combobox', { name, exact: true })
      await expect(select).toBeVisible()
      // At 940, where the sheets are narrowest, 10px to spare: a scrollbar that takes room takes about 8 from the column.
      const spare = width === 940 ? 10 : 0
      expect.soft(await cutBy(select), `${words} at ${width} px`).toBeLessThanOrEqual(-spare)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  }

  await page.route(`**/v1/projects/${project}/teams/${slug}`, route => route.fulfill({
    status: 403,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 403, code: 'authz.denied', title: 'Your role cannot do this.' }),
  }))
  const held = page.getByRole('combobox', { name: `Role on ${project}: viewer`, exact: true })
  const refusal = page.getByRole('main').getByRole('alert')
  for (const width of [940, 1360]) {
    await page.setViewportSize({ width, height: 800 })
    await page.reload()
    const before = (await held.boundingBox())!
    await held.selectOption('admin')
    await expect(refusal).toBeVisible()
    await expect(held).toBeFocused()
    const after = (await held.boundingBox())!
    expect(Math.abs(after.x + after.width - (before.x + before.width)), `the select's right edge at ${width} px`).toBeLessThanOrEqual(1)
    expect(Math.abs(after.y - before.y), `the select's height in the page at ${width} px`).toBeLessThanOrEqual(1)
    // The refusal is under the select, and ends where it ends.
    const said = (await refusal.boundingBox())!
    expect(said.y).toBeGreaterThanOrEqual(after.y + after.height)
    expect(Math.abs(said.x + said.width - (after.x + after.width))).toBeLessThanOrEqual(1)
    await expect(refusal).toHaveCSS('text-align', 'right')
  }
})

test('gives a person a project through a team, and takes it away with the team', { tag: '@browsers' }, async ({ page, browser, playwright }) => {
  const project = freshSlug('team-project')
  await newProject(admin, project)
  // A person is there to be added once they signed in.
  await (await signedIn(playwright, people.outsider.subject)).dispose()
  const slug = freshSlug('team')
  const name = `Payments ${slug}`
  const toast = (words: string) => page.getByRole('region', { name: /Notifications/ }).getByText(words, { exact: true })
  const card = (label: string) => page.getByRole('region', { name: label, exact: true })

  await signIn(page, people.admin.subject)
  await page.goto('/')
  await page.getByRole('link', { name: 'Teams', exact: true }).click()
  await page.getByRole('button', { name: 'New team', exact: true }).click()
  await expect(page.getByLabel('Name', { exact: true })).toBeFocused()
  await page.keyboard.type(name)
  await expect(page.getByLabel('Slug', { exact: true })).toHaveValue(`payments-${slug}`)
  await page.getByLabel('Slug', { exact: true }).fill(slug)
  await page.keyboard.press('Enter')
  await expect(toast(`Created ${name}.`)).toBeVisible()
  await expect(page).toHaveURL(`/settings/teams/${slug}`)

  const person = page.getByLabel('Add a person', { exact: true })
  await person.selectOption({ label: (await person.locator('option', { hasText: people.outsider.name }).textContent())!.trim() })
  await card('People').getByRole('button', { name: 'Add', exact: true }).click()
  await expect(toast(`${people.outsider.name} is in ${name} now.`)).toBeVisible()
  await expect(card('People').getByRole('listitem').filter({ hasText: people.outsider.name })).toBeVisible()
  await page.getByLabel('Give it a role on', { exact: true }).selectOption(project)
  await card('Projects').getByRole('button', { name: 'Give', exact: true }).click()
  await expect(toast(`${name} is now viewer on ${project}.`)).toBeVisible()
  await expect(page.getByRole('main').getByRole('heading', { level: 2 })).toHaveText(['1 person', 'holds a role on 1 project'])

  // The project says where the role comes from.
  await page.goto(`/projects/${project}/settings`)
  await page.getByRole('link', { name: 'Members', exact: true }).and(page.locator(`[href="/projects/${project}/settings/members"]`)).click()
  const row = card('People').getByRole('row', { name: people.outsider.name })
  await expect(row).toContainText(`the team ${name}`)
  await expect(row.getByRole('combobox')).toHaveValue('no role here')
  // The select is described by what the person holds and from where, each after its column's word, which a stacked table hides from the eye alone.
  const described = `Holds viewer From the team ${name}`
  await expect(row.getByRole('combobox')).toHaveAccessibleDescription(described)
  const wide = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: wide.height })
  await expect(row.getByRole('combobox')).toHaveAccessibleDescription(described)
  await page.setViewportSize(wide)

  const theirs = await browser.newContext({ baseURL: main.appURL })
  try {
    const other = await theirs.newPage()
    await signIn(other, people.outsider.subject)
    await other.goto(`/projects/${project}`)
    await expect(other.getByRole('main').getByRole('heading', { level: 1 })).toHaveText('Waiting for a first run')

    await page.goto(`/settings/teams/${slug}`)
    await page.getByRole('button', { name: 'Delete the team', exact: true }).click()
    const question = page.getByRole('alertdialog', { name: `Delete ${name}?`, exact: true })
    await expect(question).toContainText('1 person loses the role it gives them on 1 project. The roles they hold otherwise stay.')
    await question.getByRole('button', { name: 'Delete the team', exact: true }).click()
    await expect(toast(`Deleted ${name}.`)).toBeVisible()
    await expect(page).toHaveURL('/settings/teams')

    await other.goto(`/projects/${project}`)
    await expect(other.getByRole('main').getByText(/^No such project: /)).toBeVisible()
  } finally {
    await theirs.close()
  }
})
