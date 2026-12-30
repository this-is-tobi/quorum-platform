import type { APIRequestContext, Page } from '@playwright/test'
import { expect, focusInDialog, freshSlug, newProject, newTeam, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// Every dialog of the app has one content, which is no taller than the window and scrolls inside. At 320 by 256 pixels, which is a
// screen of 1280 by 1024 at 400% (WCAG 1.4.10), each control a Tab reaches is wholly in view, its outline too, though the trap
// that keeps the focus in a dialog goes round without scrolling. Nor does a dialog scroll sideways for a name in its title with
// nowhere to break, as the project's and the team's here are.

const unbroken = 'Paymentsreconciliationservice'

let admin: APIRequestContext
let project: string
let team: string
let finding: number

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  project = freshSlug('dialogs')
  team = freshSlug('dialogs')
  await newTeam(admin, { slug: team, name: unbroken }, [], {})
  await newProject(admin, project, unbroken)
  expect((await upload(admin, project, resultFile('all-profiles'))).status()).toBe(201)
  finding = (await queueOf(admin, project))[0]!.number
})

test.afterAll(async () => {
  await admin.dispose()
})

interface Asked {
  name: string
  path: () => string
  ask: (page: Page) => Promise<void>
}

const press = (name: string) => (page: Page) => page.getByRole('button', { name, exact: true }).click()

const dialogs: Asked[] = [
  // The address opens it.
  { name: 'Add a project', path: () => '/#add-project', ask: async () => {} },
  { name: 'New team', path: () => '/settings/teams', ask: press('New team') },
  {
    name: 'the reason of a judgement',
    path: () => `/projects/${project}/findings`,
    ask: async (page) => {
      await page.getByRole('button', { name: /^Triage #/ }).first().click()
      await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
    },
  },
  { name: 'Suppress', path: () => `/projects/${project}/findings/${finding}`, ask: page => page.locator('[data-action="suppress"]').click() },
  { name: 'Export', path: () => `/projects/${project}/findings`, ask: page => page.getByRole('main').getByRole('button', { name: 'Export', exact: true }).click() },
  { name: 'Archive', path: () => `/projects/${project}/settings`, ask: page => page.locator('#settings-archive').click() },
  { name: 'Rename a team', path: () => `/settings/teams/${team}`, ask: press('Rename') },
  { name: 'Delete a team', path: () => `/settings/teams/${team}`, ask: press('Delete the team') },
]

for (const asked of dialogs) {
  test(`keeps each control of ${asked.name}'s dialog in view at 320 by 256`, async ({ page }) => {
    await signIn(page, people.admin.subject)
    await page.goto(asked.path())
    await asked.ask(page)
    const dialog = page.locator('[role="dialog"], [role="alertdialog"]')
    await expect(dialog).toBeVisible()
    await page.setViewportSize({ width: 320, height: 256 })
    await dialog.evaluate(part => Promise.all(part.getAnimations().map(animation => animation.finished)))
    expect(await dialog.evaluate(part => part.getBoundingClientRect().height), 'the dialog is no taller than the window').toBeLessThanOrEqual(256)
    expect(await dialog.evaluate(part => part.scrollWidth - part.clientWidth), 'the dialog scrolls one way').toBeLessThanOrEqual(0)

    // Tab until it comes round to a control it already reached.
    const reached: string[] = []
    for (let presses = 0; presses < 60; presses += 1) {
      await page.keyboard.press('Tab')
      const focused = await focusInDialog(page)
      expect(focused, `a control of the dialog holds the focus after ${reached.at(-1) ?? 'the dialog opened'}`).toBeDefined()
      if (focused!.again) {
        break
      }
      reached.push(focused!.id)
      expect(focused!.cut, `${focused!.id} cut`).toBeLessThanOrEqual(0.5)
    }
    expect(reached.length, reached.join(', ')).toBeGreaterThan(1)
    expect(reached.length, 'the focus came round').toBeLessThan(60)
  })
}
