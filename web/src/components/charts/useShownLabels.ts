import type { MaybeElementRef } from '@vueuse/core'
import { useResizeObserver } from '@vueuse/core'
import { computed, ref } from 'vue'
import { textScale } from '~/lib/rem'
import { shownLabels, shownNotes } from './scale'

/**
 * Which labels of an axis have room, from the width the plot is drawn at (measured by a resize observer, so a card
 * that grows or shrinks with its page or its grid thins them again) and not from a breakpoint. The notes
 * under the columns of a chart are drawn by the same room. Labels written in HTML are in rem, so their room grows with the
 * reader's own text size (`textInRem`), which the page's layout follows: a change of it resizes the plot. An svg's figures
 * are in pixels.
 */
export function useShownLabels(plot: MaybeElementRef, labels: () => readonly string[], notes: () => readonly (string | undefined)[] = () => [], textInRem = false) {
  const width = ref(0)
  const scale = ref(1)
  useResizeObserver(plot, ([entry]) => {
    width.value = entry?.contentRect.width ?? 0
    scale.value = textInRem ? textScale() : 1
  })
  return {
    labels: computed(() => shownLabels(labels(), width.value, scale.value)),
    notes: computed(() => shownNotes(notes(), width.value, scale.value)),
  }
}
