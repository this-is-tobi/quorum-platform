import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from '@playwright/test'
import { freshSlug, newProject, resultFile, signedIn, signIn, upload } from './fixtures'
import { breaking, main, people } from './server'

interface Violation {
  directive: string
  blocked: string
  sample: string
}

// Every securitypolicyviolation event the page sees is kept in window.violations,
// from before its first script runs.
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    const seen: Violation[] = []
    Object.assign(window, { violations: seen })
    document.addEventListener('securitypolicyviolation', (event) => {
      seen.push({ directive: event.effectiveDirective, blocked: event.blockedURI, sample: event.sample })
    })
  })
})

const violationsOf = (page: Page) => page.evaluate(() => (window as unknown as { violations: Violation[] }).violations)

function nonceOf(page: Page) {
  return page.evaluate(
    () => (document.querySelector('meta[property="csp-nonce"]') as HTMLMetaElement).nonce,
  )
}

// The nonce of every <style> element in the document: Reka's Select adds one
// when it opens, which the policy lets run only with the nonce (PF2).
function styleNonces(page: Page) {
  return page.evaluate(
    () => Array.from(document.querySelectorAll('style'), style => style.nonce),
  )
}

async function reportsCounted(request: APIRequestContext): Promise<boolean> {
  const metrics = await (await request.get(`${main.internalURL}/metrics`)).text()
  return metrics.includes('quorum_platform_csp_reports_total')
}

test('runs the shell under the enforced policy with Trusted Types, with no violation', async ({ page, request }) => {
  const response = await page.goto('/')
  const policy = response?.headers()['content-security-policy'] ?? ''
  expect(policy).toMatch(/^default-src 'none'; script-src 'nonce-[A-Za-z0-9+/]{22}' 'strict-dynamic'; style-src 'self' 'nonce-[A-Za-z0-9+/]{22}'; /)
  expect(policy).toContain('require-trusted-types-for \'script\'; trusted-types vue; report-uri /v1/csp-reports; report-to csp')
  expect(response?.headers()['content-security-policy-report-only']).toBeUndefined()

  await expect(page.getByRole('banner').getByText(/^quorum/)).toBeVisible()
  const nonce = await nonceOf(page)
  expect(nonce).toMatch(/^[A-Z0-9+/]{22}$/i)
  expect(policy).toContain(`'nonce-${nonce}'`)

  // The keys, in Reka's Dialog.
  await page.keyboard.press('?')
  const keys = page.getByRole('dialog', { name: 'Keys' })
  await expect(keys).toBeVisible()
  await expect(keys.getByText('the map of keys, in a dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(keys).toBeHidden()

  // Each control, in Reka's Select, whose <style> element carries the nonce, and a toast for each choice.
  for (const { control, option, toast } of [
    { control: 'Theme', option: 'dark', toast: 'Theme is now dark.' },
    { control: 'Contrast', option: 'more', toast: 'Contrast is now more.' },
  ]) {
    await page.getByRole('combobox', { name: control }).click()
    await expect(page.getByRole('listbox')).toBeVisible()
    const nonces = await styleNonces(page)
    expect(nonces.length).toBeGreaterThan(0)
    expect(new Set(nonces)).toEqual(new Set([nonce]))
    await page.getByRole('option', { name: option }).click()
    await expect(page.getByRole('listbox')).toBeHidden()
    // Scoped to the toasts' region: Reka also announces each toast, for a screen reader, in a live region of its own.
    await expect(page.getByRole('region', { name: /Notifications/ }).getByText(toast)).toBeVisible()
  }
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('html')).toHaveAttribute('data-contrast', 'more')

  // The tooltip on the role.
  await page.getByRole('banner').getByText('not signed in').hover()
  await expect(page.getByText('Your role decides what you can do here.').first()).toBeVisible()

  expect(await violationsOf(page)).toEqual([])
  // A browser sends its report as the violation happens: a moment is all it needs.
  await page.waitForTimeout(500)
  expect(await reportsCounted(request)).toBe(false)
})

test('opens and closes the chooser\'s Popover under the policy, with no violation', async ({ page, request, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const slug = freshSlug('policy')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('all-profiles'))).status()).toBe(201)
  await admin.dispose()
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/findings`)
  await expect(page.locator('tr[aria-selected="true"]')).toBeVisible()

  // The chooser, in Reka's Popover: it takes the focus, the keys are its own, Escape closes it.
  for (const [key, title] of [['f', 'Why false?'], ['n', 'Why not exploitable?']] as const) {
    await page.keyboard.press(key)
    const chooser = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: title }) })
    await expect(chooser).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(chooser).toBeHidden()
  }

  expect(await violationsOf(page)).toEqual([])
  await page.waitForTimeout(500)
  expect(await reportsCounted(request)).toBe(false)
})

// This one breaks the policy on purpose, so it runs against the second server:
// the first one's count of reports must stay zero.
test('refuses a string written through innerHTML, since Trusted Types are enforced', async ({ page }) => {
  await page.goto(breaking.appURL)
  await expect(page.getByRole('banner').getByText(/^quorum/)).toBeVisible()

  // Caught in the page: a browser words the error its own way, and what is the
  // same in all three is its name.
  const outcome = await page.evaluate(() => {
    try {
      document.body.innerHTML = '<b>x</b>'
      return 'written'
    } catch (error) {
      return (error as Error).name
    }
  })

  expect(outcome).toBe('TypeError')
  await expect(page.getByRole('banner').getByText(/^quorum/)).toBeVisible()
})
