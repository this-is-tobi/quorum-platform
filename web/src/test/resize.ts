import { vi } from 'vitest'

type Callback = (entries: { target: Element, contentRect: { width: number, height: number } }[]) => void

/**
 * Stands a resize observer in for the page's: happy-dom's never reports, so a spec says the width an element has and
 * every observer of it hears it, as a browser's would after layout.
 */
export function stubResizeObserver() {
  const observers = new Map<Callback, Set<Element>>()
  vi.stubGlobal('ResizeObserver', class {
    private readonly callback: Callback
    constructor(callback: Callback) {
      this.callback = callback
      observers.set(callback, new Set())
    }

    observe(target: Element) {
      observers.get(this.callback)?.add(target)
    }

    unobserve(target: Element) {
      observers.get(this.callback)?.delete(target)
    }

    disconnect() {
      observers.delete(this.callback)
    }
  })
  return {
    /** Every element an observer still watches. */
    observed: () => [...observers.values()].flatMap(targets => [...targets]),
    /** Tells every observer of the element that it is now this wide. */
    resize(target: Element, width: number) {
      for (const [callback, targets] of observers) {
        if (targets.has(target)) {
          callback([{ target, contentRect: { width, height: 0 } }])
        }
      }
    },
  }
}
