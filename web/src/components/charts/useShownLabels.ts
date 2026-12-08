import type { MaybeElementRef } from '@vueuse/core'
import { useResizeObserver } from '@vueuse/core'
import { computed, ref } from 'vue'
import { shownLabels, shownNotes } from './scale'

/**
 * Which labels of an axis have room, from the width the plot is drawn at (measured by a resize observer, so a card
 * that grows or shrinks with its page, its sidebar or its grid thins them again) and not from a breakpoint. The notes
 * under the columns of a chart are drawn by the same room.
 */
export function useShownLabels(plot: MaybeElementRef, labels: () => readonly string[], notes: () => readonly (string | undefined)[] = () => []) {
  const width = ref(0)
  useResizeObserver(plot, ([entry]) => {
    width.value = entry?.contentRect.width ?? 0
  })
  return {
    labels: computed(() => shownLabels(labels(), width.value)),
    notes: computed(() => shownNotes(notes(), width.value)),
  }
}
