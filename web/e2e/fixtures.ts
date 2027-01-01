import type { APIRequestContext, APIResponse, CDPSession, Page, PlaywrightWorkerArgs, Request } from '@playwright/test'
import type { ForgeClaims } from './server'
import { readFileSync } from 'node:fs'
import { test as base, expect } from '@playwright/test'
import { breaking, main, origins, root } from './server'

// What the specs do through the API, at `localhost` and never `127.0.0.1`, whose cookie
// Playwright's request context would drop (PF7). A person is signed in the way a browser
// is: the platform's own sign-in, which the test provider answers at once for the person
// its login_hint names, the first of its people when it names none.

type Playwright = PlaywrightWorkerArgs['playwright']

/** What the browser says of a request or a script the page's policy refused. */
export interface Violation {
  /** The document the event fired in. */
  document: string
  directive: string
  blocked: string
  sample: string
}

// The page's own check of its policy, in every browser. A browser sends its reports as it likes: Chromium's
// headless one never delivers them to the server here, so the count of reports (the last spec of each browser)
// cannot see its violations, and this check exists for them. The three browsers enforce Trusted Types, and a
// `securitypolicyviolation` event fires in all three. The listener is installed in every document of the
// context before its scripts run, and reports through a binding that outlives the navigations of a test, so
// that no violation is lost with a page.
const bridge = 'qpPolicyViolation'

function listen(name: string) {
  document.addEventListener('securitypolicyviolation', (event) => {
    const report: unknown = Reflect.get(window, name)
    if (typeof report === 'function') {
      report({ document: location.href, directive: event.effectiveDirective, blocked: event.blockedURI, sample: event.sample })
    }
  })
}

/**
 * Whether a request is one a page of the suite may make: to a server of the suite (the apps' origins), or, as a
 * navigation, to the test provider the platform redirects a sign-in to. Anything else is off the origin, and
 * so is a `data:` address, which the policy never allows.
 */
function offOrigin(request: Request): boolean {
  const origin = new URL(request.url()).origin
  return !origins.apps.has(origin) && !(request.isNavigationRequest() && origins.providers.has(origin))
}

/**
 * The suite's `test`, whose `page` is the built-in one with two checks over it: before the test, a listener of
 * every `securitypolicyviolation` event and of every request of the page's context; after it, the test fails
 * naming each violation (on every origin but the one a spec breaks the policy on purpose at, `breaking`) and each
 * request whose origin is not a server of the suite's (the design: no request off the origin). A link off the
 * origin is no request until it is clicked, which `reachable` reads. `violations` and `offOrigin` are the two
 * lists a test may read, to assert on them as well. A test that never asks for `page` makes no browser context.
 */
export const test = base.extend<{ page: Page, violations: Violation[], offOrigin: string[] }>({
  // Two lists nothing is needed to make: Playwright reads a fixture's needs from its first argument, which must be a pattern.
  // eslint-disable-next-line no-empty-pattern
  violations: async ({}, use) => {
    await use([])
  },
  // eslint-disable-next-line no-empty-pattern
  offOrigin: async ({}, use) => {
    await use([])
  },
  page: async ({ page, context, violations, offOrigin: requested }, use) => {
    const deliberate = new URL(breaking.appURL).origin
    await context.exposeFunction(bridge, (violation: Violation) => {
      if (new URL(violation.document).origin !== deliberate) {
        violations.push(violation)
      }
    })
    await context.addInitScript(listen, bridge)
    context.on('request', (request) => {
      if (offOrigin(request)) {
        requested.push(request.url())
      }
    })

    await use(page)

    // An event reaches the binding a moment after it fires: a page still open is asked for one more answer.
    await Promise.all(context.pages().map(open => open.evaluate(() => true).catch(() => false)))
    expect(violations, 'the policy refused something the pages did').toEqual([])
    expect(requested, 'a page asked for something off the origin').toEqual([])
  },
})

export { expect }

const header = { 'X-Quorum-Platform': '1' }

/** What stands for a part of a page while it loads, its mark or its skeleton: a page is read once none is left. */
export const placeholders = '[data-loading], [data-slot="skeleton"], .qp-skeleton'

