import { createSharedComposable, useNow as useClock } from '@vueuse/core'

/** How often the time a page counts from moves on: a minute, the finest a relative time says. */
export const nowEvery = 60_000

/**
 * The present, moved on every minute and shared by every page and component that counts from it, so that `2m ago`
 * moves on without a read and no component keeps a timer of its own: one interval runs while any of them is
 * mounted, and none after the last one is.
 */
export const useNow = createSharedComposable(() => useClock({ interval: nowEvery }))
