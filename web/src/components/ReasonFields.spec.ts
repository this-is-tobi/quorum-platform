import type { VueWrapper } from '@vue/test-utils'
import type { Draft } from '~/lib/decision'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, useTemplateRef } from 'vue'
import { useSession } from '~/composables/useSession'
import { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { fakePlatform } from '~/test/platform'
import ReasonFields from './ReasonFields.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 180, suppressionDays: 180 } })
  useSession().reset()
  useSession().me.value = person('admin', ['findings.read', 'decisions.write', 'settings.read', 'settings.write'])
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

// The fields under a caller that holds the draft, as the reason dialog and the finding's form do.
async function fields(props: { words: typeof whyFalse | typeof whyNotExploitable, value: string, project?: string, refusal?: string, batch?: boolean }) {
  const draft = ref<Draft>({ axis: 'judgement', value: props.value })
  let exposed: { take: () => Draft | undefined, tooMany: boolean } | undefined
  const { value: _value, ...given } = props
  mounted = mount(defineComponent({
    setup() {
      const inner = useTemplateRef<NonNullable<typeof exposed>>('inner')
      return () => h('form', [h(ReasonFields, { ...given, ref: 'inner', modelValue: draft.value, 'onUpdate:modelValue': (next: Draft) => {
        draft.value = next
      } }), h('button', { type: 'button', onClick: () => (exposed = inner.value ?? undefined) }, 'take')])
    },
  }), { attachTo: document.body })
  await flushPromises()
  await mounted.get('form > button:last-child').trigger('click')
  return { wrapper: mounted, draft, take: () => exposed!.take(), tooMany: () => exposed!.tooMany }
}

const radios = () => [...document.body.querySelectorAll<HTMLElement>('[role="radio"]')]
const textarea = (suffix: string) => [...document.body.querySelectorAll<HTMLTextAreaElement>('textarea')].find(field => field.id.endsWith(suffix))!

async function type(field: HTMLTextAreaElement, text: string) {
  field.value = text
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

async function choose(at: number) {
  radios()[at]!.click()
  await flushPromises()
}

describe('reasonFields', () => {
  it('writes what is chosen and typed into the draft it is given', async () => {
    const { draft } = await fields({ words: whyFalse, value: 'false' })

    await choose(1)
    await type(textarea('-locations'), 'src/a.ts:1-2\n\nsrc/b.ts:3-4\n')
    await type(textarea('-note'), 'The router checks it.')

    expect(draft.value).toEqual({ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2', 'src/b.ts:3-4'], note: 'The router checks it.' })
  })

  it('gives the places two lines, as the note has', async () => {
    await fields({ words: whyFalse, value: 'false' })
    await choose(1)

    expect(textarea('-locations').getAttribute('rows')).toBe('2')
    expect(textarea('-note').getAttribute('rows')).toBe('2')
  })

  it('takes nothing with no reason chosen: it says Choose a reason. and puts the focus on the first', async () => {
    const { take } = await fields({ words: whyFalse, value: 'false' })

    expect(take()).toBeUndefined()
    await flushPromises()

    expect(document.body.querySelector('[role="alert"]')!.textContent?.trim()).toBe('Choose a reason.')
    expect(document.activeElement).toBe(radios()[0])
    await choose(0)
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
  })

  it('takes the judgement with its reason and note, and the places only for checked elsewhere', async () => {
    const { take } = await fields({ words: whyFalse, value: 'false' })
    await choose(1)
    await type(textarea('-locations'), 'src/a.ts:1-2')
    await choose(0)

    expect(take()).toEqual({ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: '' })
  })

  it('takes nothing of a seventeenth place, says so, and puts the focus on the field', async () => {
    const { take, tooMany } = await fields({ words: whyFalse, value: 'false' })
    await choose(1)
    await type(textarea('-locations'), Array.from({ length: 17 }, (_, at) => `src/${at}.ts:1-2`).join('\n'))

    expect(tooMany()).toBe(true)
    expect(take()).toBeUndefined()
    expect(document.activeElement).toBe(textarea('-locations'))
    expect(document.body.textContent).toContain('At most 16 locations.')
  })

  it('offers an admin Never expire for not exploitable, which says it never expires and is taken as never', async () => {
    const { take } = await fields({ words: whyNotExploitable, value: 'not-exploitable', project: 'example-project' })
    expect(document.body.textContent).toContain('It expires after 180 days, then reads undecided again.')

    document.body.querySelector<HTMLElement>('[role="checkbox"]')!.click()
    await choose(0)

    expect(document.body.textContent).toContain('It never expires.')
    expect(take()).toEqual({ axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path', never: true, note: '' })
  })

  it.each([
    ['a triager', () => {
      useSession().me.value = person('triager', ['findings.read', 'decisions.write'])
    }, {}],
    ['a batch', () => {}, { batch: true }],
  ])('offers %s no Never expire', async (_name, as, extra) => {
    as()
    await fields({ words: whyNotExploitable, value: 'not-exploitable', ...extra })

    expect(document.body.querySelector('[role="checkbox"]')).toBeNull()
  })

  it('draws a refusal under the reasons, or under the places it asks for', async () => {
    await fields({ words: whyFalse, value: 'false', refusal: 'reason: false needs one' })
    const group = document.body.querySelector('[role="radiogroup"]')!
    expect(group.nextElementSibling!.textContent?.trim()).toBe('reason: false needs one')

    await choose(1)

    expect(textarea('-locations').closest('[data-slot="field"]')!.textContent).toContain('reason: false needs one')
  })
})
