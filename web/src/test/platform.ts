import type { ClientOptions } from 'openapi-fetch'
import type { components } from '~/types/api'

/** One answer a fake platform gives: a status and a JSON body (a problem, for a refusal). */
export interface Answer {
  status?: number
  body?: unknown
}

/** A refusal as the platform sends one: RFC 9457's problem, with its code. */
export function problem(status: number, code: string, title: string): Answer {
  return { status, body: { type: 'about:blank', title, status, code } }
}

/**
 * A platform for the unit tests: a fetch that answers the requests it was told about,
 * by method and path, and keeps what it was asked. A request it was told nothing about
 * is a failure of the test, so it is answered 599 and named.
 */
export function fakePlatform() {
  const answers = new Map<string, Answer | (() => Answer)>()
  const requests: Request[] = []
  const fetch: NonNullable<ClientOptions['fetch']> = async (request) => {
    requests.push(request.clone())
    const key = `${request.method} ${new URL(request.url).pathname}`
    const answer = answers.get(key)
    const given = (typeof answer === 'function' ? answer() : answer) ?? problem(599, 'unexpected', `The test gave no answer to ${key}.`)
    const status = given.status ?? 200
    return new Response(status === 204 ? null : JSON.stringify(given.body ?? {}), {
      status,
      headers: { 'content-type': status >= 400 ? 'application/problem+json' : 'application/json' },
    })
  }
  return {
    fetch,
    requests,
    /** Answers a request, always or through a function that is called each time. */
    answer(key: string, answer: Answer | (() => Answer)) {
      answers.set(key, answer)
    },
    /** The requests made so far to a method and path. */
    made(key: string): Request[] {
      return requests.filter(request => `${request.method} ${new URL(request.url).pathname}` === key)
    },
  }
}

/** The roles of the platform and what each holds, as `GET /v1/config` lists them: the lowest first. */
const platformRoles: components['schemas']['Role'][] = [
  { name: 'viewer', permissions: ['projects.read', 'runs.read', 'findings.read'] },
  { name: 'triager', permissions: ['projects.read', 'runs.read', 'findings.read', 'findings.export', 'runs.upload', 'decisions.write'] },
  { name: 'admin', permissions: ['projects.read', 'runs.read', 'findings.read', 'findings.export', 'runs.upload', 'decisions.write', 'projects.write', 'projects.manage', 'members.read', 'members.write', 'settings.read', 'settings.write', 'audit.read'] },
]

/** The config of an OIDC platform that reads quorum 0.18.0 to 0.22.x, as a test of a page that reads it holds it. */
export function platformConfig(given: Partial<components['schemas']['Config']> = {}): components['schemas']['Config'] {
  return { version: '0.2.0', mode: 'oidc', issuerHost: 'keycloak.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles: platformRoles, ...given }
}
