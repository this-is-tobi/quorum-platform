import type { APIRequestContext, Locator } from '@playwright/test'
import { corpus, vectors } from './corpus'
import { expect, freshSlug, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { reachable } from './reachable'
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

test('draws every vector input as quorum shows it, on the queue and the finding page', { tag: '@browsers' }, async ({ page }) => {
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
    where: tr.querySelector('th .font-mono')?.textContent ?? '',
    claim: tr.querySelector('th a')?.textContent ?? '',
  })))
  for (const { name, input, showHidden } of wellFormed) {
    const row = rowOf(input)
    const queued = drawn.find(candidate => candidate.href === findingPath(row.number))
    // The place line is the file and its line, and the finding's number: a queue row does not carry the rule.
    expect(queued, name).toEqual({ href: findingPath(row.number), where: `${showHidden}:${row.line} · #${row.number}`, claim: showHidden })
  }

  for (const { name, input, showHidden } of wellFormed) {
    const row = rowOf(input)
    await page.goto(findingPath(row.number))
    await expect(page.locator('[data-slot="finding-head"]')).toContainText('security · high · unchecked-input')
    const finding = page.getByRole('main')
    const words = await finding.evaluate(region => ({
      head: region.querySelector('[data-slot="finding-head"]')?.textContent,
      where: region.querySelector('h1 + p span.font-mono')?.textContent,
      summary: region.querySelector('h1')?.textContent,
      votes: Array.from(region.querySelectorAll('section[aria-labelledby="votes-title"] li'), li => Array.from(li.children, child => child.textContent)),
      evidence: Array.from(region.querySelectorAll('ol[aria-label="Evidence"] li'), li => li.lastElementChild?.textContent),
    }))
    expect(words.head, name).toContain(`from the scanner ${showHidden}, rule ${showHidden}`)
    expect(words.where, name).toBe(`${showHidden}:${row.line}`)
    expect(words.summary, name).toBe(showHidden)
    expect(words.votes, name).toEqual(['reachability', 'impact', 'defenses'].map(lens => [lens, 'keep', showHidden]))
    // The evidence is a diff drawn row by row, a tab as four spaces: only a text of one line and no tab is one row.
    if (!/[\n\t]/.test(input)) {
      expect(words.evidence, name).toEqual(['context', showHidden, 'context'])
    }
  }
})

test('makes no element, no dialog and no request off the platform\'s origin for an XSS corpus', { tag: '@browsers' }, async ({ page }) => {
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
  // every spec that opens the views says it, and on a finding page the input itself, drawn as text. `links` is
  // the one address the page may link that is not the app's own: the repository an admin gave a project.
  const inspect = async (address: string, ready: Locator[], links: string[] = []) => {
    await page.goto(address)
    for (const drawn of ready) {
      await expect(drawn.first(), address).toBeVisible()
    }
    expect(await page.evaluate(reachable), address).toEqual({
      fetching: [],
      // The script of the display choices, then the app's one module, from its assets, and nothing else inline.
      scripts: ['the display choices', '/assets/'],
      links,
      handlers: [],
    })
  }

  const where = { project, finding: 0 }
  for (const name of ['queue', 'runs', 'run', 'dashboard', 'overview']) {
    const view = viewNamed(name)
    // The dashboard links the project's repository, an https address the admin gave, and no other.
    await inspect(view.path(where), [view.ready(page)], name === 'dashboard' ? [`https://github.com/example/${project}`] : [])
  }
  const finding = viewNamed('finding')
  for (const { input } of corpus.inputs) {
    const row = rows.find(candidate => candidate.summary === input)
    expect(row, `no finding holds ${input}`).toBeDefined()
    await inspect(finding.path({ project, finding: row!.number }), [finding.ready(page), page.getByRole('main').getByText(input, { exact: true })])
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

test('leaves document.cookie empty for the page\'s scripts', { tag: '@browsers' }, async ({ page, context }) => {
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/findings`)
  await expect(page.locator('tbody tr').first()).toBeVisible()

  // The session cookie is there, and the page cannot read it (T1).
  const session = (await context.cookies(main.appURL)).filter(cookie => /qp-session/.test(cookie.name))
  expect(session.map(cookie => cookie.httpOnly)).toEqual([true])
  expect(await page.evaluate(() => document.cookie)).toBe('')
})

test('counts an svg that is not the app\'s own, and a link inside one, wherever they are', { tag: '@browsers' }, async ({ page }) => {
  await page.setContent(`
    <main><p><span>text</span></p>
      <svg class="lucide lucide-x" aria-hidden="true"><path d="M0 0"/></svg>
      <svg class="qp-chart-svg" aria-hidden="true"><svg x="1"><rect/></svg></svg>
      <div aria-hidden="true"><svg class="qp-chart-svg" width="100%"><rect/></svg></div>
    </main>`)
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: [], links: [] })

  await page.setContent(`
    <header><svg><circle r="1"/></svg></header>
    <main><svg class="lucide" aria-hidden="true"></svg>
      <span><svg class="lucide" aria-hidden="true"></svg></span>
      <svg><a href="https://evil.example.com/"><text>x</text></a></svg>
      <span class="font-medium" data-shown-text><svg class="lucide" aria-hidden="true"></svg></span>
      <svg class="lucide"></svg>
      <div aria-hidden="true"><svg><circle r="1"/></svg></div>
      <div><svg class="qp-chart-svg"><rect/></svg></div>
    </main>`)
  expect(await page.evaluate(reachable)).toMatchObject({
    fetching: ['svg', 'svg', 'svg', 'svg', 'svg', 'svg'],
    links: ['https://evil.example.com/'],
  })
})
