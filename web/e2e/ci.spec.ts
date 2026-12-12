import type { APIRequestContext, Page } from '@playwright/test'
import { expect, freshSlug, giveRole, newProject, signedIn, signIn, test, trustBinding } from './fixtures'
import { main, people } from './server'

// Results from CI, in Chromium (Decision 23): the card on a project's settings, which an admin adds a trust binding in,
// edits and removes one from, and copies the job from; and the line the others read in its place. Each test takes a
// project of its own, so that none reads another's bindings. The waits are on a text, an id or an attribute, never on a
// name (the Firefox finding of Decision 25).

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
})

test.afterAll(async () => {
  await admin.dispose()
})

const dialog = (page: Page) => page.locator('[role="dialog"]')
const question = (page: Page) => page.locator('[role="alertdialog"]')
const noBinding = (page: Page) => page.getByText('No trust binding yet.', { exact: true })

async function openSettings(page: Page, project: string, subject = people.admin.subject) {
  await signIn(page, subject)
  await page.goto(`/projects/${project}/settings`)
}

test('an admin adds a trust binding and copies its job', async ({ page }) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  const project = freshSlug('ci-add')
  await newProject(admin, project)
  await openSettings(page, project)
  await expect(noBinding(page)).toBeVisible()
  await expect(page.getByText('The job to copy', { exact: true })).toBeHidden()

  await page.locator('#ci-add').click()
  await expect(dialog(page)).toBeVisible()
  // The name starts on the first free one, the repository on the project's own, the events on a push and a pull request.
  await expect(page.locator('#ci-name')).toHaveValue('ci')
  await expect(page.locator('#ci-repository')).toHaveValue(`example/${project}`)
  await expect(page.locator('#ci-workflow')).toHaveValue('.github/workflows/quorum.yml')
  await expect(page.locator('#ci-event-push')).toBeChecked()
  await expect(page.locator('#ci-event-schedule')).not.toBeChecked()

  // A name that is none is told under Name, in the platform's words, and no request is made.
  const sent: string[] = []
  page.on('request', request => request.method() === 'PUT' && sent.push(request.url()))
  await page.locator('#ci-name').fill('')
  await dialog(page).locator('button[type="submit"]').click()
  await expect(page.locator('#ci-name-error')).toHaveText('The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.')
  await expect(page.locator('#ci-name')).toBeFocused()
  await expect(page.locator('#ci-name')).toHaveAttribute('aria-invalid', 'true')
  expect(sent).toEqual([])
  await page.locator('#ci-name').fill('ci')

  // The two ids are the platform's to judge: its refusal is drawn under them, and the focus goes to the first.
  await dialog(page).locator('button[type="submit"]').click()
  await expect(page.locator('#ci-ids-error')).toBeVisible()
  await expect(page.locator('#ci-repository-id')).toBeFocused()
  await expect(page.locator('#ci-repository-id')).toHaveAttribute('aria-invalid', 'true')

  await page.locator('#ci-repository-id').fill('74')
  await page.locator('#ci-owner-id').fill('65')
  await dialog(page).locator('button[type="submit"]').click()

  await expect(dialog(page)).toBeHidden()
  const line = `ci: example/${project} (repository id 74, owner id 65) · .github/workflows/quorum.yml · push, pull_request`
  await expect(page.getByText(line, { exact: true })).toBeVisible()
  await expect(page.locator('#ci-edit-ci')).toBeFocused()
  await expect(page.getByText('Saved the trust binding ci. The job to copy is below.', { exact: true })).toHaveCount(1)
  await expect(page.getByText('Waiting for a first submission', { exact: true })).toBeVisible()
  await expect(page.getByText('The job to copy', { exact: true })).toBeVisible()

  // The job is the YAML the card shows, with the platform's address and the project's slug in its last line.
  const shown = (await page.locator('pre code').textContent())!
  const submit = `    - run: quorum-runner submit --url ${main.appURL} --project ${project} "$RUNNER_TEMP/quorum-result.json"`
  expect(shown.split('\n').at(-1)).toBe(submit)
  expect(shown.startsWith('  submit:\n    needs: review\n')).toBe(true)
  await expect(page.locator('pre[aria-label="The job, as YAML"]')).toHaveAttribute('tabindex', '0')
  await page.locator('button[aria-label="Copy the job"]').click()
  await expect(page.getByRole('status').filter({ hasText: 'Copied.' })).toHaveCount(1)
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(shown)

  // A second add starts on the next free name, and the name `ci` is refused, never replaced.
  await page.locator('#ci-add').click()
  await expect(page.locator('#ci-name')).toHaveValue('ci-2')
  await page.locator('#ci-name').fill('ci')
  await page.locator('#ci-repository-id').fill('75')
  await page.locator('#ci-owner-id').fill('65')
  await dialog(page).locator('button[type="submit"]').click()
  await expect(page.locator('#ci-name-error')).toBeVisible()
  await expect(page.locator('#ci-name')).toBeFocused()
  await expect(page.locator('#ci-name')).toHaveAttribute('aria-invalid', 'true')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()
  await expect(page.locator('#ci-add')).toBeFocused()
  expect((await (await admin.get(`/v1/projects/${project}/trust-bindings`)).json()).items).toHaveLength(1)

  // An edit keeps the name, saves the change in the binding's place and puts the focus back on its Edit.
  await page.locator('#ci-edit-ci').click()
  await expect(dialog(page)).toBeVisible()
  await expect(page.locator('#ci-name')).toHaveCount(0)
  await page.locator('#ci-workflow').fill('.github/workflows/review.yml')
  await dialog(page).locator('button[type="submit"]').click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByText(`ci: example/${project} (repository id 74, owner id 65) · .github/workflows/review.yml · push, pull_request`, { exact: true })).toBeVisible()
  await expect(page.locator('#ci-edit-ci')).toBeFocused()
})

