import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { decide, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, resultFile, runCFile, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The finding page, in Chromium (Decision 23): what each profile's finding shows, where the evidence is read, how a triager
// judges it from the buttons beside the evidence, what the page says when two people decide at once, and how Next walks
// the queue's list past its first page. The admin adds a project of its own to each test and reads back through the API
// what the page recorded.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
})

test.afterAll(async () => {
  await admin.dispose()
})

async function projectWith(prefix: string, file = resultFile('all-profiles')) {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  expect((await upload(admin, slug, file)).status()).toBe(201)
  return slug
}

/** The number of the finding of a result that has this summary, whichever list and state it is in. */
async function numberOf(slug: string, summary: string) {
  const row = (await queueOf(admin, slug, 'list:all status:all judgement:all')).find(candidate => candidate.summary === summary)
  expect(row, `a finding that says ${summary}`).toBeDefined()
  return row!.number
}

/** Opens the page of the finding of a result that has this summary, as a person of the role. */
async function openFinding(page: Page, slug: string, summary: string, as = people.triager.subject) {
  const number = await numberOf(slug, summary)
  await signIn(page, as)
  await page.goto(`/projects/${slug}/findings/${number}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  return number
}

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
// A toast's whole text: the toaster also announces it in a live region of its own, which this does not read.
const said = (page: Page, text: string) => toast(page).getByText(text, { exact: true })
const card = (page: Page, title: RegExp | string) => page.getByRole('region', { name: title })
const head = (page: Page) => page.locator('[data-slot="finding-head"]')
const line = (page: Page, term: string) => page.locator('dt', { hasText: new RegExp(`^\\s*${term}\\s*$`) }).locator('xpath=following-sibling::dd[1]')
const pager = (page: Page) => page.getByRole('navigation', { name: 'Findings in the queue' })
const triage = (page: Page) => page.locator('#triage')
const press = (page: Page, name: string) => triage(page).getByRole('button', { name, exact: true })
const focusedIn = (container: Locator) => expect.poll(() => container.evaluate(element => element.contains(document.activeElement)), 'the focus is inside').toBe(true)

// The head of each finding of the all-profiles result, with the line of Decision 35 that sets its profile apart.
const heads = [
  ['security', 'The query text is built from the request\'s search parameter.', 'security · high · injection · kept by 3 of 3 · rule cwe-89 · advisory'],
  ['code-review', 'The handler returns before the response is written.', 'code-review · high · logic-error · kept by 3 of 3 · advisory'],
  ['best-practices', 'The write\'s result is never checked.', 'best-practices · medium · unchecked-io · kept by 2 of 3 · rule io-errors · advisory · unmeasured'],
  ['performance', 'A query runs once for each row of the list.', 'performance · high · query-in-loop · kept by 3 of 3 · advisory · unmeasured'],
  ['a profile of the team', 'A constant is named in lower case.', 'team-style · medium · naming · kept by 2 of 2 · advisory'],
  ['a profile that extends one', 'A token is compared with a plain equality.', 'security-strict · high · weak-compare · kept by 3 of 3 · rule cwe-208 · advisory'],
  ['a scanner\'s candidate', 'The scanner flags the file for a value that looks like a credential.', 'security · discarded · hardcoded-secret · kept by 0 of 3 · rule cwe-798 · advisory · from the scanner example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour'],
  ['an unreviewed finding', 'The address of a request is taken from the query.', 'security · unreviewed · ssrf · kept by 0 of 3 · advisory'],
] as const

test('shows every profile\'s lines of the all-profiles result', async ({ page }) => {
  const slug = await projectWith('profiles')
  for (const [, summary, expected] of heads) {
    await openFinding(page, slug, summary)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
    await expect(head(page), summary).toHaveText(expected)
    await expect(page.getByText('first seen run #1 · in 1 run · identity: exact')).toBeVisible()
  }

  // The lines that only some findings have: the cited line moved to its quote, its coverage and its related code.
  await openFinding(page, slug, heads[0][1])
  await expect(page.getByText('src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)')).toBeVisible()
  await expect(line(page, 'Coverage')).toHaveText('the cited line: partial')
  await expect(line(page, 'Related')).toContainText('src/db/client.ts:10-24, the definition of query')
  await expect(line(page, 'Related')).toContainText('src/routes/items.ts:31-40, a caller of runQuery (cut)')
  await expect(card(page, /^Votes/)).toContainText('defenses')
  await expect(card(page, /^Votes/)).toContainText('No layer in front of the call escapes the value.')

  // A scanner's file-level candidate names its file alone, a code-review finding says its function, a team's has none.
  await openFinding(page, slug, heads[6][1])
  await expect(page.getByText('src/config/loader.ts', { exact: true })).toBeVisible()
  await openFinding(page, slug, heads[1][1])
  await expect(page.getByText('src/handler.ts:42 · in handle', { exact: true })).toBeVisible()
  await openFinding(page, slug, heads[4][1])
  await expect(page.getByText('src/names.ts:9', { exact: true })).toBeVisible()

  // An unreviewed finding says why each lens did not answer.
  await openFinding(page, slug, heads[7][1])
  await expect(card(page, /^Votes/)).toContainText('reachability')
  await expect(card(page, /^Votes/)).toContainText('failed: a timeout')
  await expect(card(page, /^Votes/)).toContainText('failed: an http 503 error')
  await expect(line(page, 'Proof')).toHaveText('not validated: no validator runs on this platform yet')
  await expect(card(page, /^History/)).toContainText('#1 found, unreviewed')
  await expect(card(page, 'Decisions')).toHaveText('DecisionsNone yet.')
})

test('says once, in a public view, that the reasoning was withheld', async ({ page }) => {
  const slug = await projectWith('public', resultFile('public-view'))
  const [row] = await queueOf(admin, slug)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${row!.number}`)
  await expect(card(page, /^Votes/).getByText('the public view withheld reasoning and the finder\'s discarded findings')).toHaveCount(1)
})

