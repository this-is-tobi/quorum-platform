import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import ProposalCard from './ProposalCard.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Proposal = components['schemas']['Proposal']
type Reference = components['schemas']['ProposalRef']

const id = '6f1a2b3c-0000-4000-8000-000000000001'
const proposal: Proposal = {
  id,
  finding: { number: 130, file: 'src/upload.ts', line: 41, summary: 'The handler reads the whole body.', lastRun: 20, evidence: ' function handleUpload(request) {\n+  const body = request.read()\n   return store(body)' },
  candidate: { number: 123, file: 'src/upload.ts', line: 38, summary: 'The handler reads the whole request.', lastRun: 19, evidence: ' function handleUpload(request) {\n+  const all = request.readAll()' },
  profile: 'security',
  category: 'resource-exhaustion',
  function: 'handleUpload',
  state: 'pending',
  run: 20,
}

const listing = 'GET /v1/projects/acme-payments/findings/130/proposals'
const confirm = `POST /v1/projects/acme-payments/findings/130/proposals/${id}/confirm`
const split = `POST /v1/projects/acme-payments/findings/130/proposals/${id}/split`

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

interface Options { finding?: number, reference?: Reference, canDecide?: boolean, role?: string, archived?: boolean }

// The card as the finding's page holds it: beside the heading the focus goes to when the card has done its work.
async function card({ finding = 130, reference = { id, other: 123, role: 'new' }, canDecide = true, role = 'triager', archived }: Options = {}) {
  const heading = document.createElement('h1')
  heading.id = 'f-claim'
  heading.tabIndex = -1
  heading.textContent = 'The handler reads the whole body.'
  document.body.prepend(heading)
  mounted = mount(ProposalCard, { props: { project: 'acme-payments', finding, proposal: reference, canDecide, role, archived }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const button = (wrapper: VueWrapper, name: string) => wrapper.findAll('button').find(candidate => candidate.text() === name)!
const dialog = () => document.body.querySelector('[role="alertdialog"]')
const dialogButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button')].find(candidate => candidate.textContent?.trim() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  fake.answer('GET /v1/projects', { body: [] })
  useProjects().reset()
  fake.answer(listing, { body: { proposals: [{ ...proposal, id: '6f1a2b3c-0000-4000-8000-0000000000ff', state: 'split' }, proposal] } })
  fake.answer(confirm, { body: { ...proposal, state: 'confirmed' } })
  fake.answer(split, { body: { ...proposal, state: 'split' } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('proposalCard', () => {
  it('reads the finding\'s proposals and draws the one the page names, as a card titled Possibly the same finding', async () => {
    const wrapper = await card()

    expect(fake.made(listing)).toHaveLength(1)
    expect(wrapper.get('section').attributes('aria-labelledby')).toBe(wrapper.get('h2').attributes('id'))
    expect(wrapper.get('h2').text()).toBe('Possibly the same finding')
    expect(wrapper.text()).toContain('This finding may be #123 after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
  })

  it('draws the function in the lead as code, as the drawing does', async () => {
    const wrapper = await card()

    expect(wrapper.get('h2 + p .font-mono').text()).toBe('handleUpload')
  })

  it('leads with the new finding\'s number on the page of the older one', async () => {
    fake.answer('GET /v1/projects/acme-payments/findings/123/proposals', { body: { proposals: [proposal] } })
    const wrapper = await card({ finding: 123, reference: { id, other: 130, role: 'candidate' } })

    expect(wrapper.text()).toContain('#130 may be this finding after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
  })

  it('draws two blocks of evidence, the new finding\'s and the older one\'s, each row as the evidence is drawn on the page', async () => {
    const wrapper = await card()

    expect(wrapper.findAll('h3').map(heading => heading.text())).toEqual(['#130, new in run #20', '#123, last seen in run #19'])
    const blocks = wrapper.findAll('[data-sheet]').map(sheet => sheet.element)
    expect(blocks.map(block => block.querySelector('p')?.textContent)).toEqual(['src/upload.ts:41', 'src/upload.ts:38'])
    expect(blocks.map(block => block.textContent)).toEqual([
      expect.stringContaining('The handler reads the whole body.'),
      expect.stringContaining('The handler reads the whole request.'),
    ])
    expect(wrapper.findAll('ol[aria-label="Evidence"]').map(rows => [...rows.element.querySelectorAll('li')].map(row => row.textContent))).toEqual([
      [' function handleUpload(request) {', '+  const body = request.read()', '   return store(body)'],
      [' function handleUpload(request) {', '+  const all = request.readAll()'],
    ])
  })

  it('draws each side as a sheet with its claim over its code, whose rows have no number and no row marked, since neither side names its cited line', async () => {
    const wrapper = await card()

    const sheets = wrapper.findAll('[data-sheet]')
    expect(sheets).toHaveLength(2)
    for (const sheet of sheets) {
      const claim = [...sheet.element.querySelectorAll('p')].at(-1)!
      const code = sheet.element.querySelector('ol')!
      expect(claim.compareDocumentPosition(code) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(sheet.find('[aria-current]').exists()).toBe(false)
      expect(sheet.findAll('li span:first-child').map(number => number.text())).toEqual(sheet.findAll('li').map(() => ''))
    }
  })

  it('draws a finding with no evidence as its title and its claim only', async () => {
    fake.answer(listing, { body: { proposals: [{ ...proposal, candidate: { ...proposal.candidate, evidence: undefined } }] } })
    const wrapper = await card()

    expect(wrapper.findAll('ol[aria-label="Evidence"]')).toHaveLength(1)
    expect(wrapper.findAll('h3')).toHaveLength(2)
  })

  it('draws every text of a result as the text it is, with the characters a person could not see made visible', async () => {
    const hostile = `<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    fake.answer(listing, { body: { proposals: [{
      ...proposal,
      function: hostile,
      finding: { ...proposal.finding, file: hostile, summary: hostile, evidence: `+${hostile}` },
      candidate: { ...proposal.candidate, summary: hostile, evidence: `+${hostile}` },
    }] } })
    const wrapper = await card()

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<img src=x onerror=alert(1)><U+202E>')
    expect(wrapper.text()).not.toContain(String.fromCharCode(0x202E))
    expect(wrapper.findAll('ol[aria-label="Evidence"] [data-shown-text]').length).toBeGreaterThan(0)
  })

  it('has its two buttons in the reading order, after the evidence, and no other control', async () => {
    const wrapper = await card()

    expect(wrapper.findAll('button').map(candidate => candidate.text())).toEqual(['Confirm: one finding', 'Split: two findings'])
    const order = [...wrapper.element.querySelectorAll('h3, ol, button')].map(element => element.tagName)
    expect(order.lastIndexOf('OL')).toBeLessThan(order.indexOf('BUTTON'))
  })

  it('says a role that cannot decide which can, in place of the buttons', async () => {
    const wrapper = await card({ canDecide: false, role: 'viewer' })

    expect(wrapper.text()).toContain('Your role, viewer, cannot confirm or split: a triager or an admin can.')
    expect(wrapper.findAll('button')).toHaveLength(0)
  })

  it('draws neither the buttons nor the line on an archived project, which takes no answer', async () => {
    const wrapper = await card({ archived: true })

    expect(wrapper.findAll('button')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('Your role')
    expect(wrapper.text()).toContain('This finding may be #123 after an edit')
  })

  describe('split', () => {
    it('answers at once with the time it took, says the two are kept apart, tells the page and moves the focus to its heading', async () => {
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')
      await flushPromises()

      const [request] = fake.made(split)
      expect(request).toBeDefined()
      const body = await request!.json() as { elapsedMs: number }
      expect(Object.keys(body)).toEqual(['elapsedMs'])
      expect(Number.isInteger(body.elapsedMs) && body.elapsedMs >= 0).toBe(true)
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('#130 and #123 kept apart.')
      expect(vi.mocked(toast).mock.calls.at(-1)![1]?.action).toBeUndefined()
      expect(wrapper.emitted('answered')).toHaveLength(1)
      expect(document.activeElement).toBe(document.getElementById('f-claim'))
    })

    it('keeps the buttons busy and the pressed one saying Recording… while the platform answers', async () => {
      let release = () => {}
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve) => {
            release = resolve
          })
        }
        return fake.fetch(request)
      }
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')

      expect(wrapper.findAll('button').map(candidate => candidate.text())).toEqual(['Confirm: one finding', 'Recording…'])
      expect(wrapper.findAll('button').map(candidate => candidate.attributes('aria-disabled'))).toEqual(['true', 'true'])
      release()
      await flushPromises()
    })

    it('shows a refusal as a toast and leaves the card for another try', async () => {
      fake.answer(split, problem(500, 'internal', 'The platform failed.'))
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')
      await flushPromises()

      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('The platform failed.')
      expect(wrapper.emitted('answered')).toBeUndefined()
      expect(wrapper.findAll('button').map(candidate => candidate.text())).toEqual(['Confirm: one finding', 'Split: two findings'])
    })

    it('shows the words of a refusal as the text they are, a toast being a string that no component draws', async () => {
      fake.answer(split, problem(500, 'internal', `The platform${String.fromCharCode(0x202E)} failed.`))
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')
      await flushPromises()

      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('The platform<U+202E> failed.')
    })

    it('does not read the bar\'s count again, which a split leaves as it is', async () => {
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/projects')).toHaveLength(0)
    })

    it.each([
      ['proposal.decided', 409, 'The proposal was confirmed or split already.'],
      ['proposal.merged', 409, 'One of the two findings was merged into another since.'],
      ['proposal.not-found', 404, 'No proposal of this id for this finding.'],
    ])('says so and tells the page to read again when the proposal is no longer one that waits: %s', async (code, status, title) => {
      fake.answer(split, problem(status, code, title))
      const wrapper = await card()

      await button(wrapper, 'Split: two findings').trigger('click')
      await flushPromises()

      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe(title)
      expect(wrapper.emitted('answered')).toHaveLength(1)
    })
  })

  describe('confirm', () => {
    it('asks before it merges: an alert dialog named by its title and described by what a confirm does, and sends nothing yet', async () => {
      const wrapper = await card()

      await button(wrapper, 'Confirm: one finding').trigger('click')
      await flushPromises()

      expect(dialog()).not.toBeNull()
      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Make #130 part of #123?')
      expect(document.getElementById(dialog()!.getAttribute('aria-describedby')!)?.textContent).toBe('#130\'s runs join #123\'s history; #123\'s triage holds. This cannot be taken back from the page.')
      expect([...document.body.querySelectorAll('[role="alertdialog"] button')].map(candidate => candidate.textContent?.trim())).toEqual(['Cancel', 'Make them one'])
      expect(document.activeElement).toBe(dialogButton('Cancel'))
      expect(fake.made(confirm)).toHaveLength(0)
    })

    it('closes on Cancel, sends nothing and gives the focus back to the button that asked', async () => {
      const wrapper = await card()
      const asking = button(wrapper, 'Confirm: one finding')
      asking.element.focus()
      await asking.trigger('click')
      await flushPromises()

      dialogButton('Cancel').click()
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(fake.made(confirm)).toHaveLength(0)
      expect(wrapper.emitted('answered')).toBeUndefined()
      expect(document.activeElement).toBe(asking.element)
    })

    it('closes on Escape and gives the focus back to the button that asked', async () => {
      const wrapper = await card()
      const asking = button(wrapper, 'Confirm: one finding')
      asking.element.focus()
      await asking.trigger('click')
      await flushPromises()

      dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(fake.made(confirm)).toHaveLength(0)
      expect(document.activeElement).toBe(asking.element)
    })

    it('merges on Make them one: the time it took, the toast, the page told and the focus on its heading', async () => {
      const wrapper = await card()
      await button(wrapper, 'Confirm: one finding').trigger('click')
      await flushPromises()

      dialogButton('Make them one').click()
      await flushPromises()

      const [request] = fake.made(confirm)
      expect(request).toBeDefined()
      const body = await request!.json() as { elapsedMs: number }
      expect(Object.keys(body)).toEqual(['elapsedMs'])
      expect(Number.isInteger(body.elapsedMs) && body.elapsedMs >= 0).toBe(true)
      expect(dialog()).toBeNull()
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('#130 merged into #123.')
      expect(vi.mocked(toast).mock.calls.at(-1)![1]?.action).toBeUndefined()
      expect(wrapper.emitted('answered')).toHaveLength(1)
      expect(document.activeElement).toBe(document.getElementById('f-claim'))
    })

    it('reads the bar\'s count again, since the merged finding leaves it', async () => {
      const wrapper = await card()
      await button(wrapper, 'Confirm: one finding').trigger('click')
      await flushPromises()
      expect(fake.made('GET /v1/projects')).toHaveLength(0)

      dialogButton('Make them one').click()
      await flushPromises()

      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })

    it('stays open and shows a refusal as the text it is, with the buttons for another try', async () => {
      fake.answer(confirm, problem(500, 'internal', `The platform${String.fromCharCode(0x202E)} failed.`))
      const wrapper = await card()
      await button(wrapper, 'Confirm: one finding').trigger('click')
      await flushPromises()

      dialogButton('Make them one').click()
      await flushPromises()

      expect(dialog()).not.toBeNull()
      expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe('The platform<U+202E> failed.')
      expect(dialog()!.querySelector('[role="alert"] [data-shown-text]')).not.toBeNull()
      expect(wrapper.emitted('answered')).toBeUndefined()
      expect(toast).not.toHaveBeenCalled()
    })

    it('closes and tells the page to read again when another answer came first', async () => {
      fake.answer(confirm, problem(409, 'proposal.decided', 'The proposal was confirmed or split already.'))
      const wrapper = await card()
      await button(wrapper, 'Confirm: one finding').trigger('click')
      await flushPromises()

      dialogButton('Make them one').click()
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('The proposal was confirmed or split already.')
      expect(wrapper.emitted('answered')).toHaveLength(1)
    })
  })

  describe('when the card does not load', () => {
    it('says what did not load, and reads again on Reload', async () => {
      fake.answer(listing, problem(500, 'internal', 'The platform failed.'))
      const wrapper = await card()

      expect(wrapper.text()).toContain('The proposal did not load: The platform failed. Reload to try again.')
      expect(wrapper.findAll('button').map(candidate => candidate.text())).toEqual(['Reload'])
      fake.answer(listing, { body: { proposals: [proposal] } })
      await wrapper.get('button').trigger('click')
      await flushPromises()

      expect(fake.made(listing)).toHaveLength(2)
      expect(wrapper.text()).toContain('This finding may be #123 after an edit')
    })

    it('says it is loading once the read has taken 300 ms', async () => {
      let release = () => {}
      platform.current = async (request) => {
        await new Promise<void>((resolve) => {
          release = resolve
        })
        return fake.fetch(request)
      }
      const wrapper = await card()
      expect(wrapper.text()).not.toContain('Loading')

      await new Promise(resolve => setTimeout(resolve, 350))
      await flushPromises()

      expect(wrapper.text()).toContain('Loading the proposal…')
      release()
      await flushPromises()
      expect(wrapper.text()).not.toContain('Loading')
    })

    it('draws nothing of a proposal the platform no longer lists as the page said', async () => {
      fake.answer(listing, { body: { proposals: [] } })
      const wrapper = await card()

      expect(wrapper.findAll('button')).toHaveLength(0)
      expect(wrapper.text()).not.toContain('This finding may be')
    })
  })
})
