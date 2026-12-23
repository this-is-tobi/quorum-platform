import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  'quorum: reads results of quorum 0.18.0 to 0.21.x (5 releases held); a newer one is stored, not read, until the platform is updated',
  'policy: content security policy enforced, 0 reports since start',
  'uploads: results up to 16.0 MiB, 4 read at once',
  'ci: CI tokens from token.actions.githubusercontent.com, checked against the keys it publishes, which the platform fetches; a submit token lives 10 minutes',
  'first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 1 admin now, so it does nothing',
]
const triage = { title: 'Triage', lines: [] as string[] }
const triagePath = 'GET /v1/settings/triage'
const choices = (given: string[] = lines) => ({ body: { lines: given, signIn: {}, transport: {}, quorum: {}, policy: {}, uploads: {} } })

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page() {
  mounted = mount(PlatformPage, { attachTo: document.body })
  await flushPromises()
  return mounted
}

function cards(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('section[aria-labelledby]').map(card => ({
    title: card.get('h2').text(),
    lines: card.findAll('li').map(li => li.text()),
  }))
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = { version: '0.2.0', mode: 'oidc', quorum: { first: '0.18.0', last: '0.21.1' }, cspReportOnly: false, roles }
  useSession().me.value = person('admin', ['settings.read', 'settings.write'])
  fake.answer('GET /v1/admin/choices', choices())
  fake.answer(triagePath, { body: { notExploitableDays: 180, suppressionDays: 180 } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('platformPage', () => {
  it('names the page What the platform chose', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('h1').map(h1 => h1.text())).toEqual(['What the platform chose'])
  })

  it('draws each line the platform sends in the card of its name, as it comes and without its name', async () => {
    const wrapper = await page()

    expect(cards(wrapper)).toEqual([
      { title: 'Sign-in', lines: [lines[0]!.slice('sign-in: '.length)] },
      { title: 'Step-up', lines: [lines[1]!.slice('step-up: '.length)] },
      { title: 'Transport', lines: [lines[2]!.slice('transport: '.length)] },
      { title: 'Database', lines: [lines[3]!.slice('database: '.length)] },
      { title: 'Storage', lines: [lines[4]!.slice('storage: '.length)] },
      { title: 'Runner', lines: ['none: this version validates nothing itself; results arrive by upload or from CI'] },
      { title: 'Keys', lines: ['none: the platform holds no provider key in this version'] },
      { title: 'Audit', lines: [lines[7]!.slice('audit: '.length)] },
      { title: 'quorum releases', lines: [lines[8]!.slice('quorum: '.length)] },
      { title: 'Content security policy', lines: [lines[9]!.slice('policy: '.length)] },
      { title: 'Uploads', lines: ['results up to 16.0 MiB, 4 read at once'] },
      triage,
      { title: 'CI\'s trust', lines: [lines[11]!.slice('ci: '.length)] },
      { title: 'First admin', lines: [lines[12]!.slice('first admin: '.length)] },
    ])
  })

  it('leaves out the card of a line the platform does not send, as a platform with no database does', async () => {
    fake.answer('GET /v1/admin/choices', choices(lines.filter(line => !line.startsWith('database:') && !line.startsWith('first admin:'))))

    const wrapper = await page()

    expect(cards(wrapper).map(card => card.title)).toEqual(['Sign-in', 'Step-up', 'Transport', 'Storage', 'Runner', 'Keys', 'Audit', 'quorum releases', 'Content security policy', 'Uploads', 'Triage', 'CI\'s trust'])
  })

  it('draws the line of CI\'s trust in a card titled CI\'s trust, whichever issuers or none it says', async () => {
    fake.answer('GET /v1/admin/choices', choices(['ci: no CI issuer is trusted: results arrive by upload, or from a terminal with a person\'s sign-in']))

    const wrapper = await page()

    expect(cards(wrapper)).toEqual([{ title: 'CI\'s trust', lines: ['no CI issuer is trusted: results arrive by upload, or from a terminal with a person\'s sign-in'] }, triage])
  })

  it('names each card for its heading, so that a screen reader reads them as regions', async () => {
    const wrapper = await page()

    const card = wrapper.get('section[aria-labelledby]')
    expect(card.get(`#${card.attributes('aria-labelledby')}`).text()).toBe('Sign-in')
  })

  it('keeps a later platform\'s lines in the same cards, and gives a name it has no card for a card of its own', async () => {
    fake.answer('GET /v1/admin/choices', choices([lines[0]!, 'runner: a sandbox on this cluster', lines[5]!, 'tracing: spans go to otel.example.com']))

    const wrapper = await page()

    expect(cards(wrapper)).toEqual([
      { title: 'Sign-in', lines: [lines[0]!.slice('sign-in: '.length)] },
      { title: 'Runner', lines: ['a sandbox on this cluster', 'none: this version validates nothing itself; results arrive by upload or from CI'] },
      { title: 'tracing', lines: ['spans go to otel.example.com'] },
      triage,
    ])
  })

  it('draws a line that holds no name as a card with a heading of its own words', async () => {
    fake.answer('GET /v1/admin/choices', choices(['a line with no name']))

    const wrapper = await page()

    expect(cards(wrapper)).toEqual([{ title: 'Other', lines: ['a line with no name'] }, triage])
  })

  it('draws the characters a person could not see as their labels', async () => {
    fake.answer('GET /v1/admin/choices', choices([`sign-in: the provider${String.fromCharCode(0x202E)} at sso.example.com`, `t${String.fromCharCode(0x200B)}x: one`]))

    const wrapper = await page()

    expect(cards(wrapper)).toEqual([
      { title: 'Sign-in', lines: ['the provider<U+202E> at sso.example.com'] },
      { title: 't<U+200B>x', lines: ['one'] },
      triage,
    ])
  })

  it('reads the choices and the expiries, and not the members, which are another page\'s call', async () => {
    await page()

    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`).sort()).toEqual(['GET /v1/admin/choices', 'GET /v1/settings/triage'])
  })

  it('draws the Triage card right after Uploads, where the platform says it', async () => {
    const wrapper = await page()

    const titles = cards(wrapper).map(card => card.title)
    expect(titles.indexOf('Triage')).toBe(titles.indexOf('Uploads') + 1)
  })

  it('draws the Triage card last when the platform sends no Uploads line', async () => {
    fake.answer('GET /v1/admin/choices', choices(lines.filter(line => !line.startsWith('uploads:'))))

    const wrapper = await page()

    expect(cards(wrapper).map(card => card.title).at(-1)).toBe('Triage')
    expect(cards(wrapper).filter(card => card.title === 'Triage')).toHaveLength(1)
  })

  it('fills the Triage card with the days the platform holds, in the page\'s own card', async () => {
    fake.answer(triagePath, { body: { notExploitableDays: 45, suppressionDays: 90 } })

    const wrapper = await page()

    const card = wrapper.findAll('section[aria-labelledby]').find(section => section.get('h2').text() === 'Triage')!
    expect(card.get<HTMLInputElement>('#triage-not-exploitable').element.value).toBe('45')
    expect(card.get<HTMLInputElement>('#triage-suppression').element.value).toBe('90')
  })

  it('says the expiries did not load in the Triage card alone, and keeps the platform\'s cards', async () => {
    fake.answer(triagePath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

    const wrapper = await page()

    expect(wrapper.text()).toContain('The expiries did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(cards(wrapper).map(card => card.title)).toContain('Sign-in')
    expect(wrapper.text()).not.toContain('The platform\'s choices did not load')
  })

  it('keeps the Triage card, filled with the days the platform holds, where the choices did not load: it reads a call of its own', async () => {
    fake.answer('GET /v1/admin/choices', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    fake.answer(triagePath, { body: { notExploitableDays: 45, suppressionDays: 90 } })

    const wrapper = await page()

    expect(wrapper.text()).toContain('The platform\'s choices did not load')
    const [card, ...others] = wrapper.findAll('section[aria-labelledby]')
    expect(others).toHaveLength(0)
    expect(card!.get('h2').text()).toBe('Triage')
    expect(card!.get<HTMLInputElement>('#triage-not-exploitable').element.value).toBe('45')
    expect(card!.get<HTMLInputElement>('#triage-suppression').element.value).toBe('90')
    expect(fake.made(triagePath)).toHaveLength(1)
  })

  it('says the choices did not load as the platform said it, in the frame\'s error with a Reload that asks again', async () => {
    fake.answer('GET /v1/admin/choices', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The platform\'s choices did not load: Something went wrong on the platform\'s side; its log holds request abc. Reload to try again.')
    expect(cards(wrapper).map(card => card.title)).toEqual(['Triage'])
    fake.answer('GET /v1/admin/choices', choices(lines.slice(0, 1)))
    await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
    await flushPromises()

    expect(cards(wrapper).map(card => card.title)).toEqual(['Sign-in', 'Triage'])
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
