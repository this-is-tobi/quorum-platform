import type { Router } from 'vue-router'
import { readonly, shallowRef } from 'vue'

/** A page whose code did not load, twice in a row: where it was going, and the layout that frames it. */
interface PageFailure {
  address: string
  layout: 'app' | 'bare'
}

const markerKey = 'qp-page-retry'

// The address whose code was already asked for again in this tab: the memory that keeps the second failure from
// looping. The tab's own storage lasts as long as the tab, so a reload of the page keeps it.
function retriedAddress(): string | null {
  try {
    return sessionStorage.getItem(markerKey)
  } catch {
    // Storage can be blocked: nothing is remembered, and `markRetried` says so.
    return null
  }
}

// Whether the address is now remembered: a tab that cannot remember would ask again for ever.
function markRetried(address: string | null): boolean {
  try {
    if (address === null) {
      sessionStorage.removeItem(markerKey)
    } else {
      sessionStorage.setItem(markerKey, address)
    }
    return true
  } catch {
    return false
  }
}

const failure = shallowRef<PageFailure | null>(null)

// The address as a URL of this origin's reading, or none when it is not one the browser can parse.
function ownUrl(address: string): URL | null {
  try {
    const url = new URL(address, location.origin)
    return url.origin === location.origin ? url : null
  } catch {
    return null
  }
}

/**
 * Whether an address stays on this origin once the browser reads it: a path the router built from a typed URL can
 * be `//host/x`, which a browser reads as another site's, or `//[`, which it cannot read at all. Both are not own.
 */
export function isOwnAddress(address: string): boolean {
  return ownUrl(address) !== null
}

/**
 * Loads an address afresh, as Vite advises, with `location.assign`, and only an address of this origin: any other,
 * one that does not parse included, is left alone. Says whether it loaded one.
 */
export function loadAfresh(address: string): boolean {
  const url = ownUrl(address)
  if (url === null) {
    return false
  }
  location.assign(url.href)
  return true
}

/**
 * Whether the browser could not import a page's code, as it cannot after a deploy has replaced the files a tab
 * left open still names. Each engine words it its own way, and none gives the error a code.
 */
export function isFailedImport(error: unknown): boolean {
  return error instanceof TypeError && /dynamically imported module|importing a module script failed/i.test(error.message)
}

/**
 * Keeps a page that did not load from drawing nothing, and from looping. A failed import of a page's code asks
 * for the address afresh, once, with `reload`, which is `location.assign` as Vite advises; the same address
 * failing again in the same tab, a tab whose storage cannot remember the first, or an address that is not this
 * origin's, is the shell's to say, with `usePageFailure`. Any other error is the router's
 * to report, as it would without a handler. A page that loads, whichever it is, clears the memory and the words.
 */
export function watchPageLoads(router: Router, reload: (address: string) => void = loadAfresh): void {
  router.onError((error, to) => {
    if (!isFailedImport(error)) {
      console.error(error)
      return
    }
    // A second failure of the address, a tab that cannot remember the first, or an address that leaves the origin is
    // the shell's to say: no loop, and no navigation off the site.
    if (!isOwnAddress(to.fullPath) || retriedAddress() === to.fullPath || !markRetried(to.fullPath)) {
      failure.value = { address: to.fullPath, layout: to.meta.layout ?? 'app' }
      return
    }
    reload(to.fullPath)
  })
  router.afterEach((_to, _from, problem) => {
    if (problem === undefined) {
      // Any page that loads clears the memory, not only the address that failed: a person who went elsewhere and came
      // back asks for its code afresh again, once.
      failure.value = null
      markRetried(null)
    }
  })
}

/** The page that did not load twice in a row, for the app to say in the page's place; `null` while none. */
export function usePageFailure() {
  return {
    failure: readonly(failure),
    /** Forgets the failure and the memory of the address asked for again, for a test. */
    reset() {
      failure.value = null
      markRetried(null)
    },
  }
}
