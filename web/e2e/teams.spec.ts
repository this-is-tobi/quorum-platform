import type { APIRequestContext, Page } from '@playwright/test'
import { changedResult, decisionsOf, expect, freshSlug, giveProjectRole, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// A person whose roles are on projects alone, in Chromium: each page shows what they may do of the project it shows, and says
// nothing of a project they hold no role on. The admin adds projects of its own to each test and gives the roles through the API.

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

const bar = (page: Page) => page.getByRole('region', { name: 'Bulk triage' })

test('shows a person what they may do on each project they hold a role on, and nothing of any other', async ({ page, playwright }) => {
  const [decided, readAlone, hidden] = [await projectWith('outsider-triager'), await projectWith('outsider-viewer'), await projectWith('outsider-none')]
  await giveProjectRole(playwright, admin, decided, people.outsider.subject, 'triager')
  await giveProjectRole(playwright, admin, readAlone, people.outsider.subject, 'viewer')
  await signIn(page, people.outsider.subject)

  // The overview and the switcher hold the two projects, and offer no project to add: that is the organization's.
  await page.goto('/')
  await expect(page.getByRole('main').getByRole('link', { name: decided, exact: true }).first()).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: readAlone, exact: true }).first()).toBeVisible()
  await expect(page.getByText('Administration', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Add a project', { exact: true })).toHaveCount(0)
  await page.locator('[data-slot="sidebar"] button[aria-haspopup="dialog"]').click()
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
  await page.getByRole('button', { name: 'Mark true', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Set back to undecided', exact: true })).toBeVisible()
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
  await expect(page.locator('tbody tr')).toHaveCount(5)
  await expect(page.getByRole('button', { name: /^Triage #/ })).toHaveCount(3)
  await page.getByRole('checkbox', { name: 'Select all shown', exact: true }).click()
  await expect(bar(page)).toContainText('3 of 5 selected: you cannot decide 2 of them.')
  await bar(page).getByRole('button', { name: 'Mark true', exact: true }).click()

  await expect(page.getByRole('region', { name: /Notifications/ }).getByText('Recorded true on 3 findings.', { exact: true })).toBeVisible()
  expect(await queueOf(admin, decided, 'judgement:true')).toHaveLength(3)
  expect(await queueOf(admin, readAlone, 'judgement:undecided')).toHaveLength(2)
})
