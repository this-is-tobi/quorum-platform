import type { Ref, ShallowRef } from 'vue'
import type { paths } from '~/types/api'
import { useEventListener } from '@vueuse/core'
import { computed, shallowRef, watch } from 'vue'
import { useLoad } from '~/composables/useLoad'
import { api, ApiProblem } from '~/lib/api'

/** The aggregates a card reads (Decision 12): each is its own request, so that a card fails and loads alone. */
export type StatsPath = '/v1/stats/summary' | '/v1/stats/open' | '/v1/stats/runs' | '/v1/stats/age' | '/v1/stats/judgement-time' | '/v1/stats/held' | '/v1/attention'

/** What an aggregate takes in its query, as the API's document declares it. */
export type StatsQuery<P extends StatsPath> = NonNullable<paths[P]['get']['parameters']['query']>

/** What an aggregate answers, as the API's document declares it. */
export type StatsAnswer<P extends StatsPath> = paths[P]['get']['responses'][200]['content']['application/json']

/** How old the figures of a card may be when its tab comes back before they are read again: the focus refetch of TanStack Query and SWR, held to 5 minutes. */
const staleAfter = 5 * 60 * 1000

// The generated client types each path alone; a path that is a parameter of this one is typed by the two types above.
async function read<P extends StatsPath>(path: P, query: StatsQuery<P>): Promise<StatsAnswer<P>> {
  const { data } = await api.GET(path as never, { params: { query } } as never) as { data?: StatsAnswer<P> }
  if (data === undefined) {
    throw new Error('the platform answered the figures with nothing')
  }
  return data
}

/**
 * One aggregate, loaded on its own and again when its query changes, as a card's state (Decision 11): the
 * answer, whether it is pending, whether it has taken 300 ms (0.1.0's `useLoad`, which this reuses), and the
 * title of the problem that refused it. A new query forgets the old answer; a read again of the same one
 * (`reload`, or the tab coming back to figures more than 5 minutes old) keeps what is shown until the new
 * figures arrive, with no loading state and no toast.
 */
export function useStats<P extends StatsPath>(path: P, query: () => StatsQuery<P>): {
  data: ShallowRef<StatsAnswer<P> | null>
  pending: Ref<boolean>
  slow: Ref<boolean>
  error: Ref<string | undefined>
  reload: () => Promise<void>
} {
  const load = useLoad(path, () => read(path, query()))

  const data = shallowRef<StatsAnswer<P> | null>(null)
  watch(load.data, (answer) => {
    data.value = answer ?? null
  }, { flush: 'sync' })

  // The query is read as the text it is, so that a new object of the same words is no change.
  watch(() => JSON.stringify(query()), () => {
    load.data.value = undefined
    void load.reload()
  })

  useEventListener(document, 'visibilitychange', () => {
    const asOf = (data.value as { asOf: string } | null)?.asOf
    if (document.visibilityState === 'visible' && asOf !== undefined && !load.pending.value && Date.now() - Date.parse(asOf) > staleAfter) {
      void load.reload()
    }
  })

  const error = computed(() => {
    const failure = load.error.value
    if (failure === undefined) {
      return undefined
    }
    return failure instanceof ApiProblem ? failure.title : failure instanceof Error ? failure.message : String(failure)
  })

  return { data, pending: load.pending, slow: load.slow, error, reload: load.reload }
}
