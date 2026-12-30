import type { Router } from 'vue-router'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter, createWebHistory } from 'vue-router'
import { slowAfter } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem, onSessionEnded } from '~/lib/api'
import LocalSignInPage from '~/pages/LocalSignInPage.vue'
import NotFoundPage from '~/pages/NotFoundPage.vue'
import ProjectsPage from '~/pages/ProjectsPage.vue'
import SignInPage from '~/pages/SignInPage.vue'
import { fakePlatform, problem } from '~/test/platform'
import { createAppRouter, crumbsOf, documentTitle, openSignInWhenTheSessionEnds, routes, uploadTarget } from './router'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = (mode: 'oidc' | 'local') => ({ version: '0.1.0', mode, issuerHost: mode === 'oidc' ? 'keycloak.example.com' : '', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false })
const person = (role: string) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role, permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

let fake: ReturnType<typeof fakePlatform>

function platformOf(mode: 'oidc' | 'local', signedInAs: string | null) {
  fake.answer('GET /v1/config', { body: config(mode) })
  fake.answer('GET /v1/me', signedInAs === null ? problem(401, 'auth.required', 'Sign in first.') : { body: person(signedInAs) })
}

async function go(path: string) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  return router
}

const acme = { slug: 'acme', name: 'Acme payments', repository: 'https://github.com/example/acme', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  localStorage.removeItem('qp-project')
  useSession().reset()
  useProjects().reset()
})

afterEach(() => {
  onSessionEnded(undefined)
})

