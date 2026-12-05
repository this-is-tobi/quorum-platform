import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from '@playwright/test'
import { changedResult, decide, decisionsOf, freshSlug, giveRole, newProject, queueOf, resultFile, signedIn, signIn, upload } from './fixtures'
import { people } from './server'

// The finding page, in the three browsers: what each profile's finding shows, where the evidence is read,
// and what the page says when two people decide at once.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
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

/** Opens the page of the finding of a result that has this summary, as a triager. */
async function openFinding(page: Page, slug: string, summary: string) {
  const row = (await queueOf(admin, slug, 'list:all status:all judgement:all')).find(candidate => candidate.summary === summary)
  expect(row, `a finding that says ${summary}`).toBeDefined()
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${row!.number}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  return row!.number
}

const toast = (page: Page) => page.getByRole('region', { name: /Notifications/ })
const line = (page: Page, term: string) => page.locator('dt', { hasText: new RegExp(`^\\s*${term}\\s*$`) }).locator('xpath=following-sibling::dd[1]')

// The head of each finding of the all-profiles result, with the line of Decision 35 that sets its profile apart.
const heads = [
  ['security', 'The query text is built from the request\'s search parameter.', 'security · high · injection · kept by 3 of 3 · rule cwe-89 · advisory'],
  ['code-review', 'The handler returns before the response is written.', 'code-review · high · logic-error · kept by 3 of 3 · advisory'],
  ['best-practices', 'The write\'s result is never checked.', 'best-practices · medium · unchecked-io · kept by 2 of 3 · rule io-errors · advisory · unmeasured'],
  ['performance', 'A query runs once for each row of the list.', 'performance · high · query-in-loop · kept by 3 of 3 · rule query-in-loop · advisory · unmeasured'],
  ['a profile of the team', 'A constant is named in lower case.', 'team-style · medium · naming · kept by 2 of 2 · advisory'],
  ['a profile that extends one', 'A token is compared with a plain equality.', 'security-strict · high · weak-compare · kept by 3 of 3 · rule cwe-208 · advisory'],
  ['a scanner\'s candidate', 'The scanner flags the file for a value that looks like a credential.', 'security · discarded · hardcoded-secret · kept by 0 of 3 · rule cwe-798 · advisory · from the scanner example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour'],
  ['an unreviewed finding', 'The address of a request is taken from the query.', 'security · unreviewed · ssrf · kept by 0 of 3 · advisory'],
] as const

test('shows every profile\'s lines of the all-profiles result', async ({ page }) => {
  const slug = await projectWith('profiles')
  for (const [, summary, head] of heads) {
    await openFinding(page, slug, summary)
    await expect(page.getByRole('heading', { level: 1 }), head).toHaveText(head)
    await expect(page.getByText('first seen run #1 · in 1 run · identity: exact')).toBeVisible()
  }
  await expect(page.getByRole('contentinfo')).toHaveText('j k next and previous finding · escape goes back to the queue · t f n u r decide · ? shows every key')

  // The lines that only some findings have: the cited line moved to its quote, its coverage and its related code.
  await openFinding(page, slug, heads[0][1])
  await expect(page.getByText('src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)')).toBeVisible()
  await expect(line(page, 'Coverage')).toHaveText('the cited line: partial')
  await expect(line(page, 'Related')).toContainText('src/db/client.ts:10-24, the definition of query')
  await expect(line(page, 'Related')).toContainText('src/routes/items.ts:31-40, a caller of runQuery (cut)')
  await expect(line(page, 'Votes')).toContainText('defenses  keep  No layer in front of the call escapes the value.')

  // A scanner's file-level candidate names its file alone, a code-review finding says its function, a team's has none.
  await openFinding(page, slug, heads[6][1])
  await expect(page.getByText('src/config/loader.ts', { exact: true })).toBeVisible()
  await openFinding(page, slug, heads[1][1])
  await expect(page.getByText('src/handler.ts:42 · in handle', { exact: true })).toBeVisible()
  await openFinding(page, slug, heads[4][1])
  await expect(page.getByText('src/names.ts:9', { exact: true })).toBeVisible()

  // An unreviewed finding says why each lens did not answer.
  await openFinding(page, slug, heads[7][1])
  await expect(line(page, 'Votes')).toContainText('reachability  failed: a timeout')
  await expect(line(page, 'Votes')).toContainText('impact  failed: an http 503 error')
  await expect(line(page, 'Proof')).toHaveText('not validated: no validator runs on this platform yet')
  await expect(line(page, 'History')).toHaveText('#1 found, unreviewed')
  await expect(line(page, 'Decisions')).toHaveText('none')
})

