import type { APIRequestContext, Locator } from '@playwright/test'
import { corpus, vectors } from './corpus'
import { changedResult, expect, freshSlug, githubJob, newProject, queueOf, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { reachable } from './reachable'
import { main, people } from './server'
import { markRunAsCI } from './stack'
import { viewNamed } from './views'

// The result of quorum's hostile inputs, uploaded once for the file: every text it holds (a summary, the
// evidence, a vote's reasoning, a file name, a scanner's name and its rule id) is one of the vectors' or the
// XSS corpus's, which `gen-hostile` wrote into it (PF28). What the pages draw of it is text.
let admin: APIRequestContext
let project: string
// The same result in a project of its own, whose one run a CI job's claims are written on, as a forge's token would make them.
// Its one profile goes by a name of 60 letters: a profile's id has no bound on its length, and no space to break at.
let ciProject: string
const longProfile = 'abcdefghij'.repeat(6)

function ofTheLongProfile(result: Record<string, unknown>) {
  const meta = result.meta as { profiles: Record<string, unknown>, context: { reports: Array<{ profile: string }> } }
  meta.profiles = { [longProfile]: meta.profiles.security }
  const named = [...meta.context.reports, ...['kept', 'unreviewed', 'discarded'].flatMap(list => (result[list] ?? []) as Array<{ profile: string }>)]
  for (const each of named) {
    each.profile = longProfile
  }
}

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  project = freshSlug('hostile')
  await newProject(admin, project)
  const stored = await upload(admin, project, resultFile('hostile'))
  expect(stored.status(), await stored.text()).toBe(201)
  ciProject = freshSlug('hostile-ci')
  await newProject(admin, ciProject)
  const ciStored = await upload(admin, ciProject, changedResult('hostile', ofTheLongProfile))
  expect(ciStored.status(), await ciStored.text()).toBe(201)
})

test.afterAll(async () => {
  await admin.dispose()
})

// The session's cookie in the OIDC mode, over https: the __Host- prefix and Http- bind it to the origin and away from scripts.
const sessionCookie = '__Host-Http-qp-session'

// The reader stores U+0000 as the eight characters that `shownText` draws as it draws the character (PF4).
const stored = (text: string) => text.replaceAll('\0', '<U+0000>')

const queueRows = () => queueOf(admin, project)
const findingPath = (number: number) => `/projects/${project}/findings/${number}`

// The vectors whose texts pass through Go and PostgreSQL are the well-formed ones: Task 12's Vitest keeps the rest.
const wellFormed = vectors.vectors.filter(vector => vector.wellFormed)

test('draws every vector input as quorum shows it, on the queue and the finding page', { tag: '@browsers' }, async ({ page }) => {
  // A page for each vector: on a loaded machine that is more than the default time.
  test.setTimeout(90_000)
  expect(vectors.format).toBe('quorum-inert-text/1')
  expect(wellFormed.length).toBeGreaterThan(30)
  await signIn(page, people.admin.subject)
  const rows = await queueRows()
  const rowOf = (input: string) => {
    const row = rows.find(candidate => candidate.summary === stored(input))
    expect(row, `no finding holds the vector ${JSON.stringify(input)}`).toBeDefined()
    return row!
  }

  // By file, a file's name heads its findings and each one's pill says its line. In any other order the name stands under
  // the claim.
  for (const order of ['', '?sort=level']) {
    await page.goto(`/projects/${project}/findings${order}`)
    await expect(page.locator('tbody tr[data-key]')).toHaveCount(rows.length)
    const drawn = await page.locator('tbody tr[data-key]').evaluateAll(trs => trs.map((tr) => {
      // A path stands in one element for each part of it, broken after its slashes: the name is all of them, in order.
      const place = tr.parentElement!.querySelector('tr[data-group] th') ?? tr.querySelector('[data-place]')
      const parts = [...place?.querySelectorAll(':scope > [data-shown-text]') ?? []]
      return {
        finding: tr.querySelector('th a')?.getAttribute('href')?.split('?')[0] ?? '',
        where: parts.map(part => part.textContent).join(''),
        line: tr.querySelector('.qp-pill [aria-hidden]')?.textContent ?? '',
        number: tr.querySelector('[data-under]')?.textContent?.split(',')[0] ?? '',
        claim: tr.querySelector('th a')?.textContent ?? '',
      }
    }))
    for (const { name, input, showHidden } of wellFormed) {
      const row = rowOf(input)
      const queued = drawn.find(candidate => candidate.finding === findingPath(row.number))
      expect(queued, `${name} ${order}`).toEqual({ finding: findingPath(row.number), where: showHidden, line: String(row.line), number: `#${row.number}`, claim: showHidden })
    }
  }

  for (const { name, input, showHidden } of wellFormed) {
    const row = rowOf(input)
    await page.goto(findingPath(row.number))
    await expect(page.locator('[data-slot="finding-head"] h1 + p')).toHaveText('Found by security under unchecked-input. The panel\'s confidence is high.')
    const finding = page.getByRole('main')
    const words = await finding.evaluate((region) => {
      const shown = (from: Element | null | undefined) => Array.from(from?.querySelectorAll('[data-shown-text]') ?? [], part => part.textContent)
      const fact = (term: string) => [...region.querySelectorAll('dt')].find(name => name.textContent?.trim() === term)?.nextElementSibling
      return {
        file: shown(region.querySelector('article > p'))[0],
        place: shown(fact('Place'))[0],
        scanner: shown(fact('Scanner'))[0],
        summary: region.querySelector('h1')?.textContent,
        votes: Array.from(region.querySelectorAll('ol[aria-label="Votes"] li'), li => shown(li)),
        evidence: Array.from(region.querySelectorAll('ol[aria-label^="Evidence"] li'), li => li.lastElementChild?.textContent),
      }
    })
    expect(words.scanner, name).toBe(`${showHidden}, rule ${showHidden}`)
    expect(words.file, name).toBe(showHidden)
    expect(words.place, name).toBe(`${showHidden}:${row.line}`)
    expect(words.summary, name).toBe(showHidden)
    expect(words.votes, name).toEqual(['reachability', 'impact', 'defenses'].map(lens => [lens, 'keeps it', showHidden]))
    // The evidence is a diff drawn row by row, a tab as four spaces: only a text of one line and no tab is one row.
    if (!/[\n\t]/.test(input)) {
      expect(words.evidence, name).toEqual(['context', showHidden, 'context'])
    }
  }
})