test('marks the evidence row, and says whether the quoted code is in the rows and what its coverage is', async ({ page }) => {
  const slug = await projectWith('evidence')
  await openFinding(page, slug, heads[0][1])
  const evidence = page.getByRole('list', { name: 'Evidence' })
  await expect(evidence.locator('[aria-current="location"]')).toHaveCount(1)
  await expect(evidence.locator('[aria-current="location"]')).toHaveText(/▸\s*88\s*\+\s*const text = 'select \* from items where name = ' \+ params\.name;/)
  // The row before it is context, numbered by the new file's lines, and the row after goes on.
  await expect(evidence.getByRole('listitem').nth(0)).toHaveText(/^\s*87\s/)
  await expect(page.getByText('the quoted code is in these lines')).toBeVisible()

  // A result whose quote was not found in the evidence says so: the page of the platform's own fixture.
  const unmatched = await projectWith('unmatched', resultFile('quote-moved'))
  const [row] = await queueOf(admin, unmatched)
  await page.goto(`/projects/${unmatched}/findings/${row!.number}`)
  await expect(page.getByText('the quoted code is not in these lines')).toBeVisible()
  await expect(page.getByText('the quoted code is in these lines')).toHaveCount(0)

  // A best-practices finding whose cited line no test covers says it beside its absent vote.
  const covered = await projectWith('coverage', resultFile('best-practices-coverage'))
  const [measured] = await queueOf(admin, covered)
  await page.goto(`/projects/${covered}/findings/${measured!.number}`)
  await expect(line(page, 'Coverage')).toHaveText('the cited line: zero')
  await expect(card(page, /^Votes/)).toContainText('the cited line: zero')
})

