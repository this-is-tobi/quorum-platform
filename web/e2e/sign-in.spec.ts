import type { Locator, Page } from '@playwright/test'
import type { Stack } from './stack'
import { beginSignIn, expect, giveRole, setReaderFontSize, signedIn, signIn, test } from './fixtures'
import { breaking, main, mainPorts, people, providerURL } from './server'
import { startStack } from './stack'
import { copyFailure, refuseTheClipboard } from './views'

// The sign-in, in the three browsers: they differ on cookies, which is what the OIDC mode's
// __Host- prefixed, Secure cookies and the local mode's plain one depend on (PF7).

const issuer = providerURL(mainPorts.provider)

// A page outside the app with letters twice the size, and in the window that a zoom of 400% leaves: at its top nothing
// of it lies above the window or past its sides, and scrolling down alone brings its last button wholly into view.
async function holdsItsPage(page: Page, last: Locator) {
  for (const [width, height, letters] of [[1360, 900, 16], [375, 800, 32], [320, 256, 16]] as const) {
    const size = `at ${width} by ${height} with letters of ${letters}px`
    await page.setViewportSize({ width, height })
    await setReaderFontSize(page, letters)
    await page.evaluate(() => window.scrollTo({ top: 0, left: 0, behavior: 'instant' }))
    const outside = await page.getByRole('main').evaluate(main => [...main.querySelectorAll('*')]
      .filter((part) => {
        const box = part.getBoundingClientRect()
        // What a screen reader alone gets is a dot of one pixel, which the eye loses nothing of.
        return box.width > 1 && box.height > 1 && (box.top < -0.5 || box.left < -0.5 || box.right > document.documentElement.clientWidth + 0.5)
      })
      .map(part => `${part.tagName} ${part.textContent?.trim().slice(0, 40)}`))
    expect(outside, `cut off ${size}`).toEqual([])
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `sideways ${size}`).toBe(0)

    await last.evaluate(part => window.scrollBy({ top: Math.max(0, part.getBoundingClientRect().bottom - window.innerHeight), behavior: 'instant' }))
    const box = (await last.boundingBox())!
    expect(box.y, `the top of the last button ${size}`).toBeGreaterThanOrEqual(-0.5)
    expect(box.y + box.height, `the bottom of the last button ${size}`).toBeLessThanOrEqual(height + 0.5)
  }
}

test.describe('the refused callbacks, on the server every spec shares', { tag: '@browsers' }, () => {
  const causes = [
    { cause: 'expired', words: 'Sign-in failed: it took longer than 10 minutes, or the link was used already.' },
    { cause: 'refused', words: 'Sign-in failed: the identity provider refused it (access_denied).' },
    { cause: 'issuer', words: 'Sign-in failed: the answer names another identity provider than this platform\'s.' },
    { cause: 'exchange', words: 'Sign-in failed: the identity provider did not exchange the code.' },
    { cause: 'token', words: 'Sign-in failed: the identity provider\'s token did not verify.' },
  ]

  for (const { cause, words } of causes) {
    test(`shows the words of a refused callback, ${cause}`, async ({ page }) => {
      // Each is the callback the platform really refuses, but the token's: the test provider
      // signs every token well, so that one is the address the platform redirects to.
      const callback = async (query: (state: string) => string) => {
        const { state } = await beginSignIn(page.request)
        return page.goto(`/auth/callback?${query(state)}`)
      }
      switch (cause) {
        case 'expired':
          await page.goto('/auth/callback?state=never-begun')
          break
        case 'refused':
          await callback(state => `state=${state}&error=access_denied&iss=${encodeURIComponent(issuer)}`)
          break
        case 'issuer':
          await callback(state => `state=${state}&code=x&iss=${encodeURIComponent('https://other.example.com')}`)
          break
        case 'exchange':
          await callback(state => `state=${state}&code=not-a-code&iss=${encodeURIComponent(issuer)}`)
          break
        default:
          await page.goto('/sign-in?failed=token')
      }

      await expect(page).toHaveURL(/\/sign-in\?failed=/)
      await expect(page.getByRole('heading', { name: 'Sign in to quorum-platform' })).toBeVisible()
      await expect(page.getByRole('alert')).toHaveText(words)
      await expect(page.getByRole('link', { name: `Sign in with localhost:${mainPorts.provider}` })).toBeVisible()
    })
  }
})

