import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { fakePlatform, problem } from '~/test/platform'
import { useSession } from './useSession'
import { useSignOut } from './useSignOut'
import { useToast } from './useToast'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const ada = { name: 'Ada Lovelace', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: '', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }

let fake: ReturnType<typeof fakePlatform>
const assign = vi.fn()

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  assign.mockReset()
  vi.stubGlobal('location', { ...window.location, assign })
  useSession().reset()
  useSession().me.value = ada
  useToast().reset()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('useSignOut', () => {
  it('goes where the provider says, and forgets who was signed in', async () => {
    fake.answer('POST /auth/logout', { body: { endSessionUrl: 'https://sso.example.com/logout?id_token_hint=x' } })

    await useSignOut().signOut()

    expect(fake.made('POST /auth/logout')).toHaveLength(1)
    expect(assign).toHaveBeenCalledWith('https://sso.example.com/logout?id_token_hint=x')
    expect(useSession().me.value).toBeNull()
  })

  it('says in a toast that the sign-out did not reach the platform, and stays signed in', async () => {
    platform.current = async (request) => {
      if (request.method === 'POST' && new URL(request.url).pathname === '/auth/logout') {
        throw new TypeError('Failed to fetch')
      }
      return fake.fetch(request)
    }

    await useSignOut().signOut()
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('The sign-out did not reach the platform: Failed to fetch. Try again.', { classes: { title: 'text-destructive' } })
    expect(assign).not.toHaveBeenCalled()
    expect(useSession().me.value).toEqual(ada)
  })

  it('says in a toast that the platform did not sign out, with the problem\'s title drawn as the text it is', async () => {
    fake.answer('POST /auth/logout', problem(503, 'auth.unavailable', `The identity provider did not answer${String.fromCharCode(0x202E)}: try again in a few seconds.`))

    await useSignOut().signOut()

    expect(toast).toHaveBeenLastCalledWith('The platform did not sign you out: The identity provider did not answer<U+202E>: try again in a few seconds. Try again.', { classes: { title: 'text-destructive' } })
    expect(assign).not.toHaveBeenCalled()
    expect(useSession().me.value).toEqual(ada)
  })

  it.each([
    ['auth.required', 'Sign in first.'],
    ['auth.session-ended', 'Your session ended: sign in again.'],
  ])('says nothing of a sign-out answered 401 %s: the session was over, and the router opens the sign-in page', async (code, title) => {
    fake.answer('POST /auth/logout', problem(401, code, title))

    await useSignOut().signOut()

    expect(toast).not.toHaveBeenCalled()
    expect(assign).not.toHaveBeenCalled()
  })
})
