import type { Page } from '@playwright/test'
import type { Stack } from './stack'
import { expect, signedIn, signIn, test } from './fixtures'
import { people } from './server'
import { startStack } from './stack'

// A change of who can do what asks for a sign-in from the last 10 minutes. In the three browsers, since the way back from the
// provider is a navigation from another site, which each decides alone to send which cookie with. Each platform is the spec's own:
// a sign-in is made old in its database, which would be old for every other spec of the shared one.

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Confirm it is you', exact: true })
const roleOf = (page: Page, name: string) => page.getByRole('combobox', { name: new RegExp(`^Role of ${name}: `) })
const toast = (page: Page, words: string) => page.getByRole('region', { name: /Notifications/ }).getByText(words, { exact: true })

/** The session's cookie, whose value a confirmed sign-in replaces. */
async function sessionOf(page: Page, stack: Stack) {
  return (await page.context().cookies(stack.appURL)).find(cookie => cookie.name.endsWith('qp-session'))?.value
}

test.describe('with an identity provider', { tag: '@browsers' }, () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('has an admin who signed in a while ago confirm it is them, brings them back to the control, and then changes the role', async ({ page, playwright }) => {
    await (await signedIn(playwright, people.triager.subject, stack.appURL)).dispose()
    await signIn(page, people.admin.subject, stack.appURL)
    stack.ageSignIns(11)
    const before = await sessionOf(page, stack)
    await page.goto(`${stack.appURL}/settings/members`)
    const role = roleOf(page, people.triager.name)

    await role.selectOption('triager')
    await expect(dialog(page)).toContainText('Changing who can do what needs a sign-in from the last 10 minutes. You come back to this page afterwards.')

    // Escape is a change of mind: the focus is on the select again, which shows the role they hold.
    await page.keyboard.press('Escape')
    await expect(dialog(page)).toBeHidden()
    await expect(role).toBeFocused()
    await expect(role, 'nothing was changed').toHaveValue('no role')

    await role.selectOption('triager')
    await expect(dialog(page).getByRole('link', { name: 'Sign in again', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')

    // Back from the provider, on the same page, in a session of its own, with the focus on what they had chosen.
    await expect(dialog(page)).toBeHidden()
    await expect(page).toHaveURL(`${stack.appURL}/settings/members`)
    await expect(role).toBeFocused()
    await expect(role, 'nothing is changed for them').toHaveValue('no role')
    expect(await sessionOf(page, stack)).not.toBe(before)

    await role.selectOption('triager')
    await expect(toast(page, `${people.triager.name} is now triager.`)).toBeVisible()
    await page.reload()
    await expect(role).toHaveValue('triager')
  })
})

test.describe('with an identity provider that does not reach the strength asked for', { tag: '@browsers' }, () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject, strength: { asked: '2', given: '1' } })
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  test('says that the sign-in was not strong enough, changes nothing, and has a way back to the page', async ({ page }) => {
    // They signed in a moment ago, at a strength below the one named, which does not count.
    await signIn(page, people.admin.subject, stack.appURL)
    const before = await sessionOf(page, stack)
    await page.goto(`${stack.appURL}/settings/teams`)
    await page.getByRole('button', { name: 'New team', exact: true }).click()
    await dialog(page).getByRole('link', { name: 'Sign in again', exact: true }).click()

    await expect(page.getByRole('heading', { name: 'Confirm it is you', level: 1 })).toBeVisible()
    await expect(page.getByRole('alert')).toHaveText('That sign-in was not strong enough for this change: use the way your organization asks for, such as a passkey.')
    expect(await sessionOf(page, stack), 'the session they had is theirs still').toBe(before)

    await page.getByRole('link', { name: 'Go back', exact: true }).click()
    await expect(page).toHaveURL(`${stack.appURL}/settings/teams`)
    await expect(page.getByRole('button', { name: 'New team', exact: true })).toBeFocused()
  })
})

test.describe('on one machine', { tag: '@browsers' }, () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  test('has the admin type a new code of the console, brings them back to the control, and then makes the team', async ({ page }) => {
    const typeTheCode = async () => {
      await page.getByLabel('One-time code').fill(await stack.code())
      await page.getByRole('button', { name: 'Sign in', exact: true }).click()
    }
    await page.goto(`${stack.appURL}/settings/teams`)
    await typeTheCode()
    const make = page.getByRole('button', { name: 'New team', exact: true })
    await expect(make).toBeVisible()

    // A platform that starts prints a code, as one that is asked for one does: the first was used, and this is the one to type.
    await stack.restart()
    stack.ageSignIns(11)
    await page.reload()
    await make.click()
    await expect(dialog(page)).toContainText('A new code is printed where the platform runs. You type it on the next page and come back to this one.')
    await dialog(page).getByRole('button', { name: 'Get a new code', exact: true }).click()

    await expect(page.getByRole('heading', { name: 'Confirm it is you', level: 1 })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Go back', exact: true })).toBeVisible()
    await typeTheCode()
    await expect(page).toHaveURL(`${stack.appURL}/settings/teams`)
    await expect(make).toBeFocused()
    await page.keyboard.press('Enter')

    await page.getByLabel('Name', { exact: true }).fill('Payments')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Created Payments.')).toBeVisible()
  })
})
