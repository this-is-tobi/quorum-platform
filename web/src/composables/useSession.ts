import type { components } from '~/types/api'
import { shallowRef } from 'vue'
import { api, ApiProblem } from '~/lib/api'
import { problemTitle } from '~/lib/words/problems'

type Config = components['schemas']['Config']
type Me = components['schemas']['Me']

// One session for the whole app: the frame, the router's guard and the pages read the same.
const config = shallowRef<Config | null>(null)
const me = shallowRef<Me | null>(null)
const failure = shallowRef<string>()
let loaded = false

async function whoIsSignedIn(): Promise<Me | null> {
  try {
    return (await api.GET('/v1/me')).data ?? null
  } catch (error) {
    // Nobody signed in, or a session that ended: either way the sign-in page is next.
    if (error instanceof ApiProblem && error.status === 401) {
      return null
    }
    throw error
  }
}

async function load(force = false): Promise<void> {
  if (loaded && !force) {
    return
  }
  try {
    if (config.value === null) {
      config.value = (await api.GET('/v1/config')).data ?? null
    }
    me.value = await whoIsSignedIn()
    failure.value = undefined
    loaded = true
  } catch (error) {
    const reason = error instanceof ApiProblem ? problemTitle(error) : error instanceof Error ? error.message : String(error)
    failure.value = `The platform did not load: ${reason} Reload to try again.`
  }
}

/**
 * The platform's settings that a page shows, and who is signed in, loaded once and shared
 * by the whole app (Decision 4: state lives in composables, not a store).
 */
export function useSession() {
  return {
    /** The platform's version, how people sign in and the quorum releases it reads. */
    config,
    /** Who is signed in with their role, `null` when no one is, until `load` has run. */
    me,
    /** Why the platform did not load, in the app's words, when it did not. */
    failure,
    /** Loads the config and who is signed in, once; a failed load is tried again by the next. */
    load: () => load(),
    /** Asks again who is signed in, after a sign-in or a change of role. */
    reload: () => load(true),
    /** Whether the person's role holds a permission. */
    can: (permission: string) => me.value?.permissions.includes(permission) ?? false,
    /** Signs out here, and gives the address the browser goes to next: the provider's end-session. */
    async signOut(): Promise<string> {
      const { data } = await api.POST('/auth/logout')
      me.value = null
      return data?.endSessionUrl ?? '/'
    },
    /** Forgets everything, for a test. */
    reset() {
      config.value = null
      me.value = null
      failure.value = undefined
      loaded = false
    },
  }
}
