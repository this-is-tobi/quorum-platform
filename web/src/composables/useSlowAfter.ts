import type { Ref } from 'vue'
import { getCurrentScope, onScopeDispose, ref, watch } from 'vue'
import { slowAfter } from '~/composables/useLoad'

/**
 * Whether a card that is loading has taken 300 ms (`slowAfter`, 0.1.0's), so that a fast load never flashes a
 * skeleton: false until the card has loaded for that long, and false again the moment it does not load.
 */
export function useSlowAfter(loading: () => boolean): Ref<boolean> {
  const slow = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  watch(loading, (now) => {
    clearTimeout(timer)
    slow.value = false
    if (now) {
      timer = setTimeout(() => {
        slow.value = true
      }, slowAfter)
    }
  }, { immediate: true })
  if (getCurrentScope()) {
    onScopeDispose(() => clearTimeout(timer))
  }
  return slow
}
