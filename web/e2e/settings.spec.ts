import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { expect, giveRole, signedIn, signIn, test } from './fixtures'
import { people } from './server'
import { startStack } from './stack'
import { copyFailure, refuseTheClipboard } from './views'

// The settings, in Chromium (Decision 23): what the platform chose, drawn as the API sends it under the heading of what each
// line is about, and the members, whose role the admin sets and the organization keeps one admin of.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  // The newcomer signs in once, which makes them a member who holds no role.
  await (await signedIn(playwright, people.newcomer.subject)).dispose()
})

test.afterAll(async () => {
  await admin.dispose()
})

async function openMembers(page: Page, subject = people.admin.subject) {
  await signIn(page, subject)
  await page.goto('/settings/members')
  await expect(page.getByRole('heading', { name: 'Members', level: 1 })).toBeVisible()
}

const roleOf = (page: Page, name: string) => page.getByRole('combobox', { name: new RegExp(`^Role of ${name}: `) })

test('lists what the platform chose, each line under what it is about', async ({ page }) => {
  const { lines } = await (await admin.get('/v1/admin/choices')).json() as { lines: string[] }
  await signIn(page, people.admin.subject)
  await page.goto('/settings/platform')
  await expect(page.getByRole('heading', { name: 'What the platform chose', level: 1 })).toBeVisible()

  // Each line the API sends is under its heading and its name, as it comes and without its name, and the start log prints the same.
  const [gets, comes, kept] = ['Who gets in', 'What comes in', 'What is kept']
  const places: Record<string, [string, string]> = { 'sign-in': [gets, 'Sign-in'], 'first admin': [gets, 'First admin'], 'step-up': [gets, 'Step-up'], transport: [gets, 'Transport'], policy: [gets, 'Content security policy'], quorum: [comes, 'quorum releases'], uploads: [comes, 'Uploads'], ci: [comes, 'CI\'s trust'], runner: [comes, 'Runner'], database: [kept, 'Database'], storage: [kept, 'Storage'], 'key custody': [kept, 'Keys'], audit: [kept, 'Audit'] }
  const part = (heading: string) => page.getByRole('region', { name: heading, exact: true })
  for (const line of lines) {
    const name = line.split(': ')[0]!
    const [heading, label] = places[name]!
    const fact = part(heading).locator('dl > div').filter({ has: page.locator('dt', { hasText: new RegExp(`^${label}$`) }) })
    await expect(fact.getByRole('listitem').filter({ hasText: line.slice(name.length + 2) })).toHaveCount(1)
  }
  expect(lines.map(line => line.split(':')[0])).toEqual(expect.arrayContaining(['sign-in', 'transport', 'database', 'quorum', 'policy', 'uploads']))
  await expect(part(gets)).toContainText('the identity provider at localhost:')
  await expect(part(comes)).toContainText('reads results of quorum 0.18.0 to 0.22.x (6 releases held)')
  expect(JSON.stringify(lines)).not.toMatch(/postgres:\/\/|password/i)
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Platform', exact: true })).toHaveAttribute('aria-current', 'page')
})