test('opens a finding from the queue, and judges it from the buttons: each dialog, Undo, Resolve and Reopen', async ({ page }) => {
  const slug = await projectWith('judge')
  const number = await numberOf(slug, heads[0][1])
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings`)
  await page.getByRole('link', { name: heads[0][1], exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings/${number}$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(heads[0][1])
  await expect(line(page, 'Judgement')).toHaveText('undecided')
  await expect(triage(page).getByRole('button')).toHaveText(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Suppress', 'Resolve'])

  // A decision is recorded with one press, the page tells it and offers Undo, and the focus goes to the button that took the place of the one pressed.
  await press(page, 'Mark true').click()
  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(line(page, 'Judgement')).toHaveText('true')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  await expect(card(page, 'Decisions').getByRole('listitem')).toHaveCount(1)
  await expect(press(page, 'Set back to undecided')).toBeFocused()

  // Undo, from the toast, gives the focus back to the button it brings back.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(line(page, 'Judgement')).toHaveText('undecided')
  await expect(press(page, 'Mark true')).toBeFocused()
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  await expect(card(page, 'Decisions').getByRole('listitem')).toHaveCount(2)

  // Why false?, with the places of checked elsewhere: a malformed one is refused in the platform's words and the dialog stays open.
  await press(page, 'Mark false…').click()
  const why = page.getByRole('dialog', { name: 'Why false?', exact: true })
  await expect(why).toBeVisible()
  // Pressed with no reason, the button records nothing, says why under the choices and puts the focus on the first.
  await why.getByRole('button', { name: 'Record false' }).click()
  await expect(why.getByText('Choose a reason.')).toBeVisible()
  await expect(why.getByRole('radio', { name: /^Wrong claim/ })).toBeFocused()
  await expect(why.getByRole('radiogroup')).toHaveAttribute('aria-invalid', 'true')
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  await why.getByRole('radio', { name: /^Checked elsewhere/ }).click()
  await expect(why.getByText('Choose a reason.')).toHaveCount(0)
  await why.getByRole('textbox', { name: 'Where is that code?' }).fill('the guard in the router')
  await why.getByRole('button', { name: 'Record false' }).click()
  await expect(why.getByRole('alert')).toContainText('checked-elsewhere needs 1 to 16, each path:start-end')
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['undecided', 'true'])
  await why.getByRole('textbox', { name: 'Where is that code?' }).fill('src/routes/guard.ts:12-30\nsrc/routes/items.ts:5-9')
  await why.getByRole('textbox', { name: 'Note (optional)' }).fill('The guard stops it.')
  await why.getByRole('button', { name: 'Record false' }).click()
  await expect(why).toBeHidden()
  await expect(said(page, 'Recorded: false: checked elsewhere (2 locations).')).toBeVisible()
  await expect(line(page, 'Judgement')).toHaveText('false: checked elsewhere (2 locations)')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'false', reason: 'checked-elsewhere', locations: ['src/routes/guard.ts:12-30', 'src/routes/items.ts:5-9'], note: 'The guard stops it.' })
  // The dialog closes after recording, and its button is gone: the focus goes to the one that took its place.
  await expect(press(page, 'Set back to undecided')).toBeFocused()
  await expect(card(page, 'Decisions')).toContainText('The guard stops it.')

  // Why not exploitable?, and Escape records nothing and gives the focus back to the button that opened it.
  await press(page, 'Mark not exploitable…').click()
  const not = page.getByRole('dialog', { name: 'Why not exploitable?', exact: true })
  await expect(not).toBeVisible()
  // It says after how many days the judgement expires: the organization's, 180 until an admin sets others.
  await expect(not).toContainText('It expires after 180 days, then reads undecided again.')
  await page.keyboard.press('Escape')
  await expect(not).toBeHidden()
  await expect(press(page, 'Mark not exploitable…')).toBeFocused()
  await press(page, 'Mark not exploitable…').click()
  await not.getByRole('radio', { name: /^Not in the execute path/ }).click()
  await not.getByRole('button', { name: 'Record not exploitable' }).click()
  await expect(said(page, 'Recorded: not exploitable: not in the execute path.')).toBeVisible()
  // A not exploitable judgement says when it expires, 180 days on.
  await expect(line(page, 'Judgement')).toHaveText(/^\s*not exploitable: not in the execute path expires \d{4}-\d{2}-\d{2}$/)
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'not-exploitable', reason: 'not-in-execute-path' })

  // Resolve and Reopen are the lifecycle's own decisions: the pressed button is replaced by the other, and the focus goes to it.
  await press(page, 'Resolve').click()
  await expect(line(page, 'Lifecycle')).toHaveText('resolved')
  await expect(press(page, 'Reopen')).toBeFocused()
  await press(page, 'Reopen').click()
  await expect(line(page, 'Lifecycle')).toHaveText('open')
  await expect(press(page, 'Resolve')).toBeFocused()
  expect((await decisionsOf(admin, slug, number)).slice(0, 2).map(decision => `${decision.axis}:${decision.value}`)).toEqual(['lifecycle:open', 'lifecycle:resolved'])
})

test('lets an admin decide that a not exploitable judgement never expires, which the card and the decisions say, and gives a triager no such choice', async ({ page }) => {
  const slug = await projectWith('never-expires')
  const number = await openFinding(page, slug, heads[1][1])

  // A triager has the days and no checkbox: their `never` would be refused.
  await press(page, 'Mark not exploitable…').click()
  const not = page.getByRole('dialog', { name: 'Why not exploitable?', exact: true })
  await expect(not).toContainText('It expires after 180 days, then reads undecided again.')
  await expect(not.getByRole('checkbox')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(not).toBeHidden()

  // An admin has it: checked, the line says the judgement never expires, in place of the days.
  await openFinding(page, slug, heads[1][1], people.admin.subject)
  await press(page, 'Mark not exploitable…').click()
  await expect(not).toContainText('It expires after 180 days, then reads undecided again.')
  const never = not.getByRole('checkbox', { name: 'Never expire', exact: true })
  await never.click()
  await expect(not).toContainText('It never expires.')
  await expect(not).not.toContainText('It expires after')
  await never.click()
  await expect(not).toContainText('It expires after 180 days, then reads undecided again.')
  await never.click()
  await not.getByRole('radio', { name: /^Mitigated/ }).click()
  await not.getByRole('button', { name: 'Record not exploitable' }).click()

  await expect(said(page, 'Recorded: not exploitable: mitigated.')).toBeVisible()
  await expect(line(page, 'Judgement')).toHaveText(/^\s*not exploitable: mitigated never expires$/)
  await expect(card(page, 'Decisions')).toContainText(`not exploitable: mitigated · ${people.admin.name} ·`)
  await expect(card(page, 'Decisions')).toContainText(' · never expires')
  const recorded = (await decisionsOf(admin, slug, number))[0]!
  expect(recorded).toMatchObject({ value: 'not-exploitable', reason: 'mitigated' })
  expect(recorded.expiresAt).toBeUndefined()
})

test('tells a viewer which roles can triage, and draws no button', async ({ page }) => {
  const slug = await projectWith('viewer')
  await openFinding(page, slug, heads[0][1], people.viewer.subject)

  await expect(triage(page)).toContainText('Your role, viewer, cannot triage: a triager or an admin can.')
  await expect(triage(page).getByRole('button')).toHaveCount(0)
  await expect(line(page, 'Judgement')).toHaveText('undecided')
  // The page reads the same for a viewer: evidence, votes and the history are there.
  await expect(page.getByRole('list', { name: 'Evidence' })).toBeVisible()
})

test('says No such finding. with the way back to the findings, for a number the project does not hold', async ({ page }) => {
  const slug = await projectWith('missing')
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/999999`)

  await expect(page.getByText('No such finding.', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Back to the findings' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings$`))
  await expect(page.getByRole('grid')).toBeVisible()
})

test('shows a conflict and then the other person\'s decision, on a page that was open when they decided', async ({ page }) => {
  const slug = await projectWith('conflict')
  const number = await openFinding(page, slug, heads[1][1])
  await expect(line(page, 'Judgement')).toHaveText('undecided')

  // Another person decides the same finding while this page is open: it was not told.
  await decide(admin, slug, number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })

  await press(page, 'Mark true').click()
  await expect(said(page, 'Someone else decided this finding since you opened it: the page now shows their decision.')).toBeVisible()
  await expect(line(page, 'Judgement')).toHaveText('false: wrong claim')
  await expect(card(page, 'Decisions')).toContainText(people.admin.name)
  await expect(card(page, 'Decisions')).toContainText('false: wrong claim')
  // Nothing of the loser's was recorded, and the focus is on a button of the redrawn card, not lost to the body.
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['false'])
  await focusedIn(triage(page))
  await expect(page.locator('body')).not.toBeFocused()

  // Deciding again, now that the page shows what holds, goes through.
  await press(page, 'Mark true').click()
  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(line(page, 'Judgement')).toHaveText('true')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'true', decider: { name: people.triager.name } })
})

