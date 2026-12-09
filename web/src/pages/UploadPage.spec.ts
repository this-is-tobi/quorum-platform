import type { RouteRecordRaw } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { Select } from '~/components/ui/select'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import UploadPage from './UploadPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, noAdmin: false })
const project = { slug: 'example-project', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const triager = person('triager', ['runs.upload'])
const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const stored = {
  status: 'read',
  duplicate: false,
  run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: range, view: 'full' },
  profiles: [{ profile: 'security', kept: 3, new: 2, seen: 1, unreviewed: 4, discarded: 5 }],
}

let fake: ReturnType<typeof fakePlatform>

// The run's page, as the app's router names it, for the link to a stored run.
const runRoute: RouteRecordRaw = { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } }

async function page(path = '/upload') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/upload', name: 'upload-chooser', component: UploadPage },
      { path: '/projects/:project/upload', name: 'upload', component: UploadPage },
      { path: '/', component: { render: () => null } },
      runRoute,
    ],
  })
  await router.push(path)
  // The shell loads the list, once, before any page reads it.
  await useProjects().load()
  const wrapper = mount(UploadPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, router }
}

function choose(wrapper: Awaited<ReturnType<typeof page>>['wrapper'], file: File) {
  const input = wrapper.find('input[type="file"]')
  Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
  return input.trigger('change')
}

const file = (text = '{"meta":{}}', name = 'result.json') => new File([text], name, { type: 'application/json' })

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useProjects().reset()
  useSession().me.value = triager
  fake.answer('GET /v1/projects', { body: [project] })
})

