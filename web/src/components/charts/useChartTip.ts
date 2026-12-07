import type { Tip } from './types'
import { onScopeDispose, ref, shallowRef } from 'vue'

/** How long a tip outlives the pointer that left its mark: time enough to reach the tip itself (WCAG 1.4.13, hoverable). */
export const tipGrace = 150

// Half the widest a tip is (18 rem), so a tip centred on the pointer stays inside the window.
const halfWidth = 152

const finite = (n: number | undefined) => Number.isFinite(n) ? n as number : 0

/**
 * The tooltip of one chart: the tip showing, where, and the rules that keep it up while the pointer is over the
 * mark that raised it or over the tip, and drop it a moment after both are left. Nothing measures the DOM: the
 * pointer's own coordinates place it.
 */
export function useChartTip() {
  const tip = shallowRef<Tip | null>(null)
  const x = ref(0)
  const y = ref(0)
  let timer: ReturnType<typeof setTimeout> | undefined

  /** Shows a tip at the pointer, and keeps what was showing from being dropped. */
  function show(event: PointerEvent, next: Tip) {
    clearTimeout(timer)
    tip.value = next
    x.value = Math.min(Math.max(finite(event.clientX), halfWidth), Math.max(halfWidth, globalThis.innerWidth - halfWidth))
    y.value = finite(event.clientY)
  }

  /** The pointer left a mark or the tip: drops the tip after the grace, unless the pointer is back by then. */
  function leave() {
    clearTimeout(timer)
    timer = setTimeout(() => {
      tip.value = null
    }, tipGrace)
  }

  /** The pointer is over the tip itself: keeps it. */
  function hold() {
    clearTimeout(timer)
  }

  /** Drops the tip at once (Escape). */
  function dismiss() {
    clearTimeout(timer)
    tip.value = null
  }

  onScopeDispose(() => clearTimeout(timer))

  return { tip, x, y, show, leave, hold, dismiss }
}
