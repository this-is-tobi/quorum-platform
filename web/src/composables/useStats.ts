import type { Ref, ShallowRef } from 'vue'
import type { paths } from '~/types/api'
import { computed, shallowRef, watch } from 'vue'
import { useLoad } from '~/composables/useLoad'
import { useRefreshWhenStale } from '~/composables/useRefreshWhenStale'
import { api, ApiProblem } from '~/lib/api'
import { noFigures } from '~/lib/words/problems'

const projectPath = '/v1/projects/{project}'
const labelsPath = '/v1/projects/{project}/labels'
type OfProject = typeof projectPath | typeof labelsPath

/**
 * The reads a card makes (Decision 12): each is its own request, so that a card fails and loads alone. The
 * aggregates, a project's own answer, which holds the summary of its dashboard's tiles, and how far its labels are.
 */
export type StatsPath = '/v1/stats/summary' | '/v1/stats/open' | '/v1/stats/runs' | '/v1/stats/age' | '/v1/stats/judgement-time' | '/v1/stats/held' | '/v1/stats/proposals' | '/v1/attention' | OfProject

/** What a read takes, as the API's document declares it: a query, or for a project its slug; a read that takes none is read with `{}`. */
export type StatsQuery<P extends StatsPath> = P extends OfProject
  ? { project: string }
  : [NonNullable<paths[P]['get']['parameters']['query']>] extends [never] ? Record<string, never> : NonNullable<paths[P]['get']['parameters']['query']>

/** What an aggregate answers, as the API's document declares it. */
export type StatsAnswer<P extends StatsPath> = paths[P]['get']['responses'][200]['content']['application/json']

// The generated client types each path alone; a path that is a parameter of this one is typed by the two types above.
async function read<P extends StatsPath>(path: P, query: StatsQuery<P>): Promise<StatsAnswer<P>> {
  const params = path === projectPath || path === labelsPath ? { path: query } : { query }
  const { data } = await api.GET(path as never, { params } as never) as { data?: StatsAnswer<P> }
  if (data === undefined) {
    throw new Error(noFigures)
  }
  return data
}

/** A read as a component is handed it, where the page makes it once for several parts. */
export type StatsRead<P extends StatsPath> = ReturnType<typeof useStats<P>>

/**
 * One read, loaded on its own and again when its query changes, as a card's state (Decision 11): the
 * answer, whether it is pending, whether it has taken 300 ms (0.1.0's `useLoad`, which this reuses), and the
 * title of the problem that refused it. A new query forgets the old answer; a read again of the same one
 * (`reload`, or the tab coming back to figures more than 5 minutes old, by `useRefreshWhenStale`) keeps what is
 * shown until the new figures arrive, with no loading state and no toast.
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
  let readAt: number | undefined
  watch(load.data, (answer) => {
    data.value = answer ?? null
    readAt = answer === undefined ? undefined : Date.now()
  }, { flush: 'sync' })

  // The query is read as the text it is, so that a new object of the same words is no change.
  watch(() => JSON.stringify(query()), () => {
    load.data.value = undefined
    void load.reload()
  })

  useRefreshWhenStale(() => readAt, () => void load.reload(), () => load.pending.value)

  const error = computed(() => {
    const failure = load.error.value
    if (failure === undefined) {
      return undefined
    }
    return failure instanceof ApiProblem ? failure.title : failure instanceof Error ? failure.message : String(failure)
  })

  return { data, pending: load.pending, slow: load.slow, error, reload: load.reload }
}
