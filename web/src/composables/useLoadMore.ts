import type { Denied } from '~/lib/words/problems'
import { computed, getCurrentScope, onScopeDispose, ref, shallowRef } from 'vue'
import { loadWords, slowAfter } from './useLoad'

/**
 * A list's next page, read on a person's ask (Decision 34): its words are the ones every load says, with
 * `more runs` or `more findings` for what is loading, built where `useLoad`'s are. A page that arrives after
 * the list was read again, which `reset` says, is dropped: no row of it is drawn and it says nothing, and the
 * list read again starts clean, with no page pending and no words. A failed page leaves what is drawn as it
 * is; the next attempt clears its words.
 */
export function useLoadMore(what: string, denied?: Denied) {
  const error = shallowRef<unknown>()
  const pending = ref(false)
  const slow = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let list = 0

  /** Forgets the page in flight and its words: the list is being read again. */
  function reset() {
    list++
    clearTimeout(timer)
    error.value = undefined
    pending.value = false
    slow.value = false
  }

  /** Reads one next page and hands it to `take`, unless the list was read again meanwhile. A failure is the words. */
  async function run<T>(read: () => Promise<T>, take: (page: T) => void): Promise<void> {
    if (pending.value) {
      return
    }
    reset()
    const mine = list
    pending.value = true
    timer = setTimeout(() => {
      slow.value = true
    }, slowAfter)
    try {
      const page = await read()
      if (mine === list) {
        take(page)
      }
    } catch (failure) {
      if (mine === list) {
        error.value = failure
      }
    } finally {
      if (mine === list) {
        clearTimeout(timer)
        pending.value = false
        slow.value = false
      }
    }
  }

  if (getCurrentScope()) {
    onScopeDispose(() => clearTimeout(timer))
  }

  return {
    pending,
    words: computed(() => loadWords(what, { error: error.value, pending: pending.value, slow: slow.value }, denied)),
    run,
    reset,
  }
}