test('walks Next past the first page of a queue of 67 findings, in the filter and the sort of the address', async ({ page }) => {
  const slug = await projectWith('walk', runCFile())
  // At a plain address the page walks the app's own order, by file.
  const rows = await queueOf(admin, slug, '', 'file')
  expect(rows).toHaveLength(50)
  const last = rows.at(-1)!
  await signIn(page, people.triager.subject)

  // The 50th of the default queue: Next is the 51st, which the queue's own page has not loaded.
  await page.goto(`/projects/${slug}/findings/${last.number}`)
  await expect(pager(page)).toHaveText('Previous50 of 67Next')
  await pager(page).getByRole('link', { name: 'Next' }).click()
  await expect(pager(page)).toHaveText('Previous51 of 67Next')
  await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(last.summary)
  expect(rows.map(row => row.number)).not.toContain(Number(new URL(page.url()).pathname.split('/').at(-1)))

  // Previous goes back to where it was, and the focus stays in the pager through the walk.
  await pager(page).getByRole('link', { name: 'Previous' }).click()
  await expect(pager(page)).toHaveText('Previous50 of 67Next')
  await expect(page).toHaveURL(new RegExp(`/findings/${last.number}$`))
  await focusedIn(pager(page))

  // The address's filter and sort go on from one finding to the next.
  await page.goto(`/projects/${slug}/findings/${last.number}?q=status:open+judgement:all&sort=first-seen`)
  const link = pager(page).getByRole('link', { name: 'Next' })
  await expect(link).toHaveAttribute('href', /\?q=status:open(?:\+|%20)judgement:all&sort=first-seen$/)
  await link.click()
  await expect(page).toHaveURL(/\?q=status:open(?:\+|%20|\s)judgement:all&sort=first-seen$/)
})

test('keeps a finding the person just judged out of the filter on its page, with a Next that goes on', async ({ page }) => {
  const slug = await projectWith('judged-out')
  const [first, second] = await queueOf(admin, slug, '', 'file')
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${first!.number}`)
  await expect(pager(page)).toContainText('1 of 7')

  await press(page, 'Mark true').click()

  // The default filter holds the undecided: this finding is judged out of it, and the list says how many are left.
  await expect(pager(page)).toContainText('6 in the list')
  await expect(pager(page).getByRole('link', { name: 'Next' })).toHaveAttribute('href', new RegExp(`/findings/${second!.number}`))
})
