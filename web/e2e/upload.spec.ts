import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { archiveProject, expect, freshSlug, giveRole, newProject, resultFile, settle, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'
import { switcherOf } from './views'

// The upload page, in Chromium (Decision 23), against the server every spec shares: the admin
// adds a project of its own to each test, since the browsers run one after the other
// against the same database, and gives the triager and the viewer their roles once. The first
// test, which asserts where the focus goes when an answer replaces the zone, and the one that presses a
// late upload's toast over a dialog are tagged `@browsers`: Firefox and WebKit run them too, since their
// click and its focus differ.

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
  // The shared database keeps every project the browsers added, so the list is long: the select takes its choice
  // by the slug, and the upload of that project is where the choice leads.
  await page.getByRole('combobox', { name: 'Project', exact: true }).selectOption(slug)
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/upload$`))
  await expect(page.getByTestId('drop-zone')).toBeVisible()
  // The page is this project's, as the bar says.
  await expect(switcherOf(page)).toHaveText(slug)
}

const outcome = (page: Page) => page.getByRole('main').getByRole('status')
// A refusal is the kit's destructive alert: its words, apart from the button that takes it away.
const refusal = (page: Page) => page.getByRole('main').getByRole('alert').locator('[data-slot="alert-description"]')

test('uploads a result chosen with the button and shows its run\'s lines', { tag: '@browsers' }, async ({ page }) => {
  const slug = freshSlug('chosen')
  await newProject(admin, slug)
  await openUpload(page, people.triager.subject, slug)
  await expect(page.getByRole('button', { name: people.triager.name })).toBeVisible()
  // A triager manages no CI's trust, so the page leads them to no section that would refuse them.
  await expect(page.getByRole('link', { name: 'set it up', exact: true })).toHaveCount(0)

  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Choose a file' }).click()
  await (await chooser).setFiles(resultFile('minimal'))

  await expect(outcome(page).getByRole('heading')).toHaveText(`Stored run #1 of ${slug}`)
  await expect(outcome(page)).toContainText('range 1111111...3333333, quorum 0.18.0')
  // A profile's line: its name, a seat for each finding it kept, and its figures.
  const profile = outcome(page).getByRole('listitem')
  await expect(profile).toContainText('code-review')
  await expect(profile).toContainText('1 kept, 1 new · 0 seen before · 0 unreviewed · 0 discarded')
  await expect(profile.locator('[data-seat]')).toHaveCount(1)
  await expect(outcome(page)).toContainText('Open run #1')
  await expect(page.getByTestId('drop-zone')).toBeHidden()
  // The zone, with the button the focus was on, left with the answer: the focus goes to the card's first action, not to the page.
  await expect(outcome(page).getByRole('link', { name: 'Open run #1' })).toBeFocused()

  // Upload another takes the card away, brings the zone back and puts the focus on its button.
  await page.getByRole('button', { name: 'Upload another' }).click()
  await expect(page.getByTestId('drop-zone')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeFocused()
})

// A press where a person sees the part, whatever stands there for the pointer: a click of the part itself would first wait
// for nothing to stand over it, where a person's press goes to what does.
async function press(page: Page, part: Locator) {
  await settle(page)
  const box = (await part.boundingBox())!
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2)
}

test('keeps a dialog and what was typed in it when a late upload\'s toast over it is pressed, and opens the run from its button', { tag: '@browsers' }, async ({ page }) => {
  const slug = freshSlug('late')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('minimal'))).status()).toBe(201)
  // The upload is held until the person is typing on another page, and its answer comes late.
  let release!: () => void
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route(`**/v1/projects/${slug}/runs`, async (route) => {
    if (route.request().method() === 'POST') {
      await held
    }
    await route.continue()
  })
  await openUpload(page, people.triager.subject, slug)
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Choose a file' }).click()
  await (await chooser).setFiles(resultFile('minimal'))
  await expect(outcome(page)).toContainText('Uploading')

  // By the bar's link, which keeps the page's script, and the upload with it.
  await page.getByRole('banner').getByRole('link', { name: 'Findings' }).click()
  await page.getByRole('button', { name: 'Triage #1', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Mark false…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Why false?' })
  const note = dialog.getByRole('textbox', { name: 'Note (optional)' })
  await note.fill('The caller checks it.')
  release()
  const toast = page.locator('[data-sonner-toast]').filter({ hasText: `Upload to ${slug}: This result is run #1 already` })
  await expect(toast).toBeVisible()

  await press(page, toast.locator('[data-title]'))
  // A dialog the press closed is still drawn while it leaves.
  await settle(page)
  await expect(dialog).toBeVisible()
  await expect(note).toHaveValue('The caller checks it.')

  await press(page, toast.getByRole('button', { name: 'Open run #1' }))
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/runs/1$`))
  await expect(page.locator('#main')).toBeFocused()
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
  await expect(zone).toHaveClass(/border-link/)
  await zone.dispatchEvent('drop', { dataTransfer: transfer })

  await expect(outcome(page)).toContainText(`Stored run #1 of ${slug}`)
  await page.getByRole('button', { name: 'Upload another' }).click()
  await expect(zone).not.toHaveClass(/border-link/)
})

