import type { Ref } from 'vue'
import { computed } from 'vue'
import { loadWords } from '~/composables/useLoad'

/**
 * The state a chart's card is in (Decision 21), from the aggregate it reads: failed when the read was refused,
 * loading while it has no figures, empty when it has figures that hold nothing to draw, ready otherwise. The
 * figures a read again replaced stay shown while it is read, so a card is never loading for a read it already
 * has the figures of. `failure` is the card's words of why it failed, `<What> did not load: <title> Reload to try again.`
 */
export function useCardState(stats: { data: Readonly<Ref<unknown>>, error: Readonly<Ref<string | undefined>> }, what: string, empty: () => boolean) {
  const state = computed<'loading' | 'error' | 'empty' | 'ready'>(() => {
    if (stats.error.value !== undefined) {
      return 'error'
    }
    if (stats.data.value === null) {
      return 'loading'
    }
    return empty() ? 'empty' : 'ready'
  })
  const failure = computed(() => stats.error.value === undefined ? undefined : loadWords(what, { error: stats.error.value, pending: false, slow: false }))
  return { state, failure }
}
