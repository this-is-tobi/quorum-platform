import type { VueWrapper } from '@vue/test-utils'
import type { GroupCounts } from '~/test/open'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { openGroup } from '~/test/open'
import RunMark from './marks/RunMark.vue'
import PathText from './PathText.vue'
import ProjectRows from './ProjectRows.vue'

type Project = components['schemas']['Project']
type OpenGroup = components['schemas']['OpenGroup']

const hours = 3_600_000
const ago = (n: number) => new Date(Date.now() - n * hours).toISOString()

const counted = (count: number, project: string, words: string) => ({ count, filter: { project, q: `status:open ${words}` } })

function listed(slug: string, name: string, extra: Partial<Project> = {}): Project {
  return {
    slug,
    name,
    repository: `https://code.example.com/acme/${name}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: {
      open: counted(31, slug, 'judgement:all'),
      undecided: counted(12, slug, 'judgement:undecided'),
      lastRun: { number: 24, receivedAt: ago(2), status: 'read', gaps: 11 },
    },
    ...extra,
  }
}

function withCounts(project: Project, counts: Partial<NonNullable<Project['counts']>>): Project {
  return { ...project, counts: { ...project.counts!, ...counts } }
}

const nothing = { count: 0 }
const noRun = (project: Project): Project => ({ ...project, counts: { open: nothing, undecided: nothing } })

const group = (key: string, counts: GroupCounts): OpenGroup => openGroup(key, counts, '', key)

const payments = listed('acme-payments', 'payments')
const groups = [group('acme-payments', { undecided: 12, true: 7, notExploitable: 3, false: 9 })]

const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person(['projects.read', 'projects.manage'])
const viewer = person(['projects.read'])

const mounted: VueWrapper[] = []

async function rows(projects: Project[], options: { open?: OpenGroup[], me?: ReturnType<typeof person> } = {}) {
  useSession().me.value = options.me ?? admin
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'projects', component },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/settings', name: 'project-settings', component },
    ],
  })
  await router.push('/')
  const wrapper = mount(ProjectRows, { props: { projects, open: 'open' in options ? options.open : groups }, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const items = (wrapper: VueWrapper) => wrapper.findAll('li')
const picture = (wrapper: VueWrapper) => wrapper.find('[role="img"]')
const seats = (wrapper: VueWrapper) => wrapper.findAll('[role="img"] svg > g')
const waits = (wrapper: VueWrapper) => wrapper.find('[data-waits]').findAll('p').map(line => line.text())
const lastRun = (wrapper: VueWrapper) => wrapper.find('[data-last-run]').findAll('p').map(line => line.text())
const linkTexts = (wrapper: VueWrapper) => wrapper.findAll('a').map(link => link.text())

async function openMenu(wrapper: VueWrapper, name: string) {
  await wrapper.find(`button[aria-label="Actions for ${name}"]`).trigger('keydown', { key: 'Enter' })
  await flushPromises()
}

const menuItems = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]

beforeEach(() => useSession().reset())

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  useSession().reset()
})

describe('projectRows', () => {
  it('lists each project as given, named by its heading, which links to its dashboard', async () => {
    const wrapper = await rows([payments, listed('acme-web', 'web')])

    expect(wrapper.find('ul').attributes('aria-label')).toBe('Projects')
    expect(wrapper.findAll('li h2').map(heading => heading.text())).toEqual(['payments', 'web'])
    expect(wrapper.findAll('li h2 a').map(link => link.attributes('href'))).toEqual(['/projects/acme-payments', '/projects/acme-web'])
  })

  it('stretches the name\'s link alone over the row, with the other links and the menu above it', async () => {
    const wrapper = await rows([payments])

    expect(items(wrapper)[0]!.classes()).toContain('relative')
    expect(wrapper.find('h2 a').classes()).toEqual(expect.arrayContaining(['after:absolute', 'after:inset-0']))
    const others = wrapper.findAll('li a').filter(link => link.element !== wrapper.find('h2 a').element)
    expect(others).toHaveLength(3)
    for (const other of [...others, wrapper.find('button')]) {
      expect(other.element.closest('.z-10'), other.text()).not.toBeNull()
      expect(other.classes().join(' ')).not.toContain('after:')
    }
  })

  it('draws the small half circle of a project\'s open findings, named by their counts', async () => {
    const wrapper = await rows([payments])

    expect(picture(wrapper).attributes('aria-label')).toBe('31 open findings: 12 undecided, 7 true, 3 not exploitable, 9 false')
    expect(seats(wrapper)).toHaveLength(31)
  })

  it('draws free seats for a project with a run and nothing open, which the figures leave out', async () => {
    const wrapper = await rows([withCounts(payments, { open: nothing, undecided: nothing })], { open: [] })

    expect(picture(wrapper).attributes('aria-label')).toBe('0 open findings')
    expect(wrapper.findAll('[role="img"] circle[fill="none"]').length).toBe(seats(wrapper).length)
    expect(seats(wrapper).length).toBeGreaterThan(0)
  })

  it('draws free seats where every open finding is suppressed, and says them in the name', async () => {
    const wrapper = await rows([payments], { open: [group('acme-payments', { suppressed: 4 })] })

    expect(picture(wrapper).attributes('aria-label')).toBe('4 open findings: 4 suppressed')
    expect(wrapper.findAll('[role="img"] circle[fill="none"]').length).toBe(seats(wrapper).length)
    expect(seats(wrapper).length).toBeGreaterThan(0)
  })

  it('draws no half circle while its figures are not there, for a project with no run, or for an archived one', async () => {
    expect(picture(await rows([payments], { open: undefined })).exists()).toBe(false)
    expect(picture(await rows([noRun(payments)])).exists()).toBe(false)
    expect(picture(await rows([listed('acme-payments', 'payments', { archivedAt: ago(72) })])).exists()).toBe(false)
  })

  it('says what a seat stands for only where the findings are too many for one each', async () => {
    const large = withCounts(payments, { open: counted(1240, 'acme-payments', ''), undecided: counted(412, 'acme-payments', '') })
    const wrapper = await rows([large], { open: [group('acme-payments', { undecided: 412, true: 100, false: 728 })] })

    expect(waits(wrapper)).toContain('one seat is 50')
    expect((await rows([payments])).find('[data-waits]').text()).not.toContain('one seat')
  })

  it('writes what waits over how many are open, then how long the oldest has waited', async () => {
    const wrapper = await rows([withCounts(payments, { oldestUndecidedDays: 21 })])

    expect(waits(wrapper)).toEqual(['12 wait', 'of 31 open', 'the oldest 21 days'])
  })

  it('links each count to the findings it counts, named with the project', async () => {
    const wrapper = await rows([payments])
    const links = wrapper.findAll('[data-waits] a')

    expect(links.map(link => link.attributes('aria-label'))).toEqual(['12 wait, project payments', 'of 31 open, project payments'])
    expect(links.map(link => decodeURIComponent(link.attributes('href')!.replaceAll('+', ' ')))).toEqual(['/projects/acme-payments/findings?q=status:open judgement:undecided', '/projects/acme-payments/findings?q=status:open judgement:all'])
  })

  it('writes a count of nothing as text', async () => {
    const wrapper = await rows([withCounts(payments, { open: nothing, undecided: nothing })])

    expect(waits(wrapper)).toEqual(['0 wait', 'of 0 open'])
    expect(wrapper.find('[data-waits] a').exists()).toBe(false)
  })

  it('writes a dash where the platform sent no count', async () => {
    const wrapper = await rows([{ ...payments, counts: undefined }])

    expect(waits(wrapper)).toEqual(['—'])
    expect(wrapper.find('[data-waits] a').exists()).toBe(false)
  })

  it('says of a project no run has reached that there is nothing to judge, with a dash and how to send a result', async () => {
    const wrapper = await rows([noRun(payments)])

    expect(waits(wrapper)).toEqual(['Nothing to judge'])
    expect(lastRun(wrapper)).toEqual(['No run yet', 'Upload a result, or send one from CI'])
    expect(wrapper.find('[data-last-run] svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findComponent(RunMark).exists()).toBe(false)
  })

  it.each([
    [{ status: 'read' as const, gaps: 11 }, 'gaps', '2h ago, 11 gaps'],
    [{ status: 'read' as const, gaps: 0 }, 'whole', '2h ago, read whole'],
    [{ status: 'stored-unread' as const }, 'unread', '2h ago, stored, not read'],
    [{ status: 'refused' as const }, 'refused', '2h ago, refused when read'],
  ])('writes the last run %o with its mark', async (run, mark, line) => {
    const wrapper = await rows([withCounts(payments, { lastRun: { number: 24, receivedAt: ago(2), ...run } })])

    expect(wrapper.findComponent(RunMark).props('state')).toBe(mark)
    expect(lastRun(wrapper)).toEqual(['Run #24', line])
    expect(wrapper.find('[data-last-run] time').exists()).toBe(true)
  })

  it('badges an archived project, says when it was archived in place of the last run\'s time, and keeps its counts', async () => {
    const wrapper = await rows([listed('acme-payments', 'payments', { archivedAt: ago(72), archivedBy: { name: 'Ada' } })])

    expect(wrapper.find('li h2').text()).toBe('payments')
    expect(wrapper.find('li [data-archived]').text()).toBe('archived')
    expect(lastRun(wrapper)).toEqual(['Run #24', 'archived 3 days ago, 11 gaps'])
    expect(wrapper.text()).not.toContain('Ada')
    expect(waits(wrapper)).toEqual(['12 wait', 'of 31 open'])
  })

  it('says of an archived project with no run that it has none, and when it was archived', async () => {
    const wrapper = await rows([{ ...noRun(payments), archivedAt: ago(72) }])

    expect(lastRun(wrapper)).toEqual(['No run yet', 'archived 3 days ago'])
  })

  it('shows the slug under the name only when it differs from it', async () => {
    const same = await rows([listed('payments', 'payments')])
    const other = await rows([payments])

    expect(same.find('li [data-slug]').exists()).toBe(false)
    expect(other.find('li [data-slug]').text()).toBe('acme-payments')
  })

  it('links the repository built from its validated parts, with its host shown, and says one it cannot link as the text it is', async () => {
    const wrapper = await rows([payments])
    const link = wrapper.find('li a[rel="noopener noreferrer"]')

    expect(link.attributes('href')).toBe('https://code.example.com/acme/payments')
    expect(link.attributes('referrerpolicy')).toBe('no-referrer')
    expect(link.text()).toBe('code.example.com/acme/payments')

    const other = await rows([{ ...payments, repository: `javascript:alert(1)${String.fromCharCode(0x202E)}` }])

    expect(linkTexts(other)).not.toContain('javascript:alert(1)<U+202E>')
    expect(other.text()).toContain('javascript:alert(1)<U+202E>')
  })

  it('breaks a repository after a slash and never inside a word, and keeps its whole address as the link\'s name', async () => {
    const wrapper = await rows([payments])
    const link = wrapper.get('li a[rel="noopener noreferrer"]')

    // As every path of the app is broken.
    expect(wrapper.findComponent(PathText).props('text')).toBe('code.example.com/acme/payments')
    expect(link.text()).toBe('code.example.com/acme/payments')
    expect(link.findAll('wbr')).toHaveLength(2)
    expect(link.html()).toMatch(/code\.example\.com\/<\/span><wbr>.*acme\/<\/span><wbr>.*payments<\/span>/)
  })

  it('draws the name and the counts in the text\'s colour, which stay links, and the repository underlined only on hover', async () => {
    const wrapper = await rows([payments])
    const classes = (selector: string) => wrapper.get(selector).classes()

    expect(classes('li h2 a')).toContain('text-foreground')
    expect(wrapper.findAll('[data-waits] a')).toHaveLength(2)
    for (const count of wrapper.findAll('[data-waits] a')) {
      expect(count.classes()).toContain('text-inherit')
    }
    const repository = classes('li a[rel="noopener noreferrer"]')
    expect(repository).toContain('hover:underline')
    expect(repository).not.toContain('underline')
  })

  it('draws a name that holds a hidden character as its labels, in the row and in the names', async () => {
    const wrapper = await rows([listed('acme-payments', `pay${String.fromCharCode(0x202E)}`)])

    expect(wrapper.find('li h2').text()).toBe('pay<U+202E>')
    expect(wrapper.find('button').attributes('aria-label')).toBe('Actions for pay<U+202E>')
  })

  describe('what is suppressed and what the panel could not review', () => {
    const others = (wrapper: VueWrapper) => wrapper.find('[data-others]')
    const withOthers = (counts: GroupCounts) => [group('acme-payments', { undecided: 12, true: 19, ...counts })]

    it('says both under the counts, each a link to the findings it counts, named with the project', async () => {
      const wrapper = await rows([payments], { open: withOthers({ suppressed: 4, unreviewed: 2 }) })

      expect(others(wrapper).text()).toBe('4 suppressed, 2 unreviewed')
      expect(waits(wrapper)).toEqual(['12 wait', 'of 31 open', '4 suppressed, 2 unreviewed'])
      const links = others(wrapper).findAll('a')
      expect(links.map(link => [link.text(), link.attributes('aria-label')])).toEqual([['4 suppressed', '4 suppressed, project payments'], ['2 unreviewed', '2 unreviewed, project payments']])
      expect(links.map(link => new URL(link.attributes('href')!, 'http://localhost').searchParams.get('q'))).toEqual(['status:open judgement:all suppression:suppressed', 'status:open level:unreviewed judgement:all'])
      expect(links.every(link => link.classes().includes('z-10') && link.classes().includes('min-h-6'))).toBe(true)
    })

    it('says each only where there are some', async () => {
      expect(others(await rows([payments], { open: withOthers({ suppressed: 4 }) })).text()).toBe('4 suppressed')
      expect(others(await rows([payments], { open: withOthers({ unreviewed: 2 }) })).text()).toBe('2 unreviewed')
      expect(others(await rows([payments], { open: withOthers({}) })).exists()).toBe(false)
    })

    it('stands before what a seat stands for', async () => {
      const many = withCounts(payments, { open: counted(304, 'acme-payments', 'judgement:all') })

      const wrapper = await rows([many], { open: [group('acme-payments', { undecided: 300, suppressed: 4 })] })

      expect(waits(wrapper).slice(1, 4)).toEqual(['of 304 open', '4 suppressed', expect.stringMatching(/^one seat is /)])
    })

    it('says nothing of an archived project, nor while the figures are not there', async () => {
      const open = withOthers({ suppressed: 4, unreviewed: 2 })

      expect(others(await rows([{ ...payments, archivedAt: ago(48) }], { open })).exists()).toBe(false)
      expect(others(await rows([payments], { open: undefined })).exists()).toBe(false)
    })

    it('says both in the half circle\'s name, the unreviewed after the suppressed', async () => {
      const wrapper = await rows([payments], { open: withOthers({ suppressed: 4, unreviewed: 2 }) })

      expect(picture(wrapper).attributes('aria-label')).toBe('35 open findings: 12 undecided, 19 true, 4 suppressed, 2 unreviewed')
    })
  })

  // The rows come from the shell's list and the figures from their own read: one can be ahead of the other.
  it('draws the counts and no picture for a project the list says has findings and the figures hold no group for', async () => {
    const wrapper = await rows([payments], { open: [group('acme-web', { undecided: 1, suppressed: 1 })] })

    expect(picture(wrapper).exists()).toBe(false)
    expect(wrapper.find('[data-others]').exists()).toBe(false)
    expect(waits(wrapper)).toEqual(['12 wait', 'of 31 open'])
  })

  describe('the last run read whole', () => {
    const unseen = (wrapper: VueWrapper) => wrapper.findAll('[data-last-run] .sr-only').map(words => words.text())
    const whole = withCounts(payments, { lastRun: { number: 24, receivedAt: ago(2), status: 'read', gaps: 0 } })

    it('says so to a screen reader alone, after its time, where the eye has the mark', async () => {
      const wrapper = await rows([whole])

      expect(unseen(wrapper)).toEqual([', read whole'])
      expect(lastRun(wrapper)[1]).toBe('2h ago, read whole')
    })

    it('says so of an archived project too, whose run has the mark', async () => {
      expect(unseen(await rows([{ ...whole, archivedAt: ago(48) }]))).toEqual([', read whole'])
    })

    it('says nothing of the kind of a run with gaps, whose words the eye reads too', async () => {
      expect(unseen(await rows([payments]))).toEqual([])
    })
  })

  describe('the menu of a row', () => {
    it('offers an admin Open, Settings and Archive… on an active project, and asks the page for the archive', async () => {
      const wrapper = await rows([payments])
      await openMenu(wrapper, 'payments')

      expect(menuItems().map(item => item.textContent?.trim())).toEqual(['Open', 'Settings', 'Archive…'])
      expect(menuItems().map(item => item.getAttribute('href'))).toEqual(['/projects/acme-payments', '/projects/acme-payments/settings', null])
      menuItems()[2]!.click()

      expect(wrapper.emitted('archive')).toEqual([[payments]])
    })

    it('writes its links in the text\'s colour, as its other entries', async () => {
      const wrapper = await rows([payments])
      await openMenu(wrapper, 'payments')

      const links = menuItems().filter(item => item.hasAttribute('href'))
      expect(links).toHaveLength(2)
      for (const link of links) {
        expect([...link.classList]).toContain('text-foreground')
      }
    })

    it('offers an admin Restore on an archived project', async () => {
      const archived = listed('acme-payments', 'payments', { archivedAt: ago(72) })
      const wrapper = await rows([archived])
      await openMenu(wrapper, 'payments')

      expect(menuItems().map(item => item.textContent?.trim())).toEqual(['Open', 'Settings', 'Restore'])
      menuItems()[2]!.click()

      expect(wrapper.emitted('restore')).toEqual([[archived]])
    })

    it('offers anyone else Open and Settings alone', async () => {
      const wrapper = await rows([payments], { me: viewer })
      await openMenu(wrapper, 'payments')

      expect(menuItems().map(item => item.textContent?.trim())).toEqual(['Open', 'Settings'])
    })
  })
})
