import type { RouteLocationRaw, Router } from 'vue-router'
import type { components } from '~/types/api'

/** The queue a count opens: the filter line in the queue's language, the project it is of and the order. */
export type QueueFilter = components['schemas']['QueueFilter']

/**
 * The queue a count opens (W6): the project's own, or the one across projects once its route exists. A count
 * that no filter lists exactly has none, and so has a filter across projects while that route is not there:
 * both are drawn as text, never as a link that leads nowhere. The platform wrote the filter, and the app
 * never builds one.
 */
export function filterLink(filter: QueueFilter | undefined, router: Router): RouteLocationRaw | undefined {
  if (filter === undefined) {
    return undefined
  }
  const query = filter.sort === undefined ? { q: filter.q } : { q: filter.q, sort: filter.sort }
  if (filter.project !== undefined) {
    return { name: 'queue', params: { project: filter.project }, query }
  }
  return router.hasRoute('findings') ? { name: 'findings', query } : undefined
}
