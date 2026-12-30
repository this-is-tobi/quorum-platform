import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import ExportButton from './ExportButton.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))
const saved = vi.hoisted(() => [] as Array<{ name: string, content: Blob }>)

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})
vi.mock('~/lib/save-file', () => ({ saveFile: (content: Blob, name: string) => saved.push({ name, content }) }))

type Exports = components['schemas']['Exports']

const summary = 'GET /v1/projects/acme/exports'
const sarif = 'GET /v1/projects/acme/exports/sarif'
const cases = 'GET /v1/projects/acme/exports/bench-cases'

const held: Exports = {
  sarif: { results: 41, dismissed: 12, leftOut: { 'no-path': 2 } },
  benchCases: { tune: { cases: 48, true: 20, false: 28 }, heldOut: { cases: 9, true: 4, false: 5 }, leftOut: { 'no-commit': 3 } },
  agreement: { true: 24, false: 33, blind: 40, target: { from: 150, to: 170 }, pairs: { bothTrue: 5, bothFalse: 4, firstTrue: 2, secondTrue: 1, leftOut: 0 }, minPairs: 30, disagreements: 0 },
  publicViews: { runs: 2, of: 5 },
}
const nothing: Exports = {
  ...held,
  sarif: { results: 0, dismissed: 0, leftOut: {} },
  benchCases: { tune: { cases: 0, true: 0, false: 0 }, heldOut: { cases: 0, true: 0, false: 0 }, leftOut: {} },
  publicViews: { runs: 0, of: 0 },
}

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(summary, { body: held })
  fake.answer(sarif, { body: { version: '2.1.0' } })
  fake.answer(cases, { body: 'name' })
  saved.length = 0
  useSession().reset()
  useSession().me.value = person('triager', ['findings.read', 'findings.export', 'decisions.write'])
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')
const words = () => dialog()!.textContent ?? ''
const button = (name: string) => [...dialog()!.querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === name)
const region = (name: string) => [...dialog()!.querySelectorAll<HTMLElement>('section')].find(section => document.getElementById(section.getAttribute('aria-labelledby') ?? '')?.textContent?.trim() === name)!
const checkbox = () => dialog()!.querySelector<HTMLElement>('[role="checkbox"]')

async function press(target: HTMLElement | undefined | null) {
  target!.click()
  await flushPromises()
}

async function opened() {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component }, { path: '/projects/:project/labels', name: 'blind-labels', component }, { path: '/projects/:project/settings', name: 'project-settings', component }],
  })
  await router.push('/')
  mounted = mount(ExportButton, { attachTo: document.body, props: { project: 'acme', name: 'Acme payments' }, global: { plugins: [router] } })
  await press(mounted.get('button').element)
  await vi.waitFor(() => expect(dialog()).not.toBeNull())
  await flushPromises()
  return mounted
}

