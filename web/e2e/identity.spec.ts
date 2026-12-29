import type { APIRequestContext, Page } from '@playwright/test'
import { editedFinding, expect, freshSlug, giveRole, newProject, queueOf, signedIn, signIn, test } from './fixtures'
import { people } from './server'

// A finding that an edit moved, in Chromium (Decision 25): the platform proposes the new finding as the older one, the project's
// Needs attention asks for the answer, the finding page draws the card of the two, and a person confirms (the two become one finding,
// and the new one's page says where it went) or splits (both stay, and the platform never proposes them again). The admin adds a
// project of its own to each test and reads back through the API what the page did.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
})

test.afterAll(async () => {
  await admin.dispose()
})

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
// A toast's whole text: the toaster also announces it in a live region of its own, which this does not read.
const said = (page: Page, text: string) => toast(page).getByText(text, { exact: true })
const proposal = (page: Page) => page.locator('section[aria-labelledby="proposal-title"]')
const banner = (page: Page) => page.locator('[data-slot="merged-banner"]')
const question = (page: Page) => page.locator('[role="alertdialog"]')
const answer = (page: Page, which: 'confirm' | 'split') => page.locator(`[data-action="${which}"]`)
const claim = (page: Page) => page.locator('#f-claim')
// A fact of `What is known of it`, by its name, and the three that say what the finding is known by.
const fact = (page: Page, term: string) => page.locator('dt', { hasText: new RegExp(`^\\s*${term}\\s*$`) }).locator('xpath=following-sibling::dd[1]')

async function expectKnown(page: Page, firstSeen: string, lastSeen: string, identity: string) {
  await expect(fact(page, 'First seen')).toHaveText(firstSeen)
  await expect(fact(page, 'Last seen')).toHaveText(lastSeen)
  await expect(fact(page, 'Identity')).toHaveText(identity)
}
// The numbers of the findings a filter lists, in the order of their numbers: the queue's own order is its sort's.
const listed = (project: string, q: string) => queueOf(admin, project, q).then(rows => rows.map(row => row.number).sort((a, b) => a - b))

/** Opens a finding of a project, as a person of the role, once its page has drawn its claim. */
async function openFinding(page: Page, project: string, finding: number, as = people.triager.subject) {
  await signIn(page, as)
  await page.goto(`/projects/${project}/findings/${finding}`)
  await expect(claim(page)).toBeVisible()
}

test('a person confirms a proposal and the two findings become one', async ({ page }) => {
  const slug = freshSlug('identity-confirm')
  await newProject(admin, slug)
  const { older, fresh } = await editedFinding(admin, slug)
  await signIn(page, people.triager.subject)

  // The project's Needs attention asks for the answer, and its link opens the queue at the proposals, which lists both findings of the one.
  await page.goto(`/projects/${slug}`)
  const ask = page.locator('li').filter({ hasText: '1 possible match to confirm' })
  await expect(ask).toBeVisible()
  await ask.getByRole('link').click()
  await expect(page.locator('[data-chip]')).toHaveText('Possible matches')
  await expect(page.locator('tbody tr[data-key]')).toHaveCount(2)
  expect(await listed(slug, 'status:all judgement:all identity:proposed')).toEqual([older, fresh])

  // The new finding's page says what the platform asks, and draws the two findings' evidence side by side.
  await page.locator('tbody tr[data-key]').filter({ hasText: new RegExp(`#${fresh}\\b`) }).getByRole('link').first().click()
  await expect(claim(page)).toBeVisible()
  await expectKnown(page, 'run #2', 'run #2, found in 1 run', `possibly the same as #${older}`)
  await expect(proposal(page).locator('h2')).toHaveText('Possibly the same finding')
  await expect(proposal(page)).toContainText(`This finding may be #${older} after an edit: the same profile, file, category and function, handleUpload.`)
  await expect(proposal(page).locator('h3')).toHaveText([`#${fresh}, new in run #2`, `#${older}, last seen in run #1`])
  await expect(answer(page, 'confirm')).toHaveText('Confirm: one finding')
  await expect(answer(page, 'split')).toHaveText('Split: two findings')

  // The confirm asks first: Escape and Cancel record nothing and give the focus back to the button that opened the question.
  await answer(page, 'confirm').click()
  await expect(question(page)).toBeVisible()
  await expect(question(page)).toContainText(`Make #${fresh} part of #${older}?`)
  await expect(question(page)).toContainText(`#${fresh}'s runs join #${older}'s history; #${older}'s triage holds. This cannot be taken back from the page.`)
  await page.keyboard.press('Escape')
  await expect(question(page)).toBeHidden()
  await expect(answer(page, 'confirm')).toBeFocused()
  await answer(page, 'confirm').click()
  await question(page).getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(question(page)).toBeHidden()
  await expect(answer(page, 'confirm')).toBeFocused()
  expect(await listed(slug, 'status:all judgement:all identity:proposed')).toHaveLength(2)

  // The answer: the platform makes the new finding the older one's alias, the page says so and puts the focus on its heading.
  await answer(page, 'confirm').click()
  await question(page).getByRole('button', { name: 'Make them one', exact: true }).click()
  await expect(said(page, `#${fresh} merged into #${older}.`)).toBeVisible()
  await expect(question(page)).toBeHidden()
  await expect(banner(page)).toHaveText(new RegExp(`^\\s*Merged into #${older} by ${people.triager.name} on \\d{4}-\\d{2}-\\d{2}\\.\\s*Open #${older}\\s*$`))
  await expect(claim(page)).toBeFocused()
  await expect(proposal(page)).toHaveCount(0)
  await expect(page.locator('[data-action]')).toHaveCount(0)
  await expect(page.getByRole('radio')).toHaveCount(0)
  await expect(page.getByText(/^Your role, .+, cannot/)).toHaveCount(0)

  // The queue holds one finding of the two, and none waits for an answer.
  expect(await listed(slug, 'status:all judgement:all')).toEqual([older])
  expect(await listed(slug, 'status:all judgement:all identity:proposed')).toEqual([])

  // The banner's link opens the finding that answers for it, whose facts say what was merged into it, and whose runs are both.
  await banner(page).getByRole('link', { name: `Open #${older}`, exact: true }).click()
  // The link keeps the queue the person came from, so that the finding's pager still walks it.
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings/${older}\\?q=`))
  await expectKnown(page, 'run #1', 'run #2, found in 2 runs', `exact, with #${fresh} merged`)
  await expect(banner(page)).toHaveCount(0)
})