test('shows the duplicate, the stored-unread and each refusal in its words', async ({ page }) => {
  const slug = freshSlug('outcomes')
  await newProject(admin, slug)
  expect((await upload(admin, slug, resultFile('minimal'))).status()).toBe(201)
  await openUpload(page, people.triager.subject, slug)
  // One listener for the whole test: Playwright intercepts the chooser only while one is on, and
  // Firefox can take the next click before a listener added again between two files turns it back on.
  page.on('filechooser', () => {})
  let answered = false
  const send = async (file: { name: string, mimeType: string, buffer: Buffer }) => {
    // The answer of the one before stands in the zone's place until Upload another.
    if (answered) {
      await page.getByRole('button', { name: 'Upload another' }).click()
    }
    answered = true
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: 'Choose a file' }).click()
    await (await chooser).setFiles(file)
  }

  // The same bytes, stored already.
  await send(resultFile('minimal'))
  await expect(outcome(page).getByRole('heading')).toHaveText('This result is run #1 already: it was stored once, and nothing changed.')
  await expect(outcome(page).getByRole('link', { name: 'Open run #1' })).toBeVisible()

  // A release newer than the platform reads: kept unread, in the platform's own note.
  await send(resultFile('newer'))
  await expect(outcome(page).getByRole('heading')).toHaveText('Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.')

  await send(resultFile('older'))
  await expect(refusal(page)).toHaveText('Refused: The result is of quorum 0.17.0, older than 0.18.0, the first release this platform reads: review again with quorum 0.18.0 or later.')

  await send({ name: 'notes.json', mimeType: 'application/json', buffer: Buffer.from('this is not json') })
  await expect(refusal(page)).toHaveText('Refused: The file is not JSON.')

  await send(resultFile('judged'))
  await expect(refusal(page)).toHaveText('Refused: A judgment\'s result measures the panel, not the code: upload a review\'s result.')
})

test('tells a viewer that their role cannot upload', async ({ page }) => {
  const slug = freshSlug('viewed')
  await newProject(admin, slug)
  await signIn(page, people.viewer.subject)
  await page.goto('/upload')

  await expect(page.getByText('Your role, viewer, cannot upload: a triager or an admin can.')).toBeVisible()
  await expect(page.getByTestId('drop-zone')).toBeHidden()
  await expect(page.getByRole('button', { name: people.viewer.name })).toBeVisible()
})

test('tells a viewer of a project\'s upload that their role cannot upload, with no zone', async ({ page }) => {
  const slug = freshSlug('viewed-path')
  await newProject(admin, slug)
  await signIn(page, people.viewer.subject)
  await page.goto(`/projects/${slug}/upload`)

  await expect(page.getByText('Your role, viewer, cannot upload: a triager or an admin can.')).toBeVisible()
  await expect(page.getByTestId('drop-zone')).toBeHidden()
})

test('says an archived project takes no new result, and an admin restores it from the page, where the zone then takes the focus', async ({ page }) => {
  const slug = freshSlug('archived-upload')
  await newProject(admin, slug)
  await archiveProject(admin, slug)
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${slug}/upload`)

  const sentence = page.getByText(`${slug} is archived: it takes no new result.`, { exact: true })
  await expect(sentence).toBeVisible()
  await expect(page.getByTestId('drop-zone')).toBeHidden()
  await sentence.locator('../..').getByRole('button', { name: 'Restore', exact: true }).click()

  await expect(page.getByTestId('drop-zone')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeFocused()
  await expect(sentence).toBeHidden()
})

test('shows no zone to a triager whose project is archived, and no Restore', async ({ page }) => {
  const slug = freshSlug('archived-triager')
  await newProject(admin, slug)
  await archiveProject(admin, slug)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/upload`)

  await expect(page.getByText(`${slug} is archived: it takes no new result.`, { exact: true })).toBeVisible()
  await expect(page.getByTestId('drop-zone')).toBeHidden()
  await expect(page.getByRole('main').getByRole('button', { name: 'Restore' })).toHaveCount(0)
})
