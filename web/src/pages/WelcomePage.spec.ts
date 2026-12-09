import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import WelcomePage from './WelcomePage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = (mode: 'oidc' | 'local') => ({ version: '0.1.0', mode, issuerHost: mode === 'oidc' ? 'keycloak.example.com' : '', quorum: { first: '0.18.0', last: '0.19.0' }, cspReportOnly: false })
const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, noAdmin: false })
const project = { slug: 'example-project', name: 'example-project', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

let fake: ReturnType<typeof fakePlatform>

async function page(mode: 'oidc' | 'local' = 'oidc') {
  useSession().config.value = config(mode)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: WelcomePage }, { path: '/projects/:project', name: 'dashboard', component: { render: () => null } }],
  })
  await router.push('/')
  // The shell loads the list, once, before any page reads it.
  await useProjects().load()
  const wrapper = mount(WelcomePage, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [] })
})

describe('welcomePage', () => {
  describe('for an admin, while there is no project', () => {
    beforeEach(() => {
      useSession().me.value = person('admin', ['projects.write'])
    })

    it('says how to add the first repository and upload its first result', async () => {
      const { wrapper } = await page()

      expect(wrapper.find('h1').text()).toBe('Welcome. No project yet.')
      const text = wrapper.text()
      expect(text).toContain('1. Add a repository: https://<host>/<owner>/<name>')
      expect(wrapper.findAll('label').map(label => label.text())).toEqual(['Repository', 'Name', 'Slug', 'Default branch'])
      expect(wrapper.find('button[type="submit"]').text()).toBe('Add the project')
      expect(text).toContain('2. Upload a first result: run quorum with -f json, then drop the file on Upload.')
      expect(text).toContain('Reads results of quorum 0.18.0 to 0.19.0 · your sign-in: keycloak.example.com')
      expect((wrapper.findAll('input')[3]!.element).value).toBe('main')
    })

    it('names the release once while the platform reads one alone', async () => {
      const { wrapper } = await page()
      useSession().config.value = { ...config('oidc'), quorum: { first: '0.18.0', last: '0.18.0' } }
      await flushPromises()

      expect(wrapper.text()).toContain('Reads results of quorum 0.18.0 · your sign-in: keycloak.example.com')
    })

    it('says the sign-in is a one-time code in the local mode', async () => {
      const { wrapper } = await page('local')

      expect(wrapper.text()).toContain('your sign-in: a one-time code on this machine')
    })

    it('prefills the name and the slug from the repository, in lower case, until a person writes their own', async () => {
      const { wrapper } = await page()
      const [repository, name, slug] = wrapper.findAll('input')

      await repository!.setValue('https://github.com/Example/Project')
      expect(name!.element.value).toBe('example-project')
      expect(slug!.element.value).toBe('example-project')

      await slug!.setValue('mine')
      await repository!.setValue('https://github.com/Example/Other')
      expect(name!.element.value).toBe('example-other')
      expect(slug!.element.value).toBe('mine')
    })

    it('adds the project with what the fields hold, and goes to its dashboard once the list holds it', async () => {
      fake.answer('POST /v1/projects', { status: 201, body: project })
      const { wrapper, router } = await page()
      const [repository] = wrapper.findAll('input')
      await repository!.setValue('https://github.com/example/project')
      fake.answer('GET /v1/projects', { body: [project] })

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: 'https://github.com/example/project', name: 'example-project', slug: 'example-project', defaultBranch: 'main' })
      expect(useProjects().list.value?.map(listed => listed.slug)).toEqual(['example-project'])
      expect(router.currentRoute.value.fullPath).toBe('/projects/example-project')
    })

    it('shows a refusal as the platform\'s title', async () => {
      fake.answer('POST /v1/projects', problem(409, 'project.slug-taken', 'Another project of the organization is called example-project.'))
      const { wrapper } = await page()
      await wrapper.findAll('input')[0]!.setValue('https://github.com/example/project')

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').text()).toBe('Another project of the organization is called example-project.')
    })
  })

  it('tells anyone else that an admin adds the first repository', async () => {
    useSession().me.value = person('viewer', ['projects.read'])

    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Welcome. No project yet: an admin adds the first repository.')
    expect(wrapper.find('form').exists()).toBe(false)
  })

  it('leaves the address alone once there is a project, since the overview owns it', async () => {
    useSession().me.value = person('admin', ['projects.write'])
    fake.answer('GET /v1/projects', { body: [project] })

    const { router } = await page()

    expect(router.currentRoute.value.fullPath).toBe('/')
  })

  it('says what did not load, and how to go on', async () => {
    useSession().me.value = person('admin', ['projects.write'])
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request 9.'))

    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Something went wrong on the platform\'s side; its log holds request 9. Reload to try again.')
    expect(wrapper.find('[role="alert"] button').text()).toBe('Reload')
  })

  it('draws a word a person typed in the title as the text it is, never as the character', async () => {
    useSession().me.value = person('admin', ['projects.write'])
    fake.answer('GET /v1/projects', problem(409, 'project.slug-taken', `Another project is called ex${String.fromCharCode(0x202E)}ample.`))

    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Another project is called ex<U+202E>ample. Reload to try again.')
  })
})