describe('router', () => {
  it('shows the projects for the root, to a person with a role, and the not-found page for a path it does not know', async () => {
    platformOf('oidc', 'admin')

    const root = await go('/')
    expect(root.currentRoute.value.name).toBe('projects')
    expect(root.currentRoute.value.matched[0]?.components?.default).toBe(ProjectsPage)

    for (const path of ['/runs/3', '/projects/example/findings/seven', '/projects/example/runs/three', '/no/such/page']) {
      const router = await go(path)

      expect(router.currentRoute.value.name, path).toBe('not-found')
      expect(router.currentRoute.value.matched[0]?.components?.default, path).toBe(NotFoundPage)
    }
  })

  it('catches the path it does not know, whole, for the not-found page to say', async () => {
    platformOf('oidc', 'admin')

    const router = await go('/nothing/here')

    expect(router.currentRoute.value.name).toBe('not-found')
    expect(router.currentRoute.value.params.path).toEqual(['nothing', 'here'])
  })

  it('shows a project\'s queue and a finding by its number, the filter in the address kept', async () => {
    platformOf('oidc', 'admin')

    const queue = await go('/projects/example/findings?q=file%3Asrc')
    expect(queue.currentRoute.value.name).toBe('queue')
    expect(queue.currentRoute.value.params).toEqual({ project: 'example' })
    expect(queue.currentRoute.value.query).toEqual({ q: 'file:src' })

    const finding = await go('/projects/example/findings/7?q=file%3Asrc')
    expect(finding.currentRoute.value.name).toBe('finding')
    expect(finding.currentRoute.value.params).toEqual({ project: 'example', finding: '7' })
    expect(finding.currentRoute.value.query).toEqual({ q: 'file:src' })
  })

  it('shows the findings across projects at /findings, one queue page that knows its scope from the route', async () => {
    platformOf('oidc', 'admin')

    const across = await go('/findings?q=judgement%3Atrue&sort=file')
    expect(across.currentRoute.value.name).toBe('findings')
    expect(across.currentRoute.value.meta.scope).toBe('org')
    expect(across.currentRoute.value.query).toEqual({ q: 'judgement:true', sort: 'file' })

    expect((await go('/projects/example/findings')).currentRoute.value.meta.scope).toBe('project')
  })

  it('shows a project\'s runs, a run by its number, its dashboard and its upload, and the members and the platform', async () => {
    platformOf('oidc', 'admin')

    const runs = await go('/projects/example/runs')
    expect(runs.currentRoute.value.name).toBe('runs')
    expect(runs.currentRoute.value.params).toEqual({ project: 'example' })

    const run = await go('/projects/example/runs/3')
    expect(run.currentRoute.value.name).toBe('run')
    expect(run.currentRoute.value.params).toEqual({ project: 'example', run: '3' })

    const dashboard = await go('/projects/example')
    expect(dashboard.currentRoute.value.name).toBe('dashboard')
    expect(dashboard.currentRoute.value.params).toEqual({ project: 'example' })

    const labels = await go('/projects/example/labels')
    expect(labels.currentRoute.value.name).toBe('blind-labels')
    expect(labels.currentRoute.value.params).toEqual({ project: 'example' })

    const upload = await go('/projects/example/upload')
    expect(upload.currentRoute.value.name).toBe('upload')
    expect(upload.currentRoute.value.params).toEqual({ project: 'example' })

    expect((await go('/settings/members')).currentRoute.value.name).toBe('members')
    expect((await go('/settings/platform')).currentRoute.value.name).toBe('platform')
    expect((await go('/settings/audit')).currentRoute.value.name).toBe('audit-log')

    expect((await go('/projects')).currentRoute.value.name).toBe('projects')
    const settings = await go('/projects/example/settings')
    expect(settings.currentRoute.value.name).toBe('project-settings')
    expect(settings.currentRoute.value.params).toEqual({ project: 'example' })

    const device = await go('/projects/example/device')
    expect(device.currentRoute.value.name).toBe('device')
    expect(device.currentRoute.value.params).toEqual({ project: 'example' })
  })

  it('sends /projects to the root, its query and the hash that opens the add dialog kept, under the title Projects', async () => {
    platformOf('oidc', 'admin')

    const router = await go('/projects?q=x#add-project')

    expect(router.currentRoute.value.fullPath).toBe('/?q=x#add-project')
    expect(router.currentRoute.value.name).toBe('projects')
    expect(documentTitle(crumbsOf(router.currentRoute.value))).toBe('Projects · quorum-platform')
  })

  it('resolves /projects/acme/summary?x=1 to the dashboard of acme with x=1', async () => {
    platformOf('oidc', 'admin')

    const router = await go('/projects/acme/summary?x=1#top')

    expect(router.currentRoute.value.name).toBe('dashboard')
    expect(router.currentRoute.value.params).toEqual({ project: 'acme' })
    expect(router.currentRoute.value.fullPath).toBe('/projects/acme?x=1#top')
  })

  it('resolves /admin to the members page', async () => {
    platformOf('oidc', 'admin')

    const router = await go('/admin?x=1')

    expect(router.currentRoute.value.name).toBe('members')
    expect(router.currentRoute.value.fullPath).toBe('/settings/members?x=1')
  })

  it('opens 0.1.0\'s addresses for a person signed out at the sign-in page, which brings them back to the new address', async () => {
    platformOf('oidc', null)

    for (const [path, back] of [['/admin', '/settings/members'], ['/projects/acme/summary', '/projects/acme']]) {
      const router = await go(path!)

      expect(router.currentRoute.value.name).toBe('sign-in')
      expect(router.currentRoute.value.query).toEqual({ return: back })
    }
  })

  describe('/upload', () => {
    it('goes to the upload of the project last visited when the list holds it, on a cold load, with its query', async () => {
      platformOf('oidc', 'admin')
      fake.answer('GET /v1/projects', { body: [acme] })
      localStorage.setItem('qp-project', 'acme')
      useProjects().reset()

      const router = await go('/upload?x=1')

      expect(router.currentRoute.value.name).toBe('upload')
      expect(router.currentRoute.value.fullPath).toBe('/projects/acme/upload?x=1')
    })

    it('stays on the chooser, the upload with no project, when none was visited, or the list does not hold it', async () => {
      platformOf('oidc', 'admin')
      fake.answer('GET /v1/projects', { body: [acme] })

      const none = await go('/upload')
      expect(none.currentRoute.value.name).toBe('upload-chooser')
      expect(none.currentRoute.value.fullPath).toBe('/upload')

      localStorage.setItem('qp-project', 'gone')
      useProjects().reset()
      const gone = await go('/upload')
      expect(gone.currentRoute.value.name).toBe('upload-chooser')
    })

    it('stays on the chooser while the list did not load: a failed read is the page\'s to say, never a guess', async () => {
      platformOf('oidc', 'admin')
      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      localStorage.setItem('qp-project', 'acme')
      useProjects().reset()

      const router = await go('/upload')

      expect(router.currentRoute.value.name).toBe('upload-chooser')
      expect(useProjects().failure.value).toBe('Something went wrong on the platform\'s side.')
    })
  })

  describe('the focus and the scroll after a navigation', () => {
    // The frame the app draws: the page's content, and a bar with a link, around a button of the page.
    function frame() {
      const link = Object.assign(document.createElement('a'), { id: 'link', href: '/projects', textContent: 'Projects' })
      const control = Object.assign(document.createElement('button'), { id: 'control', type: 'button', textContent: 'Add' })
      const main = Object.assign(document.createElement('main'), { id: 'main', tabIndex: -1 })
      main.append(control)
      document.body.append(link, main)
      return { link, main, control }
    }
    // The page that held the control leaves with the navigation, as a page of the router's does when it is drawn again.
    const removeControlWhenNavigating = (router: Router) => router.afterEach(() => document.getElementById('control')?.remove())

    afterEach(() => {
      document.body.replaceChildren()
    })

    it('gives the page\'s content the focus when a change of path removed the control that held it', async () => {
      platformOf('oidc', 'admin')
      const router = await go('/projects')
      const { main, control } = frame()
      control.focus()
      removeControlWhenNavigating(router)

      await router.push('/projects/acme/runs')
      await flushPromises()

      expect(document.activeElement).toBe(main)
    })

    it('leaves the focus on a control that is still there, a link of the bar', async () => {
      platformOf('oidc', 'admin')
      const router = await go('/projects')
      const { link } = frame()
      link.focus()

      await router.push('/projects/acme/runs')
      await flushPromises()

      expect(document.activeElement).toBe(link)
    })

    it('moves nothing for a change of the query or of the hash alone', async () => {
      platformOf('oidc', 'admin')
      const router = await go('/projects')
      const { main, control } = frame()
      control.focus()
      removeControlWhenNavigating(router)

      await router.push('/projects?q=a')
      await flushPromises()
      await router.push('/projects?q=a#add-project')
      await flushPromises()

      expect(document.activeElement).toBe(document.body)
      expect(document.activeElement).not.toBe(main)
    })

    it('moves nothing for the first navigation', async () => {
      platformOf('oidc', 'admin')
      frame()

      await go('/projects')
      await flushPromises()

      expect(document.activeElement).toBe(document.body)
    })

    it('treats a control that is hidden as lost', async () => {
      platformOf('oidc', 'admin')
      const router = await go('/projects')
      const { main, control } = frame()
      control.focus()
      const step = document.createElement('div')
      step.append(control)
      main.append(step)
      control.focus()
      step.hidden = true

      await router.push('/projects/acme/runs')
      await flushPromises()

      expect(document.activeElement).toBe(main)
    })

    it('scrolls to the saved position on Back and Forward, to the top for a new page, and not at all for the query or the hash alone', async () => {
      const { scrollBehavior } = createAppRouter(createMemoryHistory()).options
      const scratch = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: { render: () => null } }] })
      const at = (path: string) => ({ ...scratch.resolve(path), name: undefined })
      const saved = { left: 0, top: 480 }

      expect(await scrollBehavior!(at('/projects'), at('/'), saved)).toBe(saved)
      expect(await scrollBehavior!(at('/projects'), at('/'), null)).toEqual({ top: 0 })
      expect(await scrollBehavior!(at('/projects?q=a'), at('/projects'), null)).toBe(false)
      expect(await scrollBehavior!(at('/projects#add-project'), at('/projects'), null)).toBe(false)
    })

    // A page whose first draw is still to come, as the projects page says it while its rows wait for their figures.
    function pendingPage() {
      const page = document.createElement('section')
      page.setAttribute('data-draw-pending', '')
      document.body.append(page)
      return page
    }

    // What the router's scroll behaviour answers for a saved position, and when.
    function askedFor(saved: { left: number, top: number }) {
      const { scrollBehavior } = createAppRouter(createMemoryHistory()).options
      const scratch = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: { render: () => null } }] })
      const at = (path: string) => ({ ...scratch.resolve(path), name: undefined })
      const answered: unknown[] = []
      const position = scrollBehavior!(at('/'), at('/projects/acme'), saved)
      void Promise.resolve(position).then(given => answered.push(given))
      return { position, answered }
    }

    const saved = { left: 0, top: 480 }

    it('answers a saved position at once where no page is still to be drawn, whatever parts of it still read', () => {
      document.body.append(Object.assign(document.createElement('div'), { innerHTML: '<p data-loading></p>' }))

      expect(askedFor(saved).position).toBe(saved)
    })

    it('answers a saved position only once the page it came to is drawn', async () => {
      vi.useFakeTimers()
      try {
        const page = pendingPage()
        const { answered } = askedFor(saved)
        await flushPromises()
        expect(answered).toEqual([])

        page.removeAttribute('data-draw-pending')
        await flushPromises()

        expect(answered).toEqual([saved])
      } finally {
        vi.useRealTimers()
      }
    })

    it('answers it a little after the page has drawn what it has, for a page that never draws', async () => {
      vi.useFakeTimers()
      try {
        pendingPage()
        const { answered } = askedFor(saved)
        await vi.advanceTimersByTimeAsync(slowAfter)
        expect(answered).toEqual([])

        await vi.advanceTimersByTimeAsync(100)

        expect(answered).toEqual([saved])
      } finally {
        vi.useRealTimers()
      }
    })

    it.each([
      ['moves the window there once the page is drawn', false, [480]],
      ['does not move a page that was gone to meanwhile', true, []],
    ])('after Back, %s', async (_, leaves, moved) => {
      platformOf('oidc', 'admin')
      const scrolled = vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
      const scrollY = vi.spyOn(window, 'scrollY', 'get').mockReturnValue(saved.top)
      const history = createWebHistory()
      const router = createAppRouter(history)
      try {
        await router.push('/')
        await router.push('/projects/acme/runs')
        scrollY.mockReturnValue(0)
        const page = pendingPage()
        const back = new Promise<void>((resolve) => {
          const stop = router.afterEach(() => {
            stop()
            resolve()
          })
        })
        router.back()
        await back
        await flushPromises()
        // Every place the window was put at the saved height.
        const restored = () => scrolled.mock.calls
          .map((call: unknown[]) => typeof call[0] === 'object' ? (call[0] as ScrollToOptions).top : call[1])
          .filter(top => top === saved.top)
        expect(restored()).toEqual([])
        if (leaves) {
          await router.push('/projects/acme')
        }

        page.removeAttribute('data-draw-pending')
        await flushPromises()

        expect(restored()).toEqual(moved)
      } finally {
        history.destroy()
        scrolled.mockRestore()
        scrollY.mockRestore()
      }
    })

    it('opens a new page at the part its link names when the page holds it, below the sticky header, and at its top when it holds none', async () => {
      const { scrollBehavior } = createAppRouter(createMemoryHistory()).options
      const scratch = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: { render: () => null } }] })
      const at = (path: string) => ({ ...scratch.resolve(path), name: undefined })
      document.documentElement.style.scrollPaddingTop = '56px'
      const card = document.createElement('h2')
      card.id = 'results-from-ci'
      document.body.append(card)

      try {
        expect(await scrollBehavior!(at('/projects/acme/settings#results-from-ci'), at('/projects/acme'), null)).toEqual({ el: '#results-from-ci', top: 56 })
        expect(await scrollBehavior!(at('/projects/acme/settings#nothing-here'), at('/projects/acme'), null)).toEqual({ top: 0 })
        expect(await scrollBehavior!(at('/projects/acme/settings#results-from-ci'), at('/projects/acme/settings'), null)).toBe(false)
        const saved = { left: 0, top: 480 }
        expect(await scrollBehavior!(at('/projects/acme/settings#results-from-ci'), at('/projects/acme'), saved)).toBe(saved)
      } finally {
        card.remove()
        document.documentElement.style.scrollPaddingTop = ''
      }
    })
  })

  it.each([
    ['oidc', 'sign-in', SignInPage],
    ['local', 'sign-in-local', LocalSignInPage],
  ] as const)('sends no one signed in to the sign-in page of the %s mode, and back to where they were going', async (mode, name, page) => {
    platformOf(mode, null)

    const router = await go('/upload')

    expect(router.currentRoute.value.name).toBe(name)
    expect(router.currentRoute.value.matched[0]?.components?.default).toBe(page)
    expect(router.currentRoute.value.query).toEqual({ return: '/upload' })
  })

  it('sends no one signed in who asks for the root to the sign-in page with nothing to return to', async () => {
    platformOf('oidc', null)

    const router = await go('/')

    expect(router.currentRoute.value.fullPath).toBe('/sign-in')
  })

  it.each([
    ['/sign-in', 'oidc', 'sign-in', '/sign-in'],
    ['/sign-in/local', 'oidc', 'sign-in', '/sign-in'],
    ['/sign-in', 'local', 'sign-in-local', '/sign-in/local'],
    ['/sign-in?failed=expired', 'local', 'sign-in-local', '/sign-in/local?failed=expired'],
  ])('shows the sign-in page of the platform\'s own mode for %s, in the %s mode', async (path, mode, name, landed) => {
    platformOf(mode as 'oidc' | 'local', null)

    const router = await go(path)

    expect(router.currentRoute.value.name).toBe(name)
    expect(router.currentRoute.value.fullPath).toBe(landed)
  })

  it('sends a person with no role to the no-role page, wherever they go', async () => {
    platformOf('oidc', '')

    for (const path of ['/', '/upload', '/sign-in']) {
      const router = await go(path)

      expect(router.currentRoute.value.name).toBe('no-role')
    }
  })

  it('opens the app to a person whose one role is on a project, once what they may do there is read', async () => {
    platformOf('oidc', '')
    fake.answer('GET /v1/me', { body: { ...person(''), projects: 1 } })
    fake.answer('GET /v1/projects', { body: [acme] })

    for (const [path, name] of [['/', 'projects'], ['/projects/acme/findings', 'queue'], ['/sign-in', 'projects'], ['/no-role', 'projects']]) {
      useProjects().reset()
      const router = await go(path!)

      expect(router.currentRoute.value.name, path).toBe(name)
      expect(useProjects().list.value, path).toHaveLength(1)
    }
  })

  it('makes a person who holds a role in the organization wait for no list', async () => {
    platformOf('oidc', 'viewer')
    useProjects().reset()

    await go('/')

    expect(fake.made('GET /v1/projects')).toHaveLength(0)
  })

  it('sends a person who has a role away from the sign-in pages and the no-role page', async () => {
    platformOf('oidc', 'viewer')

    for (const path of ['/sign-in', '/sign-in/local', '/no-role']) {
      const router = await go(path)

      expect(router.currentRoute.value.name).toBe('projects')
      expect(router.currentRoute.value.fullPath).toBe('/')
    }
  })

  it.each([
    ['oidc', '/sign-in?failed=step-up-time&step-up=true&return=/settings/members', 'sign-in'],
    ['oidc', '/sign-in?failed=refused&code=access_denied&step-up=true&return=/settings/members', 'sign-in'],
    ['local', '/sign-in/local?step-up=true&return=/settings/members', 'sign-in-local'],
  ] as const)('lets a person signed in in the %s mode reach %s, which asks them to confirm it is them', async (mode, path, name) => {
    platformOf(mode, 'admin')

    const router = await go(path)

    expect(router.currentRoute.value.name).toBe(name)
    expect(router.currentRoute.value.query.return).toBe('/settings/members')
  })

  it.each([
    ['oidc', '/sign-in?failed=step-up-time'],
    ['oidc', '/sign-in?step-up=true&return=/settings/members'],
    ['local', '/sign-in/local?return=/settings/members'],
  ] as const)('sends a person signed in in the %s mode away from %s, which has nothing to say to them', async (mode, path) => {
    platformOf(mode, 'admin')

    expect((await go(path)).currentRoute.value.name).toBe('projects')
  })

  it('takes a person at the other mode\'s sign-in page to the one of the platform\'s mode when it asks them to confirm', async () => {
    platformOf('local', 'admin')

    const router = await go('/sign-in?failed=expired&step-up=true&return=/settings/members')

    expect(router.currentRoute.value.name).toBe('sign-in-local')
    expect(router.currentRoute.value.query).toEqual({ failed: 'expired', 'step-up': 'true', return: '/settings/members' })
  })

  it('lets the navigation be when the platform did not load, for the frame to say so', async () => {
    fake.answer('GET /v1/config', problem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.'))

    const router = await go('/projects/acme/upload')

    expect(router.currentRoute.value.name).toBe('upload')
    expect(useSession().failure.value).toContain('did not load')
  })
})

