import { useEventListener } from '@vueuse/core'

/** How old what is shown may be when its tab comes back before it is read again: the focus refetch of TanStack Query and SWR, held to 5 minutes. */
export const staleAfter = 5 * 60 * 1000

/**
 * The one rule of revalidating on focus (RD34), for whatever a page shows that is read from the platform: when the
 * tab becomes visible and what is shown was read more than 5 minutes ago, `refresh` runs, and what is shown stays
 * until the new figures arrive. `readAt` is the time of the last read in ms, `undefined` while none was (nothing is
 * read again then, the first read is still its own), and `busy` says a read is under way, which is not asked again.
 */
export function useRefreshWhenStale(readAt: () => number | undefined, refresh: () => void, busy: () => boolean = () => false): void {
  useEventListener(document, 'visibilitychange', () => {
    const at = readAt()
    if (document.visibilityState === 'visible' && at !== undefined && !busy() && Date.now() - at > staleAfter) {
      refresh()
    }
  })
}
