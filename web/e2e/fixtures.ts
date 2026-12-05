import type { APIRequestContext, APIResponse, Page, PlaywrightWorkerArgs } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { expect } from '@playwright/test'
import { main, root } from './server'

// What the specs do through the API, at `localhost` and never `127.0.0.1`, whose cookie
// Playwright's request context would drop (PF7). A person is signed in the way a browser
// is: the platform's own sign-in, which the test provider answers at once for the person
// its login_hint names, the first of its people when it names none.

type Playwright = PlaywrightWorkerArgs['playwright']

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
 * member without one, and the admin then names their role.
 */
export async function giveRole(playwright: Playwright, admin: APIRequestContext, subject: string, role: 'viewer' | 'triager' | 'admin'): Promise<void> {
  const person = await signedIn(playwright, subject)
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