describe('openSignInWhenTheSessionEnds', () => {
  const sessionEnded = new ApiProblem(401, 'auth.session-ended', 'Your session ended: sign in again.')

  it('opens the sign-in page with the words of an ended session, and forgets who was signed in', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    let ended: (problem: ApiProblem) => void = () => undefined
    openSignInWhenTheSessionEnds(router, (handler) => { ended = handler })
    platformOf('oidc', null)

    ended(sessionEnded)
    await router.isReady()
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1', return: '/upload' })
    expect(useSession().me.value).toBeNull()
  })

  it('leaves the return out when the page was the root, as the guard does for a signed-out navigation', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    await router.push('/')
    let ended: (problem: ApiProblem) => void = () => undefined
    openSignInWhenTheSessionEnds(router, (handler) => { ended = handler })
    platformOf('oidc', null)

    ended(sessionEnded)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1' })
  })

  it('opens the sign-in page as for an ended session when a session it knew meets a 401 auth.required: signed out in another tab', async () => {
    platformOf('oidc', 'admin')
    const router = await go('/upload')
    openSignInWhenTheSessionEnds(router, onSessionEnded)
    fake.answer('GET /v1/projects', problem(401, 'auth.required', 'Sign in first.'))

    await api.GET('/v1/projects').catch(() => undefined)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('sign-in'))

    expect(router.currentRoute.value.query).toEqual({ ended: '1', return: '/upload' })
    expect(useSession().me.value).toBeNull()
  })

  it('changes nothing for a 401 auth.required while no session is known: the first question of a person signed out', async () => {
    platformOf('oidc', null)
    const router = createAppRouter(createMemoryHistory())
    openSignInWhenTheSessionEnds(router, onSessionEnded)
    // Every navigation tried, a cancelled one too: the guard's own redirect would hide one the handler began.
    const tried: string[] = []
    router.afterEach(to => void tried.push(to.fullPath))

    await router.push('/upload')
    await router.isReady()
    await flushPromises()

    expect(fake.made('GET /v1/me')).toHaveLength(1)
    expect(tried).toEqual(['/sign-in?return=/upload'])
  })
})