test('makes no element, no dialog and no request off the platform\'s origin for an XSS corpus', { tag: '@browsers' }, async ({ page, offOrigin }) => {
  // A page for each input of the corpus, after the main ones.
  test.setTimeout(90_000)
  const dialogs: string[] = []
  page.on('dialog', (dialog) => {
    dialogs.push(dialog.message())
    void dialog.dismiss()
  })
  await signIn(page, people.admin.subject)
  const rows = await queueRows()

  // A page is inspected once it has drawn what the test is about, and not before: the view's own content, as
  // every spec that opens the views says it, the link it may hold, and on a finding page the input itself, drawn as text. `links` is
  // the one address the page may link that is not the app's own: the repository an admin gave a project.
  const looks = (links: string[]) => ({
    fetching: [],
    // The script of the display choices, then the app's one module, from its assets, and nothing else inline.
    scripts: ['the display choices', '/assets/'],
    links,
    handlers: [],
  })
  const inspect = async (address: string, ready: Locator[], links: string[] = []) => {
    await page.goto(address)
    for (const drawn of [...ready, ...links.map(link => page.locator(`a[href="${link}"]`))]) {
      await expect(drawn.first(), address).toBeVisible()
    }
    const found = await page.evaluate(reachable)
    expect({ ...found, links: found.links.toSorted() }, address).toEqual(looks(links.toSorted()))
  }

  const where = { project, finding: 0 }
  for (const name of ['queue', 'runs', 'run', 'dashboard']) {
    const view = viewNamed(name)
    // The dashboard links the project's repository, an https address the admin gave, and no other.
    await inspect(view.path(where), [view.ready(page)], name === 'dashboard' ? [`https://code.example.com/example/${project}`] : [])
  }
  // The projects page links the repository of each project it lists, each an address an admin gave, and no other.
  const listed = await (await page.request.get('/v1/projects')).json() as Array<{ repository: string, archivedAt?: string }>
  const projects = viewNamed('projects')
  await inspect(projects.path(where), [projects.ready(page)], listed.filter(one => one.archivedAt === undefined).map(one => one.repository))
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
  // A hostile text is not a trigger a moment later: what one could start shows in what the page holds, so the last
  // look is taken again until it is clean (a look that stays unclean fails with what it held), and then in the dialogs
  // and the requests the pages made. The fixture fails the test on any request off the origin as well.
  await expect.poll(() => page.evaluate(reachable), 'the queue, looked at again').toEqual(looks([]))
  expect(dialogs).toEqual([])
  expect(offOrigin).toEqual([])
})

// What a page of the CI run holds that could act is what the hostile project's own pages hold, and the links of the forge the
// claims make, which are the only addresses it may name besides its own.
const noneBut = (links: string[]) => ({ fetching: [], scripts: ['the display choices', '/assets/'], links, handlers: [] })
const ciRepository = () => `https://github.com/example/${ciProject}`

