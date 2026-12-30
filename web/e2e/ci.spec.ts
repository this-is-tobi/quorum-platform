import type { APIRequestContext, Page } from '@playwright/test'
import type { Stack } from './stack'
import { expect, focusInDialog, forgeJob, freshSlug, giveRole, newProject, queueOf, signedIn, signIn, test, trustBinding } from './fixtures'
import { main, people, root } from './server'
import { startStack } from './stack'

// Results from CI, in Chromium (Decision 23): the card on a project's settings, which an admin adds a trust binding in,
// edits and removes one from, and copies the job from; and the line the others read in its place. Each test takes a
// project of its own, so that none reads another's bindings. The waits are on a text, an id or an attribute, never on a
// name (the Firefox finding of Decision 25). The last test is a CI job's: a platform of its own trusts a forge of the suite's,
// and the job's result arrives through the exchange, by the command a CI runs.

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
// A binding is three boxes, read as a list: the repository and its ids, the workflow and its events, then the project.
const binding = (page: Page) => page.getByRole('list', { name: 'Trust binding ci' })
const boxes = (page: Page) => binding(page).getByRole('listitem')

// The whole text of a binding's three boxes, for one that no job has sent from yet.
async function expectBoxes(page: Page, project: string, workflow = 'quorum.yml') {
  await expect(binding(page)).toBeVisible()
  await expect(boxes(page)).toHaveText([
    `example/${project} repository id 74 owner id 65`,
    `.github/workflows/${workflow} on push and pull_request`,
    `${project} Waiting for a first submission`,
  ], { useInnerText: true })
}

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
  await expectBoxes(page, project)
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
  await expectBoxes(page, project, 'review.yml')
  await expect(page.locator('#ci-edit-ci')).toBeFocused()
})

// The form is taller than a short window. From 26rem of height its dialog's head and foot stay and the fields scroll between
// them; under it the whole dialog scrolls. Either way a control that takes the focus is scrolled wholly into view (WCAG 2.4.11).
for (const [width, height] of [[1360, 500], [375, 500], [320, 256]] as const) {
  const stays = height >= 416
  test(`keeps each control of the binding's dialog in view, at ${width} by ${height}`, async ({ page }) => {
    const project = freshSlug(`ci-short-${width}`)
    await newProject(admin, project)
    await page.setViewportSize({ width, height })
    await openSettings(page, project)
    await page.locator('#ci-add').click()
    await expect(page.locator('#ci-name')).toBeVisible()
    const held = [
      dialog(page).getByRole('heading', { name: 'Add a trust binding', exact: true }),
      dialog(page).getByRole('button', { name: 'Close', exact: true }),
      dialog(page).getByRole('button', { name: 'Cancel', exact: true }),
      dialog(page).getByRole('button', { name: 'Save the trust binding', exact: true }),
    ]
    const holds = async () => {
      for (const part of stays ? held : []) {
        await expect(part).toBeInViewport({ ratio: 1 })
      }
    }
    const scrolls = stays ? dialog(page).locator('[data-fields]') : dialog(page)
    expect(await scrolls.evaluate(part => part.scrollHeight - part.clientHeight), 'the form scrolls').toBeGreaterThan(0)
    await holds()

    // Down with Tab through every control, then back up with Shift and Tab.
    const reached = new Set<string>()
    for (const key of ['Tab', 'Shift+Tab']) {
      for (let press = 0; press < 30; press += 1) {
        await page.keyboard.press(key)
        const focused = await focusInDialog(page)
        expect(focused, `a control of the dialog holds the focus after ${key}`).toBeDefined()
        reached.add(focused!.id)
        expect(focused!.cut, `${focused!.id} cut after ${key}`).toBeLessThanOrEqual(0.5)
      }
    }
    for (const id of ['ci-name', 'ci-repository', 'ci-repository-id', 'ci-owner-id', 'ci-workflow', 'ci-event-push', 'ci-event-schedule', 'Close', 'Cancel', 'Save the trust binding']) {
      expect([...reached], `${id} was reached`).toContain(id)
    }
    await holds()
  })
}

