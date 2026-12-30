import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { slowAfter } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import PlatformPage from './PlatformPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const roles = [
  { name: 'viewer', permissions: ['projects.read'] },
  { name: 'admin', permissions: ['projects.read', 'members.read', 'members.write', 'settings.read', 'settings.write'] },
]
const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

// Decision 31's lines, as the platform writes them: a name, a colon and what it says.
const lines = [
  'sign-in: the identity provider at sso.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most',
  'step-up: a change of who can do what needs a sign-in from the last 10 minutes; its strength is not checked, set QUORUM_PLATFORM_OIDC_STEP_UP_ACR to name one',
  'transport: TLS to the pod, certificate for code.example.com, expires 2027-01-02',
  'database: PostgreSQL 17.2, row-level security forced on 9 tables; the platform connects as quorum_app, which owns none of them and has no BYPASSRLS; TLS verified',
  'storage: the volume\'s encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart\'s config.storageEncrypted)',
  'runner: none: this version validates nothing itself; results arrive by upload or from CI',
  'key custody: none: the platform holds no provider key in this version',
  'audit: every act is recorded in a hash chain, checked each day; checked 2026-01-02 03:04 UTC, 1204 entries, the chain holds',
  'quorum: reads results of quorum 0.18.0 to 0.22.x (6 releases held); a newer one is stored, not read, until the platform is updated',
  'policy: content security policy enforced, 0 reports since start',
  'uploads: results up to 16.0 MiB, 4 read at once',
  'ci: CI tokens from token.actions.githubusercontent.com, checked against the keys it publishes, which the platform fetches; a submit token lives 10 minutes',
  'first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 1 admin now, so it does nothing',
]
const triage = { title: 'How long a decision holds', facts: [] as [string, string[]][] }
const said = (line: string) => line.slice(line.indexOf(': ') + 2)
const triagePath = 'GET /v1/settings/triage'
const choices = (given: string[] = lines) => ({ body: { lines: given, signIn: {}, transport: {}, quorum: {}, policy: {}, uploads: {} } })

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page() {
  mounted = mount(PlatformPage, { attachTo: document.body })
  await flushPromises()
  return mounted
}

// Each part of the page, by its heading: each fact's name, and what it holds.
function parts(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('section[aria-labelledby]').map(part => ({
    title: part.get('h2').text(),
    facts: part.findAll('dl > div').map(fact => [fact.find('dt').exists() ? fact.get('dt').text() : '', fact.findAll('li').map(li => li.text())] as [string, string[]]),
  }))
}
const names = (wrapper: ReturnType<typeof mount>) => parts(wrapper).map(part => [part.title, part.facts.map(([name]) => name)])
const days = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('section[aria-labelledby]').find(part => part.get('h2').text() === triage.title)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = { version: '0.2.0', mode: 'oidc', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles }
  useSession().me.value = person('admin', ['settings.read', 'settings.write'])
  fake.answer('GET /v1/admin/choices', choices())
  fake.answer(triagePath, { body: { notExploitableDays: 180, suppressionDays: 180 } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  vi.useRealTimers()
})