describe('exportButton', () => {
  it('opens a dialog that says what each file holds, what it leaves out and what it is for', async () => {
    await opened()

    expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Export the findings of Acme payments')
    expect(document.getElementById(dialog()!.getAttribute('aria-describedby')!)?.textContent).toBe('Each file is of the whole project, whatever the list is filtered by.')
    const findings = region('Findings').textContent
    expect(findings).toContain('One SARIF file, for GitHub code scanning or DefectDojo.')
    expect(findings).toContain('41 findings.')
    expect(findings).toContain('Include the 12 that people set aside')
    expect(findings).toContain('2 left out: their files are no place in a repository.')
    expect(findings).toContain('2 of 5 runs are public views, which withhold what was discarded.')
    const bench = region('Cases for quorum bench').textContent
    expect(bench).toContain('48 cases to tune with: 20 true, 28 false.')
    expect(bench).toContain('9 cases held out: 4 true, 5 false.')
    expect(bench).toContain('Never tune a prompt or a guideline with the held-out cases.')
    expect(bench).toContain('3 left out: their runs name no commit.')
    expect(bench).toContain('9 of 12 pairs agree')
  })

  it('draws the two files as parts a rule sets apart, each count beside its button, the notes as a list', async () => {
    await opened()

    for (const name of ['Findings', 'Cases for quorum bench']) {
      expect([...region(name).classList]).toContain('border-t')
      expect([...region(name).classList]).not.toContain('rounded-lg')
    }
    const row = button('Download the findings')!.parentElement!
    expect(row.textContent).toContain('41 findings.')
    expect([...row.classList]).toContain('justify-between')
    const notes = [...region('Cases for quorum bench').querySelectorAll('li')].map(line => line.textContent?.trim())
    expect(notes[0]).toBe('Never tune a prompt or a guideline with the held-out cases.')
    expect([...region('Cases for quorum bench').querySelector('ul')!.classList]).toContain('list-disc')
  })

  it('saves the findings, without those set aside unless they are asked for, and says that the audit log has it', async () => {
    await opened()

    await press(button('Download the findings'))
    expect(new URL(fake.made(sarif)[0]!.url).search).toBe('')
    expect(saved.map(({ name }) => name)).toEqual(['acme.sarif'])
    expect(await saved[0]!.content.text()).toBe('{"version":"2.1.0"}')
    expect(region('Findings').querySelector('[role="status"]')!.textContent?.trim()).toBe('Downloaded acme.sarif. The audit log says who took it.')
    expect(region('Findings').querySelector('[role="status"]')!.classList).not.toContain('sr-only')

    await press(checkbox())
    expect(words()).toContain('53 findings, 12 of them set aside.')
    await press(button('Download the findings'))
    expect(new URL(fake.made(sarif)[1]!.url).search).toBe('?suppressed=true')
  })

  it.each([
    ['Download the cases to tune with', 'tune', 'acme-tune.yaml'],
    ['Download the held-out cases', 'held-out', 'acme-held-out.yaml'],
  ])('%s', async (name, split, file) => {
    await opened()

    await press(button(name))

    expect(new URL(fake.made(cases)[0]!.url).search).toBe(`?split=${split}`)
    expect(saved.map(one => one.name)).toEqual([file])
    expect(region('Cases for quorum bench').querySelector('[role="status"]')!.textContent).toContain(`Downloaded ${file}.`)
    expect(region('Findings').querySelector('[role="status"]')!.textContent?.trim()).toBe('')
    // There for a screen reader to watch, and no empty line for the eye.
    expect(region('Findings').querySelector('[role="status"]')!.classList).toContain('sr-only')
  })

  it('takes one file at a time, and says which is on its way', async () => {
    await opened()
    let answer: (response: Response) => void = () => {}
    platform.current = () => new Promise((resolve) => {
      answer = resolve
    })

    await press(button('Download the findings'))

    expect(button('Download the findings')!.getAttribute('aria-busy')).toBe('true')
    expect(button('Download the cases to tune with')!.getAttribute('aria-disabled')).toBe('true')
    expect(button('Download the cases to tune with')!.getAttribute('aria-busy')).toBeNull()
    await press(button('Download the cases to tune with'))
    answer(new Response('{}', { status: 200 }))
    await flushPromises()
    expect(saved).toHaveLength(1)
    expect(button('Download the cases to tune with')!.getAttribute('aria-disabled')).toBeNull()
  })

  it('says a refusal where the file was asked for, in the platform\'s words, and saves nothing', async () => {
    fake.answer(sarif, problem(503, 'export.busy', 'Two exports are being made: try again in a few seconds.'))
    await opened()

    await press(button('Download the findings'))

    expect(region('Findings').querySelector('[role="alert"]')!.textContent?.trim()).toBe('Two exports are being made: try again in a few seconds.')
    expect(region('Cases for quorum bench').querySelector('[role="alert"]')).toBeNull()
    expect(saved).toEqual([])

    fake.answer(sarif, { body: {} })
    await press(button('Download the findings'))
    expect(region('Findings').querySelector('[role="alert"]')).toBeNull()
    expect(saved).toHaveLength(1)
  })

  it('says no more of the last file once another is refused', async () => {
    await opened()
    await press(button('Download the findings'))
    fake.answer(cases, problem(503, 'export.busy', 'Two exports are being made: try again in a few seconds.'))

    await press(button('Download the held-out cases'))

    expect(words()).not.toContain('Downloaded')
    expect(region('Cases for quorum bench').querySelector('[role="alert"]')!.textContent?.trim()).toBe('Two exports are being made: try again in a few seconds.')
    expect(region('Findings').querySelector('[role="alert"]')).toBeNull()
  })

  it('says that a file did not come when the platform is not reached', async () => {
    await opened()
    platform.current = () => Promise.reject(new TypeError('Failed to fetch'))

    await press(button('Download the findings'))

    expect(region('Findings').querySelector('[role="alert"]')!.textContent?.trim()).toBe('The file did not come: Failed to fetch. Try again.')
  })

  it.each([
    ['whoever may change them', ['findings.export', 'projects.write'], true],
    ['nobody else', ['findings.export'], false],
  ])('leads to the settings from a project with no repository, %s', async (_who, permissions, leads) => {
    useSession().me.value = person('triager', permissions)
    fake.answer(cases, problem(409, 'export.no-repository', 'Bench cases need the project\'s repository as https://<host>/<owner>/<name>: set it in Settings.'))
    await opened()

    await press(button('Download the cases to tune with'))

    expect(region('Cases for quorum bench').querySelector('[role="alert"]')!.textContent).toContain('Bench cases need the project\'s repository')
    expect(dialog()!.querySelector('a[href="/projects/acme/settings"]') !== null).toBe(leads)
  })

  it('leads to the settings for no other refusal', async () => {
    useSession().me.value = person('admin', ['findings.export', 'projects.write'])
    fake.answer(cases, problem(409, 'export.no-case', 'No labelled finding makes a case of this file yet.'))
    await opened()

    await press(button('Download the cases to tune with'))

    expect(region('Cases for quorum bench').querySelector('[role="alert"]')!.textContent).toContain('No labelled finding makes a case')
    expect(dialog()!.querySelector('a[href="/projects/acme/settings"]')).toBeNull()
  })

  it('leads nobody to a page of labels where they may not label', async () => {
    useSession().me.value = person('triager', ['findings.export'])
    fake.answer(summary, { body: nothing })
    await opened()

    expect(region('Cases for quorum bench').textContent).toContain('No label makes a case yet.')
    expect(dialog()!.querySelector('a[href="/projects/acme/labels"]')).toBeNull()
  })

  it('closes when its page turns to another project', async () => {
    const wrapper = await opened()

    await wrapper.setProps({ project: 'other', name: 'Other' })

    await vi.waitFor(() => expect(dialog()).toBeNull())
  })

  it('offers no file of nothing, and leads whoever may label to the page', async () => {
    fake.answer(summary, { body: nothing })
    await opened()

    expect(region('Findings').textContent).toContain('Nothing to export yet.')
    expect(region('Cases for quorum bench').textContent).toContain('No label makes a case yet.')
    expect([...dialog()!.querySelectorAll('button')].map(one => one.textContent?.trim()).filter(name => name?.startsWith('Download'))).toEqual([])
    expect(checkbox()).toBeNull()
    expect(dialog()!.querySelector('a[href="/projects/acme/labels"]')!.textContent?.trim()).toBe('Label findings blind')
    expect(words()).not.toContain('pairs agree')
  })

  it('offers the findings people set aside once they are asked for, where there is no other', async () => {
    fake.answer(summary, { body: { ...held, sarif: { results: 0, dismissed: 2, leftOut: {} } } })
    await opened()
    expect(region('Findings').textContent).toContain('No finding but those people set aside.')
    expect(button('Download the findings')).toBeUndefined()

    await press(checkbox())

    expect(region('Findings').textContent).toContain('2 findings, set aside.')
    await press(button('Download the findings'))
    expect(saved).toHaveLength(1)
  })

  it('offers the one file of cases that holds some', async () => {
    fake.answer(summary, { body: { ...held, benchCases: { ...held.benchCases, heldOut: { cases: 0, true: 0, false: 0 } } } })
    await opened()

    expect(words()).toContain('No case held out yet.')
    expect(button('Download the cases to tune with')).toBeDefined()
    expect(button('Download the held-out cases')).toBeUndefined()
  })

  it('offers every file while the counts did not load, and reads them again', async () => {
    fake.answer(summary, problem(500, 'internal', 'The platform failed.'))
    await opened()

    expect(words()).toContain('What the files hold did not load: The platform failed. Reload to try again.')
    expect(words()).toContain('Include those that people set aside')
    for (const name of ['Download the findings', 'Download the cases to tune with', 'Download the held-out cases']) {
      expect(button(name)).toBeDefined()
    }

    fake.answer(summary, { body: held })
    await press(button('Reload'))
    expect(words()).toContain('41 findings.')
  })

  it('gives the focus back to its button, and reads the counts afresh when it opens again', async () => {
    const wrapper = await opened()

    await press(button('Close'))
    await vi.waitFor(() => expect(dialog()).toBeNull())
    expect(document.activeElement).toBe(wrapper.get('button').element)

    fake.answer(summary, { body: nothing })
    await press(wrapper.get('button').element)
    await vi.waitFor(() => expect(dialog()).not.toBeNull())
    await flushPromises()
    expect(fake.made(summary)).toHaveLength(2)
    expect(words()).toContain('Nothing to export yet.')
  })
})
