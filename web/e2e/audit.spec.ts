import type { APIRequestContext, Page } from '@playwright/test'
import { expect, freshSlug, giveRole, newProject, resultFile, signedIn, signIn, test, upload } from './fixtures'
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

const entries = (page: Page) => page.getByRole('table', { name: 'Audit log', exact: true }).locator('tbody tr')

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
  const given = entries(page).first()
  await expect(given).toContainText(people.admin.name)
  await expect(given).toContainText(`gave ${people.outsider.name} the role triager`)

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
  await expect(entries(page).nth(50).getByRole('rowheader')).toBeFocused()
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
  await expect(page.getByRole('table')).toHaveCount(0)
})
