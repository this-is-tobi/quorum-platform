import type { APIRequestContext, Page } from '@playwright/test'
import { changedResult, decide, decisionsOf, expect, freshSlug, giveRole, newProject, queueOf, signedIn, signIn, test, upload } from './fixtures'
import { main, people } from './server'

// The page of the blind labels: that a person is sent and shown nothing of the panel's before their first answer, nor ever what
// another person answered, how the votes are then wired to the code, how an answer is changed and recorded, and what is said of a
// finding answered or decided on elsewhere. Each test adds a project of its own, whose findings' panel says a word that nothing
// else on the platform does.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
})

test.afterAll(async () => {
  await admin.dispose()
})

/** What each vote of the panel gives as its reason. */
const reason = 'zanzibar-of-the-panel'

/** The claims of a project's findings, which the panel kept, discarded and left unreviewed. */
const claims = ['The first claim to label.', 'The second claim to label.', 'The third claim to label.']

/** What the panel's place says before the answer. */
const covered = 'What the panel said stays covered until you answer.'

/** What the verdict says the panel did of each claim it voted on: the first, which it kept, and the second, which it discarded. */
const verdicts = ['kept it with high confidence, 3 votes of 3.', 'discarded it, 0 votes of 3.']

/** A project whose full result holds a finding for each claim. */
async function projectToLabel(prefix: string, count = claims.length) {
  const slug = freshSlug(prefix)
  await newProject(admin, slug)
  const stored = await upload(admin, slug, changedResult('minimal', (result) => {
    const [base] = result.kept as Array<Record<string, unknown> & { votes: Array<{ angle: string }> }>
    const { confidence, ...bare } = base!
    const verdict = (index: number, keep: boolean) => ({
      ...bare,
      id: `a1b2c3d4e5f${index}`,
      fingerprint: `${(index + 1).toString(16).padStart(16, '0')}:1`,
      function: `handle${index}`,
      summary: claims[index],
      ...(keep ? { confidence } : {}),
      keptVotes: keep ? 3 : 0,
      votes: base!.votes.map(({ angle }) => ({ angle, vote: { keep, reasoning: reason }, error: null, failure: null })),
    })
    const unreviewed = () => ({
      ...verdict(2, false),
      votes: base!.votes.map(({ angle }) => ({ angle, vote: null, error: 'the request timed out', failure: { kind: 'timeout' } })),
    })
    result.kept = [verdict(0, true)]
    result.discarded = count > 1 ? [verdict(1, false)] : []
    result.unreviewed = count > 2 ? [unreviewed()] : []
  }))
  expect(stored.status(), await stored.text()).toBe(201)
  return slug
}

/** Keeps the body of everything the platform answers the page, from now on. */
function answersTo(page: Page): () => Promise<string> {
  const bodies: Array<Promise<string>> = []
  page.on('response', (response) => {
    if (new URL(response.url()).pathname.startsWith('/v1/')) {
      // A body the browser let go of, as the page went elsewhere, is said to be so and is not passed over.
      bodies.push(response.text().then(body => `${response.url()} ${body}`, (error: unknown) => `${response.url()} UNREAD ${String(error)}`))
    }
  })
  return async () => (await Promise.all(bodies)).join('\n')
}

const claim = (page: Page) => page.locator('#label-claim')
const panel = (page: Page) => page.locator('[data-slot="panel"]')
const wires = (page: Page) => page.locator('svg[data-wires] path')
const verdict = (page: Page) => page.locator('#label-verdict')
const toast = (page: Page, text: string) => page.getByRole('region', { name: /Notifications/ }).getByText(text, { exact: true })
const press = (page: Page, name: string) => page.getByRole('main').getByRole('button', { name, exact: true }).click()

async function choose(page: Page, answer: RegExp) {
  await page.getByRole('main').getByRole('radio', { name: answer }).click()
}

/** The claim the page shows, which is one of the project's. */
async function claimOn(page: Page) {
  await expect(claim(page)).toHaveText(/^The \w+ claim to label\.$/)
  return (await claim(page).textContent())!
}

/**
 * The claim shown once it is one the panel voted on, the only kind with reasons to read and wires to measure: the queue goes by
 * a random id, so the unreviewed one, which everybody is asked in its turn, may be the one that comes first.
 */
async function votedClaimOn(page: Page) {
  const shown = await claimOn(page)
  if (shown !== claims[2]) {
    return shown
  }
  await press(page, 'Skip')
  await expect(claim(page)).not.toHaveText(shown)
  return claimOn(page)
}

/** Holds the page, what a script can read of it, and all it was sent to nothing of the panel's. */
async function holdsNothingOfThePanel(page: Page, answers: () => Promise<string>) {
  const sent = await answers()
  expect(sent, 'the page was sent the claim').toContain('claim to label.')
  expect(sent).not.toContain('UNREAD')
  const document = await page.content()
  // The reason, the lenses, the confidence and the lists, as the answers name them, and then as the page would.
  for (const word of [reason, 'consequential', 'introduced', 'timed out', '"high"', '"votes"', '"verdict"', '"confidence"', '"list"', 'keptVotes']) {
    expect(sent, `an answer holds ${word}`).not.toContain(word)
  }
  for (const word of [reason, 'consequential', 'introduced', 'timed out', 'high confidence', 'discarded', 'unreviewed', 'You said', 'Open finding', 'data-seat', 'data-wires']) {
    expect(document, `the page holds ${word}`).not.toContain(word)
  }
  await expect(panel(page)).toHaveText(covered)
}