test('says once, in a public view, that the reasoning was withheld', async ({ page }) => {
  const slug = await projectWith('public', resultFile('public-view'))
  const [row] = await queueOf(admin, slug)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${slug}/findings/${row!.number}`)
  await expect(line(page, 'Votes').getByText('the public view withheld reasoning and the finder\'s discarded findings')).toHaveCount(1)
})

test('marks the evidence row and says whether the quote matched', async ({ page }) => {
  const slug = await projectWith('evidence')
  await openFinding(page, slug, heads[0][1])
  const evidence = page.getByRole('list', { name: 'Evidence' })
  await expect(evidence.locator('[aria-current="location"]')).toHaveCount(1)
  await expect(evidence.locator('[aria-current="location"]')).toHaveText(/▸\s*88\s*\+\s*const text = 'select \* from items where name = ' \+ params\.name;/)
  // The row before it is context, numbered by the new file's lines, and the row after goes on.
  await expect(evidence.getByRole('listitem').nth(0)).toHaveText(/^\s*87\s/)
  await expect(page.getByText('the quote matched line 88')).toBeVisible()

  // A result whose quote was not found on the cited line says so, as quorum's report does.
  const unmatched = freshSlug('unmatched')
  await newProject(admin, unmatched)
  const changed = changedResult('all-profiles', (result) => {
    const kept = result.kept as Record<string, unknown>[]
    kept[0]!.quoteMatched = false
  })
  expect((await upload(admin, unmatched, changed)).status()).toBe(201)
  await openFinding(page, unmatched, heads[0][1])
  await expect(page.getByText('the quote did not match the cited line')).toBeVisible()
  await expect(page.getByText('the quote matched line 88')).toHaveCount(0)
})

test('shows a conflict and then the other person\'s decision', async ({ page }) => {
  const slug = await projectWith('conflict')
  const number = await openFinding(page, slug, heads[1][1])
  await expect(line(page, 'Triage')).toContainText('undecided')

  // Another person decides the same finding while this page is open: it was not told.
  await decide(admin, slug, number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 1, elapsedMs: 4000 })

  await page.keyboard.press('t')
  await expect(toast(page)).toContainText('Someone else decided this finding since you opened it: the page now shows their decision.')
  await expect(line(page, 'Triage')).toContainText('false: wrong claim')
  await expect(line(page, 'Decisions')).toContainText(people.admin.name)
  await expect(line(page, 'Decisions')).toContainText('false: wrong claim')
  // Nothing of the loser's was recorded.
  expect((await decisionsOf(admin, slug, number)).map(decision => decision.value)).toEqual(['false'])

  // Deciding again, now that the page shows what holds, goes through.
  await page.keyboard.press('t')
  await expect(toast(page)).toContainText('Recorded: true. u sets it back to undecided.')
  await expect(line(page, 'Triage')).toContainText('true')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'true', decider: { name: people.triager.name } })
})

test('records checked elsewhere with its locations, and refuses a malformed one in its words', async ({ page }) => {
  const slug = await projectWith('elsewhere')
  const number = await openFinding(page, slug, heads[0][1])

  await page.keyboard.press('f')
  const chooser = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Why false?' }) })
  await expect(chooser).toBeVisible()
  await page.keyboard.press('c')
  await expect(chooser.getByText('Where is that code? One location a line: path:start-end (at most 16).')).toBeVisible()
  await page.keyboard.type('the guard in the router')
  await page.keyboard.press('Tab')
  await page.keyboard.press('Enter')

  // The platform's own title is shown where the person is looking, and nothing was recorded.
  await expect(chooser.getByRole('alert')).toContainText('checked-elsewhere needs 1 to 16, each path:start-end')
  expect(await decisionsOf(admin, slug, number)).toEqual([])

  // The chooser stays open: the person corrects the place, and the decision goes through.
  await chooser.getByRole('textbox', { name: /Where is that code/ }).fill('src/routes/guard.ts:12-30\nsrc/routes/items.ts:5-9')
  await chooser.getByRole('textbox', { name: /Where is that code/ }).press('Tab')
  await page.keyboard.press('Enter')
  await expect(chooser).toBeHidden()
  await expect(toast(page)).toContainText('Recorded: false: checked elsewhere (2 locations).')
  await expect(line(page, 'Triage')).toContainText('false: checked elsewhere (2 locations)')
  expect((await decisionsOf(admin, slug, number))[0]).toMatchObject({ value: 'false', reason: 'checked-elsewhere', locations: ['src/routes/guard.ts:12-30', 'src/routes/items.ts:5-9'] })
})