describe('route meta', () => {
  // The app's routes without its guard, which asks the platform: a route is read where it lands.
  const router = createRouter({ history: createMemoryHistory(), routes: createAppRouter(createMemoryHistory()).options.routes })
  const pages = router.getRoutes().filter(route => route.redirect === undefined)

  async function crumbsAt(path: string) {
    await router.push(path)
    const route = router.currentRoute.value
    return route.meta.crumbs(route)
  }

  beforeEach(() => {
    fake.answer('GET /v1/projects', { body: [] })
  })

  it('gives every page a layout, bare for the sign-in pages and the no-role page alone', () => {
    const layouts = Object.fromEntries(pages.map(route => [String(route.name), route.meta.layout]))

    expect(Object.values(layouts).every(layout => layout === 'app' || layout === 'bare')).toBe(true)
    expect(Object.entries(layouts).filter(([, layout]) => layout === 'bare').map(([name]) => name).sort()).toEqual(['no-role', 'sign-in', 'sign-in-local'])
  })

  it('opens the sign-in pages to anyone, and the no-role page to a signed-in person only', () => {
    const publicRoutes = pages.filter(route => route.meta.public).map(route => String(route.name)).sort()

    expect(publicRoutes).toEqual(['sign-in', 'sign-in-local'])
    expect(pages.find(route => route.name === 'no-role')?.meta.public).toBeUndefined()
  })

  it.each([
    ['/', ['Projects']],
    ['/sign-in', ['Sign in']],
    ['/no-role', ['No role']],
    ['/projects/acme', ['Projects', 'acme', 'Dashboard']],
    ['/projects/acme/findings', ['Projects', 'acme', 'Findings']],
    ['/projects/acme/findings/12', ['Projects', 'acme', 'Findings', '#12']],
    ['/projects/acme/runs', ['Projects', 'acme', 'Runs']],
    ['/projects/acme/runs/3', ['Projects', 'acme', 'Runs', '#3']],
    ['/projects/acme/labels', ['Projects', 'acme', 'Blind labels']],
    ['/projects/acme/upload', ['Projects', 'acme', 'Upload']],
    ['/projects/acme/settings', ['Projects', 'acme', 'Settings']],
    ['/projects/acme/device', ['Projects', 'acme', 'Allow a submission']],
    ['/projects', ['Projects']],
    ['/findings', ['Projects', 'Findings']],
    ['/upload', ['Projects', 'Upload']],
    ['/projects/acme/settings/members', ['Projects', 'acme', 'Settings', 'Members']],
    ['/settings/members', ['Projects', 'Members']],
    ['/settings/teams', ['Projects', 'Teams']],
    ['/settings/teams/payments', ['Projects', 'Teams', 'payments']],
    ['/settings/platform', ['Projects', 'Platform']],
    ['/settings/audit', ['Projects', 'Audit log']],
    ['/nothing/here', ['Projects', 'Nothing here']],
  ])('names the crumbs of %s', async (path, labels) => {
    expect((await crumbsAt(path)).map(crumb => crumb.label)).toEqual(labels)
  })

  it('names the project as its list names it, and by its slug until the list is loaded', async () => {
    expect((await crumbsAt('/projects/acme/runs'))[1]!.label).toBe('acme')

    useProjects().list.value = [acme]

    expect((await crumbsAt('/projects/acme/runs'))[1]!.label).toBe('Acme payments')
  })

  it('marks the slug that stands in for the project\'s name as provisional, until the list names it', async () => {
    useProjects().list.value = null
    expect((await crumbsAt('/projects/acme/runs'))[1]!.provisional).toBe(true)

    useProjects().list.value = [acme]

    expect((await crumbsAt('/projects/acme/runs'))[1]!.provisional).toBeFalsy()
  })
})