test('waits for the person when a page of another origin begins their sign-in', { tag: '@browsers' }, async ({ page }) => {
  await page.goto(`${breaking.appURL}/sign-in/local`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await page.evaluate(address => location.assign(address), `${main.appURL}/auth/login?return=/projects`)

  // The provider would answer at once, so the browser would have come back signed in.
  await expect(page).toHaveURL(`${main.appURL}/sign-in?return=%2Fprojects`)
  await page.getByRole('link', { name: `Sign in with localhost:${mainPorts.provider}` }).click()
  await expect(page).toHaveURL(`${main.appURL}/projects`)
})

test('holds the sign-in with a provider with letters twice the size and in a short window', async ({ page }) => {
  // After a refusal, which is the longest the page gets.
  await page.goto('/sign-in?failed=token')
  await expect(page.getByRole('alert')).toBeVisible()

  await holdsItsPage(page, page.getByRole('link', { name: `Sign in with localhost:${mainPorts.provider}` }))
})

// A title of 36px leaves the narrowest screen no room for the product's name beside the words before it.
test('draws a smaller title on a narrow window, which holds the sign-in\'s on two lines on the narrowest', async ({ page }) => {
  await page.goto('/sign-in')
  const title = page.getByRole('heading', { level: 1, name: 'Sign in to quorum-platform' })
  for (const [width, size] of [[941, '36px'], [940, '28px'], [320, '28px']] as const) {
    await page.setViewportSize({ width, height: 800 })
    await expect(title, `the title at ${width} pixels`).toHaveCSS('font-size', size)
  }
  expect(await title.evaluate(heading => Math.round(heading.getBoundingClientRect().height / Number.parseFloat(getComputedStyle(heading).lineHeight)))).toBe(2)
})

// The first run page and the person with no role need a platform no one has used, so
// they run against one of their own, over a database of its own.
test.describe('against a platform of its own, in the OIDC mode', { tag: '@browsers' }, () => {
  test.describe.configure({ mode: 'serial' })
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('shows a person with no role their identity, and the bootstrap variable while no admin exists', async ({ page }) => {
    // The bootstrap admin has not signed in, so the organization has no admin yet.
    await signIn(page, people.newcomer.subject, stack.appURL)
    await page.goto(stack.appURL)

    await expect(page.getByRole('heading', { name: 'No role yet' })).toBeVisible()
    await expect(page.getByText(`You are signed in as ${people.newcomer.name}, and this organization gives you no role yet.`)).toBeVisible()
    await expect(page.getByText(`localhost:${stack.ports.provider} · ${people.newcomer.subject}`)).toBeVisible()
    await expect(page.getByText('No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN')).toBeVisible()
    // The page has no menu around it, so it holds the way out.
    await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible()

    // Once the bootstrap admin has signed in, the sentence is no longer true, and is gone.
    const admin = await page.context().browser()!.newContext({ ignoreHTTPSErrors: true })
    await signIn(await admin.newPage(), people.admin.subject, stack.appURL)
    await admin.close()
    await page.reload()
    await expect(page.getByRole('heading', { name: 'No role yet' })).toBeVisible()
    await expect(page.getByText('No admin exists yet')).toBeHidden()
  })

  test('copies the identity of a person with no role, whole, and selects it whole with one click', async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'only Chromium lets a test grant the clipboard')
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
    await signIn(page, people.newcomer.subject, stack.appURL)
    await page.goto(stack.appURL)
    const identity = `localhost:${stack.ports.provider} · ${people.newcomer.subject}`

    const copy = page.getByRole('button', { name: 'Copy your identity' })
    await expect(copy).toHaveText('Copy')
    await copy.click()

    await expect(page.getByRole('status').filter({ hasText: 'Copied.' })).toHaveCount(1)
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(identity)
    await expect(copy).toHaveAccessibleName('Copy your identity')
    await page.getByText(identity, { exact: true }).click()
    expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(identity)
  })

  test('says to select the identity where the browser gives no clipboard, as on plain HTTP', async ({ page }) => {
    await page.addInitScript(() => Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true }))
    await signIn(page, people.newcomer.subject, stack.appURL)
    await page.goto(stack.appURL)

    await page.getByRole('button', { name: 'Copy your identity' }).click()

    await expect(page.getByRole('status').filter({ hasText: 'Not copied: select the identity and copy it.' })).toHaveCount(1)
  })

  test('wraps the words of a refused copy inside the page, at 375 pixels', async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'the layout is measured in Chromium')
    await page.setViewportSize({ width: 375, height: 800 })
    await refuseTheClipboard(page)
    await signIn(page, people.newcomer.subject, stack.appURL)
    await page.goto(stack.appURL)
    const copy = page.getByRole('button', { name: 'Copy your identity' })

    await copy.click()

    const words = copyFailure(page)
    await expect(words).toBeVisible()
    await expect(copy).toHaveAccessibleDescription('Not copied: select the identity and copy it.')
    const box = (await words.boundingBox())!
    expect(box.x + box.width).toBeLessThanOrEqual(375)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  })

  test('holds the page of a person with no role and a long identity with letters twice the size and in a short window', async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'the layout is measured in Chromium')
    // The longest the page gets: an identity of one long word, and the sentence of a platform that has no admin.
    await page.route('**/v1/me', async (route) => {
      const answer = await route.fetch()
      await route.fulfill({ response: answer, json: { ...await answer.json(), subject: `auth0|${'5f7c8ec7a1b2'.repeat(10)}`, noAdmin: true } })
    })
    await signIn(page, people.newcomer.subject, stack.appURL)
    await page.goto(stack.appURL)
    await expect(page.getByText('No admin exists yet')).toBeVisible()

    await holdsItsPage(page, page.getByRole('button', { name: 'Sign out' }))
  })

  test('leaves the no-role page on Check again once an admin has given the role, and when the tab regains its focus', async ({ browser, playwright }) => {
    const admin = await signedIn(playwright, people.admin.subject, stack.appURL)
    const wait = async (subject: string, role: 'viewer' | 'triager') => {
      const context = await browser.newContext({ ignoreHTTPSErrors: true })
      const waiting = await context.newPage()
      await signIn(waiting, subject, stack.appURL)
      await waiting.goto(stack.appURL)
      await expect(waiting.getByRole('heading', { name: 'No role yet' })).toBeVisible()
      return { context, waiting, give: () => giveRole(playwright, admin, subject, role, stack.appURL) }
    }

    // Check again: still no role, the page stays; the role given, it goes on.
    const first = await wait(people.newcomer.subject, 'viewer')
    // Pressed from the keyboard: Safari does not focus a button on a click, and what is asked is that the focus stays.
    await first.waiting.getByRole('button', { name: 'Check again' }).focus()
    const reread = first.waiting.waitForResponse(response => new URL(response.url()).pathname === '/v1/me')
    await first.waiting.keyboard.press('Enter')
    await reread
    await expect(first.waiting.getByRole('heading', { name: 'No role yet' })).toBeVisible()
    await expect(first.waiting.getByRole('button', { name: 'Check again' })).toBeFocused()
    await first.give()
    await first.waiting.getByRole('button', { name: 'Check again' }).click()
    await expect(first.waiting.getByRole('heading', { name: 'No project yet' })).toBeVisible()
    await expect(first.waiting.getByText('An admin adds the first repository.', { exact: true })).toBeVisible()
    await first.context.close()

    // The focus coming back to the window reads it again, with no click.
    const second = await wait(people.triager.subject, 'triager')
    await second.give()
    await second.waiting.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(second.waiting.getByRole('heading', { name: 'No project yet' })).toBeVisible()
    await expect(second.waiting.getByText('An admin adds the first repository.', { exact: true })).toBeVisible()
    await second.context.close()
    await admin.dispose()
  })

  test('signs in through the test provider and lands on the first run page', async ({ page, context }) => {
    await page.goto(stack.appURL)
    await expect(page).toHaveURL(`${stack.appURL}/sign-in`)

    await page.getByRole('link', { name: `Sign in with localhost:${stack.ports.provider}` }).click()

    await expect(page).toHaveURL(`${stack.appURL}/`)
    await expect(page.getByRole('heading', { name: 'No project yet' })).toBeVisible()
    await expect(page.locator('p[data-first-run-foot]')).toHaveText(`Reads results of quorum 0.18.0 to 0.22.x · your sign-in: localhost:${stack.ports.provider}`)
    await page.getByRole('button', { name: people.admin.name }).click()
    await expect(page.getByRole('menu')).toContainText(`localhost:${stack.ports.provider} · admin`)
    await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeVisible()
    const cookies = await context.cookies(stack.appURL)
    expect(cookies.map(cookie => cookie.name)).toContain('__Host-Http-qp-session')

    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in to quorum-platform' })).toBeVisible()
  })
})

