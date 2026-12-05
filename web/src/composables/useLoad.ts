import type { Denied } from '~/lib/words/problems'
import { computed, getCurrentScope, onScopeDispose, ref, shallowRef } from 'vue'
import { ApiProblem } from '~/lib/api'
import { problemTitle } from '~/lib/words/problems'

/** How long a load runs before the page says it is loading: a fast one never flashes. */
const slowAfter = 300

/**
 * A view's load (Decision 34): the data, whether it is pending, and the words the view
 * shows in place of it while it is slow or after it failed: `Loading <what>…` once it has
 * taken 300 ms, and `<What> did not load: <the problem's title> Reload to try again.`
 * The load starts at once, and again on `reload`. A reload that another reload replaced
 * changes nothing when it ends: its answer and its failure are dropped, and what is
 * pending is the newer one's.
 */
export function useLoad<T>(what: string, load: () => Promise<T>, denied?: Denied) {
  const data = shallowRef<T>()
  const error = shallowRef<unknown>()
  const pending = ref(true)
  const slow = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  // The latest reload: one that ends after another began is no longer the page's.
  let latest = 0

  async function reload(): Promise<void> {
    const mine = ++latest
    clearTimeout(timer)
    pending.value = true
    slow.value = false
    error.value = undefined
    timer = setTimeout(() => {
      slow.value = true
    }, slowAfter)
    try {
      const answer = await load()
      if (mine === latest) {
        data.value = answer
      }
    } catch (failure) {
      if (mine === latest) {
        error.value = failure
      }
    } finally {
      if (mine === latest) {
        clearTimeout(timer)
        pending.value = false
        slow.value = false
      }
    }
  }

  const words = computed(() => {
    if (error.value !== undefined) {
      const reason = error.value instanceof ApiProblem
        ? problemTitle(error.value, denied)
        : error.value instanceof Error ? error.value.message : String(error.value)
      return `${what.charAt(0).toUpperCase()}${what.slice(1)} did not load: ${reason} Reload to try again.`
    }
    return pending.value && slow.value ? `Loading ${what}…` : ''
  })

  if (getCurrentScope()) {
    onScopeDispose(() => clearTimeout(timer))
  }
  void reload()

  return { data, error, pending, words, reload }
}