describe('routes', () => {
  it('loads every page alone: the component of each page route is a function that imports it', () => {
    const pages = routes.filter(route => route.redirect === undefined)

    expect(pages.length).toBeGreaterThan(0)
    for (const route of pages) {
      expect(typeof (route as { component?: unknown }).component, String(route.name)).toBe('function')
    }
  })

  it('names the routes of Decision 17 that have a page, each once', () => {
    expect(routes.map(route => route.name).filter(Boolean).sort()).toEqual([
      'audit-log',
      'blind-labels',
      'dashboard',
      'device',
      'finding',
      'findings',
      'members',
      'no-role',
      'not-found',
      'platform',
      'project-members',
      'project-settings',
      'projects',
      'queue',
      'run',
      'runs',
      'sign-in',
      'sign-in-local',
      'team',
      'teams',
      'upload',
      'upload-chooser',
    ])
  })
})

describe('uploadTarget', () => {
  const resolver = createRouter({ history: createMemoryHistory(), routes })

  it('is the upload of the project last visited when the list holds it', () => {
    expect(resolver.resolve(uploadTarget([acme], 'acme')).path).toBe('/projects/acme/upload')
  })

  it('is the chooser when the project last visited is archived, which takes no upload', () => {
    const legacy = { ...acme, slug: 'legacy', archivedAt: '2026-11-01T10:00:00Z' }

    expect(uploadTarget([acme, legacy], 'legacy')).toEqual({ name: 'upload-chooser' })
    expect(resolver.resolve(uploadTarget([acme, legacy], 'acme')).path).toBe('/projects/acme/upload')
  })

  it('is the chooser when the project is not in the list, or none was visited, or the list is empty', () => {
    expect(resolver.resolve(uploadTarget([acme], 'gone')).path).toBe('/upload')
    expect(resolver.resolve(uploadTarget([acme], null)).path).toBe('/upload')
    expect(resolver.resolve(uploadTarget([], null)).path).toBe('/upload')
    expect(uploadTarget([acme], 'gone')).toEqual({ name: 'upload-chooser' })
  })
})

