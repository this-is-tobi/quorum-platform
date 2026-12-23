import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import ProjectsPage from './ProjectsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const hours = 3_600_000
function listed(slug: string, name: string, extra: Partial<Project> = {}): Project {
  return {
    slug,
    name,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: {
      open: { count: 4, filter: { project: slug, q: 'status:open judgement:all' } },
      undecided: { count: 2, filter: { project: slug, q: 'status:open judgement:undecided' } },
      lastRun: { number: 16, receivedAt: new Date(Date.now() - 2 * hours).toISOString(), status: 'read', gaps: 0 },
    },
    ...extra,
  }
}

const payments = listed('acme-payments', 'Acme payments')
const web = listed('acme-web', 'Acme web')
const docs = { ...listed('acme-docs', 'Acme docs'), counts: { open: { count: 0, filter: {} }, undecided: { count: 0, filter: {} } } } as Project
const legacy = listed('acme-legacy', 'Acme legacy', { archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } })

const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person(['projects.read', 'projects.manage'])
const viewer = person(['projects.read'])

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page(options: { me?: ReturnType<typeof person>, list?: Project[] | null, path?: string } = {}) {
  useSession().me.value = options.me ?? admin
  useProjects().list.value = options.list === undefined ? [payments, web, docs, legacy] : options.list
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects', name: 'projects', component: ProjectsPage },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/settings', name: 'project-settings', component },
    ],
  })
  await router.push(options.path ?? '/projects')
  mounted = mount(ProjectsPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

const rows = (wrapper: VueWrapper) => wrapper.findAll('tbody tr').map(row => row.find('th a').text())
const tabs = (wrapper: VueWrapper) => wrapper.findAll('[role="tab"]')
const search = (wrapper: VueWrapper) => wrapper.find('input[type="search"]')

async function openMenu(wrapper: VueWrapper, name: string) {
  await wrapper.find(`button[aria-label="Actions for ${name}"]`).trigger('keydown', { key: 'Enter' })
  await flushPromises()
}

const menuItem = (name: string) => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(item => item.textContent?.trim() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [payments, web, docs, legacy] })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('projectsPage', () => {
  it('titles the page Projects, with Add a project for an admin', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Projects')
    expect(wrapper.findAll('button').find(button => button.text() === 'Add a project')).toBeDefined()
  })

  it('draws no Add a project for anyone else', async () => {
    const { wrapper } = await page({ me: viewer })

    expect(wrapper.text()).not.toContain('Add a project')
  })

  it('has the tabs Active and Archived with their counts, and the active projects first, by name', async () => {
    const { wrapper } = await page()

    expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (3)', 'Archived (1)'])
    expect(tabs(wrapper).map(tab => tab.attributes('aria-selected'))).toEqual(['true', 'false'])
    expect(wrapper.find('[role="tablist"]').attributes('aria-label')).toBe('Projects')
    expect(rows(wrapper)).toEqual(['Acme docs', 'Acme payments', 'Acme web'])
  })

  it('shows the archived projects on the Archived tab, badged', async () => {
    const { wrapper } = await page()

    await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
    await flushPromises()

    expect(tabs(wrapper).map(tab => tab.attributes('aria-selected'))).toEqual(['false', 'true'])
    expect(rows(wrapper)).toEqual(['Acme legacy'])
    expect(wrapper.find('tbody th').text()).toContain('archived')
  })

  it('puts the search beside the tabs, at their side and not at the far end of the row', async () => {
    const { wrapper } = await page()
    const row = wrapper.find('[role="tablist"]').element.closest('div.flex-wrap')!

    expect(row.contains(search(wrapper).element)).toBe(true)
    expect(row.className).not.toContain('justify-between')
  })

  it('names the panel by the words of the title, and never by a reference to them', async () => {
    const { wrapper } = await page()

    const panel = wrapper.find('[role="tabpanel"]')
    expect(panel.attributes('aria-label')).toBe('Projects')
    expect(panel.attributes('aria-labelledby')).toBeUndefined()
  })

  it('draws the columns Project, Repository, Last run, Open and Undecided, and a menu on each row', async () => {
    const { wrapper } = await page()

    expect(wrapper.findAll('thead th').map(header => header.text())).toEqual(['Project', 'Repository', 'Last run', 'Open', 'Undecided', 'Actions'])
    expect(wrapper.findAll('tbody button[aria-haspopup="menu"]').map(button => button.attributes('aria-label'))).toEqual(['Actions for Acme docs', 'Actions for Acme payments', 'Actions for Acme web'])
  })

  it('links a row\'s name to its dashboard', async () => {
    const { wrapper } = await page()

    expect(wrapper.findAll('tbody th a').map(link => link.attributes('href'))).toEqual(['/projects/acme-docs', '/projects/acme-payments', '/projects/acme-web'])
  })

  describe('the search', () => {
    it('is named Search projects, and finds a project by its name, its slug or its repository, in the browser', async () => {
      const { wrapper } = await page()
      expect(search(wrapper).attributes('aria-label')).toBe('Search projects')

      await search(wrapper).setValue('PAYMENTS')
      expect(rows(wrapper)).toEqual(['Acme payments'])

      await search(wrapper).setValue('acme-web')
      expect(rows(wrapper)).toEqual(['Acme web'])

      await search(wrapper).setValue('code.example.com/acme/acme-docs')
      expect(rows(wrapper)).toEqual(['Acme docs'])
      expect(fake.made('GET /v1/projects')).toHaveLength(0)
    })

    it('searches the tab it is on, and keeps the words across the tabs', async () => {
      const { wrapper } = await page()
      await search(wrapper).setValue('legacy')
      expect(wrapper.find('tbody').exists()).toBe(false)

      await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
      await flushPromises()

      expect(rows(wrapper)).toEqual(['Acme legacy'])
    })

    it('says no project matches the words, as the text they are, and empties them on Clear the search', async () => {
      const { wrapper } = await page()

      await search(wrapper).setValue(`zz${String.fromCharCode(0x202E)}<b>`)

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No project matches “zz<U+202E><b>”.')
      expect(empty.find('b').exists()).toBe(false)
      expect(empty.find('[data-shown-text]').exists()).toBe(true)
      expect(wrapper.find('table').exists()).toBe(false)

      await empty.find('button').trigger('click')

      expect((search(wrapper).element as HTMLInputElement).value).toBe('')
      expect(rows(wrapper)).toEqual(['Acme docs', 'Acme payments', 'Acme web'])
    })

    it('gives the focus to the search field when Clear the search takes the button that held it away', async () => {
      const { wrapper } = await page()
      await search(wrapper).setValue('zzz')
      const clear = wrapper.find('[data-slot="empty"] button')
      ;(clear.element as HTMLElement).focus()
      expect(document.activeElement).toBe(clear.element)

      await clear.trigger('click')
      await flushPromises()

      expect(wrapper.find('[data-slot="empty"]').exists()).toBe(false)
      expect(document.activeElement).toBe(search(wrapper).element)
    })
  })

  describe('the empty states', () => {
    it('says No project yet, with Add a project for an admin', async () => {
      const { wrapper } = await page({ list: [] })

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No project yet.')
      expect(empty.findAll('button').map(button => button.text())).toEqual(['Add a project'])
    })

    it('says an admin adds the first repository to anyone else', async () => {
      const { wrapper } = await page({ list: [], me: viewer })

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No project yet.')
      expect(empty.text()).toContain('An admin adds the first repository.')
      expect(empty.find('button').exists()).toBe(false)
    })

    it('says there is no archived project on the Archived tab of a list with none', async () => {
      const { wrapper } = await page({ list: [payments] })

      await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
      await flushPromises()

      expect(wrapper.find('[data-slot="empty"]').text()).toContain('No archived project.')
      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (1)', 'Archived (0)'])
    })

    describe('on the Active tab of a list whose projects are all archived', () => {
      const allArchived = [{ ...legacy }, { ...legacy, slug: 'acme-old', name: 'Acme old' }]

      it('says there is no active project, never that there is no archived one, with Add a project for an admin', async () => {
        const { wrapper } = await page({ list: allArchived })

        const empty = wrapper.find('[data-slot="empty"]')
        expect(empty.text()).toContain('No active project.')
        expect(empty.text()).not.toContain('No archived project.')
        expect(empty.text()).not.toContain('No project yet.')
        expect(empty.findAll('button').map(button => button.text())).toEqual(['Add a project'])
        expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (0)', 'Archived (2)'])
      })

      it('says the same, with no action, to anyone else', async () => {
        const { wrapper } = await page({ list: allArchived, me: viewer })

        const empty = wrapper.find('[data-slot="empty"]')
        expect(empty.text()).toContain('No active project.')
        expect(empty.find('button').exists()).toBe(false)
      })

      it('opens the add dialog from that action', async () => {
        const { wrapper } = await page({ list: allArchived })

        await wrapper.find('[data-slot="empty"] button').trigger('click')
        await flushPromises()

        expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('Add the project')
      })

      it('leaves the search\'s no-match state alone', async () => {
        const { wrapper } = await page({ list: allArchived })

        await wrapper.find('input[type="search"]').setValue('zzz')

        expect(wrapper.find('[data-slot="empty"]').text()).toContain('No project matches “zzz”.')
        expect(wrapper.find('[data-slot="empty"]').text()).not.toContain('No active project.')
      })
    })
  })

  describe('the menu of a row', () => {
    it('offers an admin Open, Settings and Archive… on an active project, and links the first two', async () => {
      const { wrapper } = await page()

      await openMenu(wrapper, 'Acme web')

      expect([...document.body.querySelectorAll('[role="menuitem"]')].map(item => item.textContent?.trim())).toEqual(['Open', 'Settings', 'Archive…'])
      expect(menuItem('Open').getAttribute('href')).toBe('/projects/acme-web')
      expect(menuItem('Settings').getAttribute('href')).toBe('/projects/acme-web/settings')
    })

    it('offers anyone else Open and Settings alone', async () => {
      const { wrapper } = await page({ me: viewer })

      await openMenu(wrapper, 'Acme web')

      expect([...document.body.querySelectorAll('[role="menuitem"]')].map(item => item.textContent?.trim())).toEqual(['Open', 'Settings'])
    })

    it('opens the alert dialog on Archive…, naming the project, and archives it on Archive with a toast that offers Undo', async () => {
      fake.answer('POST /v1/projects/acme-web/archive', { body: { ...web, archivedAt: '2026-12-08T09:00:00Z' } })
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')

      menuItem('Archive…').click()
      await flushPromises()

      const dialog = document.body.querySelector('[role="alertdialog"]')!
      expect(dialog.textContent).toContain('Archive Acme web?')
      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(0)

      fake.answer('GET /v1/projects', { body: [payments, { ...web, archivedAt: '2026-12-08T09:00:00Z' }, docs, legacy] })
      ;[...dialog.querySelectorAll('button')].find(button => button.textContent?.trim() === 'Archive')!.click()
      await flushPromises()

      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(1)
      expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Archived Acme web.')
      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (2)', 'Archived (2)'])
      expect(rows(wrapper)).toEqual(['Acme docs', 'Acme payments'])
    })

    it('does not archive on Cancel', async () => {
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await flushPromises()

      ;[...document.body.querySelectorAll<HTMLElement>('[role="alertdialog"] button')].find(button => button.textContent?.trim() === 'Cancel')!.click()
      await flushPromises()

      expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(0)
    })

    it('gives the focus back to the project\'s menu button when the question is cancelled, and to the search when the project left the list', async () => {
      fake.answer('POST /v1/projects/acme-web/archive', { body: { ...web, archivedAt: '2026-12-08T09:00:00Z' } })
      const { wrapper } = await page()
      const answer = async (name: string) => {
        await openMenu(wrapper, 'Acme web')
        menuItem('Archive…').click()
        await flushPromises()
        ;[...document.body.querySelectorAll<HTMLElement>('[role="alertdialog"] button')].find(button => button.textContent?.trim() === name)!.click()
        await flushPromises()
        await vi.waitFor(() => expect(document.body.querySelector('[role="alertdialog"]')).toBeNull())
      }

      await answer('Cancel')
      expect(document.activeElement?.getAttribute('aria-label')).toBe('Actions for Acme web')

      fake.answer('GET /v1/projects', { body: [payments, { ...web, archivedAt: '2026-12-08T09:00:00Z' }, docs, legacy] })
      await answer('Archive')
      expect(document.activeElement?.getAttribute('aria-label')).toBe('Search projects')
    })

    it('restores an archived project at once on Restore, and says Restored <project>.', async () => {
      fake.answer('POST /v1/projects/acme-legacy/restore', { body: { ...legacy, archivedAt: undefined } })
      const { wrapper } = await page()
      await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
      await flushPromises()
      await openMenu(wrapper, 'Acme legacy')

      expect([...document.body.querySelectorAll('[role="menuitem"]')].map(item => item.textContent?.trim())).toEqual(['Open', 'Settings', 'Restore'])
      fake.answer('GET /v1/projects', { body: [payments, web, docs, { ...legacy, archivedAt: undefined, archivedBy: undefined }] })
      menuItem('Restore').click()
      await flushPromises()

      expect(fake.made('POST /v1/projects/acme-legacy/restore')).toHaveLength(1)
      expect(toast).toHaveBeenLastCalledWith('Restored Acme legacy.', expect.anything())
      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (4)', 'Archived (0)'])
    })

    it('gives the focus to the search once the restored row has left the Archived tab, and keeps it on the row\'s menu button when the restore is refused', async () => {
      fake.answer('POST /v1/projects/acme-legacy/restore', problem(403, 'authz.denied', 'Your role cannot do this.'))
      const { wrapper } = await page()
      await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
      await flushPromises()
      await openMenu(wrapper, 'Acme legacy')
      menuItem('Restore').click()
      await flushPromises()
      await vi.waitFor(() => expect(document.activeElement?.getAttribute('aria-label')).toBe('Actions for Acme legacy'))

      fake.answer('POST /v1/projects/acme-legacy/restore', { body: { ...legacy, archivedAt: undefined } })
      fake.answer('GET /v1/projects', { body: [payments, web, docs, { ...legacy, archivedAt: undefined, archivedBy: undefined }] })
      await openMenu(wrapper, 'Acme legacy')
      menuItem('Restore').click()
      await flushPromises()

      expect(rows(wrapper)).toEqual([])
      expect(document.activeElement?.getAttribute('aria-label')).toBe('Search projects')
    })

    it('says the title of a restore the platform refused, as the text it is', async () => {
      fake.answer('POST /v1/projects/acme-legacy/restore', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))
      const { wrapper } = await page()
      await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
      await flushPromises()
      await openMenu(wrapper, 'Acme legacy')

      menuItem('Restore').click()
      await flushPromises()

      expect(wrapper.find('[role="alert"]').text()).toBe('Your role<U+202E> cannot do this.')
      expect(wrapper.find('[role="alert"] [data-shown-text]').exists()).toBe(true)
    })
  })

  describe('the add dialog', () => {
    it('opens on Add a project, and the address says so', async () => {
      const { wrapper, router } = await page()

      await wrapper.findAll('button').find(button => button.text() === 'Add a project')!.trigger('click')
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('Add a project')
      expect(router.currentRoute.value.hash).toBe('#add-project')
    })

    it('opens at once for an admin who comes by #add-project, and the address is clean again once it is closed', async () => {
      const { router } = await page({ path: '/projects#add-project' })

      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

      ;[...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find(button => button.textContent?.trim() === 'Cancel')!.click()
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(router.currentRoute.value.fullPath).toBe('/projects')
    })

    it('does not open for anyone else', async () => {
      await page({ me: viewer, path: '/projects#add-project' })

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })

    it('leaves the list as the shell holds it when a project is added, which the dialog has read again', async () => {
      const added = listed('acme-new', 'Acme new')
      fake.answer('POST /v1/projects', { status: 201, body: added })
      fake.answer('GET /v1/projects', { body: [payments, web, docs, legacy, added] })
      const { wrapper, router } = await page({ path: '/projects#add-project' })
      const input = document.body.querySelector<HTMLInputElement>('#add-repository')!
      input.value = added.repository
      input.dispatchEvent(new Event('input', { bubbles: true }))
      await flushPromises()

      document.body.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/projects/acme-new')
      expect(useProjects().list.value?.map(project => project.slug)).toContain('acme-new')
      wrapper.unmount()
    })
  })

  describe('while the list is not there', () => {
    it('says it did not load, with a Reload, and draws no action of an admin', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const { wrapper } = await page({ list: null })

      expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('[role="alert"] button').text()).toBe('Reload')
      expect(wrapper.text()).not.toContain('Add a project')
      expect(wrapper.find('table').exists()).toBe(false)
    })

    it('draws no action either when a list that was shown has failed to load again', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const { wrapper } = await page()

      expect(wrapper.text()).not.toContain('Add a project')
      expect(wrapper.find('table').exists()).toBe(false)
    })

    it('draws a skeleton after 300 ms while it loads, never an empty state', async () => {
      vi.useFakeTimers()
      try {
        const { wrapper } = await page({ list: null })
        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(false)

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(true)
        expect(wrapper.find('[data-slot="empty"]').exists()).toBe(false)
        expect(wrapper.find('h1').text()).toBe('Projects')
      } finally {
        vi.useRealTimers()
      }
    })
  })
})