test('a split proposal leaves both findings listed', async ({ page }) => {
  const slug = freshSlug('identity-split')
  await newProject(admin, slug)
  const { older, fresh } = await editedFinding(admin, slug)
  await openFinding(page, slug, fresh)

  // A split asks nothing: the toast says the two were kept apart, the card leaves with the proposal and the focus goes to the heading.
  await expect(proposal(page)).toBeVisible()
  await answer(page, 'split').click()
  await expect(said(page, `#${fresh} and #${older} kept apart.`)).toBeVisible()
  await expect(proposal(page)).toHaveCount(0)
  await expect(question(page)).toHaveCount(0)
  await expect(claim(page)).toBeFocused()
  await expectKnown(page, 'run #2', 'run #2, found in 1 run', 'exact')
  await expect(banner(page)).toHaveCount(0)
  // The finding is still one to triage: its form stays.
  await expect(page.getByRole('radio', { name: 'True', exact: true })).toBeVisible()

  // Both findings are listed, and nothing proposes them again.
  expect(await listed(slug, 'status:all judgement:all')).toEqual([older, fresh])
  expect(await listed(slug, 'status:all judgement:all identity:proposed')).toEqual([])
  await page.goto(`/projects/${slug}/findings?q=status:all+judgement:all`)
  await expect(page.locator('tbody tr[data-key]')).toHaveCount(2)
  await page.goto(`/projects/${slug}`)
  await expect(page.getByText(/possible match/)).toHaveCount(0)

  // The older finding's page no longer says a proposal waits.
  await page.goto(`/projects/${slug}/findings/${older}`)
  await expectKnown(page, 'run #1', 'run #1, found in 1 run', 'exact')
  await expect(proposal(page)).toHaveCount(0)
})

test('tells a viewer which roles can answer, draws no button, and tells the older finding\'s page the same', async ({ page }) => {
  const slug = freshSlug('identity-viewer')
  await newProject(admin, slug)
  const { older, fresh } = await editedFinding(admin, slug)

  await openFinding(page, slug, fresh, people.viewer.subject)
  await expect(proposal(page)).toContainText('Your role, viewer, cannot confirm or split: a triager or an admin can.')
  await expect(page.locator('[data-action]')).toHaveCount(0)

  // The same proposal from the older finding's side: the lead names the new finding, and the two answers are the same.
  await openFinding(page, slug, older)
  await expect(proposal(page)).toContainText(`#${fresh} may be this finding after an edit: the same profile, file, category and function, handleUpload.`)
  await expect(answer(page, 'confirm')).toHaveText('Confirm: one finding')
  await expectKnown(page, 'run #1', 'run #1, found in 1 run', `possibly the same as #${fresh}`)
})
