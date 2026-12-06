import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import KeysDialog from '~/components/KeysDialog.vue'
import { Select } from '~/components/ui/select'
import { Toast } from '~/components/ui/toast'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, problem } from '~/test/platform'
import DefaultLayout from './DefaultLayout.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

let fake: ReturnType<typeof fakePlatform>

const mounted: VueWrapper[] = []
const page = { render: () => h('p') }
// The app's views, and those of a project, whose address names it.
const views = ['welcome', 'queue', 'runs', 'summary', 'finding', 'upload', 'admin']
const projectViews = ['queue', 'runs', 'summary', 'finding']

const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions: [], noAdmin: false }
const project = { slug: 'example-project', name: 'Example project', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

async function layout(at = '/') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...views.map(name => ({ path: name === 'welcome' ? '/' : projectViews.includes(name) ? `/${name}/:project` : `/${name}`, name, component: page, meta: { view: name === 'welcome' ? 'Welcome' : name } })),
      { path: '/sign-in', name: 'sign-in', component: page, meta: { view: 'Sign in' } },
    ],
  })
  await router.push(at)
  const wrapper = mount(DefaultLayout, { slots: { default: () => h('p', 'the page') }, attachTo: document.body, global: { plugins: [router] } })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useProjects().reset()
  useToast().reset()
})

function press(key: string, target: EventTarget = document.body): void {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
}

afterEach(() => {
  vi.restoreAllMocks()
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  delete document.documentElement.dataset.theme
  delete document.documentElement.dataset.contrast
})

