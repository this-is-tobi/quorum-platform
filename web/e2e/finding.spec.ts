import type { APIRequestContext, Locator, Page } from '@playwright/test'
import type { components } from '~/types/api'
import AxeBuilder from '@axe-core/playwright'
import { decide, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, resultFile, runCFile, settle, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The finding page, in Chromium (Decision 23): what each profile's finding shows, where the code is read and the panel's
// votes wired to it, how a triager judges it under its claim, what the page says when two people decide at once, how Next
// walks the queue's list past its first page, and that it all fits a narrow phone. The admin adds a project of its own to
// each test and reads back through the API what the page recorded.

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
const claimBlock = (page: Page) => page.locator('[data-slot="finding-head"]')
// What stands under the claim: what holds, or the form that judges it.
const verdict = (page: Page) => page.locator('[data-verdict]')
// What says that the finding was decided meanwhile, over the button of a form or a dialog.
const decidedFirst = (within: Page | Locator) => within.locator('[data-slot="decided-first"]')
const form = (page: Page) => claimBlock(page).locator('form')
const choice = (page: Page, name: 'True' | 'Not exploitable' | 'False') => page.getByRole('radio', { name, exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const acts = (page: Page) => page.getByRole('group', { name: 'Other acts' })
const act = (page: Page, name: string) => acts(page).getByRole('button', { name, exact: true })
// A fact of `What is known of it`, by its name.
const fact = (page: Page, term: string) => page.locator('dt', { hasText: new RegExp(`^\\s*${term}\\s*$`) }).locator('xpath=following-sibling::dd[1]')
// The sheet of the finding's code, which holds its claim, and the file over it.
const fileOver = (page: Page) => page.locator('article', { has: page.locator('#f-claim') }).locator(':scope > p').first()
const votes = (page: Page) => page.getByRole('list', { name: 'Votes' })
const tally = (page: Page) => page.locator('[data-tally] > span')
const pager = (page: Page) => page.getByRole('navigation', { name: 'Findings in the queue' })
const focusedIn = (container: Locator) => expect.poll(() => container.evaluate(element => element.contains(document.activeElement)), 'the focus is inside').toBe(true)

/** Chooses a judgement of the form and records it, one that needs no reason. */
async function judgeTrue(page: Page) {
  await choice(page, 'True').click()
  await button(page, 'Record it as true').click()
}

// Each finding of the all-profiles result: where it comes from and what the panel made of it under its claim, the panel's
// count over its votes, and the fact of Decision 35 that sets its profile apart.
const heads = [
  ['security', 'The query text is built from the request\'s search parameter.', 'Found by security under injection, rule cwe-89. The panel\'s confidence is high.', ['3 keep it', '0 reject it'], 'security, advisory'],
  ['code-review', 'The handler returns before the response is written.', 'Found by code-review under logic-error. The panel\'s confidence is high.', ['3 keep it', '0 reject it'], 'code-review, advisory'],
  ['best-practices', 'The write\'s result is never checked.', 'Found by best-practices under unchecked-io, rule io-errors. The panel\'s confidence is medium.', ['2 keep it', '1 rejects it'], 'best-practices, advisory, unmeasured'],
  ['performance', 'A query runs once for each row of the list.', 'Found by performance under query-in-loop. The panel\'s confidence is high.', ['3 keep it', '0 reject it'], 'performance, advisory, unmeasured'],
  ['a profile of the team', 'A constant is named in lower case.', 'Found by team-style under naming. The panel\'s confidence is medium.', ['2 keep it', '0 reject it'], 'team-style, advisory'],
  ['a profile that extends one', 'A token is compared with a plain equality.', 'Found by security-strict under weak-compare, rule cwe-208. The panel\'s confidence is high.', ['3 keep it', '0 reject it'], 'security-strict, advisory'],
  ['a scanner\'s candidate', 'The scanner flags the file for a value that looks like a credential.', 'Found by security under hardcoded-secret, rule cwe-798. The panel discarded it.', ['0 keep it', '3 reject it'], 'security, advisory'],
  ['an unreviewed finding', 'The address of a request is taken from the query.', 'Found by security under ssrf. The panel left it unreviewed.', ['0 keep it', '0 reject it', '3 failed'], 'security, advisory'],
] as const

test('shows every profile\'s reading of the all-profiles result', async ({ page }) => {
  const slug = await projectWith('profiles')
  for (const [, summary, found, counted, profile] of heads) {
    await openFinding(page, slug, summary)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(summary)
    await expect(claimBlock(page).locator('h1 + p'), summary).toHaveText(found)
    await expect(tally(page), summary).toHaveText([...counted])
    await expect(fact(page, 'Profile'), summary).toHaveText(profile)
    await expect(fact(page, 'First seen')).toHaveText('run #1')
    await expect(fact(page, 'Last seen')).toHaveText('run #1, found in 1 run')
    await expect(fact(page, 'Identity')).toHaveText('exact')
  }

  // The lines that only some findings have: the cited line moved to its quote, its coverage and its related code.
  await openFinding(page, slug, heads[0][1])
  await expect(fileOver(page)).toHaveText('src/db/query.ts in runQuery')
  await expect(fact(page, 'Place')).toHaveText('src/db/query.ts:88 (cited at line 86, moved to its quote)')
  await expect(fact(page, 'Tests')).toHaveText('the cited line: partial')
  await expect(fact(page, 'Related code')).toContainText('src/db/client.ts:10-24, the definition of query')
  await expect(fact(page, 'Related code')).toContainText('src/routes/items.ts:31-40, a caller of runQuery (cut)')
  await expect(votes(page)).toContainText('defenses keeps it')
  await expect(votes(page)).toContainText('No layer in front of the call escapes the value.')
  await expect(fact(page, 'Scanner')).toHaveCount(0)

  // A scanner's file-level candidate names its file alone, a code-review finding says its function, a team's has none.
  await openFinding(page, slug, heads[6][1])
  await expect(fileOver(page)).toHaveText('src/config/loader.ts')
  await expect(fact(page, 'Place')).toHaveText('src/config/loader.ts')
  await expect(fact(page, 'Scanner')).toHaveText('example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour')
  await openFinding(page, slug, heads[1][1])
  await expect(fileOver(page)).toHaveText('src/handler.ts in handle')
  await expect(fact(page, 'Place')).toHaveText('src/handler.ts:42')
  await openFinding(page, slug, heads[4][1])
  await expect(fileOver(page)).toHaveText('src/names.ts')
  await expect(fact(page, 'Place')).toHaveText('src/names.ts:9')

  // An unreviewed finding says why each lens did not answer.
  await openFinding(page, slug, heads[7][1])
  await expect(votes(page)).toContainText('reachability failed: a timeout')
  await expect(votes(page)).toContainText('failed: an http 503 error')
  await expect(fact(page, 'Proof')).toHaveText('not validated: no validator runs on this platform yet')
  await expect(page.getByRole('region', { name: 'Its history' })).toContainText('#1 found, unreviewed')
  await expect(fact(page, 'Decisions')).toHaveText('None yet.')
})

test('says once, in a public view, that the reasoning was withheld', async ({ page }) => {
  const slug = await projectWith('public', resultFile('public-view'))
  const [row] = await queueOf(admin, slug)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${row!.number}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByText('the public view withheld reasoning and the finder\'s discarded findings')).toHaveCount(1)
})

test('cuts the code under the cited line for the claim, and says whether the quoted code is in it and what its coverage is', async ({ page }) => {
  const slug = await projectWith('evidence')
  await openFinding(page, slug, heads[0][1])
  const upTo = page.getByRole('list', { name: 'Evidence, up to the cited line' })
  const cited = upTo.locator('[aria-current="location"]')
  await expect(cited).toHaveCount(1)
  await expect(cited).toHaveText(/^\s*88\s*\+\s*const text = 'select \* from items where name = ' \+ params\.name;/)
  // The row before it is context, numbered by the new file's lines.
  await expect(upTo.getByRole('listitem').nth(0)).toHaveText(/^\s*87\s/)
  await expect(page.getByText('the quoted code is in these lines')).toBeVisible()
  // The claim stands under the line it cites.
  const line = (await cited.boundingBox())!
  const claim = (await page.getByRole('heading', { level: 1 }).boundingBox())!
  expect(claim.y).toBeGreaterThanOrEqual(line.y + line.height)
  // The code fills its sheet, which clips what stands outside it: the ring of a list in focus is drawn inside.
  await page.locator('#f-claim').focus()
  await page.keyboard.press('Shift+Tab')
  await expect(upTo).toBeFocused()
  await expect(upTo).toHaveCSS('outline-style', 'solid')
  await expect(upTo).toHaveCSS('outline-offset', '-3px')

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
  await expect(fact(page, 'Tests')).toHaveText('the cited line: zero')
  await expect(votes(page)).toContainText('the cited line: zero')
})

test('wires each vote that says something to the cited line, ending at its mark, and draws none under 940px', async ({ page }) => {
  const slug = await projectWith('wires')
  await page.setViewportSize({ width: 1360, height: 900 })
  // Two lenses keep this one and the third rejects it.
  await openFinding(page, slug, heads[2][1])

  // How far each wire ends from where it is drawn to, 4px short of its vote's mark at its middle, and how far the ring stands
  // from the middle of the cited line at the edge of its sheet.
  const astray = () => page.evaluate(() => {
    const drawing = document.querySelector('svg[data-wires]')
    if (drawing === null) {
      return undefined
    }
    const origin = drawing.getBoundingClientRect()
    const marks = [...document.querySelectorAll('[data-seat]:not([data-seat="failed"])')].map(mark => mark.getBoundingClientRect())
    const ends = [...drawing.querySelectorAll('path')].map((path, at) => {
      const [x = 0, y = 0] = path.getAttribute('d')!.match(/-?[\d.]+/g)!.slice(-2).map(Number)
      return Math.max(Math.abs(origin.left + x - (marks[at]!.left - 4)), Math.abs(origin.top + y - (marks[at]!.top + marks[at]!.height / 2)))
    })
    const line = document.querySelector('[aria-current="location"]')!
    const box = line.getBoundingClientRect()
    const ring = drawing.querySelector('circle')!
    const start = Math.max(
      Math.abs(origin.left + Number(ring.getAttribute('cx')) - line.closest('[data-sheet]')!.getBoundingClientRect().right),
      Math.abs(origin.top + Number(ring.getAttribute('cy')) - (box.top + box.height / 2)),
    )
    return { wires: ends.length, start: start <= 2, ends: ends.every(end => end <= 2) }
  })
  await expect.poll(astray).toEqual({ wires: 3, start: true, ends: true })
  const paths = page.locator('svg[data-wires] path')
  await expect(paths.nth(2)).toHaveAttribute('stroke-dasharray', '2 5')
  await expect(paths.nth(0)).not.toHaveAttribute('stroke-dasharray', /./)
  await expect(page.locator('svg[data-wires]')).toHaveAttribute('aria-hidden', 'true')

  await page.setViewportSize({ width: 1100, height: 900 })
  await expect.poll(astray).toEqual({ wires: 3, start: true, ends: true })

  // Under 940px the panel is under the code, and nothing joins them.
  await page.setViewportSize({ width: 900, height: 900 })
  await expect(page.locator('svg[data-wires]')).toHaveCount(0)
})

test('opens a finding from the queue, and judges it under its claim: each judgement, Undo, the other acts', async ({ page }) => {
  const slug = await projectWith('judge')
  const number = await numberOf(slug, heads[0][1])
  const recorded = async () => (await decisionsOf(admin, slug, number)).map(decision => decision.value)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings`)
  await page.getByRole('link', { name: heads[0][1], exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${slug}/findings/${number}$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(heads[0][1])
  await expect(fact(page, 'Status')).toHaveText('open')
  await expect(verdict(page)).toHaveCount(0)
  await expect(acts(page).getByRole('button')).toHaveText(['Resolve', 'Suppress'])

  // Pressed with nothing chosen, the button records nothing, says why and puts the focus on the first choice.
  await button(page, 'Record the judgement').click()
  await expect(form(page).getByRole('alert')).toHaveText('Choose a judgement.')
  await expect(choice(page, 'True')).toBeFocused()
  expect(await recorded()).toEqual([])

  // One choice and one press: the page tells it and offers Undo, and the focus goes to what took the form's place.
  await judgeTrue(page)
  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(verdict(page)).toContainText('True')
  await expect(verdict(page)).toContainText(`${people.triager.name} judged it`)
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ axis: 'judgement', value: 'true', decider: { name: people.triager.name } })
  await expect(fact(page, 'Decisions').getByRole('listitem')).toHaveCount(1)
  await expect(button(page, 'Judge it again')).toBeFocused()
  await expect(acts(page).getByRole('button')).toHaveText(['Set undecided', 'Resolve', 'Suppress'])

  // Undo, from the toast, brings the form back and gives it the focus.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(verdict(page)).toHaveCount(0)
  await expect(choice(page, 'True')).toBeFocused()
  expect(await recorded()).toEqual(['undecided', 'true'])
  await expect(fact(page, 'Decisions').getByRole('listitem')).toHaveCount(2)

  // False, checked elsewhere: a malformed place is refused in the platform's words under the form, which keeps what was typed.
  await choice(page, 'False').click()
  const wrongClaim = page.getByRole('radio', { name: /^Wrong claim/ })
  await expect(wrongClaim).toBeVisible()
  await button(page, 'Record it as false').click()
  await expect(form(page).getByText('Choose a reason.')).toBeVisible()
  await expect(wrongClaim).toBeFocused()
  await expect(page.getByRole('radiogroup', { name: 'Reason' })).toHaveAttribute('aria-invalid', 'true')
  await page.getByRole('radio', { name: /^Checked elsewhere/ }).click()
  await expect(form(page).getByText('Choose a reason.')).toHaveCount(0)
  const places = page.getByRole('textbox', { name: 'Where is that code?' })
  await places.fill('the guard in the router')
  await button(page, 'Record it as false').click()
  await expect(form(page).getByRole('alert')).toContainText('checked-elsewhere needs 1 to 16, each path:start-end')
  await expect(places).toHaveValue('the guard in the router')
  expect(await recorded()).toEqual(['undecided', 'true'])
  await places.fill('src/routes/guard.ts:12-30\nsrc/routes/items.ts:5-9')
  await page.getByRole('textbox', { name: 'Note (optional)' }).fill('The guard stops it.')
  await button(page, 'Record it as false').click()
  await expect(said(page, 'Recorded: false: checked elsewhere (2 locations).')).toBeVisible()
  await expect(verdict(page)).toContainText('False: checked elsewhere')
  await expect(verdict(page).getByRole('listitem')).toHaveText(['src/routes/guard.ts:12-30', 'src/routes/items.ts:5-9'])
  await expect(verdict(page).locator('blockquote')).toHaveText('The guard stops it.')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'false', reason: 'checked-elsewhere', locations: ['src/routes/guard.ts:12-30', 'src/routes/items.ts:5-9'], note: 'The guard stops it.' })
  await expect(button(page, 'Judge it again')).toBeFocused()
  await expect(fact(page, 'Decisions')).toContainText('The guard stops it.')

  // Judge it again opens the form with nothing chosen, and Cancel leaves what holds.
  await button(page, 'Judge it again').click()
  await expect(choice(page, 'True')).toBeFocused()
  await expect(page.getByRole('radio', { checked: true })).toHaveCount(0)
  await button(page, 'Cancel').click()
  await expect(button(page, 'Judge it again')).toBeFocused()

  // Not exploitable says after how many days it expires, and the verdict says the date.
  await button(page, 'Judge it again').click()
  await choice(page, 'Not exploitable').click()
  // The organization's days, 180 until an admin sets others.
  await expect(form(page)).toContainText('It expires after 180 days, then reads undecided again.')
  await page.getByRole('radio', { name: /^Not in the execute path/ }).click()
  await button(page, 'Record it as not exploitable').click()
  await expect(said(page, 'Recorded: not exploitable: not in the execute path.')).toBeVisible()
  await expect(verdict(page)).toContainText('Not exploitable: not in the execute path')
  await expect(verdict(page)).toContainText(/It expires on \d{4}-\d{2}-\d{2}\./)
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'not-exploitable', reason: 'not-in-execute-path' })

  // The acts under the facts: the judgement set back, and the lifecycle's two, each replaced by the other.
  // The toast of `Undo` may still show, saying what this act's will: only one raised after the press is read.
  await toast(page).locator('[data-sonner-toast]').evaluateAll(shown => shown.forEach(one => one.setAttribute('data-earlier', '')))
  await act(page, 'Set undecided').click()
  await expect(toast(page).locator('[data-sonner-toast]:not([data-earlier])').getByText('Recorded: undecided.', { exact: true })).toBeVisible()
  await expect(choice(page, 'True')).toBeFocused()
  await act(page, 'Resolve').click()
  await expect(fact(page, 'Status')).toHaveText('resolved')
  await expect(act(page, 'Reopen')).toBeFocused()
  await act(page, 'Reopen').click()
  await expect(fact(page, 'Status')).toHaveText('open')
  await expect(act(page, 'Resolve')).toBeFocused()
  expect((await decisionsOf(admin, slug, number)).slice(0, 2).map(decision => `${decision.axis}:${decision.value}`)).toEqual(['lifecycle:open', 'lifecycle:resolved'])
})

test('lets an admin decide that a not exploitable judgement never expires, which the verdict and the decisions say, and gives a triager no such choice', async ({ page }) => {
  const slug = await projectWith('never-expires')
  const number = await openFinding(page, slug, heads[1][1])

  // A triager has the days and no checkbox: their `never` would be refused.
  await choice(page, 'Not exploitable').click()
  await expect(form(page)).toContainText('It expires after 180 days, then reads undecided again.')
  await expect(form(page).getByRole('checkbox')).toHaveCount(0)

  // An admin has it: checked, the line says the judgement never expires, in place of the days.
  await openFinding(page, slug, heads[1][1], people.admin.subject)
  await choice(page, 'Not exploitable').click()
  await expect(form(page)).toContainText('It expires after 180 days, then reads undecided again.')
  const never = page.getByRole('checkbox', { name: 'Never expire', exact: true })
  await never.click()
  await expect(form(page)).toContainText('It never expires.')
  await expect(form(page)).not.toContainText('It expires after')
  // Reached by the keyboard, its ring stands 2px off the box that is drawn, which its button holds 3px inside itself.
  await page.keyboard.press('Shift+Tab')
  await page.keyboard.press('Tab')
  await expect(never).toBeFocused()
  await expect(never).toHaveCSS('outline-offset', '-1px')
  await never.click()
  await expect(form(page)).toContainText('It expires after 180 days, then reads undecided again.')
  await never.click()
  await page.getByRole('radio', { name: /^Mitigated/ }).click()
  await button(page, 'Record it as not exploitable').click()

  await expect(said(page, 'Recorded: not exploitable: mitigated.')).toBeVisible()
  await expect(verdict(page)).toContainText('Not exploitable: mitigated')
  await expect(verdict(page)).toContainText('It never expires.')
  await expect(fact(page, 'Decisions')).toContainText(`not exploitable: mitigated · ${people.admin.name} ·`)
  await expect(fact(page, 'Decisions')).toContainText(' · never expires')
  const recorded = (await decisionsOf(admin, slug, number))[0]!
  expect(recorded).toMatchObject({ value: 'not-exploitable', reason: 'mitigated' })
  expect(recorded.expiresAt).toBeUndefined()
})

test('tells a viewer which roles can triage, and draws no button', async ({ page }) => {
  const slug = await projectWith('viewer')
  await openFinding(page, slug, heads[0][1], people.viewer.subject)

  await expect(claimBlock(page)).toContainText('Your role, viewer, cannot triage: a triager or an admin can.')
  await expect(verdict(page)).toHaveText('Undecided')
  await expect(page.getByRole('radio')).toHaveCount(0)
  await expect(page.locator('[data-action]')).toHaveCount(0)
  // The page reads the same for a viewer: code, votes and the history are there.
  await expect(page.getByRole('list', { name: 'Evidence, up to the cited line' })).toBeVisible()
  await expect(votes(page)).toBeVisible()
  await expect(page.getByRole('region', { name: 'Its history' })).toBeVisible()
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

test('shows a conflict over the form, and after Cancel the other person\'s decision, on a page that was open when they decided', async ({ page }) => {
  const slug = await projectWith('conflict')
  const number = await openFinding(page, slug, heads[1][1])
  await expect(choice(page, 'True')).toBeVisible()

  // Another person decides the same finding while this page is open: it was not told.
  await decide(admin, slug, number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })

  await judgeTrue(page)
  await expect(decidedFirst(page)).toContainText(`Decided meanwhile: false: wrong claim, by ${people.admin.name}.`)
  await expect(fact(page, 'Decisions')).toContainText(people.admin.name)
  await expect(fact(page, 'Decisions')).toContainText('false: wrong claim')
  await button(page, 'Cancel').click()
  await expect(verdict(page)).toContainText('False: wrong claim')
  // Nothing of the loser's was recorded, and the focus is on what took the form's place, not lost to the body.
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['false'])
  await expect(button(page, 'Judge it again')).toBeFocused()

  // Deciding again, now that the page shows what holds, goes through.
  await button(page, 'Judge it again').click()
  await judgeTrue(page)
  await expect(said(page, 'Recorded: true.')).toBeVisible()
  await expect(verdict(page)).toContainText('True')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'true', decider: { name: people.triager.name } })
})

/** What axe finds wrong on the page as it stands, once it has stopped moving: a page it could not read passes nothing. */
async function axeProblems(page: Page) {
  await settle(page)
  const { violations, passes } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
  expect(passes.length).toBeGreaterThan(0)
  return violations.map(({ id, nodes }) => `${id}: ${nodes.map(node => node.target.join(' ')).join(', ')}`)
}

// The three engines differ on where a press leaves the focus, which WebKit gives to no clicked button: Firefox and WebKit run it too.
test('keeps what was typed when someone else decided first, and records it over theirs, from the form and from a dialog of the queue', { tag: '@browsers' }, async ({ page, browserName }) => {
  const slug = await projectWith('kept')
  const number = await openFinding(page, slug, heads[1][1])
  const theirs = (words: string) => `Decided meanwhile: ${words}, by ${people.admin.name}.`
  const wrongClaim = page.getByRole('radio', { name: /^Wrong claim/ })
  const note = page.getByRole('textbox', { name: 'Note (optional)' })

  await choice(page, 'False').click()
  await wrongClaim.click()
  await note.fill('The handler awaits the write.')
  await decide(admin, slug, number, { axis: 'judgement', value: 'true', run: 1, elapsedMs: 4000 })
  await button(page, 'Record it as false').click()

  await expect(decidedFirst(page)).toHaveRole('alert')
  await expect(decidedFirst(page).locator('p')).toHaveText([theirs('true'), 'What you wrote is kept. Record it over that decision, or cancel.'])
  await expect(choice(page, 'False')).toBeChecked()
  await expect(wrongClaim).toBeChecked()
  await expect(note).toHaveValue('The handler awaits the write.')
  await expect(button(page, 'Record it over that decision')).toBeFocused()
  // Playwright's Firefox crashes inside axe on a view that draws a finding (a11y.spec.ts says what is known of it).
  if (browserName !== 'firefox') {
    expect(await axeProblems(page)).toEqual([])
  }

  // Another decision comes in before the second press: it is shown, and nothing is recorded over it unread.
  const [first] = await decisionsOf(admin, slug, number)
  await decide(admin, slug, number, { axis: 'judgement', value: 'not-exploitable', reason: 'mitigated', follows: first!.id, run: 1, elapsedMs: 4000 })
  await button(page, 'Record it over that decision').click()
  await expect(decidedFirst(page)).toContainText(theirs('not exploitable: mitigated'))
  expect(await decisionsOf(admin, slug, number)).toHaveLength(2)

  await button(page, 'Record it over that decision').click()
  await expect(said(page, 'Recorded: false: wrong claim.')).toBeVisible()
  await expect(verdict(page)).toContainText('False: wrong claim')
  const [mine, second] = await decisionsOf(admin, slug, number)
  expect(mine).toMatchObject({ value: 'false', reason: 'wrong-claim', note: 'The handler awaits the write.', supersedes: second!.id, decider: { name: people.triager.name } })

  // The dialog of a row of the queue, on another finding.
  const other = await numberOf(slug, heads[0][1])
  await page.goto(`/projects/${slug}/findings`)
  await page.getByRole('button', { name: `Triage #${other}`, exact: true }).click()
  await page.getByRole('menuitem', { name: 'Mark false…', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Why false?' })
  await dialog.getByRole('radio', { name: /^Wrong claim/ }).click()
  await dialog.getByRole('textbox', { name: 'Note (optional)' }).fill('The query is bound.')
  await decide(admin, slug, other, { axis: 'judgement', value: 'true', run: 1, elapsedMs: 4000 })
  await dialog.getByRole('button', { name: 'Record false', exact: true }).click()

  await expect(decidedFirst(dialog)).toContainText(theirs('true'))
  await expect(dialog.getByRole('radio', { name: /^Wrong claim/ })).toBeChecked()
  await expect(dialog.getByRole('textbox', { name: 'Note (optional)' })).toHaveValue('The query is bound.')
  await expect(dialog.getByRole('button', { name: 'Record it over that decision', exact: true })).toBeFocused()
  expect(await axeProblems(page)).toEqual([])
  await dialog.getByRole('button', { name: 'Record it over that decision', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  const [kept, winner] = await decisionsOf(admin, slug, other)
  expect(kept).toMatchObject({ value: 'false', note: 'The query is bound.', supersedes: winner!.id, decider: { name: people.triager.name } })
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
  const said50 = ['50 of 67', 'Previous', 'Next']
  await expect(pager(page).locator(':scope > *')).toHaveText(said50)
  await pager(page).getByRole('link', { name: 'Next' }).click()
  await expect(pager(page).locator(':scope > *')).toHaveText(['51 of 67', 'Previous', 'Next'])
  await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(last.summary)
  expect(rows.map(row => row.number)).not.toContain(Number(new URL(page.url()).pathname.split('/').at(-1)))

  // Previous goes back to where it was, and the focus stays in the pager through the walk.
  await pager(page).getByRole('link', { name: 'Previous' }).click()
  await expect(pager(page).locator(':scope > *')).toHaveText(said50)
  await expect(page).toHaveURL(new RegExp(`/findings/${last.number}$`))
  await focusedIn(pager(page))

  // The address's filter and sort go on from one finding to the next.
  await page.goto(`/projects/${slug}/findings/${last.number}?q=status:open+judgement:all&sort=first-seen`)
  const link = pager(page).getByRole('link', { name: 'Next' })
  await expect(link).toHaveAttribute('href', /\?q=status:open(?:\+|%20)judgement:all&sort=first-seen$/)
  await link.click()
  await expect(page).toHaveURL(/\?q=status:open(?:\+|%20|\s)judgement:all&sort=first-seen$/)

  // At the list's start, `Previous` stays in its place, disabled, so that `Next` does not move under the pointer.
  await page.goto(`/projects/${slug}/findings/${rows[0]!.number}`)
  await expect(pager(page).locator(':scope > *')).toHaveText(['1 of 67', 'Previous', 'Next'])
  await expect(pager(page).getByRole('button', { name: 'Previous' })).toBeDisabled()
  await expect(pager(page).getByRole('link', { name: 'Next' })).toBeVisible()
})

test('keeps a finding the person just judged out of the filter on its page, with a Next that goes on', async ({ page }) => {
  const slug = await projectWith('judged-out')
  const [first, second] = await queueOf(admin, slug, '', 'file')
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${first!.number}`)
  await expect(pager(page)).toContainText('1 of 7')

  await judgeTrue(page)

  // The default filter holds the undecided: this finding is judged out of it, and the list says how many are left.
  await expect(pager(page)).toContainText('6 in the list')
  await expect(pager(page).getByRole('link', { name: 'Next' })).toHaveAttribute('href', new RegExp(`/findings/${second!.number}`))
})

type FindingPage = components['schemas']['FindingPage']
type Decision = components['schemas']['Decision']

// A finding holds what its runs, its decisions and its profile made of it, more at once than any one result of the fixtures:
// the platform's own answer is taken and every reading of the page added to it, each long enough to wrap.
async function withEveryReading(page: Page, slug: string, number: number, edit: (finding: FindingPage) => void) {
  await page.route(new RegExp(`/v1/projects/${slug}/findings/${number}(?:\\?.*)?$`), async (route) => {
    const answer = await route.fetch()
    const finding = await answer.json() as FindingPage
    edit(finding)
    await route.fulfill({ response: answer, json: finding })
  })
}

const longName = 'refundThePaymentOfACustomerWithoutReadingWhoOwnsItAtAll'
const longFile = `src/payments/refunds/handlers/${longName}.handler.ts`

function everything(finding: FindingPage) {
  const at = '2026-03-26T10:00:00Z'
  const decider = { name: 'Alexandria Administrator-Longname' }
  const decision = (axis: Decision['axis'], value: string, more: Partial<Decision> = {}): Decision => ({ id: `${axis}-${value}`, axis, value, createdAt: at, deciderType: 'person', decider, ...more })
  Object.assign(finding, {
    profile: 'best-practices',
    category: `missing-ownership-of-${longName}`,
    function: longName,
    aliases: [1012, 1013, 1014],
    runs: 14,
    lifecycle: 'resolved',
    judgement: { value: 'not-exploitable', reason: 'mitigated', locations: [`${longFile}:12-30`] },
    suppression: { value: 'suppressed' },
    history: Array.from({ length: 14 }, (_, index) => ({ run: index + 1, file: longFile, state: index % 3 === 0 ? 'found' : 'no-evidence', why: 'unreviewed', reason: 'over-budget' })),
    decisions: [
      decision('judgement', 'not-exploitable', { reason: 'mitigated', expiresAt: at, note: `The guard stops it, ${longName}${longName}.` }),
      decision('suppression', 'suppressed', { recheck: 'row', expiresAt: at, batch: { id: 'batch', size: 40 } }),
      decision('lifecycle', 'resolved', { deciderType: 'rule', after: 3, branch: 'main', absences: [{ run: 2, file: longFile }, { run: 3, file: longFile }] }),
    ],
  } satisfies Partial<FindingPage>)
  Object.assign(finding.occurrence, {
    summary: `The refund never checks that the payment belongs to the caller, ${longName}${longName}.`,
    rule: `CWE-639-${longName}`,
    foundBy: { kind: 'scanner', scanner: `a-scanner-${longName}`, ruleId: `tainted-sql-${longName}`, fileLevel: true, suppressed: true },
    citedLine: (finding.occurrence.line ?? 0) + 40,
    link: { commit: '3'.repeat(40), host: 'github.com', repository: `example/${longName}` },
    testCoverage: 'not-measured',
    relatedCode: { excerpts: [{ file: longFile, start: 8, end: 11, kind: 'definition', name: longName, cut: true }] },
  } satisfies Partial<components['schemas']['Occurrence']>)
  Object.assign(finding.occurrence.run, { failOn: 'none', relatedCode: { status: 'on', commit: '3f9c1e2abcdef' } } satisfies Partial<components['schemas']['RunInfo']>)
  // Every lens says more than the six lines a reason is cut at, but the last, which gave no answer.
  finding.occurrence.votes = finding.occurrence.votes.map(({ lens, keep }, index, all): components['schemas']['Vote'] => {
    const named = lens === 'absent' ? lens : `${lens}-${longName}`
    return index === all.length - 1
      ? { lens: named, keep: false, failure: { kind: 'timeout' } }
      : { lens: named, keep, reasoning: `${longName}${longName} `.repeat(12) }
  })
}

test('fits a finding that has every reading at once, and its form with every field, in 320px with only code scrolling sideways', async ({ page }) => {
  const slug = await projectWith('narrow')
  const number = await numberOf(slug, heads[2][1])
  await page.setViewportSize({ width: 320, height: 800 })
  // What stands past the window, or holds more than its box, outside the code, which scrolls on its own.
  const past = () => page.evaluate(() => [...document.querySelectorAll('main *')]
    .filter(element => element.closest('ol[aria-label^="Evidence"], .sr-only, textarea, svg') === null && element.getClientRects().length > 0)
    .filter(element => element.getBoundingClientRect().right > document.documentElement.clientWidth + 0.5
      || (element.clientWidth > 0 && element.scrollWidth > element.clientWidth + 1 && getComputedStyle(element).overflowX === 'visible'))
    .map(element => `${element.tagName} ${element.getAttribute('class')} ${element.textContent?.slice(0, 40)}`))
  const sideways = () => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

  await withEveryReading(page, slug, number, everything)
  await openFinding(page, slug, heads[2][1])
  await expect(verdict(page)).toContainText('Not exploitable: mitigated')
  await expect(page.locator('[data-slot="suppressed-banner"]')).toBeVisible()
  await expect(fact(page, 'Scanner')).toBeVisible()
  await expect(fact(page, 'Place').getByRole('link')).toBeVisible()
  await expect(votes(page)).toContainText('failed: a timeout')
  await button(page, 'Show all 14 runs').click()
  // A long reason is cut, each with its button, and one of them is read whole.
  await expect(button(page, 'Show all')).toHaveCount(2)
  await button(page, 'Show all').first().click()
  await expect(button(page, 'Show all')).toHaveCount(1)
  expect(await past()).toEqual([])
  expect(await sideways()).toBe(0)

  // And the form of one whose judgement expired, its reasons, its places and its note open.
  await page.unrouteAll()
  await withEveryReading(page, slug, number, (finding) => {
    everything(finding)
    Object.assign(finding, { judgement: { value: 'undecided', expired: { on: '2026-03-26T10:00:00Z' } }, suppression: { value: 'none' } })
  })
  await page.reload()
  await expect(claimBlock(page)).toContainText('Not exploitable expired on 2026-03-26, so it is undecided again.')
  await choice(page, 'False').click()
  await page.getByRole('radio', { name: /^Checked elsewhere/ }).click()
  await page.getByRole('textbox', { name: 'Where is that code?' }).fill(`${longFile}:1-2`)
  expect(await past()).toEqual([])
  expect(await sideways()).toBe(0)
})
