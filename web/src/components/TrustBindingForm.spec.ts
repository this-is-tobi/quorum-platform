import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import TrustBindingForm from './TrustBindingForm.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Binding = components['schemas']['Binding']

const github = 'https://token.actions.githubusercontent.com'
const other = 'https://code.example.com'
const project = { slug: 'example-project', repository: 'https://github.com/example/project' }
const saved: Binding = {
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
const putPath = (name = 'ci') => `PUT /v1/projects/example-project/trust-bindings/${name}`

// The clipboard the test environment holds, put back after a test that replaced it.
const clipboard = navigator.clipboard

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined
let opener: HTMLButtonElement

async function form(props: Partial<InstanceType<typeof TrustBindingForm>['$props']> = {}, open = true) {
  mounted = mount(TrustBindingForm, {
    props: { open, project, issuers: [github], taken: [], returnFocusTo: 'ci-add', ...props },
    attachTo: document.body,
  })
  await flushPromises()
  return mounted
}

const dialog = () => document.body.querySelector('[role="dialog"]')
const field = (id: string) => document.body.querySelector<HTMLInputElement>(`[role="dialog"] #${id}`)!
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
const labels = () => [...document.body.querySelectorAll('[role="dialog"] label')].map(label => label.textContent?.trim())
const checked = () => [...document.body.querySelectorAll<HTMLInputElement>('[role="dialog"] input[type="checkbox"]')].filter(box => box.checked).map(box => box.id.replace('ci-event-', ''))

async function type(id: string, value: string) {
  const input = field(id)
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

async function submit() {
  document.body.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

async function fill() {
  await type('ci-repository-id', '74')
  await type('ci-owner-id', '65')
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().config.value = platformConfig()
  useSession().me.value = { name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: ['projects.write'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  fake.answer(putPath(), { status: 201, body: saved })
  opener = document.createElement('button')
  opener.id = 'ci-add'
  opener.textContent = 'Add a trust binding'
  document.body.append(opener)
})

afterEach(() => {
  // What a test gave the page for a clipboard is gone with it.
  Object.defineProperty(navigator, 'clipboard', { value: clipboard, configurable: true })
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useAnnouncer().reset()
})

describe('trustBindingForm', () => {
  it('keeps its title, its close button and its buttons out of the part that scrolls, which holds every field', async () => {
    await form()

    // On a window tall enough for a head and a foot: under it the whole dialog scrolls, as every dialog does.
    const fields = dialog()!.querySelector('[data-fields]')!
    expect([...fields.classList]).toContain('tall:overflow-y-auto')
    expect([...fields.classList]).not.toContain('overflow-y-auto')
    expect([...dialog()!.classList]).toEqual(expect.arrayContaining(['overflow-y-auto', 'tall:overflow-hidden']))
    for (const input of dialog()!.querySelectorAll('input, select, fieldset, code')) {
      expect(fields.contains(input), input.id).toBe(true)
    }
    for (const outside of ['[data-slot="dialog-title"]', '[data-slot="dialog-close"]', '[data-slot="dialog-footer"]']) {
      expect(fields.querySelector(outside), outside).toBeNull()
      expect(dialog()!.querySelector(outside), outside).not.toBeNull()
    }
    expect(dialog()!.querySelector('form')!.contains(dialog()!.querySelector('[data-slot="dialog-footer"]'))).toBe(true)
  })

  it('is a dialog named Add a trust binding, with the fields of a binding, each with its words', async () => {
    await form()

    expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Add a trust binding')
    expect(labels()).toEqual(['Name', 'Repository', 'Repository id', 'Owner id', 'Workflow file', 'push', 'pull_request', 'workflow_dispatch', 'schedule'])
    expect(document.body.querySelector('[role="dialog"] legend')!.textContent).toBe('Events')
    const helps = [...document.body.querySelectorAll('[role="dialog"] [data-slot="field-description"]')].map(help => help.textContent)
    expect(helps).toEqual([
      'Lowercase letters, digits and hyphens, as this list shows it.',
      'owner/name, as on github.com',
      'The workflow that submits, such as .github/workflows/quorum.yml. A workflow of another repository is refused.',
      'pull_request_target never submits: it runs with the base repository\'s rights on a fork\'s code.',
    ])
    expect(button('Cancel').getAttribute('type')).toBe('button')
    expect(button('Save the trust binding').getAttribute('type')).toBe('submit')
  })

  it('starts on the first free name, the project\'s repository as owner/name, the reference workflow and push and pull_request', async () => {
    await form({ taken: ['ci', 'ci-2', 'other'] })

    expect(field('ci-name').value).toBe('ci-3')
    expect(field('ci-repository').value).toBe('example/project')
    expect(field('ci-repository-id').value).toBe('')
    expect(field('ci-owner-id').value).toBe('')
    expect(field('ci-workflow').value).toBe('.github/workflows/quorum.yml')
    expect(checked()).toEqual(['push', 'pull_request'])
  })

  it('leaves the repository empty when the project\'s is no address the platform would accept', async () => {
    await form({ project: { slug: 'example-project', repository: 'http://github.com/example/project' } })

    expect(field('ci-repository').value).toBe('')
  })

  it('takes the ids as numbers a phone\'s keypad writes, and shows the command that reads them, with a Copy', async () => {
    await form()

    for (const id of ['ci-repository-id', 'ci-owner-id']) {
      expect(field(id).getAttribute('inputmode')).toBe('numeric')
      expect(field(id).getAttribute('pattern')).toBe('[0-9]*')
      expect(field(id).getAttribute('autocomplete')).toBe('off')
    }
    const help = document.getElementById('ci-ids-help')!
    expect(help.textContent).toBe('Numbers that never change, even when the repository is renamed or moved. Read them with:')
    const command = document.getElementById('ci-ids-command')!
    expect(command.tagName).toBe('CODE')
    expect(command.textContent).toBe('gh api repos/example/project --jq \'.id, .owner.id\'')
    for (const id of ['ci-repository-id', 'ci-owner-id']) {
      expect(field(id).getAttribute('aria-describedby')).toBe('ci-ids-help ci-ids-command')
    }
    const copy = button('Copy')
    expect(copy.getAttribute('aria-label')).toBe('Copy the command')
    expect(copy.getAttribute('aria-label')!.startsWith(copy.textContent!.trim())).toBe(true)
  })

  it('writes the command for the repository as it is typed, and for none that is not one', async () => {
    await form()

    await type('ci-repository', 'example/other')
    expect(document.getElementById('ci-ids-command')!.textContent).toBe('gh api repos/example/other --jq \'.id, .owner.id\'')

    await type('ci-repository', 'example/other; rm -rf ~')
    expect(document.getElementById('ci-ids-command')!.textContent).toBe('gh api repos/<owner>/<name> --jq \'.id, .owner.id\'')
  })

  it('says the command was not copied, not the identity, where the browser gives no clipboard, and the command selects whole with one click', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    await form()
    expect(document.getElementById('ci-ids-command')!.classList.contains('select-all')).toBe(true)

    button('Copy').click()
    await flushPromises()

    expect(document.body.textContent).toContain('Not copied: select the command and copy it.')
    expect(document.body.textContent).not.toContain('select the identity')
  })

  it('copies the command, whole', async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    await form()

    button('Copy').click()
    await flushPromises()

    expect(writeText).toHaveBeenCalledExactlyOnceWith('gh api repos/example/project --jq \'.id, .owner.id\'')
  })

  it('says the forge as text when the platform trusts one issuer, and chooses it from a select when it trusts several', async () => {
    await form()
    expect(document.body.querySelector('[role="dialog"] select')).toBeNull()
    expect([...document.body.querySelectorAll('[role="dialog"] dt')].map(term => term.textContent)).toEqual(['Forge'])
    expect(document.body.querySelector('[role="dialog"] dd')!.textContent).toBe('GitHub Actions, token.actions.githubusercontent.com')
    mounted!.unmount()

    await form({ issuers: [github, other] })
    const select = document.body.querySelector<HTMLSelectElement>('[role="dialog"] select')!
    expect(document.body.querySelector(`[role="dialog"] label[for="${select.id}"]`)!.textContent).toBe('Forge')
    expect([...select.options].map(option => [option.value, option.textContent])).toEqual([[github, 'GitHub Actions, token.actions.githubusercontent.com'], [other, 'GitHub Actions, code.example.com']])
    expect(select.value).toBe(github)
  })

  it('adds the binding with what the fields hold, the ids as numbers and the events in the platform\'s order, never replacing one', async () => {
    fake.answer(putPath('review'), { status: 201, body: { ...saved, name: 'review' } })
    const wrapper = await form({ issuers: [github, other] })
    await type('ci-name', 'review')
    await type('ci-repository', 'example/other')
    await fill()
    await type('ci-workflow', '.github/workflows/review.yml')
    field('ci-event-schedule').click()
    field('ci-event-push').click()
    await flushPromises()
    const select = document.body.querySelector<HTMLSelectElement>('[role="dialog"] select')!
    select.value = other
    select.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()

    await submit()

    const made = fake.made(putPath('review'))[0]!
    expect(made.headers.get('If-None-Match')).toBe('*')
    expect(await made.json()).toEqual({
      issuer: other,
      repository: 'example/other',
      repositoryId: 74,
      ownerId: 65,
      workflow: '.github/workflows/review.yml',
      events: ['pull_request', 'schedule'],
    })
    expect(wrapper.emitted('saved')?.[0]).toEqual(['review', { ...saved, name: 'review' }])
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('keeps a save that worked a save when the platform answered it with no binding, says no failure, and gives the page the name to read again', async () => {
    fake.answer(putPath(), { status: 204 })
    const wrapper = await form()
    await fill()

    await submit()

    expect(fake.made(putPath())).toHaveLength(1)
    expect(wrapper.emitted('saved')?.[0]).toEqual(['ci', undefined])
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
    expect(document.body.querySelector('[role="dialog"] [role="alert"]')).toBeNull()
  })

  it('edits a binding: its name is shown and never written, its fields are the binding\'s, and nothing stops it replacing the binding', async () => {
    const edited = { ...saved, name: 'review', repository: 'example/other', repositoryId: 1234567890, ownerId: 98765, workflow: '.github/workflows/review.yml', events: ['schedule', 'push'] }
    fake.answer(putPath('review'), { status: 200, body: edited })
    const wrapper = await form({ binding: edited, taken: ['review', 'ci'] })

    expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Edit the trust binding review')
    expect(labels()).not.toContain('Name')
    expect([...document.body.querySelectorAll('[role="dialog"] dt')].map(term => term.textContent)).toContain('Name')
    expect(document.body.querySelector('[role="dialog"] #ci-name')).toBeNull()
    expect(document.getElementById('ci-name-help')).toBeNull()
    expect(document.body.querySelector('[role="dialog"] [data-slot="field-description"]')!.textContent).toBe('owner/name, as on github.com')
    expect([field('ci-repository').value, field('ci-repository-id').value, field('ci-owner-id').value, field('ci-workflow').value]).toEqual(['example/other', '1234567890', '98765', '.github/workflows/review.yml'])
    expect(checked()).toEqual(['push', 'schedule'])

    await submit()

    const made = fake.made(putPath('review'))[0]!
    expect(made.headers.get('If-None-Match')).toBeNull()
    expect(await made.json()).toEqual({ issuer: github, repository: 'example/other', repositoryId: 1234567890, ownerId: 98765, workflow: '.github/workflows/review.yml', events: ['push', 'schedule'] })
    expect(wrapper.emitted('saved')?.[0]).toEqual(['review', edited])
  })

  it('moves a binding whose issuer is not trusted any more to the first one that is, which the form shows', async () => {
    await form({ binding: { ...saved, issuer: 'https://gone.example.com' }, issuers: [other] })

    expect([...document.body.querySelectorAll('[role="dialog"] dd')].at(-1)!.textContent).toBe('GitHub Actions, code.example.com')
    await submit()
    expect((await fake.made(putPath())[0]!.json()).issuer).toBe(other)
  })

  it('says under Forge that the issuer of a binding is not trusted any more and that saving moves it, naming both hosts', async () => {
    await form({ binding: { ...saved, issuer: 'https://gone.example.com' }, issuers: [other] })

    const says = document.getElementById('ci-forge-help')!
    expect(says.textContent).toBe('Its issuer, gone.example.com, is not trusted here any more: saving moves it to code.example.com, whose ids differ.')
    expect(says.compareDocumentPosition(document.body.querySelector('[role="dialog"] #ci-repository')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('names the issuer the select has chosen as the one saving moves the binding to', async () => {
    await form({ binding: { ...saved, issuer: 'https://gone.example.com' }, issuers: [github, other] })
    const forge = field('ci-forge') as unknown as HTMLSelectElement
    expect(forge.getAttribute('aria-describedby')).toContain('ci-forge-help')
    expect(document.getElementById('ci-forge-help')!.textContent).toContain('saving moves it to token.actions.githubusercontent.com,')

    forge.value = other
    forge.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()

    expect(document.getElementById('ci-forge-help')!.textContent).toContain('saving moves it to code.example.com,')
  })

  it('says nothing of a move for a binding whose issuer is still trusted, and for a new one', async () => {
    await form({ binding: saved })
    expect(document.getElementById('ci-forge-help')).toBeNull()
    mounted!.unmount()

    await form()
    expect(document.getElementById('ci-forge-help')).toBeNull()
  })

  it('draws the fields of the next opening from the next binding, and never the last one\'s', async () => {
    const wrapper = await form({ binding: { ...saved, repository: 'example/other', workflow: '.github/workflows/review.yml' } })
    expect(field('ci-repository').value).toBe('example/other')
    await type('ci-repository', 'example/typed')

    await wrapper.setProps({ open: false })
    await flushPromises()
    expect(dialog()).toBeNull()
    await wrapper.setProps({ binding: undefined, open: true })
    await flushPromises()

    expect(field('ci-name').value).toBe('ci')
    expect(field('ci-repository').value).toBe('example/project')
    expect(field('ci-workflow').value).toBe('.github/workflows/quorum.yml')
  })

  describe('a refusal of the platform', () => {
    it.each([
      ['trust-binding.name-invalid', 422, 'ci-name', 'ci-name'],
      ['trust-binding.name-taken', 412, 'ci-name', 'ci-name'],
      ['trust-binding.repository-invalid', 422, 'ci-repository', 'ci-repository'],
      ['trust-binding.ids-invalid', 422, 'ci-repository-id', 'ci-ids'],
      ['trust-binding.workflow-invalid', 422, 'ci-workflow', 'ci-workflow'],
    ])('draws %s under its field, as the text it is, and puts the focus on the field', async (code, status, focused, under) => {
      fake.answer(putPath(), problem(status, code, `The platform says ${code}${String.fromCharCode(0x202E)}.`))
      await form()
      await fill()

      await submit()

      const error = document.getElementById(`${under}-error`)!
      expect(error.getAttribute('role')).toBe('alert')
      expect(error.textContent).toBe(`The platform says ${code}<U+202E>.`)
      expect(error.querySelector('[data-shown-text]')).not.toBeNull()
      expect(field(focused).getAttribute('aria-invalid')).toBe('true')
      expect(field(focused).getAttribute('aria-describedby')).toContain(error.id)
      expect(document.activeElement).toBe(field(focused))
      expect(dialog()).not.toBeNull()
      expect(document.body.querySelectorAll('[role="dialog"] [role="alert"]')).toHaveLength(1)
    })

    // A name is the last part of the route: one that would break it is told under the field and no request is made.
    it.each([
      ['an empty name', ''],
      ['a name of white space', '   '],
      ['a name with a slash', 'ci/other'],
      ['a name with a query', 'ci?x=1'],
      ['a name with a space', 'ci other'],
    ])('draws %s under Name, with the platform\'s words, sends no request and puts the focus on it', async (_what, name) => {
      const wrapper = await form()
      await fill()
      await type('ci-name', name)

      await submit()

      expect(fake.requests.filter(request => request.method === 'PUT')).toEqual([])
      const error = document.getElementById('ci-name-error')!
      expect(error.getAttribute('role')).toBe('alert')
      expect(error.textContent).toBe('The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.')
      expect(field('ci-name').getAttribute('aria-invalid')).toBe('true')
      expect(field('ci-name').getAttribute('aria-describedby')).toBe('ci-name-help ci-name-error')
      expect(document.activeElement).toBe(field('ci-name'))
      expect(document.body.querySelectorAll('[role="dialog"] [role="alert"]')).toHaveLength(1)
      expect(wrapper.emitted('saved')).toBeUndefined()
      expect(dialog()).not.toBeNull()
    })

    it('sends a name the platform can judge, in the platform\'s words, and draws its refusal under Name', async () => {
      fake.answer(putPath('CI'), problem(422, 'trust-binding.name-invalid', 'The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.'))
      await form()
      await fill()
      await type('ci-name', 'CI')

      await submit()

      expect(fake.made(putPath('CI'))).toHaveLength(1)
      expect(document.getElementById('ci-name-error')!.textContent).toContain('lowercase letters')
      expect(document.activeElement).toBe(field('ci-name'))
    })

    it('takes the problem away once the name is fixed and sent again', async () => {
      await form()
      await fill()
      await type('ci-name', '')
      await submit()
      expect(document.getElementById('ci-name-error')).not.toBeNull()

      await type('ci-name', 'ci')
      await submit()

      expect(fake.made(putPath())).toHaveLength(1)
      expect(document.getElementById('ci-name-error')).toBeNull()
    })

    it('draws trust-binding.issuer-unknown under the forge, which is a select, and puts the focus on it', async () => {
      fake.answer(putPath(), problem(422, 'trust-binding.issuer-unknown', 'The issuer is not one this platform trusts.'))
      await form({ issuers: [github, other] })
      await fill()

      await submit()

      const select = document.body.querySelector<HTMLSelectElement>('[role="dialog"] select')!
      const error = document.getElementById('ci-forge-error')!
      expect(error.textContent).toBe('The issuer is not one this platform trusts.')
      expect(select.getAttribute('aria-invalid')).toBe('true')
      expect(select.getAttribute('aria-describedby')).toContain(error.id)
      expect(document.activeElement).toBe(select)
    })

    it('marks both ids when the platform refuses the ids, and every event when it refuses the events', async () => {
      fake.answer(putPath(), problem(422, 'trust-binding.ids-invalid', 'The ids must be positive whole numbers.'))
      await form()
      await submit()

      expect([field('ci-repository-id'), field('ci-owner-id')].map(input => input.getAttribute('aria-invalid'))).toEqual(['true', 'true'])
      for (const id of ['ci-repository-id', 'ci-owner-id']) {
        expect(field(id).getAttribute('aria-describedby')).toBe('ci-ids-help ci-ids-command ci-ids-error')
      }
      mounted!.unmount()

      fake.answer(putPath(), problem(422, 'trust-binding.events-invalid', 'Choose one to four events.'))
      await form()
      await fill()
      for (const event of ['push', 'pull_request']) {
        field(`ci-event-${event}`).click()
      }
      await flushPromises()
      await submit()

      const boxes = [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] input[type="checkbox"]')]
      expect(boxes.map(box => box.getAttribute('aria-invalid'))).toEqual(['true', 'true', 'true', 'true'])
      expect(JSON.parse(await fake.made(putPath()).at(-1)!.text()).events).toEqual([])
      const error = document.getElementById('ci-events-error')!
      expect(error.getAttribute('role')).toBe('alert')
      expect(error.textContent).toBe('Choose one to four events.')
      expect(document.body.querySelector('[role="dialog"] fieldset')!.getAttribute('aria-describedby')).toBe('ci-events-help ci-events-error')
      expect(document.activeElement).toBe(field('ci-event-push'))
    })

    it('sends an id that is no whole number as 0, so that the platform says it is invalid in its own words', async () => {
      fake.answer(putPath(), problem(422, 'trust-binding.ids-invalid', 'The ids must be positive whole numbers.'))
      await form()
      await type('ci-repository-id', '12ab')
      await type('ci-owner-id', '99999999999999999999')

      await submit()

      const body = JSON.parse(await fake.made(putPath())[0]!.text())
      expect([body.repositoryId, body.ownerId]).toEqual([0, 0])
    })

    it('draws any other refusal in an alert of the form, and moves no focus to a field', async () => {
      fake.answer(putPath(), problem(409, 'trust-binding.too-many', 'A project holds at most 8 trust bindings.'))
      await form()
      await fill()

      await submit()

      const alerts = document.body.querySelectorAll('[role="dialog"] [role="alert"]')
      expect([...alerts].map(alert => alert.textContent)).toEqual(['A project holds at most 8 trust bindings.'])
      expect(document.body.querySelectorAll('[role="dialog"] [aria-invalid]')).toHaveLength(0)
      expect(dialog()).not.toBeNull()
    })

    it('draws a refusal that belongs to no field between the part that scrolls and the buttons, where a press of Save leaves it in view', async () => {
      fake.answer(putPath(), problem(409, 'trust-binding.too-many', 'A project holds at most 8 trust bindings.'))
      const scrolled = vi.spyOn(Element.prototype, 'scrollIntoView')
      await form()
      await fill()

      await submit()

      const alert = dialog()!.querySelector('[role="alert"]')!
      // In a window too short for the buttons to stay, the whole dialog scrolls: the line is brought into view, with the buttons under it.
      expect(scrolled.mock.contexts.at(-1)).toBe(alert)
      expect(scrolled).toHaveBeenLastCalledWith({ block: 'start' })
      scrolled.mockRestore()
      const fields = dialog()!.querySelector('[data-fields]')!
      const footer = dialog()!.querySelector('[data-slot="dialog-footer"]')!
      expect(fields.contains(alert)).toBe(false)
      expect(fields.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(alert.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('says which role can, in the sentence of the app, when the platform refuses the role', async () => {
      fake.answer(putPath(), problem(403, 'authz.denied', 'Your role cannot do this.'))
      useSession().me.value = { name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'triager', permissions: ['runs.upload'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
      await form()
      await fill()

      await submit()

      expect(document.body.querySelector('[role="dialog"] [role="alert"]')!.textContent).toBe('Your role, triager, cannot manage CI\'s trust: an admin can.')
    })

    it('says a request that never reached the platform in the words of a failure', async () => {
      platform.current = async () => {
        throw new TypeError('Failed to fetch')
      }
      await form()
      await fill()

      await submit()

      expect(document.body.querySelector('[role="dialog"] [role="alert"]')!.textContent).toBe('The platform did not answer: Failed to fetch. Try again.')
    })

    it('clears the refusal on the next try, and keeps what was typed', async () => {
      fake.answer(putPath(), problem(422, 'trust-binding.repository-invalid', 'The repository must read <owner>/<name>.'))
      await form()
      await fill()
      await type('ci-repository', 'example')
      await submit()
      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).not.toBeNull()
      expect(field('ci-repository').value).toBe('example')

      fake.answer(putPath(), { status: 201, body: saved })
      await submit()

      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).toBeNull()
    })
  })

  it('keeps Save busy, and sends nothing more, for as long as the save runs', async () => {
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    platform.current = async (request) => {
      await held
      return fake.fetch(request)
    }
    await form()
    await fill()

    await submit()
    expect(button('Save the trust binding').getAttribute('aria-busy')).toBe('true')
    button('Save the trust binding').click()
    await flushPromises()
    release()
    await flushPromises()

    expect(fake.made(putPath())).toHaveLength(1)
  })

  describe('closing', () => {
    it.each([
      ['Cancel', () => button('Cancel').click()],
      ['the Close button', () => document.body.querySelector<HTMLElement>('[role="dialog"] [data-slot="dialog-close"]')!.click()],
      ['Escape', () => dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))],
    ])('on %s sends nothing, and gives the focus back to Add a trust binding', async (_name, press) => {
      const wrapper = await form()
      opener.focus()

      press()
      await flushPromises()

      expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
      await vi.waitFor(() => expect(dialog()).toBeNull())
      await vi.waitFor(() => expect(document.activeElement).toBe(opener))
      expect(fake.made(putPath())).toHaveLength(0)
    })

    it('gives the focus to the main content when the place it was to return to is gone', async () => {
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
      const wrapper = await form({ returnFocusTo: 'gone' })

      await wrapper.setProps({ open: false })
      await flushPromises()

      await vi.waitFor(() => expect(document.activeElement).toBe(main))
    })

    it('draws nothing while it is closed', async () => {
      await form({}, false)

      expect(dialog()).toBeNull()
    })
  })
})
