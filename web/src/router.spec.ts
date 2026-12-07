import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem, onSessionEnded } from '~/lib/api'
import LocalSignInPage from '~/pages/LocalSignInPage.vue'
import SignInPage from '~/pages/SignInPage.vue'
import WelcomePage from '~/pages/WelcomePage.vue'
import { fakePlatform, problem } from '~/test/platform'
import { createAppRouter, openSignInWhenTheSessionEnds } from './router'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = (mode: 'oidc' | 'local') => ({ version: '0.1.0', mode, issuerHost: mode === 'oidc' ? 'keycloak.example.com' : '', quorum: { first: '0.18.0', last: '0.19.0' }, cspReportOnly: false })
const person = (role: string) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role, permissions: [], noAdmin: false })

let fake: ReturnType<typeof fakePlatform>

function platformOf(mode: 'oidc' | 'local', signedInAs: string | null) {
  fake.answer('GET /v1/config', { body: config(mode) })
  fake.answer('GET /v1/me', signedInAs === null ? problem(401, 'auth.required', 'Sign in first.') : { body: person(signedInAs) })
}

async function go(path: string) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  return router
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
})

afterEach(() => {
  onSessionEnded(undefined)
})

describe('router', () => {
  it('shows the first run for the root and for a path it does not know, to a person with a role', async () => {
    platformOf('oidc', 'admin')

    for (const path of ['/', '/runs/3', '/projects/example/findings/seven', '/no/such/page']) {
      const router = await go(path)

      expect(router.currentRoute.value.name).toBe('welcome')
      expect(router.currentRoute.value.matched[0]?.components?.default).toBe(WelcomePage)
    }
  })

  it('shows a project\'s queue and a finding by its number, the filter in the address kept', async () => {
    platformOf('oidc', 'admin')

    const queue = await go('/projects/example/findings?q=file%3Asrc')
    expect(queue.currentRoute.value.name).toBe('queue')
    expect(queue.currentRoute.value.params).toEqual({ project: 'example' })
    expect(queue.currentRoute.value.query).toEqual({ q: 'file:src' })

    const finding = await go('/projects/example/findings/7?q=file%3Asrc')
    expect(finding.currentRoute.value.name).toBe('finding')
    expect(finding.currentRoute.value.params).toEqual({ project: 'example', finding: '7' })
    expect(finding.currentRoute.value.query).toEqual({ q: 'file:src' })
  })

  it('shows a project\'s runs, a run by its number and its summary, and the admin page', async () => {
    platformOf('oidc', 'admin')

    const runs = await go('/projects/example/runs')
    expect(runs.currentRoute.value.name).toBe('runs')
    expect(runs.currentRoute.value.params).toEqual({ project: 'example' })

    const run = await go('/projects/example/runs/3')
    expect(run.currentRoute.value.name).toBe('run')
    expect(run.currentRoute.value.params).toEqual({ project: 'example', run: '3' })

    expect((await go('/projects/example/runs/three')).currentRoute.value.name).toBe('welcome')
    expect((await go('/projects/example/summary')).currentRoute.value.name).toBe('summary')
    expect((await go('/admin')).currentRoute.value.name).toBe('admin')
  })

  it.each([
    ['oidc', 'sign-in', SignInPage],
    ['local', 'sign-in-local', LocalSignInPage],
  ] as const)('sends no one signed in to the sign-in page of the %s mode, and back to where they were going', async (mode, name, page) => {
    platformOf(mode, null)

    const router = await go('/upload')

    expect(router.currentRoute.value.name).toBe(name)
    expect(router.currentRoute.value.matched[0]?.components?.default).toBe(page)
    expect(router.currentRoute.value.query).toEqual({ return: '/upload' })
  })

  it('sends no one signed in who asks for the root to the sign-in page with nothing to return to', async () => {
    platformOf('oidc', null)

    const router = await go('/')

    expect(router.currentRoute.value.fullPath).toBe('/sign-in')
  })

  it.each([
    ['/sign-in', 'oidc', 'sign-in', '/sign-in'],
    ['/sign-in/local', 'oidc', 'sign-in', '/sign-in'],
    ['/sign-in', 'local', 'sign-in-local', '/sign-in/local'],
    ['/sign-in?failed=expired', 'local', 'sign-in-local', '/sign-in/local?failed=expired'],
  ])('shows the sign-in page of the platform\'s own mode for %s, in the %s mode', async (path, mode, name, landed) => {
    platformOf(mode as 'oidc' | 'local', null)

    const router = await go(path)

    expect(router.currentRoute.value.name).toBe(name)
    expect(router.currentRoute.value.fullPath).toBe(landed)
  })

  it('sends a person with no role to the no-role page, wherever they go', async () => {
    platformOf('oidc', '')

    for (const path of ['/', '/upload', '/sign-in']) {
      const router = await go(path)

      expect(router.currentRoute.value.name).toBe('no-role')
    }
  })

  it('sends a person who has a role away from the sign-in pages and the no-role page', async () => {
    platformOf('oidc', 'viewer')

    for (const path of ['/sign-in', '/sign-in/local', '/no-role']) {
      const router = await go(path)

      expect(router.currentRoute.value.name).toBe('welcome')
    }
  })

  it('lets the navigation be when the platform did not load, for the frame to say so', async () => {
    fake.answer('GET /v1/config', problem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.'))

    const router = await go('/upload')

    expect(router.currentRoute.value.name).toBe('upload')
    expect(useSession().failure.value).toContain('did not load')
  })
})

describe('openSignInWhenTheSessionEnds', () => {
  const sessionEnded = new ApiProblem(401, 'auth.session-ended', 'Your session ended: sign in again.')

  it('opens the sign-in page with the words of an ended session, and forgets who was signed in', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    let ended: (problem: ApiProblem) => void = () => undefined
    openSignInWhenTheSessionEnds(router, (handler) => { ended = handler })
    platformOf('oidc', null)

    ended(sessionEnded)
    await router.isReady()
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1', return: '/upload' })
    expect(useSession().me.value).toBeNull()
  })

  it('leaves the return out when the page was the root, as the guard does for a signed-out navigation', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    await router.push('/')
    let ended: (problem: ApiProblem) => void = () => undefined
    openSignInWhenTheSessionEnds(router, (handler) => { ended = handler })
    platformOf('oidc', null)

    ended(sessionEnded)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1' })
  })

  it('opens the sign-in page as for an ended session when a session it knew meets a 401 auth.required: signed out in another tab', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    openSignInWhenTheSessionEnds(router, onSessionEnded)
    fake.answer('GET /v1/projects', problem(401, 'auth.required', 'Sign in first.'))

    await api.GET('/v1/projects').catch(() => undefined)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1', return: '/upload' })
    expect(useSession().me.value).toBeNull()
  })

  it('changes nothing for a 401 auth.required while no session is known: the first question of a person signed out', async () => {
    platformOf('oidc', null)
    const router = createAppRouter(createMemoryHistory())
    openSignInWhenTheSessionEnds(router, onSessionEnded)
    // Every navigation tried, a cancelled one too: the guard's own redirect would hide one the handler began.
    const tried: string[] = []
    router.afterEach(to => void tried.push(to.fullPath))

    await router.push('/upload')
    await router.isReady()
    await flushPromises()

    expect(fake.made('GET /v1/me')).toHaveLength(1)
    expect(tried).toEqual(['/sign-in?return=/upload'])
  })
})
