import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiProblem, createApi, onSessionEnded, onStepUpRequired } from './api'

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

afterEach(() => {
  onSessionEnded(undefined)
  onStepUpRequired(undefined)
})

describe('the api client', () => {
  it('adds the platform\'s header to every method but GET', async () => {
    const { api, requests } = answering(() => new Response('{}', { status: 204 }))

    await api.GET('/v1/config')
    await api.POST('/v1/csp-reports', { body: '{}', headers: { 'content-type': 'application/csp-report' } })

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

  it('keeps the decision that won, which a conflict carries as current, and no current for any other problem', async () => {
    const winner = { id: '3b241101-e2bb-4255-8caf-4136c566a962', axis: 'judgement', value: 'false', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Ada' } }
    const body = (code: string) => () => new Response(
      JSON.stringify({ type: 'about:blank', title: 'A title.', status: 409, code, current: winner }),
      { status: 409, headers: { 'content-type': 'application/problem+json' } },
    )

    const conflict = await answering(body('decision.conflict')).api.GET('/v1/config').catch((error: unknown) => error)
    const archived = await answering(body('project.archived')).api.GET('/v1/config').catch((error: unknown) => error)
    const bare = await answering(problem(409, 'decision.conflict', 'Someone decided this finding.')).api.GET('/v1/config').catch((error: unknown) => error)

    expect(conflict).toMatchObject({ code: 'decision.conflict', current: winner })
    expect((archived as ApiProblem).current).toBeUndefined()
    expect((bare as ApiProblem).current).toBeUndefined()
  })

  it('throws an error that is no problem as one that says so', async () => {
    const { api } = answering(() => new Response('<html>bad gateway</html>', { status: 502, headers: { 'content-type': 'text/html' } }))

    const failure = await api.GET('/v1/config').catch((error: unknown) => error)

    expect(failure).toBeInstanceOf(ApiProblem)
    expect(failure).toMatchObject({ status: 502, code: 'unknown', title: 'The platform answered 502 with no explanation.' })
  })

  it('tells what listens of each answer that says no session holds, ended or required, with its problem, and of no other', async () => {
    const ended = vi.fn()
    onSessionEnded(ended)

    await answering(problem(403, 'authz.denied', 'Your role cannot do this.')).api.GET('/v1/config').catch(() => undefined)
    expect(ended).not.toHaveBeenCalled()

    const failure = await answering(problem(401, 'auth.session-ended', 'Your session ended: sign in again.')).api.GET('/v1/config').catch((error: unknown) => error)
    await answering(problem(401, 'auth.required', 'Sign in first.')).api.GET('/v1/config').catch(() => undefined)

    expect(ended.mock.calls.map(([told]) => (told as ApiProblem).code)).toEqual(['auth.session-ended', 'auth.required'])
    expect(failure).toMatchObject({ code: 'auth.session-ended' })
  })

  it('tells what listens of an act that needs a recent sign-in, and of no other refusal, and still throws it', async () => {
    const required = vi.fn()
    onStepUpRequired(required)

    await answering(problem(403, 'authz.denied', 'Your role cannot do this.')).api.GET('/v1/config').catch(() => undefined)
    await answering(problem(401, 'auth.required', 'Sign in first.')).api.GET('/v1/config').catch(() => undefined)
    expect(required).not.toHaveBeenCalled()

    const failure = await answering(problem(403, 'auth.step-up-required', 'Confirm it is you first: this needs a sign-in from the last 10 minutes.')).api.GET('/v1/config').catch((error: unknown) => error)

    expect(required).toHaveBeenCalledOnce()
    expect(failure).toMatchObject({ status: 403, code: 'auth.step-up-required' })
  })

  it('sends a body as it is given, with the platform\'s header, for an upload', async () => {
    const { api, requests } = answering(() => new Response('{}', { status: 201 }))
    const bytes = new Uint8Array([0xEF, 0xBB, 0xBF, 0x7B, 0x7D])

    await api.POST('/v1/projects/{project}/runs', { params: { path: { project: 'example' } }, body: '', bodySerializer: () => new Blob([bytes]) })

    expect(requests[0]!.headers.get('X-Quorum-Platform')).toBe('1')
    expect(new Uint8Array(await requests[0]!.arrayBuffer())).toEqual(bytes)
  })
})
