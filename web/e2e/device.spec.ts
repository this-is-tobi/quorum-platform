import type { APIRequestContext } from '@playwright/test'
import type { Stack } from './stack'
import { expect, freshSlug, newProject, test } from './fixtures'
import { root } from './server'
import { startStack } from './stack'

// A terminal's sign-in, in Chromium (Decision 23), against a platform of its own in the local mode, which serves http at the loopback
// where `quorum-runner` trusts it. The runner is started the way a person starts it, at a pseudo-terminal, with no CI token and with
// `CI` out of its environment (GitHub's runners set it, and the runner never waits for a person there): it shows a code on its
// screen, and the person types it on the project's page and allows it. The waits are on an id, a text or an attribute, never on
// a name (the Firefox finding of Decision 25).

const result = `${root}internal/ingest/testdata/results/minimal.json`
const unknownCode = 'No sign-in waits for this code at this project: check the code on your terminal, or start again.'

let stack: Stack
let local: APIRequestContext
let name: string
const project = freshSlug('device')

test.beforeAll(async ({ playwright }) => {
  stack = await startStack({ mode: 'local' })
  local = await playwright.request.newContext({ baseURL: stack.appURL })
  const signedInLocally = await local.post('/auth/local', { data: { code: await stack.code() }, headers: { 'X-Quorum-Platform': '1' } })
  expect(signedInLocally.status(), await signedInLocally.text()).toBe(204)
  await newProject(local, project)
  name = ((await (await local.get('/v1/me')).json()) as { name: string }).name
})

test.afterAll(async () => {
  await local?.dispose()
  // A stack whose start failed is unset, and its start cleaned up after itself.
  await stack?.stop()
})

const code = (page: import('@playwright/test').Page) => page.locator('#device-code')

async function openDevicePage(page: import('@playwright/test').Page) {
  await page.context().addCookies((await local.storageState()).cookies)
  await page.goto(`${stack.appURL}/projects/${project}/device`)
  await expect(code(page)).toBeFocused()
}

test('a person allows a terminal\'s code and the run arrives', async ({ page }) => {
  const terminal = stack.terminal(project, result)
  const shown = await terminal.code()
  await openDevicePage(page)
  await expect(page).toHaveTitle(`Allow a submission · ${project} · quorum-platform`)

  // The first step: the code, and Enter in the field is Continue, which asks the platform and decides nothing.
  const decided: string[] = []
  page.on('request', request => request.url().endsWith('/device-sign-ins') && decided.push(request.method()))
  await code(page).fill(shown)
  await page.keyboard.press('Enter')

  // The second step: what the terminal asks, as the person it submits as, and neither button is the default.
  await expect(page.locator('#device-review')).toBeFocused()
  await expect(page.locator('#device-review')).toHaveText(`quorum-runner asks to submit results to ${project} as ${name} for 10 minutes. It was started just now.`)
  await page.keyboard.press('Enter')
  await expect(page.locator('#device-result')).toHaveCount(0)
  expect(decided).toEqual([])

  await page.locator('#device-allow').click()
  await expect(page.locator('#device-result')).toHaveText(new RegExp(`^Allowed\\. Go back to your terminal: it submits as ${name} until \\d\\d:\\d\\d:\\d\\d\\.$`))
  await expect(page.locator('#device-result')).toBeFocused()
  expect(decided).toEqual(['POST'])

  // The terminal, which polled, is given the person's token and submits.
  expect(await terminal.exit(), terminal.screen()).toBe(0)
  const screen = terminal.screen().replaceAll('\r', '')
  expect(screen).toContain(`to submit as yourself, open ${stack.appURL}/projects/${project}/device and enter ${shown}\n`)
  expect(screen).toContain('waiting for you to allow it there (the code expires in 10 minutes)\n')
  expect(screen).toContain(`submitted run #1 of ${project}: range `)
  expect(screen).toContain(`  ${stack.appURL}/projects/${project}/runs/1\n`)

  // The run is the person's: an upload, by the one who allowed the code.
  const run = await (await local.get(`/v1/projects/${project}/runs/1`)).json()
  expect(run).toMatchObject({ provenance: 'upload', uploadedBy: name })
  await page.goto(`${stack.appURL}/projects/${project}/runs/1`)
  await expect(page.getByText(`uploaded by ${name}`, { exact: false }).first()).toBeVisible()
})

test('a person denies a terminal\'s code and the terminal is refused', async ({ page }) => {
  const terminal = stack.terminal(project, result)
  const shown = await terminal.code()
  await openDevicePage(page)

  await code(page).fill(shown.toLowerCase())
  await page.locator('#device-continue').click()
  await page.locator('#device-deny').click()

  await expect(page.locator('#device-result')).toHaveText('Denied. The terminal\'s request ends.')
  await expect(page.locator('#device-result')).toBeFocused()
  expect(await terminal.exit(), terminal.screen()).toBe(2)
  expect(terminal.screen().replaceAll('\r', '')).toContain('refused: the sign-in was denied at the platform\n')
  // The code is spent: typing it again is a code no sign-in waits under.
  await page.goto(`${stack.appURL}/projects/${project}/device`)
  await code(page).fill(shown)
  await page.locator('#device-continue').click()
  await expect(page.locator('#device-code-error')).toHaveText(unknownCode)
})

test('a wrong code says so under the field', async ({ page }) => {
  await openDevicePage(page)

  await code(page).fill('BCDF-GHJK')
  await page.locator('#device-continue').click()

  await expect(page.locator('#device-code-error')).toHaveText(unknownCode)
  await expect(code(page)).toBeFocused()
  await expect(code(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(code(page)).toHaveAttribute('aria-describedby', 'device-code-error device-code-help')
  await expect(code(page)).toHaveValue('BCDF-GHJK')
  await expect(page.locator('[data-step="review"]')).toHaveCount(0)
})

test('the code field and its button are whole with letters twice the size on a phone, and nothing scrolls sideways', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 })
  await openDevicePage(page)
  await page.evaluate(() => { document.documentElement.style.fontSize = '32px' })

  for (const part of [code(page), page.locator('#device-continue')]) {
    await part.scrollIntoViewIfNeeded()
    const box = (await part.boundingBox())!
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(375)
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
})
