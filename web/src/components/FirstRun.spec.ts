import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { placeFocusAfterNavigation } from '~/router'
import { fakePlatform, problem } from '~/test/platform'
import FirstRun from './FirstRun.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const project = { slug: 'acme-payments', name: 'payments', repository: 'https://code.example.com/acme/payments', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const props = { isAdmin: true, quorum: { first: '0.18.0', last: '0.22.0' }, signIn: 'sso.example.com' }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page(given: Partial<typeof props> = {}) {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component }, { path: '/projects/:project', name: 'dashboard', component }] })
  placeFocusAfterNavigation(router)
  await router.push('/')
  mounted = mount(FirstRun, { props: { ...props, ...given }, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

async function type(wrapper: VueWrapper, id: string, value: string) {
  await wrapper.find(`#${id}`).setValue(value)
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [] })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('firstRun', () => {
  describe('for an admin', () => {
    it('welcomes with the platform\'s line, and lays out the three steps with the repository form in the first', async () => {
      const { wrapper } = await page()

      expect(wrapper.find('h1').text()).toBe('Welcome to quorum-platform')
      expect(wrapper.text()).toContain('Your organization\'s findings, kept across runs and triaged.')
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Add a repository', 'Send a first result', 'Read and triage'])
      expect(wrapper.text()).toContain('Upload a first result: run quorum with -f json, then drop the file on Upload, or add one step to its CI.')
      expect(wrapper.text()).toContain('The project\'s dashboard shows what the panel kept, and what nobody has judged.')
      expect(wrapper.findAll('li')[0]!.findAll('label').map(label => label.text())).toEqual(['Repository', 'Name', 'Slug', 'Default branch'])
      expect(wrapper.find('button[type="submit"]').text()).toBe('Add the project')
      expect((wrapper.find('#first-branch').element as HTMLInputElement).value).toBe('main')
      expect(wrapper.text()).not.toContain('Done')
    })

    it('says the releases the platform reads and the person\'s sign-in at the foot', async () => {
      const { wrapper } = await page()

      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: sso.example.com')
    })

    it('sits as high as the mockup\'s: the layout\'s padding alone above the head, and a small foot line', async () => {
      const { wrapper } = await page()

      expect(wrapper.element.className).not.toMatch(/\bsm:py-8\b/)
      expect(wrapper.find('p[data-first-run-foot]').classes()).toContain('text-xs/4')
      expect(wrapper.find('p[data-first-run-foot]').classes()).not.toContain('text-sm')
    })

    it('says that later patches are read while the platform holds one release alone, and draws the sign-in as the text it is', async () => {
      const { wrapper } = await page({ quorum: { first: '0.18.0', last: '0.18.0' }, signIn: `sso${String.fromCharCode(0x202E)}.example.com` })

      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.18.x · your sign-in: sso<U+202E>.example.com')
      expect(wrapper.find('p[data-first-run-foot] [data-shown-text]').exists()).toBe(true)
    })

    it('prefills the name with the repository\'s name and the slug as <owner>-<name>, until a person writes their own', async () => {
      const { wrapper } = await page()

      await type(wrapper, 'first-repository', 'https://code.example.com/Acme/Payments')
      expect([(wrapper.find('#first-name').element as HTMLInputElement).value, (wrapper.find('#first-slug').element as HTMLInputElement).value]).toEqual(['Payments', 'acme-payments'])
    })

    it('adds the project and goes to its dashboard once the list holds it, busy from the submit to the end of the move', async () => {
      fake.answer('POST /v1/projects', { status: 201, body: project })
      const { wrapper, router } = await page()
      await type(wrapper, 'first-repository', 'https://code.example.com/acme/payments')
      fake.answer('GET /v1/projects', { body: [project] })

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: 'https://code.example.com/acme/payments', name: 'payments', slug: 'acme-payments', defaultBranch: 'main' })
      expect(useProjects().list.value?.map(listed => listed.slug)).toEqual(['acme-payments'])
      expect(wrapper.emitted('update:busy')).toEqual([[true], [false]])
      expect(router.currentRoute.value.fullPath).toBe('/projects/acme-payments')
    })

    it('gives the page\'s content the focus when the move to the dashboard leaves the submit button, which held it, hidden', async () => {
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
      fake.answer('POST /v1/projects', { status: 201, body: project })
      const { wrapper } = await page()
      await type(wrapper, 'first-repository', 'https://code.example.com/acme/payments')
      fake.answer('GET /v1/projects', { body: [project] })
      const submit = wrapper.find('button[type="submit"]').element as HTMLElement
      submit.focus()

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(wrapper.find('form').element.closest('[hidden]')).not.toBeNull()
      expect(document.activeElement).toBe(main)
    })

    it('shows a refusal as the platform\'s title, under the slug it names', async () => {
      fake.answer('POST /v1/projects', problem(409, 'project.slug-taken', 'Another project of the organization is called acme-payments.'))
      const { wrapper } = await page()
      await type(wrapper, 'first-repository', 'https://code.example.com/acme/payments')

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(wrapper.find('#first-slug').element.closest('[data-slot="field"]')!.querySelector('[role="alert"]')!.textContent).toBe('Another project of the organization is called acme-payments.')
    })

    it('marks the first step Done, with its form hidden, once the list holds a project', async () => {
      fake.answer('GET /v1/projects', { body: [project] })
      const { wrapper } = await page()
      await useProjects().load()
      await flushPromises()

      expect(wrapper.findAll('li')[0]!.text()).toContain('Done')
      expect(wrapper.find('form').element.closest('[hidden]')).not.toBeNull()
      expect(wrapper.findAll('li')[1]!.text()).not.toContain('Done')
    })
  })

  describe('for anyone else', () => {
    it('says one line: an admin adds the first repository, and draws no steps, no form and no foot', async () => {
      const { wrapper } = await page({ isAdmin: false })

      expect(wrapper.find('h1').text()).toBe('Welcome. No project yet: an admin adds the first repository.')
      expect(wrapper.find('section').exists()).toBe(false)
      expect(wrapper.find('form').exists()).toBe(false)
      expect(wrapper.find('p[data-first-run-foot]').exists()).toBe(false)
    })
  })
})
