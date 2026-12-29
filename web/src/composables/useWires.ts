import type { MaybeComputedElementRef } from '@vueuse/core'
import type { Ref } from 'vue'
import type { Point } from '~/lib/wires'
import { useMediaQuery, useResizeObserver } from '@vueuse/core'
import { onMounted, onUpdated, shallowRef, watch } from 'vue'
import { wirePath } from '~/lib/wires'

/** One wire: its path, and the point on the line it leaves from, where the page draws a ring. */
export interface Wire { d: string, end: Point }

// The ring's radius, what a wire stops short of its mark, and how far down the claim a wire leaves when no line is cited.
const ring = 6
const short = 4
const inClaim = 16

/**
 * The wires from a line of a finding's code to the marks of the votes beside it, in the desk's own coordinates: one for each
 * element `to` gives, from the right edge of the sheet that holds the element `from` gives (`[data-sheet]`), at the middle of a
 * cited row (`aria-current="location"`) and near the top of anything else. It measures again when the desk or either side of it
 * changes its size, and when the component that asks is drawn again; there is nothing under 940px, where the panel is under the code.
 */
export function useWires(desk: Ref<HTMLElement | null>, from: () => Element | null, to: () => Element[]): Ref<Wire[]> {
  const wires = shallowRef<Wire[]>([])
  const wide = useMediaQuery('(min-width: 940px)')
  const watched = shallowRef<Element[]>([])

  function draw(): Wire[] {
    const line = wide.value ? from() : null
    if (desk.value === null || line === null) {
      return []
    }
    const box = desk.value.getBoundingClientRect()
    const at = line.getBoundingClientRect()
    const edge = (line.closest('[data-sheet]') ?? line).getBoundingClientRect().right
    const end = { x: edge - box.left, y: at.top - box.top + (line.getAttribute('aria-current') === 'location' ? at.height / 2 : inClaim) }
    return to().map((mark) => {
      const seat = mark.getBoundingClientRect()
      return { d: wirePath({ x: end.x + ring, y: end.y }, { x: seat.left - box.left - short, y: seat.top - box.top + seat.height / 2 }), end }
    })
  }

  // Set only when a path moved, so that the component the wires redraw measures once more and stops there.
  function measure() {
    const next = draw()
    if (next.length !== wires.value.length || next.some((wire, at) => wire.d !== wires.value[at]!.d)) {
      wires.value = next
    }
  }

  // The desk and what stands in it: either side may grow without the other, or the desk, moving a mark.
  function follow() {
    const now = desk.value === null ? [] : [desk.value, ...desk.value.children]
    if (now.length !== watched.value.length || now.some((element, at) => element !== watched.value[at])) {
      watched.value = now
    }
    measure()
  }

  // VueUse reads a ref of elements as it reads a list of refs, which is all its type names.
  useResizeObserver(watched as unknown as MaybeComputedElementRef, measure)
  onMounted(follow)
  onUpdated(follow)
  watch([desk, wide], follow, { flush: 'post' })

  return wires
}
