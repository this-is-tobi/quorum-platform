import type { RouteRecordRaw } from 'vue-router'
import type { Answer } from '~/test/platform'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import ArchiveBanner from '~/components/ArchiveBanner.vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { onSessionEnded } from '~/lib/api'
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

// The settings of a project, for the way to what CI sends.
const settingsRoute: RouteRecordRaw = { path: '/projects/:project/settings', name: 'project-settings', component: { render: () => null } }
// The run's page, as the app's router names it, for the link to a stored run.
const runRoute: RouteRecordRaw = { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } }

async function page(path = '/projects/example-project/upload', routes: RouteRecordRaw[] = [], root: object = UploadPage) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/upload', name: 'upload-chooser', component: UploadPage },
      { path: '/projects/:project/upload', name: 'upload', component: UploadPage },
      { path: '/', component: { render: () => null } },
      settingsRoute,
      runRoute,
      ...routes,
    ],
  })
  await router.push(path)
  // The shell loads the list, once, before any page reads it.
  await useProjects().load()
  const wrapper = mount(root, { global: { plugins: [router] }, attachTo: document.body })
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

type Page = Awaited<ReturnType<typeof page>>['wrapper']
const lead = (wrapper: Page) => wrapper.find('header p')
const ciLink = (wrapper: Page) => wrapper.findAll('a').find(link => link.text() === 'set it up')
const answer = (wrapper: Page) => wrapper.find('[role="status"] [data-answer]')
const profileLines = (wrapper: Page) => answer(wrapper).findAll('li')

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
  it('asks for a result under a title and a lead whose last three words lead to the project\'s results from CI', async () => {
    useSession().me.value = admin
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Upload a result')
    expect(lead(wrapper).text()).toBe('Run quorum anywhere, then drop the file it wrote. CI can send results with no upload: set it up.')
    expect(ciLink(wrapper)!.attributes('href')).toBe('/projects/example-project/settings#results-from-ci')
    // The bar says which project this is: the page does not say it again, and offers no other.
    expect(wrapper.find('dl').exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(false)
  })

  it('leads nobody to a page that would refuse them: who may not manage CI\'s trust reads the first sentence alone, and so does who has no project yet', async () => {
    const { wrapper } = await page()
    expect(lead(wrapper).text()).toBe('Run quorum anywhere, then drop the file it wrote.')
    expect(ciLink(wrapper)).toBeUndefined()
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)

    useSession().me.value = admin
    useProjects().reset()
    fake.answer('GET /v1/projects', { body: [project, other] })
    const chooser = await page('/upload')
    expect(lead(chooser.wrapper).text()).toBe('Run quorum anywhere, then drop the file it wrote.')
    expect(ciLink(chooser.wrapper)).toBeUndefined()
  })

  it('writes the command against the project\'s own default branch, and against main where the branch is no name a shell takes as one', async () => {
    for (const [branch, named] of [['trunk', 'trunk'], ['$(id)', 'main']]) {
      useProjects().reset()
      fake.answer('GET /v1/projects', { body: [{ ...project, defaultBranch: branch }] })
      const { wrapper } = await page()

      expect(wrapper.find('section[aria-labelledby="upload-make"] pre').element.textContent).toBe(`git diff origin/${named}...HEAD \\\n  | quorum -f json > result.json`)
      wrapper.unmount()
    }
  })

  it('draws a zone with a half circle of free seats, which a screen reader passes over, the words and the button', async () => {
    const { wrapper } = await page()
    const zone = wrapper.find('[data-testid="drop-zone"]')

    expect(zone.find('figure').attributes('aria-hidden')).toBe('true')
    expect(zone.findAll('svg > g').length).toBeGreaterThan(0)
    expect(zone.text()).toContain('Drop result.json here')
    expect(zone.findAll('button').map(button => button.text())).toEqual(['Choose a file'])
    expect(zone.classes()).toContain('border-dashed')
  })

  it('says beside the zone how to make a result, with the command to copy and which releases are read', async () => {
    const { wrapper } = await page()
    const beside = wrapper.find('section[aria-labelledby="upload-make"]')

    expect(beside.find('h2#upload-make').text()).toBe('To make one')
    const command = beside.find('pre')
    expect(command.element.textContent).toBe('git diff origin/main...HEAD \\\n  | quorum -f json > result.json')
    expect([command.attributes('role'), command.attributes('aria-label'), command.attributes('tabindex')]).toEqual(['region', 'The command', '0'])
    expect(beside.find('p').text()).toBe('A result quorum 0.18.0 to 0.22.x wrote is read. A newer release\'s is stored, and read once the platform is updated.')
  })

  it('names no release while the config that holds the range has not arrived', async () => {
    useSession().config.value = null
    const { wrapper } = await page()

    expect(wrapper.find('section[aria-labelledby="upload-make"] p').exists()).toBe(false)
    expect(wrapper.find('section[aria-labelledby="upload-make"] pre').exists()).toBe(true)
  })

  it('leaves the lead and the way to make a result out where there is no zone: for a viewer, and for an archived project', async () => {
    useSession().me.value = viewer
    for (const path of ['/projects/example-project/upload', '/upload']) {
      const { wrapper } = await page(path)
      expect(wrapper.text()).not.toContain('Run quorum anywhere')
      expect(wrapper.text()).not.toContain('To make one')
    }

    useSession().me.value = admin
    useProjects().reset()
    fake.answer('GET /v1/projects', { body: [archived, project] })
    const { wrapper } = await page('/projects/archived-project/upload')
    expect(wrapper.text()).not.toContain('Run quorum anywhere')
    expect(wrapper.text()).not.toContain('To make one')
  })

  it('leaves them out for a project the list does not hold, and while the list did not load', async () => {
    expect((await page('/projects/not-there/upload')).wrapper.text()).not.toContain('Run quorum anywhere')

    useProjects().reset()
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Nothing.'))
    expect((await page()).wrapper.text()).not.toContain('Run quorum anywhere')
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
      // No project is in the address yet, so the lead has its first sentence alone.
      expect(lead(wrapper).text()).toBe('Run quorum anywhere, then drop the file it wrote.')
      expect(ciLink(wrapper)).toBeUndefined()
      expect(wrapper.find('section[aria-labelledby="upload-make"]').exists()).toBe(false)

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
    useSession().me.value = admin
    let reads = 0
    fake.answer('GET /v1/projects', () => ({ body: ++reads === 1 ? [project] : [project, other] }))
    const { wrapper } = await page('/projects/other-project/upload')

    expect(wrapper.text()).not.toContain('No such project')
    expect(wrapper.find('input[type="file"]').exists()).toBe(true)
    expect(ciLink(wrapper)!.attributes('href')).toBe('/projects/other-project/settings#results-from-ci')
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

      expect(wrapper.findComponent(ArchiveBanner).props('words')).toBe('Archived is archived: it takes no new result.')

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
    useSession().me.value = admin
    fake.answer('GET /v1/projects', { body: [project, other] })
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper, router } = await page()
    await choose(wrapper, file())
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')

    await router.push('/projects/other-project/upload')
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('')
    expect(ciLink(wrapper)!.attributes('href')).toBe('/projects/other-project/settings#results-from-ci')
  })

  it('sends a chosen file to the chosen project, and shows the run it became: its head, its source and a line for each profile', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: stored })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const sheet = answer(wrapper)
    expect(sheet.classes()).toContain('qp-sheet')
    expect(sheet.find('h2').text()).toBe('Stored run #7 of Example')
    expect(sheet.find('h2 + p').text()).toBe('range aaaaaaa...ccccccc, quorum 0.18.0, a full result.')
    expect(profileLines(wrapper)).toHaveLength(1)
    const [line] = profileLines(wrapper)
    expect(line!.text()).toContain('security')
    expect(line!.text()).toContain('3 kept, 2 new · 1 seen before · 4 unreviewed · 5 discarded')
    // A seat for each finding kept, as the run's page draws them, hidden from a screen reader since the words say it.
    expect(line!.findAll('[aria-hidden="true"] [data-seat]')).toHaveLength(3)
    expect(sheet.findAll('a, button').map(control => control.text())).toEqual(['Open run #7', 'Upload another'])
    expect(sheet.find('a').attributes('href')).toBe('/projects/example-project/runs/7')
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(1)
  })

  it('draws every profile\'s line as a bar on one scale once one kept past 14', async () => {
    const profiles = [{ profile: 'security', kept: 20, new: 2, seen: 18, unreviewed: 0, discarded: 0 }, { profile: 'code-review', kept: 5, new: 0, seen: 5, unreviewed: 0, discarded: 0 }, { profile: 'access', kept: 0, new: 0, seen: 0, unreviewed: 0, discarded: 0 }]
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: { ...stored, profiles } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(profileLines(wrapper).map(line => line.find('[data-bar]').exists())).toEqual([true, true, false])
    expect(profileLines(wrapper)[1]!.find('[data-bar]').attributes('style')).toBe('width: 25%;')
    expect(answer(wrapper).find('[data-seat]').exists()).toBe(false)
  })

  it('draws a profile\'s name, a result\'s own word, as the text it is', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 201, body: { ...stored, profiles: [{ ...stored.profiles[0]!, profile: `sec${String.fromCharCode(0x202E)}urity` }] } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    expect(profileLines(wrapper)[0]!.text()).toContain('sec<U+202E>urity')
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

    expect(wrapper.find('[data-answer]').exists()).toBe(false)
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

  it('takes no other file while an upload runs: the zone and its button give their place to the words, which swallow a drop', async () => {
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

    await choose(wrapper, file('x'.repeat(1536)))
    await vi.waitFor(() => expect(wrapper.find('[role="status"]').text()).toBe('Uploading 1.5 KiB…'))

    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
    const status = wrapper.find('[role="status"]')
    for (const type of ['dragover', 'drop']) {
      const event = new Event(type, { bubbles: true, cancelable: true })
      Object.defineProperty(event, 'dataTransfer', { value: { files: [file()] } })
      status.element.dispatchEvent(event)
      expect(event.defaultPrevented, type).toBe(true)
    }
    await flushPromises()
    expect(posted).toBe(1)

    release()
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('Stored run #7')

    await wrapper.findAll('button').find(found => found.text() === 'Upload another')!.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
  })

  it('keeps the focus on the words while the zone that held it is gone, then moves it to what the answer offers', async () => {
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
    wrapper.find<HTMLElement>('[data-testid="drop-zone"] button').element.focus()

    await choose(wrapper, file('x'.repeat(1536)))
    await vi.waitFor(() => expect(wrapper.find('[role="status"]').text()).toBe('Uploading 1.5 KiB…'))

    expect(wrapper.find('[role="status"]').attributes('tabindex')).toBe('-1')
    expect(document.activeElement).toBe(wrapper.find('[role="status"]').element)

    release()
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.findAll('a').find(link => link.text() === 'Open run #7')!.element)
  })

  it('shows a duplicate as the nothing it changed', async () => {
    fake.answer('POST /v1/projects/example-project/runs', { status: 200, body: { status: 'duplicate', duplicate: true, run: stored.run, profiles: [] } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const sheet = answer(wrapper)
    expect(sheet.find('h2').text()).toBe('This result is run #7 already: it was stored once, and nothing changed.')
    expect(sheet.findAll('p, ul')).toHaveLength(0)
    expect(sheet.findAll('a, button').map(control => control.text())).toEqual(['Open run #7', 'Upload another'])
  })

  it('shows the note of a result stored unread as the platform sent it', async () => {
    const note = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'
    fake.answer('POST /v1/projects/example-project/runs', { status: 202, body: { status: 'stored-unread', duplicate: false, run: { number: 8, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note } })
    const { wrapper } = await page()

    await choose(wrapper, file())
    await flushPromises()

    const sheet = answer(wrapper)
    expect(sheet.find('h2').text()).toBe(note)
    expect(sheet.findAll('a, button').map(control => control.text())).toEqual(['Upload another'])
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
    expect(zone.classes()).toEqual(expect.arrayContaining(['border-link', 'border-solid']))
    await zone.trigger('dragleave')
    expect(zone.classes()).not.toContain('border-link')
    await zone.trigger('dragover')
    const drop = new Event('drop', { bubbles: true, cancelable: true })
    Object.defineProperty(drop, 'dataTransfer', { value: { files: [file()] } })
    zone.element.dispatchEvent(drop)
    await flushPromises()

    expect(fake.made('POST /v1/projects/example-project/runs')).toHaveLength(1)
    // The words that take the zone's place have not the drag's edge.
    expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(false)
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

  describe('when the answer comes once its page is gone', () => {
    const payments = { ...project, slug: 'payments', name: 'Payments' }
    const billing = { ...project, slug: 'billing', name: 'Billing' }
    const dashboard: RouteRecordRaw = { path: '/projects/:project', name: 'dashboard', component: { render: () => null } }
    const twelve = { ...stored, run: { ...stored.run, number: 12 } }
    const unread = { status: 'stored-unread', duplicate: false, run: { number: 12, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] }
    const note = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x.'
    // The uploads held back, by the project each was made to.
    const held = new Map<string, { resolve: () => void, reject: (reason: Error) => void }>()
    let mounted: Page | undefined

    beforeEach(() => {
      held.clear()
      fake.answer('GET /v1/projects', { body: [payments, billing] })
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve, reject) => held.set(new URL(request.url).pathname.split('/')[3]!, { resolve, reject }))
        }
        return fake.fetch(request)
      }
    })

    afterEach(() => {
      mounted?.unmount()
      mounted = undefined
      onSessionEnded(undefined)
    })

    // As the app does: the router view holds the page, which the router keeps from one project's upload to the next.
    async function open(path = '/projects/payments/upload') {
      const opened = await page(path, [dashboard], { template: '<RouterView />' })
      mounted = opened.wrapper
      return opened
    }

    async function upload(wrapper: Page, slug = 'payments', chosen = file()) {
      await choose(wrapper, chosen)
      await vi.waitFor(() => expect(held.has(slug)).toBe(true))
    }

    async function answers(slug: string, given: Answer | Error) {
      if (given instanceof Error) {
        held.get(slug)!.reject(given)
      } else {
        fake.answer(`POST /v1/projects/${slug}/runs`, given)
        held.get(slug)!.resolve()
      }
      await flushPromises()
    }

    async function goTo(router: Awaited<ReturnType<typeof open>>['router'], path: string) {
      await router.push(path)
      await flushPromises()
    }

    interface Options { icon?: unknown, classes?: { title?: string }, duration?: number, action?: { label: string, onClick: () => void } }
    // Each toast said: its sentence, its mark and the action it offers.
    const toasts = () => vi.mocked(toast).mock.calls.map(([text, options]) => {
      const { icon, classes, action } = (options ?? {}) as Options
      return [text, icon ? 'done' : classes?.title === 'text-destructive' ? 'failed' : 'partly', action?.label]
    })
    const choosing = (wrapper: Page) => wrapper.findAll<HTMLElement>('button').find(button => button.text() === 'Choose a file')!.element

    const outcomes: Array<[string, Answer | Error, Array<string | undefined>]> = [
      ['a stored run', { status: 201, body: twelve }, ['Stored run #12 of Payments', 'done', 'Open run #12']],
      ['a duplicate', { status: 200, body: { ...twelve, status: 'duplicate', duplicate: true, profiles: [] } }, ['Upload to Payments: This result is run #12 already: it was stored once, and nothing changed.', 'partly', 'Open run #12']],
      ['a result stored unread', { status: 202, body: { ...unread, note } }, [`Upload to Payments: ${note}`, 'partly', undefined]],
      ['a result stored unread with no note', { status: 202, body: unread }, ['Upload to Payments: Stored, not read.', 'partly', undefined]],
      ['a refusal', problem(422, 'upload.not-json', 'The file is not JSON.'), ['Upload to Payments: Refused: The file is not JSON.', 'failed', undefined]],
      ['an upload that did not reach the platform', new TypeError('Failed to fetch'), ['Upload to Payments: The upload did not reach the platform: Failed to fetch. Try again.', 'failed', undefined]],
    ]

    it.each(outcomes)('says %s in a toast, and leaves the upload page of the project the person went to as it is', async (_, given, said) => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      const button = choosing(wrapper)
      button.focus()

      await answers('payments', given)

      expect(wrapper.find('[role="status"]').text()).toBe('')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
      expect(document.activeElement).toBe(button)
      expect(toasts()).toEqual([said])
    })

    it.each(outcomes)('says %s in a toast once the page was left for the dashboard', async (_, given, said) => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/payments')

      await answers('payments', given)

      expect(toasts()).toEqual([said])
      // The only place it is said: as long as a toast with an action, whether or not it has one.
      expect((vi.mocked(toast).mock.lastCall![1] as Options).duration).toBe(8000)
    })

    it('leads from the toast to the run, of the project the result went to', async () => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      await answers('payments', { status: 201, body: twelve })

      ;(vi.mocked(toast).mock.lastCall![1] as Options).action!.onClick()
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/projects/payments/runs/12')
    })

    it('gives the page\'s content the focus of the toast that was pressed, which leaves', async () => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      await answers('payments', { status: 201, body: twelve })
      // The shell's main region, and the toast the press is made in.
      const main = Object.assign(document.createElement('main'), { id: 'main', tabIndex: -1 })
      const said = document.createElement('li')
      said.dataset.sonnerToast = ''
      said.append(document.createElement('button'))
      document.body.append(main, said)
      said.querySelector('button')!.focus()

      ;(vi.mocked(toast).mock.lastCall![1] as Options).action!.onClick()
      await flushPromises()

      expect(document.activeElement).toBe(main)
      main.remove()
      said.remove()
    })

    it('draws an answer that comes on its own page there, with no toast', async () => {
      const { wrapper } = await open()
      await upload(wrapper)

      await answers('payments', { status: 201, body: twelve })

      expect(answer(wrapper).find('h2').text()).toBe('Stored run #12 of Payments')
      expect(toasts()).toEqual([])
    })

    it('keeps the progress and the answer of an upload begun on another project meanwhile', async () => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      await upload(wrapper, 'billing', file('x'.repeat(1536)))

      await answers('payments', problem(422, 'upload.not-json', 'The file is not JSON.'))

      expect(wrapper.find('[role="status"]').text()).toBe('Uploading 1.5 KiB…')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)

      await answers('billing', { status: 201, body: stored })

      expect(answer(wrapper).find('h2').text()).toBe('Stored run #7 of Billing')
      expect(toasts()).toEqual([['Upload to Payments: Refused: The file is not JSON.', 'failed', undefined]])
    })

    it('says it in a toast on a later visit of the same project\'s page too, which starts clean', async () => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      await goTo(router, '/projects/payments/upload')

      await answers('payments', { status: 201, body: twelve })

      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
      expect(answer(wrapper).exists()).toBe(false)
      expect(toasts()).toEqual([['Stored run #12 of Payments', 'done', 'Open run #12']])
    })

    it('leaves the next page alone when the file was still being read as the person left', async () => {
      const { wrapper, router } = await open()
      let read!: () => void
      const chosen = file()
      vi.spyOn(chosen, 'slice').mockReturnValue({ arrayBuffer: () => new Promise<void>((resolve) => { read = resolve }) } as unknown as Blob)
      await choose(wrapper, chosen)
      await goTo(router, '/projects/billing/upload')

      read()
      await vi.waitFor(() => expect(held.has('payments')).toBe(true))
      await flushPromises()

      expect(wrapper.find('[role="status"]').text()).toBe('')
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
    })

    it('names the project as it was when the upload began, drawn as the text it is', async () => {
      fake.answer('GET /v1/projects', { body: [{ ...payments, name: `Pay${String.fromCharCode(0x202E)}ments` }, billing] })
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      useProjects().list.value = [billing]

      await answers('payments', problem(422, 'upload.not-json', 'The file is not JSON.'))

      expect(toasts()[0]![0]).toBe('Upload to Pay<U+202E>ments: Refused: The file is not JSON.')
    })

    it('words a denial by the role held on the project of the upload, not of the page the person is on', async () => {
      useSession().me.value = { ...person('', []), projects: 2 }
      fake.answer('GET /v1/projects', { body: [{ ...payments, role: 'triager', permissions: ['runs.upload'] }, { ...billing, role: 'viewer', permissions: ['runs.read'] }] })
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')

      await answers('payments', problem(403, 'authz.denied', 'Your role cannot do this.'))

      expect(toasts()[0]![0]).toBe('Upload to Payments: Refused: Your role, triager, cannot upload: a triager or an admin can.')
    })

    it('words a denial by the role held when the platform answers, not when the file was chosen', async () => {
      useSession().me.value = { ...person('', []), projects: 2 }
      const mayUpload = { ...payments, role: 'triager' as const, permissions: ['runs.upload'] }
      const readOnly = { ...billing, role: 'viewer' as const, permissions: ['runs.read'] }
      fake.answer('GET /v1/projects', { body: [mayUpload, readOnly] })
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/billing/upload')
      useProjects().list.value = [{ ...mayUpload, role: 'viewer' as const, permissions: ['runs.read'] }, readOnly]

      await answers('payments', problem(403, 'authz.denied', 'Your role cannot do this.'))

      expect(toasts()[0]![0]).toBe('Upload to Payments: Refused: Your role, viewer, cannot upload: a triager or an admin can.')
    })

    it.each([
      ['the person signed out', null],
      ['another person has signed in', { ...triager, subject: 'grace' }],
    ])('says nothing once %s', async (_, next) => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/payments')
      useSession().me.value = next

      await answers('payments', { status: 201, body: twelve })

      expect(toasts()).toEqual([])
    })

    // The page is the same visit of the same project, and has no place left for the answer.
    it.each([
      [
        'the project was archived',
        () => { useProjects().list.value = [{ ...payments, archivedAt: '2026-12-02T09:00:00Z' }, billing] },
        () => { useProjects().list.value = [payments, billing] },
        { status: 201, body: twelve },
        ['Stored run #12 of Payments', 'done', 'Open run #12'],
      ],
      [
        'the role to upload was lost',
        () => { useSession().me.value = viewer },
        () => { useSession().me.value = triager },
        problem(403, 'authz.denied', 'Your role cannot do this.'),
        ['Upload to Payments: Refused: Your role, viewer, cannot upload: a triager or an admin can.', 'failed', undefined],
      ],
    ])('says it in a toast when %s while the file went up, and keeps nothing of it on the page', async (_, change, changeBack, given, said) => {
      const { wrapper } = await open()
      await upload(wrapper)
      change()
      await flushPromises()
      expect(wrapper.find('[role="status"]').exists()).toBe(false)

      await answers('payments', given)

      expect(toasts()).toEqual([said])
      changeBack()
      await flushPromises()
      expect(wrapper.find('[data-testid="drop-zone"]').exists()).toBe(true)
      expect(wrapper.find('[role="status"]').text()).toBe('')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    })

    it('says nothing when the upload is answered that the session ended', async () => {
      // As the app does on such an answer, before the upload hears of it.
      onSessionEnded(() => {
        useSession().me.value = null
      })
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/payments')

      await answers('payments', problem(401, 'auth.session-ended', 'Your session ended.'))

      expect(useSession().me.value).toBeNull()
      expect(toasts()).toEqual([])
    })

    it('still says it when who is signed in was only read again', async () => {
      const { wrapper, router } = await open()
      await upload(wrapper)
      await goTo(router, '/projects/payments')
      useSession().me.value = { ...triager }

      await answers('payments', { status: 201, body: twelve })

      expect(toasts()).toHaveLength(1)
    })
  })
})
