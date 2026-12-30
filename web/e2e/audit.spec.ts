import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { expect, freshSlug, giveRole, newProject, resultFile, setReaderFontSize, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The audit log, on the shared server, whose trail every spec writes to: each test reads the entries of a project of its own, which
// the address names.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
})

test.afterAll(async () => {
  await admin.dispose()
})

const trail = (page: Page) => page.getByRole('region', { name: 'Audit log', exact: true })
const entries = (page: Page) => trail(page).getByRole('listitem')

test('says who gave which role, and leads to the run it names', { tag: '@browsers' }, async ({ page, playwright }) => {
  const project = freshSlug('audit')
  await newProject(admin, project)
  expect((await upload(admin, project, resultFile('minimal'))).status()).toBe(201)
  // A person is there to be given a role once they signed in.
  await (await signedIn(playwright, people.outsider.subject)).dispose()

  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/settings/members`)
  const row = page.getByRole('region', { name: 'People', exact: true }).getByRole('row', { name: people.outsider.name })
  await row.getByRole('combobox').selectOption('triager')
  await expect(page.getByRole('region', { name: /Notifications/ }).getByText(`${people.outsider.name} is now triager on ${project}.`, { exact: true })).toBeVisible()

  // The organization's pages are in the bar outside a project, where the brand leads.
  await page.getByRole('link', { name: 'quorum-platform', exact: true }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Audit log', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Audit log', exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: 'The chain holds', exact: true })).toContainText(/entr(y|ies) checked/)
  await page.getByRole('combobox', { name: 'Project', exact: true }).selectOption(project)
  await expect(page).toHaveURL(`/settings/audit?project=${project}`)
  await expect(entries(page)).toHaveCount(3)
  await expect(trail(page).getByRole('heading', { level: 2 }).first()).toHaveText(/^(Today|Yesterday)$/)
  const given = entries(page).first()
  await expect(given).toContainText(`${people.admin.name} gave ${people.outsider.name} the role triager`)

  await page.getByRole('combobox', { name: 'What', exact: true }).selectOption('runs')
  await expect(page).toHaveURL(`/settings/audit?what=runs&project=${project}`)
  await expect(entries(page)).toHaveCount(1)
  await page.goBack()
  await expect(entries(page)).toHaveCount(3)
  await page.getByRole('link', { name: 'uploaded run #1', exact: true }).click()
  await expect(page).toHaveURL(`/projects/${project}/runs/1`)
})

test('reads the older entries of a project, and leaves the focus on the first of them', async ({ page }) => {
  const project = freshSlug('audit-long')
  await newProject(admin, project)
  for (let change = 1; change <= 51; change++) {
    const changed = await admin.patch(`/v1/projects/${project}`, { data: { name: `${project} ${change}` }, headers: { 'X-Quorum-Platform': '1' } })
    expect(changed.status(), await changed.text()).toBe(200)
  }

  await signIn(page, people.admin.subject)
  await page.goto(`/settings/audit?project=${project}`)
  await expect(entries(page)).toHaveCount(50)
  await page.getByRole('button', { name: 'Show more entries', exact: true }).press('Enter')

  await expect(entries(page)).toHaveCount(52)
  await expect(entries(page).nth(50)).toBeFocused()
  await expect(entries(page).last()).toContainText('added the project')
  await expect(page.getByRole('button', { name: 'Show more entries', exact: true })).toHaveCount(0)
})

test('leaves the page out of a triager\'s bar, and says at its address that an admin can open it', async ({ page, playwright }) => {
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  await signIn(page, people.triager.subject)
  await page.goto('/')
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Projects', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Audit log', exact: true })).toHaveCount(0)

  await page.goto('/settings/audit')
  await expect(page.getByRole('alert')).toContainText('The audit log did not load: Your role, triager, cannot open the audit log: an admin can.')
  await expect(trail(page)).toHaveCount(0)
})

/** Answers the log with its check saying that the chain breaks at the entry `pick` names among those read, and says which. */
async function breaksAt(page: Page, pick: (entries: { seq: number, project?: { slug?: string } }[]) => number) {
  const broken = { seq: 0 }
  await page.unrouteAll()
  await page.route(/\/v1\/audit(?:\?|$)/, async (route) => {
    const answer = await route.fetch()
    const body = await answer.json()
    broken.seq = pick(body.entries)
    await route.fulfill({ response: answer, json: { ...body, check: { at: new Date().toISOString(), entries: broken.seq - 1, holds: false, brokenAt: broken.seq, why: 'changed' } } })
  })
  return broken
}

/** The ring of an entry and the first line of its sentence, and the two pieces of line that join a ring to its neighbours. */
async function ringOnItsLine(entry: Locator, where: string) {
  const ring = (await entry.locator('[data-ring]').boundingBox())!
  const words = (await entry.locator('p').boundingBox())!
  const lineHeight = await entry.locator('p').evaluate(sentence => Number.parseFloat(getComputedStyle(sentence).lineHeight))
  // The ring stands beside the first line of the sentence, and each line that joins it runs through its middle.
  expect.soft(Math.abs(ring.y + ring.height / 2 - (words.y + lineHeight / 2)), `the ring off its line, ${where}`).toBeLessThanOrEqual(3)
  for (const line of await entry.locator('[data-line]').all()) {
    const box = (await line.boundingBox())!
    expect.soft(Math.abs(box.x + box.width / 2 - (ring.x + ring.width / 2)), `a line off its ring, ${where}`).toBeLessThanOrEqual(1)
  }
}

// The break is a gap on each side of the disc, which is seen whatever draws the dashes, on a short row as on a tall one.
async function breakRoom(marked: Locator, where: string) {
  const ring = (await marked.locator('[data-ring]').boundingBox())!
  const above = (await marked.locator('[data-line="above"]').boundingBox())!
  const below = (await marked.locator('[data-line="below"]').boundingBox())!
  expect.soft(ring.y - (above.y + above.height), `over the disc ${where}`).toBeGreaterThanOrEqual(5)
  expect.soft(below.y - (ring.y + ring.height), `under the disc ${where}`).toBeGreaterThanOrEqual(5)
  expect.soft(Math.min(above.height, below.height), `the pieces of line ${where}`).toBeGreaterThanOrEqual(6)
}

/** Every entry's ring on its line, and the break's room, at a wide and a narrow window, at the usual text size and twice it. */
async function drawnAtEverySize(page: Page, listed: Locator[], marked: Locator, which: string) {
  for (const [width, font] of [[375, 32], [375, 16], [1360, 32], [1360, 16]] as const) {
    await page.setViewportSize({ width, height: 900 })
    await setReaderFontSize(page, font)
    const where = `at ${width} px with text of ${font} px, ${which}`
    for (const entry of listed) {
      await ringOnItsLine(entry, where)
    }
    await breakRoom(marked, where)
  }
}

// Where the trail's line stands is the engine's layout: a ring on each entry's first line, and the line that joins the rings.
test('draws the line through the ring of each entry, and breaks it where the chain breaks', async ({ page }) => {
  const project = freshSlug('audit-line')
  await newProject(admin, project)
  for (const name of ['first', 'second']) {
    const changed = await admin.patch(`/v1/projects/${project}`, { data: { name: `${project} ${name}` }, headers: { 'X-Quorum-Platform': '1' } })
    expect(changed.status(), await changed.text()).toBe(200)
  }
  const ofProject = await breaksAt(page, listed => listed[1]!.seq)

  await signIn(page, people.admin.subject)
  await page.goto(`/settings/audit?project=${project}`)
  await expect(entries(page)).toHaveCount(3)
  await expect(page.getByRole('alert')).toContainText(`The chain is broken at entry ${ofProject.seq.toLocaleString('en')}`)
  const marked = entries(page).nth(1)
  await expect(marked).toContainText('the chain breaks here')
  await expect(marked.locator('[data-line]')).toHaveCount(2)
  for (const line of await marked.locator('[data-line]').all()) {
    // The dashes alone say nothing of the chain: entries of other projects are left out of this list, which dashes the rest.
    await expect(line).toHaveAttribute('data-kind', 'broken')
    await expect(line).toHaveCSS('border-left-style', 'dashed')
  }
  await drawnAtEverySize(page, await entries(page).all(), marked, 'an entry with a project')
  // On one line, the words stand 10px after the sentence's last letter.
  const room = await marked.locator('p').evaluate((sentence) => {
    const words = sentence.lastElementChild!.getBoundingClientRect()
    const said = document.createRange()
    said.setStart(sentence, 0)
    said.setEndBefore(sentence.querySelector('.sr-only')!)
    return words.left - Math.max(...[...said.getClientRects()].map(part => part.right))
  })
  expect(Math.abs(room - 10)).toBeLessThanOrEqual(1.5)

  // An entry that is of no project (a sign-in, which every test of the suite records): the whole trail holds them.
  const ofNone = await breaksAt(page, listed => listed.slice(1).find(entry => entry.project?.slug === undefined)!.seq)
  await page.setViewportSize({ width: 1360, height: 900 })
  await page.goto('/settings/audit')
  const unfiled = page.locator('li[data-entry][data-broken]')
  await expect(unfiled).toContainText('the chain breaks here')
  await expect(page.getByRole('alert')).toContainText(`The chain is broken at entry ${ofNone.seq.toLocaleString('en')}`)
  await expect(unfiled.locator('[data-on] a')).toHaveCount(0)
  await drawnAtEverySize(page, [unfiled], unfiled, 'an entry with none')
})
