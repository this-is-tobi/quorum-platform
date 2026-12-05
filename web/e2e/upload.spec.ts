import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from '@playwright/test'
import { freshSlug, giveRole, newProject, resultFile, signedIn, signIn, upload } from './fixtures'
import { people } from './server'

// The upload page, in the three browsers, against the server every spec shares: the admin
// adds a project of its own to each test, since the browsers run one after the other
// against the same database, and gives the triager and the viewer their roles once.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
})

test.afterAll(async () => {
  await admin.dispose()
})

async function openUpload(page: Page, subject: string, slug: string) {
  await signIn(page, subject)
  await page.goto('/upload')
  await expect(page.getByRole('heading', { name: 'Upload a result' })).toBeVisible()
  // The shared database keeps every project the browsers added, so the list is long and
  // an option may lie outside the viewport: the keyboard picks it by typing its name.
  await page.getByRole('combobox', { name: /^Project/ }).click()
  await page.keyboard.type(slug)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('combobox', { name: `Project: ${slug}` })).toBeVisible()
}

const outcome = (page: Page) => page.getByRole('status')

test('uploads a result chosen with the button and shows its run\'s lines', async ({ page }) => {
  const slug = freshSlug('chosen')
  await newProject(admin, slug)
  await openUpload(page, people.triager.subject, slug)
  await expect(page.getByRole('banner')).toContainText(`${people.triager.name} · triager`)

  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Choose a file' }).click()
  await (await chooser).setFiles(resultFile('minimal'))

  await expect(outcome(page)).toContainText(`Stored run #1 of ${slug}: range 1111111...3333333, quorum 0.18.0`)
  await expect(outcome(page)).toContainText('code-review: 1 kept')
  await expect(outcome(page)).toContainText('Open run #1')
})

test('uploads a dropped file', async ({ page }) => {
  const slug = freshSlug('dropped')
  await newProject(admin, slug)
  await openUpload(page, people.triager.subject, slug)
  const file = resultFile('minimal')

  const transfer = await page.evaluateHandle(({ name, text }) => {
    const data = new DataTransfer()
    data.items.add(new File([text], name, { type: 'application/json' }))
    return data
  }, { name: file.name, text: file.buffer.toString() })
  const zone = page.getByTestId('drop-zone')
  await zone.dispatchEvent('dragover', { dataTransfer: transfer })
  await expect(zone).toHaveClass(/border-accent/)
  await zone.dispatchEvent('drop', { dataTransfer: transfer })

  await expect(outcome(page)).toContainText(`Stored run #1 of ${slug}`)
  await expect(zone).not.toHaveClass(/border-accent/)
})

test('shows the duplicate, the stored-unread and each refusal in its words', async ({ page }) => {
  const slug = freshSlug('outcomes')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('minimal'))).status()).toBe(201)
  await openUpload(page, people.triager.subject, slug)
  // One listener for the whole test: Playwright intercepts the chooser only while one is on, and
  // Firefox can take the next click before a listener added again between two files turns it back on.
  page.on('filechooser', () => {})
  const send = async (file: { name: string, mimeType: string, buffer: Buffer }) => {
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(file)
  }

  // The same bytes, stored already.
  await send(resultFile('minimal'))
  await expect(outcome(page)).toHaveText('This result is run #1 already: it was stored once, and nothing changed.')

  // A release newer than the platform reads: kept unread, in the platform's own note.
  await send(resultFile('newer'))
  await expect(outcome(page)).toHaveText('Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.18.0. It is read once the platform is updated.')

  await send(resultFile('older'))
  await expect(outcome(page)).toHaveText('Refused: The result is of quorum 0.17.0, older than 0.18.0, the first release this platform reads: review again with quorum 0.18.0 or later.')

  await send({ name: 'notes.json', mimeType: 'application/json', buffer: Buffer.from('this is not json') })
  await expect(outcome(page)).toHaveText('Refused: The file is not JSON.')

  await send(resultFile('judged'))
  await expect(outcome(page)).toHaveText('Refused: A judgment\'s result measures the panel, not the code: upload a review\'s result.')
})

test('tells a viewer that their role cannot upload', async ({ page }) => {
  const slug = freshSlug('viewed')
  await newProject(admin, slug)
  await signIn(page, people.viewer.subject)
  await page.goto('/upload')

  await expect(page.getByText('Your role, viewer, cannot upload: a triager or an admin can.')).toBeVisible()
  await expect(page.getByTestId('drop-zone')).toBeHidden()
  await expect(page.getByRole('banner')).toContainText(`${people.viewer.name} · viewer`)
})
