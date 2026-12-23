import type { ClientOptions, Middleware } from 'openapi-fetch'
import type { components, paths } from '~/types/api'
import createClient from 'openapi-fetch'

/** A refusal of the API, an RFC 9457 problem, as the views read it. */
export class ApiProblem extends Error {
  readonly status: number
  readonly code: string
  readonly title: string
  /** The decision that holds the axis now, which a 409 `decision.conflict` carries; none for any other problem. */
  readonly current?: components['schemas']['Decision']

  constructor(status: number, code: string, title: string, current?: components['schemas']['Decision']) {
    super(title)
    this.name = 'ApiProblem'
    this.status = status
    this.code = code
    this.title = title
    this.current = current
  }
}

// What the body of a conflict holds as `current`: an object that names itself, which a decision does, and nothing less.
function currentOf(body: object): components['schemas']['Decision'] | undefined {
  return 'current' in body && typeof body.current === 'object' && body.current !== null && 'id' in body.current
    ? body.current as components['schemas']['Decision']
    : undefined
}

async function problemOf(response: Response): Promise<ApiProblem> {
  const body: unknown = await response.json().catch(() => null)
  if (typeof body === 'object' && body !== null && 'code' in body && 'title' in body
    && typeof body.code === 'string' && typeof body.title === 'string') {
    return new ApiProblem(response.status, body.code, body.title, body.code === 'decision.conflict' ? currentOf(body) : undefined)
  }
  return new ApiProblem(response.status, 'unknown', `The platform answered ${response.status} with no explanation.`)
}

let sessionEnded: ((problem: ApiProblem) => void) | undefined

/**
 * What to do when any answer says no session holds, which the app sets once: 401
 * `auth.session-ended`, and 401 `auth.required`, which a session signed out in another tab
 * meets. It is given the problem, to tell the two apart, and opens the sign-in page. Called
 * with nothing, it forgets it.
 */
export function onSessionEnded(handler: ((problem: ApiProblem) => void) | undefined): void {
  sessionEnded = handler
}

let stepUpRequired: (() => void) | undefined

/**
 * What to do when the platform refuses a change of who can do what for want of a recent sign-in, 403 `auth.step-up-required`,
 * which the app sets once: it asks the person to confirm it is them. Called with nothing, it forgets it.
 */
export function onStepUpRequired(handler: (() => void) | undefined): void {
  stepUpRequired = handler
}

const platform: Middleware = {
  onRequest({ request }) {
    // The custom header the server asks of every request that changes something:
    // a cross-site form cannot add it (RFC 10017).
    if (request.method !== 'GET') {
      request.headers.set('X-Quorum-Platform', '1')
    }
    return request
  },
  async onResponse({ response }) {
    if (!response.ok) {
      const problem = await problemOf(response)
      if (problem.status === 401 && (problem.code === 'auth.session-ended' || problem.code === 'auth.required')) {
        sessionEnded?.(problem)
      }
      if (problem.status === 403 && problem.code === 'auth.step-up-required') {
        stepUpRequired?.()
      }
      throw problem
    }
    return undefined
  },
}

/**
 * A client of the platform's API, typed by its document, over the fetch it is
 * given (the browser's by default). It throws an ApiProblem on any answer that is
 * not a success.
 */
export function createApi(fetch?: ClientOptions['fetch']) {
  const client = createClient<paths>({ baseUrl: globalThis.location.origin, fetch })
  client.use(platform)
  return client
}

/** The client every page reads the API through, over the browser's own fetch. */
export const api = createApi()
