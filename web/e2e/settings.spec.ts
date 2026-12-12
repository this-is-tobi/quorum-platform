import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { expect, giveRole, signedIn, signIn, test } from './fixtures'
import { people } from './server'
import { startStack } from './stack'
import { copyFailure, refuseTheClipboard } from './views'

// The settings, in Chromium (Decision 23): what the platform chose, drawn as the API sends it in a card for each
// choice, and the members, whose role the admin sets and the organization keeps one admin of.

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

test('lists what the platform chose, a card for each choice', async ({ page }) => {
  const { lines } = await (await admin.get('/v1/admin/choices')).json() as { lines: string[] }
  await signIn(page, people.admin.subject)
  await page.goto('/settings/platform')
  await expect(page.getByRole('heading', { name: 'What the platform chose', level: 1 })).toBeVisible()

  // Each card holds the lines the API sends for it, as they come and without their name, and the start log prints the same.
  const titles: Record<string, string> = { 'sign-in': 'Sign-in', transport: 'Transport', database: 'Database', storage: 'Storage', runner: 'Runner', 'key custody': 'Keys', audit: 'Audit', quorum: 'quorum releases', policy: 'Content security policy', uploads: 'Uploads', ci: 'CI\'s trust', 'first admin': 'First admin' }
  for (const line of lines) {
    const name = line.split(': ')[0]!
    const card = page.getByRole('region', { name: titles[name], exact: true })
    await expect(card.getByRole('listitem').filter({ hasText: line.slice(name.length + 2) })).toHaveCount(1)
  }
  expect(lines.map(line => line.split(':')[0])).toEqual(expect.arrayContaining(['sign-in', 'transport', 'database', 'quorum', 'policy', 'uploads']))
  await expect(page.getByRole('region', { name: 'Sign-in', exact: true })).toContainText('the identity provider at localhost:')
  await expect(page.getByRole('region', { name: 'quorum releases', exact: true })).toContainText('reads results of quorum 0.18.0 to 0.19.0 (2 releases held)')
  expect(JSON.stringify(lines)).not.toMatch(/postgres:\/\/|password/i)
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Platform')
})

test('lists the members, counts them and finds a person by the search', async ({ page }) => {
  await openMembers(page)

  await expect(page.getByRole('columnheader')).toHaveText(['Name', 'Identity', 'Role', 'Last seen'])
  const row = page.getByRole('row', { name: new RegExp(people.newcomer.name) })
  await expect(row).toContainText(`localhost:`)
  await expect(row).toContainText(` · ${people.newcomer.subject}`)
  await expect(page.getByText(/^\d+ people · \d+ admins?$/)).toBeVisible()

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

    await expect(page.getByText('1 person · 1 admin', { exact: true })).toBeVisible()
    await expect(page.getByRole('row', { name: new RegExp(people.admin.name) })).toBeVisible()
    await expect(page.getByText('Invite colleagues: they appear here after their first sign-in.', { exact: true })).toBeVisible()
  })
})
