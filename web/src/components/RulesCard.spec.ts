import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import RulesCard from './RulesCard.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person('admin', ['projects.read', 'settings.read', 'settings.write'])
const viewer = person('viewer', ['projects.read'])
const project: Project = { slug: 'example-project', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const path = 'GET /v1/projects/example-project/rules'
const savePath = 'PUT /v1/projects/example-project/rules'
const rule = (resolveAfterRuns: number | null, defaultBranch = 'main') => ({ body: { resolveAfterRuns, defaultBranch } })
const runsInvalid = problem(422, 'rules.runs-invalid', 'A rule resolves after 2 to 20 complete runs.')
const needsBranch = problem(422, 'rules.needs-default-branch', 'The rule needs the project\'s default branch: set it in the project\'s details first.')

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function card(me = admin, given: Partial<Project> = {}) {
  useSession().me.value = me
  mounted = mount(RulesCard, { props: { project: { ...project, ...given } }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const checkbox = () => document.body.querySelector<HTMLButtonElement>('#rules-on')!
const runs = () => document.body.querySelector<HTMLInputElement>('#rules-runs')!
const save = () => [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === 'Save')
const errors = () => [...document.body.querySelectorAll<HTMLElement>('[data-slot="field-error"]')]
const describedBy = (element: Element) => (element.getAttribute('aria-describedby') ?? '').split(' ').filter(id => id !== '')

async function type(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

async function press() {
  document.body.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

async function toggle() {
  checkbox().click()
  await flushPromises()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  fake.answer(path, rule(null))
})

afterEach(() => {
  vi.useRealTimers()
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('rulesCard', () => {
  it('is a part named Rules by its heading, whose lead over its sheet says what a rule does and what a complete run is, on the project\'s branch', async () => {
    const wrapper = await card()

    const section = wrapper.get('section[aria-labelledby]')
    expect(section.get(`#${section.attributes('aria-labelledby')}`).text()).toBe('Rules')
    expect(section.get('h2').text()).toBe('Rules')
    expect(section.get('h2 + p').text()).toBe('A rule resolves a finding once complete runs on the default branch no longer see it. A complete run is a CI run on main that reviewed the finding\'s file whole.')
    expect(section.find('.qp-sheet h2').exists()).toBe(false)
    expect(section.find('.qp-sheet form').exists()).toBe(true)
  })

  it('reads the rule of the project through the platform, for any role, and asks nothing else', async () => {
    await card(viewer)

    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`)).toEqual([path])
  })

  it('says what a push must be for a rule to count it, and links to quorum\'s section on reviewing pushes, as the app\'s links to a forge are drawn', async () => {
    const wrapper = await card()

    expect(wrapper.text()).toContain('A rule needs a review that runs on every push to the default branch: the workflow\'s push trigger names the project\'s default branch. A push counts for a finding only when it reviewed the finding\'s file whole.')
    const link = wrapper.get('a')
    expect(link.text()).toBe('Reviewing pushes to the default branch')
    expect(link.attributes('href')).toBe('https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/80-reports.md#reviewing-pushes-to-the-default-branch')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    expect(link.attributes('referrerpolicy')).toBe('no-referrer')
    // In the links' colour, which the page's text colour would cover.
    expect(link.classes()).not.toContain('text-foreground')
  })

  it('draws the branch as the text it is', async () => {
    const wrapper = await card(admin, { defaultBranch: '<b>main</b>' })

    expect(wrapper.find('b').exists()).toBe(false)
    expect(wrapper.text()).toContain('on <b>main</b> that reviewed')
  })

  describe('for a role that sets the rule', () => {
    it('is a checkbox, a text input with the numeric keypad and the words around it, the checkbox off and 3 in the field for a project with no rule', async () => {
      const wrapper = await card()

      expect(wrapper.findAll('label').map(label => label.text())).toEqual(['Resolve a finding after'])
      expect(document.body.querySelector('label[for="rules-on"]')).not.toBeNull()
      expect(checkbox().getAttribute('role')).toBe('checkbox')
      expect(checkbox().getAttribute('aria-checked')).toBe('false')
      expect(runs().type).toBe('text')
      expect(runs().getAttribute('inputmode')).toBe('numeric')
      expect(runs().getAttribute('autocomplete')).toBe('off')
      expect(runs().value).toBe('3')
      expect(runs().disabled).toBe(true)
      expect(document.getElementById(describedBy(runs())[0]!)?.textContent).toBe('complete runs on main that do not see it')
      expect(wrapper.text()).toContain('2 to 20 complete runs.')
      expect(save()).toBeDefined()
    })

    it('names the field by what it sets, the checkbox\'s words and the unit\'s', async () => {
      await card()

      expect(runs().getAttribute('aria-labelledby')).toBe('rules-after rules-unit')
      expect(document.getElementById('rules-after')?.textContent).toBe('Resolve a finding after')
      expect(document.getElementById('rules-unit')?.textContent).toBe('complete runs on main that do not see it')
    })

    it('shows the rule the platform holds, the checkbox on and the count in the field', async () => {
      fake.answer(path, rule(5))

      await card()

      expect(checkbox().getAttribute('aria-checked')).toBe('true')
      expect(runs().value).toBe('5')
      expect(runs().disabled).toBe(false)
    })

    it('turns the rule on with the count typed, sends it and nothing else, and says Saved.', async () => {
      fake.answer(savePath, rule(4))
      await card()

      await toggle()
      expect(runs().disabled).toBe(false)
      await type(runs(), ' 4 ')
      await press()

      const [request] = fake.made(savePath)
      expect(await request!.json()).toEqual({ resolveAfterRuns: 4 })
      expect(toast).toHaveBeenLastCalledWith('Saved.', expect.objectContaining({ icon: expect.anything() }))
      expect(errors()).toHaveLength(0)
      expect(checkbox().getAttribute('aria-checked')).toBe('true')
      expect(runs().value).toBe('4')
    })

    it('sends 3 for a rule turned on and left as it is offered', async () => {
      fake.answer(savePath, rule(3))
      await card()

      await toggle()
      await press()

      expect(await fake.made(savePath)[0]!.json()).toEqual({ resolveAfterRuns: 3 })
    })

    it('turns the rule off by sending null, and keeps the count it had in the field', async () => {
      fake.answer(path, rule(5))
      fake.answer(savePath, rule(null))
      await card()

      await toggle()
      expect(runs().disabled).toBe(true)
      await press()

      expect(await fake.made(savePath)[0]!.json()).toEqual({ resolveAfterRuns: null })
      expect(toast).toHaveBeenLastCalledWith('Saved.', expect.anything())
      expect(checkbox().getAttribute('aria-checked')).toBe('false')
      expect(runs().value).toBe('5')
    })

    it('draws what the platform saved when it saved other than was typed', async () => {
      fake.answer(path, rule(5))
      fake.answer(savePath, rule(6))
      await card()

      await type(runs(), '7')
      await press()

      expect(runs().value).toBe('6')
    })

    it('puts the platform\'s refusal under the field and puts the focus there, saying nothing was saved', async () => {
      fake.answer(path, rule(5))
      fake.answer(savePath, runsInvalid)
      await card()

      await type(runs(), '21')
      await press()

      expect(toast).not.toHaveBeenCalled()
      expect(errors().map(error => error.textContent?.trim())).toEqual(['A rule resolves after 2 to 20 complete runs.'])
      expect(runs().getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(runs())).toContain(errors()[0]!.id)
      expect(runs().closest('[data-slot="field"]')!.contains(errors()[0]!)).toBe(true)
      expect(document.activeElement).toBe(runs())
    })

    it('sends a text that is no whole number as 0, which the platform refuses in its words', async () => {
      fake.answer(path, rule(5))
      fake.answer(savePath, runsInvalid)
      await card()

      await type(runs(), '2.5')
      await press()

      expect(await fake.made(savePath)[0]!.json()).toEqual({ resolveAfterRuns: 0 })
      expect(runs().getAttribute('aria-invalid')).toBe('true')
    })

    it('takes the marks of a refusal away when the next save works', async () => {
      fake.answer(path, rule(5))
      fake.answer(savePath, runsInvalid)
      await card()
      await type(runs(), '1')
      await press()

      fake.answer(savePath, rule(2))
      await type(runs(), '2')
      await press()

      expect(errors()).toHaveLength(0)
      expect(runs().hasAttribute('aria-invalid')).toBe(false)
      expect(toast).toHaveBeenLastCalledWith('Saved.', expect.anything())
    })

    it('draws a refusal that is no field\'s above the button, as an alert, and says nothing was saved', async () => {
      fake.answer(savePath, needsBranch)
      const wrapper = await card()

      await toggle()
      await press()

      expect(toast).not.toHaveBeenCalled()
      expect(errors()).toHaveLength(0)
      expect(runs().hasAttribute('aria-invalid')).toBe(false)
      expect(wrapper.get('p[role="alert"]').text()).toBe('The rule needs the project\'s default branch: set it in the project\'s details first.')
    })

    it('says a failure that never reached the platform in the app\'s words', async () => {
      fake.answer(savePath, () => {
        throw new TypeError('NetworkError when attempting to fetch resource.')
      })
      const wrapper = await card()

      await toggle()
      await press()

      expect(wrapper.get('p[role="alert"]').text()).toContain('The platform did not answer')
      expect(toast).not.toHaveBeenCalled()
    })
  })

  describe('the picture of the sentence', () => {
    // What the eye is shown under the sentence, which a screen reader passes over: the sentence alone says the rule.
    const picture = () => document.body.querySelector<HTMLElement>('form [data-picture]')
    const rings = () => [...picture()!.querySelectorAll('[data-ring]')].map(ring => ring.textContent?.trim())

    it('is a ring for each complete run that does not see the finding, then resolved, hidden from a screen reader', async () => {
      fake.answer(path, rule(3))
      await card()

      expect(picture()!.getAttribute('aria-hidden')).toBe('true')
      expect(rings()).toEqual(['not seen', 'not seen', 'not seen'])
      expect(picture()!.querySelector('[data-resolved]')!.textContent?.trim()).toBe('resolved')
      expect(picture()!.textContent).not.toContain('more')
    })

    it('draws at most six rings, then says how many more', async () => {
      fake.answer(path, rule(12))
      await card()

      expect(rings()).toHaveLength(6)
      expect(picture()!.textContent).toContain('and 6 more')
    })

    it('follows the count as it is typed, and is not drawn for a count the platform refuses', async () => {
      fake.answer(path, rule(3))
      await card()

      await type(runs(), '2')
      expect(rings()).toHaveLength(2)
      await type(runs(), '20')
      expect(rings()).toHaveLength(6)
      expect(picture()!.textContent).toContain('and 14 more')
      for (const typed of ['1', '21', '', '2.5', 'three']) {
        await type(runs(), typed)
        expect(picture(), typed).toBeNull()
      }
    })

    it('is not drawn while the rule is off', async () => {
      await card()

      expect(picture()).toBeNull()
      await toggle()
      expect(rings()).toHaveLength(3)
    })

    it('keeps the sentence whole beside it, the field in its place', async () => {
      fake.answer(path, rule(3))
      const wrapper = await card()

      const sentence = wrapper.get('[data-sentence]')
      expect(sentence.text().replace(/\s+/g, ' ')).toBe('Resolve a finding after complete runs on main that do not see it')
      expect(sentence.find('input').exists()).toBe(true)
    })
  })

  describe('for a project with no default branch', () => {
    it('says to set it in the project\'s details and draws no field, whatever the role', async () => {
      const wrapper = await card(admin, { defaultBranch: '' })

      expect(wrapper.text()).toContain('Set the project\'s default branch in its details to use a rule.')
      expect(wrapper.find('form').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('A complete run is')
    })
  })

  describe('for a role that does not set the rule', () => {
    it('tells the rule as a sentence, and which role can set it, with no field and no button', async () => {
      fake.answer(path, rule(3))

      const wrapper = await card(viewer)

      expect(wrapper.text()).toContain('Findings resolve after 3 complete runs on main that do not see them.')
      expect(wrapper.text()).toContain('Your role, viewer, cannot set a rule: an admin can.')
      expect(wrapper.find('form').exists()).toBe(false)
      expect(save()).toBeUndefined()
    })

    it('says that findings resolve when a person resolves them for a project with no rule', async () => {
      const wrapper = await card(viewer)

      expect(wrapper.text()).toContain('No rule: findings resolve when a person resolves them.')
      expect(wrapper.text()).toContain('Your role, viewer, cannot set a rule: an admin can.')
    })
  })

  describe('for an archived project', () => {
    it('tells the rule as a sentence to an admin too, with no field, and no role to blame', async () => {
      fake.answer(path, rule(3))

      const wrapper = await card(admin, { archivedAt: '2026-12-05T10:00:00Z' })

      expect(wrapper.text()).toContain('Findings resolve after 3 complete runs on main that do not see them.')
      expect(wrapper.text()).not.toContain('Your role')
      expect(wrapper.find('form').exists()).toBe(false)
    })
  })

  describe('when the rule does not load', () => {
    it('says so, with a way to read it again, and draws no field', async () => {
      fake.answer(path, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

      const wrapper = await card()

      expect(wrapper.text()).toContain('The rule did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('form').exists()).toBe(false)
    })
  })
})
