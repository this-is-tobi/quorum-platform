import type { MaybeComputedElementRef } from '@vueuse/core'
import type { Ref } from 'vue'
import type { Point } from '~/lib/wires'
import { useMediaQuery, useResizeObserver } from '@vueuse/core'
import { onMounted, onUpdated, shallowRef, watch } from 'vue'
import { busLimit, busPath, wirePath } from '~/lib/wires'

/** One wire: its path, and the point on the line it leaves from, where the page draws a ring. */
export interface Wire { d: string, end: Point }

// The ring's radius, what a wire stops short of its mark, and how far down the claim a wire leaves when no line is cited.
const ring = 6
const short = 4
const inClaim = 16

/**
 * What `draw` says of the desk's own boxes, and of nothing while there is no desk. It is drawn again when the desk or either
 * side of it changes its size, when the component that asks is drawn again, and when the window crosses 940px.
 */
function useMeasured<Drawing>(desk: Ref<HTMLElement | null>, wide: Ref<boolean>, draw: () => Drawing): Ref<Drawing> {
  const drawn = shallowRef(draw())
  const watched = shallowRef<Element[]>([])

  // Set only when the drawing moved, so that the component it redraws measures once more and stops there.
  function measure() {
    const next = draw()
    if (JSON.stringify(next) !== JSON.stringify(drawn.value)) {
      drawn.value = next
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

  return drawn
}

/**
 * The wires from a line of a finding's code to the marks of the votes beside it, in the desk's own coordinates: one for each
 * element `to` gives, from the right edge of the sheet that holds the element `from` gives (`[data-sheet]`), at the middle of a
 * cited row (`aria-current="location"`) and near the top of anything else. There is nothing under 940px, where the panel is
 * under the code.
 */
export function useWires(desk: Ref<HTMLElement | null>, from: () => Element | null, to: () => Element[]): Ref<Wire[]> {
  const wide = useMediaQuery('(min-width: 58.75rem)')
  return useMeasured(desk, wide, (): Wire[] => {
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
  })
}

/** A team's wires: their paths, and the points the page draws a ring on. */
export interface Bus { paths: string[], rings: Point[] }

/**
 * A team's wires (`busPath`), in the desk's own coordinates: from the right edge of the sheet of the people, at the middle of
 * each row `from` gives, to the left edge of the sheet of the projects, at the middle of each row `to` gives. There is
 * nothing under 940px, where one sheet is under the other, nor for more than `busLimit` of either.
 */
export function useBus(desk: Ref<HTMLElement | null>, from: () => Element[], to: () => Element[]): Ref<Bus> {
  const wide = useMediaQuery('(min-width: 58.75rem)')
  return useMeasured(desk, wide, (): Bus => {
    const root = wide.value ? desk.value : null
    const [people, projects] = root === null ? [[], []] : [from(), to()]
    if (root === null || people.length === 0 || projects.length === 0 || people.length > busLimit || projects.length > busLimit) {
      return { paths: [], rings: [] }
    }
    const box = root.getBoundingClientRect()
    const middle = (row: Element, side: 'left' | 'right'): Point => {
      const at = row.getBoundingClientRect()
      return { x: (row.closest('[data-sheet]') ?? row).getBoundingClientRect()[side] - box.left, y: at.top - box.top + at.height / 2 }
    }
    const [left, right] = [people.map(row => middle(row, 'right')), projects.map(row => middle(row, 'left'))]
    return { paths: busPath(left, right), rings: [...left, ...right] }
  })
}
