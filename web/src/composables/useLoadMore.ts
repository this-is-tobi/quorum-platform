import type { Denied } from '~/lib/words/problems'
import { computed, getCurrentScope, onScopeDispose, ref, shallowRef } from 'vue'
import { loadWords, slowAfter } from './useLoad'

/**
 * A list's next page, read on a person's ask (Decision 34): its words are the ones every load says, with
 * `more runs` or `more findings` for what is loading, built where `useLoad`'s are. A page that arrives after
 * the list was read again, which `reset` says, is dropped: no row of it is drawn and it says nothing, and the
 * list read again starts clean, with no page pending and no words. A failed page leaves what is drawn as it
 * is; the next attempt clears its words. A list that is read again says so with `rereading`, which drops the page
 * in flight and its words as `reset` does; a next page asked for until the list is read is held, and asked again
 * when `reset` says the list was read, so that it reads the cursor of the list that was read, never of the one it
 * replaced.
 */
export function useLoadMore(what: string, denied?: Denied) {
  const error = shallowRef<unknown>()
  const pending = ref(false)
  const slow = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let list = 0
  let held: (() => Promise<void>) | undefined
  let reading = false

  function forget() {
    list++
    clearTimeout(timer)
    error.value = undefined
    pending.value = false
    slow.value = false
  }

  /** Forgets the page in flight and its words, and says the list was read: a next page held meanwhile is asked now. */
  function reset() {
    forget()
    reading = false
    const ask = held
    held = undefined
    void ask?.()
  }

  /** Forgets the page in flight and its words: the list is being read again, and a next page asked for waits until `reset`. */
  function rereading() {
    forget()
    reading = true
  }

  /** Reads one next page and hands it to `take`, unless the list was read again meanwhile. A failure is the words. */
  async function run<T>(read: () => Promise<T>, take: (page: T) => void): Promise<void> {
    if (pending.value) {
      return
    }
    if (reading) {
      held = () => run(read, take)
      pending.value = true
      return
    }
    forget()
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
    rereading,
  }
}
