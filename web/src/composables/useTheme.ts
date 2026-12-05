import type { Ref } from 'vue'
import { computed, getCurrentScope, onScopeDispose, ref, watchEffect } from 'vue'

/** The themes a person chooses from: the system's own, or one of the two. */
export const themes = ['system', 'light', 'dark'] as const

/** What a person chooses for the theme: the system's own, or one of the two. */
export type Theme = typeof themes[number]

/** The contrasts a person chooses from: the usual, or more. */
export const contrasts = ['standard', 'more'] as const

/** What a person chooses for the contrast: the usual, or more. */
export type Contrast = typeof contrasts[number]

const themeKey = 'qp-theme'
const contrastKey = 'qp-contrast'

// What is kept is a choice, so `system` is never kept: it is the absence of one.
function recall<T extends string>(key: string, choices: readonly T[]): T | null {
  try {
    const kept = localStorage.getItem(key)
    return choices.find(choice => choice === kept) ?? null
  } catch {
    // Storage can be blocked, as in a private window: the choice lasts as long as the page.
    return null
  }
}

function keep(key: string, value: string | null): void {
  try {
    if (value === null) {
      localStorage.removeItem(key)
    } else {
      localStorage.setItem(key, value)
    }
  } catch {
    // As above.
  }
}

function preference(query: string): Ref<boolean> {
  const media = window.matchMedia(query)
  const matches = ref(media.matches)
  const update = () => {
    matches.value = media.matches
  }
  media.addEventListener('change', update)
  if (getCurrentScope()) {
    onScopeDispose(() => media.removeEventListener('change', update))
  }
  return matches
}

/**
 * The theme and the contrast (Decision 32), set on the root element as
 * `data-theme` and `data-contrast`, where the stylesheet reads them. Until a
 * person chooses, each follows the system's preference, `prefers-color-scheme`
 * and `prefers-contrast: more`; a choice is kept in `localStorage` and then wins.
 * Choosing `system` for the theme gives the lead back to the system.
 */
export function useTheme(): { theme: Ref<Theme>, contrast: Ref<Contrast> } {
  const systemDark = preference('(prefers-color-scheme: dark)')
  const systemMore = preference('(prefers-contrast: more)')
  const chosenTheme = ref(recall<'light' | 'dark'>(themeKey, ['light', 'dark']))
  const chosenContrast = ref(recall<Contrast>(contrastKey, ['standard', 'more']))

  const theme = computed<Theme>({
    get: () => chosenTheme.value ?? 'system',
    set(value) {
      chosenTheme.value = value === 'system' ? null : value
      keep(themeKey, chosenTheme.value)
    },
  })
  const contrast = computed<Contrast>({
    get: () => chosenContrast.value ?? (systemMore.value ? 'more' : 'standard'),
    set(value) {
      chosenContrast.value = value
      keep(contrastKey, value)
    },
  })

  watchEffect(() => {
    const root = document.documentElement
    root.dataset.theme = chosenTheme.value ?? (systemDark.value ? 'dark' : 'light')
    root.dataset.contrast = contrast.value
  }, { flush: 'sync' })

  return { theme, contrast }
}
