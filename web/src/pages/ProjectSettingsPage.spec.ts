import type { VueWrapper } from '@vue/test-utils'
import type { Router } from 'vue-router'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import ProjectSettingsPage from './ProjectSettingsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const payments: Project = { slug: 'acme-payments', name: 'Acme payments', repository: 'https://code.example.com/acme/payments', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const web: Project = { ...payments, slug: 'acme-web', name: 'Acme web', repository: 'https://code.example.com/acme/web', defaultBranch: 'trunk' }
const legacy: Project = { ...payments, slug: 'acme-legacy', name: 'Acme legacy', archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }

const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person(['projects.read', 'projects.write', 'projects.manage', 'settings.write'])
const viewer = person(['projects.read'])
const github = 'https://token.actions.githubusercontent.com'

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined
let router: Router

async function page(options: { me?: ReturnType<typeof person>, slug?: string, list?: Project[] | null } = {}) {
  useSession().me.value = options.me ?? admin
  useProjects().list.value = options.list === undefined ? [payments, legacy] : options.list
  const component = { render: () => null }
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'projects', component },
      { path: '/projects/:project/settings', name: 'project-settings', component: ProjectSettingsPage },
      { path: '/projects/:project/settings/members', name: 'project-members', component },
    ],
  })
  await router.push(`/projects/${options.slug ?? 'acme-payments'}/settings`)
  mounted = mount(ProjectSettingsPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const input = (wrapper: VueWrapper, label: string) => wrapper.findAll('label').find(candidate => candidate.text() === label)!.element.control as HTMLInputElement
const saveButton = (wrapper: VueWrapper) => wrapper.findAll('button').find(button => button.text() === 'Save changes')!
// A part of the page: a section under its heading, which names it.
const parts = (wrapper: VueWrapper) => wrapper.findAll('section[aria-labelledby]')
const nameOf = (wrapper: VueWrapper, part: ReturnType<typeof parts>[number]) => wrapper.find(`#${part.attributes('aria-labelledby')}`).text()
const card = (wrapper: VueWrapper, name: string) => parts(wrapper).find(part => nameOf(wrapper, part) === name)
const slugLead = 'The slug names the project in addresses and in CI\'s trust, and never changes: '
const read = (wrapper: VueWrapper) => wrapper.findAll('dt').map(term => [term.text(), term.element.nextElementSibling?.textContent])

async function type(wrapper: VueWrapper, label: string, value: string) {
  const field = input(wrapper, label)
  field.value = value
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [payments, legacy] })
  for (const project of [payments, web, legacy]) {
    fake.answer(`GET /v1/projects/${project.slug}/trust-bindings`, { body: { items: [], issuers: [github], project: project.slug, submitURL: 'https://platform.example.com' } })
    fake.answer(`GET /v1/projects/${project.slug}/rules`, { body: { resolveAfterRuns: null, defaultBranch: project.defaultBranch } })
  }
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('projectSettingsPage', () => {
  it('lets an admin of the project alone edit it, set its rule and its trust, and not archive it, which is the organization\'s', async () => {
    const theirs = { ...payments, role: 'admin' as const, permissions: ['projects.read', 'projects.write', 'settings.write'] }

    const wrapper = await page({ me: { ...person([]), role: '', projects: 1 }, list: [theirs] })

    expect(saveButton(wrapper)).toBeDefined()
    expect(wrapper.get('section[aria-labelledby="rules-title"]').find('[role="checkbox"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Add a trust binding')
    expect(card(wrapper, 'Archive')).toBeUndefined()
  })

  it('links the project\'s members to a role that can read them, and draws no link to one that cannot', async () => {
    const theirs = { ...payments, role: 'admin' as const, permissions: ['projects.read', 'members.read'] }
    const wrapper = await page({ me: { ...person([]), role: '', projects: 1 }, list: [theirs] })
    expect(wrapper.get('nav').attributes('aria-label')).toBe('Settings')
    expect(wrapper.get('nav').findAll('a').map(link => [link.text(), link.attributes('href'), link.attributes('aria-current')])).toEqual([
      ['Project', '/projects/acme-payments/settings', 'page'],
      ['Members', '/projects/acme-payments/settings/members', undefined],
    ])
    wrapper.unmount()

    expect((await page({ me: viewer })).find('nav').exists()).toBe(false)
  })

  it('titles the page Settings, with Details holding the three fields, its heading and lead over the sheet', async () => {
    const wrapper = await page()

    expect(wrapper.find('h1').text()).toBe('Settings')
    const details = card(wrapper, 'Details')!
    expect(details.find('h2').text()).toBe('Details')
    expect(details.findAll('label').map(label => label.text())).toEqual(['Name', 'Repository', 'Default branch'])
    expect([input(wrapper, 'Name').value, input(wrapper, 'Repository').value, input(wrapper, 'Default branch').value]).toEqual(['Acme payments', 'https://code.example.com/acme/payments', 'main'])
    expect(details.find('.qp-sheet h2').exists()).toBe(false)
    expect(details.find('.qp-sheet form').exists()).toBe(true)
  })

  it('keeps Save busy, and unavailable, for as long as the save runs, though the form is dirty the whole time', async () => {
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => { release = resolve })
    let patches = 0
    const wrapper = await page()
    platform.current = async (request) => {
      if (request.method === 'PATCH') {
        patches += 1
        await held
      }
      return fake.fetch(request)
    }
    fake.answer('PATCH /v1/projects/acme-payments', { body: { ...payments, name: 'Payments' } })
    await type(wrapper, 'Name', 'Payments')
    expect(saveButton(wrapper).attributes('aria-disabled')).toBeUndefined()
    expect(saveButton(wrapper).attributes('aria-busy')).toBeUndefined()

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(saveButton(wrapper).attributes('aria-disabled')).toBe('true')
    expect(saveButton(wrapper).attributes('aria-busy')).toBe('true')
    expect(saveButton(wrapper).attributes('disabled')).toBeUndefined()
    // A press while it waits sends nothing more.
    await saveButton(wrapper).trigger('click')
    expect(patches).toBe(1)

    release()
    await flushPromises()
    expect(saveButton(wrapper).attributes('aria-busy')).toBeUndefined()
  })

  it('lets an admin edit the name, the repository and the default branch, and never the slug, which the lead says', async () => {
    const wrapper = await page()

    expect(['Name', 'Repository', 'Default branch'].map(label => input(wrapper, label).readOnly)).toEqual([false, false, false])
    expect(card(wrapper, 'Details')!.findAll('input').map(field => field.element.id)).toEqual(['settings-name', 'settings-repository', 'settings-branch'])
    const lead = card(wrapper, 'Details')!.find('h2 + p')
    expect(lead.text()).toBe(`${slugLead}acme-payments.`)
    const slug = lead.find('[data-shown-text]')
    expect(slug.text()).toBe('acme-payments')
    expect(slug.classes()).toContain('font-mono')
    expect(card(wrapper, 'Details')!.find('dl').exists()).toBe(false)
  })

  it('saves what changed, alone, says Saved. and reads the projects again', async () => {
    fake.answer('PATCH /v1/projects/acme-payments', { body: { ...payments, name: 'Payments' } })
    const wrapper = await page()
    expect(saveButton(wrapper).attributes('aria-disabled')).toBe('true')
    expect(saveButton(wrapper).attributes('type')).toBe('submit')

    await type(wrapper, 'Name', 'Payments')
    expect(saveButton(wrapper).attributes('aria-disabled')).toBeUndefined()
    fake.answer('GET /v1/projects', { body: [{ ...payments, name: 'Payments' }, legacy] })
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(await fake.made('PATCH /v1/projects/acme-payments')[0]!.json()).toEqual({ name: 'Payments' })
    expect(wrapper.find('[role="status"]').text()).toBe('Saved.')
    expect(useProjects().list.value?.[0]?.name).toBe('Payments')
    expect(input(wrapper, 'Name').value).toBe('Payments')
    expect(saveButton(wrapper).attributes('aria-disabled')).toBe('true')
    expect(toast).not.toHaveBeenCalled()

    await type(wrapper, 'Default branch', 'trunk')
    expect(wrapper.find('[role="status"]').text()).toBe('')
  })

  it('has its status region before it has its words, and empties it again', async () => {
    const wrapper = await page()

    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    expect(wrapper.find('[role="status"]').text()).toBe('')
  })

  it('shows project.repository-invalid under the repository', async () => {
    fake.answer('PATCH /v1/projects/acme-payments', problem(422, 'project.repository-invalid', 'The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.'))
    const wrapper = await page()
    await type(wrapper, 'Repository', 'http://code.example.com/acme/payments')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    const error = input(wrapper, 'Repository').closest('[data-slot="field"]')!.querySelector('[role="alert"]')!
    expect(error.textContent).toBe('The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.')
    expect(input(wrapper, 'Repository').getAttribute('aria-invalid')).toBe('true')
    expect(wrapper.find('[role="status"]').text()).toBe('')
  })

  it('shows the title of a 409 project.archived, as the text it is, when the project was archived since the list was read', async () => {
    fake.answer('PATCH /v1/projects/acme-payments', problem(409, 'project.archived', `acme-payments${String.fromCharCode(0x202E)} is archived: it takes no new result.`))
    const wrapper = await page()
    await type(wrapper, 'Name', 'Payments')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('form [role="alert"]').text()).toBe('acme-payments<U+202E> is archived: it takes no new result.')
    expect(wrapper.find('form [role="alert"] [data-shown-text]').exists()).toBe(true)
    expect(input(wrapper, 'Name').value).toBe('Payments')
  })

  it('says a request that never reached the platform in the words of a failure', async () => {
    platform.current = async (request) => {
      if (request.method === 'PATCH') {
        throw new TypeError('Failed to fetch')
      }
      return fake.fetch(request)
    }
    const wrapper = await page()
    await type(wrapper, 'Name', 'Payments')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('form [role="alert"]').text()).toBe('The platform did not answer: Failed to fetch. Try again.')
  })

  describe('for anyone but an admin', () => {
    it('reads the same values, read-only, with no Save changes and no archive card', async () => {
      const wrapper = await page({ me: viewer })

      expect(read(wrapper)).toEqual([['Name', 'Acme payments'], ['Repository', 'https://code.example.com/acme/payments'], ['Default branch', 'main']])
      expect(card(wrapper, 'Details')!.find('h2 + p').text()).toBe(`${slugLead}acme-payments.`)
      expect(card(wrapper, 'Details')!.find('.qp-sheet dl').exists()).toBe(true)
      expect(wrapper.find('input').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Save changes')
      expect(card(wrapper, 'Archive')).toBeUndefined()
      expect(wrapper.text()).not.toContain('Archive Acme payments')
    })
  })

  it('holds each card\'s one heading, an h2, and no heading inside another', async () => {
    const wrapper = await page()

    const headings = wrapper.findAll('h1, h2, h3, h4, h5, h6')
    expect(headings.filter(heading => heading.element.querySelector('h1, h2, h3, h4, h5, h6') !== null)).toEqual([])
    expect(headings.filter(heading => heading.element.parentElement?.closest('h1, h2, h3, h4, h5, h6') != null)).toEqual([])
    for (const name of ['Details', 'Results from CI', 'Rules', 'Archive']) {
      const own = card(wrapper, name)!.findAll('h1, h2, h3, h4, h5, h6')
      expect(own.map(heading => [heading.element.tagName, heading.text()])).toEqual([['H2', name]])
    }
    expect(card(wrapper, 'Results from CI')!.find('h2').attributes('id')).toBe('results-from-ci')
  })

  describe('the card Results from CI', () => {
    it('stands between Details and Rules, headed by the anchor the dashboard links to', async () => {
      const wrapper = await page()

      expect(parts(wrapper).map(part => nameOf(wrapper, part))).toEqual(['Details', 'Results from CI', 'Rules', 'Archive'])
      expect(wrapper.find('h2#results-from-ci').text()).toBe('Results from CI')
      expect(fake.made('GET /v1/projects/acme-payments/trust-bindings')).toHaveLength(1)
    })

    it('tells a role that cannot manage it which role can, and asks the platform nothing', async () => {
      useSession().config.value = platformConfig()
      const wrapper = await page({ me: { ...viewer, role: 'viewer' } })

      expect(card(wrapper, 'Results from CI')!.text()).toContain('Your role, viewer, cannot manage CI\'s trust: an admin can.')
      expect(fake.made('GET /v1/projects/acme-payments/trust-bindings')).toHaveLength(0)
      expect(card(wrapper, 'Results from CI')!.find('button').exists()).toBe(false)
    })

    it('reads an archived project\'s bindings with no button to change them', async () => {
      fake.answer('GET /v1/projects/acme-legacy/trust-bindings', { body: { items: [{ name: 'ci', issuer: github, repository: 'example/project', repositoryId: 74, ownerId: 65, workflow: '.github/workflows/quorum.yml', events: ['push'], createdAt: '2026-12-10T09:00:00Z', updatedAt: '2026-12-10T09:00:00Z' }], issuers: [github], project: 'acme-legacy', submitURL: 'https://platform.example.com' } })
      const wrapper = await page({ slug: 'acme-legacy' })

      expect(card(wrapper, 'Results from CI')!.find('ol[aria-label="Trust binding ci"]').text()).toContain('example/project')
      expect(card(wrapper, 'Results from CI')!.find('button').exists()).toBe(false)
    })

    it('reads the bindings of the project it switched to, never the one it left', async () => {
      fake.answer('GET /v1/projects/acme-web/trust-bindings', { body: { items: [{ name: 'ci', issuer: github, repository: 'example/web', repositoryId: 75, ownerId: 65, workflow: '.github/workflows/quorum.yml', events: ['push'], createdAt: '2026-12-10T09:00:00Z', updatedAt: '2026-12-10T09:00:00Z' }], issuers: [github], project: 'acme-web', submitURL: 'https://platform.example.com' } })
      const wrapper = await page({ list: [payments, web] })
      expect(card(wrapper, 'Results from CI')!.text()).toContain('No trust binding yet.')

      await router.push('/projects/acme-web/settings')
      await flushPromises()

      expect(card(wrapper, 'Results from CI')!.find('ol[aria-label="Trust binding ci"]').text()).toContain('example/web')
      expect(card(wrapper, 'Results from CI')!.text()).not.toContain('No trust binding yet.')
    })
  })

  describe('the card Rules', () => {
    const rules = (wrapper: VueWrapper) => wrapper.get('section[aria-labelledby="rules-title"]')

    it('stands between Results from CI and Archive, and holds its one heading, an h2', async () => {
      const wrapper = await page()

      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Details', 'Results from CI', 'Rules', 'Archive'])
      expect(rules(wrapper).findAll('h1, h2, h3, h4, h5, h6').map(heading => [heading.element.tagName, heading.text()])).toEqual([['H2', 'Rules']])
      expect(fake.made('GET /v1/projects/acme-payments/rules')).toHaveLength(1)
    })

    it('lets an admin set the rule of the project, which the platform is asked for it by its slug', async () => {
      fake.answer('PUT /v1/projects/acme-payments/rules', { body: { resolveAfterRuns: 3, defaultBranch: 'main' } })
      const wrapper = await page()

      rules(wrapper).get('#rules-on').element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      rules(wrapper).get('form').element.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      expect(await fake.made('PUT /v1/projects/acme-payments/rules')[0]!.json()).toEqual({ resolveAfterRuns: 3 })
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Saved.')
    })

    it('tells a role that cannot set it the rule, and which role can', async () => {
      useSession().config.value = platformConfig()
      fake.answer('GET /v1/projects/acme-payments/rules', { body: { resolveAfterRuns: 3, defaultBranch: 'main' } })
      const wrapper = await page({ me: { ...viewer, role: 'viewer' } })

      expect(rules(wrapper).text()).toContain('Findings resolve after 3 complete runs on main that do not see them.')
      expect(rules(wrapper).text()).toContain('Your role, viewer, cannot set a rule: an admin can.')
      expect(rules(wrapper).find('form').exists()).toBe(false)
    })

    it('reads the rule of an archived project as it was, with no field', async () => {
      fake.answer('GET /v1/projects/acme-legacy/rules', { body: { resolveAfterRuns: 4, defaultBranch: 'main' } })
      const wrapper = await page({ slug: 'acme-legacy' })

      expect(rules(wrapper).text()).toContain('Findings resolve after 4 complete runs on main that do not see them.')
      expect(rules(wrapper).find('form').exists()).toBe(false)
    })

    it('reads the rule of the project it switched to, never the one it left', async () => {
      fake.answer('GET /v1/projects/acme-web/rules', { body: { resolveAfterRuns: 6, defaultBranch: 'trunk' } })
      const wrapper = await page({ list: [payments, web] })
      expect((rules(wrapper).get('#rules-runs').element as HTMLInputElement).value).toBe('3')

      await router.push('/projects/acme-web/settings')
      await flushPromises()

      expect((rules(wrapper).get('#rules-runs').element as HTMLInputElement).value).toBe('6')
      expect(rules(wrapper).text()).toContain('complete runs on trunk that do not see it')
    })
  })

  describe('the card Archive', () => {
    it('says what archiving keeps and refuses, for an admin, with a button that names the project, on no sheet', async () => {
      const wrapper = await page()

      const archive = card(wrapper, 'Archive')!
      expect(archive.find('h2').text()).toBe('Archive')
      expect(archive.text()).toContain('Archiving keeps every finding, run and decision readable, and refuses new results until the project is restored.')
      expect(archive.find('button').text()).toBe('Archive Acme payments')
      expect(archive.find('button').attributes('type')).toBe('button')
      expect(archive.find('button').classes()).toContain('text-destructive')
      // A long name takes two lines, which keep clear of the pill's edge, and one line keeps the button's 44 pixels.
      expect(archive.find('button').classes()).toEqual(expect.arrayContaining(['h-auto', 'min-h-11', 'py-2']))
      expect(archive.find('.qp-sheet').exists()).toBe(false)
    })

    it('draws a name that holds a hidden character as the text it is', async () => {
      const wrapper = await page({ list: [{ ...payments, name: `Ac${String.fromCharCode(0x202E)}me` }] })

      expect(card(wrapper, 'Archive')!.find('button').text()).toBe('Archive Ac<U+202E>me')
    })

    it('asks in the alert dialog, and archives the project on Archive', async () => {
      fake.answer('POST /v1/projects/acme-payments/archive', { body: { ...payments, archivedAt: '2026-12-08T09:00:00Z' } })
      const wrapper = await page()

      await card(wrapper, 'Archive')!.find('button').trigger('click')
      await flushPromises()
      const dialog = document.body.querySelector('[role="alertdialog"]')!
      expect(dialog.textContent).toContain('Archive Acme payments?')

      ;[...dialog.querySelectorAll('button')].find(button => button.textContent?.trim() === 'Archive')!.click()
      await flushPromises()

      expect(fake.made('POST /v1/projects/acme-payments/archive')).toHaveLength(1)
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Archived Acme payments.')
    })
  })

  describe('an archived project', () => {
    it('reads its values read-only, since the platform refuses a change, and draws no archive card', async () => {
      const wrapper = await page({ slug: 'acme-legacy' })

      expect(read(wrapper)).toEqual([['Name', 'Acme legacy'], ['Repository', 'https://code.example.com/acme/payments'], ['Default branch', 'main']])
      expect(card(wrapper, 'Details')!.find('h2 + p').text()).toBe(`${slugLead}acme-legacy.`)
      expect(wrapper.find('input').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Save changes')
      expect(card(wrapper, 'Archive')).toBeUndefined()
    })
  })

  describe('while the project is not there', () => {
    it('says it did not load, with a Reload, when the list did not', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const wrapper = await page({ list: null })

      expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('form').exists()).toBe(false)
    })

    it('says the project is not known, never another in its place, once the list is read and lacks it', async () => {
      const wrapper = await page({ slug: 'gone' })

      expect(wrapper.find('h1').text()).toBe('No such project: gone is not one you can read.')
      expect(wrapper.find('form').exists()).toBe(false)
      expect(wrapper.find('a').text()).toBe('Go to your projects')
    })

    it('draws the settings when the read of the list brings a project created elsewhere, and never says it unknown', async () => {
      fake.answer('GET /v1/projects', { body: [payments] })
      const wrapper = await page({ list: [web] })

      expect(wrapper.text()).not.toContain('No such project')
      expect(wrapper.find('h1').text()).toBe('Settings')
      expect(input(wrapper, 'Name').value).toBe('Acme payments')
    })

    it('says what it waits for once the wait has taken 300 ms', async () => {
      vi.useFakeTimers()
      try {
        platform.current = request => new URL(request.url).pathname === '/v1/projects' ? new Promise<Response>(() => undefined) : fake.fetch(request)
        const wrapper = await page({ list: [web] })
        expect(wrapper.find('[role="status"]').text()).toBe('')

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.find('[role="status"]').text()).toBe('Looking for acme-payments…')
      } finally {
        vi.useRealTimers()
      }
    })

    it('draws a skeleton after 300 ms while the list loads', async () => {
      vi.useFakeTimers()
      try {
        const wrapper = await page({ list: null })
        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(false)

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(true)
      } finally {
        vi.useRealTimers()
      }
    })
  })

  describe('the question Archive asks', () => {
    // The platform as it is: the list read after an archive holds the project archived, and after a restore, active.
    const answerAsThePlatformDoes = () => {
      let archivedNow = false
      const archivedPayments = { ...payments, archivedAt: '2026-12-08T09:00:00Z', archivedBy: { name: 'Ada' } }
      fake.answer('GET /v1/projects', () => ({ body: [archivedNow ? archivedPayments : payments, legacy] }))
      fake.answer('POST /v1/projects/acme-payments/archive', () => {
        archivedNow = true
        return { body: archivedPayments }
      })
      fake.answer('POST /v1/projects/acme-payments/restore', () => {
        archivedNow = false
        return { body: payments }
      })
    }
    const dialog = () => document.body.querySelector('[role="alertdialog"]')
    const press = (name: string) => [...dialog()!.querySelectorAll('button')].find(button => button.textContent?.trim() === name)!.click()
    const content = () => {
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
    }

    it('stays closed once the project is archived and restored, by the toast\'s Undo and by the banner\'s Restore, and the focus goes to the page\'s content', async () => {
      answerAsThePlatformDoes()
      content()
      const wrapper = await page()
      await card(wrapper, 'Archive')!.find('button').trigger('click')
      await flushPromises()
      expect(dialog()!.textContent).toContain('Archive Acme payments?')

      press('Archive')
      await flushPromises()
      await vi.waitFor(() => expect(dialog()).toBeNull())

      expect(useProjects().list.value?.[0]?.archivedAt).toBeDefined()
      expect(card(wrapper, 'Archive')).toBeUndefined()
      await vi.waitFor(() => expect(document.activeElement).toBe(document.getElementById('main')))

      // The toast's Undo.
      ;(vi.mocked(toast).mock.calls.at(-1)![1]!.action as { onClick: () => void }).onClick()
      await flushPromises()
      expect(useProjects().list.value?.[0]?.archivedAt).toBeUndefined()
      expect(dialog()).toBeNull()

      // The banner's Restore, after the project was archived again by another person.
      await useProjects().archive('acme-payments')
      await flushPromises()
      await useProjects().restore('acme-payments')
      await flushPromises()
      expect(dialog()).toBeNull()
      expect(card(wrapper, 'Archive')).toBeDefined()
    })

    it('gives the focus back to the button that asked when it is cancelled', async () => {
      answerAsThePlatformDoes()
      content()
      const wrapper = await page()
      const button = card(wrapper, 'Archive')!.find('button')
      await button.trigger('click')
      await flushPromises()

      press('Cancel')
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      await vi.waitFor(() => expect(document.activeElement).toBe(button.element))
      expect(fake.made('POST /v1/projects/acme-payments/archive')).toHaveLength(0)
    })
  })

  describe('when the person switches to another project', () => {
    const others = [payments, web, legacy]
    const values = (wrapper: VueWrapper) => ['Name', 'Repository', 'Default branch'].map(label => input(wrapper, label).value)

    beforeEach(() => {
      fake.answer('GET /v1/projects', { body: others })
    })

    it('says nothing of a save made on the project it left', async () => {
      fake.answer('PATCH /v1/projects/acme-payments', { body: { ...payments, name: 'Payments' } })
      const wrapper = await page({ list: others })
      await type(wrapper, 'Name', 'Payments')
      await wrapper.find('form').trigger('submit')
      await flushPromises()
      expect(wrapper.find('[role="status"]').text()).toBe('Saved.')

      await router.push('/projects/acme-web/settings')
      await flushPromises()

      expect(wrapper.find('[role="status"]').text()).toBe('')
      expect(values(wrapper)).toEqual(['Acme web', 'https://code.example.com/acme/web', 'trunk'])
    })

    it('says nothing of a refusal made on the project it left', async () => {
      fake.answer('PATCH /v1/projects/acme-payments', problem(422, 'project.repository-invalid', 'The repository must read https://<host>/<owner>/<name>.'))
      const wrapper = await page({ list: others })
      await type(wrapper, 'Repository', 'http://code.example.com/acme/payments')
      await wrapper.find('form').trigger('submit')
      await flushPromises()
      expect(wrapper.find('[role="alert"]').exists()).toBe(true)

      await router.push('/projects/acme-web/settings')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(input(wrapper, 'Repository').getAttribute('aria-invalid')).toBeNull()
    })

    it('drops the answer of a save that arrives once the person has left the project: no fill, no Saved., no refusal', async () => {
      let release: () => void = () => undefined
      const held = new Promise<void>((resolve) => { release = resolve })
      const wrapper = await page({ list: others })
      platform.current = async (request) => {
        if (request.method === 'PATCH') {
          await held
        }
        return fake.fetch(request)
      }
      fake.answer('PATCH /v1/projects/acme-payments', { body: { ...payments, name: 'Payments' } })
      await type(wrapper, 'Name', 'Payments')
      await wrapper.find('form').trigger('submit')

      await router.push('/projects/acme-web/settings')
      await flushPromises()
      release()
      await flushPromises()

      expect(fake.made('PATCH /v1/projects/acme-payments')).toHaveLength(1)
      expect(values(wrapper)).toEqual(['Acme web', 'https://code.example.com/acme/web', 'trunk'])
      expect(wrapper.find('[role="status"]').text()).toBe('')
      expect(saveButton(wrapper).attributes('aria-disabled')).toBe('true')
    })

    it('drops the refusal of a save that arrives once the person has left the project', async () => {
      let release: () => void = () => undefined
      const held = new Promise<void>((resolve) => { release = resolve })
      const wrapper = await page({ list: others })
      platform.current = async (request) => {
        if (request.method === 'PATCH') {
          await held
        }
        return fake.fetch(request)
      }
      fake.answer('PATCH /v1/projects/acme-payments', problem(422, 'project.repository-invalid', 'The repository must read https://<host>/<owner>/<name>.'))
      await type(wrapper, 'Repository', 'http://code.example.com/acme/payments')
      await wrapper.find('form').trigger('submit')

      await router.push('/projects/acme-web/settings')
      await flushPromises()
      release()
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(values(wrapper)).toEqual(['Acme web', 'https://code.example.com/acme/web', 'trunk'])
    })
  })

  it('draws a name, a repository and a branch that hold a hidden character as their labels where they are read, never as the character', async () => {
    const hidden = { ...payments, name: `Ac${String.fromCharCode(0x202E)}me`, repository: 'http://code.example.com/acme/payments' }
    const wrapper = await page({ me: viewer, list: [hidden] })

    expect(wrapper.find('dd [data-shown-text]').exists()).toBe(true)
    expect(read(wrapper)[0]).toEqual(['Name', 'Ac<U+202E>me'])
    expect(wrapper.html()).not.toContain(String.fromCharCode(0x202E))
  })
})