describe('uploadPage', () => {
  it('asks for a result, with a field for the project, a zone and a button', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Upload a result')
    expect(wrapper.text()).toContain('Run quorum anywhere with -f json, then drop its result here, or choose the file.')
    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: example-project')
    expect(wrapper.find('[data-testid="drop-zone"]').text()).toContain('Drop result.json here')
    expect(wrapper.findAll('button').map(button => button.text())).toContain('Choose a file')
  })

  it('takes its project from the address when the route has one, and moves the address with a choice', async () => {
    fake.answer('GET /v1/projects', { body: [project, { ...project, slug: 'other-project', name: 'Other' }] })
    const { wrapper, router } = await page('/projects/other-project/upload')

    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: other-project')

    wrapper.findComponent(Select).vm.$emit('update:modelValue', 'example-project')
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/upload')
    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: example-project')
  })

  it('draws no form for a project of the address the list does not hold: it says so, and leads to the chooser', async () => {
    fake.answer('GET /v1/projects', { body: [project] })
    const { wrapper, router } = await page(`/projects/gh${encodeURIComponent(String.fromCharCode(0x202E))}ost/upload`)

    expect(wrapper.find('[role="combobox"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('No such project: gh<U+202E>ost is not one you can upload to.')
    const link = wrapper.find('a')
    expect(link.text()).toBe('Choose a project')
    expect(link.attributes('href')).toBe('/upload')
    expect(router.currentRoute.value.fullPath).toBe(`/projects/gh${encodeURIComponent(String.fromCharCode(0x202E))}ost/upload`)
    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(0)
  })

  it('preselects the project of the address when the list holds it', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, slug: 'first-project', name: 'First' }, project] })
    const { wrapper } = await page('/projects/example-project/upload')

    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: example-project')
    expect(wrapper.text()).not.toContain('No such project')
  })

  describe('with an archived project', () => {
    const archived = { ...project, slug: 'archived-project', name: 'Archived', archivedAt: '2026-12-02T09:00:00Z' }

    it('offers a project that takes results by default, and none that is archived in the chooser', async () => {
      fake.answer('GET /v1/projects', { body: [archived, project] })

      const { wrapper } = await page()

      expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: example-project')
      expect(wrapper.findComponent(Select).props('options')).toEqual(['example-project'])
    })

    it('keeps the archived project of the address, so that the platform\'s refusal says why', async () => {
      fake.answer('GET /v1/projects', { body: [archived, project] })

      const { wrapper } = await page('/projects/archived-project/upload')

      expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: archived-project')
      expect(wrapper.text()).not.toContain('is not a project')
    })
  })

  it('leaves the address alone at /upload, whichever project is chosen', async () => {
    fake.answer('GET /v1/projects', { body: [project, { ...project, slug: 'other-project', name: 'Other' }] })
    const { wrapper, router } = await page()

    wrapper.findComponent(Select).vm.$emit('update:modelValue', 'other-project')
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe('/upload')
    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: other-project')
  })

  it('tells a person whose role cannot upload which can, in place of the zone', async () => {
    useSession().me.value = person('viewer', ['runs.read'])

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('Your role, viewer, cannot upload: a triager or an admin can.')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
  })

  it('sends a chosen file to the chosen project, and shows its run\'s lines', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const lines = wrapper.findAll('[role="status"] p').map(p => p.text())
    expect(lines).toEqual([
      'Stored run #7 of example-project: range aaaaaaa...ccccccc, quorum 0.18.0, a full result.',
      'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
      'Open run #7',
    ])
    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(1)
  })

  it('reads the shell\'s list again once a result is stored, so that no page says the project has no run', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()
    expect(useProjects().list.value?.[0]?.counts?.lastRun).toBeUndefined()

    fake.answer('GET /v1/projects', { body: [{ ...project, counts: { open: { count: 3 }, undecided: { count: 3 }, lastRun: { number: 7, receivedAt: '2026-12-07T10:00:00Z', status: 'read' } } }] })
    await choose(wrapper, file())
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(2)
    expect(useProjects().list.value?.[0]?.counts?.lastRun?.number).toBe(7)
  })

  it('says what it is doing while it does it', async () => {
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => { release = resolve })
    platform.current = async (request) => {
      if (request.method === 'POST') {
        await held
      }
      return fake.fetch(request)
    }
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()

    await choose(wrapper, file('x'.repeat(1536)))
    await vi.waitFor(() => expect(wrapper.find('[role="status"]').text()).toBe('Uploading 1.5 KiB…'))

    release()
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')
  })

  it('links the run in the project the result went to, whatever the select holds since', async () => {
    fake.answer('GET /v1/projects', { body: [project, { ...project, slug: 'other-project', name: 'Other' }] })
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()
    await choose(wrapper, file())
    await flushPromises()

    wrapper.findComponent(Select).vm.$emit('update:modelValue', 'other-project')
    await flushPromises()

    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project: other-project')
    expect(wrapper.find('[role="status"] a').attributes('href')).toBe('/projects/example-project/runs/7')
  })

  it('takes no other file while an upload runs: the zone, the button and the project wait for its answer', async () => {
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => { release = resolve })
    let posted = 0
    platform.current = async (request) => {
      if (request.method === 'POST') {
        posted += 1
        await held
      }
      return fake.fetch(request)
    }
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()
    const zone = wrapper.find('[data-testid="drop-zone"]')
    const button = () => wrapper.findAll('button').find(found => found.text() === 'Choose a file')!

    await choose(wrapper, file('x'.repeat(1536)))
    await vi.waitFor(() => expect(wrapper.find('[role="status"]').text()).toBe('Uploading 1.5 KiB…'))

    expect(zone.attributes('aria-disabled')).toBe('true')
    expect(button().attributes('disabled')).toBeDefined()
    expect(wrapper.find('[role="combobox"]').attributes('disabled')).toBeDefined()
    const drop = new Event('drop', { bubbles: true, cancelable: true })
    Object.defineProperty(drop, 'dataTransfer', { value: { files: [file()] } })
    zone.element.dispatchEvent(drop)
    await choose(wrapper, file())
    await flushPromises()
    expect(posted).toBe(1)

    release()
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')
    expect(zone.attributes('aria-disabled')).toBe('false')
    expect(button().attributes('disabled')).toBeUndefined()
    expect(wrapper.find('[role="combobox"]').attributes('disabled')).toBeUndefined()
  })

  it('shows a duplicate as the nothing it changed', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 200, body: { status: 'duplicate', duplicate: true, run: stored.run, profiles: [] } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('This result is run #7 already: it was stored once, and nothing changed.')
  })

  it('shows the note of a result stored unread as the platform sent it', async () => {
    const note = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.'
    fake.answer('POST /v1/projects/example-project/runs', { status: 202, body: { status: 'stored-unread', duplicate: false, run: { number: 8, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe(note)
  })

  it.each([
    ['upload.not-json', 422, 'The file is not JSON.'],
    ['upload.older-release', 422, 'The result is of quorum 0.17.0, older than 0.18.0, the first release this platform reads: review again with quorum 0.18.0 or later.'],
    ['upload.busy', 429, 'The platform is reading 4 results already: try again in a few seconds.'],
  ])('shows a refusal, %s, as the platform\'s title', async (code, status, title) => {
    fake.answer('POST /v1/projects/example-project/runs', problem(status, code, title))
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe(`Refused: ${title}`)
  })

  it('composes the one sentence the app writes when the platform denies the upload', async () => {
    fake.answer('POST /v1/projects/example-project/runs', problem(403, 'authz.denied', 'Your role cannot do this.'))
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('Refused: Your role, triager, cannot upload: a triager or an admin can.')
  })

  it('says an upload did not reach the platform, with the message of what failed', async () => {
    platform.current = async (request) => {
      if (request.method === 'POST') {
        throw new TypeError('Failed to fetch')
      }
      return fake.fetch(request)
    }
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('The upload did not reach the platform: Failed to fetch. Try again.')
  })

  it('uploads a dropped file, and draws its name as the text it is', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()
    const zone = wrapper.find('[data-testid="drop-zone"]')

    await zone.trigger('dragover')
    expect(zone.classes()).toContain('border-link')
    const drop = new Event('drop', { bubbles: true, cancelable: true })
    Object.defineProperty(drop, 'dataTransfer', { value: { files: [file()] } })
    zone.element.dispatchEvent(drop)
    await flushPromises()

    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(1)
    expect(zone.classes()).not.toContain('border-link')
  })

  it('leads to the first run while there is no project', async () => {
    fake.answer('GET /v1/projects', { body: [] })

    const { router } = await page()

    expect(router.currentRoute.value.fullPath).toBe('/')
  })

  it('says what did not load, and how to go on', async () => {
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request 9.'))

    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Something went wrong on the platform\'s side; its log holds request 9. Reload to try again.')
    expect(wrapper.find('[role="alert"] button').text()).toBe('Reload')
  })

  it('draws a word a person typed in the title as the text it is, never as the character', async () => {
    fake.answer('GET /v1/projects', problem(409, 'project.slug-taken', `Another project is called ex${String.fromCharCode(0x202E)}ample.`))

    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Another project is called ex<U+202E>ample. Reload to try again.')
  })
})