test('a triager reads the role line', async ({ page }) => {
  const project = freshSlug('ci-role')
  await newProject(admin, project)
  await trustBinding(admin, project)
  const asked: string[] = []
  page.on('request', request => asked.push(request.url()))
  await openSettings(page, project, people.triager.subject)

  await expect(page.getByText('Your role, triager, cannot manage CI\'s trust: an admin can.', { exact: true })).toBeVisible()
  await expect(page.locator('#results-from-ci')).toHaveText('Results from CI')
  await expect(page.locator('#ci-add')).toHaveCount(0)
  await expect(page.getByText(`ci: example/${project}`)).toHaveCount(0)
  expect(asked.filter(url => url.includes('/trust-bindings'))).toEqual([])
})

test('removing a binding asks first', async ({ page }) => {
  const project = freshSlug('ci-remove')
  await newProject(admin, project)
  await trustBinding(admin, project)
  await openSettings(page, project)
  const line = page.getByText(`ci: example/${project} (repository id 74, owner id 65)`)
  await expect(line).toBeVisible()

  // Escape and Cancel leave the binding where it is, and the focus on the button that asked.
  await page.locator('#ci-remove-ci').click()
  await expect(question(page)).toContainText('Remove the trust binding ci?')
  await page.keyboard.press('Escape')
  await expect(question(page)).toBeHidden()
  await expect(page.locator('#ci-remove-ci')).toBeFocused()
  await page.locator('#ci-remove-ci').click()
  await question(page).locator('button', { hasText: /^Cancel$/ }).click()
  await expect(question(page)).toBeHidden()
  await expect(page.locator('#ci-remove-ci')).toBeFocused()
  await expect(line).toBeVisible()
  expect((await (await admin.get(`/v1/projects/${project}/trust-bindings`)).json()).items).toHaveLength(1)

  // Remove takes it away, says so, and puts the focus on the button that adds one.
  await page.locator('#ci-remove-ci').click()
  await question(page).locator('button', { hasText: /^Remove$/ }).click()
  await expect(question(page)).toBeHidden()
  await expect(noBinding(page)).toBeVisible()
  await expect(page.locator('#ci-add')).toBeFocused()
  await expect(page.getByText('Removed the trust binding ci.', { exact: true })).toHaveCount(1)
  await expect(page.getByText('The job to copy', { exact: true })).toBeHidden()
  expect((await (await admin.get(`/v1/projects/${project}/trust-bindings`)).json()).items).toHaveLength(0)
})

test('the dashboard of a project no result has reached leads to the card, which takes the focus and is in view', async ({ page }) => {
  const project = freshSlug('ci-lead')
  await newProject(admin, project)
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}`)
  await expect(page.getByText('Awaiting first run', { exact: true }).first()).toBeVisible()
  // A phone's screen from here: the card's heading sits about 670 px down the page, under the Details card, below the fold
  // of a screen this tall.
  await page.setViewportSize({ width: 390, height: 600 })

  await page.getByText('Add one step to its CI', { exact: true }).first().click()

  await expect(page).toHaveURL(new RegExp(`/projects/${project}/settings#results-from-ci$`))
  await expect(noBinding(page)).toBeVisible()
  await expect(page.locator('#results-from-ci')).toBeFocused()
  // The router scrolls a new page to its top unless it is told where the link goes: the focus alone is no proof the card is in view.
  await expect(page.locator('#results-from-ci')).toBeInViewport()
})
