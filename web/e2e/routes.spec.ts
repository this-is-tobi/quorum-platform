import type { Page } from '@playwright/test'
import type { Stack } from './stack'
import { expect, freshSlug, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { startStack } from './stack'

// Decision 17: every address of 0.1.0 still opens a page, on the address it has now, with its query kept, and an
// address no route owns opens the not-found page inside the shell. Each case is a 0.1.0 address, the path and the
// search it ends at, and the heading of the page it ends on, which is never the not-found page's.

const notFound = /^Nothing here: /

/** The path and the search the page ends at, once its redirects have run. */
async function endsAt(page: Page, expected: string) {
  await expect.poll(() => {
    const { pathname, search } = new URL(page.url())
    return `${pathname}${search}`
  }).toBe(expected)
}

/** The heading of the page the address opened: shown, and not the not-found page's. */
async function opensHeading(page: Page, name: string | RegExp) {
  const heading = page.getByRole('heading', { level: 1 })
  await expect(heading.first()).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: notFound })).toHaveCount(0)
}

test.describe('on the shared server, as the admin', () => {
  let slug: string
  let finding: number

  test.beforeAll(async ({ playwright }) => {
    const admin = await signedIn(playwright, people.admin.subject)
    slug = freshSlug('routes')
    await newProject(admin, slug)
    const stored = await upload(admin, slug, resultFile('all-profiles'))
    expect(stored.status(), await stored.text()).toBe(201)
    finding = (await queueOf(admin, slug))[0]!.number
    await admin.dispose()
  })

  test.beforeEach(async ({ page }) => {
    await signIn(page, people.admin.subject)
  })

  test('sends /projects/<project>/summary to the project\'s dashboard, with its query', async ({ page }) => {
    await page.goto(`/projects/${slug}/summary?x=1`)

    await endsAt(page, `/projects/${slug}?x=1`)
    await opensHeading(page, slug)
  })

  test('keeps the project\'s queue, a finding, the runs and a run where they were', async ({ page }) => {
    for (const [path, heading] of [
      [`/projects/${slug}/findings`, 'Findings'],
      [`/projects/${slug}/findings/${finding}`, /./],
      [`/projects/${slug}/runs`, 'Runs'],
      [`/projects/${slug}/runs/1`, /^Run #1$/],
    ] as const) {
      await page.goto(path)

      await endsAt(page, path)
      await opensHeading(page, heading)
    }
  })

  test('sends /upload to the chooser while no project was visited', async ({ page }) => {
    await page.goto('/upload')

    await endsAt(page, '/upload')
    await opensHeading(page, 'Upload a result')
  })

  test('sends /upload to the upload of the project last visited, on a cold load, with its query', async ({ page }) => {
    await page.addInitScript((visited) => {
      localStorage.setItem('qp-project', visited)
    }, slug)

    await page.goto('/upload?x=1')

    await endsAt(page, `/projects/${slug}/upload?x=1`)
    await opensHeading(page, 'Upload a result')
    await expect(page.getByRole('main').getByRole('definition').filter({ hasText: slug })).toBeVisible()
    await expect(page.getByTestId('drop-zone')).toBeVisible()
  })

  test('sends /admin to the members, with its query', async ({ page }) => {
    await page.goto('/admin?x=1')

    await endsAt(page, '/settings/members?x=1')
    await opensHeading(page, 'Members')
  })

  test('opens the platform of the settings', async ({ page }) => {
    await page.goto('/settings/platform')

    await endsAt(page, '/settings/platform')
    await opensHeading(page, 'What the platform chose')
  })

  test('opens the audit log of the settings, filtered as its address says', async ({ page }) => {
    await page.goto('/settings/audit?what=sign-ins')

    await endsAt(page, '/settings/audit?what=sign-ins')
    await opensHeading(page, 'Audit log')
    await expect(page.getByRole('combobox', { name: 'What', exact: true })).toHaveValue('sign-ins')
  })

  test('says an address that no route owns is no page of the platform, inside the shell', async ({ page }) => {
    await page.goto('/nothing/here')

    await endsAt(page, '/nothing/here')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Nothing here: /nothing/here is no page of the platform.')
    await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Nothing here')
    await expect(page).toHaveTitle('Nothing here · quorum-platform')

    await page.getByRole('link', { name: 'Go to the overview' }).click()
    await expect(page.getByRole('heading', { level: 1, name: notFound })).toHaveCount(0)
  })

  test('draws what a person typed in an address as text, hidden characters made visible', async ({ page }) => {
    await page.goto(`/nothing/${encodeURIComponent(`<b>x</b>${String.fromCharCode(0x202E)}`)}`)

    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Nothing here: /nothing/<b>x</b><U+202E> is no page of the platform.')
    await expect(page.getByRole('main').locator('b')).toHaveCount(0)
  })
})

test.describe('the pages before a role, on the shared server', () => {
  test('keeps /sign-in for a person signed out, and /no-role for a person with no role', async ({ page }) => {
    await page.goto('/sign-in')
    await endsAt(page, '/sign-in')
    await opensHeading(page, 'Sign in to quorum-platform')

    await signIn(page, people.newcomer.subject)
    await page.goto('/no-role')

    await endsAt(page, '/no-role')
    await opensHeading(page, 'No role yet')
  })
})

test.describe('against a platform of its own, in the OIDC mode, with no project', () => {
  test.describe.configure({ mode: 'serial' })
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'oidc', bootstrapAdmin: people.admin.subject })
  })
  test.afterAll(async () => {
    // A stack whose start failed is unset, and its start cleaned up after itself.
    await stack?.stop()
  })

  test('opens the overview at /, and leaves the sign-in pages and the no-role page for it, for a person with a role', async ({ page }) => {
    await signIn(page, people.admin.subject, stack.appURL)

    for (const path of ['/', '/sign-in', '/sign-in/local', '/no-role']) {
      await page.goto(`${stack.appURL}${path}`)

      await endsAt(page, '/')
      await opensHeading(page, 'Welcome to quorum-platform')
    }
  })

  test('sends /sign-in/local to the sign-in of the OIDC mode, for a person signed out', async ({ page }) => {
    await page.goto(`${stack.appURL}/sign-in/local`)

    await endsAt(page, '/sign-in')
    await opensHeading(page, 'Sign in to quorum-platform')
  })

  test('sends /upload to the chooser, which sends a platform with no project to the first run', async ({ page }) => {
    await signIn(page, people.admin.subject, stack.appURL)

    await page.goto(`${stack.appURL}/upload`)

    await endsAt(page, '/')
    await opensHeading(page, 'Welcome to quorum-platform')
  })
})

test.describe('against a platform of its own, in the local mode', () => {
  let stack: Stack
  test.beforeAll(async () => {
    stack = await startStack({ mode: 'local' })
  })
  test.afterAll(async () => {
    await stack?.stop()
  })

  test('keeps /sign-in/local for a person signed out, and sends /sign-in to it', async ({ page }) => {
    for (const path of ['/sign-in/local', '/sign-in']) {
      await page.goto(`${stack.appURL}${path}`)

      await endsAt(page, '/sign-in/local')
      await opensHeading(page, 'Sign in on this machine')
    }
  })
})
