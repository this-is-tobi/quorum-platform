import type { Page } from '@playwright/test'
import { editedFinding, expect, freshSlug, newProject, newTeam, queueOf, reportsCounted, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { reachable } from './reachable'
import { breaking, main, people, reportBound } from './server'
import { switcherOf } from './views'

// What the sign-in page draws, in its own layout (the test servers run in local mode): where a page with no one signed in lands.
const signInHeading = (page: Page) => page.getByRole('heading', { name: /^Sign in (to quorum-platform|on this machine)$/ })

function nonceOf(page: Page) {
  return page.evaluate(
    () => (document.querySelector('meta[property="csp-nonce"]') as HTMLMetaElement).nonce,
  )
}

// The nonce of every <style> element in the document: a Reka viewport (a Select's, a Combobox's) adds one when it
// opens, which the policy lets run only with the nonce (PF2). No part in use draws one today, so there is none to read.
function styleNonces(page: Page) {
  return page.evaluate(
    () => Array.from(document.querySelectorAll('style'), style => style.nonce),
  )
}

test('runs the shell under the enforced policy with Trusted Types, with no violation', { tag: '@browsers' }, async ({ page, playwright, violations }) => {
  // The switcher is in the bar of a project's pages.
  const admin = await signedIn(playwright, people.admin.subject)
  const slug = freshSlug('policy')
  await newProject(admin, slug)
  await admin.dispose()

  const response = await page.goto('/')
  const policy = response?.headers()['content-security-policy'] ?? ''
  expect(policy).toMatch(/^default-src 'none'; script-src 'nonce-[A-Za-z0-9+/]{22}' 'strict-dynamic'; style-src 'self' 'nonce-[A-Za-z0-9+/]{22}'; /)
  expect(policy).toContain('require-trusted-types-for \'script\'; trusted-types vue; report-uri /v1/csp-reports; report-to csp')
  expect(response?.headers()['content-security-policy-report-only']).toBeUndefined()

  await expect(signInHeading(page)).toBeVisible()
  const nonce = await nonceOf(page)
  expect(nonce).toMatch(/^[A-Z0-9+/]{22}$/i)
  expect(policy).toContain(`'nonce-${nonce}'`)

  // The shell, signed in: the switcher is the kit's Popover over a Listbox, opened once under the enforced policy.
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/runs`)
  const switcher = switcherOf(page)
  await expect(switcher).toBeVisible()
  await switcher.click()
  await expect(page.getByRole('listbox')).toBeVisible()
  // Each response carries a nonce of its own: the shell's page is a new response, and a <style> a part draws wears it.
  const pageNonce = await nonceOf(page)
  expect((await styleNonces(page)).filter(styled => styled !== pageNonce)).toEqual([])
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

  // The foot of the person's menu says which quorum releases the platform reads, and its own version.
  await page.getByRole('button', { name: people.admin.name }).click()
  await expect(page.getByRole('menu').getByText(/^Reads quorum \S/)).toBeVisible()
  await expect(page.getByRole('menu').getByText(/^quorum-platform \S/)).toBeVisible()
  await page.keyboard.press('Escape')

  // What holds the policy from here on is not a count read at once: the fixture of every spec fails a
  // test whose page saw a violation, in the three browsers, and the last spec of each reads the reports.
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

test('hands the fixture the violation a page saw, on the shared server', { tag: '@browsers' }, async ({ page, violations }) => {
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

// The second is the fixture failing a test, which only a test that fails shows: it is expected to fail, in the three
// browsers, because the fixture does fail it (the failure is the thing checked, and no other test of the suite does
// this). It passes whatever fails, so the first holds that it fails for this: a violation a page saw.
test('fails a test whose page saw a violation on the shared server', { tag: '@browsers' }, async ({ page }) => {
  test.fail(true, 'the fixture fails a test whose page saw a violation: that failure is what this test is of')
  await page.goto('/')
  await expect(signInHeading(page)).toBeVisible()
  await dispatchViolation(page)
})

// The same two tests for the check of requests. A page goes to an address off the origin, which the test's route answers
// (no request leaves the machine), and the request the page made is what the fixture holds.
test('hands the fixture the request a page made off the origin, on the shared server', { tag: '@browsers' }, async ({ page, offOrigin }) => {
  await page.route('https://example.com/**', route => route.fulfill({ contentType: 'text/html', body: '<p>answered by the test</p>' }))
  await page.goto('/')
  await expect(signInHeading(page)).toBeVisible()

  await page.goto('https://example.com/asked-for')

  await expect.poll(() => offOrigin).toEqual(['https://example.com/asked-for'])
  // Only the deliberate one leaves the list: a real request a page of this test made still fails it.
  offOrigin.splice(0)
})

test('fails a test whose page made a request off the origin on the shared server', { tag: '@browsers' }, async ({ page }) => {
  test.fail(true, 'the fixture fails a test whose page asked for an address off the origin: that failure is what this test is of')
  await page.route('https://example.com/**', route => route.fulfill({ contentType: 'text/html', body: '<p>answered by the test</p>' }))
  await page.goto('/')
  await expect(signInHeading(page)).toBeVisible()
  await page.goto('https://example.com/asked-for')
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
test('refuses a string written through innerHTML, since Trusted Types are enforced, and has the browser report it', { tag: '@browsers' }, async ({ page, request, browserName }) => {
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

// The page of a terminal's sign-in, under the enforced policy: the code a person types goes to the platform in the body of a request
// and is in no address, a person's history, a referrer or a log would otherwise keep it, and the page draws nothing that fetches or
// links off the origin. The two steps are opened (the fixture fails the test on a violation, and on a request off the origin).
test('sends the code of a terminal in a request body and in no address, on the device page', async ({ page, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const project = freshSlug('policy-device')
  await newProject(admin, project)
  const begun = await admin.post('/auth/device', {
    form: { client_id: 'quorum-runner', resource: `${main.appURL}/v1/projects/${project}` },
    headers: { 'X-Quorum-Platform': '1' },
  })
  expect(begun.status(), await begun.text()).toBe(200)
  const { user_code: code } = await begun.json() as { user_code: string }
  await admin.dispose()

  await signIn(page, people.admin.subject)
  const asked: Array<{ method: string, url: string, body: string | null }> = []
  page.on('request', request => asked.push({ method: request.method(), url: request.url(), body: request.postData() }))
  await page.goto(`/projects/${project}/device`)
  await expect(page.locator('#device-code')).toBeFocused()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await page.locator('#device-code').fill(code)
  await page.locator('#device-continue').click()
  await expect(page.locator('[data-step="review"] #device-allow')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  const checks = asked.filter(request => request.url.endsWith(`/v1/projects/${project}/device-sign-ins/check`))
  expect(checks.map(request => request.method)).toEqual(['POST'])
  expect(JSON.parse(checks[0]!.body ?? '{}')).toEqual({ userCode: code })
  const plain = code.replace('-', '')
  for (const { url } of asked) {
    expect(url, 'an address the page asked for').not.toContain(code)
    expect(url, 'an address the page asked for').not.toContain(plain)
  }
  expect(page.url()).not.toContain(plain)
})

// The finding page of an edit, under the enforced policy: a proposal's card, the question a confirm asks and the banner of the alias it
// makes draw a result's text and a link inside the app, and nothing that fetches or links off the origin. The fixture fails the test on a
// violation, and on a request off the origin.
test('draws a proposal, its question and an alias with nothing that fetches or links off the origin, on the finding page', async ({ page, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const project = freshSlug('policy-identity')
  await newProject(admin, project)
  const { fresh } = await editedFinding(admin, project)
  await admin.dispose()

  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/findings/${fresh}`)
  await expect(page.locator('[data-action="confirm"]')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await page.locator('[data-action="confirm"]').click()
  await expect(page.locator('[role="alertdialog"]')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await page.locator('[role="alertdialog"]').getByRole('button', { name: 'Make them one', exact: true }).click()
  await expect(page.locator('[data-slot="merged-banner"]')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })
})

// The finding page of a suppression, under the enforced policy: the dialog that asks for it is a chunk the page reads when it is first
// asked for, and the lines that say it, the banner's and the decisions', draw a person's name and a date and nothing that fetches or links
// off the origin. The fixture fails the test on a violation, and on a request off the origin.
test('draws the suppress dialog, a suppression and its lines with nothing that fetches or links off the origin, on the finding page', async ({ page, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const project = freshSlug('policy-suppress')
  await newProject(admin, project)
  expect((await upload(admin, project, resultFile('minimal'))).status()).toBe(201)
  const number = (await queueOf(admin, project))[0]!.number
  await admin.dispose()

  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/findings/${number}`)
  await page.locator('[data-action="suppress"]').click()
  await expect(page.getByText('A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.', { exact: true })).toBeVisible()
  await expect(page.getByText(/^Until \d{4}-\d{2}-\d{2} \(\d+ days?, the organization's setting\)$/)).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await page.locator('[role="dialog"] button[type="submit"]').click()
  await expect(page.getByText(/Suppressed by .+ · until \d{4}-\d{2}-\d{2} · re-check when its row changes/)).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })
})

// The platform page's days a decision holds, under the enforced policy: its fields, and the refusal drawn under one, hold nothing that fetches or
// links off the origin. The fixture fails the test on a violation, and on a request off the origin. Nothing is saved.
test('draws the days a decision holds and a refusal under its field with nothing that fetches or links off the origin, on the platform page', async ({ page }) => {
  await signIn(page, people.admin.subject)
  await page.goto('/settings/platform')
  await expect(page.locator('#triage-not-exploitable')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await page.locator('#triage-suppression').fill('0')
  await page.locator('#triage-suppression').press('Enter')
  await expect(page.locator('#triage-suppression-error')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })
})

// A project's Rules card, under the enforced policy: its field, its words and the refusal drawn under the field hold nothing that
// fetches, and the one link off the origin is the card's own, to quorum's section on reviewing pushes, which is no request until it is
// clicked. The fixture fails the test on a violation, and on a request off the origin. Nothing is saved.
test('draws the Rules card and a refusal under its field with the link to quorum\'s section as the one off the origin, on the settings page', async ({ page, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const project = freshSlug('policy-rules')
  await newProject(admin, project)
  await admin.dispose()
  const guide = 'https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/80-reports.md#reviewing-pushes-to-the-default-branch'

  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/settings`)
  await expect(page.locator('#rules-on')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [guide], handlers: [] })

  await page.locator('#rules-on').click()
  await page.locator('#rules-runs').fill('1')
  await page.locator('#rules-runs').press('Enter')
  await expect(page.locator('#rules-runs-error')).toBeVisible()
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [guide], handlers: [] })
})

