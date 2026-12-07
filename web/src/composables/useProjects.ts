import type { components } from '~/types/api'
import { computed, hasInjectionContext, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { api, ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'

type Project = components['schemas']['Project']
type NewProject = components['schemas']['CreateInputBody']

const visitedKey = 'qp-project'

// The slug of the project the person last chose or read, kept in this browser; none when storage refuses.
function recallVisited(): string | null {
  try {
    return localStorage.getItem(visitedKey)
  } catch {
    // Storage can be blocked, as in a private window: the project lasts as long as the page.
    return null
  }
}

function keepVisited(slug: string): void {
  try {
    localStorage.setItem(visitedKey, slug)
  } catch {
    // As above.
  }
}

// One list for the whole app: the shell loads it once, and every page that needs it reads this one.
const list = shallowRef<Project[] | null>(null)
const failure = shallowRef<string | null>(null)
const visited = shallowRef<string | null>(recallVisited())
let loading: Promise<void> | undefined

async function request(): Promise<void> {
  failure.value = null
  try {
    list.value = (await api.GET('/v1/projects')).data ?? []
  } catch (error) {
    failure.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  }
}

function reload(): Promise<void> {
  loading = request()
  return loading
}

/**
 * The organization's projects, shared by the whole app: the shell loads them once and the pages read them. A
 * load that fails does not throw: `failure` holds the problem's title, the list stays `null`, and the shell and
 * every page that needs the list say so, with a `Reload`. It is a text the platform wrote, to be drawn
 * through `shownText`.
 */
export function useProjects() {
  // The route's project is read where a route is injected, in a component; anywhere else there is none.
  const route = hasInjectionContext() ? useRoute() : undefined
  return {
    /** The projects the person may read, `null` until they are loaded, and while the load failed. */
    list,
    /** The title of the problem the last load failed with, `null` while it did not. */
    failure,
    /** The project in the address, else the one last visited when the list holds it, else none. */
    current: computed(() => {
      const slug = route?.params.project
      const named = typeof slug === 'string' ? list.value?.find(project => project.slug === slug) : undefined
      return named ?? list.value?.find(project => project.slug === visited.value)
    }),
    /** The slug of the project last chosen or read, kept in this browser, whether or not the list holds it; `null` when none. */
    visited,
    /** Loads the list, once: a later call waits for the same load. A failure is `failure`, never a throw. */
    load: () => loading ?? reload(),
    /** Asks for the list again, clearing the failure. */
    reload,
    /** Keeps the project a person chose or read as the one to name outside a project's pages. */
    remember(slug: string) {
      visited.value = slug
      keepVisited(slug)
    },
    /** Adds a project and lists them again; throws the problem of a refusal. */
    async add(project: NewProject): Promise<Project> {
      const { data } = await api.POST('/v1/projects', { body: project })
      await reload()
      return data as Project
    },
    /** Forgets the list, the failure and the project last visited, for a test. */
    reset() {
      list.value = null
      failure.value = null
      loading = undefined
      visited.value = recallVisited()
    },
  }
}
