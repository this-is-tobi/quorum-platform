import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useQueueOrder } from '~/composables/useQueueOrder'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, problem } from '~/test/platform'
import QueuePage from './QueuePage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['FindingRow']
type Queue = components['schemas']['Queue']

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, noAdmin: false })
const triager = person('triager', ['findings.read', 'decisions.write'])

function row(number: number, extra: Partial<Row> = {}): Row {
  return {
    number,
    profile: 'security',
    list: 'kept',
    level: 'high',
    votes: { kept: 3, total: 3, dissent: [], failed: [] },
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    run: 4,
    firstSeen: '2026-12-01T10:00:00Z',
    firstRun: 2,
    runs: 3,
    file: `src/file-${number}.ts`,
    line: number * 10,
    summary: `Claim ${number}.`,
    ...extra,
  }
}

function queue(rows: Row[], extra: Partial<Queue> = {}): Queue {
  return {
    rows,
    shown: rows.length,
    total: rows.length,
    discardedHidden: 2,
    readRuns: 4,
    lastRun: { number: 4, head: 'c'.repeat(40), view: 'full' },
    ...extra,
  }
}

const path = '/projects/example-project/findings'
const platformPath = `GET /v1/projects/example-project/findings`
const decide = (number: number) => `POST /v1/projects/example-project/findings/${number}/decisions`
const finding = (number: number) => `GET /v1/projects/example-project/findings/${number}`
const decision = (id: string, axis: string, value: string, extra: object = {}) => ({ id, axis, value, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' }, ...extra })

// A finding's page as the platform answers it once a decision was made: what the queue reads of it now.
function held(judgement: Row['judgement'], lifecycle: string, decisions: object[], run = 5) {
  return { body: { judgement, lifecycle, decisions, occurrence: { run: { number: run } } } }
}

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(at = path) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/findings', name: 'queue', component: QueuePage },
      { path: '/projects/:project/findings/:finding', name: 'finding', component: { render: () => null } },
    ],
  })
  await router.push(at)
  // A test that opens a second page leaves no first one behind, whose keys would still act.
  mounted?.unmount()
  mounted = mount(QueuePage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

function press(key: string, target: EventTarget = document.body): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
  target.dispatchEvent(event)
  return event
}