describe('defaultLayout', () => {
  it.each([
    ['queue', '/queue/example-project', 'j k move · enter opens · / filters · d shows or hides the discarded · t f n u r decide · ? shows every key'],
    ['finding', '/finding/example-project', 'j k next and previous finding · escape goes back to the queue · t f n u r decide · ? shows every key'],
    ['welcome', '/', '? shows the keys'],
  ])('shows the keys of the view it frames in its footer: %s', async (_name, at, keys) => {
    const { wrapper } = await layout(at)

    expect(wrapper.find('footer').text()).toBe(keys)
  })

  it('frames the page with the platform\'s name, nobody signed in and the two controls', async () => {
    const { wrapper } = await layout()

    expect(wrapper.find('header').text()).toContain('quorum · Welcome')
    expect(wrapper.find('header').text()).toContain('not signed in')
    expect(wrapper.find('header').text()).not.toContain('Sign out')
    expect(document.title).toBe('quorum · Welcome')
    expect(wrapper.find('main').text()).toBe('the page')
    const selects = wrapper.findAllComponents(Select)
    expect(selects.map(s => [s.props('label'), s.props('modelValue'), s.props('options')])).toEqual([
      ['Theme', 'system', ['system', 'light', 'dark']],
      ['Contrast', 'standard', ['standard', 'more']],
    ])
    expect(wrapper.findAll('[role="combobox"]').map(c => c.attributes('aria-label'))).toEqual(['Theme: system', 'Contrast: standard'])
  })

  it('sets the theme and the contrast on a choice, and says so in a toast', async () => {
    const { wrapper } = await layout()
    const [theme, contrast] = wrapper.findAllComponents(Select)
    expect(wrapper.findComponent(Toast).props('open')).toBe(false)

    theme!.vm.$emit('update:modelValue', 'dark')
    await nextTick()

    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('qp-theme')).toBe('dark')
    expect(wrapper.findComponent(Toast).props()).toMatchObject({ open: true, text: 'Theme is now dark.' })
    expect(wrapper.findAll('[role="combobox"]')[0]!.attributes('aria-label')).toBe('Theme: dark')

    contrast!.vm.$emit('update:modelValue', 'more')
    await nextTick()

    expect(document.documentElement.dataset.contrast).toBe('more')
    expect(localStorage.getItem('qp-contrast')).toBe('more')
    expect(wrapper.findComponent(Toast).props('text')).toBe('Contrast is now more.')
  })

  it('opens the keys on ? and from its button, and never while typing', async () => {
    const { wrapper } = await layout()
    const dialog = () => wrapper.findComponent(KeysDialog).props('open')
    expect(dialog()).toBe(false)

    const field = document.createElement('input')
    document.body.append(field)
    press('?', field)
    await nextTick()
    expect(dialog()).toBe(false)

    press('?')
    await nextTick()
    expect(dialog()).toBe(true)

    wrapper.findComponent(KeysDialog).vm.$emit('update:open', false)
    await nextTick()
    expect(dialog()).toBe(false)

    await wrapper.find('button[aria-keyshortcuts="?"]').trigger('click')
    expect(dialog()).toBe(true)
  })

  it('removes the key listeners it added to the window once it is gone', async () => {
    const added = vi.spyOn(window, 'addEventListener')
    const removed = vi.spyOn(window, 'removeEventListener')
    const keydowns = (spy: typeof added) => spy.mock.calls.filter(([type]) => type === 'keydown').map(([, listener]) => listener)

    // Not through layout(): this one unmounts itself.
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: page, meta: { view: 'Welcome' } }] })
    await router.push('/')
    const wrapper = mount(DefaultLayout, { slots: { default: () => h('p', 'the page') }, attachTo: document.body, global: { plugins: [router] } })
    const listening = keydowns(added)
    expect(listening.length).toBeGreaterThan(0)
    wrapper.unmount()

    for (const listener of listening) {
      expect(keydowns(removed)).toContain(listener)
    }
  })

  describe('with a person signed in', () => {
    beforeEach(() => {
      useSession().me.value = ada
      useProjects().list.value = [project]
    })

    it('names the project and the view, the person with their role, and offers to sign out', async () => {
      const { wrapper } = await layout()

      expect(wrapper.find('header').text()).toContain('quorum · Example project · Welcome')
      expect(wrapper.find('header').text()).toContain('Ada · admin')
      expect(wrapper.find('header').text()).not.toContain('not signed in')
      expect(wrapper.find('header').text()).toContain('Sign out')
      expect(document.title).toBe('quorum · Example project · Welcome')
    })

    it('links the views in the frame\'s order', async () => {
      const { wrapper } = await layout()

      expect(wrapper.findAll('nav a').map(a => a.text())).toEqual(['Queue', 'Runs', 'Summary', 'Upload', 'Admin'])
      expect(wrapper.findAll('nav a').map(a => a.attributes('href'))).toEqual(['/queue/example-project', '/runs/example-project', '/summary/example-project', '/upload', '/admin'])
    })

    it('names the project of the view\'s address, and links the views of that project', async () => {
      useProjects().list.value = [project, { ...project, slug: 'other', name: 'Other project' }]

      const { wrapper } = await layout('/queue/other')

      expect(wrapper.find('header').text()).toContain('quorum · Other project · queue')
      expect(wrapper.findAll('nav a').map(a => a.attributes('href'))).toEqual(['/queue/other', '/runs/other', '/summary/other', '/upload', '/admin'])
    })

    it('links no view of a project while there is none', async () => {
      useProjects().list.value = []

      const { wrapper } = await layout()

      expect(wrapper.findAll('nav a').map(a => a.text())).toEqual(['Upload', 'Admin'])
    })

    it('links Admin to an admin alone', async () => {
      const { wrapper } = await layout()
      expect(wrapper.findAll('nav a').map(a => a.text())).toEqual(['Queue', 'Runs', 'Summary', 'Upload', 'Admin'])

      useSession().me.value = { ...ada, role: 'viewer' }
      await nextTick()
      expect(wrapper.findAll('nav a').map(a => a.text())).toEqual(['Queue', 'Runs', 'Summary', 'Upload'])
    })

    it('draws a name that holds a hidden character, in the title too, as its labels', async () => {
      useSession().me.value = { ...ada, name: `Ada${String.fromCharCode(0x202E)}` }
      useProjects().list.value = [{ ...project, name: `Pro${String.fromCharCode(0x202E)}ject` }]

      const { wrapper } = await layout()

      expect(wrapper.find('header').text()).toContain('Ada<U+202E> · admin')
      expect(wrapper.find('header').text()).toContain('quorum · Pro<U+202E>ject · Welcome')
      expect(document.title).toBe('quorum · Pro<U+202E>ject · Welcome')
    })

    it('signs out and goes where the provider says', async () => {
      const assign = vi.fn()
      vi.stubGlobal('location', { ...window.location, assign })
      fake.answer('POST /auth/logout', { body: { endSessionUrl: 'https://keycloak.example.com/logout?id_token_hint=x' } })
      const { wrapper } = await layout()

      await wrapper.findAll('button').find(button => button.text() === 'Sign out')!.trigger('click')
      await flushPromises()

      expect(assign).toHaveBeenCalledWith('https://keycloak.example.com/logout?id_token_hint=x')
      expect(useSession().me.value).toBeNull()
      vi.unstubAllGlobals()
    })

    it('says in a toast that the sign-out did not reach the platform, and stays signed in', async () => {
      const assign = vi.fn()
      vi.stubGlobal('location', { ...window.location, assign })
      platform.current = async (request) => {
        if (request.method === 'POST' && new URL(request.url).pathname === '/auth/logout') {
          throw new TypeError('Failed to fetch')
        }
        return fake.fetch(request)
      }
      const { wrapper } = await layout()

      await wrapper.findAll('button').find(button => button.text() === 'Sign out')!.trigger('click')
      await flushPromises()

      expect(wrapper.findComponent(Toast).props()).toMatchObject({ open: true, text: 'The sign-out did not reach the platform: Failed to fetch. Try again.' })
      expect(assign).not.toHaveBeenCalled()
      expect(useSession().me.value).toEqual(ada)
      vi.unstubAllGlobals()
    })

    it('says in a toast that the platform did not sign out, with the problem\'s title as its text', async () => {
      const assign = vi.fn()
      vi.stubGlobal('location', { ...window.location, assign })
      fake.answer('POST /auth/logout', problem(503, 'auth.unavailable', `The identity provider did not answer${String.fromCharCode(0x202E)}: try again in a few seconds.`))
      const { wrapper } = await layout()

      await wrapper.findAll('button').find(button => button.text() === 'Sign out')!.trigger('click')
      await flushPromises()

      expect(wrapper.findComponent(Toast).props()).toMatchObject({ open: true, text: 'The platform did not sign you out: The identity provider did not answer<U+202E>: try again in a few seconds. Try again.' })
      expect(assign).not.toHaveBeenCalled()
      expect(useSession().me.value).toEqual(ada)
      vi.unstubAllGlobals()
    })

    it.each([
      ['auth.required', 'Sign in first.'],
      ['auth.session-ended', 'Your session ended: sign in again.'],
    ])('says nothing of a sign-out answered 401 %s: the session was over, and the router opens the sign-in page', async (code, title) => {
      const assign = vi.fn()
      vi.stubGlobal('location', { ...window.location, assign })
      fake.answer('POST /auth/logout', problem(401, code, title))
      const { wrapper } = await layout()

      await wrapper.findAll('button').find(button => button.text() === 'Sign out')!.trigger('click')
      await flushPromises()

      expect(wrapper.findComponent(Toast).props('open')).toBe(false)
      expect(useToast().toast.text).toBe('')
      expect(assign).not.toHaveBeenCalled()
      vi.unstubAllGlobals()
    })

    it('still says in a toast that a sign-out answered 500 did not sign out', async () => {
      const assign = vi.fn()
      vi.stubGlobal('location', { ...window.location, assign })
      fake.answer('POST /auth/logout', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request 3fa.'))
      const { wrapper } = await layout()

      await wrapper.findAll('button').find(button => button.text() === 'Sign out')!.trigger('click')
      await flushPromises()

      expect(wrapper.findComponent(Toast).props()).toMatchObject({ open: true, text: 'The platform did not sign you out: Something went wrong on the platform\'s side; its log holds request 3fa. Try again.' })
      expect(assign).not.toHaveBeenCalled()
      vi.unstubAllGlobals()
    })
  })

  it('says the platform did not load, in the page\'s place', async () => {
    useSession().failure.value = 'The platform did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.'

    const { wrapper } = await layout()

    expect(wrapper.find('main').text()).toBe('The platform did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.')
    expect(wrapper.find('main').text()).not.toContain('the page')
  })

  it('draws a failure that carries a typed word as the text it is', async () => {
    useSession().failure.value = `The platform did not load: ex${String.fromCharCode(0x202E)}ample. Reload to try again.`

    const { wrapper } = await layout()

    expect(wrapper.find('main [role="alert"]').text()).toBe('The platform did not load: ex<U+202E>ample. Reload to try again.')
  })
})