/**
 * Waits until the page has stopped moving, which a read of its colours or its sizes needs (an animation's first
 * frame is a dialog at 95% of its size and at an opacity near 0). Polling `getAnimations()` for none running is not
 * enough, as a browser can start the animation a new state asks for a frame after the state is in the page, or
 * only when something reads the layout: the poll reads zero before it starts, and the check's own layout read then
 * starts it and measures its first frame. So the layout is read first, so that the browser starts what it is going
 * to; then the finite animations are waited for, and then two frames are let to pass, one to start an animation a
 * finishing one chains, one to see it running. An infinite animation (a skeleton's pulse) never finishes and is
 * left out. A page still moving after many rounds fails, with the animations' names.
 */
export async function settle(page: Page, name = 'the page') {
  const moving = await page.evaluate(async () => {
    const finite = () => document.getAnimations().filter(animation => animation.effect?.getComputedTiming().iterations !== Infinity)
    const frame = () => new Promise<void>(resolve => requestAnimationFrame(() => resolve()))
    for (let round = 0; round < 20; round++) {
      // A layout read: the browser starts the animations a new state asks for when it computes the styles.
      document.documentElement.getBoundingClientRect()
      await Promise.all(finite().map(animation => animation.finished.catch(() => undefined)))
      await frame()
      await frame()
      if (finite().every(animation => animation.playState !== 'running' && !animation.pending)) {
        return []
      }
    }
    // Every browser of the suite has both classes: a CSS animation is named by its keyframes, a transition by its property.
    return finite().map(animation => animation instanceof CSSAnimation ? animation.animationName : animation instanceof CSSTransition ? animation.transitionProperty : animation.id)
  })
  expect(moving, `${name} is still moving`).toEqual([])
}

// Kept while its page is: a session that is detached takes the size it set away with it.
const readers = new WeakMap<Page, CDPSession>()

/**
 * Sets the reader's own font size in pixels, as a browser's settings do: `rem` follows it, and so do the breakpoints written
 * in rem, which a size set on the root element would leave where they were. It is Chromium's alone, over the DevTools
 * protocol, and holds through the page's navigations.
 */
export async function setReaderFontSize(page: Page, pixels: number): Promise<void> {
  const reader = readers.get(page) ?? await page.context().newCDPSession(page)
  readers.set(page, reader)
  await reader.send('Page.setFontSizes', { fontSizes: { standard: pixels, fixed: Math.round(pixels * 13 / 16) } })
  // The renderer takes the setting after the protocol answers, and a button eases to its new size: nothing is measured before.
  await page.waitForFunction(size => getComputedStyle(document.documentElement).fontSize === `${size}px`, pixels)
  await settle(page)
}

/** The three requests of a sign-in, none followed by hand but the platform's own redirects. */
export interface Begun {
  /** The provider's authorization address, which names the state the callback must carry. */
  authorize: URL
  state: string
}

/** Begins a sign-in: the platform sends the browser to the provider, and sets the cookie of the login. */
export async function beginSignIn(request: APIRequestContext, appURL = main.appURL): Promise<Begun> {
  const login = await request.get(`${appURL}/auth/login`, { maxRedirects: 0 })
  expect(login.status()).toBe(302)
  const authorize = new URL(login.headers().location ?? '')
  return { authorize, state: authorize.searchParams.get('state') ?? '' }
}

/** Signs `subject` in with a request context: its cookie is the session's. */
async function signInRequest(request: APIRequestContext, subject: string, appURL = main.appURL): Promise<void> {
  const { authorize } = await beginSignIn(request, appURL)
  authorize.searchParams.set('login_hint', subject)
  const back = await request.get(authorize.toString(), { maxRedirects: 0 })
  expect(back.status()).toBe(302)
  const done = await request.get(back.headers().location ?? '', { maxRedirects: 0 })
  expect(done.status(), `the sign-in of ${subject} ended at ${done.headers().location}`).toBe(302)
  expect(done.headers().location).not.toContain('/sign-in')
}

/**
 * Signs `subject` in the page's browser, which then opens the app signed in. The browser first forgets who was signed in:
 * the platform begins no sign-in for a person who has a session.
 */
export async function signIn(page: Page, subject: string, appURL = main.appURL): Promise<void> {
  await page.context().clearCookies()
  await signInRequest(page.request, subject, appURL)
}

/** The body of a response that succeeded, as the caller says it is read: a response that did not fails the test with what it said. */
async function sent<Body = unknown>(response: APIResponse, what: string): Promise<Body> {
  expect(response.ok(), `${what}: ${response.status()} ${await response.text()}`).toBe(true)
  return response.json()
}