describe('platformPage', () => {
  it('names the page What the platform chose, and says where it reads it from', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('h1').map(h1 => h1.text())).toEqual(['What the platform chose'])
    expect(wrapper.get('h1 + div').text()).toBe('How this deployment runs, read from the platform itself.')
  })

  it('draws each line the platform sends under what it is about, as it comes and without its name, the days last', async () => {
    const wrapper = await page()

    expect(parts(wrapper)).toEqual([
      { title: 'Who gets in', facts: [
        ['Sign-in', [said(lines[0]!)]],
        ['First admin', [said(lines[12]!)]],
        ['Step-up', [said(lines[1]!)]],
        ['Transport', [said(lines[2]!)]],
        ['Content security policy', [said(lines[9]!)]],
      ] },
      { title: 'What comes in', facts: [
        ['quorum releases', [said(lines[8]!)]],
        ['Uploads', ['results up to 16.0 MiB, 4 read at once']],
        ['CI\'s trust', [said(lines[11]!)]],
        ['Runner', ['none: this version validates nothing itself; results arrive by upload or from CI']],
      ] },
      { title: 'What is kept', facts: [
        ['Database', [said(lines[3]!)]],
        ['Storage', [said(lines[4]!)]],
        ['Keys', ['none: the platform holds no provider key in this version']],
        ['Audit', [said(lines[7]!)]],
      ] },
      triage,
    ])
  })

  it('leaves out the line the platform does not send, as a platform with no database does', async () => {
    fake.answer('GET /v1/admin/choices', choices(lines.filter(line => !line.startsWith('database:') && !line.startsWith('first admin:'))))

    const wrapper = await page()

    expect(names(wrapper)).toEqual([
      ['Who gets in', ['Sign-in', 'Step-up', 'Transport', 'Content security policy']],
      ['What comes in', ['quorum releases', 'Uploads', 'CI\'s trust', 'Runner']],
      ['What is kept', ['Storage', 'Keys', 'Audit']],
      [triage.title, []],
    ])
  })

  it('draws the line of CI\'s trust as CI\'s trust, whichever issuers or none it says, and no part with no line', async () => {
    fake.answer('GET /v1/admin/choices', choices(['ci: no CI issuer is trusted: results arrive by upload, or from a terminal with a person\'s sign-in']))

    const wrapper = await page()

    expect(parts(wrapper)).toEqual([{ title: 'What comes in', facts: [['CI\'s trust', ['no CI issuer is trusted: results arrive by upload, or from a terminal with a person\'s sign-in']]] }, triage])
  })

  it('names each part for its heading, so that a screen reader reads them as regions', async () => {
    const wrapper = await page()

    const part = wrapper.get('section[aria-labelledby]')
    expect(part.get(`#${part.attributes('aria-labelledby')}`).text()).toBe('Who gets in')
  })

  it('keeps a later platform\'s lines with those of their name, and draws a name it does not know under Other, never dropped', async () => {
    fake.answer('GET /v1/admin/choices', choices([lines[0]!, 'runner: a sandbox on this cluster', lines[5]!, 'sandbox: exploits run in a microVM']))

    const wrapper = await page()

    expect(parts(wrapper)).toEqual([
      { title: 'Who gets in', facts: [['Sign-in', [said(lines[0]!)]]] },
      { title: 'What comes in', facts: [['Runner', ['a sandbox on this cluster', 'none: this version validates nothing itself; results arrive by upload or from CI']]] },
      { title: 'Other', facts: [['sandbox', ['exploits run in a microVM']]] },
      triage,
    ])
  })

  it('draws a line that holds no name under Other, as its own words', async () => {
    fake.answer('GET /v1/admin/choices', choices(['something a later platform says']))

    const wrapper = await page()

    // Its term is for a screen reader alone, so that it is not read as part of the line above.
    expect(parts(wrapper)).toEqual([{ title: 'Other', facts: [['a line with no name', ['something a later platform says']]] }, triage])
  })

  it('draws the characters a person could not see as their labels', async () => {
    fake.answer('GET /v1/admin/choices', choices([`sign-in: the provider${String.fromCharCode(0x202E)} at sso.example.com`, `t${String.fromCharCode(0x200B)}x: one`]))

    const wrapper = await page()

    expect(parts(wrapper)).toEqual([
      { title: 'Who gets in', facts: [['Sign-in', ['the provider<U+202E> at sso.example.com']]] },
      { title: 'Other', facts: [['t<U+200B>x', ['one']]] },
      triage,
    ])
  })

  it('reads the choices and the expiries, and not the members, which are another page\'s call', async () => {
    await page()

    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`).sort()).toEqual(['GET /v1/admin/choices', 'GET /v1/settings/triage'])
  })

  it('draws the days once and last, whether or not the platform sends an Uploads line, or any line', async () => {
    for (const sent of [lines, lines.filter(line => !line.startsWith('uploads:')), []]) {
      fake.answer('GET /v1/admin/choices', choices(sent))
      const wrapper = await page()

      const titles = parts(wrapper).map(part => part.title)
      expect(titles.at(-1)).toBe(triage.title)
      expect(titles.filter(title => title === triage.title)).toHaveLength(1)
      wrapper.unmount()
      mounted = undefined
    }
  })

  it('fills the days the platform holds, in a part of the page\'s own', async () => {
    fake.answer(triagePath, { body: { notExploitableDays: 45, suppressionDays: 90 } })

    const wrapper = await page()

    const part = days(wrapper)
    expect(part.get<HTMLInputElement>('#triage-not-exploitable').element.value).toBe('45')
    expect(part.get<HTMLInputElement>('#triage-suppression').element.value).toBe('90')
  })

  it('says the expiries did not load in their part alone, and keeps the platform\'s lines', async () => {
    fake.answer(triagePath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

    const wrapper = await page()

    expect(wrapper.text()).toContain('The expiries did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(parts(wrapper).map(part => part.title)).toContain('Who gets in')
    expect(wrapper.text()).not.toContain('The platform\'s choices did not load')
  })

  it('keeps the days, filled with those the platform holds, where the choices did not load: they are a call of their own', async () => {
    fake.answer('GET /v1/admin/choices', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    fake.answer(triagePath, { body: { notExploitableDays: 45, suppressionDays: 90 } })

    const wrapper = await page()

    expect(wrapper.text()).toContain('The platform\'s choices did not load')
    const [part, ...others] = wrapper.findAll('section[aria-labelledby]')
    expect(others).toHaveLength(0)
    expect(part!.get('h2').text()).toBe(triage.title)
    expect(part!.get<HTMLInputElement>('#triage-not-exploitable').element.value).toBe('45')
    expect(part!.get<HTMLInputElement>('#triage-suppression').element.value).toBe('90')
    expect(fake.made(triagePath)).toHaveLength(1)
  })

  it('says the choices did not load as the platform said it, in the frame\'s error with a Reload that asks again', async () => {
    fake.answer('GET /v1/admin/choices', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The platform\'s choices did not load: Something went wrong on the platform\'s side; its log holds request abc. Reload to try again.')
    expect(parts(wrapper).map(part => part.title)).toEqual([triage.title])
    fake.answer('GET /v1/admin/choices', choices(lines.slice(0, 1)))
    await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
    await flushPromises()

    expect(parts(wrapper).map(part => part.title)).toEqual(['Who gets in', triage.title])
  })

  it('says a slow read of the choices under today\'s title, and draws no days until they are read', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    platform.current = request => new URL(request.url).pathname.endsWith('/admin/choices') ? new Promise(() => {}) : fake.fetch(request)
    const wrapper = await page()

    vi.advanceTimersByTime(slowAfter)
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('What the platform chose')
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the platform\'s choices…')
    expect(wrapper.findAll('section[aria-labelledby]')).toHaveLength(0)
    expect(fake.made(triagePath)).toHaveLength(0)
  })

  it('says which role can open the page to a role that cannot', async () => {
    useSession().me.value = person('viewer', ['projects.read'])
    fake.answer('GET /v1/admin/choices', problem(403, 'authz.denied', 'Your role cannot do this.'))

    const wrapper = await page()

    expect(wrapper.text()).toContain('The platform\'s choices did not load: Your role, viewer, cannot open the platform page: an admin can. Reload to try again.')
    expect(wrapper.findAll('section[aria-labelledby]')).toHaveLength(0)
    expect(fake.made(triagePath)).toHaveLength(0)
  })
})
