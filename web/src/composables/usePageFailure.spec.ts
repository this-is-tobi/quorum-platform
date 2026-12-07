import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { isFailedImport, isOwnAddress, loadAfresh, usePageFailure, watchPageLoads } from './usePageFailure'

const page = { render: () => null }
const failedImport = () => Promise.reject(new TypeError('Failed to fetch dynamically imported module: https://example.com/assets/RunsPage-1a2b3c.js'))

function routerOf(load: () => Promise<unknown>) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page, meta: { layout: 'app', crumbs: () => [] } },
      { path: '/projects/:project/runs', component: load as () => Promise<never>, meta: { layout: 'app', crumbs: () => [] } },
      { path: '/sign-in', component: load as () => Promise<never>, meta: { public: true, layout: 'bare', crumbs: () => [] } },
      { path: '/:path(.*)*', component: load as () => Promise<never>, meta: { layout: 'app', crumbs: () => [] } },
    ],
  })
  const reload = vi.fn<(address: string) => void>()
  watchPageLoads(router, reload)
  return { router, reload }
}

beforeEach(() => {
  usePageFailure().reset()
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('isFailedImport', () => {
  it.each([
    'Failed to fetch dynamically imported module: https://example.com/assets/RunsPage-1a2b3c.js',
    'error loading dynamically imported module: https://example.com/assets/RunsPage-1a2b3c.js',
    'Importing a module script failed.',
  ])('knows the words a browser gives a page it could not import: %s', (message) => {
    expect(isFailedImport(new TypeError(message))).toBe(true)
  })

  it('knows nothing else for one: another TypeError, another error, a value that is no error', () => {
    expect(isFailedImport(new TypeError('Cannot read properties of undefined'))).toBe(false)
    expect(isFailedImport(new Error('Failed to fetch dynamically imported module'))).toBe(false)
    expect(isFailedImport('Failed to fetch dynamically imported module')).toBe(false)
    expect(isFailedImport(undefined)).toBe(false)
  })
})

describe('isOwnAddress and loadAfresh', () => {
  it('know an address of this origin from one that leaves it, which a path of two slashes does', () => {
    expect(isOwnAddress('/projects/acme/runs?q=a#top')).toBe(true)
    expect(isOwnAddress('//evil.example.com/x')).toBe(false)
    expect(isOwnAddress('https://evil.example.com/x')).toBe(false)
    expect(isOwnAddress('//[')).toBe(false)
  })

  it('assign only an address of this origin', () => {
    const assign = vi.spyOn(window.location, 'assign').mockImplementation(() => undefined)

    expect(loadAfresh('//evil.example.com/x')).toBe(false)
    expect(loadAfresh('//[')).toBe(false)
    expect(assign).not.toHaveBeenCalled()

    expect(loadAfresh('/projects/acme/runs?q=a')).toBe(true)
    expect(assign).toHaveBeenCalledExactlyOnceWith(`${location.origin}/projects/acme/runs?q=a`)
  })
})

describe('watchPageLoads', () => {
  it('never loads an address the browser cannot parse: it says the page did not load, and remembers nothing', async () => {
    const { router, reload } = routerOf(failedImport)

    await router.push('//[').catch(() => undefined)

    expect(reload).not.toHaveBeenCalled()
    expect(usePageFailure().failure.value).toEqual({ address: '//[', layout: 'app' })
    expect(sessionStorage.getItem('qp-page-retry')).toBeNull()
  })

  it('never loads an address that leaves the origin: it says the page did not load, and remembers nothing', async () => {
    const { router, reload } = routerOf(failedImport)

    await router.push('//evil.example.com/x').catch(() => undefined)

    expect(reload).not.toHaveBeenCalled()
    expect(usePageFailure().failure.value).toEqual({ address: '//evil.example.com/x', layout: 'app' })
    expect(sessionStorage.getItem('qp-page-retry')).toBeNull()
  })

  it('loads the address afresh the first time its page fails to import, and says nothing yet', async () => {
    const { router, reload } = routerOf(failedImport)

    await router.push('/projects/acme/runs?q=a').catch(() => undefined)

    expect(reload).toHaveBeenCalledExactlyOnceWith('/projects/acme/runs?q=a')
    expect(usePageFailure().failure.value).toBeNull()
    expect(sessionStorage.getItem('qp-page-retry')).toBe('/projects/acme/runs?q=a')
  })

  it('says the page did not load, in the layout of the page it was going to, when the same address fails again', async () => {
    const { router, reload } = routerOf(failedImport)
    sessionStorage.setItem('qp-page-retry', '/projects/acme/runs')

    await router.push('/projects/acme/runs').catch(() => undefined)

    expect(reload).not.toHaveBeenCalled()
    expect(usePageFailure().failure.value).toEqual({ address: '/projects/acme/runs', layout: 'app' })

    await router.push('/sign-in').catch(() => undefined)
    // Another address is a first failure of its own.
    expect(reload).toHaveBeenCalledExactlyOnceWith('/sign-in')
  })

  it('names the bare layout for a bare page', async () => {
    const { router } = routerOf(failedImport)
    sessionStorage.setItem('qp-page-retry', '/sign-in')

    await router.push('/sign-in').catch(() => undefined)

    expect(usePageFailure().failure.value).toEqual({ address: '/sign-in', layout: 'bare' })
  })

  it('does not swallow an error that is not a failed import: it is reported as it would be, and nothing is loaded again', async () => {
    const error = new Error('The page broke while it loaded.')
    const report = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const { router, reload } = routerOf(() => Promise.reject(error))

    await expect(router.push('/projects/acme/runs')).rejects.toBe(error)

    expect(report).toHaveBeenCalledExactlyOnceWith(error)
    expect(reload).not.toHaveBeenCalled()
    expect(usePageFailure().failure.value).toBeNull()
    expect(sessionStorage.getItem('qp-page-retry')).toBeNull()
  })

  it('forgets the failure and the memory once a page loads', async () => {
    let works = false
    const { router } = routerOf(() => works ? Promise.resolve(page) : failedImport())
    sessionStorage.setItem('qp-page-retry', '/projects/acme/runs')
    await router.push('/projects/acme/runs').catch(() => undefined)
    expect(usePageFailure().failure.value).not.toBeNull()

    works = true
    await router.push('/projects/acme/runs')
    await flushPromises()

    expect(usePageFailure().failure.value).toBeNull()
    expect(sessionStorage.getItem('qp-page-retry')).toBeNull()
  })

  it('forgets the memory of an address when another page loads, not only when the same address does', async () => {
    const { router } = routerOf(failedImport)
    await router.push('/projects/acme/runs').catch(() => undefined)
    expect(sessionStorage.getItem('qp-page-retry')).toBe('/projects/acme/runs')

    await router.push('/')
    await flushPromises()

    expect(sessionStorage.getItem('qp-page-retry')).toBeNull()
  })

  it('says the page did not load at once while the browser refuses its storage, since it could not tell a second failure: none loops', async () => {
    vi.stubGlobal('sessionStorage', {
      getItem: () => { throw new Error('blocked') },
      setItem: () => { throw new Error('blocked') },
      removeItem: () => { throw new Error('blocked') },
    })
    const { router, reload } = routerOf(failedImport)

    await router.push('/projects/acme/runs').catch(() => undefined)

    expect(reload).not.toHaveBeenCalled()
    expect(usePageFailure().failure.value).toEqual({ address: '/projects/acme/runs', layout: 'app' })
    vi.unstubAllGlobals()
  })
})