/** A request context signed in as the person, in a context of its own. */
export async function signedIn(playwright: Playwright, subject: string, appURL = main.appURL): Promise<APIRequestContext> {
  const request = await playwright.request.newContext({ baseURL: appURL, ignoreHTTPSErrors: true })
  await signInRequest(request, subject, appURL)
  return request
}

/**
 * Gives `subject` the role, as the admin does: the person signs in once, which makes them a
 * member without one, and the admin then names their role. The admin's request context and the `appURL` are of the same platform.
 */
export async function giveRole(playwright: Playwright, admin: APIRequestContext, subject: string, role: 'viewer' | 'triager' | 'admin', appURL = main.appURL): Promise<void> {
  const person = await signedIn(playwright, subject, appURL)
  await person.dispose()
  const members = await sent<Array<{ id: string, subject: string }>>(await admin.get('/v1/admin/members'), 'listing the members')
  const member = members.find(candidate => candidate.subject === subject)
  expect(member, `${subject} is not a member`).toBeDefined()
  await sent(await admin.put(`/v1/admin/members/${member!.id}`, { data: { role }, headers: header }), `giving ${subject} the role ${role}`)
}

/** Gives `subject` a role of their own on one project, as an admin of it does, once the person has signed in. */
export async function giveProjectRole(playwright: Playwright, admin: APIRequestContext, project: string, subject: string, role: 'viewer' | 'triager' | 'admin'): Promise<void> {
  const person = await signedIn(playwright, subject)
  await person.dispose()
  const { people } = await sent<{ people: Array<{ id: string, subject: string }> }>(await admin.get(`/v1/projects/${project}/members`), `listing who holds what on ${project}`)
  const member = people.find(candidate => candidate.subject === subject)
  expect(member, `${subject} never signed in`).toBeDefined()
  const given = await admin.put(`/v1/projects/${project}/members/${member!.id}`, { data: { role }, headers: header })
  expect(given.status(), `giving ${subject} the role ${role} on ${project}: ${await given.text()}`).toBe(204)
}

/** Makes a team of the people named, who must have signed in, with a role on each project named, as an admin of the organization. */
export async function newTeam(admin: APIRequestContext, team: { slug: string, name: string }, subjects: string[], roles: Record<string, 'viewer' | 'triager' | 'admin'>): Promise<void> {
  await sent(await admin.post('/v1/teams', { data: team, headers: header }), `making the team ${team.slug}`)
  const members = await sent<Array<{ id: string, subject: string }>>(await admin.get('/v1/admin/members'), 'listing the members')
  for (const subject of subjects) {
    const member = members.find(candidate => candidate.subject === subject)
    expect(member, `${subject} is not a member`).toBeDefined()
    const added = await admin.put(`/v1/teams/${team.slug}/members/${member!.id}`, { headers: header })
    expect(added.status(), `adding ${subject} to ${team.slug}: ${await added.text()}`).toBe(204)
  }
  for (const [project, role] of Object.entries(roles)) {
    const given = await admin.put(`/v1/projects/${project}/teams/${team.slug}`, { data: { role }, headers: header })
    expect(given.status(), `giving ${team.slug} the role ${role} on ${project}: ${await given.text()}`).toBe(204)
  }
}

/** Adds a project, as whoever the request context is signed in as, which must be an admin. */
export async function newProject(request: APIRequestContext, slug: string, name = slug): Promise<void> {
  await sent(await request.post('/v1/projects', {
    data: { repository: `https://code.example.com/example/${slug}`, name, slug, defaultBranch: 'main' },
    headers: header,
  }), `adding the project ${slug}`)
}

/** Archives a project, as whoever the request context is signed in as, which must be an admin. */
export async function archiveProject(request: APIRequestContext, slug: string): Promise<void> {
  await sent(await request.post(`/v1/projects/${slug}/archive`, { headers: header }), `archiving the project ${slug}`)
}

/** GitHub Actions' issuer, which a platform trusts when no other is set. */
const ciIssuer = 'https://token.actions.githubusercontent.com'

/**
 * Adds a trust binding to a project, as the admin of the request context does, that no binding of the name has yet. The
 * issuer is GitHub Actions' unless it is a forge's, whose claims carry the ids 74 and 65 as the form's own examples do.
 */
