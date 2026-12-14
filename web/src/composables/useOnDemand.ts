import { computed, getCurrentScope, onScopeDispose, ref, shallowRef } from 'vue'
import { loadWords, slowAfter } from './useLoad'

/**
 * Code or data that is read when it is first asked for, and kept after it (Decision 34): `ask` answers it, reading it on
 * the first ask and on each ask after a failed one, and answers `undefined` when the read failed. Its words are the ones
 * every load says: `Loading <what>…` once the read has taken 300 ms, `<What> did not load: <the failure's message> Reload
 * to try again.` after a failure until the next ask begins. An ask made while the read is on its way waits for that read:
 * a failed read is never kept, so every new read starts afresh (a new `import()`, not the failed one's promise), and a
 * `load` that throws at once is a failed read as one that rejects is.
 */
export function useOnDemand<T>(what: string, load: () => Promise<T>) {
  const loaded = shallowRef<T>()
  const error = shallowRef<unknown>()
  const pending = ref(false)
  const slow = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let reading: Promise<T | undefined> | undefined

  async function read(): Promise<T | undefined> {
    error.value = undefined
    pending.value = true
    slow.value = false
    timer = setTimeout(() => {
      slow.value = true
    }, slowAfter)
    try {
      loaded.value = await load()
      return loaded.value
    } catch (failure) {
      error.value = failure
      return undefined
    } finally {
      clearTimeout(timer)
      pending.value = false
      slow.value = false
    }
  }

  function ask(): Promise<T | undefined> {
    if (loaded.value !== undefined) {
      return Promise.resolve(loaded.value)
    }
    // `reading` is cleared after it is set, even when `load` throws at once instead of rejecting.
    reading ??= read().finally(() => {
      reading = undefined
    })
    return reading
  }

  if (getCurrentScope()) {
    onScopeDispose(() => clearTimeout(timer))
  }

  return {
    loaded,
    error,
    pending,
    slow,
    words: computed(() => loadWords(what, { error: error.value, pending: pending.value, slow: slow.value })),
    ask,
  }
}
