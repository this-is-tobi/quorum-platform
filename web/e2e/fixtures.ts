import type { APIRequestContext, APIResponse, Page, PlaywrightWorkerArgs } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { test as base, expect } from '@playwright/test'
import { breaking, main, root } from './server'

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
    const report = (window as unknown as Record<string, ((violation: Violation) => void) | undefined>)[name]
    report?.({ document: location.href, directive: event.effectiveDirective, blocked: event.blockedURI, sample: event.sample })
  })
}

/**
 * The suite's `test`: every spec takes it, and with it one automatic fixture, `violations`, that fails a test
 * whose pages saw a `securitypolicyviolation` event, on every origin but the one a spec breaks the policy on
 * purpose at (`breaking`). A test may read the list to assert on it as well.
 */
export const test = base.extend<{ violations: Violation[] }>({
  violations: [async ({ context }, use) => {
    const seen: Violation[] = []
    const deliberate = new URL(breaking.appURL).origin
    await context.exposeFunction(bridge, (violation: Violation) => {
      if (new URL(violation.document).origin !== deliberate) {
        seen.push(violation)
      }
    })
    await context.addInitScript(listen, bridge)

    await use(seen)

    // An event reaches the binding a moment after it fires: a page still open is asked for one more answer.
    await Promise.all(context.pages().map(page => page.evaluate(() => true).catch(() => false)))
    expect(seen, 'the policy refused something the pages did').toEqual([])
  }, { auto: true }],
})

export { expect }

const header = { 'X-Quorum-Platform': '1' }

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

/** Signs `subject` in the page's browser, which then opens the app signed in. */
export function signIn(page: Page, subject: string, appURL = main.appURL): Promise<void> {
  return signInRequest(page.request, subject, appURL)
}

async function sent(response: APIResponse, what: string) {
  expect(response.ok(), `${what}: ${response.status()} ${await response.text()}`).toBe(true)
  return response.json() as Promise<Record<string, unknown>>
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
  const members = await sent(await admin.get('/v1/admin/members'), 'listing the members') as unknown as Array<{ id: string, subject: string }>
  const member = members.find(candidate => candidate.subject === subject)
  expect(member, `${subject} is not a member`).toBeDefined()
  await sent(await admin.put(`/v1/admin/members/${member!.id}`, { data: { role }, headers: header }), `giving ${subject} the role ${role}`)
}

/** Adds a project, as whoever the request context is signed in as, which must be an admin. */
export async function newProject(request: APIRequestContext, slug: string): Promise<void> {
  await sent(await request.post('/v1/projects', {
    data: { repository: `https://github.com/example/${slug}`, name: slug, slug, defaultBranch: 'main' },
    headers: header,
  }), `adding the project ${slug}`)
}

/** Archives a project, as whoever the request context is signed in as, which must be an admin. */
export async function archiveProject(request: APIRequestContext, slug: string): Promise<void> {
  await sent(await request.post(`/v1/projects/${slug}/archive`, { headers: header }), `archiving the project ${slug}`)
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
  const result = JSON.parse(resultFile(name).buffer.toString()) as Record<string, unknown>
  edit(result)
  return { name: `${name}.json`, mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(result)) }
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

/** The queue of a project, as the API reads it for a filter line. */
export async function queueOf(request: APIRequestContext, project: string, q = ''): Promise<QueueRow[]> {
  const response = await request.get(`/v1/projects/${project}/findings`, { params: q === '' ? {} : { q } })
  expect(response.ok(), `reading the queue of ${project}: ${response.status()}`).toBe(true)
  return ((await response.json()) as { rows: QueueRow[] }).rows
}

/** What a decision of a finding says, as the API reads the chain back, the newest first. */
export interface DecisionRead {
  axis: string
  value: string
  reason?: string
  locations?: string[]
  note?: string
  decider: { name: string }
}

/** The decisions of a finding, the newest first, through the API: where a spec reads back what the page recorded. */
export async function decisionsOf(request: APIRequestContext, project: string, number: number): Promise<DecisionRead[]> {
  const response = await request.get(`/v1/projects/${project}/findings/${number}`)
  expect(response.ok(), `reading finding ${number} of ${project}: ${response.status()}`).toBe(true)
  return ((await response.json()) as { decisions: DecisionRead[] }).decisions
}

/** Records a decision through the API, as a person of the request context does from another window. */
export async function decide(request: APIRequestContext, project: string, number: number, body: Record<string, unknown>): Promise<void> {
  await sent(await request.post(`/v1/projects/${project}/findings/${number}/decisions`, { data: body, headers: header }), `deciding finding ${number}`)
}
