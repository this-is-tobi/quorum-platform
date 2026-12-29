import type { Mounted } from '~/test/triage'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig } from '~/test/platform'
import { decision, element, expired, finding, holding, mountTriage, names, post, press, suppressed } from '~/test/triage'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The suppress dialog is loaded on the first ask of a suppression: lifting one asks for none of its code.
const dialogLoad = vi.hoisted(() => ({ calls: 0 }))

vi.mock('~/lib/suppress-dialog', async (original) => {
  const module = await original<typeof import('~/lib/suppress-dialog')>()
  return {
    ...module,
    loadSuppressDialog() {
      dialogLoad.calls++
      return module.loadSuppressDialog()
    },
  }
})

let fake: ReturnType<typeof fakePlatform>
let mounted: Mounted | undefined

async function panel(props: Parameters<typeof mountTriage>[0] = {}) {
  mounted = await mountTriage(props)
  return mounted
}

const banner = (wrapper: Mounted) => wrapper.find('[data-slot="suppressed-banner"]')

beforeEach(() => {
  dialogLoad.calls = 0
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/projects', { body: [] })
  useSession().reset()
  useSession().config.value = platformConfig()
  useProjects().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('suppressedBanner', () => {
  it('says who suppressed the finding, until when, and what ends it before then, and offers to lift it', async () => {
    const wrapper = await panel({ finding: holding })

    expect(banner(wrapper).get('p').text()).toBe('Suppressed by Tess until 2027-06-09. It is out of the list until then, or until the line it cites changes.')
    expect(banner(wrapper).get('button[data-action="lift"]').text()).toBe('Lift the suppression')
  })

  it.each([
    ['a finding that is not suppressed', finding],
    ['one whose suppression expired', expired],
  ])('is not drawn over %s', async (_name, given) => {
    const wrapper = await panel({ finding: given })

    expect(banner(wrapper).exists()).toBe(false)
    expect(names(wrapper)).not.toContain('Lift the suppression')
  })

  it.each([
    ['a viewer', { canDecide: false, role: 'viewer' }],
    ['an archived project', { archived: true }],
    ['a finding merged into another', { merged: true }],
  ])('tells %s of the suppression and offers no lift', async (_name, props) => {
    const wrapper = await panel({ finding: holding, ...props })

    expect(banner(wrapper).text()).toContain('Suppressed by Tess until 2027-06-09.')
    expect(banner(wrapper).find('button').exists()).toBe(false)
  })

  it('draws the name a person has as the text it is', async () => {
    const wrapper = await panel({ finding: { ...holding, decisions: [suppressed({ decider: { name: `<b>x</b>${String.fromCharCode(0x202E)}` } })] } })

    expect(banner(wrapper).find('b b').exists()).toBe(false)
    expect(banner(wrapper).text()).toContain('Suppressed by <b>x</b><U+202E> until')
  })

  it('lifts a suppression at once, following the decision that holds it, and says so with no Undo, the focus on Suppress', async () => {
    fake.answer(post, { status: 201, body: decision({ id: 'lifted', axis: 'suppression', value: 'none', supersedes: 's' }) })
    const wrapper = await panel({ finding: holding })
    element(wrapper, 'lift').focus()

    await press(wrapper, 'lift')
    await flushPromises()

    expect(await fake.made(post)[0]!.json()).toEqual({ axis: 'suppression', value: 'none', follows: 's', run: 4, elapsedMs: expect.any(Number) })
    expect(banner(wrapper).exists()).toBe(false)
    expect(document.activeElement).toBe(element(wrapper, 'suppress'))
    expect(toast).toHaveBeenLastCalledWith('Recorded: suppression lifted.', expect.not.objectContaining({ action: expect.anything() }))
    expect(dialogLoad.calls).toBe(0)
  })

  it('says Recording… on the button that lifts while it does, keeping the focus', async () => {
    let release = () => {}
    platform.current = async (request) => {
      if (request.method === 'POST') {
        await new Promise<void>((resolve) => {
          release = resolve
        })
      }
      return fake.fetch(request)
    }
    fake.answer(post, { status: 201, body: decision({ axis: 'suppression', value: 'none' }) })
    const wrapper = await panel({ finding: holding })
    element(wrapper, 'lift').focus()

    await press(wrapper, 'lift')
    await flushPromises()

    expect(element(wrapper, 'lift').textContent!.trim()).toBe('Recording…')
    expect(element(wrapper, 'lift').getAttribute('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(element(wrapper, 'lift'))
    release()
    await flushPromises()
  })
})
