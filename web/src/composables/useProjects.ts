import type { components } from '~/types/api'
import { computed, shallowRef } from 'vue'
import { api } from '~/lib/api'

type Project = components['schemas']['Project']
type NewProject = components['schemas']['CreateInputBody']

// One list for the whole app: the frame names the current project, the pages read the same.
const list = shallowRef<Project[] | null>(null)

async function load(): Promise<void> {
  list.value = (await api.GET('/v1/projects')).data ?? []
}

/**
 * The organization's projects, shared by the whole app. The first is the current one,
 * which the frame names, until the views choose a project of their own.
 */
export function useProjects() {
  return {
    /** The projects the person may read, `null` until they are loaded. */
    list,
    /** The project the frame names: the first, none while there is none. */
    current: computed(() => list.value?.[0]),
    /** Loads the list, throwing the problem of a refusal. */
    load,
    /** Adds a project and lists them again; throws the problem of a refusal. */
    async add(project: NewProject): Promise<void> {
      await api.POST('/v1/projects', { body: project })
      await load()
    },
    /** Forgets the list, for a test. */
    reset() {
      list.value = null
    },
  }
}
