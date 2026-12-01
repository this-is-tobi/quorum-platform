import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { useTheme } from './useTheme'

type Listener = () => void

// The system's two preferences, as matchMedia reports them, which a test turns.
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
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useTheme', () => {
  it('follows the system until a choice is made, then keeps it', () => {
    const media = system()
    const scope = effectScope()
    const { theme, contrast } = scope.run(() => useTheme())!

    expect(theme.value).toBe('system')
    expect(root().dataset.theme).toBe('light')
    media.set('dark', true)
    expect(theme.value).toBe('system')
    expect(root().dataset.theme).toBe('dark')
    expect(contrast.value).toBe('standard')
    media.set('more', true)
    expect(contrast.value).toBe('more')
    expect(root().dataset.contrast).toBe('more')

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
    const again = effectScope().run(() => useTheme())!
    expect(again.theme.value).toBe('light')
    expect(again.contrast.value).toBe('standard')
    expect(root().dataset.theme).toBe('light')

    // Back to the system lets it lead again, and forgets the choice.
    again.theme.value = 'system'
    expect(localStorage.getItem('qp-theme')).toBeNull()
    expect(root().dataset.theme).toBe('dark')
  })

  it('sets data-theme and data-contrast on the root', () => {
    system()
    const { theme, contrast } = effectScope().run(() => useTheme())!

    expect(root().dataset.theme).toBe('light')
    expect(root().dataset.contrast).toBe('standard')

    theme.value = 'dark'
    contrast.value = 'more'

    expect(root().dataset.theme).toBe('dark')
    expect(root().dataset.contrast).toBe('more')
  })

  it('stops listening to the system when its scope ends, and ignores a stored value that is no choice', () => {
    localStorage.setItem('qp-theme', 'purple')
    localStorage.setItem('qp-contrast', 'loud')
    const media = system()
    const scope = effectScope()

    const { theme, contrast } = scope.run(() => useTheme())!

    expect(theme.value).toBe('system')
    expect(contrast.value).toBe('standard')
    expect(media.listening).toBe(2)
    scope.stop()
    expect(media.listening).toBe(0)
  })
})