const selected = (wrapper: Awaited<ReturnType<typeof page>>['wrapper']) => wrapper.find('tr[aria-selected="true"]').text()

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().me.value = triager
  useToast().reset()
  useQueueOrder().reset()
  fake.answer(platformPath, { body: queue([row(1), row(2, { level: 'low', rule: 'io-errors' }), row(3, { list: 'unreviewed', level: undefined })]) })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('queuePage', () => {
  it('shows the filter line, how many it shows, the columns, each row and what is under the table', async () => {
    const { wrapper } = await page()

    expect((wrapper.find('input[data-filter]').element as HTMLInputElement).value).toBe('status:open  judgement:undecided  profile:all')
    expect(wrapper.text()).toContain('3 of 3')
    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['Level', 'Profile', 'Votes', 'Triage', 'Proof', 'Where', 'Claim'])
    expect(wrapper.findAll('tbody tr').map(tr => tr.findAll('td').map(td => td.text()))).toEqual([
      ['high', 'security', '3 of 3', 'undecided', 'not validated', 'src/file-1.ts:10', 'Claim 1.'],
      ['low', 'security', '3 of 3', 'undecided', 'not validated', 'src/file-2.ts:20 · io-errors', 'Claim 2.'],
      ['—', 'security', '3 of 3', 'undecided', 'not validated', 'src/file-3.ts:30', 'unreviewed: Claim 3.'],
    ])
    expect(wrapper.text()).toContain('unreviewed findings are always shown · 2 discarded hidden (d shows them) · run #4 of ccccccc is a full result')
    expect(wrapper.text()).toContain('Proof: none validated, no validator runs on this platform yet.')
  })

  it('moves the selected row with j and k, and opens the finding with enter', async () => {
    const { wrapper, router } = await page()
    expect(selected(wrapper)).toContain('Claim 1.')

    press('j')
    press('j')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 3.')
    press('j')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 3.')
    press('k')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 2.')

    press('Enter')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe(`${path}/2`)
  })

  it('sends the run of the row and the decision it replaces with the decision a key makes, and says what was recorded', async () => {
    fake.answer(platformPath, { body: queue([row(1, { judgement: { value: 'not-exploitable', reason: 'mitigated' }, judgementDecision: '11111111-1111-4111-8111-111111111111', lifecycleDecision: '22222222-2222-4222-8222-222222222222', run: 3 })]) })
    fake.answer(decide(1), { status: 201, body: decision('x', 'judgement', 'true') })
    fake.answer(finding(1), held({ value: 'true' }, 'open', [decision('x', 'judgement', 'true'), decision('22222222-2222-4222-8222-222222222222', 'lifecycle', 'open')], 3))
    const { wrapper } = await page()

    press('t')
    await flushPromises()

    const [sent] = fake.made(decide(1))
    expect(await sent!.json()).toMatchObject({ axis: 'judgement', value: 'true', follows: '11111111-1111-4111-8111-111111111111', run: 3 })
    expect(toast).toHaveBeenLastCalledWith('Recorded: true. u sets it back to undecided.')

    press('r')
    await flushPromises()
    expect(await fake.made(decide(1))[1]!.json()).toMatchObject({ axis: 'lifecycle', value: 'resolved', follows: '22222222-2222-4222-8222-222222222222', run: 3 })
    expect(wrapper.find('table').exists()).toBe(true)
  })

  it('keeps the decided row, selected, with what holds now, and the next decision follows it; the queue is read again only when asked', async () => {
    fake.answer(decide(1), { status: 201, body: decision('new', 'judgement', 'true') })
    fake.answer(finding(1), held({ value: 'true' }, 'open', [decision('new', 'judgement', 'true')]))
    const { wrapper } = await page()

    press('t')
    await flushPromises()

    expect(selected(wrapper)).toContain('Claim 1.')
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td')[3]!.text()).toBe('true')
    expect(wrapper.findAll('tbody tr')).toHaveLength(3)
    expect(fake.made(platformPath)).toHaveLength(1)
    expect(wrapper.text()).toContain('3 of 3')

    // The row now says the decision that holds and the run its page read, which the next decision sends.
    fake.answer(finding(1), held({ value: 'undecided' }, 'open', [decision('back', 'judgement', 'undecided', { supersedes: 'new' }), decision('new', 'judgement', 'true', { supersededBy: 'back' })]))
    press('u')
    await flushPromises()
    expect(await fake.made(decide(1))[1]!.json()).toMatchObject({ axis: 'judgement', value: 'undecided', follows: 'new', run: 5 })
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td')[3]!.text()).toBe('undecided')

    // j moves on, and the filter applied again, even on the same line, reads the queue.
    press('j')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 2.')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(fake.made(platformPath)).toHaveLength(2)
  })

  it('keeps the selection on its finding when the same filter reads the queue again and decided rows left, else on the first row', async () => {
    fake.answer(platformPath, { body: queue([row(1), row(2), row(3), row(4)]) })
    const { wrapper } = await page()
    press('j')
    press('j')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 3.')

    fake.answer(platformPath, { body: queue([row(2), row(3), row(4)]) })
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 3.')

    // The selected finding left too: the selection starts again from the first row, as a changed line does.
    fake.answer(platformPath, { body: queue([row(2), row(4)]) })
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 2.')
  })

  it('says what a decision recorded in the toast: undecided in a word, and the key that takes a resolution back', async () => {
    fake.answer(decide(1), { status: 201, body: decision('x', 'judgement', 'undecided') })
    fake.answer(finding(1), held({ value: 'undecided' }, 'open', []))
    await page()

    press('u')
    await flushPromises()
    expect(toast).toHaveBeenLastCalledWith('Recorded: undecided.')

    fake.answer(decide(1), { status: 201, body: decision('y', 'lifecycle', 'resolved') })
    fake.answer(finding(1), held({ value: 'undecided' }, 'resolved', [decision('y', 'lifecycle', 'resolved')]))
    press('r')
    await flushPromises()
    expect(toast).toHaveBeenLastCalledWith('Recorded: resolved. r reopens it.')

    fake.answer(decide(1), { status: 201, body: decision('z', 'lifecycle', 'open', { supersedes: 'y' }) })
    fake.answer(finding(1), held({ value: 'undecided' }, 'open', [decision('z', 'lifecycle', 'open')]))
    press('r')
    await flushPromises()
    expect(toast).toHaveBeenLastCalledWith('Recorded: reopened. r resolves it.')
  })

  it('waits while a chooser is open, and records its decision on the finding it was opened for', async () => {
    fake.answer(decide(1), { status: 201, body: decision('x', 'judgement', 'false', { reason: 'wrong-claim' }) })
    fake.answer(finding(1), held({ value: 'false', reason: 'wrong-claim' }, 'open', [decision('x', 'judgement', 'false', { reason: 'wrong-claim' })]))
    const { wrapper, router } = await page()
    press('f')
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

    for (const key of ['j', 'k', 'd', '/', 'Enter', 't', 'u', 'r']) {
      press(key)
    }
    await flushPromises()
    expect(selected(wrapper)).toContain('Claim 1.')
    expect(router.currentRoute.value.fullPath).toBe(path)
    expect(fake.made(platformPath)).toHaveLength(1)
    expect(fake.made(decide(1))).toEqual([])

    // The selection may move by the pointer; the decision stays with the finding the chooser was opened for.
    await wrapper.findAll('tbody tr')[1]!.trigger('click')
    document.body.querySelector<HTMLElement>('[role="dialog"] button[aria-keyshortcuts="w"]')!.click()
    await flushPromises()
    Array.from(document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')).find(button => button.textContent?.trim() === 'Record')!.click()
    await flushPromises()

    expect(await fake.made(decide(1))[0]!.json()).toMatchObject({ value: 'false', reason: 'wrong-claim', run: 4 })
    expect(fake.made(decide(2))).toEqual([])
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td')[3]!.text()).toBe('false: wrong claim')
  })

  it('decides nothing for a key typed in the filter', async () => {
    const { wrapper } = await page()
    const field = wrapper.find('input[data-filter]').element

    for (const key of ['t', 'f', 'n', 'u', 'r', 'j', 'd']) {
      press(key, field)
    }
    await flushPromises()

    expect(fake.made(decide(1))).toEqual([])
    expect(selected(wrapper)).toContain('Claim 1.')
    expect(toast).not.toHaveBeenCalled()
  })

  it('shows the winner\'s decision in the row when someone else decided first, and the queue is not read again', async () => {
    fake.answer(decide(1), { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding since you opened it.', status: 409, code: 'decision.conflict', current: {} } })
    fake.answer(finding(1), held({ value: 'false', reason: 'wrong-claim' }, 'open', [decision('theirs', 'judgement', 'false', { reason: 'wrong-claim', decider: { name: 'Ada' } })]))
    const { wrapper } = await page()

    press('t')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(selected(wrapper)).toContain('Claim 1.')
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td')[3]!.text()).toBe('false: wrong claim')
    expect(fake.made(platformPath)).toHaveLength(1)
  })

  it('says a refusal in the platform\'s title, and a role that cannot decide which can', async () => {
    fake.answer(decide(1), problem(422, 'decision.invalid', 'reason: false needs wrong-claim or checked-elsewhere'))
    await page()
    press('u')
    await flushPromises()
    expect(toast).toHaveBeenLastCalledWith('reason: false needs wrong-claim or checked-elsewhere')

    useSession().me.value = person('viewer', ['findings.read'])
    useToast().reset()
    press('t')
    await flushPromises()
    expect(toast).toHaveBeenLastCalledWith('Your role, viewer, cannot decide: a triager or an admin can.')
    expect(fake.made(decide(1))).toHaveLength(1)
  })

  it('applies the filter line as typed, and shows and hides the discarded with d', async () => {
    const { wrapper, router } = await page()

    await wrapper.find('input[data-filter]').setValue('file:src judgement:all')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'file:src judgement:all' })
    expect(new URL(fake.made(platformPath).at(-1)!.url).searchParams.get('q')).toBe('file:src judgement:all')

    press('d')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'file:src judgement:all list:all' })
    expect(wrapper.text()).toContain('discarded findings shown (d hides them)')

    press('d')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'file:src judgement:all' })
  })

  it('shows the title of a filter the platform refuses, as it sent it, and no rows', async () => {
    fake.answer(platformPath, problem(422, 'filter.unknown', 'Unknown filter colour: use status, judgement, profile, list or file.'))

    const { wrapper } = await page(`${path}?q=colour%3Ared`)

    expect(wrapper.find('[role="alert"]').text()).toBe('Unknown filter colour: use status, judgement, profile, list or file.')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Reload to try again')

    fake.answer(platformPath, problem(422, 'filter.invalid', 'Filter status takes open, resolved or all.'))
    expect((await page(`${path}?q=status%3Aclosed`)).wrapper.find('[role="alert"]').text()).toBe('Filter status takes open, resolved or all.')
  })

  it('draws the claim of a result as text, a hidden character labelled', async () => {
    fake.answer(platformPath, { body: queue([row(1, { summary: `Claim${String.fromCharCode(0x202E)}` })]) })

    const { wrapper } = await page()

    expect(wrapper.find('tbody').text()).toContain('Claim<U+202E>')
  })

  it('draws the filter an empty queue echoes, and the commit under the table, as the text they are', async () => {
    const hidden = String.fromCharCode(0x202E)
    fake.answer(platformPath, { body: queue([], { total: 5, shown: 0, discardedHidden: 0, lastRun: { number: 4, head: `abc${hidden}defg`, view: 'full' } }) })

    const { wrapper } = await page(`${path}?q=${encodeURIComponent(`file:${hidden}`)}`)

    expect(wrapper.text()).toContain('No finding matches file:<U+202E>. Change the filter with /.')
    expect(wrapper.text()).toContain('run #4 of abc<U+202E>def is a full result')
    expect(wrapper.text()).not.toContain(hidden)
  })

  it('shows the keys of the queue in the frame, and none of its own under the table', async () => {
    const { wrapper } = await page()

    expect(wrapper.text()).not.toContain('j k move')
  })

  it.each([
    ['no run', queue([], { total: 0, shown: 0, lastRun: undefined }), '', 'No result yet. Upload one: run quorum with -f json, then drop the file on Upload.'],
    ['no kept finding', queue([], { total: 2, shown: 0, discardedHidden: 2 }), '', 'No kept finding in 4 runs; 2 discarded, shown with d.'],
    ['no match', queue([], { total: 5, shown: 0, discardedHidden: 0 }), '?q=file%3Anothing', 'No finding matches file:nothing. Change the filter with /.'],
    ['every finding decided', queue([], { total: 5, shown: 0, discardedHidden: 0 }), '', 'No finding matches status:open  judgement:undecided  profile:all. Change the filter with /.'],
  ])('says why the queue is empty, for %s', async (_name, empty, query, words) => {
    fake.answer(platformPath, { body: empty })

    const { wrapper } = await page(`${path}${query}`)

    expect(wrapper.find('[role="status"]').text()).toBe(words)
    expect(wrapper.find('table').exists()).toBe(false)
  })

  describe('the next page', () => {
    const problemTitle = 'Something went wrong on the platform\'s side; its log holds request abc.'
    const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'content-type': status >= 400 ? 'application/problem+json' : 'application/json' } })
    const more = (wrapper: Awaited<ReturnType<typeof page>>['wrapper']) => wrapper.findAll('button').find(button => button.text() === 'Show more findings')!
    const claims = (wrapper: Awaited<ReturnType<typeof page>>['wrapper']) => wrapper.findAll('tbody tr').map(tr => tr.findAll('td').at(-1)!.text())

    // The queue's answers, by what the request asks: the first page, a page after a cursor, a filter that was applied.
    function serve(answer: (url: URL) => Response | Promise<Response>) {
      platform.current = async (request) => {
        const url = new URL(request.url)
        return request.method === 'GET' && url.pathname === '/v1/projects/example-project/findings' ? answer(url) : fake.fetch(request)
      }
    }

    it('says the next page did not load, keeps the rows and the button, and reads the page at the next click', async () => {
      let asked = 0
      serve((url) => {
        if (!url.searchParams.has('cursor')) {
          return json(queue([row(1), row(2)], { next: 'c1', total: 3 }))
        }
        asked += 1
        return asked === 1 ? json({ type: 'about:blank', title: problemTitle, status: 500, code: 'internal' }, 500) : json(queue([row(3)]))
      })
      const { wrapper } = await page()

      await more(wrapper).trigger('click')
      await flushPromises()

      expect(wrapper.text()).toContain(`More findings did not load: ${problemTitle} Reload to try again.`)
      expect(claims(wrapper)).toEqual(['Claim 1.', 'Claim 2.'])
      expect(more(wrapper).attributes('disabled')).toBeUndefined()

      await more(wrapper).trigger('click')
      await flushPromises()

      expect(wrapper.text()).not.toContain('did not load')
      expect(claims(wrapper)).toEqual(['Claim 1.', 'Claim 2.', 'Claim 3.'])
    })

    it('says so when j goes past the last loaded row and the next page fails, and leaves the selection where it is', async () => {
      serve(url => url.searchParams.has('cursor')
        ? json({ type: 'about:blank', title: problemTitle, status: 500, code: 'internal' }, 500)
        : json(queue([row(1), row(2)], { next: 'c1', total: 3 })))
      const { wrapper } = await page()

      press('j')
      await flushPromises()
      expect(selected(wrapper)).toContain('Claim 2.')
      press('j')
      await flushPromises()

      expect(wrapper.text()).toContain(`More findings did not load: ${problemTitle} Reload to try again.`)
      expect(selected(wrapper)).toContain('Claim 2.')
      expect(claims(wrapper)).toEqual(['Claim 1.', 'Claim 2.'])
    })

    it('draws a next page only on the list it continues: one that arrives after the filter was applied is dropped', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      serve(async (url) => {
        const cursor = url.searchParams.get('cursor')
        const filtered = url.searchParams.has('q')
        if (cursor === 'c1') {
          await held
          return json(queue([row(7, { summary: 'Claim 7.' })]))
        }
        if (cursor === 'c2') {
          return json(queue([row(13)]))
        }
        return filtered ? json(queue([row(11), row(12)], { next: 'c2', total: 3 })) : json(queue([row(1), row(2)], { next: 'c1', total: 3 }))
      })
      const { wrapper } = await page()

      await more(wrapper).trigger('click')
      press('d')
      await flushPromises()
      expect(claims(wrapper)).toEqual(['Claim 11.', 'Claim 12.'])

      release()
      await flushPromises()

      expect(claims(wrapper)).toEqual(['Claim 11.', 'Claim 12.'])
      expect(wrapper.text()).not.toContain('did not load')
      expect(more(wrapper).attributes('disabled')).toBeUndefined()

      await more(wrapper).trigger('click')
      await flushPromises()

      expect(claims(wrapper)).toEqual(['Claim 11.', 'Claim 12.', 'Claim 13.'])
    })

    it('draws the list of the reading asked last: an older one that arrives after it replaces neither the rows nor the selection', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      let readings = 0
      serve(async (url) => {
        if (url.searchParams.has('q')) {
          return json(queue([row(11), row(12)]))
        }
        readings += 1
        if (readings > 1) {
          await held
          return json(queue([row(1), row(2), row(3)]))
        }
        return json(queue([row(1), row(2)]))
      })
      const { wrapper } = await page()

      // The same line applied again reads the queue, whose answer waits; d then applies a new filter, whose list arrives first.
      await wrapper.find('form').trigger('submit')
      press('d')
      await flushPromises()
      press('j')
      await flushPromises()
      expect(claims(wrapper)).toEqual(['Claim 11.', 'Claim 12.'])
      expect(selected(wrapper)).toContain('Claim 12.')

      release()
      await flushPromises()

      expect(claims(wrapper)).toEqual(['Claim 11.', 'Claim 12.'])
      expect(selected(wrapper)).toContain('Claim 12.')
    })
  })
})