export async function trustBinding(request: APIRequestContext, project: string, name = 'ci', repository = `example/${project}`, issuer = ciIssuer): Promise<void> {
  await sent(await request.put(`/v1/projects/${project}/trust-bindings/${name}`, {
    data: { issuer, repository, repositoryId: 74, ownerId: 65, workflow: '.github/workflows/quorum.yml', events: ['push', 'pull_request'] },
    headers: { ...header, 'If-None-Match': '*' },
  }), `adding the trust binding ${name} to ${project}`)
}

/**
 * The claims of a job of a CI forge of the suite: the test provider with a request token, which the platform of a spec trusts as its
 * one CI issuer. A job of the repository, on a push to main, whose ids are the two a trust binding of the suite holds.
 */
export function forgeJob(repository: string): ForgeClaims {
  return {
    Repository: repository,
    Owner: 'example',
    Workflow: '.github/workflows/quorum.yml',
    Ref: 'refs/heads/main',
    SHA: '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695',
    Event: 'push',
    Actor: 'octocat',
    RunnerEnvironment: 'self-hosted',
    RepositoryID: 74,
    OwnerID: 65,
    RunID: 1234,
    RunAttempt: 1,
  }
}

/**
 * The claims a run keeps of a CI job of GitHub Actions, as the platform writes them (`markRunAsCI` puts them on a run): the
 * forge's own host, which a run's links are built for, and the commit the job ran on.
 */
export const githubJob = {
  forge: 'github',
  host: 'github.com',
  repository: 'example/project',
  repositoryId: 74,
  workflow: '.github/workflows/quorum.yml',
  ref: 'refs/heads/main',
  event: 'push',
  commit: '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695',
  runId: 1234,
  runAttempt: 1,
  actor: 'octocat',
  runnerEnvironment: 'self-hosted',
}

/** A result of quorum the platform's own tests keep, by its file name without .json. */
export function resultFile(name: string): { name: string, mimeType: string, buffer: Buffer } {
  return { name: `${name}.json`, mimeType: 'application/json', buffer: readFileSync(`${root}internal/ingest/testdata/results/${name}.json`) }
}

/** Uploads a result to the project, exactly as it is; what the platform answered is its response. */
export function upload(request: APIRequestContext, project: string, file: { buffer: Buffer }): Promise<APIResponse> {
  return request.post(`/v1/projects/${project}/runs`, { data: file.buffer, headers: { ...header, 'Content-Type': 'application/json' } })
}

/** A slug no other browser's run of the suite has used in the shared database. */
export function freshSlug(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
}

/** The generated result the platform's timing test uploads, 133 verdicts of a security review: the one a long queue is made of. */
export function runCFile(): { name: string, mimeType: string, buffer: Buffer } {
  return { name: 'run-c-size.json', mimeType: 'application/json', buffer: readFileSync(`${root}internal/ingest/testdata/run-c-size.json`) }
}

/** A result the platform's own tests keep, changed by `edit` before it is written: a result as another run of quorum could have made it. */
export function changedResult(name: string, edit: (result: Record<string, unknown>) => void): { name: string, mimeType: string, buffer: Buffer } {
  const result: Record<string, unknown> = JSON.parse(resultFile(name).buffer.toString())
  edit(result)
  return { name: `${name}.json`, mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(result)) }
}

// The folders of `newLargeProject` and how many findings each holds: one far larger than the rest, so that a judgement of one
// finding is a sliver of its bar, past a thousand in all, so that the half circle holds a long number, and more folders
// than the dashboard lists.
const largeFolders = [['apps/checkout', 1100], ['apps/ledger', 20], ['packages/auth', 10], ['services/webhooks', 8], ['services/exports', 6], ['packages/http', 4], ['.github/workflows', 3], ['src/a', 2], ['src/b', 1], ['.', 1]] as const

/** A result of one finding a file, so many in each folder named. */
function folderedResult(folders: ReadonlyArray<readonly [string, number]>): { name: string, mimeType: string, buffer: Buffer } {
  return changedResult('minimal', (result) => {
    const [template] = result.kept as Array<Record<string, unknown>>
    const files = folders.flatMap(([folder, held]) => Array.from({ length: held }, (_, at) => `${folder === '.' ? '' : `${folder}/`}part-${at + 1}.ts`))
    result.kept = files.map((file, at) => {
      const sum = (at + 1).toString(16).padStart(16, '0')
      return { ...template, file, id: sum.slice(4), fingerprint: `${sum}:1` }
    })
    const meta = result.meta as { profiles: Record<string, { coverage: unknown[] }> }
    meta.profiles['code-review']!.coverage = files.map(file => ({ file, status: 'reviewed' }))
  })
}

