import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { lastSubmission as lastSubmissionLine, stepYaml } from '~/lib/words/ci'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import CiTrustCard from './CiTrustCard.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Binding = components['schemas']['Binding']
type Bindings = components['schemas']['Bindings']
type Project = components['schemas']['Project']

const github = 'https://token.actions.githubusercontent.com'
const project: Project = { slug: 'example-project', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const binding: Binding = {
  name: 'ci',
  issuer: github,
  repository: 'example/project',
  repositoryId: 74,
  ownerId: 65,
  workflow: '.github/workflows/quorum.yml',
  events: ['push', 'pull_request'],
  createdAt: '2026-12-10T09:00:00Z',
  updatedAt: '2026-12-10T09:00:00Z',
}
const review: Binding = { ...binding, name: 'review', repositoryId: 75, workflow: '.github/workflows/review.yml', events: ['pull_request'] }
const listed = (given: Partial<Bindings> = {}): Bindings => ({ items: [binding], issuers: [github], project: 'example-project', submitURL: 'https://platform.example.com', ...given })
const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person('admin', ['projects.read', 'projects.write'])
const triager = person('triager', ['projects.read', 'runs.upload'])
const listPath = 'GET /v1/projects/example-project/trust-bindings'
const putPath = (name = 'ci') => `PUT /v1/projects/example-project/trust-bindings/${name}`
const deletePath = (name = 'ci') => `DELETE /v1/projects/example-project/trust-bindings/${name}`

// The clipboard the test environment holds, put back after a test that replaced it.
const clipboard = navigator.clipboard

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function card(options: { me?: ReturnType<typeof person>, project?: Project, hash?: string } = {}) {
  useSession().me.value = options.me ?? admin
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:project/settings', name: 'project-settings', component }, { path: '/projects/:project/runs/:run', name: 'run', component }],
  })
  await router.push(`/projects/example-project/settings${options.hash ?? ''}`)
  mounted = mount(CiTrustCard, { props: { project: options.project ?? project }, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const dialog = () => document.body.querySelector('[role="dialog"]')
const alertDialog = () => document.body.querySelector('[role="alertdialog"]')
const buttons = (wrapper: VueWrapper) => wrapper.findAll('button').map(button => button.text())
const press = (root: ParentNode, name: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === name)!.click()
// The bindings the card lists, by the names of their lists, and what each box of one says.
const listOf = (wrapper: VueWrapper) => wrapper.findAll('ol[aria-label]').map(list => list.attributes('aria-label')!.replace('Trust binding ', ''))
const boxes = (wrapper: VueWrapper, name = 'ci') => wrapper.findAll(`ol[aria-label="Trust binding ${name}"] > li`).map(box => box.findAll('p').map(line => line.text()))
const whatItClaims = ['example/project', 'repository id 74', 'owner id 65']
const under = (wrapper: VueWrapper) => wrapper.findAll('p').filter(line => line.element.closest('ol') === null)

async function type(id: string, value: string) {
  const input = document.body.querySelector<HTMLInputElement>(`[role="dialog"] #${id}`)!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

// The tab changes: what a person does by leaving it for the CI's run page and coming back.
function tab(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useStepUp().reset()
  useSession().config.value = platformConfig()
  fake.answer(listPath, { body: listed() })
})

afterEach(() => {
  Reflect.deleteProperty(document, 'visibilityState')
  Object.defineProperty(navigator, 'clipboard', { value: clipboard, configurable: true })
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useAnnouncer().reset()
  vi.useRealTimers()
})

describe('ciTrustCard', () => {
  it('is the part Results from CI, headed by an h2 that the dashboard\'s link leads to, with what a CI job does under it, over its sheet', async () => {
    const wrapper = await card()

    const part = wrapper.find('section[aria-labelledby="results-from-ci"]')
    const heading = part.find('h2')
    expect(heading.text()).toBe('Results from CI')
    expect(heading.attributes('id')).toBe('results-from-ci')
    expect(part.find('h2 + p').text()).toBe('A CI job sends each result here with quorum-runner, with no upload. The platform checks the job\'s token against a trust binding: the repository, the workflow and the events it accepts.')
    expect(part.find('.qp-sheet h2').exists()).toBe(false)
  })

  describe('for a role that cannot read the trust', () => {
    it('says which role can, in the sentence of the app, and asks the platform nothing, and offers nothing', async () => {
      const wrapper = await card({ me: triager })

      expect(wrapper.text()).toContain('Your role, triager, cannot manage CI\'s trust: an admin can.')
      expect(fake.made(listPath)).toHaveLength(0)
      expect(wrapper.findAll('button')).toHaveLength(0)
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    })

    it('reads the trust once the role becomes one that can', async () => {
      const wrapper = await card({ me: triager })

      useSession().me.value = admin
      await flushPromises()

      expect(fake.made(listPath)).toHaveLength(1)
      expect(boxes(wrapper)[0]).toEqual(whatItClaims)
      expect(wrapper.text()).not.toContain('cannot manage')
    })
  })

  describe('while it loads, and when it does not', () => {
    it('says nothing for a fast load, and Loading Results from CI… once it has taken 300 ms', async () => {
      vi.useFakeTimers()
      platform.current = () => new Promise(() => undefined)
      const wrapper = await card()
      expect(wrapper.find('[role="status"]').exists()).toBe(true)
      expect(wrapper.find('[role="status"]').text()).toBe('')

      await vi.advanceTimersByTimeAsync(300)

      expect(wrapper.find('[role="status"]').text()).toBe('Loading Results from CI…')
    })

    it('says Results from CI did not load, with the platform\'s title and a Reload that reads again', async () => {
      fake.answer(listPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await card()

      const alert = wrapper.find('[role="alert"]')
      expect(alert.text()).toContain('Results from CI did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(alert.find('[data-shown-text]').exists()).toBe(true)
      expect(wrapper.findAll('button').map(button => button.text())).toEqual(['Reload'])

      fake.answer(listPath, { body: listed() })
      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(boxes(wrapper)[0]).toEqual(whatItClaims)
    })

    it('says the role\'s sentence, not the platform\'s title, when the platform refuses the role', async () => {
      fake.answer(listPath, problem(403, 'authz.denied', 'Your role cannot do this.'))
      const wrapper = await card()

      expect(wrapper.find('[role="alert"]').text()).toContain('Results from CI did not load: Your role, admin, cannot manage CI\'s trust: an admin can. Reload to try again.')
    })
  })

  describe('when the platform trusts no CI issuer', () => {
    it('says so, who sets one and that results arrive by upload, or from a terminal with a person\'s sign-in, and offers neither a binding to add nor a job to copy', async () => {
      fake.answer(listPath, { body: listed({ items: [], issuers: [] }) })
      const wrapper = await card()

      expect(wrapper.text()).toContain('This platform trusts no CI issuer, so results arrive by upload, or from a terminal with a person\'s sign-in. An operator sets QUORUM_PLATFORM_CI_ISSUERS.')
      expect(wrapper.text()).not.toContain('No trust binding yet.')
      expect(wrapper.findAll('button')).toHaveLength(0)
      expect(wrapper.find('section h3').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Waiting for a first submission')
    })

    it('lists a binding it already holds as inactive, with Remove to take it away and no Edit', async () => {
      fake.answer(listPath, { body: listed({ issuers: [] }) })
      const wrapper = await card()

      expect(boxes(wrapper)).toEqual([whatItClaims, ['.github/workflows/quorum.yml', 'on push and pull_request'], ['Example']])
      expect(wrapper.find('li').text()).toContain('Inactive: this platform trusts no CI issuer.')
      expect(buttons(wrapper)).toEqual(['Remove ci'])
      expect(wrapper.find('section h3').exists()).toBe(false)
    })
  })

  it('puts the focus on the card\'s heading once the last binding is removed where no binding can be added', async () => {
    fake.answer(listPath, { body: listed({ issuers: [] }) })
    fake.answer(deletePath(), { status: 204 })
    const wrapper = await card()
    await wrapper.find('#ci-remove-ci').trigger('click')
    await flushPromises()

    press(alertDialog()!, 'Remove')
    await flushPromises()

    await vi.waitFor(() => expect(alertDialog()).toBeNull())
    expect(wrapper.find('#ci-add').exists()).toBe(false)
    await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('h2').element))
  })

  describe('with no binding', () => {
    beforeEach(() => {
      fake.answer(listPath, { body: listed({ items: [] }) })
    })

    it('says no trust binding yet and offers Add a trust binding, with no status and no job', async () => {
      const wrapper = await card()

      expect(wrapper.text()).toContain('No trust binding yet.')
      expect(buttons(wrapper)).toEqual(['Add a trust binding'])
      expect(wrapper.find('li').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Waiting for a first submission')
      expect(wrapper.find('section h3').exists()).toBe(false)
    })
  })

  describe('with a binding', () => {
    it('wires what a token must claim to the project: three boxes, a list whose text is the binding whole', async () => {
      const wrapper = await card()

      expect(boxes(wrapper)).toEqual([whatItClaims, ['.github/workflows/quorum.yml', 'on push and pull_request'], ['Example', 'Waiting for a first submission']])
      const list = wrapper.find('ol[aria-label="Trust binding ci"]')
      expect(list.attributes('role')).toBe('list')
      for (const said of ['example/project', 'repository id 74', 'owner id 65', '.github/workflows/quorum.yml', 'on push and pull_request', 'Example']) {
        expect(list.text()).toContain(said)
      }
      expect(list.findAll(':scope > li').map(box => box.find('[data-joint][aria-hidden="true"]').exists())).toEqual([false, true, true])
    })

    it('writes the workflow\'s path whole in the code\'s face, which breaks after its slashes alone', async () => {
      const wrapper = await card()

      const title = wrapper.findAll('ol[aria-label="Trust binding ci"] > li')[1]!.find('p')
      expect(title.text()).toBe('.github/workflows/quorum.yml')
      expect(title.findAll('wbr')).toHaveLength(2)
      expect(title.findAll('[data-shown-text]').every(piece => piece.classes('font-mono') || piece.element.closest('.font-mono') !== null)).toBe(true)
    })

    it('puts Add a trust binding first beside the one binding\'s Edit and Remove, which name it', async () => {
      const wrapper = await card()

      expect(buttons(wrapper).slice(0, 3)).toEqual(['Add a trust binding', 'Edit ci', 'Remove ci'])
      for (const id of ['ci-add', 'ci-edit-ci', 'ci-remove-ci']) {
        expect(wrapper.find(`#${id}`).attributes('aria-label'), id).toBeUndefined()
        expect(wrapper.find('li').find(`#${id}`).exists(), id).toBe(true)
      }
    })

    it('lists several one after the other, each with its own buttons, and Add a trust binding after them', async () => {
      fake.answer(listPath, { body: listed({ items: [binding, review] }) })
      const wrapper = await card()

      expect(listOf(wrapper)).toEqual(['ci', 'review'])
      expect(boxes(wrapper, 'review')).toEqual([['example/project', 'repository id 75', 'owner id 65'], ['.github/workflows/review.yml', 'on pull_request'], ['Example']])
      expect(buttons(wrapper).slice(0, 5)).toEqual(['Edit ci', 'Remove ci', 'Edit review', 'Remove review', 'Add a trust binding'])
      expect(wrapper.findAll('li #ci-add')).toHaveLength(0)
    })

    it('says whether CI has submitted in one line under several, since the platform does not say which binding sent', async () => {
      fake.answer(listPath, { body: listed({ items: [binding, review] }) })
      const waiting = await card()
      expect(under(waiting).filter(line => line.text() === 'Waiting for a first submission')).toHaveLength(1)
      // A card left mounted would go on reading for the tests after this one.
      waiting.unmount()

      fake.answer(listPath, { body: listed({ items: [binding, review], lastSubmission: { run: 17, at: new Date(Date.now() - 2 * 3_600_000).toISOString() } }) })
      const wrapper = await card()
      const status = under(wrapper).find(line => line.text().startsWith('Last submission'))!
      expect(status.text()).toBe(lastSubmissionLine(17, '2h ago'))
      expect(status.find('a').attributes('href')).toBe('/projects/example-project/runs/17')
      expect(wrapper.text()).not.toContain('last sent')
    })

    it('says an issuer that is not trusted any more beside the binding that names it, and keeps Edit, which can move it', async () => {
      fake.answer(listPath, { body: listed({ items: [{ ...binding, issuer: 'https://gone.example.com' }], issuers: [github] }) })
      const wrapper = await card()

      expect(wrapper.find('li').text()).toContain('Inactive: its issuer is not trusted here any more.')
      expect(wrapper.findAll('ol > li').map(box => box.find('[data-joint]').exists())).toEqual([false, true, false])
      expect(buttons(wrapper)).toContain('Edit ci')
    })

    it('draws no job and no waiting line while every binding is inactive, since none could match a token', async () => {
      const gone = { ...binding, issuer: 'https://gone.example.com' }
      fake.answer(listPath, { body: listed({ items: [gone], issuers: [github] }) })
      const wrapper = await card()

      expect(wrapper.find('li').text()).toContain('Inactive: its issuer is not trusted here any more.')
      expect(wrapper.find('section h3').exists()).toBe(false)
      expect(wrapper.find('pre').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Waiting for a first submission')
      expect(buttons(wrapper)).toEqual(['Add a trust binding', 'Edit ci', 'Remove ci'])
    })

    it('draws the job and the waiting line once one binding is active among inactive ones', async () => {
      const gone = { ...binding, name: 'old', issuer: 'https://gone.example.com' }
      fake.answer(listPath, { body: listed({ items: [binding, gone], issuers: [github] }) })
      const wrapper = await card()

      expect(wrapper.find('section h3').text()).toBe('The job to copy')
      expect(wrapper.text()).toContain('Waiting for a first submission')
    })

    it('says Waiting for a first submission, with a clock, while CI has submitted nothing', async () => {
      const wrapper = await card()

      const status = wrapper.findAll('p').find(line => line.text() === 'Waiting for a first submission')!
      expect(status.exists()).toBe(true)
      expect(status.find('svg.lucide-clock').exists()).toBe(true)
      expect(status.find('svg').attributes('aria-hidden')).toBe('true')
    })

    it('reads its list again when the tab comes back while it waits, and shows the run that arrived, the list staying as it was meanwhile', async () => {
      let reads = 0
      fake.answer(listPath, () => ({ body: listed(++reads === 1 ? {} : { lastSubmission: { run: 1, at: new Date(Date.now() - 60_000).toISOString() } }) }))
      const wrapper = await card()
      expect(wrapper.text()).toContain('Waiting for a first submission')

      tab('visible')
      expect(wrapper.find('[role="status"]').exists()).toBe(false)
      expect(listOf(wrapper)).toHaveLength(1)
      await flushPromises()

      expect(reads).toBe(2)
      expect(boxes(wrapper)[2]).toEqual(['Example', 'last sent run #1, 1m ago'])
      expect(wrapper.text()).not.toContain('Waiting for a first submission')
      tab('visible')
      await flushPromises()
      expect(reads).toBe(2)
    })

    it('reads nothing again for a tab that goes hidden, and keeps what it shows when the read fails', async () => {
      let reads = 0
      fake.answer(listPath, () => ++reads === 1 ? { body: listed() } : problem(503, 'server.unavailable', 'The platform is busy.'))
      const wrapper = await card()

      tab('hidden')
      await flushPromises()
      expect(reads).toBe(1)

      tab('visible')
      await flushPromises()
      expect(reads).toBe(2)
      expect(wrapper.text()).toContain('Waiting for a first submission')
      expect(listOf(wrapper)).toHaveLength(1)
      expect(wrapper.text()).not.toContain('did not load')
    })

    it('says in the third box of the one binding the run it last sent, linked, and its time as a time', async () => {
      fake.answer(listPath, { body: listed({ lastSubmission: { run: 17, at: new Date(Date.now() - 2 * 3_600_000).toISOString() } }) })
      const wrapper = await card()

      const status = wrapper.findAll('ol > li')[2]!.findAll('p')[1]!
      expect(status.text()).toBe('last sent run #17, 2h ago')
      expect(status.find('a').text()).toBe('run #17')
      expect(status.find('a').attributes('href')).toBe('/projects/example-project/runs/17')
      expect(status.find('time').text()).toBe('2h ago')
      expect(wrapper.text()).not.toContain('Waiting for a first submission')
      expect(wrapper.text()).not.toContain('Last submission')
    })

    it('keeps the last submission of a project whose bindings were all removed, since the run is still there', async () => {
      fake.answer(listPath, { body: listed({ items: [], lastSubmission: { run: 3, at: new Date(Date.now() - 60_000).toISOString() } }) })
      const wrapper = await card()

      expect(wrapper.text()).toContain('Last submission: run #3, 1m ago')
      expect(wrapper.text()).toContain('No trust binding yet.')
    })

    it('draws the job to copy: a heading, where it goes, the YAML in a focusable, named block and a Copy', async () => {
      const wrapper = await card()

      expect(wrapper.find('section h3').text()).toBe('The job to copy')
      expect(wrapper.text()).toContain('Add this job to the workflow, after the job that saves quorum\'s result as an artifact. The runner must reach https://platform.example.com. A self-hosted runner runs a fork\'s pull request too: use one that takes a single job and is removed, or require approval of outside contributors\' runs.')
      const block = wrapper.find('pre')
      expect(block.attributes('tabindex')).toBe('0')
      expect(block.attributes('aria-label')).toBe('The job, as YAML')
      expect(block.attributes('role')).toBe('region')
      expect(block.find('code').element.textContent).toBe(stepYaml('https://platform.example.com', 'example-project'))
      const copy = wrapper.findAll('button').find(button => button.text() === 'Copy')!
      expect(copy.attributes('aria-label')).toBe('Copy the job')
      expect(block.element.closest('.qp-sheet')).not.toBeNull()
      expect(block.classes()).toContain('overflow-x-auto')
    })

    it('says the job was not copied, not the identity, where the browser gives no clipboard, and the block selects whole with one click', async () => {
      Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
      const wrapper = await card()
      expect(wrapper.find('pre').classes()).toContain('select-all')

      await wrapper.findAll('button').find(button => button.text() === 'Copy')!.trigger('click')
      await flushPromises()

      expect(wrapper.text()).toContain('Not copied: select the job and copy it.')
      expect(wrapper.text()).not.toContain('select the identity')
    })

    it('copies the job whole, with the platform\'s address and the project\'s slug the platform gave', async () => {
      const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined)
      Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
      fake.answer(listPath, { body: listed({ submitURL: 'https://platform.example.com', project: 'example-project' }) })
      const wrapper = await card()

      await wrapper.findAll('button').find(button => button.text() === 'Copy')!.trigger('click')
      await flushPromises()

      expect(writeText).toHaveBeenCalledExactlyOnceWith(stepYaml('https://platform.example.com', 'example-project'))
      expect(writeText.mock.calls[0]![0]).toContain('quorum-runner submit --url https://platform.example.com --project example-project "$RUNNER_TEMP/quorum-result.json"')
    })

    it('draws the job through the inert path like the sentence above it, and copies the plain YAML', async () => {
      const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined)
      Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
      const url = `https://platform.example.com/${String.fromCharCode(0x202E)}`
      fake.answer(listPath, { body: listed({ submitURL: url }) })
      const wrapper = await card()

      const block = wrapper.find('pre')
      expect(block.find('code').element.textContent).toBe(stepYaml('https://platform.example.com/<U+202E>', 'example-project'))
      expect(block.html()).not.toContain(String.fromCharCode(0x202E))
      expect(block.findAll('code [data-shown-text]').length).toBe(stepYaml(url, 'example-project').split('\n').length)
      expect(block.attributes('tabindex')).toBe('0')
      expect(block.attributes('aria-label')).toBe('The job, as YAML')

      await wrapper.findAll('button').find(button => button.text() === 'Copy')!.trigger('click')
      await flushPromises()

      expect(writeText).toHaveBeenCalledExactlyOnceWith(stepYaml(url, 'example-project'))
    })

    it('draws a text a CI or an admin wrote as the text it is', async () => {
      fake.answer(listPath, { body: listed({ items: [{ ...binding, repository: `example/pro${String.fromCharCode(0x202E)}ject` }] }) })
      const wrapper = await card()

      expect(wrapper.find('li').text()).toContain('example/pro<U+202E>ject')
      expect(wrapper.html()).not.toContain(String.fromCharCode(0x202E))
    })
  })

  describe('for an archived project', () => {
    it('reads the bindings as they were, each under its name alone, with no button to add, edit or remove, and no job to copy', async () => {
      const wrapper = await card({ project: { ...project, archivedAt: '2026-12-02T09:00:00Z' } })

      expect(boxes(wrapper)[0]).toEqual(whatItClaims)
      expect(under(wrapper).map(line => line.text())).toContain('ci')
      expect(wrapper.findAll('button')).toHaveLength(0)
      expect(wrapper.find('section h3').exists()).toBe(false)
      expect(wrapper.find('pre').exists()).toBe(false)
    })
  })

  describe('adding a trust binding', () => {
    beforeEach(() => {
      fake.answer(listPath, { body: listed({ items: [binding] }) })
      fake.answer(putPath('ci-2'), { status: 201, body: { ...binding, name: 'ci-2' } })
    })

    it('opens the form on the first free name, and Cancel gives the focus back to Add a trust binding', async () => {
      const wrapper = await card()

      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()
      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Add a trust binding')
      expect(document.body.querySelector<HTMLInputElement>('[role="dialog"] #ci-name')!.value).toBe('ci-2')

      press(dialog()!, 'Cancel')
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-add').element))
      expect(fake.made(putPath('ci-2'))).toHaveLength(0)
    })

    it('adds the binding without replacing one, lists it in its place, says it, and puts the focus on its Edit', async () => {
      const wrapper = await card()
      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()
      await type('ci-repository-id', '74')
      await type('ci-owner-id', '65')

      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      const made = fake.made(putPath('ci-2'))[0]!
      expect(made.headers.get('If-None-Match')).toBe('*')
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(listOf(wrapper)).toEqual(['ci', 'ci-2'])
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-edit-ci-2').element))
      expect(useAnnouncer().message.value).toBe('Saved the trust binding ci-2.')
      expect(fake.made(listPath)).toHaveLength(1)
    })

    it('says where the job to copy is when the first binding brings it, and not for the next', async () => {
      fake.answer(listPath, { body: listed({ items: [] }) })
      fake.answer(putPath(), { status: 201, body: binding })
      fake.answer(putPath('ci-2'), { status: 201, body: { ...binding, name: 'ci-2' } })
      const wrapper = await card()
      expect(wrapper.find('section h3').exists()).toBe(false)

      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()
      await type('ci-repository-id', '74')
      await type('ci-owner-id', '65')
      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(useAnnouncer().message.value).toBe('Saved the trust binding ci. The job to copy is below.')
      expect(wrapper.find('section h3').text()).toBe('The job to copy')

      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()
      await type('ci-repository-id', '75')
      await type('ci-owner-id', '65')
      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(useAnnouncer().message.value).toBe('Saved the trust binding ci-2.')
    })

    it('says it too when an edit moves the one binding that was inactive onto a trusted issuer, since the job appears then', async () => {
      const gone = { ...binding, issuer: 'https://gone.example.com' }
      fake.answer(listPath, { body: listed({ items: [gone], issuers: [github] }) })
      fake.answer(putPath(), { body: binding })
      const wrapper = await card()
      expect(wrapper.find('section h3').exists()).toBe(false)

      await wrapper.find('#ci-edit-ci').trigger('click')
      await flushPromises()
      expect(document.getElementById('ci-forge-help')!.textContent).toBe('Its issuer, gone.example.com, is not trusted here any more: saving moves it to token.actions.githubusercontent.com, whose ids differ.')
      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(JSON.parse(await fake.made(putPath())[0]!.text()).issuer).toBe(github)
      expect(useAnnouncer().message.value).toBe('Saved the trust binding ci. The job to copy is below.')
    })

    it('reads the list again when the platform answered a save with no binding, and puts the focus on the saved binding\'s Edit', async () => {
      let reads = 0
      fake.answer(listPath, () => ({ body: listed({ items: ++reads === 1 ? [binding] : [binding, { ...binding, name: 'ci-2' }] }) }))
      fake.answer(putPath('ci-2'), { status: 204 })
      const wrapper = await card()
      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()
      await type('ci-repository-id', '75')
      await type('ci-owner-id', '65')

      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      await vi.waitFor(() => expect(listOf(wrapper)).toEqual(['ci', 'ci-2']))
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-edit-ci-2').element))
      expect(fake.made(listPath)).toHaveLength(2)
      expect(useAnnouncer().message.value).toBe('Saved the trust binding ci-2.')
    })

    it('shows trust-binding.name-taken under the name and leaves the list as it was', async () => {
      fake.answer(putPath('ci-2'), problem(412, 'trust-binding.name-taken', 'A trust binding of this name exists: choose another name, or edit that one.'))
      const wrapper = await card()
      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()

      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      expect(document.getElementById('ci-name-error')!.textContent).toBe('A trust binding of this name exists: choose another name, or edit that one.')
      expect(listOf(wrapper)).toHaveLength(1)
    })
  })

  describe('editing a trust binding', () => {
    it('opens the form on the binding, saves it in its place and puts the focus on its Edit', async () => {
      fake.answer(listPath, { body: listed({ items: [binding, review] }) })
      fake.answer(putPath('review'), { body: { ...review, workflow: '.github/workflows/other.yml' } })
      const wrapper = await card()

      await wrapper.find('#ci-edit-review').trigger('click')
      await flushPromises()
      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Edit the trust binding review')
      expect(document.body.querySelector<HTMLInputElement>('[role="dialog"] #ci-workflow')!.value).toBe('.github/workflows/review.yml')
      await type('ci-workflow', '.github/workflows/other.yml')
      dialog()!.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()

      expect(fake.made(putPath('review'))[0]!.headers.get('If-None-Match')).toBeNull()
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(listOf(wrapper)).toEqual(['ci', 'review'])
      expect(boxes(wrapper, 'review')[1]).toEqual(['.github/workflows/other.yml', 'on pull_request'])
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-edit-review').element))
    })

    it('gives the focus back to the Edit that opened the form when it is cancelled', async () => {
      fake.answer(listPath, { body: listed({ items: [binding, review] }) })
      const wrapper = await card()
      await wrapper.find('#ci-edit-review').trigger('click')
      await flushPromises()

      press(dialog()!, 'Cancel')
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-edit-review').element))
    })

    it('starts the next add on its own defaults, and never on the binding the last edit opened', async () => {
      const wrapper = await card()
      await wrapper.find('#ci-edit-ci').trigger('click')
      await flushPromises()
      press(dialog()!, 'Cancel')
      await vi.waitFor(() => expect(dialog()).toBeNull())

      await wrapper.find('#ci-add').trigger('click')
      await flushPromises()

      expect(document.body.querySelector<HTMLInputElement>('[role="dialog"] #ci-name')!.value).toBe('ci-2')
    })
  })

  describe('removing a trust binding', () => {
    beforeEach(() => {
      fake.answer(listPath, { body: listed({ items: [binding, review] }) })
      fake.answer(deletePath('review'), { status: 204 })
    })

    it('has the person confirm it is them before it, an edit or an add, and opens nothing', async () => {
      const wrapper = await card({ me: { ...admin, stepUp: { secondsLeft: 0, how: 'provider' } } })

      for (const [name, id] of [['Add a trust binding', 'ci-add'], ['Edit ci', 'ci-edit-ci'], ['Remove ci', 'ci-remove-ci']] as const) {
        useStepUp().asking.value = false
        press(wrapper.element.parentElement!, name)
        await flushPromises()

        expect(useStepUp().asking.value, name).toBe(true)
        expect(dialog() ?? alertDialog(), name).toBeNull()
        expect(useStepUp().backToControl(), name).toBe(true)
        expect(document.activeElement?.id).toBe(id)
      }
    })

    it('asks first, by name, and says what ends, with Remove and Cancel, and sends nothing until Remove', async () => {
      const wrapper = await card()

      await wrapper.find('#ci-remove-review').trigger('click')
      await flushPromises()

      const asked = alertDialog()!
      expect(asked.textContent).toContain('Remove the trust binding review?')
      expect(asked.textContent).toContain('Jobs it accepted can no longer submit to Example, and the submit tokens it gave stop working now.')
      expect([...asked.querySelectorAll('button')].map(button => button.textContent?.trim())).toEqual(['Cancel', 'Remove'])
      expect(fake.made(deletePath('review'))).toHaveLength(0)
    })

    it('gives the focus back to the Remove that asked when it is cancelled', async () => {
      const wrapper = await card()
      await wrapper.find('#ci-remove-review').trigger('click')
      await flushPromises()

      press(alertDialog()!, 'Cancel')
      await flushPromises()

      await vi.waitFor(() => expect(alertDialog()).toBeNull())
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-remove-review').element))
      expect(fake.made(deletePath('review'))).toHaveLength(0)
      expect(listOf(wrapper)).toHaveLength(2)
    })

    it('removes the binding, says it, and puts the focus on Add a trust binding', async () => {
      const wrapper = await card()
      await wrapper.find('#ci-remove-review').trigger('click')
      await flushPromises()

      press(alertDialog()!, 'Remove')
      await flushPromises()

      expect(fake.made(deletePath('review'))).toHaveLength(1)
      await vi.waitFor(() => expect(alertDialog()).toBeNull())
      expect(listOf(wrapper)).toEqual(['ci'])
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.find('#ci-add').element))
      expect(useAnnouncer().message.value).toBe('Removed the trust binding review.')
    })

    it('keeps the question open and says the platform\'s refusal as the text it is, when it refuses', async () => {
      fake.answer(deletePath('review'), problem(409, 'project.archived', `Example${String.fromCharCode(0x202E)} is archived: it takes no new result.`))
      const wrapper = await card()
      await wrapper.find('#ci-remove-review').trigger('click')
      await flushPromises()

      press(alertDialog()!, 'Remove')
      await flushPromises()

      expect(alertDialog()!.querySelector('[role="alert"]')!.textContent).toBe('Example<U+202E> is archived: it takes no new result.')
      expect(listOf(wrapper)).toHaveLength(2)
    })
  })

  describe('when the address leads to the card', () => {
    it('puts the focus on its heading, which the page then shows', async () => {
      const wrapper = await card({ hash: '#results-from-ci' })

      expect(document.activeElement).toBe(wrapper.find('h2').element)
      expect(wrapper.find('h2').attributes('tabindex')).toBe('-1')
    })

    it('leaves the focus alone when the address leads nowhere in particular', async () => {
      const wrapper = await card()

      expect(document.activeElement).not.toBe(wrapper.find('h2').element)
    })
  })
})