// A refusal that belongs to no field is seen, however the form was sent: with the buttons where they stay, and in a window so
// short that the whole dialog scrolls, brought into view.
for (const [width, height] of [[1360, 500], [375, 500], [320, 256]] as const) {
  test(`says in view a refusal that belongs to no field, at ${width} by ${height}`, async ({ page }) => {
    const project = freshSlug(`ci-limit-${width}`)
    await newProject(admin, project)
    for (let number = 1; number <= 8; number += 1) {
      await trustBinding(admin, project, `ci-${number}`)
    }
    await page.setViewportSize({ width, height })
    await openSettings(page, project)
    await page.locator('#ci-add').click()
    await page.locator('#ci-repository-id').fill('74')
    await page.locator('#ci-owner-id').fill('65')
    const refusal = dialog(page).getByRole('alert')
    const save = dialog(page).getByRole('button', { name: 'Save the trust binding', exact: true })

    // Sent with Enter, from a field.
    await page.locator('#ci-owner-id').press('Enter')
    await expect(refusal).toHaveText('A project holds at most 8 trust bindings.')
    await expect(refusal).toBeInViewport({ ratio: 1 })

    // Sent with Save, the form at its top: the refusal and the button that was pressed are both in view.
    await dialog(page).locator('[data-fields]').evaluate(part => part.scrollTo(0, 0))
    await dialog(page).evaluate(part => part.scrollTo(0, 0))
    await save.click()
    await expect(refusal).toBeInViewport({ ratio: 1 })
    await expect(save).toBeInViewport({ ratio: 1 })
  })
}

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
  // Nothing of the binding the project holds: no list, no ids, and not the repository it names.
  await expect(page.getByRole('list', { name: /^Trust binding / })).toHaveCount(0)
  await expect(page.getByText('repository id 74', { exact: true })).toHaveCount(0)
  await expect(page.getByText(`example/${project}`, { exact: true })).toHaveCount(0)
  expect(asked.filter(url => url.includes('/trust-bindings'))).toEqual([])
})

test('removing a binding asks first', async ({ page }) => {
  const project = freshSlug('ci-remove')
  await newProject(admin, project)
  await trustBinding(admin, project)
  await openSettings(page, project)
  await expectBoxes(page, project)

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
  await expectBoxes(page, project)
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
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Waiting for a first run')
  // A phone's screen from here: the section's heading stands under the form of Details, below the fold of a screen this tall.
  await page.setViewportSize({ width: 390, height: 600 })

  await page.getByText('Add one step to its CI', { exact: true }).first().click()

  await expect(page).toHaveURL(new RegExp(`/projects/${project}/settings#results-from-ci$`))
  await expect(noBinding(page)).toBeVisible()
  await expect(page.locator('#results-from-ci')).toBeFocused()
  // The router scrolls a new page to its top unless it is told where the link goes: the focus alone is no proof the card is in view.
  await expect(page.locator('#results-from-ci')).toBeInViewport()
})

test.describe('against a platform of its own that trusts a CI forge', () => {
  const project = freshSlug('ci-exchange')
  let stack: Stack
  let local: APIRequestContext

  test.beforeAll(async ({ playwright }) => {
    stack = await startStack({ mode: 'local', ci: { claims: forgeJob(`example/${project}`) } })
    local = await playwright.request.newContext({ baseURL: stack.appURL })
    const signedInLocally = await local.post('/auth/local', { data: { code: await stack.code() }, headers: { 'X-Quorum-Platform': '1' } })
    expect(signedInLocally.status(), await signedInLocally.text()).toBe(204)
    await newProject(local, project)
    await trustBinding(local, project, 'ci', `example/${project}`, stack.forge!.issuer)
  })

  test.afterAll(async () => {
    await local?.dispose()
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('a CI job\'s result arrives through the exchange and shows its claims', async ({ page }) => {
    const result = await stack.forge!.submit(project, `${root}internal/ingest/testdata/results/minimal.json`)
    expect(result, 'quorum-runner submit').toMatchObject({ code: 0, stderr: '' })
    expect(result.stdout).toContain(`submitted run #1 of ${project}`)

    await page.context().addCookies((await local.storageState()).cookies)
    await page.goto(`${stack.appURL}/projects/${project}/runs/1`)

    // The run's first box says where the job ran and what started it, and the note under the boxes says what the platform checked.
    const provenance = page.locator('[data-slot="run-provenance"]')
    const host = `127.0.0.1:${stack.ports.forge}`
    await expect(page.getByText('What CI says it ran: the platform checked which job submitted, not what it ran.', { exact: true })).toBeVisible()
    await expect(provenance.locator('p')).toHaveText([`example/${project}, quorum.yml`, 'push to main, commit 1f3a9c2', `run 1234 attempt 1 on ${host}`])
    // A host with a port names no forge's pages: what the job claimed is drawn, and none of it is a link.
    await expect(provenance.locator('a')).toHaveCount(0)
    await expect(page.getByText('uploaded by')).toHaveCount(0)

    // The runs' list says it in a few words, and the finding's page has no link to a file on a forge it cannot name.
    await page.goto(`${stack.appURL}/projects/${project}/runs`)
    await expect(page.locator('td[data-label="What it read"] [data-shown-text]').nth(1)).toHaveText('CI · push to main')
    const [first] = await queueOf(local, project)
    await page.goto(`${stack.appURL}/projects/${project}/findings/${first!.number}`)
    await expect(page.getByText('the quoted code is in these lines')).toBeVisible()
    await expect(page.getByText('View on', { exact: false })).toHaveCount(0)

    // The project's box of the one binding says that a job submitted, with the run it made.
    await page.goto(`${stack.appURL}/projects/${project}/settings`)
    await expect(boxes(page).nth(2)).toContainText(`${project} last sent run #1, `, { useInnerText: true })
    await expect(boxes(page).nth(2).getByRole('link', { name: 'run #1', exact: true })).toBeVisible()
  })
})
