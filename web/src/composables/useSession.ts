import type { components } from '~/types/api'
import { shallowRef } from 'vue'
import { listedProject, someActive } from '~/composables/useProjects'
import { api, ApiProblem } from '~/lib/api'
import { problemTitle } from '~/lib/words/problems'

type Config = components['schemas']['Config']
type Me = components['schemas']['Me']

// One session for the whole app: the frame, the router's guard and the pages read the same.
const config = shallowRef<Config | null>(null)
const me = shallowRef<Me | null>(null)
const failure = shallowRef<string>()
let loaded = false

/** Whether a person holds a role anywhere, in the organization or on a project: the app has nothing to show one who holds none. */
export function holdsRole(person: Me | null): boolean {
  return person !== null && (person.role !== '' || person.projects > 0)
}

// The organization's role reaches every project, so what it holds is held before the list of projects is read; what a role on
// a project adds is what the list says of it.
function can(permission: string, project?: string): boolean {
  return (me.value?.permissions.includes(permission) ?? false)
    || (project !== undefined && (listedProject(project)?.permissions?.includes(permission) ?? false))
}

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
    /**
     * Whether the person holds a permission on a project, named by its slug, or in the organization when none is. A page of a
     * project always names it: a role on it gives nothing in the organization (`can.spec.ts` lists the calls that name none).
     */
    can,
    /** Whether the person holds a permission on a project that takes results, whichever: what a page across projects asks. */
    canSomewhere: (permission: string) => can(permission) || someActive(project => can(permission, project.slug)),
    /** The highest role the person holds on a project, or the one in the organization when none is named; empty for none. */
    role: (project?: string): string => (project === undefined ? undefined : listedProject(project)?.role) ?? me.value?.role ?? '',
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
