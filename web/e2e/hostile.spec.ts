import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { corpus, vectors } from './corpus'
import { expect, freshSlug, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { main, people } from './server'
import { viewNamed } from './views'

// The result of quorum's hostile inputs, uploaded once for the file: every text it holds (a summary, the
// evidence, a vote's reasoning, a file name, a scanner's name and its rule id) is one of the vectors' or the
// XSS corpus's, which `gen-hostile` wrote into it (PF28). What the pages draw of it is text.
let admin: APIRequestContext
let project: string

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  project = freshSlug('hostile')
  await newProject(admin, project)
  const stored = await upload(admin, project, resultFile('hostile'))
  expect(stored.status(), await stored.text()).toBe(201)
})

test.afterAll(async () => {
  await admin.dispose()
})

// The reader stores U+0000 as the eight characters that `shownText` draws as it draws the character (PF4).
const stored = (text: string) => text.replaceAll('\0', '<U+0000>')

const queueRows = () => queueOf(admin, project)
const findingPath = (number: number) => `/projects/${project}/findings/${number}`

// The vectors whose texts pass through Go and PostgreSQL are the well-formed ones: Task 12's Vitest keeps the rest.
const wellFormed = vectors.vectors.filter(vector => vector.wellFormed)

test('draws every vector input as quorum shows it, on the queue and the finding page', async ({ page }) => {
  expect(vectors.format).toBe('quorum-inert-text/1')
  expect(wellFormed.length).toBeGreaterThan(30)
  await signIn(page, people.admin.subject)
  const rows = await queueRows()
  const rowOf = (input: string) => {
    const row = rows.find(candidate => candidate.summary === stored(input))
    expect(row, `no finding holds the vector ${JSON.stringify(input)}`).toBeDefined()
    return row!
  }

  await page.goto(`/projects/${project}/findings`)
  await expect(page.locator('tbody tr')).toHaveCount(rows.length)
  const drawn = await page.locator('tbody tr').evaluateAll(trs => trs.map(tr => ({
    href: tr.querySelector('a')?.getAttribute('href') ?? '',
    where: tr.children[5]?.textContent ?? '',
    claim: tr.children[6]?.textContent ?? '',
  })))
  for (const { name, input, showHidden } of wellFormed) {
    const row = rowOf(input)
    const queued = drawn.find(candidate => candidate.href === findingPath(row.number))
    expect(queued, name).toEqual({ href: findingPath(row.number), where: `${showHidden}:${row.line}`, claim: showHidden })
  }

  for (const { name, input, showHidden } of wellFormed) {
    const row = rowOf(input)
    await page.goto(findingPath(row.number))
    await expect(page.getByRole('heading', { level: 1 })).toContainText('security · high · unchecked-input')
    const finding = page.getByRole('main')
    const words = await finding.evaluate(region => ({
      head: region.querySelector('h1')?.textContent,
      where: region.querySelector('p.font-mono')?.textContent,
      summary: region.querySelector('p.mt-2')?.textContent,
      votes: Array.from(region.querySelectorAll('dl li.whitespace-pre-wrap'), li => li.textContent),
      evidence: Array.from(region.querySelectorAll('ol[aria-label="Evidence"] li'), li => li.lastElementChild?.textContent),
    }))
    expect(words.head, name).toContain(`from the scanner ${showHidden}, rule ${showHidden}`)
    expect(words.where, name).toBe(`${showHidden}:${row.line}`)
    expect(words.summary, name).toBe(showHidden)
    expect(words.votes, name).toEqual(['reachability', 'impact', 'defenses'].map(lens => `${lens}  keep  ${showHidden}`))
    // The evidence is a diff drawn row by row, a tab as four spaces: only a text of one line and no tab is one row.
    if (!/[\n\t]/.test(input)) {
      expect(words.evidence, name).toEqual(['context', showHidden, 'context'])
    }
  }
})

/** What a page holds that could act: an element that fetches, frames or runs, or a link that is not the app's own. */
function reachable(page: Page) {
  return page.evaluate(() => ({
    // The app's own svg (the icons of its header and sidebar, the chart patterns) lies outside the page's main, where a result's text lands.
    fetching: Array.from(document.querySelectorAll('img, iframe, svg, object, embed, video, audio, picture, source, base, form[action]'))
      .filter(element => element.localName !== 'svg' || element.closest('main') !== null)
      .map(element => element.localName),
    // The one inline script is the display choices' own, at the head of index.html: it carries the nonce and reads the three keys.
    scripts: Array.from(document.scripts, script => script.src === '' ? (script.textContent.includes('qp-') ? 'the display choices' : 'inline') : new URL(script.src).pathname.replace(/[^/]+$/, '')),
    links: Array.from(document.querySelectorAll('a'), anchor => new URL(anchor.href, location.href)).filter(url => url.origin !== location.origin).map(url => url.href),
    handlers: Array.from(document.querySelectorAll('*'), element => element.getAttributeNames().filter(attribute => attribute.startsWith('on')).map(attribute => `${element.localName}[${attribute}]`)).flat(),
  }))
}

test('makes no element, no dialog and no request off the platform\'s origin for an XSS corpus', async ({ page }) => {
  const requests: string[] = []
  const dialogs: string[] = []
  page.on('request', request => requests.push(request.url()))
  page.on('dialog', (dialog) => {
    dialogs.push(dialog.message())
    void dialog.dismiss()
  })
  await signIn(page, people.admin.subject)
  const rows = await queueRows()

  // A page is inspected once it has drawn what the test is about, and not before: the view's own content, as
  // every spec that opens the views says it, and on a finding page the input itself, drawn as text.
  const inspect = async (address: string, ...ready: Locator[]) => {
    await page.goto(address)
    for (const drawn of ready) {
      await expect(drawn.first(), address).toBeVisible()
    }
    expect(await reachable(page), address).toEqual({
      fetching: [],
      // The script of the display choices, then the app's one module, from its assets, and nothing else inline.
      scripts: ['the display choices', '/assets/'],
      links: [],
      handlers: [],
    })
  }

  const where = { project, finding: 0 }
  for (const name of ['queue', 'runs', 'run', 'dashboard']) {
    const view = viewNamed(name)
    await inspect(view.path(where), view.ready(page))
  }
  const finding = viewNamed('finding')
  for (const { input } of corpus.inputs) {
    const row = rows.find(candidate => candidate.summary === input)
    expect(row, `no finding holds ${input}`).toBeDefined()
    await inspect(finding.path({ project, finding: row!.number }), finding.ready(page), page.getByRole('main').getByText(input, { exact: true }))
  }

  // The inputs are drawn, as text, on the queue the last page of the loop did not visit.
  await page.goto(`/projects/${project}/findings`)
  for (const { name, input } of corpus.inputs) {
    await expect(page.getByRole('main').getByText(input, { exact: true }).first(), name).toBeVisible()
  }
  // A hostile text is not a trigger a moment later: the page is given the time a script would take.
  await page.waitForTimeout(250)

  expect(dialogs).toEqual([])
  expect(requests.filter(url => new URL(url).origin !== new URL(main.appURL).origin)).toEqual([])
})

test('leaves document.cookie empty for the page\'s scripts', async ({ page, context }) => {
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/findings`)
  await expect(page.locator('tbody tr').first()).toBeVisible()

  // The session cookie is there, and the page cannot read it (T1).
  const session = (await context.cookies(main.appURL)).filter(cookie => /qp-session/.test(cookie.name))
  expect(session.map(cookie => cookie.httpOnly)).toEqual([true])
  expect(await page.evaluate(() => document.cookie)).toBe('')
})
