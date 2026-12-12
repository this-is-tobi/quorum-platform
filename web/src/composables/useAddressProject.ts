import type { MaybeRefOrGetter } from 'vue'
import type { components } from '~/types/api'
import { computed, ref, toValue, watch } from 'vue'
import { useProjects } from '~/composables/useProjects'
import { useSlowAfter } from '~/composables/useSlowAfter'

type Project = components['schemas']['Project']

/**
 * What a page knows of the project its address names: `none` when the address names none, `loading` while the shell's list
 * is not there, `found`, `looking` while it waits for a read of the list that may hold the project, `unread` when that
 * read failed, and `unknown` once a read that was asked for after the address was reached lacks it.
 */
export type AddressState = 'none' | 'loading' | 'found' | 'looking' | 'unread' | 'unknown'

/**
 * The project of the address, for every page that is a project's: the settings, the upload and the dashboard (the design's
 * 5.2, 5.3 and 5.8).
 *
 * The list loaded and does not hold the address's project: nothing of another project is drawn in its place. The list shown
 * may be older than the address (a project made in another window), so a page says the project is unknown only once a read of
 * the list that was asked for after the address was reached lacks it. Until then it waits, and asks for such a read itself
 * (one that was under way when the address was reached may have been asked for before it). A read that failed is no answer: the
 * state is `unread`, which a page says with a `Reload` that calls `check`, and never that the project is unknown. `slow` is true
 * once the page has waited 300 ms for the list or for the read.
 */
export function useAddressProject(slug: MaybeRefOrGetter<string | undefined>) {
  const projects = useProjects()
  const wanted = computed(() => toValue(slug))
  const project = computed<Project | undefined>(() => wanted.value === undefined ? undefined : projects.list.value?.find(listed => listed.slug === wanted.value))
  const missing = computed(() => wanted.value !== undefined && projects.list.value !== null && project.value === undefined)

  const reached = ref(Date.now())
  const unread = ref(false)
  const fresh = computed(() => projects.readFrom.value !== undefined && projects.readFrom.value >= reached.value)
  let checking = false

  async function check() {
    if (checking) {
      return
    }
    checking = true
    unread.value = false
    try {
      await projects.refresh()
      if (!fresh.value) {
        await projects.refresh()
      }
    } finally {
      checking = false
    }
    unread.value = missing.value && !fresh.value
  }

  watch(wanted, () => {
    reached.value = Date.now()
    unread.value = false
  })
  watch([wanted, missing], () => {
    if (missing.value && !fresh.value && !checking && !unread.value) {
      void check()
    }
  }, { immediate: true })

  const state = computed<AddressState>(() => {
    if (wanted.value === undefined) {
      return 'none'
    }
    if (projects.list.value === null) {
      return 'loading'
    }
    if (project.value !== undefined) {
      return 'found'
    }
    if (fresh.value) {
      return 'unknown'
    }
    return unread.value ? 'unread' : 'looking'
  })
  const slow = useSlowAfter(() => state.value === 'loading' || state.value === 'looking')

  return {
    /** The project the list holds under the address's slug, none while it does not hold it. */
    project,
    state,
    slow,
    /** Reads the list again, twice at most, for the `Reload` of a read that failed. */
    check,
  }
}
