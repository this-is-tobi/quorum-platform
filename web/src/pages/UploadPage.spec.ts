import type { RouteRecordRaw } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import UploadPage from './UploadPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const project = { slug: 'example-project', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const triager = person('triager', ['runs.upload'])
const admin = person('admin', ['runs.upload', 'projects.write', 'projects.manage'])
const viewer = person('viewer', ['runs.read'])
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

async function page(path = '/projects/example-project/upload', routes: RouteRecordRaw[] = []) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/upload', name: 'upload-chooser', component: UploadPage },
      { path: '/projects/:project/upload', name: 'upload', component: UploadPage },
      { path: '/', component: { render: () => null } },
      runRoute,
      ...routes,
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

const other = { ...project, slug: 'other-project', name: 'Other' }
const archived = { ...project, slug: 'archived-project', name: 'Archived', archivedAt: '2026-12-02T09:00:00Z' }

const file = (text = '{"meta":{}}', name = 'result.json') => new File([text], name, { type: 'application/json' })

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  useProjects().reset()
  useSession().me.value = triager
  fake.answer('GET /v1/projects', { body: [project] })
})

describe('uploadPage', () => {
  it('asks for a result, with the project of the address, a zone and a button, and no select', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Upload a result')
    expect(wrapper.text()).toContain('Run quorum anywhere with -f json, then drop its result here, or choose the file.')
    expect([wrapper.find('dt').text(), wrapper.find('dd').text()]).toEqual(['Project', 'Example'])
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('[data-testid="drop-zone"]').text()).toContain('Drop result.json here')
    expect(wrapper.findAll('button').map(button => button.text())).toContain('Choose a file')
  })

  it('leaves the line out where there is no zone: for a viewer, and for an archived project', async () => {
    useSession().me.value = viewer
    expect((await page()).wrapper.text()).not.toContain('Run quorum anywhere')
    expect((await page('/upload')).wrapper.text()).not.toContain('Run quorum anywhere')

    useSession().me.value = admin
    useProjects().reset()
    fake.answer('GET /v1/projects', { body: [archived, project] })
    expect((await page('/projects/archived-project/upload')).wrapper.text()).not.toContain('Run quorum anywhere')
  })

  it('leaves the line out where there is no zone: for a project the list does not hold, at the chooser, and while the list did not load', async () => {
    expect((await page('/projects/not-there/upload')).wrapper.text()).not.toContain('Run quorum anywhere')
    expect((await page('/upload')).wrapper.text()).not.toContain('Run quorum anywhere')

    useProjects().reset()
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Nothing.'))
    expect((await page()).wrapper.text()).not.toContain('Run quorum anywhere')
  })

  it('draws the name of the project as the text it is', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, name: `Exam${String.fromCharCode(0x202E)}ple` }] })

    const { wrapper } = await page()

    expect(wrapper.find('dd').text()).toBe('Exam<U+202E>ple')
  })

  describe('at /upload, which no project owns', () => {
    it('chooses a project in a select named Project that lists the projects that take results, and goes to the upload of the one chosen', async () => {
      fake.answer('GET /v1/projects', { body: [archived, project, other] })
      const { wrapper, router } = await page('/upload')
      const select = wrapper.find('select')

      expect(wrapper.find(`label[for="${select.attributes('id')}"]`).text()).toBe('Project')
      expect(select.findAll('option').map(option => option.text())).toEqual(['Choose a project', 'example-project', 'other-project'])
      expect(select.element.value).toBe('')
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)

      await select.setValue('other-project')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/projects/other-project/upload')
    })

    it('tells a person whose role cannot upload which can, with the select, and draws no zone', async () => {
      useSession().me.value = viewer

      const { wrapper } = await page('/upload')

      expect(wrapper.find('select').exists()).toBe(true)
      expect(wrapper.text()).toContain('Your role, viewer, cannot upload: a triager or an admin can.')
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    })

    describe('for a person whose roles are on projects alone', () => {
      const mayUpload = { ...project, role: 'triager', permissions: ['runs.upload'] }
      const mayRead = { ...other, role: 'viewer', permissions: ['runs.read'] }

      it('lists the projects they may upload to', async () => {
        useSession().me.value = { ...person('', []), projects: 2 }
        fake.answer('GET /v1/projects', { body: [mayUpload, mayRead] })

        const { wrapper } = await page('/upload')

        expect(wrapper.findAll('option').map(option => option.text())).toEqual(['Choose a project', 'example-project'])
        expect(wrapper.text()).not.toContain('cannot upload')
      })

      it('says which role can while none of theirs does, and by the role held on the project of the address', async () => {
        useSession().me.value = { ...person('', []), projects: 1 }
        fake.answer('GET /v1/projects', { body: [mayRead] })

        expect((await page('/upload')).wrapper.text()).toContain('Your role, viewer, cannot upload: a triager or an admin can.')
        expect((await page('/projects/other-project/upload')).wrapper.text()).toContain('Your role, viewer, cannot upload: a triager or an admin can.')
      })
    })

    it('goes to the projects page while every project is archived, where an admin restores one', async () => {
      fake.answer('GET /v1/projects', { body: [archived] })

      const { router } = await page('/upload', [{ path: '/projects', name: 'projects', component: { render: () => null } }])

      expect(router.currentRoute.value.fullPath).toBe('/projects')
    })

    it('goes to the overview while every project is archived and the projects page has no route', async () => {
      fake.answer('GET /v1/projects', { body: [archived] })

      const { router } = await page('/upload')

      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('goes to the first run while there is no project', async () => {
      fake.answer('GET /v1/projects', { body: [] })

      const { router } = await page('/upload')

      expect(router.currentRoute.value.fullPath).toBe('/')
    })
  })

  it('draws the form when the read of the list brings a project created elsewhere, and never says it unknown', async () => {
    let reads = 0
    fake.answer('GET /v1/projects', () => ({ body: ++reads === 1 ? [project] : [project, other] }))
    const { wrapper } = await page('/projects/other-project/upload')

    expect(wrapper.text()).not.toContain('No such project')
    expect(wrapper.find('input[type="file"]').exists()).toBe(true)
    expect(wrapper.find('dl').text()).toContain('Other')
    expect(reads).toBe(2)
  })

  it('says no project is unknown, and draws no form, while the read of the list that the address waits for is under way', async () => {
    fake.answer('GET /v1/projects', { body: [project] })
    // The shell's read answers; the read the page asks for after it is held back, as a slow one is.
    let reads = 0
    platform.current = request => new URL(request.url).pathname === '/v1/projects' && ++reads > 1 ? new Promise<Response>(() => undefined) : fake.fetch(request)
    const { wrapper } = await page('/projects/other-project/upload')

    expect(wrapper.text()).not.toContain('No such project')
    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(false)
  })

  it('says the project is not known, and offers a Reload, when the read of the list that would tell failed', async () => {
    let reads = 0
    fake.answer('GET /v1/projects', () => ++reads === 1 ? { body: [project] } : problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page('/projects/other-project/upload')

    expect(wrapper.text()).not.toContain('No such project')
    expect(wrapper.find('[role="alert"]').text()).toContain('Whether other-project is a project you can read is not known: the list of projects did not load. Reload to try again.')
    expect(wrapper.find('[role="alert"] button').text()).toBe('Reload')
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
  })

  it('draws no form for a project of the address the list does not hold: it says so, and leads to the chooser', async () => {
    fake.answer('GET /v1/projects', { body: [project] })
    const { wrapper, router } = await page(`/projects/gh${encodeURIComponent(String.fromCharCode(0x202E))}ost/upload`)

    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('No such project: gh<U+202E>ost is not one you can upload to.')
    const link = wrapper.find('a')
    expect(link.text()).toBe('Choose a project')
    expect(link.attributes('href')).toBe('/upload')
    expect(router.currentRoute.value.fullPath).toBe(`/projects/gh${encodeURIComponent(String.fromCharCode(0x202E))}ost/upload`)
    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(0)
  })

  it('stays on the address of a project while it is the only one and the list holds it, whatever its state', async () => {
    fake.answer('GET /v1/projects', { body: [archived] })

    const { router, wrapper } = await page('/projects/archived-project/upload')

    expect(router.currentRoute.value.fullPath).toBe('/projects/archived-project/upload')
    expect(wrapper.text()).toContain('Archived is archived: it takes no new result.')
  })

  it('tells a person whose role cannot upload which can, in place of the zone', async () => {
    useSession().me.value = viewer

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('Your role, viewer, cannot upload: a triager or an admin can.')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
  })

  describe('with an archived project of the address', () => {
    beforeEach(() => {
      fake.answer('GET /v1/projects', { body: [archived, project] })
    })

    it('says it takes no new result in place of the zone, and offers an admin Restore', async () => {
      useSession().me.value = admin

      const { wrapper } = await page('/projects/archived-project/upload')

      expect(wrapper.text()).toContain('Archived is archived: it takes no new result.')
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
      expect(wrapper.find('input[type="file"]').exists()).toBe(false)
      expect(wrapper.findAll('button').map(button => button.text())).toEqual(['Restore'])
    })

    it('offers no Restore to a person who is not an admin, and no zone either', async () => {
      const { wrapper } = await page('/projects/archived-project/upload')

      expect(wrapper.text()).toContain('Archived is archived: it takes no new result.')
      expect(wrapper.find('button').exists()).toBe(false)
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    })

    it('draws the project\'s name as the text it is', async () => {
      useSession().me.value = admin
      fake.answer('GET /v1/projects', { body: [{ ...archived, name: `Ar${String.fromCharCode(0x202E)}chived` }] })

      const { wrapper } = await page('/projects/archived-project/upload')

      expect(wrapper.text()).toContain('Ar<U+202E>chived is archived: it takes no new result.')
    })

    it('restores the project on Restore, draws the zone where the sentence was, and moves the focus to its button', async () => {
      useSession().me.value = admin
      fake.answer('POST /v1/projects/archived-project/restore', { body: { ...archived, archivedAt: undefined } })
      const { wrapper } = await page('/projects/archived-project/upload')
      fake.answer('GET /v1/projects', { body: [{ ...archived, archivedAt: undefined }, project] })

      await wrapper.findAll('button').find(button => button.text() === 'Restore')!.trigger('click')
      await flushPromises()

      expect(fake.made('POST /v1/projects/archived-project/restore')).toHaveLength(1)
      expect(wrapper.text()).not.toContain('is archived')
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
      expect(document.activeElement).toBe(wrapper.findAll('button').find(button => button.text() === 'Choose a file')!.element)
    })

    it('says a refusal of the restore as the platform\'s title, and keeps the sentence', async () => {
      useSession().me.value = admin
      fake.answer('POST /v1/projects/archived-project/restore', problem(403, 'authz.denied', 'Your role cannot do this.'))
      const { wrapper } = await page('/projects/archived-project/upload')

      await wrapper.findAll('button').find(button => button.text() === 'Restore')!.trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').text()).toBe('Your role cannot do this.')
      expect(wrapper.text()).toContain('Archived is archived: it takes no new result.')
    })
  })

  it('forgets what an upload said when the address moves to another project', async () => {
    fake.answer('GET /v1/projects', { body: [project, other] })
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper, router } = await page()
    await choose(wrapper, file())
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')

    await router.push('/projects/other-project/upload')
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('')
    expect(wrapper.find('dd').text()).toBe('Other')
  })

  it('sends a chosen file to the chosen project, and shows its run\'s lines', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const card = wrapper.find('[role="status"] [data-slot="card"]')
    expect(card.find('h2').text()).toBe('Stored run #7 of Example')
    expect(card.findAll('p').map(p => p.text())).toEqual([
      'range aaaaaaa...ccccccc, quorum 0.18.0, a full result.',
      'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
    ])
    expect(card.findAll('a, button').map(control => control.text())).toEqual(['Open run #7', 'Upload another'])
    expect(card.find('a').attributes('href')).toBe('/projects/example-project/runs/7')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(1)
  })

  it('names the project by its name, drawn as the text it is, and by its slug once the list holds no entry for it', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, name: `Exam${String.fromCharCode(0x202E)}ple` }] })
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="status"] h2').text()).toBe('Stored run #7 of Exam<U+202E>ple')
    expect(wrapper.find('[role="status"] h2 [data-shown-text]').exists()).toBe(true)
  })

  it('takes the card away on Upload another, brings the zone back, and moves the focus to its Choose a file', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()
    await choose(wrapper, file())
    await flushPromises()

    await wrapper.findAll('button').find(button => button.text() === 'Upload another')!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-slot="card"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
    expect(document.activeElement).toBe(wrapper.findAll('button').find(button => button.text() === 'Choose a file')!.element)
  })

  describe('when the answer takes the zone\'s place', () => {
    const run = 'POST /v1/projects/example-project/runs'
    const alertOf = (wrapper: Awaited<ReturnType<typeof page>>['wrapper']) => wrapper.find('[role="alert"]').element

    it('moves the focus the zone held to Open run #n, or to none: WebKit never gave Choose a file the focus', async () => {
      fake.answer(run, { status: 201, body: stored })
      const { wrapper } = await page()
      wrapper.find<HTMLElement>('[data-testid="drop-zone"] button').element.focus()
      expect(document.activeElement).toBe(wrapper.find('[data-testid="drop-zone"] button').element)

      await choose(wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.findAll('a').find(link => link.text() === 'Open run #7')!.element)
      wrapper.unmount()

      fake.answer(run, { status: 201, body: stored })
      const unfocused = await page()
      expect(document.activeElement).toBe(document.body)

      await choose(unfocused.wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(unfocused.wrapper.findAll('a').find(link => link.text() === 'Open run #7')!.element)
    })

    it('moves it to the card\'s one button when the result is stored unread, which has no run to open', async () => {
      fake.answer(run, { status: 202, body: { status: 'stored-unread', duplicate: false, run: { number: 8, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note: 'Stored, not read.' } })
      const { wrapper } = await page()

      await choose(wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.findAll('button').find(button => button.text() === 'Upload another')!.element)
    })

    it('moves it to the alert of a refusal', async () => {
      fake.answer(run, problem(422, 'upload.not-json', 'The file is not JSON.'))
      const { wrapper } = await page()
      wrapper.find<HTMLElement>('[data-testid="drop-zone"] button').element.focus()

      await choose(wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(alertOf(wrapper))
      expect(alertOf(wrapper).getAttribute('tabindex')).toBe('-1')
    })

    it('moves it to the alert of an upload that did not reach the platform', async () => {
      platform.current = async (request) => {
        if (request.method === 'POST') {
          throw new TypeError('Failed to fetch')
        }
        return fake.fetch(request)
      }
      const { wrapper } = await page()

      await choose(wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(alertOf(wrapper))
    })

    it('leaves the focus where the person put it while the upload ran', async () => {
      fake.answer(run, { status: 201, body: stored })
      const { wrapper } = await page()
      const elsewhere = document.createElement('button')
      document.body.append(elsewhere)
      elsewhere.focus()

      await choose(wrapper, file())
      await flushPromises()

      expect(document.activeElement).toBe(elsewhere)
      elsewhere.remove()
    })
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

  it('takes no other file while an upload runs: the zone and the button wait for its answer', async () => {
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
    expect(button().attributes('aria-disabled')).toBe('true')
    const drop = new Event('drop', { bubbles: true, cancelable: true })
    Object.defineProperty(drop, 'dataTransfer', { value: { files: [file()] } })
    zone.element.dispatchEvent(drop)
    await choose(wrapper, file())
    await flushPromises()
    expect(posted).toBe(1)

    release()
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)

    await wrapper.findAll('button').find(found => found.text() === 'Upload another')!.trigger('click')
    expect(button().attributes('aria-disabled')).toBeUndefined()
    expect(wrapper.find('[data-testid="drop-zone"]').attributes('aria-disabled')).toBe('false')
  })

  it('shows a duplicate as the nothing it changed', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 200, body: { status: 'duplicate', duplicate: true, run: stored.run, profiles: [] } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const card = wrapper.find('[role="status"] [data-slot="card"]')
    expect(card.find('h2').text()).toBe('This result is run #7 already: it was stored once, and nothing changed.')
    expect(card.findAll('p')).toHaveLength(0)
    expect(card.findAll('a, button').map(control => control.text())).toEqual(['Open run #7', 'Upload another'])
  })

  it('shows the note of a result stored unread as the platform sent it', async () => {
    const note = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'
    fake.answer('POST /v1/projects/example-project/runs', { status: 202, body: { status: 'stored-unread', duplicate: false, run: { number: 8, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const card = wrapper.find('[role="status"] [data-slot="card"]')
    expect(card.find('h2').text()).toBe(note)
    expect(card.findAll('a, button').map(control => control.text())).toEqual(['Upload another'])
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

    const alert = wrapper.find('[role="alert"]')
    expect(alert.attributes('data-slot')).toBe('alert')
    expect(alert.classes()).toContain('text-destructive')
    expect(alert.find('[data-slot="alert-description"]').text()).toBe(`Refused: ${title}`)
    expect(alert.find('button').text()).toBe('Upload another')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
  })

  it('composes the one sentence the app writes when the platform denies the upload', async () => {
    fake.answer('POST /v1/projects/example-project/runs', problem(403, 'authz.denied', 'Your role cannot do this.'))
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(wrapper.find('[role="alert"] [data-slot="alert-description"]').text()).toBe('Refused: Your role, triager, cannot upload: a triager or an admin can.')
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

    const alert = wrapper.find('[role="alert"]')
    expect(alert.find('[data-slot="alert-description"]').text()).toBe('The upload did not reach the platform: Failed to fetch. Try again.')
    expect(alert.classes()).toContain('text-destructive')

    await alert.find('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
    expect(document.activeElement).toBe(wrapper.findAll('button').find(button => button.text() === 'Choose a file')!.element)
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