// A team's name is a person's text, drawn on the teams page, on the team's own, in the question its deletion asks, among a
// project's members and in the audit log: one that is markup reads as the text it is on each, and nothing of it fetches, links or runs.
test('draws a team whose name is markup as the text it is, on the pages of the teams, of a project\'s members and of the audit log', async ({ page, playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  const [project, slug] = [freshSlug('policy-team'), freshSlug('policy-team')]
  const name = `<img src="https://example.com/${slug}.png" onerror="alert(1)">`
  await newProject(admin, project)
  await newTeam(admin, { slug, name }, [people.admin.subject], { [project]: 'viewer' })
  await admin.dispose()
  const inert = async () => expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [], handlers: [] })

  await signIn(page, people.admin.subject)
  await page.goto('/settings/teams')
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible()
  await inert()
  await page.goto(`/projects/${project}/settings/members`)
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible()
  await inert()
  await page.goto(`/settings/audit?what=roles&project=${project}`)
  await expect(page.getByText(`gave the team ${name} the role viewer`, { exact: true })).toBeVisible()
  await inert()
  await page.goto(`/settings/teams/${slug}`)
  await page.getByRole('button', { name: 'Delete the team', exact: true }).click()
  await expect(page.getByRole('alertdialog', { name: `Delete ${name}?`, exact: true })).toBeVisible()
  await inert()
})