/** Adds a project of one result, with one finding a file, so many in each folder named. */
export async function newProjectInFolders(request: APIRequestContext, slug: string, folders: ReadonlyArray<readonly [string, number]>): Promise<void> {
  await newProject(request, slug)
  const stored = await upload(request, slug, folderedResult(folders))
  expect(stored.status(), await stored.text()).toBe(201)
}

/** Adds a project whose findings are too many for a seat each, one of its largest folder judged each way. */
export async function newLargeProject(request: APIRequestContext, slug: string): Promise<void> {
  await newProjectInFolders(request, slug, largeFolders)
  const [first, second, third] = await queueOf(request, slug, 'folder:apps/checkout')
  await decide(request, slug, first!.number, { axis: 'judgement', value: 'true', elapsedMs: 4000 })
  await decide(request, slug, second!.number, { axis: 'judgement', value: 'false', reason: 'wrong-claim', elapsedMs: 4000 })
  await decide(request, slug, third!.number, { axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path', elapsedMs: 4000 })
}

/** Adds a project whose open findings are all suppressed. */
export async function newSuppressedProject(request: APIRequestContext, slug: string): Promise<void> {
  await newProject(request, slug)
  const stored = await upload(request, slug, resultFile('minimal'))
  expect(stored.status(), await stored.text()).toBe(201)
  for (const { number } of await queueOf(request, slug)) {
    await decide(request, slug, number, { axis: 'suppression', value: 'suppressed', recheck: 'row', elapsedMs: 4000 })
  }
}

/**
 * A result of one verdict in each function named, made from `minimal`'s, whose fingerprints say which generation of the code they are
 * of: a result of generation 2 that follows one of generation 1 finds the same findings in the same functions under new fingerprints,
 * as an edit makes them, and the platform proposes each as the older one.
 */
function generation(n: number, ...functions: string[]): { name: string, mimeType: string, buffer: Buffer } {
  return changedResult('minimal', (result) => {
    const [base] = result.kept as Array<Record<string, unknown>>
    result.kept = functions.map((name, index) => ({ ...base, function: name, fingerprint: `${(n * 1000 + index + 1).toString(16).padStart(16, '0')}:1` }))
    const meta = result.meta as { durationMs: number }
    meta.durationMs = 1000 + n
  })
}

/**
 * Reads a finding of a function of the project, and then the same finding as an edit of the code leaves it: two findings, the
 * second proposed as the first. The numbers say which is which: the older finding, which a confirm keeps, and the new one.
 */
export async function editedFinding(request: APIRequestContext, project: string, name = 'handleUpload'): Promise<{ older: number, fresh: number }> {
  for (const n of [1, 2]) {
    const stored = await upload(request, project, generation(n, name))
    expect(stored.status(), await stored.text()).toBe(201)
  }
  const [older, fresh] = (await queueOf(request, project, 'status:all judgement:all')).map(row => row.number).sort((a, b) => a - b)
  return { older: older!, fresh: fresh! }
}

/** Confirms the proposal that a finding is the new side of, as a person of the request context does from another window: the finding becomes the older one's alias. */
export async function confirmProposal(request: APIRequestContext, project: string, finding: number): Promise<void> {
  const read = await sent<{ proposal?: { id: string } }>(await request.get(`/v1/projects/${project}/findings/${finding}`), `reading finding ${finding} of ${project}`)
  expect(read.proposal, `finding ${finding} of ${project} has a proposal that waits`).toBeDefined()
  await sent(await request.post(`/v1/projects/${project}/findings/${finding}/proposals/${read.proposal!.id}/confirm`, { data: {}, headers: header }), `confirming the proposal of finding ${finding}`)
}

/**
 * The count of policy reports a server has received, from its internal port's metrics: the sum of
 * `quorum_platform_csp_reports_total` over its directives, 0 while the metric is absent. The answer must be the
 * platform's own metrics, which another `quorum_platform_` line says, so that a wrong port or an error page is no zero.
 */
export async function reportsCounted(request: APIRequestContext, server: { internalURL: string }): Promise<number> {
  const response = await request.get(`${server.internalURL}/metrics`)
  expect(response.ok(), `${server.internalURL}/metrics answered ${response.status()}`).toBe(true)
  const lines = (await response.text()).split('\n').filter(line => line.startsWith('quorum_platform_'))
  const [reports, others] = [lines.filter(line => line.startsWith('quorum_platform_csp_reports_total')), lines.filter(line => !line.startsWith('quorum_platform_csp_reports_total'))]
  expect(others.length, `${server.internalURL}/metrics holds no other quorum_platform_ line: it is not the platform's`).toBeGreaterThan(0)
  return reports.reduce((sum, line) => sum + Number(line.slice(line.lastIndexOf(' ') + 1)), 0)
}

/** What a queue row says, as the API sends it: the number and the words a spec follows a finding by. */
export interface QueueRow {
  number: number
  profile: string
  list: string
  file: string
  line: number
  summary: string
  judgement: { value: string, reason?: string }
  lifecycle: string
}

/** The queue of a project, as the API reads it for a filter line, in the API's own order or in the one asked for. */
export async function queueOf(request: APIRequestContext, project: string, q = '', sort?: 'file'): Promise<QueueRow[]> {
  const response = await request.get(`/v1/projects/${project}/findings`, { params: { ...(q === '' ? {} : { q }), ...(sort && { sort }) } })
  expect(response.ok(), `reading the queue of ${project}: ${response.status()}`).toBe(true)
  const body: { rows: QueueRow[] } = await response.json()
  return body.rows
}

/** What a decision of a finding says, as the API reads the chain back, the newest first. */
export interface DecisionRead {
  id: string
  /** The decision it was recorded over, when there was one on its axis. */
  supersedes?: string
  axis: string
  value: string
  reason?: string
  locations?: string[]
  note?: string
  recheck?: string
  run?: number
  /** What a rule that resolved a finding kept, and the run that found it again for the one that reopened it. */
  after?: number
  branch?: string
  absences?: Array<{ run: number, file: string }>
  foundIn?: number
  deciderType?: string
  expiresAt?: string
  decider: { name: string }
}

/** The decisions of a finding, the newest first, through the API: where a spec reads back what the page recorded. */
export async function decisionsOf(request: APIRequestContext, project: string, number: number): Promise<DecisionRead[]> {
  const response = await request.get(`/v1/projects/${project}/findings/${number}`)
  expect(response.ok(), `reading finding ${number} of ${project}: ${response.status()}`).toBe(true)
  const body: { decisions: DecisionRead[] } = await response.json()
  return body.decisions
}

/** Records a decision through the API, as a person of the request context does from another window. */
export async function decide(request: APIRequestContext, project: string, number: number, body: Record<string, unknown>): Promise<void> {
  await sent(await request.post(`/v1/projects/${project}/findings/${number}/decisions`, { data: body, headers: header }), `deciding finding ${number}`)
}

/**
 * The control of a dialog that holds the focus, and how far it and its outline, which reaches 5 pixels past it (3 of it, 2 away),
 * go past what shows of them: the window, and each part of the dialog that cuts or scrolls its content. Nothing above 0 is cut.
 * `again` says that this control held the focus at an earlier call. None while the focus is on no control of a dialog.
 */
export function focusInDialog(page: Page): Promise<{ id: string, cut: number, again: boolean } | undefined> {
  return page.evaluate(() => {
    const element = document.activeElement as HTMLElement | null
    const dialog = element?.closest('[role="dialog"], [role="alertdialog"]')
    if (element === null || !dialog || element === dialog) {
      return undefined
    }
    const box = element.getBoundingClientRect()
    let [top, right, bottom, left] = [0, window.innerWidth, window.innerHeight, 0]
    for (let part = element.parentElement; part !== null; part = part === dialog ? null : part.parentElement) {
      if (getComputedStyle(part).overflow !== 'visible') {
        const frame = part.getBoundingClientRect()
        top = Math.max(top, frame.top + part.clientTop)
        left = Math.max(left, frame.left + part.clientLeft)
        bottom = Math.min(bottom, frame.top + part.clientTop + part.clientHeight)
        right = Math.min(right, frame.left + part.clientLeft + part.clientWidth)
      }
    }
    const again = element.dataset.reached === 'yes'
    element.dataset.reached = 'yes'
    const id = element.id || element.getAttribute('aria-label') || element.textContent!.trim() || element.tagName
    return { id, cut: Math.max(top - (box.top - 5), box.bottom + 5 - bottom, left - (box.left - 5), box.right + 5 - right), again }
  })
}