test('keeps the days a decision holds where the platform\'s choices did not load: they are a call of their own', async ({ page }) => {
  await page.route('**/v1/admin/choices', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
  await signIn(page, people.admin.subject)
  await page.goto('/settings/platform')

  await expect(page.getByText(/^The platform's choices did not load/)).toBeVisible()
  const card = page.getByRole('region', { name: 'How long a decision holds', exact: true })
  await expect(card.getByLabel('Not exploitable holds for', { exact: true })).toHaveValue('180')
  await expect(card.getByLabel('A suppression holds for', { exact: true })).toHaveValue('180')
  await expect(card.getByRole('button', { name: 'Save', exact: true })).toBeVisible()
})

// The days a decision holds are the organization's, and every spec after this one reads them: the test puts the 180 it found back.
test('sets how long a not exploitable judgement and a suppression hold, and refuses days out of bounds under their field', async ({ page }) => {
  await signIn(page, people.admin.subject)
  await page.goto('/settings/platform')
  const card = page.getByRole('region', { name: 'How long a decision holds', exact: true })
  const notExploitable = card.getByLabel('Not exploitable holds for', { exact: true })
  const suppression = card.getByLabel('A suppression holds for', { exact: true })
  await expect(notExploitable).toHaveValue('180')
  await expect(suppression).toHaveValue('180')
  await expect(card).toContainText('A decision takes the days set when it is recorded. An admin may decide that one never expires.')
  const held = async () => (await admin.get('/v1/settings/triage')).json()

  try {
    await notExploitable.fill('30')
    await suppression.fill('90')
    await card.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('region', { name: /Notifications/ }).getByText('Saved.', { exact: true })).toBeVisible()
    expect(await held()).toEqual({ notExploitableDays: 30, suppressionDays: 90 })
    await page.reload()
    await expect(notExploitable).toHaveValue('30')
    await expect(suppression).toHaveValue('90')

    // Days out of bounds are refused by the platform under the field they are in, which takes the focus, and nothing is kept.
    await suppression.fill('3651')
    await card.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(card.getByText('Each expiry is 1 to 3,650 days.', { exact: true })).toBeVisible()
    await expect(suppression).toBeFocused()
    await expect(suppression).toHaveAttribute('aria-invalid', 'true')
    await expect(notExploitable).not.toHaveAttribute('aria-invalid', /.*/)
    expect(await held()).toEqual({ notExploitableDays: 30, suppressionDays: 90 })
  } finally {
    await admin.put('/v1/settings/triage', { data: { notExploitableDays: 180, suppressionDays: 180 }, headers: { 'X-Quorum-Platform': '1' } })
  }
})

test('tells a triager the days, which they read, and does not offer to set them', async ({ playwright }) => {
  const triager = await signedIn(playwright, people.triager.subject)
  try {
    const read = await triager.get('/v1/settings/triage')
    expect(read.status()).toBe(200)
    expect(await read.json()).toEqual({ notExploitableDays: 180, suppressionDays: 180 })
    const write = await triager.put('/v1/settings/triage', { data: { notExploitableDays: 1, suppressionDays: 1 }, headers: { 'X-Quorum-Platform': '1' } })
    expect(write.status()).toBe(403)
    expect(await (await admin.get('/v1/settings/triage')).json()).toEqual({ notExploitableDays: 180, suppressionDays: 180 })
  } finally {
    await triager.dispose()
  }
})

test('lists the members, counts them and finds a person by the search', async ({ page }) => {
  await openMembers(page)

  await expect(page.getByRole('columnheader')).toHaveText(['Name', 'Identity', 'Role', 'Last seen'])
  const row = page.getByRole('row', { name: new RegExp(people.newcomer.name) })
  await expect(row).toContainText(`localhost:`)
  await expect(row).toContainText(` · ${people.newcomer.subject}`)
  await expect(page.getByText(/^\d+ people, \d+ admins?\. People appear here after their first sign-in\./)).toBeVisible()

  await page.getByRole('searchbox', { name: 'Search people' }).fill(people.triager.subject)
  await expect(page.getByRole('row')).toHaveCount(2)
  await expect(page.getByRole('row', { name: new RegExp(people.triager.name) })).toBeVisible()

  await page.getByRole('searchbox', { name: 'Search people' }).fill('nobody-is-called-this')
  await expect(page.getByText('No person matches this search.', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Clear the search' }).click()
  await expect(page.getByRole('searchbox', { name: 'Search people' })).toBeFocused()
  await expect(page.getByRole('row', { name: new RegExp(people.newcomer.name) })).toBeVisible()
})

test('sets a member\'s role, and keeps the last admin', async ({ page }) => {
  await openMembers(page)
  const toast = page.getByRole('region', { name: /Notifications/ })

  await roleOf(page, people.newcomer.name).selectOption('viewer')
  await expect(toast.getByText(`${people.newcomer.name} is now viewer.`, { exact: true })).toBeVisible()
  await expect(roleOf(page, people.newcomer.name)).toHaveAccessibleName(`Role of ${people.newcomer.name}: viewer`)
  const members = await (await admin.get('/v1/admin/members')).json() as Array<{ name: string, role: string }>
  expect(members.find(member => member.name === people.newcomer.name)?.role).toBe('viewer')

  // The role is taken away with the words `no role`.
  await roleOf(page, people.newcomer.name).selectOption('no role')
  await expect(toast.getByText(`${people.newcomer.name} has no role now.`, { exact: true })).toBeVisible()

  // The one admin cannot lower themself: the platform's own refusal is under their select, which tells it, and the role stays.
  const own = roleOf(page, people.admin.name)
  await own.selectOption('viewer')
  await expect(page.getByRole('alert').filter({ hasText: 'The organization keeps at least one admin.' })).toBeVisible()
  await expect(own).toHaveAccessibleDescription('The organization keeps at least one admin.')
  await expect(own).toHaveValue('admin')
  await expect(own).toHaveAccessibleName(`Role of ${people.admin.name}: admin`)
  await expect(own).toBeFocused()
})

test('copies a member\'s identity whole, and selects it whole with one click', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'only Chromium lets a test grant the clipboard')
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await openMembers(page)
  const row = page.getByRole('row', { name: new RegExp(people.newcomer.name) })
  const identity = (await row.locator('.font-mono').textContent())!
  expect(identity).toMatch(new RegExp(` · ${people.newcomer.subject}$`))

  await row.getByRole('button', { name: `Copy ${people.newcomer.name}'s identity` }).click()

  await expect(page.getByRole('status').filter({ hasText: 'Copied.' })).toHaveCount(1)
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(identity)
  await row.locator('.font-mono').click()
  expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(identity)
})

test('says to select the identity where the browser gives no clipboard', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true }))
  await openMembers(page)

  await page.getByRole('row', { name: new RegExp(people.newcomer.name) }).getByRole('button', { name: /^Copy / }).click()

  await expect(page.getByRole('status').filter({ hasText: 'Not copied: select the identity and copy it.' })).toHaveCount(1)
})

const scrollsSideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)

for (const width of [375, 1280]) {
  test.describe(`at ${width} pixels`, () => {
    test.use({ viewport: { width, height: 800 } })
    test.skip(({ browserName }) => browserName !== 'chromium', 'the layout is measured in Chromium')

    test('keeps the width of the select of a refused role, with the words under it, and the page where it was', async ({ page }) => {
      await openMembers(page)
      const own = roleOf(page, people.admin.name)
      const before = (await own.boundingBox())!

      await own.selectOption('viewer')
      const refusal = page.getByRole('alert').filter({ hasText: 'The organization keeps at least one admin.' })
      await expect(refusal).toBeVisible()

      await expect(own).toHaveValue('admin')
      const after = (await own.boundingBox())!
      expect(Math.abs(after.width - before.width)).toBeLessThanOrEqual(1)
      // The words sit under the select, inside the page.
      const words = (await refusal.boundingBox())!
      expect(words.y).toBeGreaterThanOrEqual(after.y + after.height)
      expect(words.x + words.width).toBeLessThanOrEqual(width)
      expect(await scrollsSideways(page)).toBe(false)
    })

    // The members page gives the organization's roles: two people of one name are told apart by the whole of this.
    test('draws a long identity whole, wrapped in its cell and never cut', async ({ page }) => {
      const subject = `${'0123456789abcdef'.repeat(8)}@example.com`
      await page.route('**/v1/admin/members', async (route) => {
        const members = await (await route.fetch()).json() as Array<{ name: string }>
        await route.fulfill({ json: members.map(member => member.name === people.newcomer.name ? { ...member, subject } : member) })
      })
      await openMembers(page)

      const identity = page.getByRole('row', { name: new RegExp(people.newcomer.name) }).locator('.font-mono')
      await expect(identity).toContainText(subject)
      expect(await identity.evaluate(part => part.scrollWidth - part.clientWidth), 'the pixels of it that are cut').toBeLessThanOrEqual(0)
      expect(await scrollsSideways(page)).toBe(false)
    })

    test('wraps the words of a refused copy under the button, inside the page, and leaves the identity where it was', async ({ page }) => {
      await refuseTheClipboard(page)
      await openMembers(page)
      const row = page.getByRole('row', { name: new RegExp(people.newcomer.name) })
      const identity = row.locator('.font-mono')
      const before = (await identity.boundingBox())!
      const copy = row.getByRole('button', { name: /^Copy / })

      await copy.click()

      const words = copyFailure(page)
      await expect(words).toBeVisible()
      await expect(copy).toHaveAccessibleDescription('Not copied: select the identity and copy it.')
      const where = (await words.boundingBox())!
      const button = (await copy.boundingBox())!
      expect(where.y).toBeGreaterThanOrEqual(button.y + button.height)
      expect(where.x + where.width).toBeLessThanOrEqual(width)
      const after = (await identity.boundingBox())!
      // Within a pixel of what it was: the words under the button do not stretch the identity (task 16's ruling).
      expect(Math.abs(after.width - before.width)).toBeLessThanOrEqual(1)
      expect(after.x).toBe(before.x)
      expect(await scrollsSideways(page)).toBe(false)
    })
  })
}

test('tells a triager which role opens the page', async ({ page }) => {
  await signIn(page, people.triager.subject)
  await page.goto('/settings/members')

  await expect(page.getByText('The members did not load: Your role, triager, cannot open the members page: an admin can. Reload to try again.')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Members' })).toBeHidden()
})

test('keeps /admin, which 0.1.0 opened, on the members', async ({ page }) => {
  await signIn(page, people.admin.subject)
  await page.goto('/admin')

  await expect(page).toHaveURL(/\/settings\/members$/)
  await expect(page.getByRole('heading', { name: 'Members', level: 1 })).toBeVisible()
})

test.describe('one person, on a platform of its own', () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('says 1 person, keeps the table and tells how to invite colleagues', async ({ page }) => {
    await signIn(page, people.admin.subject, stack.appURL)
    await page.goto(`${stack.appURL}/settings/members`)

    await expect(page.getByText(/^1 person, 1 admin\. People appear here after their first sign-in\./)).toBeVisible()
    await expect(page.getByRole('row', { name: new RegExp(people.admin.name) })).toBeVisible()
    await expect(page.getByText('Invite colleagues: they appear here after their first sign-in.', { exact: true })).toBeVisible()
  })
})
