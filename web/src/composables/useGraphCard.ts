import type { StatsAnswer, StatsPath, StatsQuery } from '~/composables/useStats'
import { computed } from 'vue'
import { useCardState } from '~/composables/useCardState'
import { useStats } from '~/composables/useStats'

/**
 * What every graph's card reads (Decision 12): its aggregate through `useStats`, the list of figures it draws
 * (`rowsOf`, which is empty while the card has no answer), and the card's state and failure words from
 * `useCardState`. A card is empty when `empty` says so of its figures, by default when it has none.
 */
export function useGraphCard<P extends StatsPath, Row>(
  path: P,
  query: () => StatsQuery<P>,
  what: string,
  rowsOf: (answer: StatsAnswer<P>) => Row[],
  empty: (rows: Row[]) => boolean = rows => rows.length === 0,
) {
  const stats = useStats(path, query)
  const rows = computed(() => stats.data.value === null ? [] : rowsOf(stats.data.value))
  const { state, failure } = useCardState(stats, what, () => empty(rows.value))
  return { stats, rows, state, failure }
}
