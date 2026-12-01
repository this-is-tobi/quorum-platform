import { describe, expect, it } from 'vitest'
import { ApiProblem, createApi } from './api'

function answering(response: () => Response) {
  const requests: Request[] = []
  const api = createApi(async (request) => {
    requests.push(request)
    return response()
  })
  return { api, requests }
}

function problem(status: number, code: string, title: string) {
  return () => new Response(
    JSON.stringify({ type: 'about:blank', title, status, code }),
    { status, headers: { 'content-type': 'application/problem+json' } },
  )
}

describe('the api client', () => {
  it('adds the platform\'s header to every method but GET', async () => {
    const { api, requests } = answering(() => new Response('{}', { status: 204 }))

    await api.GET('/v1/config')
    await api.POST('/v1/csp-reports', { body: '{}' as never })

    expect(requests.map(r => r.method)).toEqual(['GET', 'POST'])
    expect(requests[0]!.headers.get('X-Quorum-Platform')).toBeNull()
    expect(requests[1]!.headers.get('X-Quorum-Platform')).toBe('1')
  })

  it('throws a problem as an ApiProblem with its status, code and title', async () => {
    const { api } = answering(problem(401, 'auth.required', 'Sign in first.'))

    const failure = await api.GET('/v1/config').catch((error: unknown) => error)

    expect(failure).toBeInstanceOf(ApiProblem)
    expect(failure).toBeInstanceOf(Error)
    expect(failure).toMatchObject({ status: 401, code: 'auth.required', title: 'Sign in first.', message: 'Sign in first.' })
  })

  it('throws an error that is no problem as one that says so', async () => {
    const { api } = answering(() => new Response('<html>bad gateway</html>', { status: 502, headers: { 'content-type': 'text/html' } }))

    const failure = await api.GET('/v1/config').catch((error: unknown) => error)

    expect(failure).toBeInstanceOf(ApiProblem)
    expect(failure).toMatchObject({ status: 502, code: 'unknown', title: 'The platform answered 502 with no explanation.' })
  })
})