test('stands alike before the answer whatever the panel made of the finding, and wires its votes to the code once answered', { tag: '@browsers' }, async ({ page }) => {
  const project = await projectToLabel('labels-alike')
  await page.setViewportSize({ width: 1360, height: 900 })
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/labels`)
  // Every element of the panel's place and of the claim's block, with all it says of itself but its words and the ids a mount
  // numbers: what is drawn of each of the three claims in turn.
  const drawn = () => page.locator('[data-slot="panel"], [data-slot="panel"] *, [data-slot="finding-head"], [data-slot="finding-head"] *').evaluateAll(elements => elements.map(element => [
    element.tagName,
    ...[...element.attributes].filter(attribute => !['id', 'for', 'aria-labelledby', 'aria-describedby', 'href'].includes(attribute.name)).map(attribute => `${attribute.name}=${attribute.value}`),
  ].join(' ')))
  const seen: string[] = []
  const alike: string[][] = []
  for (let at = 0; at < claims.length; at += 1) {
    await expect(claim(page)).not.toHaveText(seen.at(-1) ?? '')
    seen.push(await claimOn(page))
    alike.push(await drawn())
    await expect(wires(page)).toHaveCount(0)
    await expect(page.locator('[data-seat]')).toHaveCount(0)
    await press(page, 'Skip')
  }
  expect([...seen].sort()).toEqual(claims)
  expect(alike[1]).toEqual(alike[0])
  expect(alike[2]).toEqual(alike[0])

  // The title and how far the person is stand on one line.
  const [title, progress] = await Promise.all([page.getByRole('heading', { level: 1 }).boundingBox(), page.getByText('You answered 0. 3 are left.', { exact: true }).boundingBox()])
  expect(Math.abs(title!.y - progress!.y)).toBeLessThan(2)

  // Past the last comes the first again, from where they answer a claim the panel voted on.
  await expect(claim(page)).toHaveText(seen[0]!)
  const voted = claims.indexOf(await votedClaimOn(page))
  await choose(page, /^I cannot tell$/)
  await press(page, 'Answer')
  await expect(verdict(page)).toHaveText(`You said that you cannot tell. The panel ${verdicts[voted]}`)
  await expect(panel(page).getByRole('list', { name: 'Votes', exact: true }).getByRole('listitem')).toHaveCount(3)
  await expect(wires(page)).toHaveCount(3)
  // Each wire ends 4px short of its vote's mark, beside the code.
  await expect.poll(() => page.evaluate(() => {
    const drawing = document.querySelector('svg[data-wires]')!.getBoundingClientRect()
    const marks = [...document.querySelectorAll('[data-seat]')].map(mark => mark.getBoundingClientRect())
    return Math.max(...[...document.querySelectorAll('svg[data-wires] path')].map((path, at) => {
      const [x = 0, y = 0] = path.getAttribute('d')!.match(/-?[\d.]+/g)!.slice(-2).map(Number)
      return Math.max(Math.abs(drawing.left + x - (marks[at]!.left - 4)), Math.abs(drawing.top + y - (marks[at]!.top + marks[at]!.height / 2)))
    }))
  })).toBeLessThanOrEqual(2)
  // Under 940px the panel is under the code, and nothing joins them.
  await page.setViewportSize({ width: 900, height: 900 })
  await expect(wires(page)).toHaveCount(0)
  await page.setViewportSize({ width: 1360, height: 900 })
  await expect(wires(page)).toHaveCount(3)

  // The next claim comes with the sentence again, and no wire of the last one.
  await press(page, 'Next finding')
  await expect(claim(page)).toBeFocused()
  await expect(claim(page)).toBeInViewport()
  await expect(panel(page)).toHaveText(covered)
  await expect(wires(page)).toHaveCount(0)
})

test('two people label the same finding, and neither is sent the verdict before they answer, nor the other\'s answer after', { tag: '@browsers' }, async ({ page, browser }) => {
  const project = await projectToLabel('labels-blind')
  const address = `/projects/${project}/labels`
  const first = answersTo(page)
  await signIn(page, people.admin.subject)
  await page.goto(address)
  const asked = await votedClaimOn(page)
  const panelDid = verdicts[claims.indexOf(asked)]
  await expect(page.getByText('You answered 0. 3 are left.', { exact: true })).toBeVisible()
  await holdsNothingOfThePanel(page, first)

  await choose(page, /^False: /)
  await press(page, 'Answer')
  await expect(verdict(page)).toHaveText(`You said false. The panel ${panelDid}`)
  await expect(verdict(page)).toBeFocused()
  await expect(page.getByText('You answered 1. 2 are left.', { exact: true })).toBeVisible()
  // What the words are looked for in does hold them once the answer is kept.
  await expect(page.getByRole('main').getByText(reason, { exact: true })).toHaveCount(3)
  expect(await first()).toContain(reason)

  const theirs = await browser.newContext({ baseURL: main.appURL })
  try {
    const other = await theirs.newPage()
    const second = answersTo(other)
    await signIn(other, people.triager.subject)
    await other.goto(address)
    expect(await votedClaimOn(other), 'the second person is asked about the same finding').toBe(asked)
    await expect(other.getByText('You answered 0. 3 are left.', { exact: true })).toBeVisible()
    await holdsNothingOfThePanel(other, second)

    await choose(other, /^True, and not exploitable here$/)
    await press(other, 'Answer')
    await expect(verdict(other)).toHaveText(`You said true and not exploitable. The panel ${panelDid}`)
    // Neither the answer of the first person nor that there was one.
    const told = await second()
    expect(told).toContain('"answer":"not-exploitable"')
    expect(told).not.toContain('"answer":"false"')
    await expect(other.getByRole('main')).not.toContainText(people.admin.name)
  } finally {
    await theirs.close()
  }

  // The next claim comes with nothing of the last one's verdict in the page.
  await press(page, 'Next finding')
  await expect(claim(page)).toBeFocused()
  expect(await claimOn(page)).not.toBe(asked)
  await expect(page.getByRole('main').getByText(reason)).toHaveCount(0)
  await expect(verdict(page)).toHaveCount(0)
})

test('changes an answer once and records it as the judgement, which the finding\'s page then shows', { tag: '@browsers' }, async ({ page }) => {
  const project = await projectToLabel('labels-record', 1)
  const number = (await queueOf(admin, project))[0]!.number
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${project}/findings`)
  await page.getByRole('link', { name: 'Blind labels', exact: true }).click()
  await expect(page).toHaveURL(`/projects/${project}/labels`)

  await press(page, 'Answer')
  await expect(page.getByRole('alert').filter({ hasText: 'Choose an answer.' })).toBeVisible()
  await choose(page, /^True: /)
  await press(page, 'Answer')
  await expect(verdict(page)).toHaveText('You said true. The panel kept it with high confidence, 3 votes of 3.')
  // An answer is no judgement.
  expect(await decisionsOf(admin, project, number)).toEqual([])
  await expect(page.getByRole('main').getByText('The finding is undecided.', { exact: true })).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: `Open finding #${number}`, exact: true })).toBeVisible()

  await press(page, 'Change my answer')
  await expect(page.getByRole('main').getByRole('radio')).toHaveCount(3)
  await choose(page, /^False: /)
  await press(page, 'Change it')
  await expect(verdict(page)).toHaveText('You said true, then false. The panel kept it with high confidence, 3 votes of 3.')
  await expect(page.getByRole('main').getByRole('button', { name: 'Change my answer', exact: true })).toHaveCount(0)

  await press(page, 'Record it as the judgement')
  const why = page.getByRole('dialog', { name: 'Why false?', exact: true })
  await why.getByRole('radio', { name: /^Wrong claim/ }).click()
  await why.getByRole('button', { name: 'Record false' }).click()
  await expect(why).toHaveCount(0)
  await expect.poll(async () => (await decisionsOf(admin, project, number)).map(({ axis, value }) => `${axis} ${value}`)).toEqual(['judgement false'])
  await expect(page.getByRole('main').getByRole('button', { name: 'Record it as the judgement', exact: true })).toHaveCount(0)
  await expect(page.getByRole('main').getByText('The finding is false: wrong claim.', { exact: true })).toBeVisible()
  await expect(page.locator('[data-slot="finding-head"]')).toHaveClass(/border-\(--qp-false\)/)

  await press(page, 'Next finding')
  await expect(page.locator('#label-none')).toHaveText('Nothing left to label')
  await expect(page.locator('#label-none')).toBeFocused()
})

test('goes past a finding the person answered or decided on in another window, and skips one without an answer', async ({ page, playwright }) => {
  const project = await projectToLabel('labels-elsewhere')
  const triager = await signedIn(playwright, people.triager.subject)
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${project}/labels`)
  const skipped = await claimOn(page)
  await press(page, 'Skip')
  await expect(claim(page)).toBeFocused()
  const second = await claimOn(page)
  expect(second).not.toBe(skipped)

  // They judge the second one from its own page, which shows the verdict.
  const rows = await queueOf(admin, project, 'list:all status:all judgement:all')
  await decide(triager, project, rows.find(row => row.summary === second)!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })
  await triager.dispose()
  await choose(page, /^False: /)
  await press(page, 'Answer')
  await expect(toast(page, 'You decided on this finding already, so your answer would not be blind. Here is the next one.')).toBeVisible()
  // The toast comes before the next claim does.
  await expect(claim(page)).not.toHaveText(second)
  const third = await claimOn(page)
  expect([skipped, second]).not.toContain(third)
  await expect(page.getByText('You answered 0. 2 are left.', { exact: true })).toBeVisible()

  // Past the last comes the one they skipped.
  await press(page, 'Skip')
  await expect(claim(page)).toHaveText(skipped)
})
