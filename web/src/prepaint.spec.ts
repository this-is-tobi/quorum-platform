import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, describe, expect, it, vi } from 'vitest'

// The script `index.html` holds first in its head: it runs before the first paint, so a person who chose
// dark never sees the page light. It is the one script of the page that is not a module.
const html = readFileSync(join(import.meta.dirname, '../index.html'), 'utf8')
const opening = html.indexOf('<script')
const script = html.slice(html.indexOf('>', opening) + 1, html.indexOf('</script>', opening))

const root = () => document.documentElement
function attributes() {
  return {
    theme: root().dataset.theme,
    contrast: root().dataset.contrast,
    density: root().dataset.density,
    sidebar: root().dataset.sidebar,
  }
}

function run(): void {
  // eslint-disable-next-line no-new-func -- the page's own script, run as the browser runs it
  new Function(script)()
}

afterEach(() => {
  for (const name of ['theme', 'contrast', 'density', 'sidebar']) {
    delete root().dataset[name]
  }
  vi.unstubAllGlobals()
})

describe('the script before the first paint', () => {
  it('is the first script of the head, a classic one that waits for no module', () => {
    expect(opening).toBeGreaterThan(html.indexOf('<head>'))
    expect(html.slice(html.indexOf('<head>'), opening)).not.toContain('<link')
    expect(html.slice(opening, html.indexOf('>', opening))).not.toContain('type=')
    expect(script).toContain('qp-')
  })

  it('sets what the person chose on the root, and not the sidebar, which the kit\'s provider reads when it starts', () => {
    localStorage.setItem('qp-theme', 'dark')
    localStorage.setItem('qp-contrast', 'more')
    localStorage.setItem('qp-density', 'compact')
    localStorage.setItem('qp-sidebar', 'collapsed')

    run()

    expect(attributes()).toEqual({ theme: 'dark', contrast: 'more', density: 'compact', sidebar: undefined })
  })

  it('sets the other values the app writes', () => {
    localStorage.setItem('qp-theme', 'light')
    localStorage.setItem('qp-contrast', 'standard')

    run()

    expect(attributes()).toEqual({ theme: 'light', contrast: 'standard', density: undefined, sidebar: undefined })
  })

  it('sets nothing while nothing is chosen, the system leading', () => {
    run()

    expect(attributes()).toEqual({ theme: undefined, contrast: undefined, density: undefined, sidebar: undefined })
  })

  it('sets nothing, and does not throw, while the storage refuses', () => {
    vi.stubGlobal('localStorage', { getItem: () => { throw new Error('blocked') } })

    expect(run).not.toThrow()
    expect(attributes()).toEqual({ theme: undefined, contrast: undefined, density: undefined, sidebar: undefined })
  })

  it.each([
    ['qp-theme', '<img>'],
    ['qp-theme', 'system'],
    ['qp-contrast', 'loud'],
    ['qp-density', 'comfortable'],
  ])('writes only the known values: %s as %s sets nothing', (key, value) => {
    localStorage.setItem(key, value)

    run()

    expect(attributes()).toEqual({ theme: undefined, contrast: undefined, density: undefined, sidebar: undefined })
  })
})
