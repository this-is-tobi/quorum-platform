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

/** The densities of the tables' rows a person chooses from: the roomy one, or the tight one. */
export const densities = ['comfortable', 'compact'] as const

/** What a person chooses for the density of the tables' rows. */
export type Density = typeof densities[number]

const themeKey = 'qp-theme'
const contrastKey = 'qp-contrast'
const densityKey = 'qp-density'

// What is kept is a choice, so what is not one (`system`, `comfortable`) is never kept: it is the absence of one.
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

// An attribute of the root element, where the stylesheet reads the choice; none while there is no choice.
function apply(name: 'theme' | 'contrast' | 'density', value: string | null): void {
  const root = document.documentElement
  if (value === null) {
    delete root.dataset[name]
  } else {
    root.dataset[name] = value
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
 * The person's display choices, kept in this browser (`qp-theme`, `qp-contrast`, `qp-density`) and applied
 * to the root element as they change (`data-theme`, `data-contrast`, `data-density`), where the stylesheet
 * reads them. `index.html` applies the kept ones before the first paint; this applies what changes after.
 * A choice that is none, the system's theme or the comfortable density, leaves its attribute off: the
 * stylesheet follows `prefers-color-scheme`, and `prefers-contrast: more` while no contrast is chosen,
 * which `contrast` reports too. A stored value that is no choice is ignored.
 */
export function usePreferences(): { theme: Ref<Theme>, contrast: Ref<Contrast>, density: Ref<Density> } {
  const systemMore = preference('(prefers-contrast: more)')
  const chosenTheme = ref(recall<'light' | 'dark'>(themeKey, ['light', 'dark']))
  const chosenContrast = ref(recall<Contrast>(contrastKey, contrasts))
  const chosenDensity = ref(recall<'compact'>(densityKey, ['compact']))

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
  const density = computed<Density>({
    get: () => chosenDensity.value ?? 'comfortable',
    set(value) {
      chosenDensity.value = value === 'compact' ? value : null
      keep(densityKey, chosenDensity.value)
    },
  })

  watchEffect(() => {
    apply('theme', chosenTheme.value)
    apply('contrast', chosenContrast.value)
    apply('density', chosenDensity.value)
  }, { flush: 'sync' })

  return { theme, contrast, density }
}
