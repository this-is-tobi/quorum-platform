import type { ClientOptions } from 'openapi-fetch'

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
