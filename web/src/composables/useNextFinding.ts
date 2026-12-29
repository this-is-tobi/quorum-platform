import type { ComputedRef } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { computed, watch } from 'vue'
import { useLoad } from '~/composables/useLoad'
import { useRefreshWhenStale } from '~/composables/useRefreshWhenStale'
import { api } from '~/lib/api'
import { defaultQ } from '~/lib/filters'

/**
 * The most confident undecided finding of a project, for `Judge the next one`; none when nothing waits. Its address
 * always says `sort=level`. While the read that would name it is refused, the address is the list of findings by
 * confidence, which that one heads, so that the way to judge is not lost with it. It is read again as the counts
 * beside it are, so that the two agree; `loading` says that no read has answered yet.
 */
export function useNextFinding(project: () => string): { to: ComputedRef<RouteLocationRaw | undefined>, loading: ComputedRef<boolean> } {
  let readAt: number | undefined
  const load = useLoad('the next finding', async () => {
    const asked = project()
    const { data } = await api.GET('/v1/projects/{project}/findings', { params: { path: { project: asked }, query: { q: defaultQ, sort: 'level', limit: 1 } } })
    readAt = Date.now()
    return { project: asked, finding: data?.rows[0]?.number }
  })
  useRefreshWhenStale(() => readAt, () => void load.reload(), () => load.pending.value)

  watch(project, () => {
    readAt = undefined
    load.data.value = undefined
    void load.reload()
  })

  const to = computed<RouteLocationRaw | undefined>(() => {
    if (load.error.value !== undefined) {
      return { name: 'queue', params: { project: project() }, query: { sort: 'level' } }
    }
    const next = load.data.value
    return next?.finding === undefined ? undefined : { name: 'finding', params: { project: next.project, finding: next.finding }, query: { sort: 'level' } }
  })

  const loading = computed(() => load.data.value === undefined && load.error.value === undefined)

  return { to, loading }
}
