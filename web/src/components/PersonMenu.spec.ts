import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, platformConfig } from '~/test/platform'
import PersonMenu from './PersonMenu.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const ada = { name: 'Ada Lovelace', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

function menu() {
  const wrapper = mount(PersonMenu, { attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

// Reka opens a menu on its trigger's pointer or key: Enter is the key every browser and test runner agrees on.
async function open(wrapper: VueWrapper) {
  await wrapper.find('button').trigger('keydown', { key: 'Enter' })
  await flushPromises()
  return document.body.querySelector('[role="menu"]')!
}

const checked = () => [...document.body.querySelectorAll('[role="menuitemradio"][aria-checked="true"]')].map(item => item.textContent?.trim())
const item = (label: string) => [...document.body.querySelectorAll<HTMLElement>('[role^="menuitem"]')].find(candidate => candidate.textContent?.trim() === label)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().me.value = ada
  useAnnouncer().reset()
  useToast().reset()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  delete document.documentElement.dataset.theme
  delete document.documentElement.dataset.contrast
  delete document.documentElement.dataset.density
})

describe('personMenu', () => {
  it('draws nothing while no one is signed in', () => {
    useSession().me.value = null

    expect(menu().html()).toBe('<!--v-if-->')
  })

  it('names its button by the name it shows from 640 px, and draws the initials of the person', () => {
    const button = menu().find('button')

    expect(button.attributes('aria-label')).toBeUndefined()
    expect(button.text()).toBe('ALAda Lovelace')
    expect(button.findAll('span')[0]!.text()).toBe('AL')
    expect(button.findAll('span')[0]!.attributes('aria-hidden')).toBe('true')
    expect(button.findAll('span')[1]!.classes()).toEqual(expect.arrayContaining(['sr-only', 'sm:not-sr-only']))
  })

  it('draws a name that holds a hidden character as its labels, in the button\'s name too', () => {
    useSession().me.value = { ...ada, name: `${String.fromCharCode(0x202E)}Ada` }

    const button = menu().find('button')

    expect(button.text()).toBe(`A<U+202E>Ada`)
  })

  it.each([[1, 'a role on 1 project'], [3, 'a role on 3 projects']])('says on how many projects a person holds a role who holds none in the organization: %i', async (projects, words) => {
    useSession().me.value = { ...ada, role: '', projects }

    const opened = await open(menu())

    expect(opened.querySelector('[data-slot="dropdown-menu-label"]')!.textContent).toBe(`Ada Lovelacesso.example.com · ${words}`)
  })

  it('labels its menu with the name and the host the person signed in through with their role', async () => {
    const opened = await open(menu())

    expect(opened.querySelector('[data-slot="dropdown-menu-label"]')!.textContent).toBe('Ada Lovelacesso.example.com · admin')
  })

  it('says the local sign-in in its place when the person signed in with a code on this machine', async () => {
    useSession().me.value = { ...ada, mode: 'local', issuerHost: '' }

    const opened = await open(menu())

    expect(opened.querySelector('[data-slot="dropdown-menu-label"]')!.textContent).toBe('Ada Lovelacea one-time code on this machine · admin')
  })

  it('offers the theme, the contrast and the density as three radio groups, each checked at the person\'s choice', async () => {
    const opened = await open(menu())

    const groups = [...opened.querySelectorAll('[role="group"]')]
    expect(groups.map(group => [...group.querySelectorAll('[role="menuitemradio"]')].map(radio => radio.textContent?.trim()))).toEqual([
      ['System', 'Light', 'Dark'],
      ['Standard', 'More'],
      ['Comfortable', 'Compact'],
    ])
    expect(groups.map(group => document.getElementById(group.getAttribute('aria-labelledby')!)?.textContent?.trim())).toEqual(['Theme', 'Contrast', 'Density'])
    expect(checked()).toEqual(['System', 'Standard', 'Comfortable'])
  })

  it('checks what was chosen before, kept in this browser', async () => {
    localStorage.setItem('qp-theme', 'dark')
    localStorage.setItem('qp-contrast', 'more')
    localStorage.setItem('qp-density', 'compact')

    await open(menu())

    expect(checked()).toEqual(['Dark', 'More', 'Compact'])
  })

  it.each([
    ['Dark', 'theme', 'dark', 'qp-theme', 'Theme is now Dark.'],
    ['More', 'contrast', 'more', 'qp-contrast', 'Contrast is now More.'],
    ['Compact', 'density', 'compact', 'qp-density', 'Density is now Compact.'],
  ])('applies and keeps %s, and tells the live region, never a toast', async (label, attribute, value, key, sentence) => {
    await open(menu())

    item(label).click()
    await flushPromises()

    expect(document.documentElement.dataset[attribute]).toBe(value)
    expect(localStorage.getItem(key)).toBe(value)
    expect(useAnnouncer().message.value).toBe(sentence)
    expect(toast).not.toHaveBeenCalled()
  })

  it('ends with what it reads and its own version, neither of them a menu item', async () => {
    useSession().config.value = platformConfig({ version: '0.5.0' })

    const opened = await open(menu())

    const foot = [...opened.querySelectorAll('[data-slot="dropdown-menu-label"]')].at(-1)!
    expect([...foot.querySelectorAll('[data-shown-text]')].map(line => line.textContent)).toEqual(['Reads quorum 0.18.0–0.22.x', 'quorum-platform 0.5.0'])
    expect(foot.closest('[role^="menuitem"]')).toBeNull()
    expect(foot.querySelector('[role^="menuitem"]')).toBeNull()
    expect(foot.compareDocumentPosition(item('Sign out')) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy()
  })

  // A screen reader's arrow keys pass by plain text in a menu, so the menu itself says the two lines.
  it('is described by what it reads and its own version', async () => {
    useSession().config.value = platformConfig({ version: '0.5.0' })

    const opened = await open(menu())

    const described = document.getElementById(opened.getAttribute('aria-describedby') ?? '')
    expect(described?.textContent).toContain('Reads quorum 0.18.0')
    expect(described?.textContent).toContain('quorum-platform 0.5.0')
  })

  it('has no description while the settings are not known', async () => {
    useSession().config.value = null

    const opened = await open(menu())

    expect(opened.hasAttribute('aria-describedby')).toBe(false)
  })

  it('says that later patches are read while the platform holds one release alone', async () => {
    useSession().config.value = platformConfig({ version: '0.5.0', quorum: { first: '0.18.0', last: '0.18.0' } })

    const opened = await open(menu())

    expect(opened.textContent).toContain('Reads quorum 0.18.0–0.18.x')
  })

  it('goes where the provider says on Sign out, and forgets who was signed in', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    fake.answer('POST /auth/logout', { body: { endSessionUrl: 'https://sso.example.com/logout?id_token_hint=x' } })
    await open(menu())

    item('Sign out').click()
    await flushPromises()

    expect(fake.made('POST /auth/logout')).toHaveLength(1)
    expect(assign).toHaveBeenCalledWith('https://sso.example.com/logout?id_token_hint=x')
    expect(useSession().me.value).toBeNull()
  })
})