test.describe('against a platform of its own, in the local mode', { tag: '@browsers' }, () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('opens on seats that say nothing over the product\'s name, and holds its field and button with letters twice the size and in a short window', async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'the layout is measured in Chromium')
    await page.goto(`${stack.appURL}/sign-in/local`)
    await expect(page.getByRole('heading', { name: 'Sign in on this machine' })).toBeVisible()
    // The seats are hidden from a reader, and the name over them is text one hears.
    await expect(page.getByRole('main').locator('svg.qp-glyph')).toHaveAttribute('aria-hidden', 'true')
    await expect(page.getByRole('main').getByRole('img')).toHaveCount(0)
    // Asked by role, which leaves out what is hidden from a reader: a name that is only visible would pass without it.
    await expect(page.getByRole('main').getByRole('paragraph').filter({ hasText: /^quorum-platform$/ })).toBeVisible()

    await holdsItsPage(page, page.getByRole('button', { name: 'Print a new code' }))
  })

  test('shows the whole of a printed code with letters twice the size on a phone, and on the narrowest screen', async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'the layout is measured in Chromium')
    const code = await stack.code()
    await page.goto(`${stack.appURL}/sign-in/local`)
    const field = page.getByLabel('One-time code')
    await field.fill(code)

    for (const [width, letters] of [[375, 32], [320, 16]] as const) {
      await page.setViewportSize({ width, height: 800 })
      await setReaderFontSize(page, letters)
      expect(await field.evaluate(input => input.scrollWidth - input.clientWidth), `cut at ${width} pixels with letters of ${letters}px`).toBeLessThanOrEqual(0)
    }
  })

  test('signs the local admin in with the console\'s code', async ({ page, context }) => {
    const code = await stack.code()

    await page.goto(stack.appURL)
    await expect(page).toHaveURL(`${stack.appURL}/sign-in/local`)
    await expect(page.getByRole('heading', { name: 'Sign in on this machine' })).toBeVisible()
    await page.getByLabel('One-time code').fill(code)
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()

    await expect(page.getByRole('heading', { name: 'No project yet' })).toBeVisible()
    await expect(page.locator('p[data-first-run-foot]')).toContainText('your sign-in: a one-time code on this machine')
    await page.locator('header button[aria-haspopup="menu"]').click()
    await expect(page.getByRole('menu')).toContainText('a one-time code on this machine · admin')
    await page.keyboard.press('Escape')
    const cookies = await context.cookies(stack.appURL)
    expect(cookies.map(cookie => cookie.name)).toContain('qp-session')
  })
})
