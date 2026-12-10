import type { APIRequestContext, Page } from '@playwright/test'
import { expect, giveRole, signedIn, signIn, test } from './fixtures'
import { people } from './server'

// The admin page, in Chromium (Decision 23): what the platform chose, drawn as the API sends it, and the role of
// a member, which the admin sets and the organization keeps one admin of.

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

async function openAdmin(page: Page, part: 'members' | 'platform', subject = people.admin.subject) {
  await signIn(page, subject)
  await page.goto(`/settings/${part}`)
  await expect(page.getByRole('heading', { name: part === 'members' ? 'Members' : 'What the platform chose' })).toBeVisible()
}

const roleOf = (page: Page, name: string) => page.getByRole('combobox', { name: new RegExp(`^Role of ${name}: `) })

test('lists what the platform chose', async ({ page }) => {
  const { lines } = await (await admin.get('/v1/admin/choices')).json() as { lines: string[] }
  await openAdmin(page, 'platform')

  // The page draws the lines the API sends, as they come, and the start log prints the same.
  await expect(page.getByLabel('Choices').getByRole('listitem')).toHaveText(lines)
  expect(lines.map(line => line.split(':')[0])).toEqual(expect.arrayContaining(['sign-in', 'transport', 'database', 'quorum', 'policy', 'uploads']))
  await expect(page.getByLabel('Choices')).toContainText('sign-in: the identity provider at localhost:')
  await expect(page.getByLabel('Choices')).toContainText('quorum: reads results of quorum 0.18.0 to 0.19.0 (2 releases held)')
  expect(JSON.stringify(lines)).not.toMatch(/postgres:\/\/|password/i)
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Platform')
})

test('sets a member\'s role, and keeps the last admin', async ({ page }) => {
  await openAdmin(page, 'members')
  const toast = page.getByRole('region', { name: /Notifications/ })

  await expect(page.getByRole('columnheader')).toHaveText(['Name', 'Identity', 'Role', 'Last seen'])
  const row = page.getByRole('row', { name: new RegExp(people.newcomer.name) })
  await expect(row).toContainText(`localhost:`)
  await expect(row).toContainText(` · ${people.newcomer.subject}`)

  await roleOf(page, people.newcomer.name).click()
  await page.getByRole('option', { name: 'viewer' }).click()
  await expect(toast.getByText(`${people.newcomer.name} is now viewer.`, { exact: true })).toBeVisible()
  await expect(roleOf(page, people.newcomer.name)).toHaveAccessibleName(`Role of ${people.newcomer.name}: viewer`)
  const members = await (await admin.get('/v1/admin/members')).json() as Array<{ name: string, role: string }>
  expect(members.find(member => member.name === people.newcomer.name)?.role).toBe('viewer')

  // The role is taken away with the words `no role`.
  await roleOf(page, people.newcomer.name).click()
  await page.getByRole('option', { name: 'no role' }).click()
  await expect(toast.getByText(`${people.newcomer.name} is now no role.`, { exact: true })).toBeVisible()

  // The one admin cannot lower themself: the platform's own refusal is shown, and the role stays.
  await roleOf(page, people.admin.name).click()
  await page.getByRole('option', { name: 'viewer' }).click()
  await expect(page.getByText('The organization keeps at least one admin.', { exact: true })).toBeVisible()
  await expect(roleOf(page, people.admin.name)).toHaveAccessibleName(`Role of ${people.admin.name}: admin`)
})

test('tells a triager which role opens the page', async ({ page }) => {
  await signIn(page, people.triager.subject)
  await page.goto('/settings/members')

  await expect(page.getByText('The admin page did not load: Your role, ')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Members' })).toBeHidden()
})