test('draws the claims of a CI run as text, whatever the corpus puts in them, and links the forge the claims name and nothing else', { tag: '@browsers' }, async ({ page, offOrigin }) => {
  // Two pages for each input of the corpus.
  test.setTimeout(90_000)
  const dialogs: string[] = []
  page.on('dialog', (dialog) => {
    dialogs.push(dialog.message())
    void dialog.dismiss()
  })
  await signIn(page, people.admin.subject)

  for (const { name, input } of corpus.inputs) {
    // The text of every claim a CI's token carries and the line draws: the repository, the workflow, the ref, the event, the commit.
    // No repository of the corpus is the shape of one, so the run has no link to a forge at all.
    markRunAsCI(ciProject, 1, { ...githubJob, repository: input, workflow: input, ref: input, event: input, commit: input, actor: input, runnerEnvironment: input })
    await page.goto(`/projects/${ciProject}/runs/1`)
    const lines = page.locator('[data-slot="run-provenance"] p')
    const note = page.getByText('What CI says it ran:')
    await expect(note, name).toBeVisible()
    await expect(lines.nth(0), name).toContainText(`${input}, `)
    await expect(lines.nth(1), name).toContainText(`${input}, commit ${input.slice(0, 7)}`)
    await expect(lines.nth(2), name).toHaveText('run 1234 attempt 1 on github.com')
    expect(await page.evaluate(reachable), name).toEqual(noneBut([]))

    // A repository of the shape, with the corpus in the rest: what the text says changes no address of the line.
    markRunAsCI(ciProject, 1, { ...githubJob, repository: `example/${ciProject}`, workflow: input, ref: input, event: input, actor: input, runnerEnvironment: input })
    await page.goto(`/projects/${ciProject}/runs/1`)
    await expect(note, name).toBeVisible()
    await expect(lines.nth(1), name).toContainText(`${input}, commit 1f3a9c2`)
    expect(await page.evaluate(reachable), name).toEqual(noneBut([ciRepository(), `${ciRepository()}/commit/${githubJob.commit}`, `${ciRepository()}/actions/runs/1234/attempts/1`]))
  }

  // The runs' list says the event in a few words, and draws the corpus as text there as well.
  await page.goto(`/projects/${ciProject}/runs`)
  await expect(page.locator('td[data-label="What it read"]').first()).toBeVisible()
  expect(await page.evaluate(reachable)).toEqual(noneBut([]))
  expect(dialogs).toEqual([])
  expect(offOrigin).toEqual([])
})

test('links a finding of a CI run to its file on the forge only as the file\'s own path, written a segment at a time', { tag: '@browsers' }, async ({ page, offOrigin }) => {
  test.setTimeout(180_000)
  const dialogs: string[] = []
  page.on('dialog', (dialog) => {
    dialogs.push(dialog.message())
    void dialog.dismiss()
  })
  markRunAsCI(ciProject, 1, { ...githubJob, repository: `example/${ciProject}` })
  await signIn(page, people.admin.subject)
  const head = '3333333333333333333333333333333333333333'
  const rows = await queueOf(admin, ciProject)
  expect(rows.length).toBeGreaterThan(30)

  let linked = 0
  for (const row of rows) {
    await page.goto(`/projects/${ciProject}/findings/${row.number}`)
    await expect(page.locator('[data-slot="finding-head"]'), row.file).toBeVisible()
    const looked = await page.evaluate(reachable)
    // A file the platform can name has the one link of its path, and one it cannot (an empty or a dot segment, a lone surrogate) has none.
    const segments = row.file.split('/')
    const nameable = row.file.isWellFormed() && segments.every(segment => segment !== '' && segment !== '.' && segment !== '..')
    if (!nameable) {
      expect(looked, row.file).toEqual(noneBut([]))
      continue
    }
    const prefix = `${ciRepository()}/blob/${head}/`
    expect(looked.links, row.file).toHaveLength(1)
    const [href] = looked.links as [string]
    expect(href.startsWith(prefix), row.file).toBe(true)
    // The address is a path of components and, at most, the line's fragment: no character of it says anything but a name.
    const [path, fragment] = href.slice(prefix.length).split('#')
    expect(path, row.file).toMatch(/^[\w.!~*'()%-]+(?:\/[\w.!~*'()%-]+)*$/)
    expect(fragment ?? '', row.file).toBe(row.line > 0 ? `L${row.line}` : '')
    expect(path!.split('/').map(decodeURIComponent).join('/'), row.file).toBe(row.file)
    expect({ ...looked, links: [] }, row.file).toEqual(noneBut([]))
    const link = page.locator('a[referrerpolicy="no-referrer"]')
    await expect(link, row.file).toHaveAttribute('href', href)
    await expect(link, row.file).toHaveAttribute('rel', 'noopener noreferrer')
    await expect(link, row.file).toHaveAttribute('referrerpolicy', 'no-referrer')
    linked += 1
  }
  expect(linked).toBeGreaterThan(5)
  expect(dialogs).toEqual([])
  expect(offOrigin).toEqual([])
})

