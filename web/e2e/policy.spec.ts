import type { Page } from '@playwright/test'
import { expect, freshSlug, newProject, queueOf, reportsCounted, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { breaking, main, people, reportBound } from './server'

// What the sign-in page draws, in its own layout (the test servers run in local mode): where a page with no one signed in lands.
const signInHeading = (page: Page) => page.getByRole('heading', { name: /^Sign in (to quorum-platform|on this machine)$/ })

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

test('runs the shell under the enforced policy with Trusted Types, with no violation', async ({ page, violations }) => {
  const response = await page.goto('/')
  const policy = response?.headers()['content-security-policy'] ?? ''
  expect(policy).toMatch(/^default-src 'none'; script-src 'nonce-[A-Za-z0-9+/]{22}' 'strict-dynamic'; style-src 'self' 'nonce-[A-Za-z0-9+/]{22}'; /)
  expect(policy).toContain('require-trusted-types-for \'script\'; trusted-types vue; report-uri /v1/csp-reports; report-to csp')
  expect(response?.headers()['content-security-policy-report-only']).toBeUndefined()

  await expect(signInHeading(page)).toBeVisible()
  const nonce = await nonceOf(page)
  expect(nonce).toMatch(/^[A-Z0-9+/]{22}$/i)
  expect(policy).toContain(`'nonce-${nonce}'`)

  // The shell, signed in: the switcher is the kit's Combobox, whose <style> element carries the nonce.
  await signIn(page, people.admin.subject)
  await page.goto('/')
  const switcher = page.locator('[data-slot="sidebar"] button[aria-haspopup="listbox"]')
  await expect(switcher).toBeVisible()
  await switcher.click()
  await expect(page.getByRole('listbox')).toBeVisible()
  const nonces = await styleNonces(page)
  expect(nonces.length).toBeGreaterThan(0)
  // Each response carries a nonce of its own: the shell's page is a new response.
  expect(new Set(nonces)).toEqual(new Set([await nonceOf(page)]))
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listbox')).toBeHidden()

  // Each display choice, in the person's menu: applied at once, told to a screen reader in the live region, and no toast.
  for (const { group, option, attribute, value, said } of [
    { group: 'Theme', option: 'Dark', attribute: 'data-theme', value: 'dark', said: 'Theme is now Dark.' },
    { group: 'Contrast', option: 'More', attribute: 'data-contrast', value: 'more', said: 'Contrast is now More.' },
  ]) {
    await page.getByRole('button', { name: people.admin.name }).click()
    await expect(page.getByRole('group', { name: group })).toBeVisible()
    await page.getByRole('menuitemradio', { name: option }).click()
    await expect(page.locator('html')).toHaveAttribute(attribute, value)
    await expect(page.getByRole('status').filter({ hasText: said })).toHaveText(said)
    await expect(page.getByRole('region', { name: /Notifications/ }).getByText(said)).toBeHidden()
  }

  // The sidebar's foot says the platform's own version as its native title, which is no tab stop.
  await expect(page.getByText(/^Reads quorum /).locator('xpath=ancestor-or-self::p[@title]')).toHaveAttribute('title', /^quorum-platform \S/)

  // What holds the policy from here on is not a count read at once: the fixture of every spec fails a
  // test whose page saw a violation, in the three browsers, and the last spec of each reads the reports.
  expect(violations).toEqual([])
})

test('opens and closes the chooser\'s Popover under the policy, with no violation', async ({ page, playwright, violations }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const slug = freshSlug('policy')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('all-profiles'))).status()).toBe(201)
  const [first] = await queueOf(admin, slug)
  await admin.dispose()
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/findings/${first!.number}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

  // The chooser, in Reka's Popover: it takes the focus, the keys are its own, Escape closes it.
  for (const [key, title] of [['f', 'Why false?'], ['n', 'Why not exploitable?']] as const) {
    await page.keyboard.press(key)
    const chooser = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: title }) })
    await expect(chooser).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(chooser).toBeHidden()
  }

  expect(violations).toEqual([])
})

// The page's check, in two tests. The first passes, and proves the path: the event a page dispatches is what
// the fixture's list holds, which the test reads and then empties, so that the fixture has nothing to fail it
// for. The event is the browser's own kind, dispatched by hand, which no report follows: the count of reports
// stays zero.
const violation = { effectiveDirective: 'script-src', blockedURI: 'inline', sample: 'a deliberate event' }
function dispatchViolation(page: Page) {
  return page.evaluate((init) => {
    document.dispatchEvent(new SecurityPolicyViolationEvent('securitypolicyviolation', init))
  }, violation)
}

test('hands the fixture the violation a page saw, on the shared server', async ({ page, violations }) => {
  await page.goto('/')
  await expect(signInHeading(page)).toBeVisible()

  await dispatchViolation(page)

  await expect.poll(() => violations.length).toBe(1)
  expect(violations[0]).toMatchObject({ document: expect.stringContaining(main.appURL), directive: 'script-src', blocked: 'inline', sample: 'a deliberate event' })
  // Only the deliberate one leaves the list: a real violation a page of this test saw still fails it.
  const deliberate = violations.findIndex(seen => seen.sample === violation.sample)
  if (deliberate >= 0) {
    violations.splice(deliberate, 1)
  }
})

// The second is the fixture failing a test, which only a test that fails shows. It passes whatever fails, so
// the first holds that it fails for this: a violation a page saw.
test('fails a test whose page saw a violation on the shared server', async ({ page }) => {
  test.fail()
  await page.goto('/')
  await expect(signInHeading(page)).toBeVisible()
  await dispatchViolation(page)
})

function writeThroughInnerHTML(page: Page) {
  return page.evaluate(() => {
    // Caught in the page: a browser words the error its own way, and what is the
    // same in all three is its name.
    try {
      // The policy's refusal of this write is what the test is of.
      // eslint-disable-next-line no-restricted-properties
      document.body.innerHTML = '<b>x</b>'
      return 'written'
    } catch (error) {
      return (error as Error).name
    }
  })
}

// This one breaks the policy on purpose, so it runs against the second server: the first one's count of
// reports must stay zero. The refusal is a violation, and the browser tells the platform of it: it is also the
// control of the count the last spec of each browser reads, which shows that the count can go above zero. It
// is the only write on this server in the test, so a count above what it was before the write is this one's
// report. Headless Chromium delivers no report to the server here, so there is nothing to count in it: the
// page's check holds it.
test('refuses a string written through innerHTML, since Trusted Types are enforced, and has the browser report it', async ({ page, request, browserName }) => {
  await page.goto(breaking.appURL)
  await expect(signInHeading(page)).toBeVisible()
  const before = await reportsCounted(request, breaking)
  const written = Date.now()

  expect(await writeThroughInnerHTML(page)).toBe('TypeError')
  await expect(signInHeading(page)).toBeVisible()

  if (browserName === 'chromium') {
    test.info().annotations.push({ type: 'report', description: 'headless Chromium delivers no report to the server here: the page\'s check holds it' })
    return
  }
  await expect.poll(() => reportsCounted(request, breaking), { timeout: reportBound, intervals: [50] }).toBeGreaterThan(before)
  test.info().annotations.push({ type: 'report', description: `${browserName} delivered its report in ${Date.now() - written} ms` })
})
