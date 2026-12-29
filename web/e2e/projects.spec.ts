import type { APIRequestContext, Page } from '@playwright/test'
import { archiveProject, expect, freshSlug, giveRole, newProject, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The projects page and a project's settings, in Chromium: an admin adds a project from the dialog and is taken to its
// dashboard, edits its details, archives it and takes that back with the toast's Undo, restores it from its banner, and
// the platform refuses a result sent to it while it is archived. A viewer reads the same page with no control of an admin's.
// The shared database keeps every project the other specs added, so each test works on a project of its own and finds
// it with the search.

test.skip(({ browserName }) => browserName !== 'chromium', 'the projects page is checked in Chromium')

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
})

test.afterAll(async () => {
  await admin?.dispose()
})

const row = (page: Page, name: string) => page.getByRole('row').filter({ has: page.getByRole('link', { name, exact: true }) })
const search = (page: Page) => page.getByRole('searchbox', { name: 'Search projects' })

async function openProjects(page: Page, subject = people.admin.subject) {
  await signIn(page, subject)
  await page.goto('/projects')
  await expect(page.getByRole('heading', { name: 'Projects', level: 1 })).toBeVisible()
}

async function findRow(page: Page, name: string) {
  await search(page).fill(name)
  await expect(row(page, name)).toBeVisible()
}

async function archiveFromRow(page: Page, name: string) {
  await page.getByRole('button', { name: `Actions for ${name}`, exact: true }).click()
  await page.getByRole('menuitem', { name: 'Archive…', exact: true }).click()
  const asking = page.getByRole('alertdialog', { name: `Archive ${name}?`, exact: true })
  await expect(asking).toBeVisible()
  return asking
}

test('adds a project from the dialog, prefilled from its repository, and opens its dashboard', async ({ page }) => {
  const tag = freshSlug('added').toLowerCase()
  const slug = `e2e-${tag}`
  await openProjects(page)

  await page.getByRole('button', { name: 'Add a project', exact: true }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Add a project', exact: true })
  await expect(dialog).toBeVisible()
  await expect(page).toHaveURL(/\/projects#add-project$/)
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
  await expect(page).toHaveURL(/\/projects$/)
})

test('opens the add dialog at the address #add-project, for an admin only', async ({ page }) => {
  await newProject(admin, freshSlug('hashed'))
  await signIn(page, people.admin.subject)
  await page.goto('/projects#add-project')
  await expect(page.getByRole('dialog', { name: 'Add a project', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(page).toHaveURL(/\/projects$/)

  await page.context().clearCookies()
  await openProjects(page, people.viewer.subject)
  await page.goto('/projects#add-project')
  await expect(page.getByRole('table')).toBeVisible()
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
  // The slug is read, not edited: text under its name, with its note, and no field.
  await expect(page.getByLabel('Slug', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('term').filter({ hasText: 'Slug' })).toBeVisible()
  await expect(page.getByRole('definition')).toHaveText(slug)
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

  await page.getByRole('button', { name: `Actions for ${slug}`, exact: true }).click()
  await page.getByRole('menuitem', { name: 'Restore', exact: true }).click()

  await expect(page.getByText(`Restored ${slug}.`)).toBeVisible()
  await expect(row(page, slug)).toBeHidden()
})

test('searches by name, slug or repository, and says when none matches', async ({ page }) => {
  const slug = freshSlug('searched')
  await newProject(admin, slug)
  await openProjects(page)

  await search(page).fill(slug.toUpperCase())
  await expect(page.getByRole('row')).toHaveCount(2)
  await expect(row(page, slug)).toBeVisible()
  await expect(row(page, slug).getByRole('link', { name: `code.example.com/example/${slug}` })).toHaveAttribute('href', `https://code.example.com/example/${slug}`)

  await search(page).fill(`code.example.com/example/${slug}`)
  await expect(row(page, slug)).toBeVisible()

  await search(page).fill(`${slug}-nothing`)
  await expect(page.getByText(`No project matches “${slug}-nothing”.`)).toBeVisible()
  await page.getByRole('button', { name: 'Clear the search', exact: true }).click()
  await expect(search(page)).toHaveValue('')
  await expect(page.getByRole('table')).toBeVisible()
})

test('shows a viewer the projects and their settings with no control of an admin\'s', async ({ page }) => {
  const slug = freshSlug('viewed')
  await newProject(admin, slug)
  await openProjects(page, people.viewer.subject)
  await findRow(page, slug)

  await expect(page.getByRole('button', { name: 'Add a project' })).toBeHidden()
  await page.getByRole('button', { name: `Actions for ${slug}`, exact: true }).click()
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

test('breaks a repository link after a slash or a hyphen at 375 px, never inside a word, and names it by its whole address', async ({ page }) => {
  const slug = freshSlug('checkoutservicenamed')
  await newProject(admin, slug)
  await page.setViewportSize({ width: 375, height: 800 })
  await openProjects(page)
  await findRow(page, slug)

  const address = `code.example.com/example/${slug}`
  const link = page.getByRole('link', { name: address, exact: true })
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
  expect(broken).toEqual([])
  expect((await link.boundingBox())!.height).toBeGreaterThan(30)
})