test('draws the claims to label and the verdicts as text, whatever a result puts in them', { tag: '@browsers' }, async ({ page, offOrigin }) => {
  // Every finding of the hostile result, answered one after the other.
  test.setTimeout(120_000)
  const dialogs: string[] = []
  page.on('dialog', (dialog) => {
    dialogs.push(dialog.message())
    void dialog.dismiss()
  })
  await signIn(page, people.admin.subject)
  const waiting = (await queueOf(admin, project, 'list:all status:all judgement:all')).length
  const main = page.getByRole('main')
  const left = (answered: number) => main.getByText(`You answered ${answered}. ${waiting - answered} ${waiting - answered === 1 ? 'is' : 'are'} left.`, { exact: true })
  const drawn: Array<string | null> = []

  await page.goto(`/projects/${project}/labels`)
  for (let answered = 0; answered < waiting; answered += 1) {
    // The last claim stays, with its verdict, until the next one takes its place: the question says which of the two is there.
    await expect(main.getByRole('button', { name: 'Answer', exact: true })).toBeVisible()
    await expect(left(answered)).toBeVisible()
    drawn.push(await main.locator('#label-claim').textContent())
    expect(await page.evaluate(reachable), `claim ${answered}`).toEqual(noneBut([]))

    await main.getByRole('radio', { name: 'I cannot tell', exact: true }).click()
    await main.getByRole('button', { name: 'Answer', exact: true }).click()
    await expect(main.locator('#label-verdict')).toBeVisible()
    expect(await page.evaluate(reachable), `verdict ${answered}`).toEqual(noneBut([]))
    await main.getByRole('button', { name: 'Next finding', exact: true }).click()
  }
  await expect(main.getByText('Nothing left to label', { exact: true })).toBeVisible()

  for (const { name, input } of corpus.inputs) {
    expect(drawn, name).toContain(input)
  }
  for (const { name, showHidden } of wellFormed) {
    expect(drawn, name).toContain(showHidden)
  }
  expect(dialogs).toEqual([])
  expect(offOrigin).toEqual([])
})

test('keeps a phone\'s dashboard no wider than its window, however long a profile\'s id', { tag: '@browsers' }, async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 })
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${ciProject}`)
  await expect(page.locator('[data-sentence]')).toContainText(`(${longProfile}, `)
  await expect(page.getByRole('heading', { name: 'Labels', exact: true })).toBeVisible()
  await expect(page.locator('[data-loading], [data-slot="skeleton"], .qp-skeleton')).toHaveCount(0)

  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
})

test('leaves document.cookie empty for the page\'s scripts', { tag: '@browsers' }, async ({ page, context }) => {
  await signIn(page, people.admin.subject)
  await page.goto(`/projects/${project}/findings`)
  await expect(page.locator('tbody tr').first()).toBeVisible()

  // The session cookie is there, and the page cannot read it (T1).
  const session = (await context.cookies(main.appURL)).filter(cookie => cookie.name === sessionCookie)
  expect(session.map(cookie => cookie.httpOnly)).toEqual([true])
  expect(await page.evaluate(() => document.cookie)).toBe('')
})

test('counts an svg that is not the app\'s own, a link inside one and an element that loads an address, wherever they are', { tag: '@browsers' }, async ({ page, offOrigin }) => {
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
  // An address an svg of the app's own holds is read too: its `image` is counted, and the page asks for it as it draws it,
  // which the fixture would fail the test for, so the request is told and taken off its list.
  await page.route('https://example.com/**', route => route.fulfill({ status: 404, body: '' }))
  await page.setContent(`
    <main><div aria-hidden="true"><div><svg class="qp-chart-svg"><image href="https://example.com/" width="1" height="1"/></svg></div></div></main>`)
  expect(await page.evaluate(reachable)).toMatchObject({ fetching: ['image'], links: ['https://example.com/'] })
  await expect.poll(() => offOrigin.includes('https://example.com/'), 'the page asks for the image').toBe(true)
  offOrigin.splice(0)
})