describe('documentTitle', () => {
  it('writes the crumbs last first, without the projects page they all start from, then the product', () => {
    expect(documentTitle([{ label: 'Projects' }, { label: 'acme-payments' }, { label: 'Findings' }, { label: '#12' }])).toBe('#12 · Findings · acme-payments · quorum-platform')
    expect(documentTitle([{ label: 'Projects' }, { label: 'Upload' }])).toBe('Upload · quorum-platform')
  })

  it('keeps the only crumb of a page that has no other before it', () => {
    expect(documentTitle([{ label: 'Projects' }])).toBe('Projects · quorum-platform')
    expect(documentTitle([{ label: 'Sign in' }])).toBe('Sign in · quorum-platform')
    expect(documentTitle([])).toBe('quorum-platform')
  })

  it('leaves out a crumb that stands in for a name not yet known, and names the page alone', () => {
    expect(documentTitle([{ label: 'Projects' }, { label: 'acme-payments', provisional: true }, { label: 'Dashboard' }])).toBe('Dashboard · quorum-platform')
    expect(documentTitle([{ label: 'Projects' }, { label: 'acme-payments', provisional: true }, { label: 'Findings' }, { label: '#12' }])).toBe('#12 · Findings · quorum-platform')
    expect(documentTitle([{ label: 'Projects' }, { label: 'Acme payments' }, { label: 'Dashboard' }])).toBe('Dashboard · Acme payments · quorum-platform')
  })

  it('draws a crumb that holds a hidden character as its label', () => {
    expect(documentTitle([{ label: 'Projects' }, { label: `Pro${String.fromCharCode(0x202E)}ject` }])).toBe('Pro<U+202E>ject · quorum-platform')
  })
})
