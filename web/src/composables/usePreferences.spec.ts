import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { contrasts, densities, themes, usePreferences } from './usePreferences'

type Listener = () => void

// The system's preferences, as matchMedia reports them, which a test turns.
function system() {
  const state = { dark: false, more: false }
  const listeners = new Map<string, Set<Listener>>()
  const matches = (query: string) => query.includes('prefers-color-scheme: dark')
    ? state.dark
    : query.includes('prefers-contrast: more') && state.more
  vi.stubGlobal('matchMedia', (query: string) => {
    const own = listeners.get(query) ?? new Set<Listener>()
    listeners.set(query, own)
    return {
      media: query,
      get matches() { return matches(query) },
      addEventListener: (_type: string, listener: Listener) => own.add(listener),
      removeEventListener: (_type: string, listener: Listener) => own.delete(listener),
    }
  })
  return {
    set(preference: 'dark' | 'more', on: boolean) {
      state[preference] = on
      listeners.forEach(own => own.forEach(listener => listener()))
    },
    get listening() { return [...listeners.values()].reduce((n, own) => n + own.size, 0) },
  }
}

const root = () => document.documentElement

beforeEach(() => {
  delete root().dataset.theme
  delete root().dataset.contrast
  delete root().dataset.density
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('usePreferences', () => {
  it('offers the choices of the display preferences', () => {
    expect([themes, contrasts, densities]).toEqual([['system', 'light', 'dark'], ['standard', 'more'], ['comfortable', 'compact']])
  })

  it('follows the system until a choice is made, then keeps it', () => {
    const media = system()
    const scope = effectScope()
    const { theme, contrast } = scope.run(() => usePreferences())!

    // The system leads: no attribute, so the stylesheet's own media queries decide.
    expect(theme.value).toBe('system')
    expect(root().dataset.theme).toBeUndefined()
    media.set('dark', true)
    expect(theme.value).toBe('system')
    expect(root().dataset.theme).toBeUndefined()
    expect(contrast.value).toBe('standard')
    media.set('more', true)
    expect(contrast.value).toBe('more')
    expect(root().dataset.contrast).toBeUndefined()

    theme.value = 'light'
    contrast.value = 'standard'
    media.set('dark', false)
    media.set('more', true)
    expect(root().dataset.theme).toBe('light')
    expect(root().dataset.contrast).toBe('standard')
    expect(localStorage.getItem('qp-theme')).toBe('light')
    expect(localStorage.getItem('qp-contrast')).toBe('standard')

    // A later visit finds the choice, whatever the system says now.
    scope.stop()
    media.set('dark', true)
    const again = effectScope().run(() => usePreferences())!
    expect(again.theme.value).toBe('light')
    expect(again.contrast.value).toBe('standard')
    expect(root().dataset.theme).toBe('light')

    // Back to the system lets it lead again, and forgets the choice.
    again.theme.value = 'system'
    expect(localStorage.getItem('qp-theme')).toBeNull()
    expect(root().dataset.theme).toBeUndefined()
  })

  it('sets data-theme and data-contrast on the root', () => {
    system()
    const { theme, contrast } = effectScope().run(() => usePreferences())!

    expect(root().dataset.theme).toBeUndefined()
    expect(root().dataset.contrast).toBeUndefined()

    theme.value = 'dark'
    contrast.value = 'more'

    expect(root().dataset.theme).toBe('dark')
    expect(root().dataset.contrast).toBe('more')
  })

  it('writes the compact density and removes it for the comfortable one', () => {
    system()
    const { density } = effectScope().run(() => usePreferences())!
    expect(density.value).toBe('comfortable')
    expect(root().dataset.density).toBeUndefined()

    density.value = 'compact'
    expect(localStorage.getItem('qp-density')).toBe('compact')
    expect(root().dataset.density).toBe('compact')

    density.value = 'comfortable'
    expect(localStorage.getItem('qp-density')).toBeNull()
    expect(root().dataset.density).toBeUndefined()
  })

  it('takes up the choices an earlier visit kept, and their attributes', () => {
    localStorage.setItem('qp-theme', 'dark')
    localStorage.setItem('qp-contrast', 'more')
    localStorage.setItem('qp-density', 'compact')
    system()

    const { theme, contrast, density } = effectScope().run(() => usePreferences())!

    expect([theme.value, contrast.value, density.value]).toEqual(['dark', 'more', 'compact'])
    expect([root().dataset.theme, root().dataset.contrast, root().dataset.density]).toEqual(['dark', 'more', 'compact'])
  })

  it('stops listening to the system when its scope ends, and ignores a stored value that is no choice', () => {
    localStorage.setItem('qp-theme', 'purple')
    localStorage.setItem('qp-contrast', 'loud')
    localStorage.setItem('qp-density', 'tight')
    const media = system()
    const scope = effectScope()

    const { theme, contrast, density } = scope.run(() => usePreferences())!

    expect(theme.value).toBe('system')
    expect(contrast.value).toBe('standard')
    expect(density.value).toBe('comfortable')
    expect(root().dataset.theme).toBeUndefined()
    expect(root().dataset.contrast).toBeUndefined()
    expect(root().dataset.density).toBeUndefined()
    expect(media.listening).toBe(1)
    scope.stop()
    expect(media.listening).toBe(0)
  })

  it('holds a choice for the page when the storage is blocked', () => {
    vi.stubGlobal('localStorage', {
      getItem: () => { throw new Error('blocked') },
      setItem: () => { throw new Error('blocked') },
      removeItem: () => { throw new Error('blocked') },
    })
    system()
    const { theme } = effectScope().run(() => usePreferences())!

    theme.value = 'dark'

    expect(theme.value).toBe('dark')
    expect(root().dataset.theme).toBe('dark')
  })
})
