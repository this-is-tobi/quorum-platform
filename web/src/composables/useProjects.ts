import type { components } from '~/types/api'
import { computed, hasInjectionContext, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { api, ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'

type Project = components['schemas']['Project']
type NewProject = components['schemas']['CreateInputBody']
type ProjectChange = components['schemas']['ProjectChange']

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

// One list for the whole app: the shell loads it once, keeps it fresh (`refresh`), and every page that needs it reads this one.
const list = shallowRef<Project[] | null>(null)
const failure = shallowRef<string | null>(null)
const visited = shallowRef<string | null>(recallVisited())
// When the list was last read, in ms, and whether a quiet read of it is under way.
const readAt = shallowRef<number | undefined>()
// When the read behind the list shown was asked for, in ms: a page asks whether the list was read after it was reached.
const readFrom = shallowRef<number | undefined>()
const refreshing = shallowRef(false)
// The projects that take results, and the archived ones, which the shell's list holds both of.
const active = computed(() => list.value?.filter(project => project.archivedAt === undefined) ?? [])
const archived = computed(() => list.value?.filter(project => project.archivedAt !== undefined) ?? [])
let loading: Promise<void> | undefined
let refreshed: Promise<void> | undefined

// A read of the list. A quiet one leaves what is shown alone, the failure included, unless there is no list to show.
async function request(quiet: boolean): Promise<void> {
  const askedAt = Date.now()
  if (!quiet) {
    failure.value = null
  }
  try {
    list.value = (await api.GET('/v1/projects', { params: { query: { archived: 'include' } } })).data ?? []
    failure.value = null
    readAt.value = Date.now()
    readFrom.value = askedAt
  } catch (error) {
    if (!quiet || list.value === null) {
      failure.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
    }
  }
}

function reload(): Promise<void> {
  loading = request(false)
  return loading
}

function refresh(): Promise<void> {
  refreshed ??= (async () => {
    refreshing.value = true
    try {
      await request(true)
    } finally {
      refreshed = undefined
      refreshing.value = false
    }
  })()
  return refreshed
}

/** The project the shell's list holds under a slug, for what is no component and reads no address; none while it holds none. */
export const listedProject = (slug: string): Project | undefined => list.value?.find(project => project.slug === slug)

/** Whether any project that takes results is one `keeps` keeps. */
export const someActive = (keeps: (project: Project) => boolean): boolean => active.value.some(keeps)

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
    /** The projects the person may read, the archived ones too, `null` until they are loaded, and while the load failed. */
    list,
    /** The projects of the list that take results: what the overview counts and lists. Empty until the list is loaded. */
    active,
    /** The projects of the list that were archived. Empty until the list is loaded. */
    archived,
    /** The title of the problem the last load failed with, `null` while it did not. */
    failure,
    /**
     * The project in the address; none when the address names one the list does not hold, which is never replaced by
     * another. Where the address names no project, the one last visited when the list holds it, else none.
     */
    current: computed(() => {
      const slug = route?.params.project
      const wanted = typeof slug === 'string' ? slug : visited.value
      return list.value?.find(project => project.slug === wanted)
    }),
    /** The slug of the project last chosen or read, kept in this browser, whether or not the list holds it; `null` when none. */
    visited,
    /** Loads the list, once: a later call waits for the same load. A failure is `failure`, never a throw. */
    load: () => loading ?? reload(),
    /** Asks for the list again, clearing the failure. */
    reload,
    /**
     * Reads the list again without a sign of it: the list stays shown while it is read, and a read that fails leaves the
     * failure alone while a list is shown (with none it is the failure `load` gives). Calls made while a read is under way
     * share it. The shell calls it on each page reached, an upload on its success, and a tab coming back to a list read
     * more than 5 minutes ago.
     */
    refresh,
    /** When the list was last read, in ms; `undefined` until it was. */
    readAt,
    /** When the read behind the list shown was asked for, in ms; `undefined` until a read succeeded. A read that failed leaves it. */
    readFrom,
    /** Whether a `refresh` is under way. */
    refreshing,
    /** Keeps the project a person chose or read as the one to name outside a project's pages. */
    remember(slug: string) {
      visited.value = slug
      keepVisited(slug)
    },
    /**
     * Adds a project and reads the list again before it answers, so that the list holds the project when a page goes
     * to it; throws the problem of a refusal. The read is a new one, never a read under way that was asked for before.
     */
    async add(project: NewProject): Promise<Project> {
      const { data } = await api.POST('/v1/projects', { body: project })
      await reload()
      return data as Project
    },
    /** Changes a project's name, repository or default branch, and reads the list again; throws the problem of a refusal. */
    async update(slug: string, change: ProjectChange): Promise<Project> {
      const { data } = await api.PATCH('/v1/projects/{project}', { params: { path: { project: slug } }, body: change })
      await reload()
      return data as Project
    },
    /** Archives a project, which then takes no new result, and reads the list again; throws the problem of a refusal. */
    async archive(slug: string): Promise<Project> {
      const { data } = await api.POST('/v1/projects/{project}/archive', { params: { path: { project: slug } } })
      await reload()
      return data as Project
    },
    /** Restores an archived project, and reads the list again; throws the problem of a refusal. */
    async restore(slug: string): Promise<Project> {
      const { data } = await api.POST('/v1/projects/{project}/restore', { params: { path: { project: slug } } })
      await reload()
      return data as Project
    },
    /** Forgets the list, the failure and the project last visited, for a test. */
    reset() {
      list.value = null
      failure.value = null
      readAt.value = undefined
      readFrom.value = undefined
      refreshing.value = false
      loading = undefined
      refreshed = undefined
      visited.value = recallVisited()
    },
  }
}
